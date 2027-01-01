package rt

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"unsafe"

	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/rtlink"
	"github.com/hxkhan/max/internal/wasm"
)

// Loading a module image is the one way code gets into the runtime: max.Engine compiles
// a module to an image and loads it, as a host loads an image compiled ahead of time.

// function is a placed function of a module: what calling it and naming it in a stack
// trace need.
type function struct {
	Name    string
	Params  []wasm.ValType
	Results []wasm.ValType
	Code    []byte // in the module's code memory; nil for none
	Index   uint32 // its index in the module's function index space
	Frame   int    // its whole frame in slots: the IR's and the backend's
}

// Load loads a module image that max.Engine.CompileImage or "max compile" produced, and
// returns the module that instances are made from. It fails if the image was compiled
// by a different build of Max, or for a CPU feature or guard pages this process lacks.
// The module shares data's bytes, which must not change while it is in use.
//
// An image is native code: loading one runs whatever it contains with the process's
// privileges, and the WebAssembly sandbox holds only for images Max itself compiled.
// Load only images built from your own sources, such as ones embedded at build time.
func (r *Runtime) Load(data []byte) (*Module, error) {
	img, err := image.Decode(data)
	if err != nil {
		return nil, err
	}
	m, err := r.loadImage(img)
	if err != nil {
		return nil, err
	}
	img.Code, img.Fixups, img.Patches = nil, nil, nil
	return m, nil
}

func init() {
	rtlink.LoadImage = func(r any, img *image.Module) (any, error) { return r.(*Runtime).loadImage(img) }
	rtlink.CloseWithInstances = func(m any) { m.(*Module).closeWithInstances() }
}

// loadImage places img's code and returns the module that instances are made from. The
// module keeps img's description of the module but not its code, which loadImage leaves
// in img for the caller to drop.
func (r *Runtime) loadImage(img *image.Module) (*Module, error) {
	if err := CheckPlatform(); err != nil {
		return nil, fmt.Errorf("load module %q: %w", img.Name, err)
	}
	if img.GuardPages && !GuardPagesAvailable() {
		why := "MAX_GUARD_PAGES=0"
		if !guardPagesOffFromEnv {
			why = platform.FaultHandlerError().Error()
		}
		return nil, fmt.Errorf("load module %q: compiled with guard pages, which this process cannot use (%s); compile it with -no-guard-pages", img.Name, why)
	}
	if missing := img.CPUFeatures &^ hostCPU(); missing != 0 {
		return nil, fmt.Errorf("load module %q: its code uses %v, which this CPU does not have", img.Name, missing)
	}
	m := &Module{runtime: r, img: img}
	if len(img.Code) > 0 {
		code, err := image.Place(img.Code, img.Fixups, img.Patches, r.resolver(img))
		if err != nil {
			return nil, err
		}
		if err := platform.MakeExecutable(code); err != nil {
			_ = platform.FreeCode(code)
			return nil, fmt.Errorf("protect code memory: %w", err)
		}
		m.code = code
	}

	m.funcs = make([]function, len(img.Funcs))
	for i, f := range img.Funcs {
		sig, _ := img.FuncType(uint32(i))
		fn := &m.funcs[i]
		*fn = function{Name: f.Name, Params: sig.Params, Results: sig.Results, Index: uint32(i), Frame: f.FrameSlots + f.BackendSlots}
		if f.Size > 0 {
			fn.Code = m.code[f.Offset : f.Offset+f.Size]
			m.codeOrder = append(m.codeOrder, int32(i))
		}
	}
	sort.Slice(m.codeOrder, func(a, b int) bool { return img.Funcs[m.codeOrder[a]].Offset < img.Funcs[m.codeOrder[b]].Offset })
	m.describe()
	writePerfMap(m)
	r.track(m)
	return m, nil
}

// resolver returns the runtime's number for each of img's patches (see image.Patch).
func (r *Runtime) resolver(img *image.Module) func(image.PatchKind, uint32) (uint32, error) {
	var hostFuncs []wasm.Import
	for _, imp := range img.Imports {
		if imp.Desc.Kind == wasm.ExternalKindFunc {
			hostFuncs = append(hostFuncs, imp)
		}
	}
	return func(kind image.PatchKind, index uint32) (uint32, error) {
		switch {
		case kind == image.PatchHostFunc && int(index) < len(hostFuncs):
			imp := hostFuncs[index]
			return uint32(r.getOrAllocHostFuncID(imp.Module, imp.Name)), nil
		case kind == image.PatchFuncType && int(index) < len(img.Types):
			return r.internType(img.Types[index]), nil
		}
		return 0, fmt.Errorf("patch of kind %d refers to index %d, which the module does not have", kind, index)
	}
}

// describe fills in the module's import and export descriptions.
func (m *Module) describe() {
	img := m.img
	m.imports = make([]ImportDesc, len(img.Imports))
	for i, imp := range img.Imports {
		d := ImportDesc{Module: imp.Module, Name: imp.Name, Kind: ExternalKind(imp.Desc.Kind)}
		switch d.Kind {
		case ExternalKindFunc:
			if int(imp.Desc.TypeIndex) < len(img.Types) {
				sig := img.Types[imp.Desc.TypeIndex]
				d.FuncType = &sig
			}
		case ExternalKindGlobal:
			d.GlobalType = &GlobalType{Type: imp.Desc.Global.Type, Mutable: imp.Desc.Global.Mutable}
		case ExternalKindMemory:
			d.MemoryType = &MemoryType{Min: imp.Desc.Memory.Min, Max: imp.Desc.Memory.Max}
		case ExternalKindTable:
			d.TableType = &TableType{Min: imp.Desc.Table.Min, Max: imp.Desc.Table.Max}
		}
		m.imports[i] = d
	}

	m.exports = make([]ExportDesc, len(img.Exports))
	m.expMap = make(map[string]ExportDesc, len(img.Exports))
	for i, exp := range img.Exports {
		d := ExportDesc{Name: exp.Name, Kind: ExternalKind(exp.Kind), Index: exp.Index}
		switch d.Kind {
		case ExternalKindFunc:
			if sig, ok := img.FuncType(exp.Index); ok {
				d.FuncType = &sig
			}
		case ExternalKindGlobal:
			if g, ok := img.GlobalType(exp.Index); ok {
				d.GlobalType = &GlobalType{Type: g.Type, Mutable: g.Mutable}
			}
		case ExternalKindMemory:
			if mem, ok := img.MemoryType(exp.Index); ok {
				d.MemoryType = &MemoryType{Min: mem.Min, Max: mem.Max}
			}
		case ExternalKindTable:
			if tab, ok := img.TableType(exp.Index); ok {
				d.TableType = &TableType{Min: tab.Min, Max: tab.Max}
			}
		}
		m.exports[i] = d
		m.expMap[exp.Name] = d
		if d.Kind == ExternalKindFunc && int(d.Index) < len(m.funcs) {
			if m.funcExports == nil {
				m.funcExports = make(map[string]int32)
			}
			m.funcExports[exp.Name] = int32(len(m.exportedFuncs))
			m.exportedFuncs = append(m.exportedFuncs, d.Index)
		}
	}
}

// funcAt returns the index of the function whose code contains pc, or -1 if none does.
func (m *Module) funcAt(pc uintptr) int {
	if len(m.code) == 0 {
		return -1
	}
	off := int64(pc) - int64(uintptr(unsafe.Pointer(&m.code[0])))
	if off < 0 || off >= int64(len(m.code)) {
		return -1
	}
	fs := m.img.Funcs
	k := sort.Search(len(m.codeOrder), func(k int) bool { return int64(fs[m.codeOrder[k]].Offset) > off }) - 1
	if k < 0 {
		return -1
	}
	if f := fs[m.codeOrder[k]]; off < int64(f.Offset+f.Size) {
		return int(m.codeOrder[k])
	}
	return -1
}

// writePerfMap appends "start size name" lines (the perf map format) for m's functions
// to the file named by MAX_PERF_MAP, so profilers can name JIT addresses.
func writePerfMap(m *Module) {
	path := os.Getenv("MAX_PERF_MAP")
	if path == "" || len(m.code) == 0 {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, i := range m.codeOrder {
		fn := &m.funcs[i]
		fmt.Fprintf(w, "%x %x %s\n", uintptr(unsafe.Pointer(&fn.Code[0])), len(fn.Code), fn.Name)
	}
	w.Flush()
}

package rt

import (
	"sync"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/platform"
)

// GlobalType describes the value type and mutability of a global variable.
type GlobalType struct {
	Type    ValType
	Mutable bool
}

// MemoryType describes the minimum and maximum page limits of linear memory.
type MemoryType struct {
	Min uint32
	Max uint32
}

// TableType describes the element limits of a function table.
type TableType struct {
	Min uint32
	Max uint32
}

// ImportDesc describes an imported entity required by a compiled WebAssembly module.
type ImportDesc struct {
	Module string
	Name   string
	Kind   ExternalKind

	// FuncType is non-nil if Kind == ExternalKindFunc.
	FuncType *FuncType

	// GlobalType is non-nil if Kind == ExternalKindGlobal.
	GlobalType *GlobalType

	// MemoryType is non-nil if Kind == ExternalKindMemory.
	MemoryType *MemoryType

	// TableType is non-nil if Kind == ExternalKindTable.
	TableType *TableType
}

// ExportDesc describes an exported entity from a compiled WebAssembly module.
type ExportDesc struct {
	Name  string
	Kind  ExternalKind
	Index uint32

	// FuncType is non-nil if Kind == ExternalKindFunc.
	FuncType *FuncType

	// GlobalType is non-nil if Kind == ExternalKindGlobal.
	GlobalType *GlobalType

	// MemoryType is non-nil if Kind == ExternalKindMemory.
	MemoryType *MemoryType

	// TableType is non-nil if Kind == ExternalKindTable.
	TableType *TableType
}

// Module represents an immutable, thread-safe, JIT-compiled WebAssembly module.
// Once compiled, it can be instantiated concurrently across multiple goroutines.
type Module struct {
	runtime *Runtime
	img     *image.Module // the module image this module was loaded from

	// code is the module's placed code, and funcs its functions; codeOrder lists the
	// functions with code in address order, for funcAt.
	code      []byte
	funcs     []function
	codeOrder []int32

	imports []ImportDesc
	exports []ExportDesc
	expMap  map[string]ExportDesc

	// exportedFuncs lists the function index of each exported function, in the order
	// an instance's Funcs are laid out, and funcExports maps an export name to its
	// position (see Instance.Func).
	exportedFuncs []uint32
	funcExports   map[string]int32
	closed        bool
	mu            sync.Mutex

	// live counts the module's instances that are not closed, and implicit says that
	// the module closes itself with the last of them (see closeWithInstances).
	live     int
	implicit bool

	// funcTypes holds the canonical type ID of each function, for table entries (see
	// tableEntry), computed on first use.
	funcTypesOnce sync.Once
	funcTypes     []int64
}

// guardPages reports whether the module was compiled without the bounds checks that
// guard regions make unnecessary, so every memory it uses must be guarded.
func (m *Module) guardPages() bool {
	return m.img.GuardPages
}

// stackGuardSize returns the size of the guard region after a guarded virtual stack.
// Code compiled with guard pages has no stack limit checks: a frame's first store to the
// stack past its end is what faults. Each call writes its return address just below the
// callee's frame, so the return address lies at most one frame beyond the last frame
// that fit, and the furthest access from it is the callee's own frame or its outgoing
// arguments (a host call's arguments and results included).
func (m *Module) stackGuardSize(maxFrameSlots int) int {
	return (2*(maxFrameSlots+1)+m.maxCallValues())*abi.SlotSize + 64<<10
}

// maxCallValues returns the most slots a call writes beyond the calling frame: its
// arguments, and above them the results after the first when Go makes the call.
func (m *Module) maxCallValues() int {
	n := 0
	for _, t := range m.img.Types {
		n = max(n, len(t.Params)+len(t.Results))
	}
	return n
}

// Name returns the name of the module.
func (m *Module) Name() string {
	return m.img.Name
}

// Imports returns a copy of all imported definitions required by the module.
func (m *Module) Imports() []ImportDesc {
	res := make([]ImportDesc, len(m.imports))
	copy(res, m.imports)
	return res
}

// Exports returns a copy of all exported definitions from the module.
func (m *Module) Exports() []ExportDesc {
	res := make([]ExportDesc, len(m.exports))
	copy(res, m.exports)
	return res
}

// Export returns the export description with the given name, or false if not found.
func (m *Module) Export(name string) (ExportDesc, bool) {
	exp, ok := m.expMap[name]
	return exp, ok
}

// Close releases the JIT-compiled machine code for this module from executable memory.
func (m *Module) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	if len(m.code) > 0 {
		m.runtime.untrack(m.code)
		_ = platform.FreeCode(m.code)
		m.code = nil
	}
	for i := range m.funcs {
		m.funcs[i].Code = nil
	}
	return nil
}

// closeWithInstances makes the module close itself once its last instance is closed.
// It is for a module no caller holds, which nothing else would close before its
// runtime. It does nothing for a module that imports or exports a table: its functions
// can be in a table another instance calls through, and outlive its own instances.
func (m *Module) closeWithInstances() {
	for _, imp := range m.imports {
		if imp.Kind == ExternalKindTable {
			return
		}
	}
	for _, exp := range m.exports {
		if exp.Kind == ExternalKindTable {
			return
		}
	}
	m.mu.Lock()
	m.implicit = true
	m.mu.Unlock()
}

// instanceClosed records that one of the module's instances was closed. inCall says a
// call was running on it, as when a host function closes the instance that called it:
// the call still returns into the module's code, which then stays until the runtime
// closes.
func (m *Module) instanceClosed(inCall bool) {
	m.mu.Lock()
	m.live--
	if inCall {
		m.implicit = false
	}
	last := m.implicit && m.live == 0
	m.mu.Unlock()
	if last {
		_ = m.Close()
	}
}

// InstanceConfig configures execution options for an instantiated module.
type InstanceConfig struct {
	// InitialStackSlots specifies the starting execution stack capacity in 16-byte slots.
	// If 0, defaults to 4,096 slots (64 KB).
	InitialStackSlots int

	// MaxStackSlots specifies the maximum allowed execution stack capacity before trapping with a stack overflow.
	// If 0, defaults to 65,536 slots (1 MiB). With guard pages the whole stack is
	// committed up front, outside the Go heap; the OS backs its pages as they are first
	// used.
	MaxStackSlots int

	// Data is a value of the host's attached to the instance; see Instance.SetData.
	Data any
}

// Instantiate creates a new, isolated runtime execution instance of this compiled module.
// It allocates linear memory, globals, tables, and execution environment with zero JIT compilation.
// Multiple instances can be instantiated concurrently.
func (m *Module) Instantiate() (*Instance, error) {
	return m.InstantiateWithConfig(InstanceConfig{})
}

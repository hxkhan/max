package rt

import (
	"encoding/binary"
	"fmt"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/vm"
	"github.com/hxkhan/max/internal/wasm"
)

// Instantiation and Reset build an instance's initial state with the same steps:
// globals, memories, the table, then the active data and element segments. Reset first
// clears what the instance owns; what it imports belongs to another instance or a host
// module and is only written to, as instantiation writes to it.

// InstantiateWithConfig creates a new runtime execution instance with custom configuration.
func (m *Module) InstantiateWithConfig(cfg InstanceConfig) (_ *Instance, err error) {
	m.mu.Lock()
	closed := m.closed
	if !closed {
		m.live++
	}
	m.mu.Unlock()
	if closed {
		return nil, fmt.Errorf("module %q is closed", m.Name())
	}
	// A failed instantiation is no instance: of a module no caller holds, it is the
	// last one if there is no other.
	defer func() {
		if err != nil {
			m.instanceClosed(false)
		}
	}()

	imports, err := m.resolveImports()
	if err != nil {
		return nil, err
	}
	inst, err := m.newInstance(cfg, imports)
	if err != nil {
		return nil, err
	}
	// A failed instantiation releases what it reserved at once rather than leaving it to
	// the garbage collector: its memories hold about 4 GiB of address space each with
	// guard pages. Only until the start function runs, though, as a host function it
	// calls could keep a slice of a memory. And an instance that fails after an element
	// segment put its functions in an imported table leaves them there, where they stay
	// callable and run on the instance's state, so then the collector releases the stack
	// and the memories, once they are gone.
	started := false
	defer func() {
		if err == nil || inst.inSharedTable {
			return
		}
		inst.env.ReleaseStack()
		if !started {
			for i, mem := range inst.memories {
				if mem != nil && inst.ownsMemory(i) {
					mem.raw.Release()
				}
			}
		}
	}()

	if err = inst.initMemories(); err != nil {
		return nil, err
	}
	inst.initGlobals()
	inst.initTables()
	if err = inst.applySegments(); err != nil {
		return nil, err
	}
	inst.exportFuncs()

	started = true
	if err = inst.runStart(); err != nil {
		return nil, err
	}
	return inst, nil
}

// Reset restores the instance's execution stack, linear memories, globals, and tables
// back to their initial state, so that the instance can be used again as if new.
func (inst *Instance) Reset() error {
	if inst.env == nil || inst.mod == nil {
		return fmt.Errorf("instance is closed")
	}
	inst.env.Reset()
	inst.env.UserData = inst
	if inst.mod.runtime != nil {
		inst.env.SetHostFuncsPtr(&inst.mod.runtime.hostFuncs)
	}
	for i, mem := range inst.memories {
		if inst.ownsMemory(i) {
			mem.Reset()
		}
	}
	for i, t := range inst.tables {
		if i >= len(inst.imports.tables) {
			t.Resize(inst.mod.img.Tables[i-len(inst.imports.tables)].Min)
		}
	}
	inst.initGlobals()
	return inst.applySegments()
}

// resolvedImports holds where each import of a module comes from, in import order and
// split by kind (the order of each kind's index space).
type resolvedImports struct {
	globals  []importSource
	memories []importSource
	tables   []importSource
}

// table returns the table the import is bound to, or nil without a runtime.
func (src *importSource) table() *vm.Table {
	switch {
	case src.host != nil:
		return src.host.tables[src.imp.Name].table
	case src.inst != nil && int(src.exp.Index) < len(src.inst.tables):
		return src.inst.tables[src.exp.Index]
	}
	return nil
}

// importSource is the definition an import is bound to: in a host module (host), or an
// export of a registered instance (inst, exp). Both are nil without a runtime.
type importSource struct {
	imp  wasm.Import
	host *HostModule
	inst *Instance
	exp  ExportDesc
}

// resolveImports binds every import to its definition and checks that their types
// match. A module loaded without a runtime (and so without anything to import from)
// gets fresh definitions for its imports.
func (m *Module) resolveImports() (*resolvedImports, error) {
	r := &resolvedImports{}
	for _, imp := range m.img.Imports {
		src := importSource{imp: imp}
		if m.runtime != nil {
			var err error
			if src, err = m.resolveImport(imp); err != nil {
				return nil, err
			}
		}
		switch imp.Desc.Kind {
		case wasm.ExternalKindGlobal:
			r.globals = append(r.globals, src)
		case wasm.ExternalKindMemory:
			r.memories = append(r.memories, src)
		case wasm.ExternalKindTable:
			r.tables = append(r.tables, src)
		}
	}
	return r, nil
}

// resolveImport finds imp in the host module of its name, or else among the exports of
// the instance registered under it, and checks its type.
func (m *Module) resolveImport(imp wasm.Import) (importSource, error) {
	src := importSource{imp: imp}
	if imp.Desc.Kind == wasm.ExternalKindFunc && int(imp.Desc.TypeIndex) >= len(m.img.Types) {
		return src, fmt.Errorf("unknown type %d", imp.Desc.TypeIndex)
	}
	if hm := m.runtime.HostModule(imp.Module); hm != nil && hm.defines(imp.Desc.Kind, imp.Name) {
		src.host = hm
	} else if target := m.runtime.instances[imp.Module]; target != nil {
		for _, exp := range target.mod.exports {
			if exp.Name != imp.Name {
				continue
			}
			if exp.Kind != imp.Desc.Kind {
				return src, fmt.Errorf("incompatible import type: expected %s, got %s",
					wasm.ExternalKindName(imp.Desc.Kind), wasm.ExternalKindName(exp.Kind))
			}
			src.inst, src.exp = target, exp
			break
		}
	}
	if src.host == nil && src.inst == nil {
		return src, fmt.Errorf("unknown import: %s.%s", imp.Module, imp.Name)
	}
	return src, src.checkType(m)
}

// checkType reports whether the definition src is bound to has the type its import
// requires: the same signature or global type, and table and memory limits within the
// import's.
func (src importSource) checkType(m *Module) error {
	imp := src.imp
	switch imp.Desc.Kind {
	case wasm.ExternalKindFunc:
		var sig wasm.FuncType
		if src.host != nil {
			sig = src.host.funcs[imp.Name].sig
		} else {
			var ok bool
			if sig, ok = src.inst.mod.img.FuncType(src.exp.Index); !ok {
				return fmt.Errorf("unknown function %d", src.exp.Index)
			}
		}
		if !m.img.Types[imp.Desc.TypeIndex].Equals(sig) {
			return fmt.Errorf("incompatible import type: signature mismatch for %s.%s", imp.Module, imp.Name)
		}

	case wasm.ExternalKindGlobal:
		var typ wasm.ValType
		var mutable bool
		if src.host != nil {
			desc := src.host.globals[imp.Name]
			typ, mutable = desc.Type, desc.Mutable
		} else {
			gt, ok := src.inst.mod.img.GlobalType(src.exp.Index)
			if !ok {
				return fmt.Errorf("unknown global %d", src.exp.Index)
			}
			typ, mutable = gt.Type, gt.Mutable
		}
		if imp.Desc.Global.Type != typ || imp.Desc.Global.Mutable != mutable {
			return fmt.Errorf("incompatible import type: global mismatch for %s.%s", imp.Module, imp.Name)
		}

	case wasm.ExternalKindTable:
		// A table is matched by its size now, which it may have grown to.
		t := src.table()
		if t == nil {
			return fmt.Errorf("unknown table %d", src.exp.Index)
		}
		elem, lo, hi := t.ElemType, uint32(len(t.Entries)), t.Max
		if imp.Desc.Table.ElemType != elem {
			return fmt.Errorf("incompatible import type: table elem type mismatch")
		}
		if lo < imp.Desc.Table.Min {
			return fmt.Errorf("incompatible import type: table min size mismatch (actual %d < expected %d)", lo, imp.Desc.Table.Min)
		}
		if imp.Desc.Table.Max > 0 && (hi == 0 || hi > imp.Desc.Table.Max) {
			return fmt.Errorf("incompatible import type: table max size mismatch")
		}

	case wasm.ExternalKindMemory:
		var lo, hi uint32
		if src.host != nil {
			mem := src.host.memories[imp.Name]
			lo, hi = mem.Size(), mem.Max()
		} else {
			mt, ok := src.inst.mod.img.MemoryType(src.exp.Index)
			if !ok {
				return fmt.Errorf("unknown memory %d", src.exp.Index)
			}
			lo, hi = mt.Min, mt.Max
			// A memory that has grown is matched by its size now.
			if mem := src.inst.MemoryByIndex(int(src.exp.Index)); mem != nil {
				lo = max(lo, mem.Size())
			}
		}
		if lo < imp.Desc.Memory.Min {
			return fmt.Errorf("incompatible import type: memory min size mismatch (actual %d < expected %d)", lo, imp.Desc.Memory.Min)
		}
		if imp.Desc.Memory.Max > 0 && (hi == 0 || hi > imp.Desc.Memory.Max) {
			return fmt.Errorf("incompatible import type: memory max size mismatch")
		}
	}
	return nil
}

// defines reports whether the host module exports a definition of kind under name.
func (hm *HostModule) defines(kind byte, name string) bool {
	var ok bool
	switch kind {
	case wasm.ExternalKindFunc:
		_, ok = hm.funcs[name]
	case wasm.ExternalKindGlobal:
		_, ok = hm.globals[name]
	case wasm.ExternalKindTable:
		_, ok = hm.tables[name]
	case wasm.ExternalKindMemory:
		ok = hm.memories[name] != nil
	}
	return ok
}

// newInstance creates the instance and its execution environment: the virtual stack
// (guarded, for code compiled with guard pages) sized for the module's largest frame.
func (m *Module) newInstance(cfg InstanceConfig, imports *resolvedImports) (*Instance, error) {
	maxFrameSlots := 0
	for i := range m.funcs {
		maxFrameSlots = max(maxFrameSlots, m.funcs[i].Frame)
	}
	envCfg := &vm.EnvConfig{
		InitialStackSlots: cfg.InitialStackSlots,
		MaxStackSlots:     cfg.MaxStackSlots,
		HeadroomSlots:     max(maxFrameSlots+64, 256) + m.maxCallValues(),
	}
	var env *vm.Env
	if m.guardPages() {
		var err error
		if env, err = vm.NewGuardedEnv(envCfg, m.stackGuardSize(maxFrameSlots)); err != nil {
			return nil, err
		}
	} else {
		env = vm.NewEnv(envCfg)
	}
	if m.runtime != nil {
		env.SetHostFuncsPtr(&m.runtime.hostFuncs)
	}
	inst := &Instance{
		mod:      m,
		env:      env,
		imports:  imports,
		userData: cfg.Data,
	}
	env.UserData = inst
	env.SetFuncCaller((*instanceHooks)(inst))
	env.SetFuncSource((*instanceHooks)(inst))
	if m.runtime != nil {
		env.SetRefs(m.runtime.refs)
	}
	env.SetTrapHandler((*instanceHooks)(inst))
	return inst, nil
}

// ownsMemory reports whether memory i was created for this instance rather than imported.
func (inst *Instance) ownsMemory(i int) bool {
	return i >= len(inst.imports.memories) || inst.imports.memories[i].host == nil && inst.imports.memories[i].inst == nil
}

// initMemories binds the imported memories and creates the module's own, guarded for
// code compiled with guard pages. An import without a definition (no runtime) gets a
// fresh memory of its own.
func (inst *Instance) initMemories() error {
	m := inst.mod
	numMemories := m.img.NumImported(wasm.ExternalKindMemory) + len(m.img.Memories)
	if numMemories == 0 {
		return nil
	}
	inst.memories = make([]*Memory, 0, numMemories)
	for _, src := range inst.imports.memories {
		var mem *Memory
		switch {
		case src.host != nil:
			mem = src.host.memories[src.imp.Name]
		case src.inst != nil && int(src.exp.Index) < len(src.inst.memories):
			mem = src.inst.memories[src.exp.Index]
			mem.retain()
		}
		if mem == nil {
			var err error
			if mem, err = newInstanceMemory(src.imp.Desc.Memory.Min, src.imp.Desc.Memory.Max, m.guardPages()); err != nil {
				return err
			}
		}
		if m.guardPages() && !mem.raw.Guarded() {
			return fmt.Errorf("imported memory %s.%s has no guard regions, which code compiled with guard pages requires", src.imp.Module, src.imp.Name)
		}
		inst.memories = append(inst.memories, mem)
	}
	for _, mt := range m.img.Memories {
		mem, err := newInstanceMemory(mt.Min, mt.Max, m.guardPages())
		if err != nil {
			return err
		}
		inst.memories = append(inst.memories, mem)
	}
	inst.mem = inst.memories[0]
	inst.env.SetMemory(inst.mem.raw)
	return nil
}

// initGlobals sets every global to its initial value: an imported one to its
// definition's current value (aliasing a mutable global of another instance), and the
// module's own ones from their initializers. Each global takes two words, for a v128.
func (inst *Instance) initGlobals() {
	m := inst.mod
	n := m.img.NumImported(wasm.ExternalKindGlobal) + len(m.img.Globals)
	if n == 0 {
		return
	}
	if inst.globals == nil {
		inst.globals = make([]uint64, 2*n)
		inst.globalAliases = make(map[int]globalAlias)
	}
	g := inst.globals
	idx := 0
	for _, src := range inst.imports.globals {
		g[2*idx], g[2*idx+1] = 0, 0
		switch {
		case src.host != nil:
			g[2*idx] = src.host.globals[src.imp.Name].Val
		case src.inst != nil:
			g[2*idx], _ = src.inst.Global(src.imp.Name)
			inst.globalAliases[idx] = globalAlias{targetInst: src.inst, targetIdx: int(src.exp.Index)}
		}
		idx++
	}
	for _, def := range m.img.Globals {
		switch {
		case def.InitGlobal != nil:
			init := *def.InitGlobal
			g[2*idx], g[2*idx+1] = g[2*init], g[2*init+1]
		case def.InitFunc != nil:
			g[2*idx], g[2*idx+1] = inst.env.FuncRef(*def.InitFunc), 0
		case def.Type == wasm.ValTypeV128:
			g[2*idx] = binary.LittleEndian.Uint64(def.InitV128[0:8])
			g[2*idx+1] = binary.LittleEndian.Uint64(def.InitV128[8:16])
		default:
			g[2*idx], g[2*idx+1] = def.Init, 0
		}
		idx++
	}
	inst.env.SetGlobals(g)
}

// initTables binds the imported tables and creates the module's own, in the order of
// the table index space.
func (inst *Instance) initTables() {
	m := inst.mod
	inst.tables = inst.tables[:0]
	for _, src := range inst.imports.tables {
		t := src.table()
		if t == nil { // a module loaded without a runtime gets a table of its own
			t = vm.NewTable(src.imp.Desc.Table.Min, src.imp.Desc.Table.Max, src.imp.Desc.Table.ElemType)
		}
		inst.tables = append(inst.tables, t)
	}
	for _, tt := range m.img.Tables {
		inst.tables = append(inst.tables, vm.NewTable(tt.Min, tt.Max, tt.ElemType))
	}
	inst.env.SetTables(inst.tables)
}

// segmentOffset returns the offset of an active segment: a constant, or the value of a
// global.
func (inst *Instance) segmentOffset(offset int32, offsetGlobal *uint32) uint64 {
	if offsetGlobal != nil {
		offset = int32(inst.globals[*offsetGlobal*2])
	}
	return uint64(uint32(offset))
}

// applySegments copies the active data segments into memory and the active element
// segments into their tables, in the module's order, and makes the passive ones
// available to memory.init and table.init again. It stops at the first segment that
// does not fit: what the ones before it wrote stays, in memories and tables the
// instance may share.
func (inst *Instance) applySegments() error {
	m := inst.mod
	var elems [][]vm.TableEntry
	if len(m.img.Elements) > 0 {
		elems = make([][]vm.TableEntry, len(m.img.Elements))
	}
	for si, seg := range m.img.Elements {
		entries := inst.elemEntries(seg)
		if seg.Mode == wasm.ElemPassive {
			elems[si] = entries
		}
		if seg.Mode != wasm.ElemActive {
			continue
		}
		if int(seg.TableIndex) >= len(inst.tables) {
			return fmt.Errorf("unknown table %d", seg.TableIndex)
		}
		t := inst.tables[seg.TableIndex]
		base := inst.segmentOffset(seg.Offset, seg.OffsetGlobal)
		if base+uint64(len(entries)) > uint64(len(t.Entries)) {
			return fmt.Errorf("out of bounds table access: elements segment does not fit")
		}
		copy(t.Entries[base:], entries)
		if int(seg.TableIndex) < len(inst.imports.tables) && len(entries) > 0 {
			inst.inSharedTable = true
		}
	}
	inst.env.Elems = elems

	for _, seg := range m.img.Data {
		if seg.Passive {
			continue
		}
		if int(seg.MemIndex) >= len(inst.memories) {
			return fmt.Errorf("unknown memory %d", seg.MemIndex)
		}
		data := inst.memories[seg.MemIndex].raw.Data
		base := inst.segmentOffset(seg.Offset, seg.OffsetGlobal)
		if base+uint64(len(seg.Data)) > uint64(len(data)) {
			return fmt.Errorf("out of bounds memory access: data segment does not fit")
		}
		copy(data[base:], seg.Data)
	}
	if len(inst.memories) > 0 {
		// memory.init only reads the segments, and data.drop only drops the reference,
		// so instances share the module's bytes.
		segs := inst.env.DataSegments
		if segs == nil {
			segs = make([]vm.DataSegment, len(m.img.Data))
		}
		for i, seg := range m.img.Data {
			segs[i] = vm.DataSegment{Offset: int32(inst.segmentOffset(seg.Offset, seg.OffsetGlobal)), Data: seg.Data, Passive: seg.Passive}
		}
		inst.env.SetDataSegments(segs)
	}
	return nil
}

// elemEntries returns the table entries an element segment holds: functions of the
// instance, null references, and the values of globals.
func (inst *Instance) elemEntries(seg wasm.ElementSegment) []vm.TableEntry {
	entries := make([]vm.TableEntry, len(seg.Elements))
	for i, el := range seg.Elements {
		switch {
		case el == wasm.ElemNull:
		case el&wasm.ElemGlobal != 0:
			if g := int(el &^ wasm.ElemGlobal); 2*g < len(inst.globals) {
				entries[i] = inst.env.EntryOf(byte(seg.ElemType), inst.globals[2*g])
			}
		default:
			entries[i], _ = inst.tableEntry(el)
		}
	}
	return entries
}

// FuncEntry returns the table entry of the instance's function fIdx (see vm.FuncSource).
func (h *instanceHooks) FuncEntry(fIdx uint32) (vm.TableEntry, bool) {
	inst := (*Instance)(h)
	if inst.env == nil {
		return vm.TableEntry{}, false
	}
	return inst.tableEntry(fIdx)
}

// tableEntry returns the table entry of function fIdx: its code address, the canonical
// type ID that call_indirect checks, and the instance it runs on.
func (inst *Instance) tableEntry(fIdx uint32) (vm.TableEntry, bool) {
	m := inst.mod
	if int(fIdx) >= len(m.funcs) || len(m.funcs[fIdx].Code) == 0 {
		return vm.TableEntry{}, false
	}
	m.funcTypesOnce.Do(m.computeFuncTypes)
	if m.funcTypes[fIdx] < 0 {
		return vm.TableEntry{}, false
	}
	return vm.TableEntry{
		CodeAddr: uintptr(unsafe.Pointer(&m.funcs[fIdx].Code[0])),
		TypeIdx:  uint32(m.funcTypes[fIdx]),
		Owner:    inst.env,
	}, true
}

// CallForeign calls the instance's function whose code is at codeAddr, for an indirect
// call from code running on another instance's caller (see vm.FuncCaller).
func (h *instanceHooks) CallForeign(caller *vm.Env, codeAddr uintptr, args []uint64) uint64 {
	inst := (*Instance)(h)
	i := -1
	if inst.env != nil {
		i = inst.mod.funcAt(codeAddr)
	}
	if i < 0 {
		caller.SetTrap(abi.TrapCodeTableOutOfBounds) // the instance or its module was closed
		return 0
	}
	return newFunc(inst, &inst.mod.funcs[i]).callFor(caller, args)
}

// callFor calls f for code running on caller, another instance's Env, which exited to
// Go for it: an import bound to f, or an indirect call that reached it. It returns the
// first result and leaves the others where caller's code loads them (see
// vm.Env.SetCallResult); an error becomes a trap of caller.
func (f *Func) callFor(caller *vm.Env, args []uint64) uint64 {
	frame := caller.CallFrameSize()
	res, err := f.Call(args...)
	if err != nil {
		setCallError(caller, err)
		return 0
	}
	for k := 1; k < len(f.fn.Results); k++ {
		caller.SetCallResult(frame, len(f.fn.Params)+k-1, f.Result(k))
	}
	return res
}

// setCallError reports err, from a call made for code running on caller, as a trap of
// caller's: the same trap, or a host call error.
func setCallError(caller *vm.Env, err error) {
	if trapErr, ok := err.(*TrapError); ok {
		caller.SetTrap(trapErr.Code)
	} else {
		caller.HostErr = err
		caller.SetTrap(abi.TrapCodeHostCall)
	}
}

// computeFuncTypes sets the canonical type ID of every function, or -1 for one whose type
// is unknown: interned in the runtime, so that it matches across modules, or the module's
// own canonical index without one.
func (m *Module) computeFuncTypes() {
	m.funcTypes = make([]int64, len(m.funcs))
	for i := range m.funcTypes {
		sig, ok := m.img.FuncType(uint32(i))
		switch {
		case !ok:
			m.funcTypes[i] = -1
		case m.runtime != nil:
			m.funcTypes[i] = int64(m.runtime.internType(sig))
		default:
			m.funcTypes[i] = int64(m.img.Funcs[i].Type)
		}
	}
}

// exportFuncs makes the exported functions callable by name (see Instance.Func): one
// slab of them, laid out as m.exportedFuncs lists them.
func (inst *Instance) exportFuncs() {
	m := inst.mod
	inst.funcs = make([]Func, len(m.exportedFuncs))
	for i, fIdx := range m.exportedFuncs {
		initFunc(&inst.funcs[i], inst, &m.funcs[fIdx])
	}
}

// runStart calls the module's start function, if it has one.
func (inst *Instance) runStart() error {
	m := inst.mod
	if m.img.Start == nil || int(*m.img.Start) >= len(m.funcs) {
		return nil
	}
	fn := &m.funcs[*m.img.Start]
	if _, err := inst.env.Call(fn.Code, fn.Index, vm.NoResult); err != nil {
		return fmt.Errorf("start function failed: %w", err)
	}
	return nil
}

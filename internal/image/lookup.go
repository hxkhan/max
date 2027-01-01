package image

import "github.com/hxkhan/max/internal/wasm"

// Each kind's index space starts with the module's imports of that kind, in import
// order, followed by its own definitions.

// NumImported returns how many imports of kind (a wasm.ExternalKind) the module has.
func (m *Module) NumImported(kind byte) int {
	n := 0
	for _, imp := range m.Imports {
		if imp.Desc.Kind == kind {
			n++
		}
	}
	return n
}

// imported returns the import of kind at idx in kind's index space, or the index into
// the module's own definitions of kind.
func (m *Module) imported(kind byte, idx uint32) (wasm.ImportDesc, uint32, bool) {
	n := uint32(0)
	for _, imp := range m.Imports {
		if imp.Desc.Kind != kind {
			continue
		}
		if n == idx {
			return imp.Desc, 0, true
		}
		n++
	}
	return wasm.ImportDesc{}, idx - n, false
}

// FuncType returns the signature of function idx.
func (m *Module) FuncType(idx uint32) (wasm.FuncType, bool) {
	if int(idx) >= len(m.Funcs) || int(m.Funcs[idx].Type) >= len(m.Types) {
		return wasm.FuncType{}, false
	}
	return m.Types[m.Funcs[idx].Type], true
}

// GlobalType returns the type of global idx.
func (m *Module) GlobalType(idx uint32) (wasm.GlobalType, bool) {
	desc, local, ok := m.imported(wasm.ExternalKindGlobal, idx)
	if ok {
		return desc.Global, true
	}
	if int(local) >= len(m.Globals) {
		return wasm.GlobalType{}, false
	}
	return m.Globals[local], true
}

// MemoryType returns the limits of memory idx.
func (m *Module) MemoryType(idx uint32) (wasm.MemoryType, bool) {
	desc, local, ok := m.imported(wasm.ExternalKindMemory, idx)
	if ok {
		return desc.Memory, true
	}
	if int(local) >= len(m.Memories) {
		return wasm.MemoryType{}, false
	}
	return m.Memories[local], true
}

// TableType returns the type of table idx.
func (m *Module) TableType(idx uint32) (wasm.TableType, bool) {
	desc, local, ok := m.imported(wasm.ExternalKindTable, idx)
	if ok {
		return desc.Table, true
	}
	if int(local) >= len(m.Tables) {
		return wasm.TableType{}, false
	}
	return m.Tables[local], true
}

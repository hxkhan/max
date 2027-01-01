package wasm

import (
	"fmt"

	"github.com/hxkhan/max/internal/abi"
)

// Section IDs in WASM binary format.
const (
	SectionCustom    = 0
	SectionType      = 1
	SectionImport    = 2
	SectionFunction  = 3
	SectionTable     = 4
	SectionMemory    = 5
	SectionGlobal    = 6
	SectionExport    = 7
	SectionStart     = 8
	SectionElement   = 9
	SectionCode      = 10
	SectionData      = 11
	SectionDataCount = 12
)

// External kind constants in WebAssembly.
const (
	ExternalKindFunc   = abi.ExternalKindFunc
	ExternalKindTable  = abi.ExternalKindTable
	ExternalKindMemory = abi.ExternalKindMemory
	ExternalKindGlobal = abi.ExternalKindGlobal
)

// ExternalKindName returns the human-readable name of an external kind.
func ExternalKindName(kind byte) string {
	switch kind {
	case ExternalKindFunc:
		return "func"
	case ExternalKindTable:
		return "table"
	case ExternalKindMemory:
		return "memory"
	case ExternalKindGlobal:
		return "global"
	default:
		return fmt.Sprintf("unknown(%d)", kind)
	}
}

// ImportDesc contains the descriptor of an imported entity.
type ImportDesc struct {
	Kind      byte       // 0=func, 1=table, 2=memory, 3=global
	TypeIndex uint32     // for Kind == 0 (func)
	Table     TableType  // for Kind == 1 (table)
	Memory    MemoryType // for Kind == 2 (memory)
	Global    GlobalType // for Kind == 3 (global)
}

// Import represents a WASM imported entity.
type Import struct {
	Module string
	Name   string
	Desc   ImportDesc
}

// Export represents a WASM exported entity.
type Export struct {
	Name  string
	Kind  byte // 0=function, 1=table, 2=memory, 3=global
	Index uint32
}

// FuncCode contains the decoded locals and raw bytecode for a function.
type FuncCode struct {
	Locals []ValType
	Body   []byte
}

// MemoryType represents a declared memory with initial and optional maximum pages.
type MemoryType struct {
	Min uint32
	Max uint32
}

// GlobalType represents a declared global variable in a Wasm module.
type GlobalType struct {
	Type       ValType
	Mutable    bool
	Init       uint64
	InitGlobal *uint32
	InitV128   [16]byte
	// InitFunc is the function a funcref global starts as a reference to (ref.func).
	InitFunc *uint32
}

// TableType represents a declared table in a Wasm module.
type TableType struct {
	ElemType byte // 0x70 for funcref, 0x6f for externref
	Min      uint32
	Max      uint32
}

// ElementSegment represents an element segment initializing a table.
type ElementSegment struct {
	TableIndex   uint32
	Offset       int32
	OffsetGlobal *uint32
	// Elements are function indices, or ElemNull for a null reference, or
	// ElemGlobal|g for the value of global g.
	Elements []uint32
	Mode     ElemMode
	ElemType ValType
}

// ElemMode is how an element segment is used: an active one is copied into its table
// when the module is instantiated, a passive one by table.init, and a declarative one
// only declares the functions that ref.func may name.
type ElemMode byte

const (
	ElemActive ElemMode = iota
	ElemPassive
	ElemDeclarative
)

const (
	ElemNull   = ^uint32(0)
	ElemGlobal = uint32(1) << 31
)

// DataSegment represents an initialized data segment.
type DataSegment struct {
	MemIndex     uint32
	Offset       int32
	OffsetGlobal *uint32
	Data         []byte
	Passive      bool
}

// Module represents a parsed WebAssembly module AST.
type Module struct {
	Name            string
	Types           []FuncType
	Imports         []Import // Imported entities (functions, tables, memories, globals)
	Functions       []uint32 // Type indices for functions defined in this module
	Exports         []Export
	Codes           []FuncCode        // Code bodies corresponding to each function in Functions
	Memories        []MemoryType      // Linear memories declared in this module
	Globals         []GlobalType      // Global variables declared in this module
	Tables          []TableType       // Tables declared in this module
	DataSegments    []DataSegment     // Initialized data segments
	ElementSegments []ElementSegment  // Element segments initializing tables
	StartFunc       *uint32           // Start function index if SectionStart present
	DataCount       *uint32           // Declared data segments count if SectionDataCount present
	FuncNames       map[uint32]string // Function names from custom "name" section
	// DeclaredFuncs are the functions ref.func may name: those in element segments,
	// global initializers and exports. Validation fills it in.
	DeclaredFuncs map[uint32]struct{}
}

// NumImportedFuncs returns the count of imported functions in this module.
func (m *Module) NumImportedFuncs() int {
	count := 0
	for _, imp := range m.Imports {
		if imp.Desc.Kind == 0 {
			count++
		}
	}
	return count
}

// ImportedFuncs returns all function imports in this module.
func (m *Module) ImportedFuncs() []Import {
	var res []Import
	for _, imp := range m.Imports {
		if imp.Desc.Kind == 0 {
			res = append(res, imp)
		}
	}
	return res
}

// CanonicalTypeIndex returns the deduplicated canonical index for a type index.
func (m *Module) CanonicalTypeIndex(typeIdx uint32) uint32 {
	if int(typeIdx) >= len(m.Types) {
		return typeIdx
	}
	targetSig := m.Types[typeIdx]
	for i := 0; i < int(typeIdx); i++ {
		if m.Types[i].Equals(targetSig) {
			return uint32(i)
		}
	}
	return typeIdx
}

// FunctionTypeIndex returns the type index for any function index (imported or local).
func (m *Module) FunctionTypeIndex(funcIdx uint32) (uint32, error) {
	importedCount := uint32(0)
	for _, imp := range m.Imports {
		if imp.Desc.Kind == 0 {
			if importedCount == funcIdx {
				return imp.Desc.TypeIndex, nil
			}
			importedCount++
		}
	}
	localIdx := funcIdx - importedCount
	if int(localIdx) >= len(m.Functions) {
		return 0, fmt.Errorf("func index %d out of range", funcIdx)
	}
	return m.Functions[localIdx], nil
}

// FunctionType returns the signature of the function at funcIdx (imported or local).
func (m *Module) FunctionType(funcIdx uint32) (FuncType, error) {
	typeIdx, err := m.FunctionTypeIndex(funcIdx)
	if err != nil {
		return FuncType{}, err
	}
	if int(typeIdx) >= len(m.Types) {
		return FuncType{}, fmt.Errorf("type index %d out of bounds (types=%d)", typeIdx, len(m.Types))
	}
	return m.Types[typeIdx], nil
}

// NumTables returns the total count of declared and imported tables.
func (m *Module) NumTables() int {
	count := len(m.Tables)
	for _, imp := range m.Imports {
		if imp.Desc.Kind == ExternalKindTable {
			count++
		}
	}
	return count
}

// NumMemories returns the total count of declared and imported memories.
func (m *Module) NumMemories() int {
	count := len(m.Memories)
	for _, imp := range m.Imports {
		if imp.Desc.Kind == ExternalKindMemory {
			count++
		}
	}
	return count
}

// NumGlobals returns the total count of declared and imported globals.
func (m *Module) NumGlobals() int {
	count := len(m.Globals)
	for _, imp := range m.Imports {
		if imp.Desc.Kind == ExternalKindGlobal {
			count++
		}
	}
	return count
}

// GlobalType returns the global descriptor for any global index (imported or declared).
func (m *Module) GlobalType(idx uint32) (GlobalType, error) {
	importedCount := uint32(0)
	for _, imp := range m.Imports {
		if imp.Desc.Kind == ExternalKindGlobal {
			if importedCount == idx {
				return imp.Desc.Global, nil
			}
			importedCount++
		}
	}
	localIdx := idx - importedCount
	if int(localIdx) >= len(m.Globals) {
		return GlobalType{}, fmt.Errorf("global index %d out of range", idx)
	}
	return m.Globals[localIdx], nil
}

// MemoryType returns the memory descriptor for any memory index (imported or declared).
func (m *Module) MemoryType(idx uint32) (MemoryType, error) {
	importedCount := uint32(0)
	for _, imp := range m.Imports {
		if imp.Desc.Kind == ExternalKindMemory {
			if importedCount == idx {
				return imp.Desc.Memory, nil
			}
			importedCount++
		}
	}
	localIdx := idx - importedCount
	if int(localIdx) >= len(m.Memories) {
		return MemoryType{}, fmt.Errorf("memory index %d out of range", idx)
	}
	return m.Memories[localIdx], nil
}

// TableType returns the table descriptor for any table index (imported or declared).
func (m *Module) TableType(idx uint32) (TableType, error) {
	importedCount := uint32(0)
	for _, imp := range m.Imports {
		if imp.Desc.Kind == ExternalKindTable {
			if importedCount == idx {
				return imp.Desc.Table, nil
			}
			importedCount++
		}
	}
	localIdx := idx - importedCount
	if int(localIdx) >= len(m.Tables) {
		return TableType{}, fmt.Errorf("table index %d out of range", idx)
	}
	return m.Tables[localIdx], nil
}

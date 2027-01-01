package ir

import "github.com/hxkhan/max/internal/wasm"

// PromotedRegInfo describes a virtual register promoted to a physical machine register.
type PromotedRegInfo struct {
	VReg          int64
	PhysReg       string
	IsFloat       bool
	IsCallerSaved bool
	FirstDef      int
	LastUse       int
}

// IRInstInfo associates an IR instruction with its compiled machine code offset.
type IRInstInfo struct {
	Index    int
	Offset   int32 // Byte offset in Code where instruction begins (-1 if fused/eliminated)
	Text     string
	IsTarget bool
}

// JumpTableInfo locates an inline jump table: Entries absolute 64-bit code addresses
// starting at byte Offset in Code.
type JumpTableInfo struct {
	Offset  int32
	Entries int
}

// DisasmInfo contains compilation metadata for disassembly inspection.
type DisasmInfo struct {
	PromotedRegs []PromotedRegInfo
	IRInsts      []IRInstInfo
	JumpTables   []JumpTableInfo
	PrologueEnd  int32
	EpilogueOff  int32
}

// CompiledFunc represents compiled runtime metadata and machine code for an executable Wasm function.
type CompiledFunc struct {
	Name    string
	Params  []wasm.ValType
	Results []wasm.ValType
	// FrameSlots is the size of the frame the IR uses, set by irgen.
	FrameSlots int
	// BackendSlots is the size of the area the backend appends to that frame to save
	// callee-saved registers, recorded when the function is compiled.
	BackendSlots int
	// Patches are the immediates in Code that hold the runtime's IDs (see Patch),
	// recorded so that code can be placed again in another runtime.
	Patches    []Patch
	ID         SymbolID
	Code       []byte
	DisasmInfo *DisasmInfo
}

// TotalFrameSlots returns the size of the function's frame as compiled, in slots.
func (f *CompiledFunc) TotalFrameSlots() int { return f.FrameSlots + f.BackendSlots }

// CompiledModule represents compiled runtime metadata and executable machine code for a WebAssembly module.
type CompiledModule struct {
	ID         uint32
	Name       string
	Types      []wasm.FuncType
	Funcs      []CompiledFunc
	CodeMemory []byte // Executable memory arena containing all functions' native machine code

	// Layout is the code before placement, if the compiler kept it (see Layout).
	Layout *Layout
}

// FindFunc returns the function with the given name, or nil if not found.
func (m *CompiledModule) FindFunc(name string) *CompiledFunc {
	for i := range m.Funcs {
		if m.Funcs[i].Name == name {
			return &m.Funcs[i]
		}
	}
	return nil
}

// FuncByIndex returns the function at the given Wasm function index.
func (m *CompiledModule) FuncByIndex(idx int) *CompiledFunc {
	if idx < 0 || idx >= len(m.Funcs) {
		return nil
	}
	return &m.Funcs[idx]
}

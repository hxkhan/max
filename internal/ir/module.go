package ir

import "github.com/hxkhan/max/internal/wasm"

// Module represents an IR module consisting of multiple functions.
type Module struct {
	Name            string
	Funcs           []Func
	VectorConstants [][16]byte

	Out *CompiledModule
}

// AllocVectorConstant allocates or deduplicates a 128-bit vector constant in the module's pool.
func (m *Module) AllocVectorConstant(val [16]byte) Arg {
	for i, c := range m.VectorConstants {
		if c == val {
			return Arg{Kind: ArgV128Const, Value: int64(i)}
		}
	}
	idx := len(m.VectorConstants)
	m.VectorConstants = append(m.VectorConstants, val)
	return Arg{Kind: ArgV128Const, Value: int64(idx)}
}

// Func represents an IR function.
type Func struct {
	Code      []Inst
	NumLocals int

	// RegClass[v] is the register class of every value virtual register v ever holds,
	// recorded by irgen (nil or RegUnknown where it is not known, e.g. hand-built IR).
	RegClass []RegClass

	Out *CompiledFunc
}

// RegClass is the machine register class a virtual register's values need.
type RegClass uint8

const (
	RegUnknown RegClass = iota
	RegInt              // i32, i64: general-purpose registers
	RegFloat            // f32, f64, v128: vector registers
)

// ClassOf returns the register class for values of type t.
func ClassOf(t wasm.ValType) RegClass {
	switch t {
	case wasm.ValTypeF32, wasm.ValTypeF64, wasm.ValTypeV128:
		return RegFloat
	case wasm.ValTypeI32, wasm.ValTypeI64, wasm.ValTypeFuncRef, wasm.ValTypeExternRef:
		return RegInt
	}
	return RegUnknown
}

// Class returns RegClass[v], or RegUnknown when it is not recorded.
func (fn *Func) Class(v int64) RegClass {
	if v < 0 || v >= int64(len(fn.RegClass)) {
		return RegUnknown
	}
	return fn.RegClass[v]
}

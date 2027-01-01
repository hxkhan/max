package wasm

import (
	"fmt"
	"strings"
)

// ValType represents a WebAssembly value type (i32, i64, f32, f64, v128, or empty block type).
type ValType byte

const (
	ValTypeI32  ValType = 0x7F
	ValTypeI64  ValType = 0x7E
	ValTypeF32  ValType = 0x7D
	ValTypeF64  ValType = 0x7C
	ValTypeV128 ValType = 0x7B
	// The reference types. A reference is a 64-bit value in which zero is null: a
	// funcref is otherwise the address of a function's record (vm.TableEntry), an
	// externref whatever the host gave.
	ValTypeFuncRef   ValType = 0x70
	ValTypeExternRef ValType = 0x6F
	ValTypeEmpty     ValType = 0x40
)

// IsRef reports whether t is a reference type.
func (t ValType) IsRef() bool { return t == ValTypeFuncRef || t == ValTypeExternRef }

// IsValue reports whether t is the type of a value: any type but the empty
// block type and a byte that encodes no type.
func (t ValType) IsValue() bool {
	switch t {
	case ValTypeI32, ValTypeI64, ValTypeF32, ValTypeF64, ValTypeV128, ValTypeFuncRef, ValTypeExternRef:
		return true
	}
	return false
}

// checkValType is the error for a byte that encodes no value type.
func checkValType(b byte) error {
	if !ValType(b).IsValue() {
		return fmt.Errorf("invalid value type 0x%02x", b)
	}
	return nil
}

func (t ValType) String() string {
	switch t {
	case ValTypeI32:
		return "i32"
	case ValTypeI64:
		return "i64"
	case ValTypeF32:
		return "f32"
	case ValTypeF64:
		return "f64"
	case ValTypeV128:
		return "v128"
	case ValTypeFuncRef:
		return "funcref"
	case ValTypeExternRef:
		return "externref"
	case ValTypeEmpty:
		return "empty"
	default:
		return fmt.Sprintf("valtype(0x%02x)", byte(t))
	}
}

// FuncType represents the parameter and result signature of a Wasm function.
type FuncType struct {
	Params  []ValType
	Results []ValType
}

// String returns the human-readable WASM signature, e.g. "(i64, i64) -> (i64)".
func (ft FuncType) String() string {
	var params []string
	for _, p := range ft.Params {
		params = append(params, p.String())
	}
	var results []string
	for _, r := range ft.Results {
		results = append(results, r.String())
	}
	return fmt.Sprintf("(%s) -> (%s)", strings.Join(params, ", "), strings.Join(results, ", "))
}

// Equals reports whether two function types have identical parameter and result types.
func (ft FuncType) Equals(other FuncType) bool {
	if len(ft.Params) != len(other.Params) || len(ft.Results) != len(other.Results) {
		return false
	}
	for i, p := range ft.Params {
		if p != other.Params[i] {
			return false
		}
	}
	for i, r := range ft.Results {
		if r != other.Results[i] {
			return false
		}
	}
	return true
}

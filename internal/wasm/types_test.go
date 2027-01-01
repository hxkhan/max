package wasm_test

import (
	"testing"

	"github.com/hxkhan/max/internal/wasm"
)

func TestValType_String(t *testing.T) {
	tests := []struct {
		vt   wasm.ValType
		want string
	}{
		{wasm.ValTypeI32, "i32"},
		{wasm.ValTypeI64, "i64"},
		{wasm.ValTypeF32, "f32"},
		{wasm.ValTypeF64, "f64"},
		{wasm.ValTypeV128, "v128"},
		{wasm.ValTypeEmpty, "empty"},
		{wasm.ValType(0xFF), "valtype(0xff)"},
	}
	for _, tc := range tests {
		if got := tc.vt.String(); got != tc.want {
			t.Errorf("ValType(0x%02x).String() = %q, want %q", byte(tc.vt), got, tc.want)
		}
	}
}

func TestFuncType_StringAndEquals(t *testing.T) {
	ft1 := wasm.FuncType{
		Params:  []wasm.ValType{wasm.ValTypeI32, wasm.ValTypeI64},
		Results: []wasm.ValType{wasm.ValTypeI64},
	}
	ft2 := wasm.FuncType{
		Params:  []wasm.ValType{wasm.ValTypeI32, wasm.ValTypeI64},
		Results: []wasm.ValType{wasm.ValTypeI64},
	}
	ft3 := wasm.FuncType{
		Params:  []wasm.ValType{wasm.ValTypeI32},
		Results: []wasm.ValType{wasm.ValTypeI64},
	}

	if got := ft1.String(); got != "(i32, i64) -> (i64)" {
		t.Errorf("FuncType.String() = %q, want %q", got, "(i32, i64) -> (i64)")
	}

	if !ft1.Equals(ft2) {
		t.Error("expected ft1.Equals(ft2) == true")
	}
	if ft1.Equals(ft3) {
		t.Error("expected ft1.Equals(ft3) == false")
	}
}

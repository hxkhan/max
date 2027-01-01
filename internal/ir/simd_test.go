package ir

import (
	"testing"
)

func TestVectorConstantAllocation(t *testing.T) {
	var m Module
	v1 := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	v2 := [16]byte{0xFF, 0xEE, 0xDD, 0xCC}

	arg1 := m.AllocVectorConstant(v1)
	if arg1.Kind != ArgV128Const || arg1.Value != 0 {
		t.Fatalf("expected ArgV128Const with value 0, got %+v", arg1)
	}

	// Allocating identical constant must deduplicate
	arg1Dup := m.AllocVectorConstant(v1)
	if arg1Dup.Kind != ArgV128Const || arg1Dup.Value != 0 {
		t.Fatalf("expected deduplicated ArgV128Const with value 0, got %+v", arg1Dup)
	}

	arg2 := m.AllocVectorConstant(v2)
	if arg2.Kind != ArgV128Const || arg2.Value != 1 {
		t.Fatalf("expected ArgV128Const with value 1, got %+v", arg2)
	}

	if len(m.VectorConstants) != 2 {
		t.Fatalf("expected 2 vector constants in module pool, got %d", len(m.VectorConstants))
	}
	if arg1.String() != "v128#0" {
		t.Errorf("arg1.String() = %q, want %q", arg1.String(), "v128#0")
	}
	if arg2.String() != "v128#1" {
		t.Errorf("arg2.String() = %q, want %q", arg2.String(), "v128#1")
	}
}

func TestSIMDInstFormatting(t *testing.T) {
	inst1 := Inst{
		Kind: InstV128Const,
		Dst:  Arg{Kind: ArgReg, Value: 0},
		Args: []Arg{{Kind: ArgV128Const, Value: 0}},
	}
	if got := inst1.String(); got != "r0 = V128Const v128#0" {
		t.Errorf("inst1.String() = %q, want %q", got, "r0 = V128Const v128#0")
	}

	inst2 := Inst{
		Kind: InstI32x4Add,
		Dst:  Arg{Kind: ArgReg, Value: 2},
		Args: []Arg{{Kind: ArgReg, Value: 0}, {Kind: ArgReg, Value: 1}},
	}
	if got := inst2.String(); got != "r2 = I32x4Add r0 r1" {
		t.Errorf("inst2.String() = %q, want %q", got, "r2 = I32x4Add r0 r1")
	}

	inst3 := Inst{
		Kind: InstI8x16Shuffle,
		Dst:  Arg{Kind: ArgReg, Value: 3},
		Args: []Arg{
			{Kind: ArgReg, Value: 0},
			{Kind: ArgReg, Value: 1},
			{Kind: ArgV128Const, Value: 2},
		},
	}
	if got := inst3.String(); got != "r3 = I8x16Shuffle r0 r1 v128#2" {
		t.Errorf("inst3.String() = %q, want %q", got, "r3 = I8x16Shuffle r0 r1 v128#2")
	}
}

func TestSIMDInstKindNames(t *testing.T) {
	simdKinds := []InstKind{
		InstV128Const,
		InstV128Load,
		InstV128Store,
		InstV128And,
		InstV128Or,
		InstV128Xor,
		InstI8x16Splat,
		InstI16x8Splat,
		InstI32x4Splat,
		InstI64x2Splat,
		InstI8x16Shuffle,
		InstI8x16Swizzle,
		InstI32x4Add,
		InstI32x4Sub,
		InstI32x4Mul,
		InstI8x16Bitmask,
		InstI8x16AllTrue,
		InstF32x4Add,
		InstF64x2Mul,
		InstI32x4TruncSatF32x4S,
		InstGlobalGet128,
		InstGlobalSet128,
	}

	for _, k := range simdKinds {
		s := k.String()
		if s == "" || len(s) > 4 && s[:5] == "Inst(" {
			t.Errorf("InstKind(%d).String() returned fallback %q", k, s)
		}
	}
}

package ir

import (
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/wasm"
)

func TestInstFormat(t *testing.T) {
	var st State
	st.Init()
	mod := st.NewModule("math")
	mod.Funcs = []CompiledFunc{
		{Name: "sin"},
		{Name: "cos"},
	}

	sym := NewSymbolID(0, 1) // math.cos
	inst := Inst{
		Kind: InstCallStatic,
		Dst:  Arg{Kind: ArgReg, Value: 2},
		Args: []Arg{
			{Kind: ArgSymbolID, Value: int64(sym)},
			{Kind: ArgIntConst, Value: 42},
		},
	}

	formattedWithState := inst.Format(&st)
	expectedWithState := "r2 = CallStatic cos 42"
	if formattedWithState != expectedWithState {
		t.Fatalf("expected %q, got %q", expectedWithState, formattedWithState)
	}

	formattedNilState := inst.Format(nil)
	expectedNilState := "r2 = CallStatic sym{0,1} 42"
	if formattedNilState != expectedNilState {
		t.Fatalf("expected %q, got %q", expectedNilState, formattedNilState)
	}
}

func TestFuncFormat(t *testing.T) {
	fn := Func{
		Out: &CompiledFunc{
			Name:       "collatz",
			Params:     []wasm.ValType{wasm.ValTypeI64},
			Results:    []wasm.ValType{wasm.ValTypeI64},
			FrameSlots: 4,
		},
		Code: []Inst{
			{Kind: InstI64Mov, Dst: Arg{Kind: ArgReg, Value: 1}, Args: []Arg{{Kind: ArgIntConst, Value: 0}}},
			NewCondJump(InstJumpLtEq, Arg{Kind: ArgBranch, Value: 5}, Arg{Kind: ArgReg, Value: 0}, Arg{Kind: ArgIntConst, Value: 1}, true),
			{Kind: InstI64DivU, Dst: Arg{Kind: ArgReg, Value: 0}, Args: []Arg{{Kind: ArgReg, Value: 0}, {Kind: ArgIntConst, Value: 2}}},
			{Kind: InstI64Add, Dst: Arg{Kind: ArgReg, Value: 1}, Args: []Arg{{Kind: ArgReg, Value: 1}, {Kind: ArgIntConst, Value: 1}}},
			{Kind: InstJump, Args: []Arg{{Kind: ArgBranch, Value: 1}}},
			{Kind: InstI64Ret, Args: []Arg{{Kind: ArgReg, Value: 1}}},
		},
	}

	output := fn.Format(nil)

	expectedSnippets := []string{
		"func $collatz(r0: i64) -> (i64)  [slots: 4, instructions: 6]",
		"  .L1:",
		"  .L5:",
		"    JumpLtEq.i64 .L5 r0 1",
		"    Jump .L1",
		"    I64Ret r1",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(output, snippet) {
			t.Errorf("output does not contain snippet %q\nFull output:\n%s", snippet, output)
		}
	}
}

func TestModuleFormat(t *testing.T) {
	mod := Module{
		Name: "test_mod",
		Funcs: []Func{
			{
				Out: &CompiledFunc{
					Name:       "add",
					Params:     []wasm.ValType{wasm.ValTypeI64, wasm.ValTypeI64},
					Results:    []wasm.ValType{wasm.ValTypeI64},
					FrameSlots: 2,
				},
				Code: []Inst{
					{Kind: InstI64Add, Dst: Arg{Kind: ArgReg, Value: 2}, Args: []Arg{{Kind: ArgReg, Value: 0}, {Kind: ArgReg, Value: 1}}},
					{Kind: InstI64Ret, Args: []Arg{{Kind: ArgReg, Value: 2}}},
				},
			},
		},
	}

	output := mod.Format(nil)

	expectedSnippets := []string{
		"Module: test_mod",
		"Functions (1):",
		"func $add(r0: i64, r1: i64) -> (i64)  [slots: 2, instructions: 2]",
		"    r2 = I64Add r0 r1",
		"    I64Ret r2",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(output, snippet) {
			t.Errorf("output does not contain snippet %q\nFull output:\n%s", snippet, output)
		}
	}
}

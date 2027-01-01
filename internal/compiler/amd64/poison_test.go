package amd64

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

// DebugPoisonClobbers must poison clobberable registers at function return, and must
// not change code at all when disabled.
func TestPoisonClobbersAtReturn(t *testing.T) {
	newFn := func() *ir.Func {
		return &ir.Func{
			Code: []ir.Inst{
				{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 7}}},
			},
			Out: &ir.CompiledFunc{Name: "seven", Results: []wasm.ValType{wasm.ValTypeI64}, FrameSlots: 1},
		}
	}
	var poison [8]byte
	binary.LittleEndian.PutUint64(poison[:], poisonGPR)

	plain, err := NewBackend().CompileFunc(newFn(), compiler.CompileContext{})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain.Code, poison[:]) {
		t.Fatal("poison constant emitted with DebugPoisonClobbers disabled")
	}

	opts := compiler.Options{DebugPoisonClobbers: true}
	poisoned, err := NewBackend().CompileFunc(newFn(), compiler.CompileContext{Options: opts})
	if err != nil {
		t.Fatal(err)
	}
	// RAX carries the result, so exactly RCX, RDX and R8-R11 are poisoned.
	if n := bytes.Count(poisoned.Code, poison[:]); n != 6 {
		t.Fatalf("poisoned %d GPRs at return, want 6", n)
	}
}

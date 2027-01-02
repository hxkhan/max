package amd64

import (
	"fmt"
	"testing"
)

func TestCmov(t *testing.T) {
	asm := NewAssembler()
	asm.CmovRegReg(false, CondL, RCX, RAX)
	asm.CmovRegReg(true, CondAE, RAX, RDX)
	asm.CmovRegReg(false, CondE, R9, R12)
	asm.CmovRegReg(true, CondE.Invert(), R9, RCX)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "0f4cc1" + "480f43d0" + "450f44e1" + "490f45c9"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

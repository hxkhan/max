package amd64

import (
	"fmt"
	"testing"
)

func TestOneOperandMul(t *testing.T) {
	asm := NewAssembler()
	asm.MullReg(RCX)
	asm.MulqReg(RCX)
	asm.MulqReg(R9)
	asm.ImullReg(RCX)
	asm.ImulqReg(RCX)
	asm.ImulqReg(R9)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "f7e1" + "48f7e1" + "49f7e1" + "f7e9" + "48f7e9" + "49f7e9"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

package amd64

import (
	"fmt"
	"testing"
)

// A memory operand based on RBP or R13 has no encoding without a displacement, so a zero
// displacement must still be emitted as a disp8.
func TestZeroDispOnRBPAndR13(t *testing.T) {
	asm := NewAssembler()
	asm.MovlMemReg(RBP, RAX, 0)
	asm.MovqMemReg(R13, RCX, 0)
	asm.MovqRegMem(RDX, RBP, 0)
	asm.MovlMemReg(RSI, RAX, 0) // other bases need none

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "8b4500" + "498b4d00" + "48895500" + "8b06"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

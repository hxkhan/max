package amd64

import (
	"fmt"
	"testing"
)

// Align pads to the boundary with multi-byte NOPs, sized once the code before it is
// final: a jump widened by relaxation moves it.
func TestAlign(t *testing.T) {
	asm := NewAssembler()
	asm.AddlRegReg(RAX, RCX) // 2 bytes
	asm.Align(16)            // 14 bytes of NOPs
	asm.Label(1)
	asm.SubqRegReg(RAX, RCX) // 3 bytes
	asm.Align(16)            // 13
	asm.Label(2)
	asm.Align(16) // nothing
	asm.Ud2()

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "01c1" + "6666660f1f8400000000000f1f00" + "4829c1" + "6666660f1f840000000000" + "6690" + "0f0b"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	for i, inst := range asm.pending {
		if inst.flags&flagPseudo != 0 && inst.imm == 1 && inst.size == 0 {
			if off := asm.OffsetOf(i); off%16 != 0 {
				t.Fatalf("label 1 at offset %d", off)
			}
		}
	}

	// A jump that relaxation widens shifts the padding after it.
	asm = NewAssembler()
	asm.Jmp(3) // 2 bytes until the target is too far, then 5
	asm.Align(16)
	asm.Label(4)
	for i := 0; i < 60; i++ {
		asm.AddlRegReg(RAX, RCX) // 120 bytes: the jump no longer fits in rel8
	}
	asm.Label(3)
	asm.Ud2()
	code := linkToBytes(asm)
	if code[0] != 0xE9 {
		t.Fatalf("the jump was not widened: %x", code[:5])
	}
	if len(code) != 5+11+120+2 {
		t.Fatalf("code is %d bytes, want %d", len(code), 5+11+120+2)
	}
}

package amd64

import (
	"bytes"
	"testing"
)

func assemble(a *Assembler) []byte {
	code := make([]byte, a.Link())
	a.Put(code)
	return code
}

func TestLeaqRipLabel(t *testing.T) {
	a := NewAssembler()
	a.LeaqRipLabel(1, RAX)
	a.Raw(0x90, 0x90, 0x90)
	a.Label(1)
	if got, want := assemble(a), []byte{0x48, 0x8d, 0x05, 3, 0, 0, 0, 0x90, 0x90, 0x90}; !bytes.Equal(got, want) {
		t.Errorf("lea rax, [rip+3] = % x, want % x", got, want)
	}

	// Extended register, and a label behind a jump that relaxation widens from rel8 to
	// rel32: the displacement must account for the final encoding.
	a = NewAssembler()
	a.LeaqRipLabel(1, R10)
	a.Jmp(2)
	for i := 0; i < 200; i++ {
		a.Raw(0x90)
	}
	a.Label(2)
	a.Label(1)
	code := assemble(a)
	if !bytes.Equal(code[:7], []byte{0x4c, 0x8d, 0x15, 205, 0, 0, 0}) {
		t.Errorf("lea r10, [rip+205] = % x", code[:7])
	}
	if code[7] != 0xe9 {
		t.Errorf("jump not widened to rel32: % x", code[7:12])
	}
}

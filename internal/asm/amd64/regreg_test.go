package amd64

import (
	"fmt"
	"testing"
)

func TestNewRegRegAndCmpInst(t *testing.T) {
	asm := NewAssembler()
	asm.AddlRegReg(RAX, RCX)
	asm.SubqRegReg(RAX, RCX)
	asm.SublRegReg(RAX, RCX)
	asm.MovlRegReg(RAX, RCX)
	asm.CmpqRegReg(RAX, RCX)
	asm.CmpqRegReg(R12, R13)
	asm.CmpqConstReg(1, RAX)
	asm.CmplConstReg(1, RAX)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "01c1" + "4829c1" + "29c1" + "89c1" + "483bc1" + "4d3be5" + "4883f801" + "83f801"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestSignExtendAndUd2(t *testing.T) {
	asm := NewAssembler()
	asm.MovsblRegReg(RAX, RCX)
	asm.MovsbqRegReg(RAX, RCX)
	asm.MovswlRegReg(RAX, RCX)
	asm.MovswqRegReg(RAX, RCX)
	asm.MovslqRegReg(RAX, RCX)
	asm.Ud2()

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "0fbec8" + "480fbec8" + "0fbfc8" + "480fbfc8" + "4863c8" + "0f0b"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestSIBEncoding(t *testing.T) {
	asm := NewAssembler()
	asm.LealSIBDispReg(RAX, RCX, RDX, 4, 0)
	asm.LeaqSIBDispReg(R12, R13, R15, 4, 0)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "8d1488" + "4f8d3cac"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// Byte operands in registers 4-7 need a REX prefix to mean SPL/BPL/SIL/DIL, not AH/CH/DH/BH.
func TestByteRegistersNeedRex(t *testing.T) {
	asm := NewAssembler()
	asm.SeteReg(RBP)
	asm.SeteReg(RCX)
	asm.MovbRegMem(RBP, RBX, 4)
	asm.MovbRegMem(RCX, RSI, 4) // RSI is the base here, not a byte operand
	asm.MovzblRegReg(RBP, RAX)
	asm.MovsbqRegReg(RBP, RAX)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "400f94c5" + "0f94c1" + "40886b04" + "884e04" + "400fb6c5" + "480fbec5"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestTestConst(t *testing.T) {
	asm := NewAssembler()
	asm.TestlConstReg(1, RAX)
	asm.TestlConstReg(0x80, RBP)
	asm.TestlConstReg(0xFF, R8)
	asm.TestlConstReg(0x100, R12)
	asm.TestlConstReg(0x80000000, RCX)
	asm.TestqConstReg(-2, R9)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "f6c001" + "40f6c580" + "41f6c0ff" + "41f7c400010000" + "f7c100000080" + "49f7c1feffffff"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestZeroIdioms(t *testing.T) {
	asm := NewAssembler()
	asm.TestqRegReg(RAX, RAX)
	asm.TestqRegReg(R12, R12)
	asm.TestlRegReg(R9, R9)
	asm.XorlRegReg(R13, R13)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "4885c0" + "4d85e4" + "4585c9" + "4531ed"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestConstOperandForms(t *testing.T) {
	asm := NewAssembler()
	asm.AndqConstReg(1, R9)
	asm.AndlConstReg(0x1000, RAX)
	asm.OrlConstReg(0x80, RDX)
	asm.XorqConstReg(-1, RAX)
	asm.ImulqConstRegReg(7, R8, R9)
	asm.ImullConstRegReg(1000, RAX, RCX)
	asm.LeaqSIBDispReg(R13, R13, RAX, 2, 0)

	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "4983e101" + "81e000100000" + "81ca80000000" + "4883f0ff" + "4d6bc807" + "69c8e8030000" + "4b8d446d00"
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

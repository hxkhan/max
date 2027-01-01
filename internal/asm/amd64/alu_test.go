package amd64

import (
	"fmt"
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

// TestAluEncodings decodes every form of every ALU operation, for both widths and all
// registers (RSP, RBP, R12 and R13 included, which need a SIB byte or a displacement as a
// memory base), and checks the operation, the operands and the immediate's size.
func TestAluEncodings(t *testing.T) {
	ops := map[AluOp]x86asm.Op{
		AluAdd: x86asm.ADD, AluOr: x86asm.OR, AluAnd: x86asm.AND,
		AluSub: x86asm.SUB, AluXor: x86asm.XOR, AluCmp: x86asm.CMP,
	}
	reg := func(r uint8, w64 bool) x86asm.Reg {
		if w64 {
			return x86asm.RAX + x86asm.Reg(r)
		}
		return x86asm.EAX + x86asm.Reg(r)
	}
	mem := func(base uint8, disp int32) x86asm.Mem {
		return x86asm.Mem{Base: x86asm.RAX + x86asm.Reg(base), Disp: int64(disp)}
	}
	disps := []int32{0, 8, -8, 1000}
	imms := []int64{0, 1, -1, 127, -128, 128, -129, 0x7fffffff, -0x80000000}

	check := func(name string, emit func(*Assembler), op x86asm.Op, want ...x86asm.Arg) {
		t.Helper()
		asm := NewAssembler()
		emit(asm)
		code := linkToBytes(asm)
		inst, err := x86asm.Decode(code, 64)
		if err != nil || inst.Len != len(code) {
			t.Fatalf("%s: % x does not decode as one instruction: %v", name, code, err)
		}
		if inst.Op != op {
			t.Fatalf("%s: % x is %v", name, code, inst)
		}
		for k, w := range want {
			got := inst.Args[k]
			if imm, ok := w.(x86asm.Imm); ok {
				// The immediate is sign-extended to the operand size; compare its low
				// 32 bits for a 32-bit operation.
				g, ok := got.(x86asm.Imm)
				if !ok || int32(g) != int32(imm) || (inst.DataSize == 64 && g != imm) {
					t.Fatalf("%s: % x is %v, want immediate %d", name, code, inst, int64(imm))
				}
				short := int64(int8(int32(imm))) == int64(int32(imm))
				if (code[opcodeAt(code)] == 0x83) != short {
					t.Fatalf("%s: % x does not use the shortest immediate", name, code)
				}
				continue
			}
			if m, ok := got.(x86asm.Mem); ok {
				m.Scale = 0 // set to 1 for a SIB byte without an index
				got = m
			}
			if got != w {
				t.Fatalf("%s: % x is %v, want operand %d = %v", name, code, inst, k, w)
			}
		}
	}

	for op, xop := range ops {
		for _, w64 := range []bool{false, true} {
			for r := uint8(0); r < 16; r++ {
				s := (r + 3) % 16
				check(fmt.Sprintf("AluRegReg(%d, %t, %d, %d)", op, w64, s, r),
					func(a *Assembler) { a.AluRegReg(op, w64, s, r) }, xop, reg(r, w64), reg(s, w64))
				for _, d := range disps {
					check(fmt.Sprintf("AluMemReg(%d, %t, %d, %d, %d)", op, w64, r, s, d),
						func(a *Assembler) { a.AluMemReg(op, w64, r, s, d) }, xop, reg(s, w64), mem(r, d))
				}
				for _, v := range imms {
					check(fmt.Sprintf("AluConstReg(%d, %t, %d, %d)", op, w64, v, r),
						func(a *Assembler) { a.AluConstReg(op, w64, v, r) }, xop, reg(r, w64), x86asm.Imm(v))
					check(fmt.Sprintf("AluConstMem(%d, %t, %d, %d, 8)", op, w64, v, r),
						func(a *Assembler) { a.AluConstMem(op, w64, v, r, 8) }, xop, mem(r, 8), x86asm.Imm(v))
				}
			}
		}
	}
}

// opcodeAt returns the index of the opcode byte, after any REX prefix.
func opcodeAt(code []byte) int {
	if code[0]&0xF0 == 0x40 {
		return 1
	}
	return 0
}

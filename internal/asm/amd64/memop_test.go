package amd64

import (
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

// TestMemOps decodes every load and store, for registers and addresses that take each
// form of the encoding, and checks the instruction, the register and the memory operand.
func TestMemOps(t *testing.T) {
	gp32 := func(r uint8) x86asm.Reg { return x86asm.EAX + x86asm.Reg(r) }
	gp64 := func(r uint8) x86asm.Reg { return x86asm.RAX + x86asm.Reg(r) }
	xmm := func(r uint8) x86asm.Reg { return x86asm.X0 + x86asm.Reg(r) }
	gp16 := func(r uint8) x86asm.Reg { return x86asm.AX + x86asm.Reg(r) }
	gp8 := func(r uint8) x86asm.Reg {
		switch {
		case r < 4:
			return x86asm.AL + x86asm.Reg(r)
		case r < 8:
			return x86asm.SPB + x86asm.Reg(r-4)
		}
		return x86asm.R8B + x86asm.Reg(r-8)
	}
	type form struct {
		op   x86asm.Op
		reg  func(uint8) x86asm.Reg
		size int
	}
	forms := [numMemOps]struct{ load, store form }{
		Mem32:    {form{x86asm.MOV, gp32, 4}, form{x86asm.MOV, gp32, 4}},
		Mem64:    {form{x86asm.MOV, gp64, 8}, form{x86asm.MOV, gp64, 8}},
		Mem8U:    {form{x86asm.MOVZX, gp32, 1}, form{x86asm.MOV, gp8, 1}},
		Mem16U:   {form{x86asm.MOVZX, gp32, 2}, form{x86asm.MOV, gp16, 2}},
		Mem8S32:  {form{x86asm.MOVSX, gp32, 1}, form{x86asm.MOV, gp8, 1}},
		Mem8S64:  {form{x86asm.MOVSX, gp64, 1}, form{x86asm.MOV, gp8, 1}},
		Mem16S32: {form{x86asm.MOVSX, gp32, 2}, form{x86asm.MOV, gp16, 2}},
		Mem16S64: {form{x86asm.MOVSX, gp64, 2}, form{x86asm.MOV, gp16, 2}},
		Mem32S64: {form{x86asm.MOVSXD, gp64, 4}, form{x86asm.MOV, gp32, 4}},
		MemF32:   {form{x86asm.MOVSS, xmm, 4}, form{x86asm.MOVSS, xmm, 4}},
		MemF64:   {form{x86asm.MOVSD_XMM, xmm, 8}, form{x86asm.MOVSD_XMM, xmm, 8}},
		MemV128:  {form{x86asm.MOVDQU, xmm, 16}, form{x86asm.MOVDQU, xmm, 16}},
	}
	var mems []Mem
	for _, base := range []uint8{RAX, RBX, RBP, RSI, R12, R13, R15} {
		for _, disp := range []int32{0, 8, -8, 0x12345} {
			mems = append(mems, Mem{Base: base, Disp: disp})
			for _, index := range []uint8{RAX, RBP, R9, R12, R13} {
				mems = append(mems, Mem{Base: base, Index: index, Indexed: true, Disp: disp})
			}
		}
	}
	for op := range numMemOps {
		for _, m := range mems {
			for reg := uint8(0); reg < 16; reg++ {
				for _, store := range []bool{false, true} {
					asm := NewAssembler()
					f := forms[op].load
					if store {
						f = forms[op].store
						asm.Store(op, reg, m)
					} else {
						asm.Load(op, m, reg)
					}
					code := linkToBytes(asm)
					inst, err := x86asm.Decode(code, 64)
					if err != nil || inst.Len != len(code) {
						t.Fatalf("op %d %+v reg %d store %t: % x does not decode as one instruction: %v", op, m, reg, store, code, err)
					}
					gotReg, gotMem := inst.Args[0], inst.Args[1]
					if store {
						gotReg, gotMem = gotMem, gotReg
					}
					want := x86asm.Mem{Base: gp64(m.Base), Disp: int64(m.Disp)}
					if m.Indexed {
						want.Index, want.Scale = gp64(m.Index), 1
					}
					got, ok := gotMem.(x86asm.Mem)
					if ok && got.Index == 0 {
						got.Scale = 0
					}
					if !ok || inst.Op != f.op || gotReg != f.reg(reg) || got != want || inst.MemBytes != f.size {
						t.Fatalf("op %d %+v reg %d store %t: % x is %v (%d bytes)", op, m, reg, store, code, inst, inst.MemBytes)
					}
				}
			}
		}
	}
}

func TestPinsrwMem(t *testing.T) {
	asm := NewAssembler()
	asm.PinsrwMem(Mem{Base: RAX}, XMM0)
	code := linkToBytes(asm)
	inst, err := x86asm.Decode(code, 64)
	if err != nil || inst.Len != len(code) || inst.Op != x86asm.PINSRW || inst.Args[0] != x86asm.X0 ||
		inst.Args[1] != (x86asm.Mem{Base: x86asm.RAX}) || inst.Args[2] != x86asm.Imm(0) {
		t.Fatalf("% x is %v (%v)", code, inst, err)
	}
}

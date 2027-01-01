package amd64

import (
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
)

// intBinOp is a two-operand integer operation, "target op= src" on x86.
type intBinOp struct {
	alu         amd64.AluOp // the operation, unless mul
	mul         bool        // imul, which has no ALU encoding or in-place memory form
	commutative bool
}

var (
	opAdd = intBinOp{alu: amd64.AluAdd, commutative: true}
	opSub = intBinOp{alu: amd64.AluSub}
	opAnd = intBinOp{alu: amd64.AluAnd, commutative: true}
	opOr  = intBinOp{alu: amd64.AluOr, commutative: true}
	opXor = intBinOp{alu: amd64.AluXor, commutative: true}
	opMul = intBinOp{mul: true, commutative: true}
)

// emitIntBinary emits dst = a1 op a2 as a 32- or 64-bit operation. currentRax is the
// virtual register whose value RAX holds (-1 for none; see CompileFunc).
//
// The result is computed in dst's register when it has one, otherwise in RAX, which is
// then stored to dst and forwarded to the next instruction. An operand already in the
// target register is applied in place, and so is a constant to a dst in memory that is
// also a1.
func (b *Backend) emitIntBinary(op intBinOp, w64 bool, a1, a2, dst ir.Arg, currentRax int32) {
	if op.commutative && a1.Kind == ir.ArgIntConst && a2.Kind != ir.ArgIntConst {
		a1, a2 = a2, a1
	}

	if target, ok := b.ra.GetPhys(dst); ok {
		a1Phys, a1InReg := b.ra.GetPhys(a1)
		a2Phys, a2InReg := b.ra.GetPhys(a2)
		switch {
		case a1InReg && a1Phys == target:
			b.intOpInto(op, w64, a2, target)
		case a2InReg && a2Phys == target && op.commutative:
			b.intOpInto(op, w64, a1, target)
		case a2InReg && a2Phys == target:
			// Loading a1 into target would overwrite a2: compute in RAX.
			b.loadInt(w64, a1, amd64.RAX)
			b.intOpReg(op, w64, target, amd64.RAX)
			b.movRegReg(w64, amd64.RAX, target)
		case b.leaInto(op, w64, a1, a2, target):
		default:
			b.loadInt(w64, a1, target)
			b.intOpInto(op, w64, a2, target)
		}
		return
	}

	if a1 == dst && a2.Kind == ir.ArgIntConst && !op.mul {
		if alu, v, ok := aluImm(op.alu, w64, a2.Value); ok {
			b.asm.AluConstMem(alu, w64, v, amd64.RSI, regDisp(dst))
			return
		}
	}
	inRax := func(x ir.Arg) bool { return x.Kind == ir.ArgReg && int32(x.Value) == currentRax }
	if op.commutative && inRax(a2) && !inRax(a1) {
		a1, a2 = a2, a1
	}
	if !inRax(a1) {
		b.loadInt(w64, a1, amd64.RAX)
	}
	b.intOpInto(op, w64, a2, amd64.RAX)
	b.storeInt(w64, amd64.RAX, dst)
	b.setRaxReg(int32(dst.Value), w64)
}

// intOpInto emits target op= src for an operand in a register, a stack slot or a
// constant. A constant without an immediate form goes through RCX.
func (b *Backend) intOpInto(op intBinOp, w64 bool, src ir.Arg, target uint8) {
	if phys, ok := b.ra.GetPhys(src); ok {
		b.intOpReg(op, w64, phys, target)
		return
	}
	if src.Kind != ir.ArgIntConst {
		disp := regDisp(src)
		switch {
		case !op.mul:
			b.asm.AluMemReg(op.alu, w64, amd64.RSI, target, disp)
		case w64:
			b.asm.ImulqMemReg(amd64.RSI, target, disp)
		default:
			b.asm.ImullMemReg(amd64.RSI, target, disp)
		}
		return
	}
	if !op.mul {
		if alu, v, ok := aluImm(op.alu, w64, src.Value); ok {
			b.asm.AluConstReg(alu, w64, v, target)
			return
		}
	}
	if w64 {
		b.asm.MovqConstReg(src.Value, amd64.RCX)
	} else {
		b.asm.MovlConstReg(src.Value, amd64.RCX)
	}
	b.intOpReg(op, w64, amd64.RCX, target)
}

// aluImm returns the operation and immediate that compute op with the constant v: a
// subtraction becomes the addition of -v. ok is false when a 64-bit v does not fit in
// a sign-extended 32-bit immediate.
func aluImm(op amd64.AluOp, w64 bool, v int64) (_ amd64.AluOp, imm int64, ok bool) {
	if op == amd64.AluSub && (!w64 || fits32bit(-v)) {
		op, v = amd64.AluAdd, -v
	}
	return op, v, !w64 || fits32bit(v)
}

// intOpReg emits target op= src for a register src.
func (b *Backend) intOpReg(op intBinOp, w64 bool, src, target uint8) {
	switch {
	case !op.mul:
		b.asm.AluRegReg(op.alu, w64, src, target)
	case w64:
		b.asm.ImulqRegReg(src, target)
	default:
		b.asm.ImullRegReg(src, target)
	}
}

// leaInto computes an addition or subtraction into target with one lea, when target is
// not an operand's register: x+c, x-c and x+y for x and y in registers.
func (b *Backend) leaInto(op intBinOp, w64 bool, a1, a2 ir.Arg, target uint8) bool {
	if op.mul || (op.alu != amd64.AluAdd && op.alu != amd64.AluSub) {
		return false
	}
	a1Phys, a1InReg := b.ra.GetPhys(a1)
	if !a1InReg {
		return false
	}
	if a2.Kind == ir.ArgIntConst {
		v := a2.Value
		if op.alu == amd64.AluSub {
			v = -v
		}
		if !fits32bit(v) {
			return false
		}
		if w64 {
			b.asm.LeaqMemReg(a1Phys, target, int32(v))
		} else {
			b.asm.LealMemReg(a1Phys, target, int32(v))
		}
		return true
	}
	a2Phys, a2InReg := b.ra.GetPhys(a2)
	if !a2InReg || op.alu != amd64.AluAdd {
		return false
	}
	if w64 {
		b.asm.LeaqSIBDispReg(a1Phys, a2Phys, target, 1, 0)
	} else {
		b.asm.LealSIBDispReg(a1Phys, a2Phys, target, 1, 0)
	}
	return true
}

func (b *Backend) loadInt(w64 bool, arg ir.Arg, reg uint8) {
	if w64 {
		b.loadReg64(arg, reg)
	} else {
		b.loadReg32(arg, reg)
	}
}

func (b *Backend) storeInt(w64 bool, reg uint8, dst ir.Arg) {
	if w64 {
		b.storeReg64(reg, dst)
	} else {
		b.storeReg32(reg, dst)
	}
}

func (b *Backend) movRegReg(w64 bool, src, dst uint8) {
	if w64 {
		b.asm.MovqRegReg(src, dst)
	} else {
		b.asm.MovlRegReg(src, dst)
	}
}

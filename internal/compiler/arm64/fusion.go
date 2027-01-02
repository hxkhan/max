package arm64

import (
	"math/bits"

	"github.com/hxkhan/max/internal/asm/arm64"
	"github.com/hxkhan/max/internal/ir"
)

// Pairs of IR instructions emitted as one machine instruction, or as one and its branch
// (see regalloc.FindPairs). Most arm64 instructions take their second operand shifted,
// and some add.

// shiftOf returns the shift or rotation by a constant that inst is.
func shiftOf(inst *ir.Inst) (sh arm64.Shift, n uint8, is64, ok bool) {
	switch inst.Kind {
	case ir.InstI32Shl, ir.InstI64Shl:
		sh = arm64.LSL
	case ir.InstI32ShrU, ir.InstI64ShrU:
		sh = arm64.LSR
	case ir.InstI32ShrS, ir.InstI64ShrS:
		sh = arm64.ASR
	case ir.InstI32Rotl, ir.InstI64Rotl, ir.InstI32Rotr, ir.InstI64Rotr:
		sh = arm64.ROR
	default:
		return 0, 0, false, false
	}
	switch inst.Kind {
	case ir.InstI64Shl, ir.InstI64ShrU, ir.InstI64ShrS, ir.InstI64Rotl, ir.InstI64Rotr:
		is64 = true
	}
	if inst.Args[1].Kind != ir.ArgIntConst {
		return 0, 0, false, false
	}
	w := regWidth(is64)
	n = uint8(inst.Args[1].Value) & (w - 1)
	if inst.Kind == ir.InstI32Rotl || inst.Kind == ir.InstI64Rotl {
		n = (w - n) & (w - 1)
	}
	return sh, n, is64, true
}

func regWidth(is64 bool) uint8 {
	if is64 {
		return 64
	}
	return 32
}

// otherArg returns the operand of inst, which has two, that is not r, and whether r is
// the second.
func otherArg(inst *ir.Inst, r ir.Arg) (other ir.Arg, second bool) {
	if inst.Args[0] == r {
		return inst.Args[1], false
	}
	return inst.Args[0], true
}

// fieldOf returns the width of the field that inst, an and with a constant of low ones,
// keeps of r, a value shifted right by n, when no bit of the field is a copy of the sign
// (sh ASR).
func fieldOf(inst *ir.Inst, r ir.Arg, sh arm64.Shift, n uint8, is64 bool) (width uint8, ok bool) {
	c, _ := otherArg(inst, r)
	if c.Kind != ir.ArgIntConst || (sh != arm64.LSR && sh != arm64.ASR) {
		return 0, false
	}
	mask, w := uint64(c.Value), regWidth(is64)
	if !is64 {
		mask = uint64(uint32(mask))
	}
	width = uint8(bits.OnesCount64(mask))
	if mask == 0 || mask&(mask+1) != 0 || (sh == arm64.ASR && n+width > w) {
		return 0, false
	}
	return min(width, w-n), true
}

// fusable reports whether assemblePair can emit first and second as one:
//
//   - a shift or rotation by a constant and the addition, subtraction or logical
//     operation that reads its result, where the instruction shifts that operand;
//   - a shift right and the and that keeps a field of its result;
//   - a multiplication and the addition of its result, or its subtraction from a value;
//   - an and whose result is only compared with zero.
//
// Another operand that is a constant is left alone, but for the field's: as an immediate
// it costs nothing, and here it would take a register.
func fusable(first, second *ir.Inst) bool {
	switch first.Kind {
	case ir.InstI32And, ir.InstI64And:
		return second.ComparesWithZero(first.Dst, first.Kind == ir.InstI64And)
	}
	is64 := first.Kind == ir.InstI64Mul
	mul := is64 || first.Kind == ir.InstI32Mul
	var sh arm64.Shift
	var n uint8
	if !mul {
		var ok bool
		if sh, n, is64, ok = shiftOf(first); !ok {
			return false
		}
	}
	add, sub, and, or, xor := ir.InstI32Add, ir.InstI32Sub, ir.InstI32And, ir.InstI32Or, ir.InstI32Xor
	if is64 {
		add, sub, and, or, xor = ir.InstI64Add, ir.InstI64Sub, ir.InstI64And, ir.InstI64Or, ir.InstI64Xor
	}
	switch second.Kind {
	case add, sub:
		if !mul && sh == arm64.ROR {
			return false
		}
	case and, or, xor:
		if mul {
			return false
		}
	default:
		return false
	}
	other, isSecond := otherArg(second, first.Dst)
	if isConst(other) {
		if second.Kind != and {
			return false
		}
		_, ok := fieldOf(second, first.Dst, sh, n, is64)
		return ok
	}
	return second.Kind != sub || isSecond
}

// assemblePair emits the fused pair at code[i] and code[i+1] (see fusable).
func (b *Backend) assemblePair(i int) {
	a := b.asm
	first, second := &b.fn.Code[i], &b.fn.Code[i+1]
	if first.Kind == ir.InstI32And || first.Kind == ir.InstI64And {
		b.assembleBitTest(i, first, second)
		return
	}
	dst := second.Dst
	other, _ := otherArg(second, first.Dst)
	isSub := second.Kind == ir.InstI32Sub || second.Kind == ir.InstI64Sub

	if first.Kind == ir.InstI32Mul || first.Kind == ir.InstI64Mul {
		is64 := first.Kind == ir.InstI64Mul
		rn := b.useInt(first.Args[0], is64, tmpA)
		rm := b.useInt(first.Args[1], is64, tmpB)
		ra := b.useInt(other, is64, tmpC)
		d := b.dstInt(dst, regRet)
		if isSub {
			a.Msub(is64, d, rn, rm, ra)
		} else {
			a.Madd(is64, d, rn, rm, ra)
		}
		b.putInt(dst, d, is64)
		return
	}

	sh, n, is64, _ := shiftOf(first)
	rm := b.useInt(first.Args[0], is64, tmpA)
	if isConst(other) {
		width, _ := fieldOf(second, first.Dst, sh, n, is64)
		d := b.dstInt(dst, regRet)
		a.Ubfm(is64, d, rm, n, n+width-1)
		b.putInt(dst, d, is64)
		return
	}
	rn := b.useInt(other, is64, tmpB)
	d := b.dstInt(dst, regRet)
	switch second.Kind {
	case ir.InstI32Add, ir.InstI64Add:
		a.AddShifted(is64, d, rn, rm, sh, n)
	case ir.InstI32Sub, ir.InstI64Sub:
		a.SubShifted(is64, d, rn, rm, sh, n)
	case ir.InstI32And, ir.InstI64And:
		a.LogicReg(arm64.AndReg, is64, d, rn, rm, sh, n)
	case ir.InstI32Or, ir.InstI64Or:
		a.LogicReg(arm64.OrrReg, is64, d, rn, rm, sh, n)
	default:
		a.LogicReg(arm64.EorReg, is64, d, rn, rm, sh, n)
	}
	b.putInt(dst, d, is64)
}

// testReach is how many IR instructions away the target of a test-bit branch, which
// reaches 32 KiB, may be. The IR's instructions take about 8 bytes on average; where
// that guess is wrong, CompileFunc compiles the function again without them.
const testReach = 1000

// assembleBitTest emits and, whose result is only compared with zero, and the
// conditional jump or Set that compares it, cond, which is at code[i+1].
func (b *Backend) assembleBitTest(i int, and, cond *ir.Inst) {
	a := b.asm
	is64 := and.Kind == ir.InstI64And
	x, y := and.Args[0], and.Args[1]
	if isConst(x) {
		x, y = y, x
	}
	rn := b.useInt(x, is64, tmpA)
	nonzero := cond.Kind == ir.InstJumpNotEqual || cond.Kind == ir.InstSetNe

	mask := uint64(0)
	if isConst(y) {
		mask = uint64(y.Value)
		if !is64 {
			mask = uint64(uint32(mask))
		}
	}
	if mask != 0 && mask&(mask-1) == 0 {
		bit := uint8(bits.TrailingZeros64(mask))
		if cond.Kind == ir.InstSetNe {
			d := b.dstInt(cond.Dst, regRet)
			a.Ubfm(is64, d, rn, bit, bit)
			b.putInt(cond.Dst, d, false)
			return
		}
		if cond.Kind.IsCondJump() {
			target := cond.Args[0].Value
			if b.farJumps {
				skip := b.nextLabel()
				a.TestBranch(rn, bit, !nonzero, skip)
				a.B(target)
				a.Label(skip)
				return
			}
			if d := target - int64(i); !b.farTests && d < testReach && d > -testReach {
				a.TestBranch(rn, bit, nonzero, target)
				return
			}
		}
	}

	if mask == 0 || !a.LogicImm(arm64.AndsImm, is64, arm64.ZR, rn, mask) {
		a.Tst(is64, rn, b.useInt(y, is64, tmpB))
	}
	if cond.Kind.IsSelect() {
		b.assembleSelect(i+1, *cond)
		return
	}
	cc := arm64.EQ
	if nonzero {
		cc = arm64.NE
	}
	if cond.Kind.IsCondJump() {
		b.jcc(cc, cond.Args[0].Value)
		return
	}
	d := b.dstInt(cond.Dst, regRet)
	a.Cset(d, cc)
	b.putInt(cond.Dst, d, false)
}

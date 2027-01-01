package amd64

import (
	"github.com/hxkhan/max/internal/compiler/divmagic"
	"math"
	"math/bits"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
)

// raxHoldsSlot reports whether RAX still holds the value of the slot arg, as the
// previous instruction left it (see setRaxReg), w64 bits wide: nothing has been emitted
// for this instruction yet, so a load of arg into RAX is unneeded. The emitters that
// compute their result in RAX and store it to a slot leave it there, and the next
// instruction often begins by loading the same slot into RAX.
func (b *Backend) raxHoldsSlot(arg ir.Arg, w64 bool) bool {
	return arg.Kind == ir.ArgReg && int32(arg.Value) == b.raxHolds && b.raxHolds64 == w64 &&
		b.asm.PendingLen() == b.instStartLen
}

func (b *Backend) loadReg64(arg ir.Arg, targetReg uint8) {
	if phys, ok := b.ra.GetPhys(arg); ok {
		if phys != targetReg {
			b.asm.MovqRegReg(phys, targetReg)
		}
		return
	}
	if xmmPhys, ok := b.ra.GetFloatPhys(arg); ok {
		b.asm.MovqXmmReg(xmmPhys, targetReg)
		return
	}
	if arg.Kind == ir.ArgReg {
		if targetReg == amd64.RAX && b.raxHoldsSlot(arg, true) {
			return
		}
		b.asm.MovqMemReg(amd64.RSI, targetReg, regDisp(arg))
	} else if arg.Value == 0 {
		b.asm.XorlRegReg(targetReg, targetReg)
	} else if !fits32bit(arg.Value) {
		b.asm.MovqConst64Reg(arg.Value, targetReg)
	} else {
		b.asm.MovqConstReg(arg.Value, targetReg)
	}
}

func (b *Backend) loadReg32(arg ir.Arg, targetReg uint8) {
	if phys, ok := b.ra.GetPhys(arg); ok {
		if phys != targetReg {
			b.asm.MovlRegReg(phys, targetReg)
		}
		return
	}
	if xmmPhys, ok := b.ra.GetFloatPhys(arg); ok {
		b.asm.MovdXmmReg(xmmPhys, targetReg)
		return
	}
	if arg.Kind == ir.ArgReg {
		if targetReg == amd64.RAX && b.raxHoldsSlot(arg, false) {
			return
		}
		b.asm.MovlMemReg(amd64.RSI, targetReg, regDisp(arg))
	} else if int32(arg.Value) == 0 {
		b.asm.XorlRegReg(targetReg, targetReg)
	} else {
		b.asm.MovlConstReg(arg.Value, targetReg)
	}
}

func (b *Backend) storeReg64(srcReg uint8, dst ir.Arg) {
	if phys, ok := b.ra.GetPhys(dst); ok {
		if phys != srcReg {
			b.asm.MovqRegReg(srcReg, phys)
		}
		return
	}
	if xmmPhys, ok := b.ra.GetFloatPhys(dst); ok {
		b.asm.MovqRegXmm(srcReg, xmmPhys)
		return
	}
	b.asm.MovqRegMem(srcReg, amd64.RSI, regDisp(dst))
}

func (b *Backend) storeReg32(srcReg uint8, dst ir.Arg) {
	if phys, ok := b.ra.GetPhys(dst); ok {
		if phys != srcReg {
			b.asm.MovlRegReg(srcReg, phys)
		}
		return
	}
	if xmmPhys, ok := b.ra.GetFloatPhys(dst); ok {
		b.asm.MovdRegXmm(srcReg, xmmPhys)
		return
	}
	b.asm.MovlRegMem(srcReg, amd64.RSI, regDisp(dst))
}

func (b *Backend) assembleIntMov(inst ir.Inst, a1, dst ir.Arg) {
	a := b.asm
	if inst.Kind == ir.InstI64Mov {
		dstPhys, dstPromoted := b.ra.GetPhys(dst)
		srcPhys, srcPromoted := b.ra.GetPhys(a1)

		if dstPromoted && srcPromoted {
			if dstPhys != srcPhys {
				a.MovqRegReg(srcPhys, dstPhys)
			}
			return
		}
		if dstPromoted {
			b.loadReg64(a1, dstPhys)
			return
		}
		if srcPromoted {
			b.storeReg64(srcPhys, dst)
			return
		}

		dstXmm, dstXmmPromoted := b.ra.GetFloatPhys(dst)
		srcXmm, srcXmmPromoted := b.ra.GetFloatPhys(a1)
		if dstXmmPromoted && srcXmmPromoted {
			if dstXmm != srcXmm {
				a.MovapsRegReg(srcXmm, dstXmm)
			}
			return
		}
		if dstXmmPromoted {
			b.loadFloat64(a1, dstXmm)
			return
		}
		if srcXmmPromoted {
			b.storeFloat64(srcXmm, dst)
			return
		}

		switch a1.Kind {
		case ir.ArgReg:
			if !b.opts.DisableIdentityMoveElim && dst == a1 {
				return
			}
			a.MovqMemReg(amd64.RSI, amd64.RAX, scalarDisp(a1))
			a.MovqRegMem(amd64.RAX, amd64.RSI, scalarDisp(dst))
			b.setRaxReg(int32(dst.Value), true)
		case ir.ArgIntConst, ir.ArgDoubleConst:
			if !fits32bit(a1.Value) {
				a.MovqConst64Reg(a1.Value, amd64.RAX)
				a.MovqRegMem(amd64.RAX, amd64.RSI, scalarDisp(dst))
			} else {
				a.MovqConst32Mem(int32(a1.Value), amd64.RSI, scalarDisp(dst))
			}
		default:
			panic(unsupported(inst))
		}
		return
	}

	// InstI32Mov
	dstPhys, dstPromoted := b.ra.GetPhys(dst)
	srcPhys, srcPromoted := b.ra.GetPhys(a1)

	if dstPromoted && srcPromoted {
		if dstPhys != srcPhys {
			a.MovlRegReg(srcPhys, dstPhys)
		}
		return
	}
	if dstPromoted {
		b.loadReg32(a1, dstPhys)
		return
	}
	if srcPromoted {
		b.storeReg32(srcPhys, dst)
		return
	}

	dstXmm, dstXmmPromoted := b.ra.GetFloatPhys(dst)
	srcXmm, srcXmmPromoted := b.ra.GetFloatPhys(a1)
	if dstXmmPromoted && srcXmmPromoted {
		if dstXmm != srcXmm {
			a.MovapsRegReg(srcXmm, dstXmm)
		}
		return
	}
	if dstXmmPromoted {
		b.loadFloat32(a1, dstXmm)
		return
	}
	if srcXmmPromoted {
		b.storeFloat32(srcXmm, dst)
		return
	}

	switch a1.Kind {
	case ir.ArgReg:
		if !b.opts.DisableIdentityMoveElim && dst == a1 {
			return
		}
		a.MovlMemReg(amd64.RSI, amd64.RAX, regDisp(a1))
		a.MovlRegMem(amd64.RAX, amd64.RSI, regDisp(dst))
		b.setRaxReg(int32(dst.Value), false)
	case ir.ArgIntConst, ir.ArgFloatConst:
		a.MovlConstMem(a1.Value, amd64.RSI, regDisp(dst))
	default:
		panic(unsupported(inst))
	}
}

func (b *Backend) assembleIntNeg(inst ir.Inst, a1, dst ir.Arg) {
	a := b.asm
	if inst.Kind == ir.InstI32Neg {
		if phys, ok := b.ra.GetPhys(dst); ok {
			if a1Phys, a1Ok := b.ra.GetPhys(a1); a1Ok && a1Phys == phys {
				a.NeglReg(phys)
			} else {
				b.loadReg32(a1, phys)
				a.NeglReg(phys)
			}
		} else if a1 == dst {
			a.NeglMem(amd64.RSI, regDisp(a1))
		} else {
			b.loadReg32(a1, amd64.RAX)
			a.NeglReg(amd64.RAX)
			b.storeReg32(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), false)
		}
		return
	}

	// InstI64Neg
	if phys, ok := b.ra.GetPhys(dst); ok {
		if a1Phys, a1Ok := b.ra.GetPhys(a1); a1Ok && a1Phys == phys {
			a.NegqReg(phys)
		} else {
			b.loadReg64(a1, phys)
			a.NegqReg(phys)
		}
	} else if a1 == dst {
		a.NegqMem(amd64.RSI, regDisp(a1))
	} else {
		b.loadReg64(a1, amd64.RAX)
		a.NegqReg(amd64.RAX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)
	}
}

// assembleIntCmp sets the condition flags by comparing a1 with a2 as 32- or 64-bit
// integers. a1 is compared from its register, or from RAX; a2 from its register, as an
// immediate, from its slot or, for a 64-bit constant without an immediate form, from RCX.
func (b *Backend) assembleIntCmp(w64 bool, a1, a2 ir.Arg) {
	x, ok := b.ra.GetPhys(a1)
	if !ok {
		x = amd64.RAX
		b.loadInt(w64, a1, x)
	}
	_, a2InXmm := b.ra.GetFloatPhys(a2)
	switch y, a2InReg := b.ra.GetPhys(a2); {
	case a2InReg:
		b.cmpRegReg(w64, x, y)
	case a2.Kind == ir.ArgIntConst && (!w64 || fits32bit(a2.Value)):
		b.cmpConstReg(w64, a2.Value, x)
	case a2.Kind == ir.ArgReg && !a2InXmm:
		if w64 {
			b.asm.CmpqRegMem(x, amd64.RSI, regDisp(a2))
		} else {
			b.asm.CmplRegMem(x, amd64.RSI, regDisp(a2))
		}
	default:
		b.loadInt(w64, a2, amd64.RCX)
		b.cmpRegReg(w64, x, amd64.RCX)
	}
}

func (b *Backend) cmpRegReg(w64 bool, x, y uint8) {
	if w64 {
		b.asm.CmpqRegReg(x, y)
	} else {
		b.asm.CmplRegReg(x, y)
	}
}

// cmpConstReg compares reg with v. Comparing with zero uses test, which sets the flags
// the same way (CF and OF clear) in fewer bytes. A 64-bit v must fit in 32 bits.
func (b *Backend) cmpConstReg(w64 bool, v int64, reg uint8) {
	switch {
	case !w64 && int32(v) == 0:
		b.asm.TestlRegReg(reg, reg)
	case !w64:
		b.asm.CmplConstReg(v, reg)
	case v == 0:
		b.asm.TestqRegReg(reg, reg)
	default:
		b.asm.CmpqConstReg(v, reg)
	}
}

// constOp is an integer operation with a constant operand that intConstOp emits.
type constOp uint8

const (
	constMul constOp = iota
	constShrU
)

// constOperand returns the register operand x and constant v of an operation on a1 and
// a2 (either order when commutative) whose constant fits an immediate, sign-extended to
// 64 bits for 64-bit operations.
func constOperand(is64, commutative bool, a1, a2 ir.Arg) (x ir.Arg, v int64, ok bool) {
	if commutative && a1.Kind == ir.ArgIntConst {
		a1, a2 = a2, a1
	}
	if a1.Kind == ir.ArgIntConst || a2.Kind != ir.ArgIntConst {
		return ir.Arg{}, 0, false
	}
	if !is64 {
		return a1, int64(int32(a2.Value)), true
	}
	return a1, a2.Value, fits32bit(a2.Value)
}

// intConstOp computes dst = x op v in dst's register, or in RAX when dst has none, with v
// as an immediate. Multiplications by 0, 1, 2^k, 3, 5 and 9 become xor, mov, shl and lea.
func (b *Backend) intConstOp(op constOp, is64 bool, x ir.Arg, v int64, dst ir.Arg) {
	a := b.asm
	target := uint8(amd64.RAX)
	if phys, ok := b.ra.GetPhys(dst); ok {
		target = phys
	}
	load := func() {
		if is64 {
			b.loadReg64(x, target)
		} else {
			b.loadReg32(x, target)
		}
	}
	// src is x's register, or target once x is loaded into it.
	src := func() uint8 {
		if phys, ok := b.ra.GetPhys(x); ok {
			return phys
		}
		load()
		return target
	}

	switch op {
	case constMul:
		switch {
		case v == 0:
			a.XorlRegReg(target, target)
		case v == 1:
			load()
		case v > 0 && v&(v-1) == 0:
			load()
			if is64 {
				a.ShlqConstReg(int8(bits.TrailingZeros64(uint64(v))), target)
			} else {
				a.ShllConstReg(int8(bits.TrailingZeros64(uint64(v))), target)
			}
		case v == 3 || v == 5 || v == 9:
			r := src()
			if is64 {
				a.LeaqSIBDispReg(r, r, target, byte(v-1), 0)
			} else {
				a.LealSIBDispReg(r, r, target, byte(v-1), 0)
			}
		default:
			r := src()
			if is64 {
				a.ImulqConstRegReg(v, r, target)
			} else {
				a.ImullConstRegReg(v, r, target)
			}
		}
	case constShrU:
		load()
		if v == 0 {
			break
		}
		if is64 {
			a.ShrqConstReg(int8(v), target)
		} else {
			a.ShrlConstReg(int8(v), target)
		}
	}

	if target == amd64.RAX {
		if is64 {
			b.storeReg64(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), true)
		} else {
			b.storeReg32(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), false)
		}
	}
}

func (b *Backend) assembleIntMul(inst ir.Inst, a1, a2, dst ir.Arg, currentRax int32) {
	w64 := inst.Kind == ir.InstI64Mul
	if x, v, ok := constOperand(w64, true, a1, a2); ok {
		b.intConstOp(constMul, w64, x, v, dst)
	} else {
		b.emitIntBinary(opMul, w64, a1, a2, dst, currentRax)
	}
}

// divByConst emits x divided by the constant d, or the remainder, for the division
// inst, with no trap checks: a constant divisor never traps, except 0 and the -1 of a
// signed division, which keep the general path along with 1 and the most negative
// value (see package divmagic for the method). It reports whether it emitted the operation.
// RAX, RCX and RDX are scratch, as in the general path.
func (b *Backend) divByConst(inst ir.Inst, x ir.Arg, d int64, dst ir.Arg) bool {
	a := b.asm
	var is64, signed, rem bool
	switch inst.Kind {
	case ir.InstI32DivS:
		signed = true
	case ir.InstI32RemS:
		signed, rem = true, true
	case ir.InstI32RemU:
		rem = true
	case ir.InstI64DivS:
		is64, signed = true, true
	case ir.InstI64RemS:
		is64, signed, rem = true, true, true
	case ir.InstI64DivU:
		is64 = true
	case ir.InstI64RemU:
		is64, rem = true, true
	}
	n := uint(32)
	if is64 {
		n = 64
	}
	switch {
	case !is64 && signed:
		d = int64(int32(d))
	case !is64:
		d = int64(uint32(d))
	}
	minInt := int64(math.MinInt32)
	if is64 {
		minInt = math.MinInt64
	}
	if d == 0 || d == 1 || (signed && (d == -1 || d == minInt)) {
		return false
	}

	// The width-dependent instructions.
	load := b.loadReg32
	store := b.storeReg32
	movRR, addRR, subRR := a.MovlRegReg, a.AddlRegReg, a.SublRegReg
	sar, shr, shl := a.SarlConstReg, a.ShrlConstReg, a.ShllConstReg
	mul, imul := a.MullReg, a.ImullReg
	if is64 {
		load, store = b.loadReg64, b.storeReg64
		movRR, addRR, subRR = a.MovqRegReg, a.AddqRegReg, a.SubqRegReg
		sar, shr, shl = a.SarqConstReg, a.ShrqConstReg, a.ShlqConstReg
		mul, imul = a.MulqReg, a.ImulqReg
	}
	movConst := func(v int64, reg uint8) {
		switch {
		case !is64:
			a.MovlConstReg(int64(int32(v)), reg)
		case fits32bit(v):
			a.MovqConstReg(v, reg)
		default:
			a.MovqConst64Reg(v, reg)
		}
	}
	// mulConst computes q*d into tmp, for the remainder x - q*d.
	mulConst := func(q, tmp uint8) {
		switch {
		case !is64:
			a.ImullConstRegReg(int64(int32(d)), q, tmp)
		case fits32bit(d):
			a.ImulqConstRegReg(d, q, tmp)
		default:
			a.MovqConst64Reg(d, tmp)
			a.ImulqRegReg(q, tmp)
		}
	}

	load(x, amd64.RCX)
	if signed {
		ad := uint64(d)
		if d < 0 {
			ad = uint64(-d)
		}
		if ad&(ad-1) == 0 {
			// A power of two: shift, after adding 2^k-1 to a negative x so that the shift
			// rounds toward zero as the division does.
			k := int8(bits.TrailingZeros64(ad))
			movRR(amd64.RCX, amd64.RAX)
			sar(int8(n-1), amd64.RAX)
			shr(int8(n)-k, amd64.RAX)
			addRR(amd64.RCX, amd64.RAX)
			sar(k, amd64.RAX)
			if rem {
				shl(k, amd64.RAX)
				subRR(amd64.RAX, amd64.RCX)
				store(amd64.RCX, dst)
				return true
			}
			if d < 0 {
				if is64 {
					a.NegqReg(amd64.RAX)
				} else {
					a.NeglReg(amd64.RAX)
				}
			}
			store(amd64.RAX, dst)
			return true
		}
		m, s := divmagic.Signed(n, d)
		movConst(m, amd64.RAX)
		imul(amd64.RCX) // RDX = the high half of x*m
		if d > 0 && m < 0 {
			addRR(amd64.RCX, amd64.RDX)
		}
		if d < 0 && m > 0 {
			subRR(amd64.RCX, amd64.RDX)
		}
		if s > 0 {
			sar(int8(s), amd64.RDX)
		}
		movRR(amd64.RDX, amd64.RAX)
		shr(int8(n-1), amd64.RAX)
		addRR(amd64.RAX, amd64.RDX) // the quotient, rounded toward zero
		if !rem {
			store(amd64.RDX, dst)
			return true
		}
		mulConst(amd64.RDX, amd64.RAX)
		subRR(amd64.RAX, amd64.RCX)
		store(amd64.RCX, dst)
		return true
	}

	// Unsigned, and not a power of two (see the callers).
	m, s, add := divmagic.Unsigned(n, uint64(d))
	movConst(int64(m), amd64.RAX)
	mul(amd64.RCX) // RDX = the high half of x*m
	q := uint8(amd64.RDX)
	if !add {
		if s > 0 {
			shr(int8(s), amd64.RDX)
		}
	} else {
		movRR(amd64.RCX, amd64.RAX)
		subRR(amd64.RDX, amd64.RAX)
		shr(1, amd64.RAX)
		addRR(amd64.RDX, amd64.RAX)
		if s > 1 {
			shr(int8(s-1), amd64.RAX)
		}
		q = amd64.RAX
	}
	if !rem {
		store(q, dst)
		return true
	}
	tmp := uint8(amd64.RAX)
	if q == amd64.RAX {
		tmp = amd64.RDX
	}
	mulConst(q, tmp)
	subRR(tmp, amd64.RCX)
	store(amd64.RCX, dst)
	return true
}

func (b *Backend) assembleIntDivRem32(inst ir.Inst, a1, a2, dst ir.Arg) {
	a := b.asm
	// Strength reduction for unsigned division/remainder by constant power of 2
	if a1.Kind != ir.ArgIntConst && a2.Kind == ir.ArgIntConst {
		if d := uint32(a2.Value); d != 0 && d&(d-1) == 0 {
			if inst.Kind == ir.InstI32DivU {
				b.intConstOp(constShrU, false, a1, int64(bits.TrailingZeros32(d)), dst)
				return
			}
			if inst.Kind == ir.InstI32RemU {
				b.emitIntBinary(opAnd, false, a1, ir.Arg{Kind: ir.ArgIntConst, Value: int64(int32(d - 1))}, dst, -1)
				return
			}
		}
		if b.divByConst(inst, a1, a2.Value, dst) {
			return
		}
	}

	b.loadReg32(a1, amd64.RAX)
	b.loadReg32(a2, amd64.RCX)

	// Check divide by zero: RCX == 0
	trapDivZero := b.getTrapLabel(abi.TrapCodeIntegerDivisionByZero)
	a.TestlRegReg(amd64.RCX, amd64.RCX)
	a.Je(trapDivZero)

	if inst.Kind == ir.InstI32DivS {
		// Check signed division overflow: INT32_MIN / -1
		trapOverflow := b.getTrapLabel(abi.TrapCodeIntegerOverflow)
		notNeg1 := b.nextLabel()
		a.CmplConstReg(-1, amd64.RCX)
		a.Jne(notNeg1)
		a.CmplConstReg(-2147483648, amd64.RAX)
		a.Je(trapOverflow)
		a.Label(notNeg1)
	}

	if inst.Kind == ir.InstI32RemS {
		// In Wasm: INT32_MIN % -1 is 0 (does not trap).
		// If divisor is -1, skip idivl to prevent hardware #DE and set result to 0.
		remNotNeg1 := b.nextLabel()
		remDone := b.nextLabel()
		a.CmplConstReg(-1, amd64.RCX)
		a.Jne(remNotNeg1)
		a.XorlRegReg(amd64.RDX, amd64.RDX)
		b.storeReg32(amd64.RDX, dst)
		a.Jmp(remDone)
		a.Label(remNotNeg1)
		a.Cdq()
		a.IdivlReg(amd64.RCX)
		b.storeReg32(amd64.RDX, dst)
		a.Label(remDone)
		return
	}

	if inst.Kind == ir.InstI32DivS {
		a.Cdq()
		a.IdivlReg(amd64.RCX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	} else if inst.Kind == ir.InstI32DivU {
		a.XorlRegReg(amd64.RDX, amd64.RDX)
		a.DivlReg(amd64.RCX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	} else { // InstI32RemU
		a.XorlRegReg(amd64.RDX, amd64.RDX)
		a.DivlReg(amd64.RCX)
		b.storeReg32(amd64.RDX, dst)
	}
}

func (b *Backend) assembleIntDivRem64(inst ir.Inst, a1, a2, dst ir.Arg) {
	a := b.asm
	// Strength reduction for unsigned division/remainder by constant power of 2
	if a1.Kind != ir.ArgIntConst && a2.Kind == ir.ArgIntConst {
		if d := uint64(a2.Value); d != 0 && d&(d-1) == 0 {
			if inst.Kind == ir.InstI64DivU {
				b.intConstOp(constShrU, true, a1, int64(bits.TrailingZeros64(d)), dst)
				return
			}
			if inst.Kind == ir.InstI64RemU && fits32bit(int64(d-1)) {
				b.emitIntBinary(opAnd, true, a1, ir.Arg{Kind: ir.ArgIntConst, Value: int64(d - 1)}, dst, -1)
				return
			}
		}
		if b.divByConst(inst, a1, a2.Value, dst) {
			return
		}
	}

	b.loadReg64(a1, amd64.RAX)
	b.loadReg64(a2, amd64.RCX)

	// Check divide by zero: RCX == 0
	trapDivZero := b.getTrapLabel(abi.TrapCodeIntegerDivisionByZero)
	a.TestqRegReg(amd64.RCX, amd64.RCX)
	a.Je(trapDivZero)

	if inst.Kind == ir.InstI64DivS {
		// Check signed division overflow: INT64_MIN / -1
		trapOverflow := b.getTrapLabel(abi.TrapCodeIntegerOverflow)
		notNeg1 := b.nextLabel()
		a.CmpqConstReg(-1, amd64.RCX)
		a.Jne(notNeg1)
		a.MovqConstReg(math.MinInt64, amd64.RDX)
		a.CmpqRegReg(amd64.RDX, amd64.RAX)
		a.Je(trapOverflow)
		a.Label(notNeg1)
	}

	if inst.Kind == ir.InstI64RemS {
		// In Wasm: INT64_MIN % -1 is 0 (does not trap).
		// If divisor is -1, skip idivq to prevent hardware #DE and set result to 0.
		remNotNeg1 := b.nextLabel()
		remDone := b.nextLabel()
		a.CmpqConstReg(-1, amd64.RCX)
		a.Jne(remNotNeg1)
		a.XorqRegReg(amd64.RDX, amd64.RDX)
		b.storeReg64(amd64.RDX, dst)
		a.Jmp(remDone)
		a.Label(remNotNeg1)
		a.Cqo()
		a.IdivqReg(amd64.RCX)
		b.storeReg64(amd64.RDX, dst)
		a.Label(remDone)
		return
	}

	if inst.Kind == ir.InstI64DivS {
		a.Cqo()
		a.IdivqReg(amd64.RCX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)
	} else if inst.Kind == ir.InstI64DivU {
		a.XorlRegReg(amd64.RDX, amd64.RDX)
		a.DivqReg(amd64.RCX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)
	} else { // InstI64RemU
		a.XorlRegReg(amd64.RDX, amd64.RDX)
		a.DivqReg(amd64.RCX)
		b.storeReg64(amd64.RDX, dst)
	}
}

func (b *Backend) assembleIntShiftRotate(inst ir.Inst, a1, a2, dst ir.Arg) {
	a := b.asm
	dstPhys, dstPromoted := b.ra.GetPhys(dst)
	a1Phys, a1Promoted := b.ra.GetPhys(a1)

	if inst.Kind == ir.InstI32Shl || inst.Kind == ir.InstI32ShrS || inst.Kind == ir.InstI32ShrU ||
		inst.Kind == ir.InstI32Rotl || inst.Kind == ir.InstI32Rotr {

		targetReg := uint8(amd64.RAX)
		if dstPromoted {
			targetReg = dstPhys
		}

		if a2.Kind == ir.ArgIntConst {
			count := int8(a2.Value & 31)
			if a1Promoted {
				if a1Phys != targetReg {
					a.MovlRegReg(a1Phys, targetReg)
				}
			} else {
				b.loadReg32(a1, targetReg)
			}

			switch inst.Kind {
			case ir.InstI32Shl:
				a.ShllConstReg(count, targetReg)
			case ir.InstI32ShrS:
				a.SarlConstReg(count, targetReg)
			case ir.InstI32ShrU:
				a.ShrlConstReg(count, targetReg)
			case ir.InstI32Rotl:
				a.RollConstReg(count, targetReg)
			case ir.InstI32Rotr:
				a.RorlConstReg(count, targetReg)
			}

			if !dstPromoted {
				b.storeReg32(targetReg, dst)
			}
			return
		}

		// Variable shift amount: requires count in CL
		b.loadReg32(a2, amd64.RCX)
		if a1Promoted {
			if a1Phys != targetReg {
				a.MovlRegReg(a1Phys, targetReg)
			}
		} else {
			b.loadReg32(a1, targetReg)
		}

		switch inst.Kind {
		case ir.InstI32Shl:
			a.ShllCL(targetReg)
		case ir.InstI32ShrS:
			a.SarlCL(targetReg)
		case ir.InstI32ShrU:
			a.ShrlCL(targetReg)
		case ir.InstI32Rotl:
			a.RollCL(targetReg)
		case ir.InstI32Rotr:
			a.RorlCL(targetReg)
		}

		if !dstPromoted {
			b.storeReg32(targetReg, dst)
		}
		return
	}

	// InstI64Shl, InstI64ShrS, InstI64ShrU, InstI64Rotl, InstI64Rotr
	targetReg := uint8(amd64.RAX)
	if dstPromoted {
		targetReg = dstPhys
	}

	if a2.Kind == ir.ArgIntConst {
		count := int8(a2.Value & 63)
		if a1Promoted {
			if a1Phys != targetReg {
				a.MovqRegReg(a1Phys, targetReg)
			}
		} else {
			b.loadReg64(a1, targetReg)
		}

		switch inst.Kind {
		case ir.InstI64Shl:
			a.ShlqConstReg(count, targetReg)
		case ir.InstI64ShrS:
			a.SarqConstReg(count, targetReg)
		case ir.InstI64ShrU:
			a.ShrqConstReg(count, targetReg)
		case ir.InstI64Rotl:
			a.RolqConstReg(count, targetReg)
		case ir.InstI64Rotr:
			a.RorqConstReg(count, targetReg)
		}

		if !dstPromoted {
			b.storeReg64(targetReg, dst)
		}
		return
	}

	// Variable shift amount: requires count in CL
	b.loadReg64(a2, amd64.RCX)
	if a1Promoted {
		if a1Phys != targetReg {
			a.MovqRegReg(a1Phys, targetReg)
		}
	} else {
		b.loadReg64(a1, targetReg)
	}

	switch inst.Kind {
	case ir.InstI64Shl:
		a.ShlqCL(targetReg)
	case ir.InstI64ShrS:
		a.SarqCL(targetReg)
	case ir.InstI64ShrU:
		a.ShrqCL(targetReg)
	case ir.InstI64Rotl:
		a.RolqCL(targetReg)
	case ir.InstI64Rotr:
		a.RorqCL(targetReg)
	}

	if !dstPromoted {
		b.storeReg64(targetReg, dst)
	}
}

func (b *Backend) assembleIntBitcount(inst ir.Inst, a1, dst ir.Arg) {
	a := b.asm
	dstPhys, dstPromoted := b.ra.GetPhys(dst)
	a1Phys, a1Promoted := b.ra.GetPhys(a1)

	if inst.Kind == ir.InstI32Clz || inst.Kind == ir.InstI32Ctz || inst.Kind == ir.InstI32Popcnt {
		targetReg := uint8(amd64.RAX)
		if dstPromoted {
			targetReg = dstPhys
		}
		srcReg := uint8(amd64.RAX)
		if a1Promoted {
			srcReg = a1Phys
		} else {
			b.loadReg32(a1, amd64.RAX)
		}

		switch inst.Kind {
		case ir.InstI32Clz:
			a.LzcntlRegReg(srcReg, targetReg)
		case ir.InstI32Ctz:
			a.TzcntlRegReg(srcReg, targetReg)
		case ir.InstI32Popcnt:
			a.PopcntlRegReg(srcReg, targetReg)
		}

		if !dstPromoted {
			b.storeReg32(targetReg, dst)
		}
		return
	}

	// InstI64Clz, InstI64Ctz, InstI64Popcnt
	targetReg := uint8(amd64.RAX)
	if dstPromoted {
		targetReg = dstPhys
	}
	srcReg := uint8(amd64.RAX)
	if a1Promoted {
		srcReg = a1Phys
	} else {
		b.loadReg64(a1, amd64.RAX)
	}

	switch inst.Kind {
	case ir.InstI64Clz:
		a.LzcntqRegReg(srcReg, targetReg)
	case ir.InstI64Ctz:
		a.TzcntqRegReg(srcReg, targetReg)
	case ir.InstI64Popcnt:
		a.PopcntqRegReg(srcReg, targetReg)
	}

	if !dstPromoted {
		b.storeReg64(targetReg, dst)
	}
}

func (b *Backend) assembleIntExtend(inst ir.Inst, a1, dst ir.Arg) {
	a := b.asm
	switch inst.Kind {
	case ir.InstI32WrapI64:
		a1Phys, a1Promoted := b.ra.GetPhys(a1)
		dstPhys, dstPromoted := b.ra.GetPhys(dst)
		if a1Promoted && dstPromoted {
			a.MovlRegReg(a1Phys, dstPhys)
			return
		}
		if dstPromoted {
			b.loadReg32(a1, dstPhys)
			return
		}
		b.loadReg32(a1, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)

	case ir.InstI64ExtendI32S:
		a1Phys, a1Promoted := b.ra.GetPhys(a1)
		dstPhys, dstPromoted := b.ra.GetPhys(dst)
		if a1Promoted && dstPromoted {
			a.MovslqRegReg(a1Phys, dstPhys)
			return
		}
		if dstPromoted {
			b.loadReg32(a1, dstPhys)
			a.MovslqRegReg(dstPhys, dstPhys)
			return
		}
		b.loadReg32(a1, amd64.RAX)
		a.MovslqRegReg(amd64.RAX, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)

	case ir.InstI64ExtendI32U:
		a1Phys, a1Promoted := b.ra.GetPhys(a1)
		dstPhys, dstPromoted := b.ra.GetPhys(dst)
		if a1Promoted && dstPromoted {
			if a1Phys != dstPhys {
				a.MovlRegReg(a1Phys, dstPhys)
			}
			return
		}
		if dstPromoted {
			b.loadReg32(a1, dstPhys)
			return
		}
		b.loadReg32(a1, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)

	case ir.InstI32Extend8S:
		b.loadReg32(a1, amd64.RAX)
		a.MovsblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)

	case ir.InstI32Extend16S:
		b.loadReg32(a1, amd64.RAX)
		a.MovswlRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)

	case ir.InstI64Extend8S:
		b.loadReg64(a1, amd64.RAX)
		a.MovsbqRegReg(amd64.RAX, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)

	case ir.InstI64Extend16S:
		b.loadReg64(a1, amd64.RAX)
		a.MovswqRegReg(amd64.RAX, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)

	case ir.InstI64Extend32S:
		b.loadReg64(a1, amd64.RAX)
		a.MovslqRegReg(amd64.RAX, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)

	default:
		panic(unsupported(inst))
	}
}

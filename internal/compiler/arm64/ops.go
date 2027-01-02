package arm64

import (
	"math"
	"math/bits"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/arm64"
	"github.com/hxkhan/max/internal/compiler/condmove"
	"github.com/hxkhan/max/internal/compiler/divmagic"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/platform"
)

func (b *Backend) assembleInst(instIdx int, inst ir.Inst) {
	a := b.asm
	var a1, a2 ir.Arg
	dst := inst.Dst
	if len(inst.Args) > 0 {
		a1 = inst.Args[0]
	}
	if len(inst.Args) > 1 {
		a2 = inst.Args[1]
	}

	k := inst.Kind
	switch {
	case k.IsCondJump():
		b.assembleCondJump(inst)
		return
	case k.IsSet():
		x, y, is64 := inst.CmpOperands()
		b.compare(is64, x, y)
		d := b.dstInt(dst, regRet)
		a.Cset(d, condOf(k))
		b.putInt(dst, d, false)
		return
	case k.IsSelect():
		x, y, is64 := inst.CmpOperands()
		b.compare(is64, x, y)
		b.assembleSelect(instIdx, inst)
		return
	}

	switch k {
	case ir.InstJump:
		a.B(a1.Value)
	case ir.InstJumpTable:
		b.assembleJumpTable(inst)

	case ir.InstI32Ret, ir.InstF32Ret:
		b.loadInt(a1, false, regRet)
		if k == ir.InstF32Ret {
			a.FmovToFloat(false, vecRet, regRet)
		}
		b.jumpToEpilogue(instIdx)
	case ir.InstI64Ret, ir.InstF64Ret:
		b.loadInt(a1, true, regRet)
		if k == ir.InstF64Ret {
			a.FmovToFloat(true, vecRet, regRet)
		}
		b.jumpToEpilogue(instIdx)
	case ir.InstV128Ret:
		// Go reads the low half from X0 and the high half from V0.
		b.loadV(a1, vecRet)
		a.FmovFromFloat(true, regRet, vecRet)
		b.jumpToEpilogue(instIdx)
	case ir.InstRet:
		b.jumpToEpilogue(instIdx)
	case ir.InstUnreachable:
		a.B(b.getTrapLabel(abi.TrapCodeUnreachable))

	case ir.InstCallStatic:
		b.assembleCallStatic(instIdx, inst)
	case ir.InstCallIndirect:
		b.assembleCallIndirect(instIdx, inst)
	case ir.InstCallHost:
		b.assembleCallHost(instIdx, inst)
	case ir.InstCallResult:
		b.assembleCallResult(inst)
	case ir.InstResultStore:
		b.storeFrameValue(inst.Args[1], wasmType(inst.Args[2]), slotDisp(int(inst.Args[0].Value)))

	case ir.InstI32Load, ir.InstI64Load,
		ir.InstI32Load8S, ir.InstI32Load8U, ir.InstI32Load16S, ir.InstI32Load16U,
		ir.InstI64Load8S, ir.InstI64Load8U, ir.InstI64Load16S, ir.InstI64Load16U,
		ir.InstI64Load32S, ir.InstI64Load32U, ir.InstF32Load, ir.InstF64Load:
		b.assembleLoad(inst)
	case ir.InstI32Store, ir.InstI64Store, ir.InstI32Store8, ir.InstI32Store16,
		ir.InstI64Store8, ir.InstI64Store16, ir.InstI64Store32, ir.InstF32Store, ir.InstF64Store:
		b.assembleStore(inst)

	case ir.InstMemorySize:
		d := b.dstInt(dst, regRet)
		b.mem(arm64.Ldrx, d, regEnv, abi.OffsetMemLen)
		a.LsrImm(true, d, d, 16)
		b.putInt(dst, d, false)
	case ir.InstMemoryGrow:
		b.helperExit(instIdx, abi.TrapCodeMemoryGrow, inst.Args[:1])
		b.mem(arm64.Ldrx, regMem, regEnv, abi.OffsetMemBase)
		b.putInt(dst, regRet, false)
	case ir.InstMemoryCopy, ir.InstTryMemoryCopy:
		b.emitMemoryCopy(inst)
	case ir.InstMemoryFill, ir.InstTryMemoryFill:
		b.emitMemoryFill(inst)
	case ir.InstMemoryInit:
		b.helperExit(instIdx, abi.TrapCodeMemoryInit, inst.Args[:4])
		// Go answers 0 when the range is out of bounds.
		b.jz(false, regRet, false, b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds))
	case ir.InstDataDrop:
		b.helperExit(instIdx, abi.TrapCodeDataDrop, inst.Args[:1])
	case ir.InstTableOp:
		b.spillArgs(instIdx)
		frame := int32(b.frameSize())
		b.emitRuntimeExit(instIdx, abi.TrapCodeTableOp, func() {
			for i, arg := range inst.Args {
				b.writeArgWord(arg, true, frame+int32(8*i))
			}
		})
		b.putInt(dst, regRet, true)

	case ir.InstGlobalGet32, ir.InstGlobalGet64, ir.InstGlobalSet32, ir.InstGlobalSet64:
		b.assembleGlobal(inst)

	case ir.InstI32Mov:
		b.move(false, a1, dst)
	case ir.InstI64Mov:
		b.move(true, a1, dst)
	case ir.InstI32ReinterpretF32, ir.InstF32ReinterpretI32:
		b.move(false, a1, dst)
	case ir.InstI64ReinterpretF64, ir.InstF64ReinterpretI64:
		b.move(true, a1, dst)

	case ir.InstI32Neg, ir.InstI64Neg:
		is64 := k == ir.InstI64Neg
		d := b.dstInt(dst, regRet)
		a.Neg(is64, d, b.useInt(a1, is64, tmpA))
		b.putInt(dst, d, is64)

	case ir.InstI32Add, ir.InstI64Add, ir.InstI32Sub, ir.InstI64Sub,
		ir.InstI32And, ir.InstI64And, ir.InstI32Or, ir.InstI64Or, ir.InstI32Xor, ir.InstI64Xor,
		ir.InstI32Mul, ir.InstI64Mul:
		b.assembleIntBinary(inst)

	case ir.InstI32DivS, ir.InstI32DivU, ir.InstI32RemS, ir.InstI32RemU,
		ir.InstI64DivS, ir.InstI64DivU, ir.InstI64RemS, ir.InstI64RemU:
		b.assembleDivRem(inst)

	case ir.InstI32Shl, ir.InstI32ShrS, ir.InstI32ShrU, ir.InstI32Rotl, ir.InstI32Rotr,
		ir.InstI64Shl, ir.InstI64ShrS, ir.InstI64ShrU, ir.InstI64Rotl, ir.InstI64Rotr:
		b.assembleShift(inst)

	case ir.InstI32Clz, ir.InstI64Clz, ir.InstI32Ctz, ir.InstI64Ctz:
		is64 := k == ir.InstI64Clz || k == ir.InstI64Ctz
		r := b.useInt(a1, is64, tmpA)
		d := b.dstInt(dst, regRet)
		if k == ir.InstI32Ctz || k == ir.InstI64Ctz {
			a.Rbit(is64, d, r)
			r = d
		}
		a.Clz(is64, d, r)
		b.putInt(dst, d, is64)
	case ir.InstI32Popcnt, ir.InstI64Popcnt:
		is64 := k == ir.InstI64Popcnt
		a.FmovToFloat(is64, vecA, b.useInt(a1, is64, tmpA))
		a.Cnt8(vecA, vecA)
		a.Addv8(vecA, vecA)
		d := b.dstInt(dst, regRet)
		a.FmovFromFloat(false, d, vecA)
		b.putInt(dst, d, is64)

	case ir.InstI32WrapI64:
		d := b.dstInt(dst, regRet)
		a.Mov(false, d, b.useInt(a1, false, tmpA))
		b.putInt(dst, d, false)
	case ir.InstI64ExtendI32U:
		// An i32 is zero-extended already.
		r := b.useInt(a1, false, tmpA)
		b.checkZeroExtended(r)
		b.putInt(dst, r, true)
	case ir.InstI64ExtendI32S, ir.InstI64Extend32S:
		d := b.dstInt(dst, regRet)
		a.Sxtw(d, b.useInt(a1, false, tmpA))
		b.putInt(dst, d, true)
	case ir.InstI32Extend8S, ir.InstI64Extend8S:
		is64 := k == ir.InstI64Extend8S
		d := b.dstInt(dst, regRet)
		a.Sxtb(is64, d, b.useInt(a1, false, tmpA))
		b.putInt(dst, d, is64)
	case ir.InstI32Extend16S, ir.InstI64Extend16S:
		is64 := k == ir.InstI64Extend16S
		d := b.dstInt(dst, regRet)
		a.Sxth(is64, d, b.useInt(a1, false, tmpA))
		b.putInt(dst, d, is64)

	default:
		if !b.assembleFloat(inst) && !b.assembleVector(inst) {
			panic(notYet(inst.Kind.String()))
		}
	}
	_ = a2
}

// condOf returns the condition, after a compare of a with b, of the conditional jump
// or the comparison k.
func condOf(k ir.InstKind) arm64.Cond {
	switch k {
	case ir.InstJumpEqual, ir.InstSetEq:
		return arm64.EQ
	case ir.InstJumpNotEqual, ir.InstSetNe:
		return arm64.NE
	case ir.InstJumpGtEq, ir.InstSetGeS:
		return arm64.GE
	case ir.InstJumpGt, ir.InstSetGtS:
		return arm64.GT
	case ir.InstJumpLt, ir.InstSetLtS:
		return arm64.LT
	case ir.InstJumpLtEq, ir.InstSetLeS:
		return arm64.LE
	case ir.InstJumpAbove, ir.InstSetGtU:
		return arm64.HI
	case ir.InstJumpAboveEq, ir.InstSetGeU:
		return arm64.HS
	case ir.InstJumpBelow, ir.InstSetLtU:
		return arm64.LO
	case ir.InstJumpBelowEq, ir.InstSetLeU:
		return arm64.LS
	}
	panic(unsupported(k))
}

// assembleSelect emits the select inst, at code[i], for the flags of its comparison: as a
// conditional select, or as a branch over a move (see package condmove).
func (b *Backend) assembleSelect(i int, inst ir.Inst) {
	a := b.asm
	is64 := inst.Kind == ir.InstI64Select
	ifTrue, ifFalse, kind := inst.SelectOperands()
	cond := condOf(kind)
	use := func(arg ir.Arg, scratch uint8) uint8 {
		if isConst(arg) && constOf(arg, is64) == 0 {
			return arm64.ZR
		}
		return b.useInt(arg, is64, scratch)
	}
	rt, rf := use(ifTrue, tmpA), use(ifFalse, tmpB)
	d := b.dstInt(inst.Dst, regRet)
	if b.opts.DisableCondMoves || condmove.Chases(b.fn.Code, i) {
		if rt == d {
			rt, rf = rf, rt
			cond = cond.Invert()
		}
		if rf != d {
			a.Mov(is64, d, rf)
		}
		skip := b.nextLabel()
		b.jcc(cond.Invert(), skip)
		a.Mov(is64, d, rt)
		a.Label(skip)
	} else {
		a.Csel(is64, d, rt, rf, cond)
	}
	b.putInt(inst.Dst, d, is64)
}

// compare sets the flags of x - y.
func (b *Backend) compare(is64 bool, x, y ir.Arg) {
	rn := b.useInt(x, is64, tmpA)
	if isConst(y) {
		switch c := constOf(y, is64); {
		case c >= 0 && c < 4096:
			b.asm.CmpImm(is64, rn, uint32(c))
			return
		case c < 0 && c > -4096:
			b.asm.CmnImm(is64, rn, uint32(-c))
			return
		}
	}
	b.asm.Cmp(is64, rn, b.useInt(y, is64, tmpB))
}

func (b *Backend) assembleCondJump(inst ir.Inst) {
	x, y, is64 := inst.CmpOperands()
	target := inst.Args[0].Value
	k := inst.Kind
	if (k == ir.InstJumpEqual || k == ir.InstJumpNotEqual) && isConst(y) && constOf(y, is64) == 0 {
		b.jz(is64, b.useInt(x, is64, tmpA), k == ir.InstJumpNotEqual, target)
		return
	}
	b.compare(is64, x, y)
	b.jcc(condOf(k), target)
}

func (b *Backend) assembleJumpTable(inst ir.Inst) {
	a := b.asm
	def := inst.Args[1].Value
	targets := inst.Args[2:]
	if len(targets) == 0 {
		a.B(def)
		return
	}
	// The index, zero-extended, in tmpA.
	b.loadInt(inst.Args[0], false, tmpA)
	if len(targets) < 4096 {
		a.CmpImm(true, tmpA, uint32(len(targets)))
	} else {
		a.MovConst(true, tmpB, uint64(len(targets)))
		a.Cmp(true, tmpA, tmpB)
	}
	b.jcc(arm64.HS, def)
	// The table follows: each entry is its target's distance from the table.
	table := b.nextLabel()
	a.Adr(tmpC, table)
	a.AddShifted(true, tmpB, tmpC, tmpA, arm64.LSL, 2)
	a.Mem(arm64.Ldrsw, tmpB, tmpB, 0)
	a.Add(true, tmpC, tmpC, tmpB)
	a.Br(tmpC)
	a.Label(table)
	for _, t := range targets {
		a.RelWord(t.Value, table)
	}
}

func (b *Backend) assembleIntBinary(inst ir.Inst) {
	a := b.asm
	a1, a2, dst := inst.Args[0], inst.Args[1], inst.Dst
	k := inst.Kind
	is64 := false
	switch k {
	case ir.InstI64Add, ir.InstI64Sub, ir.InstI64And, ir.InstI64Or, ir.InstI64Xor, ir.InstI64Mul:
		is64 = true
	}
	commutes := k != ir.InstI32Sub && k != ir.InstI64Sub
	if isConst(a1) && !isConst(a2) && commutes {
		a1, a2 = a2, a1
	}
	rn := b.useInt(a1, is64, tmpA)
	d := b.dstInt(dst, regRet)
	if isConst(a2) {
		c := constOf(a2, is64)
		done := true
		switch k {
		case ir.InstI32Add, ir.InstI64Add:
			if done = c > -(1<<24) && c < 1<<24; done {
				b.addConst(is64, d, rn, c)
			}
		case ir.InstI32Sub, ir.InstI64Sub:
			if done = c > -(1<<24) && c < 1<<24; done {
				b.addConst(is64, d, rn, -c)
			}
		case ir.InstI32And, ir.InstI64And:
			done = a.LogicImm(arm64.AndImm, is64, d, rn, uint64(c))
		case ir.InstI32Or, ir.InstI64Or:
			done = a.LogicImm(arm64.OrrImm, is64, d, rn, uint64(c))
		case ir.InstI32Xor, ir.InstI64Xor:
			done = a.LogicImm(arm64.EorImm, is64, d, rn, uint64(c))
		default:
			done = false
		}
		if done {
			b.putInt(dst, d, is64)
			return
		}
	}
	rm := b.useInt(a2, is64, tmpB)
	switch k {
	case ir.InstI32Add, ir.InstI64Add:
		a.Add(is64, d, rn, rm)
	case ir.InstI32Sub, ir.InstI64Sub:
		a.Sub(is64, d, rn, rm)
	case ir.InstI32And, ir.InstI64And:
		a.And(is64, d, rn, rm)
	case ir.InstI32Or, ir.InstI64Or:
		a.Orr(is64, d, rn, rm)
	case ir.InstI32Xor, ir.InstI64Xor:
		a.Eor(is64, d, rn, rm)
	case ir.InstI32Mul, ir.InstI64Mul:
		a.Mul(is64, d, rn, rm)
	}
	b.putInt(dst, d, is64)
}

func (b *Backend) assembleDivRem(inst ir.Inst) {
	a := b.asm
	k := inst.Kind
	is64 := k >= ir.InstI64DivS && k <= ir.InstI64RemU
	signed := k == ir.InstI32DivS || k == ir.InstI32RemS || k == ir.InstI64DivS || k == ir.InstI64RemS
	rem := k == ir.InstI32RemS || k == ir.InstI32RemU || k == ir.InstI64RemS || k == ir.InstI64RemU

	if isConst(inst.Args[1]) && !isConst(inst.Args[0]) && b.divByConst(inst, is64, signed, rem) {
		return
	}
	rn := b.useInt(inst.Args[0], is64, tmpA)
	rm := b.useInt(inst.Args[1], is64, tmpB)
	b.jz(is64, rm, false, b.getTrapLabel(abi.TrapCodeIntegerDivisionByZero))
	if signed && !rem {
		// The one quotient that does not fit: the smallest integer by -1. Subtracting 1
		// overflows for the smallest integer only.
		ok := b.nextLabel()
		a.CmnImm(is64, rm, 1)
		a.Bcond(arm64.NE, ok)
		a.CmpImm(is64, rn, 1)
		b.jcc(arm64.VS, b.getTrapLabel(abi.TrapCodeIntegerOverflow))
		a.Label(ok)
	}
	// The division gives that quotient as the smallest integer, so its remainder is 0,
	// as WebAssembly defines it. The last instruction reads its operands as it writes
	// the result, so it can write the result's own register.
	d := b.dstInt(inst.Dst, regRet)
	q := d
	if rem {
		q = regRet
	}
	if signed {
		a.Sdiv(is64, q, rn, rm)
	} else {
		a.Udiv(is64, q, rn, rm)
	}
	if rem {
		a.Msub(is64, d, q, rm, rn)
	}
	b.putInt(inst.Dst, d, is64)
}

// divByConst emits the division inst, or its remainder, by its constant divisor as a
// multiply by a magic number and shifts (see package divmagic), with no trap checks: a
// constant divisor never traps, except 0 and the -1 of a signed division, which keep
// the general path along with 1 and the most negative value. It reports whether it
// emitted the operation. X0, tmpB and tmpC are written; the dividend is not.
func (b *Backend) divByConst(inst ir.Inst, is64, signed, rem bool) bool {
	a := b.asm
	d := constOf(inst.Args[1], is64)
	n, minInt := uint(32), int64(math.MinInt32)
	if is64 {
		n, minInt = 64, math.MinInt64
	}
	if !signed && !is64 {
		d = int64(uint32(d))
	}
	if d == 0 || d == 1 || (signed && (d == -1 || d == minInt)) {
		return false
	}
	x := b.useInt(inst.Args[0], is64, tmpA)
	const q = regRet
	w := uint8(n)
	// finish stores the quotient in q, or the remainder x - q*d, as the result.
	finish := func() bool {
		if rem {
			r := b.dstInt(inst.Dst, q)
			a.MovConst(is64, tmpB, uint64(d))
			a.Msub(is64, r, q, tmpB, x)
			b.putInt(inst.Dst, r, is64)
			return true
		}
		b.putInt(inst.Dst, q, is64)
		return true
	}
	// mulhi leaves in q the high half of x*m, as n-bit values. A 32-bit one is the
	// upper half of a 64-bit product of the extended operands.
	mulhi := func(m uint64) {
		a.MovConst(true, tmpB, m)
		switch {
		case is64 && signed:
			a.Smulh(q, x, tmpB)
		case is64:
			a.Umulh(q, x, tmpB)
		case signed:
			a.Sxtw(tmpC, x)
			a.Mul(true, q, tmpC, tmpB)
			a.AsrImm(true, q, q, 32)
		default:
			a.Mov(false, tmpC, x)
			a.Mul(true, q, tmpC, tmpB)
			a.LsrImm(true, q, q, 32)
		}
	}

	if !signed {
		ud := uint64(d)
		if ud&(ud-1) == 0 {
			k := uint8(bits.TrailingZeros64(ud))
			if rem {
				r := b.dstInt(inst.Dst, q)
				a.LogicImm(arm64.AndImm, is64, r, x, ud-1)
				b.putInt(inst.Dst, r, is64)
				return true
			}
			r := b.dstInt(inst.Dst, q)
			a.LsrImm(is64, r, x, k)
			b.putInt(inst.Dst, r, is64)
			return true
		}
		m, s, add := divmagic.Unsigned(n, ud)
		mulhi(m)
		if !add {
			if s > 0 {
				a.LsrImm(is64, q, q, uint8(s))
			}
			return finish()
		}
		a.Sub(is64, tmpB, x, q)
		a.LsrImm(is64, tmpB, tmpB, 1)
		a.Add(is64, q, tmpB, q)
		if s > 1 {
			a.LsrImm(is64, q, q, uint8(s-1))
		}
		return finish()
	}

	ad := uint64(d)
	if d < 0 {
		ad = uint64(-d)
	}
	if ad&(ad-1) == 0 {
		// A power of two: shift, after adding 2^k-1 to a negative x so that the shift
		// rounds toward zero as the division does.
		k := uint8(bits.TrailingZeros64(ad))
		a.AsrImm(is64, q, x, w-1)
		a.LsrImm(is64, q, q, w-k)
		a.Add(is64, q, q, x)
		a.AsrImm(is64, q, q, k)
		if rem {
			a.LslImm(is64, q, q, k)
			a.Sub(is64, q, x, q)
		} else if d < 0 {
			a.Neg(is64, q, q)
		}
		b.putInt(inst.Dst, q, is64)
		return true
	}
	m, s := divmagic.Signed(n, d)
	mulhi(uint64(m))
	if d > 0 && m < 0 {
		a.Add(is64, q, q, x)
	}
	if d < 0 && m > 0 {
		a.Sub(is64, q, q, x)
	}
	if s > 0 {
		a.AsrImm(is64, q, q, uint8(s))
	}
	a.AddShifted(is64, q, q, q, arm64.LSR, w-1) // rounds toward zero
	return finish()
}

func (b *Backend) assembleShift(inst ir.Inst) {
	a := b.asm
	k := inst.Kind
	is64 := k == ir.InstI64Shl || k == ir.InstI64ShrS || k == ir.InstI64ShrU || k == ir.InstI64Rotl || k == ir.InstI64Rotr
	w := uint8(32)
	if is64 {
		w = 64
	}
	a1, a2, dst := inst.Args[0], inst.Args[1], inst.Dst
	rn := b.useInt(a1, is64, tmpA)
	d := b.dstInt(dst, regRet)
	if isConst(a2) {
		n := uint8(a2.Value) & (w - 1)
		switch {
		case n == 0:
			if d != rn {
				a.Mov(is64, d, rn)
			}
		case k == ir.InstI32Shl || k == ir.InstI64Shl:
			a.LslImm(is64, d, rn, n)
		case k == ir.InstI32ShrS || k == ir.InstI64ShrS:
			a.AsrImm(is64, d, rn, n)
		case k == ir.InstI32ShrU || k == ir.InstI64ShrU:
			a.LsrImm(is64, d, rn, n)
		case k == ir.InstI32Rotr || k == ir.InstI64Rotr:
			a.RorImm(is64, d, rn, n)
		default:
			a.RorImm(is64, d, rn, w-n)
		}
		b.putInt(dst, d, is64)
		return
	}
	rm := b.useInt(a2, is64, tmpB)
	switch k {
	case ir.InstI32Shl, ir.InstI64Shl:
		a.Lslv(is64, d, rn, rm)
	case ir.InstI32ShrS, ir.InstI64ShrS:
		a.Asrv(is64, d, rn, rm)
	case ir.InstI32ShrU, ir.InstI64ShrU:
		a.Lsrv(is64, d, rn, rm)
	case ir.InstI32Rotr, ir.InstI64Rotr:
		a.Rorv(is64, d, rn, rm)
	default: // a rotation left is one right by the negated count
		a.Neg(is64, tmpB, rm)
		a.Rorv(is64, d, rn, tmpB)
	}
	b.putInt(dst, d, is64)
}

// --- Memory ---

// wasmMem is where an access to the linear memory goes, as wasmAddr found it: at
// [base + disp], or at [base + index].
type wasmMem struct {
	base, index uint8
	indexed     bool
	disp        int32
}

// access emits the load or store op of rt at m.
func (b *Backend) access(op arm64.MemOp, rt uint8, m wasmMem) {
	if m.indexed {
		b.asm.MemIndex(op, rt, m.base, m.index)
	} else if !b.asm.Mem(op, rt, m.base, m.disp) {
		panic("arm64: wasmAddr left a displacement the access cannot encode")
	}
}

// addrReg returns a register holding the 32-bit address addr, zero-extended to 64 bits:
// its own, or tmpC.
func (b *Backend) addrReg(addr ir.Arg) uint8 {
	p := b.useInt(addr, false, tmpC)
	b.checkZeroExtended(p)
	return p
}

// addrBase returns a register that holds the memory's base plus the address in the IR
// register addr. That is regBase, which keeps the sum for the accesses that follow: C
// reads and writes the fields of one structure in a row, and a third of SQLite's sums
// repeat the one before. The sum is good until the address register is written, a call
// (which loses regBase, and may move a memory that has no guard pages) or a jump
// target, where emitBody drops it.
func (b *Backend) addrBase(addr ir.Arg) uint8 {
	if !b.baseValid || b.baseVreg != addr.Value {
		b.asm.Add(true, regBase, regMem, b.addrReg(addr))
		b.baseVreg, b.baseValid = addr.Value, true
	}
	return regBase
}

// wasmAddr returns where the access op, of size bytes at addr+offset, goes, after
// making sure that it ends inside the memory. It writes X0, tmpAddr, tmpC and regBase.
//
// Without guard pages that is a compare with the memory's length. With them
// (Options.GuardPages), an access whose 32-bit address plus offset+size can only land
// in the memory or the guard region after it has no compare: a load faults when it is
// out of bounds, and the fault handler makes that the trap. A store wider than a byte
// first loads its last byte instead (into tmpAddr): a store that straddles the end of
// the memory would fault too, but an arm64 processor may have written the bytes before
// the end by then, and a store that traps must write nothing. The memory has no holes,
// so a store whose last byte can be read is inside it.
//
// Either is skipped when an earlier access of the block went as far from the same
// address (see bounds.State): it was checked, or it was made, and did not fault.
func (b *Backend) wasmAddr(op arm64.MemOp, addr ir.Arg, offset uint64, size int64, store bool) wasmMem {
	a := b.asm
	konst := isConst(addr)
	var end uint64 // from addr, or for a constant one from the start of the memory
	var covered, guarded bool
	if konst {
		offset += uint64(uint32(addr.Value))
		end = offset + uint64(size)
		covered = b.bounds.CoveredConst(end)
		guarded = b.opts.GuardPages && end <= platform.MemorySpan+platform.GuardSize
	} else {
		end = offset + uint64(size)
		covered = b.bounds.Covered(addr, end)
		guarded = b.opts.GuardPages && end <= platform.GuardSize
	}
	if !covered && !guarded {
		if konst {
			a.MovConst(true, tmpAddr, end)
		} else {
			b.addConst(true, tmpAddr, b.addrReg(addr), int64(end))
		}
		b.mem(arm64.Ldrx, regRet, regEnv, abi.OffsetMemLen)
		a.Cmp(true, tmpAddr, regRet)
		b.jcc(arm64.HI, b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds))
	}
	probe := store && size > 1 && !covered && guarded

	if offset == 0 && !probe && !konst {
		return wasmMem{base: regMem, index: b.addrReg(addr), indexed: true}
	}
	base := uint8(regMem)
	if !konst {
		base = b.addrBase(addr)
	}
	m := wasmMem{base: base, disp: int32(offset)}
	if offset >= 1<<20 || !op.Fits(int64(offset)) || (probe && !arm64.Ldrb.Fits(int64(offset)+size-1)) {
		b.addConst(true, tmpC, base, int64(offset))
		m = wasmMem{base: tmpC}
	}
	if probe {
		a.Mem(arm64.Ldrb, tmpAddr, m.base, m.disp+int32(size-1))
	}
	return m
}

func (b *Backend) assembleLoad(inst ir.Inst) {
	var op arm64.MemOp
	size, is64 := int64(0), false
	switch inst.Kind {
	case ir.InstI32Load, ir.InstF32Load:
		op, size = arm64.Ldrw, 4
	case ir.InstI64Load, ir.InstF64Load:
		op, size, is64 = arm64.Ldrx, 8, true
	case ir.InstI32Load8S:
		op, size = arm64.Ldrsbw, 1
	case ir.InstI32Load8U:
		op, size = arm64.Ldrb, 1
	case ir.InstI32Load16S:
		op, size = arm64.Ldrshw, 2
	case ir.InstI32Load16U:
		op, size = arm64.Ldrh, 2
	case ir.InstI64Load8S:
		op, size, is64 = arm64.Ldrsb, 1, true
	case ir.InstI64Load8U:
		op, size, is64 = arm64.Ldrb, 1, true
	case ir.InstI64Load16S:
		op, size, is64 = arm64.Ldrsh, 2, true
	case ir.InstI64Load16U:
		op, size, is64 = arm64.Ldrh, 2, true
	case ir.InstI64Load32S:
		op, size, is64 = arm64.Ldrsw, 4, true
	case ir.InstI64Load32U:
		op, size, is64 = arm64.Ldrw, 4, true
	}
	offset := uint64(uint32(inst.Args[1].Value))
	if v, ok := b.ra.GetFloatPhys(inst.Dst); ok && (inst.Kind == ir.InstF32Load || inst.Kind == ir.InstF64Load) {
		b.access(vecLoad(is64), v, b.wasmAddr(vecLoad(is64), inst.Args[0], offset, size, false))
		return
	}
	m := b.wasmAddr(op, inst.Args[0], offset, size, false)
	d := b.dstInt(inst.Dst, regRet)
	b.access(op, d, m)
	b.putInt(inst.Dst, d, is64)
}

func (b *Backend) assembleStore(inst ir.Inst) {
	var op arm64.MemOp
	size, is64 := int64(0), false
	switch inst.Kind {
	case ir.InstI32Store, ir.InstF32Store:
		op, size = arm64.Strw, 4
	case ir.InstI64Store, ir.InstF64Store:
		op, size, is64 = arm64.Strx, 8, true
	case ir.InstI32Store8:
		op, size = arm64.Strb, 1
	case ir.InstI64Store8:
		op, size, is64 = arm64.Strb, 1, true
	case ir.InstI32Store16:
		op, size = arm64.Strh, 2
	case ir.InstI64Store16:
		op, size, is64 = arm64.Strh, 2, true
	case ir.InstI64Store32:
		op, size, is64 = arm64.Strw, 4, true
	}
	val := inst.Args[2]
	offset := uint64(uint32(inst.Args[1].Value))
	if v, ok := b.ra.GetFloatPhys(val); ok && (inst.Kind == ir.InstF32Store || inst.Kind == ir.InstF64Store) {
		b.access(vecStore(is64), v, b.wasmAddr(vecStore(is64), inst.Args[0], offset, size, true))
		return
	}
	m := b.wasmAddr(op, inst.Args[0], offset, size, true)
	if isConst(val) && val.Value == 0 {
		b.access(op, arm64.ZR, m)
		return
	}
	b.access(op, b.useInt(val, is64, tmpA), m)
}

func (b *Backend) assembleGlobal(inst ir.Inst) {
	disp := int32(inst.Args[0].Value * 16)
	k := inst.Kind
	is64 := k == ir.InstGlobalGet64 || k == ir.InstGlobalSet64
	b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetGlobals)
	if k == ir.InstGlobalGet32 || k == ir.InstGlobalGet64 {
		if v, ok := b.ra.GetFloatPhys(inst.Dst); ok {
			b.mem(vecLoad(is64), v, tmpC, disp)
			return
		}
		d := b.dstInt(inst.Dst, regRet)
		b.mem(intLoad(is64), d, tmpC, disp)
		b.putInt(inst.Dst, d, is64)
		return
	}
	val := inst.Args[1]
	if v, ok := b.ra.GetFloatPhys(val); ok {
		b.mem(vecStore(is64), v, tmpC, disp)
		return
	}
	b.mem(intStore(is64), b.useInt(val, is64, tmpA), tmpC, disp)
}

// --- Floats ---

// assembleFloat emits a float instruction, and reports false for any other.
func (b *Backend) assembleFloat(inst ir.Inst) bool {
	a := b.asm
	k := inst.Kind
	dst := inst.Dst
	var a1, a2 ir.Arg
	if len(inst.Args) > 0 {
		a1 = inst.Args[0]
	}
	if len(inst.Args) > 1 {
		a2 = inst.Args[1]
	}

	if op, is64, ok := floatBinary(k); ok {
		vn := b.useVec(a1, is64, vecA)
		vm := b.useVec(a2, is64, vecB)
		d := b.dstVec(dst, vecC)
		a.Float2(op, is64, d, vn, vm)
		b.putVec(dst, d, is64)
		return true
	}
	if op, is64, ok := floatUnary(k); ok {
		d := b.dstVec(dst, vecC)
		a.Float1(op, is64, d, b.useVec(a1, is64, vecA))
		b.putVec(dst, d, is64)
		return true
	}
	if cond, is64, ok := floatCompare(k); ok {
		vn := b.useVec(a1, is64, vecA)
		a.Fcmp(is64, vn, b.useVec(a2, is64, vecB))
		d := b.dstInt(dst, regRet)
		a.Cset(d, cond)
		b.putInt(dst, d, false)
		return true
	}

	switch k {
	case ir.InstF32Copysign, ir.InstF64Copysign:
		is64 := k == ir.InstF64Copysign
		sign := uint64(1) << 31
		if is64 {
			sign = 1 << 63
		}
		a.LogicImm(arm64.AndImm, is64, tmpA, b.useInt(a1, is64, tmpA), sign-1)
		a.LogicImm(arm64.AndImm, is64, tmpB, b.useInt(a2, is64, tmpB), sign)
		a.Orr(is64, tmpA, tmpA, tmpB)
		b.putInt(dst, tmpA, is64)

	case ir.InstF32DemoteF64:
		d := b.dstVec(dst, vecC)
		a.FcvtDS(d, b.useVec(a1, true, vecA))
		b.putVec(dst, d, false)
	case ir.InstF64PromoteF32:
		d := b.dstVec(dst, vecC)
		a.FcvtSD(d, b.useVec(a1, false, vecA))
		b.putVec(dst, d, true)

	case ir.InstF32ConvertI32S, ir.InstF32ConvertI32U, ir.InstF32ConvertI64S, ir.InstF32ConvertI64U,
		ir.InstF64ConvertI32S, ir.InstF64ConvertI32U, ir.InstF64ConvertI64S, ir.InstF64ConvertI64U:
		i := int(k - ir.InstF32ConvertI32S)
		if k >= ir.InstF64ConvertI32S {
			i = int(k - ir.InstF64ConvertI32S)
		}
		f64 := k >= ir.InstF64ConvertI32S
		i64, signed := i >= 2, i%2 == 0
		d := b.dstVec(dst, vecC)
		a.IntToFloat(i64, signed, f64, d, b.useInt(a1, i64, tmpA))
		b.putVec(dst, d, f64)

	case ir.InstI32TruncF32S, ir.InstI32TruncF32U, ir.InstI32TruncF64S, ir.InstI32TruncF64U,
		ir.InstI64TruncF32S, ir.InstI64TruncF32U, ir.InstI64TruncF64S, ir.InstI64TruncF64U:
		b.assembleTrunc(inst, int(k-ir.InstI32TruncF32S), true)
	case ir.InstI32TruncSatF32S, ir.InstI32TruncSatF32U, ir.InstI32TruncSatF64S, ir.InstI32TruncSatF64U,
		ir.InstI64TruncSatF32S, ir.InstI64TruncSatF32U, ir.InstI64TruncSatF64S, ir.InstI64TruncSatF64U:
		b.assembleTrunc(inst, int(k-ir.InstI32TruncSatF32S), false)

	default:
		return false
	}
	return true
}

func floatBinary(k ir.InstKind) (op arm64.FloatOp2, is64, ok bool) {
	switch k {
	case ir.InstF32Add:
		return arm64.Fadd, false, true
	case ir.InstF32Sub:
		return arm64.Fsub, false, true
	case ir.InstF32Mul:
		return arm64.Fmul, false, true
	case ir.InstF32Div:
		return arm64.Fdiv, false, true
	case ir.InstF32Min:
		return arm64.Fmin, false, true
	case ir.InstF32Max:
		return arm64.Fmax, false, true
	case ir.InstF64Add:
		return arm64.Fadd, true, true
	case ir.InstF64Sub:
		return arm64.Fsub, true, true
	case ir.InstF64Mul:
		return arm64.Fmul, true, true
	case ir.InstF64Div:
		return arm64.Fdiv, true, true
	case ir.InstF64Min:
		return arm64.Fmin, true, true
	case ir.InstF64Max:
		return arm64.Fmax, true, true
	}
	return 0, false, false
}

func floatUnary(k ir.InstKind) (op arm64.FloatOp1, is64, ok bool) {
	switch k {
	case ir.InstF32Sqrt:
		return arm64.Fsqrt, false, true
	case ir.InstF32Neg:
		return arm64.Fneg, false, true
	case ir.InstF32Abs:
		return arm64.Fabs, false, true
	case ir.InstF32Ceil:
		return arm64.Frintp, false, true
	case ir.InstF32Floor:
		return arm64.Frintm, false, true
	case ir.InstF32Trunc:
		return arm64.Frintz, false, true
	case ir.InstF32Nearest:
		return arm64.Frintn, false, true
	case ir.InstF64Sqrt:
		return arm64.Fsqrt, true, true
	case ir.InstF64Neg:
		return arm64.Fneg, true, true
	case ir.InstF64Abs:
		return arm64.Fabs, true, true
	case ir.InstF64Ceil:
		return arm64.Frintp, true, true
	case ir.InstF64Floor:
		return arm64.Frintm, true, true
	case ir.InstF64Trunc:
		return arm64.Frintz, true, true
	case ir.InstF64Nearest:
		return arm64.Frintn, true, true
	}
	return 0, false, false
}

// floatCompare returns the condition that holds after a float compare when the
// comparison k does. None holds when an operand is a NaN, but NE.
func floatCompare(k ir.InstKind) (cond arm64.Cond, is64, ok bool) {
	switch k {
	case ir.InstF32Eq:
		return arm64.EQ, false, true
	case ir.InstF32Ne:
		return arm64.NE, false, true
	case ir.InstF32Lt:
		return arm64.MI, false, true
	case ir.InstF32Gt:
		return arm64.GT, false, true
	case ir.InstF32Le:
		return arm64.LS, false, true
	case ir.InstF32Ge:
		return arm64.GE, false, true
	case ir.InstF64Eq:
		return arm64.EQ, true, true
	case ir.InstF64Ne:
		return arm64.NE, true, true
	case ir.InstF64Lt:
		return arm64.MI, true, true
	case ir.InstF64Gt:
		return arm64.GT, true, true
	case ir.InstF64Le:
		return arm64.LS, true, true
	case ir.InstF64Ge:
		return arm64.GE, true, true
	}
	return 0, false, false
}

// assembleTrunc converts a float to an integer, toward zero. which numbers the
// conversion in the order of the instruction kinds: i32 or i64, from f32 or f64,
// signed or unsigned. A trapping one traps on a NaN and on a value out of range; the
// other saturates, which is what the machine instruction does.
func (b *Backend) assembleTrunc(inst ir.Inst, which int, traps bool) {
	a := b.asm
	i64, f64, signed := which >= 4, which&2 != 0, which&1 == 0
	v := b.useVec(inst.Args[0], f64, vecA)
	if traps {
		a.Fcmp(f64, v, v)
		b.jcc(arm64.VS, b.getTrapLabel(abi.TrapCodeInvalidConversionToInteger))
		overflow := b.getTrapLabel(abi.TrapCodeIntegerOverflow)

		// Below the range: at or below lo, or below it where lo itself converts.
		lo, loCond := -1.0, arm64.LS
		hi := 4294967296.0
		switch {
		case signed && i64:
			lo, loCond, hi = -9223372036854775808.0, arm64.MI, 9223372036854775808.0
		case signed && f64:
			lo, hi = -2147483649.0, 2147483648.0
		case signed:
			lo, loCond, hi = -2147483648.0, arm64.MI, 2147483648.0
		case i64:
			hi = 18446744073709551616.0
		}
		b.floatConst(f64, vecB, lo)
		a.Fcmp(f64, v, vecB)
		b.jcc(loCond, overflow)
		b.floatConst(f64, vecB, hi)
		a.Fcmp(f64, v, vecB)
		b.jcc(arm64.GE, overflow)
	}
	d := b.dstInt(inst.Dst, regRet)
	a.FloatToInt(i64, signed, f64, d, v)
	b.putInt(inst.Dst, d, i64)
}

// floatConst loads the constant c, as a float or a double, into vector register v.
func (b *Backend) floatConst(f64 bool, v uint8, c float64) {
	bits := uint64(math.Float32bits(float32(c)))
	if f64 {
		bits = math.Float64bits(c)
	}
	b.asm.MovConst(f64, tmpAddr, bits)
	b.asm.FmovToFloat(f64, v, tmpAddr)
}

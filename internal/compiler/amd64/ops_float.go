package amd64

import (
	"math"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
)

func (b *Backend) loadFloat32(arg ir.Arg, dstXmm uint8) {
	if phys, ok := b.ra.GetFloatPhys(arg); ok {
		if phys != dstXmm {
			b.asm.MovapsRegReg(phys, dstXmm)
		}
		return
	}
	if phys, ok := b.ra.GetPhys(arg); ok {
		b.asm.MovdRegXmm(phys, dstXmm)
		return
	}
	a := b.asm
	switch arg.Kind {
	case ir.ArgReg:
		a.MovssMemReg(amd64.RSI, dstXmm, regDisp(arg))
	case ir.ArgFloatConst, ir.ArgIntConst:
		if uint32(arg.Value) == 0 {
			a.XorpsRegReg(dstXmm, dstXmm)
			return
		}
		a.MovlConstReg(arg.Value, amd64.RAX)
		a.MovdRegXmm(amd64.RAX, dstXmm)
	}
}

func (b *Backend) loadFloat64(arg ir.Arg, dstXmm uint8) {
	if phys, ok := b.ra.GetFloatPhys(arg); ok {
		if phys != dstXmm {
			b.asm.MovapsRegReg(phys, dstXmm)
		}
		return
	}
	if phys, ok := b.ra.GetPhys(arg); ok {
		b.asm.MovqRegXmm(phys, dstXmm)
		return
	}
	a := b.asm
	switch arg.Kind {
	case ir.ArgReg:
		a.MovsdMemReg(amd64.RSI, dstXmm, regDisp(arg))
	case ir.ArgDoubleConst, ir.ArgIntConst:
		if arg.Value == 0 {
			a.XorpsRegReg(dstXmm, dstXmm)
			return
		}
		a.MovqConst64Reg(arg.Value, amd64.RAX)
		a.MovqRegXmm(amd64.RAX, dstXmm)
	}
}

func (b *Backend) storeFloat32(srcXmm uint8, dst ir.Arg) {
	if phys, ok := b.ra.GetFloatPhys(dst); ok {
		if phys != srcXmm {
			b.asm.MovapsRegReg(srcXmm, phys)
		}
		return
	}
	if phys, ok := b.ra.GetPhys(dst); ok {
		b.asm.MovdXmmReg(srcXmm, phys)
		return
	}
	b.asm.MovssRegMem(srcXmm, amd64.RSI, regDisp(dst))
}

func (b *Backend) storeFloat64(srcXmm uint8, dst ir.Arg) {
	if phys, ok := b.ra.GetFloatPhys(dst); ok {
		if phys != srcXmm {
			b.asm.MovapsRegReg(srcXmm, phys)
		}
		return
	}
	if phys, ok := b.ra.GetPhys(dst); ok {
		b.asm.MovqXmmReg(srcXmm, phys)
		return
	}
	b.asm.MovsdRegMem(srcXmm, amd64.RSI, regDisp(dst))
}

func (b *Backend) loadFloat(double bool, arg ir.Arg, dstXmm uint8) {
	if double {
		b.loadFloat64(arg, dstXmm)
	} else {
		b.loadFloat32(arg, dstXmm)
	}
}

func (b *Backend) storeFloat(double bool, srcXmm uint8, dst ir.Arg) {
	if double {
		b.storeFloat64(srcXmm, dst)
	} else {
		b.storeFloat32(srcXmm, dst)
	}
}

// floatSrc returns an XMM register that holds arg: its own, or scratch after loading it.
func (b *Backend) floatSrc(double bool, arg ir.Arg, scratch uint8) uint8 {
	if phys, ok := b.ra.GetFloatPhys(arg); ok {
		return phys
	}
	b.loadFloat(double, arg, scratch)
	return scratch
}

// xmmDst returns the XMM register to compute dst in: its own, or XMM0 if it has none.
// The register may also be that of an operand that is last used by this instruction, so
// every operand must be read before it is written.
func (b *Backend) xmmDst(dst ir.Arg) uint8 {
	if phys, ok := b.ra.GetFloatPhys(dst); ok {
		return phys
	}
	return amd64.XMM0
}

// floatSignMask sets dstXmm to the sign bit of a float, in every lane.
func (b *Backend) floatSignMask(double bool, dstXmm uint8) {
	b.asm.PcmpeqdRegReg(dstXmm, dstXmm)
	if double {
		b.asm.PsllqImm(dstXmm, 63)
	} else {
		b.asm.PslldImm(dstXmm, 31)
	}
}

func (b *Backend) assembleFloatUnary(inst ir.Inst) {
	a := b.asm
	dst := inst.Dst
	arg := inst.Args[0]

	switch inst.Kind {
	case ir.InstF32Sqrt, ir.InstF64Sqrt:
		// In place, since sqrtss and sqrtsd merge into their destination.
		double := inst.Kind == ir.InstF64Sqrt
		d := b.xmmDst(dst)
		b.loadFloat(double, arg, d)
		a.SseRegReg(amd64.SseSqrt, double, d, d)
		b.storeFloat(double, d, dst)

	case ir.InstF32Neg, ir.InstF64Neg:
		double := inst.Kind == ir.InstF64Neg
		d := b.xmmDst(dst)
		b.loadFloat(double, arg, d)
		b.floatSignMask(double, amd64.XMM1)
		a.XorpsRegReg(amd64.XMM1, d)
		b.storeFloat(double, d, dst)

	case ir.InstF32Abs, ir.InstF64Abs:
		double := inst.Kind == ir.InstF64Abs
		src := b.floatSrc(double, arg, amd64.XMM0)
		b.floatSignMask(double, amd64.XMM1)
		a.AndnpsRegReg(src, amd64.XMM1) // XMM1 = ^XMM1 & src
		b.storeFloat(double, amd64.XMM1, dst)

	case ir.InstF32Nearest, ir.InstF32Floor, ir.InstF32Ceil, ir.InstF32Trunc,
		ir.InstF64Nearest, ir.InstF64Floor, ir.InstF64Ceil, ir.InstF64Trunc:
		double := false
		var mode byte // the roundss/roundsd rounding mode
		switch inst.Kind {
		case ir.InstF64Nearest:
			double = true
		case ir.InstF32Floor, ir.InstF64Floor:
			mode, double = 1, inst.Kind == ir.InstF64Floor
		case ir.InstF32Ceil, ir.InstF64Ceil:
			mode, double = 2, inst.Kind == ir.InstF64Ceil
		case ir.InstF32Trunc, ir.InstF64Trunc:
			mode, double = 3, inst.Kind == ir.InstF64Trunc
		}
		d := b.xmmDst(dst)
		b.loadFloat(double, arg, d)
		a.Round(double, d, d, mode)
		b.storeFloat(double, d, dst)

	default:
		panic(unsupported(inst))
	}
}

func (b *Backend) assembleFloatBinary(inst ir.Inst) {
	a := b.asm
	dst := inst.Dst
	a1 := inst.Args[0]
	a2 := inst.Args[1]

	switch inst.Kind {
	case ir.InstF32Add, ir.InstF32Sub, ir.InstF32Mul, ir.InstF32Div,
		ir.InstF64Add, ir.InstF64Sub, ir.InstF64Mul, ir.InstF64Div:
		op, double := floatArith(inst.Kind)
		d := b.xmmDst(dst)
		src := b.floatSrc(double, a2, amd64.XMM1)
		if src == d {
			// The operands are not swapped for a commutative operation: of two NaNs the
			// result is the first.
			d = amd64.XMM0
		}
		b.loadFloat(double, a1, d)
		a.SseRegReg(op, double, src, d)
		b.storeFloat(double, d, dst)

	case ir.InstF32Copysign, ir.InstF64Copysign:
		double := inst.Kind == ir.InstF64Copysign
		b.loadFloat(double, a2, amd64.XMM0)
		src := b.floatSrc(double, a1, amd64.XMM2)
		b.floatSignMask(double, amd64.XMM1)
		a.AndpsRegReg(amd64.XMM1, amd64.XMM0) // the sign of a2
		a.AndnpsRegReg(src, amd64.XMM1)       // the rest of a1
		a.OrpsRegReg(amd64.XMM1, amd64.XMM0)
		b.storeFloat(double, amd64.XMM0, dst)

	case ir.InstF32Min, ir.InstF32Max, ir.InstF64Min, ir.InstF64Max:
		double := inst.Kind == ir.InstF64Min || inst.Kind == ir.InstF64Max
		isMin := inst.Kind == ir.InstF32Min || inst.Kind == ir.InstF64Min
		b.loadFloat(double, a1, amd64.XMM0)
		b.loadFloat(double, a2, amd64.XMM1)
		a.Ucomis(double, amd64.XMM1, amd64.XMM0)
		nanLabel := b.nextLabel()
		equalLabel := b.nextLabel()
		doneLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.Je(equalLabel)
		if isMin {
			a.Jb(doneLabel) // XMM0 < XMM1, XMM0 is already min
		} else {
			a.Ja(doneLabel) // XMM0 > XMM1, XMM0 is already max
		}
		a.SseRegReg(amd64.SseMov, double, amd64.XMM1, amd64.XMM0)
		a.Jmp(doneLabel)
		a.Label(equalLabel)
		// Equal operands differ only in the sign of zero: min(-0, +0) is -0, the or of
		// their bits, and max(-0, +0) is +0, the and.
		switch {
		case isMin && double:
			a.OrpdRegReg(amd64.XMM1, amd64.XMM0)
		case isMin:
			a.OrpsRegReg(amd64.XMM1, amd64.XMM0)
		case double:
			a.AndpdRegReg(amd64.XMM1, amd64.XMM0)
		default:
			a.AndpsRegReg(amd64.XMM1, amd64.XMM0)
		}
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.SseRegReg(amd64.SseAdd, double, amd64.XMM1, amd64.XMM0) // produces NaN
		a.Label(doneLabel)
		b.storeFloat(double, amd64.XMM0, dst)

	default:
		panic(unsupported(inst))
	}
}

// floatArith returns the SSE operation and precision of a float add, sub, mul or div.
func floatArith(kind ir.InstKind) (amd64.SseOp, bool) {
	switch kind {
	case ir.InstF32Add:
		return amd64.SseAdd, false
	case ir.InstF32Sub:
		return amd64.SseSub, false
	case ir.InstF32Mul:
		return amd64.SseMul, false
	case ir.InstF32Div:
		return amd64.SseDiv, false
	case ir.InstF64Add:
		return amd64.SseAdd, true
	case ir.InstF64Sub:
		return amd64.SseSub, true
	case ir.InstF64Mul:
		return amd64.SseMul, true
	}
	return amd64.SseDiv, true
}

func (b *Backend) assembleFloatCmp(inst ir.Inst) {
	a := b.asm
	dst := inst.Dst
	a1 := inst.Args[0]
	a2 := inst.Args[1]

	isDouble := false
	switch inst.Kind {
	case ir.InstF64Eq, ir.InstF64Ne, ir.InstF64Lt, ir.InstF64Gt, ir.InstF64Le, ir.InstF64Ge:
		isDouble = true
	}

	// An unordered compare sets ZF, PF and CF, so "above" and "above or equal" are false
	// for a NaN and need no check of PF: a < b is tested as b > a.
	switch inst.Kind {
	case ir.InstF32Lt, ir.InstF64Lt, ir.InstF32Le, ir.InstF64Le:
		a1, a2 = a2, a1
	}
	x := b.floatSrc(isDouble, a1, amd64.XMM0)
	y := b.floatSrc(isDouble, a2, amd64.XMM1)
	a.Ucomis(isDouble, y, x)

	switch inst.Kind {
	case ir.InstF32Eq, ir.InstF64Eq:
		a.SeteReg(amd64.RAX)
		a.SetnpReg(amd64.RCX)
		a.AndbRegReg(amd64.RCX, amd64.RAX)
	case ir.InstF32Ne, ir.InstF64Ne:
		a.SetneReg(amd64.RAX)
		a.SetpReg(amd64.RCX)
		a.OrbRegReg(amd64.RCX, amd64.RAX)
	case ir.InstF32Gt, ir.InstF64Gt, ir.InstF32Lt, ir.InstF64Lt:
		a.SetaReg(amd64.RAX)
	case ir.InstF32Ge, ir.InstF64Ge, ir.InstF32Le, ir.InstF64Le:
		a.SetaeReg(amd64.RAX)
	default:
		panic(unsupported(inst))
	}
	a.MovzblRegReg(amd64.RAX, amd64.RAX)
	b.storeReg32(amd64.RAX, dst)
}

func (b *Backend) assembleFloatConv(inst ir.Inst) {
	a := b.asm
	dst := inst.Dst
	arg := inst.Args[0]

	trapInvalidConv := b.getTrapLabel(abi.TrapCodeInvalidConversionToInteger)
	trapOverflow := b.getTrapLabel(abi.TrapCodeIntegerOverflow)

	switch inst.Kind {
	case ir.InstI32TruncF32S:
		b.loadFloat32(arg, amd64.XMM0)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovlConstReg(int64(math.Float32bits(2147483648.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovlConstReg(int64(int32(math.Float32bits(-2147483904.0))), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)
		a.Cvttss2siRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI32TruncF32U:
		b.loadFloat32(arg, amd64.XMM0)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovlConstReg(int64(math.Float32bits(4294967296.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovlConstReg(int64(int32(math.Float32bits(-1.0))), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI32TruncF64S:
		b.loadFloat64(arg, amd64.XMM0)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovqConst64Reg(int64(math.Float64bits(2147483648.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovqConst64Reg(int64(math.Float64bits(-2147483649.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)
		a.Cvttsd2siRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI32TruncF64U:
		b.loadFloat64(arg, amd64.XMM0)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovqConst64Reg(int64(math.Float64bits(4294967296.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovqConst64Reg(int64(math.Float64bits(-1.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI64TruncF32S:
		b.loadFloat32(arg, amd64.XMM0)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovlConstReg(int64(math.Float32bits(9223372036854775808.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovlConstReg(int64(int32(math.Float32bits(-9223373136366403584.0))), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstI64TruncF64S:
		b.loadFloat64(arg, amd64.XMM0)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovqConst64Reg(int64(math.Float64bits(9223372036854775808.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovqConst64Reg(int64(math.Float64bits(-9223372036854777856.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstI64TruncF32U:
		b.loadFloat32(arg, amd64.XMM0)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovlConstReg(int64(math.Float32bits(18446744073709551616.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovlConstReg(int64(int32(math.Float32bits(-1.0))), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)

		a.MovlConstReg(0x5f000000, amd64.RAX) // 2^63 in float32
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		belowLabel := b.nextLabel()
		a.Jb(belowLabel)
		a.SubssRegReg(amd64.XMM1, amd64.XMM0)
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		a.MovqConst64Reg(math.MinInt64, amd64.RCX)
		a.XorqRegReg(amd64.RCX, amd64.RAX)
		doneLabel := b.nextLabel()
		a.Jmp(doneLabel)
		a.Label(belowLabel)
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstI64TruncF64U:
		b.loadFloat64(arg, amd64.XMM0)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		a.Jp(trapInvalidConv)
		a.MovqConst64Reg(int64(math.Float64bits(18446744073709551616.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		a.Jae(trapOverflow)
		a.MovqConst64Reg(int64(math.Float64bits(-1.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM1)
		a.Jae(trapOverflow)

		a.MovqConst64Reg(0x43e0000000000000, amd64.RAX) // 2^63 in float64
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		belowLabel := b.nextLabel()
		a.Jb(belowLabel)
		a.SubsdRegReg(amd64.XMM1, amd64.XMM0)
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		a.MovqConst64Reg(math.MinInt64, amd64.RCX)
		a.XorqRegReg(amd64.RCX, amd64.RAX)
		doneLabel := b.nextLabel()
		a.Jmp(doneLabel)
		a.Label(belowLabel)
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstI32TruncSatF32S:
		b.loadFloat32(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.MovlConstReg(int64(math.Float32bits(2147483648.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		// CVTTSS2SI natively produces 0x80000000 (MinInt32) on negative overflow/underflow.
		a.Cvttss2siRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.XorlRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovlConstReg(math.MaxInt32, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI32TruncSatF32U:
		b.loadFloat32(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.XorpsRegReg(amd64.XMM1, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM1)
		zeroLabel := b.nextLabel()
		a.Jae(zeroLabel)
		a.MovlConstReg(int64(math.Float32bits(4294967296.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.Label(zeroLabel)
		a.XorlRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovlConstReg(-1, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI32TruncSatF64S:
		b.loadFloat64(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.MovqConst64Reg(int64(math.Float64bits(2147483648.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		// CVTTSD2SI natively produces 0x80000000 (MinInt32) on negative overflow/underflow.
		a.Cvttsd2siRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.XorlRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovlConstReg(math.MaxInt32, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI32TruncSatF64U:
		b.loadFloat64(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.XorpdRegReg(amd64.XMM1, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM1)
		zeroLabel := b.nextLabel()
		a.Jae(zeroLabel)
		a.MovqConst64Reg(int64(math.Float64bits(4294967296.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.Label(zeroLabel)
		a.XorlRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovlConstReg(-1, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstI64TruncSatF32S:
		b.loadFloat32(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.MovlConstReg(int64(math.Float32bits(9223372036854775808.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		// CVTTSS2SIQ natively produces 0x8000000000000000 (MinInt64) on negative overflow/underflow.
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.XorqRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovqConst64Reg(math.MaxInt64, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstI64TruncSatF32U:
		b.loadFloat32(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomissRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.XorpsRegReg(amd64.XMM1, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM0, amd64.XMM1)
		zeroLabel := b.nextLabel()
		a.Jae(zeroLabel)
		a.MovlConstReg(int64(math.Float32bits(18446744073709551616.0)), amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		a.MovlConstReg(0x5f000000, amd64.RAX) // 2^63
		a.MovdRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomissRegReg(amd64.XMM1, amd64.XMM0)
		belowLabel := b.nextLabel()
		a.Jb(belowLabel)
		a.SubssRegReg(amd64.XMM1, amd64.XMM0)
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		a.MovqConst64Reg(math.MinInt64, amd64.RCX)
		a.XorqRegReg(amd64.RCX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(belowLabel)
		a.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.Label(zeroLabel)
		a.XorqRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovqConst64Reg(-1, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstI64TruncSatF64S:
		b.loadFloat64(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.MovqConst64Reg(int64(math.Float64bits(9223372036854775808.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		// CVTTSD2SIQ natively produces 0x8000000000000000 (MinInt64) on negative overflow/underflow.
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.XorqRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovqConst64Reg(math.MaxInt64, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstI64TruncSatF64U:
		b.loadFloat64(arg, amd64.XMM0)
		doneLabel := b.nextLabel()
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM0)
		nanLabel := b.nextLabel()
		a.Jp(nanLabel)
		a.XorpdRegReg(amd64.XMM1, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM0, amd64.XMM1)
		zeroLabel := b.nextLabel()
		a.Jae(zeroLabel)
		a.MovqConst64Reg(int64(math.Float64bits(18446744073709551616.0)), amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		maxLabel := b.nextLabel()
		a.Jae(maxLabel)
		a.MovqConst64Reg(0x43e0000000000000, amd64.RAX) // 2^63
		a.MovqRegXmm(amd64.RAX, amd64.XMM1)
		a.UcomisdRegReg(amd64.XMM1, amd64.XMM0)
		belowLabel := b.nextLabel()
		a.Jb(belowLabel)
		a.SubsdRegReg(amd64.XMM1, amd64.XMM0)
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		a.MovqConst64Reg(math.MinInt64, amd64.RCX)
		a.XorqRegReg(amd64.RCX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(belowLabel)
		a.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(nanLabel)
		a.Label(zeroLabel)
		a.XorqRegReg(amd64.RAX, amd64.RAX)
		a.Jmp(doneLabel)
		a.Label(maxLabel)
		a.MovqConst64Reg(-1, amd64.RAX)
		a.Label(doneLabel)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstF32ConvertI32S:
		b.convertInt(false, a.Cvtsi2ssRegReg, false, arg, dst)

	case ir.InstF32ConvertI32U:
		b.convertInt(false, a.Cvtsi2ssqRegReg, false, arg, dst)

	case ir.InstF32ConvertI64S:
		b.convertInt(false, a.Cvtsi2ssqRegReg, true, arg, dst)

	case ir.InstF32ConvertI64U:
		b.loadReg64(arg, amd64.RAX)
		a.XorpsRegReg(amd64.XMM0, amd64.XMM0) // as in convertInt
		posLabel := b.nextLabel()
		doneLabel := b.nextLabel()
		a.TestqRegReg(amd64.RAX, amd64.RAX)
		a.Jge(posLabel)
		a.MovqRegReg(amd64.RAX, amd64.RCX)
		a.ShrqConstReg(1, amd64.RAX)
		a.MovlConstReg(1, amd64.RDX)
		a.AndqRegReg(amd64.RDX, amd64.RCX)
		a.OrqRegReg(amd64.RCX, amd64.RAX)
		a.Cvtsi2ssqRegReg(amd64.RAX, amd64.XMM0)
		a.AddssRegReg(amd64.XMM0, amd64.XMM0)
		a.Jmp(doneLabel)
		a.Label(posLabel)
		a.Cvtsi2ssqRegReg(amd64.RAX, amd64.XMM0)
		a.Label(doneLabel)
		b.storeFloat32(amd64.XMM0, dst)

	case ir.InstF64ConvertI32S:
		b.convertInt(true, a.Cvtsi2sdRegReg, false, arg, dst)

	case ir.InstF64ConvertI32U:
		b.convertInt(true, a.Cvtsi2sdqRegReg, false, arg, dst)

	case ir.InstF64ConvertI64S:
		b.convertInt(true, a.Cvtsi2sdqRegReg, true, arg, dst)

	case ir.InstF64ConvertI64U:
		b.loadReg64(arg, amd64.RAX)
		a.XorpsRegReg(amd64.XMM0, amd64.XMM0) // as in convertInt
		posLabel := b.nextLabel()
		doneLabel := b.nextLabel()
		a.TestqRegReg(amd64.RAX, amd64.RAX)
		a.Jge(posLabel)
		a.MovqRegReg(amd64.RAX, amd64.RCX)
		a.ShrqConstReg(1, amd64.RAX)
		a.MovlConstReg(1, amd64.RDX)
		a.AndqRegReg(amd64.RDX, amd64.RCX)
		a.OrqRegReg(amd64.RCX, amd64.RAX)
		a.Cvtsi2sdqRegReg(amd64.RAX, amd64.XMM0)
		a.AddsdRegReg(amd64.XMM0, amd64.XMM0)
		a.Jmp(doneLabel)
		a.Label(posLabel)
		a.Cvtsi2sdqRegReg(amd64.RAX, amd64.XMM0)
		a.Label(doneLabel)
		b.storeFloat64(amd64.XMM0, dst)

	case ir.InstF32DemoteF64:
		d := b.xmmDst(dst)
		b.loadFloat64(arg, d)
		a.Cvtsd2ssRegReg(d, d)
		b.storeFloat32(d, dst)

	case ir.InstF64PromoteF32:
		d := b.xmmDst(dst)
		b.loadFloat32(arg, d)
		a.Cvtss2sdRegReg(d, d)
		b.storeFloat64(d, dst)

	// A value moves between the register classes without a stop in a scratch register.
	case ir.InstI32ReinterpretF32:
		b.storeFloat32(b.floatSrc(false, arg, amd64.XMM0), dst)

	case ir.InstI64ReinterpretF64:
		b.storeFloat64(b.floatSrc(true, arg, amd64.XMM0), dst)

	case ir.InstF32ReinterpretI32:
		d := b.xmmDst(dst)
		b.loadFloat32(arg, d)
		b.storeFloat32(d, dst)

	case ir.InstF64ReinterpretI64:
		d := b.xmmDst(dst)
		b.loadFloat64(arg, d)
		b.storeFloat64(d, dst)

	default:
		panic(unsupported(inst))
	}
}

// convertInt converts the integer arg, 64 bits wide if w64 and else 32 (zero-extended to
// 64 in a register), to a float with cvt.
func (b *Backend) convertInt(double bool, cvt func(gpreg, xmmreg uint8), w64 bool, arg, dst ir.Arg) {
	src, ok := b.ra.GetPhys(arg)
	if !ok {
		src = amd64.RAX
		if w64 {
			b.loadReg64(arg, src)
		} else {
			b.loadReg32(arg, src)
		}
	}
	d := b.xmmDst(dst)
	b.asm.XorpsRegReg(d, d) // cvtsi2sd merges into d, and so waits for its old value
	cvt(src, d)
	b.storeFloat(double, d, dst)
}

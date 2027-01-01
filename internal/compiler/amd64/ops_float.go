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
			b.asm.MovssRegReg(phys, dstXmm)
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
		a.MovlConstReg(arg.Value, amd64.RAX)
		a.MovdRegXmm(amd64.RAX, dstXmm)
	}
}

func (b *Backend) loadFloat64(arg ir.Arg, dstXmm uint8) {
	if phys, ok := b.ra.GetFloatPhys(arg); ok {
		if phys != dstXmm {
			b.asm.MovsdRegReg(phys, dstXmm)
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
		a.MovqConst64Reg(arg.Value, amd64.RAX)
		a.MovqRegXmm(amd64.RAX, dstXmm)
	}
}

func (b *Backend) storeFloat32(srcXmm uint8, dst ir.Arg) {
	if phys, ok := b.ra.GetFloatPhys(dst); ok {
		if phys != srcXmm {
			b.asm.MovssRegReg(srcXmm, phys)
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
			b.asm.MovsdRegReg(srcXmm, phys)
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

func (b *Backend) assembleFloatUnary(inst ir.Inst) {
	a := b.asm
	dst := inst.Dst
	arg := inst.Args[0]

	switch inst.Kind {
	case ir.InstF32Sqrt, ir.InstF64Sqrt:
		double := inst.Kind == ir.InstF64Sqrt
		b.loadFloat(double, arg, amd64.XMM0)
		a.SseRegReg(amd64.SseSqrt, double, amd64.XMM0, amd64.XMM0)
		b.storeFloat(double, amd64.XMM0, dst)

	case ir.InstF32Neg:
		b.loadReg32(arg, amd64.RAX)
		a.MovlConstReg(0x80000000, amd64.RCX)
		a.XorlRegReg(amd64.RCX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstF64Neg:
		b.loadReg64(arg, amd64.RAX)
		a.MovqConst64Reg(math.MinInt64, amd64.RCX)
		a.XorqRegReg(amd64.RCX, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstF32Abs:
		b.loadReg32(arg, amd64.RAX)
		a.MovlConstReg(0x7fffffff, amd64.RCX)
		a.AndlRegReg(amd64.RCX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstF64Abs:
		b.loadReg64(arg, amd64.RAX)
		a.ShlqConstReg(1, amd64.RAX)
		a.ShrqConstReg(1, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)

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
		b.loadFloat(double, arg, amd64.XMM0)
		a.Round(double, amd64.XMM0, amd64.XMM0, mode)
		b.storeFloat(double, amd64.XMM0, dst)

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
		dstPhys, dstPromoted := b.ra.GetFloatPhys(dst)
		a1Phys, a1Promoted := b.ra.GetFloatPhys(a1)
		if dstPromoted && a1Promoted && a1Phys == dstPhys {
			src, ok := b.ra.GetFloatPhys(a2)
			if !ok {
				src = amd64.XMM1
				b.loadFloat(double, a2, src)
			}
			a.SseRegReg(op, double, src, dstPhys)
			return
		}
		b.loadFloat(double, a1, amd64.XMM0)
		b.loadFloat(double, a2, amd64.XMM1)
		a.SseRegReg(op, double, amd64.XMM1, amd64.XMM0)
		b.storeFloat(double, amd64.XMM0, dst)

	case ir.InstF32Copysign:
		b.loadReg32(a1, amd64.RAX)
		b.loadReg32(a2, amd64.RCX)
		a.MovlConstReg(0x7fffffff, amd64.RDX)
		a.AndlRegReg(amd64.RDX, amd64.RAX)
		a.MovlConstReg(0x80000000, amd64.RDX)
		a.AndlRegReg(amd64.RDX, amd64.RCX)
		a.OrlRegReg(amd64.RCX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstF64Copysign:
		b.loadReg64(a1, amd64.RAX)
		b.loadReg64(a2, amd64.RCX)
		a.ShlqConstReg(1, amd64.RAX)
		a.ShrqConstReg(1, amd64.RAX)
		a.ShrqConstReg(63, amd64.RCX)
		a.ShlqConstReg(63, amd64.RCX)
		a.OrqRegReg(amd64.RCX, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)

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

	b.loadFloat(isDouble, a1, amd64.XMM0)
	b.loadFloat(isDouble, a2, amd64.XMM1)
	a.Ucomis(isDouble, amd64.XMM1, amd64.XMM0)

	switch inst.Kind {
	case ir.InstF32Eq, ir.InstF64Eq:
		a.SeteReg(amd64.RAX)
		a.SetnpReg(amd64.RCX)
		a.AndbRegReg(amd64.RCX, amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)

	case ir.InstF32Ne, ir.InstF64Ne:
		a.SetneReg(amd64.RAX)
		a.SetpReg(amd64.RCX)
		a.OrbRegReg(amd64.RCX, amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)

	case ir.InstF32Lt, ir.InstF64Lt:
		a.SetbReg(amd64.RAX)
		a.SetnpReg(amd64.RCX)
		a.AndbRegReg(amd64.RCX, amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)

	case ir.InstF32Gt, ir.InstF64Gt:
		a.SetaReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)

	case ir.InstF32Le, ir.InstF64Le:
		a.SetbeReg(amd64.RAX)
		a.SetnpReg(amd64.RCX)
		a.AndbRegReg(amd64.RCX, amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)

	case ir.InstF32Ge, ir.InstF64Ge:
		a.SetaeReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)

	default:
		panic(unsupported(inst))
	}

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
		b.loadReg32(arg, amd64.RAX)
		a.Cvtsi2ssRegReg(amd64.RAX, amd64.XMM0)
		b.storeFloat32(amd64.XMM0, dst)

	case ir.InstF32ConvertI32U:
		b.loadReg32(arg, amd64.RAX)
		a.Cvtsi2ssqRegReg(amd64.RAX, amd64.XMM0)
		b.storeFloat32(amd64.XMM0, dst)

	case ir.InstF32ConvertI64S:
		b.loadReg64(arg, amd64.RAX)
		a.Cvtsi2ssqRegReg(amd64.RAX, amd64.XMM0)
		b.storeFloat32(amd64.XMM0, dst)

	case ir.InstF32ConvertI64U:
		b.loadReg64(arg, amd64.RAX)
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
		b.loadReg32(arg, amd64.RAX)
		a.Cvtsi2sdRegReg(amd64.RAX, amd64.XMM0)
		b.storeFloat64(amd64.XMM0, dst)

	case ir.InstF64ConvertI32U:
		b.loadReg32(arg, amd64.RAX)
		a.Cvtsi2sdqRegReg(amd64.RAX, amd64.XMM0)
		b.storeFloat64(amd64.XMM0, dst)

	case ir.InstF64ConvertI64S:
		b.loadReg64(arg, amd64.RAX)
		a.Cvtsi2sdqRegReg(amd64.RAX, amd64.XMM0)
		b.storeFloat64(amd64.XMM0, dst)

	case ir.InstF64ConvertI64U:
		b.loadReg64(arg, amd64.RAX)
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
		b.loadFloat64(arg, amd64.XMM0)
		a.Cvtsd2ssRegReg(amd64.XMM0, amd64.XMM0)
		b.storeFloat32(amd64.XMM0, dst)

	case ir.InstF64PromoteF32:
		b.loadFloat32(arg, amd64.XMM0)
		a.Cvtss2sdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeFloat64(amd64.XMM0, dst)

	case ir.InstI32ReinterpretF32:
		b.loadFloat32(arg, amd64.XMM0)
		a.MovdXmmReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)

	case ir.InstF32ReinterpretI32:
		b.loadReg32(arg, amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM0)
		b.storeFloat32(amd64.XMM0, dst)

	case ir.InstI64ReinterpretF64:
		b.loadFloat64(arg, amd64.XMM0)
		a.MovqXmmReg(amd64.XMM0, amd64.RAX)
		b.storeReg64(amd64.RAX, dst)

	case ir.InstF64ReinterpretI64:
		b.loadReg64(arg, amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM0)
		b.storeFloat64(amd64.XMM0, dst)

	default:
		panic(unsupported(inst))
	}
}

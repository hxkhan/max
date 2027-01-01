package arm64

import (
	"encoding/binary"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/arm64"
	"github.com/hxkhan/max/internal/ir"
)

// A vector lives in a vector register or its frame slot, all 16 bytes of it. The
// emitters read their operands through useV, into vecA, vecB and vecC when they are
// not in a register, and write the result through putV. vecD is one more scratch
// register. An emitter of more than one instruction computes in scratch registers,
// since the result's register may be an operand's.

const vecD = vecRet

// vecConst returns the vector constant an ArgV128Const names.
func (b *Backend) vecConst(arg ir.Arg) (val [16]byte) {
	if m := b.fctx.Module; m != nil && int(arg.Value) < len(m.VectorConstants) {
		val = m.VectorConstants[arg.Value]
	}
	return val
}

// loadVecConst sets vd to val: with one instruction when its bytes are all the same or
// it can be loaded from the literals after the code, and else through tmpAddr.
func (b *Backend) loadVecConst(val [16]byte, vd uint8) {
	a := b.asm
	lo, hi := binary.LittleEndian.Uint64(val[:8]), binary.LittleEndian.Uint64(val[8:])
	same := true
	for _, c := range val {
		same = same && c == val[0]
	}
	if same {
		a.VMovi(vd, val[0])
		return
	}
	if hi != 0 && !b.farJumps {
		// Loaded from after the code, which a function this size can reach.
		l := literal{label: b.nextLabel(), value: lo, high: hi, vec: true}
		b.literals = append(b.literals, l)
		a.LdrLiteralQ(vd, l.label)
		return
	}
	a.MovConst(true, tmpAddr, lo)
	a.FmovToFloat(true, vd, tmpAddr) // clears the high half
	if hi != 0 {
		if hi != lo {
			a.MovConst(true, tmpAddr, hi)
		}
		a.VIns(arm64.D, vd, 1, tmpAddr)
	}
}

// useV returns a vector register holding arg: the one it lives in, or scratch.
func (b *Backend) useV(arg ir.Arg, scratch uint8) uint8 {
	switch arg.Kind {
	case ir.ArgReg:
		if v, ok := b.ra.GetFloatPhys(arg); ok {
			return v
		}
		if _, ok := b.ra.GetPhys(arg); ok {
			panic(unsupported(arg)) // a vector is never in a general-purpose register
		}
		b.mem(arm64.LdrQ, scratch, regVSP, slotDisp(int(arg.Value)))
	case ir.ArgV128Const:
		b.loadVecConst(b.vecConst(arg), scratch)
	default:
		panic(unsupported(arg))
	}
	return scratch
}

// loadV puts the vector arg in reg.
func (b *Backend) loadV(arg ir.Arg, reg uint8) {
	if v := b.useV(arg, reg); v != reg {
		b.asm.Vec(arm64.VecOrr, reg, v, v)
	}
}

// putV makes the vector in reg the value of dst.
func (b *Backend) putV(dst ir.Arg, reg uint8) {
	if dst.Kind != ir.ArgReg {
		return
	}
	if v, ok := b.ra.GetFloatPhys(dst); ok {
		if v != reg {
			b.asm.Vec(arm64.VecOrr, v, reg, reg)
		}
		return
	}
	b.mem(arm64.StrQ, reg, regVSP, slotDisp(int(dst.Value)))
}

// vecOp describes a vector instruction that one machine instruction computes.
type vecOp struct {
	form uint8
	size uint8
	swap bool // the operands are exchanged
	not  bool // and the result inverted
	op   uint32
}

const (
	formNone = iota
	form3    // arm64.Vec3
	formF3   // arm64.VecF3
	form2    // arm64.Vec2
	formF2   // arm64.VecF2
)

const firstVecKind = ir.InstV128Const

var vecOps [ir.InstGlobalSet128 - firstVecKind + 1]vecOp

func init() {
	const B, H, S, D = arm64.B, arm64.H, arm64.S, arm64.D
	set := func(k ir.InstKind, o vecOp) { vecOps[k-firstVecKind] = o }
	bin := func(op arm64.Vec3, size uint8, ks ...ir.InstKind) {
		for i, k := range ks {
			set(k, vecOp{form: form3, size: size + uint8(i), op: uint32(op)})
		}
	}
	// The operations on every lane size from the given one up, in order.
	bin(arm64.VAdd, B, ir.InstI8x16Add, ir.InstI16x8Add, ir.InstI32x4Add, ir.InstI64x2Add)
	bin(arm64.VSub, B, ir.InstI8x16Sub, ir.InstI16x8Sub, ir.InstI32x4Sub, ir.InstI64x2Sub)
	bin(arm64.VMul, H, ir.InstI16x8Mul, ir.InstI32x4Mul)
	bin(arm64.VSqadd, B, ir.InstI8x16AddSatS, ir.InstI16x8AddSatS)
	bin(arm64.VUqadd, B, ir.InstI8x16AddSatU, ir.InstI16x8AddSatU)
	bin(arm64.VSqsub, B, ir.InstI8x16SubSatS, ir.InstI16x8SubSatS)
	bin(arm64.VUqsub, B, ir.InstI8x16SubSatU, ir.InstI16x8SubSatU)
	bin(arm64.VSmin, B, ir.InstI8x16MinS, ir.InstI16x8MinS, ir.InstI32x4MinS)
	bin(arm64.VUmin, B, ir.InstI8x16MinU, ir.InstI16x8MinU, ir.InstI32x4MinU)
	bin(arm64.VSmax, B, ir.InstI8x16MaxS, ir.InstI16x8MaxS, ir.InstI32x4MaxS)
	bin(arm64.VUmax, B, ir.InstI8x16MaxU, ir.InstI16x8MaxU, ir.InstI32x4MaxU)
	bin(arm64.VUrhadd, B, ir.InstI8x16AvgrU, ir.InstI16x8AvgrU)
	bin(arm64.VSqrdmulh, H, ir.InstI16x8Q15mulrSatS)
	// The widening multiplies take the size of their operands' lanes.
	bin(arm64.VSmull, B, ir.InstI16x8ExtmulLowI8x16S, ir.InstI32x4ExtmulLowI16x8S, ir.InstI64x2ExtmulLowI32x4S)
	bin(arm64.VUmull, B, ir.InstI16x8ExtmulLowI8x16U, ir.InstI32x4ExtmulLowI16x8U, ir.InstI64x2ExtmulLowI32x4U)
	bin(arm64.VSmull|arm64.VecHigh, B, ir.InstI16x8ExtmulHighI8x16S, ir.InstI32x4ExtmulHighI16x8S, ir.InstI64x2ExtmulHighI32x4S)
	bin(arm64.VUmull|arm64.VecHigh, B, ir.InstI16x8ExtmulHighI8x16U, ir.InstI32x4ExtmulHighI16x8U, ir.InstI64x2ExtmulHighI32x4U)
	bin(arm64.Vec3(arm64.VecAnd), 0, ir.InstV128And)
	bin(arm64.Vec3(arm64.VecBic), 0, ir.InstV128AndNot)
	bin(arm64.Vec3(arm64.VecOrr), 0, ir.InstV128Or)
	bin(arm64.Vec3(arm64.VecEor), 0, ir.InstV128Xor)

	// Comparisons: less-than is greater-than with the operands exchanged.
	cmp := func(size uint8, eq, ne, ltS, ltU, gtS, gtU, leS, leU, geS, geU ir.InstKind) {
		c := func(k ir.InstKind, op arm64.Vec3, swap, not bool) {
			if k != 0 {
				set(k, vecOp{form: form3, size: size, op: uint32(op), swap: swap, not: not})
			}
		}
		c(eq, arm64.VCmeq, false, false)
		c(ne, arm64.VCmeq, false, true)
		c(gtS, arm64.VCmgt, false, false)
		c(ltS, arm64.VCmgt, true, false)
		c(gtU, arm64.VCmhi, false, false)
		c(ltU, arm64.VCmhi, true, false)
		c(geS, arm64.VCmge, false, false)
		c(leS, arm64.VCmge, true, false)
		c(geU, arm64.VCmhs, false, false)
		c(leU, arm64.VCmhs, true, false)
	}
	cmp(B, ir.InstI8x16Eq, ir.InstI8x16Ne, ir.InstI8x16LtS, ir.InstI8x16LtU, ir.InstI8x16GtS, ir.InstI8x16GtU,
		ir.InstI8x16LeS, ir.InstI8x16LeU, ir.InstI8x16GeS, ir.InstI8x16GeU)
	cmp(H, ir.InstI16x8Eq, ir.InstI16x8Ne, ir.InstI16x8LtS, ir.InstI16x8LtU, ir.InstI16x8GtS, ir.InstI16x8GtU,
		ir.InstI16x8LeS, ir.InstI16x8LeU, ir.InstI16x8GeS, ir.InstI16x8GeU)
	cmp(S, ir.InstI32x4Eq, ir.InstI32x4Ne, ir.InstI32x4LtS, ir.InstI32x4LtU, ir.InstI32x4GtS, ir.InstI32x4GtU,
		ir.InstI32x4LeS, ir.InstI32x4LeU, ir.InstI32x4GeS, ir.InstI32x4GeU)
	cmp(D, ir.InstI64x2Eq, ir.InstI64x2Ne, ir.InstI64x2LtS, 0, ir.InstI64x2GtS, 0, ir.InstI64x2LeS, 0, ir.InstI64x2GeS, 0)

	un := func(op arm64.Vec2, size uint8, ks ...ir.InstKind) {
		for i, k := range ks {
			set(k, vecOp{form: form2, size: size + uint8(i), op: uint32(op)})
		}
	}
	un(arm64.VAbs, B, ir.InstI8x16Abs, ir.InstI16x8Abs, ir.InstI32x4Abs, ir.InstI64x2Abs)
	un(arm64.VNeg, B, ir.InstI8x16Neg, ir.InstI16x8Neg, ir.InstI32x4Neg, ir.InstI64x2Neg)
	un(arm64.VCnt, B, ir.InstI8x16Popcnt)
	un(arm64.VNot, B, ir.InstV128Not)
	un(arm64.VSaddlp, B, ir.InstI16x8ExtaddPairwiseI8x16S, ir.InstI32x4ExtaddPairwiseI16x8S)
	un(arm64.VUaddlp, B, ir.InstI16x8ExtaddPairwiseI8x16U, ir.InstI32x4ExtaddPairwiseI16x8U)

	// Floats: the single-precision kind, then the double-precision one.
	fbin := func(op arm64.VecF3, swap, not bool, k32, k64 ir.InstKind) {
		set(k32, vecOp{form: formF3, size: S, op: uint32(op), swap: swap, not: not})
		set(k64, vecOp{form: formF3, size: D, op: uint32(op), swap: swap, not: not})
	}
	fbin(arm64.VFadd, false, false, ir.InstF32x4Add, ir.InstF64x2Add)
	fbin(arm64.VFsub, false, false, ir.InstF32x4Sub, ir.InstF64x2Sub)
	fbin(arm64.VFmul, false, false, ir.InstF32x4Mul, ir.InstF64x2Mul)
	fbin(arm64.VFdiv, false, false, ir.InstF32x4Div, ir.InstF64x2Div)
	fbin(arm64.VFmin, false, false, ir.InstF32x4Min, ir.InstF64x2Min)
	fbin(arm64.VFmax, false, false, ir.InstF32x4Max, ir.InstF64x2Max)
	fbin(arm64.VFcmeq, false, false, ir.InstF32x4Eq, ir.InstF64x2Eq)
	fbin(arm64.VFcmeq, false, true, ir.InstF32x4Ne, ir.InstF64x2Ne)
	fbin(arm64.VFcmgt, false, false, ir.InstF32x4Gt, ir.InstF64x2Gt)
	fbin(arm64.VFcmgt, true, false, ir.InstF32x4Lt, ir.InstF64x2Lt)
	fbin(arm64.VFcmge, false, false, ir.InstF32x4Ge, ir.InstF64x2Ge)
	fbin(arm64.VFcmge, true, false, ir.InstF32x4Le, ir.InstF64x2Le)

	fun := func(op arm64.VecF2, k32, k64 ir.InstKind) {
		set(k32, vecOp{form: formF2, size: S, op: uint32(op)})
		if k64 != 0 {
			set(k64, vecOp{form: formF2, size: D, op: uint32(op)})
		}
	}
	fun(arm64.VFabs, ir.InstF32x4Abs, ir.InstF64x2Abs)
	fun(arm64.VFneg, ir.InstF32x4Neg, ir.InstF64x2Neg)
	fun(arm64.VFsqrt, ir.InstF32x4Sqrt, ir.InstF64x2Sqrt)
	fun(arm64.VFrintp, ir.InstF32x4Ceil, ir.InstF64x2Ceil)
	fun(arm64.VFrintm, ir.InstF32x4Floor, ir.InstF64x2Floor)
	fun(arm64.VFrintz, ir.InstF32x4Trunc, ir.InstF64x2Trunc)
	fun(arm64.VFrintn, ir.InstF32x4Nearest, ir.InstF64x2Nearest)
	// The saturating conversion is the instruction's own: NaN gives zero.
	fun(arm64.VFcvtzs, ir.InstI32x4TruncSatF32x4S, 0)
	fun(arm64.VFcvtzu, ir.InstI32x4TruncSatF32x4U, 0)
	fun(arm64.VScvtf, ir.InstF32x4ConvertI32x4S, 0)
	fun(arm64.VUcvtf, ir.InstF32x4ConvertI32x4U, 0)
}

// assembleVector emits a vector instruction, and reports false for any other.
func (b *Backend) assembleVector(inst ir.Inst) bool {
	k := inst.Kind
	if k < firstVecKind || k > ir.InstGlobalSet128 {
		return false
	}
	a := b.asm
	dst := inst.Dst
	var a1, a2 ir.Arg
	if len(inst.Args) > 0 {
		a1 = inst.Args[0]
	}
	if len(inst.Args) > 1 {
		a2 = inst.Args[1]
	}

	if o := vecOps[k-firstVecKind]; o.form != formNone {
		vn := b.useV(a1, vecA)
		d := b.dstVec(dst, vecC)
		switch o.form {
		case form2:
			a.V2(arm64.Vec2(o.op), o.size, d, vn)
		case formF2:
			a.VF2(arm64.VecF2(o.op), o.size, d, vn)
		default:
			vm := b.useV(a2, vecB)
			if o.swap {
				vn, vm = vm, vn
			}
			if o.form == form3 {
				a.V3(arm64.Vec3(o.op), o.size, d, vn, vm)
			} else {
				a.VF3(arm64.VecF3(o.op), o.size, d, vn, vm)
			}
			if o.not {
				a.V2(arm64.VNot, arm64.B, d, d)
			}
		}
		b.putV(dst, d)
		return true
	}

	switch k {
	case ir.InstV128Const, ir.InstV128Mov:
		if v, ok := b.ra.GetFloatPhys(dst); ok {
			b.loadV(a1, v)
		} else {
			b.putV(dst, b.useV(a1, vecA))
		}

	// --- Memory ---
	case ir.InstV128Load:
		m := b.wasmAddr(arm64.LdrQ, a1, uint64(uint32(a2.Value)), 16, false)
		d := b.dstVec(dst, vecA)
		b.access(arm64.LdrQ, d, m)
		b.putV(dst, d)
	case ir.InstV128Store:
		m := b.wasmAddr(arm64.StrQ, a1, uint64(uint32(a2.Value)), 16, true)
		b.access(arm64.StrQ, b.useV(inst.Args[2], vecA), m)
	case ir.InstV128Load8x8S, ir.InstV128Load8x8U, ir.InstV128Load16x4S, ir.InstV128Load16x4U,
		ir.InstV128Load32x2S, ir.InstV128Load32x2U:
		n := int(k - ir.InstV128Load8x8S)
		m := b.wasmAddr(arm64.LdrD, a1, uint64(uint32(a2.Value)), 8, false)
		b.access(arm64.LdrD, vecA, m)
		d := b.dstVec(dst, vecA)
		a.VExtend(n%2 == 0, false, uint8(n/2), d, vecA)
		b.putV(dst, d)
	case ir.InstV128Load8Splat, ir.InstV128Load16Splat, ir.InstV128Load32Splat, ir.InstV128Load64Splat:
		size := uint8(k - ir.InstV128Load8Splat)
		m := b.wasmAddr(laneLoad[size], a1, uint64(uint32(a2.Value)), 1<<size, false)
		b.access(laneLoad[size], tmpA, m)
		d := b.dstVec(dst, vecA)
		a.VDup(size, d, tmpA)
		b.putV(dst, d)
	case ir.InstV128Load32Zero, ir.InstV128Load64Zero:
		// A scalar load clears the rest of the register.
		op, size := arm64.LdrS, int64(4)
		if k == ir.InstV128Load64Zero {
			op, size = arm64.LdrD, 8
		}
		m := b.wasmAddr(op, a1, uint64(uint32(a2.Value)), size, false)
		d := b.dstVec(dst, vecA)
		b.access(op, d, m)
		b.putV(dst, d)
	case ir.InstV128Load8Lane, ir.InstV128Load16Lane, ir.InstV128Load32Lane, ir.InstV128Load64Lane:
		// [addr, offset, vector, lane]
		size := uint8(k - ir.InstV128Load8Lane)
		m := b.wasmAddr(laneLoad[size], a1, uint64(uint32(a2.Value)), 1<<size, false)
		b.access(laneLoad[size], tmpA, m)
		d := b.copyV(dst, inst.Args[2])
		a.VIns(size, d, uint8(inst.Args[3].Value), tmpA)
		b.putV(dst, d)
	case ir.InstV128Store8Lane, ir.InstV128Store16Lane, ir.InstV128Store32Lane, ir.InstV128Store64Lane:
		size := uint8(k - ir.InstV128Store8Lane)
		m := b.wasmAddr(laneStore[size], a1, uint64(uint32(a2.Value)), 1<<size, true)
		a.VUmov(size, tmpA, b.useV(inst.Args[2], vecA), uint8(inst.Args[3].Value))
		b.access(laneStore[size], tmpA, m)

	case ir.InstGlobalGet128:
		b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetGlobals)
		d := b.dstVec(dst, vecA)
		b.mem(arm64.LdrQ, d, tmpC, int32(a1.Value*16))
		b.putV(dst, d)
	case ir.InstGlobalSet128:
		v := b.useV(a2, vecA)
		b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetGlobals)
		b.mem(arm64.StrQ, v, tmpC, int32(a1.Value*16))

	// --- Bits and tests ---
	case ir.InstV128Bitselect:
		// [v1, v2, mask]: v1's bits where the mask is set, v2's elsewhere.
		v1 := b.useV(a1, vecA)
		v2 := b.useV(a2, vecB)
		b.loadV(inst.Args[2], vecC)
		a.Vec(arm64.VecBsl, vecC, v1, v2)
		b.putV(dst, vecC)
	case ir.InstV128AnyTrue:
		a.V2(arm64.VUmaxv, arm64.S, vecB, b.useV(a1, vecA))
		b.setFromLane(dst, vecB, arm64.NE)
	case ir.InstI8x16AllTrue, ir.InstI16x8AllTrue, ir.InstI32x4AllTrue:
		a.V2(arm64.VUminv, uint8(k-ir.InstI8x16AllTrue), vecB, b.useV(a1, vecA))
		b.setFromLane(dst, vecB, arm64.NE)
	case ir.InstI64x2AllTrue:
		// No lane is zero: none of the comparisons with zero is true.
		a.V2(arm64.VCmeq0, arm64.D, vecB, b.useV(a1, vecA))
		a.V2(arm64.VUmaxv, arm64.S, vecB, vecB)
		b.setFromLane(dst, vecB, arm64.EQ)
	case ir.InstI8x16Bitmask, ir.InstI16x8Bitmask, ir.InstI32x4Bitmask:
		// Each lane's top bit becomes its lowest; then pairs of lanes fold, each
		// adding its upper lane's bits above its lower lane's, until each half of the
		// vector has its bits in its low byte.
		size := uint8(k - ir.InstI8x16Bitmask)
		bits := uint8(8) << size
		a.VShiftImm(arm64.VUshr, size, vecB, b.useV(a1, vecA), bits-1)
		n := uint8(1) // the bits gathered in each lane
		for s := size + 1; s <= arm64.D; s++ {
			a.VShiftImm(arm64.VUsra, s, vecB, vecB, (4<<s)-n)
			n *= 2
		}
		a.VUmov(arm64.B, tmpA, vecB, 0)
		a.VUmov(arm64.B, tmpB, vecB, 8)
		d := b.dstInt(dst, regRet)
		a.AddShifted(false, d, tmpA, tmpB, arm64.LSL, n)
		b.putInt(dst, d, false)
	case ir.InstI64x2Bitmask:
		v := b.useV(a1, vecA)
		a.VUmov(arm64.D, tmpA, v, 0)
		a.VUmov(arm64.D, tmpB, v, 1)
		a.LsrImm(true, tmpA, tmpA, 63)
		a.LsrImm(true, tmpB, tmpB, 63)
		d := b.dstInt(dst, regRet)
		a.AddShifted(false, d, tmpA, tmpB, arm64.LSL, 1)
		b.putInt(dst, d, false)

	// --- Lanes ---
	case ir.InstI8x16Splat, ir.InstI16x8Splat, ir.InstI32x4Splat, ir.InstI64x2Splat:
		size := uint8(k - ir.InstI8x16Splat)
		r := b.useInt(a1, size == arm64.D, tmpA)
		d := b.dstVec(dst, vecA)
		a.VDup(size, d, r)
		b.putV(dst, d)
	case ir.InstF32x4Splat, ir.InstF64x2Splat:
		size := uint8(arm64.S + (k - ir.InstF32x4Splat))
		v := b.useVec(a1, size == arm64.D, vecA)
		d := b.dstVec(dst, vecA)
		a.VDupLane(size, d, v, 0)
		b.putV(dst, d)
	case ir.InstI8x16ExtractLaneS, ir.InstI16x8ExtractLaneS:
		size := uint8(arm64.B)
		if k == ir.InstI16x8ExtractLaneS {
			size = arm64.H
		}
		d := b.dstInt(dst, regRet)
		a.VSmov(size, d, b.useV(a1, vecA), uint8(a2.Value))
		b.putInt(dst, d, false)
	case ir.InstI8x16ExtractLaneU, ir.InstI16x8ExtractLaneU, ir.InstI32x4ExtractLane, ir.InstI64x2ExtractLane:
		size := uint8(arm64.B)
		switch k {
		case ir.InstI16x8ExtractLaneU:
			size = arm64.H
		case ir.InstI32x4ExtractLane:
			size = arm64.S
		case ir.InstI64x2ExtractLane:
			size = arm64.D
		}
		d := b.dstInt(dst, regRet)
		a.VUmov(size, d, b.useV(a1, vecA), uint8(a2.Value))
		b.putInt(dst, d, size == arm64.D)
	case ir.InstF32x4ExtractLane, ir.InstF64x2ExtractLane:
		size := uint8(arm64.S)
		if k == ir.InstF64x2ExtractLane {
			size = arm64.D
		}
		v := b.useV(a1, vecA)
		d := b.dstVec(dst, vecA)
		a.VLane(size, d, v, uint8(a2.Value))
		b.putVec(dst, d, size == arm64.D)
	case ir.InstI8x16ReplaceLane, ir.InstI16x8ReplaceLane, ir.InstI32x4ReplaceLane, ir.InstI64x2ReplaceLane:
		// [vector, value, lane]
		size := uint8(arm64.B)
		switch k {
		case ir.InstI16x8ReplaceLane:
			size = arm64.H
		case ir.InstI32x4ReplaceLane:
			size = arm64.S
		case ir.InstI64x2ReplaceLane:
			size = arm64.D
		}
		r := b.useInt(a2, size == arm64.D, tmpA)
		d := b.copyV(dst, a1)
		a.VIns(size, d, uint8(inst.Args[2].Value), r)
		b.putV(dst, d)
	case ir.InstF32x4ReplaceLane, ir.InstF64x2ReplaceLane:
		size := uint8(arm64.S)
		if k == ir.InstF64x2ReplaceLane {
			size = arm64.D
		}
		f := b.useVec(a2, size == arm64.D, vecB)
		b.loadV(a1, vecC)
		a.VInsLane(size, vecC, uint8(inst.Args[2].Value), f, 0)
		b.putV(dst, vecC)

	case ir.InstI8x16Shuffle:
		// [v1, v2, lanes]: each result byte is one of the 32 bytes of v1 and v2.
		lanes := b.vecConst(inst.Args[2])
		two := false
		for _, l := range lanes {
			two = two || l >= 16
		}
		if !two {
			v := b.useV(a1, vecA)
			b.loadVecConst(lanes, vecC)
			d := b.dstVec(dst, vecC)
			a.VTbl(false, d, v, vecC)
			b.putV(dst, d)
			break
		}
		// A table of two registers is a register and the one after it.
		b.loadV(a1, vecA)
		b.loadV(a2, vecB)
		b.loadVecConst(lanes, vecC)
		d := b.dstVec(dst, vecC)
		a.VTbl(true, d, vecA, vecC)
		b.putV(dst, d)
	case ir.InstI8x16Swizzle:
		// An index past the table gives zero, as WebAssembly wants.
		vn := b.useV(a1, vecA)
		vm := b.useV(a2, vecB)
		d := b.dstVec(dst, vecC)
		a.VTbl(false, d, vn, vm)
		b.putV(dst, d)

	// --- Arithmetic of more than one instruction ---
	case ir.InstI64x2Mul:
		// There is no 64-bit vector multiply: the lanes go through general registers.
		vn := b.useV(a1, vecA)
		vm := b.useV(a2, vecB)
		a.FmovFromFloat(true, tmpA, vn)
		a.FmovFromFloat(true, tmpB, vm)
		a.Mul(true, tmpA, tmpA, tmpB)
		a.VUmov(arm64.D, tmpB, vn, 1)
		a.VUmov(arm64.D, tmpC, vm, 1)
		a.Mul(true, tmpB, tmpB, tmpC)
		d := b.dstVec(dst, vecC)
		a.FmovToFloat(true, d, tmpA)
		a.VIns(arm64.D, d, 1, tmpB)
		b.putV(dst, d)
	case ir.InstI8x16Shl, ir.InstI8x16ShrS, ir.InstI8x16ShrU,
		ir.InstI16x8Shl, ir.InstI16x8ShrS, ir.InstI16x8ShrU,
		ir.InstI32x4Shl, ir.InstI32x4ShrS, ir.InstI32x4ShrU,
		ir.InstI64x2Shl, ir.InstI64x2ShrS, ir.InstI64x2ShrU:
		b.assembleVectorShift(inst)
	case ir.InstI32x4DotI16x8S:
		vn := b.useV(a1, vecA)
		vm := b.useV(a2, vecB)
		a.V3(arm64.VSmull, arm64.H, vecC, vn, vm)
		a.V3(arm64.VSmull|arm64.VecHigh, arm64.H, vecD, vn, vm)
		d := b.dstVec(dst, vecC)
		a.V3(arm64.VAddp, arm64.S, d, vecC, vecD)
		b.putV(dst, d)
	case ir.InstF32x4PMin, ir.InstF64x2PMin, ir.InstF32x4PMax, ir.InstF64x2PMax:
		// pmin is b < a ? b : a, and pmax a < b ? b : a.
		size := uint8(arm64.S)
		if k == ir.InstF64x2PMin || k == ir.InstF64x2PMax {
			size = arm64.D
		}
		vn := b.useV(a1, vecA)
		vm := b.useV(a2, vecB)
		if k == ir.InstF32x4PMin || k == ir.InstF64x2PMin {
			a.VF3(arm64.VFcmgt, size, vecC, vn, vm)
		} else {
			a.VF3(arm64.VFcmgt, size, vecC, vm, vn)
		}
		a.Vec(arm64.VecBsl, vecC, vm, vn)
		b.putV(dst, vecC)

	// --- Conversions ---
	case ir.InstI8x16NarrowI16x8S, ir.InstI8x16NarrowI16x8U, ir.InstI16x8NarrowI32x4S, ir.InstI16x8NarrowI32x4U:
		// The operands are signed whatever the result is.
		n := int(k - ir.InstI8x16NarrowI16x8S)
		op := arm64.VSqxtn
		if n%2 == 1 {
			op = arm64.VSqxtun
		}
		vn := b.useV(a1, vecA)
		vm := b.useV(a2, vecB)
		a.V2(op, uint8(n/2), vecC, vn)
		a.V2(op|arm64.VecHigh, uint8(n/2), vecC, vm)
		b.putV(dst, vecC)
	case ir.InstI16x8ExtendLowI8x16S, ir.InstI16x8ExtendHighI8x16S, ir.InstI16x8ExtendLowI8x16U, ir.InstI16x8ExtendHighI8x16U,
		ir.InstI32x4ExtendLowI16x8S, ir.InstI32x4ExtendHighI16x8S, ir.InstI32x4ExtendLowI16x8U, ir.InstI32x4ExtendHighI16x8U,
		ir.InstI64x2ExtendLowI32x4S, ir.InstI64x2ExtendHighI32x4S, ir.InstI64x2ExtendLowI32x4U, ir.InstI64x2ExtendHighI32x4U:
		// Four kinds per size: low signed, high signed, low unsigned, high unsigned.
		n := int(k - ir.InstI16x8ExtendLowI8x16S)
		v := b.useV(a1, vecA)
		d := b.dstVec(dst, vecA)
		a.VExtend(n%4 < 2, n%2 == 1, uint8(n/4), d, v)
		b.putV(dst, d)
	case ir.InstI32x4TruncSatF64x2SZero, ir.InstI32x4TruncSatF64x2UZero:
		// To 64-bit integers, then narrowed with saturation: the high half is zero.
		conv, narrow := arm64.VFcvtzs, arm64.VSqxtn
		if k == ir.InstI32x4TruncSatF64x2UZero {
			conv, narrow = arm64.VFcvtzu, arm64.VUqxtn
		}
		a.VF2(conv, arm64.D, vecB, b.useV(a1, vecA))
		d := b.dstVec(dst, vecA)
		a.V2(narrow, arm64.S, d, vecB)
		b.putV(dst, d)
	case ir.InstF64x2ConvertLowI32x4S, ir.InstF64x2ConvertLowI32x4U:
		signed := k == ir.InstF64x2ConvertLowI32x4S
		conv := arm64.VUcvtf
		if signed {
			conv = arm64.VScvtf
		}
		a.VExtend(signed, false, arm64.S, vecB, b.useV(a1, vecA))
		d := b.dstVec(dst, vecA)
		a.VF2(conv, arm64.D, d, vecB)
		b.putV(dst, d)
	case ir.InstF32x4DemoteF64x2Zero:
		v := b.useV(a1, vecA)
		d := b.dstVec(dst, vecA)
		a.VFcvtn(d, v)
		b.putV(dst, d)
	case ir.InstF64x2PromoteLowF32x4Zero:
		v := b.useV(a1, vecA)
		d := b.dstVec(dst, vecA)
		a.VFcvtl(d, v)
		b.putV(dst, d)

	default:
		return false
	}
	return true
}

var laneLoad = [4]arm64.MemOp{arm64.Ldrb, arm64.Ldrh, arm64.Ldrw, arm64.Ldrx}
var laneStore = [4]arm64.MemOp{arm64.Strb, arm64.Strh, arm64.Strw, arm64.Strx}

// copyV returns a register holding a copy of the vector src that the caller may
// change before putV makes it dst: dst's register, or vecC.
func (b *Backend) copyV(dst, src ir.Arg) uint8 {
	d := b.dstVec(dst, vecC)
	b.loadV(src, d)
	return d
}

// setFromLane sets dst to whether the low 32 bits of vector register v compare with
// zero as cond says.
func (b *Backend) setFromLane(dst ir.Arg, v uint8, cond arm64.Cond) {
	a := b.asm
	a.FmovFromFloat(false, tmpA, v)
	a.CmpImm(false, tmpA, 0)
	d := b.dstInt(dst, regRet)
	a.Cset(d, cond)
	b.putInt(dst, d, false)
}

// assembleVectorShift emits a shift of every lane by a scalar count, taken modulo the
// lane's width. A shift by a variable is the shift left by a vector of counts, which
// shifts right when they are negative.
func (b *Backend) assembleVectorShift(inst ir.Inst) {
	a := b.asm
	n := int(inst.Kind - ir.InstI8x16Shl)
	size, kind := uint8(n/3), n%3 // shl, shr_s, shr_u
	bits := uint8(8) << size
	vn := b.useV(inst.Args[0], vecA)
	count := inst.Args[1]
	d := b.dstVec(inst.Dst, vecC)
	if isConst(count) {
		c := uint8(count.Value) & (bits - 1)
		switch {
		case c == 0:
			if d != vn {
				a.Vec(arm64.VecOrr, d, vn, vn)
			}
		case kind == 0:
			a.VShiftImm(arm64.VShl, size, d, vn, c)
		case kind == 1:
			a.VShiftImm(arm64.VSshr, size, d, vn, c)
		default:
			a.VShiftImm(arm64.VUshr, size, d, vn, c)
		}
		b.putV(inst.Dst, d)
		return
	}
	r := b.useInt(count, false, tmpA)
	a.LogicImm(arm64.AndImm, false, tmpA, r, uint64(bits-1))
	if kind != 0 {
		a.Neg(false, tmpA, tmpA)
	}
	a.VDup(size, vecB, tmpA)
	op := arm64.VUshl
	if kind == 1 {
		op = arm64.VSshl
	}
	a.V3(op, size, d, vn, vecB)
	b.putV(inst.Dst, d)
}

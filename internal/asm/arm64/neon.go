package arm64

// Vector instructions on the 128-bit registers (Advanced SIMD). An instruction on
// lanes takes their size as B, H, S or D; one on floats takes S or D.

// Lane sizes: log2 of the lane's bytes.
const (
	B = 0
	H = 1
	S = 2
	D = 3
)

// fsz is the size bit of a float vector instruction.
func fsz(size uint8) uint32 {
	if size == D {
		return 1 << 22
	}
	return 0
}

// Vec3 is a vector instruction of two operands: vd = vn op vm, lane by lane.
type Vec3 uint32

const (
	VAdd      Vec3 = 0x4E208400
	VSub      Vec3 = 0x6E208400
	VMul      Vec3 = 0x4E209C00 // not for D lanes
	VCmeq     Vec3 = 0x6E208C00
	VCmgt     Vec3 = 0x4E203400 // signed >
	VCmhi     Vec3 = 0x6E203400 // unsigned >
	VCmge     Vec3 = 0x4E203C00 // signed >=
	VCmhs     Vec3 = 0x6E203C00 // unsigned >=
	VSqadd    Vec3 = 0x4E200C00
	VUqadd    Vec3 = 0x6E200C00
	VSqsub    Vec3 = 0x4E202C00
	VUqsub    Vec3 = 0x6E202C00
	VSmin     Vec3 = 0x4E206C00
	VUmin     Vec3 = 0x6E206C00
	VSmax     Vec3 = 0x4E206400
	VUmax     Vec3 = 0x6E206400
	VUrhadd   Vec3 = 0x6E201400 // unsigned rounding average
	VSshl     Vec3 = 0x4E204400 // shift left by vm's signed lanes: right when negative
	VUshl     Vec3 = 0x6E204400
	VSqrdmulh Vec3 = 0x6E20B400
	VAddp     Vec3 = 0x4E20BC00 // sums of adjacent pairs, of vn then of vm
	// Widening multiplies of the low halves; size is the operands' lane. VecHigh takes
	// the high halves.
	VSmull Vec3 = 0x0E20C000
	VUmull Vec3 = 0x2E20C000
)

// VecHigh makes a widening or narrowing instruction its "2" form, which reads or
// writes the high half of the narrow vector.
const VecHigh = 1 << 30

// V3 emits vd = vn op vm on lanes of the given size.
func (a *Assembler) V3(op Vec3, size, vd, vn, vm uint8) {
	a.emit(uint32(op) | uint32(size)<<22 | r(vm)<<16 | r(vn)<<5 | r(vd))
}

// VecF3 is a vector instruction of two float operands.
type VecF3 uint32

const (
	VFadd  VecF3 = 0x4E20D400
	VFsub  VecF3 = 0x4EA0D400
	VFmul  VecF3 = 0x6E20DC00
	VFdiv  VecF3 = 0x6E20FC00
	VFmax  VecF3 = 0x4E20F400
	VFmin  VecF3 = 0x4EA0F400
	VFcmeq VecF3 = 0x4E20E400
	VFcmge VecF3 = 0x6E20E400
	VFcmgt VecF3 = 0x6EA0E400
)

// VF3 emits vd = vn op vm on float lanes of size S or D.
func (a *Assembler) VF3(op VecF3, size, vd, vn, vm uint8) {
	a.emit(uint32(op) | fsz(size) | r(vm)<<16 | r(vn)<<5 | r(vd))
}

// Vec2 is a vector instruction of one operand.
type Vec2 uint32

const (
	VAbs    Vec2 = 0x4E20B800
	VNeg    Vec2 = 0x6E20B800
	VCnt    Vec2 = 0x4E205800 // set bits per byte: size B only
	VNot    Vec2 = 0x6E205800 // size B only
	VCmeq0  Vec2 = 0x4E209800 // lane == 0
	VSaddlp Vec2 = 0x4E202800 // sums of adjacent pairs, twice as wide; size is the operand's lane
	VUaddlp Vec2 = 0x6E202800
	VAddv   Vec2 = 0x4E31B800 // the sum of all lanes, in the low lane (not for D)
	VUminv  Vec2 = 0x6E31A800 // the smallest lane, in the low lane (not for D)
	VUmaxv  Vec2 = 0x6E30A800
	// Narrowing with saturation to the low half of vd, clearing the high half; size is
	// the result's lane. With VecHigh the high half is written and the low one kept.
	VSqxtn  Vec2 = 0x0E214800 // signed to signed
	VUqxtn  Vec2 = 0x2E214800 // unsigned to unsigned
	VSqxtun Vec2 = 0x2E212800 // signed to unsigned
)

// V2 emits vd = op vn on lanes of the given size.
func (a *Assembler) V2(op Vec2, size, vd, vn uint8) {
	a.emit(uint32(op) | uint32(size)<<22 | r(vn)<<5 | r(vd))
}

// VecF2 is a vector instruction of one float operand, or a conversion.
type VecF2 uint32

const (
	VFabs   VecF2 = 0x4EA0F800
	VFneg   VecF2 = 0x6EA0F800
	VFsqrt  VecF2 = 0x6EA1F800
	VFrintn VecF2 = 0x4E218800 // to nearest, ties to even
	VFrintm VecF2 = 0x4E219800 // down
	VFrintp VecF2 = 0x4EA18800 // up
	VFrintz VecF2 = 0x4EA19800 // toward zero
	VFcvtzs VecF2 = 0x4EA1B800 // to signed integers of the same width, saturating; NaN is 0
	VFcvtzu VecF2 = 0x6EA1B800
	VScvtf  VecF2 = 0x4E21D800 // from signed integers of the same width
	VUcvtf  VecF2 = 0x6E21D800
)

// VF2 emits vd = op vn on float lanes of size S or D.
func (a *Assembler) VF2(op VecF2, size, vd, vn uint8) {
	a.emit(uint32(op) | fsz(size) | r(vn)<<5 | r(vd))
}

// VFcvtn emits vd = the two doubles of vn as singles in the low half, the rest zero;
// VFcvtl the two low singles of vn as doubles.
func (a *Assembler) VFcvtn(vd, vn uint8) { a.emit(0x0E616800 | r(vn)<<5 | r(vd)) }
func (a *Assembler) VFcvtl(vd, vn uint8) { a.emit(0x0E617800 | r(vn)<<5 | r(vd)) }

// VecShift is a vector shift by a constant.
type VecShift uint32

const (
	VShl  VecShift = 0x4F005400
	VSshr VecShift = 0x4F000400
	VUshr VecShift = 0x6F000400
	VUsra VecShift = 0x6F001400 // vd += vn >> n, unsigned
)

// VShiftImm emits vd = vn shifted by n on lanes of the given size: n is 0 to bits-1
// for VShl and 1 to bits for the right shifts.
func (a *Assembler) VShiftImm(op VecShift, size, vd, vn uint8, n uint8) {
	bits := uint32(8) << size
	imm := bits + uint32(n)
	if op != VShl {
		imm = 2*bits - uint32(n)
	}
	a.emit(uint32(op) | imm<<16 | r(vn)<<5 | r(vd))
}

// VExtend emits vd = the low half's lanes of vn, of the given size, widened to twice
// the size, sign-extended when signed; with high, the high half's lanes.
func (a *Assembler) VExtend(signed, high bool, size, vd, vn uint8) {
	op := uint32(0x2F00A400)
	if signed {
		op = 0x0F00A400
	}
	if high {
		op |= VecHigh
	}
	a.emit(op | (8<<size)<<16 | r(vn)<<5 | r(vd))
}

func laneImm5(size, idx uint8) uint32 {
	return (uint32(idx)<<(size+1) | 1<<size) << 16
}

// VDup emits vd = rn in every lane of the given size.
func (a *Assembler) VDup(size, vd, rn uint8) {
	a.emit(0x4E000C00 | laneImm5(size, 0) | r(rn)<<5 | r(vd))
}

// VDupLane emits vd = lane idx of vn in every lane.
func (a *Assembler) VDupLane(size, vd, vn, idx uint8) {
	a.emit(0x4E000400 | laneImm5(size, idx) | r(vn)<<5 | r(vd))
}

// VIns emits vd[idx] = rn, keeping the other lanes.
func (a *Assembler) VIns(size, vd, idx, rn uint8) {
	a.emit(0x4E001C00 | laneImm5(size, idx) | r(rn)<<5 | r(vd))
}

// VInsLane emits vd[idx] = vn[from], keeping the other lanes.
func (a *Assembler) VInsLane(size, vd, idx, vn, from uint8) {
	a.emit(0x6E000400 | laneImm5(size, idx) | uint32(from)<<size<<11 | r(vn)<<5 | r(vd))
}

// VUmov emits rd = lane idx of vn, zero-extended.
func (a *Assembler) VUmov(size, rd, vn, idx uint8) {
	op := uint32(0x0E003C00)
	if size == D {
		op |= 1 << 30
	}
	a.emit(op | laneImm5(size, idx) | r(vn)<<5 | r(rd))
}

// VSmov emits rd = lane idx of vn, of size B or H, sign-extended to 32 bits.
func (a *Assembler) VSmov(size, rd, vn, idx uint8) {
	a.emit(0x0E002C00 | laneImm5(size, idx) | r(vn)<<5 | r(rd))
}

// VLane emits vd = lane idx of vn as a scalar: the rest of vd is zero.
func (a *Assembler) VLane(size, vd, vn, idx uint8) {
	a.emit(0x5E000400 | laneImm5(size, idx) | r(vn)<<5 | r(vd))
}

// VTbl emits vd[i] = table[vm[i]] for each byte, or zero when the index is past the
// table: the 16 bytes of vn, or with two the 32 bytes of vn and the register after it.
func (a *Assembler) VTbl(two bool, vd, vn, vm uint8) {
	op := uint32(0x4E000000)
	if two {
		op |= 1 << 13
	}
	a.emit(op | r(vm)<<16 | r(vn)<<5 | r(vd))
}

// VMovi emits vd = imm in every byte.
func (a *Assembler) VMovi(vd uint8, imm uint8) {
	a.emit(0x4F00E400 | uint32(imm>>5)<<16 | uint32(imm&31)<<5 | r(vd))
}

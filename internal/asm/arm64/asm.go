// Package arm64 encodes AArch64 machine instructions. Every instruction is one 32-bit
// word, so the assembler is a buffer of words, labels, and the branches and literal
// loads to patch once the labels are placed.
package arm64

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

// General-purpose registers. Register 31 is the zero register in most operand
// positions (ZR) and the stack pointer in a few, which this package does not use.
const (
	X0 uint8 = iota
	X1
	X2
	X3
	X4
	X5
	X6
	X7
	X8
	X9
	X10
	X11
	X12
	X13
	X14
	X15
	X16
	X17
	X18
	X19
	X20
	X21
	X22
	X23
	X24
	X25
	X26
	X27
	X28
	X29
	X30
	ZR
)

// LR is the link register.
const LR = X30

// Float and vector registers V0-V31 are numbered 0-31 in their own operand positions.

// Cond is a condition code.
type Cond uint8

const (
	EQ Cond = iota // equal
	NE             // not equal
	HS             // unsigned higher or same (carry set)
	LO             // unsigned lower (carry clear)
	MI             // negative
	PL             // positive or zero
	VS             // overflow
	VC             // no overflow
	HI             // unsigned higher
	LS             // unsigned lower or same
	GE             // signed greater or equal
	LT             // signed less
	GT             // signed greater
	LE             // signed less or equal
)

// Invert returns the opposite condition.
func (c Cond) Invert() Cond { return c ^ 1 }

// Shift is the shift applied to the second operand of a register operation.
type Shift uint8

const (
	LSL Shift = iota
	LSR
	ASR
	ROR
)

type fixKind uint8

const (
	fixB26   fixKind = iota // b, bl: imm26 at bit 0
	fixImm19                // b.cond, cbz, cbnz, ldr literal: imm19 at bit 5
	fixImm14                // tbz, tbnz: imm14 at bit 5
	fixAdr                  // adr: immlo at bit 29, immhi at bit 5
	fixRel32                // a data word: the target's distance in bytes from label base
)

type fixup struct {
	at     int32 // index of the word to patch
	target int64 // label
	base   int64 // for fixRel32: the label the distance is measured from
	kind   fixKind
}

// Assembler accumulates the instructions of one function.
type Assembler struct {
	code   []uint32
	labels map[int64]int32 // label -> word index
	fixups []fixup
}

// NewAssembler returns an empty assembler.
func NewAssembler() *Assembler {
	return &Assembler{labels: make(map[int64]int32)}
}

// Reset discards everything emitted.
func (a *Assembler) Reset() {
	a.code = a.code[:0]
	clear(a.labels)
	a.fixups = a.fixups[:0]
}

// Len returns the number of bytes emitted so far.
func (a *Assembler) Len() int { return len(a.code) * 4 }

// Label places label at the current position.
func (a *Assembler) Label(label int64) { a.labels[label] = int32(len(a.code)) }

// LabelOffset returns the byte offset of a placed label, or -1.
func (a *Assembler) LabelOffset(label int64) int {
	if w, ok := a.labels[label]; ok {
		return int(w) * 4
	}
	return -1
}

// Word emits a raw word: an instruction or data.
func (a *Assembler) Word(w uint32) { a.code = append(a.code, w) }

func (a *Assembler) emit(w uint32) { a.code = append(a.code, w) }

func (a *Assembler) fix(kind fixKind, target int64) {
	a.fixups = append(a.fixups, fixup{at: int32(len(a.code)), target: target, kind: kind})
}

// ErrRange is the error of Link for a label out of an instruction's reach.
var ErrRange = errors.New("arm64: label out of range")

// Link resolves every reference to a label. It fails if a label was never placed or
// is out of an instruction's reach.
func (a *Assembler) Link() error {
	for _, f := range a.fixups {
		t, ok := a.labels[f.target]
		if !ok {
			return fmt.Errorf("arm64: undefined label %d", f.target)
		}
		d := int64(t) - int64(f.at) // in words
		w := &a.code[f.at]
		switch f.kind {
		case fixB26:
			if d < -1<<25 || d >= 1<<25 {
				return fmt.Errorf("%w: branch of %d bytes", ErrRange, d*4)
			}
			*w |= uint32(d) & 0x03FFFFFF
		case fixImm19:
			if d < -1<<18 || d >= 1<<18 {
				return fmt.Errorf("%w: conditional branch or literal of %d bytes", ErrRange, d*4)
			}
			*w |= (uint32(d) & 0x7FFFF) << 5
		case fixImm14:
			if d < -1<<13 || d >= 1<<13 {
				return fmt.Errorf("%w: test-bit branch of %d bytes", ErrRange, d*4)
			}
			*w |= (uint32(d) & 0x3FFF) << 5
		case fixAdr:
			b := d * 4
			if b < -1<<20 || b >= 1<<20 {
				return fmt.Errorf("%w: address of %d bytes", ErrRange, b)
			}
			*w |= (uint32(b)&3)<<29 | (uint32(b>>2)&0x7FFFF)<<5
		case fixRel32:
			base, ok := a.labels[f.base]
			if !ok {
				return fmt.Errorf("arm64: undefined label %d", f.base)
			}
			*w = uint32(int32(t-base) * 4)
		}
	}
	a.fixups = a.fixups[:0]
	return nil
}

// Put writes the code, little-endian, into dst, which must hold Len bytes.
func (a *Assembler) Put(dst []byte) {
	for i, w := range a.code {
		binary.LittleEndian.PutUint32(dst[i*4:], w)
	}
}

func sfBit(is64 bool) uint32 {
	if is64 {
		return 1 << 31
	}
	return 0
}

func r(reg uint8) uint32 { return uint32(reg & 31) }

// --- Arithmetic ---

// Arithmetic operations of the add/sub group.
const (
	opAdd  = 0x0B000000
	opAdds = 0x2B000000
	opSub  = 0x4B000000
	opSubs = 0x6B000000
)

func (a *Assembler) addSubReg(op uint32, is64 bool, rd, rn, rm uint8, sh Shift, amount uint8) {
	a.emit(op | sfBit(is64) | uint32(sh)<<22 | r(rm)<<16 | uint32(amount&63)<<10 | r(rn)<<5 | r(rd))
}

// Add emits rd = rn + rm.
func (a *Assembler) Add(is64 bool, rd, rn, rm uint8) { a.addSubReg(opAdd, is64, rd, rn, rm, LSL, 0) }

// AddShifted emits rd = rn + (rm shifted by amount).
func (a *Assembler) AddShifted(is64 bool, rd, rn, rm uint8, sh Shift, amount uint8) {
	a.addSubReg(opAdd, is64, rd, rn, rm, sh, amount)
}

// SubShifted emits rd = rn - (rm shifted by amount). ROR is not available.
func (a *Assembler) SubShifted(is64 bool, rd, rn, rm uint8, sh Shift, amount uint8) {
	a.addSubReg(opSub, is64, rd, rn, rm, sh, amount)
}

// Sub emits rd = rn - rm.
func (a *Assembler) Sub(is64 bool, rd, rn, rm uint8) { a.addSubReg(opSub, is64, rd, rn, rm, LSL, 0) }

// Subs emits rd = rn - rm and sets the flags.
func (a *Assembler) Subs(is64 bool, rd, rn, rm uint8) { a.addSubReg(opSubs, is64, rd, rn, rm, LSL, 0) }

// Adds emits rd = rn + rm and sets the flags.
func (a *Assembler) Adds(is64 bool, rd, rn, rm uint8) { a.addSubReg(opAdds, is64, rd, rn, rm, LSL, 0) }

// Cmp sets the flags of rn - rm.
func (a *Assembler) Cmp(is64 bool, rn, rm uint8) { a.addSubReg(opSubs, is64, ZR, rn, rm, LSL, 0) }

// Neg emits rd = -rm.
func (a *Assembler) Neg(is64 bool, rd, rm uint8) { a.addSubReg(opSub, is64, rd, ZR, rm, LSL, 0) }

func (a *Assembler) addSubImm(op uint32, is64 bool, rd, rn uint8, imm uint32, shift12 bool) {
	w := op | sfBit(is64) | (imm&0xFFF)<<10 | r(rn)<<5 | r(rd)
	if shift12 {
		w |= 1 << 22
	}
	a.emit(w)
}

// AddImm emits rd = rn + imm, for imm below 4096, shifted left by 12 if shift12.
func (a *Assembler) AddImm(is64 bool, rd, rn uint8, imm uint32, shift12 bool) {
	a.addSubImm(0x11000000, is64, rd, rn, imm, shift12)
}

// SubImm emits rd = rn - imm (see AddImm).
func (a *Assembler) SubImm(is64 bool, rd, rn uint8, imm uint32, shift12 bool) {
	a.addSubImm(0x51000000, is64, rd, rn, imm, shift12)
}

// SubsImm emits rd = rn - imm and sets the flags (see AddImm).
func (a *Assembler) SubsImm(is64 bool, rd, rn uint8, imm uint32, shift12 bool) {
	a.addSubImm(0x71000000, is64, rd, rn, imm, shift12)
}

// AddsImm emits rd = rn + imm and sets the flags (see AddImm).
func (a *Assembler) AddsImm(is64 bool, rd, rn uint8, imm uint32, shift12 bool) {
	a.addSubImm(0x31000000, is64, rd, rn, imm, shift12)
}

// CmpImm sets the flags of rn - imm, for imm below 4096.
func (a *Assembler) CmpImm(is64 bool, rn uint8, imm uint32) {
	a.addSubImm(0x71000000, is64, ZR, rn, imm, false)
}

// CmnImm sets the flags of rn + imm, for imm below 4096.
func (a *Assembler) CmnImm(is64 bool, rn uint8, imm uint32) {
	a.addSubImm(0x31000000, is64, ZR, rn, imm, false)
}

// Madd emits rd = ra + rn*rm.
func (a *Assembler) Madd(is64 bool, rd, rn, rm, ra uint8) {
	a.emit(0x1B000000 | sfBit(is64) | r(rm)<<16 | r(ra)<<10 | r(rn)<<5 | r(rd))
}

// Msub emits rd = ra - rn*rm.
func (a *Assembler) Msub(is64 bool, rd, rn, rm, ra uint8) {
	a.emit(0x1B008000 | sfBit(is64) | r(rm)<<16 | r(ra)<<10 | r(rn)<<5 | r(rd))
}

// Mul emits rd = rn*rm.
func (a *Assembler) Mul(is64 bool, rd, rn, rm uint8) { a.Madd(is64, rd, rn, rm, ZR) }

// Umulh emits rd = the high 64 bits of the unsigned product rn*rm.
func (a *Assembler) Umulh(rd, rn, rm uint8) { a.emit(0x9BC07C00 | r(rm)<<16 | r(rn)<<5 | r(rd)) }

// Smulh emits rd = the high 64 bits of the signed product rn*rm.
func (a *Assembler) Smulh(rd, rn, rm uint8) { a.emit(0x9B407C00 | r(rm)<<16 | r(rn)<<5 | r(rd)) }

func (a *Assembler) dp2(op uint32, is64 bool, rd, rn, rm uint8) {
	a.emit(op | sfBit(is64) | r(rm)<<16 | r(rn)<<5 | r(rd))
}

// Udiv emits rd = rn / rm, unsigned; a division by zero gives zero.
func (a *Assembler) Udiv(is64 bool, rd, rn, rm uint8) { a.dp2(0x1AC00800, is64, rd, rn, rm) }

// Sdiv emits rd = rn / rm, signed; a division by zero gives zero.
func (a *Assembler) Sdiv(is64 bool, rd, rn, rm uint8) { a.dp2(0x1AC00C00, is64, rd, rn, rm) }

// Lslv emits rd = rn << (rm mod the width).
func (a *Assembler) Lslv(is64 bool, rd, rn, rm uint8) { a.dp2(0x1AC02000, is64, rd, rn, rm) }

// Lsrv emits rd = rn >> (rm mod the width), unsigned.
func (a *Assembler) Lsrv(is64 bool, rd, rn, rm uint8) { a.dp2(0x1AC02400, is64, rd, rn, rm) }

// Asrv emits rd = rn >> (rm mod the width), signed.
func (a *Assembler) Asrv(is64 bool, rd, rn, rm uint8) { a.dp2(0x1AC02800, is64, rd, rn, rm) }

// Rorv emits rd = rn rotated right by rm mod the width.
func (a *Assembler) Rorv(is64 bool, rd, rn, rm uint8) { a.dp2(0x1AC02C00, is64, rd, rn, rm) }

// Clz emits rd = the number of leading zero bits of rn.
func (a *Assembler) Clz(is64 bool, rd, rn uint8) { a.emit(0x5AC01000 | sfBit(is64) | r(rn)<<5 | r(rd)) }

// Rbit emits rd = rn with its bits reversed.
func (a *Assembler) Rbit(is64 bool, rd, rn uint8) {
	a.emit(0x5AC00000 | sfBit(is64) | r(rn)<<5 | r(rd))
}

// --- Bitfields, shifts by a constant, extensions ---

func (a *Assembler) bitfield(op uint32, is64 bool, rd, rn uint8, immr, imms uint8) {
	w := op | sfBit(is64) | uint32(immr&63)<<16 | uint32(imms&63)<<10 | r(rn)<<5 | r(rd)
	if is64 {
		w |= 1 << 22
	}
	a.emit(w)
}

// Ubfm and Sbfm are the unsigned and signed bitfield moves the shifts and extensions
// are built from.
func (a *Assembler) Ubfm(is64 bool, rd, rn uint8, immr, imms uint8) {
	a.bitfield(0x53000000, is64, rd, rn, immr, imms)
}

func (a *Assembler) Sbfm(is64 bool, rd, rn uint8, immr, imms uint8) {
	a.bitfield(0x13000000, is64, rd, rn, immr, imms)
}

func width(is64 bool) uint8 {
	if is64 {
		return 64
	}
	return 32
}

// LslImm emits rd = rn << n, for n below the width.
func (a *Assembler) LslImm(is64 bool, rd, rn uint8, n uint8) {
	w := width(is64)
	a.Ubfm(is64, rd, rn, (w-n)%w, w-1-n)
}

// LsrImm emits rd = rn >> n, unsigned.
func (a *Assembler) LsrImm(is64 bool, rd, rn uint8, n uint8) { a.Ubfm(is64, rd, rn, n, width(is64)-1) }

// AsrImm emits rd = rn >> n, signed.
func (a *Assembler) AsrImm(is64 bool, rd, rn uint8, n uint8) { a.Sbfm(is64, rd, rn, n, width(is64)-1) }

// RorImm emits rd = rn rotated right by n.
func (a *Assembler) RorImm(is64 bool, rd, rn uint8, n uint8) {
	w := uint32(0x13800000) | sfBit(is64) | r(rn)<<16 | uint32(n&63)<<10 | r(rn)<<5 | r(rd)
	if is64 {
		w |= 1 << 22
	}
	a.emit(w)
}

// Sxtb, Sxth and Sxtw sign-extend the low 8, 16 or 32 bits of rn into rd.
func (a *Assembler) Sxtb(is64 bool, rd, rn uint8) { a.Sbfm(is64, rd, rn, 0, 7) }
func (a *Assembler) Sxth(is64 bool, rd, rn uint8) { a.Sbfm(is64, rd, rn, 0, 15) }
func (a *Assembler) Sxtw(rd, rn uint8)            { a.Sbfm(true, rd, rn, 0, 31) }

// Uxtb and Uxth zero-extend the low 8 or 16 bits of rn into rd.
func (a *Assembler) Uxtb(rd, rn uint8) { a.Ubfm(false, rd, rn, 0, 7) }
func (a *Assembler) Uxth(rd, rn uint8) { a.Ubfm(false, rd, rn, 0, 15) }

// --- Logic ---

// LogicReg is a logical operation of two registers.
type LogicReg uint32

const (
	AndReg  LogicReg = 0x0A000000
	OrrReg  LogicReg = 0x2A000000
	EorReg  LogicReg = 0x4A000000
	AndsReg LogicReg = 0x6A000000
	OrnReg  LogicReg = 0x2A200000
	BicReg  LogicReg = 0x0A200000
)

// LogicReg emits rd = rn op (rm shifted by amount).
func (a *Assembler) LogicReg(op LogicReg, is64 bool, rd, rn, rm uint8, sh Shift, amount uint8) {
	a.emit(uint32(op) | sfBit(is64) | uint32(sh)<<22 | r(rm)<<16 | uint32(amount&63)<<10 | r(rn)<<5 | r(rd))
}

func (a *Assembler) And(is64 bool, rd, rn, rm uint8)  { a.LogicReg(AndReg, is64, rd, rn, rm, LSL, 0) }
func (a *Assembler) Orr(is64 bool, rd, rn, rm uint8)  { a.LogicReg(OrrReg, is64, rd, rn, rm, LSL, 0) }
func (a *Assembler) Eor(is64 bool, rd, rn, rm uint8)  { a.LogicReg(EorReg, is64, rd, rn, rm, LSL, 0) }
func (a *Assembler) Ands(is64 bool, rd, rn, rm uint8) { a.LogicReg(AndsReg, is64, rd, rn, rm, LSL, 0) }
func (a *Assembler) Bic(is64 bool, rd, rn, rm uint8)  { a.LogicReg(BicReg, is64, rd, rn, rm, LSL, 0) }

// Tst sets the flags of rn & rm.
func (a *Assembler) Tst(is64 bool, rn, rm uint8) { a.LogicReg(AndsReg, is64, ZR, rn, rm, LSL, 0) }

// Mvn emits rd = ^rm.
func (a *Assembler) Mvn(is64 bool, rd, rm uint8) { a.LogicReg(OrnReg, is64, rd, ZR, rm, LSL, 0) }

// Mov emits rd = rm. With is64 false it copies the low 32 bits and clears the rest.
func (a *Assembler) Mov(is64 bool, rd, rm uint8) { a.LogicReg(OrrReg, is64, rd, ZR, rm, LSL, 0) }

// LogicImm is a logical operation with a constant.
type LogicImm uint32

const (
	AndImm  LogicImm = 0x12000000
	OrrImm  LogicImm = 0x32000000
	EorImm  LogicImm = 0x52000000
	AndsImm LogicImm = 0x72000000
)

// LogicImm emits rd = rn op imm if imm can be encoded as a bitmask immediate, and
// reports whether it could.
func (a *Assembler) LogicImm(op LogicImm, is64 bool, rd, rn uint8, imm uint64) bool {
	n, immr, imms, ok := EncodeBitmask(imm, is64)
	if !ok {
		return false
	}
	a.emit(uint32(op) | sfBit(is64) | n<<22 | immr<<16 | imms<<10 | r(rn)<<5 | r(rd))
	return true
}

// EncodeBitmask returns the fields of imm as a logical immediate: a rotated run of
// ones, repeated across the register in elements of 2 to 64 bits. Zero and all ones
// have no encoding.
func EncodeBitmask(imm uint64, is64 bool) (n, immr, imms uint32, ok bool) {
	if !is64 {
		imm &= 0xFFFFFFFF
		imm |= imm << 32
	}
	if imm == 0 || imm == ^uint64(0) {
		return 0, 0, 0, false
	}
	// The smallest element size the value repeats with.
	size := uint(64)
	for size > 2 {
		half := size / 2
		mask := uint64(1)<<half - 1
		if imm&mask != (imm>>half)&mask {
			break
		}
		size = half
	}
	mask := ^uint64(0)
	if size < 64 {
		mask = uint64(1)<<size - 1
	}
	elem := imm & mask
	// Rotate the element until its ones are a run starting at bit 0.
	ones := uint(bits.OnesCount64(elem))
	rot := uint(0)
	for ; rot < size; rot++ {
		v := (elem>>rot | elem<<(size-rot)) & mask
		if v == uint64(1)<<ones-1 {
			break
		}
	}
	if rot == size {
		return 0, 0, 0, false
	}
	// elem is the run rotated right by immr, so immr undoes the rotation found.
	immr = uint32((size - rot) % size)
	imms = uint32(ones-1) | uint32(^(size*2-1))&0x3F
	if size == 64 {
		n = 1
	}
	return n, immr, imms & 0x3F, true
}

// --- Constants ---

// Movz emits rd = imm16 << (16*hw), clearing the other bits.
func (a *Assembler) Movz(is64 bool, rd uint8, imm16 uint16, hw uint8) {
	a.emit(0x52800000 | sfBit(is64) | uint32(hw&3)<<21 | uint32(imm16)<<5 | r(rd))
}

// Movn emits rd = ^(imm16 << (16*hw)).
func (a *Assembler) Movn(is64 bool, rd uint8, imm16 uint16, hw uint8) {
	a.emit(0x12800000 | sfBit(is64) | uint32(hw&3)<<21 | uint32(imm16)<<5 | r(rd))
}

// Movk replaces bits 16*hw to 16*hw+15 of rd with imm16.
func (a *Assembler) Movk(is64 bool, rd uint8, imm16 uint16, hw uint8) {
	a.emit(0x72800000 | sfBit(is64) | uint32(hw&3)<<21 | uint32(imm16)<<5 | r(rd))
}

// MovConst emits the shortest sequence of moves that sets rd to v (the low 32 bits of
// v, zero-extended, when is64 is false).
func (a *Assembler) MovConst(is64 bool, rd uint8, v uint64) {
	parts := 4
	if !is64 {
		v &= 0xFFFFFFFF
		parts = 2
	}
	zeros, ones := 0, 0
	for i := 0; i < parts; i++ {
		switch uint16(v >> (16 * i)) {
		case 0:
			zeros++
		case 0xFFFF:
			ones++
		}
	}
	if ones > zeros {
		// Start from all ones and replace the parts that differ.
		first := true
		for i := 0; i < parts; i++ {
			p := uint16(v >> (16 * i))
			if p == 0xFFFF {
				continue
			}
			if first {
				a.Movn(is64, rd, ^p, uint8(i))
				first = false
			} else {
				a.Movk(is64, rd, p, uint8(i))
			}
		}
		if first {
			a.Movn(is64, rd, 0, 0)
		}
		return
	}
	if zeros < parts-1 {
		if a.LogicImm(OrrImm, is64, rd, ZR, v) {
			return
		}
	}
	first := true
	for i := 0; i < parts; i++ {
		p := uint16(v >> (16 * i))
		if p == 0 {
			continue
		}
		if first {
			a.Movz(is64, rd, p, uint8(i))
			first = false
		} else {
			a.Movk(is64, rd, p, uint8(i))
		}
	}
	if first {
		a.Movz(is64, rd, 0, 0)
	}
}

// --- Conditionals ---

// Csel emits rd = rn if cond, else rm.
func (a *Assembler) Csel(is64 bool, rd, rn, rm uint8, cond Cond) {
	a.emit(0x1A800000 | sfBit(is64) | r(rm)<<16 | uint32(cond)<<12 | r(rn)<<5 | r(rd))
}

// Csinc emits rd = rn if cond, else rm+1.
func (a *Assembler) Csinc(is64 bool, rd, rn, rm uint8, cond Cond) {
	a.emit(0x1A800400 | sfBit(is64) | r(rm)<<16 | uint32(cond)<<12 | r(rn)<<5 | r(rd))
}

// Cset emits rd = 1 if cond, else 0.
func (a *Assembler) Cset(rd uint8, cond Cond) { a.Csinc(false, rd, ZR, ZR, cond.Invert()) }

// --- Branches ---

// B emits a jump to label.
func (a *Assembler) B(label int64) { a.fix(fixB26, label); a.emit(0x14000000) }

// Bl emits a call of label: a jump that leaves the address after it in LR.
func (a *Assembler) Bl(label int64) { a.fix(fixB26, label); a.emit(0x94000000) }

// BlReloc emits a call whose target is filled in later (see PatchBranch) and returns
// its byte offset.
func (a *Assembler) BlReloc() int { a.emit(0x94000000); return a.Len() - 4 }

// BReloc emits a jump whose target is filled in later (see PatchBranch) and returns its
// byte offset.
func (a *Assembler) BReloc() int { a.emit(0x14000000); return a.Len() - 4 }

// PatchBranch sets the target of the b or bl at code[at:] to the code delta bytes
// after it, and reports whether delta is in reach.
func PatchBranch(code []byte, at int, delta int64) bool {
	if delta&3 != 0 || delta < -1<<27 || delta >= 1<<27 {
		return false
	}
	w := binary.LittleEndian.Uint32(code[at:])&0xFC000000 | uint32(delta>>2)&0x03FFFFFF
	binary.LittleEndian.PutUint32(code[at:], w)
	return true
}

// Bcond emits a jump to label if cond.
func (a *Assembler) Bcond(cond Cond, label int64) {
	a.fix(fixImm19, label)
	a.emit(0x54000000 | uint32(cond))
}

// Cbz emits a jump to label if rt is zero.
func (a *Assembler) Cbz(is64 bool, rt uint8, label int64) {
	a.fix(fixImm19, label)
	a.emit(0x34000000 | sfBit(is64) | r(rt))
}

// Cbnz emits a jump to label if rt is not zero.
func (a *Assembler) Cbnz(is64 bool, rt uint8, label int64) {
	a.fix(fixImm19, label)
	a.emit(0x35000000 | sfBit(is64) | r(rt))
}

// TestBranch emits a jump to label if the given bit of rt is zero (tbz), or with nonzero
// if it is not (tbnz). Its reach is 32 KiB.
func (a *Assembler) TestBranch(rt, bit uint8, nonzero bool, label int64) {
	a.fix(fixImm14, label)
	w := 0x36000000 | uint32(bit>>5)<<31 | uint32(bit&31)<<19 | r(rt)
	if nonzero {
		w |= 1 << 24
	}
	a.emit(w)
}

// Align pads with nops so that the next instruction starts at a multiple of n bytes from
// the start of the code.
func (a *Assembler) Align(n int) {
	for a.Len()%n != 0 {
		a.emit(0xD503201F)
	}
}

// Br emits a jump to the address in rn.
func (a *Assembler) Br(rn uint8) { a.emit(0xD61F0000 | r(rn)<<5) }

// Blr emits a call of the address in rn.
func (a *Assembler) Blr(rn uint8) { a.emit(0xD63F0000 | r(rn)<<5) }

// Ret emits a return to the address in LR.
func (a *Assembler) Ret() { a.emit(0xD65F0000 | r(LR)<<5) }

// Adr emits rd = the address of label.
func (a *Assembler) Adr(rd uint8, label int64) { a.fix(fixAdr, label); a.emit(0x10000000 | r(rd)) }

// Brk emits a breakpoint, which code never reaches.
func (a *Assembler) Brk(imm uint16) { a.emit(0xD4200000 | uint32(imm)<<5) }

// LdrLiteral emits rt = the word (or, with is64, the two words) at label.
func (a *Assembler) LdrLiteral(is64 bool, rt uint8, label int64) {
	a.fix(fixImm19, label)
	if is64 {
		a.emit(0x58000000 | r(rt))
	} else {
		a.emit(0x18000000 | r(rt))
	}
}

// LdrLiteralQ emits vt = the four words at label.
func (a *Assembler) LdrLiteralQ(vt uint8, label int64) {
	a.fix(fixImm19, label)
	a.emit(0x9C000000 | r(vt))
}

// RelWord emits a data word holding target's distance in bytes from base.
func (a *Assembler) RelWord(target, base int64) {
	a.fixups = append(a.fixups, fixup{at: int32(len(a.code)), target: target, base: base, kind: fixRel32})
	a.emit(0)
}

// --- Memory ---

// MemOp is a load or store of a general-purpose register.
type MemOp uint32

// The size is in bits 30-31 and the operation in bits 22-23.
const (
	Strb   MemOp = 0<<30 | 0<<22
	Ldrb   MemOp = 0<<30 | 1<<22
	Ldrsb  MemOp = 0<<30 | 2<<22 // sign-extended to 64 bits
	Ldrsbw MemOp = 0<<30 | 3<<22 // sign-extended to 32 bits
	Strh   MemOp = 1<<30 | 0<<22
	Ldrh   MemOp = 1<<30 | 1<<22
	Ldrsh  MemOp = 1<<30 | 2<<22
	Ldrshw MemOp = 1<<30 | 3<<22
	Strw   MemOp = 2<<30 | 0<<22
	Ldrw   MemOp = 2<<30 | 1<<22
	Ldrsw  MemOp = 2<<30 | 2<<22
	Strx   MemOp = 3<<30 | 0<<22
	Ldrx   MemOp = 3<<30 | 1<<22

	// Loads and stores of a float or vector register: 32, 64 or 128 bits.
	StrS MemOp = 2<<30 | 1<<26 | 0<<22
	LdrS MemOp = 2<<30 | 1<<26 | 1<<22
	StrD MemOp = 3<<30 | 1<<26 | 0<<22
	LdrD MemOp = 3<<30 | 1<<26 | 1<<22
	StrQ MemOp = 0<<30 | 1<<26 | 2<<22
	LdrQ MemOp = 0<<30 | 1<<26 | 3<<22
)

// scale returns log2 of the size in bytes of the access.
func (op MemOp) scale() uint {
	if op&(1<<26) != 0 && op>>30 == 0 && op&(2<<22) != 0 {
		return 4 // a 128-bit vector
	}
	return uint(op >> 30)
}

// Mem emits the load or store op of rt at [rn + disp]. It reports false, emitting
// nothing, if disp fits neither the scaled nor the unscaled form; use MemIndex then.
func (a *Assembler) Mem(op MemOp, rt, rn uint8, disp int32) bool {
	s := op.scale()
	if disp >= 0 && disp&(1<<s-1) == 0 && disp>>s < 4096 {
		a.emit(uint32(op) | 0x39000000 | uint32(disp>>s)<<10 | r(rn)<<5 | r(rt))
		return true
	}
	if disp >= -256 && disp < 256 {
		a.emit(uint32(op) | 0x38000000 | (uint32(disp)&0x1FF)<<12 | r(rn)<<5 | r(rt))
		return true
	}
	return false
}

// Fits reports whether Mem can encode disp for op.
func (op MemOp) Fits(disp int64) bool {
	s := op.scale()
	return disp >= -256 && (disp < 256 || disp&(1<<s-1) == 0 && disp>>s < 4096)
}

// MemIndex emits the load or store op of rt at [rn + rm].
func (a *Assembler) MemIndex(op MemOp, rt, rn, rm uint8) {
	a.emit(uint32(op) | 0x38206800 | r(rm)<<16 | r(rn)<<5 | r(rt))
}

// PairQ emits a load (LDP) or store (STP) of the 128-bit vectors rt and rt2 at
// [rn + disp] and the 16 bytes after it. disp is a multiple of 16 from -1024 to 1008.
func (a *Assembler) PairQ(load bool, rt, rt2, rn uint8, disp int32) {
	if disp&15 != 0 || disp < -1024 || disp > 1008 {
		panic("arm64: PairQ displacement out of range")
	}
	op := uint32(0xAD000000)
	if load {
		op |= 1 << 22
	}
	a.emit(op | (uint32(disp>>4)&0x7F)<<15 | r(rt2)<<10 | r(rn)<<5 | r(rt))
}

// --- Floats ---

// FloatOp2 is a float operation of two operands, for single precision; double is set
// by the emitter.
type FloatOp2 uint32

const (
	Fadd FloatOp2 = 0x1E202800
	Fsub FloatOp2 = 0x1E203800
	Fmul FloatOp2 = 0x1E200800
	Fdiv FloatOp2 = 0x1E201800
	Fmax FloatOp2 = 0x1E204800
	Fmin FloatOp2 = 0x1E205800
)

func dbl(is64 bool) uint32 {
	if is64 {
		return 1 << 22
	}
	return 0
}

// Float2 emits vd = vn op vm.
func (a *Assembler) Float2(op FloatOp2, is64 bool, vd, vn, vm uint8) {
	a.emit(uint32(op) | dbl(is64) | r(vm)<<16 | r(vn)<<5 | r(vd))
}

// FloatOp1 is a float operation of one operand.
type FloatOp1 uint32

const (
	Fmov   FloatOp1 = 0x1E204000
	Fabs   FloatOp1 = 0x1E20C000
	Fneg   FloatOp1 = 0x1E214000
	Fsqrt  FloatOp1 = 0x1E21C000
	Frintn FloatOp1 = 0x1E244000 // to nearest, ties to even
	Frintp FloatOp1 = 0x1E24C000 // up
	Frintm FloatOp1 = 0x1E254000 // down
	Frintz FloatOp1 = 0x1E25C000 // toward zero
)

// Float1 emits vd = op vn.
func (a *Assembler) Float1(op FloatOp1, is64 bool, vd, vn uint8) {
	a.emit(uint32(op) | dbl(is64) | r(vn)<<5 | r(vd))
}

// FcvtSD emits vd = vn widened from single to double; FcvtDS narrows.
func (a *Assembler) FcvtSD(vd, vn uint8) { a.emit(0x1E22C000 | r(vn)<<5 | r(vd)) }
func (a *Assembler) FcvtDS(vd, vn uint8) { a.emit(0x1E624000 | r(vn)<<5 | r(vd)) }

// Fcmp sets the flags of comparing vn with vm.
func (a *Assembler) Fcmp(is64 bool, vn, vm uint8) {
	a.emit(0x1E202000 | dbl(is64) | r(vm)<<16 | r(vn)<<5)
}

// FmovToFloat emits vd = the bits of rn (32 or 64); FmovFromFloat the reverse.
func (a *Assembler) FmovToFloat(is64 bool, vd, rn uint8) {
	if is64 {
		a.emit(0x9E670000 | r(rn)<<5 | r(vd))
	} else {
		a.emit(0x1E270000 | r(rn)<<5 | r(vd))
	}
}

func (a *Assembler) FmovFromFloat(is64 bool, rd, vn uint8) {
	if is64 {
		a.emit(0x9E660000 | r(vn)<<5 | r(rd))
	} else {
		a.emit(0x1E260000 | r(vn)<<5 | r(rd))
	}
}

// IntToFloat emits vd = rn converted to a float: int64 says the integer is 64 bits
// wide, signed whether it is signed, and float64 the result's precision.
func (a *Assembler) IntToFloat(int64, signed, float64 bool, vd, rn uint8) {
	op := uint32(0x1E230000)
	if signed {
		op = 0x1E220000
	}
	a.emit(op | sfBit(int64) | dbl(float64) | r(rn)<<5 | r(vd))
}

// FloatToInt emits rd = vn truncated toward zero to an integer, saturating; NaN gives
// zero (see IntToFloat for the flags).
func (a *Assembler) FloatToInt(int64, signed, float64 bool, rd, vn uint8) {
	op := uint32(0x1E390000)
	if signed {
		op = 0x1E380000
	}
	a.emit(op | sfBit(int64) | dbl(float64) | r(vn)<<5 | r(rd))
}

// Cnt8 emits vd = the number of set bits in each byte of vn's low 8 bytes, and Addv8
// vd = the sum of the low 8 bytes of vn: together, a population count.
func (a *Assembler) Cnt8(vd, vn uint8)  { a.emit(0x0E205800 | r(vn)<<5 | r(vd)) }
func (a *Assembler) Addv8(vd, vn uint8) { a.emit(0x0E31B800 | r(vn)<<5 | r(vd)) }

// VecLogic is a bitwise operation on whole vector registers.
type VecLogic uint32

const (
	VecAnd VecLogic = 0x4E201C00
	VecOrr VecLogic = 0x4EA01C00
	VecEor VecLogic = 0x6E201C00
	VecBic VecLogic = 0x4E601C00 // vn &^ vm
	VecBsl VecLogic = 0x6E601C00 // vd = (vd & vn) | (^vd & vm)
)

// Vec emits vd = vn op vm on all 128 bits.
func (a *Assembler) Vec(op VecLogic, vd, vn, vm uint8) {
	a.emit(uint32(op) | r(vm)<<16 | r(vn)<<5 | r(vd))
}

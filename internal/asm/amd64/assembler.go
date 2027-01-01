package amd64

import (
	"fmt"
	"math"

	"github.com/hxkhan/max/internal/abi"
)

func NewAssembler() *Assembler {
	return &Assembler{
		pending:  make([]instruction, 0, 256),
		jumps:    make([]int, 0, 32),
		ripLeas:  make([]int, 0, 8),
		labels:   make([]int, 0, 32),
		labelMap: make(map[int]int, 32),
	}
}

type Assembler struct {
	length   int
	pending  []instruction
	jumps    []int
	ripLeas  []int // LeaqRipLabel instructions, resolved by link
	aligns   []int // Align pseudo-instructions, sized by link
	labels   []int
	labelMap map[int]int
	features abi.CPUFeatures // the extensions the code uses
}

func (a *Assembler) Reset() {
	a.length = 0
	a.pending = a.pending[:0]
	a.jumps = a.jumps[:0]
	a.aligns = a.aligns[:0]
	a.ripLeas = a.ripLeas[:0]
	a.labels = a.labels[:0]
	clear(a.labelMap)
	a.features = 0
}

// Features returns the instruction set extensions the code assembled since Reset uses.
func (a *Assembler) Features() abi.CPUFeatures {
	return a.features
}

func (a *Assembler) PendingLen() int {
	return len(a.pending)
}

func (a *Assembler) OffsetOf(index int) int32 {
	return a.pending[index].offset
}

// EndOf returns the offset just past the instruction at index, once the code is linked.
func (a *Assembler) EndOf(index int) int32 {
	return a.pending[index].offset + int32(a.pending[index].size)
}

func (a *Assembler) LabelOffset(id int64) int32 {
	for _, labelIndex := range a.labels {
		if a.pending[labelIndex].imm == id {
			return a.pending[labelIndex].offset
		}
	}
	return -1
}

func (a *Assembler) Link() int {
	a.link()
	return a.length
}

func (a *Assembler) Put(dst []byte) {
	offset := 0
	for _, inst := range a.pending {
		copy(dst[offset:], inst.Bytes())
		offset += int(inst.size)
	}
}

// Align pads with multi-byte NOPs so that the next instruction starts at a multiple of
// n bytes from the start of the code (which the module places at a multiple of 64): a
// loop header, so that its position does not decide how the front end fetches the
// loop. The padding is sized when the code is linked, as branch relaxation moves it.
func (a *Assembler) Align(n uint8) {
	a.aligns = append(a.aligns, len(a.pending))
	a.push(instruction{imm: int64(n), flags: flagPseudo})
}

// sizeAligns sets the size of each Align for the current offsets, and reports whether
// any changed.
func (a *Assembler) sizeAligns() (changed bool) {
	for _, i := range a.aligns {
		inst := &a.pending[i]
		n := int32(inst.imm)
		size := uint8((n - inst.offset%n) % n)
		if size != inst.size {
			inst.size = size
			changed = true
		}
	}
	return changed
}

// nops are the recommended multi-byte NOPs, by length.
var nops = [...][]byte{
	1:  {0x90},
	2:  {0x66, 0x90},
	3:  {0x0F, 0x1F, 0x00},
	4:  {0x0F, 0x1F, 0x40, 0x00},
	5:  {0x0F, 0x1F, 0x44, 0x00, 0x00},
	6:  {0x66, 0x0F, 0x1F, 0x44, 0x00, 0x00},
	7:  {0x0F, 0x1F, 0x80, 0x00, 0x00, 0x00, 0x00},
	8:  {0x0F, 0x1F, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00},
	9:  {0x66, 0x0F, 0x1F, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00},
	10: {0x66, 0x66, 0x0F, 0x1F, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00},
	11: {0x66, 0x66, 0x66, 0x0F, 0x1F, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00},
}

// fillNops writes n bytes of NOPs to buf.
func fillNops(buf []byte, n int) {
	for n > 0 {
		k := min(n, len(nops)-1)
		copy(buf, nops[k])
		buf, n = buf[k:], n-k
	}
}

func (a *Assembler) Label(id int64) {
	a.labels = append(a.labels, len(a.pending))
	a.push(instruction{imm: id, flags: flagPseudo})
}

// LeaqRipLabel emits "lea reg, [rip+disp32]" loading the address of a label. The
// displacement is resolved when the code is linked, so it stays correct however the
// instructions between the lea and the label are encoded.
func (a *Assembler) LeaqRipLabel(labelID int64, reg uint8) {
	a.ripLeas = append(a.ripLeas, len(a.pending))
	a.push(instruction{imm: labelID, reg1: reg, size: 7, flags: flagPseudo})
}

func (a *Assembler) Jmp(labelID int64) {
	a.pushJmp(jmp8op, labelID)
}

func (a *Assembler) Jmp32(labelID int64) {
	inst := instruction{
		opcode: jmp32op,
		imm:    labelID,
		size:   5,
		disp:   5,
		flags:  flagPseudo,
	}
	a.jumps = append(a.jumps, len(a.pending))
	a.push(inst)
}

func (a *Assembler) Jne(labelID int64) {
	a.pushJcc(jne8op, labelID)
}

func (a *Assembler) Jge(labelID int64) {
	a.pushJcc(jge8op, labelID)
}

func (a *Assembler) Jlt(labelID int64) {
	a.pushJcc(jlt8op, labelID)
}

func (a *Assembler) Jle(labelID int64) {
	a.pushJcc(jle8op, labelID)
}

func (a *Assembler) Jgt(labelID int64) {
	a.pushJcc(jgt8op, labelID)
}

func (a *Assembler) Je(labelID int64) {
	a.pushJcc(je8op, labelID)
}

func (a *Assembler) Jb(labelID int64) {
	a.pushJcc(jb8op, labelID)
}

func (a *Assembler) Jae(labelID int64) {
	a.pushJcc(jae8op, labelID)
}

func (a *Assembler) Jbe(labelID int64) {
	a.pushJcc(jbe8op, labelID)
}

func (a *Assembler) Ja(labelID int64) {
	a.pushJcc(ja8op, labelID)
}

func (a *Assembler) Jp(labelID int64) {
	a.pushJcc(jp8op, labelID)
}

func (a *Assembler) Jnp(labelID int64) {
	a.pushJcc(jnp8op, labelID)
}

func (a *Assembler) SetccReg(op uint8, reg uint8) {
	a.push(instruction{
		opcode: op,
		reg2:   reg,
		flags:  flagByteReg | flag0F | flagModRM,
	})
}

func (a *Assembler) SeteReg(reg uint8)  { a.SetccReg(0x94, reg) }
func (a *Assembler) SetneReg(reg uint8) { a.SetccReg(0x95, reg) }
func (a *Assembler) SetlReg(reg uint8)  { a.SetccReg(0x9C, reg) }
func (a *Assembler) SetgeReg(reg uint8) { a.SetccReg(0x9D, reg) }
func (a *Assembler) SetleReg(reg uint8) { a.SetccReg(0x9E, reg) }
func (a *Assembler) SetgReg(reg uint8)  { a.SetccReg(0x9F, reg) }
func (a *Assembler) SetbReg(reg uint8)  { a.SetccReg(0x92, reg) }
func (a *Assembler) SetaeReg(reg uint8) { a.SetccReg(0x93, reg) }
func (a *Assembler) SetbeReg(reg uint8) { a.SetccReg(0x96, reg) }
func (a *Assembler) SetaReg(reg uint8)  { a.SetccReg(0x97, reg) }
func (a *Assembler) SetpReg(reg uint8)  { a.SetccReg(0x9A, reg) }
func (a *Assembler) SetnpReg(reg uint8) { a.SetccReg(0x9B, reg) }

func (a *Assembler) Nop(length int) {
	for i := 0; i < length; i++ {
		a.push(instruction{opcode: 0x90})
	}
}

func (a *Assembler) Cdq() {
	a.push(instruction{opcode: 0x99})
}

func (a *Assembler) Cqo() {
	a.push(instruction{opcode: 0x99, flags: flagRexW})
}

func (a *Assembler) DivlReg(reg uint8) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op6,
		reg2:   reg,
		flags:  flagModRM,
	})
}

func (a *Assembler) DivqReg(reg uint8) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op6,
		reg2:   reg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) IdivqReg(reg uint8) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op7,
		reg2:   reg,
		flags:  flagModRM | flagRexW,
	})
}

// RepMovsb emits "rep movsb": copies RCX bytes from [RSI] to [RDI], a byte at a time in
// the direction DF says (forward after Cld).
func (a *Assembler) RepMovsb() { a.Raw(0xF3, 0xA4) }

// RepStosb emits "rep stosb": stores AL to RCX bytes at [RDI].
func (a *Assembler) RepStosb() { a.Raw(0xF3, 0xAA) }

// Std sets the direction flag: the string instructions run backward. Go requires it
// clear, so Cld must follow before any exit.
func (a *Assembler) Std() { a.Raw(0xFD) }

// Cld clears the direction flag (see Std).
func (a *Assembler) Cld() { a.Raw(0xFC) }

// MullReg emits "mul reg": EDX:EAX = EAX * reg, unsigned.
func (a *Assembler) MullReg(reg uint8) {
	a.push(instruction{opcode: 0xF7, reg1: op4, reg2: reg, flags: flagModRM})
}

// MulqReg emits "mul reg": RDX:RAX = RAX * reg, unsigned.
func (a *Assembler) MulqReg(reg uint8) {
	a.push(instruction{opcode: 0xF7, reg1: op4, reg2: reg, flags: flagModRM | flagRexW})
}

// ImullReg emits the one-operand "imul reg": EDX:EAX = EAX * reg, signed.
func (a *Assembler) ImullReg(reg uint8) {
	a.push(instruction{opcode: 0xF7, reg1: op5, reg2: reg, flags: flagModRM})
}

// ImulqReg emits the one-operand "imul reg": RDX:RAX = RAX * reg, signed.
func (a *Assembler) ImulqReg(reg uint8) {
	a.push(instruction{opcode: 0xF7, reg1: op5, reg2: reg, flags: flagModRM | flagRexW})
}

func (a *Assembler) ImulqMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xAF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) ImulqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xAF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagRexW,
	})
}

func (a *Assembler) ImullRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xAF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) TestlRegReg(xreg, yreg uint8) {
	a.push(instruction{
		opcode: 0x85,
		reg1:   xreg,
		reg2:   yreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) TestqRegReg(xreg, yreg uint8) {
	a.push(instruction{
		opcode: 0x85,
		reg1:   xreg,
		reg2:   yreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) ShllCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op4,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) ShlqCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op4,
		reg2:   dstreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) ShrlCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op5,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) ShrqCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op5,
		reg2:   dstreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) SarlCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op7,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) SarqCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op7,
		reg2:   dstreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) RollCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op0,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) RolqCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op0,
		reg2:   dstreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) RorlCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op1,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) RorqCL(dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   op1,
		reg2:   dstreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) PopcntlRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xB8,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) PopcntqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xB8,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM | flagRexW,
	})
}

func (a *Assembler) LzcntlRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBD,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) LzcntqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBD,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM | flagRexW,
	})
}

func (a *Assembler) TzcntlRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBC,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) TzcntqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBC,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM | flagRexW,
	})
}

func (a *Assembler) CallReg(reg uint8) {
	a.push(instruction{
		opcode: 0xff,
		reg1:   op2,
		reg2:   reg,
		flags:  flagModRM,
	})
}

func (a *Assembler) JmpMem(reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xFF,
		reg1:   op4,
		reg2:   reg,
		flags:  flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) JmpReg(reg uint8) {
	a.push(instruction{
		opcode: 0xFF,
		reg1:   op4,
		reg2:   reg,
		flags:  flagModRM,
	})
}

func (a *Assembler) Raw(enc ...byte) {
	var inst instruction
	copy(inst.buf[:], enc)
	inst.size = uint8(len(enc))
	inst.flags = flagPseudo
	a.push(inst)
}

func (a *Assembler) NegqReg(reg uint8) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op3,
		reg2:   reg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) NeglReg(reg uint8) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op3,
		reg2:   reg,
		flags:  flagModRM,
	})
}

func (a *Assembler) NeglMem(reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op3,
		reg2:   reg,
		flags:  flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) NegqMem(reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op3,
		reg2:   reg,
		flags:  flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovbRegMem(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x88,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagByteReg | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovlRegMem(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovlRegMemindex(srcreg, dstreg, index uint8) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagModSIB | flagMemory | flagScale4,
		index:  index,
	})
}

func (a *Assembler) MovlMemindexReg(srcreg, dstreg, index uint8) {
	a.push(instruction{
		opcode: 0x8B,
		reg1:   dstreg,
		reg2:   srcreg,
		index:  index,
		flags:  flagModSIB | flagMemory | flagScale4,
	})
}

func (a *Assembler) MovlMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x8B,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovqMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x8B,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovzbqMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xB6,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag0F | flagModSIB | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovsblMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBE,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag0F | flagModSIB | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovsbqMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBE,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag0F | flagModSIB | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovzwqMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xB7,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag0F | flagModSIB | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovswlMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBF,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag0F | flagModSIB | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovswqMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBF,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag0F | flagModSIB | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovlqsxMemindexDispReg(basereg, indexreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x63,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovbRegMemindexDisp(srcreg, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x88,
		reg1:   srcreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagByteReg | flagModSIB | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovwRegMemindexDisp(srcreg, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag66 | flagModSIB | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovlRegMemindexDisp(srcreg, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovqRegMemindexDisp(srcreg, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovlMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x8B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovlConstMem(v int64, reg uint8, disp int32) {
	a.MovlConst32Mem(int32(v), reg, disp)
}

func (a *Assembler) MovlConstMemindex(v int64, reg uint8, index uint8) {
	a.MovlConst32Memindex(int32(v), reg, index)
}

func (a *Assembler) MovlConst32Memindex(v int32, reg uint8, index uint8) {
	a.push(instruction{
		opcode: 0xC7,
		reg1:   op0,
		reg2:   reg,
		index:  index,
		flags:  flagModSIB | flagMemory | flagImm32 | flagScale4,
		imm:    int64(v),
	})
}

// MovbConst8Mem stores the byte v at disp(reg).
func (a *Assembler) MovbConst8Mem(v int8, reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xC6,
		reg1:   op0,
		reg2:   reg,
		flags:  flagModRM | flagMemory | flagImm8,
		disp:   disp,
		imm:    int64(v),
	})
}

// MovbConst8MemindexDisp stores the byte v at disp(basereg)(indexreg).
func (a *Assembler) MovbConst8MemindexDisp(v int8, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xC6,
		reg1:   op0,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | flagImm8,
		disp:   disp,
		imm:    int64(v),
	})
}

// MovwConst16Mem stores the 16-bit v at disp(reg).
func (a *Assembler) MovwConst16Mem(v int16, reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xC7,
		reg1:   op0,
		reg2:   reg,
		flags:  flag66 | flagModRM | flagMemory | flagImm16,
		disp:   disp,
		imm:    int64(v),
	})
}

// MovwConst16MemindexDisp stores the 16-bit v at disp(basereg)(indexreg).
func (a *Assembler) MovwConst16MemindexDisp(v int16, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xC7,
		reg1:   op0,
		reg2:   basereg,
		index:  indexreg,
		flags:  flag66 | flagModSIB | flagMemory | flagImm16,
		disp:   disp,
		imm:    int64(v),
	})
}

// MovlConst32MemindexDisp stores the 32-bit v at disp(basereg)(indexreg).
func (a *Assembler) MovlConst32MemindexDisp(v int32, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xC7,
		reg1:   op0,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | flagImm32,
		disp:   disp,
		imm:    int64(v),
	})
}

// MovqConst32MemindexDisp stores v, sign-extended to 64 bits, at disp(basereg)(indexreg).
func (a *Assembler) MovqConst32MemindexDisp(v int32, basereg, indexreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xC7,
		reg1:   op0,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | flagImm32 | flagRexW,
		disp:   disp,
		imm:    int64(v),
	})
}

func (a *Assembler) MovlConst32Mem(v int32, reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xC7,
		reg1:   op0,
		reg2:   reg,
		flags:  flagModRM | flagMemory | flagImm32,
		disp:   disp,
		imm:    int64(v),
	})
}

func (a *Assembler) MovlConstReg(v int64, reg uint8) {
	a.MovlConst32Reg(int32(v), reg)
}

func (a *Assembler) MovlConst32Reg(v int32, reg uint8) {
	a.push(instruction{
		opcode: 0xB8,
		reg2:   reg,
		flags:  flagImm32 | flagReg2Op,
		imm:    int64(v),
	})
}

// JmpRel32Fixup emits `jmp rel32` with a zero displacement to be patched once the target
// is placed, and returns its instruction index; the displacement starts one byte in.
func (a *Assembler) JmpRel32Fixup() int {
	i := len(a.pending)
	a.push(instruction{opcode: 0xE9, flags: flagImm32})
	return i
}

func (a *Assembler) MovqFixup64Reg(reg uint8) int {
	i := len(a.pending)
	a.MovqConst64Reg(0, reg)
	return i
}

func (a *Assembler) MovqConstReg(v int64, reg uint8) {
	if v >= math.MinInt32 && v <= math.MaxInt32 {
		a.MovqConst32Reg(int32(v), reg)
	} else {
		a.MovqConst64Reg(v, reg)
	}
}

func (a *Assembler) MovqConst32Reg(v int32, reg uint8) {
	a.push(instruction{
		opcode: 0xC7,
		reg1:   op0,
		reg2:   reg,
		flags:  flagImm32 | flagModRM | flagRexW,
		imm:    int64(v),
	})
}

func (a *Assembler) MovqConst64Reg(v int64, reg uint8) {
	a.push(instruction{
		opcode: 0xB8,
		reg2:   reg,
		flags:  flagImm64 | flagRexW | flagReg2Op,
		imm:    v,
	})
}

func (a *Assembler) MovqConst32Mem(v int32, reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xc7,
		reg2:   reg,
		flags:  flagModRM | flagMemory | flagImm32 | flagRexW,
		disp:   disp,
		imm:    int64(v),
	})
}

func (a *Assembler) MovqRegMem(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovqMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x8B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) IdivlReg(reg uint8) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op7,
		reg2:   reg,
		flags:  flagModRM,
	})
}

func (a *Assembler) IdivlMem(reg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xF7,
		reg1:   op7,
		reg2:   reg,
		flags:  flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) ImullMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xAF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

// imulConstRegReg emits "imul dstreg, srcreg, v" for a sign-extended v that fits in 32 bits.
func (a *Assembler) imulConstRegReg(rexW bool, v int64, srcreg, dstreg uint8) {
	inst := instruction{opcode: 0x69, reg1: dstreg, reg2: srcreg, flags: flagModRM | flagImm32, imm: v}
	if v >= -128 && v <= 127 {
		inst.opcode, inst.flags = 0x6B, flagModRM|flagImm8
	}
	if rexW {
		inst.flags |= flagRexW
	}
	a.push(inst)
}

func (a *Assembler) ImullConstRegReg(v int64, srcreg, dstreg uint8) {
	a.imulConstRegReg(false, int64(int32(v)), srcreg, dstreg)
}

func (a *Assembler) ImulqConstRegReg(v int64, srcreg, dstreg uint8) {
	a.imulConstRegReg(true, v, srcreg, dstreg)
}

func (a *Assembler) MovlqsxMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x63,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovzbqMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xB6,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovzwqMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xB7,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovsblMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBE,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovsbqMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBE,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovswlMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovswqMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xBF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) MovsblRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBE,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagByteReg | flag0F | flagModRM,
	})
}

func (a *Assembler) MovsbqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBE,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagByteReg | flag0F | flagModRM | flagRexW,
	})
}

func (a *Assembler) MovswlRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) MovswqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xBF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagRexW,
	})
}

func (a *Assembler) MovslqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x63,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) Ud2() {
	a.push(instruction{
		opcode: 0x0B,
		flags:  flag0F,
	})
}

func (a *Assembler) MovwRegMem(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flag66 | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) ShrqConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op5,
		reg2:   reg,
		flags:  flagModRM | flagImm8 | flagRexW,
		imm:    int64(v),
	})
}

func (a *Assembler) ShlqConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op4,
		reg2:   reg,
		flags:  flagModRM | flagImm8 | flagRexW,
		imm:    int64(v),
	})
}

func (a *Assembler) SarqConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op7,
		reg2:   reg,
		flags:  flagModRM | flagImm8 | flagRexW,
		imm:    int64(v),
	})
}

func (a *Assembler) RolqConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op0,
		reg2:   reg,
		flags:  flagModRM | flagImm8 | flagRexW,
		imm:    int64(v),
	})
}

func (a *Assembler) RorqConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op1,
		reg2:   reg,
		flags:  flagModRM | flagImm8 | flagRexW,
		imm:    int64(v),
	})
}

func (a *Assembler) ShllConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op4,
		reg2:   reg,
		flags:  flagModRM | flagImm8,
		imm:    int64(v),
	})
}

func (a *Assembler) ShrlConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op5,
		reg2:   reg,
		flags:  flagModRM | flagImm8,
		imm:    int64(v),
	})
}

func (a *Assembler) SarlConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op7,
		reg2:   reg,
		flags:  flagModRM | flagImm8,
		imm:    int64(v),
	})
}

func (a *Assembler) RollConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op0,
		reg2:   reg,
		flags:  flagModRM | flagImm8,
		imm:    int64(v),
	})
}

func (a *Assembler) RorlConstReg(v int8, reg uint8) {
	a.push(instruction{
		opcode: 0xC1,
		reg1:   op1,
		reg2:   reg,
		flags:  flagModRM | flagImm8,
		imm:    int64(v),
	})
}

func (a *Assembler) MovqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagModRM | flagRexW,
	})
}

func (a *Assembler) MovlRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x89,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) LealMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x8D,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) LeaqMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x8D,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flagModRM | flagMemory | flagRexW,
		disp:   disp,
	})
}

func (a *Assembler) PushqReg(reg uint8) {
	if reg >= R8 {
		a.push(instruction{
			opcode: 0x50,
			reg2:   reg,
			flags:  flagReg2Op,
		})
	} else {
		a.push(instruction{
			opcode: 0x50 + (reg & regBitMask),
		})
	}
}

func (a *Assembler) PopqReg(reg uint8) {
	if reg >= R8 {
		a.push(instruction{
			opcode: 0x58,
			reg2:   reg,
			flags:  flagReg2Op,
		})
	} else {
		a.push(instruction{
			opcode: 0x58 + (reg & regBitMask),
		})
	}
}

// SSE / Float instructions

func (a *Assembler) MovssRegMem(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x11,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagF3 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovssMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x10,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovsdRegMem(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x11,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagF2 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovsdMemReg(srcreg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x10,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF2 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) XorpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x57,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) XorpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x57,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) AndpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x54,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) AndpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x54,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtsi2ssRegReg(gpreg, xmmreg uint8) {
	a.push(instruction{
		opcode: 0x2A,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtsi2ssqRegReg(gpreg, xmmreg uint8) {
	a.push(instruction{
		opcode: 0x2A,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flagF3 | flagRexW | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtsi2sdRegReg(gpreg, xmmreg uint8) {
	a.push(instruction{
		opcode: 0x2A,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flagF2 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtsi2sdqRegReg(gpreg, xmmreg uint8) {
	a.push(instruction{
		opcode: 0x2A,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flagF2 | flagRexW | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvttss2siRegReg(xmmreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x2C,
		reg1:   gpreg,
		reg2:   xmmreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvttss2siqRegReg(xmmreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x2C,
		reg1:   gpreg,
		reg2:   xmmreg,
		flags:  flagF3 | flagRexW | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvttsd2siRegReg(xmmreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x2C,
		reg1:   gpreg,
		reg2:   xmmreg,
		flags:  flagF2 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvttsd2siqRegReg(xmmreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x2C,
		reg1:   gpreg,
		reg2:   xmmreg,
		flags:  flagF2 | flagRexW | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtss2sdRegReg(xmmreg1, xmmreg2 uint8) {
	a.push(instruction{
		opcode: 0x5A,
		reg1:   xmmreg2,
		reg2:   xmmreg1,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtsd2ssRegReg(xmmreg1, xmmreg2 uint8) {
	a.push(instruction{
		opcode: 0x5A,
		reg1:   xmmreg2,
		reg2:   xmmreg1,
		flags:  flagF2 | flag0F | flagModRM,
	})
}

func (a *Assembler) MovdRegXmm(gpreg, xmmreg uint8) {
	a.push(instruction{
		opcode: 0x6E,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) MovdXmmReg(xmmreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x7E,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) MovqRegXmm(gpreg, xmmreg uint8) {
	a.push(instruction{
		opcode: 0x6E,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flagRexW | flag0F | flagModRM,
	})
}

func (a *Assembler) MovqXmmReg(xmmreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x7E,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flagRexW | flag0F | flagModRM,
	})
}

func (a *Assembler) OrpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x56,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) OrpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x56,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) MovzblRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xB6,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagByteReg | flag0F | flagModRM,
	})
}

func (a *Assembler) AndbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x20,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) OrbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x08,
		reg1:   srcreg,
		reg2:   dstreg,
		flags:  flagModRM,
	})
}

func (a *Assembler) link() {
	clear(a.labelMap)
	for _, labelIndex := range a.labels {
		id := a.pending[labelIndex].imm
		a.labelMap[int(id)] = labelIndex
	}

	// Pass 1: Iterative branch relaxation.
	// Check all short (rel8) jumps and widen any whose displacement exceeds
	// the signed 8-bit range (-128..127) to 32-bit (rel32) forms. Because
	// expanding a jump shifts subsequent instruction offsets, we recalculate
	// offsets and repeat until all branch displacements converge. Alignment
	// padding is sized for the offsets of each round, and moves them too.
	for round := 0; ; round++ {
		expanded := round < 64 && a.sizeAligns() // the cap leaves sizes consistent with the offsets
		for _, jumpIndex := range a.jumps {
			jmp := &a.pending[jumpIndex]
			if jmp.size > 2 {
				continue
			}
			labelIndex := a.labelMap[int(jmp.imm)]
			label := &a.pending[labelIndex]
			target := (label.offset - jmp.offset) - int32(jmp.size)

			if target < -128 || target > 127 {
				expanded = true
				jmp.opcode = jumpRel8ToRel32[jmp.opcode]
				jmp.size = uint8(jmp.disp)
			}
		}
		if !expanded {
			break
		}

		// Recalculate instruction offsets after jump expansion.
		offset := int32(0)
		for i := range a.pending {
			a.pending[i].offset = offset
			offset += int32(a.pending[i].size)
		}
		if len(a.pending) > 0 {
			last := a.pending[len(a.pending)-1]
			a.length = int(last.offset + int32(last.size))
		}
	}

	for _, i := range a.aligns {
		fillNops(a.pending[i].buf[:], int(a.pending[i].size))
	}

	// Pass 2: Assemble branch targets.
	// Emit the final opcode and relative displacement for all jumps.
	for _, jumpIndex := range a.jumps {
		jmp := &a.pending[jumpIndex]
		labelIndex := a.labelMap[int(jmp.imm)]
		label := &a.pending[labelIndex]
		target := (label.offset - jmp.offset) - int32(jmp.size)

		// We're using a fact that all jumps have very similar encoding.
		// It's either 2, 5 or 6 bytes.
		// 2 bytes are used for all rel8 forms.
		// 5 bytes are unconditional jump (JMP) rel32 form.
		// 6 bytes is a conditional jump (Jcc) rel32 that requires 0x0F prefix.
		buf := jmp.buf[:0]
		if jmp.size == 6 {
			buf = append(buf, 0x0F)
		}
		buf = append(buf, jmp.opcode)
		if jmp.size == 2 {
			if target < -128 || target > 127 {
				panic(fmt.Sprintf("rel8 jump overflow at offset %d: target %d does not fit in int8", jmp.offset, target))
			}
			buf = append(buf, byte(target))
		} else {
			buf = appendInt32(buf, target)
		}
		if len(buf) != int(jmp.size) {
			panic("len(buf) != jmp.size")
		}
	}

	// Pass 3: Resolve RIP-relative label addresses (fixed 7-byte form).
	for _, leaIndex := range a.ripLeas {
		lea := &a.pending[leaIndex]
		labelIndex, ok := a.labelMap[int(lea.imm)]
		if !ok {
			panic(fmt.Sprintf("lea of undefined label %d", lea.imm))
		}
		disp := a.pending[labelIndex].offset - (lea.offset + 7)
		rex := byte(0x48)
		if lea.reg1 >= 8 {
			rex |= 0x04 // REX.R
		}
		buf := append(lea.buf[:0], rex, 0x8D, 0x05|(lea.reg1&7)<<3)
		if buf = appendInt32(buf, disp); len(buf) != int(lea.size) {
			panic("len(buf) != lea.size")
		}
	}
}

func (a *Assembler) pushJcc(op uint8, labelID int64) {
	inst := instruction{
		opcode: op,
		imm:    labelID,
		size:   2, // rel8 form size
		disp:   6, // rel32 form size
		flags:  flagPseudo,
	}
	a.jumps = append(a.jumps, len(a.pending))
	a.push(inst)
}

func (a *Assembler) pushJmp(op uint8, labelID int64) {
	inst := instruction{
		opcode: op,
		imm:    labelID,
		size:   2, // rel8 form size
		disp:   5, // rel32 form size
		flags:  flagPseudo,
	}
	a.jumps = append(a.jumps, len(a.pending))
	a.push(inst)
}

func (a *Assembler) push(inst instruction) {
	if inst.flags&flagPseudo == 0 {
		a.encode(&inst)
		a.features |= features(&inst)
	}
	inst.offset = int32(a.length)
	a.length += int(inst.size)
	a.pending = append(a.pending, inst)
}

// isLegacyHighByte reports whether r, as an 8-bit operand without REX, would encode
// AH, CH, DH or BH instead of SPL, BPL, SIL or DIL.
func isLegacyHighByte(r uint8) bool { return r >= RSP && r <= RDI }

// memMod returns the ModRM mode of a memory operand with base register base (its low 3
// bits) and displacement disp. A base of RBP or R13 has no mode without a displacement
// (that encoding means RIP-relative, or no base with a SIB byte), so it takes a zero disp8.
func memMod(disp int32, base byte) byte {
	switch {
	case disp == 0 && base&regBitMask != RBP:
		return disp0
	case fitsInt8(int64(disp)):
		return disp8
	default:
		return disp32
	}
}

func (a *Assembler) encode(inst *instruction) {
	buf := inst.buf[:0]

	// Mandatory legacy prefixes (0xF2, 0xF3) precede REX prefix.
	if inst.flags&flagF2 != 0 {
		buf = append(buf, 0xF2)
	}
	if inst.flags&flagF3 != 0 {
		buf = append(buf, 0xF3)
	}
	// Operand-size override prefix (0x66) precedes REX prefix.
	if inst.flags&flag66 != 0 {
		buf = append(buf, 0x66)
	}

	// Encode prefix.
	var rexPrefix byte
	if inst.flags&flagRexW != 0 {
		rexPrefix |= rexW
	}
	if inst.reg1 >= R8 {
		rexPrefix |= rexR
	}
	if inst.reg2 >= R8 {
		rexPrefix |= rexB
	}
	if inst.flags&flagModSIB != 0 && inst.index >= R8 {
		rexPrefix |= rexX
	}
	// The 8-bit operand is ModRM.rm for register forms and ModRM.reg for stores to memory.
	if inst.flags&flagByteReg != 0 && rexPrefix == 0 {
		byteOp := inst.reg2
		if inst.flags&flagMemory != 0 {
			byteOp = inst.reg1
		}
		if isLegacyHighByte(byteOp) {
			rexPrefix = rexBase
		}
	}
	if rexPrefix != 0 {
		buf = append(buf, rexPrefix)
	}

	reg1 := inst.reg1 & regBitMask
	reg2 := inst.reg2 & regBitMask

	// Encode opcode.
	if inst.flags&flag0F != 0 {
		buf = append(buf, 0x0F)
		if inst.flags&flag38 != 0 {
			buf = append(buf, 0x38)
		} else if inst.flags&flag3A != 0 {
			buf = append(buf, 0x3A)
		}
	}
	opcode := inst.opcode
	if inst.flags&flagReg2Op != 0 {
		opcode += reg2
	}
	buf = append(buf, opcode)

	// Encode ModRM.
	// If ModSIB is set, we encode ModRM along with SIB.
	mod := byte(regreg)
	if inst.flags&flagModRM != 0 {
		if inst.flags&flagMemory != 0 {
			mod = memMod(inst.disp, reg2)
			buf = append(buf, modrm(mod, reg1, reg2))
			if (reg2 & regBitMask) == 4 { // RSP or R12 base requires SIB byte
				buf = append(buf, 0x24)
			}
		} else {
			buf = append(buf, modrm(regreg, reg1, reg2))
		}
	} else if inst.flags&flagModSIB != 0 {
		mod = memMod(inst.disp, reg2)
		buf = append(buf, modrm(mod, reg1, 4))
		var s byte
		switch {
		case inst.flags&flagScale8 != 0:
			s = scale8
		case inst.flags&flagScale4 != 0:
			s = scale4
		case inst.flags&flagScale2 != 0:
			s = scale2
		default:
			s = scale1
		}
		buf = append(buf, sib(s, inst.index&regBitMask, reg2&regBitMask))
	}

	// Encode displacement.
	switch mod {
	case disp8:
		buf = append(buf, byte(inst.disp))
	case disp32:
		buf = appendInt32(buf, inst.disp)
	}

	// Encode immediate.
	switch {
	case inst.flags&flagImm8 != 0:
		buf = append(buf, byte(inst.imm))
	case inst.flags&flagImm16 != 0:
		buf = append(buf, byte(inst.imm), byte(inst.imm>>8))
	case inst.flags&flagImm32 != 0:
		buf = appendInt32(buf, int32(inst.imm))
	case inst.flags&flagImm64 != 0:
		buf = appendInt64(buf, inst.imm)
	}

	inst.size = uint8(len(buf))
}

func (a *Assembler) LealSIBDispReg(basereg, indexreg, dstreg uint8, scale byte, disp int32) {
	var scaleFlag uint32
	switch scale {
	case 2:
		scaleFlag = flagScale2
	case 4:
		scaleFlag = flagScale4
	case 8:
		scaleFlag = flagScale8
	}
	a.push(instruction{
		opcode: 0x8D,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | scaleFlag,
		disp:   disp,
	})
}

func (a *Assembler) LeaqSIBDispReg(basereg, indexreg, dstreg uint8, scale byte, disp int32) {
	var scaleFlag uint32
	switch scale {
	case 2:
		scaleFlag = flagScale2
	case 4:
		scaleFlag = flagScale4
	case 8:
		scaleFlag = flagScale8
	}
	a.push(instruction{
		opcode: 0x8D,
		reg1:   dstreg,
		reg2:   basereg,
		index:  indexreg,
		flags:  flagModSIB | flagMemory | flagRexW | scaleFlag,
		disp:   disp,
	})
}

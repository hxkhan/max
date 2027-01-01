package amd64

// Mem is a memory operand: [Base + Index + Disp], or [Base + Disp] if it is not Indexed.
type Mem struct {
	Base    uint8
	Index   uint8
	Indexed bool
	Disp    int32
}

// MemOp is a width and type of value in memory, and how a load extends it.
type MemOp uint8

const (
	Mem32   MemOp = iota // 32 bits; a load zero-extends to 64
	Mem64                // 64 bits
	Mem8U                // 8 bits, zero-extended to 64
	Mem16U               // 16 bits, zero-extended to 64
	Mem8S32              // 8 bits, sign-extended to 32
	Mem8S64              // 8 bits, sign-extended to 64
	Mem16S32
	Mem16S64
	Mem32S64
	MemF32  // 32 bits, in an XMM register; a load clears the rest of it
	MemF64  // 64 bits, in an XMM register; a load clears the rest of it
	MemV128 // 128 bits, unaligned, in an XMM register
	numMemOps
)

type memForm struct {
	opcode uint8
	flags  uint32
}

var loadForms = [numMemOps]memForm{
	Mem32:    {0x8B, 0},
	Mem64:    {0x8B, flagRexW},
	Mem8U:    {0xB6, flag0F},
	Mem16U:   {0xB7, flag0F},
	Mem8S32:  {0xBE, flag0F},
	Mem8S64:  {0xBE, flag0F | flagRexW},
	Mem16S32: {0xBF, flag0F},
	Mem16S64: {0xBF, flag0F | flagRexW},
	Mem32S64: {0x63, flagRexW},
	MemF32:   {0x10, flagF3 | flag0F},
	MemF64:   {0x10, flagF2 | flag0F},
	MemV128:  {0x6F, flagF3 | flag0F},
}

// storeForm returns how op is stored: an extension matters to loads only.
func storeForm(op MemOp) memForm {
	switch op {
	case Mem8U, Mem8S32, Mem8S64:
		return memForm{0x88, flagByteReg}
	case Mem16U, Mem16S32, Mem16S64:
		return memForm{0x89, flag66}
	case Mem64:
		return memForm{0x89, flagRexW}
	case MemF32:
		return memForm{0x11, flagF3 | flag0F}
	case MemF64:
		return memForm{0x11, flagF2 | flag0F}
	case MemV128:
		return memForm{0x7F, flagF3 | flag0F}
	}
	return memForm{0x89, 0}
}

func (a *Assembler) pushMem(f memForm, reg uint8, m Mem, imm int64) {
	mode := flagModRM
	if m.Indexed {
		mode = flagModSIB
	}
	a.push(instruction{
		opcode: f.opcode,
		reg1:   reg,
		reg2:   m.Base,
		index:  m.Index,
		flags:  f.flags | mode | flagMemory,
		disp:   m.Disp,
		imm:    imm,
	})
}

// Load loads m into dst, a general-purpose or an XMM register as op says.
func (a *Assembler) Load(op MemOp, m Mem, dst uint8) { a.pushMem(loadForms[op], dst, m, 0) }

// Store stores src, a general-purpose or an XMM register as op says, to m.
func (a *Assembler) Store(op MemOp, src uint8, m Mem) { a.pushMem(storeForm(op), src, m, 0) }

// StoreConst stores the low bits of v to m, for an op of a general-purpose register. A
// 64-bit store sign-extends v.
func (a *Assembler) StoreConst(op MemOp, v int32, m Mem) {
	f := memForm{0xC7, flagImm32}
	switch op {
	case Mem8U, Mem8S32, Mem8S64:
		f = memForm{0xC6, flagImm8}
	case Mem16U, Mem16S32, Mem16S64:
		f = memForm{0xC7, flag66 | flagImm16}
	case Mem64:
		f.flags |= flagRexW
	}
	a.pushMem(f, op0, m, int64(v))
}

// PinsrwMem loads the 16 bits at m into lane 0 of the XMM register dst, and keeps the
// other lanes.
func (a *Assembler) PinsrwMem(m Mem, dst uint8) {
	a.pushMem(memForm{0xC4, flag66 | flag0F | flagImm8}, dst, m, 0)
}

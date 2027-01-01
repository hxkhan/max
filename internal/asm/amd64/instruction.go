package amd64

// instruction is a ready to be encoded machine instruction.
//
// We need this intermediate representation mostly for jump linkage.
type instruction struct {
	imm    int64 // Immediate operand
	disp   int32 // Memory operand displacement (offset)
	offset int32

	buf [16]byte

	opcode uint8  // 8-bit instruction opcode
	size   uint8  // Calculated encoded instruction width
	reg1   uint8  // 3 bits for ModRM.reg
	reg2   uint8  // 3 bits for ModRM.rm
	index  uint8  // 3 bits for SIB.index
	flags  uint32 // Hints on how to encode this instruction
}

func (i instruction) Bytes() []byte {
	return i.buf[:i.size]
}

const (
	flagMemory uint32 = 1 << iota
	flagReg2Op
	flagModRM
	flagModSIB
	flagImm8
	flagImm16
	flagImm32
	flagImm64
	flagScale2
	flagScale4
	flagScale8
	flagPseudo
	flagRexW
	flag0F
	flagF3
	flagF2
	flag66
	flag38
	flag3A
	// flagByteReg marks an instruction with an 8-bit register operand. Registers 4-7
	// then need a REX prefix, even an empty one, to mean SPL, BPL, SIL and DIL rather
	// than AH, CH, DH and BH.
	flagByteReg
)

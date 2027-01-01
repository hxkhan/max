package amd64

// Various encoding-related constants taken from the x86-64 manual.

const (
	// Rex prefix delivers 4 main bit fields: REX.W, REX.R, REX.X and REX.B.
	//
	//       0100 WRXB
	rexBase = 0b0100_0000 // an empty REX prefix
	rexW    = 0b0100_1000
	rexR    = 0b0100_0100
	rexX    = 0b0100_0010
	rexB    = 0b0100_0001

	// First three modes are memory addressing with 0, 8 or 32-bit displacement.
	// Last mode is for reg-reg instructions (with no explicit memory operand).
	disp0  = 0b00
	disp8  = 0b01
	disp32 = 0b10
	regreg = 0b11

	scale1 = 0b00
	scale2 = 0b01
	scale4 = 0b10
	scale8 = 0b11

	// Opbytes occupy ModRM/reg field and expressed via /<digit> notation
	// in Intel manual. For example, /2 maps to the op2 constant.
	op0 = 0b000
	op1 = 0b001
	op2 = 0b010
	op3 = 0b011
	op4 = 0b100
	op5 = 0b101
	op6 = 0b110
	op7 = 0b111

	// Registers occupy ModRM/reg and ModRM/rm fields.
	regBitMask = 0b111
	RAX        = 0b000
	RCX        = 0b001
	RDX        = 0b010
	RBX        = 0b011
	RSP        = 0b100
	RBP        = 0b101
	RSI        = 0b110
	RDI        = 0b111
	R8         = 0b1000
	R9         = 0b1001
	R10        = 0b1010
	R11        = 0b1011
	R12        = 0b1100
	R13        = 0b1101
	R14        = 0b1110
	R15        = 0b1111

	// SSE / AVX registers (XMM0 - XMM15)
	XMM0  = 0
	XMM1  = 1
	XMM2  = 2
	XMM3  = 3
	XMM4  = 4
	XMM5  = 5
	XMM6  = 6
	XMM7  = 7
	XMM8  = 8
	XMM9  = 9
	XMM10 = 10
	XMM11 = 11
	XMM12 = 12
	XMM13 = 13
	XMM14 = 14
	XMM15 = 15
)

const (
	jmp8op  = 0xEB
	jmp32op = 0xE9
	jge8op  = 0x7D
	jge32op = 0x8D
	jgt8op  = 0x7F
	jgt32op = 0x8F
	jlt8op  = 0x7C
	jlt32op = 0x8C
	jle8op  = 0x7E
	jle32op = 0x8E
	jne8op  = 0x75
	jne32op = 0x85
	je8op   = 0x74
	je32op  = 0x84
	jb8op   = 0x72
	jb32op  = 0x82
	jae8op  = 0x73
	jae32op = 0x83
	jbe8op  = 0x76
	jbe32op = 0x86
	ja8op   = 0x77
	ja32op  = 0x87
	jp8op   = 0x7A
	jp32op  = 0x8A
	jnp8op  = 0x7B
	jnp32op = 0x8B
)

var jumpRel8ToRel32 = [256]byte{
	jmp8op: jmp32op,
	jge8op: jge32op,
	jgt8op: jgt32op,
	jlt8op: jlt32op,
	jle8op: jle32op,
	jne8op: jne32op,
	je8op:  je32op,
	jb8op:  jb32op,
	jae8op: jae32op,
	jbe8op: jbe32op,
	ja8op:  ja32op,
	jp8op:  jp32op,
	jnp8op: jnp32op,
}

// RegName returns the canonical architecture name for a 64-bit general-purpose register.
func RegName(reg uint8) string {
	switch reg {
	case RAX:
		return "RAX"
	case RCX:
		return "RCX"
	case RDX:
		return "RDX"
	case RBX:
		return "RBX"
	case RSP:
		return "RSP"
	case RBP:
		return "RBP"
	case RSI:
		return "RSI"
	case RDI:
		return "RDI"
	case R8:
		return "R8"
	case R9:
		return "R9"
	case R10:
		return "R10"
	case R11:
		return "R11"
	case R12:
		return "R12"
	case R13:
		return "R13"
	case R14:
		return "R14"
	case R15:
		return "R15"
	default:
		return "R?"
	}
}

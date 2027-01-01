#include "textflag.h"

#define MARKER $0x5AA55AA5C33CC33C

// func mark(n uintptr) (sp uintptr)
TEXT ·mark(SB), NOSPLIT|NOFRAME, $0-16
        MOVQ n+0(FP), CX
        MOVQ SP, AX
        MOVQ AX, sp+8(FP)
        MOVQ AX, DX
        SUBQ CX, DX         // DX = the lowest address to fill
        MOVQ MARKER, BX
fill:
        SUBQ $8, AX
        CMPQ AX, DX
        JB filled
        MOVQ BX, (AX)
        JMP fill
filled:
        RET

// func depth(sp, n uintptr) uintptr
TEXT ·depth(SB), NOSPLIT|NOFRAME, $0-24
        MOVQ sp+0(FP), AX
        MOVQ n+8(FP), CX
        MOVQ AX, DX
        SUBQ CX, DX         // DX = the lowest address filled
        MOVQ MARKER, BX
scan:
        CMPQ DX, AX
        JAE found
        CMPQ (DX), BX
        JNE found
        ADDQ $8, DX
        JMP scan
found:
        SUBQ DX, AX
        MOVQ AX, ret+16(FP)
        RET

// func xsaveSize() uint32
TEXT ·xsaveSize(SB), NOSPLIT, $0-4
        MOVL $0xD, AX
        XORL CX, CX
        CPUID
        MOVL BX, ret+0(FP)
        RET

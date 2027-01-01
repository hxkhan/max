//go:build !darwin && !windows

#include "textflag.h"

// func flushICache(start, end uintptr)
//
// Makes the instructions written at [start, end) visible to the processor's fetch:
// each data cache line is cleaned and each instruction cache line invalidated, as the
// architecture requires after writing code. The line sizes are CTR_EL0's.
TEXT ·flushICache(SB), NOSPLIT, $0-16
        MOVD start+0(FP), R0
        MOVD end+8(FP), R1
        WORD $0xd53b0022        // mrs x2, ctr_el0
        UBFX $16, R2, $4, R3    // DminLine: log2 of the data line's words
        MOVD $4, R4
        LSL R3, R4, R4
        SUB $1, R4, R5
        BIC R5, R0, R3
dloop:
        CMP R1, R3
        BHS ddone
        WORD $0xd50b7b23        // dc cvau, x3
        ADD R4, R3
        B dloop
ddone:
        WORD $0xd5033b9f        // dsb ish
        AND $15, R2, R3         // IminLine
        MOVD $4, R4
        LSL R3, R4, R4
        SUB $1, R4, R5
        BIC R5, R0, R3
iloop:
        CMP R1, R3
        BHS idone
        WORD $0xd50b7523        // ic ivau, x3
        ADD R4, R3
        B iloop
idone:
        WORD $0xd5033b9f        // dsb ish
        WORD $0xd5033fdf        // isb
        RET

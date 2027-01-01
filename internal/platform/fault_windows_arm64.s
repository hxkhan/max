//go:build !tinygo

#include "go_asm.h"
#include "textflag.h"

// These are called by Windows with the arm64 convention: R0 holds the
// EXCEPTION_POINTERS, the result goes in R0, and R19-R28 must be preserved. They use
// only R0-R7 and R15, touch no Go state and need no stack. R27 is the assembler's own
// temporary for reaching a global, and Windows expects it back: it is kept in R15.
// R18 holds the thread's TEB on Windows.

#define CONTINUE_SEARCH $0
#define CONTINUE_EXECUTION $-1

// func vehHandler()
TEXT ·vehHandler(SB),NOSPLIT|NOFRAME,$0
	MOVD	R27, R15
	MOVD	0(R0), R1                // R1 = EXCEPTION_RECORD
	MOVWU	0(R1), R2
	MOVD	$0xC0000005, R3          // EXCEPTION_ACCESS_VIOLATION
	CMP	R3, R2
	BNE	search
	MOVD	8(R0), R2                // R2 = CONTEXT
	MOVD	const_ctxPc(R2), R3      // R3 = faulting PC

	// Is the PC in a JIT code arena? The table is [n, lo0, hi0, lo1, hi1, ...].
	MOVD	·jitTable(SB), R4
	CBZ	R4, search
	MOVD	0(R4), R5
	ADD	$8, R4
arena:
	CBZ	R5, search
	MOVD	0(R4), R6
	CMP	R6, R3
	BLO	next
	MOVD	8(R4), R6
	CMP	R6, R3
	BLO	injit
next:
	ADD	$16, R4
	SUB	$1, R5
	B	arena

injit:
	// In JIT code X19 holds the Env. Is the faulting address in its guarded memory
	// reservation, or in the guard region after its virtual stack? An unguarded Env has
	// zero bounds, which nothing passes. R7 = the stub to resume at.
	MOVD	const_ctxX19(R2), R4
	MOVD	const_recFaultAddr(R1), R5
	MOVD	·faultStub(SB), R7
	MOVD	const_envGuardLo(R4), R6
	CMP	R6, R5
	BLO	stack
	MOVD	const_envGuardHi(R4), R6
	CMP	R6, R5
	BLO	claim
stack:
	MOVD	·stackFaultStub(SB), R7
	MOVD	const_envStackGuardLo(R4), R6
	CMP	R6, R5
	BLO	search
	MOVD	const_envStackGuardHi(R4), R6
	CMP	R6, R5
	BHS	search
	// A function stores its return address below its frame first (the frame is in
	// X20): when that is the store that faulted, the call overflowed the stack, and
	// the fault is the caller's, at the call before the address in X30.
	MOVD	const_ctxX20(R2), R6
	SUB	$16, R6
	CMP	R6, R5
	BNE	claim
	MOVD	const_ctxX30(R2), R3
	SUB	$4, R3

claim:
	MOVD	R3, const_envFaultPC(R4)
	MOVD	const_ctxSp(R2), R6
	MOVD	R6, const_ctxX8(R2)      // real SP, restored by faultResume
	MOVD	R7, const_ctxX9(R2)      // where faultResume jumps
	MOVD	const_tebStackBase(R18_PLATFORM), R6
	MOVD	const_tebStackLimit(R18_PLATFORM), R7
	ADD	R7, R6
	LSR	$1, R6
	AND	$~15, R6                 // midway, within the thread's stack limits
	MOVD	R6, const_ctxSp(R2)
	MOVD	$·faultResume(SB), R6
	MOVD	R6, const_ctxPc(R2)
	MOVD	R15, R27
	MOVD	CONTINUE_EXECUTION, R0
	RET

search:
	MOVD	R15, R27
	MOVD	CONTINUE_SEARCH, R0
	RET

// func vchHandler()
TEXT ·vchHandler(SB),NOSPLIT|NOFRAME,$0
	MOVD	8(R0), R2                // R2 = CONTEXT
	MOVD	const_ctxPc(R2), R3
	MOVD	$·faultResume(SB), R4
	CMP	R4, R3
	BNE	notours
	MOVD	CONTINUE_EXECUTION, R0
	RET
notours:
	MOVD	CONTINUE_SEARCH, R0
	RET

// func faultResume()
TEXT ·faultResume(SB),NOSPLIT|NOFRAME,$0
	MOVD	R8, RSP
	JMP	(R9)

// func handlerPCs() (veh, vch, resume uintptr)
TEXT ·handlerPCs(SB),NOSPLIT,$0-24
	MOVD	$·vehHandler(SB), R0
	MOVD	R0, veh+0(FP)
	MOVD	$·vchHandler(SB), R0
	MOVD	R0, vch+8(FP)
	MOVD	$·faultResume(SB), R0
	MOVD	R0, resume+16(FP)
	RET

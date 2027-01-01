//go:build windows && !tinygo

#include "go_asm.h"
#include "textflag.h"

// These are called by Windows with the Microsoft x64 convention: RCX holds the
// EXCEPTION_POINTERS, the result goes in EAX, and RBX, RBP, RDI, RSI and R12-R15 must be
// preserved. They use only RAX, RCX, RDX and R8-R11, touch no Go state and need no stack.

#define EXCEPTION_ACCESS_VIOLATION $0xC0000005
#define CONTINUE_SEARCH 0
#define CONTINUE_EXECUTION $-1

// func vehHandler()
TEXT ·vehHandler(SB),NOSPLIT|NOFRAME,$0
	MOVQ	0(CX), AX                // AX = EXCEPTION_RECORD
	MOVL	0(AX), DX
	CMPL	DX, EXCEPTION_ACCESS_VIOLATION
	JNE	search
	MOVQ	8(CX), R8                // R8 = CONTEXT
	MOVQ	const_ctxRip(R8), R9     // R9 = faulting PC

	// Is the PC in a JIT code arena? The table is [n, lo0, hi0, lo1, hi1, ...].
	MOVQ	·jitTable(SB), R10
	TESTQ	R10, R10
	JZ	search
	MOVQ	0(R10), R11
	ADDQ	$8, R10
arena:
	TESTQ	R11, R11
	JZ	search
	CMPQ	R9, 0(R10)
	JB	next
	CMPQ	R9, 8(R10)
	JB	injit
next:
	ADDQ	$16, R10
	DECQ	R11
	JMP	arena

injit:
	// In JIT code RDI holds the Env. Is the faulting address in its guarded memory
	// reservation, or in the guard region after its virtual stack? An unguarded Env has
	// zero bounds, which nothing passes. DX = the stub to resume at.
	MOVQ	const_ctxRdi(R8), R10
	MOVQ	const_recFaultAddr(AX), R11
	MOVQ	·faultStub(SB), DX
	CMPQ	R11, const_envGuardLo(R10)
	JB	stack
	CMPQ	R11, const_envGuardHi(R10)
	JB	claim
stack:
	MOVQ	·stackFaultStub(SB), DX
	CMPQ	R11, const_envStackGuardLo(R10)
	JB	search
	CMPQ	R11, const_envStackGuardHi(R10)
	JAE	search

claim:
	MOVQ	R9, const_envFaultPC(R10)
	MOVQ	const_ctxRsp(R8), R11
	MOVQ	R11, const_ctxR8(R8)     // real RSP, restored by faultResume
	MOVQ	DX, const_ctxR9(R8)      // where faultResume jumps
	MOVQ	0x08(GS), R11            // TEB StackBase
	MOVQ	0x10(GS), DX             // TEB StackLimit
	ADDQ	DX, R11
	SHRQ	$1, R11
	ANDQ	$~15, R11                // midway, within the thread's stack limits
	MOVQ	R11, const_ctxRsp(R8)
	LEAQ	·faultResume(SB), R11
	MOVQ	R11, const_ctxRip(R8)
	MOVL	CONTINUE_EXECUTION, AX
	RET

search:
	MOVL	$CONTINUE_SEARCH, AX
	RET

// func vchHandler()
TEXT ·vchHandler(SB),NOSPLIT|NOFRAME,$0
	MOVQ	8(CX), R8                // R8 = CONTEXT
	MOVQ	const_ctxRip(R8), R9
	LEAQ	·faultResume(SB), R10
	CMPQ	R9, R10
	JNE	notours
	MOVL	CONTINUE_EXECUTION, AX
	RET
notours:
	MOVL	$CONTINUE_SEARCH, AX
	RET

// func faultResume()
TEXT ·faultResume(SB),NOSPLIT|NOFRAME,$0
	MOVQ	R8, SP
	JMP	R9

// func handlerPCs() (veh, vch, resume uintptr)
TEXT ·handlerPCs(SB),NOSPLIT,$0-24
	LEAQ	·vehHandler(SB), AX
	MOVQ	AX, veh+0(FP)
	LEAQ	·vchHandler(SB), AX
	MOVQ	AX, vch+8(FP)
	LEAQ	·faultResume(SB), AX
	MOVQ	AX, resume+16(FP)
	RET

//go:build darwin && !tinygo

#include "go_asm.h"
#include "textflag.h"

// func sigHandler()
//
// Called by the C library's signal trampoline as a SysV function
// handler(sig, info, ucontext) in DI, SI and DX, on the thread's signal stack. It uses
// only AX, CX and R8-R11 until it either claims the fault and returns (to the
// trampoline, which has the kernel restore the context) or jumps to the previous handler
// with DI, SI and DX untouched.
TEXT ·sigHandler(SB),NOSPLIT|NOFRAME,$0
	MOVQ	const_ucMcontext(DX), R8 // R8 = the machine context
	MOVQ	const_mcRip(R8), R9      // R9 = faulting PC

	// Is the PC in a JIT code arena? The table is [n, lo0, hi0, lo1, hi1, ...].
	MOVQ	·jitTable(SB), R10
	TESTQ	R10, R10
	JZ	forward
	MOVQ	0(R10), R11
	ADDQ	$8, R10
arena:
	TESTQ	R11, R11
	JZ	forward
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
	// reservation, or in the guard region after its virtual stack? CX = the stub to
	// resume at.
	MOVQ	const_mcRdi(R8), R10
	MOVQ	const_siAddr(SI), R11
	MOVQ	·faultStub(SB), CX
	CMPQ	R11, const_envGuardLo(R10)
	JB	stack
	CMPQ	R11, const_envGuardHi(R10)
	JB	claim
stack:
	MOVQ	·stackFaultStub(SB), CX
	CMPQ	R11, const_envStackGuardLo(R10)
	JB	forward
	CMPQ	R11, const_envStackGuardHi(R10)
	JAE	forward
claim:
	MOVQ	R9, const_envFaultPC(R10)
	MOVQ	CX, const_mcRip(R8)
	RET

forward:
	CMPL	DI, $10 // SIGBUS
	JEQ	bus
	MOVQ	·prevSegv(SB), AX
	JMP	AX
bus:
	MOVQ	·prevBus(SB), AX
	JMP	AX

// func sigHandlerPC() uintptr
TEXT ·sigHandlerPC(SB),NOSPLIT,$0-8
	LEAQ	·sigHandler(SB), AX
	MOVQ	AX, ret+0(FP)
	RET

TEXT libc_sigaction_trampoline<>(SB),NOSPLIT,$0-0
	JMP	libc_sigaction(SB)

GLOBL	·libc_sigaction_trampoline_addr(SB), RODATA, $8
DATA	·libc_sigaction_trampoline_addr(SB)/8, $libc_sigaction_trampoline<>(SB)

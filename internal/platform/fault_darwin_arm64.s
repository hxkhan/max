//go:build darwin && !tinygo

#include "go_asm.h"
#include "textflag.h"

// func sigHandler()
//
// Called by the C library's signal trampoline as handler(sig, info, ucontext) in R0, R1
// and R2, on the thread's signal stack. It uses only R3-R8 (and R27, the assembler's
// own temporary) until it either claims the fault and returns, to the trampoline in
// R30, which has the kernel restore the context, or jumps to the previous handler with
// R0-R2 and R30 untouched.
TEXT ·sigHandler(SB),NOSPLIT|NOFRAME,$0
	MOVD	const_ucMcontext(R2), R8 // R8 = the machine context
	MOVD	const_mcPC(R8), R3       // R3 = faulting PC

	// Is the PC in a JIT code arena? The table is [n, lo0, hi0, lo1, hi1, ...].
	MOVD	·jitTable(SB), R4
	CBZ	R4, forward
	MOVD	0(R4), R5
	ADD	$8, R4
arena:
	CBZ	R5, forward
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
	// reservation, or in the guard region after its virtual stack? R7 = the stub to
	// resume at.
	MOVD	const_mcX19(R8), R4
	MOVD	const_siAddr(R1), R5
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
	BLO	forward
	MOVD	const_envStackGuardHi(R4), R6
	CMP	R6, R5
	BHS	forward
	// A function stores its return address below its frame first (the frame is in
	// X20): when that is the store that faulted, the call overflowed the stack, and
	// the fault is the caller's, at the call before the address in X30.
	MOVD	const_mcX20(R8), R6
	SUB	$16, R6
	CMP	R6, R5
	BNE	claim
	MOVD	const_mcX30(R8), R3
	SUB	$4, R3
claim:
	MOVD	R3, const_envFaultPC(R4)
	MOVD	R7, const_mcPC(R8)
	RET

forward:
	CMPW	$10, R0 // SIGBUS
	BEQ	bus
	MOVD	·prevSegv(SB), R3
	JMP	(R3)
bus:
	MOVD	·prevBus(SB), R3
	JMP	(R3)

// func sigHandlerPC() uintptr
TEXT ·sigHandlerPC(SB),NOSPLIT,$0-8
	MOVD	$·sigHandler(SB), R0
	MOVD	R0, ret+0(FP)
	RET

TEXT libc_sigaction_trampoline<>(SB),NOSPLIT,$0-0
	JMP	libc_sigaction(SB)

GLOBL	·libc_sigaction_trampoline_addr(SB), RODATA, $8
DATA	·libc_sigaction_trampoline_addr(SB)/8, $libc_sigaction_trampoline<>(SB)

TEXT libc_sys_icache_invalidate_trampoline<>(SB),NOSPLIT,$0-0
	JMP	libc_sys_icache_invalidate(SB)

GLOBL	·libc_sys_icache_invalidate_trampoline_addr(SB), RODATA, $8
DATA	·libc_sys_icache_invalidate_trampoline_addr(SB)/8, $libc_sys_icache_invalidate_trampoline<>(SB)

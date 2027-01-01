#include "go_asm.h"
#include "textflag.h"

// func faultTrap()
//
// Where a fault in a guard region resumes (see platform.InstallFaultHandler), with the
// faulting JIT code's registers: the Env in DI and the active frame in SI. It leaves
// like a trap stub emitted by the backend, except that the function is identified later
// from EnvHeader.FaultPC.
TEXT ·faultTrap(SB),NOSPLIT|NOFRAME,$0
	MOVQ	SI, const_envTmp(DI)
	MOVQ	$const_trapMemoryOutOfBounds, const_envTrapCode(DI)
	JMP	const_envExitPC(DI)

// func stackFaultTrap()
//
// Where a fault in the guard region after the virtual stack resumes: a stack overflow.
// RSI may already point at the frame of a callee whose return address store faulted;
// the trap handler then steps back to the caller's frame (see Env.StackGuardLo).
TEXT ·stackFaultTrap(SB),NOSPLIT|NOFRAME,$0
	MOVQ	SI, const_envTmp(DI)
	MOVQ	$const_trapStackOverflow, const_envTrapCode(DI)
	JMP	const_envExitPC(DI)

// func faultTrapPCs() (memory, stack uintptr)
TEXT ·faultTrapPCs(SB),NOSPLIT,$0-16
	LEAQ	·faultTrap(SB), AX
	MOVQ	AX, memory+0(FP)
	LEAQ	·stackFaultTrap(SB), AX
	MOVQ	AX, stack+8(FP)
	RET

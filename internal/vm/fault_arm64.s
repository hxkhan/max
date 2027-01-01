#include "go_asm.h"
#include "textflag.h"

// func faultTrap()
//
// Where a fault in a guard region resumes (see platform.InstallFaultHandler), with the
// faulting JIT code's registers: the Env in R19 and the active frame in R20. It leaves
// like a trap stub emitted by the backend, except that the function is identified later
// from EnvHeader.FaultPC.
TEXT ·faultTrap(SB),NOSPLIT|NOFRAME,$0
	MOVD	R20, const_envTmp(R19)
	MOVD	$const_trapMemoryOutOfBounds, R16
	MOVD	R16, const_envTrapCode(R19)
	MOVD	const_envExitPC(R19), R16
	JMP	(R16)

// func stackFaultTrap()
//
// Where a fault in the guard region after the virtual stack resumes: a stack overflow.
// R20 may already point at the frame of a callee whose return address store faulted;
// the fault handler then reported the call, and the trap handler steps back to the
// caller's frame (see Env.StackGuardLo).
TEXT ·stackFaultTrap(SB),NOSPLIT|NOFRAME,$0
	MOVD	R20, const_envTmp(R19)
	MOVD	$const_trapStackOverflow, R16
	MOVD	R16, const_envTrapCode(R19)
	MOVD	const_envExitPC(R19), R16
	JMP	(R16)

// func faultTrapPCs() (memory, stack uintptr)
TEXT ·faultTrapPCs(SB),NOSPLIT,$0-16
	MOVD	$·faultTrap(SB), R0
	MOVD	R0, memory+0(FP)
	MOVD	$·stackFaultTrap(SB), R0
	MOVD	R0, stack+8(FP)
	RET

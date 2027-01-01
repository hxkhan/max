#include "textflag.h"
#include "funcdata.h"

// The trampolines between Go and compiled WebAssembly code on arm64. See
// call_amd64.s for the protocol; the header offsets are abi.EnvHeader's.
//
// Registers in compiled code:
//   R19 : *abi.EnvHeader
//   R20 : the virtual stack pointer, the base of the active frame
//   R21 : the linear memory's base
//   R0  : first result; R0-R5 and F0-F5 carry the first six parameters
//   R22-R25 : kept across calls by compiled code; saved here across exits
//   R28 (g), R29, RSP and R18 are Go's and the platform's: compiled code never
//   writes them. R26 and R27 are left alone as well.
//
// A call in compiled code is a BL, and every function stores the return address
// (R30) at -16(R20) on entry and returns through it. So entering the root function
// with a call leaves in its frame the address it returns to in the trampoline, which
// stays the one it returns to however often the call exits to Go and resumes.
//
// Compiled code overwrites R30, so every exit reloads it from the frame.

// func getg() uintptr
TEXT ·getg(SB), NOSPLIT, $0-8
        MOVD g, ret+0(FP)
        RET

// Preemption (see preempt.go). A poll in compiled code that finds the goroutine asked
// to yield stores its resume address and jumps to preemptSave through
// EnvHeader.PreemptSavePC (its address, in preemptSavePC, is read by Go). Neither
// routine is a function: compiled code jumps into them with its own registers live,
// and they are not entered from Go.
//
// preemptSave saves the registers compiled code may hold a value in at a poll and the
// resume trampoline does not restore: V1-V7 and V19-V31 at 208(R19), 16 bytes each,
// X1 and X2 after them at 528, and X3-X7 and X10-X15 in EnvHeader.PreemptExtra at
// 560. X0, X8, X9, X16, X17, V0 and V16-V18 hold nothing between two instructions of
// the IR, which is where polls are. Then it exits to Go like any other resumable
// exit, asking to resume at preemptRestore.
TEXT ·preemptSave(SB), NOSPLIT|NOFRAME, $0-0
        FMOVQ F1, 208(R19)
        FMOVQ F2, 224(R19)
        FMOVQ F3, 240(R19)
        FMOVQ F4, 256(R19)
        FMOVQ F5, 272(R19)
        FMOVQ F6, 288(R19)
        FMOVQ F7, 304(R19)
        FMOVQ F19, 320(R19)
        FMOVQ F20, 336(R19)
        FMOVQ F21, 352(R19)
        FMOVQ F22, 368(R19)
        FMOVQ F23, 384(R19)
        FMOVQ F24, 400(R19)
        FMOVQ F25, 416(R19)
        FMOVQ F26, 432(R19)
        FMOVQ F27, 448(R19)
        FMOVQ F28, 464(R19)
        FMOVQ F29, 480(R19)
        FMOVQ F30, 496(R19)
        FMOVQ F31, 512(R19)
        MOVD R1, 528(R19)
        MOVD R2, 536(R19)
        MOVD R3, 560(R19)
        MOVD R4, 568(R19)
        MOVD R5, 576(R19)
        MOVD R6, 584(R19)
        MOVD R7, 592(R19)
        MOVD R10, 600(R19)
        MOVD R11, 608(R19)
        MOVD R12, 616(R19)
        MOVD R13, 624(R19)
        MOVD R14, 632(R19)
        MOVD R15, 640(R19)
        MOVD R20, 48(R19)               // EnvHeader.Tmp = VSP
        MOVD $·preemptRestore(SB), R16
        MOVD R16, 88(R19)               // EnvHeader.ResumePC = preemptRestore
        MOVD $18, R16
        MOVD R16, 64(R19)               // EnvHeader.TrapCode = TrapCodePreempt
        MOVD 72(R19), R16               // EnvHeader.ExitPC
        JMP (R16)

// preemptRestore is where Go resumes a preempted call: it restores the registers
// preemptSave saved and continues at the poll's resume address. The resume trampoline
// has restored X19-X25.
TEXT ·preemptRestore(SB), NOSPLIT|NOFRAME, $0-0
        FMOVQ 208(R19), F1
        FMOVQ 224(R19), F2
        FMOVQ 240(R19), F3
        FMOVQ 256(R19), F4
        FMOVQ 272(R19), F5
        FMOVQ 288(R19), F6
        FMOVQ 304(R19), F7
        FMOVQ 320(R19), F19
        FMOVQ 336(R19), F20
        FMOVQ 352(R19), F21
        FMOVQ 368(R19), F22
        FMOVQ 384(R19), F23
        FMOVQ 400(R19), F24
        FMOVQ 416(R19), F25
        FMOVQ 432(R19), F26
        FMOVQ 448(R19), F27
        FMOVQ 464(R19), F28
        FMOVQ 480(R19), F29
        FMOVQ 496(R19), F30
        FMOVQ 512(R19), F31
        MOVD 528(R19), R1
        MOVD 536(R19), R2
        MOVD 560(R19), R3
        MOVD 568(R19), R4
        MOVD 576(R19), R5
        MOVD 584(R19), R6
        MOVD 592(R19), R7
        MOVD 600(R19), R10
        MOVD 608(R19), R11
        MOVD 616(R19), R12
        MOVD 624(R19), R13
        MOVD 632(R19), R14
        MOVD 640(R19), R15
        MOVD 200(R19), R16              // EnvHeader.PreemptResume
        JMP (R16)

DATA ·preemptSavePC+0(SB)/8, $·preemptSave(SB)
GLOBL ·preemptSavePC(SB), RODATA, $8

// SAVE_KEPT stores the registers compiled code keeps across calls in the header, where
// SERVICE finds them again after Go has run.
#define SAVE_KEPT \
        MOVD R22, 112(R19) \
        MOVD R23, 120(R19) \
        MOVD R24, 128(R19) \
        MOVD R25, 136(R19)

#define RESTORE_KEPT \
        MOVD 112(R19), R22 \
        MOVD 120(R19), R23 \
        MOVD 128(R19), R24 \
        MOVD 136(R19), R25

// Exits are served without leaving the trampoline: compiled code jumps to service, which
// calls serviceExit in Go and jumps back to the resume address. A return to Go and a
// second call from it would resume a function that then returns through an address the
// processor's return predictor never saw pushed, and Go's own returns after an exit
// would find the addresses of the compiled calls still on it: one misprediction for
// every level of both, at every host call.
//
// SERVICE is that code. It returns to Go when serviceExit says the exit was not a
// service that can resume: a trap. A call back into the instance from the host function
// (enterNestedJIT) leaves its own address in EnvHeader.ExitPC, so it is set again.
#define SERVICE \
        SAVE_KEPT \
        MOVD R19, 8(RSP) \
        CALL ·serviceExit(SB) \
        MOVD e+0(FP), R19 \
        MOVBU 24(RSP), R16 \
        CBZ R16, leave \
        MOVD 16(RSP), R0 \
        MOVD 48(R19), R20       /* Tmp: the active frame */ \
        MOVD 0(R19), R21 \
        RESTORE_KEPT \
        ADR service, R16 \
        MOVD R16, 72(R19) \
        MOVD 88(R19), R16       /* EnvHeader.ResumePC */ \
        JMP (R16)

// func enterJIT(e *Env, code *byte, floats bool)
TEXT ·enterJIT(SB), 0, $32-17
        NO_LOCAL_POINTERS
        MOVD e+0(FP), R19
        MOVD g, 184(R19)        // EnvHeader.G
        MOVD 8(R19), R20        // StackBase
        MOVD 0(R19), R21        // MemBase
        MOVD ZR, 8(R20)         // the root frame has no caller
        ADR service, R16
        MOVD R16, 72(R19)       // EnvHeader.ExitPC
        ADD $16, R20
        MOVBU floats+16(FP), R16
        CBZ R16, ints
        FMOVQ 0(R20), F0
        FMOVQ 16(R20), F1
        FMOVQ 32(R20), F2
        FMOVQ 48(R20), F3
        FMOVQ 64(R20), F4
        FMOVQ 80(R20), F5
ints:
        MOVD 0(R20), R0
        MOVD 16(R20), R1
        MOVD 32(R20), R2
        MOVD 48(R20), R3
        MOVD 64(R20), R4
        MOVD 80(R20), R5
        MOVD code+8(FP), R16
        CALL (R16)              // returns here
        MOVD R0, -16(R20)
        VMOV V0.D[1], R16
        MOVD R16, -8(R20)       // the high half of a vector result
        SAVE_KEPT
leave:
        MOVD 0(RSP), R30        // compiled code's calls overwrote it
        RET
service:
        SERVICE

// func enterNestedJIT(e *Env, code *byte, vsp uintptr, floats bool)
TEXT ·enterNestedJIT(SB), 0, $32-25
        NO_LOCAL_POINTERS
        MOVD e+0(FP), R19
        MOVD g, 184(R19)
        MOVD vsp+16(FP), R20
        MOVD 0(R19), R21
        ADR service, R16
        MOVD R16, 72(R19)
        ADD $16, R20
        MOVBU floats+24(FP), R16
        CBZ R16, ints
        FMOVQ 0(R20), F0
        FMOVQ 16(R20), F1
        FMOVQ 32(R20), F2
        FMOVQ 48(R20), F3
        FMOVQ 64(R20), F4
        FMOVQ 80(R20), F5
ints:
        MOVD 0(R20), R0
        MOVD 16(R20), R1
        MOVD 32(R20), R2
        MOVD 48(R20), R3
        MOVD 64(R20), R4
        MOVD 80(R20), R5
        MOVD code+8(FP), R16
        CALL (R16)
        MOVD R0, -16(R20)
        VMOV V0.D[1], R16
        MOVD R16, -8(R20)       // the high half of a vector result
        SAVE_KEPT
leave:
        MOVD 0(RSP), R30        // compiled code's calls overwrote it
        RET
service:
        SERVICE

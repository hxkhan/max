#include "textflag.h"
#include "funcdata.h"

// NATIVE_STACK_CHECK returns to Go with TrapCodeNativeStack (21) in EnvHeader.TrapCode
// (64(DI)) unless the goroutine's stack (g.stack.lo is the first word of g, in R14)
// has nativeStackRoom bytes below this frame. Nothing between the check and compiled
// code can move or shrink the stack: the trampoline's own stack check, the last point
// where Go could, is behind it.
#define NATIVE_STACK_CHECK \
        MOVQ e+0(FP), DI; \
        MOVQ 0(R14), AX; \
        ADDQ ·nativeStackRoom(SB), AX; \
        CMPQ SP, AX; \
        JAE 3(PC); \
        MOVQ $21, 64(DI); \
        RET

// AMD64 Pure Go Assembly Trampolines: Go <-> JIT Execution Boundary
//
// Implements the zero-allocation, GC-safe execution trampolines transitioning
// control between the Go runtime and native JIT-compiled WebAssembly code:
//   - enterJIT: initial entry into the root Wasm function
//   - resumeJIT: resumes JIT execution after suspension (stack growth, host call,
//                or runtime memory helper)
//
// For architectural documentation, Exit-and-Resume protocol, and GC safety
// invariants, see docs/runtime.md and docs/virtual_stack.md.
// Layout and field offsets for *vm.Env match abi.EnvHeader in abi/abi.go.
//
// Register Roles across the JIT Boundary:
//   %RDI : *abi.EnvHeader (*vm.Env fixed execution context)
//   %RSI : Virtual Stack Pointer (VSP) pointing to base of active frame
//   %RBX : Linear memory base pointer (env.memBase)
//   %RAX : Return value / temporary
//   %RCX : Target function code address / table lookup scratch / ActiveFunc
//   %RDX : Temporary / resumePC jump target
//   %RSP : Go goroutine host stack (NEVER modified by JIT code)
//
// RIP-Relative Addressing in Go Assembly:
//   cmd/internal/obj/x86 does not support `lea (%rip+disp)` or intra-function
//   label addressing. We manually encode `lea [rip+disp32], reg` as raw bytes:
//     48 8d [modrm] [disp32_le] (7 bytes)
//     - RAX: 48 8d 05 [disp32]
//     - RCX: 48 8d 0d [disp32]
//     - RDX: 48 8d 15 [disp32]
//   Disp32 is relative to the byte immediately following the 7-byte LEA.

// Preemption (see preempt.go). A poll in compiled code that finds the goroutine asked
// to yield stores RAX and its resume address and jumps to preemptSave through
// EnvHeader.PreemptSavePC (its address, in preemptSavePC, is read by Go). Neither
// routine is a function: compiled code jumps into them with its own registers live,
// and they are not entered from Go.

// func getg() uintptr
//
// The current goroutine: R14 holds it in Go's internal ABI, and the wrapper that
// calls this ABI0 function leaves it there.
TEXT ·getg(SB), NOSPLIT, $0-8
        MOVQ R14, ret+0(FP)
        RET

// preemptSave saves every other register compiled code may hold a value in (R14 is
// the goroutine, which compiled code never writes), then exits to Go like any other
// resumable exit, asking to resume at preemptRestore.
TEXT ·preemptSave(SB), NOSPLIT|NOFRAME, $0-0
        MOVQ CX, 216(DI)
        MOVQ DX, 224(DI)
        MOVQ BP, 232(DI)
        MOVQ R8, 240(DI)
        MOVQ R9, 248(DI)
        MOVQ R10, 256(DI)
        MOVQ R11, 264(DI)
        MOVOU X0, 288(DI)
        MOVOU X1, 304(DI)
        MOVOU X2, 320(DI)
        MOVOU X3, 336(DI)
        MOVOU X4, 352(DI)
        MOVOU X5, 368(DI)
        MOVOU X6, 384(DI)
        MOVOU X7, 400(DI)
        MOVOU X8, 416(DI)
        MOVOU X9, 432(DI)
        MOVOU X10, 448(DI)
        MOVOU X11, 464(DI)
        MOVOU X12, 480(DI)
        MOVOU X13, 496(DI)
        MOVOU X14, 512(DI)
        MOVOU X15, 528(DI)
        MOVQ SI, 48(DI)                   // EnvHeader.Tmp = VSP
        LEAQ ·preemptRestore(SB), AX
        MOVQ AX, 88(DI)                   // EnvHeader.ResumePC = preemptRestore
        MOVQ $18, 64(DI)                  // EnvHeader.TrapCode = TrapCodePreempt
        JMP 72(DI)                        // EnvHeader.ExitPC

// preemptRestore is where Go resumes a preempted call: it restores the registers
// preemptSave and the poll saved and continues at the poll's resume address. The
// resume trampoline has restored RSI, RBX, R12, R13 and R15.
//
// RBP is a general register in compiled code, and this is where its value comes back
// after a preemption; Go's own RBP is in the resume trampoline's frame, which restores
// it on the way out. The load is written in bytes because go vet reads a routine that
// writes RBP first as a function that lost its caller's frame pointer, which this is not.
TEXT ·preemptRestore(SB), NOSPLIT|NOFRAME, $0-0
        MOVQ 216(DI), CX
        MOVQ 224(DI), DX
        BYTE $0x48; BYTE $0x8b; BYTE $0xaf; BYTE $0xe8; BYTE $0; BYTE $0; BYTE $0 // MOVQ 232(DI), BP
        MOVQ 240(DI), R8
        MOVQ 248(DI), R9
        MOVQ 256(DI), R10
        MOVQ 264(DI), R11
        MOVOU 288(DI), X0
        MOVOU 304(DI), X1
        MOVOU 320(DI), X2
        MOVOU 336(DI), X3
        MOVOU 352(DI), X4
        MOVOU 368(DI), X5
        MOVOU 384(DI), X6
        MOVOU 400(DI), X7
        MOVOU 416(DI), X8
        MOVOU 432(DI), X9
        MOVOU 448(DI), X10
        MOVOU 464(DI), X11
        MOVOU 480(DI), X12
        MOVOU 496(DI), X13
        MOVOU 512(DI), X14
        MOVOU 528(DI), X15
        MOVQ 208(DI), AX
        JMP 200(DI)                       // EnvHeader.PreemptResume

DATA ·preemptSavePC+0(SB)/8, $·preemptSave(SB)
GLOBL ·preemptSavePC(SB), RODATA, $8

// The trampolines keep only the frame pointer for Go: every other register is
// caller-saved in Go's ABI, and R14, the goroutine, is never written by compiled code.
// The exit paths save R12, R13, R15 and RBP, which compiled code keeps across a call,
// in the header for the resume trampolines (the trampolines' own frames keep Go's RBP).
//
// The register parameters are loaded from the virtual stack slots; the XMM ones only
// when floats says the function has a float or vector parameter.

// func enterJIT(e *Env, code *byte, floats bool)
//
// Transitions control from Go into the root Wasm function.
// Sets up root stack frame metadata, registers exit handlers, and jumps to code.
TEXT ·enterJIT(SB), 0, $16-17
        NO_LOCAL_POINTERS
        NATIVE_STACK_CHECK
        MOVQ BP, 8(SP)

        MOVQ e+0(FP), DI    // DI = *vm.Env
        MOVQ R14, 184(DI)   // EnvHeader.G = the goroutine, for Interrupt
        MOVQ 1*8(DI), SI    // SI = env.stackBase (&env.slots[0])
        MOVQ 0*8(DI), BX    // BX = env.memBase
        MOVQ $0, 8(SI)      // Initialize Slot -1 metadata (callerFrame = 0, callerFunc = 0)

        // Point root return slot at (SI) to normal_exit:
        BYTE $0x48; BYTE $0x8d; BYTE $0x05; BYTE $88; BYTE $0; BYTE $0; BYTE $0;
        MOVQ AX, (SI)

        // Point exitPC at 72(DI) to trap_exit:
        BYTE $0x48; BYTE $0x8d; BYTE $0x05; BYTE $86; BYTE $0; BYTE $0; BYTE $0;
        MOVQ AX, 72(DI)

        ADDQ $16, SI        // Advance VSP: root frame starts at env.slots[1]

        // Load register parameters from virtual stack slots:
        MOVBQZX floats+16(FP), AX
        TESTQ AX, AX
        JZ ints
        MOVOU 0(SI), X0
        MOVOU 16(SI), X1
        MOVOU 32(SI), X2
        MOVOU 48(SI), X3
        MOVOU 64(SI), X4
        MOVOU 80(SI), X5
ints:
        MOVQ 0(SI), CX
        MOVQ 16(SI), DX
        MOVQ 32(SI), R8
        MOVQ 48(SI), R9
        MOVQ 64(SI), R10
        MOVQ 80(SI), R11

        MOVQ code+8(FP), AX // AX = entry code address
        JMP AX              // Transfer control into Wasm JIT code

normal_exit:
        // Normal return path: top-level Wasm function finished.
        // Save scalar return value from %RAX into root slot env.slots[0].
        MOVQ AX, -16(SI)
        MOVHPS X0, -8(SI)

trap_exit:
        // Suspension / Trap exit path: Trap, stack growth, or host call.
        // Jumped here via exitPC (72(DI)). Does NOT modify -16(SI).
        MOVQ R12, 14*8(DI)
        MOVQ R13, 15*8(DI)
        MOVQ R15, 16*8(DI)
        MOVQ BP, 17*8(DI)
        MOVQ 8(SP), BP
        RET

// func resumeJIT(e *Env, code *byte, retVal uint64)
//
// Resumes JIT execution in an active frame after suspension (stack growth, host call, or helper trap).
// - Restores active VSP (%RSI) from EnvHeader.Tmp (48(DI))
// - Restores memory base (%RBX) from EnvHeader.MemBase (0(DI))
// - Passes retVal in %RAX (for host callbacks / helper returns; ignored on stack growth)
// - Updates root return slot in env.slots[0] to point to this frame's normal_exit
// - Updates exitPC at 72(DI) to point to this frame's trap_exit
// - Restores active target address (%RCX) from EnvHeader.ActiveFunc (56(DI)) for indirect calls
// - Transfers control to resumePC (%RDX)
TEXT ·resumeJIT(SB), 0, $16-24
        NO_LOCAL_POINTERS
        NATIVE_STACK_CHECK
        MOVQ BP, 8(SP)

        MOVQ e+0(FP), DI       // DI = *vm.Env
        MOVQ 6*8(DI), SI       // SI = active VSP from EnvHeader.Tmp (48(DI))
        MOVQ 0*8(DI), BX       // BX = env.memBase (reloaded in case memory moved)
        MOVQ code+8(FP), DX    // DX = resumePC
        MOVQ retVal+16(FP), AX // AX = return value (host callback / helper return)
        MOVQ 14*8(DI), R12     // restore Wasm R12
        MOVQ 15*8(DI), R13     // restore Wasm R13
        MOVQ 16*8(DI), R15     // restore Wasm R15
        MOVQ 17*8(DI), BP      // restore Wasm RBP
        MOVQ 17*8(DI), BP      // restore Wasm RBP

        // Point root return slot (env.slots[0]) to normal_exit in this active frame:
        BYTE $0x48; BYTE $0x8d; BYTE $0x0d; BYTE $24; BYTE $0; BYTE $0; BYTE $0;
        MOVQ 1*8(DI), R8
        MOVQ CX, (R8)

        // Point exitPC at 72(DI) to trap_exit:
        BYTE $0x48; BYTE $0x8d; BYTE $0x0d; BYTE $18; BYTE $0; BYTE $0; BYTE $0;
        MOVQ CX, 72(DI)

        MOVQ 7*8(DI), CX       // CX = saved target address in EnvHeader.ActiveFunc (56(DI))
        JMP DX                 // Resume JIT execution at resumePC

normal_exit:
        // Normal return path: top-level Wasm function finished.
        MOVQ AX, -16(SI)
        MOVHPS X0, -8(SI)

trap_exit:
        // Suspension / Trap exit path: Trap, stack growth, or host call.
        MOVQ R12, 14*8(DI)
        MOVQ R13, 15*8(DI)
        MOVQ R15, 16*8(DI)
        MOVQ BP, 17*8(DI)
        MOVQ 8(SP), BP
        RET

// func enterNestedJIT(e *Env, code *byte, vsp uintptr, floats bool)
//
// Transitions control from Go into a nested JIT-compiled WebAssembly function
// using a bumped frame pointer on the existing virtual stack buffer.
TEXT ·enterNestedJIT(SB), 0, $16-25
        NO_LOCAL_POINTERS
        NATIVE_STACK_CHECK
        MOVQ BP, 8(SP)

        MOVQ e+0(FP), DI       // DI = *vm.Env
        MOVQ R14, 184(DI)      // EnvHeader.G = the goroutine, for Interrupt
        MOVQ vsp+16(FP), SI    // SI = base VSP for the nested call (&env.slots[nestedSlotIdx])
        MOVQ 0*8(DI), BX       // BX = env.memBase

        // Point nested return slot at (SI) to nested_normal_exit:
        BYTE $0x48; BYTE $0x8d; BYTE $0x05; BYTE $88; BYTE $0; BYTE $0; BYTE $0;
        MOVQ AX, (SI)

        // Point exitPC at 72(DI) to nested_trap_exit:
        BYTE $0x48; BYTE $0x8d; BYTE $0x05; BYTE $86; BYTE $0; BYTE $0; BYTE $0;
        MOVQ AX, 72(DI)

        ADDQ $16, SI        // Advance VSP: nested frame starts at env.slots[nestedSlotIdx+1]

        // Load register parameters from virtual stack slots:
        MOVBQZX floats+24(FP), AX
        TESTQ AX, AX
        JZ nested_ints
        MOVOU 0(SI), X0
        MOVOU 16(SI), X1
        MOVOU 32(SI), X2
        MOVOU 48(SI), X3
        MOVOU 64(SI), X4
        MOVOU 80(SI), X5
nested_ints:
        MOVQ 0(SI), CX
        MOVQ 16(SI), DX
        MOVQ 32(SI), R8
        MOVQ 48(SI), R9
        MOVQ 64(SI), R10
        MOVQ 80(SI), R11

        MOVQ code+8(FP), AX // AX = entry code address
        JMP AX              // Transfer control into Wasm JIT code

nested_normal_exit:
        // Normal return path: nested Wasm function finished.
        // Save scalar return value from %RAX into nested slot 0 (-16(SI)).
        MOVQ AX, -16(SI)
        MOVHPS X0, -8(SI)

nested_trap_exit:
        // Suspension / Trap exit path for nested execution.
        MOVQ R12, 14*8(DI)
        MOVQ R13, 15*8(DI)
        MOVQ R15, 16*8(DI)
        MOVQ BP, 17*8(DI)
        MOVQ 8(SP), BP
        RET

// func resumeNestedJIT(e *Env, code *byte, retVal uint64, vsp uintptr)
//
// Resumes nested JIT execution in an active frame after suspension.
TEXT ·resumeNestedJIT(SB), 0, $16-32
        NO_LOCAL_POINTERS
        NATIVE_STACK_CHECK
        MOVQ BP, 8(SP)

        MOVQ e+0(FP), DI       // DI = *vm.Env
        MOVQ 6*8(DI), SI       // SI = active VSP from EnvHeader.Tmp (48(DI))
        MOVQ 0*8(DI), BX       // BX = env.memBase (reloaded in case memory moved)
        MOVQ code+8(FP), DX    // DX = resumePC
        MOVQ retVal+16(FP), AX // AX = return value (host callback / helper return)
        MOVQ vsp+24(FP), R8    // R8 = nested base vsp (&env.slots[nestedSlotIdx])
        MOVQ 14*8(DI), R12     // restore Wasm R12
        MOVQ 15*8(DI), R13     // restore Wasm R13
        MOVQ 16*8(DI), R15     // restore Wasm R15
        MOVQ 17*8(DI), BP      // restore Wasm RBP
        MOVQ 17*8(DI), BP      // restore Wasm RBP

        // Point nested return slot (vsp) to nested_normal_exit:
        BYTE $0x48; BYTE $0x8d; BYTE $0x0d; BYTE $20; BYTE $0; BYTE $0; BYTE $0;
        MOVQ CX, (R8)

        // Point exitPC at 72(DI) to nested_trap_exit:
        BYTE $0x48; BYTE $0x8d; BYTE $0x0d; BYTE $18; BYTE $0; BYTE $0; BYTE $0;
        MOVQ CX, 72(DI)

        MOVQ 7*8(DI), CX       // CX = saved target address in EnvHeader.ActiveFunc (56(DI))
        JMP DX                 // Resume JIT execution at resumePC

nested_normal_exit:
        // Normal return path: nested Wasm function finished.
        MOVQ AX, -16(SI)
        MOVHPS X0, -8(SI)

nested_trap_exit:
        // Suspension / Trap exit path for nested execution.
        MOVQ R12, 14*8(DI)
        MOVQ R13, 15*8(DI)
        MOVQ R15, 16*8(DI)
        MOVQ BP, 17*8(DI)
        MOVQ 8(SP), BP
        RET

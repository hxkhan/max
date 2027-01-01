# The virtual stack

Compiled code does not run on the processor's stack. Each instance has its own stack of 16-byte slots, and this document describes its layout, how calls move through it, and how it grows or, with guard pages, is bounded. The registers and instructions shown are amd64's, where the frame pointer is `%RSI`; on arm64 it is X20 and calls differ slightly ([arm64.md](arm64.md)).

---

## The virtual stack buffer model

Traditional WebAssembly runtimes compile guest functions to execute directly on the operating system hardware stack pointer (`%RSP`). While this mirrors standard C or Go calling conventions, it entangles guest execution with host thread state.

Max gives each instance a stack buffer of its own instead. The CPU's general-purpose register **`%RSI`** serves as the **Virtual Stack Frame Pointer**:

```mermaid
flowchart TD
    subgraph HostStack ["CPU Hardware Stack (%RSP)"]
        H1["Host Go Runtime Frame"]
        H1 --> H2["Untouched & Frozen during Wasm execution"]
    end

    subgraph VirtualStack ["Max Virtual Stack Buffer (%RSI)"]
        V1["[]vm.Slot Buffer (16-byte aligned)"]
        V1 --> F0["Frame 0 [RSI + slot*16]"]
        F0 --> F1["Frame 1 (RSI shifted by callerFrameSize)"]
        F1 --> FN["Frame N"]
    end
```

### Guarantees

1. **Complete Host Stack Isolation**:
   The host hardware stack (`%RSP`) is never pushed, popped, or modified during WebAssembly execution. WebAssembly code cannot overflow the host Go goroutine stack or C thread stack.

2. **Deterministic State Representation**:
   All local variables, activation parameters, and temporary evaluation values reside in a flat, contiguous slice of `vm.Slot` elements.

3. **Safe Dynamic Stack Growth**:
   Because stack slots are referenced via relative offsets from `%RSI` without absolute pointers, a stack on the Go heap can be moved and grown with a plain copy ([below](#dynamic-stack-growth-protocol)).

---

## Virtual frame layout and slot geometry

Each virtual stack slot is represented by a 16-byte structure ([`vm.Slot`](../internal/vm/env.go)):

```go
type Slot struct {
    Scalar uint64 // 8 bytes: stores i32, i64, f32, or f64 scalar values
    High   uint64 // 8 bytes: upper 64-bits for 128-bit SIMD (v128) vectors & frame metadata
}
```

### Frame memory geometry

```
Offset from %RSI        Field Name               Description
========================================================================================
-16 (%rsi)              abi.ReturnAddrOff        64-bit return address
-8  (%rsi)              abi.CallerMetaOff        Written only by Go, for a frame entered from Go (see Stack traces)  
----------------------------------------------------------------------------------------
  0 (%rsi)              Slot 0                   Parameter 0 (if spilled) or Local 0
 16 (%rsi)              Slot 1                   Parameter 1 (if spilled) or Local 1
 32 (%rsi)              Slot 2                   Local 2 / Spilled Register / Temp
...
```

- **Slot Indexing**: The compiler addresses virtual registers via relative displacement: `[RSI + slot*16]`.
- **16-Byte Alignment**: Guarantees natural alignment across all x86-64 memory access instructions and supports full 128-bit packed vector operations (`movdqu` / `movou`).
- **Register Calling Convention Integration**: The first six parameters are passed directly in CPU hardware registers (`%RCX, %RDX, %R8..%R11` for integers, `%XMM0..%XMM5` for floats and SIMD). Only the parameters after them are stored in virtual stack slots, eliminating memory stores on typical function calls.
- **Activation Transitions**: Calling a function shifts `%RSI` forward by the caller's frame size, its slots and the 16 bytes that hold the callee's return address (`addq $frameSize, %rsi`). Returning rewinds `%RSI` back to the caller's frame base.

---

## Function prologues and register calling convention

### Compile-time frame sizing and direct register calls in Max

Every function's frame size is fixed at compile time: the slots its parameters, locals and temporaries need after the IR generator has shared slots between values that are never live together, the slots for its second and later results, and a save area for the callee-saved registers it uses.

A function prologue has no stack check. With guard pages ([below](#guarded-stacks)) there is no check anywhere: a call past the end of the stack faults. Without them the caller checks, before each call, that its own frame still ends below the stack limit (`lea`, `cmp` against `EnvHeader.StackLimit`, and a branch to the growth stub), and the headroom beyond the limit covers the callee.

Furthermore, with the **Register Calling Convention**, function invocations pass arguments directly in registers without memory traffic:

```assembly
; Max function call (with guard pages; without, the limit check comes first):
movq   %r12, %rcx              ; pass argument 0 directly in %RCX (register-to-register)
movq   %r15, %rdx              ; pass argument 1 directly in %RDX
addq   $48, %rsi               ; shift virtual frame pointer
lea    ret(%rip), %rax         ; compute return address
movq   %rax, -16(%rsi)         ; save return address into callee Slot -1
jmp    callee_target           ; direct jump into machine code
ret:
addq   $-48, %rsi              ; restore virtual frame pointer on return
```

A call of a function with up to 6 parameters writes one word to memory, the return address.

---

## Dynamic stack growth protocol

This section applies without guard pages: with them the stack has its full size from the start ([below](#guarded-stacks)). A stack starts at `InstanceConfig.InitialStackSlots` (4,096 slots, 64 KiB, by default) and grows as calls need it up to `InstanceConfig.MaxStackSlots` (65,536 slots, 1 MiB, by default), beyond which a call traps with `TrapCodeStackOverflow`.

### The stack limit boundary

`EnvHeader.StackLimit` is the address `headroom` slots before the end of the buffer. The runtime computes the headroom when it instantiates a module, from the module's largest frame and widest signature: `max(maxFrameSlots + 64, 256) + maxCallValues`.

### Growth trigger sequence

When a caller's frame would end at or beyond `StackLimit`, the call site jumps to the growth stub:

```mermaid
sequenceDiagram
    participant JIT as Native Machine Code
    participant Env as vm.Env
    participant Go as Go Runtime (env.GrowStack)

    JIT->>JIT: Check RSI + frameSize against StackLimit (offset 80 of RDI)
    JIT->>Env: Set TrapCode = TrapCodeGrowStack
    JIT->>Env: Save current RSI to Tmp
    JIT->>Go: Leave through ExitPC
    Go->>Go: Allocate newSlots, at least twice the old length
    Go->>Go: copy(newSlots, oldSlots)
    Go->>Go: Update StackBase, StackLimit, Tmp and HostArgsPtr
    Go->>JIT: Resume at ResumePC with the moved RSI
```

### Why growth rewrites no pointers

Traditional runtimes push absolute frame pointers (`%RBP`) forming a linked list in memory. Growing the stack requires walking every frame and adjusting each pointer by the address difference between the old and new buffer.

In Max:
1. All local variables and parameters are addressed exclusively via relative offsets from `%RSI` (`[RSI + slot*16]`).
2. No internal pointers are stored within the stack buffer.
3. Growing the stack is a straightforward memory copy:

```go
newSlots := make([]Slot, newLen)
copy(newSlots, env.slots)
offset := uintptr(env.Tmp) - oldBase
env.slots = newSlots
env.StackBase = newBase
env.Tmp = uint64(newBase + offset)
```

(`Env.GrowStack`, which also moves `HostArgsPtr` and recomputes the limit. The new length is twice the old, or the old plus twice the headroom if that is more.)

The resumed code continues on the new buffer.

A frame entered from Go inside a host function (a nested call) is not limit-checked on entry, so the runtime reserves it above the suspended frames with a full headroom before entering.

## Guarded stacks

With guard pages (see [guard_pages.md](guard_pages.md)), calls have no stack limit check and the stack never grows. [`vm.NewGuardedEnv`](../internal/vm/env.go) places the stack outside the Go heap, at its maximum size (`MaxStackSlots`, 1 MiB by default) from the start, and ends it where an inaccessible guard region begins. The whole stack is committed, but the OS only backs a page when it is first touched, so a shallow program uses no more memory than with a growable stack.

A call past the end faults in the guard region, and the fault handler turns that into a stack overflow trap. Every call writes its return address just below the callee's frame (on arm64 the callee does, as its first instruction), so the first access past the end is at most one frame beyond it, and the furthest access from there is the callee's frame or its outgoing arguments. `Module.stackGuardSize` sizes the guard region for that: twice the module's largest frame, plus its widest signature, plus 64 KiB.

The faulting store is usually that return address, after RSI already moved to the callee's frame, inside the guard region. The trap handler then steps RSI back by one frame of the faulting function, so the stack trace starts at the caller.

Stacks are pooled like guarded memories, up to 32 of them, and reused by exact size. `Instance.Close` returns the stack to the pool at once, unless a call is still running. A dropped instance's stack returns only after a collection, and an off-heap stack adds almost nothing to the Go heap, so every 32 fresh reservations of stacks or memories also start a collection in the background. Instantiating without closing is still slower (about 48 µs against 11 µs with `Close` on the benchmark module). A pooled stack and a reset instance keep the frames beyond the initial slots: Wasm code cannot read a slot its frame has not written, because every prologue zero-initializes the locals that need it.

---

## Stack traces

A trap gets its stack trace from what every call leaves on the virtual stack: the return address below the callee's frame ([above](#frame-memory-geometry)). The return address identifies the caller, and the caller's frame size is a constant of that function (`Frame*16 + 16`, the amount every call advances `%RSI`), so nothing else is needed to step back one frame. arm64 leaves the same layout, with the frame pointer in X20 and the callee storing its own return address (X30) at the same place, so the walk is shared ([arm64.md](arm64.md)).

### Walking the stack

When an execution trap or diagnostic backtrace is requested, the runtime reconstructs the full call chain by walking backwards through the virtual stack:

```mermaid
flowchart TD
    Start["Active Trap / Backtrace Request
Current RSI = EnvHeader.Tmp"] --> ReadRet["Read Return Address:
RIP = [-16(RSI)]"]
    ReadRet --> Lookup{"RIP inside a function?
(Module.funcAt)"}
    Lookup -->|Yes| Record["Record Stack Frame:
Caller Function Index, Call Site RIP"]
    Record --> Step["Step Back to Caller Frame:
RSI = RSI - (caller.Frame*16 + 16)"]
    Step --> ReadRet
    Lookup -->|No: trampoline exit| Meta{"Go-written metadata
[-8(RSI)] non-zero?"}
    Meta -->|Yes: nested entry| Step2["RSI = RSI - CallerFrameBytes"]
    Step2 --> ReadRet
    Meta -->|No: root| Done["Root Frame Reached:
Call Stack Reconstructed"]
```

The steps:

1. **Locate Active Frame**:
   The runtime reads the active frame base from `EnvHeader.Tmp`, and the active function from `EnvHeader.ActiveFunc`, which every trap stub, host call exit and poll stub sets. For a fault in a guard region there is no stub: the runtime finds the function from the faulting address (`FaultPC`) and, for a stack overflow, steps the frame base back to the caller's frame.

2. **Read the Return Address**:
   `*(*uintptr)(unsafe.Pointer(rsi - 16))`.

3. **Find the Caller**:
   `Module.funcAt` binary-searches the module's functions in code address order (`codeOrder`, recorded when the image is loaded) for the one containing the return address.

4. **Rewind Virtual Pointer**:
   `rsi = rsi - (caller.Frame*16 + 16)`.

5. **Frames Entered from Go**:
   A return address outside the module's code is a Go trampoline's exit. Go stores caller metadata in that frame's slot -1 (`abi.CallerMetaOff`, `[CallerFuncIndex | CallerFrameBytes]`): for a nested host-to-Wasm entry it links to the Wasm frame that called the host, so the walk continues there; the root entry stores 0, which ends the walk. The walk also stops at the instance's stack base, so it never reads outside the buffer.

### What a trace holds

A trap is returned as a `*max.TrapError`, with fields `Code`, `Message` and `StackTrace`, a `[]max.StackFrame` (`FuncIndex`, `FuncName`, `PC`, `FrameBase`). `Instance.CaptureStackTrace` returns the same slice on request, from inside a host function for example, and `Instance.FormatStackTrace` prints one.

- **Order**: frames are innermost first. Frame 0 is the function that was running, with `PC` 0; each later frame has the return address into it.
- **Function names**: names are fixed when the module is compiled and stored in its image: the name from the `name` custom section if there is one, else the export name, else `func$N`; an import is `module.name`.
- **Inlined functions**: a function that was inlined has no frame of its own, so a trap inside it is reported in the function it was inlined into. A trace of a module compiled with `Config.DisableInlining` has every function.
- **Length**: `TrapError.Error` prints at most 50 frames. Of a longer trace it prints the first 30 and the last 10, with a line saying how many it left out.
- **One instance**: a trace covers the instance that trapped. A call into another instance goes through Go and runs on that instance's stack.
- **No host unwinder**: Unwinding operates entirely on the `vm.Slot` buffer, without invoking operating system unwinding APIs (`RtlVirtualUnwind` on Windows or `_Unwind_Backtrace` on Linux) and without risking Go runtime goroutine corruption.

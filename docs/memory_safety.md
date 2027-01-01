# Memory safety and traps

This document covers how Max keeps linear memory accesses in bounds: the memory itself, inlined bounds checks, bulk memory instructions, and the trap stubs.

The registers and instruction sequences shown are amd64's. The arm64 backend does the same things with its own registers and instructions, which [arm64.md](arm64.md) describes.

---

## Linear memory model

In WebAssembly, linear memory is a contiguous, byte-addressable array of bytes that starts out as zeros. In Max, this memory is backed directly by a byte slice managed by the execution instance ([`max.Memory`](../rt/memory.go) & [`vm.Memory`](../internal/vm/memory.go)):

- **Base Pointer**: Held in register **`%RBX`** throughout JIT code execution (X21 on arm64), and stored in `Env.MemBase`.
- **Length**: `Env.MemLen`, in bytes, at offset 16 of `*vm.Env` (`16(%rdi)`).
- **Page Size**: WebAssembly memory is allocated in standard 64 KB pages ($65,536$ bytes).
- **Growth**: Dynamic expansion via `memory.grow` is coordinated with the Go runtime via the Exit-and-Resume protocol.
- **Allocation, with guard pages**: Where guard pages are available (Windows, Linux and macOS, on amd64 and arm64), which is the default there, every memory of every size lives outside the Go heap in a reservation of a little over 4 GiB of address space with no access: 64 KiB before the memory, 4 GiB for the memory to grow into, and a 32 MiB guard region after it ([Guard Pages](guard_pages.md)). Pages are committed as the memory grows, so growth happens in place with no copy and a stable base, and untouched pages are zero without being cleared. This holds for memories created with `NewMemory` too, and with `Config.DisableGuardPages`, which changes the compiled code and not the memories.
- **Allocation, without guard pages**: On other platforms, and with `MAX_GUARD_PAGES=0`, a memory larger than 1 MiB lives outside the Go heap ([`internal/platform`](../internal/platform), `ReserveMemory`). Address space for its maximum size (4 GiB when unbounded) is reserved with no access, and pages are committed as it grows. A smaller memory starts as a Go slice, which is cheaper to create, and moves into a reservation (one copy) the first time it grows past 1 MiB. If reserving fails, a collection runs to release unreachable reservations first, and if it still fails the memory stays on the Go heap and is reallocated as it grows. `Memory.Pin` moves a memory that is on the Go heap into a reservation at once, for a host that needs its address to stay the same.
- **Reset**: `Reset` decommits pages beyond the initial size, and hands an initial region of 1 MiB or more back to the OS rather than clearing it.
- **Release**: A memory made for an instance is released by `Instance.Close`, once every instance that imported it is closed too (a reference count, `rt.Memory.refs`); a memory the host made with `NewMemory` is the host's, and a `runtime.AddCleanup` releases it once it is unreachable. Slices from `Memory.Bytes` or `View` must not be used after the instance is closed or the memory becomes unreachable: a released guarded memory's pages go back to a pool, and the next instance gets them.

---

## Bounds checking

On Windows, Linux and macOS, on amd64 and arm64, linear memories have guard regions by default, and most accesses carry no check at all. An out-of-bounds access faults in a guard region, and Max's fault handler turns the fault into the out-of-bounds trap. See [Guard Pages](guard_pages.md). The explicit check below is what every access gets on other platforms, with `Config.DisableGuardPages` or `MAX_GUARD_PAGES=0`, and for accesses whose static offset plus size exceeds the 32 MiB guard region. `memory.copy` and `memory.fill` always check explicitly ([below](#bulk-memory-operations)).

An explicitly checked access (`i32.load`, `i64.store`, `f64.load`, etc.) is validated before it dereferences memory.

```mermaid
flowchart TD
    Calc["1. Compute Effective Address:\nRCX = DynamicOffset + ImmediateOffset + OperandSize"] --> Cmp["2. Inlined Comparison:\ncmpq 16(%rdi), %rcx (memLen vs required bytes)"]
    Cmp -->|Above (Out of Bounds)| Trap["ja .trap_oob (Cold Epilogue Branch)"]
    Cmp -->|Below or Equal (Valid)| Load["Straight-Line Fallthrough:\nmovq (%rbx, %rax), %rax (Direct CPU Load)"]
    Trap --> Fault["Trap stub:\nmovq $TrapCodeMemoryOutOfBounds, 64(%rdi)\njmp *72(%rdi) (Exit to Go Runtime)"]
```

### Generated assembly sequence

```assembly
; Dynamic address in %RAX (or promoted register), immediate offset + operand size in req
leaq   req(%rax), %rcx         ; rcx = dynamic address + immediate offset + operand size
cmpq   16(%rdi), %rcx          ; compare against env.memLen (stored at offset 16 of %RDI)
ja     .trap_oob               ; branch out to cold trap on violation

; Straight-line hot path:
movq   disp(%rbx, %rax), %rax  ; direct memory load from [memBase + dynamic address + disp]
```

### Checks already made

Within a stretch of straight-line code (from one jump target to the next), the compiler remembers how far each address register has been checked ([`bounds`](../internal/compiler/bounds/bounds.go)). A later access through the same register that ends no further skips its compare: memory never shrinks, so the earlier check still holds, across calls and `memory.grow` too, until the register is written. Checks are only skipped, never moved, so a trap still happens at the access that is out of bounds.

### Safety guarantees

1. **No Fault Handler Needed**:
   Explicit checks use arithmetic comparisons rather than hardware page faults (`SIGSEGV`), so they work on every host operating system without a signal handler.

2. **Inverted Branch Prediction**:
   The branch instruction `ja .trap_oob` checks for the exceptional failure condition. Under normal operation, the CPU branch predictor predicts the branch not taken, allowing memory operations to execute with straight-line fallthrough.

3. **Fused Addresses**:
   The check and the access both use the finished 32-bit address. Where that address is computed as a base plus a shifted index, the shift and the add are fused into a single `lea` with a Scaled-Index-Base operand ([pair fusion](optimizations.md#pair-fusion)). The access itself is always `[%rbx + address + offset]`.

---

## Bulk memory operations

Max natively implements the WebAssembly Bulk Memory Operations specification:

| Instruction | Behavior | Implementation Mechanism |
| :--- | :--- | :--- |
| **`memory.copy`** | Copies $N$ bytes from source to destination offset | Inline: a bounds check of both ranges first (the operation must trap without writing anything), then for up to 32 bytes a few overlapping moves that cover any length in their range, with every load before the first store so that overlap needs no direction check. 33 to 1024 bytes take a loop of 32 bytes at a time, and longer copies `rep movsb`, which is fast but slow to start. When the destination starts inside the source the copy must run backward, and a loop moves 32 bytes at a time from the end whatever the length (a backward `rep movsb` is slow). Only scratch registers are written, so nothing is spilled around it. |
| **`memory.fill`** | Fills $N$ bytes starting at destination with byte value | Inline, as `memory.copy`: the bounds check, then the byte is broadcast to an XMM register, then overlapping stores for up to 32 bytes, a loop of 32 bytes at a time for up to 1024, or `rep stosb`. |
| **`memory.init`** | Copies bytes from a passive data segment to memory | An exit to Go, which validates the segment and the bounds before copying from `env.DataSegments`. |
| **`data.drop`** | Marks a passive data segment as dropped | An exit to Go, which releases the segment's data. A later `memory.init` that copies any bytes from it traps. |

All bulk memory operations validate their bounds first, with guard pages too: a guard region would only fault partway through, after some bytes were written. A violation traps without modifying memory.

On arm64 `memory.copy` and `memory.fill` are inline in the same way, with that backend's instructions (see [arm64.md](arm64.md#memory-accesses)).

---

## Traps

When WebAssembly execution violates language safety invariants, the runtime halts execution via an execution trap.

### Trap codes

Source: [`internal/abi/abi.go`](../internal/abi/abi.go).

The codes are declared with `iota`; their values are:

```go
type TrapCode uint64

const (
    TrapCodeNone                          TrapCode = 0
    TrapCodeUnreachable                   TrapCode = 1
    TrapCodeIntegerDivisionByZero         TrapCode = 2
    TrapCodeIntegerOverflow               TrapCode = 3
    TrapCodeMemoryOutOfBounds             TrapCode = 4
    TrapCodeTableOutOfBounds              TrapCode = 5
    TrapCodeIndirectCallSignatureMismatch TrapCode = 6
    TrapCodeStackOverflow                 TrapCode = 7
    TrapCodeGrowStack                     TrapCode = 8
    TrapCodeHostCall                      TrapCode = 9
    TrapCodeMemoryGrow                    TrapCode = 10
    TrapCodeMemoryCopy                    TrapCode = 11
    TrapCodeMemoryFill                    TrapCode = 12
    TrapCodeMemoryInit                    TrapCode = 13
    TrapCodeDataDrop                      TrapCode = 14
    TrapCodeInvalidConversionToInteger    TrapCode = 15
    TrapCodeForeignCall                   TrapCode = 16
    TrapCodeForeignCallUnsupported        TrapCode = 17
    TrapCodePreempt                       TrapCode = 18
    TrapCodeInterrupted                   TrapCode = 19
    TrapCodeTableOp                       TrapCode = 20
    TrapCodeNativeStack                   TrapCode = 21
)
```

Not every code is an error. `TrapCodeGrowStack`, `TrapCodeHostCall`, `TrapCodeMemoryGrow`, `TrapCodeMemoryInit`, `TrapCodeDataDrop`, `TrapCodeForeignCall`, `TrapCodePreempt` and `TrapCodeTableOp` are requests: compiled code leaves for Go, Go does the work, and the code resumes. `TrapCodeInterrupted` ends a call that `Instance.Interrupt` interrupted. `TrapCodeNativeStack` is set by a trampoline, never by compiled code: the goroutine's stack has too little room for a fault to be delivered on it, and Go grows it and enters again ([guard_pages.md](guard_pages.md#windows)).

### Trap stubs

Rather than embedding a trap exit sequence at every safety check site, all branches to the same trap in a function target one shared cold stub (`Config.DisableColdTrapSinking` gives every site its own):

```assembly
; Cold trap stub (emitTrap in internal/compiler/amd64/traps.go):
.trap_oob:
    movq   %rsi, 48(%rdi)      ; env.Tmp = the active frame
    movq   $func_id, 56(%rdi)  ; env.ActiveFunc = this function
    movq   $4, 64(%rdi)        ; env.TrapCode = TrapCodeMemoryOutOfBounds
    jmp    *72(%rdi)           ; exit to Go runtime via env.ExitPC
    ud2                        ; hardware fault barrier (defense-in-depth)
```

- **Instruction Cache Efficiency**: Cold trap exit code does not pollute cache lines dedicated to active arithmetic loops.
- **Hardware Fault Barrier**: On amd64 every trap stub ends with a `UD2` (undefined instruction), so that execution can never fall through into adjacent code.

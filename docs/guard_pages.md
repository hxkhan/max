# Guard pages

With guard pages, JIT code skips the bounds check of almost every linear memory access. Each memory sits in a reservation large enough that any 32-bit address plus a small static offset lands either in the memory or in inaccessible address space. An out-of-bounds access then faults, and a fault handler turns the fault into the ordinary out-of-bounds trap.

The design follows wasmtime's (4 GiB plus a 32 MiB guard region), adapted to running JIT code on goroutine stacks from Go assembly.

Guard pages work on Windows, Linux and macOS, on amd64 and on arm64. The registers and instruction sequences shown here are amd64's (the `Env` in RDI, the active frame in RSI, the memory's base in RBX); on arm64 those are X19, X20 and X21, and [arm64.md](arm64.md#guard-pages) describes what else differs there.

## Reservation layout

[`vm.NewGuardedMemory`](../internal/vm/memory.go) reserves `platform.GuardedReservation` bytes:

| Region | Size | Access |
| --- | --- | --- |
| Pre-guard | `PreGuardSize` (64 KiB) | none |
| Memory span | `MemorySpan` (4 GiB) | committed up to the memory's size, then none |
| Guard | `GuardSize` (32 MiB) | none |

`MemBase` points at the start of the memory span, even while the memory is empty. Growing commits more of the span, so the base never moves. The pre-guard keeps the base aligned to the 64 KiB Windows allocation granularity, and catches code generation bugs with negative displacements.

## Which checks are dropped

With `compiler.Options.GuardPages` (on amd64, [`ops_memory.go`](../internal/compiler/amd64/ops_memory.go)):

- An access `[RBX + addr + offset]` with `offset + size <= GuardSize` has no check. The address is a zero-extended 32-bit value, so the access ends below `MemBase + 4 GiB + 32 MiB`.
- A constant address with `addr + offset + size <= MemorySpan + GuardSize` has no check.
- Anything else keeps its explicit check against `Env.MemLen`.
- `memory.copy` and `memory.fill` always check both of their ranges first. They must trap without writing anything, and a guard region would only fault partway through.

On arm64 the same accesses lose their check, with one addition: a store wider than one byte first loads its last byte, unless an access before it in the same block already reached that far from the same address. A store that straddles the end of the memory faults, but the processor may have written the bytes before the end by then, and a store that traps must write nothing. See [arm64.md](arm64.md#guard-pages).

This relies on i32 values being zero-extended in 64-bit registers. Every 32-bit operation, `movl` load and `I32Mov` keeps that true. Go-side entry points mask i32 arguments to 32 bits (`Func.setArg`), because the entry trampoline loads register arguments from their slots with 64-bit moves.

Code compiled with guard pages may only run with guarded memories. Instantiation creates guarded memories, and rejects an imported memory without guard regions.

## The fault handler

[`platform.InstallFaultHandler`](../internal/platform/fault.go) installs a process-wide handler once. It claims a fault only if both of these hold:

1. The faulting instruction is in a JIT code arena. Arenas are registered by `AllocCode` and removed by `FreeCode`, in a table the handler reads without locks.
2. The faulting address lies in a guard region of the `Env` held in RDI: its guarded memory reservation, between `Env.GuardLo` and `Env.GuardHi`, or the guard region after its virtual stack, between `Env.StackGuardLo` and `Env.StackGuardHi`. In JIT code RDI always holds the `Env`. An unguarded `Env` has these fields zero.

It then stores the faulting PC in `Env.FaultPC` and resumes at `vm.faultTrap`, or `vm.stackFaultTrap` for the stack. The stub sets `TrapCodeMemoryOutOfBounds` (or `TrapCodeStackOverflow`) and leaves through `Env.ExitPC`, like every other trap. JIT code never moves RSP, so the exit restores the Go registers from the trampoline's frame as usual.

Each operating system has a handler per architecture. The sections below describe the amd64 ones; the arm64 ones ([`fault_windows_arm64.s`](../internal/platform/fault_windows_arm64.s), [`fault_linux_arm64.s`](../internal/platform/fault_linux_arm64.s), [`fault_darwin_arm64.s`](../internal/platform/fault_darwin_arm64.s)) work the same way with the `Env` in X19. The instance's trap handler then attributes the trap to the function containing `FaultPC` (`Module.funcAt`).

Every other fault goes to the Go runtime unchanged, so nil dereferences in Go code still panic.

### Windows

[`fault_windows_amd64.s`](../internal/platform/fault_windows_amd64.s) adds a vectored exception handler and a vectored continue handler, both at the front, ahead of the Go runtime's.

- **The continue handler** is needed because Windows runs the continue handlers even after an exception handler has resumed execution, and the Go runtime's last continue handler aborts the process for any exception. Max's continue handler resumes again when the context is the one its exception handler prepared.
- **The resume stack:** a resumed context's stack pointer must lie within the thread's system stack, which a goroutine stack is not. As the Go runtime does for its own panics, the handler resumes at `faultResume` with RSP inside the thread's stack (read from the TEB), the real RSP in R8 and the fault stub in R9. `faultResume` restores RSP and jumps. R8 and R9 are dead at a trap. (The arm64 handler uses X8 and X9.)

Windows dispatches the exception on the faulting goroutine's stack: compiled code keeps its frames on the virtual stack and leaves RSP in the trampoline's frame. Before any handler runs, Windows has pushed a `CONTEXT` with the processor's extended state, and `RtlDispatchException` has called the handlers. Together that is about 1.9 KiB and the size of the extended state: 2.7 KiB measured with AVX (832 bytes of state), 4.3 KiB measured with AVX-512 (2.4 KiB of state), and so about 13 KiB with AMX (11 KiB). The Go runtime keeps about 5 KiB below a Go function for the purpose (`stackSystem` and the stack guard). What does not fit is written below the stack, over whatever is there; Go 1.27.5 and later end the process when they see it ("exception dispatched below goroutine stack bottom").

So on Windows the amd64 trampolines do not enter compiled code unless the goroutine's stack has 32 KiB below them (`platform.FaultStackRoom`, `NATIVE_STACK_CHECK` in [`call_amd64.s`](../internal/vm/call_amd64.s)). One that finds less returns with `TrapCodeNativeStack`, and `Env.Call` grows the stack and calls it again. The check comes after the trampoline's own stack check, the last point where Go could move or shrink the stack, so the room is there for as long as compiled code runs. A goroutine that calls into a module on Windows therefore has a stack of 64 KiB or more. On arm64 the context is under 1 KiB and Go's reserve is enough. `TestFaultDepth` in package `rt` measures what a fault uses on the machine it runs on, and fails if that passes half the room.

The room covers faults in compiled code. A fault in Go code, such as a nil dereference in a host function, is the Go runtime's to handle, with the room the Go runtime keeps; on a processor with AMX state that is not enough on a nearly full stack, in any Go program.

### Linux

[`fault_linux_amd64.s`](../internal/platform/fault_linux_amd64.s) replaces the SIGSEGV and SIGBUS actions with raw `rt_sigaction` calls. It keeps the Go runtime's own flags, mask and restorer, and remembers its handlers.

- **Where it runs:** the Go runtime requires `SA_ONSTACK` of any other handler, so Max's handler runs on the thread's signal stack, never on a goroutine stack.
- **Claiming a fault:** it points the saved RIP at the fault stub and returns, and the kernel restores the rest of the context. Unlike Windows, no stack-limit workaround is needed.
- **Every other fault** is forwarded by a tail jump to the Go runtime's handler with the original arguments.

If the Go runtime later reinstalls its own handler, for example after `os/signal.Notify(syscall.SIGSEGV)`, a fault in a guard region crashes the process. It is never mistaken for an ordinary access.

### macOS

[`fault_darwin_amd64.s`](../internal/platform/fault_darwin_amd64.s) is the Linux handler with macOS's layouts: the registers are behind a pointer in the context (`uc_mcontext`), and an access to a page without permissions arrives as SIGBUS. Go programs on macOS make no system calls of their own, so the handler is installed with the C library's `sigaction`, which puts its own trampoline between the kernel and the handler. Releasing pages maps new anonymous memory over them, since `MADV_DONTNEED` on macOS does not promise that they read as zero afterwards.

The test suites run on an Intel macOS runner both ways, with guard pages and with explicit checks ([`.github/workflows/macos.yml`](../.github/workflows/macos.yml)). This covers Intel Macs and amd64 programs under Rosetta; a native Apple Silicon program runs the arm64 backend, whose macOS port has a job in the same workflow and is described in [arm64.md](arm64.md).

Other operating systems keep explicit bounds checks.

## The virtual stack

The virtual stack gets a guard region too. Calls in code compiled with guard pages skip the stack limit check (on amd64 a `lea`, `cmp` and `jae`), and their stack growth stubs are gone. The stack sits outside the Go heap at its maximum size, followed by a guard region recorded in `Env.StackGuardLo` and `StackGuardHi`. The fault handler checks that range after the memory's and resumes at `vm.stackFaultTrap`, which raises `TrapCodeStackOverflow`. On arm64 it is the callee's first instruction, the store of its return address, that faults when the frame starts past the stack's end; the handler recognises that store and reports the call, so the trap is attributed to the caller as on amd64 ([arm64.md](arm64.md#guard-pages)). See [virtual_stack.md](virtual_stack.md#guarded-stacks) for the layout and how the stack trace is recovered.

## Enabling it

Guard pages are on by default wherever `InstallFaultHandler` succeeds: Windows, Linux and macOS, on amd64 and on arm64 (see [arm64.md](arm64.md) for what differs there). Elsewhere every access keeps its explicit check.

`rt.GuardPagesAvailable()` reports whether they can be used in this process: the handler is installed, and `MAX_GUARD_PAGES=0` is not set.

There are two ways to opt out, and they differ:

- **`Config.DisableGuardPages`** (the `-no-guard-pages` flag of `max run`, `max compile`, `max bench` and `max asm`; also set by `NoOptConfig`) makes one engine compile an explicit check for every access and every call. Memories keep their guard regions, so such a module can still share a memory with modules compiled the other way.
- **`MAX_GUARD_PAGES=0`** in the environment turns guard pages off for every engine and memory in the process: code is compiled with explicit checks, and memories are created without guard regions. Test suites use it to run both ways.

What follows from an engine's setting:

- **Host-created memories:** every memory has guard regions while guard pages are available, including those created with `max.NewMemory`, so modules compiled with guard pages can import them. If the address space for a guarded memory cannot be reserved, instantiating a module compiled with guard pages fails.
- **Another architecture:** an engine made with `NewEngineForArch` for an architecture other than the host's compiles without guard pages.
- **Ahead-of-time images:** an image compiled with guard pages (`Engine.CompileImage`, `max compile`) loads only in a process where they are available. Elsewhere, or under `MAX_GUARD_PAGES=0`, `rt.Runtime.Load` returns an error; compile the image with `-no-guard-pages` to run it there. See [aot.md](aot.md).

## Reservation reuse

Reserving 4 GiB of address space costs about 10 µs on Windows, more than a whole small instantiation. When an instance's guarded memory is released (by `Instance.Close`, once no instance holds it; or by its cleanup once a host-made memory is unreachable), the pages it used are decommitted, so they read as zero again, and the reservation is kept in a pool of up to 32 for the next memory. A full pool releases the reservation instead.

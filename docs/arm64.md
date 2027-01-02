# The arm64 backend

Max compiles WebAssembly for arm64 (AArch64) as well as amd64. The arm64 backend is
newer. This page says what it does, how its code is laid out, and what is still
missing.

## What works

On Linux, macOS and Windows, compiled code runs: every manifest of the WebAssembly 1.0 and 2.0 test
suites passes (vector instructions, tail calls, several results, reference types, bulk
memory and table instructions included). Host functions, calls
between instances, stack growth, traps with stack traces and ahead-of-time images all
work as on amd64, because everything outside the code generator and two trampolines
is shared.

Any host compiles arm64 images (`max.NewEngineForArch(max.ArchARM64, cfg)` and
`Engine.CompileImage`), whatever its own architecture.

## What is missing

| Missing | Effect |
| --- | --- |
| `MAP_JIT` | A macOS program built with the hardened runtime needs an entitlement (see macOS below). |
| Other systems | The BSDs on arm64 do not run compiled code. |
| Disassembly | `max asm` disassembles amd64 code only and refuses `-arch arm64`. |
| Some switches | `-no-peephole`, `-no-identity-move` and `-no-jump-table` (and their `Config` fields) change nothing on arm64: the backend does not read them. It always uses jump tables and shares trap stubs within a function, so `-no-trap-sinking` only affects `unreachable` instructions. |

As on amd64, a `call_indirect` through a table into a function of another instance traps if the function's type has a `v128` parameter or result: Go makes such calls, and passes 64-bit values.

## Registers

| Register | Use |
| --- | --- |
| X19 | the `*vm.Env` |
| X20 | the virtual stack pointer: the base of the active frame |
| X21 | the linear memory's base |
| X0, V0 | the first result (V0 a float or vector one); scratch |
| X0-X5, V0-V5 | the first six parameters, by position |
| X8, X9, X16, X17, V16-V18 | scratch |
| X1-X7, X10-X14 | values the allocator places, lost at a call |
| X15 | the memory's base plus the address last accessed (see Memory accesses) |
| X22-X25 | values the allocator places, kept across calls |
| V1-V7, V19-V31 | float and vector values the allocator places, lost at a call |

X28 holds Go's current goroutine, and X29, the stack pointer and X18 belong to Go and
the platform: compiled code never writes them. X26 and X27 are left alone as well.

The register allocator is the one amd64 uses ([register_allocation.md](register_allocation.md)):
it takes this table as a `regalloc.Target`.

## Guard pages

On Linux, macOS and Windows the memory and the virtual stack have guard regions as on
amd64 ([guard_pages.md](guard_pages.md)), and each system's fault handler turns a fault
in one into a trap: [`fault_linux_arm64.s`](../internal/platform/fault_linux_arm64.s)
on Linux, and the handlers described under macOS and Windows below. Compiled code then
differs from amd64's in two ways:

- **Stores probe.** A load, or a store of one byte, has no bounds check when its
  constant offset is within the guard region (larger offsets keep the explicit check). A wider store
  first loads its last byte: a store that straddles the end of the memory faults, but
  an arm64 processor may have written the bytes before the end by then, and a store
  that traps must write nothing. The memory has no holes, so a store whose last byte
  can be read is inside it. The probe is one instruction where the explicit check was
  four. A store skips it when an earlier access of the same block already reached as far
  from the same address register ([`bounds`](../internal/compiler/bounds/bounds.go)).
- **A stack overflow faults in the callee.** A call has no limit check; the callee's
  first instruction stores its return address below its frame, and that store faults
  when the frame starts past the stack's end. The handler recognises the store by its
  address (X20 - 16) and reports the call instead, from X30, so the trap is the
  caller's as it is on amd64.

## macOS

Every suite runs on an Apple Silicon runner, with guard pages and with explicit checks
([`macos.yml`](../.github/workflows/macos.yml)).

Apple Silicon needs three things Linux does not:

- **Code memory** is never writable and executable at once. Max already writes a
  module's code into read-write pages and then makes them read-execute, never the
  reverse, which macOS allows for a program that is not built with the hardened
  runtime. A hardened program (a notarized app) needs the
  `com.apple.security.cs.allow-unsigned-executable-memory` entitlement, which lifts
  that restriction; the macOS workflow signs the CLI that way and runs it. Max does
  not use `MAP_JIT`, so `com.apple.security.cs.allow-jit` alone is not expected to
  be enough.
- **The instruction cache** is flushed with the C library's `sys_icache_invalidate`
  ([`icache_darwin_arm64.go`](../internal/platform/icache_darwin_arm64.go)), not with
  the cache instructions used on Linux.
- **The fault handler**
  ([`fault_darwin_arm64.s`](../internal/platform/fault_darwin_arm64.s)) is the Linux
  one with macOS's layouts, installed through the C library's `sigaction` as on
  Intel Macs ([guard_pages.md](guard_pages.md)).

X18, which macOS and Windows reserve, is not used by compiled code on any system.

## Windows

Windows needs two things of its own:

- **The instruction cache** is flushed with `FlushInstructionCache`
  ([`icache_windows_arm64.go`](../internal/platform/icache_windows_arm64.go)).
- **The fault handler**
  ([`fault_windows_arm64.s`](../internal/platform/fault_windows_arm64.s)) is a
  vectored exception handler with a continue handler, as on amd64
  ([guard_pages.md](guard_pages.md)). A claimed fault resumes with the stack pointer
  inside the thread's stack, the real one in X8 and the fault stub in X9, both
  scratch registers of compiled code. The handler keeps X27, which Go's assembler
  uses to reach a global and Windows expects back.

## Memory accesses

An `i32` in a register is zero-extended to 64 bits, because the 32-bit form of every
instruction clears the upper half. (A frame slot may hold anything there.) So an address
is added to the memory's base as it is, which takes one cycle where an addition that
extends takes two on most processors. An access is one instruction when its offset is zero
(`ldr w1, [x21, x23]`) and two otherwise (`add x15, x21, x23` and `ldr w1, [x15, #116]`). X15 keeps that sum for the
accesses that follow at the same address: C reads and writes the fields of one
structure in a row, and a third of SQLite's sums repeat the one before. The sum is
dropped when the address register is written, at a call and at a jump target.

Without guard pages every access compares its end with the memory's length, unless
the block has already checked the same address register that far
([`bounds`](../internal/compiler/bounds/bounds.go), shared with amd64).

A division or remainder by a constant is a multiply by a magic number and shifts
([`divmagic`](../internal/compiler/divmagic/divmagic.go), shared with amd64), with no
trap checks; a power of two is shifts alone.

`memory.copy` and `memory.fill` are inline as on amd64: the bounds, then two overlapping
moves for up to 32 bytes, or a loop of 64 bytes at a time as two pairs of vectors
(`LDP`/`STP`), backward when the destination starts inside the source.

## Pairs of instructions

Most arm64 instructions can shift their second operand, and some add, so many pairs of
WebAssembly instructions are one instruction here: a shift and an addition, a field
taken out of a word, a multiplication and an addition, or a bit test and its branch.
[`fusion.go`](../internal/compiler/arm64/fusion.go) lists them, and
[optimizations.md](optimizations.md#pair-fusion) has the table for both backends.

## Preemption

Loop headers and the entries of recursive functions poll as on amd64
(see `internal/vm/preempt.go`): three instructions that load the goroutine's stack
guard through X28, compare it with the value Go sets to ask for a yield, and branch to
a cold stub. `vm.preemptSave` then stores V1-V7, V19-V31, X1-X7 and X10-X15 in the
`Env` and exits; the other registers hold nothing between two IR instructions, or are
restored by the trampoline.

## Vectors

A `v128` value is all 128 bits of a vector register, or the 16 bytes of its frame slot.
Most vector instructions are one NEON instruction (`vecOps` in `ops_simd.go` is the
table). The others:

| Instruction | How |
| --- | --- |
| `bitmask` | Each lane's top bit is shifted to its lowest, then `USRA` folds neighbouring lanes together until each half of the vector has its bits in one byte. |
| `all_true`, `any_true` | The smallest or largest lane (`UMINV`, `UMAXV`), compared with zero. `i64x2.all_true` compares each lane with zero (`CMEQ`) and checks that no comparison held. |
| Shifts by a variable | `SSHL` or `USHL` by a vector of the count, negated for a shift right. |
| `i64x2.mul` | Through general registers: NEON has no 64-bit multiply. |
| `shuffle` | `TBL` over V16 and V17, which hold the two operands. `swizzle` is `TBL` itself. |
| `pmin`, `pmax` | A comparison and `BSL`. `min` and `max` are `FMIN` and `FMAX`, which treat NaN and zeros as WebAssembly does. |
| `trunc_sat` | `FCVTZS` and `FCVTZU`, which saturate and turn NaN into zero. |

## Frames and calls

The frames are amd64's ([virtual_stack.md](virtual_stack.md)): 16-byte slots, the return
address at `[frame-16]`, the callee's frame `frameSize` bytes above the caller's. What
differs is who writes the return address. On amd64 the caller stores it and jumps. On
arm64 the caller calls with `BL`, which leaves the address in X30, and the callee stores
X30 at `[frame-16]` on entry and loads it back before `RET`. The stack then looks the
same to the Go side that walks it, grows it and resumes into it, and the processor
predicts the returns.

A call to a function of the same module is one `BL`, whose target the layout fills in
(`compiler.LocalCallPatcher`). A call of an imported function, whether a host
function or another instance's, is an exit to Go, which makes the call. Jump tables hold 32-bit distances from the table, so
arm64 code needs no fixups when it is placed.

Values the runtime patches at load time (the number of a host function, the number of a
function type) are 32-bit literal words after the function's code, loaded with a
PC-relative `LDR`.

A conditional branch reaches 1 MiB. A function too large for that is compiled a second
time with every conditional branch as a branch over an unconditional one, and its
literals inline. `MAX_DEBUG_FAR_BRANCHES=1` compiles every function that way, so the
test suites can cover it. A branch on a single bit (`TBZ`, `TBNZ`) reaches only 32 KiB. The
backend uses one when the target is near, and where it misjudged that, it compiles the
function again without them.

Loop headers are aligned to 16 bytes, as on amd64.

## Leaving for Go

Compiled code leaves as on amd64: it stores a resume address and a trap code in the Env
and branches to `Env.ExitPC`. What it reaches there is different. On amd64 the
trampoline returns to Go, which serves the exit (a host call, a grown stack, a runtime
helper) and calls a second trampoline to resume. On arm64 the trampoline that entered
the code serves the exit itself: it saves X22-X25 in the Env, calls `vm.serviceExit` on
the goroutine's stack, loads the registers again and jumps to the resume address. It
returns to Go only when the function has returned or trapped. The trampolines are in
[`internal/vm/call_arm64.s`](../internal/vm/call_arm64.s).

The reason is the processor's return predictor. Calls in compiled code are `BL` and
returns `RET`, which the predictor pairs. Returning to Go from inside a chain of compiled
calls leaves their addresses on the predictor's stack, and resuming with a second call
from Go leaves the returns of that chain without theirs: one misprediction for every
level, twice, at each host call. Serving the exit in place keeps the pairs intact, since
the exit and the resumption are plain branches and the call to Go returns before
anything else does. On an Apple M2 a host call went from 37 ns to 15, against 8 ns for a
call into the module that makes none, and a call from a host function back into the
module from 54 ns to 33.

Compiled code overwrites X30, so every path out of a trampoline reloads it from the
frame.

After code is written and made executable, `platform.MakeExecutable` flushes the
instruction cache, which arm64 does not do by itself.

## Testing on arm64 hardware

[`arm64.yml`](../.github/workflows/arm64.yml) runs on GitHub's arm64 runners: every
suite on Linux, with guard pages and with explicit checks, then with clobbered
registers poisoned and zero extension checked, with every function compiled as a large
one, and under the race detector; and every suite on Windows, both ways. All of them pass (first on 2026-12-29). Another job runs the micro-benchmarks of `benchmark/` (Max beside wazero's
compiler, wago, Go and C) and QuickJS on Linux and on Apple Silicon.
[`macos.yml`](../.github/workflows/macos.yml) runs the suites on Apple Silicon.

## Testing without arm64 hardware

The instruction encoder ([`internal/asm/arm64`](../internal/asm/arm64)) is checked
against LLVM's assembler: `testdata/golden.txt` holds the encoding `llvm-mc` gives each
test instruction, and `testdata/golden.sh` regenerates it.

The code itself runs under QEMU's user-mode emulation. Cross-compile a test binary and
run it with the emulator, in the package's directory. The suites are in the `test`
module, so these commands start in `test/`:

```sh
cd test
GOOS=linux GOARCH=arm64 go test -c -o /tmp/spec.test ./spectest
cd spectest && qemu-aarch64-static /tmp/spec.test -test.run 'TestSpecCore|TestSpecV2|TestSpecSIMD'
```

Three switches widen what the suites cover on arm64. `MAX_DEBUG_POISON_CLOBBERS=1`
overwrites every register a call or an exit may change (X0-X17 and V0-V31, but the
result) at every return and every resume, as on amd64. `MAX_DEBUG_FAR_BRANCHES=1`
compiles every function as one over 1 MiB is compiled. `MAX_DEBUG_ZERO_EXT=1` adds a check
wherever the code relies on an `i32` being zero-extended, and stops the program with a
breakpoint trap when it is not.

QEMU checks the code's behaviour, not its speed, and it does not model the instruction
cache: the cache flushes are exercised only by the jobs on hardware.

# The compiler

The compiler lowers the linear intermediate representation ([ir.md](ir.md)) to machine code and places it in executable memory. It has two backends, amd64 ([`internal/compiler/amd64`](../internal/compiler/amd64)) and arm64 ([`internal/compiler/arm64`](../internal/compiler/arm64)), behind one driver. The sections on the driver, the code arena and linking apply to both. The two between them describe the amd64 backend and its assembler: the registers and instruction sequences shown there are amd64's. [arm64.md](arm64.md) describes the arm64 backend.

---

## The driver and the backends

The driver ([`package compiler`](../internal/compiler)) knows no instruction set. It compiles the functions of each module through the `compiler.Backend` interface ([`internal/compiler/backend.go`](../internal/compiler/backend.go)), lays the results out, resolves the calls between them and places the code:

```go
// Relocation represents an external cross-function call fixup.
type Relocation struct {
	SourceID     ir.SymbolID
	TargetID     ir.SymbolID
	TargetOffset int
	// PCRel marks a 32-bit displacement relative to the end of the field (a direct
	// jump) rather than a 64-bit absolute address.
	PCRel bool
}

// InternalFixup represents a target address patch within a function's code
// that is resolved when the function is placed into an executable memory arena.
type InternalFixup struct {
	Offset       int // Byte offset within function code to write the 64-bit address
	TargetOffset int // Byte offset within function code of the destination target
}

// CompiledFunc contains the emitted machine code and metadata for a compiled function.
type CompiledFunc struct {
	Code           []byte
	Relocs         []Relocation
	InternalFixups []InternalFixup
	DisasmInfo     *ir.DisasmInfo
	// BackendSlots is the number of slots the code uses beyond the IR's frame (see
	// ir.CompiledFunc.BackendSlots).
	BackendSlots int
	// Patches are the immediates the driver writes the runtime's IDs into.
	Patches []ir.Patch
	// Features are the instruction set extensions the code uses.
	Features abi.CPUFeatures
}

// Forker is implemented by backends that can compile functions concurrently. Fork
// returns a new backend with no shared mutable state, for use by another goroutine.
type Forker interface {
	Fork() Backend
}

// Backend defines the architecture-neutral interface implemented by target code generators (e.g. AMD64, ARM64).
type Backend interface {
	// Arch returns the target ISA identifier.
	Arch() asm.Arch

	// CompileFunc lowers an IR function into machine code.
	CompileFunc(fn *ir.Func, fctx CompileContext) (CompiledFunc, error)

	// ApplyRelocation patches an external call or symbol reference in code with targetAddr.
	ApplyRelocation(code []byte, rel Relocation, targetAddr uintptr) error
}

// LocalCallPatcher is implemented by a backend whose call to a function of the same
// module is not x86's: a 32-bit displacement from the end of its field. PatchLocalCall
// sets the call at code[field:] to reach the function at code[target:].
type LocalCallPatcher interface {
	PatchLocalCall(code []byte, field, target int32) error
}
```

A backend compiles one `ir.Func` within its `CompileContext`: it allocates registers, emits machine code and returns a `CompiledFunc`. `Forker` and `LocalCallPatcher` are optional. Both backends implement `Forker`; the arm64 backend also implements `LocalCallPatcher`, and the driver writes the amd64 displacement itself. `ApplyRelocation` is used only for calls into another module's code (see [Module Relocation & Linking](#module-relocation-and-linking)). A backend registers itself with `compiler.RegisterBackend`, and `compiler.NewBackend(arch)` returns one for an architecture.

### Options

`compiler.Options` ([`options.go`](../internal/compiler/options.go)) selects what the backends do. The engine fills it from `max.Config`; the `Disable` fields correspond to the command-line switches in [cli.md](cli.md).

| Field | Effect when set |
| :--- | :--- |
| `DisableRegAlloc` | Keep every value in its frame slot instead of a register |
| `DisablePeepholeForwarding` | Do not reuse the value the previous instruction left in `%RAX` (amd64) |
| `DisableIdentityMoveElim` | Emit a move whose destination slot is its own source instead of dropping it (amd64) |
| `DisableSIBFusion` | Emit each instruction of a pair on its own instead of both as one (see [Pair fusion](optimizations.md#pair-fusion)) |
| `DisableCondMoves` | Emit every select as a branch instead of a conditional move (see [Conditional moves](optimizations.md#conditional-moves)) |
| `DisableJumpTables` | Lower `InstJumpTable` to a sequence of compares and branches instead of an inline table of addresses (amd64) |
| `DisableColdTrapSinking` | Emit a trap stub per use instead of one per trap code in a function (amd64) |
| `DisableDirectRecursionJumps` | Reach the function itself through a relocated call, like any other function of the module, instead of a direct branch to its own start |
| `GenerateDisasm` | Record `ir.DisasmInfo` for the disassembly listing |
| `DebugPoisonClobbers` | Overwrite the clobberable registers at every return and resume (see [register_allocation.md](register_allocation.md#exits-to-the-go-runtime)) |
| `DisablePreemption` | Leave out the preemption polls |
| `DisableShrinkWrap` | Save callee-saved registers in the prologue on every path |
| `GuardPages` | Compile memory accesses and calls for guarded memories and stacks: accesses whose static offset plus size fits in `platform.GuardSize` skip the bounds check, and calls skip the stack limit check |
| `KeepLayout` | Keep each module's layout in `ir.CompiledModule.Layout` after placement |
| `LayoutOnly` | Stop at the layout and leave placement to the caller; calls into other modules are then an error |

### Patches

Two values in generated code belong to the runtime rather than the module: the ID of a host function a host call stores in `EnvHeader.HostFuncID`, and the canonical ID of a signature that `call_indirect` compares with a table entry's, so that one table can hold functions of different modules. The IR and the code refer to both by the module's own indices (the imported function's index, the module's type index), and the backend records each such 32-bit immediate as an `ir.Patch`. When the driver places the code, it writes the runtime's number into each through `Context.Resolve`, which the engine implements with its host function table and its signature interner.

### Layout and placement

The driver first lays a module's functions out in one buffer, each on a 64-byte boundary, resolving the calls between them as relative displacements and recording, relative to the buffer, the jump table entries (`image.Fixup`) and the patched immediates. The layout is position-independent: placing it is allocating code memory (`platform.AllocCode`), copying it there and writing the fixups' addresses and the patches' values, which `image.Place` does. With `Options.KeepLayout` the layout is kept on `ir.CompiledModule` after placement; with `Options.LayoutOnly` the driver stops at the layout and leaves placing it to the caller. The engine compiles every module that way (`imagebuild.Compile`): `imagebuild.Build` turns the layout and the decoded module into a module image (`internal/image`), and the engine loads the image (`rt/load.go`) as it would one compiled ahead of time, placing it, filling the patches with its own IDs and instantiating from the image alone.

### CPU features

The amd64 backend uses x86-64 extensions beyond the SSE2 baseline: SSSE3, SSE4.1 and SSE4.2 for SIMD, `popcnt`, `lzcnt` and `tzcnt` (BMI1). The arm64 backend records none. The assembler records which ones each function uses, from the instruction's opcode map and prefixes ([`features.go`](../internal/asm/amd64/features.go)), and the layout and the module image carry their union (`abi.CPUFeatures`). The runtime refuses to load code that uses one the CPU lacks, with an error that names it (`platform.CPUFeatures` probes the CPU with CPUID). Without the check such code would fault, or for `lzcnt`, which a CPU without it decodes as `bsr`, silently compute the wrong result.

### Parallel compilation

Functions compile concurrently on up to `GOMAXPROCS` goroutines, for modules with at least 8 functions per goroutine (`minParallelFuncs`):

- **IR generation** (`irgen.GenerateModule`): each function's generation reads the Wasm module and writes only its own `ir.Func`. Each function collects its own vector constants, which are merged into the module's pool in function order afterwards, as a serial pass would number them. Inlining, which reads other functions, runs serially in between; jump-to-return elimination and slot compression run per function again.
- **Backend** (`compiler.compileFuncs`): a backend that implements `Forker` is forked once per extra worker (and the forks are kept for later compilations). A backend writes nothing outside itself: it reads other functions' signatures, which do not change, and returns the size of its callee-saved save area in `CompiledFunc.BackendSlots`, which the driver records in the function's `ir.CompiledFunc` (whose `TotalFrameSlots` is the whole frame).

The results are laid out in function order, so the machine code is the same whatever the number of goroutines.

---

## The amd64 lowering pipeline

Source: [`internal/compiler/amd64`](../internal/compiler/amd64).

The AMD64 backend processes each `ir.Func` through a sequence of lowering steps:

### Code structure
[`compile.go`](../internal/compiler/amd64/compile.go) holds `CompileFunc`, a short sequence of steps: `reset`, `analyze` (pair fusion and register allocation), `emitPrologue`, `emitBody`, `emitEpilogueBlock`, `emitColdCode` (traps, stack growth stubs, resume tails), then linking and the results (`funcRelocations`, `jumpTableFixups`, `disasmInfo`). [`dispatch.go`](../internal/compiler/amd64/dispatch.go) sends each IR instruction to its emitter in the `ops_*.go` files.

The emitters share a few building blocks, so a case analysis is written once:
- **Integer binary operations** ([`binop.go`](../internal/compiler/amd64/binop.go)): `emitIntBinary` lowers add, sub, and, or, xor and mul from an `intBinOp` descriptor for either width. It computes in the result's register, or in RAX (reusing the value RAX already holds), applies an operand already in the target register in place, uses `lea` for additions, and updates a slot in place (`add [slot], imm`) when the result is also the first operand. `assembleIntCmp` ([`ops_int.go`](../internal/compiler/amd64/ops_int.go)) does the same for compares.
- **Typed moves** ([`typedmove.go`](../internal/compiler/amd64/typedmove.go)): `moveReg`, `loadSlot` and `storeSlot` move a value of any Wasm type. `loadInt`/`storeInt` (in `binop.go`) and `loadFloat`/`storeFloat` ([`ops_float.go`](../internal/compiler/amd64/ops_float.go)) take the width or precision as a flag.
- **Parameter placement**: the prologue moves promoted parameters to their registers as one parallel assignment (`placeParams`, which uses `regalloc.ResolveMoves`), breaking cycles through RAX, or through a slot for XMM registers, which have no free scratch register at entry.
- **Errors**: an instruction the backend cannot lower is a compiler bug, since validation admits none. The emitter panics with `unsupported(...)`, and `CompileFunc` returns the panic as an `*ir.InternalError`.

### Function analysis and frame planning
`analyze` decides, in this order:
- The pairs of instructions to emit as one (`regalloc.FindPairs` with the backend's `fusable`), before register allocation so that the value passed between them takes no register.
- The register allocation (step 2).
- The frame. Its slots are the IR's (`ir.CompiledFunc.FrameSlots`, set by irgen) followed by one slot per callee-saved register the function uses. A slot is 16 bytes, and a callee's frame starts one more slot above, which holds the return address:
  `frameSize = frameSlots*16 + 16`
- Where the callee-saved registers are saved (shrink-wrapping, step 4).
- The poll sites: every target of a backward branch (step 6).

There is no stack check in the prologue. Each call compares the callee's frame base, `%RSI + frameSize`, with `Env.StackLimit` and branches to a cold stack growth stub when it is past it (`emitStackCheck`). With `Options.GuardPages` the check is left out and a guard region after the virtual stack faults instead.

### Register allocation

Source: [`internal/compiler/regalloc/regalloc.go`](../internal/compiler/regalloc/regalloc.go).
- The allocator is shared by both backends. On amd64 it has these registers:
  - Caller-saved `%R8`, `%R9`, `%R10`, `%R11`: tried first for a value that is not live across a call.
  - Callee-saved `%R12`, `%R13`, `%R15`, `%RBP`: tried first for a value that is live across a call, which then needs no stores or reloads there. A value live across a call takes a caller-saved register, saved and reloaded around the calls, only when its uses outnumber those moves.
  - Opening a callee-saved register no value uses yet costs a save and a restore, so it takes a loop-weighted use count of 3, or 1 in a function with a loop.
  - 13 SIMD registers (`%XMM3`–`%XMM15`) for `f32`, `f64` and `v128` values, classified by irgen (`ir.Func.RegClass`). They are all caller-saved, and a float value live across a call stays in its slot.
- Details in [Register Allocation Architecture](register_allocation.md).

### Instruction lowering and emission
- Generates a prologue that zeroes only the locals whose zero can be observed and moves promoted parameters to their registers as one parallel assignment. A function that uses no callee-saved register saves none.
- Implements the Register Calling Convention: passes parameters 0..5 in `%RCX, %RDX, %R8..%R11` (int/ptr) and `%XMM0..%XMM5` (float/SIMD) across static and indirect calls.
- Marshals host call arguments directly from source registers into `hostArgsPtr` slots, forwarding return values directly into destinations.
- Eliminates redundant 32-bit zero-extensions (`mov r32d, r32d`) on operations where hardware semantics guarantee zero-extended upper 32 bits.
- Prunes dead code after unconditional terminators (`ir.InstJump`, `ir.InstJumpTable`, `ir.InstUnreachable` and the returns, see `InstKind.IsTerminator`): nothing is emitted until the next jump target.
- Sequentially lowers 3AC IR instructions into x86-64 machine instructions using [`internal/asm/amd64`](../internal/asm/amd64).
- Applies strength reductions: shifts for multiplications and divisions by a power of two, and multiplication by a magic number for division by other constants ([`divmagic`](../internal/compiler/divmagic)).
- **Pair fusion** (`assemblePair`): a shift left by 1, 2 or 3 and the add that reads it are emitted as one `lea` with a scaled index (`assembleSIB`), and an and whose result is only compared with zero as one `test` (`emitTest`). The value passed between the two is never materialized.
- Addresses linear memory as `[RBX + address + offset]`, with the memory's base in `%RBX`.
- Emits the moves the allocator scheduled around calls for values kept in caller-saved registers (`emitSpills`).
- Lowers each conditional jump or Set, which carries its own comparison, to a `cmp` immediately followed by its `jcc` or `setcc`.
- **RAX forwarding**: an emitter that computes its result in `%RAX` and stores it to a slot records that `%RAX` still holds the slot (`setRaxReg`, with the width); the next instruction's first load of that slot into `%RAX` is skipped (`raxHoldsSlot`: only while nothing has been emitted for it yet, so `%RAX` is untouched). It removes the store-then-reload pair that an interpreter's dispatch is full of.
- **Immediate stores**: a constant stored to memory is stored as the instruction's immediate (`mov byte/word/dword/qword [mem], imm`, the 64-bit form for values that sign-extend from 32 bits) instead of through `%RDX`.

### Epilogue unification
- Every return instruction (`ir.InstRet`, `ir.InstI64Ret`, etc.) loads its result into `%RAX` or `%XMM0` and jumps to one epilogue at the end of the function; the last instruction falls into it.
- **Shrink-wrapping** ([`shrinkwrap.go`](../internal/compiler/regalloc/shrinkwrap.go)): the callee-saved registers a function uses are saved at the start of the nearest common dominator of the blocks that use them, when that is not the entry, and restored only on the returns that block dominates; a return it does not reach (a guard clause's) jumps past the restores to the epilogue's tail. The saves stay in the prologue when that block is in a cycle or reaches a return it does not dominate. `-no-shrink-wrap` turns it off.
- The epilogue reloads the callee-saved registers the function used from the frame's save area, after the IR's slots. Nothing else is written back: a frame's slots are dead once it returns.
- It returns with `jmp *-16(%rsi)`, an indirect jump through the return address slot, without touching the hardware stack pointer `%RSP` (the caller then rewinds `%RSI`).

### Cold trap sinking
- Traps (memory out-of-bounds, division by zero, stack overflow) are emitted outside the straight-line execution path at the end of the function.
- Inverted branches fall through directly to the hot path, preserving instruction cache locality.

### Loop headers: alignment and preemption polls
- Every loop header (the target of a backward branch, jump tables included) is aligned to 16 bytes with multi-byte NOPs (`Assembler.Align`, sized during branch relaxation), so that where a loop falls does not decide how the front end fetches it or which predictor entries it collides with: a poll's cost was measured swinging from nothing to 3× with its address.
- `findPollSites` marks every loop header and, in a function a call can reach again, its entry: the compiler driver finds those with `mayRecurse`, a strongly-connected-components pass over the module's static call graph (an indirect call, or one into another module, counts as unknown), and passes the answer in `CompileContext.EntryPoll`. `emitPoll` emits at each a compare of the running goroutine's stack guard with Go's preemption request and a branch to a cold stub; the stub hands over to `vm.preemptSave`, which saves every register, so the allocator and the emitters are unaware of polls (see [runtime.md](runtime.md#preemption)).

---

## Machine code encoding and branch relaxation

Source: [`internal/asm/amd64`](../internal/asm/amd64).

The assembler package provides low-level encoding for x86-64 machine instructions:

- **Prefix Generation**: Handles 64-bit operand sizing (`REX.W`) and register index extensions (`REX.R`, `REX.X`, `REX.B`). Vector instructions use the legacy SSE encodings; the assembler emits no VEX prefix.
- **ModR/M & SIB Encoding**: Encodes register-to-register, register-to-memory, and complex indexed addressing modes (`Base + Index * Scale + Displacement`).
- **Immediate Optimization**: Emits optimal immediate sizing (8-bit signed immediates where values fit; 32-bit sign-extended immediates; full 64-bit immediates via `movabsq`).
- **Instruction Families**: The ALU group (ADD, OR, AND, SUB, XOR, CMP) shares one encoding and differs only in a 3-bit operation number: `AluOp` with `AluRegReg`, `AluMemReg`, `AluConstReg` and `AluConstMem` ([`alu.go`](../internal/asm/amd64/alu.go)) encode all of them, for either width. Scalar SSE operations differ between single and double precision only in a prefix byte: `SseOp` with `SseRegReg`, and `Ucomis` and `Round`, take the precision as a flag ([`sse.go`](../internal/asm/amd64/sse.go)). The named forms (`AddqRegReg`, `MulsdRegReg`, ...) are one-line wrappers. `TestAluEncodings` and `TestSseScalarEncodings` decode every form, width and register with `x86asm`.
- **Zero Idioms**: The backend loads a constant zero with `xor r32, r32` and compares with zero via `test r, r`; both are safe because no flags are live between IR instructions (a conditional jump or Set carries its own comparison). Resume addresses for stack growth and host calls are loaded with `lea r, [rip+label]`, so only jump table entries need patching at placement.
- **Iterative Branch Relaxation**: `link()` makes three passes. Pass 1 checks every `rel8` short jump against the signed 8-bit range $[-128, +127]$ and sizes the alignment padding; a jump out of range is widened to `rel32`, the offsets are recalculated, and the pass repeats until nothing changes. Pass 2 encodes the jumps' opcodes and displacements and panics if a `rel8` displacement does not fit. Pass 3 resolves the RIP-relative `lea` instructions that load label addresses.

---

## The code arena

Source: [`internal/platform`](../internal/platform).

Backends do not allocate executable memory. They return plain byte slices with relocations, `InternalFixup` records (jump table entries, on amd64) and patches. The driver lays all functions of a module out in one buffer, and `image.Place` ([`internal/image`](../internal/image)) puts that buffer in one executable arena:

```mermaid
flowchart TD
    Backend["Backend.CompileFunc\n(plain []byte, relocations, fixups, patches)"] --> Layout["Compiler.layout\n(one buffer, functions on 64-byte boundaries,\ncalls inside the module resolved)"]
    Layout --> Place["image.Place\n(one platform.AllocCode per module, copy,\nwrite fixup addresses and patch values)"]
    Place --> Link["Compiler.link\n(Backend.ApplyRelocation for calls\ninto other modules)"]
    Link --> Exec["platform.MakeExecutable"]
```

- **One allocation**: a module's code takes one `platform.AllocCode` call instead of one `VirtualAlloc` or `mmap` per function (on Windows each `VirtualAlloc` is subject to the 64 KB allocation granularity).
- **Cache Locality**: All function machine code is placed contiguously, maximizing instruction cache and instruction TLB hit rates.
- **Stable Layout**: Every function starts on a 64-byte boundary (`funcAlign`), the block size in which the CPU fetches and caches decoded instructions. Where a function's loops fall in those blocks then depends on that function alone: with 16-byte alignment, a 3-byte change in one function moved QuickJS's interpreter loop by 5%. It costs about 1% of code memory.
- **Lifecycle & Cleanup**: When a `max.Module` or `max.Engine` is closed, the arena is unmapped in a single OS system call.

---

## Module relocation and linking

A backend compiles a call to another function before that function's position is known, so it leaves a placeholder and returns a `Relocation` for it:

1. **Calls inside a module**:
   The relocation is PC-relative (`Relocation.PCRel`). The driver resolves it while laying the module out, before the code has an address, because the distance between two functions of one layout does not depend on where the layout is placed. On amd64 the placeholder is the 32-bit displacement of a direct jump, relative to the end of its field:
   `disp32 = targetOffset - (fieldOffset + 4)`
   On arm64 the backend sets the branch itself (`LocalCallPatcher.PatchLocalCall`). A function's call to itself is a direct branch to its own start and needs no relocation (unless `Options.DisableDirectRecursionJumps` is set).
2. **Calls into another module's code**:
   These are kept until every module of the compilation is placed. `Compiler.link` then passes each to `Backend.ApplyRelocation` with the target function's address. A layout cannot hold such a call, so with `Options.LayoutOnly`, which the engine uses, it is an error.
3. **Indirect Call Table Binding**:
   Tables (`call_indirect`) hold `vm.TableEntry` structures: a function's code address, its signature's canonical ID, which the call checks, and the `Env` of the instance the code belongs to. A call whose entry belongs to the calling instance jumps to the code; one into another instance's function (a table shared through imports, or a host table) exits to Go (`TrapCodeForeignCall`), which calls the function on its own instance's state, as a call to an import from another instance does. Such calls carry their values in 8-byte words, so a signature with v128 values traps with `TrapCodeForeignCallUnsupported` on that path; results after the first are written to the caller's stack as a function of its own would leave them. The first table's entries and length are fields of the `Env`; another table's are a pair in the array at `EnvHeader.TablesPtr`, one more load. The fourth word of an entry is the reference value that names it (`TableEntry.Ref`), which `call_indirect` does not read.

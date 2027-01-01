# The runtime

How compiled code runs: the environment it is given (`vm.Env`), the registers it reserves, how calls cross between Go, compiled code and host functions, and how a running call is preempted. The registers and instruction sequences shown are amd64's; [arm64.md](arm64.md) gives the arm64 ones and says where that backend works differently.

The runtime is package [`github.com/hxkhan/max/rt`](../rt): it loads module images, instantiates them and runs their code, and holds none of the compiler, which `TestRuntimeDependencies` enforces. `max.Engine` is an `rt.Runtime` with a compiler; the types of package `max` are aliases of `rt`'s.

---

## Execution context: `vm.Env`

The [`vm.Env`](../internal/vm/env.go) structure represents the isolated execution state for a WebAssembly instance. It holds references to linear memory, virtual stack storage, global variables, indirect call tables, and host callbacks.

### The layout of `abi.EnvHeader`

To allow native machine code to access runtime fields with single-cycle displacements and zero reflection overhead, `vm.Env` embeds `abi.EnvHeader` (defined in `github.com/hxkhan/max/internal/abi`) at offset 0:

```go
type EnvHeader struct {
    MemBase     uintptr // offset 0:   raw pointer to linear memory data buffer
    StackBase   uintptr // offset 8:   raw pointer to active virtual stack buffer (env.slots[0])
    MemLen      uint64  // offset 16:  length of linear memory in bytes (for bounds checking)
    GlobalsPtr  uintptr // offset 24:  pointer to array of 64-bit global variables
    TablePtr    uintptr // offset 32:  pointer to array of TableEntry structs (32 bytes each)
    TableLen    uint64  // offset 40:  number of entries in indirect call table
    Tmp         uint64  // offset 48:  scratch storage / active RSI during host calls and traps
    ActiveFunc  uint64  // offset 56:  active function index / host bridge parameter
    TrapCode    uint64  // offset 64:  TrapCode enum (0 = none, non-zero = active trap)
    ExitPC      uintptr // offset 72:  host resume address into Go assembly bridge
    StackLimit  uintptr // offset 80:  virtual stack limit for dynamic growth triggers
    ResumePC    uintptr // offset 88:  JIT resume address after host callback or stack growth
    HostFuncID  int32   // offset 96:  target host callback ID
    HostNumArgs int32   // offset 100: argument count for host call
    HostArgsPtr uintptr // offset 104: pointer to argument buffer on virtual stack
    SavedR12    uint64  // offset 112: callee-saved R12 preserved across host suspension
    SavedR13    uint64  // offset 120: callee-saved R13 preserved across host suspension
    SavedR15    uint64  // offset 128: callee-saved R15 preserved across host suspension
    SavedRBP    uint64  // offset 136: callee-saved RBP preserved across host suspension
    GuardLo, GuardHi, StackGuardLo, StackGuardHi // offsets 144-168: guard pages
    ForeignEntry uintptr // offset 176: table entry of an indirect call into another instance
    G            uintptr // offset 184: the goroutine running the call, whose stack guard the preemption polls read
    PreemptSavePC, PreemptResume            // offsets 192, 200: where a poll exits to and resumes at
    PreemptGPRs [10]uint64; PreemptXMMs [16][2]uint64 // offsets 208, 288: every register, saved across a preemption
    FaultPC      uintptr // offset 544: PC of a JIT access that faulted in a guard region, else 0
    TablesPtr    uintptr // offset 552: pointer to an {entries, length} pair per table, for tables other than table 0
    PreemptExtra [12]uint64 // offset 560: arm64 only, the registers the two areas above do not hold
}
```

The fields named after amd64 registers hold the corresponding arm64 registers on arm64 (`SavedR12` to `SavedRBP` hold X22 to X25). Machine instructions access these fields directly via `%RDI`, or X19 on arm64 (using constants from `github.com/hxkhan/max/internal/abi`):
- Memory base: `(%rdi)`
- Memory length: `16(%rdi)`
- Stack base: `8(%rdi)`
- Stack limit: `80(%rdi)`
- Callee-saved suspension slots: `112(%rdi)`, `120(%rdi)`, `128(%rdi)`, `136(%rdi)`

---

## Register assignments on amd64

During JIT code execution, specific CPU hardware registers are reserved to maintain runtime invariants and minimize memory dereferences:

| Register | Role in Max JIT Execution | Invariant Guarantee |
| :--- | :--- | :--- |
| **`%RDI`** | **Execution Environment Pointer (`*vm.Env`)** | Preserved across all function calls. Provides base addressing for linear memory bounds, globals, tables, and host bridges. |
| **`%RSI`** | **Virtual Stack Frame Pointer (`*vm.Slot`)** | Points to the active base of the current function's 16-byte aligned virtual frame (`regVSP`). |
| **`%RBX`** | **Linear Memory Base (`EnvHeader.MemBase`)** | Base pointer to the raw byte slice backing WebAssembly linear memory (`[RBX + offset]`). |
| **`%RAX`** | **Integer Accumulator & Return Register** | Evaluates integer arithmetic; receives 32-bit and 64-bit integer return values (`i32`, `i64`). |
| **`%XMM0`** | **Float Accumulator & Return Register** | Evaluates and returns single (`f32`), double (`f64`), and 128-bit vector (`v128`) results. |
| **`%RCX`, `%RDX`, `%R8`–`%R11`** | **Calling Convention Parameter Registers 0..5** | Incoming integer and pointer arguments 0 through 5 are passed directly in these registers. |
| **`%XMM0`–`%XMM5`** | **Calling Convention Float/SIMD Parameters 0..5** | Incoming float and 128-bit vector arguments 0 through 5 are passed in these registers. |
| **`%R12`, `%R13`, `%R15`, `%RBP`** | **Promoted Callee-Saved Registers** | Preserved across function calls; allocated to hot call-crossing variables and tight loop counters. |
| **`%R8`–`%R11`** | **Promoted Caller-Saved Registers** | Allocated for active variables across non-crossing regions, and for call-crossing ones whose uses outweigh a save and reload around each call; prioritized in leaf functions to eliminate callee-saved frame stores and restores. |
| **`%R14`** | **Go Runtime `g` Pointer (Reserved)** | **Untouched by Max.** The Go AMD64 runtime ABI reserves `%R14` to point to the active goroutine; the preemption polls read its stack guard through it ([Preemption](#preemption)). |

On arm64 the environment is in X19, the frame pointer in X20 and the memory base in X21; parameters are in X0 to X5 and V0 to V5, and X22 to X25 are kept across calls. See [arm64.md](arm64.md).

---

## Execution boundaries and calling ABI

Arguments and results are passed differently across each boundary. The diagram shows the four ways into and out of compiled code on amd64; on arm64 the exits of boundaries 3 and 4 are served without returning to Go ([below](#the-exit-and-resume-protocol)).

```mermaid
flowchart TD
    subgraph Boundary1 ["1. Go to Wasm (Entry Trampoline)"]
        GoCall["max.Func.Call1(arg)"] --> EnterJIT["vm.enterJIT"]
        EnterJIT --> Setup["Load RDI=*Env, RSI=*Stack, RBX=*Memory"]
        Setup --> Code["Native Machine Code Execution"]
    end

    subgraph Boundary2 ["2. Wasm to Wasm (Internal Calls)"]
        Code --> IntCall["Direct Relative Call or Indirect Table Call"]
        IntCall --> Shift["Shift RSI by callerFrameSize; RSP is untouched"]
    end

    subgraph Boundary3 ["3. Wasm to Host (Go Callbacks)"]
        Code --> HostTrap["TrapCodeHostCall via exitPC"]
        HostTrap --> GoHost["Go Runtime Callback Execution on Go Stack"]
        GoHost --> ResumeHost["resumeJIT with return value in RAX"]
    end

    subgraph Boundary4 ["4. Wasm to Runtime Helpers (Memory Operations / Stack Growth)"]
        Code --> HelperTrap["TrapCodeMemory* or TrapCodeGrowStack via exitPC"]
        HelperTrap --> GoHelper["Go Runtime Memory / Stack Expansion"]
        GoHelper --> ResumeHelper["resumeJIT with return value in RAX (0 for stack growth)"]
    end
```

### Boundary conventions

1. **Go → Wasm (`enterJIT` / `enterNestedJIT`)**:
   - `Func.Call2` and the other fixed-arity calls write their arguments straight into the slots `Env.Args` returns (`env.slots[1 + i]` for a root call), and `Env.Call` enters with the function's code, index and result kind, all worked out when the `Func` was made.
   - The entry trampoline loads up to 6 integer arguments from those slots into `%RCX, %RDX, %R8..%R11`, and, only for a function with float or vector parameters, up to 6 into `%XMM0..%XMM5`.
   - Arguments from the seventh on remain in their assigned slots on the virtual stack.
   - The trampoline saves only the frame pointer for Go: every other register is caller-saved in Go's ABI, and `%R14`, the goroutine, is never written by compiled code. Its exit paths save `%R12`, `%R13`, `%R15` and `%RBP` in the header for the resume trampolines.
   - Upon completion the result is in `%RAX`: compiled code moves an `f32` or `f64` result's bits there before it returns. The exit stores `%RAX` in the low word of `env.slots[0]` and the high half of `%XMM0` in its high word, which together hold a `v128` result.
   - A leaf call costs about 7.5 ns end to end on an i5-13400F, 2.5 of them in the trampoline and the function.

2. **Wasm → Wasm (`call`, `call_indirect`)**:
   - Arguments 0 through 5 are passed directly in CPU hardware registers (`%RCX, %RDX, %R8..%R11` and `%XMM0..%XMM5`). Under guard pages they move there from wherever they are, as one parallel assignment (`moveCallArgs`); without, the caller-saved ones go through their slots, which the stack growth stub reloads them from.
   - Arguments from the seventh on are written to virtual stack slots: `[RSI + callerFrameSize + i*16]`.
   - `%RSI` shifts forward by `callerFrameSize`.
   - The first return value is passed in a register (`%RAX` or `%XMM0`). A function with several results stores result `k` ≥ 1 in slot `P + k - 1` of its own frame, `P` being its parameter count (`ir.InstResultStore`), and its temporaries start above those slots, so that a result is never written over a value still to be read. The caller loads each from `[RSI + callerFrameSize + slot*16]` right after the call (`ir.InstCallResult`), before anything else can use the stack above its frame. Go reads them from the same place (`Func.Result`, `Func.CallMulti`), and writes them there when it makes the call itself, for a host function or a function of another instance (`Env.SetCallResult`): the frame is found from the frame size taken before the call, since the stack may have moved by the time it returns.
   - The host stack `%RSP` is never pushed or popped.

   - **Tables and references**: a table is a `vm.Table`, shared by the instances that define, import or export it. Its entries move when it grows, so it keeps a weak list of the `Env`s that use it and rewrites their copies of its address and length (`Table.rebind`); a memory does the same for its length. A function reference is the address of a record, a `vm.TableEntry` kept in the runtime's `vm.Refs` and found there by address before every use, so compiled code holds references only as opaque 64-bit values. The table instructions and `ref.func` exit to Go with `TrapCodeTableOp` and six argument words, the operation first (`vm.TableOpGet` and the rest). A record keeps its function's instance alive until `Instance.Close`, which removes the instance's records.

   - **Tail calls** (`return_call`, `return_call_indirect`): the IR is the call, marked, followed by the return of its result, and the backend makes it a tail call when it finds exactly that (`isTailCall`), so a pass that separates the two only loses the optimization. The arguments are set up as for a call, the stack ones in the frame above; then the callee-saved registers are restored as the return would restore them, the stack arguments move down to this frame's parameter slots, and the callee is entered by a jump with `%RSI` and the return address slot untouched. It returns straight to this function's caller. No stack check is needed: the frame starts where the caller's check allowed. The inliner does not unroll a tail recursion, which would cost a frame every second level. A tail call of a function with several results is compiled as a call and a return: its results would have to be moved between frames.

3. **Nested Call Context Isolation**:
   - When a Go host callback triggers a nested Wasm call (e.g. SQLite collation-needed callbacks executing `sqlite3_create_collation_v2`), `env.Call()` hands over to `callNested`, which saves the header words that describe the suspended execution, `Tmp` through `SavedRBP`, as one block on the Go stack (`callerState`), and reserves the nested frame above the suspended frames.
   - Upon returning to the host callback and resuming the outer Wasm frame, the block is restored (with `Tmp` moved if the stack grew, and the stack limit recomputed), guaranteeing zero register corruption across nested invocation layers. A nested call costs about 15 ns on top of the host call it is made from.

4. **Wasm → Go Host Calls (`call_host`)**:
   - Arguments are marshaled directly from source physical registers or virtual stack slots into the slots `HostArgsPtr` points to, 8 bytes of each 16-byte slot above the caller's frame.
   - The JIT code stores `HostFuncID`, `HostNumArgs` and `HostArgsPtr` into `EnvHeader`, sets `TrapCode` to `TrapCodeHostCall`, and jumps to `ExitPC`.
   - The callback executes on a normal Go stack with complete GC visibility.
   - A host function is an `rt.HostFunc`, which receives its arguments as a slice over those stack slots and returns one value, or an `rt.HostFuncN`, which also receives a slice to write several results to. Neither call allocates.
   - When compiled code resumes, the result is in `%RAX`, a float as its bits, and compiled code moves it to the register or slot it belongs in.

5. **Wasm → Go Memory Helpers (`memory.grow`, `memory.init`, `data.drop`; `memory.copy` and `memory.fill` are inline, see [memory_safety.md](memory_safety.md))**:
   - Operands are written to the slots above the frame, which `HostArgsPtr` points to (`RSI + frameSize`).
   - JIT code sets `TrapCode` to the operation's code (`TrapCodeMemoryGrow`, `TrapCodeMemoryInit`, `TrapCodeDataDrop`) and exits via `ExitPC`.
   - The Go runtime executes the helper on the Go stack, returning status or page count via `resumeJIT`.
   - For init, JIT code tests the return value and traps with `TrapCodeMemoryOutOfBounds` if it is zero.

6. **Faults**: with guard pages, an access outside memory or a frame beyond the stack is not checked but faults, and the fault handler makes it a trap; see [guard_pages.md](guard_pages.md).

---

## The exit-and-resume protocol

Compiled code never calls Go. For anything that needs Go (a host function, growing memory or the stack, the table instructions, a preemption) it records what it wants in the header and jumps to `ExitPC`, and it is resumed at `ResumePC` with the result. On amd64 the exit returns from the trampoline to `Env.Call`, whose loop serves it and re-enters through `resumeJIT`:

```
[ Native JIT Execution ] 
         │ 
         │ TrapCodeHostCall / TrapCodeMemory* / TrapCodeGrowStack
         ▼ 
   jmp *exitPC(%rdi) ──────────► [ Go Assembly Trampoline ] 
                                          │ 
                                          │ Call Go runtime function on Go stack
                                          ▼ 
                                 [ Go Runtime / Host Func ] 
                                          │ 
                                          │ Return scalar result
                                          ▼ 
   jmp *resumePC(%rdi) ◄──────── [ resumeJIT Assembly ] 
         │ 
         ▼ 
[ Native JIT Execution ]
```

On arm64 the trampoline that entered the code serves the exit in place: `ExitPC` is a label inside `enterJIT`, which calls `vm.serviceExit` and branches back to `ResumePC` without returning to its caller. Calls there are real `BL` and `RET` instructions, and returning to Go between them would leave the processor's return predictor out of step ([arm64.md](arm64.md), "Leaving for Go").

### Benefits of exit-and-resume

- **Garbage Collection Safety**: The Go garbage collector never encounters unmapped or non-standard JIT frames on the host stack during a stack scan.
- **Panic & Exception Handling**: Panics inside Go host functions propagate normally through Go runtime handlers without corrupting JIT state.
- **One mechanism**: host calls, runtime helpers and preemption all leave and re-enter compiled code the same way. Only guard pages need more, a fault handler per platform ([guard_pages.md](guard_pages.md)).

---

## Preemption

Go stops the world for a garbage collection by preempting every goroutine at a safe point, and compiled code has none: without help, a collection would wait for the longest running Wasm call, with every other goroutine already stopped. A call that runs for seconds without a host call freezes the process for that long.

The runtime asks a goroutine to yield by writing `stackPreempt` into its `g.stackguard0`, which every Go function prologue compares against the stack pointer; a stop-the-world keeps writing it until the goroutine stops, and `sysmon` writes it to any goroutine that has run for 10 ms. Compiled code polls that same word. The trampolines store the goroutine in `EnvHeader.G` on entry (for `Interrupt`), and the compiler emits, at every loop header and at the entry of every function a call can reach again (one in a cycle of the module's static call graph, or making an indirect call, or a call into another module; see `compiler.mayRecurse`):

```
cmp  qword [r14+16], 0xfffffffffffffade  ; g.stackguard0 == stackPreempt?
je   poll_stub                           ; cold
```

`R14` holds the goroutine in Go's internal ABI and compiled code never writes it, so the poll is the same single compare a Go function prologue makes.

Any other function runs for a bounded time between the polls of its loops and of the functions it calls, and never polls itself; a leaf without loops costs nothing. The poll is a compare and a branch not taken, which measures at no cost per iteration in loops that do real work (its code alignment can matter in a tight loop, as any instruction's can). When the guard is set, the cold stub saves `RAX` and the resume address, records the active function for stack traces, and jumps to `vm.preemptSave` (in [`call_amd64.s`](../internal/vm/call_amd64.s)) through `EnvHeader.PreemptSavePC`: it saves every other register compiled code may hold a value in (`RCX`, `RDX`, `RBP`, `R8`–`R11`, `XMM0`–`XMM15`) into the header and exits with `TrapCodePreempt`, like any other resumable exit. The code that serves exits (`Env.service`) calls `runtime.Gosched()`, which is where the collector, or the scheduler, takes the goroutine; it then resumes at `vm.preemptRestore`, which restores the registers and jumps to the poll's resume address. Because the stub preserves everything, the register allocator need not know about polls at all. Nothing of Max's has to run for a call to be preempted, which matters: during a stop-the-world nothing of Max's can.

`Instance.Interrupt` writes the same word (as `runtime.preemptone` does) and sets a flag the service loop turns into `TrapCodeInterrupted`; a running call stops within microseconds. If the write is lost (the runtime also writes the guard while the goroutine runs Go code, as in a host function), `sysmon` sets the guard again within 10 ms. An `Interrupt` with no call running stops the next call before it enters compiled code. A host function is not cut short: the call stops when it returns. One that waits should wait in `Caller.Sleep`, or in `Caller.Wait` if it waits for something to happen, which an `Interrupt` ends at once; WASI's `poll_oneoff` does, since the guest chooses how long it sleeps.

The goroutine fields the polls read (`stack.lo`, `stack.hi` and `stackguard0` at offsets 0, 8 and 16) are not part of any Go API. Package `vm` checks at startup that the guard read there lies within the stack bounds read there, which hold a stack address (`vm.PreemptionSupported`), and `TestGoroutineLayout` pins them for the Go version in use. `Config.DisablePreemption` (`-no-preempt`) leaves the polls out.

On arm64 the poll is three instructions, reading the goroutine from X28, and the registers saved are that architecture's ([arm64.md](arm64.md)).

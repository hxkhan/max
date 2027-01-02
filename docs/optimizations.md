# Optimizations

The optimizations Max applies when it compiles a module, the switches that turn some of them off, and the tests that check them.

The frontend passes work on the IR and are the same for every target. The backend sections show the registers and instruction sequences of the amd64 backend ([`internal/compiler/amd64`](../internal/compiler/amd64)). The arm64 backend ([`internal/compiler/arm64`](../internal/compiler/arm64)) shares the register allocator and the constant-division arithmetic, and has its own registers, calling convention and instruction sequences: see [arm64.md](arm64.md).

---

## The pipeline

```mermaid
flowchart TD
    subgraph Frontend ["Frontend Passes (internal/irgen)"]
        F1["Peephole Copy Elimination"]
        F2["Condition & Branch Fusion"]
        F3["Leaf Function Inlining & Recursive Unrolling"]
        F4["Unreachable Code & Dead Block Pruning"]
        F5["Frame Slot Reuse"]
    end

    subgraph Backend ["Backend Passes (amd64 shown; see arm64.md)"]
        B1["Division & Remainder by Constants"]
        B2["Register Allocation (internal/compiler/regalloc)"]
        B3["Register-Based Calling Convention (first six parameters)"]
        B4["Dead Zero-Initialization Elimination"]
        B5["Shift-and-Add Fusion into LEA (SIB)"]
        B6["Straight-Line Fallthrough & Cold Trap Sinking"]
        B7["Indirect Jump Tables (br_table)"]
        B8["Direct Register-to-Register Comparison"]
        B9["Redundant 32-Bit Zero-Extension Elimination"]
        B10["Host Call Marshaling"]
        B11["Post-Terminator Dead Code Pruning"]
    end

    Frontend --> Backend
```

---

## Frontend optimizations

Source: [`internal/irgen`](../internal/irgen).

### Peephole copy elimination
In standard stack-machine lowering, expression results are pushed to newly allocated temporary registers, followed by an assignment instruction (`I64Mov` or `I32Mov`) when stored to a local variable (`local.set` or `local.tee`).

- **Mechanism**: The IR generator checks whether the value being stored is a temporary that the immediately preceding instruction produced. If so, it rewrites that instruction's destination to the local's register (`last.Dst = targetArg`) and emits no move.

### Condition and branch fusion
When WebAssembly performs a comparison followed immediately by a conditional branch (`i64.eq` followed by `br_if`):

- **Naive Translation**: Emits comparison → materializes boolean (0 or 1) in a register → tests it → conditional jump.
- **Fused Translation**: The condition is tracked on the abstract evaluation stack. When the branch is encountered, the generator emits a single conditional jump that carries the comparison (`JumpEqual.i64 target a b`), which the backend lowers to a compare and a conditional branch, avoiding boolean register materialization.

### Virtual stack slot reuse and frame minimization
During IR generation a temporary takes the slot of its position on the operand stack, so a function that pushes deep expressions, or that has had callees inlined into it, has more slots than values alive at once.

- **Mechanism**: A separate pass, `compressFuncSlots` ([`internal/irgen/compress.go`](../internal/irgen/compress.go)), runs on every function after inlining and dead code removal. It computes the live interval of each temporary (every register above the parameters and declared locals) and gives a slot whose value has expired to the next temporary of the same register class. Parameters and declared locals keep their slots.
- **Switch**: `-no-slot-reuse` (`DisableSlotReuse`).

### Leaf function inlining

Source: [`internal/irgen/inlining.go`](../internal/irgen/inlining.go).
Static function calls impose runtime overhead: allocating caller-callee activation frames, updating stack pointers, copying parameter slots, and inhibiting backend loop register allocation.

- **Candidate Criteria**: A callee is inlined when its size is at most 40 (`MaxInlineInstructions`; a conditional jump or a `Set` counts as two instructions), it has at most one result, and it contains no call of any kind and no `br_table`. A self-call is never inlined by this pass. A callee with vector instructions is declined when one of its locals would need zeroing. The caller's frame may not grow past 512 slots (`MaxCallerFrameSlots`). The pass repeats up to three times (`MaxInliningDepth`), so a function that became a leaf by inlining can be inlined in turn.
- **Early Returns**: A return in the middle of the callee becomes a jump to the end of the inlined code, so a callee may have any number of return instructions.
- **Parameter Aliasing**: If a formal parameter is read-only and passed as a register, the callee's parameter is aliased directly to the caller's virtual register with no move instruction.
- **Recursive Unrolling**: A small self-recursive function has its self-calls replaced by its own code, then the self-calls in those copies, up to three levels deep (`MaxRecursiveDepth`). A level is unrolled whole or not at all, and only while the function's size stays within 300 (`MaxRecursiveInstructions`) and its frame within 512 slots, so a function with one self-call gets all three levels, and one with four may get a single one. Over a whole module, unrolling may add a size of at most 65,536 (`MaxRecursiveGrowth`). A function qualifies when its size is at most 30, it has at most one result, it makes between one and four self-calls and no other call (direct, indirect or host) and has no `br_table`, and none of its self-calls is a tail call.
- **Switches**: `-no-inline` (`DisableInlining`) and `-no-recursive-inline` (`DisableRecursiveInlining`).

### Byte loops

Source: [`internal/irgen/bulkloops.go`](../internal/irgen/bulkloops.go).
A module built without the bulk memory instructions clears and copies memory with loops over single bytes, often inlined at every use.

- **Mechanism**: `rewriteBulkLoops` runs one iteration of each short loop symbolically. If all it does is store a byte that stays the same, or that it loaded, at an address that moves by one byte, and count, a guard is put in front of it. The guard computes the number of bytes, fills or copies them as `memory.fill` or `memory.copy` would, sets the loop's counters to their final values and skips the loop. The step may also be a variable that turns out to be 1 or -1, as in a `memmove` that picks its direction.
- **The loop stays**: The guard leaves the work to the loop whenever the result could differ: if a byte is out of bounds (the loop writes the ones before it and then traps), if a copy overlaps so that it reads bytes it has written, or if it wraps around. It does the same for fewer than 16 bytes (`ir.MinTryBytes`), where the loop is as fast.
- **Effect**: Over the 150 programs of [wasm.fyi](https://wasm.fyi), which are built this way, the time falls by 8%, and for three of them to under a third. Modules full of such loops take up to 30% longer to compile; SQLite, which has the instructions, takes no longer.
- **Switch**: `-no-bulk-loops` (`DisableBulkLoops`).

### Bounds checks in the module

Source: [`internal/irgen/rangecheck.go`](../internal/irgen/rangecheck.go) and [`traps.go`](../internal/irgen/traps.go).
Languages that check array indexes compile to a check before every access. MoonBit, for one, writes `if (i < 0 | i >= 5) unreachable`.

- **One comparison**: `x < 0 | x >= n` and `x >= 0 & x < n`, for a constant `n`, become one unsigned comparison of `x` with `n` (`rangeCheck`), which also lets the branch that follows use it directly.
- **One trap**: A branch over an `unreachable` is turned round, to branch to one `unreachable` at the end of the function that all such checks share (`shareTraps`). When the check holds, the code runs straight on.
- **Effect**: Over the 150 programs of [wasm.fyi](https://wasm.fyi) the time falls by 2%; a MoonBit n-body simulation takes 0.37 of it and a MoonBit interpreter 0.58.
- **Switch**: `-no-trap-sinking` (`DisableColdTrapSinking`) leaves the traps in place.

### Unreachable code and dead tail pruning

Source: [`internal/irgen/irgen.go`](../internal/irgen/irgen.go).
WebAssembly bytecode frequently leaves dead instructions after unconditional branches (`br`, `return`, `unreachable`) in generated output from compilers like Clang, Rustc, or Zig.

- **Mechanism**: The IR generator tracks unreachable control states during single-pass translation. After inlining, `compactCode` removes every instruction that no path from the function's entry reaches, and every move of a register to itself, and remaps the branches.

---

## Backend optimizations

Source: [`internal/compiler/amd64`](../internal/compiler/amd64).

The registers and instructions in this section are amd64's. Unless a subsection says otherwise, the arm64 backend does the same thing with its own instructions ([arm64.md](arm64.md)).

### Division and remainder by constants
A division or remainder whose divisor is a constant is compiled without a divide instruction and without the trap checks. The divisors 0 and 1, and for a signed operation -1 and the most negative value, keep the general path with its checks; no other constant divisor can trap.

- **Unsigned Division by $2^k$**: A logical right shift (`shrq $k, %rax` / `shrl $k, %eax`).
- **Unsigned Remainder by $2^k$**: A bitwise mask (`andq $(C - 1), %rax` / `andl $(C - 1), %eax`). For 64-bit operands the mask is used when $C - 1$ fits a 32-bit immediate.
- **Signed Division or Remainder by ±2^k**: Shifts, with 2^k − 1 added to a negative dividend first so that the result rounds toward zero.
- **Any Other Constant**: A multiplication by a precomputed "magic" number followed by shifts; the remainder is the dividend less the quotient times the divisor. The numbers come from [`internal/compiler/divmagic`](../internal/compiler/divmagic), which both backends use.

### Pair fusion
Some pairs of WebAssembly instructions are one machine instruction. An array access computes its address with a shift and an add:
```text
index_offset = index << 2
ptr = array_base + index_offset
val = load(ptr)
```

- **Mechanism**: [`regalloc.FindPairs`](../internal/compiler/regalloc/fusion.go), shared by both backends, looks for two neighbouring instructions where the second reads the result of the first, and each backend says which of them it can emit as one (`fusable` in its `ops_branch.go` or `fusion.go`):

  | Pair | amd64 | arm64 |
  | :--- | :--- | :--- |
  | Shift left by a constant 1, 2 or 3, then add | `lea` with a Scaled-Index-Base (SIB) operand: `leal (%r8, %r9, 4), %r10d` | `add` with a shifted operand |
  | Any other shift by a constant, then add or subtract | | `add`, `sub` with a shifted operand |
  | Shift or rotation by a constant, then and, or, xor | | `and`, `orr`, `eor` with a shifted operand |
  | Shift right by a constant, then an and that keeps the low bits | | `ubfx` |
  | Multiplication, then add, or subtract from a value | | `madd`, `msub` |
  | And, then a comparison with zero that decides a branch or is the result | `test` | `tst`; for a single bit `tbz`, `tbnz` or `ubfx` |

- **Condition**: the result of the first instruction is never materialized, so the second must read it exactly once, and it must be dead afterwards on every path, or overwritten by the second. This is checked against the live-out set from CFG liveness. The second instruction must not be a branch target.
- **Switch**: `-no-sib` (`DisableSIBFusion`), named after the first of these pairs, turns all of them off on both backends.

### Conditional moves
A `select` of integers is a compare and a conditional move (`cmov` on amd64, `csel` on arm64). Unlike a branch, it costs nothing extra when its condition is hard to predict: a mispredicted branch costs 15 to 20 cycles.

- **Exception**: a conditional move waits for its condition and for both values, where the processor goes on past a branch with the value it predicts. In a loop whose next condition is loaded from an address that the result decides, as in a binary search or the descent of a tree, each round would wait for the load of the round before it. Such a select is a branch. [`condmove.Chases`](../internal/compiler/condmove/condmove.go), shared by both backends, finds them by following the result through one round of the loop.
- **Effect**: over the 150 programs of wasm.fyi 0.5% less time, and 3% less compile time, since a select no longer splits its block in three. Shortest paths (`floyd-warshall`) take 37% less time, as their branch is unpredictable. Without the exception, queries of a compressed bitmap took 43% more.
- **Limits**: a `select` of floats or vectors, and an `if` around an assignment, remain branches.
- **Switch**: `-no-cond-move` (`DisableCondMoves`) makes every select a branch.

### Scalar floats and vectors in their own registers
A float or vector operation loads, computes and stores in the registers the allocator chose, with no detour through the scratch registers.

- **amd64**: a copy between `%XMM` registers is `movaps`. `movss` and `movsd` between registers merge into the destination and so wait for its old value, which ties unrelated iterations of a loop together. Other instructions that merge are kept from waiting too: a square root is computed in place on a copy of its operand, and the destination of `cvtsi2sd` is cleared first.

### Straight-line fallthrough and cold trap sinking
Safety checks (memory bounds, integer division by zero, indirect call signatures) typically require conditional branching around trap code.

- **Mechanism**: Conditions are inverted (e.g., branch on out-of-bounds rather than in-bounds). The valid, hot execution path falls through in a straight line without branch redirection.
- **Shared Cold Stubs**: All checks for the same trap condition within a function branch to one trap stub placed after the function's body.
- **Switch**: `-no-trap-sinking` (`DisableColdTrapSinking`) gives every check its own stub, still after the body. On arm64 the stubs are always shared. On both it leaves the module's own traps in place (see [Bounds checks in the module](#bounds-checks-in-the-module)).

### Hardware indirect jump tables (`br_table`)
WebAssembly `br_table` enables multi-way branching for compiled `switch` statements and state machines.

- **Mechanism**: Emits a table of addresses within the code, right after an indirect jump through it:
  ```assembly
  cmpq $N, %rax
  jae  .default_target
  lea  3(%rip), %rcx          ; the table, which follows the jump
  jmpq *(%rcx, %rax, 8)
  ```
- **Switch**: `-no-jump-table` (`DisableJumpTables`) emits a chain of compares and branches instead. The arm64 backend always emits a table, of 32-bit distances, and the switch has no effect there.

### Split-pool register allocation and per-pool cost model

Source: [`internal/compiler/regalloc/regalloc.go`](../internal/compiler/regalloc/regalloc.go).
The allocator is shared by both backends; each describes its registers to it. [register_allocation.md](register_allocation.md) describes it in full. On amd64:

- **Pools**: Integer values are kept in `%R8`–`%R11` (caller-saved) and in `%R12`, `%R13`, `%R15` and `%RBP` (callee-saved). Float and vector values are kept in `%XMM3`–`%XMM15`, all caller-saved. `%RAX`, `%RCX`, `%RDX` and `%XMM0`–`%XMM2` are scratch, and `%R14` is left to Go, which keeps the goroutine in it.
- **Order**: Values are placed hottest first, by their number of references, each weighted by 10 per enclosing loop (up to four loops deep).
- **Values That Cross No Call**: They try the caller-saved registers first and the callee-saved ones after, in every function. A small leaf function therefore runs entirely in caller-saved registers and saves nothing in its prologue.
- **Values That Cross a Call**: An integer value live across a call tries the callee-saved registers first. Failing that it takes a caller-saved register, stored before and reloaded after the calls it crosses, if its weighted reference count is higher than the weighted number of those stores and reloads. A float or vector value that crosses a call stays in its slot.
- **Opening a Callee-Saved Register**: Using a callee-saved register for the first time costs a save and a restore, so the value that opens one needs a weighted reference count of at least 3 in a function without loops, and at least 1 in a function that has a loop.
- **Shrink-Wrapping**: The callee-saved registers a function uses are saved at the first block that dominates their uses, not in the prologue, so a path that does not use them (an early return, say) does not pay for the saves. `-no-shrink-wrap` (`DisableShrinkWrap`) saves them in the prologue.
- **Switch**: `-no-regalloc` (`DisableRegAlloc`) keeps every value in its slot on the virtual stack.

### Register-based calling convention
Passing function arguments through memory stack slots incurs memory writes in the caller and memory reads in the callee.
- **Mechanism**: The first six parameters of a function are passed in registers, by position: parameter *i* travels in the *i*-th of `%RCX, %RDX, %R8, %R9, %R10, %R11` if it is an integer or a reference, and in the *i*-th of `%XMM0`–`%XMM5` if it is a float or a vector. The seventh parameter and those after it are stored in the callee's frame. This holds for both static and indirect table calls.
- **arm64**: The same rule with `X0`–`X5` and `V0`–`V5`.

### Dead zero-initialization elimination
WebAssembly specifies that all locals must start initialized to zero.
- **Mechanism**: A local is zeroed only when some path reads it before writing it; [register_allocation.md](register_allocation.md#dead-zero-initialization-elimination) has the rules.
- **Result**: Memory zero-initialization stores (`movq [rsi + slot*16], 0`) are eliminated for every local written before it is read on all paths, including writes that follow a branch (about 3% smaller code on SQLite's speedtest1 than the earlier entry-block scan).

### Direct register-to-register loop comparisons
When loop induction variables are promoted to hardware registers, comparisons are lowered directly between registers (`cmpq %r15, %r12` / `cmpl %r15d, %r12d`), eliminating intermediate memory loads.

### Redundant 32-bit zero-extension elimination
In the x86-64 architecture, all 32-bit register writes (`movl`, `addl`, `subl`, `imull`, and 32-bit memory loads) automatically clear the upper 32 bits of the full 64-bit destination register.
- **Mechanism**: The compiler identifies operations where destination registers are already zero-extended by hardware semantics (e.g., 32-bit loads `movl (%rbx, %rax), %eax` and 32-bit arithmetic operations) and omits the zero-extension instruction (`mov r32d, r32d` or `movzx`).

### Host call marshaling

Source: [`internal/compiler/amd64/ops_call.go`](../internal/compiler/amd64/ops_call.go).
A call of a Go host function (the IR's `CallHost`) leaves compiled code for Go. Its arguments are written to consecutive 8-byte words just above the caller's frame, and `EnvHeader.HostArgsPtr` is set to point at them.
- **Arguments**: An argument held in a general-purpose register is stored to its word straight from that register, and a small constant is stored as an immediate. An argument in a float register, a large constant, or a value in a frame slot goes through `%RAX`.
- **Result**: The host's first result comes back in `%RAX`, a float as its bits. It is stored from there to the destination's register or slot (a float by way of `%XMM0`).

### Post-terminator dead code pruning

Source: [`internal/compiler/amd64/compile.go`](../internal/compiler/amd64/compile.go).
Instructions that follow an unconditional terminator (`ir.InstJump`, `ir.InstJumpTable`, `ir.InstUnreachable` or a return such as `ir.InstRet`) and come before the next branch target are dead code.
- **Mechanism**: `emitBody` emits no machine code for them.

### Other passes with a switch
- **RAX Forwarding** (`-no-peephole`, `DisablePeepholeForwarding`): the amd64 backend remembers which value the previous instruction left in `%RAX` and skips reloading it. amd64 only.
- **Identity Move Elimination** (`-no-identity-move`, `DisableIdentityMoveElim`): a move of a slot to itself emits nothing. amd64 only.
- **Direct Recursion Jumps** (`-no-direct-recursion`, `DisableDirectRecursionJumps`): a call of the function being compiled branches straight to its start instead of through a relocation. Both backends.
- **Guard Pages** (`-no-guard-pages`, `DisableGuardPages`): where guard pages are available, a memory access with a small static offset has no bounds check, and a call has no stack limit check. See [guard_pages.md](guard_pages.md). Both backends.
- **Preemption Polls** (`-no-preempt`, `DisablePreemption`): not an optimization. The switch leaves out the polls at loop headers and at the entries of functions that can recurse. See [runtime.md](runtime.md#preemption). Both backends.

---

## Turning passes off

Thirteen of the passes can be turned off one at a time, with a field of [`max.Config`](../config.go) or a command-line flag; [cli.md](cli.md#compiler-diagnostic-flags) has the table of both. The other passes described above have no switch and always run: copy elimination, condition and branch fusion, dead code pruning in the IR and in the backend, division by constants, the register calling convention, dead zero-initialization elimination, register comparisons, zero-extension elimination and host call marshaling.

```go
cfg := max.DefaultConfig()
cfg.DisableInlining = true
cfg.DisableSIBFusion = true

// Every switch at once:
baseline := max.NoOptConfig()
```

How the passes are tested, under every combination of switches that matters, and how their effect is measured is in [testing.md](testing.md).

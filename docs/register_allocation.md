# Register allocation

The register allocator ([`internal/compiler/regalloc`](../internal/compiler/regalloc)) packs the live ranges of a function's values into machine registers. It knows no instruction set: a backend describes its registers in a `regalloc.Target`, and both backends use the same allocator. The register names and instruction sequences below are amd64's (its target is in [`internal/compiler/amd64/target.go`](../internal/compiler/amd64/target.go)); [arm64 pools](#arm64-pools) lists the arm64 ones, and [arm64.md](arm64.md#registers) describes the arm64 registers.

---

## Overview

The allocator assigns machine registers to the virtual registers of an IR function. A value without a register lives in its slot on the virtual stack and is loaded and stored by every instruction that uses it; a value in a register is not.

```mermaid
flowchart TD
    IR["ir.Func (Virtual Registers r0, r1, ...)"] --> Live["Live Ranges with Holes from CFG Liveness
+ Loop Depth Weighting"]
    Live --> Pack["Pack hottest first: first register whose occupants'
ranges are disjoint from the value's ranges"]
    Pack --> Pools["Crossing a call: callee-saved %R12, %R13, %R15, %RBP first,
else caller-saved, saved and reloaded around each call, when the uses pay for it
Otherwise: %R8..%R11, then callee-saved
Floats: %XMM3..%XMM15, never across a call"]
    Pools --> Prologue["Prologue: save used callee-saved registers,
move parameters, zero only observable locals"]
    Pools --> CallSpill["Calls and exits: spill and reload exactly the
caller-saved values live across them"]
    Prologue --> Machine["Machine Code"]
    CallSpill --> Machine
```

### Invariants

1. **The Hardware Stack Is Not Used**:
   Compiled code never pushes or pops on the hardware stack pointer (`%RSP`). Callee-saved registers are saved in slots of the function's frame on the virtual stack, after the IR's slots (`[RSI + slot*16]`), and a value in a caller-saved register that is live across a call is saved in its own virtual stack slot.

2. **Two Integer Pools, Chosen per Value**:
   A value that is live across a call site tries the callee-saved registers first, where it survives the call with no memory traffic. A value that is not tries the caller-saved registers first, which cost nothing to use, and then the callee-saved ones. A function without call sites therefore uses a callee-saved register, and pays for its save and restore, only for values that do not fit in the caller-saved ones. The call sites are the calls (`InstCallStatic`, `InstCallIndirect`, `InstCallHost`) and the instructions that exit to Go (`InstMemoryGrow`, `InstMemoryInit`, `InstDataDrop`, `InstTableOp` on amd64; each target lists its own in `Target.IsCallSite`).

3. **Per-Pool Cost Model**:
   - **Caller-Saved Registers (`%R8..%R11`, `%XMM3..%XMM15`)**: no save or restore for a value that crosses no call; any value with a use is a candidate. An integer value that crosses calls may still take one when its loop-weighted uses outnumber the stores and reloads that keep it right across those calls ([below](#allocation-algorithm-and-split-pool-strategy)).
   - **Callee-Saved Registers (`%R12`, `%R13`, `%R15`, `%RBP`)**: the first value placed in one costs a save and a restore per call of the function, so opening an unused one takes 3 loop-weighted uses, or 1 in a function that has a loop. Once a register is open, any value may share it.

---

## Register pools

### The target description

A backend describes its registers to the allocator with these types ([`regalloc.go`](../internal/compiler/regalloc/regalloc.go)):

```go
// Target describes the registers of a backend to the allocator.
type Target struct {
	// IntPool lists the general-purpose registers values may be kept in, in the order
	// they are tried within the caller-saved ones and within the callee-saved ones.
	IntPool []PoolReg
	// FloatPool lists the float and vector registers values may be kept in, all
	// caller-saved, in the order they are tried.
	FloatPool []uint8
	// ParamRegs[v] and ParamFloatRegs[v] are the registers parameter v arrives in, for
	// the parameters passed in registers.
	ParamRegs, ParamFloatRegs []uint8
	// IsCallSite reports whether an instruction of the kind overwrites the caller-saved
	// registers, as a call does.
	IsCallSite func(ir.InstKind) bool
}

// PoolReg is a general-purpose register of a Target's pool.
type PoolReg struct {
	Reg         uint8
	CallerSaved bool
}
```

`regalloc.Analyze(fn, fused, fl, target)` returns the assignment:

```go
// Allocation is the register assignment of one function.
type Allocation struct {
	Class              [NumClasses]ClassAlloc // per class (IntClass, FloatClass): the webs given a register
	HasCalls           bool                   // the function has a call site
	NumCalleeSavedUsed int
	CalleeSavedUsed    [MaxCalleeSaved]uint8

	// Pos is the position being emitted, which Phys, GetPhys and GetFloatPhys answer for.
	Pos int

	// EntryLive holds the registers live into the function entry.
	EntryLive ir.RegSet

	// Spills are the moves that keep the values in caller-saved registers right across
	// the calls they cross, in position order.
	Spills []SpillOp
}
```

`MaxCalleeSaved` is 12. A backend asks `Allocation.Phys(class, arg)` where a value is while it emits each instruction.

### amd64 pools

The amd64 backend's pools:

```
+-----------------------------------------------------------------------------------------------+
| Pool                       | Physical Registers          | Invariants & Usage Scope           |
+----------------------------+-----------------------------+------------------------------------+
| Callee-Saved Integer Pool  | %R12, %R13, %R15, %RBP      | Preserved across function calls;   |
|                            |                             | the first home for integer values  |
|                            |                             | live across a call.                |
+----------------------------+-----------------------------+------------------------------------+
| Caller-Saved Integer Pool  | %R8, %R9, %R10, %R11        | Values not live across a call, or  |
|                            |                             | saved and reloaded around it when  |
|                            |                             | their uses outweigh the saves.     |
+----------------------------+-----------------------------+------------------------------------+
| Caller-Saved Float/SIMD    | %XMM3 through %XMM15        | 13 SIMD registers for single (f32),|
| Pool                       |                             | double (f64), and v128 vectors.    |
+----------------------------+-----------------------------+------------------------------------+
```

### Reserved and special-purpose hardware registers
- **`%RDI`**: Bound to `*vm.Env` (execution environment base pointer).
- **`%RSI`**: Bound to `*vm.Slot` (virtual stack frame pointer `regVSP`).
- **`%RBX`**: Bound to `env.memBase` (raw linear memory pointer).
- **`%RAX`**: Primary arithmetic scratch and scalar integer return register. **`%RCX`** and **`%RDX`** are scratch as well.
- **`%RCX`, `%RDX`, `%R8`–`%R11`**: Parameter passing registers in the [Register Calling Convention](runtime.md#boundary-conventions).
- **`%XMM0`–`%XMM2`**: Reserved for float return values, vector scratch, and float parameters 0..2.
- **`%XMM0`–`%XMM5`**: Parameter passing registers for floats and 128-bit SIMD vectors.
- **`%RBP`**: Go's frame pointer, allocated as a callee-saved register: the prologue saves it when used, and the exit trampolines keep compiled code's value in the header (`SavedRBP`) and their own frames keep Go's. **`%R14`**, Go's goroutine register (`g`), is never written: the preemption polls read the goroutine's stack guard through it (see [runtime.md](runtime.md#preemption)). X15, Go's zero register, is in the float pool; Go re-establishes it when the ABI0 trampolines return, as its signal handlers do.

### arm64 pools

The arm64 target ([`internal/compiler/arm64/backend.go`](../internal/compiler/arm64/backend.go)) gives the same allocator larger pools:

| Pool | Registers |
| :--- | :--- |
| Caller-saved integer | `X1`–`X7`, `X10`–`X14` (12) |
| Callee-saved integer | `X22`–`X25` (4) |
| Caller-saved float and vector | `V1`–`V7`, `V19`–`V31` (20) |

The first six parameters arrive in `X0`–`X5` and `V0`–`V5`. [arm64.md](arm64.md#registers) lists the reserved and scratch registers.

---

## Allocation algorithm and split-pool strategy

### Live ranges with holes and loop weighting
Every virtual register gets a list of disjoint ranges of *positions* where its value is still needed, built from the shared CFG liveness ([`internal/ir/cfg.go`](../internal/ir/cfg.go), [`internal/ir/liveness.go`](../internal/ir/liveness.go)) by `buildWebs`:
- **Positions**: instruction $i$ reads its operands at $2i$ and writes its result at $2i+1$. A read keeps its value through $2i+1$, so a result never shares a register with an operand of the same instruction (emitters may write the result first); a result nobody reads still occupies $2i+1$.
- **Holes**: a register reused for unrelated values (irgen numbers temporaries by operand-stack depth, and slot compression merges more) is dead between one value's last read and the next value's definition. The ranges leave those holes free for other values, which a single interval per register could not.
- **CFG-exact**: values carried around a loop back-edge (jump tables included), parameters, and locals whose implicit zero can be observed are live wherever the liveness says, with no special cases. A [fused pair](optimizations.md#pair-fusion) is emitted as one instruction, so the first instruction's operands are read at the second one too, and the value passed between them has no range.
- **Loop Nesting Weights**: backward branches define loop ranges; an instruction inside `d` loops weighs `10^min(d,4)` when counting a register's uses. The depth comes from a running sum over loop boundaries, in linear time.

`TestRegAllocAgreesWithLiveness` ([`regalloc_check_test.go`](../internal/compiler/amd64/regalloc_check_test.go)) checks the result against an independent liveness walk over the whole test corpus: no two values sharing a register are ever live at once, no write clobbers a live or same-instruction value, every value live into the entry is zeroed, and the spill schedule of the caller-saved values live across calls, run over every reachable block, never reads a clobbered register or a stale slot and never lets a value leave a block without its register (`checkSpills`).

### Webs and packing
irgen reuses a virtual register for unrelated values, so `buildWebs` also splits each register's ranges into **webs**: the separate values it carries, i.e. its ranges joined across the control-flow edges where it is live (a union-find over range ids). A web keeps one physical register over all of its ranges, so no moves are needed on control-flow edges, but the webs of one virtual register are allocated independently. Lookups therefore depend on the position being emitted (`regalloc.Allocation.Pos`), with an O(1) table for registers whose webs all share one physical register.

Placement takes two passes, each choosing the first register of the pool that the candidate may use and whose occupied positions (a bitset per register) are disjoint from its ranges:
1. **Whole registers**, hottest (total loop-weighted use count) first: all webs of a virtual register together, since they never overlap. This keeps, for example, an operand-stack temporary used in every opcode handler of an interpreter loop in one register.
2. **Single webs** of the registers that did not fit, hottest first.
- **Crossing a call**: a web live both before and after a call (its ranges cover $2c$ and $2c+2$) that the call does not define prefers the callee-saved registers `%R12`, `%R13`, `%R15`, `%RBP`. When none fits, it takes a caller-saved one if its loop-weighted uses outnumber the moves that keep it right across the calls (`spillPlanner`, [`spill.go`](../internal/compiler/regalloc/spill.go)): its slot is its home and the register a copy, lost at each call it crosses and reloaded right after it (a lazy reload just before the next read exposes the load's latency and measured slower). The slot is kept current the cheaper of two ways for the value: **write-through**, a store after each definition (an interpreter's state pointers are written rarely), or **store-at-call**, a store before the first call crossed after a definition or after entering a block (an induction variable is written often). The allocator schedules the moves by position (`regalloc.Allocation.Spills`) and the backend emits them between the instructions (`emitSpills`), so the call-free paths through an interpreter's handlers run from registers. A float value live across a call gets no register and stays in its slot: every float register of a target is caller-saved, and the spill schedule covers integer registers only.
- **Integer order**: `%R8..%R11` (caller-saved, free to use), then `%R12`, `%R13`, `%R15`, `%RBP`. Opening an unused callee-saved register costs a save and restore, so it takes `minThreshold` uses (3 in straight-line code, 1 in a function with loops); once open it is free for any value.
- **Parameter hints**: promoted parameters that arrive in a pool register (`%R8..%R11`, `%XMM3..%XMM5`) are moved into it by exchanging two caller-saved registers throughout, which saves the prologue copy.

### Floating-point and SIMD vector allocation
- **Dedicated Vector Pool**: Up to 13 SIMD registers (`%XMM3` through `%XMM15`) hold single-precision (`f32`), double-precision (`f64`), and 128-bit vector (`v128`) values; `%XMM0..%XMM2` are scratch.
- **Classes from irgen**: irgen records each register's class (`ir.Func.RegClass`); the backend's use-site guess remains only for hand-built IR.

---

## Prologue and epilogue integration

### Dead zero-initialization elimination
WebAssembly requires all local variables to be initialized to zero upon function entry. Naive compilers emit memory stores for every local slot.
- **Only observable zeros**: a local is zeroed exactly when CFG liveness says it is live into the entry block, i.e. some path reads it before writing it. Locals written on every path before their first read are never zeroed, even when that write comes after a branch.
- **Register Promoted**: A local promoted to a register whose zero can be observed is zeroed in the register (`xorq reg, reg` or `xorps reg, reg`), not in its slot.
- **Eliminated Stores**: For every other local, memory zeroing stores are omitted; a zeroed integer slot takes one 8-byte store (its upper half is never read), a vector or unclassified one a 16-byte store from a zeroed `%XMM15`.
- **Inlined callees**: a callee local whose zero can be observed gets an explicit zeroing move at each inline site, since the caller's prologue runs only once.

### Parameter ingestion
Incoming parameters arrive in `%RCX, %RDX, %R8..%R11` (and `%XMM0..%XMM5`) and must reach their promoted registers without one move destroying another's source (e.g. parameter 1 in `%RDX` moving to `%R8` while parameter 2 still sits in `%R8`).
- **Unpromoted parameters** in registers are stored to their frame slots `[rsi + v*16]`.
- **Promoted parameters** are moved with a parallel-move resolver (`regalloc.ResolveMoves`, called from the backend's `placeParams`): a move is emitted once no pending move still reads its destination. A cycle of integer moves is broken through `%RAX`, which is free at entry and is not a parameter register. A cycle of float moves is broken through the parameter's slot, because every scratch XMM register (`%XMM0`–`%XMM2`) carries a parameter. Parameters beyond the sixth are loaded from their frame slots last.

### Callee-saved saves and shrink-wrapping
The callee-saved registers a function uses (`Allocation.CalleeSavedUsed`) are saved in the frame's save area and reloaded in the epilogue. `regalloc.PlanShrinkWrap` ([`shrinkwrap.go`](../internal/compiler/regalloc/shrinkwrap.go)) moves the saves out of the prologue to the start of the nearest common dominator of the blocks that use those registers, when that block is not the entry, is not in a cycle and dominates every return it reaches. A return that block does not reach, such as a guard clause's, then runs neither saves nor restores. See [compiler.md](compiler.md#epilogue-unification).

---

## Call-site spilling and liveness refinement

### Call-site spilling and reloading
A call (`ir.InstCallStatic`, `ir.InstCallIndirect`, `ir.InstCallHost`) overwrites the caller-saved registers. What happens to a value at a call depends on where the allocator put it:
- **Callee-saved registers** (`%R12`, `%R13`, `%R15`, `%RBP`) are not stored or reloaded at call sites. The callee saves the ones it uses.
- **Caller-saved registers holding a value live across the call**: the allocator gave the value the register because its uses outnumber these moves, and scheduled them in `Allocation.Spills`. The value is stored to its slot `[RSI + vreg*16]` either after each definition (write-through) or before the first call it crosses after a definition or a block entry (store-at-call), and it is reloaded right after every call it crosses. The backend emits the moves with `emitSpills`.
- **Call arguments**: the call's register arguments held in caller-saved registers are also stored to their slots before the call (`spillCallerSavedRegs`), because argument loading and the stack-growth resume path read them from there.
- **Values not live after the call** need nothing. The call's result (`dst`) is written from `%RAX` or `%XMM0`.

### Exits to the Go runtime
Stack growth, host calls and memory helpers leave JIT code and resume it later. Go and the resume trampoline may clobber every caller-saved register in between, so these exits are treated as call sites: live caller-saved values are spilled before and reloaded after. Register arguments that were already in place when a stack-growth exit happens are reloaded by the exit's resume stub. `Config.DebugPoisonClobbers` (or `MAX_DEBUG_POISON_CLOBBERS=1`) overwrites the clobberable registers at every return and resume, so a value wrongly kept across one fails deterministically.

### Unreachable code
Unreachable instructions are removed by irgen's `compactCode` before allocation, and the backend emits nothing after an unconditional terminator until the next jump target, so dead code holds no registers.

# The intermediate representation

The intermediate representation (IR) is what Max translates WebAssembly bytecode into before generating machine code. [`internal/irgen`](../internal/irgen) produces it and both backends, amd64 and arm64, consume it ([compiler.md](compiler.md)).

---

## Design: linear three-address code

Max translates stack-based WebAssembly bytecode into a **Linear 3-Address Code (3AC)** representation ([`package ir`](../internal/ir)).

```mermaid
flowchart LR
    Bytecode["Wasm Stack Bytecode\n(0-Address Machine)"] -->|internal/irgen| IR["Linear 3-Address IR\n(Virtual Registers)"]
    IR -->|internal/compiler/amd64| AMD64["x86-64 Machine Code"]
    IR -->|internal/compiler/arm64| ARM64["AArch64 Machine Code"]
```

### Three-address format

In 3-Address Code, instructions specify an explicit destination operand and up to two source operands:

`Dst = Op Arg0 Arg1`

For example, when lifting the WebAssembly sequence `local.get $a`, `local.get $b`, `i64.add`:

```text
r2 = I64Add r0 r1
```

The operation names three explicit operands: destination register `r2`, and sources `r0` and `r1`.

### Linear contiguous representation

Many optimizing compilers represent intermediate code as a graph of basic blocks with pointer edges. In Max, "linear" means that a function is one flat slice of instructions ([`internal/ir/module.go`](../internal/ir/module.go)):

```go
// Func represents an IR function.
type Func struct {
	Code      []Inst
	NumLocals int

	// RegClass[v] is the register class of every value virtual register v ever holds,
	// recorded by irgen (nil or RegUnknown where it is not known, e.g. hand-built IR).
	RegClass []RegClass

	Out *CompiledFunc
}
```

- Instructions run in slice order unless one branches.
- A branch names its target by its index in `Code` (an `ArgBranch`, printed as `Jump .L14`).
- There are no block objects in the IR. The passes that need control flow (liveness, register allocation, shrink-wrapping) build a CFG over the slice when they run ([`cfg.go`](../internal/ir/cfg.go), [`liveness.go`](../internal/ir/liveness.go)).

`Out` points to the function's `ir.CompiledFunc`: its name, signature, frame size in slots (`FrameSlots`) and, once compiled, its code. An `ir.Module` holds the functions (`Funcs`), the pool of 128-bit constants (`VectorConstants`) and its `ir.CompiledModule` (`Out`). A function is identified across modules by an `ir.SymbolID`: the module's index in the high 32 bits and the function's index in the low 32.

---

## Core data structures

### The instruction struct

Source: [`internal/ir/inst.go`](../internal/ir/inst.go).

```go
type Inst struct {
    Kind  InstKind  // Canonical instruction opcode
    Dst   Arg       // Explicit destination operand (typically ArgReg)
    Args  []Arg     // Variable input operands
    Flags InstFlags // Bit flags: block leader, jump target, tail call
}
```

The flags ([`inst_flags.go`](../internal/ir/inst_flags.go)) are read with `IsBlockLead`, `IsJumpTarget` and `IsTailCall`. The tail call flag marks a call that is a `return_call` or `return_call_indirect` in the source.

### Operand types

Source: [`internal/ir/arg.go`](../internal/ir/arg.go).

An `ir.Arg` represents a value referenced by an instruction:

```go
type Arg struct {
    Kind  ArgKind
    Value int64
}
```

The `ir.ArgKind` enum defines how `Value` is interpreted:

| Operand Kind | Description | Printed as |
| :--- | :--- | :--- |
| **`ArgInvalid`** | The zero value: no operand (an instruction without a result has this `Dst`) | never printed |
| **`ArgEnv`** | Execution environment context pointer | `env` |
| **`ArgBranch`** | Branch target: an index into `Code` | `.L2`, `.L7` |
| **`ArgReg`** | Virtual register, which names a virtual stack slot | `r0`, `r1`, `r14` |
| **`ArgIntConst`** | 64-bit integer immediate, printed in decimal | `42`, `-1` |
| **`ArgFloatConst`** | 32-bit IEEE 754 immediate (its bits are in `Value`) | `1.5`, `0.0` |
| **`ArgDoubleConst`** | 64-bit IEEE 754 immediate (its bits are in `Value`) | `2.718281828459` |
| **`ArgSymbolID`** | An `ir.SymbolID`: the function a call names | the function's name, or `sym{0,2}` when it is not known |
| **`ArgV128Const`** | Index into the module's `VectorConstants` | `v128#3` |

---

## Instruction kinds

The kinds are declared in [`internal/ir/inst.go`](../internal/ir/inst.go), which is the list to read. Most are named after the WebAssembly instruction they implement (`InstI32Add` for `i32.add`, `InstF64Sqrt` for `f64.sqrt`, `InstI8x16Add` for `i8x16.add`), so only the IR's own need introducing:

| Family | Kinds | Notes |
| :--- | :--- | :--- |
| Moves | `InstI32Mov`, `InstI64Mov`, `InstV128Mov` | Copy a register or load a constant operand |
| Jumps | `InstJump`, `InstJumpTable` | |
| Conditional jumps | `InstJumpEqual`, `InstJumpNotEqual`, `InstJumpLt`, `InstJumpLtEq`, `InstJumpGt`, `InstJumpGtEq` (signed), `InstJumpBelow`, `InstJumpBelowEq`, `InstJumpAbove`, `InstJumpAboveEq` (unsigned) | A comparison and the branch on it, fused |
| Integer comparisons | `InstSetEq`, `InstSetNe`, `InstSetLtS` ... `InstSetGeU` | Produce 0 or 1 from `Args = [a, b, width]` |
| Selects | `InstI32Select`, `InstI64Select` | One of two integers, by a comparison of two others |
| Calls | `InstCallStatic`, `InstCallIndirect`, `InstCallHost` | |
| Results after the first | `InstCallResult`, `InstResultStore` | A function's second and later results travel in frame slots |
| Globals | `InstGlobalGet32`, `InstGlobalGet64`, `InstGlobalGet128` and the `Set` forms | By width, not by type |
| Tables and references | `InstTableOp` | A table instruction or `ref.func`; Go does the work |
| Traps | `InstUnreachable` | Other traps are part of the instruction that can raise them |

Operand layouts that are not `Dst = Op Arg0 Arg1`:

- Loads: `Dst`, `Args = [address, static offset]`. Stores: `Args = [address, static offset, value]`.
- `InstI32Select`, `InstI64Select`: `Args = [a, b, width, value if true, value if false, condition]`, where the condition is the kind of an integer comparison and `width` that of `a` and `b`. Printed as `r3 = I32Select r1 r2 SetLtS.i32 r4 r5`. A `select` of floats or vectors is a branch over a move.
- `InstJumpTable`: `Args = [index, default target, case targets...]`.
- `InstCallStatic`: `Args = [function (ArgSymbolID), arguments...]`.
- `InstCallResult`: `Dst` = the value of type `Args[1]` in slot `Args[0]` of the frame of the call just before it. `InstResultStore`: slot `Args[0]` of the frame = `Args[1]`, of type `Args[2]`.
- `InstTableOp`: `Args[0]` is the operation (`vm.TableOpGet` and the others), followed by its arguments.

---

## Inspecting the IR

`max ir` prints the IR of a module. Flags go before or after the file.

```bash
# Dump formatted IR for all functions in a module
max ir ./module.wasm

# Dump IR for one function, by name or index
max ir ./module.wasm add

# IR without irgen's optimizations (inlining, recursive unrolling, byte loops, slot compression)
max ir -no-opt ./module.wasm fib

# One numbered line per instruction, without labels
max ir -raw ./module.wasm add
```

`-no-inline`, `-no-recursive-inline`, `-no-bulk-loops`, `-no-slot-reuse` and `-no-trap-sinking` turn off one optimization each.

Output of `max ir ./examples/math.wasm add`, run from the repository root:

```text
Module: ./examples/math.wasm (IR representation)
--------------------------------------------------------------------------------
func $add(r0: i64, r1: i64) -> (i64)  [slots: 3, instructions: 2]
    r2 = I64Add r0 r1
    I64Ret r2
```

Output of `max ir -no-opt ./examples/math.wasm fib`:

```text
Module: ./examples/math.wasm (IR representation)
--------------------------------------------------------------------------------
func $fib(r0: i64) -> (i64)  [slots: 4, instructions: 8]
    JumpGtEq.i64 .L2 r0 2
    I64Ret r0
  .L2:
    r1 = I64Sub r0 1
    r1 = CallStatic fib r1
    r3 = I64Sub r0 2
    r3 = CallStatic fib r3
    r1 = I64Add r1 r3
    I64Ret r1
```

The parameters are the first registers (`r0: i64`), `slots` is the frame size irgen assigned, and a label `.L2` marks instruction 2 as a branch target.

---

## Passes over the IR

`irgen.GenerateModule` builds the IR in this order:

1. Validate the module and generate each function's IR from its bytecode.
2. Inline small leaf functions and unroll small self-recursive functions up to three levels (`inlineSmallFunctions`; `irgen.Options.DisableInlining`, `DisableRecursiveInlining`).
3. Per function: replace jumps to a return with the return (`optimizeJumpToReturn`), remove unreachable instructions and self-moves (`compactCode`), put a guard before each loop that fills or copies bytes (`rewriteBulkLoops`; `DisableBulkLoops`), compress the frame's slots (`compressFuncSlots`; `DisableSlotReuse`) and let the checks that fail into an `unreachable` share one at the end (`shareTraps`; `DisableColdTrapSinking`).

Steps 1 and 3 run on several goroutines for large modules (see [compiler.md](compiler.md#parallel-compilation)).

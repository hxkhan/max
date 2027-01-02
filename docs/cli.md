# The max command

[`cmd/max`](../cmd/max) runs WebAssembly modules and WASI programs, compiles modules ahead of time, and shows what the compiler makes of a module: its structure, its intermediate representation (IR) and its machine code.

```bash
go install github.com/hxkhan/max/cmd/max@latest
```

`run`, `bench` and `compile` work for the architecture `max` itself runs on, amd64 or arm64. `asm` disassembles amd64 code only, and the registers and instructions in its sample below are amd64's; [arm64.md](arm64.md) describes the arm64 backend.

The examples on this page use files in the repository and work as written from its root, with `max` installed or with `go run ./cmd/max` in its place.

---

## Commands

`max help` prints:

```text
Usage:
  max <command> [arguments] [flags]

Core Commands:
  run    <file.wasm> <func> [args...] [flags]  Execute an exported function with JIT compilation
  bench  <file.wasm> <func> [args...] [flags]  Micro-benchmark execution speed, ops/sec, and memory allocations
  asm    <file.wasm> [func] [flags]            Disassemble compiled x86-64 machine code with interleaved IR
  ir     <file.wasm> [func] [flags]            Inspect linear 3-address intermediate representation (IR)
  info   <file.wasm>                           Inspect binary structure, types, imports, and exports
  stats  <file.wasm> [flags]                   Display compilation metrics and opcode distribution
  compile <file.wasm> [-o file] [flags]        Compile ahead of time to a module image for rt.Runtime.Load
  version                                      Display the version and the platform max runs on
  help   [command]                             Show general help or detailed help for a command
```

followed by the [compiler flags](#compiler-diagnostic-flags) and some examples. `max help <command>` and `max <command> -h` print the help of one command.

Rules that hold for every command:

- A flag is written with one dash or two (`-dir`, `--dir`), and its value follows after a space or an `=`.
- Flags go before, between or after the other arguments, in every command. A flag that takes a value takes the next argument.
- Every command that reads a module also takes it as `-file <file.wasm>`, and `run`, `bench`, `asm` and `ir` take the function as `-func <name>`, in place of the positional arguments.
- A command that fails prints `error: ...` to standard error and exits with status 1. `run` exits with the status of the program it ran.

---

## Command reference

### `max run`

Compiles a module and runs a WASI program or calls one exported function.

```bash
# Call an exported function; the results are printed one per line
max run examples/math.wasm add 40 2

# Also print how long the call took
max run examples/math.wasm fib 20 -time

# Run a WASI program; flags for the program go after --
max run examples/qjs.wasm -- -e "console.log(1 + 1)"

# Mount ./docs as the guest's /docs and set an environment variable
max run --dir /docs:docs --env LOG_LEVEL=debug examples/qjs.wasm -- -e "console.log(1)"

# Keep the compiled module, and load it instead of compiling on later runs
max run -cache ~/.cache/max examples/qjs.wasm -- -e "console.log(1)"
```

| Flag | Purpose |
| :--- | :--- |
| `-dir <host>` or `-dir <guest>:<host>` | Give the guest a host directory, read and write. May be repeated |
| `-env <KEY=VALUE>` | Set an environment variable of the guest. May be repeated |
| `-cache <dir>` | Keep compiled modules in `<dir>` and load them from there on later runs (see [cache.md](cache.md)) |
| `-time` | Print the time the call took, after the results. Compilation is not included |
| `-file`, `-func` | The module and the function, in place of the positional arguments |

and the [compiler flags](#compiler-diagnostic-flags).

**What runs.** WASI preview 1 is registered for every module, with the standard input, output and error of `max` itself, whether or not the module imports it. The function to call is chosen in this order:

1. the function named by `-func`;
2. `_start`, if the module exports it: the module then runs as a WASI program, and every argument after the file is one of its arguments;
3. otherwise the function the first argument after the file names.

To call another export of a module that has `_start`, name it with `-func`.

**Arguments.** `max` parses every argument that starts with a dash as one of its own flags, except negative numbers. To pass such an argument to the program, put `--` before it: everything after `--` goes to the program untouched. Without it, `max run examples/qjs.wasm -e "..."` fails with `flag provided but not defined: -e`. A WASI program sees the module's path as its `argv[0]`.

The arguments of an exported function are parsed by its parameter types: decimal integers for `i32` and `i64`, floating-point numbers for `f32` and `f64`.

**Directories.** `-dir <guest>:<host>` makes the host directory `<host>` visible to the guest as `<guest>`; the guest path comes first. `-dir <host>` alone makes it the guest's current directory, `.`. On Windows a drive letter and its colon belong to the path: `-dir C:\data` is a host directory, and `-dir /data:C:\data` mounts it as `/data`.

**Exit status.** `max run` exits with the status the WASI program exits with. A trap, or any other failure, prints `error: ...` and exits with status 1.

### `max bench`

Calls an exported function in a loop and reports the time per call, the calls per second, the Go heap allocations per call and the time the module took to compile.

```bash
# Run for about one second
max bench benchmark/benchmark.wasm mem_sum 0 1000

# Run a fixed number of calls
max bench benchmark/benchmark.wasm mem_sum 0 1000 -n 500000

# Run for about half a second
max bench examples/math.wasm fib 20 -duration 500ms

# Report the speed in nanoseconds whatever its size
max bench examples/math.wasm fib 35 -raw
```

Output of the second command:

```text
Benchmark: mem_sum(0, 1000)
  Iterations:   500,000
  Speed:        397.7 ns/op  (~2,510,000 ops/sec)
  Memory:       0 B/op (0 allocs/op)
  Compile Time: 235 µs
```

| Flag | Purpose |
| :--- | :--- |
| `-n <calls>` | The number of calls to time. Without it the number is chosen to fill the duration |
| `-duration <d>`, `-d <d>` | How long to run for, as in `500ms` or `2s`. The default is `1s` |
| `-warmup <calls>` | Calls made before the timed ones. The default is 5000, cut short after 100 ms; 0 for none |
| `-raw` | Report the speed in ns/op, without scaling to µs, ms or s |
| `-file`, `-func` | The module and the function, in place of the positional arguments |

and the [compiler flags](#compiler-diagnostic-flags).

The arguments are integers only (decimal, or hexadecimal with `0x`); `bench` does not parse floating-point arguments. Every function the module imports is replaced by a stub that returns the sum of its arguments, so that any module can be instantiated; WASI is not registered, and a function that depends on what its imports do is not measured meaningfully. The compile time is the mean of 20 compilations of the module.

### `max asm`

Compiles a module with the amd64 backend and disassembles the result, with the register each value was given and the IR instruction each group of machine instructions came from.

```bash
# Disassemble every function of a module
max asm benchmark/benchmark.wasm

# Disassemble one function, by name or by index
max asm benchmark/benchmark.wasm mem_sum

# GNU (AT&T) syntax, without the column of instruction bytes
max asm benchmark/benchmark.wasm mem_sum -syntax=gnu -no-bytes
```

Output of the second command, on Windows with guard pages:

```text
Module: benchmark/benchmark.wasm (x86-64 Machine Code Disassembly)
--------------------------------------------------------------------------------
func $mem_sum(i32, i32) -> (i64)  [frame slots: 7, code size: 93 bytes]
  Register Allocation & Frame:
    vreg r5  -> R8    (caller-saved int, live: 4..7)
    vreg r2  -> R9    (caller-saved int, live: 0..9)
    vreg r3  -> R10   (caller-saved int, live: 1..10)
    vreg r0  -> R11   (caller-saved int, live: 0..9)
    vreg r1  -> R12   (callee-saved int, live: 0..9)
    Virtual Stack Frame: 112 bytes (7 slots at [%RSI])
    0x0000:  4c 89 66 60           mov qword ptr [rsi+0x60], r12
    0x0004:  41 89 cb              mov r11d, ecx
    0x0007:  41 89 d4              mov r12d, edx
  ; [prologue end / function body]
  ; [ 0] r2 = I32Mov 0
    0x000a:  45 31 c9              xor r9d, r9d
  ; [ 1] r3 = I64Mov 0
    0x000d:  45 31 d2              xor r10d, r10d
    0x0010:  49 81 7e 10 de fa ff ff  cmp qword ptr [r14+0x10], -0x522
    0x0018:  74 20                 jz 0x3a
  .L2:
  ; [ 2] JumpAboveEq.i32 .L10 r2 r1
    0x001a:  45 3b cc              cmp r9d, r12d
    0x001d:  73 11                 jnb 0x30
  ; [ 3] r4 = I32Shl r2 2
    0x001f:  47 8d 04 8b           lea r8d, ptr [r11+4*r9]
  ; [ 5] r5 = I32Load r5 0
    0x0023:  46 8b 04 03           mov r8d, dword ptr [rbx+r8]
  ; [ 6] r5 = I64ExtendI32U r5
  ; [ 7] r3 = I64Add r3 r5
    0x0027:  4d 01 c2              add r10, r8
  ; [ 8] r2 = I32Add r2 1
    0x002a:  41 83 c1 01           add r9d, 0x1
  ; [ 9] Jump .L2
    0x002e:  eb e0                 jmp 0x10
  .L10:
  ; [10] I64Ret r3
    0x0030:  4c 89 d0              mov rax, r10
  ; [epilogue]
    0x0033:  4c 8b 66 60           mov r12, qword ptr [rsi+0x60]
    0x0037:  ff 66 f0              jmp qword ptr [rsi-0x10]
    0x003a:  48 89 87 d0 00 00 00  mov qword ptr [rdi+0xd0], rax
    0x0041:  48 c7 47 38 0b 00 00 00  mov qword ptr [rdi+0x38], 0xb
    0x0049:  48 8d 05 ca ff ff ff  lea rax, ptr [rip+0xffffffca]
    0x0050:  48 89 87 c8 00 00 00  mov qword ptr [rdi+0xc8], rax
    0x0057:  ff a7 c0 00 00 00     jmp qword ptr [rdi+0xc0]
```

The load at `0x0023` has no bounds check, because guard pages are in use (see [guard_pages.md](guard_pages.md)); with `-no-guard-pages` a comparison with the memory's size precedes it. The comparison at `0x0010`, at the head of the loop, is the preemption poll (see [runtime.md](runtime.md#preemption)), and `-no-preempt` leaves it out.

| Flag | Purpose |
| :--- | :--- |
| `-syntax <intel\|gnu>` | The assembler syntax. The default is `intel`; `gnu` is AT&T syntax |
| `-no-bytes` | Leave out the column of instruction bytes |
| `-no-ir` | Leave out the IR comments and labels |
| `-no-legend` | Leave out the register allocation summary before each function |
| `-arch <arch>` | The target. Only `amd64`, the default, is accepted |
| `-file`, `-func` | The module and the function, in place of the positional arguments |

and the [compiler flags](#compiler-diagnostic-flags).

Limits:

- `asm` has no arm64 disassembler. `-arch arm64` is refused, and on an arm64 machine `asm` shows the amd64 code for the module, not the code that `run` executes there.
- `asm` compiles for guard pages when `run` on the same machine would, and honours `MAX_GUARD_PAGES=0`.
- Otherwise `asm` compiles as an engine in the same environment would: with the switches its flags and `MAX_DISABLE` name.

### `max ir`

Prints the IR generated from a module's functions, before any machine code: linear three-address code over virtual registers. It is the same for both architectures.

```bash
# Every function
max ir benchmark/benchmark.wasm

# One function, by name or by index
max ir benchmark/benchmark.wasm mem_sum

# As a numbered list of instructions, without labels
max ir -raw benchmark/benchmark.wasm mem_sum
```

Output of the second command:

```text
Module: benchmark/benchmark.wasm (IR representation)
--------------------------------------------------------------------------------
func $mem_sum(r0: i32, r1: i32) -> (i64)  [slots: 6, instructions: 11]
    r2 = I32Mov 0
    r3 = I64Mov 0
  .L2:
    JumpAboveEq.i32 .L10 r2 r1
    r4 = I32Shl r2 2
    r5 = I32Add r0 r4
    r5 = I32Load r5 0
    r5 = I64ExtendI32U r5
    r3 = I64Add r3 r5
    r2 = I32Add r2 1
    Jump .L2
  .L10:
    I64Ret r3
```

| Flag | Purpose |
| :--- | :--- |
| `-raw` | Print each function as a numbered list of instructions, without labels |
| `-no-opt` | Turn off the five IR-level optimizations below |
| `-no-inline`, `-no-recursive-inline`, `-no-bulk-loops`, `-no-slot-reuse`, `-no-trap-sinking` | As under [compiler flags](#compiler-diagnostic-flags) |
| `-file`, `-func` | The module and the function, in place of the positional arguments |

These are all the flags `ir` has: the other compiler flags act on machine code and are refused.

### `max info`

Prints a module's types, functions, exports, imports, memories, tables and globals. It decodes the module and compiles nothing.

```bash
max info examples/math.wasm
```

### `max stats`

Compiles a module and prints the size of its WebAssembly code, the number of IR instructions and the size of the machine code, in total and per function, with the share of each category of IR instruction and the compilation time (the mean of 50 compilations).

```bash
max stats examples/math.wasm

# The same for the arm64 backend
max stats -arch arm64 examples/math.wasm
```

| Flag | Purpose |
| :--- | :--- |
| `-arch <arch>` | The backend to compile with, `amd64` or `arm64`. The default is the architecture `max` runs on |
| `-file` | The module, in place of the positional argument |

and the [compiler flags](#compiler-diagnostic-flags). `stats` compiles as an engine in the same environment would, so its sizes are those of the code `run` executes: for guard pages where the machine has them, and with the switches `MAX_DISABLE` names. For the other architecture it compiles with explicit bounds checks, as an image for it would be.

### `max compile`

Compiles a module to a module image, which `rt.Runtime.Load` runs in a program without the compiler (see [aot.md](aot.md)).

```bash
max compile examples/qjs.wasm                                 # writes examples/qjs.maximg
max compile examples/qjs.wasm -o qjs.maximg -no-guard-pages   # the directory of -o must exist
```

| Flag | Purpose |
| :--- | :--- |
| `-o <file>` | The image to write. The default is the input with the extension `.maximg` |
| `-name <name>` | The module's name in the image. The default is the input's base name without its extension |

and the [compiler flags](#compiler-diagnostic-flags).

The image is compiled for the architecture `max` runs on. It runs only with the build of Max that compiled it, and only on CPUs with the instruction set extensions its code uses. Unless compiled with `-no-guard-pages`, it needs guard pages, which Max supports on Linux, macOS and Windows.

---

## Compiler diagnostic flags

`run`, `bench`, `asm` and `compile` take a flag for each of the compiler's switches, to turn one optimization or mechanism off. `ir` takes the five that act on the IR, and `stats` takes none. The amd64 backend implements every switch; the arm64 backend does not have the optimizations that three of them turn off, and those flags change nothing there.

| Flag | `Config` field | Purpose | arm64 |
| :--- | :--- | :--- | :---: |
| **`-no-opt`** | `NoOptConfig()` | Turn on every switch below | |
| **`-no-regalloc`** | `DisableRegAlloc` | Disable register allocation (keep every value in its slot on the virtual stack) | yes |
| **`-no-sib`** | `DisableSIBFusion` | Emit each instruction of a pair on its own, such as a shift and the add that reads it (see [Pair fusion](optimizations.md#pair-fusion)) | yes |
| **`-no-cond-move`** | `DisableCondMoves` | Compile `select` to a branch instead of a conditional move (see [Conditional moves](optimizations.md#conditional-moves)) | yes |
| **`-no-inline`** | `DisableInlining` | Disable leaf function inlining | yes |
| **`-no-recursive-inline`** | `DisableRecursiveInlining` | Disable recursive unrolling | yes |
| **`-no-bulk-loops`** | `DisableBulkLoops` | Leave loops that fill or copy memory byte by byte as they are (see [Byte loops](optimizations.md#byte-loops)) | yes |
| **`-no-slot-reuse`** | `DisableSlotReuse` | Disable virtual stack frame slot compression | yes |
| **`-no-peephole`** | `DisablePeepholeForwarding` | Disable RAX forwarding across adjacent instructions | no effect |
| **`-no-identity-move`** | `DisableIdentityMoveElim` | Disable identity move elimination | no effect |
| **`-no-jump-table`** | `DisableJumpTables` | Disable hardware indirect jump tables | no effect |
| **`-no-direct-recursion`** | `DisableDirectRecursionJumps` | Disable direct jumps for recursive calls | yes |
| **`-no-trap-sinking`** | `DisableColdTrapSinking` | Give every trap its own handler instead of one per function (see [Cold trap sinking](optimizations.md#straight-line-fallthrough-and-cold-trap-sinking)) | only `unreachable` |
| **`-no-guard-pages`** | `DisableGuardPages` | Keep an explicit bounds check on every memory access (see [guard_pages.md](guard_pages.md)) | yes |
| **`-no-preempt`** | `DisablePreemption` | Leave out the polls that let Go preempt a running call (see [runtime.md](runtime.md#preemption)) | yes |
| **`-no-shrink-wrap`** | `DisableShrinkWrap` | Save the callee-saved registers a function uses in its prologue on every path, instead of at the block that dominates their uses | yes |

`-no-opt` is more than the name says: because it turns on every switch, it also turns off guard pages and the preemption polls. A call compiled with it cannot be preempted or interrupted while it runs.

Example of comparing optimization effects:

```bash
# Benchmark with and without the optimizations
max bench benchmark/benchmark.wasm mem_sum 0 1000 -no-opt
max bench benchmark/benchmark.wasm mem_sum 0 1000

# Inspect machine code with and without SIB fusion
max asm benchmark/benchmark.wasm mem_sum -no-sib
max asm benchmark/benchmark.wasm mem_sum
```

### Environment variables

Three environment variables change what the commands that compile through an engine (`run`, `bench` and `compile`) do. [testing.md](testing.md) lists the others, which exist for the test suites.

| Variable | Effect |
| :--- | :--- |
| `MAX_DISABLE=no-sib,no-regalloc` | Turns on the named switches, by flag name without the dash and separated by commas, in addition to the flags given. An unknown name is an error |
| `MAX_GUARD_PAGES=0` | Turns guard pages off, as `-no-guard-pages` does. `asm` honours it too |
| `MAX_CACHE_DIR=<dir>` | For `run` without `-cache` and for `bench`: keeps compiled modules in `<dir>`, as `-cache <dir>` does. With it, the compile time `bench` reports is mostly the time to load from the cache |

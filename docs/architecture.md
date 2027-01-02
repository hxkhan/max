# Architecture

Max compiles WebAssembly modules to native machine code and runs them inside a Go program. This page describes its design principles, the path a module takes from bytes to running code, the packages, and where each subsystem is documented.

---

## Overview

Max is an embeddable WebAssembly 2.0 compiler and runtime written in Go. It has two backends: x86-64 (`amd64`) and arm64 ([arm64.md](arm64.md)), each running on Linux, macOS and Windows. It compiles a module to machine code either when the program loads it or ahead of time ([aot.md](aot.md)), without cgo, LLVM or an external toolchain.

```mermaid
flowchart LR
    Wasm[WebAssembly Bytecode] --> Engine[Max Engine]
    Engine --> Mod[Immutable Module]
    Mod --> Inst1[Instance 1]
    Mod --> Inst2[Instance 2]
    Mod --> InstN[Instance N]
```

The registers named below are amd64's. The arm64 backend follows the same design with its own registers and call instructions, which [arm64.md](arm64.md) lists.

### Design principles

1. **Immutable Code vs. Isolated Mutable State**:
   Compilation produces an immutable, thread-safe [`Module`](../rt/module.go) that holds the machine code. A module can be instantiated from any number of goroutines into independent [`Instance`](../rt/instance.go)s, which share no mutable state.

2. **Dedicated Virtual Stack Buffer (`%RSI`)**:
   WebAssembly frames do not live on the CPU's stack (`%RSP`). Each instance runs on its own virtual stack of 16-byte slots, whose active frame a dedicated register points at: `%RSI` on amd64, X20 on arm64. See [virtual_stack.md](virtual_stack.md).

3. **Zero-Allocation Steady-State Execution & Register Calling Convention**:
   Once an instance exists, calling an exported function through a typed handle (`Call0` to `Call4`) performs no Go heap allocations. The first six parameters travel in registers, parameter i in the i-th integer or the i-th float register by its type (`%RCX, %RDX, %R8..%R11` and `%XMM0..%XMM5` on amd64), and the rest, the locals and the frames live in registers or on the virtual stack. On amd64 a call stores a return address in the callee's frame and jumps, and a return jumps back through it, so `%RSP` is never touched; arm64 calls with `BL` and returns with `RET`, with the same frames. Values that live across calls can be kept in callee-saved registers (`%R12`, `%R13`, `%R15` and `%RBP` on amd64).

4. **Direct-to-Memory Native Code**:
   Bytecode is lifted into a linear intermediate representation and lowered to machine instructions, which are placed in memory obtained from the operating system (`VirtualAlloc` on Windows, `mmap` elsewhere). The memory is written while it is read-write and then made read-execute; it is never writable and executable at once.

---

## Compilation and execution pipeline

A module passes through these stages. With a module cache ([cache.md](cache.md)), an engine first looks the module's bytes up in its cache directory, and a hit skips stages 1 to 4.

1. **Binary Decoding & Validation ([`internal/wasm`](../internal/wasm))**:
   Parses the WebAssembly sections (Type, Import, Function, Table, Memory, Global, Export, Element, Code, Data, DataCount) and validates signatures, LEB128 encodings, UTF-8 strings and bounds.

2. **Intermediate Representation Generation ([`internal/irgen`](../internal/irgen))**:
   Lifts the stack-based bytecode into a linear, 3-address IR over virtual registers ([`package ir`](../internal/ir)), resolving operands with an abstract evaluation stack in a single forward pass. See [ir.md](ir.md).

3. **Compilation & Layout ([`internal/compiler`](../internal/compiler))**:
   The target-neutral driver hands each function to the backend for the target architecture, [`internal/compiler/amd64`](../internal/compiler/amd64) or [`internal/compiler/arm64`](../internal/compiler/arm64), which allocates registers with the shared allocator ([`regalloc`](../internal/compiler/regalloc)) and encodes instructions with its assembler ([`internal/asm/amd64`](../internal/asm/amd64), [`internal/asm/arm64`](../internal/asm/arm64)). The driver then lays the functions out as one block of code and resolves the calls between them. See [compiler.md](compiler.md) and [optimizations.md](optimizations.md).

4. **Image Building ([`internal/imagebuild`](../internal/imagebuild))**:
   Combines the decoded module's description with the laid-out code into a module image ([`image.Module`](../internal/image/image.go)): types, imports, exports, segments, each function's place in the code, and the list of values that must be written when the code is placed. An image can be encoded to bytes, which is what `max compile`, `Engine.CompileImage` and the module cache store ([aot.md](aot.md)).

5. **Loading & Placement ([`rt`](../rt/load.go), [`internal/image`](../internal/image), [`internal/platform`](../internal/platform))**:
   The runtime copies the image's code into newly allocated read-write memory, writes the values that depend on where the code is and on the runtime it is loaded into, and makes the memory read-execute (`VirtualProtect` with `PAGE_EXECUTE_READ` on Windows, `mprotect` with `PROT_READ|PROT_EXEC` elsewhere). On arm64 it also flushes the instruction cache. A program that only loads images compiled ahead of time links this stage and the next two, and none of stages 1 to 4.

6. **Instantiation ([`rt`](../rt/instantiate.go))**:
   Builds the instance's execution context ([`vm.Env`](../internal/vm/env.go)), allocates its linear memory and virtual stack, resolves imports, and initializes globals, tables, and data and element segments.

7. **Execution ([`internal/vm/call_amd64.s`](../internal/vm/call_amd64.s), [`internal/vm/call_arm64.s`](../internal/vm/call_arm64.s))**:
   An assembly trampoline switches from Go to the compiled code, loading the runtime's pointers into their dedicated registers, and back when the code returns, traps or needs Go (a host call, a grown stack). See [runtime.md](runtime.md).

Three mechanisms run alongside this pipeline:

- **Guard pages.** Where Max can install its fault handler, linear memories and virtual stacks are followed by inaccessible regions, and compiled code drops the bounds checks those make unnecessary. See [guard_pages.md](guard_pages.md).
- **Preemption.** Compiled code polls at loop headers and at the entries of functions that can recurse whether Go wants the goroutine to yield, which is also how `Instance.Interrupt` stops a call. See [runtime.md](runtime.md#preemption).
- **Traps.** A trap leaves compiled code with a code and a stack trace of WebAssembly frames. See [memory_safety.md](memory_safety.md) and [virtual_stack.md](virtual_stack.md#stack-traces).

---

## Package organization

```
max/
├── *.go                   # Package max: the engine, its configuration and switches, the module cache
│
├── rt/                    # The runtime without the compiler: what a host running AOT images links
│
├── wasi/                  # WASI Preview 1 host implementation (jailed filesystem, clocks, stdio)
│
├── cmd/
│   ├── max/               # CLI (run, bench, asm, ir, info, stats, compile)
│   ├── asmdiff/           # Compares generated machine code between the working tree and a git revision
│   ├── maxbench/          # Records and compares a performance baseline
│   └── testmatrix/        # Runs a test suite under each configuration of the matrix
│
├── internal/
│   ├── abi/               # ABI between compiled code and the runtime (EnvHeader layout, offsets, TrapCode, CPU features, Hash)
│   ├── asm/               # Architecture names and host detection
│   │   ├── amd64/         # x86-64 instruction encoder and branch relaxation
│   │   └── arm64/         # AArch64 instruction encoder
│   ├── compiler/          # Target-neutral compiler driver, code layout, and backend interfaces
│   │   ├── regalloc/      # Register allocator, shared by backends: a backend describes its registers
│   │   ├── bounds/        # Tracks which memory accesses are already proved in bounds
│   │   ├── condmove/      # Decides between a conditional move and a branch
│   │   ├── divmagic/      # Magic numbers for division by a constant
│   │   ├── amd64/         # amd64 code generator
│   │   └── arm64/         # arm64 code generator
│   ├── image/             # The module image: its types, binary encoding, and code placement
│   ├── imagebuild/        # Builds an image from the compiler's output; SourceHash for the cache
│   ├── ir/                # Linear 3-address instructions, opcodes, operands, SymbolID
│   ├── irgen/             # Single-pass bytecode to IR translator and inliner
│   ├── platform/          # Code memory, guarded memory reservations, fault handlers, instruction cache flush, CPU detection
│   ├── rtlink/            # What package rt exposes to package max only
│   ├── vm/                # Execution context (Env, Slot, tables), assembly trampolines, preemption
│   ├── wasm/              # Binary parser, LEB128 decoder, module and type definitions
│   ├── testcfg/           # Engine configurations that tests run under
│   ├── stackprobe/        # Measures how much stack a fault uses, for tests
│   └── testcorpus/        # The modules that compiler checks run over
│
├── test/                  # A separate Go module
│   ├── spectest/          # WebAssembly specification testsuite runner (218 manifests)
│   ├── wasitest/          # WASI Preview 1 testsuite runner
│   ├── integration/       # Feature tests, some against wazero as an oracle
│   ├── differential/      # Generated modules run under Max and under the wazero interpreter, and compared
│   └── testdata/          # Modules those tests load
│
├── benchmark/             # A separate Go module: micro-benchmarks beside wazero, wago, Go and C
├── examples/              # Example modules (math, faulty, qjs, sqlite) and aot/, a host of an AOT image
├── testdata/              # Modules the root package's tests load
└── docs/                  # This documentation
```

---

## Concurrency and thread isolation

Compiled code and execution state are kept apart:

- **`max.Engine`**: Safe for concurrent use. It serializes compilation and synchronizes the registration of host modules and instances.
- **`max.Module`**: Immutable and thread-safe. Its machine code pages are mapped read-execute. One module can be instantiated from any number of goroutines at once.
- **`max.Instance`**: An isolated execution context with its own virtual stack, and its own linear memory, globals and tables unless it imports them. Different goroutines can run different instances in parallel without locks.

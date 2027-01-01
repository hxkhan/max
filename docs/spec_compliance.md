# WebAssembly specification compliance

Which parts of the WebAssembly specification Max implements, what it refuses, and how the specification's test suite is run against it ([`test/spectest`](../test/spectest)). Everything here holds for both backends, amd64 and arm64: the suite is run on each (see [testing.md](testing.md#platforms)).

---

## Overview

Max passes every manifest it runs from the official WebAssembly specification test suite: **218 manifests**: all 90 of WebAssembly 2.0 other than SIMD (the 1.0 ones with multi-value, bulk memory and reference types added), the 58 of SIMD, both of the tail call proposal, and 68 in their WebAssembly 1.0 versions as well. Five 1.0 manifests are run only as their 2.0 versions, because they assert what 2.0 reversed (`func`, `type`, `imports`, `linking`, `unreached-invalid`).

Every manifest is also run under each configuration of the oracle matrix (unoptimized, clobber poisoning, each optimization disabled on its own, and the pairwise combinations) by `TestSpecConfigMatrix`, unless `go test` is given `-short`; see [testing.md](testing.md).

The manifests are the ones wazero v1.12.0 keeps as its own test data: the specification's `.wast` files already converted to JSON manifests (the format of WABT's `wast2json`) and `.wasm` binaries. `go generate ./test/spectest` copies them into `test/spectest/testdata`, from the Go module cache or else by downloading that wazero release. Max does not run WABT, and the files are not in the repository.


---

## What is implemented

| Part of the specification | Status |
| :--- | :--- |
| WebAssembly 1.0 | Complete, with the specification's floating-point rules (NaN bit patterns, trapping conversions) and the decoder's validation of LEB128 lengths, UTF-8 names and section sizes |
| Multi-value | Complete: functions with several results; blocks, loops and `if` with parameters and several results |
| Reference types | Complete: `funcref` and `externref`, several tables, the table instructions, passive and declarative element segments |
| Bulk memory | Complete: `memory.copy`, `memory.fill`, `memory.init`, `data.drop`, passive data segments |
| Sign extension, non-trapping conversions | Complete |
| Fixed-width SIMD (`v128`) | Complete, every lane shape. A `v128` cannot cross an import (see below) |
| Tail calls | Complete: `return_call`, `return_call_indirect` |
| Multiple memories, extended constant expressions, exception handling, threads, memory64, relaxed SIMD, GC | Refused when the module is compiled (see below) |

### What compilers emit, and what Max refuses
Checked on 2026-12-27 by building programs and comparing their output with wazero's: C and C++ (clang 19, wasi-libc), Zig 0.14 and Go 1.27 (`GOOS=wasip1`) load and run with their default features, and with the set newer clang and Rust releases turn on by default (bulk memory, mutable globals, non-trapping conversions, sign extension, multi-value and reference types). Tail calls (`-mtail-call`, Rust's `become`), multi-value (clang's `experimental-mv` ABI) and reference types are implemented as above.

Max refuses the following with an error when the module is compiled (`max.Compile`, `Engine.Compile`, `Engine.CompileImage`), raised by the decoder or by IR generation before any code is produced. It never runs such a module wrongly:
- **An imported function with `v128` parameters or results**: calls that Go makes carry 64-bit values. An indirect call that reaches such a function of another instance traps.
- **More than one memory** (the multi-memory proposal): the error is "multiple memories".
- **Extended constant expressions**: a constant expression is one constant, `global.get` of an imported immutable global, `ref.null` or `ref.func`. Arithmetic in one is an error.
- **Exception handling, threads and atomics, memory64, relaxed SIMD, GC**: opt-in everywhere. Their sections, limits flags, type forms and opcodes are unknown to the decoder and to IR generation, which report them as malformed or unimplemented.

---

### Tail calls
`return_call` and `return_call_indirect` replace the caller's frame instead of adding one, so a tail recursion of any depth runs in constant stack ([runtime.md](runtime.md#boundary-conventions)). A tail call of a host function, or through a table into another instance, is an ordinary call followed by the return, since those run through Go. Both of the proposal's manifests are run, and `test/integration/tail_call_test.go` covers what they do not, against wazero's interpreter (a million levels deep, with arguments on the stack, through tables, between instances), and the generated modules of `test/differential` make tail calls.

### Multi-value
A function may return several results, and a block, loop or `if` may take parameters and leave several results (its type is then the index of a function type). The first result of a function is returned in a register as before; the callee stores the others in its own frame, just above its parameters, and the caller loads them from there right after the call ([runtime.md](runtime.md#boundary-conventions)). The values of a block with parameters or several results live in the registers of their stack positions, and a branch moves them only on the path that is taken. From Go, `Func.CallMulti` returns every result, and after `Call` the others are read with `Func.Result(i)` and `Func.ResultV128(i)`. An imported function may have several results too, whether a host function (`HostModule.ExportFuncN`, which is given a slice to write them to) or another instance's, and so may a function of another instance reached through a table: Go makes those calls, and leaves the results after the first where a function of the module itself would have. The limit: a tail call of a function with several results is a call followed by the return. The 2.0 versions of the core manifests assert all of it, `test/integration/multi_value_test.go` compares every result with wazero's, and the generated modules of `test/differential` have functions with up to three results and typed blocks.

### Reference types
`funcref` and `externref` are value types: locals, globals, parameters, results and block types can have them. A module can have several tables, of either type, and `call_indirect` names the one it goes through. `ref.null`, `ref.is_null`, `ref.func`, `table.get`, `table.set`, `table.size`, `table.grow`, `table.fill`, `table.copy`, `table.init` and `elem.drop` are implemented, with passive and declarative element segments and elements written as expressions.

A reference is a 64-bit value in which zero is null. An `externref` is otherwise whatever value the host passed, and Max only moves it. A `funcref` is the address of a record that says which function of which instance it names ([runtime.md](runtime.md#boundary-conventions)). Compiled code never reads through one: every instruction that looks at a table or makes a reference leaves to Go, which looks the value up among the records of the runtime before using it. So a value that is not a reference, whether a host passed it by mistake or it outlived its instance, is a null reference, and cannot be called. `Instance.Close` makes the references to the instance's functions null.

That makes these instructions slow next to the rest, around 100 ns each. `call_indirect` is not among them: it reads the table entry itself, as before, with one more load for a table other than the first. Tables grow to at most 16,777,216 entries.

A table, and a memory, is matched against an import by its size now, not the size it was declared with, and an instance that shares one sees it grow. An active segment that does not fit stops instantiation where it is: what the segments before it wrote stays, as the 2.0 specification has it, and an instance that had put functions in an imported table by then stays alive for them.

All 22 manifests of the 2.0 suite that need reference types are run, `test/integration/ref_types_test.go` passes references between two instances, forges them and closes the instance they name, and the generated modules of `test/differential` write and call through tables of function references.

---

## The specification test harness

Source: [`test/spectest`](../test/spectest).

The runner executes the manifests fetched by `go generate`:

- **Manifest Parsing**: Reads the JSON manifests (the `wast2json` format) and the `.wasm` binaries they name.
- **Assertion Coverage**: Implements all specification assertion types:
  - `assert_return`: Validates expected scalar and NaN results.
  - `assert_trap`: Verifies exact runtime trap codes.
  - `assert_exhaustion`: Verifies stack overflow trap handling.
  - `assert_malformed`: Tests decoder rejection of invalid binary structures.
  - `assert_invalid`: Tests validation rejection of illegal type combinations.
  - `assert_uninstantiable`: Tests initialization failures (e.g. out-of-bounds segment offsets).
  - `assert_unlinkable`: Tests import resolution and signature mismatch failures.

### Running the spec suite

From the repository root:

```bash
# Fetch the manifests (once); without them the tests are skipped
go generate ./test/spectest

# Run all official specification tests
go test -v -count=1 ./test/spectest

# Run a specific manifest
go test -v -count=1 ./test/spectest -run TestSpecCore/i32
```

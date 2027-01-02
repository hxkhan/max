# Changelog

## v0.1.1 (2027-01-02)

Faster compiled code. The API only gains two switches in `Config`. Times are on an
i5-13400F, against v0.1.0 or the code just before each change; the arm64 changes are not
timed yet.

- Small functions that call themselves are unrolled up to three levels deep instead of
  one. Seven such functions take between 13% and 62% less time, `fib` 28%.
- Loops that fill or copy memory a byte at a time, which modules built without the bulk
  memory instructions have, are done as `memory.fill` and `memory.copy` are. Some programs
  take under a third of the time. `Config.DisableBulkLoops` (`-no-bulk-loops`) turns it
  off.
- `select` of integers is a conditional move instead of a branch, except where the next
  round of a loop would wait for it. Compiling takes about 3% less time.
  `Config.DisableCondMoves` (`-no-cond-move`) turns it off.
- The results of selects, float operations, conversions and vector operations are written
  to local variables directly, without a copy. Code heavy in floats takes up to 10% less
  time.
- Bounds checks that a module does itself are one comparison and a branch that is not
  taken. Five MoonBit programs take between 37% and 85% of the time.
- amd64: floats and vectors are computed in the registers they live in. A dot product
  takes under a third of the time, and `y += a*x` two thirds.
- amd64: `memory.copy` and `memory.fill` of 1 to 3 bytes and of 33 to 1024 take between a
  quarter and three quarters of the time.
- amd64: an and that only decides a branch is one `test`.
- arm64: a shift or multiplication and the operation that reads it, a field taken out of a
  word, and a bit test and its branch are each one instruction.
- arm64: addresses need no extension, and a store after another access at the same
  address no longer probes the memory first. Compiled SQLite is 2.9% smaller.
- `Config.DisableSIBFusion` (`-no-sib`) now turns off every such pair, on both
  architectures.

## v0.1.0 (2027-01-01)

The first release. Max is a WebAssembly runtime for Go: it compiles modules to native
amd64 or arm64 code, ahead of time or at load time, and runs them with no cgo and no
allocations per call.

- WebAssembly 2.0 (multi-value, reference types, bulk memory, SIMD, sign extension and
  non-trapping conversions) and tail calls, passing the official spec test suite.
- WASI preview 1 (package `wasi`), passing the official WASI test suite.
- Host modules of Go functions, globals, memories and tables; tables and memories
  shared across instances.
- Module images compiled ahead of time and loaded by package `rt`, which contains no
  compiler.
- An on-disk cache of compiled modules (`Config.CacheDir`), so that a module is
  compiled once and loaded in a few milliseconds after that.
- Instance pools, instance reset, stack traces on traps, preemption of running calls
  and `Instance.Interrupt`.
- Guard pages in place of bounds checks on Linux, macOS and Windows.
- The `max` command: run modules and WASI programs, compile images, inspect modules
  and their machine code.

Compiled code runs on amd64 and arm64, tested in CI on Linux, macOS and Windows on both. amd64 on
the BSDs is untested and uses bounds checks in place of guard pages. The packages build
on every 64-bit platform; on a CPU other than amd64 and arm64, `NewEngine` and `Compile`
return an error wrapping `ErrUnsupportedPlatform`.

Known limits:

- A function imported from the host or from another instance cannot take or return a
  `v128`; a module that imports one is refused when it is loaded.
- Exceptions, threads, 64-bit memories and multiple memories are not implemented; a
  module that uses them is refused when it is loaded.
- On macOS, a program signed with the hardened runtime needs the
  `allow-unsigned-executable-memory` entitlement.
- arm64 on the BSDs is not supported.
- The `max asm` command disassembles amd64 code only.

# Testing

Max's tests are ordinary Go tests. The repository is four modules that `go.work` ties together: the root module, `benchmark/` and `test/` (their own modules, so that only they depend on wazero and, for the benchmarks, wago), and `examples/aot`. From the repository root:

```bash
go generate ./test/spectest ./test/wasitest   # once: fetch the spec and WASI suites
go test ./... ./benchmark/... ./test/...
```

The specification and WASI test files are not in the repository. `go generate` fetches them into `test/spectest/testdata` and `test/wasitest/testdata` (from the `test/` directory the same command is `go generate ./spectest ./wasitest`). Until it has run, the tests of those two suites are skipped, not failed.

## The suites

- **Unit tests** sit beside the code they test, in the root package, `rt/`, `wasi/`, `cmd/max` and the packages under `internal/`.
- **[`test/integration`](../test/integration)**: hand-written tests of whole modules through the public API: arithmetic, floats, comparisons, control flow, memory and its bounds, bulk memory, tables, SIMD, tail calls, multi-value, reference types, imports between instances, host calls that re-enter, and preemption. Some compare their results with wazero's interpreter.
- **[`test/differential`](../test/differential)**: Max against wazero's interpreter on the same call sequences. `TestBenchmarkModuleAgainstWazero` runs `benchmark/benchmark.wasm` under every configuration of the matrix below. `TestGeneratedModules` generates 300 valid modules and runs each under the default configuration and one other, which rotates through the matrix with the seed. `TestFoundModules` runs the modules in `testdata/found`, which Max once compiled wrongly or refused, under every configuration.
- **[`test/spectest`](../test/spectest)**: the WebAssembly specification's test manifests; see [spec_compliance.md](spec_compliance.md).
- **[`test/wasitest`](../test/wasitest)**: the `WebAssembly/wasi-testsuite` programs (AssemblyScript, C and Rust), run through package `wasi`; see [wasi.md](wasi.md).
- **Fuzz targets**: `FuzzCompile` (root package) feeds arbitrary bytes to the decoder, validator and compiler, which must reject or compile them without a panic or an internal compiler error. `FuzzGeneratedModules` (`test/differential`) lets the fuzzer choose the bytes a generated module is made from. `FuzzDecode` (`internal/imagebuild`) feeds arbitrary bytes to the image decoder. Their seed inputs run as ordinary tests; to fuzz, for example: `go test -run '^$' -fuzz FuzzCompile -fuzztime 5m`.
- **Liveness checkers**: `TestRegAllocAgreesWithLiveness` ([`internal/compiler/amd64`](../internal/compiler/amd64)) and `TestSlotCompressionAgreesWithLiveness` ([`internal/irgen`](../internal/irgen)) check register allocation and slot compression against CFG liveness, for every function of the [`testcorpus`](../internal/testcorpus) modules: `benchmark.wasm`, the modules in `examples/`, SQLite's speedtest1, the spec binaries if fetched, and any files named in `MAX_CHECK_WASM`.

On top of these, three things make sure the code is tested under every configuration it can be compiled with, not only the default one.

## Switches

Fifteen settings of `max.Config` can each be turned off with one boolean, a switch. `max.Switches()` lists them all, once, with the command-line flag that sets each (`-no-sib`, `-no-regalloc`, ...); [cli.md](cli.md#compiler-diagnostic-flags) has the table. The flags of `max run`, `max bench`, `max asm` and `max compile`, `NoOptConfig` (which sets every switch), `MAX_DISABLE` and the test configurations below are all built from that list. `TestSwitchesCoverConfig` fails if a `Disable*` field of `Config` is missing from the list, and `TestCLIDocsListEverySwitch` if [cli.md](cli.md) does not document a flag.

## The configuration matrix

[`internal/testcfg`](../internal/testcfg) provides the configurations tests run under:

- `Matrix()`: 24 configurations. The default and unoptimized pipelines, each with and without clobber poisoning (`DebugPoisonClobbers`); the default with each of the 13 switches turned on alone; and the pairwise configurations that are not among those already. The spec tests (`TestSpecConfigMatrix`, skipped with `-short`) and the differential tests of the benchmark module and the found modules run under every one.
- `Pairwise()`: configurations that together cover both settings of every pair of switches, and of every switch with poisoning, so that a bug which needs two optimizations off at once shows in one of them. There are 9 for the 13 switches and poisoning, against 16,384 combinations; they are chosen greedily and are the same every run. `TestPairwiseCoversEveryPair` checks the coverage.

## Running everything under a configuration

Environment variables apply a configuration to every engine in the process, so any test suite can run under it without changes:

| Variable | Effect |
|---|---|
| `MAX_DISABLE=no-sib,no-regalloc` | Turns on the named switches (comma-separated flags). An unknown name makes `NewEngine` fail |
| `MAX_DEBUG_POISON_CLOBBERS=1` | Poisons the registers every call and exit may clobber |
| `MAX_GUARD_PAGES=0` | Turns guard pages off, as `MAX_DISABLE=no-guard-pages` |
| `MAX_AOT=1` | Loads every compiled module through its encoded image, as a host loads one compiled ahead of time (see [aot.md](aot.md)) |
| `MAX_CACHE_DIR=<dir>` | Keeps every compiled module in the directory and loads it from there the next time (see [cache.md](cache.md)); run a suite twice to test loading |
| `MAX_DEBUG_ZERO_EXT=1` | arm64 only: compiled code checks that an `i32` is zero-extended wherever it relies on it (see [arm64.md](arm64.md#testing-without-arm64-hardware)) |
| `MAX_DEBUG_FAR_BRANCHES=1` | arm64 only: compiles every function the way one over 1 MiB is compiled (see [arm64.md](arm64.md)) |

With clobber poisoning (`Config.DebugPoisonClobbers`), each function return and each resume after an exit to Go overwrites every register that the convention allows to be clobbered there, except one that carries a result. On amd64 those are RCX, RDX, R8–R11 and XMM0–XMM15, and RAX; [arm64.md](arm64.md) lists arm64's. Code that relies on a register surviving such a point then fails deterministically. Rerun any suite under it, e.g. `MAX_DEBUG_POISON_CLOBBERS=1 go test ./...` in a downstream module.

`testcfg.Env(cfg)` returns the variables for a configuration, and `cmd/testmatrix` runs a test suite once for each pairwise configuration:

```bash
go run ./cmd/testmatrix              # every package, nine times
go run ./cmd/testmatrix ./test/...   # or any go test arguments
MAX_AOT=1 go run ./cmd/testmatrix    # every configuration through the image encoding
```

Other variables change what particular tests do:

| Variable | Effect |
|---|---|
| `MAX_GEN_MODULES=<n>` | How many modules `TestGeneratedModules` generates (300 if unset) |
| `MAX_GEN_SEED=<n>` | The first seed it generates from (1 if unset) |
| `MAX_GEN_KEEP=<dir>` | Where a reduced module that showed a difference is written (the temporary directory if unset) |
| `MAX_CHECK_WASM=<files>` | More modules for the liveness checkers, separated by the operating system's path list separator |

`MAX_PERF_MAP` is for profiling, not testing; see [below](#profiling-jit-code).

## Platforms

The suites run on amd64 and arm64, on Linux, macOS and Windows. Three workflows in [`.github/workflows`](../.github/workflows) run them on every one of the six: `amd64.yml` on Linux and Windows amd64 runners, `arm64.yml` on Linux and Windows arm64 runners, and `macos.yml` on an Intel Mac and on Apple Silicon. Each runs every suite twice, with guard pages and with explicit bounds checks (`MAX_GUARD_PAGES=0`). On Linux, for both architectures, and on Windows amd64, the spec, integration and differential suites also run with `MAX_DEBUG_POISON_CLOBBERS=1`; on Linux part of the tests run under the race detector, and on Linux arm64 the three suites run once more with `MAX_DEBUG_FAR_BRANCHES=1`. The Linux amd64 job also builds and runs the benchmarks once and the ahead-of-time example. [arm64.md](arm64.md#testing-without-arm64-hardware) describes how to run the arm64 code under emulation on another machine.

## Checking generated code

A refactor of the compiler must not change the code it generates. `cmd/asmdiff` compiles modules with the working tree and a base revision and compares the disassembly function by function: it should report `identical`. An optimization should change only the functions it targets.

```bash
go run ./cmd/asmdiff -base HEAD examples/qjs.wasm examples/sqlite.wasm test/testdata/speedtest1.wasm
go run ./cmd/asmdiff -asm-flags "-no-inline" -show sqlite3ColumnDefault test/testdata/speedtest1.wasm
```

## Keeping the compiler's hash current

The module cache and module images are tied to the compiler that made them by a hash of its sources, `imagebuild.SourceHash` ([cache.md](cache.md)). `TestSourceHash` fails when the sources no longer hash to it. After changing them, run

```bash
go test ./internal/imagebuild -run TestSourceHash -update
```

A compiler change that ships without it would let a cache serve code the previous compiler generated; the test is what prevents that.

## Performance baseline

`cmd/maxbench` records the benchmark baseline that optimization work is judged against: the Max variants in [`benchmark`](../benchmark) (including `CompileSpeedtest1Max`, the compile-time reference), the QuickJS benchmarks, and SQLite's speedtest1 when the sqlite repository sits next to this one.

```bash
go run ./cmd/maxbench -affinity 0xFFF      # writes maxbench-<commit>.txt; pinned to P-cores (Windows)
go run ./cmd/maxbench -compare maxbench-OLD.txt maxbench-NEW.txt
```

The comparison shows each benchmark's median and spread on both sides; a change smaller than the spread is noise. On a hybrid CPU, pin the run to the performance cores (`-affinity`, a hex mask of logical CPUs; `0xFFF` on a 6P+4E Core i5-13400F): the scheduler otherwise moves benchmarks onto efficiency cores mid-run, which doubles some timings. `-affinity` works on Windows only; on Linux run `maxbench` under `taskset`.

## Profiling JIT code

Go's CPU profiler samples JIT code as `<unknown>`, with the raw program counters kept. Setting `MAX_PERF_MAP=<file>` makes the engine append, as it loads each module, one `start size name` line (hexadecimal start and size, the `perf` map format) per laid-out function, which maps those counters back to Wasm functions. On Linux, a process that sets it (`os.Setenv`) to `/tmp/perf-<its pid>.map` before compiling gets its JIT functions named in `perf report` directly. Compile once per profiled process: a later compile can reuse a freed arena's addresses, which makes the map ambiguous.

<p align="center">
  <img src="docs/logo.svg" width="128" alt="">
</p>

<h1 align="center">Max</h1>

<p align="center">
  A WebAssembly runtime for Go that compiles to native code. No cgo.
</p>

<p align="center">
  <a href="https://max.hxkhan.dev/"><b>max.hxkhan.dev</b></a> ·
  <a href="https://max.hxkhan.dev/guide/getting-started/">Getting started</a> ·
  <a href="https://max.hxkhan.dev/reference/cli/">Reference</a> ·
  <a href="https://max.hxkhan.dev/benchmarks/results/">Benchmarks</a>
</p>

<p align="center">
  <a href="https://pkg.go.dev/github.com/hxkhan/max"><img src="https://pkg.go.dev/badge/github.com/hxkhan/max.svg" alt="Go Reference"></a>
  <a href="https://github.com/hxkhan/max/actions/workflows/amd64.yml"><img src="https://github.com/hxkhan/max/actions/workflows/amd64.yml/badge.svg" alt="amd64 tests"></a>
  <a href="https://github.com/hxkhan/max/actions/workflows/arm64.yml"><img src="https://github.com/hxkhan/max/actions/workflows/arm64.yml/badge.svg" alt="arm64 tests"></a>
  <a href="https://github.com/hxkhan/max/actions/workflows/macos.yml"><img src="https://github.com/hxkhan/max/actions/workflows/macos.yml/badge.svg" alt="macOS tests"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="Apache 2.0"></a>
</p>

Max compiles WebAssembly modules to amd64 or arm64 machine code and runs them inside a Go program. A call into a module takes about 7 ns and allocates nothing, and the compiled code runs about as fast as the same program written in Go.

- **Complete.** WebAssembly 2.0 and tail calls, and WASI preview 1, passing the official test suites.
- **Fast to call.** No cgo, no allocations per call, and host functions written in Go with direct access to the caller's memory.
- **Fast to start.** Modules are compiled on every core, kept in an on-disk cache, or compiled ahead of time and embedded in a program that then contains no compiler.
- **A good citizen.** A running call never holds up Go's garbage collector, can be interrupted from another goroutine, and reports a stack trace when it traps.

## Install

```bash
go get github.com/hxkhan/max
```

Max needs Go 1.26 or later.

| | amd64 | arm64 |
|---|:---:|:---:|
| Linux | ✓ | ✓ |
| macOS | ✓ | ✓ |
| Windows | ✓ | ✓ |
| FreeBSD, OpenBSD, NetBSD | ✓ <sup>1</sup> | |

<sup>1</sup> Untested, and with bounds checks in place of guard pages; see [docs/guard_pages.md](docs/guard_pages.md).

The packages build on every 64-bit platform. On a CPU other than amd64 and arm64, and on arm64 under any other system, `max.NewEngine` returns an error wrapping `max.ErrUnsupportedPlatform`.

## Quick start

```go
import "github.com/hxkhan/max"

engine, err := max.NewEngine()
if err != nil {
	return err
}
defer engine.Close()

mod, err := engine.CompileFile("examples/math.wasm")
if err != nil {
	return err
}
defer mod.Close()

inst, err := mod.Instantiate()
if err != nil {
	return err
}
defer inst.Close()

sum, err := inst.Func("add").Call2(15, 27)
fmt.Println(sum, err) // 42 <nil>
```

A module is compiled once and instantiated any number of times; instances are independent and may run concurrently. Arguments and results are `uint64`, and `max.EncodeF64`, `max.DecodeI32` and the like convert the other value types.

## Host functions

A module's imports come from host modules, or from the exports of an instance registered with `engine.RegisterInstance`; either must be registered before the module is instantiated. A host function receives a `*max.Caller`, which reads and writes the calling instance's memory:

```go
engine.NewHostModule("env").
	ExportFunc("log", []max.ValType{max.ValTypeI32, max.ValTypeI32}, nil,
		func(c *max.Caller, args []uint64) uint64 {
			s, _ := c.ReadString(uint32(args[0]), uint32(args[1]))
			fmt.Println(s)
			return 0
		})
```

A host function with several results is exported with `ExportFuncN`, and writes them to the slice it is given:

```go
engine.NewHostModule("env").
	ExportFuncN("divmod", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64, max.ValTypeI64},
		func(c *max.Caller, args, results []uint64) {
			results[0], results[1] = args[0]/args[1], args[0]%args[1]
		})
```

## WASI

Programs built for `wasm32-wasip1` (C, Rust, Go, Zig and others) run with package `wasi`. The guest sees only what the configuration gives it:

```go
import "github.com/hxkhan/max/wasi"

cfg := wasi.StandardConfig(). // the process's stdin, stdout and stderr
	WithArgs("app", "--verbose").
	WithReadOnlyDir("/data", "./data")
if _, err := wasi.Register(engine, cfg); err != nil {
	return err
}

inst, err := engine.InstantiateFile("app.wasm")
if err != nil {
	return err
}
defer inst.Close()

code, err := wasi.Run(inst) // the exit code, and an error if it is not 0
```

## Starting faster

Compiling SQLite takes about 70 ms. There are two ways not to pay that on every start:

- **A cache.** With `Config.CacheDir` set, an engine keeps what it compiles in that directory and loads it from there afterwards, in about 3 ms. See [docs/cache.md](docs/cache.md).
- **Ahead of time.** `max compile app.wasm -o app.maximg` writes a module image that package `rt` loads without the compiler, so a program that embeds the image links none of it. See [docs/aot.md](docs/aot.md).

## The command line

```bash
go install github.com/hxkhan/max/cmd/max@latest

max run app.wasm                       # a WASI program, with stdio passed through
max run --dir ./data app.wasm arg1     # with a directory mounted
max run math.wasm add 40 2             # an exported function
max run app.wasm -- --verbose          # flags after -- go to the program
```

`max help` lists the other commands, which are mostly for working on Max itself.

## Performance

Against two other WebAssembly compilers written in Go, [wazero](https://wazero.io) (v1.12.0) and [wago](https://wago.sh) (v0.1.0-beta.20), and against Go and C doing the same work without WebAssembly. Lower is better, and the fastest of the three runtimes is in bold:

| | Go | C through cgo | wazero | wago | Max |
|---|---:|---:|---:|---:|---:|
| one call of `add(a, b)` | 0.15 ns | 25.4 ns | 15.0 ns | 10.0 ns | **7.5 ns** |
| `fib(20)`, recursive | 29.6 µs | 10.2 µs | 37.0 µs | **19.3 µs** | 19.4 µs |
| sum 1,000 integers in memory | 254 ns | 262 ns | 741 ns | **227 ns** | 359 ns |
| fill 1,000 integers | 256 ns | 151 ns | 731 ns | **200 ns** | 320 ns |
| QuickJS: `fib(32)` in JavaScript | | | 483 ms | 318 ms | **236 ms** |
| QuickJS: sort 50,000 numbers | | | 64.4 ms | 44.6 ms | **31.3 ms** |
| QuickJS: match a regular expression | | | 40.1 ms | 19.3 ms | **14.6 ms** |

Medians on Linux (WSL 2) on an Intel Core i5-13400F, 1 January 2027. wago vectorizes simple array loops on Linux, where it is at its best; on Windows it takes longer than Max in every row. The [benchmarks page](https://max.hxkhan.dev/benchmarks/results/) has the Windows numbers, more programs and how to run them.

A larger workload is SQLite, driven by [go-sqlite-bench](https://github.com/cvilsmeier/go-sqlite-bench). The Max column is SQLite compiled to WebAssembly and run by Max, under a port of the ncruces driver. Medians of five interleaved runs, in milliseconds, on Windows on an i5-13400F, 26 December 2026:

| Benchmark | mattn | modernc | ncruces | ncruces on wazero | zombiezen | Max |
|---|---:|---:|---:|---:|---:|---:|
| simple insert, 1M rows | 1,456 | 2,015 | 1,856 | 2,928 | 1,528 | **1,228** |
| simple query, 1M rows | 970 | 670 | 526 | 864 | **253** | 296 |
| real insert | 621 | 699 | 694 | 848 | 890 | **486** |
| real query | 127 | 129 | 88 | 136 | 67 | **42** |
| complex insert | 802 | 1,304 | 1,158 | 1,704 | 1,025 | **763** |
| complex query | 1,147 | 937 | 724 | 1,112 | 433 | **387** |
| many: 1,000 rows × 1,000 queries | 926 | 665 | 505 | 885 | **209** | 241 |
| concurrent, 8 readers | 1,559 | 1,242 | 1,033 | 1,489 | **622** | 673 |

The fastest time in each row is in bold. How each driver runs SQLite:

- **mattn**: the C library, through cgo.
- **modernc**: the C library translated to Go.
- **ncruces**: SQLite's WebAssembly build translated to Go with wasm2go, the current release.
- **ncruces on wazero**: the same driver's earlier releases, which ran that WebAssembly build on wazero's compiler. Against the Max column, this is the same kind of module under a different runtime.
- **zombiezen**: modernc's SQLite behind its own API. The others are used through `database/sql`.

## Documentation

The documentation is at **[max.hxkhan.dev](https://max.hxkhan.dev/)**:

- [Guide](https://max.hxkhan.dev/guide/getting-started/): getting started, host functions in Go, WASI programs, the module cache and images compiled ahead of time
- [Reference](https://max.hxkhan.dev/reference/cli/): every command and flag of `max`, the WebAssembly features, and the changelog
- [Internals](https://max.hxkhan.dev/internals/architecture/): how the compiler, the runtime and the memory protection work
- [Benchmarks](https://max.hxkhan.dev/benchmarks/results/): the numbers and how they were measured

The Go API is on [pkg.go.dev](https://pkg.go.dev/github.com/hxkhan/max). The site is built from the Markdown in [docs](docs) and [site/content](site/content), which read as well here.

## Status

The current release is v0.1.1, and the public API may still change before v1. The arm64 backend is new. What is not implemented is listed under known limits in [CHANGELOG.md](CHANGELOG.md).

## License

Max is licensed under the [Apache License 2.0](LICENSE). Three of the WebAssembly programs in `examples` and `test/testdata` are built from other projects; see [THIRD_PARTY.md](THIRD_PARTY.md).

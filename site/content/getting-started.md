# Getting started

Max compiles WebAssembly modules to amd64 or arm64 machine code and runs them inside a Go program. This page installs it and calls a function in a module.

## Install

```bash
go get github.com/hxkhan/max
```

Max needs Go 1.26 or later. A program that imports it gains one dependency, `golang.org/x/sys`, and no cgo, so it cross-compiles like any other Go program.

| | amd64 | arm64 |
|---|:---:|:---:|
| Linux | ✓ | ✓ |
| macOS | ✓ | ✓ |
| Windows | ✓ | ✓ |
| FreeBSD, OpenBSD, NetBSD | ✓ | |

The BSDs are untested, and run with bounds checks in place of [guard pages](../../docs/guard_pages.md).

The packages build on every 64-bit platform. On a CPU other than amd64 and arm64, and on arm64 under any other system, `max.NewEngine` returns an error wrapping `max.ErrUnsupportedPlatform`.

## Call a function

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

There are three objects:

- An **engine** holds the configuration, the host modules and the compiled code.
- A **module** is a compiled WebAssembly file. It is compiled once.
- An **instance** is a running copy of a module, with its own memory and globals. A module can be instantiated any number of times, and instances are independent and may run concurrently.

## Values

Arguments and results are `uint64`. `max.EncodeF64`, `max.DecodeI32` and the like convert the other value types:

| WebAssembly type | To `uint64` | From `uint64` |
|---|---|---|
| `i32` | `max.EncodeI32`, `max.EncodeU32` | `max.DecodeI32`, `max.DecodeU32` |
| `i64` | `max.EncodeI64` | `max.DecodeI64` |
| `f32` | `max.EncodeF32` | `max.DecodeF32` |
| `f64` | `max.EncodeF64` | `max.DecodeF64` |

## The command line

The `max` command runs modules without a Go program around them:

```bash
go install github.com/hxkhan/max/cmd/max@latest

max run app.wasm                       # a WASI program, with stdio passed through
max run --dir ./data app.wasm arg1     # with a directory mounted
max run math.wasm add 40 2             # an exported function
max run app.wasm -- --verbose          # flags after -- go to the program
```

[The max command](../../docs/cli.md) lists every command and flag.

## Where next

- [Host functions in Go](host-functions.md): give a module functions to import.
- [Memory and values](memory.md): read and write a module's memory, and pass strings.
- [Traps and interrupts](traps.md): what happens when a module fails, and how to stop one.
- [Instances and pools](instances.md): run a module from many goroutines.
- [Running WASI programs](../../docs/wasi.md): run programs built for `wasm32-wasip1`.
- [The module cache](../../docs/cache.md) and [images compiled ahead of time](../../docs/aot.md): two ways not to compile a module on every start.
- [Running JavaScript with QuickJS](quickjs.md): a worked example with a real program.
- [Configuration and platforms](configuration.md): what can be changed, and where Max runs.
- The [Go API reference](https://pkg.go.dev/github.com/hxkhan/max) on pkg.go.dev.

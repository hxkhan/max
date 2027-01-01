# Ahead-of-time compilation

Max can compile a module ahead of time to a **module image**, which a program loads and runs without the compiler. Such a program imports `github.com/hxkhan/max/rt` (and `github.com/hxkhan/max/wasi` if the module uses WASI) instead of `max`, and links none of the IR, the compiler or the assembler, and of the decoder's package only its type definitions. `TestRuntimeDependencies` checks that neither package depends on the IR, its generator, the compiler, the assemblers or the image builder, and `TestAOTHost` checks the symbols a host's binary links (see below).

## Workflow

Compile the module to an image, with the `max` command or `max.Engine.CompileImage`:

```bash
max compile app.wasm -o app.maximg
```

`-o` names the output; without it the image is written beside the input, with the extension `.maximg`. `-name` sets the module's name in the image; without it the name is the input's base name without its extension (`app`). The optimization switches of `max run` apply (see [cli.md](cli.md)).

`max compile` compiles for the architecture it runs on. To compile for the other one, use `max.NewEngineForArch(max.ArchARM64, cfg)` (or `max.ArchAMD64`) and `Engine.CompileImage`. An engine for another architecture than its host's compiles without guard pages, so such an image carries explicit bounds checks, as one compiled with `-no-guard-pages` does.

Then load the image with a runtime, typically embedded in the program at build time:

```go
import (
	_ "embed"

	"github.com/hxkhan/max/rt"
	"github.com/hxkhan/max/wasi"
)

//go:embed app.maximg
var appImage []byte

func main() {
	r := rt.New()
	if _, err := wasi.Register(r, wasi.StandardConfig()); err != nil { ... }
	mod, err := r.Load(appImage)
	if err != nil { ... }
	inst, err := mod.Instantiate()
	...
}
```

`rt.Runtime` has the runtime half of `max.Engine`'s API (host modules, `RegisterInstance`), and `max`'s types are aliases of `rt`'s, so host functions written for one work with the other.

## The example

[`examples/aot`](../examples/aot) is such a program: QuickJS with its image embedded. It is a module of its own, as a real host would be, whose `go:generate` line compiles the image with the Max it builds against; `jit/` is the same host compiling QuickJS at startup instead, for comparison:

```bash
cd examples/aot
go generate && go build
./aotexample -e "console.log(6 * 7)"
```

`go generate` writes `qjs.maximg`, which is not checked in, and `go build` names the binary after the example's module, `aotexample`. It prints `42`.

`TestAOTHost` (in `examples`) builds both, checks with `go tool nm` that the AOT binary links no symbol of the IR, irgen, the compiler, the assembler or imagebuild, and of `internal/wasm` only the value types' methods (none of the decoder), and checks that both print the same.

| QuickJS host, `console.log(1)` | JIT | AOT |
|---|---|---|
| Startup, Linux | 88 ms | 4 ms |
| Startup, Windows | 92 ms | 31 ms |
| Compiling vs loading the module, in process | 52 ms | 1 ms |
| Max's own code and data in the binary, Linux | 785 KB | 146 KB |
| Host binary, Windows | 6.06 MB | 6.67 MB |
| Host binary, Linux | 5.68 MB | 6.30 MB |
| QuickJS | read from the 1.57 MB module | 2.48 MB image, embedded in the binary |

Startup is the whole process, measured on a 12-core i5-13400F, Linux under WSL 2. Windows creates processes more slowly, which the AOT figure there is mostly made of.

The sizes are of amd64 binaries built with Go 1.27.2 and no build flags; Max's own code and data is the sum of the sizes `go tool nm -size` gives for the symbols of Max's packages. The image is 0.91 MB larger than the module, but the AOT host without its image is 1.86 MB smaller than the JIT host, so host and QuickJS together take 6.67 MB against 7.63 MB. That holds for an image with guard pages: one compiled with `-no-guard-pages` carries explicit bounds checks and is 3.66 MB for QuickJS, which makes the AOT host 0.22 MB larger than the JIT host and its module.

An image runs on Linux, macOS and Windows alike, whichever of them compiled it: the code depends on the architecture but not on the operating system, only the runtime's fault handlers do.

## What an image holds

[`internal/image`](../internal/image) defines it: the module's description (types, imports, exports, memories, globals, tables, data and element segments, start function), each function's name, signature, frame size and place in the code, and the code itself, laid out as the compiler lays out every module ([compiler.md](compiler.md#layout-and-placement)). The code is position-independent but for the values placement writes: on amd64 the entries of jump tables, which are absolute addresses (fixups; arm64's hold distances from the table and need none), and on both the runtime's numbers for host functions and signatures (patches). Loading copies the code into executable memory and writes those values; for QuickJS that is about 2 MB to copy and a few thousand values in place of a compile.

The encoding ([`encode.go`](../internal/image/encode.go)) is a 40-byte header and a payload. The header holds a magic number, the format version, the architecture, the Max ABI the code was compiled for, the CPU features it uses, whether it was compiled with guard pages, the payload's length, and a CRC-32C over everything else. The encoding is deterministic: the same module and options give the same bytes, however many workers compiled it.

## When an image does not load

`Load` refuses, with an error that says why:

- an image from another format version, or compiled by a different build of Max: the code depends on the exact layout of the runtime's state and trampolines, so `abi.Hash`, a hash of their sources, must match. Rebuild the image with the Max the program links: with a `go:generate` line like the example's, run `go generate` again after updating Max;
- an image for another architecture;
- an image whose code uses an instruction set extension the CPU lacks (see [compiler.md](compiler.md#cpu-features));
- an image compiled with guard pages where Max cannot install its fault handler. `max compile -no-guard-pages` builds images with explicit bounds checks, which run anywhere;
- a truncated or corrupt image.

## Trust

An image is native code. Loading one runs whatever it contains with the process's privileges: the WebAssembly sandbox holds only for code Max itself compiled, and the checksum guards against corruption, not against an attacker. Load only images built from your own sources, such as ones embedded at build time.

## Caching instead

A program that cannot compile its modules at build time gets most of the startup back from the module cache, which keeps these same images in a directory and loads them on later starts. See [cache.md](cache.md).

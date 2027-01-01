# Running JavaScript with QuickJS

This page runs a real program in Max from start to finish: [QuickJS](https://github.com/quickjs-ng/quickjs), a JavaScript engine written in C, compiled to WebAssembly for WASI. The repository has it as `examples/qjs.wasm`, 1.6 MB. The result is a Go program that evaluates JavaScript in a sandbox, with no cgo.

## From the command line

```bash
max run examples/qjs.wasm -- -e "console.log([1, 2, 3].map(x => x * 14).join(' '))"
```

It prints `14 28 42`. Everything after `--` goes to QuickJS, not to `max`.

## From Go

The program needs three things: an engine, the WASI host functions QuickJS imports, and an instance to run.

```go
package main

import (
	"bytes"
	"fmt"
	"log"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/wasi"
)

func main() {
	engine, err := max.NewEngine()
	if err != nil {
		log.Fatal(err)
	}
	defer engine.Close()

	// What the guest gets: its arguments, and a buffer for its output.
	var out bytes.Buffer
	ctx, err := wasi.Register(engine, wasi.DefaultConfig().
		WithArgs("qjs", "-e", `console.log([1, 2, 3].map(x => x * 14).join(" "))`).
		WithStdout(&out))
	if err != nil {
		log.Fatal(err)
	}
	defer ctx.Close()

	inst, err := engine.InstantiateFile("examples/qjs.wasm")
	if err != nil {
		log.Fatal(err)
	}
	defer inst.Close()

	code, err := wasi.Run(inst)
	fmt.Printf("exit %d, error %v, output %q\n", code, err, out.String())
	// exit 0, error <nil>, output "14 28 42\n"
}
```

`wasi.DefaultConfig()` gives the guest nothing at all: no files, no environment, no output. Each `With` call adds one thing. The JavaScript here can compute and print, and that is all it can do.

## Giving it files

A guest sees only the directories the host mounts. `WithDir` takes the path the guest will see, then the host directory behind it:

```go
cfg := wasi.DefaultConfig().
	WithArgs("qjs", "--std", "/work/main.js").
	WithDir("/work", scriptDir).
	WithStdout(&out)
```

With `main.js` in `scriptDir`:

```js
const f = std.open("/work/out.txt", "w");
f.puts("written by the guest\n");
f.close();
console.log("done");
```

the script runs, and `out.txt` appears in `scriptDir` on the host. A path that leaves `/work`, by `..` or through a symbolic link, is refused. `WithReadOnlyDir` mounts a directory the guest can read but not change, and `WithFS` mounts any `fs.FS`, such as files embedded in the Go binary.

## Stopping a script that does not stop

Untrusted JavaScript can loop forever. `Instance.Interrupt` ends the call from another goroutine:

```go
timer := time.AfterFunc(100*time.Millisecond, inst.Interrupt)
defer timer.Stop()

_, err = wasi.Run(inst)

var trap *max.TrapError
if errors.As(err, &trap) && trap.Code == max.TrapCodeInterrupted {
	fmt.Println("the script ran out of time")
}
```

With `while (true) {}` as the script, `wasi.Run` returns about 100 ms later. [Traps and interrupts](traps.md#stopping-a-call) has the details.

## Starting faster

Compiling QuickJS takes about 60 ms, every time the program starts. Two ways to avoid that:

- **The module cache.** Set `Config.CacheDir`, and the second start loads the compiled code from disk in about 2 ms. See [The module cache](../../docs/cache.md).
- **Ahead of time.** `max compile examples/qjs.wasm -o qjs.maximg` compiles at build time. The program embeds the image and loads it with package `rt`, and then contains no compiler at all. See [Images compiled ahead of time](../../docs/aot.md), and `examples/aot` in the repository for this same program built that way.

## What this shows

Nothing here is specific to QuickJS. Any program built for `wasm32-wasip1`, from C, C++, Rust, Go or Zig, runs the same way: register WASI with what the guest may have, instantiate, and call `wasi.Run`. [Running WASI programs](../../docs/wasi.md) covers the configuration in full.

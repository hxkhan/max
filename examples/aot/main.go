// Command aot runs QuickJS from a module image that was compiled ahead of time and
// embedded in the binary. It links Max's runtime (max/rt) and WASI, but none of the
// compiler: see docs/aot.md.
//
// Build it with
//
//	go generate && go build
//
// which names the binary after this module, and run JavaScript with, for example,
// aotexample -e "console.log(6 * 7)".
package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/hxkhan/max/rt"
	"github.com/hxkhan/max/wasi"
)

//go:generate go -C ../.. run ./cmd/max compile -o examples/aot/qjs.maximg examples/qjs.wasm

//go:embed qjs.maximg
var qjsImage []byte

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "aot:", err)
	}
	os.Exit(code)
}

func run(args []string) (int, error) {
	r := rt.New()
	defer r.Close()
	if _, err := wasi.Register(r, wasi.StandardConfig().WithArgs(append([]string{"qjs"}, args...)...)); err != nil {
		return 1, err
	}
	mod, err := r.Load(qjsImage)
	if err != nil {
		return 1, err
	}
	defer mod.Close()
	inst, err := mod.Instantiate()
	if err != nil {
		return 1, err
	}
	defer inst.Close()
	return wasi.Run(inst)
}

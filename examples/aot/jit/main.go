// Command jit runs QuickJS as the aot example does, but compiles it when it starts, as a
// host that links the compiler: the example's point of comparison.
//
//	jit ../../qjs.wasm -e "console.log(6 * 7)"
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/wasi"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "jit:", err)
	}
	os.Exit(code)
}

func run(args []string) (int, error) {
	if len(args) == 0 {
		return 2, errors.New("usage: jit <qjs.wasm> [QuickJS arguments]")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return 1, err
	}
	eng, err := max.NewEngine()
	if err != nil {
		return 1, err
	}
	defer eng.Close()
	if _, err := wasi.Register(eng, wasi.StandardConfig().WithArgs(append([]string{"qjs"}, args[1:]...)...)); err != nil {
		return 1, err
	}
	mod, err := eng.Compile(data)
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

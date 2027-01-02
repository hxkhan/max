package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/wasm"
)

func runIR(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("ir", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	filePath := fs.String("file", "", "path to .wasm file")
	funcName := fs.String("func", "", "filter by function name")
	raw := fs.Bool("raw", false, "dump raw instruction lines without basic block labels")
	noOpt := fs.Bool("no-opt", false, "disable all IR-level optimizations (inlining and recursive unrolling)")
	noInline := fs.Bool("no-inline", false, "disable leaf function inlining")
	noRecursiveInline := fs.Bool("no-recursive-inline", false, "disable recursive unrolling")
	noBulkLoops := fs.Bool("no-bulk-loops", false, "leave byte by byte fill and copy loops as they are")
	noSlotReuse := fs.Bool("no-slot-reuse", false, "disable virtual stack slot reuse and frame compression")
	noTrapSinking := fs.Bool("no-trap-sinking", false, "leave every unreachable where the module has it")

	if err := fs.Parse(flagsFirst(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printIRHelp(stdout)
			return nil
		}
		return err
	}

	target := *filePath
	filter := *funcName

	// Parse positional arguments: max ir <file.wasm> [func]
	posArgs := fs.Args()
	if target == "" && len(posArgs) > 0 {
		target = posArgs[0]
		posArgs = posArgs[1:]
	}
	if filter == "" && len(posArgs) > 0 {
		filter = posArgs[0]
	}

	if target == "" {
		printIRHelp(stderr)
		return fmt.Errorf(".wasm file path is required")
	}

	mod, err := wasm.DecodeFile(target)
	if err != nil {
		return fmt.Errorf("decoding module %q: %w", target, err)
	}

	var st ir.State
	st.Init()

	opts := irgen.Options{
		DisableInlining:          *noOpt || *noInline,
		DisableRecursiveInlining: *noOpt || *noRecursiveInline,
		DisableBulkLoops:         *noOpt || *noBulkLoops,
		DisableSlotReuse:         *noOpt || *noSlotReuse,
		DisableColdTrapSinking:   *noOpt || *noTrapSinking,
	}
	irMod, err := irgen.GenerateModule(&st, mod, opts)
	if err != nil {
		return fmt.Errorf("generating IR for %q: %w", target, err)
	}

	PrintModuleIR(stdout, target, irMod, filter, *raw, &st)
	return nil
}

// PrintModuleIR prints the formatted IR for all matching functions in irMod.
func PrintModuleIR(w io.Writer, filePath string, irMod *ir.Module, filter string, raw bool, st *ir.State) {
	fmt.Fprintf(w, "Module: %s (IR representation)\n", filePath)
	fmt.Fprintln(w, "--------------------------------------------------------------------------------")

	var matched int
	for i, fn := range irMod.Funcs {
		name := ""
		if fn.Out != nil && fn.Out.Name != "" {
			name = fn.Out.Name
		}
		if name == "" {
			name = fmt.Sprintf("func%d", i)
		}
		if filter != "" && !strings.EqualFold(name, filter) && strconv.Itoa(i) != filter {
			continue
		}
		matched++

		if matched > 1 {
			fmt.Fprintln(w)
		}

		if raw {
			fmt.Fprintf(w, "func $%s (%d instructions):\n", name, len(fn.Code))
			for j, inst := range fn.Code {
				fmt.Fprintf(w, "  [%2d] %s\n", j, inst.Format(st))
			}
		} else {
			fn.WriteTo(w, st)
		}
	}

	if matched == 0 {
		if filter != "" {
			fmt.Fprintf(w, "function %q not found in module\n", filter)
		} else {
			fmt.Fprintln(w, "  (no functions)")
		}
	}
}

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/hxkhan/max/internal/wasm"
)

func runInfo(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	filePath := fs.String("file", "", "path to .wasm file")
	if err := fs.Parse(flagsFirst(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printInfoHelp(stdout)
			return nil
		}
		return err
	}

	target := *filePath
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" {
		printInfoHelp(stderr)
		return fmt.Errorf(".wasm file path is required")
	}

	mod, err := wasm.DecodeFile(target)
	if err != nil {
		return fmt.Errorf("decoding module %q: %w", target, err)
	}

	PrintModuleInfo(stdout, target, mod)
	return nil
}

// PrintModuleInfo renders a structured, human-readable inspection of a WebAssembly module.
func PrintModuleInfo(w io.Writer, filePath string, mod *wasm.Module) {
	fmt.Fprintf(w, "Module: %s\n", filePath)
	fmt.Fprintln(w, "--------------------------------------------------------------------------------")

	printTypes(w, mod.Types)
	printFunctions(w, mod)
	printExports(w, mod)
	printImports(w, mod)
	printMemories(w, mod.Memories)
	printTables(w, mod.Tables)
	printGlobals(w, mod.Globals)
}

func printTypes(w io.Writer, types []wasm.FuncType) {
	fmt.Fprintf(w, "Types (%d):\n", len(types))
	if len(types) == 0 {
		fmt.Fprintln(w, "  (none)")
	} else {
		for i, ft := range types {
			fmt.Fprintf(w, "  [%d] %s\n", i, ft.String())
		}
	}
	fmt.Fprintln(w)
}

func printFunctions(w io.Writer, mod *wasm.Module) {
	fmt.Fprintf(w, "Functions (%d):\n", len(mod.Functions))
	if len(mod.Functions) == 0 {
		fmt.Fprintln(w, "  (none)")
	} else {
		maxSigLen := 0
		type meta struct {
			sig     string
			codeLen int
		}
		metas := make([]meta, len(mod.Functions))
		numImports := uint32(mod.NumImportedFuncs())

		for i := range mod.Functions {
			funcIdx := numImports + uint32(i)
			ft, err := mod.FunctionType(funcIdx)
			sig := "(unknown)"
			if err == nil {
				sig = ft.String()
			}
			codeLen := 0
			if i < len(mod.Codes) {
				codeLen = len(mod.Codes[i].Body)
			}
			if len(sig) > maxSigLen {
				maxSigLen = len(sig)
			}
			metas[i] = meta{sig: sig, codeLen: codeLen}
		}

		for i, m := range metas {
			padding := strings.Repeat(" ", maxSigLen-len(m.sig))
			fmt.Fprintf(w, "  [%d] func $%d: %s%s [code: %d bytes]\n", i, i, m.sig, padding, m.codeLen)
		}
	}
	fmt.Fprintln(w)
}

func printExports(w io.Writer, mod *wasm.Module) {
	fmt.Fprintf(w, "Exports (%d):\n", len(mod.Exports))
	if len(mod.Exports) == 0 {
		fmt.Fprintln(w, "  (none)")
	} else {
		for _, exp := range mod.Exports {
			switch exp.Kind {
			case wasm.ExternalKindFunc:
				ft, err := mod.FunctionType(exp.Index)
				sig := ""
				if err == nil {
					sig = " " + ft.String()
				}
				fmt.Fprintf(w, "  - %q -> func[%d]%s\n", exp.Name, exp.Index, sig)
			case wasm.ExternalKindMemory:
				fmt.Fprintf(w, "  - %q -> memory[%d]\n", exp.Name, exp.Index)
			case wasm.ExternalKindTable:
				fmt.Fprintf(w, "  - %q -> table[%d]\n", exp.Name, exp.Index)
			case wasm.ExternalKindGlobal:
				fmt.Fprintf(w, "  - %q -> global[%d]\n", exp.Name, exp.Index)
			default:
				fmt.Fprintf(w, "  - %q -> kind=%d[%d]\n", exp.Name, exp.Kind, exp.Index)
			}
		}
	}
	fmt.Fprintln(w)
}

func printImports(w io.Writer, mod *wasm.Module) {
	if len(mod.Imports) == 0 {
		fmt.Fprintf(w, "%-10s (none)\n", "Imports:")
		return
	}
	fmt.Fprintf(w, "Imports (%d):\n", len(mod.Imports))
	for _, imp := range mod.Imports {
		switch imp.Desc.Kind {
		case wasm.ExternalKindFunc:
			sig := "(unknown)"
			if int(imp.Desc.TypeIndex) < len(mod.Types) {
				sig = mod.Types[imp.Desc.TypeIndex].String()
			}
			fmt.Fprintf(w, "  - %q.%q -> func %s\n", imp.Module, imp.Name, sig)
		case wasm.ExternalKindMemory:
			fmt.Fprintf(w, "  - %q.%q -> memory (min: %d, max: %d)\n", imp.Module, imp.Name, imp.Desc.Memory.Min, imp.Desc.Memory.Max)
		case wasm.ExternalKindTable:
			fmt.Fprintf(w, "  - %q.%q -> table (min: %d, max: %d)\n", imp.Module, imp.Name, imp.Desc.Table.Min, imp.Desc.Table.Max)
		case wasm.ExternalKindGlobal:
			fmt.Fprintf(w, "  - %q.%q -> global %s (mutable: %v)\n", imp.Module, imp.Name, imp.Desc.Global.Type.String(), imp.Desc.Global.Mutable)
		}
	}
}

func printMemories(w io.Writer, memories []wasm.MemoryType) {
	if len(memories) == 0 {
		fmt.Fprintf(w, "%-10s (none)\n", "Memories:")
		return
	}
	fmt.Fprintf(w, "Memories (%d):\n", len(memories))
	for i, mem := range memories {
		if mem.Max > 0 {
			fmt.Fprintf(w, "  [%d] min: %d pages (%d KiB), max: %d pages (%d KiB)\n", i, mem.Min, mem.Min*64, mem.Max, mem.Max*64)
		} else {
			fmt.Fprintf(w, "  [%d] min: %d pages (%d KiB), max: unlimited\n", i, mem.Min, mem.Min*64)
		}
	}
}

func printTables(w io.Writer, tables []wasm.TableType) {
	if len(tables) == 0 {
		fmt.Fprintf(w, "%-10s (none)\n", "Tables:")
		return
	}
	fmt.Fprintf(w, "Tables (%d):\n", len(tables))
	for i, tbl := range tables {
		if tbl.Max > 0 {
			fmt.Fprintf(w, "  [%d] funcref (min: %d, max: %d)\n", i, tbl.Min, tbl.Max)
		} else {
			fmt.Fprintf(w, "  [%d] funcref (min: %d, max: unlimited)\n", i, tbl.Min)
		}
	}
}

func printGlobals(w io.Writer, globals []wasm.GlobalType) {
	if len(globals) == 0 {
		fmt.Fprintf(w, "%-10s (none)\n", "Globals:")
		return
	}
	fmt.Fprintf(w, "Globals (%d):\n", len(globals))
	for i, g := range globals {
		fmt.Fprintf(w, "  [%d] %s (mutable: %v, init: %d)\n", i, g.Type.String(), g.Mutable, g.Init)
	}
}

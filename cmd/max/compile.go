package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hxkhan/max"
)

func runCompile(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("compile", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	out := fs.String("o", "", "output image file (default: the input with the extension .maximg)")
	name := fs.String("name", "", "the module's name in the image (default: the input's base name, without extension)")
	config := configFlags(fs)

	// Flags may come before or after the file.
	var files []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				printCompileHelp(stdout)
				return nil
			}
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		files = append(files, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(files) != 1 {
		printCompileHelp(stderr)
		return fmt.Errorf("one .wasm file is required")
	}
	src := files[0]
	if *out == "" {
		*out = strings.TrimSuffix(src, filepath.Ext(src)) + ".maximg"
	}
	if *name == "" {
		*name = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	}

	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read wasm file: %w", err)
	}
	eng, err := max.NewEngineWithConfig(config())
	if err != nil {
		return err
	}
	defer eng.Close()
	img, err := eng.CompileImage(data, *name)
	if err != nil {
		return fmt.Errorf("compiling %q: %w", src, err)
	}
	if err := os.WriteFile(*out, img, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s: %d bytes\n", *out, len(img))
	return nil
}

func printCompileHelp(w io.Writer) {
	fmt.Fprintln(w, "Command: max compile")
	fmt.Fprintln(w, "Compiles a WebAssembly module ahead of time to a module image, which rt.Runtime.Load")
	fmt.Fprintln(w, "runs in a program that has no compiler (see docs/aot.md). The image runs only with the")
	fmt.Fprintln(w, "build of Max that compiled it, and only on CPUs with the instruction set extensions its")
	fmt.Fprintln(w, "code uses. Unless compiled with -no-guard-pages, it needs guard pages, which Max supports")
	fmt.Fprintln(w, "on Linux, macOS and Windows.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  max compile <file.wasm> [-o <file.maximg>] [-name <name>] [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintf(w, "  %-26s%s\n", "-o <file>", "Output image file (default: <file>.maximg)")
	fmt.Fprintf(w, "  %-26s%s\n", "-name <name>", "Module name in the image (default: the file's base name)")
	printSwitchHelp(w, "Disable all optimizations")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  max compile qjs.wasm")
	fmt.Fprintln(w, "  max compile qjs.wasm -o assets/qjs.maximg -no-guard-pages")
}

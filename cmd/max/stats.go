package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/enginecfg"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/wasm"
)

func runStats(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	filePath := fs.String("file", "", "path to .wasm file")
	archStr := fs.String("arch", "", "target architecture (amd64 or arm64; default: this machine's)")
	config := configFlags(fs)

	if err := fs.Parse(flagsFirst(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printStatsHelp(stdout)
			return nil
		}
		return err
	}

	target := *filePath
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}

	if target == "" {
		printStatsHelp(stderr)
		return fmt.Errorf(".wasm file path is required")
	}

	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("stat %q: %w", target, err)
	}

	mod, err := wasm.DecodeFile(target)
	if err != nil {
		return fmt.Errorf("decoding module %q: %w", target, err)
	}

	targetArch := max.HostArch()
	if *archStr != "" {
		if targetArch, err = max.ArchFromString(*archStr); err != nil {
			return fmt.Errorf("invalid target arch %q: %w", *archStr, err)
		}
	}

	// As an engine compiles (see enginecfg): the sizes are those of the code that runs.
	irOpts, compOpts, guardPages, err := enginecfg.Options(config())
	if err != nil {
		return err
	}

	backend, err := compiler.NewBackend(targetArch)
	if err != nil {
		return fmt.Errorf("backend for %s: %w", targetArch, err)
	}
	comp := compiler.New(backend)
	comp.Options = compOpts
	comp.Options.GuardPages = guardPages && targetArch == max.HostArch()
	var st ir.State
	ctx := compiler.Context{State: &st}

	// Benchmark JIT compilation time accurately with a brief sample
	const iters = 50
	start := time.Now()
	var toCompile *ir.Module
	for i := 0; i < iters; i++ {
		if toCompile != nil && toCompile.Out != nil && len(toCompile.Out.CodeMemory) > 0 {
			_ = platform.FreeCode(toCompile.Out.CodeMemory)
			toCompile.Out.CodeMemory = nil
		}
		st.Init()
		toCompile, err = irgen.GenerateModule(&st, mod, irOpts)
		if err != nil {
			return fmt.Errorf("irgen: %w", err)
		}
		if err := comp.Compile(ctx, []*ir.Module{toCompile}); err != nil {
			return fmt.Errorf("compile: %w", err)
		}
	}
	compileDuration := time.Since(start) / iters

	PrintModuleStats(stdout, target, info.Size(), mod, toCompile, targetArch, compileDuration)
	return nil
}

// PrintModuleStats prints a report of the compiled code: sizes, timings and instruction categories.
func PrintModuleStats(w io.Writer, filePath string, fileSize int64, binMod *wasm.Module, irMod *ir.Module, arch max.Arch, compileDuration time.Duration) {
	fmt.Fprintf(w, "Module: %s\n", filePath)
	fmt.Fprintf(w, "File Size: %d bytes\n", fileSize)
	fmt.Fprintln(w, "--------------------------------------------------------------------------------")

	var totalWasmBytes int
	for _, c := range binMod.Codes {
		totalWasmBytes += len(c.Body)
	}

	var totalIrInsts int
	var totalNativeBytes int
	instCategories := make(map[string]int)

	type funcStat struct {
		name        string
		wasmBytes   int
		irInsts     int
		nativeBytes int
		ratio       float64
		slots       int
	}

	var funcStats []funcStat

	// irMod.Funcs starts with the imported functions, which have no code; binMod.Codes
	// holds the defined ones only.
	numImported := binMod.NumImportedFuncs()
	for i, fn := range irMod.Funcs {
		if i < numImported {
			continue
		}
		name := fmt.Sprintf("func$%d", i)
		if fn.Out != nil && fn.Out.Name != "" {
			name = fn.Out.Name
		}

		wasmLen := 0
		if i-numImported < len(binMod.Codes) {
			wasmLen = len(binMod.Codes[i-numImported].Body)
		}

		irLen := len(fn.Code)
		totalIrInsts += irLen

		nativeLen := 0
		slots := 0
		if fn.Out != nil {
			nativeLen = len(fn.Out.Code)
			slots = fn.Out.TotalFrameSlots()
		}
		totalNativeBytes += nativeLen

		ratio := 0.0
		if wasmLen > 0 {
			ratio = float64(nativeLen) / float64(wasmLen)
		}

		funcStats = append(funcStats, funcStat{
			name:        name,
			wasmBytes:   wasmLen,
			irInsts:     irLen,
			nativeBytes: nativeLen,
			ratio:       ratio,
			slots:       slots,
		})

		for _, inst := range fn.Code {
			cat := categorizeInst(inst.Kind)
			instCategories[cat]++
		}
	}

	overallRatio := 0.0
	if totalWasmBytes > 0 {
		overallRatio = float64(totalNativeBytes) / float64(totalWasmBytes)
	}

	perFuncDuration := time.Duration(0)
	if len(irMod.Funcs) > 0 {
		perFuncDuration = compileDuration / time.Duration(len(irMod.Funcs))
	}

	fmt.Fprintln(w, "Compilation Summary:")
	fmt.Fprintf(w, "  Functions:                   %d (%d imported)\n", len(irMod.Funcs), numImported)
	fmt.Fprintf(w, "  Wasm Bytecode:               %d bytes\n", totalWasmBytes)
	fmt.Fprintf(w, "  IR Instructions:             %d\n", totalIrInsts)
	fmt.Fprintf(w, "  %-28s %d bytes\n", fmt.Sprintf("Native Code (%s):", arch), totalNativeBytes)
	fmt.Fprintf(w, "  Code Expansion Ratio:        %.2fx\n", overallRatio)
	fmt.Fprintf(w, "  JIT Compilation Time:        %v (~%v/func)\n", compileDuration.Round(100*time.Nanosecond), perFuncDuration.Round(100*time.Nanosecond))
	fmt.Fprintln(w)

	fmt.Fprintln(w, "Instruction Category Breakdown:")
	categories := []string{
		"Arithmetic / ALU",
		"Bitwise & Shifts",
		"Comparisons & Sets",
		"Control Flow (Jumps)",
		"Register Moves / Loads",
		"Calls & Returns",
		"Memory Operations",
		"Other / Conversions",
	}

	for _, cat := range categories {
		count := instCategories[cat]
		pct := 0.0
		if totalIrInsts > 0 {
			pct = (float64(count) / float64(totalIrInsts)) * 100.0
		}
		fmt.Fprintf(w, "  %-28s %3d (%5.1f%%)\n", cat+":", count, pct)
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "Function Breakdown:")
	fmt.Fprintf(w, "  %-16s %10s %10s %12s %11s %7s\n", "NAME", "WASM BYTES", "IR INSTS", "NATIVE BYTES", "EXPANSION", "SLOTS")
	for _, fs := range funcStats {
		fmt.Fprintf(w, "  %-16s %10d %10d %12d %10.2fx %7d\n",
			fs.name, fs.wasmBytes, fs.irInsts, fs.nativeBytes, fs.ratio, fs.slots)
	}
}

func categorizeInst(k ir.InstKind) string {
	switch k {
	case ir.InstI32Add, ir.InstI64Add, ir.InstI32Sub, ir.InstI64Sub,
		ir.InstI32Mul, ir.InstI64Mul, ir.InstI32DivS, ir.InstI32DivU,
		ir.InstI64DivS, ir.InstI64DivU, ir.InstI32RemS, ir.InstI32RemU,
		ir.InstI64RemS, ir.InstI64RemU, ir.InstI32Neg, ir.InstI64Neg,
		ir.InstF32Add, ir.InstF64Add, ir.InstF32Sub, ir.InstF64Sub,
		ir.InstF32Mul, ir.InstF64Mul, ir.InstF32Div, ir.InstF64Div,
		ir.InstF32Neg, ir.InstF64Neg, ir.InstF32Abs, ir.InstF64Abs,
		ir.InstF32Sqrt, ir.InstF64Sqrt, ir.InstF32Min, ir.InstF64Min,
		ir.InstF32Max, ir.InstF64Max:
		return "Arithmetic / ALU"

	case ir.InstI32And, ir.InstI64And, ir.InstI32Or, ir.InstI64Or,
		ir.InstI32Xor, ir.InstI64Xor, ir.InstI32Shl, ir.InstI64Shl,
		ir.InstI32ShrS, ir.InstI64ShrS, ir.InstI32ShrU, ir.InstI64ShrU,
		ir.InstI32Rotl, ir.InstI64Rotl, ir.InstI32Rotr, ir.InstI64Rotr,
		ir.InstI32Clz, ir.InstI64Clz, ir.InstI32Ctz, ir.InstI64Ctz,
		ir.InstI32Popcnt, ir.InstI64Popcnt:
		return "Bitwise & Shifts"

	case ir.InstF32Eq, ir.InstF32Ne, ir.InstF32Lt, ir.InstF32Gt, ir.InstF32Le, ir.InstF32Ge,
		ir.InstF64Eq, ir.InstF64Ne, ir.InstF64Lt, ir.InstF64Gt, ir.InstF64Le, ir.InstF64Ge,
		ir.InstSetEq, ir.InstSetNe, ir.InstSetLtS, ir.InstSetGtS,
		ir.InstSetLeS, ir.InstSetGeS, ir.InstSetLtU, ir.InstSetGtU,
		ir.InstSetLeU, ir.InstSetGeU:
		return "Comparisons & Sets"

	case ir.InstJump, ir.InstJumpEqual, ir.InstJumpNotEqual,
		ir.InstJumpGtEq, ir.InstJumpGt, ir.InstJumpLt, ir.InstJumpLtEq,
		ir.InstJumpAbove, ir.InstJumpAboveEq, ir.InstJumpBelow, ir.InstJumpBelowEq:
		return "Control Flow (Jumps)"

	case ir.InstI32Mov, ir.InstI64Mov:
		return "Register Moves / Loads"

	case ir.InstCallStatic, ir.InstCallHost, ir.InstCallIndirect,
		ir.InstRet, ir.InstI32Ret, ir.InstI64Ret, ir.InstF32Ret, ir.InstF64Ret:
		return "Calls & Returns"

	case ir.InstI32Load, ir.InstI64Load, ir.InstF32Load, ir.InstF64Load,
		ir.InstI32Load8S, ir.InstI32Load8U, ir.InstI32Load16S, ir.InstI32Load16U,
		ir.InstI64Load8S, ir.InstI64Load8U, ir.InstI64Load16S, ir.InstI64Load16U,
		ir.InstI64Load32S, ir.InstI64Load32U,
		ir.InstI32Store, ir.InstI64Store, ir.InstF32Store, ir.InstF64Store,
		ir.InstI32Store8, ir.InstI32Store16, ir.InstI64Store8, ir.InstI64Store16, ir.InstI64Store32,
		ir.InstMemorySize, ir.InstMemoryGrow, ir.InstMemoryCopy, ir.InstMemoryFill,
		ir.InstTryMemoryCopy, ir.InstTryMemoryFill, ir.InstMemoryInit, ir.InstDataDrop:
		return "Memory Operations"

	default:
		return "Other / Conversions"
	}
}

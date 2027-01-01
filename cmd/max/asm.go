package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unsafe"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/enginecfg"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/wasm"

	"golang.org/x/arch/x86/x86asm"
)

func runAsm(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("asm", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	filePath := fs.String("file", "", "path to .wasm file")
	funcName := fs.String("func", "", "filter by function name or index")
	archStr := fs.String("arch", "amd64", "target architecture (amd64)")
	syntax := fs.String("syntax", "intel", "disassembly syntax (intel or gnu)")
	noBytes := fs.Bool("no-bytes", false, "hide raw hex machine code bytes")
	noIR := fs.Bool("no-ir", false, "hide interleaved IR instruction comments")
	noLegend := fs.Bool("no-legend", false, "hide register allocation summary banner")

	config := configFlags(fs)

	combinedArgs := flagsFirst(fs, args)

	if err := fs.Parse(combinedArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printAsmHelp(stdout)
			return nil
		}
		return err
	}

	targetFile := *filePath
	targetFunc := *funcName
	remaining := fs.Args()

	if targetFile == "" && len(remaining) > 0 {
		targetFile = remaining[0]
		remaining = remaining[1:]
	}
	if targetFunc == "" && len(remaining) > 0 {
		targetFunc = remaining[0]
	}

	if targetFile == "" {
		printAsmHelp(stderr)
		return fmt.Errorf(".wasm file path is required")
	}

	cfg := config()
	cfg.GenerateDisasm = true

	targetArch, err := max.ArchFromString(*archStr)
	if err != nil {
		return fmt.Errorf("invalid target arch %q: %w", *archStr, err)
	}
	if targetArch != max.ArchAMD64 {
		return fmt.Errorf("disassembly currently only supported for amd64, got %v", targetArch)
	}

	binMod, err := wasm.DecodeFile(targetFile)
	if err != nil {
		return fmt.Errorf("decode %q: %w", targetFile, err)
	}

	var st ir.State
	st.Init()

	// As an engine compiles (see enginecfg): asm shows the code that runs.
	irOpts, compOpts, guardPages, err := enginecfg.Options(cfg)
	if err != nil {
		return err
	}
	irMod, err := irgen.GenerateModule(&st, binMod, irOpts)
	if err != nil {
		return fmt.Errorf("irgen %q: %w", targetFile, err)
	}

	backend, err := compiler.NewBackend(targetArch)
	if err != nil {
		return fmt.Errorf("backend for %s: %w", targetArch, err)
	}
	comp := compiler.New(backend)
	comp.Options = compOpts
	comp.Options.GenerateDisasm = true
	comp.Options.GuardPages = guardPages
	ctx := compiler.Context{State: &st}
	if err := comp.Compile(ctx, []*ir.Module{irMod}); err != nil {
		return fmt.Errorf("compile %q: %w", targetFile, err)
	}
	defer func() {
		if irMod.Out != nil && len(irMod.Out.CodeMemory) > 0 {
			_ = platform.FreeCode(irMod.Out.CodeMemory)
		}
	}()

	compiled := irMod.Out
	if compiled == nil || len(compiled.Funcs) == 0 {
		return fmt.Errorf("no compiled functions found in %q", targetFile)
	}

	PrintModuleDisassembly(stdout, targetFile, compiled, targetFunc, *syntax, *noBytes, *noIR, *noLegend)
	return nil
}

// PrintModuleDisassembly prints the disassembled machine code for matching functions in compiled.
func PrintModuleDisassembly(w io.Writer, filePath string, mod *ir.CompiledModule, filter, syntax string, noBytes, noIR, noLegend bool) {
	fmt.Fprintf(w, "Module: %s (x86-64 Machine Code Disassembly)\n", filePath)
	fmt.Fprintln(w, "--------------------------------------------------------------------------------")

	matched := 0
	for i, fn := range mod.Funcs {
		name := fn.Name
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

		PrintFunctionDisassembly(w, i, fn, syntax, noBytes, noIR, noLegend)
	}

	if matched == 0 && filter != "" {
		fmt.Fprintf(w, "no functions matched filter %q\n", filter)
	}
}

// PrintFunctionDisassembly disassembles and formats a single compiled function.
func PrintFunctionDisassembly(w io.Writer, index int, fn ir.CompiledFunc, syntax string, noBytes, noIR, noLegend bool) {
	name := fn.Name
	if name == "" {
		name = fmt.Sprintf("func%d", index)
	}

	// Function signature header
	params := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		params[i] = p.String()
	}
	results := make([]string, len(fn.Results))
	for i, r := range fn.Results {
		results[i] = r.String()
	}

	resStr := ""
	if len(results) > 0 {
		resStr = " -> (" + strings.Join(results, ", ") + ")"
	}
	fmt.Fprintf(w, "func $%s(%s)%s  [frame slots: %d, code size: %d bytes]\n",
		name, strings.Join(params, ", "), resStr, fn.TotalFrameSlots(), len(fn.Code))

	if len(fn.Code) == 0 {
		fmt.Fprintln(w, "    (empty / imported function, no native machine code)")
		return
	}

	info := fn.DisasmInfo

	// Register Allocation Legend Banner
	if !noLegend && info != nil {
		fmt.Fprintln(w, "  Register Allocation & Frame:")
		if len(info.PromotedRegs) > 0 {
			for _, p := range info.PromotedRegs {
				savedType := "callee-saved"
				if p.IsCallerSaved {
					savedType = "caller-saved"
				}
				regType := "int"
				if p.IsFloat {
					regType = "float"
				}
				fmt.Fprintf(w, "    vreg r%-2d -> %-5s (%-12s %s, live: %d..%d)\n",
					p.VReg, p.PhysReg, savedType, regType, p.FirstDef, p.LastUse)
			}
		} else {
			fmt.Fprintln(w, "    Promoted: None (all variables reside on virtual stack)")
		}
		frameBytes := fn.TotalFrameSlots() * 16
		fmt.Fprintf(w, "    Virtual Stack Frame: %d bytes (%d slots at [%%RSI])\n", frameBytes, fn.TotalFrameSlots())
	}

	// Index IR instructions by their compiled start machine code offset
	irByOffset := make(map[int32][]ir.IRInstInfo)
	if info != nil {
		for _, instInfo := range info.IRInsts {
			if instInfo.Offset >= 0 {
				irByOffset[instInfo.Offset] = append(irByOffset[instInfo.Offset], instInfo)
			}
		}
	}

	jumpTables := make(map[int32]int)
	if info != nil {
		for _, jt := range info.JumpTables {
			jumpTables[jt.Offset] = jt.Entries
		}
	}

	// Disassemble Machine Code
	pc := 0
	for pc < len(fn.Code) {
		// Emit interleaved IR annotations
		if !noIR && info != nil {
			if pc == int(info.PrologueEnd) && pc > 0 && info.PrologueEnd < info.EpilogueOff {
				fmt.Fprintln(w, "  ; [prologue end / function body]")
			}
			if pc == int(info.EpilogueOff) && pc > 0 {
				fmt.Fprintln(w, "  ; [epilogue]")
			}
			if instList, ok := irByOffset[int32(pc)]; ok {
				for _, instInfo := range instList {
					if instInfo.IsTarget {
						fmt.Fprintf(w, "  .L%d:\n", instInfo.Index)
					}
					fmt.Fprintf(w, "  ; [%2d] %s\n", instInfo.Index, instInfo.Text)
				}
			}
		}

		// Jump tables are data: print their entries relative to the function start,
		// which (unlike the absolute addresses) is stable across runs.
		if n, ok := jumpTables[int32(pc)]; ok {
			base := uint64(uintptr(unsafe.Pointer(&fn.Code[0])))
			for e := 0; e < n && pc+8 <= len(fn.Code); e++ {
				v := binary.LittleEndian.Uint64(fn.Code[pc:])
				target := fmt.Sprintf("0x%x", v)
				if v >= base && v < base+uint64(len(fn.Code)) {
					target = fmt.Sprintf("func+0x%04x", v-base)
				}
				if noBytes {
					fmt.Fprintf(w, "    0x%04x:  .quad %s\n", pc, target)
				} else {
					fmt.Fprintf(w, "    0x%04x:  %-20s  .quad %s\n", pc, fmt.Sprintf("% x", fn.Code[pc:pc+8]), target)
				}
				pc += 8
			}
			continue
		}

		inst, err := x86asm.Decode(fn.Code[pc:], 64)
		if err != nil {
			raw := fn.Code[pc]
			if noBytes {
				fmt.Fprintf(w, "    0x%04x:  .byte 0x%02x\n", pc, raw)
			} else {
				fmt.Fprintf(w, "    0x%04x:  %-20s  .byte 0x%02x\n", pc, fmt.Sprintf("%02x", raw), raw)
			}
			pc++
			continue
		}

		var hexBuf strings.Builder
		for bIdx := 0; bIdx < inst.Len; bIdx++ {
			if bIdx > 0 {
				hexBuf.WriteByte(' ')
			}
			fmt.Fprintf(&hexBuf, "%02x", fn.Code[pc+bIdx])
		}

		var text string
		if strings.EqualFold(syntax, "gnu") || strings.EqualFold(syntax, "att") {
			text = x86asm.GNUSyntax(inst, uint64(pc), nil)
		} else {
			text = x86asm.IntelSyntax(inst, uint64(pc), nil)
		}

		if noBytes {
			fmt.Fprintf(w, "    0x%04x:  %s\n", pc, text)
		} else {
			fmt.Fprintf(w, "    0x%04x:  %-20s  %s\n", pc, hexBuf.String(), text)
		}

		pc += inst.Len
	}
}

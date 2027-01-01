package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/wasi"
)

type stringList []string

func (s *stringList) String() string       { return strings.Join(*s, ",") }
func (s *stringList) Set(val string) error { *s = append(*s, val); return nil }

func runExec(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	filePath := fs.String("file", "", "path to .wasm file")
	funcName := fs.String("func", "", "exported function to run")
	timeFlag := fs.Bool("time", false, "measure and display execution time")
	cacheDir := fs.String("cache", "", "directory to keep compiled modules in between runs")

	var dirs, envs stringList
	fs.Var(&dirs, "dir", "mount host directory into WASI sandbox (hostPath or guestPath:hostPath)")
	fs.Var(&envs, "env", "pass environment variable to WASI guest (KEY=VALUE)")

	config := configFlags(fs)

	combinedArgs := flagsFirst(fs, args)

	if err := fs.Parse(combinedArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printRunHelp(stdout)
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

	if targetFile == "" {
		printRunHelp(stderr)
		return fmt.Errorf(".wasm file path is required")
	}

	cfg := config()
	cfg.CacheDir = *cacheDir

	engine, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		return fmt.Errorf("creating engine: %w", err)
	}
	defer engine.Close()

	// Configure and register WASI Preview 1 host environment
	wasiCfg := wasi.StandardConfig().
		WithStdout(stdout).
		WithStderr(stderr).
		WithStdin(os.Stdin)

	// WASI argv starts with target wasm file, followed by CLI arguments
	wasiArgs := append([]string{targetFile}, remaining...)
	wasiCfg = wasiCfg.WithArgs(wasiArgs...)

	for _, e := range envs {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			wasiCfg = wasiCfg.WithEnv(parts[0], parts[1])
		} else {
			wasiCfg = wasiCfg.WithEnv(parts[0], "")
		}
	}

	for _, d := range dirs {
		wasiCfg = wasiCfg.WithDir(parseDirMount(d))
	}

	wasiCtx, err := wasi.Register(engine, wasiCfg)
	if err != nil {
		return fmt.Errorf("registering wasi: %w", err)
	}
	defer wasiCtx.Close()

	inst, err := engine.InstantiateFile(targetFile)
	if err != nil {
		return fmt.Errorf("instantiating module %q: %w", targetFile, err)
	}
	defer inst.Close()

	// The entry point: the function -func names; else _start, if the module exports it,
	// and then every argument is the program's; else the function the first argument
	// names.
	if targetFunc == "" {
		if inst.Func("_start") != nil {
			targetFunc = "_start"
		} else if len(remaining) > 0 {
			targetFunc = remaining[0]
			remaining = remaining[1:]
		}
	}

	if targetFunc == "" {
		printRunHelp(stderr)
		return fmt.Errorf("exported function name or WASI \"_start\" entry point required")
	}

	fn := inst.Func(targetFunc)
	if fn == nil {
		return fmt.Errorf("function %q not found in module exports", targetFunc)
	}

	// If running WASI command entry point "_start"
	if targetFunc == "_start" {
		start := time.Now()
		code, err := wasi.Run(inst)
		elapsed := time.Since(start)

		if *timeFlag {
			fmt.Fprintf(stdout, "Execution time: %v\n", elapsed)
		}

		if err != nil && code != 0 {
			if code == -1 {
				return err
			}
			return exitStatus(code)
		}
		return err
	}

	sig := fn.Signature()
	callArgs := make([]uint64, len(remaining))
	for i, argStr := range remaining {
		var pType max.ValType = max.ValTypeI64
		if i < len(sig.Params) {
			pType = sig.Params[i]
		}
		switch pType {
		case max.ValTypeF32:
			f, err := strconv.ParseFloat(argStr, 32)
			if err != nil {
				return fmt.Errorf("parsing float32 argument %d (%q): %w", i, argStr, err)
			}
			callArgs[i] = max.EncodeF32(float32(f))
		case max.ValTypeF64:
			f, err := strconv.ParseFloat(argStr, 64)
			if err != nil {
				return fmt.Errorf("parsing float64 argument %d (%q): %w", i, argStr, err)
			}
			callArgs[i] = max.EncodeF64(f)
		case max.ValTypeI32:
			v, err := strconv.ParseInt(argStr, 10, 32)
			if err != nil {
				u, uerr := strconv.ParseUint(argStr, 10, 32)
				if uerr != nil {
					return fmt.Errorf("parsing i32 argument %d (%q): %w", i, argStr, err)
				}
				callArgs[i] = max.EncodeU32(uint32(u))
			} else {
				callArgs[i] = max.EncodeI32(int32(v))
			}
		default:
			v, err := strconv.ParseInt(argStr, 10, 64)
			if err != nil {
				u, uerr := strconv.ParseUint(argStr, 10, 64)
				if uerr != nil {
					return fmt.Errorf("parsing argument %d (%q): %w", i, argStr, err)
				}
				callArgs[i] = u
			} else {
				callArgs[i] = max.EncodeI64(v)
			}
		}
	}

	start := time.Now()
	result, err := fn.Call(callArgs...)
	elapsed := time.Since(start)

	if err != nil {
		if wasi.IsCleanExit(err) {
			return nil
		}
		if code, ok := wasi.ExitCode(err); ok {
			return exitStatus(code)
		}
		return fmt.Errorf("execution error: %w", err)
	}

	// One line per result.
	for i, t := range sig.Results {
		if i > 0 {
			result = fn.Result(i)
		}
		switch t {
		case max.ValTypeF32:
			fmt.Fprintf(stdout, "%g\n", max.DecodeF32(result))
		case max.ValTypeF64:
			fmt.Fprintf(stdout, "%g\n", max.DecodeF64(result))
		case max.ValTypeI32:
			fmt.Fprintf(stdout, "%d\n", max.DecodeI32(result))
		default:
			fmt.Fprintf(stdout, "%d\n", max.DecodeI64(result))
		}
	}
	if *timeFlag {
		fmt.Fprintf(stdout, "Execution time: %v\n", elapsed)
	}
	return nil
}

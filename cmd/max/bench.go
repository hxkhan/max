package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

// isFlag returns true if arg represents a CLI flag (e.g. -n, --file),
// distinguishing flags from negative numbers (e.g. -5, -42).
func isFlag(arg string) bool {
	if !strings.HasPrefix(arg, "-") {
		return false
	}
	if len(arg) == 1 {
		return false
	}
	if arg[1] >= '0' && arg[1] <= '9' {
		return false
	}
	return true
}

// formatIntWithCommas formats an integer with thousands separator commas.
func formatIntWithCommas(n int64) string {
	in := strconv.FormatInt(n, 10)
	var out []byte
	for i, c := range in {
		if i > 0 && (len(in)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(c))
	}
	return string(out)
}

// roundToSigFigs rounds a positive integer to the specified number of significant figures.
func roundToSigFigs(val int64, sigFigs int) int64 {
	if val <= 0 || sigFigs <= 0 {
		return val
	}
	digits := int(math.Log10(float64(val))) + 1
	if digits <= sigFigs {
		return val
	}
	factor := math.Pow10(digits - sigFigs)
	rounded := math.Round(float64(val)/factor) * factor
	return int64(rounded)
}

// roundIterations rounds n to the nearest 1, 2, or 5 * 10^k progression step.
func roundIterations(n int64) int64 {
	if n <= 1 {
		return 1
	}
	base := int64(1)
	for {
		if n <= base {
			return base
		}
		if n <= 2*base {
			if n-base < 2*base-n {
				return base
			}
			return 2 * base
		}
		if n <= 5*base {
			if n-2*base < 5*base-n {
				return 2 * base
			}
			return 5 * base
		}
		if n <= 10*base {
			if n-5*base < 10*base-n {
				return 5 * base
			}
			return 10 * base
		}
		if base > math.MaxInt64/10 {
			return base
		}
		base *= 10
	}
}

// formatSpeed formats operation speed using adaptive human-readable duration units
// (ns/op, µs/op, ms/op, s/op) and estimated ops/sec. If raw is true, speed is always
// formatted in nanoseconds.
func formatSpeed(nsPerOp float64, raw bool) string {
	var speedStr string
	if raw {
		if nsPerOp < 100.0 {
			speedStr = fmt.Sprintf("%.2f ns/op", nsPerOp)
		} else {
			speedStr = fmt.Sprintf("%.1f ns/op", nsPerOp)
		}
	} else {
		switch {
		case nsPerOp < 1.0:
			speedStr = fmt.Sprintf("%.2f ns/op", nsPerOp)
		case nsPerOp < 10.0:
			speedStr = fmt.Sprintf("%.2f ns/op", nsPerOp)
		case nsPerOp < 1000.0:
			speedStr = fmt.Sprintf("%.1f ns/op", nsPerOp)
		case nsPerOp < 1000000.0: // 1 µs - 1 ms
			us := nsPerOp / 1000.0
			if us < 100.0 {
				speedStr = fmt.Sprintf("%.2f µs/op", us)
			} else {
				speedStr = fmt.Sprintf("%.1f µs/op", us)
			}
		case nsPerOp < 1000000000.0: // 1 ms - 1 s
			ms := nsPerOp / 1000000.0
			if ms < 100.0 {
				speedStr = fmt.Sprintf("%.2f ms/op", ms)
			} else {
				speedStr = fmt.Sprintf("%.1f ms/op", ms)
			}
		default: // >= 1 s
			s := nsPerOp / 1000000000.0
			speedStr = fmt.Sprintf("%.2f s/op", s)
		}
	}

	if nsPerOp > 0 {
		rawOpsSec := 1e9 / nsPerOp
		var opsStr string
		if rawOpsSec >= 10 {
			rounded := roundToSigFigs(int64(rawOpsSec), 3)
			opsStr = formatIntWithCommas(rounded)
		} else if rawOpsSec >= 1 {
			opsStr = fmt.Sprintf("%d", int64(rawOpsSec))
		} else {
			opsStr = fmt.Sprintf("%.2f", rawOpsSec)
		}
		return fmt.Sprintf("%s  (~%s ops/sec)", speedStr, opsStr)
	}
	return speedStr
}

// formatCompileTime formats duration into a clean human-readable representation.
func formatCompileTime(d time.Duration) string {
	if d < time.Millisecond {
		us := d.Microseconds()
		if us == 0 {
			return fmt.Sprintf("%d ns", d.Nanoseconds())
		}
		return fmt.Sprintf("%d µs", us)
	}
	if d < time.Second {
		ms := float64(d.Microseconds()) / 1000.0
		if ms < 10 {
			return fmt.Sprintf("%.1f ms", ms)
		}
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

// callDispatch invokes fn with the appropriate arity helper to avoid slice overhead.
func callDispatch(fn *max.Func, args []uint64) (uint64, error) {
	switch len(args) {
	case 0:
		return fn.Call0()
	case 1:
		return fn.Call1(args[0])
	case 2:
		return fn.Call2(args[0], args[1])
	default:
		return fn.Call(args...)
	}
}

func runBench(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	filePath := fs.String("file", "", "path to .wasm file")
	funcName := fs.String("func", "", "exported function to benchmark")
	nFlag := fs.Int64("n", 0, "exact number of iterations to run (overrides adaptive auto-tuning)")
	durationFlag := fs.Duration("duration", time.Second, "target duration for benchmark loop")
	dFlag := fs.Duration("d", 0, "short alias for -duration")
	warmupFlag := fs.Int64("warmup", 5000, "warmup iterations before timing")
	rawFlag := fs.Bool("raw", false, "display speed in raw nanoseconds without adaptive unit scaling")

	config := configFlags(fs)

	combinedArgs := flagsFirst(fs, args)

	if err := fs.Parse(combinedArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printBenchHelp(stdout)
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
		remaining = remaining[1:]
	}

	if targetFile == "" || targetFunc == "" {
		printBenchHelp(stderr)
		return fmt.Errorf("file and function name are required (usage: max bench <file.wasm> <func> [args...])")
	}

	cfg := config()

	eng, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		return fmt.Errorf("creating engine: %w", err)
	}
	defer eng.Close()

	binMod, err := wasm.DecodeFile(targetFile)
	if err != nil {
		return fmt.Errorf("decoding %q: %w", targetFile, err)
	}

	// Auto-register dummy stubs for any imported host functions so any module compiles
	for _, imp := range binMod.ImportedFuncs() {
		var sig max.FuncType
		if int(imp.Desc.TypeIndex) < len(binMod.Types) {
			sig = binMod.Types[imp.Desc.TypeIndex]
		}
		eng.NewHostModule(imp.Module).
			ExportFunc(imp.Name, sig.Params, sig.Results, func(c *max.Caller, args []uint64) uint64 {
				var sum uint64
				for _, a := range args {
					sum += a
				}
				return sum
			})
	}

	wasmBytes, err := os.ReadFile(targetFile)
	if err != nil {
		return fmt.Errorf("reading %q: %w", targetFile, err)
	}

	// Measure JIT compilation time accurately with a brief sample
	const compIters = 20
	compStart := time.Now()
	var mod *max.Module
	for i := 0; i < compIters; i++ {
		if mod != nil {
			mod.Close()
		}
		mod, err = eng.Compile(wasmBytes)
		if err != nil {
			return fmt.Errorf("compiling %q: %w", targetFile, err)
		}
	}
	compileElapsed := time.Since(compStart) / compIters

	inst, err := mod.Instantiate()
	if err != nil {
		return fmt.Errorf("instantiating module %q: %w", targetFile, err)
	}
	defer inst.Close()

	fn := inst.Func(targetFunc)
	if fn == nil {
		return fmt.Errorf("function %q not found in module exports", targetFunc)
	}

	rawArgs := remaining
	callArgs := make([]uint64, len(rawArgs))
	for i, argStr := range rawArgs {
		v, err := strconv.ParseInt(argStr, 0, 64)
		if err != nil {
			u, uerr := strconv.ParseUint(argStr, 0, 64)
			if uerr != nil {
				return fmt.Errorf("parsing argument %d (%q): %w", i, argStr, err)
			}
			callArgs[i] = u
		} else {
			callArgs[i] = max.EncodeI64(v)
		}
	}

	// Verify initial execution upfront
	var lastRes uint64
	lastRes, err = callDispatch(fn, callArgs)
	if err != nil {
		return fmt.Errorf("execution error: %w", err)
	}

	// Warmup execution to prime branch predictors and CPU cache
	warmupCount := *warmupFlag
	if warmupCount > 0 {
		warmupStart := time.Now()
		for i := int64(0); i < warmupCount; i++ {
			lastRes, err = callDispatch(fn, callArgs)
			if err != nil {
				return fmt.Errorf("execution error during warmup: %w", err)
			}
			if (i&127) == 0 && time.Since(warmupStart) > 100*time.Millisecond {
				break
			}
		}
	}

	// Determine iteration count
	targetDuration := *durationFlag
	if *dFlag > 0 {
		targetDuration = *dFlag
	}
	if targetDuration <= 0 {
		targetDuration = time.Second
	}

	var iters int64
	if *nFlag > 0 {
		iters = *nFlag
	} else {
		// Adaptive probe: run a quick batch to calculate expected ns/op
		probeIters := int64(100)
		probeStart := time.Now()
		for i := int64(0); i < probeIters; i++ {
			lastRes, err = callDispatch(fn, callArgs)
			if err != nil {
				return fmt.Errorf("execution error during probe: %w", err)
			}
		}
		probeElapsed := time.Since(probeStart)
		if probeElapsed < 500*time.Microsecond {
			probeIters = 10000
			probeStart = time.Now()
			for i := int64(0); i < probeIters; i++ {
				lastRes, _ = callDispatch(fn, callArgs)
			}
			probeElapsed = time.Since(probeStart)
		}

		nsPerOp := float64(probeElapsed.Nanoseconds()) / float64(probeIters)
		if nsPerOp < 0.1 {
			nsPerOp = 0.1
		}
		predicted := int64(float64(targetDuration.Nanoseconds()) / nsPerOp)
		iters = roundIterations(predicted)
	}

	// Benchmark timed loop
	runtime.GC()
	var m1, m2 runtime.MemStats
	runtime.ReadMemStats(&m1)

	benchStart := time.Now()
	repeats := int64(1)

	runBatch := func() error {
		switch len(callArgs) {
		case 0:
			for i := int64(0); i < iters; i++ {
				lastRes, err = fn.Call0()
				if err != nil {
					return err
				}
			}
		case 1:
			a0 := callArgs[0]
			for i := int64(0); i < iters; i++ {
				lastRes, err = fn.Call1(a0)
				if err != nil {
					return err
				}
			}
		case 2:
			a0, a1 := callArgs[0], callArgs[1]
			for i := int64(0); i < iters; i++ {
				lastRes, err = fn.Call2(a0, a1)
				if err != nil {
					return err
				}
			}
		default:
			for i := int64(0); i < iters; i++ {
				lastRes, err = fn.Call(callArgs...)
				if err != nil {
					return err
				}
			}
		}
		return nil
	}

	if err := runBatch(); err != nil {
		return fmt.Errorf("execution error: %w", err)
	}
	benchElapsed := time.Since(benchStart)

	// If initial batch took < 2ms (e.g. small -n on fast function), repeat until
	// we cross timer granularity threshold (5ms) for sub-nanosecond accuracy on all OSes
	if benchElapsed < 2*time.Millisecond {
		const targetSampleDuration = 5 * time.Millisecond
		repStart := time.Now()
		repCount := int64(0)
		for time.Since(repStart) < targetSampleDuration && repCount < 100000 {
			if err := runBatch(); err != nil {
				return fmt.Errorf("execution error: %w", err)
			}
			repCount++
		}
		totalElapsed := time.Since(repStart)
		if repCount > 0 && totalElapsed > 0 {
			benchElapsed = totalElapsed / time.Duration(repCount)
			repeats = repCount
		}
	}

	runtime.ReadMemStats(&m2)
	runtime.KeepAlive(lastRes)

	nsPerOp := float64(benchElapsed.Nanoseconds()) / float64(iters)

	allocBytes := (m2.TotalAlloc - m1.TotalAlloc) / uint64(repeats)
	allocCount := (m2.Mallocs - m1.Mallocs) / uint64(repeats)

	bytesPerOp := int64(float64(allocBytes) / float64(iters))
	allocsPerOp := int64(float64(allocCount) / float64(iters))

	argsStr := strings.Join(rawArgs, ", ")
	fmt.Fprintf(stdout, "Benchmark: %s(%s)\n", targetFunc, argsStr)
	fmt.Fprintf(stdout, "  Iterations:   %s\n", formatIntWithCommas(iters))
	fmt.Fprintf(stdout, "  Speed:        %s\n", formatSpeed(nsPerOp, *rawFlag))
	fmt.Fprintf(stdout, "  Memory:       %d B/op (%d allocs/op)\n", bytesPerOp, allocsPerOp)
	fmt.Fprintf(stdout, "  Compile Time: %s\n", formatCompileTime(compileElapsed))

	return nil
}

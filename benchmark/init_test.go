package benchmark

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/benchmark/cgo"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/wago-org/wago"
)

const memArrayLen = 1000

var (
	ctx = context.TODO()

	benchmarkWasmBytes []byte

	// Wazero instances and function handles
	wazeroRuntime       wazero.Runtime
	wazeroCompiledBench wazero.CompiledModule
	wazeroBenchInst     api.Module
	wazeroMem           api.Memory

	wazeroAdd         api.Function
	wazeroCallHostAdd api.Function
	wazeroClamp       api.Function
	wazeroFib         api.Function
	wazeroSum         api.Function
	wazeroCollatz     api.Function
	wazeroGcd         api.Function
	wazeroHashMix     api.Function
	wazeroIsPrime     api.Function
	wazeroPow         api.Function
	wazeroMemSum      api.Function
	wazeroMemFill     api.Function
	wazeroMemCopy     api.Function
	wazeroBulkMemFill api.Function
	wazeroBulkMemCopy api.Function
	wazeroFAdd        api.Function
	wazeroFSub        api.Function
	wazeroFMul        api.Function
	wazeroFDiv        api.Function
	wazeroFSqrt       api.Function

	// Wago instances and function handles
	wagoRuntime       *wago.Runtime
	wagoImports       *wago.Imports
	wagoCompiledBench *wago.Module
	wagoBenchInst     *wago.Instance

	wagoAdd         *wago.WasmFunc
	wagoCallHostAdd *wago.WasmFunc
	wagoClamp       *wago.WasmFunc
	wagoFib         *wago.WasmFunc
	wagoSum         *wago.WasmFunc
	wagoCollatz     *wago.WasmFunc
	wagoGcd         *wago.WasmFunc
	wagoHashMix     *wago.WasmFunc
	wagoIsPrime     *wago.WasmFunc
	wagoPow         *wago.WasmFunc
	wagoMemSum      *wago.WasmFunc
	wagoMemFill     *wago.WasmFunc
	wagoMemCopy     *wago.WasmFunc
	wagoBulkMemFill *wago.WasmFunc
	wagoBulkMemCopy *wago.WasmFunc
	wagoFAdd        *wago.WasmFunc
	wagoFSub        *wago.WasmFunc
	wagoFMul        *wago.WasmFunc
	wagoFDiv        *wago.WasmFunc
	wagoFSqrt       *wago.WasmFunc

	// Max instances and function handles
	maxEngine        *max.Engine
	maxCompiledBench *max.Module
	maxBenchInst     *max.Instance
	maxMem           *max.Memory

	maxAdd         *max.Func
	maxCallHostAdd *max.Func
	maxClamp       *max.Func
	maxFib         *max.Func
	maxSum         *max.Func
	maxCollatz     *max.Func
	maxGcd         *max.Func
	maxHashMix     *max.Func
	maxIsPrime     *max.Func
	maxPow         *max.Func
	maxMemSum      *max.Func
	maxMemFill     *max.Func
	maxMemCopy     *max.Func
	maxBulkMemFill *max.Func
	maxBulkMemCopy *max.Func
	maxFAdd        *max.Func
	maxFSub        *max.Func
	maxFMul        *max.Func
	maxFDiv        *max.Func
	maxFSqrt       *max.Func

	// Memory buffers for native Go and CGo reference
	goMemBuf  = make([]uint32, memArrayLen*2)
	cgoMemBuf = make([]uint32, memArrayLen*2)
)

// HostAdd adds two 64-bit integers on the host (Go runtime).
func HostAdd(a, b int64) int64 {
	return a + b
}

func initMemBuffers() {
	for i := 0; i < memArrayLen; i++ {
		val := uint32(i + 1)
		goMemBuf[i] = val
		cgoMemBuf[i] = val
		if maxMem != nil && maxMem.DataSize() >= (memArrayLen*2)*4 {
			_ = maxMem.WriteUint32(uint32(i*4), val)
		}
		if wazeroMem != nil {
			wazeroMem.WriteUint32Le(uint32(i*4), val)
		}
		if wagoBenchInst != nil {
			wagoBenchInst.WriteUint32Le(uint32(i*4), val)
		}
	}
}

func init() {
	dir := "."
	if _, filename, _, ok := runtime.Caller(0); ok {
		dir = filepath.Dir(filename)
	}

	wasmPath := filepath.Join(dir, "benchmark.wasm")
	wasmBytes, err := os.ReadFile(wasmPath)
	if err != nil {
		panic(fmt.Errorf("read benchmark.wasm: %w", err))
	}
	benchmarkWasmBytes = wasmBytes

	// Initialize Wazero
	wazeroRuntime = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	_, err = wazeroRuntime.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithFunc(HostAdd).
		Export("host_add").
		Instantiate(ctx)
	if err != nil {
		panic(fmt.Errorf("wazero host module: %w", err))
	}

	wazeroCompiledBench, err = wazeroRuntime.CompileModule(ctx, wasmBytes)
	if err != nil {
		panic(fmt.Errorf("wazero compile benchmark.wasm: %w", err))
	}

	wazeroBenchInst, err = wazeroRuntime.InstantiateModule(ctx, wazeroCompiledBench, wazero.NewModuleConfig())
	if err != nil {
		panic(fmt.Errorf("wazero instantiate benchmark.wasm: %w", err))
	}

	wazeroAdd = wazeroBenchInst.ExportedFunction("add")
	wazeroCallHostAdd = wazeroBenchInst.ExportedFunction("call_host_add")
	wazeroClamp = wazeroBenchInst.ExportedFunction("clamp")
	wazeroFib = wazeroBenchInst.ExportedFunction("fib")
	wazeroSum = wazeroBenchInst.ExportedFunction("sum")
	wazeroCollatz = wazeroBenchInst.ExportedFunction("collatz")
	wazeroGcd = wazeroBenchInst.ExportedFunction("gcd")
	wazeroHashMix = wazeroBenchInst.ExportedFunction("hash_mix")
	wazeroIsPrime = wazeroBenchInst.ExportedFunction("is_prime")
	wazeroPow = wazeroBenchInst.ExportedFunction("pow")
	wazeroMemSum = wazeroBenchInst.ExportedFunction("mem_sum")
	wazeroMemFill = wazeroBenchInst.ExportedFunction("mem_fill")
	wazeroMemCopy = wazeroBenchInst.ExportedFunction("mem_copy")
	wazeroBulkMemFill = wazeroBenchInst.ExportedFunction("bulk_mem_fill")
	wazeroBulkMemCopy = wazeroBenchInst.ExportedFunction("bulk_mem_copy")
	wazeroFAdd = wazeroBenchInst.ExportedFunction("fadd")
	wazeroFSub = wazeroBenchInst.ExportedFunction("fsub")
	wazeroFMul = wazeroBenchInst.ExportedFunction("fmul")
	wazeroFDiv = wazeroBenchInst.ExportedFunction("fdiv")
	wazeroFSqrt = wazeroBenchInst.ExportedFunction("fsqrt")
	wazeroMem = wazeroBenchInst.Memory()

	// Initialize Wago
	wagoRuntime = wago.NewRuntime()
	wagoImports = wago.NewImports()
	wagoImports.HostFunc("env", "host_add", HostAdd)

	wagoCompiledBench, err = wagoRuntime.Compile(wasmBytes)
	if err != nil {
		panic(fmt.Errorf("wago compile benchmark.wasm: %w", err))
	}

	wagoBenchInst, err = wagoRuntime.Instantiate(ctx, wagoCompiledBench, wago.WithImports(wagoImports))
	if err != nil {
		panic(fmt.Errorf("wago instantiate benchmark.wasm: %w", err))
	}

	for _, f := range []struct {
		handle **wago.WasmFunc
		name   string
	}{
		{&wagoAdd, "add"},
		{&wagoCallHostAdd, "call_host_add"},
		{&wagoClamp, "clamp"},
		{&wagoFib, "fib"},
		{&wagoSum, "sum"},
		{&wagoCollatz, "collatz"},
		{&wagoGcd, "gcd"},
		{&wagoHashMix, "hash_mix"},
		{&wagoIsPrime, "is_prime"},
		{&wagoPow, "pow"},
		{&wagoMemSum, "mem_sum"},
		{&wagoMemFill, "mem_fill"},
		{&wagoMemCopy, "mem_copy"},
		{&wagoBulkMemFill, "bulk_mem_fill"},
		{&wagoBulkMemCopy, "bulk_mem_copy"},
		{&wagoFAdd, "fadd"},
		{&wagoFSub, "fsub"},
		{&wagoFMul, "fmul"},
		{&wagoFDiv, "fdiv"},
		{&wagoFSqrt, "fsqrt"},
	} {
		if *f.handle, err = wagoBenchInst.WasmFunc(f.name); err != nil {
			panic(fmt.Errorf("wago export %s: %w", f.name, err))
		}
	}

	// Initialize Max
	maxEngine, err = max.NewEngine()
	if err != nil {
		panic(fmt.Errorf("create max engine: %w", err))
	}

	maxEngine.NewHostModule("env").
		ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			return uint64(HostAdd(int64(args[0]), int64(args[1])))
		})

	maxCompiledBench, err = maxEngine.Compile(wasmBytes)
	if err != nil {
		panic(fmt.Errorf("max compile benchmark.wasm: %w", err))
	}

	maxBenchInst, err = maxCompiledBench.Instantiate()
	if err != nil {
		panic(fmt.Errorf("max instantiate benchmark.wasm: %w", err))
	}

	maxAdd = maxBenchInst.Func("add")
	maxCallHostAdd = maxBenchInst.Func("call_host_add")
	maxClamp = maxBenchInst.Func("clamp")
	maxFib = maxBenchInst.Func("fib")
	maxSum = maxBenchInst.Func("sum")
	maxCollatz = maxBenchInst.Func("collatz")
	maxGcd = maxBenchInst.Func("gcd")
	maxHashMix = maxBenchInst.Func("hash_mix")
	maxIsPrime = maxBenchInst.Func("is_prime")
	maxPow = maxBenchInst.Func("pow")
	maxMemSum = maxBenchInst.Func("mem_sum")
	maxMemFill = maxBenchInst.Func("mem_fill")
	maxMemCopy = maxBenchInst.Func("mem_copy")
	maxBulkMemFill = maxBenchInst.Func("bulk_mem_fill")
	maxBulkMemCopy = maxBenchInst.Func("bulk_mem_copy")
	maxFAdd = maxBenchInst.Func("fadd")
	maxFSub = maxBenchInst.Func("fsub")
	maxFMul = maxBenchInst.Func("fmul")
	maxFDiv = maxBenchInst.Func("fdiv")
	maxFSqrt = maxBenchInst.Func("fsqrt")
	maxMem = maxBenchInst.Memory()

	initMemBuffers()
}

// TestBenchmarkSuiteIntegrity validates that Max and Wazero produce identical results
// to native Go and CGo across all exported functions before any benchmark executes.
func TestBenchmarkSuiteIntegrity(t *testing.T) {
	initMemBuffers()

	// Add
	wRes, _ := wazeroAdd.Call(ctx, uint64(addA), uint64(addB))
	mRes, _ := maxAdd.Call2(uint64(addA), uint64(addB))
	if wRes[0] != uint64(addExpected) || mRes != uint64(addExpected) || cgo.Add(addA, addB) != addExpected {
		t.Fatalf("Add mismatch: wazero=%d, max=%d", wRes[0], mRes)
	}

	// Host Call
	wRes, _ = wazeroCallHostAdd.Call(ctx, uint64(hostAddA), uint64(hostAddB))
	mRes, _ = maxCallHostAdd.Call2(uint64(hostAddA), uint64(hostAddB))
	if int64(wRes[0]) != hostAddExpected || int64(mRes) != hostAddExpected {
		t.Fatalf("HostCall mismatch: wazero=%d, max=%d", wRes[0], mRes)
	}

	// Clamp (Call3)
	wRes, _ = wazeroClamp.Call(ctx, uint64(clampVal), uint64(clampLow), uint64(clampHigh))
	mRes, _ = maxClamp.Call3(uint64(clampVal), uint64(clampLow), uint64(clampHigh))
	if int64(wRes[0]) != clampExpected || int64(mRes) != clampExpected {
		t.Fatalf("Clamp mismatch: wazero=%d, max=%d", wRes[0], mRes)
	}

	// Fib
	wRes, _ = wazeroFib.Call(ctx, uint64(fibN))
	mRes, _ = maxFib.Call1(uint64(fibN))
	if wRes[0] != uint64(fibExpected) || mRes != uint64(fibExpected) || cgo.Fib(fibN) != fibExpected {
		t.Fatalf("Fib mismatch: wazero=%d, max=%d", wRes[0], mRes)
	}

	// Sum
	wRes, _ = wazeroSum.Call(ctx, uint64(sumN))
	mRes, _ = maxSum.Call1(uint64(sumN))
	if int64(wRes[0]) != sumExpected || int64(mRes) != sumExpected || cgo.Sum(sumN) != sumExpected {
		t.Fatalf("Sum mismatch: wazero=%d, max=%d", wRes[0], mRes)
	}

	// Collatz
	wRes, _ = wazeroCollatz.Call(ctx, uint64(collatzInput))
	mRes, _ = maxCollatz.Call1(uint64(collatzInput))
	if int64(wRes[0]) != collatzExpected || int64(mRes) != collatzExpected || cgo.Collatz(collatzInput) != collatzExpected {
		t.Fatalf("Collatz mismatch: wazero=%d, max=%d, want=%d", wRes[0], mRes, collatzExpected)
	}

	// Gcd
	wRes, _ = wazeroGcd.Call(ctx, uint64(gcdA), uint64(gcdB))
	mRes, _ = maxGcd.Call2(uint64(gcdA), uint64(gcdB))
	if int64(wRes[0]) != gcdExpected || int64(mRes) != gcdExpected || cgo.Gcd(gcdA, gcdB) != gcdExpected {
		t.Fatalf("Gcd mismatch: wazero=%d, max=%d, want=%d", wRes[0], mRes, gcdExpected)
	}

	// HashMix
	wRes, _ = wazeroHashMix.Call(ctx, hashMixInput)
	mRes, _ = maxHashMix.Call1(hashMixInput)
	if wRes[0] != hashMixExpected || mRes != hashMixExpected || cgo.HashMix(hashMixInput) != hashMixExpected {
		t.Fatalf("HashMix mismatch: wazero=%x, max=%x, cgo=%x, want=%x", wRes[0], mRes, cgo.HashMix(hashMixInput), hashMixExpected)
	}

	// IsPrime
	wRes, _ = wazeroIsPrime.Call(ctx, uint64(isPrimeN))
	mRes, _ = maxIsPrime.Call1(uint64(isPrimeN))
	if int64(wRes[0]) != isPrimeExpected || int64(mRes) != isPrimeExpected {
		t.Fatalf("IsPrime mismatch: wazero=%d, max=%d", wRes[0], mRes)
	}

	// Pow
	wRes, _ = wazeroPow.Call(ctx, uint64(powBase), uint64(powExp))
	mRes, _ = maxPow.Call2(uint64(powBase), uint64(powExp))
	if int64(wRes[0]) != powExpected || int64(mRes) != powExpected {
		t.Fatalf("Pow mismatch: wazero=%d, max=%d, want=%d", wRes[0], mRes, powExpected)
	}

	// MemSum
	const wantSum = int64(memArrayLen * (memArrayLen + 1) / 2)
	wRes, _ = wazeroMemSum.Call(ctx, 0, memArrayLen)
	mRes, _ = maxMemSum.Call2(0, memArrayLen)
	if int64(wRes[0]) != wantSum || int64(mRes) != wantSum || cgo.MemSum(&cgoMemBuf[0], int32(memArrayLen)) != wantSum {
		t.Fatalf("MemSum mismatch: wazero=%d, max=%d, want=%d", wRes[0], mRes, wantSum)
	}

	// Float math
	const fVal = 144.0
	wRes, _ = wazeroFSqrt.Call(ctx, math.Float64bits(fVal))
	mRes, _ = maxFSqrt.Call1(math.Float64bits(fVal))
	if math.Float64frombits(wRes[0]) != 12.0 || math.Float64frombits(mRes) != 12.0 {
		t.Fatalf("FSqrt mismatch: wazero=%f, max=%f", math.Float64frombits(wRes[0]), math.Float64frombits(mRes))
	}
}

// TestWagoIntegrity checks Wago's results, and the memory its bulk and loop functions
// leave, against wazero's.
func TestWagoIntegrity(t *testing.T) {
	initMemBuffers()
	f := math.Float64bits
	for _, tc := range []struct {
		name   string
		wazero api.Function
		wago   *wago.WasmFunc
		args   []uint64
	}{
		{"add", wazeroAdd, wagoAdd, []uint64{addA, addB}},
		{"call_host_add", wazeroCallHostAdd, wagoCallHostAdd, []uint64{uint64(hostAddA), uint64(hostAddB)}},
		{"clamp", wazeroClamp, wagoClamp, []uint64{uint64(clampVal), uint64(clampLow), uint64(clampHigh)}},
		{"fib", wazeroFib, wagoFib, []uint64{uint64(fibN)}},
		{"sum", wazeroSum, wagoSum, []uint64{uint64(sumN)}},
		{"collatz", wazeroCollatz, wagoCollatz, []uint64{uint64(collatzInput)}},
		{"gcd", wazeroGcd, wagoGcd, []uint64{uint64(gcdA), uint64(gcdB)}},
		{"hash_mix", wazeroHashMix, wagoHashMix, []uint64{hashMixInput}},
		{"is_prime", wazeroIsPrime, wagoIsPrime, []uint64{uint64(isPrimeN)}},
		{"pow", wazeroPow, wagoPow, []uint64{uint64(powBase), uint64(powExp)}},
		{"fadd", wazeroFAdd, wagoFAdd, []uint64{f(1.25), f(-7.5)}},
		{"fsub", wazeroFSub, wagoFSub, []uint64{f(1.25), f(-7.5)}},
		{"fmul", wazeroFMul, wagoFMul, []uint64{f(1.25), f(-7.5)}},
		{"fdiv", wazeroFDiv, wagoFDiv, []uint64{f(1.25), f(-7.5)}},
		{"fsqrt", wazeroFSqrt, wagoFSqrt, []uint64{f(144)}},
		{"mem_sum", wazeroMemSum, wagoMemSum, []uint64{memSrcOffset, memArrayLen}},
		{"mem_copy", wazeroMemCopy, wagoMemCopy, []uint64{memSrcOffset, memDstOffset, memArrayLen}},
		{"bulk_mem_fill", wazeroBulkMemFill, wagoBulkMemFill, []uint64{memSrcOffset, uint64(memFillByte), memByteCount / 2}},
		{"bulk_mem_copy", wazeroBulkMemCopy, wagoBulkMemCopy, []uint64{memSrcOffset, memDstOffset, memByteCount}},
		{"mem_fill", wazeroMemFill, wagoMemFill, []uint64{memSrcOffset, memArrayLen / 4, uint64(memFillVal)}},
	} {
		want, err := tc.wazero.Call(ctx, tc.args...)
		if err != nil {
			t.Fatalf("%s: wazero: %v", tc.name, err)
		}
		got, err := tc.wago.Invoke(tc.args...)
		if err != nil {
			t.Fatalf("%s: wago: %v", tc.name, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: wago %x, wazero %x", tc.name, got, want)
		}
		const size = memArrayLen * 2 * 4
		wantMem, _ := wazeroMem.Read(0, size)
		gotMem, _ := wagoBenchInst.Read(0, size)
		if !bytes.Equal(gotMem, wantMem) {
			t.Errorf("%s: the memories differ", tc.name)
		}
	}
}

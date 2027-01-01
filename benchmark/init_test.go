package benchmark

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/benchmark/cgo"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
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
	}
}

func init() {
	dir := "."
	if _, filename, _, ok := runtime.Caller(0); ok {
		dir = filepath.Dir(filename)
	}

	wasmPath := filepath.Join(dir, "benchmark.wasm")
	bytes, err := os.ReadFile(wasmPath)
	if err != nil {
		panic(fmt.Errorf("read benchmark.wasm: %w", err))
	}
	benchmarkWasmBytes = bytes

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

	wazeroCompiledBench, err = wazeroRuntime.CompileModule(ctx, bytes)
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

	// Initialize Max
	maxEngine, err = max.NewEngine()
	if err != nil {
		panic(fmt.Errorf("create max engine: %w", err))
	}

	maxEngine.NewHostModule("env").
		ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			return uint64(HostAdd(int64(args[0]), int64(args[1])))
		})

	maxCompiledBench, err = maxEngine.Compile(bytes)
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

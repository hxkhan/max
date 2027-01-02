package benchmark

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hxkhan/max"

	"github.com/tetratelabs/wazero"
	"github.com/wago-org/wago"
)

// Benchmarks: Module Lifecycle (Compile Once vs Instantiate Many)

func BenchmarkInstantiateMax(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inst, err := maxCompiledBench.Instantiate()
		if err != nil {
			b.Fatal(err)
		}
		_ = inst.Close()
	}
}

func BenchmarkInstancePoolMax(b *testing.B) {
	pool := maxCompiledBench.NewPool()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inst, err := pool.Get()
		if err != nil {
			b.Fatal(err)
		}
		pool.Put(inst)
	}
}

func BenchmarkInstantiateWazero(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inst, err := wazeroRuntime.InstantiateModule(ctx, wazeroCompiledBench, wazero.NewModuleConfig())
		if err != nil {
			b.Fatal(err)
		}
		_ = inst.Close(ctx)
	}
}

func BenchmarkInstantiateWago(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inst, err := wagoRuntime.Instantiate(ctx, wagoCompiledBench, wago.WithImports(wagoImports))
		if err != nil {
			b.Fatal(err)
		}
		_ = inst.Close()
	}
}

func BenchmarkCompileAndInstantiateMax(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inst, err := maxEngine.Instantiate(benchmarkWasmBytes)
		if err != nil {
			b.Fatal(err)
		}
		_ = inst.Close()
	}
}

// BenchmarkCompileAndInstantiateWazero uses a runtime of its own. wazero keeps the
// modules a runtime has compiled, by a hash of their bytes, for as long as one is
// open: on wazeroRuntime, which holds benchmark.wasm compiled, Instantiate would
// compile nothing and the benchmark would measure decoding and instantiation only.
func BenchmarkCompileAndInstantiateWazero(b *testing.B) {
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	defer rt.Close(ctx)
	if _, err := rt.NewHostModuleBuilder("env").NewFunctionBuilder().WithFunc(HostAdd).Export("host_add").Instantiate(ctx); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inst, err := rt.Instantiate(ctx, benchmarkWasmBytes)
		if err != nil {
			b.Fatal(err)
		}
		_ = inst.Close(ctx)
	}
}

func BenchmarkCompileAndInstantiateWago(b *testing.B) {
	rt := wago.NewRuntime()
	defer rt.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mod, err := rt.Compile(benchmarkWasmBytes)
		if err != nil {
			b.Fatal(err)
		}
		inst, err := rt.Instantiate(ctx, mod, wago.WithImports(wagoImports))
		if err != nil {
			b.Fatal(err)
		}
		_ = inst.Close()
		_ = mod.Close()
	}
}

// BenchmarkCompileSpeedtest1Max measures compiling SQLite's speedtest1 (about 1,500
// functions, 1.4 MB of Wasm), the compile-time reference for compiler changes.
func BenchmarkCompileSpeedtest1Max(b *testing.B) {
	wasmBytes, err := os.ReadFile(filepath.Join("..", "test", "testdata", "speedtest1.wasm"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		eng, err := max.NewEngine()
		if err != nil {
			b.Fatal(err)
		}
		mod, err := eng.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}
		mod.Close()
		eng.Close()
	}
}

func BenchmarkCompileSpeedtest1Wazero(b *testing.B) {
	wasmBytes, err := os.ReadFile(filepath.Join("..", "test", "testdata", "speedtest1.wasm"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rt := wazero.NewRuntime(ctx)

		mod, err := rt.CompileModule(ctx, wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		mod.Close(ctx)
	}
}

func BenchmarkCompileSpeedtest1Wago(b *testing.B) {
	wasmBytes, err := os.ReadFile(filepath.Join("..", "test", "testdata", "speedtest1.wasm"))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rt := wago.NewRuntime()
		mod, err := rt.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}
		mod.Close()
		rt.Close()
	}
}

package integration_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/rt"
	"github.com/hxkhan/max/wasi"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

var (
	qjsBytesOnce sync.Once
	qjsWasmBytes []byte
)

func loadQJSBytes(tb testing.TB) []byte {
	tb.Helper()
	qjsBytesOnce.Do(func() {
		candidates := []string{
			"../../examples/qjs.wasm",
			"../examples/qjs.wasm",
			"examples/qjs.wasm",
		}
		for _, p := range candidates {
			if b, err := os.ReadFile(p); err == nil {
				qjsWasmBytes = b
				return
			}
		}
		// Try relative to workspace
		abs, err := filepath.Abs("../../examples/qjs.wasm")
		if err == nil {
			if b, err := os.ReadFile(abs); err == nil {
				qjsWasmBytes = b
				return
			}
		}
	})
	if len(qjsWasmBytes) == 0 {
		tb.Fatal("could not find examples/qjs.wasm")
	}
	return qjsWasmBytes
}

const (
	jsFib32       = `function fib(n){return n<2?n:fib(n-1)+fib(n-2)} fib(32)`
	jsFib35       = `function fib(n){return n<2?n:fib(n-1)+fib(n-2)} fib(35)`
	jsSieve       = `function sieve(n){let a=new Uint8Array(n);for(let i=2;i*i<n;i++)if(!a[i])for(let j=i*i;j<n;j+=i)a[j]=1;let c=0;for(let i=2;i<n;i++)if(!a[i])c++;return c} sieve(2000000)`
	jsArraySort   = `let a=[];for(let i=0;i<50000;i++)a.push(Math.sin(i));a.sort((x,y)=>x-y)`
	jsObjectProp  = `let o={};for(let i=0;i<50000;i++)o['k'+i]=i;let s=0;for(let i=0;i<50000;i++)s+=o['k'+i]`
	jsStringRegex = `let s='The quick brown fox jumps over the lazy dog. ';s=s.repeat(5000);let m=s.match(/(\w+)\s+/g)`
	jsTrivial     = `1+1`
)

func runMaxScript(b *testing.B, eng *max.Engine, mod *max.Module, script string) {
	b.Helper()
	wasiCfg := wasi.StandardConfig().
		WithArgs("qjs.wasm", "-e", script).
		WithStdout(io.Discard).
		WithStderr(io.Discard)
	wasiCtx, err := wasi.NewContext(wasiCfg)
	if err != nil {
		b.Fatalf("NewContext: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		b.Fatalf("Instantiate: %v", err)
	}
	defer inst.Close()
	inst.SetData(wasiCtx)

	code, err := wasi.Run(inst)
	if err != nil && code != 0 {
		b.Fatalf("wasi.Run failed (code %d): %v", code, err)
	}
}

func runWazeroScript(b *testing.B, ctx context.Context, r wazero.Runtime, mod wazero.CompiledModule, script string) {
	b.Helper()
	cfg := wazero.NewModuleConfig().
		WithArgs("qjs.wasm", "-e", script).
		WithStdout(io.Discard).
		WithStderr(io.Discard)

	inst, err := r.InstantiateModule(ctx, mod, cfg)
	if err != nil {
		if exitErr, ok := err.(*sys.ExitError); ok && exitErr.ExitCode() == 0 {
			return
		}
		b.Fatalf("InstantiateModule: %v", err)
	}
	_ = inst.Close(ctx)
}

func BenchmarkQJS_Compile(b *testing.B) {
	wasmBytes := loadQJSBytes(b)

	b.Run("Max", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			eng, err := max.NewEngine()
			if err != nil {
				b.Fatal(err)
			}
			if _, err := wasi.Register(eng, wasi.StandardConfig()); err != nil {
				b.Fatal(err)
			}
			if _, err := eng.Compile(wasmBytes); err != nil {
				b.Fatal(err)
			}
			eng.Close()
		}
	})

	b.Run("Wazero", func(b *testing.B) {
		ctx := context.Background()
		for i := 0; i < b.N; i++ {
			r := wazero.NewRuntime(ctx)
			wasi_snapshot_preview1.MustInstantiate(ctx, r)
			if _, err := r.CompileModule(ctx, wasmBytes); err != nil {
				b.Fatal(err)
			}
			r.Close(ctx)
		}
	})
}

// BenchmarkQJS_Load loads QuickJS from an image compiled ahead of time: what an AOT
// host does in place of BenchmarkQJS_Compile.
func BenchmarkQJS_Load(b *testing.B) {
	eng, err := max.NewEngine()
	if err != nil {
		b.Fatal(err)
	}
	defer eng.Close()
	img, err := eng.CompileImage(loadQJSBytes(b), "qjs")
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(img)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := rt.New()
		if _, err := wasi.Register(r, wasi.StandardConfig()); err != nil {
			b.Fatal(err)
		}
		mod, err := r.Load(img)
		if err != nil {
			b.Fatal(err)
		}
		mod.Close()
		r.Close()
	}
}

func BenchmarkQJS_Startup(b *testing.B) {
	wasmBytes := loadQJSBytes(b)

	b.Run("Max", func(b *testing.B) {
		eng, err := max.NewEngine()
		if err != nil {
			b.Fatal(err)
		}
		defer eng.Close()
		if _, err := wasi.Register(eng, wasi.StandardConfig()); err != nil {
			b.Fatal(err)
		}
		mod, err := eng.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runMaxScript(b, eng, mod, jsTrivial)
		}
	})

	b.Run("Wazero", func(b *testing.B) {
		ctx := context.Background()
		r := wazero.NewRuntime(ctx)
		defer r.Close(ctx)
		wasi_snapshot_preview1.MustInstantiate(ctx, r)
		mod, err := r.CompileModule(ctx, wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runWazeroScript(b, ctx, r, mod, jsTrivial)
		}
	})
}

func BenchmarkQJS_Fib32(b *testing.B) {
	wasmBytes := loadQJSBytes(b)

	b.Run("Max", func(b *testing.B) {
		eng, err := max.NewEngine()
		if err != nil {
			b.Fatal(err)
		}
		defer eng.Close()
		if _, err := wasi.Register(eng, wasi.StandardConfig()); err != nil {
			b.Fatal(err)
		}
		mod, err := eng.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runMaxScript(b, eng, mod, jsFib32)
		}
	})

	b.Run("Wazero", func(b *testing.B) {
		ctx := context.Background()
		r := wazero.NewRuntime(ctx)
		defer r.Close(ctx)
		wasi_snapshot_preview1.MustInstantiate(ctx, r)
		mod, err := r.CompileModule(ctx, wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runWazeroScript(b, ctx, r, mod, jsFib32)
		}
	})
}

func BenchmarkQJS_Sieve(b *testing.B) {
	wasmBytes := loadQJSBytes(b)

	b.Run("Max", func(b *testing.B) {
		eng, err := max.NewEngine()
		if err != nil {
			b.Fatal(err)
		}
		defer eng.Close()
		if _, err := wasi.Register(eng, wasi.StandardConfig()); err != nil {
			b.Fatal(err)
		}
		mod, err := eng.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runMaxScript(b, eng, mod, jsSieve)
		}
	})

	b.Run("Wazero", func(b *testing.B) {
		ctx := context.Background()
		r := wazero.NewRuntime(ctx)
		defer r.Close(ctx)
		wasi_snapshot_preview1.MustInstantiate(ctx, r)
		mod, err := r.CompileModule(ctx, wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runWazeroScript(b, ctx, r, mod, jsSieve)
		}
	})
}

func BenchmarkQJS_ArraySort(b *testing.B) {
	wasmBytes := loadQJSBytes(b)

	b.Run("Max", func(b *testing.B) {
		eng, err := max.NewEngine()
		if err != nil {
			b.Fatal(err)
		}
		defer eng.Close()
		if _, err := wasi.Register(eng, wasi.StandardConfig()); err != nil {
			b.Fatal(err)
		}
		mod, err := eng.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runMaxScript(b, eng, mod, jsArraySort)
		}
	})

	b.Run("Wazero", func(b *testing.B) {
		ctx := context.Background()
		r := wazero.NewRuntime(ctx)
		defer r.Close(ctx)
		wasi_snapshot_preview1.MustInstantiate(ctx, r)
		mod, err := r.CompileModule(ctx, wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runWazeroScript(b, ctx, r, mod, jsArraySort)
		}
	})
}

func BenchmarkQJS_ObjectProp(b *testing.B) {
	wasmBytes := loadQJSBytes(b)

	b.Run("Max", func(b *testing.B) {
		eng, err := max.NewEngine()
		if err != nil {
			b.Fatal(err)
		}
		defer eng.Close()
		if _, err := wasi.Register(eng, wasi.StandardConfig()); err != nil {
			b.Fatal(err)
		}
		mod, err := eng.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runMaxScript(b, eng, mod, jsObjectProp)
		}
	})

	b.Run("Wazero", func(b *testing.B) {
		ctx := context.Background()
		r := wazero.NewRuntime(ctx)
		defer r.Close(ctx)
		wasi_snapshot_preview1.MustInstantiate(ctx, r)
		mod, err := r.CompileModule(ctx, wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runWazeroScript(b, ctx, r, mod, jsObjectProp)
		}
	})
}

func BenchmarkQJS_StringRegex(b *testing.B) {
	wasmBytes := loadQJSBytes(b)

	b.Run("Max", func(b *testing.B) {
		eng, err := max.NewEngine()
		if err != nil {
			b.Fatal(err)
		}
		defer eng.Close()
		if _, err := wasi.Register(eng, wasi.StandardConfig()); err != nil {
			b.Fatal(err)
		}
		mod, err := eng.Compile(wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runMaxScript(b, eng, mod, jsStringRegex)
		}
	})

	b.Run("Wazero", func(b *testing.B) {
		ctx := context.Background()
		r := wazero.NewRuntime(ctx)
		defer r.Close(ctx)
		wasi_snapshot_preview1.MustInstantiate(ctx, r)
		mod, err := r.CompileModule(ctx, wasmBytes)
		if err != nil {
			b.Fatal(err)
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runWazeroScript(b, ctx, r, mod, jsStringRegex)
		}
	})
}

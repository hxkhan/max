package benchmark

import (
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/wago-org/wago"
)

// Wago calls a module without imports faster than one with, and faster still through a
// PreparedSession, which keeps the instance reserved from one call to the next. The
// other benchmarks call benchmark.wasm, which imports a function, through a WasmFunc,
// the counterpart of the handles wazero and Max give. These show Wago's other paths, and
// wazero's CallWithStack, which reuses the caller's slice where Call allocates.

// addAloneWasm is a module of one function and no imports:
//
//	(func (export "add") (param i64 i64) (result i64)
//	  (i64.add (local.get 0) (local.get 1)))
var addAloneWasm = []byte("\x00asm\x01\x00\x00\x00" +
	"\x01\x07\x01\x60\x02\x7e\x7e\x01\x7e" +
	"\x03\x02\x01\x00" +
	"\x07\x07\x01\x03add\x00\x00" +
	"\x0a\x09\x01\x07\x00\x20\x00\x20\x01\x7c\x0b")

func BenchmarkAddAloneWazero(b *testing.B) {
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	defer rt.Close(ctx)
	inst, err := rt.Instantiate(ctx, addAloneWasm)
	if err != nil {
		b.Fatal(err)
	}
	add := inst.ExportedFunction("add")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := add.Call(ctx, uint64(addA), uint64(addB))
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != uint64(addExpected) {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkAddAloneWazeroStack(b *testing.B) {
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	defer rt.Close(ctx)
	inst, err := rt.Instantiate(ctx, addAloneWasm)
	if err != nil {
		b.Fatal(err)
	}
	add := inst.ExportedFunction("add")
	stack := make([]uint64, 2)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stack[0], stack[1] = uint64(addA), uint64(addB)
		if err := add.CallWithStack(ctx, stack); err != nil {
			b.Fatal(err)
		}
		if stack[0] != uint64(addExpected) {
			b.Fatalf("unexpected: %d", stack[0])
		}
	}
}

// wagoAddAlone returns the add of an instance of addAloneWasm.
func wagoAddAlone(b *testing.B) *wago.WasmFunc {
	rt := wago.NewRuntime()
	b.Cleanup(func() { rt.Close() })
	mod, err := rt.Compile(addAloneWasm)
	if err != nil {
		b.Fatal(err)
	}
	inst, err := rt.Instantiate(ctx, mod)
	if err != nil {
		b.Fatal(err)
	}
	add, err := inst.WasmFunc("add")
	if err != nil {
		b.Fatal(err)
	}
	return add
}

func BenchmarkAddAloneWago(b *testing.B) {
	add := wagoAddAlone(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := add.Invoke(uint64(addA), uint64(addB))
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != uint64(addExpected) {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

func BenchmarkAddAloneWagoSession(b *testing.B) {
	benchmarkWagoSession(b, wagoAddAlone(b), addA, addB, addExpected)
}

func BenchmarkAddAloneMax(b *testing.B) {
	inst, err := maxEngine.Instantiate(addAloneWasm)
	if err != nil {
		b.Fatal(err)
	}
	defer inst.Close()
	add := inst.Func("add")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := add.Call2(uint64(addA), uint64(addB))
		if err != nil {
			b.Fatal(err)
		}
		if res != uint64(addExpected) {
			b.Fatalf("unexpected: %d", res)
		}
	}
}

func BenchmarkAddWagoSession(b *testing.B) {
	benchmarkWagoSession(b, wagoAdd, addA, addB, addExpected)
}

func BenchmarkHostCallWagoSession(b *testing.B) {
	benchmarkWagoSession(b, wagoCallHostAdd, uint64(hostAddA), uint64(hostAddB), uint64(hostAddExpected))
}

// benchmarkWagoSession calls f, which takes two arguments, in a session.
func benchmarkWagoSession(b *testing.B, f *wago.WasmFunc, x, y, want uint64) {
	s, err := f.OpenSession()
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := s.Invoke(x, y)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != want {
			b.Fatalf("unexpected: %d", res[0])
		}
	}
}

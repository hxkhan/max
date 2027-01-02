package benchmark

import (
	"math"
	"testing"
)

// Pure Go Float Implementations

func fsqrtGo(x float64) float64 {
	return math.Sqrt(x)
}

func fmulGo(a, b float64) float64 {
	return a * b
}

func faddGo(a, b float64) float64 {
	return a + b
}

func fsubGo(a, b float64) float64 {
	return a - b
}

func fdivGo(a, b float64) float64 {
	return a / b
}

// Benchmark: FSqrt(1234567.89) - Floating-Point Sqrt

const fsqrtVal = 1234567.89

var (
	fsqrtBits     = math.Float64bits(fsqrtVal)
	fsqrtExpected = math.Sqrt(fsqrtVal)
)

func BenchmarkFSqrtGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := fsqrtGo(fsqrtVal)
		if res != fsqrtExpected {
			b.Fatalf("unexpected: %f", res)
		}
	}
}

func BenchmarkFSqrtWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroFSqrt.Call(ctx, fsqrtBits)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fsqrtExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFSqrtWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoFSqrt.Invoke(fsqrtBits)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fsqrtExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFSqrtMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxFSqrt.Call1(fsqrtBits)
		if err != nil {
			b.Fatal(err)
		}
		if res != math.Float64bits(fsqrtExpected) {
			b.Fatalf("unexpected: %x", res)
		}
	}
}

// Benchmark: Float Arithmetic (Add, Sub, Mul, Div)

const (
	floatValA = 3.141592653589793
	floatValB = 2.718281828459045
)

var (
	floatBitsA = math.Float64bits(floatValA)
	floatBitsB = math.Float64bits(floatValB)

	faddExpected = floatValA + floatValB
	fsubExpected = floatValA - floatValB
	fmulExpected = floatValA * floatValB
	fdivExpected = floatValA / floatValB
)

// --- FMul ---

func BenchmarkFMulGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := fmulGo(floatValA, floatValB)
		if res != fmulExpected {
			b.Fatalf("unexpected: %f", res)
		}
	}
}

func BenchmarkFMulWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroFMul.Call(ctx, floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fmulExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFMulWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoFMul.Invoke(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fmulExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFMulMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxFMul.Call2(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res != math.Float64bits(fmulExpected) {
			b.Fatalf("unexpected: %x", res)
		}
	}
}

// --- FAdd ---

func BenchmarkFAddGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := faddGo(floatValA, floatValB)
		if res != faddExpected {
			b.Fatalf("unexpected: %f", res)
		}
	}
}

func BenchmarkFAddWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroFAdd.Call(ctx, floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(faddExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFAddWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoFAdd.Invoke(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(faddExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFAddMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxFAdd.Call2(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res != math.Float64bits(faddExpected) {
			b.Fatalf("unexpected: %x", res)
		}
	}
}

// --- FSub ---

func BenchmarkFSubGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := fsubGo(floatValA, floatValB)
		if res != fsubExpected {
			b.Fatalf("unexpected: %f", res)
		}
	}
}

func BenchmarkFSubWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroFSub.Call(ctx, floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fsubExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFSubWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoFSub.Invoke(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fsubExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFSubMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxFSub.Call2(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res != math.Float64bits(fsubExpected) {
			b.Fatalf("unexpected: %x", res)
		}
	}
}

// --- FDiv ---

func BenchmarkFDivGo(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := fdivGo(floatValA, floatValB)
		if res != fdivExpected {
			b.Fatalf("unexpected: %f", res)
		}
	}
}

func BenchmarkFDivWazero(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wazeroFDiv.Call(ctx, floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fdivExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFDivWago(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := wagoFDiv.Invoke(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res[0] != math.Float64bits(fdivExpected) {
			b.Fatalf("unexpected: %x", res[0])
		}
	}
}

func BenchmarkFDivMax(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res, err := maxFDiv.Call2(floatBitsA, floatBitsB)
		if err != nil {
			b.Fatal(err)
		}
		if res != math.Float64bits(fdivExpected) {
			b.Fatalf("unexpected: %x", res)
		}
	}
}

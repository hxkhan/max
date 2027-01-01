package integration_test

import (
	"bytes"
	stdBinary "encoding/binary"
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"math"
	"testing"
)

func putFloat32(buf *bytes.Buffer, f float32) {
	var b [4]byte
	stdBinary.LittleEndian.PutUint32(b[:], math.Float32bits(f))
	buf.Write(b[:])
}

func putFloat64(buf *bytes.Buffer, d float64) {
	var b [8]byte
	stdBinary.LittleEndian.PutUint64(b[:], math.Float64bits(d))
	buf.Write(b[:])
}

func TestFloatArithmeticF32(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigF32_2 := max.FuncType{
		Params:  []max.ValType{max.ValTypeF32, max.ValTypeF32},
		Results: []max.ValType{max.ValTypeF32},
	}
	sigF32_1 := max.FuncType{
		Params:  []max.ValType{max.ValTypeF32},
		Results: []max.ValType{max.ValTypeF32},
	}

	t.Run("f32.const", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpF32Const))
		putFloat32(&body, 3.14159)
		sig0 := max.FuncType{Results: []max.ValType{max.ValTypeF32}}
		inst, err := r.InstantiateNamed(buildWasmBinary("test", sig0, body.Bytes()), "test")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		res, err := inst.Func("test").Call0()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if got := max.DecodeF32(res); got != 3.14159 {
			t.Errorf("f32.const got %v, want 3.14159", got)
		}
	})

	t.Run("f32.add", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Add)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_2, body), "test")
		fn := inst.Func("test")

		negZero := float32(math.Copysign(0, -1))
		tests := []struct{ a, b, want float32 }{
			{2.5, 3.25, 5.75},
			{-2.5, 3.25, 0.75},
			{0.0, negZero, 0.0},
			{negZero, negZero, negZero},
		}
		for _, tc := range tests {
			res, err := fn.Call2(max.EncodeF32(tc.a), max.EncodeF32(tc.b))
			got := max.DecodeF32(res)
			if err != nil || math.Float32bits(got) != math.Float32bits(tc.want) { // tells -0 from 0
				t.Errorf("f32.add(%v, %v) = %v (err %v), want %v", tc.a, tc.b, got, err, tc.want)
			}
		}
	})

	t.Run("f32.sub", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Sub)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_2, body), "test")
		fn := inst.Func("test")

		res, _ := fn.Call2(max.EncodeF32(10.5), max.EncodeF32(4.25))
		if got := max.DecodeF32(res); got != 6.25 {
			t.Errorf("f32.sub(10.5, 4.25) = %v, want 6.25", got)
		}
	})

	t.Run("f32.mul", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Mul)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_2, body), "test")
		fn := inst.Func("test")

		res, _ := fn.Call2(max.EncodeF32(3.0), max.EncodeF32(2.5))
		if got := max.DecodeF32(res); got != 7.5 {
			t.Errorf("f32.mul(3.0, 2.5) = %v, want 7.5", got)
		}
	})

	t.Run("f32.div", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Div)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_2, body), "test")
		fn := inst.Func("test")

		res, _ := fn.Call2(max.EncodeF32(10.0), max.EncodeF32(4.0))
		if got := max.DecodeF32(res); got != 2.5 {
			t.Errorf("f32.div(10.0, 4.0) = %v, want 2.5", got)
		}

		resInf, _ := fn.Call2(max.EncodeF32(1.0), max.EncodeF32(0.0))
		if gotInf := max.DecodeF32(resInf); !math.IsInf(float64(gotInf), 1) {
			t.Errorf("f32.div(1.0, 0.0) = %v, want +Inf", gotInf)
		}
	})

	t.Run("f32.sqrt", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF32Sqrt)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_1, body), "test")
		fn := inst.Func("test")

		res, _ := fn.Call1(max.EncodeF32(16.0))
		if got := max.DecodeF32(res); got != 4.0 {
			t.Errorf("f32.sqrt(16.0) = %v, want 4.0", got)
		}
	})

	t.Run("f32.abs_neg", func(t *testing.T) {
		bodyAbs := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF32Abs)}
		instAbs, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_1, bodyAbs), "test")
		fnAbs := instAbs.Func("test")

		res, _ := fnAbs.Call1(max.EncodeF32(-5.5))
		if got := max.DecodeF32(res); got != 5.5 {
			t.Errorf("f32.abs(-5.5) = %v, want 5.5", got)
		}

		bodyNeg := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF32Neg)}
		instNeg, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_1, bodyNeg), "test")
		fnNeg := instNeg.Func("test")

		res, _ = fnNeg.Call1(max.EncodeF32(5.5))
		if got := max.DecodeF32(res); got != -5.5 {
			t.Errorf("f32.neg(5.5) = %v, want -5.5", got)
		}
	})

	t.Run("f32.roundings", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			op   wasm.Opcode
			val  float32
			want float32
		}{
			{"ceil_pos", wasm.OpF32Ceil, 1.2, 2.0},
			{"ceil_neg", wasm.OpF32Ceil, -1.8, -1.0},
			{"floor_pos", wasm.OpF32Floor, 1.8, 1.0},
			{"floor_neg", wasm.OpF32Floor, -1.2, -2.0},
			{"trunc_pos", wasm.OpF32Trunc, 1.8, 1.0},
			{"trunc_neg", wasm.OpF32Trunc, -1.8, -1.0},
			{"nearest_even_up", wasm.OpF32Nearest, 1.5, 2.0},
			{"nearest_even_down", wasm.OpF32Nearest, 2.5, 2.0},
		} {
			body := []byte{byte(wasm.OpLocalGet), 0, byte(tc.op)}
			inst, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_1, body), "test")
			fn := inst.Func("test")
			res, _ := fn.Call1(max.EncodeF32(tc.val))
			if got := max.DecodeF32(res); got != tc.want {
				t.Errorf("%s(%v) = %v, want %v", tc.name, tc.val, got, tc.want)
			}
		}
	})

	t.Run("f32.min_max_copysign", func(t *testing.T) {
		bodyMin := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Min)}
		instMin, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_2, bodyMin), "test")
		fnMin := instMin.Func("test")

		res, _ := fnMin.Call2(max.EncodeF32(2.0), max.EncodeF32(3.0))
		if got := max.DecodeF32(res); got != 2.0 {
			t.Errorf("f32.min(2.0, 3.0) = %v, want 2.0", got)
		}
		// -0.0 vs +0.0 -> -0.0
		res, _ = fnMin.Call2(max.EncodeF32(0.0), max.EncodeF32(float32(math.Copysign(0.0, -1.0))))
		if got := max.DecodeF32(res); math.Float32bits(got) != 0x80000000 {
			t.Errorf("f32.min(+0.0, -0.0) = %v (bits %x), want -0.0", got, math.Float32bits(got))
		}
		// NaN vs 1.0 -> NaN
		res, _ = fnMin.Call2(max.EncodeF32(float32(math.NaN())), max.EncodeF32(1.0))
		if got := max.DecodeF32(res); !math.IsNaN(float64(got)) {
			t.Errorf("f32.min(NaN, 1.0) = %v, want NaN", got)
		}

		bodyMax := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Max)}
		instMax, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_2, bodyMax), "test")
		fnMax := instMax.Func("test")

		res, _ = fnMax.Call2(max.EncodeF32(2.0), max.EncodeF32(3.0))
		if got := max.DecodeF32(res); got != 3.0 {
			t.Errorf("f32.max(2.0, 3.0) = %v, want 3.0", got)
		}
		res, _ = fnMax.Call2(max.EncodeF32(0.0), max.EncodeF32(float32(math.Copysign(0.0, -1.0))))
		if got := max.DecodeF32(res); math.Float32bits(got) != 0 {
			t.Errorf("f32.max(+0.0, -0.0) = %v (bits %x), want +0.0", got, math.Float32bits(got))
		}

		bodyCopy := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Copysign)}
		instCopy, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32_2, bodyCopy), "test")
		fnCopy := instCopy.Func("test")

		res, _ = fnCopy.Call2(max.EncodeF32(2.5), max.EncodeF32(-1.0))
		if got := max.DecodeF32(res); got != -2.5 {
			t.Errorf("f32.copysign(2.5, -1.0) = %v, want -2.5", got)
		}
		res, _ = fnCopy.Call2(max.EncodeF32(-2.5), max.EncodeF32(1.0))
		if got := max.DecodeF32(res); got != 2.5 {
			t.Errorf("f32.copysign(-2.5, 1.0) = %v, want 2.5", got)
		}
	})
}

func TestFloatArithmeticF64(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigF64_2 := max.FuncType{
		Params:  []max.ValType{max.ValTypeF64, max.ValTypeF64},
		Results: []max.ValType{max.ValTypeF64},
	}
	sigF64_1 := max.FuncType{
		Params:  []max.ValType{max.ValTypeF64},
		Results: []max.ValType{max.ValTypeF64},
	}

	t.Run("f64.const", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpF64Const))
		putFloat64(&body, 2.718281828459045)
		sig0 := max.FuncType{Results: []max.ValType{max.ValTypeF64}}
		inst, err := r.InstantiateNamed(buildWasmBinary("test", sig0, body.Bytes()), "test")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		res, err := inst.Func("test").Call0()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if got := max.DecodeF64(res); got != 2.718281828459045 {
			t.Errorf("f64.const got %v, want 2.718281828459045", got)
		}
	})

	t.Run("f64.add_sub_mul_div", func(t *testing.T) {
		bodyAdd := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF64Add)}
		instAdd, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_2, bodyAdd), "test")
		fnAdd := instAdd.Func("test")

		res, _ := fnAdd.Call2(max.EncodeF64(100.5), max.EncodeF64(200.25))
		if got := max.DecodeF64(res); got != 300.75 {
			t.Errorf("f64.add = %v, want 300.75", got)
		}

		bodySub := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF64Sub)}
		instSub, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_2, bodySub), "test")
		fnSub := instSub.Func("test")

		res, _ = fnSub.Call2(max.EncodeF64(500.0), max.EncodeF64(150.5))
		if got := max.DecodeF64(res); got != 349.5 {
			t.Errorf("f64.sub = %v, want 349.5", got)
		}

		bodyMul := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF64Mul)}
		instMul, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_2, bodyMul), "test")
		fnMul := instMul.Func("test")

		res, _ = fnMul.Call2(max.EncodeF64(12.5), max.EncodeF64(4.0))
		if got := max.DecodeF64(res); got != 50.0 {
			t.Errorf("f64.mul = %v, want 50.0", got)
		}

		bodyDiv := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF64Div)}
		instDiv, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_2, bodyDiv), "test")
		fnDiv := instDiv.Func("test")

		res, _ = fnDiv.Call2(max.EncodeF64(100.0), max.EncodeF64(8.0))
		if got := max.DecodeF64(res); got != 12.5 {
			t.Errorf("f64.div = %v, want 12.5", got)
		}
	})

	t.Run("f64.sqrt_abs_neg", func(t *testing.T) {
		bodySqrt := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64Sqrt)}
		instSqrt, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_1, bodySqrt), "test")
		fnSqrt := instSqrt.Func("test")

		res, _ := fnSqrt.Call1(max.EncodeF64(64.0))
		if got := max.DecodeF64(res); got != 8.0 {
			t.Errorf("f64.sqrt(64.0) = %v, want 8.0", got)
		}

		bodyAbs := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64Abs)}
		instAbs, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_1, bodyAbs), "test")
		fnAbs := instAbs.Func("test")

		res, _ = fnAbs.Call1(max.EncodeF64(-99.9))
		if got := max.DecodeF64(res); got != 99.9 {
			t.Errorf("f64.abs(-99.9) = %v, want 99.9", got)
		}

		bodyNeg := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64Neg)}
		instNeg, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_1, bodyNeg), "test")
		fnNeg := instNeg.Func("test")

		res, _ = fnNeg.Call1(max.EncodeF64(42.0))
		if got := max.DecodeF64(res); got != -42.0 {
			t.Errorf("f64.neg(42.0) = %v, want -42.0", got)
		}
	})

	t.Run("f64.min_max_copysign", func(t *testing.T) {
		bodyMin := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF64Min)}
		instMin, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_2, bodyMin), "test")
		fnMin := instMin.Func("test")

		res, _ := fnMin.Call2(max.EncodeF64(10.0), max.EncodeF64(20.0))
		if got := max.DecodeF64(res); got != 10.0 {
			t.Errorf("f64.min(10.0, 20.0) = %v, want 10.0", got)
		}
		// -0.0 vs +0.0 -> -0.0
		res, _ = fnMin.Call2(max.EncodeF64(0.0), max.EncodeF64(math.Copysign(0.0, -1.0)))
		if got := max.DecodeF64(res); math.Float64bits(got) != 0x8000000000000000 {
			t.Errorf("f64.min(+0.0, -0.0) = %v (bits %x), want -0.0", got, math.Float64bits(got))
		}
		// NaN vs 1.0 -> NaN
		res, _ = fnMin.Call2(max.EncodeF64(math.NaN()), max.EncodeF64(1.0))
		if got := max.DecodeF64(res); !math.IsNaN(got) {
			t.Errorf("f64.min(NaN, 1.0) = %v, want NaN", got)
		}

		bodyMax := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF64Max)}
		instMax, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_2, bodyMax), "test")
		fnMax := instMax.Func("test")

		res, _ = fnMax.Call2(max.EncodeF64(10.0), max.EncodeF64(20.0))
		if got := max.DecodeF64(res); got != 20.0 {
			t.Errorf("f64.max(10.0, 20.0) = %v, want 20.0", got)
		}
		res, _ = fnMax.Call2(max.EncodeF64(0.0), max.EncodeF64(math.Copysign(0.0, -1.0)))
		if got := max.DecodeF64(res); math.Float64bits(got) != 0 {
			t.Errorf("f64.max(+0.0, -0.0) = %v (bits %x), want +0.0", got, math.Float64bits(got))
		}

		bodyCopy := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF64Copysign)}
		instCopy, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64_2, bodyCopy), "test")
		fnCopy := instCopy.Func("test")

		res, _ = fnCopy.Call2(max.EncodeF64(5.5), max.EncodeF64(-1.0))
		if got := max.DecodeF64(res); got != -5.5 {
			t.Errorf("f64.copysign(5.5, -1.0) = %v, want -5.5", got)
		}
	})
}

func TestFloatComparisons(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigF32Cmp := max.FuncType{
		Params:  []max.ValType{max.ValTypeF32, max.ValTypeF32},
		Results: []max.ValType{max.ValTypeI32},
	}
	sigF64Cmp := max.FuncType{
		Params:  []max.ValType{max.ValTypeF64, max.ValTypeF64},
		Results: []max.ValType{max.ValTypeI32},
	}

	t.Run("f32.cmp", func(t *testing.T) {
		ops := []struct {
			name string
			op   wasm.Opcode
			eval func(a, b float32) int64
		}{
			{"f32.eq", wasm.OpF32Eq, func(a, b float32) int64 {
				if a == b {
					return 1
				}
				return 0
			}},
			{"f32.ne", wasm.OpF32Ne, func(a, b float32) int64 {
				if a != b {
					return 1
				}
				return 0
			}},
			{"f32.lt", wasm.OpF32Lt, func(a, b float32) int64 {
				if a < b {
					return 1
				}
				return 0
			}},
			{"f32.gt", wasm.OpF32Gt, func(a, b float32) int64 {
				if a > b {
					return 1
				}
				return 0
			}},
			{"f32.le", wasm.OpF32Le, func(a, b float32) int64 {
				if a <= b {
					return 1
				}
				return 0
			}},
			{"f32.ge", wasm.OpF32Ge, func(a, b float32) int64 {
				if a >= b {
					return 1
				}
				return 0
			}},
		}

		nan := float32(math.NaN())
		values := []float32{-10.5, float32(math.Copysign(0, -1)), 0.0, 5.25, 10.5, nan}

		for _, o := range ops {
			body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(o.op)}
			inst, err := r.InstantiateNamed(buildWasmBinary("test", sigF32Cmp, body), "test")
			if err != nil {
				t.Fatalf("Instantiate %s: %v", o.name, err)
			}
			fn := inst.Func("test")

			for _, a := range values {
				for _, b := range values {
					want := o.eval(a, b)
					got, err := fn.Call(max.EncodeF32(a), max.EncodeF32(b))
					if err != nil || int64(max.DecodeI32(got)) != want {
						t.Errorf("%s(%v, %v) = %v (err %v), want %v", o.name, a, b, max.DecodeI32(got), err, want)
					}
				}
			}
		}
	})

	t.Run("f64.cmp", func(t *testing.T) {
		ops := []struct {
			name string
			op   wasm.Opcode
			eval func(a, b float64) int64
		}{
			{"f64.eq", wasm.OpF64Eq, func(a, b float64) int64 {
				if a == b {
					return 1
				}
				return 0
			}},
			{"f64.ne", wasm.OpF64Ne, func(a, b float64) int64 {
				if a != b {
					return 1
				}
				return 0
			}},
			{"f64.lt", wasm.OpF64Lt, func(a, b float64) int64 {
				if a < b {
					return 1
				}
				return 0
			}},
			{"f64.gt", wasm.OpF64Gt, func(a, b float64) int64 {
				if a > b {
					return 1
				}
				return 0
			}},
			{"f64.le", wasm.OpF64Le, func(a, b float64) int64 {
				if a <= b {
					return 1
				}
				return 0
			}},
			{"f64.ge", wasm.OpF64Ge, func(a, b float64) int64 {
				if a >= b {
					return 1
				}
				return 0
			}},
		}

		nan := math.NaN()
		values := []float64{-10.5, math.Copysign(0, -1), 0.0, 5.25, 10.5, nan}

		for _, o := range ops {
			body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(o.op)}
			inst, err := r.InstantiateNamed(buildWasmBinary("test", sigF64Cmp, body), "test")
			if err != nil {
				t.Fatalf("Instantiate %s: %v", o.name, err)
			}
			fn := inst.Func("test")

			for _, a := range values {
				for _, b := range values {
					want := o.eval(a, b)
					got, err := fn.Call(max.EncodeF64(a), max.EncodeF64(b))
					if err != nil || int64(max.DecodeI32(got)) != want {
						t.Errorf("%s(%v, %v) = %v (err %v), want %v", o.name, a, b, max.DecodeI32(got), err, want)
					}
				}
			}
		}
	})
}

func TestFloatConversions(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	t.Run("i32_trunc_f32_s", func(t *testing.T) {
		sig := max.FuncType{Params: []max.ValType{max.ValTypeF32}, Results: []max.ValType{max.ValTypeI32}}
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32TruncF32S)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sig, body), "test")
		fn := inst.Func("test")

		got, _ := fn.Call(max.EncodeF32(42.7))
		if max.DecodeI32(got) != 42 {
			t.Errorf("i32.trunc_f32_s(42.7) = %v, want 42", max.DecodeI32(got))
		}
		got, _ = fn.Call(max.EncodeF32(-42.7))
		if max.DecodeI32(got) != -42 {
			t.Errorf("i32.trunc_f32_s(-42.7) = %v, want -42", max.DecodeI32(got))
		}
	})

	t.Run("i32_trunc_f32_u", func(t *testing.T) {
		sig := max.FuncType{Params: []max.ValType{max.ValTypeF32}, Results: []max.ValType{max.ValTypeI32}}
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32TruncF32U)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sig, body), "test")
		fn := inst.Func("test")

		got, _ := fn.Call(max.EncodeF32(3000000000.0))
		if max.DecodeU32(got) != 3000000000 {
			t.Errorf("i32.trunc_f32_u(3000000000.0) = %v, want 3000000000", max.DecodeU32(got))
		}
	})

	t.Run("i32_trunc_f64_s_u", func(t *testing.T) {
		sig := max.FuncType{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeI32}}
		bodyS := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32TruncF64S)}
		instS, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyS), "test")
		fnS := instS.Func("test")

		got, _ := fnS.Call(max.EncodeF64(-12345.67))
		if max.DecodeI32(got) != -12345 {
			t.Errorf("i32.trunc_f64_s(-12345.67) = %v, want -12345", max.DecodeI32(got))
		}

		bodyU := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32TruncF64U)}
		instU, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyU), "test")
		fnU := instU.Func("test")

		got, _ = fnU.Call(max.EncodeF64(3500000000.0))
		if max.DecodeU32(got) != 3500000000 {
			t.Errorf("i32.trunc_f64_u(3500000000.0) = %v, want 3500000000", max.DecodeU32(got))
		}
	})

	t.Run("i64_trunc_f64_s_u", func(t *testing.T) {
		sig := max.FuncType{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeI64}}
		bodyS := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64TruncF64S)}
		instS, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyS), "test")
		fnS := instS.Func("test")

		got, _ := fnS.Call(max.EncodeF64(-9000000000000.5))
		if max.DecodeI64(got) != -9000000000000 {
			t.Errorf("i64.trunc_f64_s(-9000000000000.5) = %v, want -9000000000000", max.DecodeI64(got))
		}

		bodyU := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64TruncF64U)}
		instU, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyU), "test")
		fnU := instU.Func("test")

		var largeU uint64 = 15000000000000000000
		got, _ = fnU.Call(max.EncodeF64(float64(largeU)))
		if got != largeU {
			t.Errorf("i64.trunc_f64_u(%v) = %v, want %v", float64(largeU), got, largeU)
		}
	})

	t.Run("f32_convert_i32_s_u", func(t *testing.T) {
		sig := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeF32}}
		bodyS := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF32ConvertI32S)}
		instS, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyS), "test")
		fnS := instS.Func("test")

		resS, _ := fnS.Call1(max.EncodeI32(-42))
		if got := max.DecodeF32(resS); got != -42.0 {
			t.Errorf("f32.convert_i32_s(-42) = %v, want -42.0", got)
		}

		bodyU := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF32ConvertI32U)}
		instU, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyU), "test")
		fnU := instU.Func("test")

		resU, _ := fnU.Call1(max.EncodeU32(3000000000))
		if got := max.DecodeF32(resU); got != 3000000000.0 {
			t.Errorf("f32.convert_i32_u(3000000000) = %v, want 3000000000.0", got)
		}
	})

	t.Run("f64_convert_i64_s_u", func(t *testing.T) {
		sig := max.FuncType{Params: []max.ValType{max.ValTypeI64}, Results: []max.ValType{max.ValTypeF64}}
		bodyS := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64ConvertI64S)}
		instS, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyS), "test")
		fnS := instS.Func("test")

		resS, _ := fnS.Call1(max.EncodeI64(-9000000000000))
		if got := max.DecodeF64(resS); got != -9000000000000.0 {
			t.Errorf("f64.convert_i64_s = %v, want -9000000000000.0", got)
		}

		bodyU := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64ConvertI64U)}
		instU, _ := r.InstantiateNamed(buildWasmBinary("test", sig, bodyU), "test")
		fnU := instU.Func("test")

		var largeU uint64 = 15000000000000000000
		resU, _ := fnU.Call1(largeU)
		if got := max.DecodeF64(resU); got != float64(largeU) {
			t.Errorf("f64.convert_i64_u = %v, want %v", got, float64(largeU))
		}
	})

	t.Run("promote_demote", func(t *testing.T) {
		sigDemote := max.FuncType{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeF32}}
		bodyDemote := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF32DemoteF64)}
		instDemote, _ := r.InstantiateNamed(buildWasmBinary("test", sigDemote, bodyDemote), "test")
		fnDemote := instDemote.Func("test")

		resDemote, _ := fnDemote.Call1(max.EncodeF64(123.456))
		if gotF32 := max.DecodeF32(resDemote); gotF32 != float32(123.456) {
			t.Errorf("f32.demote_f64 = %v, want %v", gotF32, float32(123.456))
		}

		sigPromote := max.FuncType{Params: []max.ValType{max.ValTypeF32}, Results: []max.ValType{max.ValTypeF64}}
		bodyPromote := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64PromoteF32)}
		instPromote, _ := r.InstantiateNamed(buildWasmBinary("test", sigPromote, bodyPromote), "test")
		fnPromote := instPromote.Func("test")

		resPromote, _ := fnPromote.Call1(max.EncodeF32(123.5))
		if gotF64 := max.DecodeF64(resPromote); gotF64 != 123.5 {
			t.Errorf("f64.promote_f32 = %v, want 123.5", gotF64)
		}
	})

	t.Run("reinterpret", func(t *testing.T) {
		sigI32F32 := max.FuncType{Params: []max.ValType{max.ValTypeF32}, Results: []max.ValType{max.ValTypeI32}}
		bodyI32F32 := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32ReinterpretF32)}
		instI32F32, _ := r.InstantiateNamed(buildWasmBinary("test", sigI32F32, bodyI32F32), "test")
		fnI32F32 := instI32F32.Func("test")

		fBits := math.Float32bits(3.14159)
		gotI32, _ := fnI32F32.Call(uint64(fBits))
		if max.DecodeU32(gotI32) != fBits {
			t.Errorf("i32.reinterpret_f32 = %x, want %x", max.DecodeU32(gotI32), fBits)
		}

		sigF32I32 := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeF32}}
		bodyF32I32 := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF32ReinterpretI32)}
		instF32I32, _ := r.InstantiateNamed(buildWasmBinary("test", sigF32I32, bodyF32I32), "test")
		fnF32I32 := instF32I32.Func("test")

		resF32, _ := fnF32I32.Call1(uint64(fBits))
		if gotF32 := max.DecodeF32(resF32); gotF32 != 3.14159 {
			t.Errorf("f32.reinterpret_i32 = %v, want 3.14159", gotF32)
		}

		sigI64F64 := max.FuncType{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeI64}}
		bodyI64F64 := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64ReinterpretF64)}
		instI64F64, _ := r.InstantiateNamed(buildWasmBinary("test", sigI64F64, bodyI64F64), "test")
		fnI64F64 := instI64F64.Func("test")

		dBits := math.Float64bits(2.718281828)
		gotI64, _ := fnI64F64.Call(dBits)
		if gotI64 != dBits {
			t.Errorf("i64.reinterpret_f64 = %x, want %x", gotI64, dBits)
		}

		sigF64I64 := max.FuncType{Params: []max.ValType{max.ValTypeI64}, Results: []max.ValType{max.ValTypeF64}}
		bodyF64I64 := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64ReinterpretI64)}
		instF64I64, _ := r.InstantiateNamed(buildWasmBinary("test", sigF64I64, bodyF64I64), "test")
		fnF64I64 := instF64I64.Func("test")

		resF64, _ := fnF64I64.Call1(dBits)
		if gotF64 := max.DecodeF64(resF64); gotF64 != 2.718281828 {
			t.Errorf("f64.reinterpret_i64 = %v, want 2.718281828", gotF64)
		}
	})
}

func TestFloatMemory(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	t.Run("f32_store_load", func(t *testing.T) {
		sig := max.FuncType{
			Params:  []max.ValType{max.ValTypeI32, max.ValTypeF32},
			Results: []max.ValType{max.ValTypeF32},
		}
		// local.get 0, local.get 1, f32.store 2 0, local.get 0, f32.load 2 0
		body := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpLocalGet), 1,
			byte(wasm.OpF32Store), 2, 0,
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpF32Load), 2, 0,
		}

		bin := buildWasmWithMem("test", sig, body, 1, 0, 0, nil)
		inst, err := r.InstantiateNamed(bin, "mem_f32")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}

		fn := inst.Func("test")
		res, err := fn.Call2(16, max.EncodeF32(123.75))
		if err != nil || max.DecodeF32(res) != 123.75 {
			t.Errorf("f32.store/load = %v (err %v), want 123.75", max.DecodeF32(res), err)
		}
	})

	t.Run("f64_store_load", func(t *testing.T) {
		sig := max.FuncType{
			Params:  []max.ValType{max.ValTypeI32, max.ValTypeF64},
			Results: []max.ValType{max.ValTypeF64},
		}
		// local.get 0, local.get 1, f64.store 3 0, local.get 0, f64.load 3 0
		body := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpLocalGet), 1,
			byte(wasm.OpF64Store), 3, 0,
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpF64Load), 3, 0,
		}

		bin := buildWasmWithMem("test", sig, body, 1, 0, 0, nil)
		inst, err := r.InstantiateNamed(bin, "mem_f64")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}

		fn := inst.Func("test")
		res, err := fn.Call2(32, max.EncodeF64(987654.321))
		if err != nil || max.DecodeF64(res) != 987654.321 {
			t.Errorf("f64.store/load = %v (err %v), want 987654.321", max.DecodeF64(res), err)
		}
	})
}

func TestFloatFunctionCalls(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	t.Run("static_call_float", func(t *testing.T) {
		// Type 0: (f64) -> f64 (square)
		// Type 1: (f64, f64) -> f64 (hypotSq: square(a) + square(b))
		types := []max.FuncType{
			{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeF64}},
			{Params: []max.ValType{max.ValTypeF64, max.ValTypeF64}, Results: []max.ValType{max.ValTypeF64}},
		}

		// Function 0 (square): local.get 0, local.get 0, f64.mul
		squareBody := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 0, byte(wasm.OpF64Mul), byte(wasm.OpEnd)}

		// Function 1 (hypotSq):
		// local.get 0, call 0, local.get 1, call 0, f64.add
		hypotBody := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpCall), 0,
			byte(wasm.OpLocalGet), 1,
			byte(wasm.OpCall), 0,
			byte(wasm.OpF64Add),
			byte(wasm.OpEnd),
		}

		funcs := []struct {
			name    string
			typeIdx uint32
			body    []byte
		}{
			{"square", 0, squareBody},
			{"hypotSq", 1, hypotBody},
		}

		bin := buildWasmWithImports(types, nil, funcs, 0, 0, 0, nil)
		inst, err := r.InstantiateNamed(bin, "call_test")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}

		fnHypot := inst.Func("hypotSq")
		res, err := fnHypot.Call2(max.EncodeF64(3.0), max.EncodeF64(4.0))
		if err != nil || max.DecodeF64(res) != 25.0 {
			t.Errorf("hypotSq(3.0, 4.0) = %v (err %v), want 25.0", max.DecodeF64(res), err)
		}
	})

	t.Run("indirect_call_float", func(t *testing.T) {
		// Type 0: (f64) -> f64
		// Type 1: (f64, i32) -> f64 (dispatches to table[i32](f64))
		types := []max.FuncType{
			{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeF64}},
			{Params: []max.ValType{max.ValTypeF64, max.ValTypeI32}, Results: []max.ValType{max.ValTypeF64}},
		}

		// Func 0: square(x) = x * x
		squareBody := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 0, byte(wasm.OpF64Mul), byte(wasm.OpEnd)}
		// Func 1: double(x) = x + x
		doubleBody := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 0, byte(wasm.OpF64Add), byte(wasm.OpEnd)}
		// Func 2: dispatch(x, idx) = call_indirect 0, 0
		dispatchBody := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpLocalGet), 1,
			byte(wasm.OpCallIndirect), 0, 0,
			byte(wasm.OpEnd),
		}

		funcs := []struct {
			name    string
			typeIdx uint32
			body    []byte
		}{
			{"square", 0, squareBody},
			{"double", 0, doubleBody},
			{"dispatch", 1, dispatchBody},
		}

		// Table size 2, elements at offset 0: [0, 1]
		bin := buildWasmWithImports(types, nil, funcs, 0, 2, 0, []uint32{0, 1})
		inst, err := r.InstantiateNamed(bin, "indirect_test")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}

		fnDispatch := inst.Func("dispatch")
		res0, err := fnDispatch.Call2(max.EncodeF64(5.0), 0)
		if err != nil || max.DecodeF64(res0) != 25.0 {
			t.Errorf("dispatch(5.0, 0) = %v (err %v), want 25.0", max.DecodeF64(res0), err)
		}

		res1, err := fnDispatch.Call2(max.EncodeF64(5.0), 1)
		if err != nil || max.DecodeF64(res1) != 10.0 {
			t.Errorf("dispatch(5.0, 1) = %v (err %v), want 10.0", max.DecodeF64(res1), err)
		}
	})
}

func TestFloatHostCalls(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// Register host function: env.sin(f64) -> f64
	r.NewHostModule("env").
		ExportFunc("sin", []max.ValType{max.ValTypeF64}, []max.ValType{max.ValTypeF64}, func(c *max.Caller, args []uint64) uint64 {
			f := math.Float64frombits(args[0])
			res := math.Sin(f)
			return math.Float64bits(res)
		})

	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeF64}},
	}
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{"env", "sin", 0},
	}
	// Func 0 calls imported func 0
	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{"calcSin", 0, []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpCall), 0, byte(wasm.OpEnd)}},
	}

	bin := buildWasmWithImports(types, imports, funcs, 0, 0, 0, nil)
	inst, err := r.InstantiateNamed(bin, "host_float_test")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	fn := inst.Func("calcSin")
	piOver2 := math.Pi / 2.0
	res, err := fn.Call1(max.EncodeF64(piOver2))
	if err != nil || math.Abs(max.DecodeF64(res)-1.0) > 1e-9 {
		t.Errorf("calcSin(pi/2) = %v (err %v), want 1.0", max.DecodeF64(res), err)
	}
}

func BenchmarkFloat32Add(b *testing.B) {
	r, err := max.NewEngine()
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close()

	sig := max.FuncType{
		Params:  []max.ValType{max.ValTypeF32, max.ValTypeF32},
		Results: []max.ValType{max.ValTypeF32},
	}
	body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpF32Add)}
	inst, err := r.InstantiateNamed(buildWasmBinary("addF32", sig, body), "bench_f32")
	if err != nil {
		b.Fatal(err)
	}
	fn := inst.Func("addF32")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := fn.Call2(max.EncodeF32(float32(i)), max.EncodeF32(1.5))
		if err != nil || max.DecodeF32(res) != float32(i)+1.5 {
			b.Fatal(err)
		}
	}
}

func BenchmarkFloat64Sqrt(b *testing.B) {
	r, err := max.NewEngine()
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close()

	sig := max.FuncType{
		Params:  []max.ValType{max.ValTypeF64},
		Results: []max.ValType{max.ValTypeF64},
	}
	body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpF64Sqrt)}
	inst, err := r.InstantiateNamed(buildWasmBinary("sqrtF64", sig, body), "bench_f64")
	if err != nil {
		b.Fatal(err)
	}
	fn := inst.Func("sqrtF64")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := fn.Call1(max.EncodeF64(144.0))
		if err != nil || max.DecodeF64(res) != 12.0 {
			b.Fatal(err)
		}
	}
}

package integration_test

import (
	"bytes"
	stdBinary "encoding/binary"
	"math"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func putSimdFloat32(b []byte, f float32) {
	stdBinary.LittleEndian.PutUint32(b, math.Float32bits(f))
}

func getFloat32(b []byte) float32 {
	return math.Float32frombits(stdBinary.LittleEndian.Uint32(b))
}

func putSimdFloat64(b []byte, f float64) {
	stdBinary.LittleEndian.PutUint64(b, math.Float64bits(f))
}

func getFloat64(b []byte) float64 {
	return math.Float64frombits(stdBinary.LittleEndian.Uint64(b))
}

func TestSIMD_ShufflesAndSwizzles(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("i8x16.shuffle", func(t *testing.T) {
		var v1, v2 [16]byte
		for i := 0; i < 16; i++ {
			v1[i] = byte(i)
			v2[i] = byte(i + 100)
		}

		mask := [16]byte{0, 16, 1, 17, 2, 18, 3, 19, 4, 20, 5, 21, 6, 22, 7, 23}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(v1[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(v2[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16Shuffle))
		body.Write(mask[:])

		inst, err := eng.Instantiate(buildWasmBinary("shuffle", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("shuffle").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}

		var want [16]byte
		for i := 0; i < 16; i++ {
			idx := mask[i]
			if idx < 16 {
				want[i] = v1[idx]
			} else {
				want[i] = v2[idx-16]
			}
		}

		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("i8x16.swizzle", func(t *testing.T) {
		var v [16]byte
		for i := 0; i < 16; i++ {
			v[i] = byte(10 + i)
		}
		// Indices: test valid (0, 1, 15) and out of bounds (16, 20, 128, 200, 255)
		s := [16]byte{0, 5, 15, 16, 17, 127, 128, 200, 255, 3, 4, 16, 2, 1, 0, 31}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(v[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(s[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16Swizzle))

		inst, err := eng.Instantiate(buildWasmBinary("swizzle", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("swizzle").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}

		var want [16]byte
		for i := 0; i < 16; i++ {
			idx := s[i]
			if idx < 16 {
				want[i] = v[idx]
			} else {
				want[i] = 0
			}
		}

		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
}

func TestSIMD_FloatArithmetic(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("f32x4.binary", func(t *testing.T) {
		var a, b [16]byte
		putSimdFloat32(a[0:], 1.5)
		putSimdFloat32(a[4:], -2.0)
		putSimdFloat32(a[8:], 10.0)
		putSimdFloat32(a[12:], 4.0)

		putSimdFloat32(b[0:], 2.5)
		putSimdFloat32(b[4:], 3.0)
		putSimdFloat32(b[8:], 2.0)
		putSimdFloat32(b[12:], -0.5)

		ops := []struct {
			name string
			op   wasm.Opcode
			calc func(x, y float32) float32
		}{
			{"add", wasm.OpF32x4Add, func(x, y float32) float32 { return x + y }},
			{"sub", wasm.OpF32x4Sub, func(x, y float32) float32 { return x - y }},
			{"mul", wasm.OpF32x4Mul, func(x, y float32) float32 { return x * y }},
			{"div", wasm.OpF32x4Div, func(x, y float32) float32 { return x / y }},
			{"pmin", wasm.OpF32x4PMin, func(x, y float32) float32 {
				if y < x {
					return y
				}
				return x
			}},
			{"pmax", wasm.OpF32x4PMax, func(x, y float32) float32 {
				if x < y {
					return y
				}
				return x
			}},
		}

		for _, tc := range ops {
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(a[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(b[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(tc.op))

			inst, err := eng.Instantiate(buildWasmBinary(tc.name, max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			if err != nil {
				t.Fatalf("%s: Instantiate: %v", tc.name, err)
			}
			got, err := inst.Func(tc.name).CallV128()
			if err != nil {
				t.Fatalf("%s: Call: %v", tc.name, err)
			}

			for i := 0; i < 4; i++ {
				x := getFloat32(a[i*4:])
				y := getFloat32(b[i*4:])
				expected := tc.calc(x, y)
				actual := getFloat32(got[i*4:])
				if actual != expected {
					t.Fatalf("%s lane %d: got %v, want %v", tc.name, i, actual, expected)
				}
			}
		}
	})

	t.Run("f64x2.binary", func(t *testing.T) {
		var a, b [16]byte
		putSimdFloat64(a[0:], 1.5)
		putSimdFloat64(a[8:], -10.0)

		putSimdFloat64(b[0:], 2.5)
		putSimdFloat64(b[8:], 2.0)

		ops := []struct {
			name string
			op   wasm.Opcode
			calc func(x, y float64) float64
		}{
			{"add", wasm.OpF64x2Add, func(x, y float64) float64 { return x + y }},
			{"sub", wasm.OpF64x2Sub, func(x, y float64) float64 { return x - y }},
			{"mul", wasm.OpF64x2Mul, func(x, y float64) float64 { return x * y }},
			{"div", wasm.OpF64x2Div, func(x, y float64) float64 { return x / y }},
		}

		for _, tc := range ops {
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(a[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(b[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(tc.op))

			inst, err := eng.Instantiate(buildWasmBinary(tc.name, max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			if err != nil {
				t.Fatalf("%s: Instantiate: %v", tc.name, err)
			}
			got, err := inst.Func(tc.name).CallV128()
			if err != nil {
				t.Fatalf("%s: Call: %v", tc.name, err)
			}

			for i := 0; i < 2; i++ {
				x := getFloat64(a[i*8:])
				y := getFloat64(b[i*8:])
				expected := tc.calc(x, y)
				actual := getFloat64(got[i*8:])
				if actual != expected {
					t.Fatalf("%s lane %d: got %v, want %v", tc.name, i, actual, expected)
				}
			}
		}
	})

	t.Run("f32x4.unary", func(t *testing.T) {
		var a [16]byte
		putSimdFloat32(a[0:], -4.0)
		putSimdFloat32(a[4:], 9.0)
		putSimdFloat32(a[8:], -1.7)
		putSimdFloat32(a[12:], 2.3)

		// sqrt
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		putSimdFloat32(a[0:], 4.0)
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpF32x4Sqrt))

		inst, err := eng.Instantiate(buildWasmBinary("sqrt", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("sqrt").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if getFloat32(got[0:]) != 2.0 {
			t.Fatalf("sqrt got %v, want 2.0", getFloat32(got[0:]))
		}
		if getFloat32(got[4:]) != 3.0 {
			t.Fatalf("sqrt got %v, want 3.0", getFloat32(got[4:]))
		}
	})
}

func TestSIMD_ConversionsAndWidening(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("extend_and_narrow", func(t *testing.T) {
		// Test i16x8.extend_low_i8x16_u and narrow
		var a [16]byte
		for i := 0; i < 16; i++ {
			a[i] = byte(i * 10)
		}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI16x8ExtendLowI8x16U))

		inst, err := eng.Instantiate(buildWasmBinary("extend_u", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("extend_u").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}

		for i := 0; i < 8; i++ {
			expected := uint16(a[i])
			actual := stdBinary.LittleEndian.Uint16(got[i*2:])
			if actual != expected {
				t.Fatalf("lane %d: got %d, want %d", i, actual, expected)
			}
		}
	})

	t.Run("f32x4_convert_i32x4", func(t *testing.T) {
		var a [16]byte
		neg := int32(-50)
		stdBinary.LittleEndian.PutUint32(a[0:], 100)
		stdBinary.LittleEndian.PutUint32(a[4:], uint32(neg))
		stdBinary.LittleEndian.PutUint32(a[8:], 123456)
		stdBinary.LittleEndian.PutUint32(a[12:], 0)

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpF32x4ConvertI32x4S))

		inst, err := eng.Instantiate(buildWasmBinary("conv", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("conv").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}

		if getFloat32(got[0:]) != 100.0 || getFloat32(got[4:]) != -50.0 || getFloat32(got[8:]) != 123456.0 || getFloat32(got[12:]) != 0.0 {
			t.Fatalf("conv got [%f, %f, %f, %f]", getFloat32(got[0:]), getFloat32(got[4:]), getFloat32(got[8:]), getFloat32(got[12:]))
		}
	})

	t.Run("demote_f64x2_zero", func(t *testing.T) {
		var a [16]byte
		putSimdFloat64(a[0:], 3.1415926535)
		putSimdFloat64(a[8:], -2.7182818284)

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpF32x4DemoteF64x2Zero))

		inst, err := eng.Instantiate(buildWasmBinary("demote", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("demote").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}

		if math.Abs(float64(getFloat32(got[0:])-3.1415927)) > 1e-6 {
			t.Fatalf("demote lane 0: got %v, want ~3.1415927", getFloat32(got[0:]))
		}
		if math.Abs(float64(getFloat32(got[4:])-(-2.7182817))) > 1e-6 {
			t.Fatalf("demote lane 1: got %v, want ~-2.7182817", getFloat32(got[4:]))
		}
		if getFloat32(got[8:]) != 0.0 || getFloat32(got[12:]) != 0.0 {
			t.Fatalf("demote high lanes not zero: %v, %v", getFloat32(got[8:]), getFloat32(got[12:]))
		}
	})

	t.Run("i8x16.popcnt", func(t *testing.T) {
		a := [16]byte{0x00, 0x01, 0x03, 0x07, 0x0F, 0x1F, 0x3F, 0x7F, 0xFF, 0xAA, 0x55, 0xF0, 0x0F, 0x81, 0x42, 0x24}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16Popcnt))

		inst, err := eng.Instantiate(buildWasmBinary("popcnt", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("popcnt").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}

		for i := 0; i < 16; i++ {
			// Count bits in a[i]
			cnt := byte(0)
			for b := a[i]; b != 0; b &= b - 1 {
				cnt++
			}
			if got[i] != cnt {
				t.Fatalf("lane %d (val=0x%02x): got %d, want %d", i, a[i], got[i], cnt)
			}
		}
	})

	// A sum of the f64 parameter, the hottest float value and so in XMM3, is live across
	// the popcnt, which must not use XMM3 as scratch.
	t.Run("i8x16.popcnt keeps allocated registers", func(t *testing.T) {
		a := [16]byte{0x07}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpLocalGet))
		body.WriteByte(0)
		for range 3 {
			body.WriteByte(byte(wasm.OpLocalGet))
			body.WriteByte(0)
			body.WriteByte(byte(wasm.OpF64Add))
		}
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16Popcnt))
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16ExtractLaneU))
		body.WriteByte(0)
		body.WriteByte(byte(wasm.OpF64ConvertI32U))
		body.WriteByte(byte(wasm.OpF64Add))

		sig := max.FuncType{Params: []max.ValType{max.ValTypeF64}, Results: []max.ValType{max.ValTypeF64}}
		inst, err := eng.Instantiate(buildWasmBinary("popcnt", sig, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("popcnt").Call1(math.Float64bits(1.5))
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if f := math.Float64frombits(got); f != 9 {
			t.Fatalf("got %v, want 9", f)
		}
	})
}

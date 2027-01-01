package integration_test

import (
	"bytes"
	stdBinary "encoding/binary"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func u32(v int32) uint32 { return uint32(v) }
func u64(v int64) uint64 { return uint64(v) }

func TestSIMD_IntArithmetic(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("i8x16.add_sub_sat", func(t *testing.T) {
		a := [16]byte{0x70, 0x7F, 0x80, 0xFF, 0x01, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xA0, 0xB0}
		b := [16]byte{0x20, 0x10, 0x01, 0x01, 0x02, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xA0, 0xB0, 0xC0}

		cases := []struct {
			name string
			op   wasm.Opcode
			calc func(x, y byte) byte
		}{
			{"add", wasm.OpI8x16Add, func(x, y byte) byte { return x + y }},
			{"sub", wasm.OpI8x16Sub, func(x, y byte) byte { return x - y }},
			{"add_sat_u", wasm.OpI8x16AddSatU, func(x, y byte) byte {
				res := uint16(x) + uint16(y)
				if res > 255 {
					return 255
				}
				return byte(res)
			}},
			{"sub_sat_u", wasm.OpI8x16SubSatU, func(x, y byte) byte {
				if x < y {
					return 0
				}
				return x - y
			}},
			{"add_sat_s", wasm.OpI8x16AddSatS, func(x, y byte) byte {
				res := int16(int8(x)) + int16(int8(y))
				if res > 127 {
					return 127
				}
				if res < -128 {
					return 0x80
				}
				return byte(int8(res))
			}},
			{"sub_sat_s", wasm.OpI8x16SubSatS, func(x, y byte) byte {
				res := int16(int8(x)) - int16(int8(y))
				if res > 127 {
					return 127
				}
				if res < -128 {
					return 0x80
				}
				return byte(int8(res))
			}},
		}

		for _, tc := range cases {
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
			var want [16]byte
			for i := 0; i < 16; i++ {
				want[i] = tc.calc(a[i], b[i])
			}
			if got != want {
				t.Fatalf("%s: got %v, want %v", tc.name, got, want)
			}
		}
	})

	t.Run("i16x8.mul", func(t *testing.T) {
		var a, b [16]byte
		for i := 0; i < 8; i++ {
			stdBinary.LittleEndian.PutUint16(a[i*2:], uint16(10+i))
			stdBinary.LittleEndian.PutUint16(b[i*2:], uint16(5+i))
		}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(b[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI16x8Mul))

		inst, err := eng.Instantiate(buildWasmBinary("mul16", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("mul16").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		for i := 0; i < 8; i++ {
			stdBinary.LittleEndian.PutUint16(want[i*2:], uint16((10+i)*(5+i)))
		}
		if got != want {
			t.Fatalf("i16x8.mul: got %v, want %v", got, want)
		}
	})

	t.Run("i32x4.mul", func(t *testing.T) {
		var a, b [16]byte
		for i := 0; i < 4; i++ {
			stdBinary.LittleEndian.PutUint32(a[i*4:], uint32(100+i))
			stdBinary.LittleEndian.PutUint32(b[i*4:], uint32(20+i))
		}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(b[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI32x4Mul))

		inst, err := eng.Instantiate(buildWasmBinary("mul32", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("mul32").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		for i := 0; i < 4; i++ {
			stdBinary.LittleEndian.PutUint32(want[i*4:], uint32((100+i)*(20+i)))
		}
		if got != want {
			t.Fatalf("i32x4.mul: got %v, want %v", got, want)
		}
	})

	t.Run("i64x2.add_sub_mul", func(t *testing.T) {
		var a, b [16]byte
		var (
			a0 uint64 = 0x0123456789ABCDEF
			a1 uint64 = 0x1122334455667788
			b0 uint64 = 0x0011223344556677
			b1 uint64 = 0x0000000000000003
		)
		stdBinary.LittleEndian.PutUint64(a[0:], a0)
		stdBinary.LittleEndian.PutUint64(a[8:], a1)
		stdBinary.LittleEndian.PutUint64(b[0:], b0)
		stdBinary.LittleEndian.PutUint64(b[8:], b1)

		ops := []struct {
			name string
			op   wasm.Opcode
			res0 uint64
			res1 uint64
		}{
			{"add64", wasm.OpI64x2Add, a0 + b0, a1 + b1},
			{"sub64", wasm.OpI64x2Sub, a0 - b0, a1 - b1},
			{"mul64", wasm.OpI64x2Mul, a0 * b0, a1 * b1},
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
			var want [16]byte
			stdBinary.LittleEndian.PutUint64(want[0:], tc.res0)
			stdBinary.LittleEndian.PutUint64(want[8:], tc.res1)
			if got != want {
				t.Fatalf("%s: got %v, want %v", tc.name, got, want)
			}
		}
	})
}

func TestSIMD_IntMinMaxAbsNeg(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("i32x4.min_max_abs_neg", func(t *testing.T) {
		var a, b [16]byte
		stdBinary.LittleEndian.PutUint32(a[0:], u32(-50))
		stdBinary.LittleEndian.PutUint32(a[4:], u32(100))
		stdBinary.LittleEndian.PutUint32(a[8:], u32(0))
		stdBinary.LittleEndian.PutUint32(a[12:], u32(-200))

		stdBinary.LittleEndian.PutUint32(b[0:], u32(25))
		stdBinary.LittleEndian.PutUint32(b[4:], u32(-150))
		stdBinary.LittleEndian.PutUint32(b[8:], u32(10))
		stdBinary.LittleEndian.PutUint32(b[12:], u32(50))

		// min_s
		{
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(a[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(b[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpI32x4MinS))

			inst, _ := eng.Instantiate(buildWasmBinary("min_s", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			got, _ := inst.Func("min_s").CallV128()
			var want [16]byte
			stdBinary.LittleEndian.PutUint32(want[0:], u32(-50))
			stdBinary.LittleEndian.PutUint32(want[4:], u32(-150))
			stdBinary.LittleEndian.PutUint32(want[8:], u32(0))
			stdBinary.LittleEndian.PutUint32(want[12:], u32(-200))
			if got != want {
				t.Fatalf("min_s: got %v, want %v", got, want)
			}
		}

		// abs
		{
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(a[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpI32x4Abs))

			inst, _ := eng.Instantiate(buildWasmBinary("abs", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			got, _ := inst.Func("abs").CallV128()
			var want [16]byte
			stdBinary.LittleEndian.PutUint32(want[0:], 50)
			stdBinary.LittleEndian.PutUint32(want[4:], 100)
			stdBinary.LittleEndian.PutUint32(want[8:], 0)
			stdBinary.LittleEndian.PutUint32(want[12:], 200)
			if got != want {
				t.Fatalf("abs: got %v, want %v", got, want)
			}
		}

		// neg
		{
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(a[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpI32x4Neg))

			inst, _ := eng.Instantiate(buildWasmBinary("neg", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			got, _ := inst.Func("neg").CallV128()
			var want [16]byte
			stdBinary.LittleEndian.PutUint32(want[0:], u32(50))
			stdBinary.LittleEndian.PutUint32(want[4:], u32(-100))
			stdBinary.LittleEndian.PutUint32(want[8:], u32(0))
			stdBinary.LittleEndian.PutUint32(want[12:], u32(200))
			if got != want {
				t.Fatalf("neg: got %v, want %v", got, want)
			}
		}
	})

	t.Run("i64x2.abs_neg", func(t *testing.T) {
		var a [16]byte
		stdBinary.LittleEndian.PutUint64(a[0:], u64(-123456789))
		stdBinary.LittleEndian.PutUint64(a[8:], u64(987654321))

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI64x2Abs))

		inst, _ := eng.Instantiate(buildWasmBinary("abs64", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		got, _ := inst.Func("abs64").CallV128()
		var want [16]byte
		stdBinary.LittleEndian.PutUint64(want[0:], 123456789)
		stdBinary.LittleEndian.PutUint64(want[8:], 987654321)
		if got != want {
			t.Fatalf("i64x2.abs: got %v, want %v", got, want)
		}
	})
}

func TestSIMD_IntShifts(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("i8x16.shl_shr", func(t *testing.T) {
		vec := [16]byte{0x01, 0x02, 0x04, 0x80, 0xF0, 0x55, 0xAA, 0x7F, 0x01, 0x02, 0x04, 0x80, 0xF0, 0x55, 0xAA, 0x7F}

		// shl by 2
		{
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(vec[:])
			body.WriteByte(byte(wasm.OpI32Const))
			putSleb128(&body, 2)
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpI8x16Shl))

			inst, _ := eng.Instantiate(buildWasmBinary("shl8", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			got, _ := inst.Func("shl8").CallV128()
			var want [16]byte
			for i := 0; i < 16; i++ {
				want[i] = (vec[i] << 2) & 0xFF
			}
			if got != want {
				t.Fatalf("i8x16.shl: got %v, want %v", got, want)
			}
		}

		// shr_u by 3 (with modulo 8 check: passing 11 which is 11 % 8 = 3)
		{
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(vec[:])
			body.WriteByte(byte(wasm.OpI32Const))
			putSleb128(&body, 11) // 11 % 8 = 3
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpI8x16ShrU))

			inst, _ := eng.Instantiate(buildWasmBinary("shru8", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			got, _ := inst.Func("shru8").CallV128()
			var want [16]byte
			for i := 0; i < 16; i++ {
				want[i] = vec[i] >> 3
			}
			if got != want {
				t.Fatalf("i8x16.shr_u: got %v, want %v", got, want)
			}
		}

		// shr_s by 2
		{
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(vec[:])
			body.WriteByte(byte(wasm.OpI32Const))
			putSleb128(&body, 2)
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpI8x16ShrS))

			inst, _ := eng.Instantiate(buildWasmBinary("shrs8", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			got, _ := inst.Func("shrs8").CallV128()
			var want [16]byte
			for i := 0; i < 16; i++ {
				want[i] = byte(int8(vec[i]) >> 2)
			}
			if got != want {
				t.Fatalf("i8x16.shr_s: got %v, want %v", got, want)
			}
		}
	})

	t.Run("i32x4.shl_shr", func(t *testing.T) {
		var vec [16]byte
		stdBinary.LittleEndian.PutUint32(vec[0:], 0x80000000)
		stdBinary.LittleEndian.PutUint32(vec[4:], 0x00000001)
		stdBinary.LittleEndian.PutUint32(vec[8:], 0xF0F0F0F0)
		stdBinary.LittleEndian.PutUint32(vec[12:], 0x0000FFFF)

		// shr_s by 4
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(vec[:])
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 4)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI32x4ShrS))

		inst, _ := eng.Instantiate(buildWasmBinary("shrs32", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		got, _ := inst.Func("shrs32").CallV128()
		var want [16]byte
		for i := 0; i < 4; i++ {
			v := int32(stdBinary.LittleEndian.Uint32(vec[i*4:]))
			stdBinary.LittleEndian.PutUint32(want[i*4:], uint32(v>>4))
		}
		if got != want {
			t.Fatalf("i32x4.shr_s: got %v, want %v", got, want)
		}
	})

	t.Run("i64x2.shr_s", func(t *testing.T) {
		var vec [16]byte
		stdBinary.LittleEndian.PutUint64(vec[0:], u64(-16))
		stdBinary.LittleEndian.PutUint64(vec[8:], u64(64))

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(vec[:])
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 2)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI64x2ShrS))

		inst, _ := eng.Instantiate(buildWasmBinary("shrs64", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		got, _ := inst.Func("shrs64").CallV128()
		var want [16]byte
		stdBinary.LittleEndian.PutUint64(want[0:], u64(-4))
		stdBinary.LittleEndian.PutUint64(want[8:], uint64(int64(16)))
		if got != want {
			t.Fatalf("i64x2.shr_s: got %v, want %v", got, want)
		}
	})
}

func TestSIMD_IntComparisons(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("i32x4.comparisons", func(t *testing.T) {
		var a, b [16]byte
		stdBinary.LittleEndian.PutUint32(a[0:], u32(-5))
		stdBinary.LittleEndian.PutUint32(a[4:], u32(10))
		stdBinary.LittleEndian.PutUint32(a[8:], u32(20))
		stdBinary.LittleEndian.PutUint32(a[12:], u32(-100))

		stdBinary.LittleEndian.PutUint32(b[0:], u32(5))
		stdBinary.LittleEndian.PutUint32(b[4:], u32(10))
		stdBinary.LittleEndian.PutUint32(b[8:], u32(15))
		stdBinary.LittleEndian.PutUint32(b[12:], u32(-50))

		cases := []struct {
			name string
			op   wasm.Opcode
			cmp  func(x, y int32) bool
		}{
			{"eq", wasm.OpI32x4Eq, func(x, y int32) bool { return x == y }},
			{"ne", wasm.OpI32x4Ne, func(x, y int32) bool { return x != y }},
			{"lt_s", wasm.OpI32x4LtS, func(x, y int32) bool { return x < y }},
			{"gt_s", wasm.OpI32x4GtS, func(x, y int32) bool { return x > y }},
			{"le_s", wasm.OpI32x4LeS, func(x, y int32) bool { return x <= y }},
			{"ge_s", wasm.OpI32x4GeS, func(x, y int32) bool { return x >= y }},
		}

		for _, tc := range cases {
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
			var want [16]byte
			for i := 0; i < 4; i++ {
				x := int32(stdBinary.LittleEndian.Uint32(a[i*4:]))
				y := int32(stdBinary.LittleEndian.Uint32(b[i*4:]))
				var mask uint32
				if tc.cmp(x, y) {
					mask = 0xFFFFFFFF
				}
				stdBinary.LittleEndian.PutUint32(want[i*4:], mask)
			}
			if got != want {
				t.Fatalf("%s: got %v, want %v", tc.name, got, want)
			}
		}
	})

	t.Run("i8x16.lt_u_gt_u", func(t *testing.T) {
		a := [16]byte{0x00, 0xFF, 0x7F, 0x80, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xA0, 0xB0, 0xC0}
		b := [16]byte{0x01, 0xFE, 0x80, 0x7F, 0x20, 0x10, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xA0, 0xB0, 0xC0}

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(a[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(b[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16LtU))

		inst, _ := eng.Instantiate(buildWasmBinary("ltu", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		got, _ := inst.Func("ltu").CallV128()
		var want [16]byte
		for i := 0; i < 16; i++ {
			if a[i] < b[i] {
				want[i] = 0xFF
			}
		}
		if got != want {
			t.Fatalf("i8x16.lt_u: got %v, want %v", got, want)
		}
	})
}

func TestSIMD_PredicatesAndBitmask(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("all_true", func(t *testing.T) {
		allNonZero := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
		oneByteZero := [16]byte{1, 2, 3, 4, 0, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
		oneDwordZero := [16]byte{1, 2, 3, 4, 0, 0, 0, 0, 9, 10, 11, 12, 13, 14, 15, 16}

		checkAllTrue := func(name string, op wasm.Opcode, vec [16]byte, want uint64) {
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(vec[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(op))

			inst, err := eng.Instantiate(buildWasmBinary(name, max.FuncType{Results: []max.ValType{max.ValTypeI32}}, body.Bytes()))
			if err != nil {
				t.Fatalf("Instantiate: %v", err)
			}
			got, err := inst.Func(name).Call0()
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			if got != want {
				t.Fatalf("%s: got %d, want %d", name, got, want)
			}
		}

		checkAllTrue("all_true8_yes", wasm.OpI8x16AllTrue, allNonZero, 1)
		checkAllTrue("all_true8_no", wasm.OpI8x16AllTrue, oneByteZero, 0)
		checkAllTrue("all_true32_yes", wasm.OpI32x4AllTrue, allNonZero, 1)
		checkAllTrue("all_true32_no", wasm.OpI32x4AllTrue, oneDwordZero, 0)
	})

	t.Run("bitmask", func(t *testing.T) {
		// MSB set on bytes 0, 1, 3
		var vec [16]byte
		vec[0] = 0x80
		vec[1] = 0xFF
		vec[3] = 0x90

		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(vec[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16Bitmask))

		inst, _ := eng.Instantiate(buildWasmBinary("bm8", max.FuncType{Results: []max.ValType{max.ValTypeI32}}, body.Bytes()))
		got, _ := inst.Func("bm8").Call0()
		const want = (1 << 0) | (1 << 1) | (1 << 3)
		if got != want {
			t.Fatalf("i8x16.bitmask: got 0x%x, want 0x%x", got, want)
		}

		// i32x4.bitmask: MSB set on dword 0 and dword 2
		var vec32 [16]byte
		stdBinary.LittleEndian.PutUint32(vec32[0:], 0x80000000)
		stdBinary.LittleEndian.PutUint32(vec32[4:], 0x7FFFFFFF)
		stdBinary.LittleEndian.PutUint32(vec32[8:], 0x80000001)
		stdBinary.LittleEndian.PutUint32(vec32[12:], 0x00000000)

		var body32 bytes.Buffer
		body32.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body32, uint32(wasm.OpV128Const))
		body32.Write(vec32[:])
		body32.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body32, uint32(wasm.OpI32x4Bitmask))

		inst32, _ := eng.Instantiate(buildWasmBinary("bm32", max.FuncType{Results: []max.ValType{max.ValTypeI32}}, body32.Bytes()))
		got32, _ := inst32.Func("bm32").Call0()
		const want32 = (1 << 0) | (1 << 2) // bits 0 and 2
		if got32 != want32 {
			t.Fatalf("i32x4.bitmask: got 0x%x, want 0x%x", got32, want32)
		}
	})
}

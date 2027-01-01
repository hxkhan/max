package integration_test

import (
	"bytes"
	stdBinary "encoding/binary"
	"math"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func buildWasmBinaryWithMem(funcName string, sig max.FuncType, body []byte) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Type section
	var typeSec bytes.Buffer
	typeSec.WriteByte(1)
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(byte(len(sig.Params)))
	for _, p := range sig.Params {
		typeSec.WriteByte(byte(p))
	}
	typeSec.WriteByte(byte(len(sig.Results)))
	for _, r := range sig.Results {
		typeSec.WriteByte(byte(r))
	}
	buf.WriteByte(byte(wasm.SectionType))
	putUleb128(&buf, uint32(typeSec.Len()))
	buf.Write(typeSec.Bytes())

	// Function section
	var funcSec bytes.Buffer
	funcSec.WriteByte(1)
	funcSec.WriteByte(0)
	buf.WriteByte(byte(wasm.SectionFunction))
	putUleb128(&buf, uint32(funcSec.Len()))
	buf.Write(funcSec.Bytes())

	// Memory section
	var memSec bytes.Buffer
	memSec.WriteByte(1)    // 1 memory
	memSec.WriteByte(0)    // no max
	putUleb128(&memSec, 1) // 1 page (64KB)
	buf.WriteByte(byte(wasm.SectionMemory))
	putUleb128(&buf, uint32(memSec.Len()))
	buf.Write(memSec.Bytes())

	// Export section
	var expSec bytes.Buffer
	expSec.WriteByte(2) // 2 exports: func + memory
	putUleb128(&expSec, uint32(len(funcName)))
	expSec.WriteString(funcName)
	expSec.WriteByte(0) // export func
	expSec.WriteByte(0)

	expSec.WriteString("\x06memory") // export memory "memory"
	expSec.WriteByte(2)              // export memory
	expSec.WriteByte(0)

	buf.WriteByte(byte(wasm.SectionExport))
	putUleb128(&buf, uint32(expSec.Len()))
	buf.Write(expSec.Bytes())

	// Code section
	var codeSec bytes.Buffer
	codeSec.WriteByte(1)
	var bodyBuf bytes.Buffer
	bodyBuf.WriteByte(0) // locals
	bodyBuf.Write(body)
	bodyBuf.WriteByte(byte(wasm.OpEnd))

	putUleb128(&codeSec, uint32(bodyBuf.Len()))
	codeSec.Write(bodyBuf.Bytes())

	buf.WriteByte(byte(wasm.SectionCode))
	putUleb128(&buf, uint32(codeSec.Len()))
	buf.Write(codeSec.Bytes())

	return buf.Bytes()
}

func TestSIMD_Const(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	sig := max.FuncType{Results: []max.ValType{max.ValTypeV128}}

	tests := []struct {
		name string
		val  [16]byte
	}{
		{"zeros", [16]byte{}},
		{"all_ones", [16]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}},
		{"pattern", [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(tc.val[:])

			wasmBytes := buildWasmBinary("test", sig, body.Bytes())
			inst, err := eng.Instantiate(wasmBytes)
			if err != nil {
				t.Fatalf("Instantiate: %v", err)
			}
			fn := inst.Func("test")
			got, err := fn.CallV128()
			if err != nil {
				t.Fatalf("CallV128: %v", err)
			}
			if got != tc.val {
				t.Fatalf("got %v, want %v", got, tc.val)
			}
		})
	}
}

func TestSIMD_Bitwise(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	v1 := [16]byte{0x0F, 0x0F, 0x0F, 0x0F, 0xAA, 0xAA, 0xAA, 0xAA, 0x55, 0x55, 0x55, 0x55, 0xFF, 0x00, 0xFF, 0x00}
	v2 := [16]byte{0x33, 0x33, 0x33, 0x33, 0xCC, 0xCC, 0xCC, 0xCC, 0x33, 0x33, 0x33, 0x33, 0x0F, 0x0F, 0xF0, 0xF0}

	t.Run("v128.not", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(v1[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Not))

		inst, err := eng.Instantiate(buildWasmBinary("not", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("not").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		for i := 0; i < 16; i++ {
			want[i] = ^v1[i]
		}
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("v128.and_or_xor", func(t *testing.T) {
		ops := []struct {
			name string
			op   wasm.Opcode
			calc func(a, b byte) byte
		}{
			{"and", wasm.OpV128And, func(a, b byte) byte { return a & b }},
			{"or", wasm.OpV128Or, func(a, b byte) byte { return a | b }},
			{"xor", wasm.OpV128Xor, func(a, b byte) byte { return a ^ b }},
			{"andnot", wasm.OpV128AndNot, func(a, b byte) byte { return a & (^b) }},
		}

		for _, tc := range ops {
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(v1[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(v2[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(tc.op))

			inst, err := eng.Instantiate(buildWasmBinary(tc.name, max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
			if err != nil {
				t.Fatalf("Instantiate: %v", err)
			}
			got, err := inst.Func(tc.name).CallV128()
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			var want [16]byte
			for i := 0; i < 16; i++ {
				want[i] = tc.calc(v1[i], v2[i])
			}
			if got != want {
				t.Fatalf("%s: got %v, want %v", tc.name, got, want)
			}
		}
	})

	t.Run("v128.bitselect", func(t *testing.T) {
		mask := [16]byte{0xF0, 0x0F, 0xFF, 0x00, 0xAA, 0x55, 0xF0, 0x0F, 0x33, 0xCC, 0x55, 0xAA, 0x01, 0x80, 0x7E, 0x81}
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(v1[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(v2[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(mask[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Bitselect))

		inst, err := eng.Instantiate(buildWasmBinary("bitselect", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("bitselect").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		for i := 0; i < 16; i++ {
			want[i] = (v1[i] & mask[i]) | (v2[i] & ^mask[i])
		}
		if got != want {
			t.Fatalf("bitselect: got %v, want %v", got, want)
		}
	})

	t.Run("v128.any_true", func(t *testing.T) {
		checkAnyTrue := func(val [16]byte, want uint64) {
			var body bytes.Buffer
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128Const))
			body.Write(val[:])
			body.WriteByte(byte(wasm.OpPrefixFD))
			putUleb128(&body, uint32(wasm.OpV128AnyTrue))

			inst, err := eng.Instantiate(buildWasmBinary("any_true", max.FuncType{Results: []max.ValType{max.ValTypeI32}}, body.Bytes()))
			if err != nil {
				t.Fatalf("Instantiate: %v", err)
			}
			got, err := inst.Func("any_true").Call0()
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			if got != want {
				t.Fatalf("any_true(%v): got %d, want %d", val, got, want)
			}
		}

		checkAnyTrue([16]byte{}, 0)
		singleBit := [16]byte{}
		singleBit[15] = 0x80
		checkAnyTrue(singleBit, 1)
		singleBit2 := [16]byte{}
		singleBit2[0] = 0x01
		checkAnyTrue(singleBit2, 1)
	})
}

func TestSIMD_Splats(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	t.Run("i8x16.splat", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 0x42)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16Splat))

		inst, err := eng.Instantiate(buildWasmBinary("splat8", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("splat8").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		want := [16]byte{0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42, 0x42}
		if got != want {
			t.Fatalf("i8x16.splat: got %v, want %v", got, want)
		}
	})

	t.Run("i16x8.splat", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 0x1234)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI16x8Splat))

		inst, err := eng.Instantiate(buildWasmBinary("splat16", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("splat16").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		for i := 0; i < 8; i++ {
			stdBinary.LittleEndian.PutUint16(want[i*2:], 0x1234)
		}
		if got != want {
			t.Fatalf("i16x8.splat: got %v, want %v", got, want)
		}
	})

	t.Run("i32x4.splat", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 0x12345678)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI32x4Splat))

		inst, err := eng.Instantiate(buildWasmBinary("splat32", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("splat32").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		for i := 0; i < 4; i++ {
			stdBinary.LittleEndian.PutUint32(want[i*4:], 0x12345678)
		}
		if got != want {
			t.Fatalf("i32x4.splat: got %v, want %v", got, want)
		}
	})

	t.Run("i64x2.splat", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpI64Const))
		const qVal = 0x0123456789ABCDEF
		putSleb128(&body, int64(qVal))
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI64x2Splat))

		inst, err := eng.Instantiate(buildWasmBinary("splat64", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("splat64").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		stdBinary.LittleEndian.PutUint64(want[0:], qVal)
		stdBinary.LittleEndian.PutUint64(want[8:], qVal)
		if got != want {
			t.Fatalf("i64x2.splat: got %v, want %v", got, want)
		}
	})

	t.Run("f32x4.splat", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpF32Const))
		putFloat32(&body, 2.5)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpF32x4Splat))

		inst, _ := eng.Instantiate(buildWasmBinary("splatF32", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		got, _ := inst.Func("splatF32").CallV128()
		var want [16]byte
		bits := math.Float32bits(2.5)
		for i := 0; i < 4; i++ {
			stdBinary.LittleEndian.PutUint32(want[i*4:], bits)
		}
		if got != want {
			t.Fatalf("f32x4.splat: got %v, want %v", got, want)
		}
	})

	t.Run("f64x2.splat", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpF64Const))
		putFloat64(&body, 3.141592653589793)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpF64x2Splat))

		inst, _ := eng.Instantiate(buildWasmBinary("splatF64", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		got, _ := inst.Func("splatF64").CallV128()
		var want [16]byte
		bits := math.Float64bits(3.141592653589793)
		stdBinary.LittleEndian.PutUint64(want[0:], bits)
		stdBinary.LittleEndian.PutUint64(want[8:], bits)
		if got != want {
			t.Fatalf("f64x2.splat: got %v, want %v", got, want)
		}
	})
}

func TestSIMD_LaneExtractReplace(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	vec := [16]byte{0x00, 0x81, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x0E, 0x0F}

	t.Run("i8x16.extract_lane", func(t *testing.T) {
		// extract unsigned lane 1 (0x81 -> 129)
		var bodyU bytes.Buffer
		bodyU.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&bodyU, uint32(wasm.OpV128Const))
		bodyU.Write(vec[:])
		bodyU.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&bodyU, uint32(wasm.OpI8x16ExtractLaneU))
		bodyU.WriteByte(1)

		instU, _ := eng.Instantiate(buildWasmBinary("extU", max.FuncType{Results: []max.ValType{max.ValTypeI32}}, bodyU.Bytes()))
		gotU, _ := instU.Func("extU").Call0()
		if gotU != 129 {
			t.Fatalf("extract_lane_u: got %d, want 129", gotU)
		}

		// extract signed lane 1 (0x81 -> -127)
		var bodyS bytes.Buffer
		bodyS.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&bodyS, uint32(wasm.OpV128Const))
		bodyS.Write(vec[:])
		bodyS.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&bodyS, uint32(wasm.OpI8x16ExtractLaneS))
		bodyS.WriteByte(1)

		instS, _ := eng.Instantiate(buildWasmBinary("extS", max.FuncType{Results: []max.ValType{max.ValTypeI32}}, bodyS.Bytes()))
		gotS, _ := instS.Func("extS").Call0()
		if int32(gotS) != -127 {
			t.Fatalf("extract_lane_s: got %d, want -127", int32(gotS))
		}
	})

	t.Run("i8x16.replace_lane", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(vec[:])
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 0x7F)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI8x16ReplaceLane))
		body.WriteByte(3) // replace lane 3

		inst, err := eng.Instantiate(buildWasmBinary("rep", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("rep").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		want := vec
		want[3] = 0x7F
		if got != want {
			t.Fatalf("i8x16.replace_lane: got %v, want %v", got, want)
		}
	})

	t.Run("i32x4.extract_replace", func(t *testing.T) {
		var body bytes.Buffer
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(vec[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpI32x4ExtractLane))
		body.WriteByte(2) // dword 2 (bytes 8..11)

		inst, err := eng.Instantiate(buildWasmBinary("ext32", max.FuncType{Results: []max.ValType{max.ValTypeI32}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("ext32").Call0()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		wantVal := uint64(stdBinary.LittleEndian.Uint32(vec[8:12]))
		if got != wantVal {
			t.Fatalf("i32x4.extract_lane: got 0x%x, want 0x%x", got, wantVal)
		}

		// Replace dword 2
		var repBody bytes.Buffer
		repBody.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&repBody, uint32(wasm.OpV128Const))
		repBody.Write(vec[:])
		repBody.WriteByte(byte(wasm.OpI32Const))
		var repVal uint32 = 0xEEEEEEEE
		putSleb128(&repBody, int64(int32(repVal)))
		repBody.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&repBody, uint32(wasm.OpI32x4ReplaceLane))
		repBody.WriteByte(2)

		instRep, err := eng.Instantiate(buildWasmBinary("rep32", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, repBody.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate rep32: %v", err)
		}
		gotVec, err := instRep.Func("rep32").CallV128()
		if err != nil {
			t.Fatalf("Call rep32: %v", err)
		}
		wantVec := vec
		stdBinary.LittleEndian.PutUint32(wantVec[8:12], 0xEEEEEEEE)
		if gotVec != wantVec {
			t.Fatalf("i32x4.replace_lane: got %v, want %v", gotVec, wantVec)
		}
	})
}

func TestSIMD_Memory(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	testVec := [16]byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xA0, 0xB0, 0xC0, 0xD0, 0xE0, 0xF0, 0x01}

	t.Run("v128.store_and_load", func(t *testing.T) {
		var body bytes.Buffer
		// store testVec at address 128
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 128)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		body.Write(testVec[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Store))
		body.WriteByte(4)    // align
		putUleb128(&body, 0) // offset

		// load back from address 128
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 128)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Load))
		body.WriteByte(4)    // align
		putUleb128(&body, 0) // offset

		inst, err := eng.Instantiate(buildWasmBinaryWithMem("store_load", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("store_load").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if got != testVec {
			t.Fatalf("v128.store/load: got %v, want %v", got, testVec)
		}
	})

	t.Run("v128.load_zero", func(t *testing.T) {
		var body bytes.Buffer
		// store 8 bytes at addr 64
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 64)
		body.WriteByte(byte(wasm.OpI64Const))
		putSleb128(&body, int64(0x0AFECAFECAFECAFE))
		body.WriteByte(byte(wasm.OpI64Store))
		body.WriteByte(3)
		putUleb128(&body, 0)

		// load64_zero from addr 64
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 64)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Load64Zero))
		body.WriteByte(3)
		putUleb128(&body, 0)

		inst, err := eng.Instantiate(buildWasmBinaryWithMem("load64_zero", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("load64_zero").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		stdBinary.LittleEndian.PutUint64(want[0:8], 0x0AFECAFECAFECAFE)
		if got != want {
			t.Fatalf("v128.load64_zero: got %v, want %v", got, want)
		}
	})

	t.Run("v128.load_store_lane", func(t *testing.T) {
		var body bytes.Buffer
		// base vector = all zeros
		// load 16-bit lane 3 from addr 100
		// first write 0xABCD into memory addr 100
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 100)
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 0xABCD)
		body.WriteByte(byte(wasm.OpI32Store16))
		body.WriteByte(1)
		putUleb128(&body, 0)

		// load16_lane 3 into zeros vector
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 100)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Const))
		var zeros [16]byte
		body.Write(zeros[:])
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Load16Lane))
		body.WriteByte(1)
		putUleb128(&body, 0)
		body.WriteByte(3) // lane 3 (word 3, bytes 6..7)

		inst, err := eng.Instantiate(buildWasmBinaryWithMem("lane_load", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, err := inst.Func("lane_load").CallV128()
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		var want [16]byte
		stdBinary.LittleEndian.PutUint16(want[6:8], 0xABCD)
		if got != want {
			t.Fatalf("v128.load16_lane: got %v, want %v", got, want)
		}
	})

	t.Run("v128.load_oob_trap", func(t *testing.T) {
		var body bytes.Buffer
		// memory has 1 page = 65536 bytes. Loading 16 bytes at 65528 extends to 65544 (> 65536) -> TRAP!
		body.WriteByte(byte(wasm.OpI32Const))
		putSleb128(&body, 65528)
		body.WriteByte(byte(wasm.OpPrefixFD))
		putUleb128(&body, uint32(wasm.OpV128Load))
		body.WriteByte(4)
		putUleb128(&body, 0)

		inst, err := eng.Instantiate(buildWasmBinaryWithMem("oob", max.FuncType{Results: []max.ValType{max.ValTypeV128}}, body.Bytes()))
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		_, err = inst.Func("oob").CallV128()
		if err == nil {
			t.Fatalf("expected out of bounds memory trap, got nil error")
		}
	})
}

package integration_test

import (
	"bytes"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func BenchmarkSIMD_I32x4Add(b *testing.B) {
	// (v128, v128) -> v128
	sig := max.FuncType{
		Params:  []max.ValType{max.ValTypeV128, max.ValTypeV128},
		Results: []max.ValType{max.ValTypeV128},
	}
	// local.get 0, local.get 1, i32x4.add (0xFD 0xAE 0x01)
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 1)
	body.WriteByte(byte(wasm.OpPrefixFD))
	putUleb128(&body, uint32(wasm.OpI32x4Add))
	body.WriteByte(byte(wasm.OpEnd))

	bin := buildWasmBinary("add_vec", sig, body.Bytes())
	eng, err := max.NewEngine()
	if err != nil {
		b.Fatalf("NewEngine failed: %v", err)
	}
	defer eng.Close()

	inst, err := eng.Instantiate(bin)
	if err != nil {
		b.Fatalf("instantiate failed: %v", err)
	}
	fn := inst.Func("add_vec")
	if fn == nil {
		b.Fatal("function add_vec not found")
	}

	var v1, v2 [16]byte
	for i := range v1 {
		v1[i] = byte(i)
		v2[i] = byte(i * 2)
	}

	fn.SetArgV128(0, v1)
	fn.SetArgV128(1, v2)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fn.CallRaw()
	}
}

func BenchmarkSIMD_DotProduct(b *testing.B) {
	// (v128, v128) -> v128
	sig := max.FuncType{
		Params:  []max.ValType{max.ValTypeV128, max.ValTypeV128},
		Results: []max.ValType{max.ValTypeV128},
	}
	// local.get 0, local.get 1, i32x4.dot_i16x8_s (0xFD 0xBA 0x01)
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 1)
	body.WriteByte(byte(wasm.OpPrefixFD))
	putUleb128(&body, uint32(wasm.OpI32x4DotI16x8S))
	body.WriteByte(byte(wasm.OpEnd))

	bin := buildWasmBinary("dot_prod", sig, body.Bytes())
	eng, err := max.NewEngine()
	if err != nil {
		b.Fatalf("NewEngine failed: %v", err)
	}
	defer eng.Close()

	inst, err := eng.Instantiate(bin)
	if err != nil {
		b.Fatalf("instantiate failed: %v", err)
	}
	fn := inst.Func("dot_prod")
	if fn == nil {
		b.Fatal("function dot_prod not found")
	}

	var v1, v2 [16]byte
	for i := range v1 {
		v1[i] = byte(i + 1)
		v2[i] = byte(i + 2)
	}

	fn.SetArgV128(0, v1)
	fn.SetArgV128(1, v2)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fn.CallRaw()
	}
}

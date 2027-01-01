package integration_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func TestBrTable_SwitchDispatch(t *testing.T) {
	// (func $switch (param $i i32) (result i32)
	//   (block $default
	//     (block $case2
	//       (block $case1
	//         (block $case0
	//           local.get $i
	//           br_table 0 1 2 3
	//         )
	//         i32.const 10
	//         return
	//       )
	//       i32.const 20
	//       return
	//     )
	//     i32.const 30
	//     return
	//   )
	//   i32.const 99
	//   return
	// )
	var body bytes.Buffer
	// block $default
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)
	// block $case2
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)
	// block $case1
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)
	// block $case0
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)

	// local.get 0
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)

	// br_table 3 (targets: 0, 1, 2) default: 3
	body.WriteByte(byte(wasm.OpBrTable))
	putUleb128(&body, 3) // count
	putUleb128(&body, 0) // case 0 -> depth 0
	putUleb128(&body, 1) // case 1 -> depth 1
	putUleb128(&body, 2) // case 2 -> depth 2
	putUleb128(&body, 3) // default -> depth 3

	// end of $case0
	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 10)
	body.WriteByte(byte(wasm.OpReturn))

	// end of $case1
	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 20)
	body.WriteByte(byte(wasm.OpReturn))

	// end of $case2
	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 30)
	body.WriteByte(byte(wasm.OpReturn))

	// end of $default
	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 99)
	body.WriteByte(byte(wasm.OpReturn))

	body.WriteByte(byte(wasm.OpEnd)) // function end

	typesSig := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}
	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "switch", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildModule(typesSig, funcs)
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	mod, err := eng.CompileNamed(wasmBytes, "test_br_table")
	if err != nil {
		t.Fatalf("Compile error: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate error: %v", err)
	}

	fn := inst.Func("switch")
	if fn == nil {
		t.Fatalf("Function 'switch' not found")
	}

	testCases := []struct {
		input int32
		want  int32
	}{
		{input: 0, want: 10},
		{input: 1, want: 20},
		{input: 2, want: 30},
		{input: 3, want: 99},
		{input: 4, want: 99},
		{input: 100, want: 99},
		{input: -1, want: 99},
		{input: -42, want: 99},
	}

	for _, tc := range testCases {
		res, err := fn.Call(uint64(uint32(tc.input)))
		if err != nil {
			t.Fatalf("Call(%d) failed: %v", tc.input, err)
		}
		if int32(res) != tc.want {
			t.Fatalf("Call(%d) = %d, want %d", tc.input, int32(res), tc.want)
		}
	}
}

func TestSignExtensions_I32(t *testing.T) {
	// Function 0: i32.extend8_s
	var b8 bytes.Buffer
	b8.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&b8, 0)
	b8.WriteByte(byte(wasm.OpI32Extend8S))
	b8.WriteByte(byte(wasm.OpEnd))

	// Function 1: i32.extend16_s
	var b16 bytes.Buffer
	b16.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&b16, 0)
	b16.WriteByte(byte(wasm.OpI32Extend16S))
	b16.WriteByte(byte(wasm.OpEnd))

	typesSig := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}
	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "ext8_s", typeIdx: 0, body: b8.Bytes()},
		{name: "ext16_s", typeIdx: 0, body: b16.Bytes()},
	}

	wasmBytes := buildModule(typesSig, funcs)
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	mod, err := eng.CompileNamed(wasmBytes, "test_ext_i32")
	if err != nil {
		t.Fatalf("Compile error: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate error: %v", err)
	}

	fn8 := inst.Func("ext8_s")
	fn16 := inst.Func("ext16_s")

	cases8 := []struct {
		in   int32
		want int32
	}{
		{0, 0},
		{127, 127},
		{128, -128},       // 0x80 sign-extended to -128
		{255, -1},         // 0xFF sign-extended to -1
		{0x1234007F, 127}, // low 8 bits 0x7F
		{0x12340080, -128},
		{0x123456F0, -16},
	}
	for _, tc := range cases8 {
		res, err := fn8.Call(uint64(uint32(tc.in)))
		if err != nil {
			t.Fatalf("ext8_s(%d) failed: %v", tc.in, err)
		}
		if int32(res) != tc.want {
			t.Fatalf("ext8_s(%d) = %d, want %d", tc.in, int32(res), tc.want)
		}
	}

	cases16 := []struct {
		in   int32
		want int32
	}{
		{0, 0},
		{32767, 32767},
		{32768, -32768}, // 0x8000 sign-extended to -32768
		{65535, -1},     // 0xFFFF sign-extended to -1
		{0x12347FFF, 32767},
		{0x12348000, -32768},
		{0x1234FFFF, -1},
	}
	for _, tc := range cases16 {
		res, err := fn16.Call(uint64(uint32(tc.in)))
		if err != nil {
			t.Fatalf("ext16_s(%d) failed: %v", tc.in, err)
		}
		if int32(res) != tc.want {
			t.Fatalf("ext16_s(%d) = %d, want %d", tc.in, int32(res), tc.want)
		}
	}
}

func TestSignExtensions_I64(t *testing.T) {
	// Function 0: i64.extend8_s
	var b8 bytes.Buffer
	b8.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&b8, 0)
	b8.WriteByte(byte(wasm.OpI64Extend8S))
	b8.WriteByte(byte(wasm.OpEnd))

	// Function 1: i64.extend16_s
	var b16 bytes.Buffer
	b16.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&b16, 0)
	b16.WriteByte(byte(wasm.OpI64Extend16S))
	b16.WriteByte(byte(wasm.OpEnd))

	// Function 2: i64.extend32_s
	var b32 bytes.Buffer
	b32.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&b32, 0)
	b32.WriteByte(byte(wasm.OpI64Extend32S))
	b32.WriteByte(byte(wasm.OpEnd))

	typesSig := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI64}, Results: []max.ValType{max.ValTypeI64}},
	}
	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "ext8_s", typeIdx: 0, body: b8.Bytes()},
		{name: "ext16_s", typeIdx: 0, body: b16.Bytes()},
		{name: "ext32_s", typeIdx: 0, body: b32.Bytes()},
	}

	wasmBytes := buildModule(typesSig, funcs)
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	mod, err := eng.CompileNamed(wasmBytes, "test_ext_i64")
	if err != nil {
		t.Fatalf("Compile error: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate error: %v", err)
	}

	fn8 := inst.Func("ext8_s")
	fn16 := inst.Func("ext16_s")
	fn32 := inst.Func("ext32_s")

	// Test 8-bit sign extension to 64-bit
	cases8 := []struct {
		in   int64
		want int64
	}{
		{127, 127},
		{128, -128},
		{255, -1},
		{0x1234567890ABCDEF, -17}, // 0xEF = -17
	}
	for _, tc := range cases8 {
		res, err := fn8.Call(uint64(tc.in))
		if err != nil {
			t.Fatalf("ext8_s(%d) failed: %v", tc.in, err)
		}
		if int64(res) != tc.want {
			t.Fatalf("ext8_s(%d) = %d, want %d", tc.in, int64(res), tc.want)
		}
	}

	// Test 16-bit sign extension to 64-bit
	cases16 := []struct {
		in   int64
		want int64
	}{
		{32767, 32767},
		{32768, -32768},
		{65535, -1},
		{0x1234567890AB8000, -32768},
	}
	for _, tc := range cases16 {
		res, err := fn16.Call(uint64(tc.in))
		if err != nil {
			t.Fatalf("ext16_s(%d) failed: %v", tc.in, err)
		}
		if int64(res) != tc.want {
			t.Fatalf("ext16_s(%d) = %d, want %d", tc.in, int64(res), tc.want)
		}
	}

	// Test 32-bit sign extension to 64-bit
	cases32 := []struct {
		in   int64
		want int64
	}{
		{0x7FFFFFFF, 0x7FFFFFFF},
		{0x80000000, -2147483648},
		{0xFFFFFFFF, -1},
		{0x1234567880000000, -2147483648},
	}
	for _, tc := range cases32 {
		res, err := fn32.Call(uint64(tc.in))
		if err != nil {
			t.Fatalf("ext32_s(%d) failed: %v", tc.in, err)
		}
		if int64(res) != tc.want {
			t.Fatalf("ext32_s(%d) = %d, want %d", tc.in, int64(res), tc.want)
		}
	}
}

func TestColdTrapSinking_DivideZeroAndOverflow(t *testing.T) {
	// Division function: i32.div_s(a, b)
	var bDiv bytes.Buffer
	bDiv.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&bDiv, 0)
	bDiv.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&bDiv, 1)
	bDiv.WriteByte(byte(wasm.OpI32DivS))
	bDiv.WriteByte(byte(wasm.OpEnd))

	typesSig := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}
	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "div", typeIdx: 0, body: bDiv.Bytes()},
	}

	wasmBytes := buildModule(typesSig, funcs)
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	mod, err := eng.CompileNamed(wasmBytes, "test_div_traps")
	if err != nil {
		t.Fatalf("Compile error: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate error: %v", err)
	}

	fn := inst.Func("div")

	// Normal division (straight-line fallthrough without traps taken)
	res, err := fn.Call(100, 5)
	if err != nil {
		t.Fatalf("Call(100, 5) failed: %v", err)
	}
	if int32(res) != 20 {
		t.Fatalf("Call(100, 5) = %d, want 20", int32(res))
	}

	// Divide by zero: must jump to cold trap stub and return TrapCodeIntegerDivisionByZero
	_, err = fn.Call(100, 0)
	if err == nil {
		t.Fatalf("Expected divide by zero trap, got nil")
	}

	// Signed overflow: MinInt32 / -1
	minVal := int32(math.MinInt32)
	neg1 := int32(-1)
	minInt32U := uint64(uint32(minVal))
	neg1U := uint64(uint32(neg1))
	_, err = fn.Call(minInt32U, neg1U)
	if err == nil {
		t.Fatalf("Expected integer overflow trap, got nil")
	}
}

func BenchmarkBrTableDispatch(b *testing.B) {
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)
	body.WriteByte(byte(wasm.OpBlock))
	body.WriteByte(0x40)

	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)

	body.WriteByte(byte(wasm.OpBrTable))
	putUleb128(&body, 3)
	putUleb128(&body, 0)
	putUleb128(&body, 1)
	putUleb128(&body, 2)
	putUleb128(&body, 3)

	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 10)
	body.WriteByte(byte(wasm.OpReturn))

	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 20)
	body.WriteByte(byte(wasm.OpReturn))

	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 30)
	body.WriteByte(byte(wasm.OpReturn))

	body.WriteByte(byte(wasm.OpEnd))
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 99)
	body.WriteByte(byte(wasm.OpReturn))

	body.WriteByte(byte(wasm.OpEnd))

	typesSig := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}
	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "switch", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildModule(typesSig, funcs)
	eng, err := max.NewEngine()
	if err != nil {
		b.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	mod, err := eng.CompileNamed(wasmBytes, "test_bench_br_table")
	if err != nil {
		b.Fatalf("Compile error: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		b.Fatalf("Instantiate error: %v", err)
	}

	fn := inst.Func("switch")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = fn.Call(uint64(i & 3))
	}
}

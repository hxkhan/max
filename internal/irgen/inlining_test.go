package irgen_test

import (
	"bytes"
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/wasm"
	"testing"
)

func putUleb128(buf *bytes.Buffer, v uint32) {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		buf.WriteByte(b)
		if v == 0 {
			break
		}
	}
}

func putVarInt32(buf *bytes.Buffer, v int32) {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if (v == 0 && (b&0x40) == 0) || (v == -1 && (b&0x40) != 0) {
			buf.WriteByte(b)
			break
		}
		buf.WriteByte(b | 0x80)
	}
}

// buildModule helper for inlining tests
func buildModule(funcTypes []max.FuncType, funcs []struct {
	name    string
	typeIdx uint32
	body    []byte
}) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}) // magic & version

	// Type section
	var typeSec bytes.Buffer
	putUleb128(&typeSec, uint32(len(funcTypes)))
	for _, t := range funcTypes {
		typeSec.WriteByte(0x60)
		putUleb128(&typeSec, uint32(len(t.Params)))
		for _, p := range t.Params {
			typeSec.WriteByte(byte(p))
		}
		putUleb128(&typeSec, uint32(len(t.Results)))
		for _, r := range t.Results {
			typeSec.WriteByte(byte(r))
		}
	}
	buf.WriteByte(byte(wasm.SectionType))
	putUleb128(&buf, uint32(typeSec.Len()))
	buf.Write(typeSec.Bytes())

	// Function section
	var funcSec bytes.Buffer
	putUleb128(&funcSec, uint32(len(funcs)))
	for _, fn := range funcs {
		putUleb128(&funcSec, fn.typeIdx)
	}
	buf.WriteByte(byte(wasm.SectionFunction))
	putUleb128(&buf, uint32(funcSec.Len()))
	buf.Write(funcSec.Bytes())

	// Export section
	var expSec bytes.Buffer
	putUleb128(&expSec, uint32(len(funcs)))
	for i, fn := range funcs {
		putUleb128(&expSec, uint32(len(fn.name)))
		expSec.WriteString(fn.name)
		expSec.WriteByte(0) // export kind: function
		putUleb128(&expSec, uint32(i))
	}
	buf.WriteByte(byte(wasm.SectionExport))
	putUleb128(&buf, uint32(expSec.Len()))
	buf.Write(expSec.Bytes())

	// Code section
	var codeSec bytes.Buffer
	putUleb128(&codeSec, uint32(len(funcs)))
	for _, fn := range funcs {
		var bodyBuf bytes.Buffer
		bodyBuf.WriteByte(0) // 0 local declarations
		bodyBuf.Write(fn.body)

		putUleb128(&codeSec, uint32(bodyBuf.Len()))
		codeSec.Write(bodyBuf.Bytes())
	}
	buf.WriteByte(byte(wasm.SectionCode))
	putUleb128(&buf, uint32(codeSec.Len()))
	buf.Write(codeSec.Bytes())

	return buf.Bytes()
}

func TestInlining_LeafAdd(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	types := []max.FuncType{
		// Type 0: (i64, i64) -> i64
		{
			Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}

	// Func 0: add(a, b) -> a + b
	var addBody bytes.Buffer
	addBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&addBody, 0)
	addBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&addBody, 1)
	addBody.WriteByte(byte(wasm.OpI64Add))
	addBody.WriteByte(byte(wasm.OpEnd))

	// Func 1: calc(a, b) -> add(a, b) * 2
	var calcBody bytes.Buffer
	calcBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&calcBody, 0)
	calcBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&calcBody, 1)
	calcBody.WriteByte(byte(wasm.OpCall))
	putUleb128(&calcBody, 0) // call $add
	calcBody.WriteByte(byte(wasm.OpI64Const))
	putVarInt32(&calcBody, 2)
	calcBody.WriteByte(byte(wasm.OpI64Mul))
	calcBody.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "add", typeIdx: 0, body: addBody.Bytes()},
		{name: "calc", typeIdx: 0, body: calcBody.Bytes()},
	}

	wasmBytes := buildModule(types, funcs)
	mod, err := eng.CompileNamed(wasmBytes, "test_inline_add")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	calcFn := inst.Func("calc")
	if calcFn == nil {
		t.Fatal("calc not found")
	}

	res, err := calcFn.Call(10, 20)
	if err != nil {
		t.Fatalf("calc(10, 20) error: %v", err)
	}
	if res != 60 {
		t.Fatalf("calc(10, 20) = %d, want 60", res)
	}
}

func TestInlining_MultipleCallsInExpression(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	types := []max.FuncType{
		// Type 0: (i64) -> i64
		{
			Params:  []max.ValType{max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
		// Type 1: (i64, i64) -> i64
		{
			Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}

	// Func 0: square(x) -> x * x
	var sqBody bytes.Buffer
	sqBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&sqBody, 0)
	sqBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&sqBody, 0)
	sqBody.WriteByte(byte(wasm.OpI64Mul))
	sqBody.WriteByte(byte(wasm.OpEnd))

	// Func 1: hypot_sq(a, b) -> square(a) + square(b)
	var hypotBody bytes.Buffer
	hypotBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&hypotBody, 0)
	hypotBody.WriteByte(byte(wasm.OpCall))
	putUleb128(&hypotBody, 0) // call $square(a)

	hypotBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&hypotBody, 1)
	hypotBody.WriteByte(byte(wasm.OpCall))
	putUleb128(&hypotBody, 0) // call $square(b)

	hypotBody.WriteByte(byte(wasm.OpI64Add))
	hypotBody.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "square", typeIdx: 0, body: sqBody.Bytes()},
		{name: "hypot_sq", typeIdx: 1, body: hypotBody.Bytes()},
	}

	wasmBytes := buildModule(types, funcs)
	mod, err := eng.CompileNamed(wasmBytes, "test_inline_hypot")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	hypotFn := inst.Func("hypot_sq")
	if hypotFn == nil {
		t.Fatal("hypot_sq not found")
	}

	// 3^2 + 4^2 = 9 + 16 = 25
	res, err := hypotFn.Call(3, 4)
	if err != nil {
		t.Fatalf("hypot_sq(3, 4) error: %v", err)
	}
	if res != 25 {
		t.Fatalf("hypot_sq(3, 4) = %d, want 25", res)
	}

	// 5^2 + 12^2 = 25 + 144 = 169
	res2, err := hypotFn.Call(5, 12)
	if err != nil {
		t.Fatalf("hypot_sq(5, 12) error: %v", err)
	}
	if res2 != 169 {
		t.Fatalf("hypot_sq(5, 12) = %d, want 169", res2)
	}
}

func TestInlining_BranchingFunction(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	types := []max.FuncType{
		// Type 0: (i64, i64) -> i64
		{
			Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
		// Type 1: (i64) -> i64
		{
			Params:  []max.ValType{max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}

	// Func 0: max(a, b) -> (a > b ? a : b)
	// if a > b then a else b
	var maxBody bytes.Buffer
	maxBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&maxBody, 0)
	maxBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&maxBody, 1)
	maxBody.WriteByte(byte(wasm.OpI64GtS))
	maxBody.WriteByte(byte(wasm.OpIf))
	maxBody.WriteByte(0x7e) // result i64
	maxBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&maxBody, 0)
	maxBody.WriteByte(byte(wasm.OpElse))
	maxBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&maxBody, 1)
	maxBody.WriteByte(byte(wasm.OpEnd))
	maxBody.WriteByte(byte(wasm.OpEnd))

	// Func 1: clamp_positive(x) -> max(x, 0) + 1
	var clampBody bytes.Buffer
	clampBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&clampBody, 0)
	clampBody.WriteByte(byte(wasm.OpI64Const))
	putVarInt32(&clampBody, 0)
	clampBody.WriteByte(byte(wasm.OpCall))
	putUleb128(&clampBody, 0) // call max(x, 0)
	clampBody.WriteByte(byte(wasm.OpI64Const))
	putVarInt32(&clampBody, 1)
	clampBody.WriteByte(byte(wasm.OpI64Add))
	clampBody.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "my_max", typeIdx: 0, body: maxBody.Bytes()},
		{name: "clamp_positive", typeIdx: 1, body: clampBody.Bytes()},
	}

	wasmBytes := buildModule(types, funcs)
	mod, err := eng.CompileNamed(wasmBytes, "test_inline_branch")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	clampFn := inst.Func("clamp_positive")
	if clampFn == nil {
		t.Fatal("clamp_positive not found")
	}

	// clamp_positive(10) = max(10, 0) + 1 = 11
	res1, err := clampFn.Call(10)
	if err != nil || res1 != 11 {
		t.Fatalf("clamp_positive(10) = %d (err: %v), want 11", res1, err)
	}

	// clamp_positive(-5) = max(-5, 0) + 1 = 1
	res2, err := clampFn.Call(max.EncodeI64(-5))
	if err != nil || res2 != 1 {
		t.Fatalf("clamp_positive(-5) = %d (err: %v), want 1", res2, err)
	}
}

func TestInlining_EliminatesCallStaticInstruction(t *testing.T) {
	funcTypes := []max.FuncType{
		{
			Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}

	// Func 0: mul(a, b) -> a * b
	var mulBody bytes.Buffer
	mulBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&mulBody, 0)
	mulBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&mulBody, 1)
	mulBody.WriteByte(byte(wasm.OpI64Mul))
	mulBody.WriteByte(byte(wasm.OpEnd))

	// Func 1: calc(a, b) -> mul(a, b) + mul(b, a)
	var calcBody bytes.Buffer
	calcBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&calcBody, 0)
	calcBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&calcBody, 1)
	calcBody.WriteByte(byte(wasm.OpCall))
	putUleb128(&calcBody, 0) // call $mul(a, b)

	calcBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&calcBody, 1)
	calcBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&calcBody, 0)
	calcBody.WriteByte(byte(wasm.OpCall))
	putUleb128(&calcBody, 0) // call $mul(b, a)

	calcBody.WriteByte(byte(wasm.OpI64Add))
	calcBody.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "mul", typeIdx: 0, body: mulBody.Bytes()},
		{name: "calc", typeIdx: 0, body: calcBody.Bytes()},
	}

	wasmBytes := buildModule(funcTypes, funcs)

	// Decode into wasm.Module
	binMod, err := wasm.DecodeModule(wasmBytes, "test")
	if err != nil {
		t.Fatalf("DecodeModule: %v", err)
	}

	var st ir.State
	st.Init()
	irMod, err := irgen.GenerateModule(&st, binMod, irgen.Options{})
	if err != nil {
		t.Fatalf("GenerateModule: %v", err)
	}

	calcIR := irMod.Funcs[1]
	for idx, inst := range calcIR.Code {
		if inst.Kind == ir.InstCallStatic {
			t.Fatalf("expected InstCallStatic to be inlined, but found at index %d: %v", idx, inst)
		}
	}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	compiledMod, err := eng.CompileNamed(wasmBytes, "test_elim")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	// Verify execution: calc(3, 4) = 3*4 + 4*3 = 24
	inst, err := compiledMod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	calcFn := inst.Func("calc")
	res, err := calcFn.Call(3, 4)
	if err != nil || res != 24 {
		t.Fatalf("calc(3, 4) = %d (err: %v), want 24", res, err)
	}
}

func BenchmarkInlinedCall(b *testing.B) {
	funcTypes := []max.FuncType{
		// Type 0: (i64) -> i64
		{
			Params:  []max.ValType{max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}

	// Func 0: square(x) -> x * x
	var sqBody bytes.Buffer
	sqBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&sqBody, 0)
	sqBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&sqBody, 0)
	sqBody.WriteByte(byte(wasm.OpI64Mul))
	sqBody.WriteByte(byte(wasm.OpEnd))

	// Func 1: sum_of_squares(n)
	var sumBody bytes.Buffer
	sumBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&sumBody, 0)
	sumBody.WriteByte(byte(wasm.OpCall))
	putUleb128(&sumBody, 0) // call $square(n)
	sumBody.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "square", typeIdx: 0, body: sqBody.Bytes()},
		{name: "calc_square", typeIdx: 0, body: sumBody.Bytes()},
	}

	wasmBytes := buildModule(funcTypes, funcs)
	eng, err := max.NewEngine()
	if err != nil {
		b.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	compiledMod, err := eng.CompileNamed(wasmBytes, "bench_inlined")
	if err != nil {
		b.Fatalf("Compile: %v", err)
	}
	inst, err := compiledMod.Instantiate()
	if err != nil {
		b.Fatalf("Instantiate: %v", err)
	}
	fn := inst.Func("calc_square")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = fn.Call(7)
	}
	b.StopTimer()
}

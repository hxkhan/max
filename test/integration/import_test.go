package integration_test

import (
	"bytes"
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"runtime"
	"testing"
)

// buildWasmWithImports constructs a Wasm binary containing Imports, Functions, Memories, Tables, Elements, Exports, and Code.
func buildWasmWithImports(
	types []max.FuncType,
	imports []struct {
		mod     string
		name    string
		typeIdx uint32
	},
	funcs []struct {
		name    string
		typeIdx uint32
		body    []byte
	},
	memoryMin uint32,
	tableMin uint32,
	elemOffset int32,
	elemFuncs []uint32,
) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}) // magic + version 1

	// Type section (1)
	var typeSec bytes.Buffer
	putUleb128(&typeSec, uint32(len(types)))
	for _, sig := range types {
		typeSec.WriteByte(0x60) // func
		putUleb128(&typeSec, uint32(len(sig.Params)))
		for _, p := range sig.Params {
			typeSec.WriteByte(byte(p))
		}
		putUleb128(&typeSec, uint32(len(sig.Results)))
		for _, r := range sig.Results {
			typeSec.WriteByte(byte(r))
		}
	}
	buf.WriteByte(byte(wasm.SectionType))
	putUleb128(&buf, uint32(typeSec.Len()))
	buf.Write(typeSec.Bytes())

	// Import section (2)
	if len(imports) > 0 {
		var impSec bytes.Buffer
		putUleb128(&impSec, uint32(len(imports)))
		for _, imp := range imports {
			putUleb128(&impSec, uint32(len(imp.mod)))
			impSec.WriteString(imp.mod)
			putUleb128(&impSec, uint32(len(imp.name)))
			impSec.WriteString(imp.name)
			impSec.WriteByte(0x00) // kind 0 = func
			putUleb128(&impSec, imp.typeIdx)
		}
		buf.WriteByte(byte(wasm.SectionImport))
		putUleb128(&buf, uint32(impSec.Len()))
		buf.Write(impSec.Bytes())
	}

	// Function section (3)
	if len(funcs) > 0 {
		var funcSec bytes.Buffer
		putUleb128(&funcSec, uint32(len(funcs)))
		for _, fn := range funcs {
			putUleb128(&funcSec, fn.typeIdx)
		}
		buf.WriteByte(byte(wasm.SectionFunction))
		putUleb128(&buf, uint32(funcSec.Len()))
		buf.Write(funcSec.Bytes())
	}

	// Table section (4)
	if tableMin > 0 {
		var tabSec bytes.Buffer
		tabSec.WriteByte(1)    // 1 table
		tabSec.WriteByte(0x70) // funcref
		tabSec.WriteByte(0)    // no max
		putUleb128(&tabSec, tableMin)
		buf.WriteByte(byte(wasm.SectionTable))
		putUleb128(&buf, uint32(tabSec.Len()))
		buf.Write(tabSec.Bytes())
	}

	// Memory section (5)
	if memoryMin > 0 {
		var memSec bytes.Buffer
		memSec.WriteByte(1) // 1 memory
		memSec.WriteByte(0) // no max
		putUleb128(&memSec, memoryMin)
		buf.WriteByte(byte(wasm.SectionMemory))
		putUleb128(&buf, uint32(memSec.Len()))
		buf.Write(memSec.Bytes())
	}

	// Export section (7)
	numImported := uint32(len(imports))
	var expSec bytes.Buffer
	putUleb128(&expSec, uint32(len(funcs)))
	for i, fn := range funcs {
		putUleb128(&expSec, uint32(len(fn.name)))
		expSec.WriteString(fn.name)
		expSec.WriteByte(0) // export kind: function
		putUleb128(&expSec, numImported+uint32(i))
	}
	buf.WriteByte(byte(wasm.SectionExport))
	putUleb128(&buf, uint32(expSec.Len()))
	buf.Write(expSec.Bytes())

	// Element section (9)
	if len(elemFuncs) > 0 {
		var elemSec bytes.Buffer
		elemSec.WriteByte(1) // 1 segment
		elemSec.WriteByte(0) // table 0
		elemSec.WriteByte(byte(wasm.OpI32Const))
		putVarInt32(&elemSec, elemOffset)
		elemSec.WriteByte(byte(wasm.OpEnd))
		putUleb128(&elemSec, uint32(len(elemFuncs)))
		for _, fIdx := range elemFuncs {
			putUleb128(&elemSec, fIdx)
		}
		buf.WriteByte(byte(wasm.SectionElement))
		putUleb128(&buf, uint32(elemSec.Len()))
		buf.Write(elemSec.Bytes())
	}

	// Code section (10)
	if len(funcs) > 0 {
		var codeSec bytes.Buffer
		putUleb128(&codeSec, uint32(len(funcs)))
		for _, fn := range funcs {
			var bodyBuf bytes.Buffer
			putUleb128(&bodyBuf, 0) // 0 local declarations
			bodyBuf.Write(fn.body)

			putUleb128(&codeSec, uint32(bodyBuf.Len()))
			codeSec.Write(bodyBuf.Bytes())
		}
		buf.WriteByte(byte(wasm.SectionCode))
		putUleb128(&buf, uint32(codeSec.Len()))
		buf.Write(codeSec.Bytes())
	}

	return buf.Bytes()
}

func TestHostImportBasic(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// Register host function: env.add_five(x: i32) -> i32
	r.NewHostModule("env").
		ExportFunc("add_five", []max.ValType{max.ValTypeI32}, []max.ValType{max.ValTypeI32}, func(c *max.Caller, args []uint64) uint64 {
			runtime.GC() // Stress Go GC during host call to verify stack unwinding safety!
			return args[0] + 5
		})

	// Signature 0: (i32) -> i32
	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}

	// Imported func 0: env.add_five (typeIdx = 0)
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "add_five", typeIdx: 0},
	}

	// Local func 0 (overall funcIdx 1): calc(x) -> (add_five(x)) * 2
	// Bytecode:
	//   local.get 0
	//   call 0
	//   i32.const 2
	//   i32.mul
	//   end
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpCall))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&body, 2)
	body.WriteByte(byte(wasm.OpI32Mul))
	body.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "calc", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildWasmWithImports(types, imports, funcs, 0, 0, 0, nil)
	inst, err := r.InstantiateNamed(wasmBytes, "test_host_basic")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	calcFn := inst.Func("calc")
	if calcFn == nil {
		t.Fatal("exported function 'calc' not found")
	}

	tests := []struct {
		in   int64
		want int64
	}{
		{in: 7, want: (7 + 5) * 2},     // 24
		{in: 0, want: (0 + 5) * 2},     // 10
		{in: -10, want: (-10 + 5) * 2}, // -10
		{in: 100, want: (100 + 5) * 2}, // 210
	}

	for _, tt := range tests {
		got, err := calcFn.Call(max.EncodeI32(int32(tt.in)))
		if err != nil {
			t.Fatalf("calc(%d) error: %v", tt.in, err)
		}
		if int64(max.DecodeI32(got)) != tt.want {
			t.Errorf("calc(%d) = %d, want %d", tt.in, max.DecodeI32(got), tt.want)
		}
	}
}

func TestHostImportMultiArgI64(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// Register host function: env.host_fma(a: i64, b: i64, c: i64) -> i64
	r.NewHostModule("env").
		ExportFunc("host_fma", []max.ValType{max.ValTypeI64, max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			return args[0]*args[1] + args[2]
		})

	// Signature 0: (i64, i64, i64) -> i64
	types := []max.FuncType{
		{
			Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64, max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}

	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "host_fma", typeIdx: 0},
	}

	// Local func 0 (overall funcIdx 1): run_fma(a, b, c) -> host_fma(a, b, c)
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 1)
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 2)
	body.WriteByte(byte(wasm.OpCall))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "run_fma", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildWasmWithImports(types, imports, funcs, 0, 0, 0, nil)
	inst, err := r.InstantiateNamed(wasmBytes, "test_host_multi")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	fmaFn := inst.Func("run_fma")
	if fmaFn == nil {
		t.Fatal("exported function 'run_fma' not found")
	}

	res, err := fmaFn.Call3(100, 20, 3)
	if err != nil {
		t.Fatalf("run_fma error: %v", err)
	}
	if res != 2003 {
		t.Errorf("run_fma(100, 20, 3) = %d, want 2003", res)
	}

	allocs := testing.AllocsPerRun(100, func() {
		r, err := fmaFn.Call3(100, 20, 3)
		if err != nil || r != 2003 {
			t.Fatalf("unexpected call result: %d, err=%v", r, err)
		}
	})
	if allocs != 0 {
		t.Errorf("expected 0 allocs for Call3, got %f", allocs)
	}

	res2, err := fmaFn.Call3(7, 8, max.EncodeI64(-5))
	if err != nil {
		t.Fatalf("run_fma error: %v", err)
	}
	if max.DecodeI64(res2) != 51 {
		t.Errorf("run_fma(7, 8, -5) = %d, want 51", max.DecodeI64(res2))
	}
}

func TestHostImportMemoryAccess(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// Register host function: env.reverse_ascii(ptr: i32, len: i32) -> i32
	// Reverses memory bytes in-place!
	r.NewHostModule("env").
		ExportFunc("reverse_ascii", []max.ValType{max.ValTypeI32, max.ValTypeI32}, []max.ValType{max.ValTypeI32}, func(c *max.Caller, args []uint64) uint64 {
			ptr := uint32(args[0])
			l := uint32(args[1])
			data, err := c.View(ptr, l)
			if err != nil {
				return ^uint64(0)
			}
			for i, j := 0, int(l)-1; i < j; i, j = i+1, j-1 {
				data[i], data[j] = data[j], data[i]
			}
			return uint64(l)
		})

	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}

	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "reverse_ascii", typeIdx: 0},
	}

	// Local func 0: do_reverse(ptr, len) -> reverse_ascii(ptr, len)
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 1)
	body.WriteByte(byte(wasm.OpCall))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "do_reverse", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildWasmWithImports(types, imports, funcs, 1, 0, 0, nil) // 1 page memory
	inst, err := r.InstantiateNamed(wasmBytes, "test_host_mem")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	mem := inst.Memory()
	if mem == nil {
		t.Fatal("expected linear memory")
	}

	// Write test string at offset 64
	testStr := []byte("hello webassembly host!")
	copy(mem.Bytes()[64:], testStr)

	doRevFn := inst.Func("do_reverse")
	retLen, err := doRevFn.Call(64, uint64(len(testStr)))
	if err != nil {
		t.Fatalf("doRevFn error: %v", err)
	}
	if retLen != uint64(len(testStr)) {
		t.Fatalf("retLen = %d, want %d", retLen, len(testStr))
	}

	// Check reversed string in linear memory
	reversed := string(mem.Bytes()[64 : 64+len(testStr)])
	want := "!tsoh ylbmessabew olleh"
	if reversed != want {
		t.Errorf("reversed string = %q, want %q", reversed, want)
	}
}

func TestHostImportIndirectCall(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// Register host function: env.host_inc(x: i32) -> i32 (adds 100)
	r.NewHostModule("env").
		ExportFunc("host_inc", []max.ValType{max.ValTypeI32}, []max.ValType{max.ValTypeI32}, func(c *max.Caller, args []uint64) uint64 {
			return args[0] + 100
		})

	// Types:
	// Type 0: (i32) -> i32
	// Type 1: (i32, i32) -> i32 (tableIdx, val) -> i32
	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
		{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}

	// Imported func 0: env.host_inc (typeIdx = 0)
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "host_inc", typeIdx: 0},
	}

	// Local func 0 (overall funcIdx 1): local_double(x) -> x * 2 (typeIdx = 0)
	var doubleBody bytes.Buffer
	doubleBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&doubleBody, 0)
	doubleBody.WriteByte(byte(wasm.OpI32Const))
	putVarInt32(&doubleBody, 2)
	doubleBody.WriteByte(byte(wasm.OpI32Mul))
	doubleBody.WriteByte(byte(wasm.OpEnd))

	// Local func 1 (overall funcIdx 2): dispatch(table_idx, val) -> call_indirect type 0
	var dispatchBody bytes.Buffer
	dispatchBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&dispatchBody, 1) // arg: val
	dispatchBody.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&dispatchBody, 0) // table index
	dispatchBody.WriteByte(byte(wasm.OpCallIndirect))
	putUleb128(&dispatchBody, 0) // type 0
	dispatchBody.WriteByte(0)    // table 0
	dispatchBody.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "local_double", typeIdx: 0, body: doubleBody.Bytes()},
		{name: "dispatch", typeIdx: 1, body: dispatchBody.Bytes()},
	}

	// Table has min 2 elements
	// Element segment at offset 0 contains [0, 1]:
	//   Index 0 -> func 0 (imported host_inc!)
	//   Index 1 -> func 1 (local_double!)
	elemFuncs := []uint32{0, 1}

	wasmBytes := buildWasmWithImports(types, imports, funcs, 0, 2, 0, elemFuncs)
	inst, err := r.InstantiateNamed(wasmBytes, "test_host_indirect")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	dispatchFn := inst.Func("dispatch")
	if dispatchFn == nil {
		t.Fatal("exported function 'dispatch' not found")
	}

	// Dispatch to table[0] -> calls imported host_inc(42) -> 42 + 100 = 142
	res0, err := dispatchFn.Call(0, 42)
	if err != nil {
		t.Fatalf("dispatch(0, 42) error: %v", err)
	}
	if res0 != 142 {
		t.Errorf("dispatch(0, 42) = %d, want 142", res0)
	}

	// Dispatch to table[1] -> calls local_double(21) -> 21 * 2 = 42
	res1, err := dispatchFn.Call(1, 21)
	if err != nil {
		t.Fatalf("dispatch(1, 21) error: %v", err)
	}
	if res1 != 42 {
		t.Errorf("dispatch(1, 21) = %d, want 42", res1)
	}
}

func TestHostImportTypedFastPath(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer r.Close()

	// Register host callback
	r.NewHostModule("env").
		ExportFunc("host_mul", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			runtime.GC() // Verify GC safety on host bridge
			return args[0] * args[1]
		})

	types := []max.FuncType{
		{
			Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}

	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "host_mul", typeIdx: 0},
	}

	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 1)
	body.WriteByte(byte(wasm.OpCall))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "calc_mul", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildWasmWithImports(types, imports, funcs, 0, 0, 0, nil)
	inst, err := r.InstantiateNamed(wasmBytes, "test_host_typed")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	calcFn := inst.Func("calc_mul")
	if calcFn == nil {
		t.Fatal("calc_mul not found")
	}

	res, err := calcFn.Call2(7, 6)
	if err != nil {
		t.Fatalf("calc_mul error: %v", err)
	}
	if res != 42 {
		t.Fatalf("calc_mul(7, 6) = %d, want 42", res)
	}

	// Test 4-argument host function and Call4 zero-allocation handle:
	r.NewHostModule("env").
		ExportFunc("host_sum4", []max.ValType{max.ValTypeI64, max.ValTypeI64, max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			return args[0] + args[1] + args[2] + args[3]
		})

	types4 := []max.FuncType{
		{
			Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64, max.ValTypeI64, max.ValTypeI64},
			Results: []max.ValType{max.ValTypeI64},
		},
	}
	imports4 := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "host_sum4", typeIdx: 0},
	}

	var body4 bytes.Buffer
	body4.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body4, 0)
	body4.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body4, 1)
	body4.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body4, 2)
	body4.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body4, 3)
	body4.WriteByte(byte(wasm.OpCall))
	putUleb128(&body4, 0)
	body4.WriteByte(byte(wasm.OpEnd))

	funcs4 := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "calc_sum4", typeIdx: 0, body: body4.Bytes()},
	}

	wasmBytes4 := buildWasmWithImports(types4, imports4, funcs4, 0, 0, 0, nil)
	inst4, err := r.InstantiateNamed(wasmBytes4, "test_host_typed4")
	if err != nil {
		t.Fatalf("Instantiate sum4: %v", err)
	}

	sum4Fn := inst4.Func("calc_sum4")
	if sum4Fn == nil {
		t.Fatal("calc_sum4 not found")
	}

	res4, err := sum4Fn.Call4(10, 20, 30, 40)
	if err != nil || res4 != 100 {
		t.Fatalf("calc_sum4(10, 20, 30, 40) = %d, err=%v, want 100", res4, err)
	}

	allocs4 := testing.AllocsPerRun(100, func() {
		r, err := sum4Fn.Call4(10, 20, 30, 40)
		if err != nil || r != 100 {
			t.Fatalf("unexpected call result: %d, err=%v", r, err)
		}
	})
	if allocs4 != 0 {
		t.Errorf("expected 0 allocs for Call4, got %f", allocs4)
	}
}

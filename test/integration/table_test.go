package integration_test

import (
	"bytes"
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"testing"
)

// buildWasmWithTable constructs a Wasm binary containing Tables, Elements, Functions, Exports, and Code.
func buildWasmWithTable(
	types []max.FuncType,
	funcs []struct {
		name    string
		typeIdx uint32
		body    []byte
	},
	tableMin, tableMax uint32,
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

	// Function section (3)
	var funcSec bytes.Buffer
	putUleb128(&funcSec, uint32(len(funcs)))
	for _, fn := range funcs {
		putUleb128(&funcSec, fn.typeIdx)
	}
	buf.WriteByte(byte(wasm.SectionFunction))
	putUleb128(&buf, uint32(funcSec.Len()))
	buf.Write(funcSec.Bytes())

	// Table section (4)
	if tableMin > 0 {
		var tabSec bytes.Buffer
		tabSec.WriteByte(1)    // 1 table
		tabSec.WriteByte(0x70) // funcref
		if tableMax > 0 {
			tabSec.WriteByte(1) // has max
			putUleb128(&tabSec, tableMin)
			putUleb128(&tabSec, tableMax)
		} else {
			tabSec.WriteByte(0) // no max
			putUleb128(&tabSec, tableMin)
		}
		buf.WriteByte(byte(wasm.SectionTable))
		putUleb128(&buf, uint32(tabSec.Len()))
		buf.Write(tabSec.Bytes())
	}

	// Export section (7)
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

	// Element section (9)
	if len(elemFuncs) > 0 {
		var elemSec bytes.Buffer
		elemSec.WriteByte(1) // 1 element segment
		elemSec.WriteByte(0) // active segment for table 0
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
	var codeSec bytes.Buffer
	putUleb128(&codeSec, uint32(len(funcs)))
	for _, fn := range funcs {
		var bodyBuf bytes.Buffer
		bodyBuf.WriteByte(0) // 0 local declarations
		bodyBuf.Write(fn.body)
		bodyBuf.WriteByte(byte(wasm.OpEnd))

		putUleb128(&codeSec, uint32(bodyBuf.Len()))
		codeSec.Write(bodyBuf.Bytes())
	}
	buf.WriteByte(byte(wasm.SectionCode))
	putUleb128(&buf, uint32(codeSec.Len()))
	buf.Write(codeSec.Bytes())

	return buf.Bytes()
}

func TestCallIndirect(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// Type 0: (i32, i32) -> i32 (binary math operations)
	sigBinaryI32 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32, max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}
	// Type 1: (i32, i32, i32) -> i32 (dispatcher: a, b, target_idx)
	sigDispatchI32 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32, max.ValTypeI32, max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}
	// Type 2: (i64, i64) -> i64
	sigBinaryI64 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
		Results: []max.ValType{max.ValTypeI64},
	}
	// Type 3: (i64, i64, i32) -> i64
	sigDispatchI64 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64, max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI64},
	}

	types := []max.FuncType{sigBinaryI32, sigDispatchI32, sigBinaryI64, sigDispatchI64}

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		// func 0: add(a, b) -> a + b
		{
			name:    "add",
			typeIdx: 0,
			body:    []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Add)},
		},
		// func 1: sub(a, b) -> a - b
		{
			name:    "sub",
			typeIdx: 0,
			body:    []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Sub)},
		},
		// func 2: mul(a, b) -> a * b
		{
			name:    "mul",
			typeIdx: 0,
			body:    []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Mul)},
		},
		// func 3: dispatchI32(a, b, idx): calls function at idx with (a, b)
		// bytecode: (local.get 0) (local.get 1) (local.get 2) (call_indirect type=0 table=0)
		{
			name:    "dispatchI32",
			typeIdx: 1,
			body: []byte{
				byte(wasm.OpLocalGet), 0,
				byte(wasm.OpLocalGet), 1,
				byte(wasm.OpLocalGet), 2,
				byte(wasm.OpCallIndirect), 0, 0, // type 0, table 0
			},
		},
		// func 4: add64(a, b) -> a + b (64-bit)
		{
			name:    "add64",
			typeIdx: 2,
			body:    []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64Add)},
		},
		// func 5: dispatchI64(a, b, idx): calls function at idx with (a, b)
		{
			name:    "dispatchI64",
			typeIdx: 3,
			body: []byte{
				byte(wasm.OpLocalGet), 0,
				byte(wasm.OpLocalGet), 1,
				byte(wasm.OpLocalGet), 2,
				byte(wasm.OpCallIndirect), 2, 0, // type 2, table 0
			},
		},
	}

	// Table with 5 entries: elements [add, sub, mul, <empty>, add64]
	elemFuncs := []uint32{0, 1, 2, 4}

	wasmBytes := buildWasmWithTable(types, funcs, 5, 10, 0, elemFuncs)
	inst, err := r.InstantiateNamed(wasmBytes, "test_table")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	fnDispatchI32 := inst.Func("dispatchI32")
	fnDispatchI64 := inst.Func("dispatchI64")

	// Test dispatching to add (index 0)
	gotAdd, err := fnDispatchI32.Call(10, 20, 0)
	if err != nil {
		t.Fatalf("dispatch(add): %v", err)
	}
	if gotAdd != 30 {
		t.Errorf("dispatch(10, 20, 0) [add] = %d, want 30", gotAdd)
	}

	// Test dispatching to sub (index 1)
	gotSub, _ := fnDispatchI32.Call(100, 35, 1)
	if gotSub != 65 {
		t.Errorf("dispatch(100, 35, 1) [sub] = %d, want 65", gotSub)
	}

	// Test dispatching to mul (index 2)
	gotMul, _ := fnDispatchI32.Call(6, 7, 2)
	if gotMul != 42 {
		t.Errorf("dispatch(6, 7, 2) [mul] = %d, want 42", gotMul)
	}

	// Test dispatching to 64-bit add (index 3)
	gotAdd64, err := fnDispatchI64.Call(10000000000, 20000000000, 3)
	if err != nil {
		t.Fatalf("dispatchI64: %v", err)
	}
	if gotAdd64 != 30000000000 {
		t.Errorf("dispatchI64 = %d, want 30000000000", gotAdd64)
	}
}

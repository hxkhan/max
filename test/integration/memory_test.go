package integration_test

import (
	"bytes"
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"testing"
)

// buildWasmWithMem constructs a Wasm binary containing Memory, optional Data, and Code sections.
func buildWasmWithMem(funcName string, sig max.FuncType, body []byte, minPages, maxPages uint32, dataOffset int32, dataPayload []byte) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}) // magic + version 1

	// Type section (1)
	var typeSec bytes.Buffer
	typeSec.WriteByte(1)    // 1 type
	typeSec.WriteByte(0x60) // func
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

	// Function section (3)
	var funcSec bytes.Buffer
	funcSec.WriteByte(1) // 1 func
	funcSec.WriteByte(0) // type index 0
	buf.WriteByte(byte(wasm.SectionFunction))
	putUleb128(&buf, uint32(funcSec.Len()))
	buf.Write(funcSec.Bytes())

	// Memory section (5)
	var memSec bytes.Buffer
	memSec.WriteByte(1) // 1 memory declaration
	if maxPages > 0 {
		memSec.WriteByte(1) // flags: has max
		putUleb128(&memSec, minPages)
		putUleb128(&memSec, maxPages)
	} else {
		memSec.WriteByte(0) // flags: no max
		putUleb128(&memSec, minPages)
	}
	buf.WriteByte(byte(wasm.SectionMemory))
	putUleb128(&buf, uint32(memSec.Len()))
	buf.Write(memSec.Bytes())

	// Export section (7)
	var expSec bytes.Buffer
	expSec.WriteByte(1) // 1 export
	putUleb128(&expSec, uint32(len(funcName)))
	expSec.WriteString(funcName)
	expSec.WriteByte(0) // export kind: function
	expSec.WriteByte(0) // function index 0
	buf.WriteByte(byte(wasm.SectionExport))
	putUleb128(&buf, uint32(expSec.Len()))
	buf.Write(expSec.Bytes())

	// Code section (10)
	var codeSec bytes.Buffer
	codeSec.WriteByte(1) // 1 function body

	var bodyBuf bytes.Buffer
	bodyBuf.WriteByte(0) // 0 local declarations
	bodyBuf.Write(body)
	bodyBuf.WriteByte(byte(wasm.OpEnd))

	putUleb128(&codeSec, uint32(bodyBuf.Len()))
	codeSec.Write(bodyBuf.Bytes())

	buf.WriteByte(byte(wasm.SectionCode))
	putUleb128(&buf, uint32(codeSec.Len()))
	buf.Write(codeSec.Bytes())

	// Data section (11)
	if len(dataPayload) > 0 {
		var dataSec bytes.Buffer
		dataSec.WriteByte(1) // 1 data segment
		dataSec.WriteByte(0) // active segment for memory 0
		dataSec.WriteByte(byte(wasm.OpI32Const))
		putVarInt32(&dataSec, dataOffset)
		dataSec.WriteByte(byte(wasm.OpEnd))
		putUleb128(&dataSec, uint32(len(dataPayload)))
		dataSec.Write(dataPayload)

		buf.WriteByte(byte(wasm.SectionData))
		putUleb128(&buf, uint32(dataSec.Len()))
		buf.Write(dataSec.Bytes())
	}

	return buf.Bytes()
}

func putVarInt32(buf *bytes.Buffer, v int32) {
	more := true
	for more {
		b := byte(v & 0x7f)
		v >>= 7
		if (v == 0 && (b&0x40) == 0) || (v == -1 && (b&0x40) != 0) {
			more = false
		} else {
			b |= 0x80
		}
		buf.WriteByte(b)
	}
}

func TestMemorySizeAndGrow(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigSize := max.FuncType{Results: []max.ValType{max.ValTypeI32}}
	bodySize := []byte{byte(wasm.OpMemorySize), 0}
	wasmSize := buildWasmWithMem("size", sigSize, bodySize, 1, 5, 0, nil)

	inst, err := r.InstantiateNamed(wasmSize, "test_size")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	fnSize := inst.Func("size")
	initialSize, err := fnSize.Call0()
	if err != nil {
		t.Fatalf("Call0: %v", err)
	}
	if initialSize != 1 {
		t.Errorf("initial memory.size = %d, want 1", initialSize)
	}

	// Test grow helper on instance
	prev, err := inst.GrowMemory(2)
	if err != nil || prev != 1 {
		t.Errorf("Grow(2) prev = %d, want 1, err = %v", prev, err)
	}

	newSize, _ := fnSize.Call0()
	if newSize != 3 {
		t.Errorf("memory.size after grow(2) = %d, want 3", newSize)
	}

	// Exceed max (max=5, current=3, +3 would be 6)
	prevFail, err := inst.GrowMemory(3)
	if err == nil || prevFail != -1 {
		t.Errorf("Grow(3) over max should fail with -1, got %d", prevFail)
	}

	// Grow up to exact max: +2 = 5
	prevOk, err := inst.GrowMemory(2)
	if err != nil || prevOk != 3 {
		t.Errorf("Grow(2) to max prev = %d, want 3, err = %v", prevOk, err)
	}

	finalSize, _ := fnSize.Call0()
	if finalSize != 5 {
		t.Errorf("memory.size at max = %d, want 5", finalSize)
	}
}

func TestI32LoadStore(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// store(addr, val): (local.get 0) (local.get 1) (i32.store offset=0 align=2)
	sigStore := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}}
	bodyStore := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpI32Store), 2, 0, // align=2, offset=0
	}

	// load(addr): (local.get 0) (i32.load offset=0 align=2)
	sigLoad := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}}
	bodyLoad := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpI32Load), 2, 0, // align=2, offset=0
	}

	// loadOffset4(addr): (local.get 0) (i32.load offset=4 align=2)
	bodyLoadOff4 := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpI32Load), 2, 4, // align=2, offset=4
	}

	instStore, err := r.InstantiateNamed(buildWasmWithMem("store", sigStore, bodyStore, 1, 0, 0, nil), "store_mod")
	if err != nil {
		t.Fatalf("Instantiate store: %v", err)
	}
	instLoad, err := r.InstantiateNamed(buildWasmWithMem("load", sigLoad, bodyLoad, 1, 0, 0, nil), "load_mod")
	if err != nil {
		t.Fatalf("Instantiate load: %v", err)
	}
	instLoadOff4, err := r.InstantiateNamed(buildWasmWithMem("loadOff4", sigLoad, bodyLoadOff4, 1, 0, 0, nil), "load_off4_mod")
	if err != nil {
		t.Fatalf("Instantiate loadOff4: %v", err)
	}

	// Share the same linear memory between instances to test read-after-write
	mem := instStore.Memory()
	instLoad.SetMemory(mem)
	instLoadOff4.SetMemory(mem)

	fnStore := instStore.Func("store")
	fnLoad := instLoad.Func("load")
	fnLoadOff4 := instLoadOff4.Func("loadOff4")

	// Store 0x12345678 at address 100
	fnStore.Call2(100, 0x12345678)
	val, err := fnLoad.Call1(100)
	if err != nil {
		t.Fatalf("Call1: %v", err)
	}
	if val != 0x12345678 {
		t.Errorf("i32.load at 100 = 0x%x, want 0x12345678", val)
	}

	// Store 42 at address 104
	fnStore.Call2(104, 42)
	val42, _ := fnLoad.Call1(104)
	if val42 != 42 {
		t.Errorf("i32.load at 104 = %d, want 42", val42)
	}

	// Read address 100 with offset 4 -> should also read 42
	valWithOffset, _ := fnLoadOff4.Call1(100)
	if valWithOffset != 42 {
		t.Errorf("i32.load(offset=4) at 100 = %d, want 42", valWithOffset)
	}
}

func TestI64LoadStore(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigStore := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI64}}
	bodyStore := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpI64Store), 3, 0, // align=3, offset=0
	}

	sigLoad := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI64}}
	bodyLoad := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpI64Load), 3, 0, // align=3, offset=0
	}

	instStore, _ := r.InstantiateNamed(buildWasmWithMem("store64", sigStore, bodyStore, 1, 0, 0, nil), "store64")
	instLoad, _ := r.InstantiateNamed(buildWasmWithMem("load64", sigLoad, bodyLoad, 1, 0, 0, nil), "load64")

	instLoad.SetMemory(instStore.Memory())

	fnStore := instStore.Func("store64")
	fnLoad := instLoad.Func("load64")

	var want uint64 = 0x0123456789ABCDEF
	fnStore.Call2(256, want)
	got, _ := fnLoad.Call1(256)
	if got != want {
		t.Errorf("i64.load = 0x%x, want 0x%x", got, want)
	}
}

func TestSubwordLoadStore(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// I32.store8 and load8_u / load8_s
	sigStore8 := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}}
	bodyStore8 := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Store8), 0, 0}

	sigLoadI32 := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}}
	bodyLoad8U := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Load8U), 0, 0}
	bodyLoad8S := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Load8S), 0, 0}

	instStore8, _ := r.InstantiateNamed(buildWasmWithMem("store8", sigStore8, bodyStore8, 1, 0, 0, nil), "s8")
	instLoad8U, _ := r.InstantiateNamed(buildWasmWithMem("load8u", sigLoadI32, bodyLoad8U, 1, 0, 0, nil), "l8u")
	instLoad8S, _ := r.InstantiateNamed(buildWasmWithMem("load8s", sigLoadI32, bodyLoad8S, 1, 0, 0, nil), "l8s")

	mem := instStore8.Memory()
	instLoad8U.SetMemory(mem)
	instLoad8S.SetMemory(mem)

	fnStore8 := instStore8.Func("store8")
	fnLoad8U := instLoad8U.Func("load8u")
	fnLoad8S := instLoad8S.Func("load8s")

	// Store byte 0xFE (254 as uint8, -2 as signed int8) at address 500
	fnStore8.Call2(500, 0xFE)
	gotU, _ := fnLoad8U.Call1(500)
	if gotU != 0xFE {
		t.Errorf("i32.load8_u = 0x%x, want 0xFE", gotU)
	}
	gotS, _ := fnLoad8S.Call1(500)
	if max.DecodeI32(gotS) != -2 {
		t.Errorf("i32.load8_s = %d, want -2", max.DecodeI32(gotS))
	}

	// I32.store16 and load16_u / load16_s
	sigStore16 := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}}
	bodyStore16 := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Store16), 1, 0}
	bodyLoad16U := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Load16U), 1, 0}
	bodyLoad16S := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Load16S), 1, 0}

	instStore16, _ := r.InstantiateNamed(buildWasmWithMem("store16", sigStore16, bodyStore16, 1, 0, 0, nil), "s16")
	instLoad16U, _ := r.InstantiateNamed(buildWasmWithMem("load16u", sigLoadI32, bodyLoad16U, 1, 0, 0, nil), "l16u")
	instLoad16S, _ := r.InstantiateNamed(buildWasmWithMem("load16s", sigLoadI32, bodyLoad16S, 1, 0, 0, nil), "l16s")

	instStore16.SetMemory(mem)
	instLoad16U.SetMemory(mem)
	instLoad16S.SetMemory(mem)

	fnStore16 := instStore16.Func("store16")
	fnLoad16U := instLoad16U.Func("load16u")
	fnLoad16S := instLoad16S.Func("load16s")

	// Store word 0xFFF0 (65520 as uint16, -16 as signed int16) at address 600
	fnStore16.Call2(600, 0xFFF0)
	got16U, _ := fnLoad16U.Call1(600)
	if got16U != 0xFFF0 {
		t.Errorf("i32.load16_u = 0x%x, want 0xFFF0", got16U)
	}
	got16S, _ := fnLoad16S.Call1(600)
	if max.DecodeI32(got16S) != -16 {
		t.Errorf("i32.load16_s = %d, want -16", max.DecodeI32(got16S))
	}

	// I64.load32_u and i64.load32_s
	sigLoadI64 := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI64}}
	bodyLoad32U := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64Load32U), 2, 0}
	bodyLoad32S := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64Load32S), 2, 0}

	instLoad32U, _ := r.InstantiateNamed(buildWasmWithMem("l32u", sigLoadI64, bodyLoad32U, 1, 0, 0, nil), "l32u")
	instLoad32S, _ := r.InstantiateNamed(buildWasmWithMem("l32s", sigLoadI64, bodyLoad32S, 1, 0, 0, nil), "l32s")

	instLoad32U.SetMemory(mem)
	instLoad32S.SetMemory(mem)

	// Write 0xFFFFFFFF into address 700 (using store16 twice or directly to memory)
	mem.Bytes()[700] = 0xFF
	mem.Bytes()[701] = 0xFF
	mem.Bytes()[702] = 0xFF
	mem.Bytes()[703] = 0xFF

	fnLoad32U := instLoad32U.Func("l32u")
	fnLoad32S := instLoad32S.Func("l32s")

	got32U, _ := fnLoad32U.Call1(700)
	if got32U != 0xFFFFFFFF {
		t.Errorf("i64.load32_u = 0x%x, want 0xFFFFFFFF", got32U)
	}
	got32S, _ := fnLoad32S.Call1(700)
	if max.DecodeI64(got32S) != -1 {
		t.Errorf("i64.load32_s = %d, want -1", max.DecodeI64(got32S))
	}
}

func TestDataSectionInitialization(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	payload := []byte("Antigravity WASM Runtime")
	sigLoad := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}}
	bodyLoad := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Load8U), 0, 0}

	wasmBin := buildWasmWithMem("readByte", sigLoad, bodyLoad, 1, 0, 1024, payload)
	inst, err := r.InstantiateNamed(wasmBin, "data_test")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	// Verify memory backing store directly
	mem := inst.Memory()
	if string(mem.Bytes()[1024:1024+len(payload)]) != string(payload) {
		t.Errorf("linear memory data mismatch: got %q, want %q", mem.Bytes()[1024:1024+len(payload)], payload)
	}

	// Verify through JIT execution
	fnRead := inst.Func("readByte")
	for i, wantCh := range payload {
		ch, err := fnRead.Call1(uint64(1024 + i))
		if err != nil {
			t.Fatalf("Call1(%d): %v", 1024+i, err)
		}
		if byte(ch) != wantCh {
			t.Errorf("readByte(%d) = %c, want %c", 1024+i, ch, wantCh)
		}
	}
}

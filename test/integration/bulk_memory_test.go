package integration_test

import (
	"bytes"
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"os"
	"os/exec"
	"testing"
)

// buildWasmWithBulkMemory constructs a Wasm binary with bulk memory instructions.
func buildWasmBulk(funcs []struct {
	name string
	sig  max.FuncType
	body []byte
}, minPages uint32, passiveData [][]byte) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}) // magic + version 1

	// Type section (1)
	var typeSec bytes.Buffer
	putUleb128(&typeSec, uint32(len(funcs)))
	for _, fn := range funcs {
		typeSec.WriteByte(0x60) // func
		putUleb128(&typeSec, uint32(len(fn.sig.Params)))
		for _, p := range fn.sig.Params {
			typeSec.WriteByte(byte(p))
		}
		putUleb128(&typeSec, uint32(len(fn.sig.Results)))
		for _, r := range fn.sig.Results {
			typeSec.WriteByte(byte(r))
		}
	}
	buf.WriteByte(byte(wasm.SectionType))
	putUleb128(&buf, uint32(typeSec.Len()))
	buf.Write(typeSec.Bytes())

	// Function section (3)
	var funcSec bytes.Buffer
	putUleb128(&funcSec, uint32(len(funcs)))
	for i := range funcs {
		putUleb128(&funcSec, uint32(i))
	}
	buf.WriteByte(byte(wasm.SectionFunction))
	putUleb128(&buf, uint32(funcSec.Len()))
	buf.Write(funcSec.Bytes())

	// Memory section (5)
	var memSec bytes.Buffer
	memSec.WriteByte(1) // 1 memory
	memSec.WriteByte(0) // no max
	putUleb128(&memSec, minPages)
	buf.WriteByte(byte(wasm.SectionMemory))
	putUleb128(&buf, uint32(memSec.Len()))
	buf.Write(memSec.Bytes())

	// Export section (7)
	var expSec bytes.Buffer
	putUleb128(&expSec, uint32(len(funcs)+1))
	// export "memory"
	putUleb128(&expSec, uint32(len("memory")))
	expSec.WriteString("memory")
	expSec.WriteByte(2) // memory export
	expSec.WriteByte(0) // memory index 0
	// export functions
	for i, fn := range funcs {
		putUleb128(&expSec, uint32(len(fn.name)))
		expSec.WriteString(fn.name)
		expSec.WriteByte(0) // func export
		putUleb128(&expSec, uint32(i))
	}
	buf.WriteByte(byte(wasm.SectionExport))
	putUleb128(&buf, uint32(expSec.Len()))
	buf.Write(expSec.Bytes())

	// Data count section (12), which memory.init and data.drop require
	if len(passiveData) > 0 {
		var countSec bytes.Buffer
		putUleb128(&countSec, uint32(len(passiveData)))
		buf.WriteByte(byte(wasm.SectionDataCount))
		putUleb128(&buf, uint32(countSec.Len()))
		buf.Write(countSec.Bytes())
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

	// Data section (11) for passive segments
	if len(passiveData) > 0 {
		var dataSec bytes.Buffer
		putUleb128(&dataSec, uint32(len(passiveData)))
		for _, data := range passiveData {
			dataSec.WriteByte(1) // passive segment
			putUleb128(&dataSec, uint32(len(data)))
			dataSec.Write(data)
		}
		buf.WriteByte(byte(wasm.SectionData))
		putUleb128(&buf, uint32(dataSec.Len()))
		buf.Write(dataSec.Bytes())
	}

	return buf.Bytes()
}

func TestBulkMemoryCopy(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// copy_fn(dst, src, len): (memory.copy 0 0)
	sigCopy := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32, max.ValTypeI32}}
	bodyCopy := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpLocalGet), 2,
		byte(wasm.OpPrefixFC), byte(wasm.OpMemoryCopy), 0, 0,
	}

	wasmBytes := buildWasmBulk([]struct {
		name string
		sig  max.FuncType
		body []byte
	}{
		{"memcopy", sigCopy, bodyCopy},
	}, 1, nil)

	inst, err := r.InstantiateNamed(wasmBytes, "test_bulk_copy")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	mem := inst.Memory()
	// Fill source buffer at offset 100 with [0, 1, 2, ... 99]
	for i := 0; i < 100; i++ {
		mem.Bytes()[100+i] = byte(i + 1)
	}

	fnCopy := inst.Func("memcopy")

	// Non-overlapping copy: copy 50 bytes from 100 to 300
	if _, err := fnCopy.Call(300, 100, 50); err != nil {
		t.Fatalf("fnCopy non-overlapping failed: %v", err)
	}
	for i := 0; i < 50; i++ {
		if mem.Bytes()[300+i] != byte(i+1) {
			t.Fatalf("mismatch at dst %d: got %d, want %d", 300+i, mem.Bytes()[300+i], i+1)
		}
	}

	// Overlapping copy: copy 50 bytes from 100 to 120 (dst > src)
	if _, err := fnCopy.Call(120, 100, 50); err != nil {
		t.Fatalf("fnCopy overlapping dst>src failed: %v", err)
	}
	for i := 0; i < 50; i++ {
		if mem.Bytes()[120+i] != byte(i+1) {
			t.Fatalf("mismatch in overlap dst>src at %d: got %d, want %d", 120+i, mem.Bytes()[120+i], i+1)
		}
	}

	// Zero length copy: should succeed without error
	if _, err := fnCopy.Call(0, 0, 0); err != nil {
		t.Fatalf("zero length copy failed: %v", err)
	}
}

func TestBulkMemoryFill(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// fill_fn(dst, val, len): (memory.fill 0)
	sigFill := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32, max.ValTypeI32}}
	bodyFill := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpLocalGet), 2,
		byte(wasm.OpPrefixFC), byte(wasm.OpMemoryFill), 0,
	}

	wasmBytes := buildWasmBulk([]struct {
		name string
		sig  max.FuncType
		body []byte
	}{
		{"memfill", sigFill, bodyFill},
	}, 1, nil)

	inst, err := r.InstantiateNamed(wasmBytes, "test_bulk_fill")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	mem := inst.Memory()
	fnFill := inst.Func("memfill")

	// Fill 200 bytes at offset 400 with 0x7E
	if _, err := fnFill.Call(400, 0x7E, 200); err != nil {
		t.Fatalf("fnFill failed: %v", err)
	}
	for i := 400; i < 600; i++ {
		if mem.Bytes()[i] != 0x7E {
			t.Fatalf("fill mismatch at %d: got %x, want 0x7E", i, mem.Bytes()[i])
		}
	}
	// Check boundary
	if mem.Bytes()[399] != 0 || mem.Bytes()[600] != 0 {
		t.Fatalf("fill overflowed boundary: 399=%d, 600=%d", mem.Bytes()[399], mem.Bytes()[600])
	}

	// Fill 100 bytes with 0
	if _, err := fnFill.Call(450, 0, 100); err != nil {
		t.Fatalf("fnFill zero failed: %v", err)
	}
	for i := 450; i < 550; i++ {
		if mem.Bytes()[i] != 0 {
			t.Fatalf("zero fill mismatch at %d: got %x, want 0", i, mem.Bytes()[i])
		}
	}
	if mem.Bytes()[449] != 0x7E || mem.Bytes()[550] != 0x7E {
		t.Fatalf("zero fill bounds corrupted")
	}
}

func TestBulkMemoryInitAndDrop(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// meminit(dst, src, len): (memory.init dataIdx=0 0)
	sigInit := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32, max.ValTypeI32}}
	bodyInit := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpLocalGet), 2,
		byte(wasm.OpPrefixFC), byte(wasm.OpMemoryInit), 0, 0,
	}

	// datadrop(): (data.drop dataIdx=0)
	sigDrop := max.FuncType{}
	bodyDrop := []byte{
		byte(wasm.OpPrefixFC), byte(wasm.OpDataDrop), 0,
	}

	passiveData := [][]byte{
		[]byte("Hello WebAssembly Bulk Memory!"),
	}

	wasmBytes := buildWasmBulk([]struct {
		name string
		sig  max.FuncType
		body []byte
	}{
		{"meminit", sigInit, bodyInit},
		{"datadrop", sigDrop, bodyDrop},
	}, 1, passiveData)

	inst, err := r.InstantiateNamed(wasmBytes, "test_bulk_init")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	fnInit := inst.Func("meminit")
	fnDrop := inst.Func("datadrop")
	mem := inst.Memory()

	// Copy passive data to memory at offset 500
	payload := passiveData[0]
	if _, err := fnInit.Call(500, 0, uint64(len(payload))); err != nil {
		t.Fatalf("fnInit failed: %v", err)
	}
	if !bytes.Equal(mem.Bytes()[500:500+len(payload)], payload) {
		t.Fatalf("init data mismatch: got %s, want %s", string(mem.Bytes()[500:500+len(payload)]), string(payload))
	}

	// Drop the data segment
	if _, err := fnDrop.Call(); err != nil {
		t.Fatalf("fnDrop failed: %v", err)
	}

	// Zero length init after drop should succeed
	if _, err := fnInit.Call(0, 0, 0); err != nil {
		t.Fatalf("fnInit with len 0 after drop failed: %v", err)
	}
}

func TestBulkMemoryTraps(t *testing.T) {
	if os.Getenv("TEST_BULK_OOB_COPY") == "1" {
		r, _ := max.NewEngine()
		sigCopy := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32, max.ValTypeI32}}
		bodyCopy := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpLocalGet), 1,
			byte(wasm.OpLocalGet), 2,
			byte(wasm.OpPrefixFC), byte(wasm.OpMemoryCopy), 0, 0,
		}
		inst, _ := r.InstantiateNamed(buildWasmBulk([]struct {
			name string
			sig  max.FuncType
			body []byte
		}{{"memcopy", sigCopy, bodyCopy}}, 1, nil), "oob_copy")
		fn := inst.Func("memcopy")
		// dst=65500 + len=100 = 65600 > 65536 -> MUST TRAP!
		if _, err := fn.Call(65500, 0, 100); err != nil {
			os.Exit(2)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestBulkMemoryTraps$")
	cmd.Env = append(os.Environ(), "TEST_BULK_OOB_COPY=1")
	err := cmd.Run()
	if err == nil {
		t.Fatalf("expected out-of-bounds memory.copy to trap, but process exited cleanly")
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		t.Logf("Process correctly trapped out-of-bounds memory.copy with status: %v", exitErr)
	} else {
		t.Fatalf("expected ExitError, got: %v", err)
	}
}

func TestBulkMemoryFillTrap(t *testing.T) {
	if os.Getenv("TEST_BULK_OOB_FILL") == "1" {
		r, _ := max.NewEngine()
		sigFill := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32, max.ValTypeI32}}
		bodyFill := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpLocalGet), 1,
			byte(wasm.OpLocalGet), 2,
			byte(wasm.OpPrefixFC), byte(wasm.OpMemoryFill), 0,
		}
		inst, _ := r.InstantiateNamed(buildWasmBulk([]struct {
			name string
			sig  max.FuncType
			body []byte
		}{{"memfill", sigFill, bodyFill}}, 1, nil), "oob_fill")
		fn := inst.Func("memfill")
		// dst=65500 + len=50 = 65550 > 65536 -> MUST TRAP!
		if _, err := fn.Call(65500, 0xFF, 50); err != nil {
			os.Exit(2)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestBulkMemoryFillTrap$")
	cmd.Env = append(os.Environ(), "TEST_BULK_OOB_FILL=1")
	err := cmd.Run()
	if err == nil {
		t.Fatalf("expected out-of-bounds memory.fill to trap, but process exited cleanly")
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		t.Logf("Process correctly trapped out-of-bounds memory.fill with status: %v", exitErr)
	} else {
		t.Fatalf("expected ExitError, got: %v", err)
	}
}

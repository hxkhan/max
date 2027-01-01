package max_test

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func putUleb128(buf *bytes.Buffer, val uint32) {
	for {
		b := byte(val & 0x7f)
		val >>= 7
		if val == 0 {
			buf.WriteByte(b)
			return
		}
		buf.WriteByte(b | 0x80)
	}
}

func buildTestWasm(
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
	memMin uint32,
	dataSeg []byte,
) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Types
	var typeSec bytes.Buffer
	putUleb128(&typeSec, uint32(len(types)))
	for _, sig := range types {
		typeSec.WriteByte(0x60)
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

	// Imports
	if len(imports) > 0 {
		var impSec bytes.Buffer
		putUleb128(&impSec, uint32(len(imports)))
		for _, imp := range imports {
			putUleb128(&impSec, uint32(len(imp.mod)))
			impSec.WriteString(imp.mod)
			putUleb128(&impSec, uint32(len(imp.name)))
			impSec.WriteString(imp.name)
			impSec.WriteByte(0x00) // func
			putUleb128(&impSec, imp.typeIdx)
		}
		buf.WriteByte(byte(wasm.SectionImport))
		putUleb128(&buf, uint32(impSec.Len()))
		buf.Write(impSec.Bytes())
	}

	// Functions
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

	// Memory
	if memMin > 0 {
		var memSec bytes.Buffer
		memSec.WriteByte(1)
		memSec.WriteByte(0)
		putUleb128(&memSec, memMin)
		buf.WriteByte(byte(wasm.SectionMemory))
		putUleb128(&buf, uint32(memSec.Len()))
		buf.Write(memSec.Bytes())
	}

	// Exports
	numImported := uint32(len(imports))
	var expSec bytes.Buffer
	exportCount := uint32(len(funcs))
	if memMin > 0 {
		exportCount++
	}
	putUleb128(&expSec, exportCount)
	for i, fn := range funcs {
		putUleb128(&expSec, uint32(len(fn.name)))
		expSec.WriteString(fn.name)
		expSec.WriteByte(0) // func
		putUleb128(&expSec, numImported+uint32(i))
	}
	if memMin > 0 {
		putUleb128(&expSec, uint32(len("memory")))
		expSec.WriteString("memory")
		expSec.WriteByte(2) // memory
		putUleb128(&expSec, 0)
	}
	buf.WriteByte(byte(wasm.SectionExport))
	putUleb128(&buf, uint32(expSec.Len()))
	buf.Write(expSec.Bytes())

	// Code
	if len(funcs) > 0 {
		var codeSec bytes.Buffer
		putUleb128(&codeSec, uint32(len(funcs)))
		for _, fn := range funcs {
			var bodyBuf bytes.Buffer
			putUleb128(&bodyBuf, 0)
			bodyBuf.Write(fn.body)
			putUleb128(&codeSec, uint32(bodyBuf.Len()))
			codeSec.Write(bodyBuf.Bytes())
		}
		buf.WriteByte(byte(wasm.SectionCode))
		putUleb128(&buf, uint32(codeSec.Len()))
		buf.Write(codeSec.Bytes())
	}

	// Data
	if len(dataSeg) > 0 {
		var dataSec bytes.Buffer
		dataSec.WriteByte(1) // 1 segment
		dataSec.WriteByte(0) // mem 0
		dataSec.WriteByte(byte(wasm.OpI32Const))
		putUleb128(&dataSec, 16) // offset 16
		dataSec.WriteByte(byte(wasm.OpEnd))
		putUleb128(&dataSec, uint32(len(dataSeg)))
		dataSec.Write(dataSeg)
		buf.WriteByte(byte(wasm.SectionData))
		putUleb128(&buf, uint32(dataSec.Len()))
		buf.Write(dataSec.Bytes())
	}

	return buf.Bytes()
}

func TestHostModule_BasicExportAndCall(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	var loggedMsg string
	eng.NewHostModule("env").
		ExportFunc("log_msg", []max.ValType{max.ValTypeI32, max.ValTypeI32}, nil, func(caller *max.Caller, args []uint64) uint64 {
			str, err := caller.ReadString(uint32(args[0]), uint32(args[1]))
			if err != nil {
				t.Errorf("ReadString failed: %v", err)
			}
			loggedMsg = str
			return 0
		}).
		ExportFunc("add", []max.ValType{max.ValTypeI32, max.ValTypeI32}, []max.ValType{max.ValTypeI32}, func(caller *max.Caller, args []uint64) uint64 {
			return uint64(uint32(args[0]) + uint32(args[1]))
		}).
		ExportFunc("multiply", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(caller *max.Caller, args []uint64) uint64 {
			return args[0] * args[1]
		})

	types := []max.FuncType{
		// 0: (i32, i32) -> i32
		{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
		// 1: (i64, i64) -> i64
		{Params: []max.ValType{max.ValTypeI64, max.ValTypeI64}, Results: []max.ValType{max.ValTypeI64}},
		// 2: (i32, i32) -> void
		{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}},
		// 3: () -> void
		{},
	}

	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "add", typeIdx: 0},
		{mod: "env", name: "multiply", typeIdx: 1},
		{mod: "env", name: "log_msg", typeIdx: 2},
	}

	// call_add: local.get 0; local.get 1; call 0; end
	var bodyAdd bytes.Buffer
	bodyAdd.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&bodyAdd, 0)
	bodyAdd.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&bodyAdd, 1)
	bodyAdd.WriteByte(byte(wasm.OpCall))
	putUleb128(&bodyAdd, 0)
	bodyAdd.WriteByte(byte(wasm.OpEnd))

	// call_mul: local.get 0; local.get 1; call 1; end
	var bodyMul bytes.Buffer
	bodyMul.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&bodyMul, 0)
	bodyMul.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&bodyMul, 1)
	bodyMul.WriteByte(byte(wasm.OpCall))
	putUleb128(&bodyMul, 1)
	bodyMul.WriteByte(byte(wasm.OpEnd))

	// call_log: i32.const 16; i32.const 20; call 2; end
	var bodyLog bytes.Buffer
	bodyLog.WriteByte(byte(wasm.OpI32Const))
	putUleb128(&bodyLog, 16)
	bodyLog.WriteByte(byte(wasm.OpI32Const))
	putUleb128(&bodyLog, 20)
	bodyLog.WriteByte(byte(wasm.OpCall))
	putUleb128(&bodyLog, 2)
	bodyLog.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "call_add", typeIdx: 0, body: bodyAdd.Bytes()},
		{name: "call_mul", typeIdx: 1, body: bodyMul.Bytes()},
		{name: "call_log", typeIdx: 3, body: bodyLog.Bytes()},
	}

	msg := []byte("Hello from Max WASM!")
	wasmBytes := buildTestWasm(types, imports, funcs, 1, msg)

	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	defer inst.Close()

	// Test call_add
	resAdd, err := inst.Func("call_add").Call2(15, 27)
	if err != nil {
		t.Fatalf("call_add: %v", err)
	}
	if uint32(resAdd) != 42 {
		t.Errorf("call_add(15, 27) = %d; want 42", uint32(resAdd))
	}

	// Test call_mul
	resMul, err := inst.Func("call_mul").Call2(6, 7)
	if err != nil {
		t.Fatalf("call_mul: %v", err)
	}
	if resMul != 42 {
		t.Errorf("call_mul(6, 7) = %d; want 42", resMul)
	}

	// Test call_log
	if _, err := inst.Func("call_log").Call0(); err != nil {
		t.Fatalf("call_log: %v", err)
	}
	if loggedMsg != string(msg) {
		t.Errorf("loggedMsg = %q; want %q", loggedMsg, string(msg))
	}
}

func TestHostModule_ErrorPropagationAndTrap(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	errExpected := errors.New("host division by zero")

	eng.NewHostModule("math").
		ExportFunc("safe_div", []max.ValType{max.ValTypeI32, max.ValTypeI32}, []max.ValType{max.ValTypeI32}, func(caller *max.Caller, args []uint64) uint64 {
			if uint32(args[1]) == 0 {
				caller.Trap(errExpected)
				return 0
			}
			return uint64(uint32(args[0]) / uint32(args[1]))
		})

	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}},
	}
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "math", name: "safe_div", typeIdx: 0},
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
		{name: "test_div", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildTestWasm(types, imports, funcs, 0, nil)
	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	defer inst.Close()

	// Success
	res, err := inst.Func("test_div").Call2(100, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if uint32(res) != 20 {
		t.Errorf("test_div(100, 5) = %d; want 20", uint32(res))
	}

	// Host error propagation
	_, err = inst.Func("test_div").Call2(100, 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, errExpected) {
		t.Errorf("got error %v; want %v", err, errExpected)
	}
}

func TestHostModule_MemoryZeroCopyAndHelpers(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	eng.NewHostModule("env").
		ExportFunc("transform", []max.ValType{max.ValTypeI32, max.ValTypeI32}, nil, func(caller *max.Caller, args []uint64) uint64 {
			view, err := caller.View(uint32(args[0]), uint32(args[1]))
			if err != nil {
				caller.Trap(err)
				return 0
			}
			for i := range view {
				view[i] = view[i] ^ 0xAA
			}
			if err := caller.WriteUint32(0, 0x12345678); err != nil {
				caller.Trap(err)
			}
			return 0
		})

	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}},
	}
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "transform", typeIdx: 0},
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
		{name: "run", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildTestWasm(types, imports, funcs, 1, nil)
	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	defer inst.Close()

	mem := inst.Memory()
	initial := []byte{0x00, 0x55, 0xAA, 0xFF}
	if err := mem.Write(100, initial); err != nil {
		t.Fatalf("mem.Write: %v", err)
	}

	if _, err := inst.Func("run").Call2(100, uint64(len(initial))); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	expected := []byte{0xAA, 0xFF, 0x00, 0x55}
	got, err := mem.Read(100, uint32(len(expected)))
	if err != nil {
		t.Fatalf("mem.Read: %v", err)
	}
	for i := range expected {
		if got[i] != expected[i] {
			t.Errorf("byte %d: got 0x%02X, want 0x%02X", i, got[i], expected[i])
		}
	}

	val32, err := mem.ReadUint32(0)
	if err != nil {
		t.Fatalf("ReadUint32Le: %v", err)
	}
	if val32 != 0x12345678 {
		t.Errorf("val32 = 0x%X, want 0x12345678", val32)
	}
}

func TestHostModule_Arity5AndBeyond(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	i32Params6 := []max.ValType{
		max.ValTypeI32, max.ValTypeI32, max.ValTypeI32,
		max.ValTypeI32, max.ValTypeI32, max.ValTypeI32,
	}
	i32Result1 := []max.ValType{max.ValTypeI32}

	eng.NewHostModule("sys").
		ExportFunc("sum6", i32Params6, i32Result1, func(caller *max.Caller, args []uint64) uint64 {
			return args[0] + args[1] + args[2] + args[3] + args[4] + args[5]
		})

	types := []max.FuncType{
		// 0: (i32, i32, i32, i32, i32, i32) -> i32
		{
			Params:  i32Params6,
			Results: i32Result1,
		},
		// 1: () -> i32
		{Results: i32Result1},
	}
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "sys", name: "sum6", typeIdx: 0},
	}

	var body bytes.Buffer
	for i := 1; i <= 6; i++ {
		body.WriteByte(byte(wasm.OpI32Const))
		putUleb128(&body, uint32(i))
	}
	body.WriteByte(byte(wasm.OpCall))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "run_sum6", typeIdx: 1, body: body.Bytes()},
	}

	wasmBytes := buildTestWasm(types, imports, funcs, 0, nil)
	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	defer inst.Close()

	res, err := inst.Func("run_sum6").Call0()
	if err != nil {
		t.Fatalf("run_sum6: %v", err)
	}
	if uint32(res) != 21 {
		t.Errorf("run_sum6 = %d; want 21", uint32(res))
	}
}

func TestHostModule_CompileBeforeRegister(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI64, max.ValTypeI64}, Results: []max.ValType{max.ValTypeI64}},
	}
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "delayed_add", typeIdx: 0},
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
		{name: "run", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildTestWasm(types, imports, funcs, 0, nil)

	// Compile BEFORE registering the host module
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("Compile before host registration failed: %v", err)
	}
	defer mod.Close()

	// Instantiating before registering should fail with clear unknown import
	_, err = mod.Instantiate()
	if err == nil {
		t.Fatalf("expected error instantiating with missing host import, got nil")
	}

	// Register the host module now
	eng.NewHostModule("env").
		ExportFunc("delayed_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64},
			func(c *max.Caller, args []uint64) uint64 {
				return args[0] + args[1]
			})

	// Instantiate now succeeds!
	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate after registering host module failed: %v", err)
	}
	defer inst.Close()

	fn := inst.Func("run")
	if fn == nil {
		t.Fatalf("run func not found")
	}
	res, err := fn.Call2(100, 250)
	if err != nil {
		t.Fatalf("call run: %v", err)
	}
	if res != 350 {
		t.Fatalf("got %d, want 350", res)
	}
}

type mockSession struct {
	id     int
	logBuf []string
}

func TestHostModule_InstanceUserData(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	eng.NewHostModule("env").
		ExportFunc("log_event", []max.ValType{max.ValTypeI64}, nil, func(c *max.Caller, args []uint64) uint64 {
			sess := c.Data().(*mockSession)
			sess.logBuf = append(sess.logBuf, fmt.Sprintf("event-%d from session %d", args[0], sess.id))
			return 0
		})

	types := []max.FuncType{
		{Params: []max.ValType{max.ValTypeI64}},
	}
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: "env", name: "log_event", typeIdx: 0},
	}
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpLocalGet))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpCall))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: "trigger", typeIdx: 0, body: body.Bytes()},
	}

	wasmBytes := buildTestWasm(types, imports, funcs, 0, nil)
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()

	// Instantiate two separate instances with different user data sessions
	sess1 := &mockSession{id: 1}
	sess2 := &mockSession{id: 2}

	inst1, err := mod.InstantiateWithConfig(max.InstanceConfig{Data: sess1})
	if err != nil {
		t.Fatalf("Instantiate 1: %v", err)
	}
	defer inst1.Close()

	inst2, err := mod.InstantiateWithConfig(max.InstanceConfig{Data: sess2})
	if err != nil {
		t.Fatalf("Instantiate 2: %v", err)
	}
	defer inst2.Close()

	if _, err := inst1.Func("trigger").Call1(42); err != nil {
		t.Fatalf("inst1 trigger: %v", err)
	}
	if _, err := inst2.Func("trigger").Call1(99); err != nil {
		t.Fatalf("inst2 trigger: %v", err)
	}

	if len(sess1.logBuf) != 1 || sess1.logBuf[0] != "event-42 from session 1" {
		t.Fatalf("sess1 mismatch: %+v", sess1.logBuf)
	}
	if len(sess2.logBuf) != 1 || sess2.logBuf[0] != "event-99 from session 2" {
		t.Fatalf("sess2 mismatch: %+v", sess2.logBuf)
	}

	// Test inst.SetData() dynamic update
	sess3 := &mockSession{id: 3}
	inst1.SetData(sess3)
	if _, err := inst1.Func("trigger").Call1(77); err != nil {
		t.Fatalf("inst1 trigger: %v", err)
	}
	if len(sess3.logBuf) != 1 || sess3.logBuf[0] != "event-77 from session 3" {
		t.Fatalf("sess3 mismatch: %+v", sess3.logBuf)
	}
}

func TestHostModule_ExportTableVariations(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	hm := eng.NewHostModule("env")
	hm.ExportTable("tbl1", 5, 10)
	hm.ExportTableWithEntries("tbl2", 2, 4, []max.TableEntry{{}, {}})
}

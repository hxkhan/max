package integration_test

import (
	"bytes"
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"testing"
)

// buildWasmWithGlobals constructs a Wasm binary containing Globals, Functions, Exports, and Code.
func buildWasmWithGlobals(
	globals []wasm.GlobalType,
	funcs []struct {
		name string
		sig  max.FuncType
		body []byte
	},
	exportedGlobals map[string]uint32,
) []byte {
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
		putUleb128(&funcSec, uint32(i)) // type index
	}
	buf.WriteByte(byte(wasm.SectionFunction))
	putUleb128(&buf, uint32(funcSec.Len()))
	buf.Write(funcSec.Bytes())

	// Global section (6)
	if len(globals) > 0 {
		var globSec bytes.Buffer
		putUleb128(&globSec, uint32(len(globals)))
		for _, g := range globals {
			globSec.WriteByte(byte(g.Type))
			if g.Mutable {
				globSec.WriteByte(1)
			} else {
				globSec.WriteByte(0)
			}
			if g.Type == max.ValTypeI64 {
				globSec.WriteByte(byte(wasm.OpI64Const))
				putVarInt64(&globSec, int64(g.Init))
			} else {
				globSec.WriteByte(byte(wasm.OpI32Const))
				putVarInt32(&globSec, int32(g.Init))
			}
			globSec.WriteByte(byte(wasm.OpEnd))
		}
		buf.WriteByte(byte(wasm.SectionGlobal))
		putUleb128(&buf, uint32(globSec.Len()))
		buf.Write(globSec.Bytes())
	}

	// Export section (7)
	var expSec bytes.Buffer
	totalExports := len(funcs) + len(exportedGlobals)
	putUleb128(&expSec, uint32(totalExports))
	for i, fn := range funcs {
		putUleb128(&expSec, uint32(len(fn.name)))
		expSec.WriteString(fn.name)
		expSec.WriteByte(0) // export kind: function
		putUleb128(&expSec, uint32(i))
	}
	for expName, gIdx := range exportedGlobals {
		putUleb128(&expSec, uint32(len(expName)))
		expSec.WriteString(expName)
		expSec.WriteByte(3) // export kind: global
		putUleb128(&expSec, gIdx)
	}
	buf.WriteByte(byte(wasm.SectionExport))
	putUleb128(&buf, uint32(expSec.Len()))
	buf.Write(expSec.Bytes())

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

func putVarInt64(buf *bytes.Buffer, v int64) {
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

func TestWasmGlobals(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	globals := []wasm.GlobalType{
		{Type: max.ValTypeI32, Mutable: false, Init: 100},               // global 0: i32 const
		{Type: max.ValTypeI32, Mutable: true, Init: 200},                // global 1: i32 var
		{Type: max.ValTypeI64, Mutable: true, Init: 0x123456789ABCDEF0}, // global 2: i64 var
	}

	sigGetI32 := max.FuncType{Results: []max.ValType{max.ValTypeI32}}
	sigSetI32 := max.FuncType{Params: []max.ValType{max.ValTypeI32}}
	sigGetI64 := max.FuncType{Results: []max.ValType{max.ValTypeI64}}
	sigSetI64 := max.FuncType{Params: []max.ValType{max.ValTypeI64}}

	funcs := []struct {
		name string
		sig  max.FuncType
		body []byte
	}{
		// get_g0: (global.get 0)
		{name: "get_g0", sig: sigGetI32, body: []byte{byte(wasm.OpGlobalGet), 0}},
		// get_g1: (global.get 1)
		{name: "get_g1", sig: sigGetI32, body: []byte{byte(wasm.OpGlobalGet), 1}},
		// set_g1: (local.get 0) (global.set 1)
		{name: "set_g1", sig: sigSetI32, body: []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpGlobalSet), 1}},
		// inc_g1: (global.get 1) (i32.const 1) (i32.add) (global.set 1)
		{name: "inc_g1", sig: max.FuncType{}, body: []byte{
			byte(wasm.OpGlobalGet), 1,
			byte(wasm.OpI32Const), 1,
			byte(wasm.OpI32Add),
			byte(wasm.OpGlobalSet), 1,
		}},
		// get_g2: (global.get 2)
		{name: "get_g2", sig: sigGetI64, body: []byte{byte(wasm.OpGlobalGet), 2}},
		// set_g2: (local.get 0) (global.set 2)
		{name: "set_g2", sig: sigSetI64, body: []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpGlobalSet), 2}},
	}

	exportedGlobals := map[string]uint32{
		"my_g1": 1,
	}

	wasmBytes := buildWasmWithGlobals(globals, funcs, exportedGlobals)
	inst, err := r.InstantiateNamed(wasmBytes, "test_globals")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	fnGetG0 := inst.Func("get_g0")
	fnGetG1 := inst.Func("get_g1")
	fnSetG1 := inst.Func("set_g1")
	fnIncG1 := inst.Func("inc_g1")
	fnGetG2 := inst.Func("get_g2")
	fnSetG2 := inst.Func("set_g2")

	// Initial values
	g0, err := fnGetG0.Call0()
	if err != nil {
		t.Fatalf("get_g0: %v", err)
	}
	if g0 != 100 {
		t.Errorf("get_g0 = %d, want 100", g0)
	}

	g1, _ := fnGetG1.Call0()
	if g1 != 200 {
		t.Errorf("get_g1 initial = %d, want 200", g1)
	}

	var wantG2 uint64 = 0x123456789ABCDEF0
	g2, _ := fnGetG2.Call0()
	if g2 != wantG2 {
		t.Errorf("get_g2 initial = 0x%x, want 0x%x", g2, wantG2)
	}

	// Set mutable i32 global
	fnSetG1.Call1(max.EncodeI32(999))
	g1AfterSet, _ := fnGetG1.Call0()
	if max.DecodeI32(g1AfterSet) != 999 {
		t.Errorf("get_g1 after set = %d, want 999", max.DecodeI32(g1AfterSet))
	}

	// Verify via Instance API
	if inst.GlobalByIndex(1) != 999 {
		t.Errorf("inst.GlobalByIndex(1) = %d, want 999", inst.GlobalByIndex(1))
	}
	if expVal, ok := inst.Global("my_g1"); !ok || expVal != 999 {
		t.Errorf("inst.Global(my_g1) = %d (ok=%v), want 999", expVal, ok)
	}

	// Increment i32 global inside JIT code
	fnIncG1.Call0()
	g1AfterInc, _ := fnGetG1.Call0()
	if max.DecodeI32(g1AfterInc) != 1000 {
		t.Errorf("get_g1 after inc = %d, want 1000", max.DecodeI32(g1AfterInc))
	}

	// Set mutable i64 global
	var newG2 int64 = -42
	fnSetG2.Call1(max.EncodeI64(newG2))
	g2AfterSet, _ := fnGetG2.Call0()
	if max.DecodeI64(g2AfterSet) != newG2 {
		t.Errorf("get_g2 after set = %d, want %d", max.DecodeI64(g2AfterSet), newG2)
	}
}

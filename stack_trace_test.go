package max_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

// buildWasmChain constructs a module with:
// - import 0: env.inspect() -> ()
// - func 1: leaf() -> calls env.inspect()
// - func 2: mid() -> calls leaf()
// - func 3: entry() -> calls mid()
func buildWasmChain() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Types: () -> ()
	var typeSec bytes.Buffer
	typeSec.WriteByte(1) // 1 type
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(0) // 0 params
	typeSec.WriteByte(0) // 0 results
	writeSec(&buf, wasm.SectionType, typeSec.Bytes())

	// Imports: env.inspect (type 0)
	var impSec bytes.Buffer
	impSec.WriteByte(1) // 1 import
	impSec.WriteByte(3)
	impSec.WriteString("env")
	impSec.WriteByte(7)
	impSec.WriteString("inspect")
	impSec.WriteByte(0) // kind 0 = func
	impSec.WriteByte(0) // type 0
	writeSec(&buf, wasm.SectionImport, impSec.Bytes())

	// Functions: 3 local funcs (leaf=idx 1, mid=idx 2, entry=idx 3), all type 0
	var funcSec bytes.Buffer
	funcSec.WriteByte(3)
	funcSec.WriteByte(0) // leaf: type 0
	funcSec.WriteByte(0) // mid: type 0
	funcSec.WriteByte(0) // entry: type 0
	writeSec(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Exports: export "entry", "mid", "leaf"
	var expSec bytes.Buffer
	expSec.WriteByte(3)
	expSec.WriteByte(4)
	expSec.WriteString("leaf")
	expSec.WriteByte(0)
	expSec.WriteByte(1)
	expSec.WriteByte(3)
	expSec.WriteString("mid")
	expSec.WriteByte(0)
	expSec.WriteByte(2)
	expSec.WriteByte(5)
	expSec.WriteString("entry")
	expSec.WriteByte(0)
	expSec.WriteByte(3)
	writeSec(&buf, wasm.SectionExport, expSec.Bytes())

	// Code bodies:
	var codeSec bytes.Buffer
	codeSec.WriteByte(3)

	// leaf (funcIdx 1): call 0 (inspect), end
	var bLeaf bytes.Buffer
	bLeaf.WriteByte(0) // 0 locals
	bLeaf.WriteByte(byte(wasm.OpCall))
	bLeaf.WriteByte(0)
	bLeaf.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bLeaf.Len()))
	codeSec.Write(bLeaf.Bytes())

	// mid (funcIdx 2): call 1 (leaf), end
	var bMid bytes.Buffer
	bMid.WriteByte(0) // 0 locals
	bMid.WriteByte(byte(wasm.OpCall))
	bMid.WriteByte(1)
	bMid.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bMid.Len()))
	codeSec.Write(bMid.Bytes())

	// entry (funcIdx 3): call 2 (mid), end
	var bEntry bytes.Buffer
	bEntry.WriteByte(0) // 0 locals
	bEntry.WriteByte(byte(wasm.OpCall))
	bEntry.WriteByte(2)
	bEntry.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bEntry.Len()))
	codeSec.Write(bEntry.Bytes())

	writeSec(&buf, wasm.SectionCode, codeSec.Bytes())

	return buf.Bytes()
}

// buildWasmIndirectChain constructs a module with:
// - import 0: env.inspect() -> ()
// - table 0: size 1 (funcref)
// - element segment: table 0, offset 0, [func 1]
// - func 1: calleeTarget() -> calls env.inspect()
// - func 2: callerIndirect() -> calls indirect table 0, elem 0
// - func 3: entry() -> calls callerIndirect()
func buildWasmIndirectChain() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Types: () -> ()
	var typeSec bytes.Buffer
	typeSec.WriteByte(1)
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(0)
	typeSec.WriteByte(0)
	writeSec(&buf, wasm.SectionType, typeSec.Bytes())

	// Imports: env.inspect (type 0)
	var impSec bytes.Buffer
	impSec.WriteByte(1)
	impSec.WriteByte(3)
	impSec.WriteString("env")
	impSec.WriteByte(7)
	impSec.WriteString("inspect")
	impSec.WriteByte(0) // func
	impSec.WriteByte(0) // type 0
	writeSec(&buf, wasm.SectionImport, impSec.Bytes())

	// Functions: 3 funcs (type 0)
	var funcSec bytes.Buffer
	funcSec.WriteByte(3)
	funcSec.WriteByte(0)
	funcSec.WriteByte(0)
	funcSec.WriteByte(0)
	writeSec(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Table: 1 table, funcref (0x70), min 1, no max (0)
	var tabSec bytes.Buffer
	tabSec.WriteByte(1)
	tabSec.WriteByte(0x70)
	tabSec.WriteByte(0)
	writeVarU32(&tabSec, 1)
	writeSec(&buf, wasm.SectionTable, tabSec.Bytes())

	// Exports: "entry", "callerIndirect", "calleeTarget"
	var expSec bytes.Buffer
	expSec.WriteByte(3)
	expSec.WriteByte(12)
	expSec.WriteString("calleeTarget")
	expSec.WriteByte(0)
	expSec.WriteByte(1)
	expSec.WriteByte(14)
	expSec.WriteString("callerIndirect")
	expSec.WriteByte(0)
	expSec.WriteByte(2)
	expSec.WriteByte(5)
	expSec.WriteString("entry")
	expSec.WriteByte(0)
	expSec.WriteByte(3)
	writeSec(&buf, wasm.SectionExport, expSec.Bytes())

	// Elements: 1 segment on table 0, offset 0, [func 1]
	var elemSec bytes.Buffer
	elemSec.WriteByte(1) // 1 segment
	elemSec.WriteByte(0) // table 0
	elemSec.WriteByte(byte(wasm.OpI32Const))
	elemSec.WriteByte(0)
	elemSec.WriteByte(byte(wasm.OpEnd))
	elemSec.WriteByte(1) // 1 elem
	elemSec.WriteByte(1) // func 1
	writeSec(&buf, wasm.SectionElement, elemSec.Bytes())

	// Code bodies:
	var codeSec bytes.Buffer
	codeSec.WriteByte(3)

	// calleeTarget (funcIdx 1): call 0 (inspect), end
	var bCallee bytes.Buffer
	bCallee.WriteByte(0)
	bCallee.WriteByte(byte(wasm.OpCall))
	bCallee.WriteByte(0)
	bCallee.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bCallee.Len()))
	codeSec.Write(bCallee.Bytes())

	// callerIndirect (funcIdx 2): i32.const 0, call_indirect 0 0, end
	var bCaller bytes.Buffer
	bCaller.WriteByte(0)
	bCaller.WriteByte(byte(wasm.OpI32Const))
	bCaller.WriteByte(0)
	bCaller.WriteByte(byte(wasm.OpCallIndirect))
	bCaller.WriteByte(0)
	bCaller.WriteByte(0)
	bCaller.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bCaller.Len()))
	codeSec.Write(bCaller.Bytes())

	// entry (funcIdx 3): call 2 (callerIndirect), end
	var bEntry bytes.Buffer
	bEntry.WriteByte(0)
	bEntry.WriteByte(byte(wasm.OpCall))
	bEntry.WriteByte(2)
	bEntry.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bEntry.Len()))
	codeSec.Write(bEntry.Bytes())

	writeSec(&buf, wasm.SectionCode, codeSec.Bytes())

	return buf.Bytes()
}

// buildWasmRecursion constructs a module with:
//   - import 0: env.inspect() -> ()
//   - type 0: () -> ()
//   - type 1: (i32) -> ()
//   - func 1: countdown(n i32) -> ():
//     if n == 0 { env.inspect(); return; }
//     countdown(n - 1)
//   - func 2: entry() -> ():
//     countdown(4)
func buildWasmRecursion() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Types:
	var typeSec bytes.Buffer
	typeSec.WriteByte(2)
	// Type 0: () -> ()
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(0)
	typeSec.WriteByte(0)
	// Type 1: (i32) -> ()
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	typeSec.WriteByte(0) // 0 results
	writeSec(&buf, wasm.SectionType, typeSec.Bytes())

	// Imports: env.inspect (type 0)
	var impSec bytes.Buffer
	impSec.WriteByte(1)
	impSec.WriteByte(3)
	impSec.WriteString("env")
	impSec.WriteByte(7)
	impSec.WriteString("inspect")
	impSec.WriteByte(0)
	impSec.WriteByte(0)
	writeSec(&buf, wasm.SectionImport, impSec.Bytes())

	// Functions: countdown (type 1), entry (type 0)
	var funcSec bytes.Buffer
	funcSec.WriteByte(2)
	funcSec.WriteByte(1) // countdown: type 1
	funcSec.WriteByte(0) // entry: type 0
	writeSec(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Exports: "countdown", "entry"
	var expSec bytes.Buffer
	expSec.WriteByte(2)
	expSec.WriteByte(9)
	expSec.WriteString("countdown")
	expSec.WriteByte(0)
	expSec.WriteByte(1)
	expSec.WriteByte(5)
	expSec.WriteString("entry")
	expSec.WriteByte(0)
	expSec.WriteByte(2)
	writeSec(&buf, wasm.SectionExport, expSec.Bytes())

	// Code:
	var codeSec bytes.Buffer
	codeSec.WriteByte(2)

	// countdown (funcIdx 1):
	var bCount bytes.Buffer
	bCount.WriteByte(0) // 0 locals
	bCount.WriteByte(byte(wasm.OpLocalGet))
	bCount.WriteByte(0)
	bCount.WriteByte(byte(wasm.OpI32Eqz))
	bCount.WriteByte(byte(wasm.OpIf))
	bCount.WriteByte(0x40) // empty blocktype
	bCount.WriteByte(byte(wasm.OpCall))
	bCount.WriteByte(0) // call inspect
	bCount.WriteByte(byte(wasm.OpReturn))
	bCount.WriteByte(byte(wasm.OpEnd))
	bCount.WriteByte(byte(wasm.OpLocalGet))
	bCount.WriteByte(0)
	bCount.WriteByte(byte(wasm.OpI32Const))
	bCount.WriteByte(1)
	bCount.WriteByte(byte(wasm.OpI32Sub))
	bCount.WriteByte(byte(wasm.OpCall))
	bCount.WriteByte(1)
	bCount.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bCount.Len()))
	codeSec.Write(bCount.Bytes())

	// entry (funcIdx 2):
	var bEntry bytes.Buffer
	bEntry.WriteByte(0)
	bEntry.WriteByte(byte(wasm.OpI32Const))
	bEntry.WriteByte(4)
	bEntry.WriteByte(byte(wasm.OpCall))
	bEntry.WriteByte(1)
	bEntry.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bEntry.Len()))
	codeSec.Write(bEntry.Bytes())

	writeSec(&buf, wasm.SectionCode, codeSec.Bytes())

	return buf.Bytes()
}

// buildWasmWithNameSection builds a chain with a custom "name" section overriding function names.
func buildWasmWithNameSection() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Types: () -> ()
	var typeSec bytes.Buffer
	typeSec.WriteByte(1)
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(0)
	typeSec.WriteByte(0)
	writeSec(&buf, wasm.SectionType, typeSec.Bytes())

	// Imports: env.inspect
	var impSec bytes.Buffer
	impSec.WriteByte(1)
	impSec.WriteByte(3)
	impSec.WriteString("env")
	impSec.WriteByte(7)
	impSec.WriteString("inspect")
	impSec.WriteByte(0)
	impSec.WriteByte(0)
	writeSec(&buf, wasm.SectionImport, impSec.Bytes())

	// Functions: 3 funcs
	var funcSec bytes.Buffer
	funcSec.WriteByte(3)
	funcSec.WriteByte(0)
	funcSec.WriteByte(0)
	funcSec.WriteByte(0)
	writeSec(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Exports: only export "main" for func 3
	var expSec bytes.Buffer
	expSec.WriteByte(1)
	expSec.WriteByte(4)
	expSec.WriteString("main")
	expSec.WriteByte(0)
	expSec.WriteByte(3)
	writeSec(&buf, wasm.SectionExport, expSec.Bytes())

	// Code:
	var codeSec bytes.Buffer
	codeSec.WriteByte(3)
	// leaf (1): call 0, end
	var b1 bytes.Buffer
	b1.WriteByte(0)
	b1.WriteByte(byte(wasm.OpCall))
	b1.WriteByte(0)
	b1.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(b1.Len()))
	codeSec.Write(b1.Bytes())
	// mid (2): call 1, end
	var b2 bytes.Buffer
	b2.WriteByte(0)
	b2.WriteByte(byte(wasm.OpCall))
	b2.WriteByte(1)
	b2.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(b2.Len()))
	codeSec.Write(b2.Bytes())
	// root (3): call 2, end
	var b3 bytes.Buffer
	b3.WriteByte(0)
	b3.WriteByte(byte(wasm.OpCall))
	b3.WriteByte(2)
	b3.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(b3.Len()))
	codeSec.Write(b3.Bytes())
	writeSec(&buf, wasm.SectionCode, codeSec.Bytes())

	// Custom Section "name"
	var customSec bytes.Buffer
	writeVarU32(&customSec, 4)
	customSec.WriteString("name")

	// Subsection 1: Function names
	var sub1Payload bytes.Buffer
	writeVarU32(&sub1Payload, 3) // 3 names
	// func 1: "custom_leaf_worker"
	writeVarU32(&sub1Payload, 1)
	writeVarU32(&sub1Payload, uint32(len("custom_leaf_worker")))
	sub1Payload.WriteString("custom_leaf_worker")
	// func 2: "custom_mid_dispatcher"
	writeVarU32(&sub1Payload, 2)
	writeVarU32(&sub1Payload, uint32(len("custom_mid_dispatcher")))
	sub1Payload.WriteString("custom_mid_dispatcher")
	// func 3: "custom_root_pipeline"
	writeVarU32(&sub1Payload, 3)
	writeVarU32(&sub1Payload, uint32(len("custom_root_pipeline")))
	sub1Payload.WriteString("custom_root_pipeline")

	customSec.WriteByte(1) // subsection id 1
	writeVarU32(&customSec, uint32(sub1Payload.Len()))
	customSec.Write(sub1Payload.Bytes())

	writeSec(&buf, wasm.SectionCustom, customSec.Bytes())

	return buf.Bytes()
}

func writeSec(buf *bytes.Buffer, secID byte, data []byte) {
	buf.WriteByte(secID)
	writeVarU32(buf, uint32(len(data)))
	buf.Write(data)
}

func writeVarU32(buf *bytes.Buffer, v uint32) {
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

func TestCaptureStackTrace_StaticCallChain(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	var inst *max.Instance
	var capturedFrames []max.StackFrame

	eng.NewHostModule("env").
		ExportFunc("inspect", nil, nil, func(c *max.Caller, args []uint64) uint64 {
			capturedFrames = inst.CaptureStackTrace()
			return 0
		})

	wasmBytes := buildWasmChain()
	inst, err = eng.InstantiateNamed(wasmBytes, "test_trace")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	entryFn := inst.Func("entry")
	if entryFn == nil {
		t.Fatalf("entry function not found")
	}

	if _, err := entryFn.Call0(); err != nil {
		t.Fatalf("entryFn.Call0 failed: %v", err)
	}

	if len(capturedFrames) != 3 {
		t.Fatalf("expected 3 stack frames, got %d:\n%s", len(capturedFrames), inst.FormatStackTrace(capturedFrames))
	}

	// Frame 0 must be leaf (active caller of host inspect)
	if capturedFrames[0].FuncName != "leaf" || capturedFrames[0].FuncIndex != 1 {
		t.Errorf("frame 0: got func %s (idx %d), want leaf (idx 1)", capturedFrames[0].FuncName, capturedFrames[0].FuncIndex)
	}

	// Frame 1 must be mid (caller of leaf)
	if capturedFrames[1].FuncName != "mid" || capturedFrames[1].FuncIndex != 2 {
		t.Errorf("frame 1: got func %s (idx %d), want mid (idx 2)", capturedFrames[1].FuncName, capturedFrames[1].FuncIndex)
	}
	if capturedFrames[1].PC == 0 {
		t.Errorf("frame 1 PC should be non-zero return address")
	}

	// Frame 2 must be entry (caller of mid, root frame)
	if capturedFrames[2].FuncName != "entry" || capturedFrames[2].FuncIndex != 3 {
		t.Errorf("frame 2: got func %s (idx %d), want entry (idx 3)", capturedFrames[2].FuncName, capturedFrames[2].FuncIndex)
	}
	if capturedFrames[2].PC == 0 {
		t.Errorf("frame 2 PC should be non-zero return address")
	}

	// FrameBase must step backward down the stack: leaf > mid > entry
	if capturedFrames[0].FrameBase <= capturedFrames[1].FrameBase {
		t.Errorf("expected FrameBase[0] (%x) > FrameBase[1] (%x)", capturedFrames[0].FrameBase, capturedFrames[1].FrameBase)
	}
	if capturedFrames[1].FrameBase <= capturedFrames[2].FrameBase {
		t.Errorf("expected FrameBase[1] (%x) > FrameBase[2] (%x)", capturedFrames[1].FrameBase, capturedFrames[2].FrameBase)
	}

	formatted := inst.FormatStackTrace(capturedFrames)
	t.Logf("\n%s", formatted)
}

func TestCaptureStackTrace_CallIndirect(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	var inst *max.Instance
	var capturedFrames []max.StackFrame

	eng.NewHostModule("env").
		ExportFunc("inspect", nil, nil, func(c *max.Caller, args []uint64) uint64 {
			capturedFrames = inst.CaptureStackTrace()
			return 0
		})

	wasmBytes := buildWasmIndirectChain()
	inst, err = eng.InstantiateNamed(wasmBytes, "test_trace_indirect")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	entryFn := inst.Func("entry")
	if entryFn == nil {
		t.Fatalf("entry function not found")
	}

	if _, err := entryFn.Call0(); err != nil {
		t.Fatalf("entryFn.Call0 failed: %v", err)
	}

	if len(capturedFrames) != 3 {
		t.Fatalf("expected 3 stack frames, got %d:\n%s", len(capturedFrames), inst.FormatStackTrace(capturedFrames))
	}

	// Frame 0: calleeTarget (dispatched via call_indirect)
	if capturedFrames[0].FuncName != "calleeTarget" || capturedFrames[0].FuncIndex != 1 {
		t.Errorf("frame 0: got func %s (idx %d), want calleeTarget (idx 1)", capturedFrames[0].FuncName, capturedFrames[0].FuncIndex)
	}

	// Frame 1: callerIndirect (the function performing call_indirect)
	if capturedFrames[1].FuncName != "callerIndirect" || capturedFrames[1].FuncIndex != 2 {
		t.Errorf("frame 1: got func %s (idx %d), want callerIndirect (idx 2)", capturedFrames[1].FuncName, capturedFrames[1].FuncIndex)
	}
	if capturedFrames[1].PC == 0 {
		t.Errorf("frame 1 PC should be non-zero return address")
	}

	// Frame 2: entry (static caller of callerIndirect)
	if capturedFrames[2].FuncName != "entry" || capturedFrames[2].FuncIndex != 3 {
		t.Errorf("frame 2: got func %s (idx %d), want entry (idx 3)", capturedFrames[2].FuncName, capturedFrames[2].FuncIndex)
	}
	if capturedFrames[2].PC == 0 {
		t.Errorf("frame 2 PC should be non-zero return address")
	}

	// Frame bases should strictly decrease: calleeTarget > callerIndirect > entry
	if capturedFrames[0].FrameBase <= capturedFrames[1].FrameBase {
		t.Errorf("expected FrameBase[0] (%x) > FrameBase[1] (%x)", capturedFrames[0].FrameBase, capturedFrames[1].FrameBase)
	}
	if capturedFrames[1].FrameBase <= capturedFrames[2].FrameBase {
		t.Errorf("expected FrameBase[1] (%x) > FrameBase[2] (%x)", capturedFrames[1].FrameBase, capturedFrames[2].FrameBase)
	}

	formatted := inst.FormatStackTrace(capturedFrames)
	t.Logf("\n%s", formatted)
}

func TestCaptureStackTrace_Recursion(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	var inst *max.Instance
	var capturedFrames []max.StackFrame

	eng.NewHostModule("env").
		ExportFunc("inspect", nil, nil, func(c *max.Caller, args []uint64) uint64 {
			capturedFrames = inst.CaptureStackTrace()
			return 0
		})

	wasmBytes := buildWasmRecursion()
	inst, err = eng.InstantiateNamed(wasmBytes, "test_trace_recursion")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	entryFn := inst.Func("entry")
	if entryFn == nil {
		t.Fatalf("entry function not found")
	}

	if _, err := entryFn.Call0(); err != nil {
		t.Fatalf("entryFn.Call0 failed: %v", err)
	}

	// Depth is 4 down to 0, so 5 recursive countdown frames + 1 entry frame = 6 frames
	if len(capturedFrames) != 6 {
		t.Fatalf("expected 6 stack frames, got %d:\n%s", len(capturedFrames), inst.FormatStackTrace(capturedFrames))
	}

	for i := 0; i < 5; i++ {
		if capturedFrames[i].FuncName != "countdown" || capturedFrames[i].FuncIndex != 1 {
			t.Errorf("frame %d: got %s (idx %d), want countdown (idx 1)", i, capturedFrames[i].FuncName, capturedFrames[i].FuncIndex)
		}
		if i > 0 && capturedFrames[i].PC == 0 {
			t.Errorf("frame %d: PC should be non-zero return address", i)
		}
		if i > 0 && capturedFrames[i-1].FrameBase <= capturedFrames[i].FrameBase {
			t.Errorf("frame bases should strictly decrease: frame %d (%x) <= frame %d (%x)",
				i-1, capturedFrames[i-1].FrameBase, i, capturedFrames[i].FrameBase)
		}
	}

	// Frame 5: entry
	if capturedFrames[5].FuncName != "entry" || capturedFrames[5].FuncIndex != 2 {
		t.Errorf("frame 5: got %s (idx %d), want entry (idx 2)", capturedFrames[5].FuncName, capturedFrames[5].FuncIndex)
	}

	formatted := inst.FormatStackTrace(capturedFrames)
	t.Logf("\n%s", formatted)
}

func TestCaptureStackTrace_CustomNameSection(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	var inst *max.Instance
	var capturedFrames []max.StackFrame

	eng.NewHostModule("env").
		ExportFunc("inspect", nil, nil, func(c *max.Caller, args []uint64) uint64 {
			capturedFrames = inst.CaptureStackTrace()
			return 0
		})

	wasmBytes := buildWasmWithNameSection()
	inst, err = eng.InstantiateNamed(wasmBytes, "test_trace_custom_names")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	mainFn := inst.Func("main")
	if mainFn == nil {
		t.Fatalf("main function not found")
	}

	if _, err := mainFn.Call0(); err != nil {
		t.Fatalf("mainFn.Call0 failed: %v", err)
	}

	if len(capturedFrames) != 3 {
		t.Fatalf("expected 3 stack frames, got %d:\n%s", len(capturedFrames), inst.FormatStackTrace(capturedFrames))
	}

	// Verify custom name section resolved all 3 frames:
	if capturedFrames[0].FuncName != "custom_leaf_worker" {
		t.Errorf("frame 0: got %s, want custom_leaf_worker", capturedFrames[0].FuncName)
	}
	if capturedFrames[1].FuncName != "custom_mid_dispatcher" {
		t.Errorf("frame 1: got %s, want custom_mid_dispatcher", capturedFrames[1].FuncName)
	}
	if capturedFrames[2].FuncName != "custom_root_pipeline" {
		t.Errorf("frame 2: got %s, want custom_root_pipeline", capturedFrames[2].FuncName)
	}

	formatted := inst.FormatStackTrace(capturedFrames)
	t.Logf("\n%s", formatted)
}

func TestTrapError_WithStackTrace(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	var inst *max.Instance
	var trapErr *max.TrapError

	eng.NewHostModule("env").
		ExportFunc("inspect", nil, nil, func(c *max.Caller, args []uint64) uint64 {
			trapErr = &max.TrapError{Code: max.TrapCodeUnreachable, Message: max.TrapCodeUnreachable.String(), StackTrace: inst.CaptureStackTrace()}
			return 0
		})

	wasmBytes := buildWasmChain()
	inst, err = eng.InstantiateNamed(wasmBytes, "test_trap_trace")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	entryFn := inst.Func("entry")
	if _, err := entryFn.Call0(); err != nil {
		t.Fatalf("entryFn.Call0 failed: %v", err)
	}

	if trapErr == nil {
		t.Fatalf("expected trapErr to be non-nil")
	}

	if len(trapErr.StackTrace) != 3 {
		t.Fatalf("expected 3 stack frames in trap error, got %d", len(trapErr.StackTrace))
	}

	errStr := trapErr.Error()
	if !strings.Contains(errStr, "wasm trap: unreachable instruction executed") {
		t.Errorf("expected trap message in error string: %s", errStr)
	}
	if !strings.Contains(errStr, "leaf") || !strings.Contains(errStr, "mid") || !strings.Contains(errStr, "entry") {
		t.Errorf("expected all frames in trap error string: %s", errStr)
	}
	t.Logf("\n%s", errStr)
}

func TestCaptureStackTrace_ReentrantCallChain(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	var inst *max.Instance
	var capturedFrames []max.StackFrame
	reentered := false

	eng.NewHostModule("env").
		ExportFunc("inspect", nil, nil, func(c *max.Caller, args []uint64) uint64 {
			if !reentered {
				reentered = true
				midFn := inst.Func("mid")
				if _, err := midFn.Call0(); err != nil {
					t.Fatalf("reentrant mid.Call0 failed: %v", err)
				}
			} else {
				// We are in the reentrant leaf call
				capturedFrames = inst.CaptureStackTrace()
			}
			return 0
		})

	wasmBytes := buildWasmChain()
	inst, err = eng.InstantiateNamed(wasmBytes, "test_reentrant_trace")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}

	entryFn := inst.Func("entry")
	if _, err := entryFn.Call0(); err != nil {
		t.Fatalf("entryFn.Call0 failed: %v", err)
	}

	if len(capturedFrames) != 5 {
		t.Fatalf("expected 5 stack frames in re-entrant call chain, got %d:\n%s", len(capturedFrames), inst.FormatStackTrace(capturedFrames))
	}

	expectedNames := []string{"leaf", "mid", "leaf", "mid", "entry"}
	for i, exp := range expectedNames {
		if capturedFrames[i].FuncName != exp {
			t.Errorf("frame %d: got %s, want %s", i, capturedFrames[i].FuncName, exp)
		}
	}
	t.Logf("Re-entrant Stack Trace:\n%s", inst.FormatStackTrace(capturedFrames))
}

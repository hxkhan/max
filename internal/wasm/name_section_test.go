package wasm_test

import (
	"bytes"
	"testing"

	"github.com/hxkhan/max/internal/wasm"
)

func TestDecodeNameSection(t *testing.T) {
	// Construct a minimal valid Wasm binary with a Type, Function, Code, and Custom "name" section.
	var buf bytes.Buffer

	// Magic + Version
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00})

	// Type Section (Section 1)
	// 1 type: () -> ()
	var typeSec bytes.Buffer
	typeSec.WriteByte(1)    // 1 type
	typeSec.WriteByte(0x60) // func
	typeSec.WriteByte(0)    // 0 params
	typeSec.WriteByte(0)    // 0 results
	writeSection(&buf, wasm.SectionType, typeSec.Bytes())

	// Function Section (Section 3)
	// 2 functions, both type 0
	var funcSec bytes.Buffer
	funcSec.WriteByte(2) // 2 functions
	funcSec.WriteByte(0) // func 0 type 0
	funcSec.WriteByte(0) // func 1 type 0
	writeSection(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Code Section (Section 10)
	var codeSec bytes.Buffer
	codeSec.WriteByte(2) // 2 code bodies
	// func 0: 0 locals, nop, end
	codeSec.WriteByte(2) // size
	codeSec.WriteByte(0) // 0 local declarations
	codeSec.WriteByte(byte(wasm.OpEnd))
	// func 1: 0 locals, nop, end
	codeSec.WriteByte(2) // size
	codeSec.WriteByte(0) // 0 local declarations
	codeSec.WriteByte(byte(wasm.OpEnd))
	writeSection(&buf, wasm.SectionCode, codeSec.Bytes())

	// Custom Section "name" (Section 0)
	var nameSec bytes.Buffer
	// Custom section name: "name" (4 bytes)
	nameSec.WriteByte(4)
	nameSec.WriteString("name")

	// Subsection 1: Function names
	var sub1 bytes.Buffer
	sub1.WriteByte(2) // 2 entries
	// Entry 0: func 0 -> "calculate_sum"
	sub1.WriteByte(0)  // func index 0
	sub1.WriteByte(13) // len
	sub1.WriteString("calculate_sum")
	// Entry 1: func 1 -> "process_data"
	sub1.WriteByte(1)  // func index 1
	sub1.WriteByte(12) // len
	sub1.WriteString("process_data")

	// Write subsection 1
	nameSec.WriteByte(1) // subsection id 1 (function names)
	writeVarUint32(&nameSec, uint32(sub1.Len()))
	nameSec.Write(sub1.Bytes())

	writeSection(&buf, wasm.SectionCustom, nameSec.Bytes())

	// Decode the module
	mod, err := wasm.DecodeModule(buf.Bytes(), "test_names")
	if err != nil {
		t.Fatalf("DecodeModule failed: %v", err)
	}

	if mod.FuncNames == nil {
		t.Fatalf("expected mod.FuncNames to be populated, got nil")
	}

	if got := mod.FuncNames[0]; got != "calculate_sum" {
		t.Errorf("func 0 name: got %q, want %q", got, "calculate_sum")
	}
	if got := mod.FuncNames[1]; got != "process_data" {
		t.Errorf("func 1 name: got %q, want %q", got, "process_data")
	}
}

func writeVarUint32(buf *bytes.Buffer, v uint32) {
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

func writeSection(buf *bytes.Buffer, secID byte, data []byte) {
	buf.WriteByte(secID)
	writeVarUint32(buf, uint32(len(data)))
	buf.Write(data)
}

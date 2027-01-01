package integration_test

import (
	"bytes"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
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

func putSleb128(buf *bytes.Buffer, v int64) {
	for {
		b := byte(v & 0x7f)
		v >>= 7
		sign := (b & 0x40) != 0
		if (v == 0 && !sign) || (v == -1 && sign) {
			buf.WriteByte(b)
			break
		}
		buf.WriteByte(b | 0x80)
	}
}

func buildWasmBinary(funcName string, sig max.FuncType, body []byte) []byte {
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

	var funcBody bytes.Buffer
	funcBody.WriteByte(0) // 0 local declarations
	funcBody.Write(body)
	funcBody.WriteByte(byte(wasm.OpEnd))

	putUleb128(&codeSec, uint32(funcBody.Len()))
	codeSec.Write(funcBody.Bytes())

	buf.WriteByte(byte(wasm.SectionCode))
	putUleb128(&buf, uint32(codeSec.Len()))
	buf.Write(codeSec.Bytes())

	return buf.Bytes()
}

// buildModule builds a Wasm module with multiple function definitions.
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

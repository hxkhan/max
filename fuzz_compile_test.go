package max

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// FuzzCompile feeds arbitrary bytes to the decoder, validator and compiler.
// A module is rejected with an error or compiled: never a panic, and never an
// internal compiler error, which means validation let something through.
//
//	go test -run '^$' -fuzz FuzzCompile -fuzztime 5m
func FuzzCompile(f *testing.F) {
	seeds, _ := filepath.Glob("test/spectest/testdata/*.wasm")
	for i, name := range seeds {
		// A sample of the spec tests' modules, the small ones.
		if i%8 != 0 {
			continue
		}
		if data, err := os.ReadFile(name); err == nil && len(data) < 2048 {
			f.Add(data)
		}
	}
	f.Add([]byte("\x00asm\x01\x00\x00\x00"))
	for _, tc := range malformedModules {
		f.Add([]byte(tc.wasm))
	}

	eng, err := NewEngine()
	if err != nil {
		f.Fatal(err)
	}
	f.Cleanup(func() { eng.Close() })

	f.Fuzz(func(t *testing.T, data []byte) {
		_, err := eng.CompileImage(data, "fuzz")
		if errors.Is(err, ErrInternalCompiler) {
			t.Fatalf("internal compiler error: %v", err)
		}
	})
}

// malformedModules are modules FuzzCompile found, cut down, with the error each must get.
var malformedModules = []struct {
	name, wasm, want string
}{
	{
		// A type section that claims 2^32-1 types in a few bytes: decoding it
		// allocated for the count before reading a single one.
		"huge type count",
		"\x00asm\x01\x00\x00\x00" + "\x01\x05\xff\xff\xff\xff\x0f",
		"count 4294967295 exceeds",
	},
	{
		"huge export count",
		"\x00asm\x01\x00\x00\x00" + "\x07\x05\xff\xff\xff\xff\x0f",
		"count 4294967295 exceeds",
	},
	{
		// (type (func)) and a function of type 48.
		"function of an unknown type",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x30" +
			"\x0a\x04\x01\x02\x00\x0b",
		"unknown type 48",
	},
	{
		// An imported function of type 7.
		"import of an unknown type",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x02\x07\x01\x01m\x01f\x00\x07",
		"unknown type 7",
	},
	{
		// (type (func (param 0x30)))
		"parameter of no type",
		"\x00asm\x01\x00\x00\x00" + "\x01\x05\x01\x60\x01\x30\x00",
		"invalid value type 0x30",
	},
	{
		// (func (local 0x30))
		"local of no type",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x06\x01\x04\x01\x01\x30\x0b",
		"invalid value type 0x30",
	},
	{
		// (func (block (result 0x6e))): not a value type, and negative as a type index
		"block of no type",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x07\x01\x05\x00\x02\x6e\x0b\x0b",
		"invalid block type 0x6e",
	},
	{
		// (func (block (type 48))): a block type is the index of a function type
		"block of unknown type",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x07\x01\x05\x00\x02\x30\x0b\x0b",
		"unknown type 48",
	},
	{
		// (func) followed by a return after its end.
		"code after the end of a function",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x05\x01\x03\x00\x0b\x0f",
		"operators remaining after end of function",
	},
	{
		// (func (block)) without the function's end.
		"function without its end",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x06\x01\x04\x00\x02\x40\x0b",
		"a block is not closed",
	},
	{
		// SIMD opcode 256 was taken for opcode 0, v128.load: only its low byte was read.
		"SIMD opcode beyond a byte",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x07\x01\x05\x00\xfd\x80\x02\x0b",
		"unsupported SIMD opcode 0xFD 256",
	},
	{
		// And 0xFC 256 for i32.trunc_sat_f32_s.
		"0xFC opcode beyond a byte",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x07\x01\x05\x00\xfc\x80\x02\x0b",
		"unsupported opcode 0xFC 256",
	},
	{
		// 50,001 locals.
		"too many locals",
		"\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
			"\x0a\x08\x01\x06\x01\xd1\x86\x03\x7f\x0b",
		"too many locals",
	},
}

func TestMalformedModules(t *testing.T) {
	eng, err := NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	for _, tc := range malformedModules {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			_, err := eng.CompileImage([]byte(tc.wasm), tc.name)
			switch {
			case err == nil:
				t.Fatal("compiled")
			case errors.Is(err, ErrInternalCompiler):
				t.Fatalf("internal compiler error: %v", err)
			case !strings.Contains(err.Error(), tc.want):
				t.Errorf("got %q, want %q", err, tc.want)
			}
			if d := time.Since(start); d > time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
}

// A function may have as many locals as browsers' engines allow.
func TestMaxLocals(t *testing.T) {
	// (func (local i32 x 50000))
	wasm := "\x00asm\x01\x00\x00\x00" + "\x01\x04\x01\x60\x00\x00" + "\x03\x02\x01\x00" +
		"\x0a\x08\x01\x06\x01\xd0\x86\x03\x7f\x0b"
	if _, err := Compile([]byte(wasm)); err != nil {
		t.Fatal(err)
	}
}

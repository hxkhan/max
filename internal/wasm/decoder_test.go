package wasm_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/hxkhan/max/internal/wasm"
)

func TestDecodeModule(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot get caller info")
	}
	wasmPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "benchmark", "benchmark.wasm")

	mod, err := wasm.DecodeFile(wasmPath)
	if err != nil {
		t.Fatalf("DecodeFile failed: %v", err)
	}

	if len(mod.Types) != 7 {
		t.Fatalf("expected 7 types, got %d", len(mod.Types))
	}
	if len(mod.Imports) != 1 {
		t.Fatalf("expected 1 import, got %d", len(mod.Imports))
	}
	if len(mod.Functions) != 20 {
		t.Fatalf("expected 20 functions, got %d", len(mod.Functions))
	}
	if len(mod.Exports) != 21 {
		t.Fatalf("expected 21 exports, got %d", len(mod.Exports))
	}
	if len(mod.Codes) != 20 {
		t.Fatalf("expected 20 code bodies, got %d", len(mod.Codes))
	}

	// Verify add export
	if mod.Exports[1].Name != "add" || mod.Exports[1].Index != 1 {
		t.Fatalf("export[1] mismatch: %+v", mod.Exports[1])
	}
	// Verify call_host_add export
	if mod.Exports[2].Name != "call_host_add" || mod.Exports[2].Index != 2 {
		t.Fatalf("export[2] mismatch: %+v", mod.Exports[2])
	}
	// Verify fib export
	if mod.Exports[4].Name != "fib" || mod.Exports[4].Index != 4 {
		t.Fatalf("export[4] mismatch: %+v", mod.Exports[4])
	}

	// Type 0: (i64, i64) -> (i64)
	ft0 := mod.Types[0]
	if len(ft0.Params) != 2 || ft0.Params[0] != wasm.ValTypeI64 || ft0.Params[1] != wasm.ValTypeI64 || len(ft0.Results) != 1 || ft0.Results[0] != wasm.ValTypeI64 {
		t.Fatalf("type[0] mismatch: %+v", ft0)
	}

	t.Logf("Successfully decoded module: %+v", mod.Exports)
}

func TestDecodeModule_SIMD(t *testing.T) {
	// Build a valid wasm binary with:
	// - Type 0: (v128) -> (v128)
	// - Function 0: type 0
	// - Global 0: v128, const, init: v128.const [1..16] end
	// - Export 0: "simd_fn" func 0
	// - Code 0: 2 locals of type v128, body: local.get 0, end
	var bin []byte
	// Magic + Version
	bin = append(bin, 0x00, 0x61, 0x73, 0x6D, 0x01, 0x00, 0x00, 0x00)

	// Section 1: Type
	typeSec := []byte{
		0x01,                         // 1 type
		0x60,                         // func
		0x01, byte(wasm.ValTypeV128), // 1 param
		0x01, byte(wasm.ValTypeV128), // 1 result
	}
	bin = append(bin, byte(wasm.SectionType))
	bin = append(bin, byte(len(typeSec)))
	bin = append(bin, typeSec...)

	// Section 3: Function
	funcSec := []byte{
		0x01, // 1 function
		0x00, // type index 0
	}
	bin = append(bin, byte(wasm.SectionFunction))
	bin = append(bin, byte(len(funcSec)))
	bin = append(bin, funcSec...)

	// Section 6: Global
	globalInit := []byte{
		0x01, // 1 global
		byte(wasm.ValTypeV128),
		0x00, // immutable
		byte(wasm.OpPrefixFD), byte(wasm.OpV128Const),
		1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16,
		byte(wasm.OpEnd),
	}
	bin = append(bin, byte(wasm.SectionGlobal))
	bin = append(bin, byte(len(globalInit)))
	bin = append(bin, globalInit...)

	// Section 7: Export
	exportSec := []byte{
		0x01, // 1 export
		0x07, 's', 'i', 'm', 'd', '_', 'f', 'n',
		byte(wasm.ExternalKindFunc),
		0x00, // func idx 0
	}
	bin = append(bin, byte(wasm.SectionExport))
	bin = append(bin, byte(len(exportSec)))
	bin = append(bin, exportSec...)

	// Section 10: Code
	codeBody := []byte{
		0x01,                         // 1 local entry
		0x02, byte(wasm.ValTypeV128), // 2 locals of type v128
		byte(wasm.OpLocalGet), 0x00,
		byte(wasm.OpEnd),
	}
	codeSec := []byte{
		0x01, // 1 func
		byte(len(codeBody)),
	}
	codeSec = append(codeSec, codeBody...)
	bin = append(bin, byte(wasm.SectionCode))
	bin = append(bin, byte(len(codeSec)))
	bin = append(bin, codeSec...)

	mod, err := wasm.DecodeModule(bin, "simd_test")
	if err != nil {
		t.Fatalf("DecodeModule failed: %v", err)
	}

	if len(mod.Types) != 1 || len(mod.Types[0].Params) != 1 || mod.Types[0].Params[0] != wasm.ValTypeV128 ||
		len(mod.Types[0].Results) != 1 || mod.Types[0].Results[0] != wasm.ValTypeV128 {
		t.Fatalf("unexpected type section: %+v", mod.Types)
	}

	if len(mod.Globals) != 1 || mod.Globals[0].Type != wasm.ValTypeV128 {
		t.Fatalf("unexpected global section: %+v", mod.Globals)
	}
	wantConst := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	if mod.Globals[0].InitV128 != wantConst {
		t.Fatalf("unexpected global init v128: got %v, want %v", mod.Globals[0].InitV128, wantConst)
	}

	if len(mod.Codes) != 1 {
		t.Fatalf("expected 1 code, got %d", len(mod.Codes))
	}
	if len(mod.Codes[0].Locals) != 2 || mod.Codes[0].Locals[0] != wasm.ValTypeV128 || mod.Codes[0].Locals[1] != wasm.ValTypeV128 {
		t.Fatalf("unexpected locals: %+v", mod.Codes[0].Locals)
	}
}

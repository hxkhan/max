package irgen_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/wasm"
)

func TestGenerateModule(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot get caller info")
	}
	wasmPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "benchmark", "benchmark.wasm")

	mod, err := wasm.DecodeFile(wasmPath)
	if err != nil {
		t.Fatalf("DecodeFile failed: %v", err)
	}

	var st ir.State
	st.Init()

	irMod, err := irgen.GenerateModule(&st, mod, irgen.Options{})
	if err != nil {
		t.Fatalf("GenerateModule failed: %v", err)
	}

	if irMod == nil {
		t.Fatal("expected non-nil ir.Module")
	}
	if len(irMod.Funcs) != 21 {
		t.Fatalf("expected 21 functions, got %d", len(irMod.Funcs))
	}

	// Verify add function has IR instructions (index 1 after imported host stub)
	if len(irMod.Funcs[1].Code) == 0 {
		t.Fatal("expected add function to contain IR instructions")
	}

	// Verify fib function has IR instructions (index 4)
	if len(irMod.Funcs[4].Code) == 0 {
		t.Fatal("expected fib function to contain IR instructions")
	}

	t.Logf("Generated IR for module %q with %d functions", irMod.Name, len(irMod.Funcs))
}

func TestInliningOptionsSeparation(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot get caller info")
	}
	wasmPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "benchmark", "benchmark.wasm")

	mod, err := wasm.DecodeFile(wasmPath)
	if err != nil {
		t.Fatalf("DecodeFile failed: %v", err)
	}

	var st ir.State
	st.Init()

	// Case 1: Baseline (both disabled)
	modNoOpt, err := irgen.GenerateModule(&st, mod, irgen.Options{
		DisableInlining:          true,
		DisableRecursiveInlining: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	baselineLen := len(modNoOpt.Funcs[4].Code)

	// Case 2: Only DisableInlining is true (recursive unrolling should still run on fib)
	modOnlyLeafDisabled, err := irgen.GenerateModule(&st, mod, irgen.Options{
		DisableInlining:          true,
		DisableRecursiveInlining: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	leafDisabledLen := len(modOnlyLeafDisabled.Funcs[4].Code)

	// Case 3: Only DisableRecursiveInlining is true
	modOnlyRecDisabled, err := irgen.GenerateModule(&st, mod, irgen.Options{
		DisableInlining:          false,
		DisableRecursiveInlining: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	recDisabledLen := len(modOnlyRecDisabled.Funcs[4].Code)

	if leafDisabledLen <= baselineLen {
		t.Errorf("expected DisableInlining=true to preserve recursive unrolling (got %d insts, baseline %d)", leafDisabledLen, baselineLen)
	}
	if recDisabledLen != baselineLen {
		t.Errorf("expected DisableRecursiveInlining=true to prevent recursive unrolling on fib (got %d insts, baseline %d)", recDisabledLen, baselineLen)
	}
}

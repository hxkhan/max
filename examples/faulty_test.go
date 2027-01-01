package examples_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/hxkhan/max"
)

func TestFaultyNormalExecution(t *testing.T) {
	wasmPath := filepath.Join(".", "faulty.wasm")
	inst, err := max.InstantiateFile(wasmPath)
	if err != nil {
		t.Fatalf("InstantiateFile: %v", err)
	}
	defer inst.Close()

	// Unreachable branch: safe branch returns 42
	res, err := inst.Func("crash_unreachable_branch").Call1(0)
	if err != nil {
		t.Fatalf("crash_unreachable_branch(0) failed: %v", err)
	}
	if uint32(res) != 42 {
		t.Errorf("got %d, want 42", res)
	}

	// Safe division
	res, err = inst.Func("crash_div_by_zero_s").Call2(100, 5)
	if err != nil {
		t.Fatalf("crash_div_by_zero_s(100, 5) failed: %v", err)
	}
	if res != 20 {
		t.Errorf("got %d, want 20", res)
	}

	// Safe in-bounds memory load & store
	_, err = inst.Func("crash_oob_store32").Call2(16, 0x12345678)
	if err != nil {
		t.Fatalf("crash_oob_store32 failed: %v", err)
	}
	res, err = inst.Func("crash_oob_load32").Call1(16)
	if err != nil {
		t.Fatalf("crash_oob_load32 failed: %v", err)
	}
	if uint32(res) != 0x12345678 {
		t.Errorf("got %x, want 0x12345678", res)
	}
}

func TestFaultyCrashesSubprocess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping subprocess crash tests in short mode")
	}

	wasmPath := filepath.Join(".", "examples", "faulty.wasm")

	tests := []struct {
		name     string
		funcName string
		args     []string
	}{
		{"Unreachable", "crash_unreachable", nil},
		{"UnreachableBranch", "crash_unreachable_branch", []string{"1"}},
		{"DivideByZeroSigned", "crash_div_by_zero_s", []string{"10", "0"}},
		{"DivideByZeroUnsigned", "crash_div_by_zero_u", []string{"10", "0"}},
		{"MemoryOOB32", "crash_oob_load32", []string{"100000"}},
		{"TableOOB", "crash_table_oob", []string{"10"}},
		{"SigMismatch", "crash_sig_mismatch", nil},
		{"DeepCallStackDivZero", "crash_deep_callstack", []string{"42"}},
		{"PipelineUnreachable", "crash_pipeline_unreachable", nil},
		{"InfiniteRecursionStackOverflow", "crash_infinite_recursion", []string{"0"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmdArgs := append([]string{"run", "./cmd/max", "run", wasmPath, tc.funcName}, tc.args...)
			cmd := exec.Command("go", cmdArgs...)
			cmd.Dir = ".."
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("expected function %s to crash/fail, but it succeeded with output: %s", tc.funcName, string(out))
			}
			t.Logf("crash verified for %s (exit: %v)", tc.funcName, err)
		})
	}
}

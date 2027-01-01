package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/wasm"
)

func getBenchmarkWasmPath(t *testing.T) string {
	t.Helper()
	// A test runs in its package's directory.
	return filepath.Join("..", "..", "benchmark", "benchmark.wasm")
}

func TestPrintModuleInfo(t *testing.T) {
	wasmPath := getBenchmarkWasmPath(t)

	mod, err := wasm.DecodeFile(wasmPath)
	if err != nil {
		t.Fatalf("DecodeFile failed: %v", err)
	}

	var buf bytes.Buffer
	PrintModuleInfo(&buf, "./benchmark/benchmark.wasm", mod)
	output := buf.String()

	expectedSnippets := []string{
		"Module: ./benchmark/benchmark.wasm",
		"--------------------------------------------------------------------------------",
		"Types (7):",
		"Functions (20):",
		"Exports (21):",
		"  - \"add\"",
		"  - \"call_host_add\"",
		"  - \"fib\"",
		"  - \"sum\"",
		"  - \"collatz\"",
		"  - \"gcd\"",
		"  - \"hash_mix\"",
		"  - \"mem_sum\"",
		"  - \"fsqrt\"",
		"Imports (1):",
		"  - \"env\".\"host_add\"",
		"Memories (1):",
		"Tables:    (none)",
		"Globals:   (none)",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(output, snippet) {
			t.Errorf("output missing expected snippet: %q\nFull output:\n%s", snippet, output)
		}
	}
}

func TestRunInfoCLI(t *testing.T) {
	wasmPath := getBenchmarkWasmPath(t)

	var stdout, stderr bytes.Buffer
	err := run([]string{"info", wasmPath}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run info failed: %v, stderr: %s", err, stderr.String())
	}

	if !strings.Contains(stdout.String(), "Module: "+wasmPath) {
		t.Errorf("expected module header in stdout, got:\n%s", stdout.String())
	}
}

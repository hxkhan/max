package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunStatsCLI(t *testing.T) {
	wasmPath := getBenchmarkWasmPath(t)

	var stdout, stderr bytes.Buffer
	err := run([]string{"stats", wasmPath}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run stats failed: %v (stderr: %s)", err, stderr.String())
	}
	output := stdout.String()

	expectedSnippets := []string{
		"Module: " + wasmPath,
		"Compilation Summary:",
		"Functions:                   21",
		"Instruction Category Breakdown:",
		"Arithmetic / ALU:",
		"Function Breakdown:",
		"add",
		"call_host_add",
		"fib",
		"collatz",
	}

	for _, snippet := range expectedSnippets {
		if !strings.Contains(output, snippet) {
			t.Errorf("expected output to contain %q, got:\n%s", snippet, output)
		}
	}
}

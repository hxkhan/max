package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunIRCLI(t *testing.T) {
	wasmPath := getBenchmarkWasmPath(t)

	t.Run("all functions", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"ir", wasmPath}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run ir failed: %v (stderr: %s)", err, stderr.String())
		}
		output := stdout.String()

		expectedSnippets := []string{
			"Module: " + wasmPath + " (IR representation)",
			"func $add(r0: i64, r1: i64) -> (i64)",
			"r2 = I64Add r0 r1",
			"I64Ret r2",
			"func $fib(r0: i64) -> (i64)",
			"func $collatz(r0: i64) -> (i64)",
			".L1:",
			".L12:",
		}
		for _, snippet := range expectedSnippets {
			if !strings.Contains(output, snippet) {
				t.Errorf("expected output to contain %q, got:\n%s", snippet, output)
			}
		}
	})

	t.Run("filter function positional", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"ir", wasmPath, "add"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run ir failed: %v", err)
		}
		output := stdout.String()

		if !strings.Contains(output, "func $add") {
			t.Errorf("expected func $add in output, got:\n%s", output)
		}
		if strings.Contains(output, "func $fib") {
			t.Errorf("expected func $fib NOT to be in filtered output, got:\n%s", output)
		}
	})

	t.Run("filter function flag", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"ir", "-file", wasmPath, "-func", "fib"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run ir failed: %v", err)
		}
		output := stdout.String()

		if !strings.Contains(output, "func $fib") {
			t.Errorf("expected func $fib in output, got:\n%s", output)
		}
		if strings.Contains(output, "func $add") {
			t.Errorf("expected func $add NOT to be in filtered output, got:\n%s", output)
		}
	})

	t.Run("raw mode", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"ir", "-raw", wasmPath, "add"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run ir failed: %v", err)
		}
		output := stdout.String()

		if !strings.Contains(output, "[ 0] r2 = I64Add r0 r1") {
			t.Errorf("expected raw instruction format, got:\n%s", output)
		}
	})

	t.Run("no-opt mode", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"ir", "-no-opt", wasmPath, "fib"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run ir -no-opt failed: %v", err)
		}
		output := stdout.String()

		// In no-opt mode, fib has 8 instructions (no unrolling/inlining)
		if !strings.Contains(output, "instructions: 8") {
			t.Errorf("expected 8 instructions in unoptimized IR, got:\n%s", output)
		}
	})

	t.Run("not found", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"ir", wasmPath, "nonexistent"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run ir failed: %v", err)
		}
		output := stdout.String()

		if !strings.Contains(output, "function \"nonexistent\" not found in module") {
			t.Errorf("expected not found message, got:\n%s", output)
		}
	})
}

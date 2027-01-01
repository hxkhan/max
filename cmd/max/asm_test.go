package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func getComputeWasmPath(t *testing.T) string {
	t.Helper()
	// A test runs in its package's directory.
	return filepath.Join("..", "..", "benchmark", "benchmark.wasm")
}

func getMemoryWasmPath(t *testing.T) string {
	t.Helper()
	// A test runs in its package's directory.
	return filepath.Join("..", "..", "benchmark", "benchmark.wasm")
}

func TestRunAsmCLI(t *testing.T) {
	computePath := getComputeWasmPath(t)
	memoryPath := getMemoryWasmPath(t)

	t.Run("all functions default intel syntax", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"asm", computePath}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run asm failed: %v (stderr: %s)", err, stderr.String())
		}
		output := stdout.String()

		expectedSnippets := []string{
			"Module: " + computePath + " (x86-64 Machine Code Disassembly)",
			"func $add(i64, i64) -> (i64)",
			"Register Allocation & Frame:",
			"0x0000:",
			"func $fib",
			"func $collatz",
			"func $gcd",
		}
		for _, snippet := range expectedSnippets {
			if !strings.Contains(output, snippet) {
				t.Errorf("expected output to contain %q, got:\n%s", snippet, output)
			}
		}
	})

	t.Run("filter function positional", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"asm", computePath, "add"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run asm failed: %v", err)
		}
		output := stdout.String()

		if !strings.Contains(output, "func $add") {
			t.Errorf("expected func $add in output, got:\n%s", output)
		}
		if strings.Contains(output, "func $fib") {
			t.Errorf("expected func $fib NOT to be in filtered output, got:\n%s", output)
		}
		// Interleaved IR check
		if !strings.Contains(output, "; [ 0] r2 = I64Add r0 r1") {
			t.Errorf("expected interleaved IR instruction in output, got:\n%s", output)
		}
	})

	t.Run("memory module with promoted registers", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"asm", memoryPath, "mem_sum"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run asm failed: %v", err)
		}
		output := stdout.String()

		expectedSnippets := []string{
			"func $mem_sum",
			"Register Allocation & Frame:",
			"vreg r5  -> R8",
			"vreg r2  -> R9",
			"vreg r3  -> R10",
			"Virtual Stack Frame:",
			"lea",
		}
		for _, snippet := range expectedSnippets {
			if !strings.Contains(output, snippet) {
				t.Errorf("expected output to contain %q, got:\n%s", snippet, output)
			}
		}
	})

	t.Run("syntax gnu vs intel", func(t *testing.T) {
		var intelOut, gnuOut, stderr bytes.Buffer
		if err := run([]string{"asm", computePath, "add", "-syntax", "intel"}, &intelOut, &stderr); err != nil {
			t.Fatalf("intel syntax failed: %v", err)
		}
		if err := run([]string{"asm", computePath, "add", "-syntax", "gnu"}, &gnuOut, &stderr); err != nil {
			t.Fatalf("gnu syntax failed: %v", err)
		}

		// Intel uses e.g. "mov" or "add" with registers like "rax, rcx"
		// GNU uses e.g. "movq" or "addq" with "%rax, %rcx"
		if !strings.Contains(gnuOut.String(), "%") {
			t.Errorf("expected GNU syntax to contain '%%' register prefixes, got:\n%s", gnuOut.String())
		}
	})

	t.Run("no-bytes and no-ir and no-legend flags", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"asm", computePath, "add", "-no-bytes", "-no-ir", "-no-legend"}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("run asm failed: %v", err)
		}
		output := stdout.String()

		if strings.Contains(output, "Register Allocation & Frame:") {
			t.Errorf("expected register legend to be hidden with -no-legend, got:\n%s", output)
		}
		if strings.Contains(output, "; [ 0]") {
			t.Errorf("expected IR comments to be hidden with -no-ir, got:\n%s", output)
		}
	})

	t.Run("missing file error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := run([]string{"asm"}, &stdout, &stderr)
		if err == nil {
			t.Fatal("expected error on missing file argument, got nil")
		}
	})
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func getMathWasmPath(t *testing.T) string {
	t.Helper()
	// A test runs in its package's directory.
	return filepath.Join("..", "..", "examples", "math.wasm")
}

func TestRunExecCLI(t *testing.T) {
	wasmPath := getMathWasmPath(t)

	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{
			name:     "add positional",
			args:     []string{"run", wasmPath, "add", "40", "2"},
			expected: "42\n",
		},
		{
			name:     "add flags",
			args:     []string{"run", "-file", wasmPath, "-func", "add", "15", "27"},
			expected: "42\n",
		},
		{
			name:     "fib positional",
			args:     []string{"run", wasmPath, "fib", "10"},
			expected: "55\n",
		},
		{
			name:     "fib unoptimized no-opt",
			args:     []string{"run", "-no-opt", wasmPath, "fib", "10"},
			expected: "55\n",
		},
		{
			name:     "fib no inline and no direct recursion",
			args:     []string{"run", "-no-inline", "-no-direct-recursion", wasmPath, "fib", "10"},
			expected: "55\n",
		},
		{
			name:     "fadd float formatting",
			args:     []string{"run", wasmPath, "fadd", "2.5", "1.75"},
			expected: "4.25\n",
		},
		{
			name:     "fsqrt float formatting",
			args:     []string{"run", wasmPath, "fsqrt", "16"},
			expected: "4\n",
		},
		{
			name:     "clamp 3 args",
			args:     []string{"run", wasmPath, "clamp", "15", "10", "20"},
			expected: "15\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := run(tt.args, &stdout, &stderr)
			if err != nil {
				t.Fatalf("run command failed: %v (stderr: %s)", err, stderr.String())
			}
			if stdout.String() != tt.expected {
				t.Errorf("expected stdout %q, got %q", tt.expected, stdout.String())
			}
		})
	}
}

func TestCLIHelpAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"version"}, &stdout, &stderr); err != nil {
		t.Fatalf("version failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "max version") {
		t.Errorf("unexpected version output: %s", stdout.String())
	}

	stdout.Reset()
	if err := run([]string{"help"}, &stdout, &stderr); err != nil {
		t.Fatalf("help failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "a WebAssembly runtime for Go") {
		t.Errorf("unexpected help output: %s", stdout.String())
	}

	subHelpTests := []struct {
		cmd      string
		expected string
	}{
		{"bench", "Command: max bench"},
		{"asm", "Command: max asm"},
		{"run", "Command: max run"},
		{"ir", "Command: max ir"},
		{"info", "Command: max info"},
		{"stats", "Command: max stats"},
	}

	for _, tt := range subHelpTests {
		stdout.Reset()
		if err := run([]string{"help", tt.cmd}, &stdout, &stderr); err != nil {
			t.Fatalf("help %s failed: %v", tt.cmd, err)
		}
		if !strings.Contains(stdout.String(), tt.expected) {
			t.Errorf("expected %q in help %s output, got:\n%s", tt.expected, tt.cmd, stdout.String())
		}

		stdout.Reset()
		if err := run([]string{tt.cmd, "-h"}, &stdout, &stderr); err != nil {
			t.Fatalf("%s -h failed: %v", tt.cmd, err)
		}
		if !strings.Contains(stdout.String(), tt.expected) {
			t.Errorf("expected %q in %s -h output, got:\n%s", tt.expected, tt.cmd, stdout.String())
		}
	}
}

func TestRunWasiCommand(t *testing.T) {
	tmpDir := t.TempDir()

	// WASI module with proc_exit(0)
	wasiCleanModule := []byte{
		0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
		// Type section
		0x01, 0x08, 0x02,
		0x60, 0x01, 0x7f, 0x00, // (i32) -> ()
		0x60, 0x00, 0x00, // () -> ()
		// Import section
		0x02, 0x24, 0x01,
		0x16, 'w', 'a', 's', 'i', '_', 's', 'n', 'a', 'p', 's', 'h', 'o', 't', '_', 'p', 'r', 'e', 'v', 'i', 'e', 'w', '1',
		0x09, 'p', 'r', 'o', 'c', '_', 'e', 'x', 'i', 't',
		0x00, 0x00,
		// Function section
		0x03, 0x02, 0x01, 0x01,
		// Export section
		0x07, 0x0a, 0x01,
		0x06, '_', 's', 't', 'a', 'r', 't',
		0x00, 0x01,
		// Code section
		0x0a, 0x08, 0x01,
		0x06, 0x00,
		0x41, 0x00, // i32.const 0
		0x10, 0x00, // call 0
		0x0b,
	}

	cleanPath := filepath.Join(tmpDir, "clean.wasm")
	if err := os.WriteFile(cleanPath, wasiCleanModule, 0644); err != nil {
		t.Fatalf("write clean.wasm: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := run([]string{"run", cleanPath, "arg1", "arg2", "-dir", tmpDir, "-env", "FOO=BAR"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("expected clean run of wasi module, got error: %v (stderr: %s)", err, stderr.String())
	}

	// WASI module with proc_exit(42)
	wasiFailModule := []byte{
		0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
		// Type section
		0x01, 0x08, 0x02,
		0x60, 0x01, 0x7f, 0x00,
		0x60, 0x00, 0x00,
		// Import section
		0x02, 0x24, 0x01,
		0x16, 'w', 'a', 's', 'i', '_', 's', 'n', 'a', 'p', 's', 'h', 'o', 't', '_', 'p', 'r', 'e', 'v', 'i', 'e', 'w', '1',
		0x09, 'p', 'r', 'o', 'c', '_', 'e', 'x', 'i', 't',
		0x00, 0x00,
		// Function section
		0x03, 0x02, 0x01, 0x01,
		// Export section
		0x07, 0x0a, 0x01,
		0x06, '_', 's', 't', 'a', 'r', 't',
		0x00, 0x01,
		// Code section
		0x0a, 0x08, 0x01,
		0x06, 0x00,
		0x41, 0x2a, // i32.const 42
		0x10, 0x00, // call 0
		0x0b,
	}

	failPath := filepath.Join(tmpDir, "fail.wasm")
	if err := os.WriteFile(failPath, wasiFailModule, 0644); err != nil {
		t.Fatalf("write fail.wasm: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	err = run([]string{"run", failPath}, &stdout, &stderr)
	if err == nil {
		t.Fatalf("expected error from proc_exit(42), got nil")
	}
	if !strings.Contains(err.Error(), "status 42") {
		t.Errorf("expected error message to contain \"status 42\", got %q", err.Error())
	}
}

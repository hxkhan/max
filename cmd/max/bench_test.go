package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func getBenchmarkFile(t *testing.T, filename string) string {
	t.Helper()
	// A test runs in its package's directory.
	return filepath.Join("..", "..", "benchmark", filename)
}

func TestRunBenchCLI(t *testing.T) {
	memWasm := getBenchmarkFile(t, "benchmark.wasm")
	mathWasm := getMathWasmPath(t)

	tests := []struct {
		name         string
		args         []string
		wantBench    string
		wantIters    string
		wantMem      string
		wantCompiled string
	}{
		{
			name:         "mem_sum with args and fixed iterations",
			args:         []string{"bench", memWasm, "mem_sum", "0", "1000", "-n", "5000"},
			wantBench:    "Benchmark: mem_sum(0, 1000)",
			wantIters:    "Iterations:   5,000",
			wantMem:      "(0 allocs/op)",
			wantCompiled: "Compile Time:",
		},
		{
			name:         "add with args",
			args:         []string{"bench", mathWasm, "add", "40", "2", "-n", "10000"},
			wantBench:    "Benchmark: add(40, 2)",
			wantIters:    "Iterations:   10,000",
			wantMem:      "(0 allocs/op)",
			wantCompiled: "Compile Time:",
		},
		{
			name:         "fib with duration auto-tuning",
			args:         []string{"bench", mathWasm, "fib", "10", "-duration", "50ms"},
			wantBench:    "Benchmark: fib(10)",
			wantMem:      "(0 allocs/op)",
			wantCompiled: "Compile Time:",
		},
		{
			name:         "fib with flags -file and -func",
			args:         []string{"bench", "-file", mathWasm, "-func", "fib", "10", "-n", "2000"},
			wantBench:    "Benchmark: fib(10)",
			wantIters:    "Iterations:   2,000",
			wantMem:      "(0 allocs/op)",
			wantCompiled: "Compile Time:",
		},
		{
			name:         "mem_sum baseline no-opt",
			args:         []string{"bench", memWasm, "mem_sum", "0", "1000", "-no-opt", "-n", "2000"},
			wantBench:    "Benchmark: mem_sum(0, 1000)",
			wantIters:    "Iterations:   2,000",
			wantMem:      "(0 allocs/op)",
			wantCompiled: "Compile Time:",
		},
		{
			name:         "mem_sum no-sib",
			args:         []string{"bench", memWasm, "mem_sum", "0", "1000", "-no-sib", "-n", "2000"},
			wantBench:    "Benchmark: mem_sum(0, 1000)",
			wantIters:    "Iterations:   2,000",
			wantMem:      "(0 allocs/op)",
			wantCompiled: "Compile Time:",
		},
		{
			name:         "mem_sum raw nanoseconds flag",
			args:         []string{"bench", memWasm, "mem_sum", "0", "1000", "-raw", "-n", "2000"},
			wantBench:    "Benchmark: mem_sum(0, 1000)",
			wantIters:    "Iterations:   2,000",
			wantMem:      "(0 allocs/op)",
			wantCompiled: "Compile Time:",
		},
	}

	// The memory line is checked for its allocation count only. The figures are the
	// whole process's, so a few kilobytes allocated by the runtime or another goroutine
	// during a short run show as 1 B/op.
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := run(tt.args, &stdout, &stderr)
			if err != nil {
				t.Fatalf("run bench failed: %v (stderr: %s)", err, stderr.String())
			}

			out := stdout.String()
			if !strings.Contains(out, tt.wantBench) {
				t.Errorf("missing %q in output:\n%s", tt.wantBench, out)
			}
			if tt.wantIters != "" && !strings.Contains(out, tt.wantIters) {
				t.Errorf("missing %q in output:\n%s", tt.wantIters, out)
			}
			if !strings.Contains(out, "Speed:") || !strings.Contains(out, "/op") {
				t.Errorf("missing Speed line with /op in output:\n%s", out)
			}
			if tt.name == "mem_sum raw nanoseconds flag" && !strings.Contains(out, "ns/op") {
				t.Errorf("expected ns/op with -raw flag, got:\n%s", out)
			}
			if !strings.Contains(out, "ops/sec") {
				t.Errorf("missing ops/sec estimate in output:\n%s", out)
			}
			if !strings.Contains(out, tt.wantMem) {
				t.Errorf("missing %q in output:\n%s", tt.wantMem, out)
			}
			if !strings.Contains(out, tt.wantCompiled) {
				t.Errorf("missing %q in output:\n%s", tt.wantCompiled, out)
			}
		})
	}
}

func TestRunBenchErrors(t *testing.T) {
	memWasm := getBenchmarkFile(t, "benchmark.wasm")

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "missing file and func",
			args:    []string{"bench"},
			wantErr: "file and function name are required",
		},
		{
			name:    "missing func",
			args:    []string{"bench", memWasm},
			wantErr: "file and function name are required",
		},
		{
			name:    "nonexistent file",
			args:    []string{"bench", "nonexistent.wasm", "foo"},
			wantErr: "decoding",
		},
		{
			name:    "nonexistent func",
			args:    []string{"bench", memWasm, "nonexistent_func_123"},
			wantErr: "not found in module exports",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := run(tt.args, &stdout, &stderr)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tt.wantErr, err)
			}
		})
	}
}

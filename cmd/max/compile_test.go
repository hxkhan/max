package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/hxkhan/max/rt"
)

// max compile writes an image the runtime loads, with flags before or after the file.
func TestRunCompileCLI(t *testing.T) {
	out := filepath.Join(t.TempDir(), "bench.maximg")
	var stdout, stderr bytes.Buffer
	if err := run([]string{"compile", getBenchmarkWasmPath(t), "-o", out, "-no-guard-pages"}, &stdout, &stderr); err != nil {
		t.Fatalf("compile: %v (stderr: %s)", err, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	r := rt.New()
	defer r.Close()
	m, err := r.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.Name() != "benchmark" {
		t.Errorf("module name %q, want the file's base name", m.Name())
	}
	if err := run([]string{"compile", "-o", out, "a.wasm", "b.wasm"}, &stdout, &stderr); err == nil {
		t.Error("compiled two files to one image")
	}
}

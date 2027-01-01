package wasitest

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/wasi"
)

// WasiTestSpec models the JSON specification for a wasi-testsuite test.
type WasiTestSpec struct {
	Args     []string          `json:"args"`
	Env      map[string]string `json:"env"`
	Dirs     []string          `json:"dirs"`
	Root     string            `json:"root"`
	ExitCode int               `json:"exit_code"`
	Stdout   string            `json:"stdout"`
	Stderr   string            `json:"stderr"`
}

// RunWasiTest executes a single .wasm test from wasi-testsuite.
func RunWasiTest(t *testing.T, wasmPath string) {
	jsonPath := strings.TrimSuffix(wasmPath, ".wasm") + ".json"
	var spec WasiTestSpec
	if data, err := os.ReadFile(jsonPath); err == nil {
		if err := json.Unmarshal(data, &spec); err != nil {
			t.Fatalf("parse spec %s: %v", jsonPath, err)
		}
	}

	tempDir := t.TempDir()
	baseDir := filepath.Dir(wasmPath)

	cfg := wasi.DefaultConfig()

	// Args: WASI argv[0] is binary name
	binName := filepath.Base(wasmPath)
	args := []string{binName}
	args = append(args, spec.Args...)
	cfg = cfg.WithArgs(args...)

	// Env (sorted deterministically)
	envKeys := make([]string, 0, len(spec.Env))
	for k := range spec.Env {
		envKeys = append(envKeys, k)
	}
	sort.Strings(envKeys)
	for _, k := range envKeys {
		cfg = cfg.WithEnv(k, spec.Env[k])
	}

	// Mounts: root or dirs
	if spec.Root != "" {
		src := filepath.Join(baseDir, spec.Root)
		dst := filepath.Join(tempDir, spec.Root)
		if fi, err := os.Stat(src); err == nil && fi.IsDir() {
			if err := copyDir(src, dst); err != nil {
				t.Fatalf("copy fixture root: %v", err)
			}
		} else {
			_ = os.MkdirAll(dst, 0755)
		}
		// Mount both "." (for relative lookups) and "/" (for absolute lookups)
		cfg = cfg.WithDir(".", dst).WithDir("/", dst)
	}

	for _, d := range spec.Dirs {
		src := filepath.Join(baseDir, d)
		dst := filepath.Join(tempDir, d)
		if fi, err := os.Stat(src); err == nil && fi.IsDir() {
			if err := copyDir(src, dst); err != nil {
				t.Fatalf("copy fixture dir %s: %v", d, err)
			}
		} else {
			_ = os.MkdirAll(dst, 0755)
		}
		cfg = cfg.WithDir(d, dst)
	}

	// Stdio capture
	var stdout, stderr bytes.Buffer
	cfg = cfg.WithStdout(&stdout).WithStderr(&stderr)

	// Engine & Compile
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	ctx, err := wasi.Register(eng, cfg)
	if err != nil {
		t.Fatalf("Register WASI: %v", err)
	}
	defer ctx.Close()

	wasmData, err := os.ReadFile(wasmPath)
	if err != nil {
		t.Fatalf("read wasm: %v", err)
	}

	inst, err := eng.InstantiateNamed(wasmData, binName)
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	defer inst.Close()

	// Run
	code, runErr := wasi.Run(inst)

	// Explicitly close context and instance so Windows releases all file handles before t.TempDir cleanup
	_ = inst.Close()
	_ = ctx.Close()

	if code != spec.ExitCode {
		t.Fatalf("exit code mismatch: got %d, want %d (err: %v, stderr: %q, stdout: %q)",
			code, spec.ExitCode, runErr, stderr.String(), stdout.String())
	}

	if spec.Stdout != "" {
		gotOut := strings.ReplaceAll(stdout.String(), "\r\n", "\n")
		wantOut := strings.ReplaceAll(spec.Stdout, "\r\n", "\n")
		if gotOut != wantOut {
			t.Fatalf("stdout mismatch:\ngot:  %q\nwant: %q", gotOut, wantOut)
		}
	}

	if spec.Stderr != "" {
		gotErr := strings.ReplaceAll(stderr.String(), "\r\n", "\n")
		wantErr := strings.ReplaceAll(spec.Stderr, "\r\n", "\n")
		if gotErr != wantErr {
			t.Fatalf("stderr mismatch:\ngot:  %q\nwant: %q", gotErr, wantErr)
		}
	}
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}

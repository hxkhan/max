//go:build !amd64 && !((linux || darwin || windows) && arm64)

package max_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hxkhan/max"
)

// Where Max cannot run compiled code, engines for the host and the package-level functions fail with
// ErrUnsupportedPlatform instead of panicking, and an amd64 engine still compiles images.
func TestUnsupportedPlatform(t *testing.T) {
	if _, err := max.NewEngine(); !errors.Is(err, max.ErrUnsupportedPlatform) {
		t.Fatalf("NewEngine: got %v, want ErrUnsupportedPlatform", err)
	}
	wasm, err := os.ReadFile(filepath.Join("examples", "math.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := max.Compile(wasm); !errors.Is(err, max.ErrUnsupportedPlatform) {
		t.Fatalf("Compile: got %v, want ErrUnsupportedPlatform", err)
	}
	eng, err := max.NewEngineForArch(max.ArchAMD64, max.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if _, err := eng.CompileImage(wasm, "math"); err != nil {
		t.Fatalf("CompileImage: %v", err)
	}
	if _, err := eng.Compile(wasm); !errors.Is(err, max.ErrUnsupportedPlatform) {
		t.Fatalf("Engine.Compile: got %v, want ErrUnsupportedPlatform", err)
	}
}

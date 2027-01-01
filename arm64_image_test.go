package max_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hxkhan/max"
)

// Every host compiles images for arm64, whichever it is itself: the modules here go
// through the whole arm64 backend, and the result is the same on every host.
func TestCompileImageForARM64(t *testing.T) {
	eng, err := max.NewEngineForArch(max.ArchARM64, max.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	for _, name := range []string{"math.wasm", "qjs.wasm", "sqlite.wasm"} {
		wasm, err := os.ReadFile(filepath.Join("examples", name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := eng.CompileImage(wasm, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := eng.CompileImage(wasm, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(img) != string(again) {
			t.Errorf("%s: two compilations differ", name)
		}
		t.Logf("%s: %d bytes of wasm, an image of %d bytes", name, len(wasm), len(img))
	}
}

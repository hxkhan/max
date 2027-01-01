package rt

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/compiler"
	_ "github.com/hxkhan/max/internal/compiler/amd64"
	_ "github.com/hxkhan/max/internal/compiler/arm64"
	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/imagebuild"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/wasm"
)

// The runtime's own tests compile what they run with the compiler directly: package max,
// which wraps it, imports this one.

// compileImage compiles the module in data to an image with the default options.
func compileImage(t *testing.T, data []byte, guardPages bool) *image.Module {
	t.Helper()
	mod, err := wasm.DecodeModule(data, "")
	if err != nil {
		t.Fatal(err)
	}
	backend, err := compiler.NewBackend(asm.Host())
	if err != nil {
		t.Fatal(err)
	}
	var st ir.State
	st.Init()
	img, err := imagebuild.Compile(&st, compiler.New(backend), mod, irgen.Options{}, compiler.Options{}, guardPages)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// compile compiles the module in data and loads it into r.
func compile(t *testing.T, r *Runtime, data []byte, guardPages bool) *Module {
	t.Helper()
	m, err := r.loadImage(compileImage(t, data, guardPages))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}

// guardPagesOffInEnv reports whether the environment turns guard pages off for engines:
// MAX_GUARD_PAGES=0, or the no-guard-pages switch in MAX_DISABLE.
func guardPagesOffInEnv() bool {
	return guardPagesOffFromEnv || slices.Contains(strings.Split(os.Getenv("MAX_DISABLE"), ","), "no-guard-pages")
}

package max

import (
	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/compiler"
	_ "github.com/hxkhan/max/internal/compiler/amd64" // Register AMD64 compiler backend
	_ "github.com/hxkhan/max/internal/compiler/arm64" // Register ARM64 compiler backend
)

// newBackend returns a new compiler Backend for the requested architecture.
func newBackend(target asm.Arch) (compiler.Backend, error) {
	return compiler.NewBackend(target)
}

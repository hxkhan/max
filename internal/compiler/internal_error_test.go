package compiler_test

import (
	"errors"
	"testing"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/compiler/amd64"
	"github.com/hxkhan/max/internal/ir"
)

// A panic in the backend comes back from Compile as an *ir.InternalError, still
// recognizable through the compiler's error wrapping.
func TestBackendPanicIsInternalError(t *testing.T) {
	modType := &ir.CompiledModule{ID: 0, Name: "m"}
	modType.Funcs = []ir.CompiledFunc{{ID: ir.NewSymbolID(0, 0), Name: "broken"}}
	mod := &ir.Module{
		Name: "m",
		Out:  modType,
		Funcs: []ir.Func{{
			Out:  &modType.Funcs[0],
			Code: []ir.Inst{{Kind: ir.InstJumpTable}}, // no index or targets: the emitter panics
		}},
	}
	state := &ir.State{Modules: []*ir.CompiledModule{modType}}

	err := compiler.New(amd64.NewBackend()).Compile(compiler.Context{State: state}, []*ir.Module{mod})
	if !errors.Is(err, ir.ErrInternal) {
		t.Fatalf("Compile error = %v, want one wrapping ir.ErrInternal", err)
	}
	var ie *ir.InternalError
	if !errors.As(err, &ie) || ie.Pass != "amd64 backend" || len(ie.Stack) == 0 {
		t.Errorf("want *ir.InternalError from the amd64 backend with a stack, got %#v", ie)
	}
}

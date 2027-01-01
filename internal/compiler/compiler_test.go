package compiler_test

import (
	"encoding/binary"
	"fmt"
	"testing"
	"unsafe"

	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/platform"
)

// mockBackend is an architecture-neutral backend used to verify the Compiler pipeline in isolation.
type mockBackend struct {
	compiledFuncs int
	appliedRelocs int
	relocsToEmit  []compiler.Relocation
}

func (m *mockBackend) Arch() asm.Arch {
	return asm.Unknown
}

func (m *mockBackend) CompileFunc(fn *ir.Func, fctx compiler.CompileContext) (compiler.CompiledFunc, error) {
	m.compiledFuncs++
	relocs := m.relocsToEmit
	m.relocsToEmit = nil // emit only once
	return compiler.CompiledFunc{
		Code:   make([]byte, 16),
		Relocs: relocs,
	}, nil
}

func (m *mockBackend) ApplyRelocation(code []byte, rel compiler.Relocation, targetAddr uintptr) error {
	m.appliedRelocs++
	if rel.TargetOffset < 0 || rel.TargetOffset+8 > len(code) {
		return fmt.Errorf("mock: relocation out of bounds")
	}
	binary.LittleEndian.PutUint64(code[rel.TargetOffset:], uint64(targetAddr))
	return nil
}

func TestCompilerWithMockBackend(t *testing.T) {
	mock := &mockBackend{
		relocsToEmit: []compiler.Relocation{
			{
				SourceID:     ir.NewSymbolID(0, 1),
				TargetID:     ir.NewSymbolID(0, 0),
				TargetOffset: 4,
			},
		},
	}
	comp := compiler.New(mock)

	modType := &ir.CompiledModule{ID: 0, Name: "test_module"}
	modType.Funcs = []ir.CompiledFunc{
		{ID: ir.NewSymbolID(0, 0), Name: "func0"},
		{ID: ir.NewSymbolID(0, 1), Name: "func1"},
	}

	mod := &ir.Module{
		Name: "test_module",
		Out:  modType,
		Funcs: []ir.Func{
			{
				Out:  &modType.Funcs[0],
				Code: []ir.Inst{{Kind: ir.InstUnreachable}},
			},
			{
				Out:  &modType.Funcs[1],
				Code: []ir.Inst{{Kind: ir.InstUnreachable}},
			},
		},
	}

	state := &ir.State{}
	state.Modules = []*ir.CompiledModule{modType}

	ctx := compiler.Context{
		State: state,
	}

	err := comp.Compile(ctx, []*ir.Module{mod})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	defer func() {
		if len(modType.CodeMemory) > 0 {
			_ = platform.FreeCode(modType.CodeMemory)
		}
	}()

	if mock.compiledFuncs != 2 {
		t.Fatalf("expected 2 functions compiled, got %d", mock.compiledFuncs)
	}
	if mock.appliedRelocs != 1 {
		t.Fatalf("expected 1 relocation applied, got %d", mock.appliedRelocs)
	}

	expectedAddr := uint64(uintptr(unsafe.Pointer(&modType.Funcs[1].Code[0])))
	gotAddr := binary.LittleEndian.Uint64(modType.Funcs[0].Code[4:12])
	if gotAddr != expectedAddr {
		t.Fatalf("relocation address mismatch: got %x, want %x", gotAddr, expectedAddr)
	}
}

func TestCompilerNoBackendError(t *testing.T) {
	comp := compiler.New(nil)
	modType := &ir.CompiledModule{ID: 0, Name: "empty_mod"}
	funcType := &ir.CompiledFunc{ID: ir.NewSymbolID(0, 0), Name: "func0"}
	modType.Funcs = []ir.CompiledFunc{*funcType}

	mod := &ir.Module{
		Out: modType,
		Funcs: []ir.Func{
			{
				Out:  funcType,
				Code: []ir.Inst{{Kind: ir.InstUnreachable}},
			},
		},
	}
	ctx := compiler.Context{State: &ir.State{Modules: []*ir.CompiledModule{modType}}}

	err := comp.Compile(ctx, []*ir.Module{mod})
	if err == nil {
		t.Fatalf("expected error when compiling without configured backend")
	}
}

func TestCompilerNewWithOptions(t *testing.T) {
	mock := &mockBackend{}
	opts := compiler.Options{
		DisableRegAlloc:  true,
		DisableSIBFusion: true,
	}
	comp := compiler.NewWithOptions(mock, opts)
	if !comp.Options.DisableRegAlloc || !comp.Options.DisableSIBFusion {
		t.Fatalf("expected custom options to be configured, got %+v", comp.Options)
	}
}

func TestBackendRegistry(t *testing.T) {
	_, err := compiler.NewBackend(asm.ArchUnknown)
	if err == nil {
		t.Fatalf("expected error for unknown architecture, got nil")
	}

	testArch := asm.Arch(255)
	compiler.RegisterBackend(testArch, func() compiler.Backend {
		return &mockBackend{}
	})

	b, err := compiler.NewBackend(testArch)
	if err != nil {
		t.Fatalf("unexpected error for registered arch: %v", err)
	}
	if b == nil {
		t.Fatalf("expected non-nil backend for registered arch")
	}
}

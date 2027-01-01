package ir_test

import (
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

func TestStateAndModule(t *testing.T) {
	var st ir.State
	st.Init()

	mod := st.NewModule("test_mod")
	if mod == nil {
		t.Fatal("expected mod != nil")
	}

	found := st.FindModule("test_mod")
	if found != mod {
		t.Fatalf("expected found == mod, got %v", found)
	}

	if notFound := st.FindModule("non_existent"); notFound != nil {
		t.Fatalf("expected nil for non_existent module, got %v", notFound)
	}

	mod.Funcs = []ir.CompiledFunc{
		{Name: "env.sin"},
		{Name: "add"},
		{Name: "fib"},
	}

	addFn := mod.FindFunc("add")
	if addFn == nil || addFn.Name != "add" {
		t.Fatalf("expected to find 'add', got %v", addFn)
	}

	fibFn := mod.FindFunc("fib")
	if fibFn == nil || fibFn.Name != "fib" {
		t.Fatalf("expected to find 'fib', got %v", fibFn)
	}

	if missing := mod.FindFunc("missing"); missing != nil {
		t.Fatalf("expected nil for missing func, got %v", missing)
	}

	if fn0 := mod.FuncByIndex(0); fn0 == nil || fn0.Name != "env.sin" {
		t.Fatalf("expected fn0 to be 'env.sin', got %v", fn0)
	}

	if fnBad := mod.FuncByIndex(99); fnBad != nil {
		t.Fatalf("expected nil for out-of-bounds index, got %v", fnBad)
	}
}

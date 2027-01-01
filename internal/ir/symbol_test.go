package ir_test

import (
	"math/rand"
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

func TestSymbolID(t *testing.T) {
	for i := 0; i < 1000; i++ {
		mod := uint32(rand.Uint32())
		fn := uint32(rand.Uint32())
		id := ir.NewSymbolID(mod, fn)
		if id.Module() != mod {
			t.Fatalf("id(%x,%x) module mismatch: have %d, want %d", mod, fn, id.Module(), mod)
		}
		if id.Func() != fn {
			t.Fatalf("id(%x,%x) func mismatch: have %d, want %d", mod, fn, id.Func(), fn)
		}
	}
}

func TestSymbolIDString(t *testing.T) {
	id := ir.NewSymbolID(2, 7)
	if got := id.String(); got != "m2:f7" {
		t.Fatalf("SymbolID.String() = %q, want %q", got, "m2:f7")
	}
}

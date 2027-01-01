package compiler

import (
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

func TestMayRecurse(t *testing.T) {
	const mod = 7
	call := func(fn uint32) ir.Inst {
		return ir.Inst{Kind: ir.InstCallStatic, Args: []ir.Arg{ir.Arg{Kind: ir.ArgSymbolID, Value: int64(ir.NewSymbolID(mod, fn))}}}
	}
	m := &ir.Module{Funcs: []ir.Func{
		0: {Code: []ir.Inst{call(1), call(4)}},                                                                                                // calls into a cycle, not in one
		1: {Code: []ir.Inst{call(2)}},                                                                                                         // 1 -> 2 -> 3 -> 1
		2: {Code: []ir.Inst{call(3)}},                                                                                                         //
		3: {Code: []ir.Inst{call(1), call(5)}},                                                                                                //
		4: {Code: []ir.Inst{call(4)}},                                                                                                         // self
		5: {Code: []ir.Inst{{Kind: ir.InstI32Add}}},                                                                                           // leaf
		6: {Code: []ir.Inst{{Kind: ir.InstCallIndirect}}},                                                                                     // unknown target
		7: {Code: []ir.Inst{call(5), {Kind: ir.InstCallHost}}},                                                                                // bounded
		8: {Code: []ir.Inst{{Kind: ir.InstCallStatic, Args: []ir.Arg{ir.Arg{Kind: ir.ArgSymbolID, Value: int64(ir.NewSymbolID(mod+1, 0))}}}}}, // other module
	}}
	want := []bool{false, true, true, true, true, false, true, false, true}
	got := mayRecurse(m, mod)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("function %d: mayRecurse %v, want %v", i, got[i], want[i])
		}
	}
}

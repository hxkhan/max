package irgen

import (
	"slices"
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

// runJumps follows code whose conditional jumps compare r0 with a constant, and returns
// the constants that its moves load on the way and how it ends.
func runJumps(t *testing.T, code []ir.Inst, r0 int64) (trace []int64, end ir.InstKind) {
	t.Helper()
	for pc, steps := 0, 0; ; steps++ {
		if pc >= len(code) || steps > 1000 {
			t.Fatalf("ran to %d of %d instructions", pc, len(code))
		}
		inst := &code[pc]
		target := func(a ir.Arg) int {
			if !code[a.Value].Flags.IsJumpTarget() {
				t.Fatalf("[%d] jumps to %d, which is not marked", pc, a.Value)
			}
			return int(a.Value)
		}
		pc++
		switch {
		case inst.Kind == ir.InstJump:
			pc = target(inst.Args[0])
		case inst.Kind == ir.InstJumpTable:
			pc = target(inst.Args[1+min(r0, int64(len(inst.Args)-2))])
		case inst.Kind == ir.InstJumpEqual:
			if r0 == inst.Args[2].Value {
				pc = target(inst.Args[0])
			}
		case inst.Kind == ir.InstJumpNotEqual:
			if r0 != inst.Args[2].Value {
				pc = target(inst.Args[0])
			}
		case inst.Kind.IsTerminator():
			return trace, inst.Kind
		default:
			trace = append(trace, inst.Args[0].Value)
		}
	}
}

func TestShareTraps(t *testing.T) {
	r0 := ir.Arg{Kind: ir.ArgReg}
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	to := func(i int64) ir.Arg { return ir.Arg{Kind: ir.ArgBranch, Value: i} }
	unless := func(i, v int64) ir.Inst { return ir.NewCondJump(ir.InstJumpNotEqual, to(i), r0, c(v), false) }
	jump := func(i int64) ir.Inst { return ir.Inst{Kind: ir.InstJump, Args: []ir.Arg{to(i)}} }
	note := func(v int64) ir.Inst {
		return ir.Inst{Kind: ir.InstI32Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{c(v)}}
	}
	trap := ir.Inst{Kind: ir.InstUnreachable}
	ret := ir.Inst{Kind: ir.InstRet}
	tests := []struct {
		name  string
		code  []ir.Inst
		traps int // how many are left
	}{
		{"two checks", []ir.Inst{unless(2, 1), trap, note(7), unless(5, 2), trap, note(8), ret}, 1},
		{"check in a loop", []ir.Inst{note(1), unless(3, 1), trap, ir.NewCondJump(ir.InstJumpEqual, to(0), r0, c(1), false), ret}, 1},
		{"trap is jumped to as well", []ir.Inst{unless(3, 1), note(7), jump(4), trap, unless(6, 2), trap, ret}, 1},
		{"a jump into the failing side", []ir.Inst{unless(2, 1), jump(3), unless(4, 2), trap, note(7), ret}, 1},
		{"trap after the branch's own", []ir.Inst{unless(4, 1), unless(3, 1), trap, trap, ret}, 2},
		{"three in a row", []ir.Inst{
			{Kind: ir.InstJumpTable, Args: []ir.Arg{r0, to(3), to(4), to(5), to(6)}},
			note(1), ret, trap, trap, trap, note(2), ret}, 1},
		{"jump over a trap", []ir.Inst{unless(3, 1), note(7), jump(4), trap, note(8), ret}, 1},
		{"jump over two traps", []ir.Inst{unless(3, 1), note(7), jump(5), trap, trap, note(8), ret}, 1},
		{"jump from a trap to the next", []ir.Inst{unless(3, 1), note(7), jump(4), trap, trap, ret}, 1},
		{"jumped to, over a trap", []ir.Inst{unless(3, 1), unless(3, 1), note(7), jump(5), trap, note(8), ret}, 1},
		{"work before the trap", []ir.Inst{unless(3, 1), note(7), trap, ret}, 1},
		{"trap at the end", []ir.Inst{unless(2, 1), ret, trap}, 1},
		{"trap at the end and a check", []ir.Inst{unless(2, 2), trap, unless(4, 1), ret, trap}, 2},
		{"nothing but a trap", []ir.Inst{trap}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mark := func(code []ir.Inst) {
				for _, inst := range code {
					for _, a := range inst.Args {
						if a.Kind == ir.ArgBranch {
							code[a.Value].Flags.SetJumpTarget(true)
						}
					}
				}
			}
			before := make([]ir.Inst, len(tt.code))
			for i, inst := range tt.code {
				inst.Args = slices.Clone(inst.Args)
				before[i] = inst
			}
			mark(before)
			mark(tt.code)
			fn := &ir.Func{Code: tt.code}
			shareTraps(fn)
			for v := range int64(4) {
				wantTrace, wantEnd := runJumps(t, before, v)
				trace, end := runJumps(t, fn.Code, v)
				if !slices.Equal(trace, wantTrace) || end != wantEnd {
					t.Errorf("for %d: %v and %v, want %v and %v", v, trace, end, wantTrace, wantEnd)
				}
			}
			traps := 0
			for _, inst := range fn.Code {
				if inst.Kind == ir.InstUnreachable {
					traps++
				}
			}
			if traps != tt.traps {
				t.Errorf("%d traps are left, want %d", traps, tt.traps)
			}
		})
	}
}

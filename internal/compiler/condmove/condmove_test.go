package condmove

import (
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

func r(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
func c(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }

func op(k ir.InstKind, dst int64, args ...ir.Arg) ir.Inst {
	return ir.Inst{Kind: k, Dst: r(dst), Args: args}
}

func jump(k ir.InstKind, target int64, a, b ir.Arg) ir.Inst {
	return ir.NewCondJump(k, ir.Arg{Kind: ir.ArgBranch, Value: target}, a, b, false)
}

func TestChases(t *testing.T) {
	// A binary search for r1: r0 is the base, r2 the length.
	search := []ir.Inst{
		op(ir.InstI32ShrU, 3, r(2), c(1)),
		op(ir.InstI32Add, 4, r(0), r(3)),
		op(ir.InstI32Load, 5, r(4), c(0)),
		ir.NewSelect(r(0), r(0), r(4), false, ir.InstSetGtU, r(5), r(1), false),
		op(ir.InstI32Sub, 2, r(2), r(3)),
		jump(ir.InstJumpAbove, 0, r(2), c(1)),
	}
	// The descent of a tree: the next node is loaded from the address selected.
	descent := []ir.Inst{
		op(ir.InstI32Load, 2, r(0), c(0)),
		op(ir.InstI32Add, 3, r(0), c(4)),
		op(ir.InstI32Add, 4, r(0), c(8)),
		ir.NewSelect(r(5), r(3), r(4), false, ir.InstSetLtS, r(1), r(2), false),
		op(ir.InstI32Load, 0, r(5), c(0)),
		jump(ir.InstJumpNotEqual, 0, r(0), c(0)),
	}
	// The maximum of an array: the result is compared, but decides no address.
	maximum := []ir.Inst{
		op(ir.InstI32Load, 2, r(0), c(0)),
		ir.NewSelect(r(1), r(1), r(2), false, ir.InstSetGtS, r(1), r(2), false),
		op(ir.InstI32Add, 0, r(0), c(4)),
		jump(ir.InstJumpNotEqual, 0, r(0), c(400)),
	}
	// The result is an address, but the next round's comes from elsewhere.
	fresh := []ir.Inst{
		op(ir.InstI32Load, 2, r(0), c(0)),
		ir.NewSelect(r(3), r(0), r(1), false, ir.InstSetGtS, r(2), c(5), false),
		op(ir.InstI32Load, 2, r(3), c(0)),
		op(ir.InstI32Add, 4, r(4), r(2)),
		op(ir.InstI32Add, 0, r(0), c(4)),
		jump(ir.InstJumpNotEqual, 0, r(0), c(400)),
	}
	noLoop := search[:5]
	var long []ir.Inst // a search with much other work
	long = append(long, search[:5]...)
	for range maxLoop {
		long = append(long, op(ir.InstI32Add, 9, r(9), c(1)))
	}
	long = append(long, search[5])

	for _, tc := range []struct {
		name string
		code []ir.Inst
		want bool
	}{
		{"binary search", search, true},
		{"descent of a tree", descent, true},
		{"maximum", maximum, false},
		{"fresh address", fresh, false},
		{"no loop", noLoop, false},
		{"long loop", long, false},
	} {
		for i := range tc.code {
			if tc.code[i].Kind.IsSelect() {
				if got := Chases(tc.code, i); got != tc.want {
					t.Errorf("%s: Chases = %v, want %v", tc.name, got, tc.want)
				}
			}
		}
	}
}

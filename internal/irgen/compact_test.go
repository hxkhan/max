package irgen

import (
	"path/filepath"
	"testing"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/testcorpus"
	"github.com/hxkhan/max/internal/wasm"
)

func isSelfMoveInst(inst ir.Inst) bool {
	return isMovInst(inst.Kind) && inst.Dst.Kind == ir.ArgReg && len(inst.Args) == 1 && inst.Args[0] == inst.Dst
}

// A branch to a removed self-move must land on the instruction after it.
func TestCompactCodeRemapsBranchToSelfMove(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	fn := &ir.Func{Code: []ir.Inst{
		ir.NewCondJump(ir.InstJumpEqual, ir.Arg{Kind: ir.ArgBranch, Value: 2}, r(0), c(0), false),
		{Kind: ir.InstI32Mov, Dst: r(1), Args: []ir.Arg{c(5)}},
		{Kind: ir.InstI32Mov, Dst: r(1), Args: []ir.Arg{r(1)}},
		{Kind: ir.InstI32Ret, Args: []ir.Arg{r(1)}},
	}}
	fn.Code[2].Flags.SetJumpTarget(true)
	compactCode(fn)
	if len(fn.Code) != 3 {
		t.Fatalf("got %d instructions, want 3 (self-move removed)", len(fn.Code))
	}
	if target := fn.Code[0].Args[0].Value; target != 2 || !fn.Code[2].Kind.IsRet() || !fn.Code[2].Flags.IsJumpTarget() {
		t.Errorf("branch now targets %d (%v), want the return at 2", target, fn.Code[target].Kind)
	}
}

func TestCorpusHasNoSelfMoves(t *testing.T) {
	for _, file := range testcorpus.Files(filepath.Join("..", "..")) {
		bin, err := wasm.DecodeFile(file)
		if err != nil {
			continue
		}
		var st ir.State
		st.Init()
		mod, err := GenerateModule(&st, bin, Options{})
		if err != nil {
			continue
		}
		for _, fn := range mod.Funcs {
			for i, inst := range fn.Code {
				if isSelfMoveInst(inst) {
					t.Errorf("%s %s [%d]: %s", filepath.Base(file), fn.Out.Name, i, inst.Format(nil))
				}
			}
		}
	}
}

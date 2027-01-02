package irgen

import "github.com/hxkhan/max/internal/ir"

// shareTraps gives a function one unreachable at the end of its code for all the checks
// that only trap when they fail, as compilers write bounds checks:
//
//	if outside { unreachable }
//
// The branch over such a trap becomes the opposite branch to the shared one, so that the
// code runs straight on when the check holds. It runs after the frame's slots are shared
// (compressFuncSlots), which goes by the order of the code.
//
// Code that does something before it traps, such as a call that reports the failure, stays
// where it is: moving it too was measured and gained nothing more.
func shareTraps(fn *ir.Func) {
	code := fn.Code
	n := len(code)
	if n == 0 || !code[n-1].Kind.IsTerminator() {
		return
	}

	// guarded reports whether the trap at i is the failing side of the branch before it.
	guarded := func(i int) bool {
		return code[i-1].Kind.IsCondJump() && int(code[i-1].Args[0].Value) == i+1 && !code[i].Flags.IsJumpTarget()
	}
	var traps []int // the ones that go, in order
	for i := 1; i < n-1; i++ {
		if code[i].Kind != ir.InstUnreachable {
			continue
		}
		if len(traps) > 0 && traps[len(traps)-1] == i-1 && guarded(i-1) {
			continue // the branch that is turned round falls through to this one
		}
		if code[i-1].Kind.IsTerminator() || guarded(i) {
			traps = append(traps, i)
		}
	}
	if len(traps) == 0 {
		return
	}

	out := make([]ir.Inst, 0, n)
	moved := make([]int, n) // where each instruction went
	for i, k := 0, 0; i < n; i++ {
		if k == len(traps) || traps[k] != i {
			moved[i] = len(out)
			out = append(out, code[i])
			continue
		}
		k++
		moved[i] = n // the shared trap, whose place is not known yet
		if guarded(i) {
			branch := &out[len(out)-1]
			branch.Kind = oppositeJump(branch.Kind)
			branch.Args[0].Value = int64(i)
		} else if last := len(out) - 1; out[last].Kind == ir.InstJump && int(out[last].Args[0].Value) == i+1 &&
			(k == len(traps) || traps[k] != i+1) {
			out = out[:last] // it only jumped over the trap
		}
	}
	shared := len(out)
	out = append(out, ir.Inst{Kind: ir.InstUnreachable})

	for i := range out {
		out[i].Flags.SetJumpTarget(false)
	}
	setTarget := func(a *ir.Arg) {
		a.Value = int64(min(moved[a.Value], shared))
		out[a.Value].Flags.SetJumpTarget(true)
	}
	for i := range out {
		switch inst := &out[i]; {
		case inst.Kind == ir.InstJumpTable:
			for a := range inst.Args[1:] {
				setTarget(&inst.Args[1+a])
			}
		case inst.Kind.IsJump():
			setTarget(&inst.Args[0])
		}
	}
	fn.Code = out
}

package regalloc

import "github.com/hxkhan/max/internal/ir"

// FindPairs marks every index i where a backend emits code[i] and code[i+1] as one machine
// instruction, which never materializes the value the first one computes for the second.
// fusable reports whether the backend can emit first and second that way; it need only
// look at the kinds and the operands. FindPairs itself makes sure that the value is read
// by the second instruction alone: exactly once there, and on no path after it.
//
// The result is in buf if that is large enough, and no two pairs overlap. fl may be nil.
func FindPairs(code []ir.Inst, buf []bool, fl *FuncLiveness, fusable func(first, second *ir.Inst) bool) []bool {
	if cap(buf) < len(code) {
		buf = make([]bool, len(code))
	}
	fused := buf[:len(code)]
	clear(fused)

	found := false
	for i := 0; i+1 < len(code); i++ {
		first, second := &code[i], &code[i+1]
		if fusable(first, second) && !second.Flags.IsJumpTarget() && readsOnce(second, first.Dst) {
			fused[i], found = true, true
			i++ // the second of this pair is not the first of another
		}
	}
	if !found {
		return fused
	}

	// A pair never straddles blocks: the second is not a jump target, and the first is no
	// branch, as it has a result.
	if fl == nil {
		fl = NewFuncLiveness(code)
	}
	cfg, lv := fl.Get()
	live := ir.NewRegSet(lv.NumRegs)
	for b, blk := range cfg.Blocks {
		pairs := false
		for i := blk.Start; i < blk.End && !pairs; i++ {
			pairs = fused[i]
		}
		if !pairs {
			continue
		}
		lv.WalkBlock(code, cfg, b, live, func(i int, liveOut ir.RegSet) {
			if i > 0 && fused[i-1] {
				tmp := code[i-1].Dst
				fused[i-1] = code[i].Dst == tmp || !liveOut.Has(tmp.Value)
			}
		})
	}
	return fused
}

// readsOnce reports whether inst has the register r as exactly one of its operands.
func readsOnce(inst *ir.Inst, r ir.Arg) bool {
	if r.Kind != ir.ArgReg {
		return false
	}
	n := 0
	for _, a := range inst.Args {
		if a == r {
			n++
		}
	}
	return n == 1
}

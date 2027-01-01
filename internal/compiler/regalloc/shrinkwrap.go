package regalloc

import (
	"github.com/hxkhan/max/internal/ir"
)

// Shrink-wrapping: the callee-saved registers a function uses are saved in its prologue
// and restored in its epilogue, on every path, including one that returns at once
// without touching them (a guard clause). When the blocks that use them have a nearest
// common dominator D other than the entry, the saves can go at D's start instead, and
// the Restores apply only to the returns D dominates; a return D does not reach runs
// neither. D must not be in a cycle (the saves would overwrite the slots with the
// function's own values on the second pass), and every return D reaches must be
// dominated by it (else it would restore what was not saved); otherwise the saves stay
// in the prologue.

// ShrinkWrap plans the saves: SaveAt is the instruction before which the saves are
// emitted (-1 for the prologue), and Restores[b] whether the returns of block b restore.
type ShrinkWrap struct {
	SaveAt   int
	Restores []bool
}

// PlanShrinkWrap decides where the callee-saved saves go (see the file comment).
func PlanShrinkWrap(cfg *ir.CFG, code []ir.Inst, ra *Allocation) ShrinkWrap {
	sw := ShrinkWrap{SaveAt: -1}
	if ra.NumCalleeSavedUsed == 0 || len(cfg.Blocks) < 2 {
		return sw
	}
	// The blocks where a callee-saved register holds a value.
	uses := make([]bool, len(cfg.Blocks))
	for _, p := range ra.Class[IntClass].Promoted {
		if p.CallerSaved {
			continue
		}
		for _, s := range p.Ranges {
			for i := s.first / 2; i <= s.last/2 && i < len(code); i++ {
				uses[cfg.BlockOf[i]] = true
			}
		}
	}
	idom := dominators(cfg)
	d := -1
	for b, u := range uses {
		if !u {
			continue
		}
		if d < 0 {
			d = b
		} else {
			d = commonDominator(idom, d, b)
		}
	}
	if d <= 0 {
		return sw
	}
	// Blocks D reaches, and whether it reaches itself.
	reached := make([]bool, len(cfg.Blocks))
	stack := append([]int(nil), cfg.Blocks[d].Succs...)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b == d {
			return sw // in a cycle
		}
		if reached[b] {
			continue
		}
		reached[b] = true
		stack = append(stack, cfg.Blocks[b].Succs...)
	}
	dominated := func(b int) bool {
		for ; b > 0; b = idom[b] {
			if b == d {
				return true
			}
		}
		return false
	}
	sw.Restores = make([]bool, len(cfg.Blocks))
	for b, blk := range cfg.Blocks {
		if !code[blk.End-1].Kind.IsRet() {
			continue
		}
		sw.Restores[b] = b == d || dominated(b)
		if reached[b] && !sw.Restores[b] {
			return ShrinkWrap{SaveAt: -1} // a return reached with and without the saves
		}
	}
	sw.SaveAt = cfg.Blocks[d].Start
	return sw
}

// dominators returns the immediate dominator of each block (the entry's is itself; an
// unreachable block's is -1), by the iterative algorithm of Cooper, Harvey and Kennedy
// over a reverse postorder.
func dominators(cfg *ir.CFG) []int {
	n := len(cfg.Blocks)
	// Reverse postorder, by an explicit DFS.
	order := make([]int, 0, n)
	seen := make([]bool, n)
	type frame struct{ b, next int }
	stack := []frame{{0, 0}}
	seen[0] = true
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.next < len(cfg.Blocks[f.b].Succs) {
			s := cfg.Blocks[f.b].Succs[f.next]
			f.next++
			if !seen[s] {
				seen[s] = true
				stack = append(stack, frame{s, 0})
			}
			continue
		}
		order = append(order, f.b)
		stack = stack[:len(stack)-1]
	}
	rpo := make([]int, n) // position in reverse postorder
	for i := range order {
		rpo[order[len(order)-1-i]] = i
	}
	idom := make([]int, n)
	for b := range idom {
		idom[b] = -1
	}
	idom[0] = 0
	intersect := func(a, b int) int {
		for a != b {
			for rpo[a] > rpo[b] {
				a = idom[a]
			}
			for rpo[b] > rpo[a] {
				b = idom[b]
			}
		}
		return a
	}
	for changed := true; changed; {
		changed = false
		for k := len(order) - 2; k >= 0; k-- {
			b := order[k]
			newIdom := -1
			for _, p := range cfg.Blocks[b].Preds {
				if idom[p] < 0 {
					continue
				}
				if newIdom < 0 {
					newIdom = p
				} else {
					newIdom = intersect(p, newIdom)
				}
			}
			if newIdom >= 0 && idom[b] != newIdom {
				idom[b] = newIdom
				changed = true
			}
		}
	}
	return idom
}

// commonDominator returns the nearest common dominator of a and b.
func commonDominator(idom []int, a, b int) int {
	depth := func(x int) (d int) {
		for ; x > 0; x = idom[x] {
			d++
		}
		return d
	}
	da, db := depth(a), depth(b)
	for ; da > db; da-- {
		a = idom[a]
	}
	for ; db > da; db-- {
		b = idom[b]
	}
	for a != b {
		a, b = idom[a], idom[b]
	}
	return a
}

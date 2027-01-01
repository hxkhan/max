// Package bounds tracks which memory accesses a backend has already proved in bounds.
package bounds

import "github.com/hxkhan/max/internal/ir"

// State remembers, within one extended basic block (straight-line code between
// jump targets, whose earlier instructions run before every later one), the memory
// accesses already bounds-checked: for each address register, the largest end
// (offset+size) checked since it was last written, and the largest constant limit.
//
// A check proves addr+end <= memLen when it runs. Linear memory never shrinks, so the
// proof still holds later in the block, across calls and memory.grow included, until
// the address register is redefined; a later access of the same register with an end no
// larger needs no check. Checks are only ever skipped, never moved, so a trap still
// happens at the access that is out of bounds, after any earlier stores.
type State struct {
	gen      uint32
	checked  []uint32 // checked[v] == gen: end[v] is valid for register v
	end      []uint64
	constEnd uint64 // largest constant limit checked in the block (0: none)
}

// Reset forgets every check, at a jump target and at the start of a function.
func (s *State) Reset() {
	s.gen++
	s.constEnd = 0
	if s.gen == 0 { // wrapped: clear stale stamps
		clear(s.checked)
		s.gen = 1
	}
}

// Forget drops the check of a register the instruction just wrote.
func (s *State) Forget(dst ir.Arg) {
	if dst.Kind == ir.ArgReg && dst.Value >= 0 && dst.Value < int64(len(s.checked)) {
		s.checked[dst.Value] = 0
	}
}

// Covered reports whether addr (a register) was already checked with an end of at least
// end, and otherwise records that it is about to be checked with end.
func (s *State) Covered(addr ir.Arg, end uint64) bool {
	if addr.Kind != ir.ArgReg || addr.Value < 0 {
		return false
	}
	v := int(addr.Value)
	if v >= len(s.checked) {
		n := max(2*len(s.checked), v+1, 64)
		s.checked = append(s.checked, make([]uint32, n-len(s.checked))...)
		s.end = append(s.end, make([]uint64, n-len(s.end))...)
	}
	if s.checked[v] == s.gen && s.end[v] >= end {
		return true
	}
	if s.checked[v] != s.gen || end > s.end[v] {
		s.checked[v], s.end[v] = s.gen, end
	}
	return false
}

// CoveredConst is Covered for a constant address, whose check is of its limit alone.
func (s *State) CoveredConst(limit uint64) bool {
	if limit <= s.constEnd {
		return true
	}
	s.constEnd = limit
	return false
}

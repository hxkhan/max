// Package condmove decides whether a backend emits a select as a conditional move or as a
// branch.
//
// A conditional move takes a cycle whichever way the condition goes, where a branch costs
// 15 or 20 when it is mispredicted. But it waits for the condition and for both values,
// where the processor goes on past a branch with the value it predicts. That matters in
// one place: a loop whose next condition is loaded from an address that the select's
// result decides, as in a binary search or the descent of a tree. Each round then waits
// for the load of the round before it, and a search whose branches predict well takes half
// as long again. Everywhere else a program's compiler, which chose the select over a
// branch, is taken at its word.
package condmove

import "github.com/hxkhan/max/internal/ir"

// maxLoop is the longest loop, in instructions, that Chases looks through. The work one
// round of a longer loop does outweighs the wait.
const maxLoop = 200

// Chases reports whether the result of the select code[i] decides, one round of the
// innermost loop later, the address of a load that the select's condition depends on.
// It follows the loop's instructions in the order they stand in, without regard to the
// branches among them: a wrong answer costs speed alone.
func Chases(code []ir.Inst, i int) bool {
	head, end := loopAround(code, i)
	if end < 0 {
		return false
	}

	// The registers computed from the select's result, and whether through a load.
	type derived struct {
		reg    int64
		loaded bool
	}
	var buf [16]derived
	regs := append(buf[:0], derived{reg: code[i].Dst.Value})
	find := func(a ir.Arg) int {
		if a.Kind == ir.ArgReg {
			for j := range regs {
				if regs[j].reg == a.Value {
					return j
				}
			}
		}
		return -1
	}
	// step follows code[k], and reports whether any register is left to follow.
	step := func(k int) bool {
		inst := &code[k]
		from, loaded := false, false
		for _, a := range inst.Args {
			if j := find(a); j >= 0 {
				from, loaded = true, loaded || regs[j].loaded
			}
		}
		if inst.Dst.Kind != ir.ArgReg {
			return true
		}
		j := find(inst.Dst)
		switch {
		case from:
			d := derived{inst.Dst.Value, loaded || isLoad(inst.Kind)}
			if j >= 0 {
				regs[j] = d
			} else {
				regs = append(regs, d)
			}
		case j >= 0:
			regs[j] = regs[len(regs)-1]
			regs = regs[:len(regs)-1]
		}
		return len(regs) > 0
	}
	for k := i + 1; k <= end; k++ {
		if !step(k) {
			return false
		}
	}
	for k := head; k < i; k++ {
		if !step(k) {
			return false
		}
	}
	x, y, _ := code[i].CmpOperands()
	for _, a := range [...]ir.Arg{x, y} {
		if j := find(a); j >= 0 && regs[j].loaded {
			return true
		}
	}
	return false
}

// loopAround returns the first and last instruction of the innermost loop around code[i],
// or an end of -1 if there is none of at most maxLoop instructions.
func loopAround(code []ir.Inst, i int) (head, end int) {
	for k := i + 1; k < len(code) && k < i+maxLoop; k++ {
		if !code[k].Kind.IsJump() {
			continue
		}
		if head := int(code[k].Args[0].Value); head <= i {
			if k-head >= maxLoop {
				return 0, -1
			}
			return head, k
		}
	}
	return 0, -1
}

func isLoad(k ir.InstKind) bool { return k >= ir.InstI32Load && k <= ir.InstI64Load32U }

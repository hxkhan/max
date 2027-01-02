package irgen

import (
	"math"

	"github.com/hxkhan/max/internal/ir"
)

// rangeCheck returns the one unsigned comparison that means x < 0 || x >= n or, with
// inside, x >= 0 && x < n, for a constant n that is not negative: a negative x is a large
// unsigned number. Compilers of languages with signed indexes write bounds checks this
// way. a and b are the two conditions, in either order.
func rangeCheck(a, b operand, inside bool) (operand, bool) {
	if a.kind != opCmp || b.kind != opCmp || a.cmpIs64 != b.cmpIs64 {
		return operand{}, false
	}
	for range 2 {
		// The two differ in direction: the opposite of x < 0 is x >= 0.
		low := a
		low.cmp = low.cmp.opposite()
		x, zero, ok := signedBound(low, inside)
		y, n, ok2 := signedBound(b, inside)
		if ok && ok2 && x == y && zero == 0 && n >= 0 {
			check := b
			check.cmp = cmpGeU
			if inside {
				check.cmp = cmpLtU
			}
			if !check.cmpIs64 {
				n = int64(int32(n)) // x > MaxInt32 has n = MaxInt32+1
			}
			check.cmpA, check.cmpB = x, ir.Arg{Kind: ir.ArgIntConst, Value: n}
			return check, true
		}
		a, b = b, a
	}
	return operand{}, false
}

// signedBound returns the register x and the constant n for which the signed comparison c
// means x >= n or, with below, x < n.
func signedBound(c operand, below bool) (x ir.Arg, n int64, ok bool) {
	x, k, cmp := c.cmpA, c.cmpB, c.cmp
	if x.Kind == ir.ArgIntConst {
		x, k = k, x
		switch cmp {
		case cmpLtS:
			cmp = cmpGtS
		case cmpGtS:
			cmp = cmpLtS
		case cmpLeS:
			cmp = cmpGeS
		case cmpGeS:
			cmp = cmpLeS
		}
	}
	if x.Kind != ir.ArgReg || k.Kind != ir.ArgIntConst {
		return x, 0, false
	}
	n = k.Value
	if !c.cmpIs64 {
		n = int64(int32(n))
	}
	same, next := cmpGeS, cmpGtS
	if below {
		same, next = cmpLtS, cmpLeS
	}
	switch {
	case cmp == same:
		return x, n, true
	case cmp == next && n != math.MaxInt64:
		return x, n + 1, true
	}
	return x, 0, false
}

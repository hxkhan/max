package irgen

import (
	"fmt"
	"math"
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

// holds evaluates a comparison of x with a constant, in either order.
func (c operand) holds(x int64) bool {
	value := func(a ir.Arg) int64 {
		v := a.Value
		if a.Kind == ir.ArgReg {
			v = x
		}
		if !c.cmpIs64 {
			v = int64(int32(v))
		}
		return v
	}
	a, b := value(c.cmpA), value(c.cmpB)
	ua, ub := uint64(a), uint64(b)
	if !c.cmpIs64 {
		ua, ub = uint64(uint32(a)), uint64(uint32(b))
	}
	switch c.cmp {
	case cmpEq:
		return a == b
	case cmpNe:
		return a != b
	case cmpLtS:
		return a < b
	case cmpLtU:
		return ua < ub
	case cmpGtS:
		return a > b
	case cmpGtU:
		return ua > ub
	case cmpLeS:
		return a <= b
	case cmpLeU:
		return ua <= ub
	case cmpGeS:
		return a >= b
	default:
		return ua >= ub
	}
}

func (c operand) String() string {
	return fmt.Sprintf("(%v op%d %v, 64-bit %v)", c.cmpA, c.cmp, c.cmpB, c.cmpIs64)
}

// TestRangeCheck compares every pair of conditions on a register, with constants around
// the ends of the ranges, with the one that rangeCheck makes of them.
func TestRangeCheck(t *testing.T) {
	for _, is64 := range []bool{false, true} {
		lowest, highest := int64(math.MinInt32), int64(math.MaxInt32)
		if is64 {
			lowest, highest = math.MinInt64, math.MaxInt64
		}
		values := []int64{lowest, lowest + 1, -6, -5, -4, -2, -1, 0, 1, 2, 4, 5, 6, highest - 1, highest}
		x := ir.Arg{Kind: ir.ArgReg, Value: 3}
		var conds []operand
		for cmp := cmpEq; cmp <= cmpGeU; cmp++ {
			for _, k := range values {
				c := ir.Arg{Kind: ir.ArgIntConst, Value: k}
				conds = append(conds,
					operand{kind: opCmp, cmp: cmp, cmpIs64: is64, cmpA: x, cmpB: c},
					operand{kind: opCmp, cmp: cmp, cmpIs64: is64, cmpA: c, cmpB: x})
			}
		}
		merged := 0
		for _, inside := range []bool{false, true} {
			for _, a := range conds {
				for _, b := range conds {
					check, ok := rangeCheck(a, b, inside)
					if !ok {
						continue
					}
					merged++
					for _, v := range values {
						want := a.holds(v) || b.holds(v)
						if inside {
							want = a.holds(v) && b.holds(v)
						}
						if got := check.holds(v); got != want {
							t.Fatalf("x = %d, inside %v: %v with %v is %v, but %v is %v", v, inside, a, b, want, check, got)
						}
					}
				}
			}
		}
		// Written in 4 ways (x < 0, x <= -1 and the two turned round) with 4 more for the
		// other bound, in 2 orders, for at least the 5 bounds of 1 to highest-1.
		if least := 2 * 4 * 4 * 2 * 5; merged < least {
			t.Errorf("64-bit %v: %d pairs became one comparison, want at least %d", is64, merged, least)
		}
	}
}

// Conditions that are not on one register, or of one width, stay as they are.
func TestRangeCheckLeavesOthers(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	negative := operand{kind: opCmp, cmp: cmpLtS, cmpA: r(1), cmpB: c(0)}
	for name, b := range map[string]operand{
		"another register": {kind: opCmp, cmp: cmpGeS, cmpA: r(2), cmpB: c(5)},
		"a variable bound": {kind: opCmp, cmp: cmpGeS, cmpA: r(1), cmpB: r(2)},
		"another width":    {kind: opCmp, cmp: cmpGeS, cmpA: r(1), cmpB: c(5), cmpIs64: true},
		"a negative bound": {kind: opCmp, cmp: cmpGeS, cmpA: r(1), cmpB: c(-5)},
		"no comparison":    {kind: opReg, reg: 1},
	} {
		if check, ok := rangeCheck(negative, b, false); ok {
			t.Errorf("%s: became %v", name, check)
		}
	}
}

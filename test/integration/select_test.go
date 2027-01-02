package integration_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/hxkhan/max"
)

// A select of integers is one instruction that carries its comparison, emitted as a
// conditional move or a branch. This runs every condition at both widths, for values of
// both widths, with each operand in a register, a slot or the instruction, and with the
// result taking the place of each operand, against Go's own answer.
func TestSelects(t *testing.T) {
	type condition struct {
		name   string
		opcode byte // the i32 one
		holds  func(sx, sy int64, x, y uint64) bool
	}
	conditions := []condition{
		{"eq", 0x46, func(_, _ int64, x, y uint64) bool { return x == y }},
		{"ne", 0x47, func(_, _ int64, x, y uint64) bool { return x != y }},
		{"lt_s", 0x48, func(x, y int64, _, _ uint64) bool { return x < y }},
		{"lt_u", 0x49, func(_, _ int64, x, y uint64) bool { return x < y }},
		{"gt_s", 0x4A, func(x, y int64, _, _ uint64) bool { return x > y }},
		{"gt_u", 0x4B, func(_, _ int64, x, y uint64) bool { return x > y }},
		{"le_s", 0x4C, func(x, y int64, _, _ uint64) bool { return x <= y }},
		{"le_u", 0x4D, func(_, _ int64, x, y uint64) bool { return x <= y }},
		{"ge_s", 0x4E, func(x, y int64, _, _ uint64) bool { return x >= y }},
		{"ge_u", 0x4F, func(_, _ int64, x, y uint64) bool { return x >= y }},
	}
	typeOf := map[int]max.ValType{32: max.ValTypeI32, 64: max.ValTypeI64}
	trunc := func(w int, x uint64) uint64 {
		if w == 32 {
			return uint64(uint32(x))
		}
		return x
	}
	signed := func(w int, x uint64) int64 {
		if w == 32 {
			return int64(int32(x))
		}
		return int64(x)
	}
	konst := func(w int, v int64) []byte {
		if w == 32 {
			return append([]byte{0x41}, sleb128(v)...)
		}
		return append([]byte{0x42}, sleb128(v)...)
	}

	// The parameters: x and y are compared; a and b are chosen between.
	const x, y, a, b = 0, 1, 2, 3
	// An operand is a parameter or a constant.
	type operand struct {
		param int // -1: val
		val   int64
	}
	p := func(i int) operand { return operand{param: i} }
	c := func(v int64) operand { return operand{-1, v} }
	type testCase struct {
		name string
		eval func(args []uint64) uint64
	}

	for _, cw := range []int{32, 64} { // the width of the comparison
		for _, w := range []int{32, 64} { // and of the values
			sig := max.FuncType{Params: []max.ValType{typeOf[cw], typeOf[cw], typeOf[w], typeOf[w]}, Results: []max.ValType{typeOf[w]}}
			var cases []testCase
			var funcs []struct {
				name    string
				typeIdx uint32
				body    []byte
			}
			add := func(name string, body []byte, eval func(args []uint64) uint64) {
				cases = append(cases, testCase{name, eval})
				funcs = append(funcs, struct {
					name    string
					typeIdx uint32
					body    []byte
				}{name, 0, append(body, 0x0B)})
			}
			get := func(o operand, w int) []byte {
				if o.param >= 0 {
					return []byte{0x20, byte(o.param)}
				}
				return konst(w, o.val)
			}
			value := func(o operand, w int, args []uint64) uint64 {
				if o.param >= 0 {
					return args[o.param]
				}
				return trunc(w, uint64(o.val))
			}

			for _, cond := range conditions {
				opcode := cond.opcode
				if cw == 64 {
					opcode += 0x0B
				}
				for _, rhs := range []operand{p(y), c(0), c(-7), c(math.MaxInt32)} {
					for _, vals := range [][2]operand{{p(a), p(b)}, {p(b), p(a)}, {p(a), p(a)}, {c(0), p(b)}, {p(a), c(0)}, {c(1), c(0)}, {c(-3), c(1 << 30)}} {
						code := append(get(vals[0], w), get(vals[1], w)...)
						code = append(append(append(code, 0x20, x), get(rhs, cw)...), opcode, 0x1B)
						eval := func(args []uint64) uint64 {
							l, r := args[x], value(rhs, cw, args)
							if cond.holds(signed(cw, l), signed(cw, r), l, r) {
								return value(vals[0], w, args)
							}
							return value(vals[1], w, args)
						}
						name := fmt.Sprintf("%s %v %v", cond.name, rhs, vals)
						add(name, code, eval)
						// The result replaces a value, which the function returns with the other.
						xor := byte(0x73)
						if w == 64 {
							xor = 0x85
						}
						for _, into := range []byte{a, b} {
							other := a + b - into
							body := append(append([]byte(nil), code...), 0x21, into, 0x20, into, 0x20, other, xor)
							add(fmt.Sprintf("%s into %d", name, into), body,
								func(args []uint64) uint64 { return eval(args) ^ args[other] })
						}
						if cw == w { // or what was compared
							body := append(append([]byte(nil), code...), 0x21, x, 0x20, x, 0x20, y, xor)
							add(name+" into x", body, func(args []uint64) uint64 { return eval(args) ^ args[y] })
						}
					}
				}
			}
			// A condition that is no comparison, and values that are.
			if cw == 32 {
				add("x", []byte{0x20, a, 0x20, b, 0x20, x, 0x1B}, func(args []uint64) uint64 {
					if args[x] != 0 {
						return args[a]
					}
					return args[b]
				})
			}
			if cw == 32 && w == 32 {
				add("comparisons", []byte{0x20, a, 0x20, b, 0x48, 0x20, a, 0x20, b, 0x4B, 0x20, x, 0x20, y, 0x49, 0x1B}, func(args []uint64) uint64 {
					holds := args[a] > args[b]
					if args[x] < args[y] {
						holds = int32(args[a]) < int32(args[b])
					}
					if holds {
						return 1
					}
					return 0
				})
			}

			wasm := buildModule([]max.FuncType{sig}, funcs)
			r := rand.New(rand.NewPCG(11, uint64(cw+w)))
			edge := []uint64{0, 1, uint64(math.MaxUint64 - 6), math.MaxInt32, 1 << 31, math.MaxUint32, 1 << 32, 1 << 63, math.MaxInt64, math.MaxUint64}
			var args [][]uint64
			for i := range 40 {
				v := make([]uint64, 4)
				for j := range v {
					v[j] = r.Uint64() >> r.IntN(64)
					if r.IntN(2) == 0 {
						v[j] = edge[r.IntN(len(edge))]
					}
				}
				if i%4 == 0 {
					v[y] = v[x]
				}
				args = append(args, []uint64{trunc(cw, v[x]), trunc(cw, v[y]), trunc(w, v[a]), trunc(w, v[b])})
			}
			for _, mode := range []struct {
				name string
				set  func(*max.Config)
			}{
				{"default", func(*max.Config) {}},
				{"no registers", func(c *max.Config) { c.DisableRegAlloc = true }},
				{"branches", func(c *max.Config) { c.DisableCondMoves = true }},
				{"branches, no registers", func(c *max.Config) { c.DisableCondMoves, c.DisableRegAlloc = true, true }},
			} {
				t.Run(fmt.Sprintf("i%d by i%d/%s", w, cw, mode.name), func(t *testing.T) {
					cfg := max.DefaultConfig()
					mode.set(&cfg)
					eng, err := max.NewEngineWithConfig(cfg)
					if err != nil {
						t.Fatal(err)
					}
					defer eng.Close()
					mod, err := eng.Compile(wasm)
					if err != nil {
						t.Fatal(err)
					}
					inst, err := mod.Instantiate()
					if err != nil {
						t.Fatal(err)
					}
					defer inst.Close()
					for _, tc := range cases {
						f := inst.Func(tc.name)
						for _, v := range args {
							if got, err := f.Call(v...); err != nil || got != trunc(w, tc.eval(v)) {
								t.Errorf("%s of %#x: got %#x, %v; want %#x", tc.name, v, got, err, trunc(w, tc.eval(v)))
								break
							}
						}
					}
				})
			}
		}
	}
}

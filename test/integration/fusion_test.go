package integration_test

import (
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"testing"

	"github.com/hxkhan/max"
)

// The backends emit some pairs of instructions as one (see regalloc.FindPairs): a shift or
// a multiplication and the operation that reads its result, and an and with the branch or
// comparison on whether it is zero. This runs every such pair, in both orders of the
// second operation's operands, at both widths, with constants and with variables, against
// Go's arithmetic, and again with the first result still needed afterwards, when the pair
// must not be fused.
func TestFusedPairs(t *testing.T) {
	type op struct {
		name   string
		opcode byte // the i32 one
		eval   func(w int, x, y uint64) uint64
	}
	signed := func(w int, x uint64) int64 {
		if w == 32 {
			return int64(int32(x))
		}
		return int64(x)
	}
	trunc := func(w int, x uint64) uint64 {
		if w == 32 {
			return uint64(uint32(x))
		}
		return x
	}
	count := func(w int, y uint64) uint { return uint(y) & uint(w-1) }
	shl := op{"shl", 0x74, func(w int, x, y uint64) uint64 { return x << count(w, y) }}
	shrS := op{"shr_s", 0x75, func(w int, x, y uint64) uint64 { return uint64(signed(w, x) >> count(w, y)) }}
	shrU := op{"shr_u", 0x76, func(w int, x, y uint64) uint64 { return x >> count(w, y) }}
	rotl := op{"rotl", 0x77, func(w int, x, y uint64) uint64 {
		if w == 32 {
			return uint64(bits.RotateLeft32(uint32(x), int(count(w, y))))
		}
		return bits.RotateLeft64(x, int(count(w, y)))
	}}
	rotr := op{"rotr", 0x78, func(w int, x, y uint64) uint64 {
		if w == 32 {
			return uint64(bits.RotateLeft32(uint32(x), -int(count(w, y))))
		}
		return bits.RotateLeft64(x, -int(count(w, y)))
	}}
	add := op{"add", 0x6A, func(_ int, x, y uint64) uint64 { return x + y }}
	sub := op{"sub", 0x6B, func(_ int, x, y uint64) uint64 { return x - y }}
	mul := op{"mul", 0x6C, func(_ int, x, y uint64) uint64 { return x * y }}
	and := op{"and", 0x71, func(_ int, x, y uint64) uint64 { return x & y }}
	or := op{"or", 0x72, func(_ int, x, y uint64) uint64 { return x | y }}
	xor := op{"xor", 0x73, func(_ int, x, y uint64) uint64 { return x ^ y }}
	opcode := func(w int, o op) byte {
		if w == 64 {
			return o.opcode + 0x12
		}
		return o.opcode
	}

	shifts := []int64{0, 1, 2, 3, 4, 7, 8, 16, 31}
	masks := []int64{1, 2, 4, 0x40, 0x80, 0xFF, 0x100, 0x8000, 0xFF00, 0x12345, 0x7FFFFFFF, math.MinInt32, -2, -1, 0}
	wide := []int64{1 << 32, 1 << 40, math.MinInt64, 0xFFFFFFFF, 0x80000000, 0x1234567890, -1 << 33}

	type testCase struct {
		name string
		eval func(a, b, c uint64) uint64
	}
	for _, w := range []int{32, 64} {
		typ, konst := max.ValTypeI32, byte(0x41)
		if w == 64 {
			typ, konst = max.ValTypeI64, 0x42
		}
		// Parameters a, b, c, and one to keep the first result in.
		sig := max.FuncType{Params: []max.ValType{typ, typ, typ, typ}, Results: []max.ValType{typ}}
		const a, b, c, kept = 0, 1, 2, 3
		get := func(i byte) []byte { return []byte{0x20, i} }
		var cases []testCase
		var funcs []struct {
			name    string
			typeIdx uint32
			body    []byte
		}
		addCase := func(name string, body []byte, eval func(a, b, c uint64) uint64) {
			name = fmt.Sprintf("i%d.%s", w, name)
			cases = append(cases, testCase{name, eval})
			funcs = append(funcs, struct {
				name    string
				typeIdx uint32
				body    []byte
			}{name, 0, append(body, 0x0B)})
		}
		cat := func(parts ...[]byte) (out []byte) {
			for _, p := range parts {
				out = append(out, p...)
			}
			return out
		}

		// with calls f with the code and the value of each second operand of the first op.
		with := func(ks []int64, f func(name string, code []byte, val func(b uint64) uint64)) {
			f("b", get(b), func(b uint64) uint64 { return b })
			for _, k := range ks {
				f(fmt.Sprint(k), append([]byte{konst}, sleb128(k)...), func(uint64) uint64 { return trunc(w, uint64(k)) })
			}
		}

		for _, first := range []op{shl, shrS, shrU, rotl, rotr, mul} {
			ks := shifts
			if first.name == "mul" {
				ks = []int64{0, 1, 3, 24, 100, -5}
			}
			if w == 64 {
				ks = append(ks[:len(ks):len(ks)], 33, 63)
			}
			for _, second := range []op{add, sub, and, or, xor} {
				with(ks, func(k string, kCode []byte, val func(uint64) uint64) {
					one := cat(get(a), kCode, []byte{opcode(w, first)})
					two := []byte{opcode(w, second)}
					v := func(x, y uint64) uint64 { return trunc(w, first.eval(w, x, val(y))) }
					addCase(fmt.Sprintf("%s(%s(a,%s),c)", second.name, first.name, k), cat(one, get(c), two),
						func(a, b, c uint64) uint64 { return second.eval(w, v(a, b), c) })
					addCase(fmt.Sprintf("%s(c,%s(a,%s))", second.name, first.name, k), cat(get(c), one, two),
						func(a, b, c uint64) uint64 { return second.eval(w, c, v(a, b)) })
					addCase(fmt.Sprintf("%s(c,%s(a,%s)) kept", second.name, first.name, k),
						cat(get(c), one, []byte{0x22, kept}, two, get(kept), []byte{opcode(w, xor)}),
						func(a, b, c uint64) uint64 { return second.eval(w, c, v(a, b)) ^ v(a, b) })
				})
				// A field of a word.
				if first.name == "shr_u" && second.name == "and" {
					for _, k := range shifts {
						for _, m := range []int64{1, 0xF, 0xFF, 0xFFFF, 0x7FFFFFFF, 6} {
							addCase(fmt.Sprintf("and(shr_u(a,%d),%d)", k, m),
								cat(get(a), []byte{konst}, sleb128(k), []byte{opcode(w, first), konst}, sleb128(m), []byte{opcode(w, and)}),
								func(a, _, _ uint64) uint64 { return a >> k & uint64(m) })
						}
					}
				}
			}
		}

		eqz, ne, extend := byte(0x45), byte(0x47), []byte(nil)
		if w == 64 {
			eqz, ne, extend = 0x50, 0x52, []byte{0xAD} // i64.extend_i32_u
		}
		if w == 64 {
			masks = append(masks, wide...)
		}
		notZero := []byte{konst, 0, ne}
		flag := func(cond bool) uint64 {
			if cond {
				return 1
			}
			return 0
		}
		pick := func(cond bool, x, y uint64) uint64 {
			if cond {
				return x
			}
			return y
		}
		// if (result t) b else c end
		ifElse := cat([]byte{0x04, byte(typ)}, get(b), []byte{0x05}, get(c), []byte{0x0B})
		with(masks, func(k string, kCode []byte, val func(uint64) uint64) {
			test := cat(get(a), kCode, []byte{opcode(w, and)})
			v := func(x, y uint64) uint64 { return x & val(y) }
			addCase("if (a&"+k+")!=0", cat(test, notZero, ifElse),
				func(a, b, c uint64) uint64 { return pick(v(a, b) != 0, b, c) })
			addCase("if (a&"+k+")==0", cat(test, []byte{eqz}, ifElse),
				func(a, b, c uint64) uint64 { return pick(v(a, b) == 0, b, c) })
			addCase("(a&"+k+")!=0", cat(test, notZero, extend),
				func(a, b, _ uint64) uint64 { return flag(v(a, b) != 0) })
			addCase("(a&"+k+")==0", cat(test, []byte{eqz}, extend),
				func(a, b, _ uint64) uint64 { return flag(v(a, b) == 0) })
			addCase("select (a&"+k+")", cat(get(b), get(c), test, notZero, []byte{0x1B}),
				func(a, b, c uint64) uint64 { return pick(v(a, b) != 0, b, c) })
			addCase("if (a&"+k+")!=0 kept", cat(test, []byte{0x22, kept}, notZero, ifElse, get(kept), []byte{opcode(w, xor)}),
				func(a, b, c uint64) uint64 { return pick(v(a, b) != 0, b, c) ^ v(a, b) })
		})

		wasm := buildModule([]max.FuncType{sig}, funcs)
		r := rand.New(rand.NewPCG(7, uint64(w)))
		edge := []uint64{0, 1, 2, 0x80, 0xFF, 0x100, 0x7FFFFFFF, 0x80000000, 0xFFFFFFFF, 1 << 32, 1 << 40, 1 << 63, math.MaxUint64}
		args := make([][3]uint64, 0, 60)
		for range cap(args) {
			var x [3]uint64
			for i := range x {
				x[i] = r.Uint64() >> r.IntN(64)
				if r.IntN(3) == 0 {
					x[i] = edge[r.IntN(len(edge))]
				}
				x[i] = trunc(w, x[i])
			}
			args = append(args, x)
		}
		for _, mode := range []struct {
			name string
			set  func(*max.Config)
		}{
			{"default", func(*max.Config) {}},
			{"no registers", func(c *max.Config) { c.DisableRegAlloc = true }},
			{"no fusion", func(c *max.Config) { c.DisableSIBFusion = true }},
		} {
			t.Run(fmt.Sprintf("i%d/%s", w, mode.name), func(t *testing.T) {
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
					for _, x := range args {
						want := trunc(w, tc.eval(x[0], x[1], x[2]))
						got, err := f.Call(x[0], x[1], x[2], 0)
						if err != nil || got != want {
							t.Errorf("%s with a=%#x b=%#x c=%#x: got %#x, %v; want %#x", tc.name, x[0], x[1], x[2], got, err, want)
							break
						}
					}
				}
			})
		}
	}
}

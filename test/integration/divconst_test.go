package integration_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/hxkhan/max"
)

// Division by a constant compiles to a multiply by a magic number and shifts (see
// internal/compiler/divmagic). Every operation, width and shape of divisor is
// run against Go's division on edge cases and random values.

func TestDivisionByConstant(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	r := rand.New(rand.NewPCG(3, 4))
	xs := []int64{0, 1, -1, 2, -2, 3, -3, 7, -7, 100, -100, 12345, -12345,
		math.MaxInt32, math.MinInt32, math.MinInt32 + 1, math.MaxUint32, math.MaxUint32 - 1,
		math.MaxInt64, math.MinInt64, math.MinInt64 + 1}
	for range 300 {
		xs = append(xs, r.Int64(), int64(r.Int32()), r.Int64N(1000)-500)
	}
	// Divisors: powers of two, small odd and even, 32-bit boundaries, large and negative.
	ds := []int64{2, 4, 8, 1 << 20, 1 << 31, 1 << 40, 3, 5, 6, 7, 9, 10, 12, 25, 40, 100, 641, 1000,
		math.MaxInt32, math.MaxInt32 + 1, math.MaxUint32, math.MaxUint32 + 2, 1<<40 + 3, math.MaxInt64,
		-2, -4, -8, -3, -5, -7, -10, -100, -1000, math.MinInt32, math.MinInt32 + 1, -(1 << 40), math.MinInt64 + 1}

	type op struct {
		name   string
		opcode byte
		is64   bool
		signed bool
		rem    bool
	}
	ops := []op{
		{"i32.div_s", 0x6D, false, true, false}, {"i32.div_u", 0x6E, false, false, false},
		{"i32.rem_s", 0x6F, false, true, true}, {"i32.rem_u", 0x70, false, false, true},
		{"i64.div_s", 0x7F, true, true, false}, {"i64.div_u", 0x80, true, false, false},
		{"i64.rem_s", 0x81, true, true, true}, {"i64.rem_u", 0x82, true, false, true},
	}
	for _, o := range ops {
		for _, d := range ds {
			if !o.is64 && (d > math.MaxUint32 || d < math.MinInt32) {
				continue
			}
			// (func (param x) (result) local.get 0; const d; op)
			body := []byte{0x20, 0x00}
			var sig max.FuncType
			if o.is64 {
				sig = max.FuncType{Params: []max.ValType{max.ValTypeI64}, Results: []max.ValType{max.ValTypeI64}}
				body = append(body, 0x42)
				body = append(body, sleb128(d)...)
			} else {
				sig = max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}}
				body = append(body, 0x41)
				body = append(body, sleb128(int64(int32(d)))...)
			}
			body = append(body, o.opcode)
			mod, err := eng.Compile(buildWasmBinary("f", sig, body))
			if err != nil {
				t.Fatalf("%s by %d: %v", o.name, d, err)
			}
			inst, err := mod.Instantiate()
			if err != nil {
				t.Fatal(err)
			}
			f := inst.Func("f")
			for _, x := range xs {
				var want uint64
				var trap bool
				switch {
				case o.is64 && o.signed:
					if d == -1 && x == math.MinInt64 {
						trap = !o.rem
						want = 0
					} else if o.rem {
						want = uint64(x % d)
					} else {
						want = uint64(x / d)
					}
				case o.is64:
					ux, ud := uint64(x), uint64(d)
					if o.rem {
						want = ux % ud
					} else {
						want = ux / ud
					}
				case o.signed:
					x32, d32 := int32(x), int32(d)
					if d32 == -1 && x32 == math.MinInt32 {
						trap = !o.rem
					} else if o.rem {
						want = uint64(uint32(x32 % d32))
					} else {
						want = uint64(uint32(x32 / d32))
					}
				default:
					ux, ud := uint32(x), uint32(d)
					if o.rem {
						want = uint64(ux % ud)
					} else {
						want = uint64(ux / ud)
					}
				}
				arg := uint64(x)
				if !o.is64 {
					arg = uint64(uint32(x))
				}
				got, err := f.Call1(arg)
				if trap {
					if err == nil {
						t.Errorf("%s %d by %d: got %d, want a trap", o.name, x, d, got)
					}
					continue
				}
				if err != nil || got != want {
					t.Errorf("%s %d by %d = %d, %v; want %d", o.name, x, d, got, err, want)
				}
			}
			inst.Close()
			mod.Close()
		}
	}
}

func sleb128(v int64) []byte {
	var out []byte
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if (v == 0 && b&0x40 == 0) || (v == -1 && b&0x40 != 0) {
			return append(out, b)
		}
		out = append(out, b|0x80)
	}
}

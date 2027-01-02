package integration_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

// Bounds checks as compilers of languages with signed indexes write them: two signed
// comparisons of an index, and a trap if it is outside.
func TestRangeChecks(t *testing.T) {
	type function = struct {
		name    string
		typeIdx uint32
		body    []byte
	}
	for _, w := range []int{32, 64} {
		typ, konst, ltS, geS := max.ValTypeI32, byte(0x41), byte(0x48), byte(0x4E)
		if w == 64 {
			typ, konst, ltS, geS = max.ValTypeI64, 0x42, 0x53, 0x59
		}
		sig := max.FuncType{Params: []max.ValType{typ, typ}, Results: []max.ValType{max.ValTypeI32}}
		// outside: x < 0 || x >= 5, and inside: x >= 0 && x < 5
		outside := func(x byte) []byte { return []byte{0x20, x, konst, 0, ltS, 0x20, x, konst, 5, geS, 0x72} }
		inside := func(x byte) []byte { return []byte{0x20, x, konst, 0, geS, 0x20, x, konst, 5, ltS, 0x71} }
		check := func(x byte) []byte { return append(outside(x), 0x04, 0x40, 0x00, 0x0B) } // if, unreachable, end
		cat := func(parts ...[]byte) (out []byte) {
			for _, p := range parts {
				out = append(out, p...)
			}
			return out
		}
		wasm := buildModule([]max.FuncType{sig}, []function{
			{"outside", 0, append(outside(0), 0x0B)},
			{"inside", 0, append(inside(0), 0x0B)},
			{"checks", 0, cat(check(0), check(1), check(0), []byte{0x41, 7, 0x0B})},
			// The index is replaced while the condition that read it is on the stack.
			{"replaced", 0, cat(outside(0), []byte{0x20, 1, 0x21, 0}, inside(0), []byte{0x41, 1, 0x74, 0x72, 0x0B})},
		})

		for _, mode := range []struct {
			name string
			cfg  max.Config
		}{{"default", max.DefaultConfig()}, {"no optimizations", max.NoOptConfig()}} {
			t.Run(fmt.Sprintf("i%d/%s", w, mode.name), func(t *testing.T) {
				eng, err := max.NewEngineWithConfig(mode.cfg)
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

				values := []int64{math.MinInt32, -1, 0, 4, 5, math.MaxInt32}
				arg := func(v int64) uint64 { return uint64(uint32(v)) }
				if w == 64 {
					values = append(values, math.MinInt64, math.MaxInt64, 1<<32, 1<<32+4)
					arg = func(v int64) uint64 { return uint64(v) }
				}
				in := func(v int64) bool { return v >= 0 && v < 5 }
				bit := func(b bool) uint64 {
					if b {
						return 1
					}
					return 0
				}
				for _, x := range values {
					for _, y := range values {
						for name, want := range map[string]uint64{
							"outside":  bit(!in(x)),
							"inside":   bit(in(x)),
							"replaced": bit(!in(x)) | bit(in(y))<<1,
						} {
							if got, err := inst.Func(name).Call(arg(x), arg(y)); err != nil || got != want {
								t.Errorf("%s(%d, %d) = %d, %v; want %d", name, x, y, got, err, want)
							}
						}
						got, err := inst.Func("checks").Call(arg(x), arg(y))
						if in(x) && in(y) {
							if err != nil || got != 7 {
								t.Errorf("checks(%d, %d) = %d, %v; want 7", x, y, got, err)
							}
						} else if err == nil || !strings.Contains(err.Error(), "unreachable") {
							t.Errorf("checks(%d, %d) = %d, %v; want a trap", x, y, got, err)
						}
					}
				}
			})
		}
	}
}

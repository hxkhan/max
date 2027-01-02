package irgen_test

import (
	"testing"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/wasm"
)

// recursiveModule returns the IR of a module of n copies of (func (param i64) (result
// i64)) with the given body, in which a call of function 0x7F calls the copy itself.
func recursiveModule(t *testing.T, n int, body []byte) *ir.Module {
	t.Helper()
	uleb := func(b []byte, v int) []byte {
		for ; v >= 0x80; v >>= 7 {
			b = append(b, byte(v)|0x80)
		}
		return append(b, byte(v))
	}
	section := func(b []byte, id byte, content []byte) []byte {
		return append(uleb(append(b, id), len(content)), content...)
	}
	funcs, code := uleb(nil, n), uleb(nil, n)
	for i := range n {
		funcs = append(funcs, 0)
		f := []byte{0} // no locals
		for j := 0; j < len(body); j++ {
			f = append(f, body[j])
			if body[j] == 0x10 {
				f = uleb(f, i)
				j++
			}
		}
		code = append(uleb(code, len(f)), f...)
	}
	bin := []byte{0, 'a', 's', 'm', 1, 0, 0, 0}
	bin = section(bin, 1, []byte{1, 0x60, 1, 0x7E, 1, 0x7E})
	bin = section(bin, 3, funcs)
	bin = section(bin, 10, code)

	mod, err := wasm.DecodeModule(bin, "recursive")
	if err != nil {
		t.Fatal(err)
	}
	var st ir.State
	st.Init()
	m, err := irgen.GenerateModule(&st, mod, irgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func countCalls(code []ir.Inst) (n int) {
	for _, inst := range code {
		if inst.Kind == ir.InstCallStatic {
			n++
		}
	}
	return n
}

// if (n < 2) return n; then the given number of calls of itself with n-1, added up.
func recursiveBody(calls int) []byte {
	body := []byte{0x20, 0, 0x42, 2, 0x53, 0x04, 0x40, 0x20, 0, 0x0F, 0x0B}
	for i := range calls {
		body = append(body, 0x20, 0, 0x42, 1, 0x7D, 0x10, 0x7F)
		if i > 0 {
			body = append(body, 0x7C)
		}
	}
	return append(body, 0x0B)
}

// Every level of unrolling multiplies a function's calls of itself. The depth limit ends
// it for one or two calls, and the size limit sooner for more.
func TestRecursionUnrolled(t *testing.T) {
	for calls, want := range map[int]int{1: 1, 2: 16, 3: 27, 4: 16} {
		f := recursiveModule(t, 1, recursiveBody(calls)).Funcs[0]
		if got := countCalls(f.Code); got != want {
			t.Errorf("%d calls: %d after unrolling, want %d", calls, got, want)
		}
		if len(f.Code) > irgen.MaxRecursiveInstructions {
			t.Errorf("%d calls: %d instructions", calls, len(f.Code))
		}
	}
}

// A module made of recursive functions is not unrolled without bound.
func TestRecursionGrowthLimited(t *testing.T) {
	const n = 3000
	m := recursiveModule(t, n, recursiveBody(2))
	size, unrolled := 0, 0
	for i := range m.Funcs {
		size += len(m.Funcs[i].Code)
		if countCalls(m.Funcs[i].Code) > 2 {
			unrolled++
		}
	}
	plain := len(m.Funcs[n-1].Code)
	if countCalls(m.Funcs[n-1].Code) != 2 || unrolled == 0 {
		t.Errorf("%d of %d functions unrolled", unrolled, n)
	}
	if max := n*plain + irgen.MaxRecursiveGrowth; size > max {
		t.Errorf("%d instructions, want at most %d", size, max)
	}
}

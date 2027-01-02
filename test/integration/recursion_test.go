package integration_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/testcfg"
)

// Recursive functions small enough to be unrolled, against the same functions in Go:
// one to four calls of themselves, calls in the arguments of calls, a store before and
// after a call, and a local that must start at zero in every copy.
func TestRecursion(t *testing.T) {
	i64, i64x2, i64x3 := []max.ValType{max.ValTypeI64}, []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64, max.ValTypeI64, max.ValTypeI64}
	types := []max.FuncType{{Params: i64, Results: i64}, {Params: i64x2, Results: i64}, {Params: i64x3, Results: i64}}
	type fn = struct {
		name    string
		typeIdx uint32
		body    []byte
	}
	code := func(parts ...any) (b []byte) {
		for _, p := range parts {
			switch p := p.(type) {
			case int:
				b = append(b, byte(p))
			case []byte:
				b = append(b, p...)
			}
		}
		return append(b, 0x0B)
	}
	get := func(i int) []byte { return []byte{0x20, byte(i)} }
	num := func(n int) []byte { return []byte{0x42, byte(n) & 0x7F} } // -64 to 63
	call := func(i int) []byte { return []byte{0x10, byte(i)} }
	dec := func(i int) []byte { return []byte{0x20, byte(i), 0x42, 1, 0x7D} }
	const add, sub, mul, lts, eqz, ifv, end, ret = 0x7C, 0x7D, 0x7E, 0x53, 0x50, 0x04, 0x0B, 0x0F
	funcs := []fn{
		{"fac", 0, code(get(0), num(2), lts, ifv, 0x40, num(1), ret, end, get(0), dec(0), call(0), mul)},
		{"fib", 0, code(get(0), num(2), lts, ifv, 0x40, get(0), ret, end, dec(0), call(1), get(0), num(2), sub, call(1), add)},
		{"ack", 1, code(get(0), eqz, ifv, 0x40, get(1), num(1), add, ret, end,
			get(1), eqz, ifv, 0x40, dec(0), num(1), call(2), ret, end,
			dec(0), get(0), dec(1), call(2), call(2))},
		{"tak", 2, code(get(1), get(0), lts, 0x45, ifv, 0x40, get(2), ret, end,
			dec(0), get(1), get(2), call(3), dec(1), get(2), get(0), call(3), dec(2), get(0), get(1), call(3), call(3))},
		{"forever", 0, code(get(0), num(1), add, call(4), num(1), add)},
	}
	bin := buildModule(types, funcs)

	var fac, fib func(n int64) int64
	var ack func(m, n int64) int64
	var tak func(x, y, z int64) int64
	fac = func(n int64) int64 {
		if n < 2 {
			return 1
		}
		return n * fac(n-1)
	}
	fib = func(n int64) int64 {
		if n < 2 {
			return n
		}
		return fib(n-1) + fib(n-2)
	}
	ack = func(m, n int64) int64 {
		switch {
		case m == 0:
			return n + 1
		case n == 0:
			return ack(m-1, 1)
		}
		return ack(m-1, ack(m, n-1))
	}
	tak = func(x, y, z int64) int64 {
		if y >= x {
			return z
		}
		return tak(tak(x-1, y, z), tak(y-1, z, x), tak(z-1, x, y))
	}

	for _, c := range testcfg.Matrix() {
		t.Run(c.Name, func(t *testing.T) {
			eng, err := max.NewEngineWithConfig(c.Cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer eng.Close()
			inst, err := eng.Instantiate(bin)
			if err != nil {
				t.Fatal(err)
			}
			check := func(name string, want int64, args ...int64) {
				t.Helper()
				a := make([]uint64, len(args))
				for i, v := range args {
					a[i] = uint64(v)
				}
				got, err := inst.Func(name).Call(a...)
				if err != nil || int64(got) != want {
					t.Errorf("%s(%s) = %d, %v, want %d", name, fmt.Sprint(args), int64(got), err, want)
				}
			}
			for n := int64(-3); n < 18; n++ {
				check("fac", fac(n), n)
				check("fib", fib(n), n)
			}
			check("fac", fac(5000), 5000)
			for m := int64(0); m < 4; m++ {
				for n := int64(0); n < 5; n++ {
					check("ack", ack(m, n), m, n)
				}
			}
			for x := int64(0); x < 9; x++ {
				check("tak", tak(x, 4, x/2), x, 4, x/2)
			}
			var trap *max.TrapError
			if _, err := inst.Func("forever").Call(0); !errors.As(err, &trap) || trap.Code != max.TrapCodeStackOverflow {
				t.Errorf("endless recursion: %v, want a stack overflow", err)
			}
			check("fib", fib(15), 15)
		})
	}
}

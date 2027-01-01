package integration_test

import (
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

// Imported functions with several results: host functions and another instance's
// functions, called directly, as tail calls, through the importer's table and through
// the exporter's.
func TestMultiResultImports(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("../testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	i32, i64, f32, f64 := max.ValTypeI32, max.ValTypeI64, max.ValTypeF32, max.ValTypeF64
	errZero := errors.New("division by zero")
	var b *max.Instance
	eng.NewHostModule("host").
		ExportFuncN("divmod", []max.ValType{i64, i64}, []max.ValType{i64, i64}, func(c *max.Caller, args, res []uint64) {
			if args[1] == 0 {
				c.Trap(errZero)
				return
			}
			res[0], res[1] = args[0]/args[1], args[0]%args[1]
		}).
		ExportFuncN("three", []max.ValType{i32}, []max.ValType{f32, i64, f64}, func(c *max.Caller, args, res []uint64) {
			n := int32(args[0])
			res[0] = uint64(math.Float32bits(float32(n) + 0.25))
			res[1] = uint64(int64(n) * -7)
			res[2] = math.Float64bits(float64(n) * 1.5)
		}).
		// walk calls back into the instance, which calls walk again: the frames of
		// the calls it is serving move when the stack grows under them.
		ExportFuncN("walk", []max.ValType{i32}, []max.ValType{i32, i64}, func(c *max.Caller, args, res []uint64) {
			out, err := b.Func("rec").CallMulti(args[0] - 1)
			if err != nil {
				c.Trap(err)
				return
			}
			// A second call, after the first may have moved the stack, has to find
			// its place above the frames this function was called from.
			if zero, err := b.Func("rec").CallMulti(0); err != nil || zero[0] != 0 || zero[1] != 0 {
				c.Trap(errors.New("the second call back went wrong"))
				return
			}
			res[0], res[1] = out[0], out[1]
		}).
		// A function exported the old way returns its first result; the rest are zero.
		ExportFunc("eight", slices.Repeat([]max.ValType{i32}, 8), []max.ValType{i32, i32}, func(c *max.Caller, args []uint64) uint64 {
			var sum uint64
			for _, a := range args {
				sum += a
			}
			return sum
		})

	a, err := eng.InstantiateNamed(read("multi_import_a.wasm"), "a")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err = eng.InstantiateNamed(read("multi_import_b.wasm"), "b")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	check := func(name string, want []uint64, args ...uint64) {
		t.Helper()
		got, err := b.Func(name).CallMulti(args...)
		if err != nil {
			t.Errorf("%s%v: %v", name, args, err)
		} else if !slices.Equal(got, want) {
			t.Errorf("%s%v = %#x, want %#x", name, args, got, want)
		}
	}
	traps := func(want, name string, args ...uint64) {
		t.Helper()
		if _, err := b.Func(name).CallMulti(args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s%v: %v; want an error with %q", name, args, err, want)
		}
	}
	neg := func(v int64) uint64 { return uint64(v) }

	for range 3 { // again after traps, and after the stack has grown
		check("divmod", []uint64{17*1000 + 5}, 107, 6)
		check("divmod_pair", []uint64{17, 5}, 107, 6)
		check("divmod_tail", []uint64{17, 5}, 107, 6)
		traps("division by zero", "divmod_pair", 1, 0)
		traps("division by zero", "divmod_tail", 1, 0)
		check("three", []uint64{uint64(math.Float32bits(4.25)), neg(-28), math.Float64bits(6)}, 4)
		check("three_sum", []uint64{math.Float64bits(4.25 - 28 + 6)}, 4)
		check("eight", []uint64{9 + 35, 0}, 9)

		check("swap", []uint64{2, 1}, 1, 2)
		check("mixed", []uint64{math.Float64bits(3), 8, 7, uint64(math.Float32bits(2.5))}, 7, math.Float64bits(2.5))
		check("nine_sum", []uint64{9*10 + 36}, 10)
		check("nine_last", []uint64{18}, 10)
		traps("unreachable", "trap", 1, 2)

		// The importer's table: a host function, another instance's function, its
		// own, and one that traps.
		check("via_own", []uint64{17, 5}, 0, 107, 6)
		check("via_own", []uint64{6, 107}, 1, 107, 6)
		check("via_own", []uint64{113, 101}, 2, 107, 6)
		traps("unreachable", "via_own", 3, 1, 2)
		traps("division by zero", "via_own", 0, 1, 0)
		// The exporter's table, whose entry belongs to the other instance.
		check("via_a", []uint64{6, 107}, 0, 107, 6)
		check("via_a_tail", []uint64{6, 107}, 0, 107, 6)

		// 2000 levels, each a host function between two frames of the instance.
		const n = 2000
		check("rec", []uint64{3 * n * (n + 1) / 2, n * (n + 1) / 2}, n)
	}

	// The importer puts a host function in the exporter's table, and calls it there.
	if _, err := b.Func("publish").Call(); err != nil {
		t.Fatal(err)
	}
	check("via_a", []uint64{17, 5}, 1, 107, 6)
	check("via_a_tail", []uint64{17, 5}, 1, 107, 6)
}

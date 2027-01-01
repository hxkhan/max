package integration_test

import (
	"os"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

// Reference types between two instances: function references handed from one to the
// other as values, kept in a table, called through, and what is left of them once the
// instance they name is closed.
func TestRefTypesAcrossInstances(t *testing.T) {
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
	a, err := eng.InstantiateNamed(read("ref_types_a.wasm"), "a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := eng.InstantiateNamed(read("ref_types_b.wasm"), "b")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	call := func(inst *max.Instance, name string, args ...uint64) uint64 {
		t.Helper()
		res, err := inst.Func(name).Call(args...)
		if err != nil {
			t.Fatalf("%s%v: %v", name, args, err)
		}
		return res
	}
	traps := func(inst *max.Instance, want, name string, args ...uint64) {
		t.Helper()
		if _, err := inst.Func(name).Call(args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s%v: %v; want a trap with %q", name, args, err, want)
		}
	}

	// A reference from a, kept by b, calls a's function on a's state.
	add, twice := call(a, "ref_add"), call(a, "ref_twice")
	if add == 0 || twice == 0 || add == twice {
		t.Fatalf("references: %#x and %#x", add, twice)
	}
	if again := call(a, "ref_add"); again != add {
		t.Errorf("a second reference to the function is %#x, the first %#x", again, add)
	}
	call(b, "keep", 0, add)
	call(b, "keep", 1, twice)
	if got := call(b, "call", 0, 5); got != 105 {
		t.Errorf("a's add through b's table = %d, want 105", got)
	}
	call(a, "set_g", 1000)
	if got := call(b, "call", 0, 5); got != 1005 {
		t.Errorf("after a's global changed = %d, want 1005", got)
	}
	if got := call(b, "call", 1, 21); got != 42 {
		t.Errorf("a's twice through b's table = %d, want 42", got)
	}
	if got := call(b, "kept", 0); got != add {
		t.Errorf("table.get gave %#x for the reference %#x that was set", got, add)
	}
	if call(b, "is_null", 0) != 0 || call(b, "is_null", 2) != 1 {
		t.Error("ref.is_null is wrong about a set or an empty entry")
	}
	traps(b, "undefined element", "call", 2, 1)

	// A value that is no reference is a null reference: it is never called.
	for _, forged := range []uint64{1, 0xdeadbeef, add + 8, ^uint64(0)} {
		call(b, "keep", 3, forged)
		if call(b, "is_null", 3) != 1 {
			t.Errorf("the forged reference %#x was kept as a reference", forged)
		}
		traps(b, "undefined element", "call", 3, 1)
	}

	// b grows the table it imports from a, and a sees and calls the new entries.
	if got := call(b, "grow_shared", twice, 3); got != 2 {
		t.Errorf("table.grow of the shared table = %d, want its old size 2", got)
	}
	if got := call(a, "shared_size"); got != 5 {
		t.Errorf("a sees the shared table at %d entries, want 5", got)
	}
	if got := call(a, "call_shared", 4, 8); got != 16 {
		t.Errorf("a's call through an entry b grew = %d, want 16", got)
	}
	if got := int32(call(b, "grow_shared", 0, 4)); got != -1 {
		t.Errorf("table.grow past the maximum = %d, want -1", got)
	}
	// b puts its own function where a calls: it runs on b.
	call(b, "init", 2, 0, 2)
	call(b, "publish", 0, 2)
	if got := int64(call(a, "call_shared", 0, 9)); got != -9 {
		t.Errorf("b's neg called from a = %d, want -9", got)
	}
	call(b, "drop")
	traps(b, "out of bounds table access", "init", 0, 0, 1)
	call(b, "init", 0, 0, 0) // nothing, from a dropped segment, is fine
	traps(b, "out of bounds table access", "kept", 4)
	if call(b, "grow_own", 2) != 4 || call(b, "own_size") != 6 || call(b, "is_null", 5) != 1 {
		t.Error("growing b's own table")
	}

	// External references are the host's values, kept as they are.
	call(b, "ext_set", 1, 0xfeedface)
	call(b, "ext_fill", 0, 77, 1)
	if call(b, "ext_get", 0) != 77 || call(b, "ext_get", 1) != 0xfeedface || call(b, "ext_get", 2) != 0 {
		t.Error("external references did not come back as they were stored")
	}
	if call(b, "ext_pick", 11, 22, 1) != 11 || call(b, "ext_pick", 11, 22, 0) != 22 {
		t.Error("select of external references")
	}
	traps(b, "out of bounds table access", "ext_set", 3, 1)

	// Reset gives b its tables back as they were.
	if err := b.Reset(); err != nil {
		t.Fatal(err)
	}
	if call(b, "own_size") != 4 || call(b, "is_null", 0) != 1 || call(b, "ext_get", 1) != 0 {
		t.Error("Reset left b's tables as they were")
	}
	call(b, "init", 0, 0, 2) // the dropped segment is back
	call(b, "keep", 0, add)
	call(b, "keep", 1, add)

	// Once a is closed its functions cannot be called, through an entry made before
	// or from a reference kept as a value.
	a.Close()
	traps(b, "undefined element", "call", 0, 1)
	call(b, "keep", 2, add)
	if call(b, "is_null", 2) != 1 {
		t.Error("a reference to a closed instance's function is not null")
	}
}

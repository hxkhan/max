package max_test

import (
	"os"
	"testing"

	"github.com/hxkhan/max"
)

// Reset must restore exactly the state instantiation creates (testdata/reset_state.wat):
// module globals laid out after the imported one, a global initialized from it, a data
// segment at an offset read from it, and table entries that call_indirect accepts.
func TestResetRestoresInstantiatedState(t *testing.T) {
	wasmBytes, err := os.ReadFile("testdata/reset_state.wasm")
	if err != nil {
		t.Fatal(err)
	}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.NewHostModule("env").ExportGlobal("base", max.ValTypeI32, false, 100)
	// A module with another signature, compiled first, so that the engine's canonical
	// type IDs differ from the module's own type indices.
	other, err := eng.Compile([]byte{0, 'a', 's', 'm', 1, 0, 0, 0, 1, 5, 1, 0x60, 1, 0x7c, 0})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Close()
	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	call := func(name string, args ...uint64) uint64 {
		t.Helper()
		v, err := inst.Func(name).Call(args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return v
	}
	check := func(when string) {
		t.Helper()
		for _, c := range []struct {
			name string
			args []uint64
			want uint64
		}{
			{"g", nil, 7},
			{"h", nil, 100},
			{"byte", []uint64{100}, 'H'},
			{"byte", []uint64{101}, 'I'},
			{"byte", []uint64{0}, 0},
			{"indirect", nil, 7},
		} {
			if got := call(c.name, c.args...); got != c.want {
				t.Errorf("%s: %s%v = %d, want %d", when, c.name, c.args, got, c.want)
			}
		}
	}

	check("after instantiation")
	call("set_g", 9)
	call("poke", 100, 'X')
	call("poke", 0, 'Y')
	if err := inst.Reset(); err != nil {
		t.Fatal(err)
	}
	check("after Reset")
}

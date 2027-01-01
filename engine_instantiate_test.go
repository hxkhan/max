package max_test

import (
	"os"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

// A module that Engine.Instantiate compiled is closed with its last instance: an
// engine that lives long does not keep the code of every instance it ever made.
func TestInstantiateClosesModuleWithLastInstance(t *testing.T) {
	wasmBytes, err := os.ReadFile("examples/math.wasm")
	if err != nil {
		t.Fatal(err)
	}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	mod := inst.Module()
	second, err := mod.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	if err := inst.Close(); err != nil {
		t.Fatal(err)
	}
	// The module lives while it has an instance, which still runs.
	if got, err := second.Func("add").Call(2, 3); err != nil || got != 5 {
		t.Fatalf("add(2, 3) on the second instance: got %d, %v", got, err)
	}
	third, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("instantiating while an instance is open: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil { // closing twice counts once
		t.Fatal(err)
	}
	if got, err := third.Func("add").Call(4, 5); err != nil || got != 9 {
		t.Fatalf("add(4, 5) on the third instance: got %d, %v", got, err)
	}
	if err := third.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := mod.Instantiate(); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("instantiating after the last instance closed: got %v, want an error saying the module is closed", err)
	}

	// A module the caller compiled is the caller's to close.
	held, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	for range 2 {
		inst, err := held.Instantiate()
		if err != nil {
			t.Fatal(err)
		}
		if err := inst.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// A host function that closes the instance calling it must be returned into: the code
// stays.
func TestInstantiateCloseInsideCall(t *testing.T) {
	// (module (import "env" "f" (func $f)) (func (export "run") (result i32) call $f i32.const 7))
	wasmBytes := []byte{
		0, 'a', 's', 'm', 1, 0, 0, 0,
		1, 8, 2, 0x60, 0, 0, 0x60, 0, 1, 0x7f,
		2, 9, 1, 3, 'e', 'n', 'v', 1, 'f', 0, 0,
		3, 2, 1, 1,
		7, 7, 1, 3, 'r', 'u', 'n', 0, 1,
		10, 8, 1, 6, 0, 0x10, 0, 0x41, 7, 0x0b,
	}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	var inst *max.Instance
	eng.NewHostModule("env").ExportFunc("f", nil, nil, func(c *max.Caller, args []uint64) uint64 {
		if err := inst.Close(); err != nil {
			t.Error(err)
		}
		return 0
	})
	inst, err = eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	run := inst.Func("run")
	if got, err := run.Call(); err != nil || got != 7 {
		t.Fatalf("run: got %d, %v", got, err)
	}
	// And the module was not closed under the call.
	if _, err := inst.Module().Instantiate(); err != nil {
		t.Errorf("the module of an instance closed inside its own call: %v", err)
	}
}

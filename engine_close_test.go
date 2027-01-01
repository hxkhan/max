package max_test

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

// Closing an engine closes the modules it compiled, whether the caller holds them,
// dropped them, or never saw them (Engine.Instantiate): their code is released.
func TestEngineCloseClosesModules(t *testing.T) {
	wasmBytes, err := os.ReadFile("testdata/reset_state.wasm")
	if err != nil {
		t.Fatal(err)
	}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	eng.NewHostModule("env").ExportGlobal("base", max.ValTypeI32, false, 100)

	held, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	closed, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if _, err := eng.Compile(wasmBytes); err != nil { // dropped
			t.Fatal(err)
		}
	}
	runtime.GC()
	inst, err := eng.Instantiate(wasmBytes) // its module is never seen
	if err != nil {
		t.Fatal(err)
	}
	if err := inst.Close(); err != nil {
		t.Fatal(err)
	}

	if err := eng.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := held.Instantiate(); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("instantiating a module of a closed engine: got %v, want an error saying it is closed", err)
	}
	// Closing again, in either order, releases nothing twice.
	if err := held.Close(); err != nil {
		t.Error(err)
	}
	if err := eng.Close(); err != nil {
		t.Error(err)
	}
}

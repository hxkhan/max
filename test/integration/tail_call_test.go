package integration_test

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/hxkhan/max"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// tailCase is a call of an exported function. A deep one recurses a million levels
// by tail calls, which fits no stack with a frame per level.
type tailCase struct {
	name string
	args []uint64
}

const tailDepth = 1_000_000

func f32bits(f float32) uint64 { return uint64(math.Float32bits(f)) }

// runTailCases makes the calls on Max and on wazero and compares result and trap.
func runTailCases(t *testing.T, inst *max.Instance, mod api.Module, cases []tailCase) {
	t.Helper()
	ctx := context.Background()
	for _, c := range cases {
		want, wantErr := mod.ExportedFunction(c.name).Call(ctx, c.args...)
		got, err := inst.Func(c.name).Call(c.args...)
		switch {
		case (err != nil) != (wantErr != nil):
			t.Errorf("%s%v: error %v; wazero's %v", c.name, c.args, err, wantErr)
		case err == nil && len(want) > 0 && got != want[0]:
			t.Errorf("%s%v = %#x; wazero %#x", c.name, c.args, got, want[0])
		}
	}
}

func tailOracle(t *testing.T) (context.Context, wazero.Runtime) {
	ctx := context.Background()
	// The interpreter: wazero's compiler makes an ordinary call of a tail call whose
	// callee takes more stack arguments than the caller, and overflows.
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	t.Cleanup(func() { rt.Close(ctx) })
	return ctx, rt
}

// Tail calls replace the caller's frame: direct ones, with arguments in registers and
// on the stack, between functions with frames of different sizes, with callee-saved
// registers in use, of a host function, and through a table another instance owns.
func TestTailCalls(t *testing.T) {
	wasmBytes, err := os.ReadFile("../testdata/tail_call.wasm")
	if err != nil {
		t.Fatal(err)
	}
	host := func(a, b uint64) uint64 { return a*31 + b }

	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if _, err := eng.InstantiateNamed(tableOwner, "A"); err != nil {
		t.Fatal(err)
	}
	eng.NewHostModule("env").ExportFunc("host", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(c *max.Caller, args []uint64) uint64 { return host(args[0], args[1]) })
	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	ctx, rt := tailOracle(t)
	if _, err := rt.NewHostModuleBuilder("env").NewFunctionBuilder().WithFunc(host).Export("host").Instantiate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.InstantiateWithConfig(ctx, tableOwner, wazero.NewModuleConfig().WithName("A")); err != nil {
		t.Fatal(err)
	}
	mod, err := rt.Instantiate(ctx, wasmBytes)
	if err != nil {
		t.Fatal(err)
	}

	wide := func(n uint64) []uint64 {
		return []uint64{n, 3, math.Float64bits(1.5), 1000, f32bits(2.25), 7, 1 << 40, math.Float64bits(-8.5), 11, 99}
	}
	runTailCases(t, inst, mod, []tailCase{
		{"sum", []uint64{0, 5}},
		{"sum", []uint64{tailDepth, 1}},
		{"even", []uint64{tailDepth}},
		{"even", []uint64{tailDepth + 1}},
		{"wide", wide(0)},
		{"wide", wide(1)},
		{"wide", wide(7)},
		{"wide", wide(tailDepth)},
		{"narrow", []uint64{0, 4}},
		{"narrow", []uint64{tailDepth, 4}},
		{"saved", []uint64{0, 9}},
		{"saved", []uint64{tailDepth / 10, 9}},
		{"outer", []uint64{3}},
		{"outer", []uint64{100000}},
		{"early", []uint64{^uint64(4), 3}},
		{"early", []uint64{50, 3}},
		{"early", []uint64{tailDepth, 3}},
		{"tf32", []uint64{f32bits(1.25)}},
		{"tf64", []uint64{math.Float64bits(-3.5)}},
		{"tvoid", []uint64{0x1234567890}},
		{"g", nil},
		{"thost", []uint64{6, 100}},
		{"ti0", nil},
		{"ti1", []uint64{100}},
		{"tibad", nil},
		{"tioob", nil},
		{"sum", []uint64{1000, 0}}, // still sound after the traps
	})
}

// Tail calls through a module's own table, a mutual recursion whose target is an
// argument, and the traps of one: an empty element and another signature.
func TestTailCallsIndirect(t *testing.T) {
	wasmBytes, err := os.ReadFile("../testdata/tail_call_table.wasm")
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
	defer inst.Close()
	ctx, rt := tailOracle(t)
	mod, err := rt.Instantiate(ctx, wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	runTailCases(t, inst, mod, []tailCase{
		{"run", []uint64{0}},
		{"run", []uint64{5}},
		{"run", []uint64{tailDepth + 1}},
		{"wrun", []uint64{0}},
		{"wrun", []uint64{9}},
		{"wrun", []uint64{tailDepth}},
		{"null", []uint64{1}},
		{"mismatch", []uint64{1}},
		{"run", []uint64{100}},
	})
}

// A tail call must return what the function returns.
func TestTailCallResultMismatch(t *testing.T) {
	// (func $a (result i64) i64.const 1) (func (export "f") (result i32) return_call $a)
	wasmBytes := []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
		1, 9, 2, 0x60, 0, 1, 0x7e, 0x60, 0, 1, 0x7f,
		3, 3, 2, 0, 1,
		7, 5, 1, 1, 'f', 0, 1,
		10, 11, 2, 4, 0, 0x42, 1, 0x0b, 4, 0, 0x12, 0, 0x0b}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if _, err := eng.Instantiate(wasmBytes); err == nil {
		t.Fatal("a tail call of a function with another result type was accepted")
	}
}

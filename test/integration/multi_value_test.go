package integration_test

import (
	"context"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hxkhan/max"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// Functions with several results and blocks with parameters, against wazero: every
// result of every call, read through CallMulti.
func TestMultiValue(t *testing.T) {
	wasmBytes, err := os.ReadFile("../testdata/multi_value.wasm")
	if err != nil {
		t.Fatal(err)
	}
	host := func(a, b uint64) uint64 { return a*31 + b }

	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	var inst *max.Instance
	env := eng.NewHostModule("env")
	env.ExportFunc("host", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(c *max.Caller, args []uint64) uint64 { return host(args[0], args[1]) })
	// back calls rot, a function with three results, from inside a call, and reads them.
	env.ExportFunc("back", []max.ValType{max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(c *max.Caller, args []uint64) uint64 {
			res, err := inst.Func("rot").CallMulti(args[0], args[0]+1, args[0]+2)
			if err != nil || len(res) != 3 {
				t.Errorf("rot from the host: %v, %v", res, err)
				return 0
			}
			return res[0]*1_000_000 + res[1]*1000 + res[2]
		})
	if inst, err = eng.Instantiate(wasmBytes); err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	defer rt.Close(ctx)
	if _, err := rt.NewHostModuleBuilder("env").
		NewFunctionBuilder().WithFunc(host).Export("host").
		NewFunctionBuilder().WithFunc(func(ctx context.Context, m api.Module, a uint64) uint64 {
		res, err := m.ExportedFunction("rot").Call(ctx, a, a+1, a+2)
		if err != nil {
			t.Errorf("wazero: rot from the host: %v", err)
			return 0
		}
		return res[0]*1_000_000 + res[1]*1000 + res[2]
	}).Export("back").Instantiate(ctx); err != nil {
		t.Fatal(err)
	}
	mod, err := rt.Instantiate(ctx, wasmBytes)
	if err != nil {
		t.Fatal(err)
	}

	f32 := func(f float32) uint64 { return uint64(math.Float32bits(f)) }
	cases := []struct {
		name string
		args []uint64
	}{
		{"five", nil},
		{"rot", []uint64{1, 2, 3}},
		{"rot3", []uint64{10, 20, 30}},
		{"wide", []uint64{12345}},
		{"digits", []uint64{0}},
		{"digits", []uint64{123456789}},
		{"across", []uint64{987}},
		{"fib", []uint64{0}},
		{"fib", []uint64{1}},
		{"fib", []uint64{90}},
		{"swap", []uint64{100, 1, 0}},
		{"swap", []uint64{100, 1, 1}},
		{"table", []uint64{0}},
		{"table", []uint64{1}},
		{"table", []uint64{7}},
		{"tail", []uint64{100}},
		{"tailsame", []uint64{7, 100}},
		{"reenter", []uint64{5}},
		{"tail", []uint64{^uint64(0)}},
	}
	for _, c := range cases {
		want, wantErr := mod.ExportedFunction(c.name).Call(ctx, c.args...)
		got, err := inst.Func(c.name).CallMulti(c.args...)
		if err != nil || wantErr != nil {
			t.Errorf("%s%v: error %v; wazero's %v", c.name, c.args, err, wantErr)
		} else if !slices.Equal(got, want) {
			t.Errorf("%s%v = %v; wazero %v", c.name, c.args, got, want)
		}
	}

	// mixed returns a result of every type, the vector among them.
	mixed := inst.Func("mixed")
	args := []uint64{41, 1 << 40, f32(1.5), math.Float64bits(2.25)}
	got, err := mixed.CallMulti(args...)
	want, wantErr := mod.ExportedFunction("mixed").Call(ctx, args...)
	if err != nil || wantErr != nil {
		t.Fatalf("mixed: %v; wazero's %v", err, wantErr)
	}
	// wazero returns a vector as two values.
	if got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[4] || got[4] != want[5] {
		t.Errorf("mixed = %#x; wazero %#x", got, want)
	}
	vec := mixed.ResultV128(2)
	for i := range 16 {
		if w := byte(args[1] >> (8 * (i % 8))); vec[i] != w {
			t.Errorf("mixed's vector = %x, byte %d should be %#x", vec, i, w)
			break
		}
	}
	if r := mixed.Result(3); r != f32(-1.5) {
		t.Errorf("mixed's fourth result = %#x, want -1.5", r)
	}
	if r := mixed.Result(9); r != 0 {
		t.Errorf("a result that does not exist = %#x", r)
	}
}

// An imported function with a vector result is refused when the module is loaded: a
// call that Go makes carries 64-bit values. (Imports with several results are in
// multi_import_test.go.)
func TestV128ImportRefused(t *testing.T) {
	// (import "env" "vec" (func (result i64 v128)))
	wasmBytes := []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
		1, 6, 1, 0x60, 0, 2, 0x7e, 0x7b,
		2, 11, 1, 3, 'e', 'n', 'v', 3, 'v', 'e', 'c', 0, 0}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.NewHostModule("env").ExportFunc("vec", nil, []max.ValType{max.ValTypeI64, max.ValTypeV128},
		func(c *max.Caller, args []uint64) uint64 { return 0 })
	_, err = eng.Instantiate(wasmBytes)
	if err == nil || !strings.Contains(err.Error(), "v128 values") {
		t.Fatalf("instantiate: %v; want a refusal that names the v128 values", err)
	}
}

package integration_test

import (
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func TestI32Comparisons(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sig2 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32, max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}
	sig1 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}

	testCases2 := []struct {
		name string
		op   wasm.Opcode
		a, b int64
		want int64
	}{
		// i32.eq
		{"eq_true", wasm.OpI32Eq, 42, 42, 1},
		{"eq_false", wasm.OpI32Eq, 42, 43, 0},

		// i32.ne
		{"ne_true", wasm.OpI32Ne, 42, 43, 1},
		{"ne_false", wasm.OpI32Ne, 42, 42, 0},

		// i32.lt_s
		{"lt_s_pos", wasm.OpI32LtS, 10, 20, 1},
		{"lt_s_neg", wasm.OpI32LtS, -10, 5, 1},
		{"lt_s_false", wasm.OpI32LtS, 20, 10, 0},

		// i32.lt_u (unsigned: -1 is 0xFFFFFFFF, which is > 5)
		{"lt_u_true", wasm.OpI32LtU, 5, 10, 1},
		{"lt_u_false", wasm.OpI32LtU, 0xFFFFFFFF, 5, 0},

		// i32.gt_s
		{"gt_s_true", wasm.OpI32GtS, 20, 10, 1},
		{"gt_s_neg", wasm.OpI32GtS, -5, -10, 1},
		{"gt_s_false", wasm.OpI32GtS, -10, -5, 0},

		// i32.gt_u
		{"gt_u_true", wasm.OpI32GtU, 0xFFFFFFFF, 5, 1},
		{"gt_u_false", wasm.OpI32GtU, 5, 0xFFFFFFFF, 0},

		// i32.le_s
		{"le_s_eq", wasm.OpI32LeS, 15, 15, 1},
		{"le_s_lt", wasm.OpI32LeS, 10, 15, 1},
		{"le_s_gt", wasm.OpI32LeS, 20, 15, 0},

		// i32.le_u
		{"le_u_eq", wasm.OpI32LeU, 15, 15, 1},
		{"le_u_lt", wasm.OpI32LeU, 5, 0xFFFFFFFF, 1},
		{"le_u_gt", wasm.OpI32LeU, 0xFFFFFFFF, 5, 0},

		// i32.ge_s
		{"ge_s_eq", wasm.OpI32GeS, 15, 15, 1},
		{"ge_s_gt", wasm.OpI32GeS, 20, 15, 1},
		{"ge_s_lt", wasm.OpI32GeS, 10, 15, 0},

		// i32.ge_u
		{"ge_u_eq", wasm.OpI32GeU, 15, 15, 1},
		{"ge_u_gt", wasm.OpI32GeU, 0xFFFFFFFF, 5, 1},
		{"ge_u_lt", wasm.OpI32GeU, 5, 0xFFFFFFFF, 0},
	}

	for _, tc := range testCases2 {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte{
				byte(wasm.OpLocalGet), 0,
				byte(wasm.OpLocalGet), 1,
				byte(tc.op),
			}
			wasmBytes := buildWasmBinary("test", sig2, body)
			inst, err := r.InstantiateNamed(wasmBytes, "test")
			if err != nil {
				t.Fatalf("Instantiate: %v", err)
			}
			fn := inst.Func("test")
			got, err := fn.Call2(max.EncodeI32(int32(tc.a)), max.EncodeI32(int32(tc.b)))
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("%s(%d, %d) = %d; want %d", tc.name, tc.a, tc.b, max.DecodeI32(got), tc.want)
			}
		})
	}

	// Test i32.eqz
	t.Run("i32.eqz_zero", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Eqz)}
		wasmBytes := buildWasmBinary("test", sig1, body)
		inst, err := r.InstantiateNamed(wasmBytes, "test")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, _ := inst.Func("test").Call1(0)
		if got != 1 {
			t.Errorf("eqz(0) = %d; want 1", got)
		}
	})

	t.Run("i32.eqz_nonzero", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Eqz)}
		wasmBytes := buildWasmBinary("test", sig1, body)
		inst, err := r.InstantiateNamed(wasmBytes, "test")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		got, _ := inst.Func("test").Call1(123)
		if got != 0 {
			t.Errorf("eqz(123) = %d; want 0", got)
		}
	})
}

func TestI64Comparisons(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sig2 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
		Results: []max.ValType{max.ValTypeI32},
	}
	sig1 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64},
		Results: []max.ValType{max.ValTypeI32},
	}

	testCases := []struct {
		name string
		op   wasm.Opcode
		a, b int64
		want int64
	}{
		{"eq_true", wasm.OpI64Eq, 0x1234567890abcdef, 0x1234567890abcdef, 1},
		{"eq_false", wasm.OpI64Eq, 0x1234567890abcdef, 0x1234567890abcdee, 0},
		{"ne_true", wasm.OpI64Ne, 100, 200, 1},
		{"lt_s_true", wasm.OpI64LtS, -1000, 1000, 1},
		{"lt_u_false", wasm.OpI64LtU, -1, 1000, 0}, // -1 is 0xFFFFFFFFFFFFFFFF
		{"gt_s_true", wasm.OpI64GtS, 5000, -5000, 1},
		{"gt_u_true", wasm.OpI64GtU, -1, 5000, 1},
		{"le_s_eq", wasm.OpI64LeS, 42, 42, 1},
		{"ge_u_true", wasm.OpI64GeU, -1, 100, 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte{
				byte(wasm.OpLocalGet), 0,
				byte(wasm.OpLocalGet), 1,
				byte(tc.op),
			}
			wasmBytes := buildWasmBinary("test", sig2, body)
			inst, err := r.InstantiateNamed(wasmBytes, "test")
			if err != nil {
				t.Fatalf("Instantiate: %v", err)
			}
			got, err := inst.Func("test").Call2(max.EncodeI64(tc.a), max.EncodeI64(tc.b))
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("%s(%d, %d) = %d; want %d", tc.name, tc.a, tc.b, max.DecodeI32(got), tc.want)
			}
		})
	}

	// Test i64.eqz
	t.Run("i64.eqz", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64Eqz)}
		wasmBytes := buildWasmBinary("test", sig1, body)
		inst, err := r.InstantiateNamed(wasmBytes, "test")
		if err != nil {
			t.Fatalf("Instantiate: %v", err)
		}
		fn := inst.Func("test")
		if got, _ := fn.Call1(0); got != 1 {
			t.Errorf("eqz(0) = %d, want 1", got)
		}
		if got, _ := fn.Call1(0x100000000); got != 0 {
			t.Errorf("eqz(0x100000000) = %d, want 0", got)
		}
	})
}

func TestBranchingComparisons(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sig := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32, max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}

	// Function: max(a, b) -> returns larger of a and b using if/else
	// (if (i32.gt_s (local.get 0) (local.get 1)) (then (local.get 0)) (else (local.get 1)))
	body := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpI32GtS),
		byte(wasm.OpIf), byte(max.ValTypeI32),
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpElse),
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpEnd),
	}

	wasmBytes := buildWasmBinary("github.com/hxkhan/max", sig, body)
	inst, err := r.InstantiateNamed(wasmBytes, "github.com/hxkhan/max")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	fn := inst.Func("github.com/hxkhan/max")

	tests := []struct{ a, b, want int64 }{
		{10, 20, 20},
		{50, 30, 50},
		{-5, -10, -5},
		{7, 7, 7},
	}
	for _, tc := range tests {
		got, err := fn.Call2(max.EncodeI32(int32(tc.a)), max.EncodeI32(int32(tc.b)))
		if err != nil {
			t.Fatalf("max(%d, %d) error: %v", tc.a, tc.b, err)
		}
		if int64(max.DecodeI32(got)) != tc.want {
			t.Errorf("max(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeI32(got), tc.want)
		}
	}
}

func TestDeferredComparison_LocalSetAliasing(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sig := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}

	// (func (param i32) (result i32)
	//   local.get 0
	//   i32.eqz
	//   i32.const 5
	//   local.set 0
	//   if (result i32)
	//     i32.const 1
	//   else
	//     i32.const 2
	//   end)
	body := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpI32Eqz),
		byte(wasm.OpI32Const), 5,
		byte(wasm.OpLocalSet), 0,
		byte(wasm.OpIf), byte(max.ValTypeI32),
		byte(wasm.OpI32Const), 1,
		byte(wasm.OpElse),
		byte(wasm.OpI32Const), 2,
		byte(wasm.OpEnd),
	}

	wasmBytes := buildWasmBinary("f", sig, body)
	inst, err := r.InstantiateNamed(wasmBytes, "f")
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	fn := inst.Func("f")

	// f(0): 0 == 0 is true, so it must return 1 even though local 0 is set to 5 before the 'if'
	got0, err := fn.Call1(max.EncodeI32(0))
	if err != nil {
		t.Fatalf("f(0) error: %v", err)
	}
	if max.DecodeI32(got0) != 1 {
		t.Errorf("f(0) = %d, want 1", max.DecodeI32(got0))
	}

	// f(7): 7 == 0 is false, so it must return 2
	got7, err := fn.Call1(max.EncodeI32(7))
	if err != nil {
		t.Fatalf("f(7) error: %v", err)
	}
	if max.DecodeI32(got7) != 2 {
		t.Errorf("f(7) = %d, want 2", max.DecodeI32(got7))
	}
}

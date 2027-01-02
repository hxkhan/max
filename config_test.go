package max_test

import (
	"testing"

	"github.com/hxkhan/max"
)

func TestConfig_DefaultsAndSafe(t *testing.T) {
	def := max.DefaultConfig()
	if def.DisableInlining || def.DisableRecursiveInlining || def.DisableBulkLoops || def.DisableSlotReuse || def.DisableRegAlloc ||
		def.DisablePeepholeForwarding || def.DisableIdentityMoveElim || def.DisableSIBFusion || def.DisableCondMoves ||
		def.DisableJumpTables || def.DisableColdTrapSinking || def.DisableDirectRecursionJumps {
		t.Fatalf("DefaultConfig should have all optimization disables set to false: %+v", def)
	}

	noOpt := max.NoOptConfig()
	if !noOpt.DisableInlining || !noOpt.DisableRecursiveInlining || !noOpt.DisableBulkLoops || !noOpt.DisableSlotReuse || !noOpt.DisableRegAlloc ||
		!noOpt.DisablePeepholeForwarding || !noOpt.DisableIdentityMoveElim || !noOpt.DisableSIBFusion || !noOpt.DisableCondMoves ||
		!noOpt.DisableJumpTables || !noOpt.DisableColdTrapSinking || !noOpt.DisableDirectRecursionJumps {
		t.Fatalf("NoOptConfig should have all optimization disables set to true: %+v", noOpt)
	}
}

func setupComputeInstance(t *testing.T, cfg max.Config) (*max.Engine, *max.Instance) {
	t.Helper()
	eng, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}
	eng.NewHostModule("env").
		ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			return args[0] + args[1]
		})
	inst, err := eng.InstantiateFile("benchmark/benchmark.wasm")
	if err != nil {
		eng.Close()
		t.Fatalf("failed to instantiate benchmark.wasm: %v", err)
	}
	return eng, inst
}

func TestConfig_SafeModeExecution(t *testing.T) {
	eng, inst := setupComputeInstance(t, max.NoOptConfig())
	defer eng.Close()
	defer inst.Close()

	// Verify all exported compute algorithms function identically with zero optimizations
	tests := []struct {
		fn   string
		args []uint64
		want uint64
	}{
		{"add", []uint64{10, 32}, 42},
		{"fib", []uint64{10}, 55},
		{"fib", []uint64{20}, 6765},
		{"sum", []uint64{100}, 5050},
		{"collatz", []uint64{27}, 111},
		{"gcd", []uint64{1071, 462}, 21},
		{"hash_mix", []uint64{0}, 0},
	}

	for _, tt := range tests {
		fn := inst.Func(tt.fn)
		if fn == nil {
			t.Fatalf("function %s not found", tt.fn)
		}
		got, err := fn.Call(tt.args...)
		if err != nil {
			t.Fatalf("call %s(%v) failed in safe mode: %v", tt.fn, tt.args, err)
		}
		if got != tt.want {
			t.Errorf("%s(%v) = %d; want %d", tt.fn, tt.args, got, tt.want)
		}
	}
}

func TestConfig_IndividualOptimizationToggles(t *testing.T) {
	flagMatrix := []struct {
		name string
		cfg  max.Config
	}{
		{
			name: "DisableInlining",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableInlining = true
				return c
			}(),
		},
		{
			name: "DisableRecursiveInlining",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableRecursiveInlining = true
				return c
			}(),
		},
		{
			name: "DisableBulkLoops",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableBulkLoops = true
				return c
			}(),
		},
		{
			name: "DisableSlotReuse",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableSlotReuse = true
				return c
			}(),
		},
		{
			name: "DisableRegAlloc",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableRegAlloc = true
				return c
			}(),
		},
		{
			name: "DisablePeepholeForwarding",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisablePeepholeForwarding = true
				return c
			}(),
		},
		{
			name: "DisableIdentityMoveElim",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableIdentityMoveElim = true
				return c
			}(),
		},
		{
			name: "DisableSIBFusion",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableSIBFusion = true
				return c
			}(),
		},
		{
			name: "DisableCondMoves",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableCondMoves = true
				return c
			}(),
		},
		{
			name: "DisableJumpTables",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableJumpTables = true
				return c
			}(),
		},
		{
			name: "DisableColdTrapSinking",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableColdTrapSinking = true
				return c
			}(),
		},
		{
			name: "DisableDirectRecursionJumps",
			cfg: func() max.Config {
				c := max.DefaultConfig()
				c.DisableDirectRecursionJumps = true
				return c
			}(),
		},
	}

	for _, tc := range flagMatrix {
		t.Run(tc.name, func(t *testing.T) {
			eng, inst := setupComputeInstance(t, tc.cfg)
			defer eng.Close()
			defer inst.Close()

			fibFn := inst.Func("fib")
			if fibFn == nil {
				t.Fatal("fib not found")
			}
			res, err := fibFn.Call(15)
			if err != nil {
				t.Fatalf("fib(15) call error with %s: %v", tc.name, err)
			}
			if res != 610 {
				t.Errorf("fib(15) = %d; want 610 with %s", res, tc.name)
			}

			sumFn := inst.Func("sum")
			if sumFn == nil {
				t.Fatal("sum not found")
			}
			res, err = sumFn.Call(50)
			if err != nil {
				t.Fatalf("sum(50) call error with %s: %v", tc.name, err)
			}
			if res != 1275 {
				t.Errorf("sum(50) = %d; want 1275 with %s", res, tc.name)
			}
		})
	}
}

func TestConfig_MemoryOperationsSafeMode(t *testing.T) {
	configs := []struct {
		name string
		cfg  max.Config
	}{
		{"Default", max.DefaultConfig()},
		{"NoOpt_AllDisabled", max.NoOptConfig()},
		{"DisableRegAlloc", max.Config{DisableRegAlloc: true}},
		{"DisableSIBFusion", max.Config{DisableSIBFusion: true}},
		{"DisablePeepholeForwarding", max.Config{DisablePeepholeForwarding: true}},
	}

	for _, tc := range configs {
		t.Run(tc.name, func(t *testing.T) {
			eng, err := max.NewEngineWithConfig(tc.cfg)
			if err != nil {
				t.Fatalf("create engine: %v", err)
			}
			defer eng.Close()
			eng.NewHostModule("env").
				ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
					return args[0] + args[1]
				})

			inst, err := eng.InstantiateFile("benchmark/benchmark.wasm")
			if err != nil {
				t.Fatalf("instantiate benchmark.wasm: %v", err)
			}
			defer inst.Close()

			memFill := inst.Func("mem_fill")
			memSum := inst.Func("mem_sum")
			memCopy := inst.Func("mem_copy")

			// Fill 10 i32s starting at byte offset 0 with 42
			if _, err := memFill.Call(0, 10, 42); err != nil {
				t.Fatalf("mem_fill failed: %v", err)
			}

			// Sum 10 i32s starting at 0 -> 10 * 42 = 420
			sumRes, err := memSum.Call(0, 10)
			if err != nil {
				t.Fatalf("mem_sum failed: %v", err)
			}
			if sumRes != 420 {
				t.Fatalf("expected sum 420, got %d", sumRes)
			}

			// Copy 10 i32s from 0 to 64
			if _, err := memCopy.Call(0, 64, 10); err != nil {
				t.Fatalf("mem_copy failed: %v", err)
			}

			// Sum 10 i32s at offset 64 -> 420
			sumCopyRes, err := memSum.Call(64, 10)
			if err != nil {
				t.Fatalf("mem_sum at copy dest failed: %v", err)
			}
			if sumCopyRes != 420 {
				t.Fatalf("expected sum 420 at offset 64, got %d", sumCopyRes)
			}
		})
	}
}

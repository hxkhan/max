package max_test

import (
	"testing"

	"github.com/hxkhan/max"
)

// sibBranchWasm encodes:
//
//	(func (export "f") (param $x i32) (param $c i32) (result i32) (local $t i32) (local $u i32)
//	  (local.set $t (i32.shl (local.get $x) (i32.const 2)))
//	  (local.set $u (i32.add (local.get $x) (local.get $t)))
//	  (block (br_if 0 (local.get $c)) (local.set $t (i32.const 0)))
//	  (i32.add (local.get $t) (local.get $u)))
//
// The shl+add pair is a SIB fusion candidate, but $t stays live on the br_if path
// that skips its redefinition, so the shift must still be materialized.
var sibBranchWasm = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
	0x01, 0x07, 0x01, 0x60, 0x02, 0x7f, 0x7f, 0x01, 0x7f, // type: (i32, i32) -> i32
	0x03, 0x02, 0x01, 0x00, // func 0: type 0
	0x07, 0x05, 0x01, 0x01, 'f', 0x00, 0x00, // export "f"
	0x0a, 0x24, 0x01, 0x22, 0x01, 0x02, 0x7f, // code: 2 i32 locals
	0x20, 0x00, 0x41, 0x02, 0x74, 0x21, 0x02, // t = x << 2
	0x20, 0x00, 0x20, 0x02, 0x6a, 0x21, 0x03, // u = x + t
	0x02, 0x40, 0x20, 0x01, 0x0d, 0x00, 0x41, 0x00, 0x21, 0x02, 0x0b, // block: br_if c; t = 0
	0x20, 0x02, 0x20, 0x03, 0x6a, 0x0b, // t + u
}

func TestSIBFusionLiveAcrossBranch(t *testing.T) {
	for _, noSIB := range []bool{false, true} {
		cfg := max.DefaultConfig()
		cfg.DisableSIBFusion = noSIB
		engine, err := max.NewEngineWithConfig(cfg)
		if err != nil {
			t.Fatalf("NewEngineWithConfig failed: %v", err)
		}
		mod, err := engine.Compile(sibBranchWasm)
		if err != nil {
			t.Fatalf("Compile failed: %v", err)
		}
		inst, err := mod.Instantiate()
		if err != nil {
			t.Fatalf("Instantiate failed: %v", err)
		}
		fn := inst.Func("f")
		for _, tc := range []struct{ c, want uint64 }{{0, 15}, {1, 27}} {
			got, err := fn.Call2(3, tc.c)
			if err != nil {
				t.Fatalf("f(3, %d) failed: %v", tc.c, err)
			}
			if got != tc.want {
				t.Errorf("DisableSIBFusion=%v: f(3, %d) = %d, want %d", noSIB, tc.c, got, tc.want)
			}
		}
		inst.Close()
		mod.Close()
		engine.Close()
	}
}

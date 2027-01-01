package max_test

import (
	"testing"

	"github.com/hxkhan/max"
)

// zeroLocalWasm encodes:
//
//	(func $six (param i32 i32 i32 i32 i32 i32) (result i32) (local.get 0))
//	(func (export "f") (param $c i32) (result i32) (local $rc i32)
//	  (drop (call $six (i32.const 7) (i32.const 7) (i32.const 7)
//	                   (i32.const 7) (i32.const 7) (i32.const 7)))
//	  (block (br_if 0 (local.get $c)) (local.set $rc (i32.const 1)))
//	  (local.get $rc))
//
// $rc's only write comes textually after the call, but when $c != 0 the read observes its
// implicit zero initialization, which must survive the call (whose argument setup alone
// overwrites R8..R11).
var zeroLocalWasm = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
	0x01, 0x10, 0x02, // type section: 2 types
	0x60, 0x06, 0x7f, 0x7f, 0x7f, 0x7f, 0x7f, 0x7f, 0x01, 0x7f, // (i32 x6) -> i32
	0x60, 0x01, 0x7f, 0x01, 0x7f, // (i32) -> i32
	0x03, 0x03, 0x02, 0x00, 0x01, // funcs: $six: type 0, f: type 1
	0x07, 0x05, 0x01, 0x01, 'f', 0x00, 0x01, // export "f" = func 1
	0x0a, 0x27, 0x02, // code section: 2 bodies
	0x04, 0x00, 0x20, 0x00, 0x0b, // $six: local.get 0
	0x20, 0x01, 0x01, 0x7f, // f: 1 i32 local
	0x41, 0x07, 0x41, 0x07, 0x41, 0x07, 0x41, 0x07, 0x41, 0x07, 0x41, 0x07,
	0x10, 0x00, 0x1a, // call $six; drop
	0x02, 0x40, 0x20, 0x00, 0x0d, 0x00, 0x41, 0x01, 0x21, 0x01, 0x0b, // block: br_if c; rc = 1
	0x20, 0x01, 0x0b, // local.get rc
}

func TestZeroInitLocalLiveAcrossCall(t *testing.T) {
	for _, noInline := range []bool{true, false} {
		cfg := max.DefaultConfig()
		cfg.DisableInlining = noInline
		engine, err := max.NewEngineWithConfig(cfg)
		if err != nil {
			t.Fatalf("NewEngineWithConfig failed: %v", err)
		}
		mod, err := engine.Compile(zeroLocalWasm)
		if err != nil {
			t.Fatalf("Compile failed: %v", err)
		}
		inst, err := mod.Instantiate()
		if err != nil {
			t.Fatalf("Instantiate failed: %v", err)
		}
		fn := inst.Func("f")
		for _, tc := range []struct{ c, want uint64 }{{0, 1}, {1, 0}} {
			got, err := fn.Call1(tc.c)
			if err != nil {
				t.Fatalf("f(%d) failed: %v", tc.c, err)
			}
			if got != tc.want {
				t.Errorf("DisableInlining=%v: f(%d) = %d, want %d", noInline, tc.c, got, tc.want)
			}
		}
		inst.Close()
		mod.Close()
		engine.Close()
	}
}

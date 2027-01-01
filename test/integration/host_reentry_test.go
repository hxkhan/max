package integration_test

import (
	"errors"
	"runtime"
	"testing"

	"github.com/hxkhan/max"
)

// (module
//
//	(import "env" "h" (func $h (param i64) (result i64)))
//	(func (export "f") (param i64) (result i64)
//	  (i64.add (call $h (local.get 0)) (i64.const 1))))
var hostReentryModule = []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
	1, 6, 1, 0x60, 1, 0x7e, 1, 0x7e,
	2, 9, 1, 3, 'e', 'n', 'v', 1, 'h', 0, 0,
	3, 2, 1, 0,
	7, 5, 1, 1, 'f', 0, 1,
	10, 11, 1, 9, 0, 0x20, 0, 0x10, 0, 0x42, 1, 0x7c, 0x0b,
}

// growGoStack uses about depth kilobytes of the goroutine's stack before calling fn, so
// that the stack is copied while the frames below it are live.
//
//go:noinline
func growGoStack(depth int, fn func() uint64) uint64 {
	var pad [1024]byte
	pad[depth%len(pad)] = byte(depth)
	if depth == 0 {
		return fn()
	}
	return growGoStack(depth-1, fn) + uint64(pad[depth%len(pad)]) - uint64(byte(depth))
}

// TestHostReentry calls a function whose host function calls it again, many levels deep.
// On arm64 a host call is served by the trampoline that entered the compiled code (see
// internal/vm/call_arm64.s), whose frame is then on the Go stack under the host
// function's: the goroutine's stack must be able to move, and the collector to scan it,
// with any number of them there, and every level must resume with its own result.
func TestHostReentry(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	var inst *max.Instance
	var f *max.Func
	trapAt := int64(-1)
	errStop := errors.New("stop")
	eng.NewHostModule("env").ExportFunc("h",
		[]max.ValType{max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(c *max.Caller, args []uint64) uint64 {
			n := int64(args[0])
			if n == trapAt {
				c.Trap(errStop)
				return 0
			}
			if n <= 0 {
				return 1000
			}
			return growGoStack(8, func() uint64 {
				if n%16 == 0 {
					runtime.GC()
				}
				// Twice, so that each level resumes a second time after a call back
				// has come and gone above it.
				a, err := f.Call1(uint64(n - 1))
				if err != nil {
					c.Trap(err)
					return 0
				}
				b, err := f.Call1(0)
				if err != nil {
					c.Trap(err)
					return 0
				}
				return a + b - 1001
			})
		})
	mod, err := eng.Compile(hostReentryModule)
	if err != nil {
		t.Fatal(err)
	}
	if inst, err = mod.Instantiate(); err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	f = inst.Func("f")

	for _, depth := range []uint64{0, 1, 2, 50, 300} {
		got, err := f.Call1(depth)
		if err != nil {
			t.Fatalf("depth %d: %v", depth, err)
		}
		// f(0) = 1001, and each level adds one.
		if want := 1001 + depth; got != want {
			t.Fatalf("depth %d: got %d, want %d", depth, got, want)
		}
	}

	// A trap at the bottom unwinds every level, and the instance still works.
	trapAt = 3
	if _, err := f.Call1(40); !errors.Is(err, errStop) {
		t.Fatalf("got %v, want the host's error", err)
	}
	trapAt = -1
	if got, err := f.Call1(5); err != nil || got != 1006 {
		t.Fatalf("after the trap: got %d, %v", got, err)
	}
}

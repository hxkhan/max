package rt

import (
	"runtime"
	"testing"

	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/stackprobe"
)

//go:noinline
func nilDereference() (v int) {
	defer func() { recover() }()
	var p *int
	return *p
}

// TestFaultDepth measures how much of the goroutine's stack a fault uses, and checks
// that a fault in compiled code stays within the room the trampolines keep for it
// (platform.FaultStackRoom).
//
// Windows delivers an exception on the stack of the code that raised it, and how much
// it pushes depends on the processor state the system saves, so the numbers differ
// from machine to machine. The line this logs starts with "fault depth:", and CI
// publishes it.
func TestFaultDepth(t *testing.T) {
	if !stackprobe.Supported {
		t.Skip("not implemented on " + runtime.GOARCH)
	}
	inst := newGuardedInstance(t)
	load := inst.Func("load")
	const outside = 0x10000 // the memory has one page

	// Once outside the measurement, so that what runs once does not count.
	nilDereference()
	load.Call1(0)
	load.Call1(outside)

	var err error
	goFault := stackprobe.Measure(func() { nilDereference() })
	call := stackprobe.Measure(func() { _, err = load.Call1(0) })
	if err != nil {
		t.Fatal(err)
	}
	fault := stackprobe.Measure(func() { _, err = load.Call1(outside) })
	wantOOB(t, err, "load")

	t.Logf("fault depth: %s/%s saved state %d, Go fault %d, call %d, compiled fault %d, room %d",
		runtime.GOOS, runtime.GOARCH, stackprobe.XSaveSize(), goFault, call, fault, platform.FaultStackRoom)
	if goFault < 0 || call < 0 || fault < 0 {
		t.Fatal("a measurement ran past the probe's span")
	}
	// The measurement starts above the trampoline, so it is an upper bound.
	if room := platform.FaultStackRoom; room > 0 && fault > room/2 {
		t.Errorf("a fault in compiled code used %d bytes of stack; the trampolines keep %d, which is less than twice that", fault, room)
	}
}

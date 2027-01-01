package wasi_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hxkhan/max/wasi"
)

// A count from the guest that overflows 32 bits when multiplied by the size of
// what it counts is a fault. Its low bits used to pass for a small array, and
// the call then indexed past it: a panic in the host.
func TestWasiCountOverflow(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()

	var stdout bytes.Buffer
	ctx, err := wasi.NewContext(wasi.StandardConfig().
		WithStdio(strings.NewReader("stdin"), &stdout, &stdout))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()

	m := caller.Memory()
	// One vector, of 4 bytes at 100, so that the first one is fine.
	_ = m.WriteString(100, "data")
	_ = m.WriteUint32(0, 100)
	_ = m.WriteUint32(4, 4)

	// 0x20000001 * 8 is 8 in 32 bits.
	const iovs = 0x20000001
	if errno := ctx.FdWriteForTest(caller, 1, 0, iovs, 50); errno != wasi.ErrnoFault {
		t.Errorf("fd_write: got %v, want fault", errno)
	}
	if errno := ctx.FdReadForTest(caller, 0, 0, iovs, 50); errno != wasi.ErrnoFault {
		t.Errorf("fd_read: got %v, want fault", errno)
	}
	if stdout.Len() != 0 {
		t.Errorf("wrote %q", stdout.String())
	}

	// 0x05555556 * 48 is 32 in 32 bits, and * 32 is 0xAAAAAAC0.
	if errno := ctx.PollOneoffForTest(caller, 0, 1024, 0x05555556, 50); errno != wasi.ErrnoFault {
		t.Errorf("poll_oneoff: got %v, want fault", errno)
	}
	// 0x08000001 * 32 is 32 in 32 bits: the events would not fit.
	if errno := ctx.PollOneoffForTest(caller, 0, 1024, 0x08000001, 50); errno != wasi.ErrnoFault {
		t.Errorf("poll_oneoff: got %v, want fault", errno)
	}
}

package wasi_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hxkhan/max/wasi"
)

// pollClock asks poll_oneoff to wait on the monotonic clock for timeout
// nanoseconds, while the host interrupts the instance after 50 ms.
func pollClock(t *testing.T, timeout uint64) (wasi.Errno, time.Duration) {
	t.Helper()
	inst, caller, cleanup := newTestCaller(2)
	defer cleanup()
	ctx, err := wasi.NewContext(wasi.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()

	m := caller.Memory()
	_ = m.WriteUint64(100, 7)       // userdata
	_ = m.WriteUint8(108, 0)        // a clock
	_ = m.WriteUint32(116, 1)       // the monotonic one
	_ = m.WriteUint64(124, timeout) // for this long
	_ = m.WriteUint16(140, 0)       // from now

	timer := time.AfterFunc(50*time.Millisecond, inst.Interrupt)
	defer timer.Stop()
	start := time.Now()
	errno := ctx.PollOneoffForTest(caller, 100, 200, 1, 300)
	return errno, time.Since(start)
}

// The guest chooses how long poll_oneoff sleeps; the host must be able to end it.
func TestPollInterrupted(t *testing.T) {
	errno, took := pollClock(t, uint64(time.Hour))
	if took > 10*time.Second {
		t.Fatalf("the sleep was not interrupted: it took %v", took)
	}
	if errno != wasi.ErrnoIntr {
		t.Errorf("got %v, want EINTR", errno)
	}
}

// A timeout past the range of a time.Duration is a long one, not none at all.
func TestPollHugeTimeout(t *testing.T) {
	_, took := pollClock(t, math.MaxInt64+5)
	if took < 40*time.Millisecond {
		t.Errorf("the call returned after %v without waiting", took)
	}
}

// A short sleep still ends by itself, with the clock's event.
func TestPollShortTimeout(t *testing.T) {
	errno, took := pollClock(t, uint64(5*time.Millisecond))
	if errno != wasi.ErrnoSuccess || took < 5*time.Millisecond {
		t.Errorf("got %v after %v", errno, took)
	}
}

func TestFdAllocateOverflow(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()
	dir := t.TempDir()
	ctx, err := wasi.NewContext(wasi.DefaultConfig().WithDir(".", dir))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()
	m := caller.Memory()

	const oflagCreat = 1
	_ = m.WriteString(100, "f")
	if errno := ctx.PathOpenForTest(caller, 3, 0, 100, 1, oflagCreat,
		uint64(wasi.RightsRegularFile), 0, 0, 200); errno != wasi.ErrnoSuccess {
		t.Fatalf("open: %v", errno)
	}
	fd, _ := m.ReadUint32(200)

	// Offset and length that add up, in 64 bits, to 1.
	if errno := ctx.FdAllocateForTest(caller, fd, math.MaxUint64-1, 3); errno != wasi.ErrnoFbig {
		t.Errorf("a sum that wraps around: got %v, want EFBIG", errno)
	}
	if errno := ctx.FdAllocateForTest(caller, fd, 1<<62, 1<<62); errno != wasi.ErrnoFbig {
		t.Errorf("a sum past the largest size: got %v, want EFBIG", errno)
	}
	if errno := ctx.FdAllocateForTest(caller, fd, 10, 90); errno != wasi.ErrnoSuccess {
		t.Errorf("an ordinary request: %v", errno)
	}
	if fi, err := os.Stat(filepath.Join(dir, "f")); err != nil || fi.Size() != 100 {
		t.Errorf("the file should be 100 bytes: %v, %v", fi, err)
	}

	if errno := ctx.FdFdstatSetFlagsForTest(caller, fd, 1<<9); errno != wasi.ErrnoInval {
		t.Errorf("a flag that does not exist: got %v, want EINVAL", errno)
	}
	if errno := ctx.FdFdstatSetFlagsForTest(caller, fd, uint32(wasi.FDAppend)); errno != wasi.ErrnoSuccess {
		t.Errorf("the append flag: %v", errno)
	}
}

// A guest can close a standard stream and have its number given to a file it
// opens. Reset and Close must close that file too.
func TestResetClosesLowDescriptors(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()
	dir := t.TempDir()
	ctx, err := wasi.NewContext(wasi.DefaultConfig().WithDir(".", dir))
	if err != nil {
		t.Fatal(err)
	}
	m := caller.Memory()

	open := func(name string) uint32 {
		t.Helper()
		const oflagCreat = 1
		_ = m.WriteString(100, name)
		if errno := ctx.PathOpenForTest(caller, 3, 0, 100, uint32(len(name)), oflagCreat,
			uint64(wasi.RightsRegularFile), 0, 0, 200); errno != wasi.ErrnoSuccess {
			t.Fatalf("open %s: %v", name, errno)
		}
		fd, _ := m.ReadUint32(200)
		return fd
	}

	if errno := ctx.FdCloseForTest(caller, 0); errno != wasi.ErrnoSuccess {
		t.Fatalf("close stdin: %v", errno)
	}
	if fd := open("a"); fd != 0 {
		t.Fatalf("the file got descriptor %d, want 0", fd)
	}
	if err := ctx.Reset(); err != nil {
		t.Fatal(err)
	}
	// Descriptor 0 is the standard input again, and new files go above.
	if fd := open("b"); fd != 4 {
		t.Errorf("after Reset a file got descriptor %d, want 4", fd)
	}

	// A Context that was closed can be reset and used again.
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Reset(); err != nil {
		t.Fatal(err)
	}
	if fd := open("c"); fd != 4 {
		t.Errorf("after Close and Reset a file got descriptor %d, want 4", fd)
	}
	ctx.Close()
}

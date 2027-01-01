package wasi_test

import (
	"bytes"
	"io"
	"testing"
	"time"

	max "github.com/hxkhan/max"
	"github.com/hxkhan/max/wasi"
)

type pollEvent struct {
	userdata uint64
	errno    wasi.Errno
	kind     uint8
	nbytes   uint64
	hangup   bool
}

// pollHarness is a Context whose standard input the test feeds.
type pollHarness struct {
	t      *testing.T
	inst   *max.Instance
	caller *max.Caller
	ctx    *wasi.Context
}

func newPollHarness(t *testing.T, stdin io.Reader) *pollHarness {
	inst, caller, cleanup := newTestCaller(2)
	t.Cleanup(cleanup)
	ctx, err := wasi.NewContext(wasi.DefaultConfig().WithStdin(stdin))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ctx.Close() })
	return &pollHarness{t, inst, caller, ctx}
}

// poll waits for the standard input (userdata 1) and, if timeout is not
// negative, for that long on the monotonic clock (userdata 2).
func (h *pollHarness) poll(timeout time.Duration) (wasi.Errno, []pollEvent) {
	h.t.Helper()
	m := h.caller.Memory()
	for i := uint32(100); i < 200; i += 4 {
		_ = m.WriteUint32(i, 0)
	}
	_ = m.WriteUint64(100, 1) // userdata
	_ = m.WriteUint8(108, 1)  // a read
	_ = m.WriteUint32(116, 0) // of the standard input
	n := uint32(1)
	if timeout >= 0 {
		_ = m.WriteUint64(148, 2)
		_ = m.WriteUint8(156, 0)
		_ = m.WriteUint32(164, 1)
		_ = m.WriteUint64(172, uint64(timeout))
		n = 2
	}
	errno := h.ctx.PollOneoffForTest(h.caller, 100, 400, n, 800)
	if errno != wasi.ErrnoSuccess {
		return errno, nil
	}
	count, _ := m.ReadUint32(800)
	var events []pollEvent
	for i := uint32(0); i < count; i++ {
		base := 400 + 32*i
		var ev pollEvent
		ev.userdata, _ = m.ReadUint64(base)
		code, _ := m.ReadUint16(base + 8)
		ev.errno = wasi.Errno(code)
		ev.kind, _ = m.ReadUint8(base + 10)
		ev.nbytes, _ = m.ReadUint64(base + 16)
		flags, _ := m.ReadUint16(base + 24)
		ev.hangup = flags&1 != 0
		events = append(events, ev)
	}
	return errno, events
}

// read reads up to size bytes of the standard input.
func (h *pollHarness) read(size uint32) (wasi.Errno, string) {
	m := h.caller.Memory()
	_ = m.WriteUint32(900, 1000)
	_ = m.WriteUint32(904, size)
	errno := h.ctx.FdReadForTest(h.caller, 0, 900, 1, 960)
	if errno != wasi.ErrnoSuccess {
		return errno, ""
	}
	n, _ := m.ReadUint32(960)
	data, _ := m.ReadString(1000, n)
	return errno, data
}

// Input that arrives ends the wait, long before the clock would.
func TestPollInputArrives(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	h := newPollHarness(t, r)
	go func() {
		time.Sleep(30 * time.Millisecond)
		w.Write([]byte("hi"))
	}()

	start := time.Now()
	errno, events := h.poll(time.Hour)
	if took := time.Since(start); took < 20*time.Millisecond || took > 10*time.Second {
		t.Errorf("the poll took %v", took)
	}
	if errno != wasi.ErrnoSuccess || len(events) != 1 || events[0].userdata != 1 || events[0].nbytes != 2 || events[0].hangup {
		t.Fatalf("got %v, %+v; want the input ready with 2 bytes", errno, events)
	}
	if errno, data := h.read(16); errno != wasi.ErrnoSuccess || data != "hi" {
		t.Errorf("read: %v, %q", errno, data)
	}
}

// With no input the clock ends the wait, and the input is not reported.
// What arrives afterwards is there for the next poll and read.
func TestPollInputTimesOut(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	h := newPollHarness(t, r)

	start := time.Now()
	errno, events := h.poll(20 * time.Millisecond)
	if took := time.Since(start); took < 20*time.Millisecond {
		t.Errorf("the poll returned after %v", took)
	}
	if errno != wasi.ErrnoSuccess || len(events) != 1 || events[0].userdata != 2 {
		t.Fatalf("got %v, %+v; want the clock alone", errno, events)
	}

	go w.Write([]byte("later"))
	errno, events = h.poll(time.Hour)
	if errno != wasi.ErrnoSuccess || len(events) != 1 || events[0].userdata != 1 || events[0].nbytes != 5 {
		t.Fatalf("got %v, %+v; want the input ready with 5 bytes", errno, events)
	}
	// A read smaller than what is there leaves the rest for the next.
	if errno, data := h.read(2); errno != wasi.ErrnoSuccess || data != "la" {
		t.Errorf("read: %v, %q", errno, data)
	}
	if errno, events = h.poll(time.Hour); len(events) != 1 || events[0].nbytes != 3 {
		t.Errorf("got %v, %+v; want 3 bytes left", errno, events)
	}
	if errno, data := h.read(16); errno != wasi.ErrnoSuccess || data != "ter" {
		t.Errorf("read: %v, %q", errno, data)
	}
}

// The end of the input is something to report: a read will not wait for it.
func TestPollInputEnds(t *testing.T) {
	r, w := io.Pipe()
	h := newPollHarness(t, r)
	go func() {
		time.Sleep(20 * time.Millisecond)
		w.Close()
	}()

	errno, events := h.poll(-1)
	if errno != wasi.ErrnoSuccess || len(events) != 1 || events[0].nbytes != 0 || !events[0].hangup {
		t.Fatalf("got %v, %+v; want the input ended", errno, events)
	}
	for range 2 {
		if errno, data := h.read(16); errno != wasi.ErrnoSuccess || data != "" {
			t.Errorf("read at the end: %v, %q", errno, data)
		}
	}
}

// Once a poll has made the input read ahead, a read that waits for input
// can be interrupted, and the input it waited for is not lost.
func TestReadInterrupted(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	h := newPollHarness(t, r)
	if _, events := h.poll(time.Millisecond); len(events) != 1 || events[0].userdata != 2 {
		t.Fatalf("got %+v; want the clock alone", events)
	}

	timer := time.AfterFunc(50*time.Millisecond, h.inst.Interrupt)
	defer timer.Stop()
	start := time.Now()
	errno, _ := h.read(16)
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("the read was not interrupted: it took %v", took)
	}
	if errno != wasi.ErrnoIntr {
		t.Errorf("got %v, want EINTR", errno)
	}

	// The interrupt stays pending on that instance, whose call would now trap:
	// another one using the Context reads on.
	inst, caller, cleanup := newTestCaller(2)
	defer cleanup()
	h.inst, h.caller = inst, caller
	go w.Write([]byte("kept"))
	if _, events := h.poll(-1); len(events) != 1 || events[0].nbytes != 4 {
		t.Errorf("got %+v; want 4 bytes", events)
	}
}

// A guest that never polls takes from the reader exactly what it reads.
func TestReadWithoutPollTakesNoMore(t *testing.T) {
	stdin := bytes.NewReader([]byte("abcdef"))
	h := newPollHarness(t, stdin)
	if errno, data := h.read(3); errno != wasi.ErrnoSuccess || data != "abc" {
		t.Fatalf("read: %v, %q", errno, data)
	}
	if stdin.Len() != 3 {
		t.Errorf("%d bytes are left in the reader, want 3", stdin.Len())
	}
}

package vm

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/hxkhan/max/internal/platform"
)

func TestMemory_Operations(t *testing.T) {
	mem := NewMemory(1, 3)
	if mem.Size() != 1 {
		t.Fatalf("expected initial size 1, got %d", mem.Size())
	}
	if len(mem.Data) != PageSize {
		t.Fatalf("expected initial len %d, got %d", PageSize, len(mem.Data))
	}

	// Write data to first page
	mem.Data[100] = 0x42

	// Grow by 1 page (current: 1 -> 2)
	prev := mem.Grow(1)
	if prev != 1 {
		t.Fatalf("expected prev 1, got %d", prev)
	}
	if mem.Size() != 2 {
		t.Fatalf("expected size 2, got %d", mem.Size())
	}
	if mem.Data[100] != 0x42 {
		t.Fatalf("expected preserved data 0x42, got %x", mem.Data[100])
	}

	// Exceed max (max: 3, grow by 2 -> 4 > 3)
	if fail := mem.Grow(2); fail != -1 {
		t.Fatalf("expected -1 when exceeding max, got %d", fail)
	}

	// Grow to exact max (current: 2 -> 3)
	if ok := mem.Grow(1); ok != 2 {
		t.Fatalf("expected prev 2, got %d", ok)
	}
	if mem.Size() != 3 {
		t.Fatalf("expected size 3, got %d", mem.Size())
	}

	// Reset restores to initial Min pages and clears
	mem.Reset()
	if mem.Size() != 1 {
		t.Fatalf("expected reset size 1, got %d", mem.Size())
	}
	if mem.Data[100] != 0 {
		t.Fatalf("expected cleared data at [100], got %x", mem.Data[100])
	}
}

func TestMemoryGrowsInPlace(t *testing.T) {
	mem := NewMemory(1, 0)
	if mem.reserved != nil {
		t.Fatal("a small memory should start on the Go heap")
	}
	mem.Data[PageSize-1] = 7
	if mem.Grow(heapLimit/PageSize) < 0 {
		t.Fatal("grow failed")
	}
	if mem.reserved == nil {
		t.Skip("linear memory stays on the Go heap on this platform")
	}
	base := &mem.Data[0]
	mem.Data[PageSize-1] = 7
	for range 100 {
		if mem.Grow(1) < 0 {
			t.Fatal("grow failed")
		}
	}
	if &mem.Data[0] != base {
		t.Fatal("growing moved the memory")
	}
	if mem.Data[PageSize-1] != 7 || mem.Data[len(mem.Data)-1] != 0 {
		t.Fatal("grown memory lost data or is not zeroed")
	}
}

func TestMemoryResetZeroes(t *testing.T) {
	for _, minPages := range []uint32{1, 32} { // on the Go heap, then off it
		mem := NewMemory(minPages, 64)
		mem.Data[0], mem.Data[len(mem.Data)-1] = 1, 1
		mem.Grow(8)
		mem.Data[len(mem.Data)-1] = 1
		mem.Reset()
		if mem.Size() != minPages {
			t.Fatalf("min %d: size %d after reset", minPages, mem.Size())
		}
		if mem.Data[0] != 0 || mem.Data[len(mem.Data)-1] != 0 {
			t.Fatalf("min %d: reset did not zero the memory", minPages)
		}
		mem.Grow(8)
		if mem.Data[len(mem.Data)-1] != 0 {
			t.Fatalf("min %d: pages regrown after reset are not zero", minPages)
		}
	}
}

// Each unbounded memory reserves 4 GiB, so this many live at once would exceed a 47-bit
// address space; reservations of unreachable memories must be released in time.
func TestMemoryReservationsAreReleased(t *testing.T) {
	if testing.Short() {
		t.Skip("reserves about 160 TiB of address space in total")
	}
	for i := range 40000 {
		mem := NewMemory(heapLimit/PageSize+1, 0)
		if mem.reserved == nil && i > 0 {
			t.Fatalf("memory %d fell back to the Go heap", i)
		}
		mem.Data[0] = 1
	}
}

func TestGuardedMemoryRecycledZeroed(t *testing.T) {
	if !platform.InstallFaultHandler() {
		t.Skip("guard pages unavailable")
	}
	for i := range 200 {
		mem, err := NewGuardedMemory(1, 0)
		if err != nil {
			t.Fatal(err)
		}
		if mem.Data[0] != 0 || mem.Data[PageSize-1] != 0 {
			t.Fatalf("memory %d reuses dirty pages", i)
		}
		mem.Data[0], mem.Data[PageSize-1] = 1, 1
		if i%20 == 19 {
			runtime.GC()
			time.Sleep(5 * time.Millisecond) // let cleanups return reservations
		}
	}
}

// A pinned memory keeps its address as it grows, across a Reset as well, and its
// contents survive the move.
func TestPinKeepsAddress(t *testing.T) {
	mem := NewMemory(1, 0)
	if mem.reserved != nil {
		t.Skip("a one-page memory is not on the Go heap here")
	}
	mem.Data[100] = 42
	if !mem.Pin() {
		if _, err := platform.ReserveMemory(PageSize); errors.Is(err, platform.ErrUnsupported) {
			t.Skip("the platform cannot reserve address space")
		}
		t.Fatal("Pin failed")
	}
	base := mem.Base()
	if mem.Data[100] != 42 {
		t.Fatal("the contents did not move with the memory")
	}
	if mem.Grow(2*heapLimit/PageSize) < 0 {
		t.Fatal("grow failed")
	}
	if mem.Base() != base {
		t.Fatal("the memory moved when it grew")
	}
	mem.Reset()
	if mem.Base() != base || mem.Data[100] != 0 {
		t.Fatal("the memory moved, or kept its contents, across a Reset")
	}
	if !mem.Pin() || mem.Base() != base {
		t.Fatal("a second Pin moved the memory")
	}
	if NewMemory(0, 0).Pin() {
		t.Fatal("an empty memory was pinned")
	}
}

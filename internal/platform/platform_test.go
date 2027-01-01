package platform_test

import (
	"errors"
	"testing"

	"github.com/hxkhan/max/internal/platform"
)

func TestAllocCode_Validation(t *testing.T) {
	tests := []struct {
		name string
		size int
	}{
		{"zero size", 0},
		{"negative size", -1},
		{"large negative size", -4096},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mem, err := platform.AllocCode(tc.size)
			if err == nil {
				t.Fatalf("expected error for size %d, got nil", tc.size)
			}
			if !errors.Is(err, platform.ErrZeroSize) {
				t.Errorf("expected ErrZeroSize, got: %v", err)
			}
			if mem != nil {
				t.Errorf("expected nil slice, got length %d", len(mem))
			}
		})
	}
}

func TestAllocCode_Lifecycle(t *testing.T) {
	sizes := []int{16, 64, 4096, 8192}

	for _, size := range sizes {
		mem, err := platform.AllocCode(size)
		if err != nil {
			t.Fatalf("AllocCode(%d) failed: %v", size, err)
		}
		if len(mem) != size {
			t.Fatalf("AllocCode(%d) returned len %d, want %d", size, len(mem), size)
		}

		// Ensure memory is writable initially (RW)
		for i := 0; i < size; i++ {
			mem[i] = byte(i & 0xFF)
		}

		// Transition to executable (RX)
		if err := platform.MakeExecutable(mem); err != nil {
			t.Fatalf("MakeExecutable failed: %v", err)
		}

		// Verify contents are intact
		for i := 0; i < size; i++ {
			if mem[i] != byte(i&0xFF) {
				t.Fatalf("byte %d corrupted: got %d, want %d", i, mem[i], byte(i&0xFF))
			}
		}

		// Release memory
		if err := platform.FreeCode(mem); err != nil {
			t.Fatalf("FreeCode failed: %v", err)
		}
	}
}

func TestNilSafety(t *testing.T) {
	if err := platform.MakeExecutable(nil); err != nil {
		t.Errorf("MakeExecutable(nil) should not error, got: %v", err)
	}
	if err := platform.FreeCode(nil); err != nil {
		t.Errorf("FreeCode(nil) should not error, got: %v", err)
	}
}

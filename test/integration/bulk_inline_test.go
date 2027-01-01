package integration_test

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"github.com/hxkhan/max"
)

// memory.copy and memory.fill are inline (internal/compiler/amd64/ops_memory.go), with
// a case per length range and a direction choice for overlapping copies; this runs them
// against Go's copy and clear on random and edge-case operands, in a 2-page memory.

// (module (memory (export "mem") 2)
//
//	(func (export "copy") (param i32 i32 i32) (memory.copy (local.get 0) (local.get 1) (local.get 2)))
//	(func (export "fill") (param i32 i32 i32) (memory.fill (local.get 0) (local.get 1) (local.get 2))))
var bulkModule = []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
	1, 7, 1, 0x60, 3, 0x7f, 0x7f, 0x7f, 0, // type: (i32 i32 i32) -> ()
	3, 3, 2, 0, 0, // two functions of type 0
	5, 3, 1, 0, 2, // memory, min 2
	7, 21, 3, 3, 'm', 'e', 'm', 2, 0, 4, 'c', 'o', 'p', 'y', 0, 0, 4, 'f', 'i', 'l', 'l', 0, 1,
	10, 26, 2,
	12, 0, 0x20, 0, 0x20, 1, 0x20, 2, 0xfc, 10, 0, 0, 0x0b, // copy: no locals, memory.copy 0 0
	11, 0, 0x20, 0, 0x20, 1, 0x20, 2, 0xfc, 11, 0, 0x0b, // fill: memory.fill 0
}

func TestBulkMemoryInline(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	mod, err := eng.Compile(bulkModule)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	mem := inst.Memory()
	const size = 2 * 65536
	if mem.DataSize() != size {
		t.Fatalf("memory is %d bytes", mem.DataSize())
	}
	cp, fill := inst.Func("copy"), inst.Func("fill")
	r := rand.New(rand.NewPCG(5, 6))
	want := make([]byte, size)
	for i := range want {
		want[i] = byte(r.IntN(256))
	}
	copy(mem.Bytes(), want)

	lengths := []uint32{0, 1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64, 65, 100, 255, 256, 1000, 4096, 65536}
	check := func(what string, dst, src, n uint32) {
		t.Helper()
		if !bytes.Equal(mem.Bytes(), want) {
			i := 0
			for i < size && mem.Bytes()[i] == want[i] {
				i++
			}
			t.Fatalf("%s dst=%d src=%d n=%d: memory differs at %d", what, dst, src, n, i)
		}
	}
	for i := 0; i < 4000; i++ {
		n := lengths[r.IntN(len(lengths))]
		if r.IntN(3) == 0 {
			n = uint32(r.IntN(200))
		}
		dst := uint32(r.IntN(size - int(n) + 1))
		src := uint32(r.IntN(size - int(n) + 1))
		if r.IntN(2) == 0 { // mostly overlapping, both directions
			s := int(dst) + r.IntN(2*int(n)+1) - int(n)
			if s < 0 {
				s = 0
			}
			if s+int(n) > size {
				s = size - int(n)
			}
			src = uint32(s)
		}
		if _, err := cp.Call3(uint64(dst), uint64(src), uint64(n)); err != nil {
			t.Fatalf("copy dst=%d src=%d n=%d: %v", dst, src, n, err)
		}
		copy(want[dst:dst+n], want[src:src+n])
		check("copy", dst, src, n)

		n = lengths[r.IntN(len(lengths))]
		dst = uint32(r.IntN(size - int(n) + 1))
		val := uint32(r.IntN(256)) | uint32(r.IntN(2))<<8 // only the low byte counts
		if _, err := fill.Call3(uint64(dst), uint64(val), uint64(n)); err != nil {
			t.Fatalf("fill dst=%d n=%d: %v", dst, n, err)
		}
		for j := range want[dst : dst+n] {
			want[int(dst)+j] = byte(val)
		}
		check("fill", dst, val, n)
	}

	// Out of bounds traps without writing anything, including by one byte, and a
	// zero-length operation at the end is in bounds.
	for _, c := range [][3]uint32{{size - 10, 0, 11}, {0, size - 10, 11}, {size, 0, 1}, {0, size, 1}, {size - 1, size - 1, 2}, {0xffffffff, 0, 1}, {0, 0, 0xffffffff}} {
		if _, err := cp.Call3(uint64(c[0]), uint64(c[1]), uint64(c[2])); err == nil {
			t.Errorf("copy %v: no trap", c)
		}
		check("copy trap", c[0], c[1], c[2])
	}
	for _, c := range [][2]uint32{{size - 10, 11}, {size, 1}, {size - 1, 2}, {0xffffffff, 1}, {0, 0xffffffff}} {
		if _, err := fill.Call3(uint64(c[0]), 7, uint64(c[1])); err == nil {
			t.Errorf("fill %v: no trap", c)
		}
		check("fill trap", c[0], 7, c[1])
	}
	for _, c := range [][3]uint32{{size, size, 0}, {size, 0, 0}, {0, size, 0}} {
		if _, err := cp.Call3(uint64(c[0]), uint64(c[1]), uint64(c[2])); err != nil {
			t.Errorf("copy %v: %v", c, err)
		}
		if _, err := fill.Call3(uint64(c[0]), 7, uint64(c[2])); err != nil {
			t.Errorf("fill %v: %v", c, err)
		}
	}
}

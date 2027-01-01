package integration_test

import (
	"bytes"
	"testing"

	"github.com/hxkhan/max"
)

// (module (memory (export "mem") 1)
//
//	(func (export "copy") (param i32 i32 i32) (memory.copy (local.get 0) (local.get 1) (local.get 2)))
//	(func (export "copy100") (param i32 i32) (memory.copy (local.get 0) (local.get 1) (i32.const 100))))
var bulkOverlapModule = []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
	1, 12, 2, 0x60, 3, 0x7f, 0x7f, 0x7f, 0, 0x60, 2, 0x7f, 0x7f, 0, // types
	3, 3, 2, 0, 1,
	5, 3, 1, 0, 1, // memory, min 1
	7, 24, 3, 3, 'm', 'e', 'm', 2, 0, 4, 'c', 'o', 'p', 'y', 0, 0, 7, 'c', 'o', 'p', 'y', '1', '0', '0', 0, 1,
	10, 28, 2,
	12, 0, 0x20, 0, 0x20, 1, 0x20, 2, 0xfc, 10, 0, 0, 0x0b,
	13, 0, 0x20, 0, 0x20, 1, 0x41, 0xe4, 0x00, 0xfc, 10, 0, 0, 0x0b,
}

// TestBulkMemoryCopyOverlap runs memory.copy for every length up to 300 at
// every distance between source and destination that makes them overlap, and
// a few on each side that do not, against Go's copy. The bytes around the
// destination must not change.
func TestBulkMemoryCopyOverlap(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	mod, err := eng.Compile(bulkOverlapModule)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	mem := inst.Memory().Bytes()
	cp, cp100 := inst.Func("copy"), inst.Func("copy100")

	const base, span = 2000, 2048
	want := make([]byte, span)
	run := func(n, delta int, constant bool) {
		// The source is at base, the destination delta bytes after it.
		for i := range want {
			want[i] = byte(i*7 + i>>8 + n)
		}
		copy(mem[base-span/2:], want)
		src, dst := span/2, span/2+delta
		copy(want[dst:dst+n], want[src:src+n])
		var err error
		if constant {
			_, err = cp100.Call2(uint64(base+delta), uint64(base))
		} else {
			_, err = cp.Call3(uint64(base+delta), uint64(base), uint64(n))
		}
		if err != nil {
			t.Fatalf("n=%d delta=%d: %v", n, delta, err)
		}
		if got := mem[base-span/2 : base+span/2]; !bytes.Equal(got, want) {
			i := 0
			for got[i] == want[i] {
				i++
			}
			t.Fatalf("n=%d delta=%d constant=%v: differs at %d from the source's start", n, delta, constant, i-span/2)
		}
	}
	for n := 0; n <= 300; n++ {
		for delta := -n - 3; delta <= n+3; delta++ {
			run(n, delta, false)
		}
	}
	for delta := -103; delta <= 103; delta++ {
		run(100, delta, true)
	}
}

package platform

import (
	"testing"
	"unsafe"
)

// jitRangesNow returns the live ranges of the published table, as a handler sees it.
func jitRangesNow() map[uintptr]uintptr {
	m := map[uintptr]uintptr{}
	p := (*uintptr)(jitTable)
	if p == nil {
		return m
	}
	n := *p
	t := unsafe.Slice(p, 1+2*n)
	for k := uintptr(0); k < n; k++ {
		if hi := t[2+2*k]; hi != 0 {
			m[t[1+2*k]] = hi
		}
	}
	return m
}

func TestJITRegistry(t *testing.T) {
	var arenas [][]byte
	for range 100 {
		code, err := AllocCode(4096)
		if err != nil {
			t.Skip(err)
		}
		arenas = append(arenas, code)
	}
	check := func(live [][]byte) {
		t.Helper()
		got := jitRangesNow()
		for _, c := range live {
			lo := uintptr(unsafe.Pointer(&c[0]))
			if got[lo] != lo+uintptr(len(c)) {
				t.Fatalf("arena %#x missing from the table", lo)
			}
		}
	}
	check(arenas)
	for _, c := range arenas[:50] {
		if err := FreeCode(c); err != nil {
			t.Fatal(err)
		}
	}
	got := jitRangesNow()
	for _, c := range arenas[:50] {
		if _, ok := got[uintptr(unsafe.Pointer(&c[0]))]; ok {
			t.Fatal("freed arena still in the table")
		}
	}
	check(arenas[50:])
	n := len(jitSlots)
	for i := range 50 { // reuses the freed slots: the table does not grow
		if arenas[i], _ = AllocCode(4096); arenas[i] == nil {
			t.Fatal("AllocCode failed")
		}
	}
	if len(jitSlots) != n {
		t.Fatalf("table grew from %d to %d slots despite free slots", n, len(jitSlots))
	}
	check(arenas)
	for _, c := range arenas {
		FreeCode(c)
	}
}

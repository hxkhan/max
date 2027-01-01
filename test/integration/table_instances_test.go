package integration_test

import (
	"math"
	"strings"
	"testing"

	"github.com/hxkhan/max"
)

// tableOwner is a module whose table, exported as "t", holds three functions that read
// its global (42): f0() i32 returns it, f1(x i32) i32 returns x plus it, and f2() f64
// returns 1.5.
var tableOwner = []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
	1, 14, 3, 0x60, 0, 1, 0x7f, 0x60, 1, 0x7f, 1, 0x7f, 0x60, 0, 1, 0x7c,
	3, 4, 3, 0, 1, 2,
	4, 4, 1, 0x70, 0, 3,
	6, 6, 1, 0x7f, 0, 0x41, 42, 0x0b,
	7, 5, 1, 1, 't', 1, 0,
	9, 9, 1, 0, 0x41, 0, 0x0b, 3, 0, 1, 2,
	10, 26, 3,
	4, 0, 0x23, 0, 0x0b,
	7, 0, 0x20, 0, 0x23, 0, 0x6a, 0x0b,
	11, 0, 0x44, 0, 0, 0, 0, 0, 0, 0xf8, 0x3f, 0x0b}

// tableCaller imports the table "A"."t", has a global of its own (7), and exports c0,
// c1(x) and c2, which call the table's three functions with call_indirect.
var tableCaller = []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
	1, 14, 3, 0x60, 0, 1, 0x7f, 0x60, 1, 0x7f, 1, 0x7f, 0x60, 0, 1, 0x7c,
	2, 9, 1, 1, 'A', 1, 't', 1, 0x70, 0, 3,
	3, 4, 3, 0, 1, 2,
	6, 6, 1, 0x7f, 0, 0x41, 7, 0x0b,
	7, 16, 3, 2, 'c', '0', 0, 0, 2, 'c', '1', 0, 1, 2, 'c', '2', 0, 2,
	10, 27, 3,
	7, 0, 0x41, 0, 0x11, 0, 0, 0x0b,
	9, 0, 0x20, 0, 0x41, 1, 0x11, 1, 0, 0x0b,
	7, 0, 0x41, 2, 0x11, 2, 0, 0x0b}

// checkCalls checks that the caller's calls into the owner's functions see the owner's
// global, not the caller's.
func checkCalls(t *testing.T, caller *max.Instance) {
	t.Helper()
	if v, err := caller.Func("c0").Call0(); err != nil || v != 42 {
		t.Errorf("c0() = %d, %v; want 42, the owner's global", v, err)
	}
	if v, err := caller.Func("c1").Call1(100); err != nil || v != 142 {
		t.Errorf("c1(100) = %d, %v; want 142", v, err)
	}
	if v, err := caller.Func("c2").Call0(); err != nil || math.Float64frombits(v) != 1.5 {
		t.Errorf("c2() = %v, %v; want 1.5", math.Float64frombits(v), err)
	}
}

// A function called through a table that another instance shares runs on its own
// instance's state.
func TestTableSharedBetweenInstances(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if _, err := eng.InstantiateNamed(tableOwner, "A"); err != nil {
		t.Fatal(err)
	}
	caller, err := eng.Instantiate(tableCaller)
	if err != nil {
		t.Fatal(err)
	}
	checkCalls(t, caller)
}

// A host table holds functions of instances, which run on their own state.
func TestHostTableOfInstanceFuncs(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	owner, err := eng.Instantiate(tableOwner)
	if err != nil {
		t.Fatal(err)
	}
	var entries []max.TableEntry
	for i := range 3 {
		entries = append(entries, owner.FuncByIndex(i).TableEntry())
	}
	eng.NewHostModule("A").ExportTableWithEntries("t", 3, 3, entries)
	caller, err := eng.Instantiate(tableCaller)
	if err != nil {
		t.Fatal(err)
	}
	checkCalls(t, caller)
}

// Signatures are numbered per runtime, so a host table refuses another runtime's
// functions.
func TestHostTableRefusesOtherRuntimes(t *testing.T) {
	eng1, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng1.Close()
	eng2, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng2.Close()
	owner, err := eng1.Instantiate(tableOwner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "another runtime") {
			t.Fatalf("recovered %v, want a panic about another runtime", r)
		}
	}()
	eng2.NewHostModule("A").ExportTableWithEntries("t", 1, 1, []max.TableEntry{owner.FuncByIndex(0).TableEntry()})
}

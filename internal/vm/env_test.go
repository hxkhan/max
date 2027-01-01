package vm

import (
	"testing"
	"unsafe"
)

// A nested entry whose base lies within the module's headroom of the stack end must grow
// the stack first: the entry function's own frame is never limit-checked.
func TestReserveNestedFrame_GuaranteesHeadroom(t *testing.T) {
	env := NewEnv(&EnvConfig{InitialStackSlots: 1024, MaxStackSlots: 8192, HeadroomSlots: 400})
	env.callDepth = 1
	env.HostNumArgs = 0
	// Place the nested base 300 slots below the end: inside the 400-slot headroom.
	env.HostArgsPtr = uintptr(unsafe.Pointer(&env.slots[len(env.slots)-300]))

	base, ok := env.reserveNestedFrame()
	if !ok {
		t.Fatal("reserveNestedFrame failed")
	}
	if room := len(env.slots) - base; room <= env.headroom {
		t.Fatalf("only %d slots above nested base, want more than headroom %d", room, env.headroom)
	}
}

func TestReserveNestedFrame_FailsAtMaxSlots(t *testing.T) {
	env := NewEnv(&EnvConfig{InitialStackSlots: 1024, MaxStackSlots: 1024, HeadroomSlots: 400})
	env.callDepth = 1
	env.HostArgsPtr = uintptr(unsafe.Pointer(&env.slots[len(env.slots)-300]))
	if _, ok := env.reserveNestedFrame(); ok {
		t.Fatal("reserveNestedFrame succeeded without room to grow")
	}
}

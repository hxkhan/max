package vm

import (
	"sync"
	"testing"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/platform"
)

func TestEnvHeaderOffsetZero(t *testing.T) {
	if off := unsafe.Offsetof(Env{}.EnvHeader); off != 0 {
		t.Fatalf("EnvHeader must be at offset 0 of Env, got %d", off)
	}
}

func TestEnterJIT(t *testing.T) {
	var env Env
	env.slots = make([]Slot, 16)
	env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))

	funcCode := []byte{
		// MOVQ $777, (SI)
		0x48, 0xc7, 0x06, 0x09, 0x03, 0x00, 0x00,
		// MOVL $1, AX
		0xb8, 0x01, 0x00, 0x00, 0x00,
		// JMP -16(SI)
		0xff, 0x66, 0xf0,
	}
	executable, err := platform.AllocCode(len(funcCode))
	if err != nil {
		t.Fatalf("alloc executable: %v", err)
	}
	copy(executable, funcCode)
	if err := platform.MakeExecutable(executable); err != nil {
		t.Fatalf("make executable: %v", err)
	}
	defer platform.FreeCode(executable)

	checkStack := func() {
		if env.slots[0].Scalar != 1 {
			t.Errorf("stack[0] mismatch:\nhave: %d\nwant: 1", env.slots[0].Scalar)
		}
		if env.slots[1].Scalar != 777 {
			t.Errorf("stack[1] mismatch:\nhave: %d\nwant: 777", env.slots[1].Scalar)
		}
		env.slots[0].Scalar = 0
		env.slots[1].Scalar = 0
	}

	// Call in same goroutine, on same frame.
	testEnterJIT(&env, &executable[0], false)
	checkStack()

	// Should not panic nor corrupt the stack.
	for i := 0; i < 10; i++ {
		nestedCall(&env, executable)
		checkStack()
	}

	// Test inside a new goroutine.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		testEnterJIT(&env, &executable[0], false)
		checkStack()
		wg.Done()
	}()
	wg.Wait()
}

func TestEnterJIT_TrapExit(t *testing.T) {
	var env Env
	env.slots = make([]Slot, 16)
	env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))

	// Machine code:
	// MOVQ $1, 64(DI)  - set trapCode = 1 (TrapCodeUnreachable)
	// JMP *72(DI)      - jump directly to exitRIP
	funcCode := []byte{
		0x48, 0xc7, 0x47, 0x40, 0x01, 0x00, 0x00, 0x00,
		0xff, 0x67, 0x48,
	}
	executable, err := platform.AllocCode(len(funcCode))
	if err != nil {
		t.Fatalf("alloc executable: %v", err)
	}
	copy(executable, funcCode)
	if err := platform.MakeExecutable(executable); err != nil {
		t.Fatalf("make executable: %v", err)
	}
	defer platform.FreeCode(executable)

	testEnterJIT(&env, &executable[0], false)
	if env.TrapCode() != abi.TrapCodeUnreachable {
		t.Fatalf("expected TrapCodeUnreachable, got %v", env.TrapCode())
	}
}

func TestDispatchHostCall_Reentrancy(t *testing.T) {
	// Nested function machine code: returns arg0 (Slot 1 at 0(SI)) + 1
	nestedCode := []byte{
		// MOVQ 0(SI), AX
		0x48, 0x8b, 0x06,
		// ADDQ $1, AX
		0x48, 0x83, 0xc0, 0x01,
		// JMP -16(SI)
		0xff, 0x66, 0xf0,
	}
	exec, err := platform.AllocCode(len(nestedCode))
	if err != nil {
		t.Fatal(err)
	}
	copy(exec, nestedCode)
	if err := platform.MakeExecutable(exec); err != nil {
		t.Fatal(err)
	}
	defer platform.FreeCode(exec)

	var env Env
	env.slots = make([]Slot, 32)
	env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))
	env.slots[1].Scalar = 8888  // Outer slot 1
	env.slots[5].Scalar = 12345 // Outer slot 5
	outerVSP := uintptr(unsafe.Pointer(&env.slots[2]))
	env.EnvHeader.Tmp = uint64(outerVSP)
	env.EnvHeader.HostArgsPtr = uintptr(unsafe.Pointer(&env.slots[10]))
	env.EnvHeader.ActiveFunc = 42

	var innerRan bool
	callbacks := []HostFunction{
		func(e *Env, args []uint64) uint64 {
			if e.ActiveVSP() != outerVSP {
				t.Errorf("expected outer ActiveVSP %v, got %v", outerVSP, e.ActiveVSP())
			}
			if e.ActiveFunc() != 42 {
				t.Errorf("expected outer ActiveFunc 42, got %d", e.ActiveFunc())
			}
			// Stage argument for re-entrant call (writes to bumped nested slots on contiguous stack)
			e.SetArg(0, 100)
			// Execute re-entrant call into Wasm
			res, err := e.Call(exec, 99, Result64)
			if err != nil {
				t.Fatalf("re-entrant call failed: %v", err)
			}
			if res != 101 {
				t.Errorf("expected nested call to return arg0+1 = 101, got %d", res)
			}
			innerRan = true
			return res + 41 // 101 + 41 = 142
		},
	}
	env.SetHostFuncs(callbacks)
	env.HostFuncID = 0

	// Set callDepth to simulate being called from within an active Wasm call
	env.callDepth = 1
	ret := env.dispatchHostCall()
	env.callDepth = 0

	if ret != 142 {
		t.Fatalf("expected ret 142, got %d", ret)
	}
	if !innerRan {
		t.Fatalf("expected callback to run")
	}
	if env.slots[1].Scalar != 8888 {
		t.Errorf("outer slots[1] clobbered: got %d, want 8888", env.slots[1].Scalar)
	}
	if env.slots[5].Scalar != 12345 {
		t.Errorf("outer slots[5] clobbered: got %d, want 12345", env.slots[5].Scalar)
	}
	if env.ActiveFunc() != 42 {
		t.Errorf("outer ActiveFunc mismatch: got %d, want 42", env.ActiveFunc())
	}
	if eTmp := uintptr(env.Tmp); eTmp != outerVSP {
		t.Errorf("outer ActiveVSP mismatch: got %v, want %v", eTmp, outerVSP)
	}
}

//go:noinline
func nestedCall(env *Env, code []byte) {
	testEnterJIT(env, &code[0], false)
}

func BenchmarkEnterJIT(b *testing.B) {
	var env Env
	env.slots = make([]Slot, 16)
	env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))

	funcCode := []byte{
		// JMP -16(SI)
		0xff, 0x66, 0xf0,
	}
	executable, err := platform.AllocCode(len(funcCode))
	if err != nil {
		b.Fatalf("alloc executable: %v", err)
	}
	copy(executable, funcCode)
	if err := platform.MakeExecutable(executable); err != nil {
		b.Fatalf("make executable: %v", err)
	}
	defer platform.FreeCode(executable)
	executablePtr := &executable[0]

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		testEnterJIT(&env, executablePtr, false)
	}
	b.StopTimer()
}

// call_indirect reads table entries by the offsets abi gives.
func TestTableEntryLayout(t *testing.T) {
	var e TableEntry
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		{"size", unsafe.Sizeof(e), abi.TableEntrySize},
		{"CodeAddr", unsafe.Offsetof(e.CodeAddr), abi.TableEntryCodeAddr},
		{"TypeIdx", unsafe.Offsetof(e.TypeIdx), abi.TableEntryTypeIndex},
		{"Owner", unsafe.Offsetof(e.Owner), abi.TableEntryOwner},
		{"1<<shift", 1 << abi.TableEntryShift, abi.TableEntrySize},
	} {
		if c.got != c.want {
			t.Errorf("TableEntry %s is %d, abi says %d", c.name, c.got, c.want)
		}
	}
}

// testEnterJIT is enterJIT as Env.Call calls it: with the stack grown when the
// trampoline asks for room.
func testEnterJIT(e *Env, code *byte, floats bool) {
	enterJIT(e, code, floats)
	for e.EnvHeader.TrapCode == uint64(abi.TrapCodeNativeStack) {
		e.EnvHeader.TrapCode = 0
		growNativeStack()
		enterJIT(e, code, floats)
	}
}

// TestNativeStackRoom checks that a trampoline refuses to enter compiled code on a
// stack with less than nativeStackRoom below it, and that growNativeStack makes the
// room. A fault in compiled code is delivered on the goroutine's stack on Windows,
// and one that does not fit is written over the memory below it.
func TestNativeStackRoom(t *testing.T) {
	old := nativeStackRoom
	defer func() { nativeStackRoom = old }()
	// The frame growNativeStack asks for is sized for the platform's room; test with
	// the largest it can satisfy, on platforms that need none too.
	room := uintptr(nativeStackFrame - 2<<10)

	funcCode := []byte{
		// MOVQ $777, (SI)
		0x48, 0xc7, 0x06, 0x09, 0x03, 0x00, 0x00,
		// MOVL $1, AX
		0xb8, 0x01, 0x00, 0x00, 0x00,
		// JMP -16(SI)
		0xff, 0x66, 0xf0,
	}
	executable, err := platform.AllocCode(len(funcCode))
	if err != nil {
		t.Fatalf("alloc executable: %v", err)
	}
	copy(executable, funcCode)
	if err := platform.MakeExecutable(executable); err != nil {
		t.Fatalf("make executable: %v", err)
	}
	defer platform.FreeCode(executable)

	// The size of a new goroutine's stack varies (Go raises it when goroutines have
	// used deep stacks), so the refusal is tested with a room no stack has.
	done := make(chan struct{})
	go func() {
		defer close(done)
		var env Env
		env.slots = make([]Slot, 16)
		env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))

		nativeStackRoom = 1 << 40
		enterJIT(&env, &executable[0], false)
		if got := abi.TrapCode(env.EnvHeader.TrapCode); got != abi.TrapCodeNativeStack {
			t.Errorf("on a small stack: trap code %v, want TrapCodeNativeStack", got)
			return
		}
		if env.slots[1].Scalar != 0 {
			t.Errorf("the trampoline ran the code on a small stack")
		}

		env.EnvHeader.TrapCode = 0
		nativeStackRoom = room
		growNativeStack()
		enterJIT(&env, &executable[0], false)
		if got := abi.TrapCode(env.EnvHeader.TrapCode); got != abi.TrapCodeNone {
			t.Errorf("after growing: trap code %v, want none", got)
		}
		if env.slots[0].Scalar != 1 || env.slots[1].Scalar != 777 {
			t.Errorf("after growing: slots %d, %d, want 1, 777", env.slots[0].Scalar, env.slots[1].Scalar)
		}
	}()
	<-done
}

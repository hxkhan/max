package rt

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"sync"
	"testing"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/stackprobe"
)

// guardTestModule returns a module with a memory of 1 page (at most 4) and the exports
//
//	load(addr i32) i32        i32.load offset=0
//	store(addr, value i32)    i32.store offset=0
//	loadfar(addr i32) i32     i32.load offset=0x7ffffff0, beyond the guard region
//	grow(pages i32) i32       memory.grow
func guardTestModule() []byte {
	var b bytes.Buffer
	b.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})
	section := func(id byte, body ...byte) {
		b.WriteByte(id)
		b.WriteByte(byte(len(body)))
		b.Write(body)
	}
	section(1, 2, // types
		0x60, 1, 0x7f, 1, 0x7f, // (i32) -> i32
		0x60, 2, 0x7f, 0x7f, 0) // (i32, i32) -> ()
	section(3, 4, 0, 1, 0, 0) // functions
	section(5, 1, 0x01, 1, 4) // memory: min 1, max 4
	section(7, 4,             // exports
		4, 'l', 'o', 'a', 'd', 0, 0,
		5, 's', 't', 'o', 'r', 'e', 0, 1,
		7, 'l', 'o', 'a', 'd', 'f', 'a', 'r', 0, 2,
		4, 'g', 'r', 'o', 'w', 0, 3)
	bodies := [][]byte{
		{0, 0x20, 0, 0x28, 2, 0, 0x0b},
		{0, 0x20, 0, 0x20, 1, 0x36, 2, 0, 0x0b},
		{0, 0x20, 0, 0x28, 2, 0xf0, 0xff, 0xff, 0xff, 0x07, 0x0b},
		{0, 0x20, 0, 0x40, 0, 0x0b},
	}
	code := []byte{byte(len(bodies))}
	for _, body := range bodies {
		code = append(code, byte(len(body)))
		code = append(code, body...)
	}
	section(10, code...)
	return b.Bytes()
}

// newGuardedInstance compiles and instantiates guardTestModule with guard pages, or
// skips the test where they are unavailable.
func newGuardedInstance(t *testing.T) *Instance {
	t.Helper()
	if !platform.InstallFaultHandler() {
		t.Skipf("guard pages unavailable: %v", platform.FaultHandlerError())
	}
	if guardPagesOffInEnv() {
		t.Skip("guard pages turned off by the environment")
	}
	r := New()
	t.Cleanup(func() { r.Close() })
	inst, err := compile(t, r, guardTestModule(), true).Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	if !inst.Memory().raw.Guarded() {
		t.Fatal("instance memory is not guarded")
	}
	return inst
}

func wantOOB(t *testing.T, err error, fn string) {
	t.Helper()
	var trap *TrapError
	if !errors.As(err, &trap) || trap.Code != abi.TrapCodeMemoryOutOfBounds {
		t.Fatalf("got %v, want an out-of-bounds trap", err)
	}
	if len(trap.StackTrace) == 0 || trap.StackTrace[0].FuncName != fn {
		t.Fatalf("trap stack trace %v, want %s on top", trap.StackTrace, fn)
	}
}

func TestGuardPagesTrapOutOfBounds(t *testing.T) {
	inst := newGuardedInstance(t)
	load, store, loadfar, grow := inst.Func("load"), inst.Func("store"), inst.Func("loadfar"), inst.Func("grow")

	// The bounds check compares against Env.MemLen: cmp rcx, [rdi+16], or on arm64
	// ldr x0, [x19, #16].
	check := []byte{0x48, 0x3b, 0x4f, 0x10}
	if runtime.GOARCH == "arm64" {
		check = []byte{0x60, 0x0a, 0x40, 0xf9}
		// A store wider than a byte loads its last byte first: ldrb w17, [x15, #3].
		if !bytes.Contains(store.fn.Code, []byte{0xf1, 0x0d, 0x40, 0x39}) {
			t.Fatal("store does not probe its last byte")
		}
	}
	if bytes.Contains(load.fn.Code, check) || bytes.Contains(store.fn.Code, check) {
		t.Fatal("load or store kept its bounds check")
	}
	if !bytes.Contains(loadfar.fn.Code, check) {
		t.Fatal("loadfar lost its bounds check, but its offset is beyond the guard region")
	}

	if _, err := store.Call2(100, 42); err != nil {
		t.Fatal(err)
	}
	if v, err := load.Call1(100); err != nil || v != 42 {
		t.Fatalf("load(100) = %d, %v; want 42", v, err)
	}
	if v, err := load.Call1(65532); err != nil || v != 0 {
		t.Fatalf("load(65532) = %d, %v; want 0", v, err)
	}
	for _, addr := range []uint64{65533, 65536, 1 << 20, 0xfffffffc, 0xffffffff} {
		_, err := load.Call1(addr)
		wantOOB(t, err, "load")
	}
	_, err := store.Call2(65536, 1)
	wantOOB(t, err, "store")
	_, err = loadfar.Call1(16) // explicit check: the offset is beyond the guard region
	wantOOB(t, err, "loadfar")

	// The instance keeps working after traps, and growing makes the next page accessible.
	if prev, err := grow.Call1(1); err != nil || prev != 1 {
		t.Fatalf("grow(1) = %d, %v; want 1", prev, err)
	}
	if _, err := store.Call2(65536, 7); err != nil {
		t.Fatal(err)
	}
	if v, err := load.Call1(65536); err != nil || v != 7 {
		t.Fatalf("load(65536) after grow = %d, %v; want 7", v, err)
	}
	_, err = load.Call1(2 * 65536)
	wantOOB(t, err, "load")
}

func TestGuardPagesRepeatedFaults(t *testing.T) {
	load := newGuardedInstance(t).Func("load")
	for i := range 20000 {
		if _, err := load.Call1(65536 + uint64(i)); err == nil {
			t.Fatalf("fault %d did not trap", i)
		}
	}
	if v, err := load.Call1(0); err != nil || v != 0 {
		t.Fatalf("load(0) after faults = %d, %v", v, err)
	}
}

func TestGuardPagesConcurrentFaults(t *testing.T) {
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		inst := newGuardedInstance(t)
		wg.Add(1)
		go func() {
			defer wg.Done()
			load, store := inst.Func("load"), inst.Func("store")
			for i := range 5000 {
				if _, err := store.Call2(uint64(i%1000)*4, uint64(i)); err != nil {
					errs <- err
					return
				}
				if _, err := load.Call1(70000 + uint64(i)); err == nil {
					errs <- errors.New("fault did not trap")
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// The handler must leave faults outside JIT code to the Go runtime.
func TestGuardPagesGoFaultsStillPanic(t *testing.T) {
	newGuardedInstance(t)
	// Windows delivers the exception on this stack, and the Go runtime keeps less
	// room for it than a processor with AMX state needs (see TestFaultDepth).
	stackprobe.Reserve()
	defer func() {
		if recover() == nil {
			t.Fatal("nil dereference did not panic")
		}
	}()
	var p *int
	_ = *p
}

// Go passes i32 arguments as uint64; only the low 32 bits may reach compiled code, which
// uses an i32 address as a 64-bit index.
func TestGuardPagesMaskI32Arguments(t *testing.T) {
	inst := newGuardedInstance(t)
	load, store := inst.Func("load"), inst.Func("store")
	if _, err := store.Call2(0xdeadbeef_00000064, 0x1234_00000042); err != nil {
		t.Fatal(err)
	}
	if v, err := load.Call1(0xffffffff_00000064); err != nil || v != 0x42 {
		t.Fatalf("load(100 with high bits set) = %#x, %v; want 0x42", v, err)
	}
	_, err := load.Call1(0x00000001_00010000) // low bits 65536: out of bounds
	wantOOB(t, err, "load")
}

// Code compiled without guard pages checks its bounds.
func TestNoGuardPagesKeepsChecks(t *testing.T) {
	r := New()
	defer r.Close()
	inst, err := compile(t, r, guardTestModule(), false).Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	// cmp rcx, [rdi+16]: the compare with the memory's length. (On another
	// architecture the trap below is the evidence.)
	if runtime.GOARCH == "amd64" && !bytes.Contains(inst.Func("load").fn.Code, []byte{0x48, 0x3b, 0x4f, 0x10}) {
		t.Fatal("load has no bounds check")
	}
	_, err = inst.Func("load").Call1(65536)
	wantOOB(t, err, "load")
}

// Close returns a guarded stack to the pool at once; the next instance reuses it.
func TestGuardedStackRecycledOnClose(t *testing.T) {
	inst := newGuardedInstance(t)
	if inst.env.StackGuardLo == 0 {
		t.Fatal("instance stack is not guarded")
	}
	base := inst.env.StackBase()
	mod := inst.mod
	if err := inst.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := mod.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if next.env.StackBase() != base {
		// A cleanup may have pooled another stack in between; not an error.
		t.Logf("stack at %#x, not the closed instance's %#x", next.env.StackBase(), base)
	}
	store, load := next.Func("store"), next.Func("load")
	if _, err := store.Call2(8, 5); err != nil {
		t.Fatal(err)
	}
	if v, err := load.Call1(8); err != nil || v != 5 {
		t.Fatalf("load(8) = %d, %v; want 5", v, err)
	}
}

// Where guard pages are supported, a run that has not turned them off must not pass
// while silently keeping explicit checks: the handler has to install.
func TestGuardPagesInstalled(t *testing.T) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64", "linux/amd64", "darwin/amd64", "linux/arm64", "darwin/arm64", "windows/arm64":
	default:
		t.Skip("no guard pages on this platform")
	}
	if os.Getenv("MAX_GUARD_PAGES") == "0" {
		t.Skip("MAX_GUARD_PAGES=0")
	}
	if !GuardPagesAvailable() {
		t.Fatalf("guard pages are not available: %v", platform.FaultHandlerError())
	}
}

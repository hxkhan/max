package max_test

import (
	"bytes"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

// buildRecursiveCountdownModule creates a module with a single recursive function:
//
//	func countdown(n: i32) -> i32:
//	  if n == 0 { return 42 }
//	  return 1 + countdown(n - 1)
func buildRecursiveCountdownModule() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Type Section: (i32) -> i32
	var typeSec bytes.Buffer
	typeSec.WriteByte(1) // 1 type
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32)) // params: [i32]
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32)) // results: [i32]
	writeSec(&buf, wasm.SectionType, typeSec.Bytes())

	// Function Section: 1 function of type 0
	var funcSec bytes.Buffer
	funcSec.WriteByte(1)
	funcSec.WriteByte(0)
	writeSec(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Export Section: "countdown" -> func 0
	var expSec bytes.Buffer
	expSec.WriteByte(1)
	expSec.WriteByte(9)
	expSec.WriteString("countdown")
	expSec.WriteByte(0)
	expSec.WriteByte(0)
	writeSec(&buf, wasm.SectionExport, expSec.Bytes())

	// Code Section:
	var codeSec bytes.Buffer
	codeSec.WriteByte(1) // 1 function body

	var body bytes.Buffer
	body.WriteByte(0) // 0 local declarations

	// local.get 0
	body.WriteByte(byte(wasm.OpLocalGet))
	body.WriteByte(0)
	// i32.eqz
	body.WriteByte(byte(wasm.OpI32Eqz))
	// if (result i32)
	body.WriteByte(byte(wasm.OpIf))
	body.WriteByte(byte(wasm.ValTypeI32))
	//   i32.const 42
	body.WriteByte(byte(wasm.OpI32Const))
	body.WriteByte(42)
	// else
	body.WriteByte(byte(wasm.OpElse))
	//   i32.const 1
	body.WriteByte(byte(wasm.OpI32Const))
	body.WriteByte(1)
	//   local.get 0
	body.WriteByte(byte(wasm.OpLocalGet))
	body.WriteByte(0)
	//   i32.const 1
	body.WriteByte(byte(wasm.OpI32Const))
	body.WriteByte(1)
	//   i32.sub
	body.WriteByte(byte(wasm.OpI32Sub))
	//   call 0
	body.WriteByte(byte(wasm.OpCall))
	body.WriteByte(0)
	//   i32.add
	body.WriteByte(byte(wasm.OpI32Add))
	// end if
	body.WriteByte(byte(wasm.OpEnd))
	// end func
	body.WriteByte(byte(wasm.OpEnd))

	writeVarU32(&codeSec, uint32(body.Len()))
	codeSec.Write(body.Bytes())
	writeSec(&buf, wasm.SectionCode, codeSec.Bytes())

	return buf.Bytes()
}

func TestDynamicStackGrowth_DeepRecursion(t *testing.T) {
	eng, err := newGrowableStackEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	wasmBytes := buildRecursiveCountdownModule()
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("CompileModule: %v", err)
	}
	defer mod.Close()

	// Instantiate with a tiny stack of only 32 slots (512 bytes).
	// A call to countdown(500) will require ~500 frames, forcing the stack
	// to double dynamically multiple times (32 -> 64 -> 128 -> 256 -> 512 -> 1024).
	inst, err := mod.InstantiateWithConfig(max.InstanceConfig{
		InitialStackSlots: 32,
		MaxStackSlots:     1024 * 1024,
	})
	if err != nil {
		t.Fatalf("InstantiateWithConfig: %v", err)
	}
	defer inst.Close()

	fn := inst.Func("countdown")
	if fn == nil {
		t.Fatalf("func 'countdown' not found")
	}

	initialSlots := inst.StackSlots()
	if initialSlots != 32 {
		t.Fatalf("expected initial slots 32, got %d", initialSlots)
	}

	for n := uint64(0); n <= 5; n++ {
		v, err := fn.Call(n)
		t.Logf("countdown(%d) = %d (err: %v)", n, v, err)
	}

	// Deep recursion: countdown(500) -> 42 + 500 = 542
	res, err := fn.Call(500)
	if err != nil {
		t.Fatalf("countdown(500) failed: %v", err)
	}
	if res != 542 {
		t.Errorf("countdown(500) = %d, want 542", res)
	}

	after500Slots := inst.StackSlots()
	t.Logf("Stack grew from %d slots to %d slots after countdown(500)", initialSlots, after500Slots)
	if after500Slots <= initialSlots {
		t.Errorf("expected stack to grow beyond %d slots, got %d", initialSlots, after500Slots)
	}

	// Very deep recursion: countdown(5000) -> 42 + 5000 = 5042
	res, err = fn.Call(5000)
	if err != nil {
		t.Fatalf("countdown(5000) failed: %v", err)
	}
	if res != 5042 {
		t.Errorf("countdown(5000) = %d, want 5042", res)
	}

	after5000Slots := inst.StackSlots()
	t.Logf("Stack grew further to %d slots after countdown(5000)", after5000Slots)
	if after5000Slots <= after500Slots {
		t.Errorf("expected stack to grow beyond %d slots, got %d", after500Slots, after5000Slots)
	}
}

// newGrowableStackEngine returns an engine whose instances' virtual stacks start small
// and grow: guard pages give every instance a stack at its maximum size from the start.
func newGrowableStackEngine() (*max.Engine, error) {
	cfg := max.DefaultConfig()
	cfg.DisableGuardPages = true
	return max.NewEngineWithConfig(cfg)
}

func TestDynamicStackGrowth_StackOverflowTrap(t *testing.T) {
	t.Run("growable", func(t *testing.T) {
		eng, err := newGrowableStackEngine()
		if err != nil {
			t.Fatalf("NewEngine: %v", err)
		}
		defer eng.Close()
		testStackOverflowTrap(t, eng)
	})
	t.Run("default", func(t *testing.T) { // guard pages where available
		eng, err := max.NewEngine()
		if err != nil {
			t.Fatalf("NewEngine: %v", err)
		}
		defer eng.Close()
		testStackOverflowTrap(t, eng)
	})
}

func testStackOverflowTrap(t *testing.T, eng *max.Engine) {

	wasmBytes := buildRecursiveCountdownModule()
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("CompileModule: %v", err)
	}
	defer mod.Close()

	// Configure a hard ceiling of MaxStackSlots = 64
	inst, err := mod.InstantiateWithConfig(max.InstanceConfig{
		InitialStackSlots: 32,
		MaxStackSlots:     64,
	})
	if err != nil {
		t.Fatalf("InstantiateWithConfig: %v", err)
	}
	defer inst.Close()

	fn := inst.Func("countdown")
	if fn == nil {
		t.Fatalf("func 'countdown' not found")
	}

	// Calling countdown(500) with a limit of 64 slots MUST trigger a stack overflow trap!
	_, err = fn.Call(500)
	if err == nil {
		t.Fatalf("expected stack overflow trap, got success")
	}

	if !strings.Contains(err.Error(), "stack overflow") {
		t.Errorf("expected error containing 'stack overflow', got %q", err.Error())
	}

	// Verify backtrace was captured
	trapErr, ok := err.(*max.TrapError)
	if !ok {
		t.Fatalf("expected *max.TrapError, got %T", err)
	}
	if len(trapErr.StackTrace) == 0 {
		t.Fatalf("expected captured stack trace in TrapError, got empty")
	}
	t.Logf("Stack overflow trapped cleanly with %d frames:\n%s", len(trapErr.StackTrace), trapErr.Error())
}

// buildIndirectRecursiveModule creates a module with a recursive function invoked via call_indirect:
//
//	func indirect_countdown(n: i32) -> i32:
//	  if n == 0 { return 42 }
//	  return 1 + table[0](n - 1)
func buildIndirectRecursiveModule() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Type Section: type 0: (i32) -> i32
	var typeSec bytes.Buffer
	typeSec.WriteByte(1)
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	writeSec(&buf, wasm.SectionType, typeSec.Bytes())

	// Function Section: 1 function of type 0
	var funcSec bytes.Buffer
	funcSec.WriteByte(1)
	funcSec.WriteByte(0)
	writeSec(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Table Section: 1 table of funcref (0x70), initial size 1
	var tabSec bytes.Buffer
	tabSec.WriteByte(1)
	tabSec.WriteByte(0x70)
	tabSec.WriteByte(0)
	writeVarU32(&tabSec, 1)
	writeSec(&buf, wasm.SectionTable, tabSec.Bytes())

	// Export Section: "indirect_countdown" -> func 0
	var expSec bytes.Buffer
	expSec.WriteByte(1)
	expSec.WriteByte(18)
	expSec.WriteString("indirect_countdown")
	expSec.WriteByte(0)
	expSec.WriteByte(0)
	writeSec(&buf, wasm.SectionExport, expSec.Bytes())

	// Element Section: populate table[0] with func 0
	var elemSec bytes.Buffer
	elemSec.WriteByte(1)
	elemSec.WriteByte(0) // table index 0
	elemSec.WriteByte(byte(wasm.OpI32Const))
	elemSec.WriteByte(0)
	elemSec.WriteByte(byte(wasm.OpEnd))
	elemSec.WriteByte(1) // 1 element
	elemSec.WriteByte(0) // func index 0
	writeSec(&buf, wasm.SectionElement, elemSec.Bytes())

	// Code Section:
	var codeSec bytes.Buffer
	codeSec.WriteByte(1)

	var body bytes.Buffer
	body.WriteByte(0) // 0 local declarations

	// local.get 0
	body.WriteByte(byte(wasm.OpLocalGet))
	body.WriteByte(0)
	// i32.eqz
	body.WriteByte(byte(wasm.OpI32Eqz))
	// if (result i32)
	body.WriteByte(byte(wasm.OpIf))
	body.WriteByte(byte(wasm.ValTypeI32))
	//   i32.const 42
	body.WriteByte(byte(wasm.OpI32Const))
	body.WriteByte(42)
	// else
	body.WriteByte(byte(wasm.OpElse))
	//   local.get 0
	body.WriteByte(byte(wasm.OpLocalGet))
	body.WriteByte(0)
	//   i32.const 1
	body.WriteByte(byte(wasm.OpI32Const))
	body.WriteByte(1)
	//   i32.sub
	body.WriteByte(byte(wasm.OpI32Sub))
	//   i32.const 0 (table index)
	body.WriteByte(byte(wasm.OpI32Const))
	body.WriteByte(0)
	//   call_indirect type 0, table 0
	body.WriteByte(byte(wasm.OpCallIndirect))
	body.WriteByte(0)
	body.WriteByte(0)
	//   i32.const 1
	body.WriteByte(byte(wasm.OpI32Const))
	body.WriteByte(1)
	//   i32.add
	body.WriteByte(byte(wasm.OpI32Add))
	// end if
	body.WriteByte(byte(wasm.OpEnd))
	// end func
	body.WriteByte(byte(wasm.OpEnd))

	writeVarU32(&codeSec, uint32(body.Len()))
	codeSec.Write(body.Bytes())
	writeSec(&buf, wasm.SectionCode, codeSec.Bytes())

	return buf.Bytes()
}

func TestDynamicStackGrowth_IndirectCall(t *testing.T) {
	eng, err := newGrowableStackEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	wasmBytes := buildIndirectRecursiveModule()
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()

	// Start with a small stack of 32 slots.
	inst, err := mod.InstantiateWithConfig(max.InstanceConfig{
		InitialStackSlots: 32,
		MaxStackSlots:     1024 * 1024,
	})
	if err != nil {
		t.Fatalf("InstantiateWithConfig: %v", err)
	}
	defer inst.Close()

	fn := inst.Func("indirect_countdown")
	if fn == nil {
		t.Fatalf("func 'indirect_countdown' not found")
	}

	initialSlots := inst.StackSlots()

	for n := uint64(0); n <= 5; n++ {
		v, err := fn.Call(n)
		t.Logf("indirect_countdown(%d) = %d (err: %v)", n, v, err)
	}

	// Deep indirect recursion: indirect_countdown(600) -> 42 + 600 = 642
	res, err := fn.Call(600)
	if err != nil {
		t.Fatalf("indirect_countdown(600) failed: %v", err)
	}
	if res != 642 {
		t.Errorf("indirect_countdown(600) = %d, want 642", res)
	}

	afterSlots := inst.StackSlots()
	t.Logf("Stack grew dynamically from %d slots to %d slots during indirect recursion", initialSlots, afterSlots)
	if afterSlots <= initialSlots {
		t.Errorf("expected stack to grow beyond %d slots, got %d", initialSlots, afterSlots)
	}
}

// With guard pages the virtual stack is at its maximum size from the start and a call
// past its end faults in the guard region after it.
func TestGuardedStackOverflow(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	mod, err := eng.Compile(buildRecursiveCountdownModule())
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Close()
	inst, err := mod.InstantiateWithConfig(max.InstanceConfig{MaxStackSlots: 4096})
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	if inst.StackSlots() != 4096 {
		t.Skipf("stack has %d slots: growable, so no guard pages", inst.StackSlots())
	}
	fn := inst.Func("countdown")
	for i := range 200 {
		_, err := fn.Call(1_000_000 + uint64(i))
		trapErr, ok := err.(*max.TrapError)
		if !ok || trapErr.Code != max.TrapCodeStackOverflow {
			t.Fatalf("call %d: got %v, want a stack overflow trap", i, err)
		}
		if n := len(trapErr.StackTrace); n < 100 {
			t.Fatalf("stack trace has %d frames, want the whole recursion", n)
		}
		for _, f := range trapErr.StackTrace {
			if f.FuncName != "countdown" {
				t.Fatalf("stack trace frame %v, want countdown", f)
			}
		}
	}
	if v, err := fn.Call(10); err != nil || v != 52 {
		t.Fatalf("countdown(10) after overflows = %d, %v; want 52", v, err)
	}
}

// The CPU profiler interrupts threads running Wasm: on Linux with SIGPROF, on Windows by
// suspending them. The Go runtime must cope with whatever state JIT code is in.
func TestProfilerInterruptsWasm(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	mod, err := eng.Compile(buildRecursiveCountdownModule())
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Close()
	var prof bytes.Buffer
	if err := pprof.StartCPUProfile(&prof); err != nil {
		t.Skipf("cannot profile: %v", err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			inst, err := mod.Instantiate()
			if err != nil {
				t.Error(err)
				return
			}
			defer inst.Close()
			fn := inst.Func("countdown")
			for start := time.Now(); time.Since(start) < 300*time.Millisecond; {
				if v, err := fn.Call(2000); err != nil || v != 2042 {
					t.Errorf("countdown(2000) = %d, %v", v, err)
					return
				}
			}
		}()
	}
	wg.Wait()
	pprof.StopCPUProfile()
	if prof.Len() == 0 {
		t.Fatal("empty profile")
	}
}

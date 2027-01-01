package max_test

import (
	"bytes"
	"errors"
	"sync"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

func TestOneShotInstantiate(t *testing.T) {
	inst, err := max.InstantiateFile("examples/math.wasm")
	if err != nil {
		t.Fatalf("InstantiateFile failed: %v", err)
	}
	defer inst.Close()

	fn := inst.Func("add")
	if fn == nil {
		t.Fatal("func 'add' not found")
	}

	res, err := fn.Call2(17, 25)
	if err != nil {
		t.Fatalf("call add failed: %v", err)
	}
	if res != 42 {
		t.Fatalf("expected 42, got %d", res)
	}
}

func TestCompileOnceInstantiateMultiple(t *testing.T) {
	engine, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer engine.Close()

	mod, err := engine.CompileFile("examples/math.wasm")
	if err != nil {
		t.Fatalf("CompileFile failed: %v", err)
	}
	defer mod.Close()

	// Instantiate multiple independent instances from the same compiled module
	inst1, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("instantiate 1 failed: %v", err)
	}
	defer inst1.Close()

	inst2, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("instantiate 2 failed: %v", err)
	}
	defer inst2.Close()

	fn1 := inst1.Func("add")
	fn2 := inst2.Func("add")

	res1, err := fn1.Call2(10, 20)
	if err != nil || res1 != 30 {
		t.Fatalf("inst1 call failed: res=%d, err=%v", res1, err)
	}

	res2, err := fn2.Call2(100, 200)
	if err != nil || res2 != 300 {
		t.Fatalf("inst2 call failed: res=%d, err=%v", res2, err)
	}
}

func TestConcurrentInstances(t *testing.T) {
	engine, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer engine.Close()

	mod, err := engine.CompileFile("examples/math.wasm")
	if err != nil {
		t.Fatalf("CompileFile failed: %v", err)
	}
	defer mod.Close()

	const numGoroutines = 16
	const numIterations = 100
	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	for g := 0; g < numGoroutines; g++ {
		go func(gid int) {
			defer wg.Done()
			inst, err := mod.Instantiate()
			if err != nil {
				t.Errorf("goroutine %d instantiate failed: %v", gid, err)
				return
			}
			defer inst.Close()

			collatz := inst.Func("collatz")
			if collatz == nil {
				t.Errorf("goroutine %d func collatz not found", gid)
				return
			}

			for i := 0; i < numIterations; i++ {
				steps, err := collatz.Call1(27)
				if err != nil {
					t.Errorf("goroutine %d call collatz failed: %v", gid, err)
					return
				}
				if steps != 111 {
					t.Errorf("goroutine %d expected 111, got %d", gid, steps)
					return
				}
			}
		}(g)
	}

	wg.Wait()
}

func TestMemoryIsolation(t *testing.T) {
	engine, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer engine.Close()

	engine.NewHostModule("env").
		ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			return args[0] + args[1]
		})
	mod, err := engine.CompileFile("benchmark/benchmark.wasm")
	if err != nil {
		t.Fatalf("CompileFile failed: %v", err)
	}
	defer mod.Close()

	inst1, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("instantiate 1: %v", err)
	}
	defer inst1.Close()

	inst2, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("instantiate 2: %v", err)
	}
	defer inst2.Close()

	mem1 := inst1.Memory()
	mem2 := inst2.Memory()

	// Write value to inst1 memory
	if err := mem1.WriteUint32(100, 0x12345678); err != nil {
		t.Fatalf("write mem1 failed: %v", err)
	}

	// Verify inst1 has the written value
	val1, err := mem1.ReadUint32(100)
	if err != nil || val1 != 0x12345678 {
		t.Fatalf("expected 0x12345678 in mem1, got 0x%x, err: %v", val1, err)
	}

	// Verify inst2 memory is untouched (should be 0)
	val2, err := mem2.ReadUint32(100)
	if err != nil || val2 != 0 {
		t.Fatalf("expected 0 in mem2, got 0x%x, err: %v", val2, err)
	}
}

func TestMemoryAccessors(t *testing.T) {
	mem := max.NewMemory(1, 2) // 1 min page (65536 bytes)

	if mem.Size() != 1 {
		t.Fatalf("expected size 1, got %d", mem.Size())
	}
	if mem.DataSize() != 65536 {
		t.Fatalf("expected data size 65536, got %d", mem.DataSize())
	}

	// Uint8
	if err := mem.WriteUint8(10, 0xAB); err != nil {
		t.Fatalf("WriteUint8: %v", err)
	}
	if u8, err := mem.ReadUint8(10); err != nil || u8 != 0xAB {
		t.Fatalf("ReadUint8: %x, %v", u8, err)
	}

	// Uint16
	if err := mem.WriteUint16(20, 0xCDEF); err != nil {
		t.Fatalf("WriteUint16Le: %v", err)
	}
	if u16, err := mem.ReadUint16(20); err != nil || u16 != 0xCDEF {
		t.Fatalf("ReadUint16Le: %x, %v", u16, err)
	}

	// Uint32
	if err := mem.WriteUint32(30, 0x12345678); err != nil {
		t.Fatalf("WriteUint32Le: %v", err)
	}
	if u32, err := mem.ReadUint32(30); err != nil || u32 != 0x12345678 {
		t.Fatalf("ReadUint32Le: %x, %v", u32, err)
	}

	// Uint64
	if err := mem.WriteUint64(40, 0x0123456789ABCDEF); err != nil {
		t.Fatalf("WriteUint64Le: %v", err)
	}
	if u64, err := mem.ReadUint64(40); err != nil || u64 != 0x0123456789ABCDEF {
		t.Fatalf("ReadUint64Le: %x, %v", u64, err)
	}

	// Float32
	f32Val := float32(3.14159)
	if err := mem.WriteFloat32(50, f32Val); err != nil {
		t.Fatalf("WriteFloat32Le: %v", err)
	}
	if f32, err := mem.ReadFloat32(50); err != nil || f32 != f32Val {
		t.Fatalf("ReadFloat32Le: %f, %v", f32, err)
	}

	// Float64
	f64Val := float64(2.718281828459)
	if err := mem.WriteFloat64(60, f64Val); err != nil {
		t.Fatalf("WriteFloat64Le: %v", err)
	}
	if f64, err := mem.ReadFloat64(60); err != nil || f64 != f64Val {
		t.Fatalf("ReadFloat64Le: %f, %v", f64, err)
	}

	// Block Read & Write
	data := []byte("Hello, WebAssembly!")
	if err := mem.Write(100, data); err != nil {
		t.Fatalf("Write bytes: %v", err)
	}
	readBack, err := mem.Read(100, uint32(len(data)))
	if err != nil || string(readBack) != string(data) {
		t.Fatalf("Read bytes: %q, %v", string(readBack), err)
	}

	// View
	view, err := mem.View(100, uint32(len(data)))
	if err != nil || string(view) != string(data) {
		t.Fatalf("View: %q, %v", string(view), err)
	}
	if cap(view) != len(data) {
		t.Fatalf("View cap = %d, want %d", cap(view), len(data))
	}

	// Strings and un-suffixed accessors
	if err := mem.WriteString(200, "WasmString"); err != nil {
		t.Fatalf("WriteString: %v", err)
	}
	if s, err := mem.ReadString(200, 10); err != nil || s != "WasmString" {
		t.Fatalf("ReadString: %q, %v", s, err)
	}

	if err := mem.WriteUint16(220, 0x1234); err != nil {
		t.Fatalf("WriteUint16: %v", err)
	}
	if u16, err := mem.ReadUint16(220); err != nil || u16 != 0x1234 {
		t.Fatalf("ReadUint16: %x, %v", u16, err)
	}

	if err := mem.WriteUint32(230, 0xAABBCCDD); err != nil {
		t.Fatalf("WriteUint32: %v", err)
	}
	if u32, err := mem.ReadUint32(230); err != nil || u32 != 0xAABBCCDD {
		t.Fatalf("ReadUint32: %x, %v", u32, err)
	}

	if err := mem.WriteUint64(240, 0x1122334455667788); err != nil {
		t.Fatalf("WriteUint64: %v", err)
	}
	if u64, err := mem.ReadUint64(240); err != nil || u64 != 0x1122334455667788 {
		t.Fatalf("ReadUint64: %x, %v", u64, err)
	}

	if err := mem.WriteFloat32(250, 1.5); err != nil {
		t.Fatalf("WriteFloat32: %v", err)
	}
	if f32, err := mem.ReadFloat32(250); err != nil || f32 != 1.5 {
		t.Fatalf("ReadFloat32: %f, %v", f32, err)
	}

	if err := mem.WriteFloat64(260, 3.5); err != nil {
		t.Fatalf("WriteFloat64: %v", err)
	}
	if f64, err := mem.ReadFloat64(260); err != nil || f64 != 3.5 {
		t.Fatalf("ReadFloat64: %f, %v", f64, err)
	}

	// Bounds checks
	if _, err := mem.ReadUint32(65534); !errors.Is(err, max.ErrOutOfBounds) {
		t.Fatalf("expected ErrOutOfBounds reading uint32 at 65534, got: %v", err)
	}
	if err := mem.WriteUint64(65530, 1); !errors.Is(err, max.ErrOutOfBounds) {
		t.Fatalf("expected ErrOutOfBounds writing uint64 at 65530, got: %v", err)
	}

	// Grow
	prev, err := mem.Grow(1)
	if err != nil || prev != 1 {
		t.Fatalf("grow failed: prev=%d, err=%v", prev, err)
	}
	if mem.Size() != 2 {
		t.Fatalf("expected size 2 after grow, got %d", mem.Size())
	}
}

func TestZeroAllocations(t *testing.T) {
	inst, err := max.InstantiateFile("examples/math.wasm")
	if err != nil {
		t.Fatalf("InstantiateFile: %v", err)
	}
	defer inst.Close()

	addFn := inst.Func("add")
	allocs := testing.AllocsPerRun(1000, func() {
		res, err := addFn.Call2(15, 27)
		if err != nil || res != 42 {
			t.Fatalf("unexpected call result: %d, err=%v", res, err)
		}
	})

	if allocs != 0 {
		t.Fatalf("expected 0 allocs/op, got %f", allocs)
	}
}

func TestArgumentCountValidation(t *testing.T) {
	inst, err := max.InstantiateFile("examples/math.wasm")
	if err != nil {
		t.Fatalf("InstantiateFile: %v", err)
	}
	defer inst.Close()

	addFn := inst.Func("add")
	if addFn == nil {
		t.Fatal("func 'add' not found")
	}

	// add expects 2 arguments
	if _, err := addFn.Call0(); err == nil {
		t.Fatal("expected error calling Call0 on 2-param func")
	}
	if _, err := addFn.Call1(10); err == nil {
		t.Fatal("expected error calling Call1 on 2-param func")
	}
	if _, err := addFn.Call3(10, 20, 30); err == nil {
		t.Fatal("expected error calling Call3 on 2-param func")
	}
	if _, err := addFn.Call4(10, 20, 30, 40); err == nil {
		t.Fatal("expected error calling Call4 on 2-param func")
	}
	if _, err := addFn.Call(10); err == nil {
		t.Fatal("expected error calling Call(1) on 2-param func")
	}
	if _, err := addFn.Call(10, 20, 30); err == nil {
		t.Fatal("expected error calling Call(3) on 2-param func")
	}

	// Valid calls must succeed
	res2, err := addFn.Call2(20, 22)
	if err != nil || res2 != 42 {
		t.Fatalf("Call2 failed: got %d, err %v", res2, err)
	}
	resSlice, err := addFn.Call(20, 22)
	if err != nil || resSlice != 42 {
		t.Fatalf("Call failed: got %d, err %v", resSlice, err)
	}
}

func TestModule_ImportsAndExportsMetadata(t *testing.T) {
	engine, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer engine.Close()

	mod, err := engine.CompileFile("benchmark/benchmark.wasm")
	if err != nil {
		t.Fatalf("CompileFile failed: %v", err)
	}
	defer mod.Close()

	// Check Imports()
	imports := mod.Imports()
	if len(imports) == 0 {
		t.Fatalf("expected imports in benchmark.wasm, got 0")
	}
	var foundHostAdd bool
	for _, imp := range imports {
		if imp.Module == "env" && imp.Name == "host_add" {
			foundHostAdd = true
			if imp.Kind != max.ExternalKindFunc {
				t.Errorf("expected host_add to have ExternalKindFunc, got %v", imp.Kind)
			}
			if imp.FuncType == nil {
				t.Fatalf("expected non-nil FuncType for host_add")
			}
			if len(imp.FuncType.Params) != 2 || imp.FuncType.Params[0] != max.ValTypeI64 {
				t.Errorf("expected 2 i64 params for host_add, got %+v", imp.FuncType.Params)
			}
			if len(imp.FuncType.Results) != 1 || imp.FuncType.Results[0] != max.ValTypeI64 {
				t.Errorf("expected 1 i64 result for host_add, got %+v", imp.FuncType.Results)
			}
		}
	}
	if !foundHostAdd {
		t.Errorf("did not find env.host_add in mod.Imports()")
	}

	// Check Exports()
	exports := mod.Exports()
	if len(exports) == 0 {
		t.Fatalf("expected exports in benchmark.wasm, got 0")
	}
	exp, ok := mod.Export("add")
	if !ok {
		t.Fatalf("export 'add' not found")
	}
	if exp.Kind != max.ExternalKindFunc {
		t.Errorf("expected 'add' to have ExternalKindFunc, got %v", exp.Kind)
	}
	if exp.FuncType == nil {
		t.Fatalf("expected non-nil FuncType for export 'add'")
	}
	if len(exp.FuncType.Params) != 2 || len(exp.FuncType.Results) != 1 {
		t.Errorf("expected 'add' to have (i64, i64) -> i64, got %+v", exp.FuncType)
	}
}

var errHostCustomTrap = errors.New("custom host error that must propagate across modules")

func buildSingleImportCallWasm(impMod, impName, expName string) []byte {
	types := []max.FuncType{
		{Params: nil, Results: []max.ValType{max.ValTypeI64}},
	}
	imports := []struct {
		mod     string
		name    string
		typeIdx uint32
	}{
		{mod: impMod, name: impName, typeIdx: 0},
	}
	var body bytes.Buffer
	body.WriteByte(byte(wasm.OpCall))
	putUleb128(&body, 0)
	body.WriteByte(byte(wasm.OpEnd))

	funcs := []struct {
		name    string
		typeIdx uint32
		body    []byte
	}{
		{name: expName, typeIdx: 0, body: body.Bytes()},
	}

	return buildTestWasm(types, imports, funcs, 0, nil)
}

func TestCrossInstance_PreserveHostTrap(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer eng.Close()

	// Host module exporting fail_func
	eng.NewHostModule("env").
		ExportFunc("fail_func", nil, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			c.Trap(errHostCustomTrap)
			return 0
		})

	// Module A imports env.fail_func, exports call_fail
	modABytes := buildSingleImportCallWasm("env", "fail_func", "call_fail")
	instA, err := eng.InstantiateNamed(modABytes, "modA")
	if err != nil {
		t.Fatalf("instantiate modA: %v", err)
	}
	defer instA.Close()

	// Module B imports modA.call_fail, exports run_b
	modBBytes := buildSingleImportCallWasm("modA", "call_fail", "run_b")
	instB, err := eng.InstantiateNamed(modBBytes, "modB")
	if err != nil {
		t.Fatalf("instantiate modB: %v", err)
	}
	defer instB.Close()

	// Call run_b on Module B -> calls Module A -> calls env.fail_func
	_, err = instB.Func("run_b").Call0()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !errors.Is(err, errHostCustomTrap) && err.Error() != errHostCustomTrap.Error() {
		t.Fatalf("expected exact host error %q, got: %v", errHostCustomTrap, err)
	}
}

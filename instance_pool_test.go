package max_test

import (
	"bytes"
	"sync"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
)

// buildStatefulModule creates a module with:
// - Memory: 1 min page (64 KB) with an active data segment writing "HELLO" at offset 16
// - Global: mutable i32 global $g (init = 100)
// - Func $get_global: () -> i32
// - Func $set_global: (i32) -> ()
// - Func $read_byte: (i32) -> i32
// - Func $write_byte: (i32, i32) -> ()
func buildStatefulModule() []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})

	// Type Section:
	// Type 0: () -> i32
	// Type 1: (i32) -> ()
	// Type 2: (i32) -> i32
	// Type 3: (i32, i32) -> ()
	var typeSec bytes.Buffer
	typeSec.WriteByte(4) // 4 types
	// Type 0: () -> i32
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(0)
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	// Type 1: (i32) -> ()
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	typeSec.WriteByte(0)
	// Type 2: (i32) -> i32
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	typeSec.WriteByte(1)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	// Type 3: (i32, i32) -> ()
	typeSec.WriteByte(0x60)
	typeSec.WriteByte(2)
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	typeSec.WriteByte(byte(wasm.ValTypeI32))
	typeSec.WriteByte(0)
	writeSec(&buf, wasm.SectionType, typeSec.Bytes())

	// Function Section: 4 functions
	var funcSec bytes.Buffer
	funcSec.WriteByte(4)
	funcSec.WriteByte(0) // get_global: type 0
	funcSec.WriteByte(1) // set_global: type 1
	funcSec.WriteByte(2) // read_byte: type 2
	funcSec.WriteByte(3) // write_byte: type 3
	writeSec(&buf, wasm.SectionFunction, funcSec.Bytes())

	// Memory Section: 1 page min
	var memSec bytes.Buffer
	memSec.WriteByte(1)
	memSec.WriteByte(0) // limits: no max
	writeVarU32(&memSec, 1)
	writeSec(&buf, wasm.SectionMemory, memSec.Bytes())

	// Global Section: 1 mutable i32 global, init = 42
	var globSec bytes.Buffer
	globSec.WriteByte(1)
	globSec.WriteByte(byte(wasm.ValTypeI32))
	globSec.WriteByte(1) // mutable
	globSec.WriteByte(byte(wasm.OpI32Const))
	globSec.WriteByte(42)
	globSec.WriteByte(byte(wasm.OpEnd))
	writeSec(&buf, wasm.SectionGlobal, globSec.Bytes())

	// Export Section:
	var expSec bytes.Buffer
	expSec.WriteByte(5)
	expSec.WriteByte(10)
	expSec.WriteString("get_global")
	expSec.WriteByte(0)
	expSec.WriteByte(0)
	expSec.WriteByte(10)
	expSec.WriteString("set_global")
	expSec.WriteByte(0)
	expSec.WriteByte(1)
	expSec.WriteByte(9)
	expSec.WriteString("read_byte")
	expSec.WriteByte(0)
	expSec.WriteByte(2)
	expSec.WriteByte(10)
	expSec.WriteString("write_byte")
	expSec.WriteByte(0)
	expSec.WriteByte(3)
	expSec.WriteByte(6)
	expSec.WriteString("memory")
	expSec.WriteByte(2)
	expSec.WriteByte(0)
	writeSec(&buf, wasm.SectionExport, expSec.Bytes())

	// Data Section: active data segment writing "HELLO" at offset 16
	var dataSec bytes.Buffer
	dataSec.WriteByte(1)
	dataSec.WriteByte(0) // memory 0
	dataSec.WriteByte(byte(wasm.OpI32Const))
	dataSec.WriteByte(16)
	dataSec.WriteByte(byte(wasm.OpEnd))
	helloBytes := []byte("HELLO")
	writeVarU32(&dataSec, uint32(len(helloBytes)))
	dataSec.Write(helloBytes)

	// Code Section:
	var codeSec bytes.Buffer
	codeSec.WriteByte(4)

	// get_global: global.get 0, end
	var bGet bytes.Buffer
	bGet.WriteByte(0)
	bGet.WriteByte(byte(wasm.OpGlobalGet))
	bGet.WriteByte(0)
	bGet.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bGet.Len()))
	codeSec.Write(bGet.Bytes())

	// set_global: local.get 0, global.set 0, end
	var bSet bytes.Buffer
	bSet.WriteByte(0)
	bSet.WriteByte(byte(wasm.OpLocalGet))
	bSet.WriteByte(0)
	bSet.WriteByte(byte(wasm.OpGlobalSet))
	bSet.WriteByte(0)
	bSet.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bSet.Len()))
	codeSec.Write(bSet.Bytes())

	// read_byte: local.get 0, i32.load8_u 0 0, end
	var bRead bytes.Buffer
	bRead.WriteByte(0)
	bRead.WriteByte(byte(wasm.OpLocalGet))
	bRead.WriteByte(0)
	bRead.WriteByte(byte(wasm.OpI32Load8U))
	bRead.WriteByte(0)
	bRead.WriteByte(0)
	bRead.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bRead.Len()))
	codeSec.Write(bRead.Bytes())

	// write_byte: local.get 0, local.get 1, i32.store8 0 0, end
	var bWrite bytes.Buffer
	bWrite.WriteByte(0)
	bWrite.WriteByte(byte(wasm.OpLocalGet))
	bWrite.WriteByte(0)
	bWrite.WriteByte(byte(wasm.OpLocalGet))
	bWrite.WriteByte(1)
	bWrite.WriteByte(byte(wasm.OpI32Store8))
	bWrite.WriteByte(0)
	bWrite.WriteByte(0)
	bWrite.WriteByte(byte(wasm.OpEnd))
	writeVarU32(&codeSec, uint32(bWrite.Len()))
	codeSec.Write(bWrite.Bytes())

	writeSec(&buf, wasm.SectionCode, codeSec.Bytes())
	// The data section comes after the code.
	writeSec(&buf, wasm.SectionData, dataSec.Bytes())

	return buf.Bytes()
}

func TestInstance_Reset(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	wasmBytes := buildStatefulModule()
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()

	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatalf("Instantiate: %v", err)
	}
	defer inst.Close()

	getGlob := inst.Func("get_global")
	setGlob := inst.Func("set_global")
	readByte := inst.Func("read_byte")
	writeByte := inst.Func("write_byte")

	// Verify initial states:
	// - Global is 42
	// - Byte at offset 16 is 'H' (0x48)
	gVal, _ := getGlob.Call0()
	if gVal != 42 {
		t.Fatalf("initial global = %d, want 42", gVal)
	}
	bVal, _ := readByte.Call(16)
	if bVal != 'H' {
		t.Fatalf("initial byte[16] = %c, want 'H'", bVal)
	}

	// Mutate state:
	// - Change global to 9999
	// - Overwrite byte 16 with 'X'
	// - Write byte 100 with 'Z'
	if _, err := setGlob.Call(9999); err != nil {
		t.Fatalf("set_global: %v", err)
	}
	if _, err := writeByte.Call(16, 'X'); err != nil {
		t.Fatalf("write_byte: %v", err)
	}
	if _, err := writeByte.Call(100, 'Z'); err != nil {
		t.Fatalf("write_byte: %v", err)
	}

	// Verify mutations took effect
	gMut, _ := getGlob.Call0()
	if gMut != 9999 {
		t.Fatalf("mutated global = %d, want 9999", gMut)
	}
	bMut16, _ := readByte.Call(16)
	if bMut16 != 'X' {
		t.Fatalf("mutated byte[16] = %c, want 'X'", bMut16)
	}
	bMut100, _ := readByte.Call(100)
	if bMut100 != 'Z' {
		t.Fatalf("mutated byte[100] = %c, want 'Z'", bMut100)
	}

	// Reset the instance!
	if err := inst.Reset(); err != nil {
		t.Fatalf("inst.Reset() failed: %v", err)
	}

	// Verify everything returned to initial pristine state:
	// - Global is back to 42!
	// - Byte 16 is back to 'H'!
	// - Byte 100 is cleared back to 0!
	gReset, _ := getGlob.Call0()
	if gReset != 42 {
		t.Errorf("after reset global = %d, want 42", gReset)
	}
	bReset16, _ := readByte.Call(16)
	if bReset16 != 'H' {
		t.Errorf("after reset byte[16] = %c, want 'H'", bReset16)
	}
	bReset100, _ := readByte.Call(100)
	if bReset100 != 0 {
		t.Errorf("after reset byte[100] = %d, want 0", bReset100)
	}
}

func TestInstancePool_Concurrent(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	wasmBytes := buildStatefulModule()
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()

	pool := mod.NewPool()

	const numWorkers = 10
	const iterationsPerWorker = 100

	var wg sync.WaitGroup
	wg.Add(numWorkers)

	for w := 0; w < numWorkers; w++ {
		go func(workerID int) {
			defer wg.Done()
			for i := 0; i < iterationsPerWorker; i++ {
				inst, err := pool.Get()
				if err != nil {
					t.Error(err)
					return
				}

				getGlob := inst.Func("get_global")
				setGlob := inst.Func("set_global")
				readByte := inst.Func("read_byte")
				writeByte := inst.Func("write_byte")

				// In clean state, global must ALWAYS be 42, byte 16 must be 'H', byte 100 must be 0!
				g, _ := getGlob.Call0()
				if g != 42 {
					t.Errorf("worker %d iter %d: expected clean global 42, got %d", workerID, i, g)
				}
				b16, _ := readByte.Call(16)
				if b16 != 'H' {
					t.Errorf("worker %d iter %d: expected clean byte[16]='H', got %c", workerID, i, b16)
				}

				// Mutate
				setGlob.Call(uint64(workerID*1000 + i))
				writeByte.Call(16, uint64('A'+(workerID%26)))

				// Put back into pool (auto-resets)
				pool.Put(inst)
			}
		}(w)
	}

	wg.Wait()
}

func TestInstancePool_RunHelper(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer eng.Close()

	wasmBytes := buildStatefulModule()
	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	defer mod.Close()

	pool := mod.NewPool()

	err = pool.Run(func(inst *max.Instance) error {
		getGlob := inst.Func("get_global")
		val, err := getGlob.Call0()
		if err != nil {
			return err
		}
		if val != 42 {
			t.Errorf("got %d, want 42", val)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("pool.Run: %v", err)
	}

	// Test NewPoolWithConfig
	poolWithCfg := mod.NewPoolWithConfig(max.InstanceConfig{Data: "custom_context"})
	inst, err := poolWithCfg.Get()
	if err != nil {
		t.Fatal(err)
	}
	if inst.Data() != "custom_context" {
		t.Errorf("got inst.Data() = %v, want custom_context", inst.Data())
	}
	poolWithCfg.Put(inst)
}

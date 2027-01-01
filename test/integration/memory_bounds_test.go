package integration_test

import (
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"os"
	"os/exec"
	"testing"
)

func TestMemoryBoundsInBoundsBoundary(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	// store(addr, val): (local.get 0) (local.get 1) (i32.store offset=0 align=2)
	sigStore := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}}
	bodyStore := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpLocalGet), 1,
		byte(wasm.OpI32Store), 2, 0,
	}

	// load(addr): (local.get 0) (i32.load offset=0 align=2)
	sigLoad := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}}
	bodyLoad := []byte{
		byte(wasm.OpLocalGet), 0,
		byte(wasm.OpI32Load), 2, 0,
	}

	instStore, err := r.InstantiateNamed(buildWasmWithMem("store", sigStore, bodyStore, 1, 0, 0, nil), "b_store")
	if err != nil {
		t.Fatalf("Instantiate store: %v", err)
	}
	instLoad, err := r.InstantiateNamed(buildWasmWithMem("load", sigLoad, bodyLoad, 1, 0, 0, nil), "b_load")
	if err != nil {
		t.Fatalf("Instantiate load: %v", err)
	}

	instLoad.SetMemory(instStore.Memory())

	fnStore := instStore.Func("store")
	fnLoad := instLoad.Func("load")

	// 1 page = 65536 bytes. Max valid 4-byte address is 65536 - 4 = 65532.
	const edgeAddr = 65536 - 4
	const val = 0x12345678

	if _, err := fnStore.Call(edgeAddr, val); err != nil {
		t.Fatalf("store at edge address %d failed: %v", edgeAddr, err)
	}

	got, err := fnLoad.Call(edgeAddr)
	if err != nil {
		t.Fatalf("load at edge address %d failed: %v", edgeAddr, err)
	}
	if uint32(got) != val {
		t.Fatalf("load at edge address got %x, want %x", got, val)
	}
}

func TestMemoryBoundsTrap(t *testing.T) {
	if os.Getenv("TEST_OOB_TRAP") == "1" {
		r, _ := max.NewEngine()
		sigLoad := max.FuncType{Params: []max.ValType{max.ValTypeI32}, Results: []max.ValType{max.ValTypeI32}}
		bodyLoad := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpI32Load), 2, 0,
		}
		inst, _ := r.InstantiateNamed(buildWasmWithMem("load", sigLoad, bodyLoad, 1, 0, 0, nil), "oob")
		fn := inst.Func("load")
		// 65533 + 4 = 65537 > 65536 (1 page), must trap!
		if _, err := fn.Call(65533); err != nil {
			os.Exit(2)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestMemoryBoundsTrap$")
	cmd.Env = append(os.Environ(), "TEST_OOB_TRAP=1")
	err := cmd.Run()
	if err == nil {
		t.Fatalf("expected out-of-bounds memory load to trap/crash, but process exited cleanly")
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		t.Logf("Process correctly trapped out-of-bounds access with status: %v", exitErr)
	} else {
		t.Fatalf("expected ExitError, got: %v", err)
	}
}

func TestMemoryBoundsStoreTrap(t *testing.T) {
	if os.Getenv("TEST_OOB_STORE_TRAP") == "1" {
		r, _ := max.NewEngine()
		sigStore := max.FuncType{Params: []max.ValType{max.ValTypeI32, max.ValTypeI32}}
		bodyStore := []byte{
			byte(wasm.OpLocalGet), 0,
			byte(wasm.OpLocalGet), 1,
			byte(wasm.OpI32Store), 2, 0,
		}
		inst, _ := r.InstantiateNamed(buildWasmWithMem("store", sigStore, bodyStore, 1, 0, 0, nil), "oob_store")
		fn := inst.Func("store")
		// 65536 is past the end of 1 page (0..65535)
		if _, err := fn.Call(65536, 42); err != nil {
			os.Exit(2)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestMemoryBoundsStoreTrap$")
	cmd.Env = append(os.Environ(), "TEST_OOB_STORE_TRAP=1")
	err := cmd.Run()
	if err == nil {
		t.Fatalf("expected out-of-bounds memory store to trap/crash, but process exited cleanly")
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		t.Logf("Process correctly trapped out-of-bounds store with status: %v", exitErr)
	} else {
		t.Fatalf("expected ExitError, got: %v", err)
	}
}

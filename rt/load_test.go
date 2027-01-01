package rt

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/image"
)

// Code that uses an extension the CPU lacks does not load, and the error names it.
func TestLoadRefusesMissingCPUFeatures(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("only amd64 code uses extensions of its instruction set")
	}
	data, err := os.ReadFile("../examples/qjs.wasm")
	if err != nil {
		t.Fatal(err)
	}
	img := compileImage(t, data, false)
	if img.CPUFeatures&abi.CPULZCNT == 0 {
		t.Fatalf("QuickJS's code uses %v, expected LZCNT among them", img.CPUFeatures)
	}
	defer func(saved func() abi.CPUFeatures) { hostCPU = saved }(hostCPU)
	hostCPU = func() abi.CPUFeatures { return img.CPUFeatures &^ abi.CPULZCNT }

	r := New()
	defer r.Close()
	if m, err := r.loadImage(img); err == nil {
		m.Close()
		t.Fatal("loaded code that uses LZCNT on a CPU without it")
	} else if !strings.Contains(err.Error(), "LZCNT") {
		t.Fatalf("error does not name the missing feature: %v", err)
	}

	hostCPU = func() abi.CPUFeatures { return img.CPUFeatures }
	m, err := r.loadImage(img)
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
}

// A module loads from its encoded image and runs as compiled.
func TestLoadFromBytes(t *testing.T) {
	r := New()
	defer r.Close()
	m, err := r.Load(image.Encode(compileImage(t, guardTestModule(), false)))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	inst, err := m.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inst.Func("store").Call2(64, 99); err != nil {
		t.Fatal(err)
	}
	if v, err := inst.Func("load").Call1(64); err != nil || v != 99 {
		t.Fatalf("load(64) = %d, %v; want 99", v, err)
	}
	if _, err := r.Load([]byte("not an image")); err == nil {
		t.Fatal("loaded bytes that are not an image")
	}
}

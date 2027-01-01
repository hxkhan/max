package examples_test

// The code of the website's Guide pages (site/content), kept here so that it is
// compiled and run: a page and its test change together.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/rt"
	"github.com/hxkhan/max/wasi"
)

// site/content/memory.md
func TestGuideMemory(t *testing.T) {
	inst, err := max.InstantiateFile("faulty.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	mem := inst.Memory()

	// Typed accessors, little-endian, checked against the memory's size.
	if err := mem.WriteUint32(16, 0x12345678); err != nil {
		t.Fatal(err)
	}
	v, err := inst.Func("crash_oob_load32").Call1(16)
	if err != nil || max.DecodeU32(v) != 0x12345678 {
		t.Fatalf("load = %#x, %v", v, err)
	}

	// Strings and bytes.
	if err := mem.WriteString(64, "hello"); err != nil {
		t.Fatal(err)
	}
	s, err := mem.ReadString(64, 5)
	if err != nil || s != "hello" {
		t.Fatalf("ReadString = %q, %v", s, err)
	}

	// A view is the memory itself, not a copy.
	view, err := mem.View(64, 5)
	if err != nil {
		t.Fatal(err)
	}
	view[0] = 'j'
	if s, _ := mem.ReadString(64, 5); s != "jello" {
		t.Fatalf("after writing through the view: %q", s)
	}

	// Past the end is an error, not a panic.
	if _, err := mem.ReadUint32(65536); !errors.Is(err, max.ErrOutOfBounds) {
		t.Fatalf("read past the end: %v", err)
	}
	if got := mem.Clamp(65530, 100); len(got) != 6 {
		t.Fatalf("Clamp returned %d bytes", len(got))
	}

	// A global that the module does not export is reported, not invented.
	if _, ok := inst.Global("counter"); ok {
		t.Fatal("faulty.wasm has no global named counter")
	}

	// A memory the host owns, for instances to import.
	shared := max.NewMemory(1, 16)
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.NewHostModule("env").ExportMemory("memory", shared)
	if shared.Size() != 1 || shared.Max() != 16 {
		t.Fatalf("shared memory: %d pages, at most %d", shared.Size(), shared.Max())
	}

	// Sizes are in pages of 64 KiB.
	if mem.Size() != 1 || mem.DataSize() != 65536 {
		t.Fatalf("size %d pages, %d bytes", mem.Size(), mem.DataSize())
	}
	before, err := mem.Grow(1)
	if err != nil || before != 1 || mem.Size() != 2 {
		t.Fatalf("Grow = %d, %v; size %d", before, err, mem.Size())
	}
	if _, err := mem.ReadUint32(65536); err != nil {
		t.Fatalf("read in the new page: %v", err)
	}
}

// site/content/traps.md
func TestGuideTraps(t *testing.T) {
	inst, err := max.InstantiateFile("faulty.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	_, err = inst.Func("crash_deep_callstack").Call1(42)
	var trap *max.TrapError
	if !errors.As(err, &trap) {
		t.Fatalf("got %v, want a trap", err)
	}
	if trap.Code != max.TrapCodeIntegerDivisionByZero || trap.Message != "integer divide by zero" {
		t.Fatalf("code %v, message %q", trap.Code, trap.Message)
	}
	// The functions the entry point calls are small enough to be inlined into it.
	// (A test run with inlining turned off for the whole process has the full chain.)
	chain := "faulty_level_4 faulty_level_3 faulty_level_2 faulty_level_1 crash_deep_callstack"
	if names := frameNames(trap); names != "crash_deep_callstack" && names != chain {
		t.Fatalf("stack trace %q, want the one frame the chain was inlined into", names)
	}

	// Without inlining every function of the chain has its frame.
	cfg := max.DefaultConfig()
	cfg.DisableInlining = true
	eng, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	plain, err := eng.InstantiateFile("faulty.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	_, err = plain.Func("crash_deep_callstack").Call1(42)
	if !errors.As(err, &trap) {
		t.Fatalf("got %v, want a trap", err)
	}
	if names := frameNames(trap); names != chain {
		t.Fatalf("stack trace %q, want %q", names, chain)
	}
	if !strings.HasPrefix(err.Error(), "wasm trap: integer divide by zero\nWebAssembly Call Stack:\n  [0] faulty_level_4 (func_idx: ") {
		t.Fatalf("error text:\n%v", err)
	}

	// The instance is still usable after a trap.
	if v, err := inst.Func("crash_div_by_zero_s").Call2(100, 5); err != nil || v != 20 {
		t.Fatalf("after the trap: %d, %v", v, err)
	}

	// Each kind of trap has its code.
	for fn, code := range map[string]max.TrapCode{
		"crash_unreachable":        max.TrapCodeUnreachable,
		"crash_div_overflow":       max.TrapCodeIntegerOverflow,
		"crash_sig_mismatch":       max.TrapCodeIndirectCallSignatureMismatch,
		"crash_infinite_recursion": max.TrapCodeStackOverflow,
	} {
		_, err := inst.Func(fn).Call()
		if fn == "crash_infinite_recursion" {
			_, err = inst.Func(fn).Call1(0)
		}
		if !errors.As(err, &trap) || trap.Code != code {
			t.Errorf("%s: %v, want code %v", fn, err, code)
		}
	}
	if _, err := inst.Func("crash_oob_load32").Call1(100000); !errors.As(err, &trap) || trap.Code != max.TrapCodeMemoryOutOfBounds {
		t.Errorf("out of bounds: %v", err)
	}
	if _, err := inst.Func("crash_table_oob").Call1(10); !errors.As(err, &trap) || trap.Code != max.TrapCodeTableOutOfBounds {
		t.Errorf("table: %v", err)
	}
}

func frameNames(trap *max.TrapError) string {
	var names []string
	for _, f := range trap.StackTrace {
		names = append(names, f.FuncName)
	}
	return strings.Join(names, " ")
}

// site/content/traps.md: a smaller stack
func TestGuideStackLimit(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	mod, err := eng.CompileFile("faulty.wasm")
	if err != nil {
		t.Fatal(err)
	}
	inst, err := mod.InstantiateWithConfig(max.InstanceConfig{MaxStackSlots: 8192})
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	_, err = inst.Func("crash_infinite_recursion").Call1(0)
	var trap *max.TrapError
	if !errors.As(err, &trap) || trap.Code != max.TrapCodeStackOverflow {
		t.Fatalf("got %v, want a stack overflow", err)
	}
	if n := strings.Count(err.Error(), "crash_infinite_recursion"); n != 40 {
		t.Fatalf("the printed trace names %d frames of %d, want 40", n, len(trap.StackTrace))
	}
}

// site/content/traps.md and quickjs.md: stopping a call
func TestGuideInterrupt(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	var out bytes.Buffer
	ctx, err := wasi.Register(eng, wasi.DefaultConfig().
		WithArgs("qjs", "-e", "while (true) {}").
		WithStdout(&out).WithStderr(&out))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()
	inst, err := eng.InstantiateFile("qjs.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	timer := time.AfterFunc(100*time.Millisecond, inst.Interrupt)
	defer timer.Stop()
	start := time.Now()
	_, err = wasi.Run(inst)
	var trap *max.TrapError
	if !errors.As(err, &trap) || trap.Code != max.TrapCodeInterrupted {
		t.Fatalf("got %v, want an interrupt", err)
	}
	t.Logf("stopped after %v", time.Since(start).Round(time.Millisecond))
}

// site/content/instances.md
func TestGuideInstances(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	mod, err := eng.CompileFile("math.wasm")
	if err != nil {
		t.Fatal(err)
	}

	// A pool lends instances and resets them when they come back.
	pool := mod.NewPool()
	var sum uint64
	err = pool.Run(func(inst *max.Instance) error {
		var err error
		sum, err = inst.Func("add").Call2(15, 27)
		return err
	})
	if err != nil || sum != 42 {
		t.Fatalf("pool.Run: %d, %v", sum, err)
	}

	inst, err := pool.Get()
	if err != nil {
		t.Fatal(err)
	}
	inst.SetData("request 17")
	if inst.Data() != "request 17" {
		t.Fatal("Data lost")
	}
	pool.Put(inst)

	// Several goroutines, each with its own instance.
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func(i uint64) {
			errs <- pool.Run(func(inst *max.Instance) error {
				v, err := inst.Func("mul").Call2(i, i)
				if err == nil && v != i*i {
					err = fmt.Errorf("mul(%d, %d) = %d", i, i, v)
				}
				return err
			})
		}(uint64(i))
	}
	for i := 0; i < 8; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}

	// What a module needs and offers.
	if _, ok := mod.Export("add"); !ok {
		t.Fatal("no export add")
	}
	if n := len(mod.Imports()); n != 0 {
		t.Fatalf("%d imports", n)
	}
	qjs, err := eng.CompileFile("qjs.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer qjs.Close()
	for _, imp := range qjs.Imports() {
		if imp.Module != "wasi_snapshot_preview1" || imp.Kind != max.ExternalKindFunc {
			t.Fatalf("unexpected import %s.%s of kind %v", imp.Module, imp.Name, imp.Kind)
		}
	}
}

// site/content/configuration.md
func TestGuideConfiguration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	cfg := max.DefaultConfig()
	cfg.CacheDir = dir

	for run, want := range []max.CacheStats{{Misses: 1}, {Hits: 1}} {
		eng, err := max.NewEngineWithConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		mod, err := eng.CompileFile("math.wasm")
		if err != nil {
			t.Fatal(err)
		}
		if got := eng.CacheStats(); got != want {
			t.Errorf("run %d: cache stats %+v, want %+v", run, got, want)
		}
		mod.Close()
		eng.Close()
	}

	if err := rt.CheckPlatform(); err != nil {
		t.Fatalf("CheckPlatform: %v", err)
	}
	t.Logf("guard pages available: %v", rt.GuardPagesAvailable())
}

// site/content/quickjs.md
func TestGuideQuickJS(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	var out bytes.Buffer
	ctx, err := wasi.Register(eng, wasi.DefaultConfig().
		WithArgs("qjs", "-e", `console.log([1, 2, 3].map(x => x * 14).join(" "))`).
		WithStdout(&out))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()

	inst, err := eng.InstantiateFile("qjs.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	code, err := wasi.Run(inst)
	if err != nil || code != 0 {
		t.Fatalf("exit %d, %v", code, err)
	}
	if got := out.String(); got != "14 28 42\n" {
		t.Fatalf("output %q", got)
	}
}

// site/content/quickjs.md: a script from a directory
func TestGuideQuickJSFile(t *testing.T) {
	dir := t.TempDir()
	script := `const f = std.open("/work/out.txt", "w");
f.puts("written by the guest\n");
f.close();
console.log("done");
`
	if err := os.WriteFile(filepath.Join(dir, "main.js"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	var out bytes.Buffer
	ctx, err := wasi.Register(eng, wasi.DefaultConfig().
		WithArgs("qjs", "--std", "/work/main.js").
		WithDir("/work", dir).
		WithStdout(&out).WithStderr(&out))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()
	inst, err := eng.InstantiateFile("qjs.wasm")
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	if code, err := wasi.Run(inst); err != nil || code != 0 {
		t.Fatalf("exit %d, %v\n%s", code, err, out.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "out.txt"))
	if err != nil || string(got) != "written by the guest\n" || out.String() != "done\n" {
		t.Fatalf("file %q, %v; output %q", got, err, out.String())
	}
}

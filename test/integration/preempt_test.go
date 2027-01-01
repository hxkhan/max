package integration_test

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/abi"
)

// The preemption polls (see abi.EnvHeader.Preempt) let Go stop the world while a long
// call runs, and let Instance.Interrupt stop one. benchmark.wasm's sum is a loop
// without calls, which polls at its header; fib is a recursion without loops, which
// polls at its entry.

// needPreemption skips a test of the polls when the suite runs with them turned off
// (MAX_DISABLE=no-preempt, as in some of cmd/testmatrix's configurations): without
// them the collection does wait, and the interrupted calls never end.
func needPreemption(t *testing.T) {
	t.Helper()
	for name := range strings.SplitSeq(os.Getenv("MAX_DISABLE"), ",") {
		if strings.TrimSpace(name) == "no-preempt" {
			t.Skip("preemption is turned off by MAX_DISABLE")
		}
	}
}

func loadBenchmarkWasm(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../benchmark/benchmark.wasm")
	if err != nil {
		t.Skip(err)
	}
	return b
}

func newBenchmarkInstance(t *testing.T, cfg max.Config) *max.Instance {
	t.Helper()
	eng, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { eng.Close() })
	eng.NewHostModule("env").ExportFunc("host_add",
		[]max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(_ *max.Caller, args []uint64) uint64 { return args[0] + args[1] })
	mod, err := eng.Compile(loadBenchmarkWasm(t))
	if err != nil {
		t.Fatal(err)
	}
	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { inst.Close() })
	return inst
}

// TestGCDoesNotWaitForWasm runs a call of a few hundred milliseconds with no host calls
// and starts a collection during it: the collection must not wait for the call.
func TestGCDoesNotWaitForWasm(t *testing.T) {
	needPreemption(t)
	if testing.Short() {
		t.Skip("runs for a few hundred milliseconds")
	}
	sum := newBenchmarkInstance(t, max.DefaultConfig()).Func("sum")
	gcTook := make(chan time.Duration, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		start := time.Now()
		runtime.GC()
		gcTook <- time.Since(start)
	}()
	start := time.Now()
	const n = 1_000_000_000 // about 250 ms
	res, err := sum.Call1(n)
	if err != nil || res != n*(n+1)/2 {
		t.Fatalf("sum(%d) = %d, %v", n, res, err)
	}
	loopTook := time.Since(start)
	took := <-gcTook
	t.Logf("the call took %v, the collection during it %v", loopTook, took)
	if loopTook < 100*time.Millisecond {
		t.Skipf("the call took only %v, too short to be sure the collection overlapped it", loopTook)
	}
	// A collection takes a few milliseconds here; a preemption tick is 10 ms. Anything
	// close to the call's length means the collection waited for it.
	if took > loopTook/2 {
		t.Errorf("the collection took %v: it waited for the call", took)
	}
}

func callInterrupted(t *testing.T, inst *max.Instance, name string, arg uint64) *max.TrapError {
	t.Helper()
	fn := inst.Func(name)
	done := make(chan error, 1)
	go func() {
		_, err := fn.Call1(arg)
		done <- err
	}()
	time.Sleep(30 * time.Millisecond)
	start := time.Now()
	inst.Interrupt()
	var err error
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s was not interrupted", name)
	}
	t.Logf("%s stopped %v after Interrupt", name, time.Since(start))
	var trap *max.TrapError
	if !errors.As(err, &trap) || trap.Code != abi.TrapCodeInterrupted {
		t.Fatalf("%s returned %v, want an interrupted trap", name, err)
	}
	return trap
}

// TestInterruptLoop interrupts a loop without calls: it stops at its header's poll.
func TestInterruptLoop(t *testing.T) {
	needPreemption(t)
	inst := newBenchmarkInstance(t, max.DefaultConfig())
	trap := callInterrupted(t, inst, "sum", 1<<40)
	if len(trap.StackTrace) == 0 || trap.StackTrace[0].FuncName != "sum" {
		t.Errorf("stack trace %v, want sum on top", trap.StackTrace)
	}
	// The instance is usable afterwards.
	if res, err := inst.Func("sum").Call1(10); err != nil || res != 55 {
		t.Errorf("sum(10) after the interrupt = %d, %v", res, err)
	}
}

// TestInterruptRecursion interrupts a recursion without loops: it stops at an entry's poll.
func TestInterruptRecursion(t *testing.T) {
	needPreemption(t)
	inst := newBenchmarkInstance(t, max.DefaultConfig())
	trap := callInterrupted(t, inst, "fib", 60)
	if len(trap.StackTrace) < 2 || trap.StackTrace[0].FuncName != "fib" {
		t.Errorf("stack trace %v, want fib frames", trap.StackTrace)
	}
}

// TestInterruptNextCall: an Interrupt with no call running stops the next one.
func TestInterruptNextCall(t *testing.T) {
	needPreemption(t)
	inst := newBenchmarkInstance(t, max.DefaultConfig())
	inst.Interrupt()
	_, err := inst.Func("sum").Call1(1 << 40)
	var trap *max.TrapError
	if !errors.As(err, &trap) || trap.Code != abi.TrapCodeInterrupted {
		t.Fatalf("got %v, want an interrupted trap", err)
	}
	if res, err := inst.Func("sum").Call1(10); err != nil || res != 55 {
		t.Errorf("sum(10) after the interrupt = %d, %v", res, err)
	}
}

// TestNoPreemptionPolls: with DisablePreemption, a leaf loop never polls, so an
// Interrupt during it is only seen when the call next enters Go (never, here: the call
// completes). This also pins the option down as doing something.
func TestNoPreemptionPolls(t *testing.T) {
	cfg := max.DefaultConfig()
	cfg.DisablePreemption = true
	inst := newBenchmarkInstance(t, cfg)
	sum := inst.Func("sum")
	done := make(chan struct{})
	go func() {
		time.Sleep(20 * time.Millisecond)
		inst.Interrupt()
		close(done)
	}()
	const n = 400_000_000 // about 100 ms
	res, err := sum.Call1(n)
	<-done
	if err != nil || res != n*(n+1)/2 {
		t.Fatalf("sum(%d) = %d, %v; want it to complete, as it never polls", n, res, err)
	}
	// The interrupt is still pending, and stops the next call before it runs.
	if _, err := sum.Call1(10); err == nil {
		t.Error("the next call ran; want it interrupted")
	}
}

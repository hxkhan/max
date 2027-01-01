package vm

import (
	"testing"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
)

// The preemption polls read the goroutine fields abi.GStack* name, which are not part
// of any Go API; this pins them down on the Go version in use.
func TestGoroutineLayout(t *testing.T) {
	if !PreemptionSupported {
		t.Fatal("the goroutine layout is not the one the preemption polls read")
	}
	g := getg()
	var onStack byte
	sp := uintptr(unsafe.Pointer(&onStack))
	lo, hi, guard := *gField(g, abi.GStackLo), *gField(g, abi.GStackHi), *gField(g, abi.GStackGuard0)
	t.Logf("g %#x: stack [%#x, %#x), guard %#x, sp %#x", g, lo, hi, guard, sp)
	if !(lo < sp && sp < hi) {
		t.Errorf("sp %#x outside the stack", sp)
	}
	if !(lo < guard && guard < hi) && guard != abi.StackPreempt {
		t.Errorf("guard %#x is neither within the stack nor StackPreempt", guard)
	}
}

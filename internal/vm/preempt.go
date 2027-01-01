package vm

import (
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
)

// Preemption. Go stops the world for a garbage collection by preempting every goroutine
// at a safe point, and compiled Wasm code has none: a long call would hold every other
// goroutine until it returned to Go. The runtime asks a goroutine to yield by setting
// its stack guard to abi.StackPreempt, which every Go function prologue checks; a
// stop-the-world keeps setting it until the goroutine stops, and sysmon sets it on any
// goroutine that has run for 10 ms. So compiled code polls that same word (through
// EnvHeader.G) at loop headers and at the entry of functions a call can reach again
// (see compiler.mayRecurse), and exits to Go when it is set; the service loop in Call
// then yields and resumes it.
// Nothing of Max's has to run for a call to be preempted, which matters: during a
// stop-the-world nothing of Max's can.
//
// Interrupt sets the same word, so a running call reaches Go within microseconds. A
// lost write (the runtime also writes the guard, while the goroutine runs Go code, as
// in a host function) is made up for by sysmon, which sets it again within 10 ms.

// preemptSavePC is the address of preemptSave, set by the assembly (zero where there
// is none).
var preemptSavePC uintptr

// The assembly hard-codes these; a change here fails to compile until it is updated.
var (
	_ [0]struct{} = [abi.TrapCodePreempt - 18]struct{}{}
	_ [0]struct{} = [abi.OffsetG - 184]struct{}{}
	_ [0]struct{} = [abi.OffsetPreemptGPRs - 208]struct{}{}
	_ [0]struct{} = [abi.OffsetPreemptXMMs - 288]struct{}{}
	_ [0]struct{} = [abi.OffsetPreemptResume - 200]struct{}{}
	_ [0]struct{} = [abi.OffsetPreemptExtra - 560]struct{}{}
	_ [0]struct{} = [abi.OffsetTmp - 48]struct{}{}
	_ [0]struct{} = [abi.OffsetTrapCode - 64]struct{}{}
	_ [0]struct{} = [abi.OffsetExitPC - 72]struct{}{}
	_ [0]struct{} = [abi.OffsetResumePC - 88]struct{}{}
)

// PreemptionSupported reports whether the goroutine layout is the one the polls read
// (see checkGoroutineLayout). When it is not, polls never fire: a collection then waits
// for the longest call, and Interrupt stops only a call that has not started yet.
var PreemptionSupported = checkGoroutineLayout()

// checkGoroutineLayout reads the current goroutine's stack bounds and guard where
// abi.GStack* say they are and checks them against a stack address: a guard between the
// bounds, which hold the address, is only plausible if the layout is right.
func checkGoroutineLayout() bool {
	g := getg()
	if g == 0 {
		return false
	}
	var onStack byte
	sp := uintptr(unsafe.Pointer(&onStack))
	lo, hi, guard := *gField(g, abi.GStackLo), *gField(g, abi.GStackHi), *gField(g, abi.GStackGuard0)
	return lo < sp && sp < hi && lo < guard && guard < hi
}

// gField returns the word at off in the goroutine g, which is not a Go pointer.
func gField(g uintptr, off int) *uintptr {
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = g + uintptr(off)
	return (*uintptr)(p)
}

// Interrupt makes the running call trap with TrapCodeInterrupted at its next poll, or
// the next call before it runs. It may be called from any goroutine.
func (env *Env) Interrupt() {
	env.interrupt.Store(1)
	if wake := env.wake.Load(); wake != nil {
		select {
		case *wake <- struct{}{}:
		default:
		}
	}
	// G is the goroutine of the last call, which may have returned: a request to a
	// goroutine not in a call is a yield, as the runtime's own requests are.
	if g := atomic.LoadUintptr(&env.EnvHeader.G); g != 0 && PreemptionSupported {
		// As runtime.preemptone does to a running goroutine.
		atomic.StoreUintptr(gField(g, abi.GStackGuard0), abi.StackPreempt)
	}
}

// servicePreempt handles a poll's exit: it yields, or traps if the Env was interrupted.
func (env *Env) servicePreempt() (ok bool) {
	if env.interrupted() {
		return false
	}
	runtime.Gosched()
	return true
}

// interrupted consumes a pending Interrupt, setting the trap code when there was one.
func (env *Env) interrupted() bool {
	if env.interrupt.Load() == 0 || env.interrupt.Swap(0) == 0 {
		return false
	}
	env.EnvHeader.TrapCode = uint64(abi.TrapCodeInterrupted)
	return true
}

// Sleep waits for d in a host function, or until the Env is interrupted, which it
// reports. The interrupt stays pending: the call traps at its next poll.
func (env *Env) Sleep(d time.Duration) (interrupted bool) {
	if d <= 0 {
		return env.interrupt.Load() != 0
	}
	return env.Wait(d, nil)
}

// Wait waits in a host function until ready receives or is closed, d passes (it does
// not if d is negative), or the Env is interrupted, which it reports. The interrupt
// stays pending: the call traps at its next poll.
func (env *Env) Wait(d time.Duration, ready <-chan struct{}) (interrupted bool) {
	wake := env.wake.Load()
	if wake == nil {
		ch := make(chan struct{}, 1)
		env.wake.CompareAndSwap(nil, &ch)
		wake = env.wake.Load()
	}
	if env.interrupt.Load() != 0 {
		return true
	}
	var timeout <-chan time.Time
	if d >= 0 {
		timer := time.NewTimer(d)
		defer timer.Stop()
		timeout = timer.C
	}
	for {
		select {
		case <-timeout:
			return false
		case <-ready:
			return false
		case <-*wake:
			// A value may be left from an interrupt that an earlier call took.
			if env.interrupt.Load() != 0 {
				return true
			}
		}
	}
}

package platform

import (
	"sync"
	"sync/atomic"
	"unsafe"
)

// Guard pages: a linear memory reserved with ReserveGuardedMemory is followed by enough
// inaccessible address space that a 32-bit index plus a static offset up to GuardSize
// can only land in the memory or fault. JIT code compiled for guarded memories then
// skips most bounds checks; a fault handler (InstallFaultHandler) turns an access
// violation inside JIT code that hits a guarded reservation into a Wasm trap.
const (
	// PreGuardSize is the inaccessible region before a guarded memory's base, a
	// defence against code generation bugs with negative displacements. It keeps the
	// base aligned to the 64 KiB Windows allocation granularity.
	PreGuardSize = 64 << 10

	// MemorySpan is the address space a guarded 32-bit memory can grow into.
	MemorySpan = 1 << 32

	// GuardSize is the inaccessible region after MemorySpan. Accesses whose static
	// offset plus size exceed it keep an explicit bounds check.
	GuardSize = 32 << 20

	// GuardedReservation is the total reservation of a guarded memory.
	GuardedReservation = PreGuardSize + MemorySpan + GuardSize
)

// jitTable is read by the fault handlers without locks: a pointer to an array
// [n, lo0, hi0, lo1, hi1, ...] of code arena ranges with room for more. Registering
// fills a slot freed by unregistering, or writes the next one and then publishes n, so
// it takes O(1) time even in processes that compile many modules. A full table is
// replaced by a copy twice as large. Retired tables are kept alive, since a handler on
// another thread may still be reading one (it holds only a raw pointer, which the
// garbage collector cannot see); growing geometrically bounds them to the size of the
// current table.
//
// A freed slot is cleared hi first, and filled lo first, so a reader that sees a slot
// half written matches nothing.
var (
	jitTable       unsafe.Pointer // *uintptr, the first element of jitSlots
	jitMu          sync.Mutex
	jitSlots       []uintptr
	jitFree        []int // freed slot indices
	jitRetired     [][]uintptr
	faultStub      uintptr // where a fault in a memory's guard region resumes (see SetFaultStub)
	stackFaultStub uintptr // where a fault in a virtual stack's guard region resumes
	handlerOK      atomic.Bool
	handlerErr     error
	installer      sync.Once
)

// registerJIT records code as JIT code for the fault handlers.
func registerJIT(code []byte) {
	lo := uintptr(unsafe.Pointer(&code[0]))
	hi := lo + uintptr(len(code))
	jitMu.Lock()
	defer jitMu.Unlock()
	if n := len(jitFree); n > 0 {
		k := jitFree[n-1]
		jitFree = jitFree[:n-1]
		atomic.StoreUintptr(&jitSlots[1+2*k], lo)
		atomic.StoreUintptr(&jitSlots[2+2*k], hi)
		return
	}
	n := 0
	if jitSlots != nil {
		n = int(jitSlots[0])
	}
	if 1+2*(n+1) > len(jitSlots) {
		t := make([]uintptr, 1+2*max(2*n, 16))
		copy(t, jitSlots)
		if jitSlots != nil {
			jitRetired = append(jitRetired, jitSlots)
		}
		jitSlots = t
		atomic.StorePointer(&jitTable, unsafe.Pointer(&t[0]))
	}
	jitSlots[1+2*n], jitSlots[2+2*n] = lo, hi
	atomic.StoreUintptr(&jitSlots[0], uintptr(n+1))
}

// unregisterJIT forgets code, previously passed to registerJIT.
func unregisterJIT(code []byte) {
	lo := uintptr(unsafe.Pointer(&code[0]))
	jitMu.Lock()
	defer jitMu.Unlock()
	if jitSlots == nil {
		return
	}
	for k := range int(jitSlots[0]) {
		if jitSlots[1+2*k] == lo && jitSlots[2+2*k] != 0 {
			atomic.StoreUintptr(&jitSlots[2+2*k], 0)
			atomic.StoreUintptr(&jitSlots[1+2*k], 0)
			jitFree = append(jitFree, k)
			return
		}
	}
}

// SetFaultStub sets the code addresses recognized faults resume at: memory for a fault
// in a guarded memory, stack for one in the guard region after a virtual stack. The
// stubs run with the faulting JIT code's registers (the Env in RDI, or X19 on arm64) and
// must not return.
func SetFaultStub(memory, stack uintptr) {
	faultStub, stackFaultStub = memory, stack
}

// InstallFaultHandler installs the process-wide handler for faults in JIT code, once,
// and reports whether guard pages can be used.
//
// The handler claims an access violation only if the faulting instruction is in a JIT
// code arena and the faulting address lies in a guard region of the Env held in RDI
// (RDI always holds the Env in JIT code): its guarded memory reservation
// (EnvHeader.GuardLo up to GuardHi) or the guard region after its virtual stack
// (StackGuardLo up to StackGuardHi). It then stores the faulting PC in
// EnvHeader.FaultPC and resumes at the matching fault stub. Any other fault goes on to
// the Go runtime, which crashes or panics as before.
func InstallFaultHandler() bool {
	installer.Do(func() {
		if faultStub == 0 || stackFaultStub == 0 {
			handlerErr = ErrUnsupported
			return
		}
		handlerErr = installFaultHandler()
		handlerOK.Store(handlerErr == nil)
	})
	return handlerOK.Load()
}

// FaultHandlerError returns why InstallFaultHandler failed, if it did.
func FaultHandlerError() error {
	return handlerErr
}

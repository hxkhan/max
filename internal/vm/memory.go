package vm

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
	"weak"

	"github.com/hxkhan/max/internal/platform"
)

// PageSize is the fixed WebAssembly memory page size: 64 KiB (65,536 bytes).
const PageSize = 65536

// Memory represents WebAssembly linear memory.
//
// A memory larger than heapLimit lives outside the Go heap: address space for its
// maximum size is reserved up front and pages are committed as it grows, so growing
// never moves or copies it, and untouched pages are zero without being cleared. The
// reservation is released once the Memory is unreachable, so slices of Data must not be
// used after that. A smaller memory starts as an ordinary Go slice, which is cheaper to
// create than a reservation, and moves into one (a single copy) when it first grows
// past heapLimit. Where reserving fails, or the platform cannot, Data stays on the Go
// heap and is reallocated as it grows.
type Memory struct {
	Min  uint32
	Max  uint32
	Data []byte

	// reserved is the span of address space Data is a prefix of, where pages are
	// committed as the memory grows; nil on the Go heap. reservation is the whole
	// reservation it lies in, released with the memory: the same span, or for a
	// guarded memory the span between its guard regions.
	reserved    []byte
	reservation []byte
	guarded     bool

	// committed is how much of a guarded memory's span is committed, for its cleanup
	// (see recycleGuarded); a separate object, since a cleanup must not reach the Memory.
	committed *int

	// cleanup releases the reservation once the memory is unreachable (see Release).
	cleanup runtime.Cleanup

	// users are the Envs the memory is bound to, which are told when it grows: an
	// instance that imports a memory must see what another one grew it to.
	users []weak.Pointer[Env]
}

// addUser records that env uses the memory.
func (m *Memory) addUser(env *Env) {
	live := m.users[:0]
	for _, u := range m.users {
		if e := u.Value(); e != nil && e != env && e.Memory == m {
			live = append(live, u)
		}
	}
	clear(m.users[len(live):])
	m.users = append(live, weak.Make(env))
}

// rebind writes the memory's size into every Env that uses it.
func (m *Memory) rebind() {
	for _, u := range m.users {
		if env := u.Value(); env != nil && env.Memory == m {
			env.MemBase = m.Base()
			env.MemLen = uint64(len(m.Data))
		}
	}
}

// Grow increases the memory size by delta pages, and tells the Envs that use it.
// Returns previous page count, or -1 if growth exceeds max or limits.
func (m *Memory) Grow(delta uint32) int32 {
	prev := m.grow(delta)
	if prev >= 0 {
		m.rebind()
	}
	return prev
}

// maxPages is the most pages a 32-bit memory can have.
const maxPages = 65536

// heapLimit is the largest memory kept on the Go heap. Reserving and committing address
// space costs a few system calls, more than allocating and clearing a small slice.
const heapLimit = 1 << 20

// largeReset is the size from which Reset hands pages back to the OS rather than
// clearing them.
const largeReset = 1 << 20

// NewMemory allocates a new linear memory with initial min pages and optional max.
func NewMemory(min, max uint32) *Memory {
	m := &Memory{Min: min, Max: max}
	size := int(min) * PageSize
	if size <= heapLimit || !m.moveOffHeap(size) {
		m.Data = make([]byte, size)
	}
	return m
}

// NewGuardedMemory allocates a linear memory with guard regions around it (see
// platform.GuardedReservation), for code compiled without bounds checks. Unlike
// NewMemory it never falls back to the Go heap: it fails if the address space cannot be
// reserved.
func NewGuardedMemory(min, max uint32) (*Memory, error) {
	m := &Memory{Min: min, Max: max, guarded: true}
	reservation := takeGuarded()
	if reservation == nil {
		if reservation = reserve(platform.GuardedReservation); reservation == nil {
			return nil, errors.New("vm: cannot reserve address space for a guarded linear memory")
		}
	}
	span := guardedSpan(reservation)
	size := int(min) * PageSize
	if err := platform.CommitMemory(span[:size]); err != nil {
		_ = platform.ReleaseMemory(reservation)
		return nil, err
	}
	m.reservation, m.reserved = reservation, span
	m.Data = span[:size:size]
	m.committed = new(int)
	*m.committed = size
	m.cleanup = runtime.AddCleanup(m, recycleGuarded, guardedCleanup{reservation, m.committed})
	return m, nil
}

func guardedSpan(reservation []byte) []byte {
	return reservation[platform.PreGuardSize : platform.PreGuardSize+platform.MemorySpan]
}

// Reserving a guarded memory's address space costs about 10 µs on Windows, more than a
// whole small instantiation, so the reservations of unreachable memories are kept for
// reuse (decommitted, so their pages read as zero again) rather than released.
var guardedPool struct {
	sync.Mutex
	free [][]byte
}

// maxPooledGuarded bounds the pool, and with it the idle address space (about 4 GiB a
// reservation).
const maxPooledGuarded = 32

func takeGuarded() []byte {
	guardedPool.Lock()
	defer guardedPool.Unlock()
	n := len(guardedPool.free)
	if n == 0 {
		return nil
	}
	r := guardedPool.free[n-1]
	guardedPool.free = guardedPool.free[:n-1]
	return r
}

type guardedCleanup struct {
	reservation []byte
	committed   *int
}

// recycleGuarded runs once a guarded memory is unreachable: it decommits the memory's
// pages and returns its reservation to the pool, or releases it when the pool is full.
func recycleGuarded(c guardedCleanup) {
	if platform.DecommitMemory(guardedSpan(c.reservation)[:*c.committed]) == nil {
		guardedPool.Lock()
		pooled := len(guardedPool.free) < maxPooledGuarded
		if pooled {
			guardedPool.free = append(guardedPool.free, c.reservation)
		}
		guardedPool.Unlock()
		if pooled {
			return
		}
	}
	_ = platform.ReleaseMemory(c.reservation)
}

// Guarded reports whether the memory has guard regions (see NewGuardedMemory).
func (m *Memory) Guarded() bool { return m.guarded }

// Base returns the address of the memory's first byte, which a guarded memory has even
// while it is empty, or 0.
func (m *Memory) Base() uintptr {
	if m.reserved != nil {
		return uintptr(unsafe.Pointer(&m.reserved[0]))
	}
	if len(m.Data) > 0 {
		return uintptr(unsafe.Pointer(&m.Data[0]))
	}
	return 0
}

// GuardRange returns the address range of a guarded memory's reservation, guard
// regions included, or 0, 0 if it is not guarded.
func (m *Memory) GuardRange() (lo, hi uintptr) {
	if !m.guarded {
		return 0, 0
	}
	lo = uintptr(unsafe.Pointer(&m.reservation[0]))
	return lo, lo + uintptr(len(m.reservation))
}

// adopt makes span[:size], committed, the memory's data, and releases reservation once
// the memory is unreachable.
func (m *Memory) adopt(reservation, span []byte, size int) {
	m.reservation, m.reserved = reservation, span
	m.Data = span[:size:size]
	m.cleanup = runtime.AddCleanup(m, func(r []byte) { _ = platform.ReleaseMemory(r) }, reservation)
}

// Release gives the memory's reservation back at once rather than once the memory is
// unreachable: to the pool for a guarded memory, to the OS otherwise. It is for a memory
// that nothing else can reach, such as one of a failed instantiation; Data is empty
// afterwards.
func (m *Memory) Release() {
	if m.reservation != nil {
		m.cleanup.Stop()
		if m.guarded {
			recycleGuarded(guardedCleanup{m.reservation, m.committed})
		} else {
			_ = platform.ReleaseMemory(m.reservation)
		}
	}
	m.reservation, m.reserved, m.Data = nil, nil, nil
}

// moveOffHeap reserves address space for the memory's maximum size, commits size bytes
// of it and copies the current contents there, reporting whether it succeeded.
func (m *Memory) moveOffHeap(size int) bool {
	limit := uint64(maxPages)
	if m.Max > 0 && m.Max < maxPages {
		limit = uint64(m.Max)
	}
	reserved := reserve(int(limit * PageSize))
	if reserved == nil {
		return false
	}
	if platform.CommitMemory(reserved[:size]) != nil {
		_ = platform.ReleaseMemory(reserved)
		return false
	}
	copy(reserved, m.Data)
	m.adopt(reserved, reserved, size)
	return true
}

// Pin gives the memory an address it keeps for good, and reports whether it has one:
// a memory on the Go heap, which is reallocated as it grows, moves into a reservation
// now (one copy), and the Envs that use it are told. It fails where address space
// cannot be reserved. Slices of Data taken before are stale afterwards, as after Grow.
//
// A host that maps a file into the linear memory needs it: a mapping does not survive
// the copy that moves a memory.
func (m *Memory) Pin() bool {
	if m.reserved != nil {
		return true
	}
	if len(m.Data) == 0 || !m.moveOffHeap(len(m.Data)) {
		return false
	}
	m.rebind()
	return true
}

// reserve reserves size bytes of address space, or returns nil. Reservations are only
// released by cleanups, which run after a collection, so a failure first collects to
// release the reservations of unreachable memories.
func reserve(size int) []byte {
	if r, err := platform.ReserveMemory(size); err == nil {
		noteReservation()
		return r
	} else if errors.Is(err, platform.ErrUnsupported) {
		return nil
	}
	runtime.GC()
	time.Sleep(time.Millisecond) // let the cleanup goroutine run
	if r, err := platform.ReserveMemory(size); err == nil {
		return r
	}
	return nil
}

// Reservations are recycled or released by cleanups, which run only after a collection,
// but they hold almost no Go heap memory, so a program that drops its instances without
// closing them may allocate too little to trigger one, and every instance would reserve
// afresh. Each fresh reservation therefore counts toward a collection in the background,
// which returns the reservations of unreachable memories and stacks to their pools.
// (Closing instances avoids the round trip: Instance.Close recycles the stack at once.)
var (
	freshReservations atomic.Int32
	collecting        atomic.Bool
)

// reservationsPerGC is how many fresh reservations trigger a collection.
const reservationsPerGC = 32

func noteReservation() {
	if freshReservations.Add(1) < reservationsPerGC || !collecting.CompareAndSwap(false, true) {
		return
	}
	go func() {
		freshReservations.Store(0)
		runtime.GC()
		collecting.Store(false)
	}()
}

// Size returns the current size of linear memory in pages.
func (m *Memory) Size() uint32 {
	return uint32(len(m.Data) / PageSize)
}

// Reset restores the linear memory buffer to its initial Min pages and clears all bytes.
func (m *Memory) Reset() {
	minBytes := int(m.Min) * PageSize
	if m.reserved == nil {
		if cap(m.Data) < minBytes {
			m.Data = make([]byte, minBytes)
			return
		}
		m.Data = m.Data[:minBytes]
		clear(m.Data)
		return
	}
	if len(m.Data) > minBytes {
		_ = platform.DecommitMemory(m.reserved[minBytes:len(m.Data)])
	}
	if m.committed != nil {
		*m.committed = minBytes
	}
	if minBytes >= largeReset && platform.DecommitMemory(m.reserved[:minBytes]) == nil &&
		platform.CommitMemory(m.reserved[:minBytes]) == nil {
		m.Data = m.reserved[:minBytes:minBytes] // fresh zero pages
		return
	}
	m.Data = m.reserved[:minBytes:minBytes]
	clear(m.Data)
}

func (m *Memory) grow(delta uint32) int32 {
	prevPages := m.Size()
	newPages := prevPages + delta
	if newPages < prevPages { // overflow
		return -1
	}
	if m.Max > 0 && newPages > m.Max {
		return -1
	}
	if newPages > maxPages {
		return -1
	}
	oldLen, newLen := len(m.Data), int(newPages)*PageSize
	if m.reserved != nil {
		if newLen > len(m.reserved) || platform.CommitMemory(m.reserved[oldLen:newLen]) != nil {
			return -1
		}
		m.Data = m.reserved[:newLen:newLen]
		if m.committed != nil {
			*m.committed = newLen
		}
		return int32(prevPages)
	}
	if newLen > heapLimit && m.moveOffHeap(newLen) {
		return int32(prevPages)
	}
	if newLen <= cap(m.Data) {
		m.Data = m.Data[:newLen]
		clear(m.Data[oldLen:]) // left over from before a Reset
		return int32(prevPages)
	}
	newData := make([]byte, newLen)
	copy(newData, m.Data)
	m.Data = newData
	return int32(prevPages)
}

// DataSegment represents an initialized data segment loaded into linear memory.
type DataSegment struct {
	Offset  int32
	Data    []byte
	Passive bool
	Dropped bool
}

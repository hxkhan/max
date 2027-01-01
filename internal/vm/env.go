package vm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/platform"
)

// EnvConfig describes configuration settings for execution unit.
type EnvConfig struct {
	InitialStackSlots int
	MaxStackSlots     int
	HeadroomSlots     int
}

// NewEnv returns a configured execution unit.
func NewEnv(cfg *EnvConfig) *Env {
	env := newEnv(cfg)
	env.slots = make([]Slot, env.initialSlots)
	env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))
	env.updateStackLimit()
	return env
}

// NewGuardedEnv returns an execution unit whose virtual stack has a guard region of
// guard bytes after it, for code compiled without stack limit checks (see
// compiler.Options.GuardPages). The stack lives outside the Go heap at its maximum sizeca
// from the start, so it never grows or moves: a call that runs past its end faults in
// the guard region, and the fault handler turns that into a stack overflow trap. guard
// must exceed the largest distance from a frame's return address to the furthest slot
// the frame, its outgoing arguments or its callee's frame can touch.
func NewGuardedEnv(cfg *EnvConfig, guard int) (*Env, error) {
	env := newEnv(cfg)
	size := env.maxSlots * int(unsafe.Sizeof(Slot{}))
	span := roundUp(size, stackGranule)
	guard = roundUp(guard, stackGranule)
	reservation := takeStack(span + guard)
	pooled := reservation != nil
	if !pooled {
		if reservation = reserve(span + guard); reservation == nil {
			return nil, errors.New("vm: cannot reserve address space for a guarded virtual stack")
		}
		if err := platform.CommitMemory(reservation[:span]); err != nil {
			_ = platform.ReleaseMemory(reservation)
			return nil, err
		}
	}
	// The stack ends where the guard region starts, so it holds exactly maxSlots.
	env.slots = unsafe.Slice((*Slot)(unsafe.Pointer(&reservation[span-size])), env.maxSlots)
	env.guardedStack = true
	if pooled {
		// A pooled stack holds an earlier Env's frames. A fresh one is zero, and touching
		// it would only fault its pages in early.
		clear(env.slots[:env.initialSlots])
	}
	env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))
	env.EnvHeader.StackGuardLo = env.EnvHeader.StackBase + uintptr(size)
	env.EnvHeader.StackGuardHi = env.EnvHeader.StackGuardLo + uintptr(guard)
	env.updateStackLimit()
	env.stackReservation = reservation
	env.stackCleanup = runtime.AddCleanup(env, recycleStack, reservation)
	return env, nil
}

// InCall reports whether a call is running on the Env, which is so in a host function
// the call has called.
func (env *Env) InCall() bool { return env.callDepth > 0 }

// ReleaseStack returns a guarded stack to the pool now rather than once the Env is
// unreachable, which can be long after: an Env holds little Go heap memory, so it does
// little to trigger a collection. The Env must not be called again. It does nothing
// while a call is running, or for a stack on the Go heap.
func (env *Env) ReleaseStack() {
	if env.stackReservation == nil || env.callDepth > 0 {
		return
	}
	env.stackCleanup.Stop()
	recycleStack(env.stackReservation)
	env.stackReservation, env.slots = nil, nil
	// A call through a stale reference now faults at address 0, outside any guard region.
	env.EnvHeader.StackBase, env.EnvHeader.StackLimit = 0, 0
	env.EnvHeader.StackGuardLo, env.EnvHeader.StackGuardHi = 0, 0
}

// stackGranule is the size guarded stacks and their guard regions are rounded up to: the
// Windows allocation granularity, and a multiple of every page size.
const stackGranule = 64 << 10

func roundUp(n, to int) int {
	return (n + to - 1) / to * to
}

// Guarded stacks are kept for reuse, like guarded memories (see guardedPool): reserving
// and committing one costs a few system calls, more than allocating a small stack on the
// Go heap. A pooled stack keeps its pages committed and its contents: Wasm code cannot
// read a slot its frame has not written, since every prologue zero-initializes the
// locals that need it.
var stackPool struct {
	sync.Mutex
	free [][]byte
}

const maxPooledStacks = 32

// takeStack returns a pooled stack reservation of exactly size bytes, or nil.
func takeStack(size int) []byte {
	stackPool.Lock()
	defer stackPool.Unlock()
	for i := len(stackPool.free) - 1; i >= 0; i-- {
		if r := stackPool.free[i]; len(r) == size {
			stackPool.free = append(stackPool.free[:i], stackPool.free[i+1:]...)
			return r
		}
	}
	return nil
}

// recycleStack runs once a guarded Env is unreachable: it returns the stack's
// reservation to the pool, or releases it when the pool is full.
func recycleStack(reservation []byte) {
	stackPool.Lock()
	pooled := len(stackPool.free) < maxPooledStacks
	if pooled {
		stackPool.free = append(stackPool.free, reservation)
	}
	stackPool.Unlock()
	if !pooled {
		_ = platform.ReleaseMemory(reservation)
	}
}

func newEnv(cfg *EnvConfig) *Env {
	const defaultInitialSlots = 4096
	const defaultMaxSlots = 65536

	var env Env

	initSlots := 0
	maxSlots := 0
	headroom := 256
	if cfg != nil {
		initSlots = cfg.InitialStackSlots
		maxSlots = cfg.MaxStackSlots
		if cfg.HeadroomSlots > 0 {
			headroom = cfg.HeadroomSlots
		}
	}
	if maxSlots <= 0 {
		maxSlots = defaultMaxSlots
	}
	if maxSlots > 0 && headroom >= maxSlots {
		headroom = maxSlots / 4
		if headroom < 1 {
			headroom = 1
		}
	}
	if initSlots <= 0 {
		initSlots = defaultInitialSlots
		if initSlots < headroom*2 {
			initSlots = headroom * 2
		}
	}
	if maxSlots < initSlots {
		maxSlots = initSlots
	}

	env.headroom = headroom
	env.initialSlots = initSlots
	env.maxSlots = maxSlots
	env.PreemptSavePC = preemptSavePC
	return &env
}

// Slot is a 16-byte aligned execution stack slot for scalar and vector values.
type Slot struct {
	Scalar uint64
	High   uint64 // Extra 8 bytes for 16-byte alignment and 128-bit SIMD
}

// V128 returns the slot contents as a 16-byte little-endian vector.
func (s *Slot) V128() [16]byte {
	var b [16]byte
	binary.LittleEndian.PutUint64(b[0:8], s.Scalar)
	binary.LittleEndian.PutUint64(b[8:16], s.High)
	return b
}

// SetV128 stores a 16-byte vector into this slot in little-endian order.
func (s *Slot) SetV128(b [16]byte) {
	s.Scalar = binary.LittleEndian.Uint64(b[0:8])
	s.High = binary.LittleEndian.Uint64(b[8:16])
}

// TableEntry is an entry of a function table, laid out as abi.TableEntry* say. The zero
// TableEntry is a null entry.
type TableEntry struct {
	CodeAddr uintptr // the function's code
	TypeIdx  uint32  // the canonical ID of its signature, which call_indirect checks
	_        uint32
	// Owner is the Env of the instance the code belongs to. An indirect call from
	// another instance runs it on Owner's state, through Go (see FuncCaller).
	Owner *Env
	// Ref is the reference value that names what the entry holds, once one was asked
	// for: the address of the function's record (see Refs), or, in a table of
	// external references, the reference itself.
	Ref uintptr
}

// A FuncCaller calls the function of the instance that owns an Env whose code is at
// codeAddr, for an indirect call from caller, and returns its result. It reports a trap
// or error on caller, as a host function does.
type FuncCaller interface {
	CallForeign(caller *Env, codeAddr uintptr, args []uint64) uint64
}

// A TrapHandler returns the error for a trap in an Env's code (see SetTrapHandler).
type TrapHandler interface {
	HandleTrap(code abi.TrapCode) error
}

// SetFuncCaller sets how indirect calls from other instances call this Env's functions.
func (env *Env) SetFuncCaller(fc FuncCaller) {
	env.funcCaller = fc
}

// Env is the execution environment context passed to JIT machine code.
// abi.EnvHeader MUST be the first field so unsafe.Pointer(env) points directly to the header.
type Env struct {
	abi.EnvHeader

	slots        []Slot
	guardedStack bool // slots is a guarded stack at its maximum size (see NewGuardedEnv)
	// stackReservation is a guarded stack's reservation, until ReleaseStack.
	stackReservation []byte
	stackCleanup     runtime.Cleanup
	initialSlots     int
	maxSlots         int
	headroom         int
	Memory           *Memory
	Globals          []uint64
	// Tables are the instance's tables; tableHeaders holds, for each, where its
	// entries are and how many (EnvHeader.TablesPtr), and Elems the element segments
	// that table.init can still copy.
	Tables         []*Table
	tableHeaders   [][2]uint64
	Elems          [][]TableEntry
	refs           *Refs
	funcSource     FuncSource
	DataSegments   []DataSegment
	trapHandler    TrapHandler
	UserData       any
	HostErr        error
	hostFuncs      *[]HostFunction
	localHostFuncs []HostFunction
	funcCaller     FuncCaller
	results        []uint64 // see PushResults

	callDepth int
	interrupt atomic.Uint32 // set by Interrupt, consumed by the next poll's exit
	// wake is made by the first host function that waits (see Sleep), and gets a
	// value from every Interrupt after that.
	wake atomic.Pointer[chan struct{}]
}

// SetHostFuncs binds host function callbacks to this execution environment.
func (env *Env) SetHostFuncs(funcs []HostFunction) {
	env.localHostFuncs = funcs
	env.hostFuncs = &env.localHostFuncs
}

// SetHostFuncsPtr binds a shared host function slice pointer to this execution environment.
func (env *Env) SetHostFuncsPtr(funcs *[]HostFunction) {
	env.hostFuncs = funcs
}

// SetGlobals binds global variable storage to the execution environment.
func (env *Env) SetGlobals(globals []uint64) {
	env.Globals = globals
	if len(globals) > 0 {
		env.GlobalsPtr = uintptr(unsafe.Pointer(&env.Globals[0]))
	} else {
		env.GlobalsPtr = 0
	}
}

// SetMemory binds linear memory to the execution environment.
func (env *Env) SetMemory(mem *Memory) {
	env.Memory = mem
	if mem != nil {
		mem.addUser(env)
		env.MemBase = mem.Base()
		env.MemLen = uint64(len(mem.Data))
		env.GuardLo, env.GuardHi = mem.GuardRange()
	} else {
		env.MemBase = 0
		env.MemLen = 0
		env.GuardLo, env.GuardHi = 0, 0
	}
}

// GrowMemory increases linear memory by delta pages and updates env bindings.
func (env *Env) GrowMemory(delta int32) int32 {
	if env.Memory == nil || delta < 0 {
		return -1
	}
	prev := env.Memory.Grow(uint32(delta))
	if prev >= 0 {
		env.SetMemory(env.Memory)
	}
	return prev
}

// SetDataSegments stores data segments for memory.init and data.drop operations.
func (env *Env) SetDataSegments(segs []DataSegment) {
	env.DataSegments = segs
}

// MemoryCopy copies len bytes from src to dst in linear memory.
// Returns false if any range is out of bounds.
func (env *Env) MemoryCopy(dst, src, length uint32) bool {
	if env.Memory == nil {
		return false
	}
	memLen := uint64(len(env.Memory.Data))
	if uint64(dst)+uint64(length) > memLen || uint64(src)+uint64(length) > memLen {
		return false
	}
	if length == 0 {
		return true
	}
	copy(env.Memory.Data[dst:dst+length], env.Memory.Data[src:src+length])
	return true
}

// MemoryFill fills len bytes starting at dst with val in linear memory.
// Returns false if out of bounds.
func (env *Env) MemoryFill(dst, val, length uint32) bool {
	if env.Memory == nil {
		return false
	}
	memLen := uint64(len(env.Memory.Data))
	if uint64(dst)+uint64(length) > memLen {
		return false
	}
	if length == 0 {
		return true
	}
	b := byte(val)
	sub := env.Memory.Data[dst : dst+length]
	if b == 0 {
		clear(sub)
	} else {
		sub[0] = b
		for bp := 1; bp < int(length); bp *= 2 {
			copy(sub[bp:], sub[:bp])
		}
	}
	return true
}

// MemoryInit copies len bytes from passive data segment dataIdx starting at src to dst in linear memory.
func (env *Env) MemoryInit(dst, src, length, dataIdx uint32) bool {
	if env.Memory == nil || int(dataIdx) >= len(env.DataSegments) {
		return false
	}
	seg := &env.DataSegments[dataIdx]
	if seg.Dropped {
		if length > 0 {
			return false
		}
	}
	memLen := uint64(len(env.Memory.Data))
	segLen := uint64(len(seg.Data))
	if uint64(dst)+uint64(length) > memLen || uint64(src)+uint64(length) > segLen {
		return false
	}
	if length == 0 {
		return true
	}
	copy(env.Memory.Data[dst:dst+length], seg.Data[src:src+length])
	return true
}

// DataDrop marks the data segment as dropped.
func (env *Env) DataDrop(dataIdx uint32) {
	if int(dataIdx) < len(env.DataSegments) {
		env.DataSegments[dataIdx].Dropped = true
		env.DataSegments[dataIdx].Data = nil
	}
}

// ActiveVSP returns the active virtual stack pointer (%RSI on amd64), populated during host calls.
func (env *Env) ActiveVSP() uintptr {
	return uintptr(env.Tmp)
}

// ActiveRSI is a backward-compatible alias for ActiveVSP.
func (env *Env) ActiveRSI() uintptr {
	return env.ActiveVSP()
}

// ActiveFunc returns the active function index, populated during host calls.
func (env *Env) ActiveFunc() uint32 {
	return uint32(env.EnvHeader.ActiveFunc)
}

// StackBase returns the base memory address of the virtual stack buffer.
func (env *Env) StackBase() uintptr {
	return env.EnvHeader.StackBase
}

// currentNestedSlotBase returns the virtual stack slot index for staging a nested call frame.
func (env *Env) currentNestedSlotBase() int {
	if env.callDepth == 0 || env.HostArgsPtr == 0 {
		return 0
	}
	argsBytes := (int(env.HostNumArgs)*8 + 15) &^ 15
	topOfStack := env.HostArgsPtr + uintptr(argsBytes)
	base := env.EnvHeader.StackBase
	if topOfStack <= base {
		return 0
	}
	slotIdx := int(topOfStack-base) / 16
	return slotIdx
}

// reserveNestedFrame returns the slot base for a nested (host → Wasm) entry, growing the
// stack so that a full headroom fits above it. The entry function's own frame is never
// limit-checked (call sites only check their callee's frame), so the headroom, which
// covers the largest frame in the module, must be available up front.
func (env *Env) reserveNestedFrame() (int, bool) {
	base := env.currentNestedSlotBase()
	if base+env.headroom >= len(env.slots) {
		if !env.GrowStack() {
			return 0, false
		}
		base = env.currentNestedSlotBase()
	}
	return base, true
}

// StackSlots returns the underlying slice of stack slots.
func (env *Env) StackSlots() []Slot {
	return env.slots
}

// StackLimit returns the upper bound limit pointer for dynamic stack growth.
func (env *Env) StackLimit() uintptr {
	return env.EnvHeader.StackLimit
}

// InitialSlots returns the configured initial number of stack slots.
func (env *Env) InitialSlots() int {
	return env.initialSlots
}

// MaxSlots returns the maximum allowed number of stack slots.
func (env *Env) MaxSlots() int {
	return env.maxSlots
}

func (env *Env) updateStackLimit() {
	if len(env.slots) == 0 {
		env.EnvHeader.StackLimit = 0
		return
	}
	headroom := env.headroom
	if headroom <= 0 {
		headroom = 256
	}
	if headroom >= len(env.slots) {
		headroom = len(env.slots) / 4
		if headroom < 1 {
			headroom = 1
		}
	}
	env.EnvHeader.StackLimit = uintptr(unsafe.Pointer(&env.slots[len(env.slots)-headroom]))
}

// GrowStack doubles the virtual stack buffer up to maxSlots.
// It copies old stack slots to the new buffer without requiring any pointer adjustments,
// updates env.StackBase and env.StackLimit, and updates env.Tmp (holding the active RSI).
// Returns true on success, or false if maxSlots would be exceeded (triggering stack overflow).
func (env *Env) GrowStack() bool {
	oldLen := len(env.slots)
	newLen := oldLen * 2
	minGrow := env.headroom * 2
	if minGrow < 256 {
		minGrow = 256
	}
	if newLen < oldLen+minGrow {
		newLen = oldLen + minGrow
	}
	if newLen > env.maxSlots {
		return false
	}

	newSlots := make([]Slot, newLen)
	copy(newSlots, env.slots)

	oldBase := uintptr(unsafe.Pointer(&env.slots[0]))
	newBase := uintptr(unsafe.Pointer(&newSlots[0]))
	currRSI := uintptr(env.Tmp)

	var offset uintptr
	if currRSI >= oldBase {
		offset = currRSI - oldBase
	}

	env.slots = newSlots
	env.EnvHeader.StackBase = newBase
	if currRSI != 0 {
		env.Tmp = uint64(newBase + offset)
	}
	if env.HostArgsPtr >= oldBase {
		env.HostArgsPtr = newBase + (env.HostArgsPtr - oldBase)
	}
	env.updateStackLimit()

	return true
}

// Reset restores the virtual execution stack and registers to their initial pristine state.
func (env *Env) Reset() {
	env.ClearTrap()
	env.HostErr = nil
	env.EnvHeader.ActiveFunc = 0
	env.Tmp = 0
	env.HostFuncID = 0
	env.HostNumArgs = 0
	env.HostArgsPtr = 0
	env.callDepth = 0
	env.interrupt.Store(0)
	if env.guardedStack {
		clear(env.slots[:env.initialSlots]) // see stackPool on the slots beyond
	} else {
		if len(env.slots) > env.initialSlots {
			env.slots = env.slots[:env.initialSlots]
		}
		clear(env.slots)
	}
	env.EnvHeader.StackBase = uintptr(unsafe.Pointer(&env.slots[0]))
	env.updateStackLimit()
}

// TrapCode returns the execution trap code, or TrapCodeNone if normal.
func (env *Env) TrapCode() abi.TrapCode {
	return abi.TrapCode(env.EnvHeader.TrapCode)
}

// SetTrap records an execution trap condition.
func (env *Env) SetTrap(code abi.TrapCode) {
	env.EnvHeader.TrapCode = uint64(code)
}

// ClearTrap resets the trap code.
func (env *Env) ClearTrap() {
	env.EnvHeader.TrapCode = 0
}

// SetTrapHandler registers a handler called when a trap occurs during Call().
func (env *Env) SetTrapHandler(h TrapHandler) {
	env.trapHandler = h
}

// Result says how Call returns the called function's result.
type Result uint8

const (
	NoResult  Result = iota // the function returns nothing, and Call 0
	Result64                // the whole result slot
	ResultI32               // an i32, zero-extended

	// FloatArgs, or'ed in, says the function has float or vector parameters, which
	// the trampoline then loads into the XMM registers as well.
	FloatArgs  Result = 4
	resultMask Result = 3
)

// Args returns the slots the arguments of the next Call go in: slot 1 and up at the
// root, or above the suspended frames for a call from a host function (see Call). It
// is the fast path of SetArg: a root call writes its arguments straight into the stack.
func (env *Env) Args(n int) []Slot {
	if env.callDepth == 0 {
		return env.slots[1 : 1+n]
	}
	return env.nestedArgs(n)
}

// nestedArgs is Args for a nested call, growing the stack if the slots are not there.
// If it cannot grow, the slots returned are not on the stack, and the call fails in
// reserveNestedFrame.
//
//go:noinline
func (env *Env) nestedArgs(n int) []Slot {
	base := env.currentNestedSlotBase()
	if base+1+n > len(env.slots) {
		if !env.GrowStack() {
			return make([]Slot, n)
		}
		base = env.currentNestedSlotBase()
	}
	return env.slots[base+1 : base+1+n]
}

// Call executes the JIT-compiled function and returns the scalar result as result says
// (with FloatArgs or'ed in when the function has float or vector parameters). The
// arguments are in the slots Args returned.
func (env *Env) Call(code []byte, funcID uint32, result Result) (uint64, error) {
	if env.interrupted() {
		env.EnvHeader.TrapCode = 0
		return 0, env.trapError(abi.TrapCodeInterrupted)
	}
	// A call from a host function into Wasm (nested) runs above the frames of the
	// suspended execution, which it must leave as it found them.
	if env.callDepth > 0 {
		return env.callNested(code, funcID, result)
	}
	env.callDepth = 1
	env.EnvHeader.ActiveFunc = uint64(funcID)
	env.EnvHeader.TrapCode = 0
	env.EnvHeader.FaultPC = 0
	enterJIT(env, &code[0], result&FloatArgs != 0)
	for env.EnvHeader.TrapCode == uint64(abi.TrapCodeNativeStack) {
		env.EnvHeader.TrapCode = 0
		growNativeStack()
		enterJIT(env, &code[0], result&FloatArgs != 0)
	}
	// Wasm code exits to ask for a service (stack growth, a host call, a runtime helper),
	// which resumes it, or for good: on a trap, or when it returns with no trap code.
	// On arm64 the trampoline serves them, and has returned for good.
	for !servicesInTrampoline && env.EnvHeader.TrapCode != uint64(abi.TrapCodeNone) {
		retVal, ok := env.service()
		if !ok {
			break
		}
		resumeJIT(env, *(**byte)(unsafe.Pointer(&env.ResumePC)), retVal)
		for env.EnvHeader.TrapCode == uint64(abi.TrapCodeNativeStack) {
			env.EnvHeader.TrapCode = 0
			growNativeStack()
			resumeJIT(env, *(**byte)(unsafe.Pointer(&env.ResumePC)), retVal)
		}
	}
	env.callDepth = 0
	if env.HostErr != nil || env.EnvHeader.TrapCode != 0 {
		return 0, env.callFailed()
	}
	return env.slots[0].Scalar & resultMasks[result&resultMask], nil
}

// callNested is Call for a call from a host function (see Call). It is kept out of
// Call's frame: the suspended execution's state it saves is large, and a root call
// would clear it on every entry.
//
//go:noinline
func (env *Env) callNested(code []byte, funcID uint32, result Result) (uint64, error) {
	baseSlot, ok := env.reserveNestedFrame()
	if !ok {
		return 0, env.trapError(abi.TrapCodeStackOverflow)
	}
	var caller callerState
	env.saveCaller(baseSlot, &caller)
	env.callDepth++
	env.EnvHeader.ActiveFunc = uint64(funcID)
	env.EnvHeader.TrapCode = 0
	env.EnvHeader.FaultPC = 0
	vsp := uintptr(unsafe.Pointer(&env.slots[baseSlot]))
	enterNestedJIT(env, &code[0], vsp, result&FloatArgs != 0)
	for env.EnvHeader.TrapCode == uint64(abi.TrapCodeNativeStack) {
		env.EnvHeader.TrapCode = 0
		growNativeStack()
		enterNestedJIT(env, &code[0], vsp, result&FloatArgs != 0)
	}
	for !servicesInTrampoline && env.EnvHeader.TrapCode != uint64(abi.TrapCodeNone) {
		retVal, ok := env.service()
		if !ok {
			break
		}
		resumeNestedJIT(env, *(**byte)(unsafe.Pointer(&env.ResumePC)), retVal, vsp)
		for env.EnvHeader.TrapCode == uint64(abi.TrapCodeNativeStack) {
			env.EnvHeader.TrapCode = 0
			growNativeStack()
			resumeNestedJIT(env, *(**byte)(unsafe.Pointer(&env.ResumePC)), retVal, vsp)
		}
	}
	env.callDepth--
	env.restoreCaller(&caller)
	if env.HostErr != nil || env.EnvHeader.TrapCode != 0 {
		return 0, env.callFailed()
	}
	return env.slots[baseSlot].Scalar & resultMasks[result&resultMask], nil
}

// nativeStackRoom is the room the amd64 trampolines require below them on the
// goroutine's stack before they enter compiled code (see platform.FaultStackRoom and
// NATIVE_STACK_CHECK in call_amd64.s). A trampoline that finds less returns with
// TrapCodeNativeStack, and its caller grows the stack and calls it again.
var nativeStackRoom uintptr = platform.FaultStackRoom

// nativeStackFrame is the frame growNativeStack asks Go for: the room, and what the
// trampoline and its wrapper use below their caller.
const nativeStackFrame = platform.FaultStackRoom + 4<<10

// growNativeStack makes the goroutine's stack large enough for a trampoline to find
// nativeStackRoom below it. Its frame does it: Go grows the stack until the frame fits,
// and leaves the stack that size when the function returns. The stack can shrink again
// only while the goroutine is stopped in Go code, and the trampoline checks on every
// entry, so a stack that shrank is grown again.
//
//go:noinline
func growNativeStack() {
	var frame [nativeStackFrame]byte
	keepFrame(&frame)
}

//go:noinline
func keepFrame(*[nativeStackFrame]byte) {}

// resultMasks masks the result slot to what a Result returns.
var resultMasks = [4]uint64{NoResult: 0, Result64: ^uint64(0), ResultI32: 1<<32 - 1}

// callFailed returns what a call that has returned to Go with the host's error or a
// trap code set leaves, and clears them.
//
//go:noinline
func (env *Env) callFailed() error {
	if err := env.HostErr; err != nil {
		env.HostErr = nil
		env.EnvHeader.TrapCode = 0
		return err
	}
	code := abi.TrapCode(env.EnvHeader.TrapCode)
	env.EnvHeader.TrapCode = 0
	return env.trapError(code)
}

// callerState is what a nested call overwrites of the execution it interrupts: the
// header words that describe a suspended Wasm function, from Tmp to SavedRBP (see
// abi.EnvHeader), saved as one block, and Tmp as a slot index, which survives the
// stack moving as it grows.
type callerState struct {
	header  [callerWords]uint64
	tmpSlot int
	argsOff uintptr // HostArgsPtr less the stack base, or 0 for one that is not on the stack
}

const callerWords = (abi.OffsetSavedRBP-abi.OffsetTmp)/8 + 1

var _ [0]struct{} = [abi.OffsetSavedRBP - abi.OffsetTmp - 88]struct{}{} // Tmp .. SavedRBP are contiguous

// saveCaller saves the suspended execution's state for a nested call whose frame is
// reserved at baseSlot, and writes into that slot the metadata stack traces use to step
// from the nested call into the suspended frames: the caller's frame size in the low
// 32 bits of its high word and the caller's function ID in the high 32.
func (env *Env) saveCaller(baseSlot int, s *callerState) {
	s.header = *(*[callerWords]uint64)(unsafe.Pointer(&env.EnvHeader.Tmp))
	s.tmpSlot = 0
	tmp := uintptr(env.Tmp)
	if tmp >= env.EnvHeader.StackBase {
		s.tmpSlot = int(tmp-env.EnvHeader.StackBase) / 16
	}
	s.argsOff = 0
	if p := env.HostArgsPtr; p > env.EnvHeader.StackBase {
		s.argsOff = p - env.EnvHeader.StackBase
	}
	callerFrameBytes := uint32(0)
	if tmp != 0 {
		nestedVSP := uintptr(unsafe.Pointer(&env.slots[baseSlot+1]))
		callerFrameBytes = uint32(nestedVSP - tmp)
	}
	env.slots[baseSlot].Scalar = 0
	env.slots[baseSlot].High = uint64(callerFrameBytes) | uint64(uint32(env.EnvHeader.ActiveFunc))<<32
}

// restoreCaller restores the state saveCaller saved, moving Tmp and HostArgsPtr with the
// stack if it grew, and the stack limit, which grows with it (it is in the block). The
// host function being served finds the frame of its next call back into the instance,
// and the results of the last one, from HostArgsPtr.
func (env *Env) restoreCaller(s *callerState) {
	*(*[callerWords]uint64)(unsafe.Pointer(&env.EnvHeader.Tmp)) = s.header
	if s.tmpSlot > 0 && s.tmpSlot < len(env.slots) {
		env.Tmp = uint64(uintptr(unsafe.Pointer(&env.slots[s.tmpSlot])))
	}
	if s.argsOff != 0 {
		env.HostArgsPtr = env.EnvHeader.StackBase + s.argsOff
	}
	env.updateStackLimit()
}

// service performs what Wasm code exited for, if it is a service, and returns the value
// to resume it with. ok is false for a trap or a return, whose code it leaves in
// EnvHeader.TrapCode, and for a service that trapped.
func (env *Env) service() (retVal uint64, ok bool) {
	code := abi.TrapCode(env.EnvHeader.TrapCode)
	env.EnvHeader.TrapCode = 0
	switch code {
	case abi.TrapCodePreempt:
		return 0, env.servicePreempt()
	case abi.TrapCodeGrowStack:
		if !env.GrowStack() {
			env.EnvHeader.TrapCode = uint64(abi.TrapCodeStackOverflow)
			return 0, false
		}
	case abi.TrapCodeHostCall:
		retVal = env.dispatchHostCall()
		return retVal, env.EnvHeader.TrapCode == 0
	case abi.TrapCodeForeignCall:
		e := *(**TableEntry)(unsafe.Pointer(&env.EnvHeader.ForeignEntry))
		if e.Owner == nil || e.Owner.funcCaller == nil {
			env.EnvHeader.TrapCode = uint64(abi.TrapCodeTableOutOfBounds)
			return 0, false
		}
		retVal = e.Owner.funcCaller.CallForeign(env, e.CodeAddr, env.hostArgs(int(env.EnvHeader.HostNumArgs)))
		return retVal, env.EnvHeader.TrapCode == 0
	case abi.TrapCodeMemoryGrow:
		args := env.hostArgs(1)
		retVal = uint64(uint32(env.GrowMemory(int32(args[0]))))
	case abi.TrapCodeMemoryCopy:
		args := env.hostArgs(3)
		retVal = b2u(env.MemoryCopy(uint32(args[0]), uint32(args[1]), uint32(args[2])))
	case abi.TrapCodeMemoryFill:
		args := env.hostArgs(3)
		retVal = b2u(env.MemoryFill(uint32(args[0]), uint32(args[1]), uint32(args[2])))
	case abi.TrapCodeMemoryInit:
		args := env.hostArgs(4)
		retVal = b2u(env.MemoryInit(uint32(args[0]), uint32(args[1]), uint32(args[2]), uint32(args[3])))
	case abi.TrapCodeDataDrop:
		env.DataDrop(uint32(env.hostArgs(1)[0]))
		retVal = 1
	case abi.TrapCodeTableOp:
		var done bool
		if retVal, done = env.tableOp(env.hostArgs(TableOpArgs)); !done {
			env.EnvHeader.TrapCode = uint64(abi.TrapCodeTableOutOfBounds)
			return 0, false
		}
	default:
		env.EnvHeader.TrapCode = uint64(code)
		return 0, false
	}
	return retVal, true
}

// hostArgs returns the n argument words a host call or runtime helper exit wrote at
// HostArgsPtr.
func (env *Env) hostArgs(n int) []uint64 {
	return unsafe.Slice(*(**uint64)(unsafe.Pointer(&env.HostArgsPtr)), n)
}

// trapError returns the error for a trap: the instance's (see SetTrapHandler), which
// carries a stack trace, or a plain one.
func (env *Env) trapError(code abi.TrapCode) error {
	if env.trapHandler != nil {
		return env.trapHandler.HandleTrap(code)
	}
	return fmt.Errorf("wasm trap: %s", code.String())
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// SetArg sets argument i to the given 64-bit value.
func (env *Env) SetArg(i int, v uint64) {
	env.Args(i + 1)[i].Scalar = v
}

// SetArgV128 sets argument i to the given 128-bit vector value.
func (env *Env) SetArgV128(i int, v [16]byte) {
	env.Args(i + 1)[i].SetV128(v)
}

// V128Result returns the 128-bit vector result stored in root/nested return slot.
func (env *Env) V128Result() [16]byte {
	base := env.currentNestedSlotBase()
	return env.slots[base].V128()
}

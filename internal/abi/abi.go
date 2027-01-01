package abi

import (
	"fmt"
	"unsafe"
)

// Max needs a 64-bit platform: the header compiled code reads (EnvHeader) holds pointers
// at fixed 8-byte offsets, and a linear memory reserves more than 4 GiB of address space.
// On a 32-bit platform the next line fails to compile. Packages build on every 64-bit
// platform; compiled code runs on amd64 and arm64.
const _ = uint(unsafe.Sizeof((*byte)(nil))) - 8

// Virtual stack constants:
const (
	// SlotSize is the 16-byte aligned execution stack slot size for scalar and 128-bit vector values.
	SlotSize = 16

	// ReturnAddrOff is the offset from active frame base (%RSI) where the caller's return address is stored.
	// For a call between Wasm functions, the caller and its frame size are recovered from it
	// (Module.funcAt in package max), so such calls store no other metadata.
	ReturnAddrOff = -16

	// CallerMetaOff is the offset from a frame entered from Go (%RSI) where Go stores packed
	// caller metadata: [CallerFuncIndex (high 32 bits) | CallerFrameBytes (low 32 bits)].
	// A nested (host to Wasm) entry links to the Wasm frame that called the host; the root
	// entry stores 0.
	CallerMetaOff = -8
)

// ExternalKind represents WebAssembly external entity kinds (imports and exports).
type ExternalKind = byte

const (
	ExternalKindFunc   ExternalKind = 0
	ExternalKindTable  ExternalKind = 1
	ExternalKindMemory ExternalKind = 2
	ExternalKindGlobal ExternalKind = 3
)

// EnvHeader is the fixed execution environment header passed to native JIT machine code.
// Its memory layout is strict and shared across JIT backends, assembly trampolines, and the Go runtime.
type EnvHeader struct {
	MemBase      uintptr // offset=0 (pointer to linear memory data buffer)
	StackBase    uintptr // offset=8 (pointer to env.slots[0])
	MemLen       uint64  // offset=16 (length of linear memory in bytes)
	GlobalsPtr   uintptr // offset=24 (pointer to array of 64-bit global values)
	TablePtr     uintptr // offset=32 (pointer to array of TableEntry)
	TableLen     uint64  // offset=40 (number of entries in table)
	Tmp          uint64  // offset=48 (saved active RSI during host call, trap, or stack grow)
	ActiveFunc   uint64  // offset=56 (active function index or saved register during host call/trap)
	TrapCode     uint64  // offset=64 (TrapCode enum: 0 = none, unreachable, oob, etc.)
	ExitPC       uintptr // offset=72 (host resume address in Go assembly enterJIT/resume*)
	StackLimit   uintptr // offset=80 (stack growth trigger threshold)
	ResumePC     uintptr // offset=88 (JIT resume address after stack growth or host call)
	HostFuncID   int32   // offset=96 (target host function ID)
	HostNumArgs  int32   // offset=100 (number of arguments for host call)
	HostArgsPtr  uintptr // offset=104 (pointer to argument buffer on virtual stack)
	SavedR12     uint64  // offset=112 (callee-saved R12 across host suspension)
	SavedR13     uint64  // offset=120 (callee-saved R13 across host suspension)
	SavedR15     uint64  // offset=128 (callee-saved R15 across host suspension)
	SavedRBP     uint64  // offset=136 (callee-saved RBP across host suspension)
	GuardLo      uintptr // offset=144 (start of the guarded memory reservation, or 0 when unguarded)
	GuardHi      uintptr // offset=152 (end of the guarded memory reservation)
	StackGuardLo uintptr // offset=160 (start of the guard region after the virtual stack, or 0 when unguarded)
	StackGuardHi uintptr // offset=168 (end of the virtual stack's guard region)
	ForeignEntry uintptr // offset=176 (the table entry of an indirect call into another instance)

	// Preemption (see vm/preempt.go). Compiled code polls, at loop headers and at the
	// entry of functions a call can reach again, the stack guard of the goroutine
	// running the call (in R14, as in Go's own code; G is for Interrupt): Go asks a
	// goroutine to yield by setting it to StackPreempt.
	// A poll that finds it set jumps to PreemptSavePC, Go code that saves every register
	// compiled code may hold a value in into PreemptGPRs and PreemptXMMs and exits with
	// TrapCodePreempt. PreemptResume is the address the poll resumes at, once the
	// registers are restored.
	//
	// arm64 has more registers to save than the two areas hold: there they are one area
	// of 20 vector registers and two general ones, and PreemptExtra holds the other
	// eleven (see vm/call_arm64.s). Its polls read the goroutine from X28.
	G             uintptr       // offset=184 (the goroutine of the last call, set on entry)
	PreemptSavePC uintptr       // offset=192 (vm.preemptSave)
	PreemptResume uintptr       // offset=200 (where the poll resumes)
	PreemptGPRs   [10]uint64    // offset=208 (RAX, RCX, RDX, RBP, R8, R9, R10, R11, pad)
	PreemptXMMs   [16][2]uint64 // offset=288 (XMM0-XMM15)
	FaultPC       uintptr       // offset=544 (PC of a JIT access that faulted in a guard region, else 0)
	TablesPtr     uintptr       // offset=552 (pointer to a {entries, length} pair per table)
	PreemptExtra  [12]uint64    // offset=560 (arm64: X3-X7, X10-X15, pad)
}

// The goroutine fields compiled code reads (see EnvHeader.G): a g's stack guard is at
// GStackGuard0, after its stack bounds, and holds StackPreempt when the runtime asks the
// goroutine to yield (runtime.stackPreempt). Package vm checks the layout at startup.
const (
	GStackLo     = 0
	GStackHi     = 8
	GStackGuard0 = 16
	StackPreempt = ^uintptr(1313) // 0xfffffffffffffade
)

// EnvHeader memory offsets:
const (
	OffsetMemBase       = int32(unsafe.Offsetof(EnvHeader{}.MemBase))       // 0
	OffsetStackBase     = int32(unsafe.Offsetof(EnvHeader{}.StackBase))     // 8
	OffsetMemLen        = int32(unsafe.Offsetof(EnvHeader{}.MemLen))        // 16
	OffsetGlobals       = int32(unsafe.Offsetof(EnvHeader{}.GlobalsPtr))    // 24
	OffsetTable         = int32(unsafe.Offsetof(EnvHeader{}.TablePtr))      // 32
	OffsetTableLen      = int32(unsafe.Offsetof(EnvHeader{}.TableLen))      // 40
	OffsetTables        = int32(unsafe.Offsetof(EnvHeader{}.TablesPtr))     // 552
	OffsetTmp           = int32(unsafe.Offsetof(EnvHeader{}.Tmp))           // 48
	OffsetActiveFunc    = int32(unsafe.Offsetof(EnvHeader{}.ActiveFunc))    // 56
	OffsetTrapCode      = int32(unsafe.Offsetof(EnvHeader{}.TrapCode))      // 64
	OffsetExitPC        = int32(unsafe.Offsetof(EnvHeader{}.ExitPC))        // 72
	OffsetStackLimit    = int32(unsafe.Offsetof(EnvHeader{}.StackLimit))    // 80
	OffsetResumePC      = int32(unsafe.Offsetof(EnvHeader{}.ResumePC))      // 88
	OffsetHostFuncID    = int32(unsafe.Offsetof(EnvHeader{}.HostFuncID))    // 96
	OffsetHostNumArgs   = int32(unsafe.Offsetof(EnvHeader{}.HostNumArgs))   // 100
	OffsetHostArgsPtr   = int32(unsafe.Offsetof(EnvHeader{}.HostArgsPtr))   // 104
	OffsetSavedR12      = int32(unsafe.Offsetof(EnvHeader{}.SavedR12))      // 112
	OffsetSavedR13      = int32(unsafe.Offsetof(EnvHeader{}.SavedR13))      // 120
	OffsetSavedR15      = int32(unsafe.Offsetof(EnvHeader{}.SavedR15))      // 128
	OffsetSavedRBP      = int32(unsafe.Offsetof(EnvHeader{}.SavedRBP))      // 136
	OffsetGuardLo       = int32(unsafe.Offsetof(EnvHeader{}.GuardLo))       // 144
	OffsetGuardHi       = int32(unsafe.Offsetof(EnvHeader{}.GuardHi))       // 152
	OffsetStackGuardLo  = int32(unsafe.Offsetof(EnvHeader{}.StackGuardLo))  // 160
	OffsetStackGuardHi  = int32(unsafe.Offsetof(EnvHeader{}.StackGuardHi))  // 168
	OffsetForeignEntry  = int32(unsafe.Offsetof(EnvHeader{}.ForeignEntry))  // 176
	OffsetG             = int32(unsafe.Offsetof(EnvHeader{}.G))             // 184
	OffsetPreemptSavePC = int32(unsafe.Offsetof(EnvHeader{}.PreemptSavePC)) // 192
	OffsetPreemptResume = int32(unsafe.Offsetof(EnvHeader{}.PreemptResume)) // 200
	OffsetPreemptGPRs   = int32(unsafe.Offsetof(EnvHeader{}.PreemptGPRs))   // 208
	OffsetPreemptXMMs   = int32(unsafe.Offsetof(EnvHeader{}.PreemptXMMs))   // 288
	OffsetPreemptExtra  = int32(unsafe.Offsetof(EnvHeader{}.PreemptExtra))  // 560
	OffsetFaultPC       = int32(unsafe.Offsetof(EnvHeader{}.FaultPC))       // 544
)

// TrapCode represents a WebAssembly execution trap condition or JIT exit request.
type TrapCode uint64

const (
	TrapCodeNone TrapCode = iota
	TrapCodeUnreachable
	TrapCodeIntegerDivisionByZero
	TrapCodeIntegerOverflow
	TrapCodeMemoryOutOfBounds
	TrapCodeTableOutOfBounds
	TrapCodeIndirectCallSignatureMismatch
	TrapCodeStackOverflow
	TrapCodeGrowStack
	TrapCodeHostCall
	TrapCodeMemoryGrow
	TrapCodeMemoryCopy
	TrapCodeMemoryFill
	TrapCodeMemoryInit
	TrapCodeDataDrop
	TrapCodeInvalidConversionToInteger
	// TrapCodeForeignCall asks Go to make an indirect call whose table entry
	// (EnvHeader.ForeignEntry) belongs to another instance, which runs on its own state.
	TrapCodeForeignCall
	// TrapCodeForeignCallUnsupported is an indirect call into another instance of a
	// function with v128 values, which such calls do not carry.
	TrapCodeForeignCallUnsupported
	// TrapCodePreempt is a poll that found the goroutine asked to yield (see
	// EnvHeader.G): Go yields, or traps with TrapCodeInterrupted if the instance was
	// interrupted, and otherwise resumes.
	TrapCodePreempt
	// TrapCodeInterrupted ends a call that Instance.Interrupt interrupted.
	TrapCodeInterrupted
	// TrapCodeTableOp asks Go for a table operation (see vm.TableOpGet and the rest).
	TrapCodeTableOp
	// TrapCodeNativeStack is set by a trampoline, never by compiled code: the
	// goroutine's stack has too little room below it for a fault to be delivered
	// (see vm.nativeStackRoom). Go grows the stack and enters again.
	TrapCodeNativeStack

	// Backward compatibility alias:
	TrapCodeGrowMemory = TrapCodeMemoryGrow
)

func (c TrapCode) String() string {
	switch c {
	case TrapCodeInvalidConversionToInteger:
		return "invalid conversion to integer"
	case TrapCodeMemoryGrow:
		return "grow memory"
	case TrapCodeMemoryCopy:
		return "memory copy"
	case TrapCodeMemoryFill:
		return "memory fill"
	case TrapCodeMemoryInit:
		return "memory init"
	case TrapCodeDataDrop:
		return "data drop"
	case TrapCodeUnreachable:
		return "unreachable instruction executed"
	case TrapCodeIntegerDivisionByZero:
		return "integer divide by zero"
	case TrapCodeIntegerOverflow:
		return "integer overflow"
	case TrapCodeMemoryOutOfBounds:
		return "out of bounds memory access"
	case TrapCodeTableOutOfBounds:
		return "undefined element: out of bounds table access"
	case TrapCodeIndirectCallSignatureMismatch:
		return "indirect call type mismatch"
	case TrapCodeStackOverflow:
		return "stack overflow"
	case TrapCodeGrowStack:
		return "grow stack"
	case TrapCodeHostCall:
		return "host call"
	case TrapCodeForeignCall:
		return "call into another instance"
	case TrapCodeForeignCallUnsupported:
		return "indirect call into another instance with v128 values (unsupported)"
	case TrapCodePreempt:
		return "preempt"
	case TrapCodeInterrupted:
		return "interrupted"
	case TrapCodeTableOp:
		return "table operation"
	default:
		return fmt.Sprintf("trap(0x%x)", uint64(c))
	}
}

// A function table entry, as call_indirect reads it (vm.TableEntry): the function's code
// address, its signature's canonical ID, and the Env of the instance whose code it is.
const (
	TableEntrySize      = 32
	TableEntryShift     = 5 // log2(TableEntrySize)
	TableEntryCodeAddr  = 0
	TableEntryTypeIndex = 8
	TableEntryOwner     = 16
)

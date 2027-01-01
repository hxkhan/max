package rt

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/vm"
)

type globalAlias struct {
	targetInst *Instance
	targetIdx  int
}

// Instance represents an isolated runtime execution state of a compiled module.
// It owns its own linear memory, globals, and execution stack environment.
type Instance struct {
	mod           *Module
	env           *vm.Env
	mem           *Memory
	memories      []*Memory
	globals       []uint64
	globalAliases map[int]globalAlias
	tables        []*vm.Table
	// inSharedTable is set once an element segment wrote into an imported table.
	inSharedTable bool
	imports       *resolvedImports // where the imports come from (see resolveImports)
	funcs         []Func           // the exported functions, as mod.exportedFuncs lists them
	userData      any
}

// Module returns the compiled Module from which this instance was instantiated.
func (inst *Instance) Module() *Module {
	return inst.mod
}

// Memory returns the primary linear memory for this module instance, or nil if none.
func (inst *Instance) Memory() *Memory {
	return inst.mem
}

// MemoryByIndex returns the linear memory at the given memory index.
func (inst *Instance) MemoryByIndex(idx int) *Memory {
	if idx < 0 || idx >= len(inst.memories) {
		return nil
	}
	return inst.memories[idx]
}

// Func returns the exported function with the specified name, or nil if not found.
func (inst *Instance) Func(name string) *Func {
	if i, ok := inst.mod.funcExports[name]; ok && int(i) < len(inst.funcs) {
		return &inst.funcs[i]
	}
	return nil
}

// FuncByIndex returns the function at index idx of the module's function index space
// (imports first), exported or not, or nil if there is none.
func (inst *Instance) FuncByIndex(idx int) *Func {
	if inst.mod == nil || inst.mod.funcs == nil || idx < 0 || idx >= len(inst.mod.funcs) {
		return nil
	}
	return newFunc(inst, &inst.mod.funcs[idx])
}

// Global returns the value of an exported global by name.
func (inst *Instance) Global(name string) (uint64, bool) {
	exp, ok := inst.mod.Export(name)
	if !ok || exp.Kind != abi.ExternalKindGlobal {
		return 0, false
	}
	return inst.GlobalByIndex(int(exp.Index)), true
}

// GlobalV128 returns the 128-bit vector value of an exported global by name.
func (inst *Instance) GlobalV128(name string) ([16]byte, bool) {
	exp, ok := inst.mod.Export(name)
	if !ok || exp.Kind != abi.ExternalKindGlobal {
		return [16]byte{}, false
	}
	return inst.GlobalV128ByIndex(int(exp.Index)), true
}

// GlobalByIndex returns the scalar value of the global at the specified index.
func (inst *Instance) GlobalByIndex(idx int) uint64 {
	if inst.globalAliases != nil {
		if alias, ok := inst.globalAliases[idx]; ok {
			return alias.targetInst.GlobalByIndex(alias.targetIdx)
		}
	}
	slot := idx * 2
	if slot < 0 || slot >= len(inst.globals) {
		return 0
	}
	return inst.globals[slot]
}

// GlobalV128ByIndex returns the 128-bit vector value of the global at the specified index.
func (inst *Instance) GlobalV128ByIndex(idx int) [16]byte {
	if inst.globalAliases != nil {
		if alias, ok := inst.globalAliases[idx]; ok {
			return alias.targetInst.GlobalV128ByIndex(alias.targetIdx)
		}
	}
	slot := idx * 2
	if slot < 0 || slot+1 >= len(inst.globals) {
		return [16]byte{}
	}
	var b [16]byte
	binary.LittleEndian.PutUint64(b[0:8], inst.globals[slot])
	binary.LittleEndian.PutUint64(b[8:16], inst.globals[slot+1])
	return b
}

// SetGlobal updates the scalar value of an exported global by name.
func (inst *Instance) SetGlobal(name string, val uint64) bool {
	exp, ok := inst.mod.Export(name)
	if !ok || exp.Kind != abi.ExternalKindGlobal {
		return false
	}
	return inst.SetGlobalByIndex(int(exp.Index), val)
}

// SetGlobalV128 updates the 128-bit vector value of an exported global by name.
func (inst *Instance) SetGlobalV128(name string, val [16]byte) bool {
	exp, ok := inst.mod.Export(name)
	if !ok || exp.Kind != abi.ExternalKindGlobal {
		return false
	}
	return inst.SetGlobalV128ByIndex(int(exp.Index), val)
}

// SetGlobalByIndex updates the scalar value of the global at the specified index.
func (inst *Instance) SetGlobalByIndex(idx int, val uint64) bool {
	if inst.globalAliases != nil {
		if alias, ok := inst.globalAliases[idx]; ok {
			return alias.targetInst.SetGlobalByIndex(alias.targetIdx, val)
		}
	}
	slot := idx * 2
	if slot >= 0 && slot < len(inst.globals) {
		inst.globals[slot] = val
		return true
	}
	return false
}

// SetGlobalV128ByIndex updates the 128-bit vector value of the global at the specified index.
func (inst *Instance) SetGlobalV128ByIndex(idx int, val [16]byte) bool {
	if inst.globalAliases != nil {
		if alias, ok := inst.globalAliases[idx]; ok {
			return alias.targetInst.SetGlobalV128ByIndex(alias.targetIdx, val)
		}
	}
	slot := idx * 2
	if slot >= 0 && slot+1 < len(inst.globals) {
		inst.globals[slot] = binary.LittleEndian.Uint64(val[0:8])
		inst.globals[slot+1] = binary.LittleEndian.Uint64(val[8:16])
		return true
	}
	return false
}

// SetMemory sets the primary linear memory for this instance.
func (inst *Instance) SetMemory(mem *Memory) {
	inst.mem = mem
	if len(inst.memories) == 0 {
		inst.memories = []*Memory{mem}
	} else {
		inst.memories[0] = mem
	}
	if mem != nil {
		inst.env.SetMemory(mem.raw)
	} else {
		inst.env.SetMemory(nil)
	}
}

// GrowMemory increases the primary linear memory by delta pages (64 KiB each)
// and updates the execution environment's memory base and length bounds.
func (inst *Instance) GrowMemory(pages uint32) (int32, error) {
	if inst.env == nil {
		return -1, fmt.Errorf("instance is closed")
	}
	prev := inst.env.GrowMemory(int32(pages))
	if prev < 0 {
		return -1, fmt.Errorf("failed to grow linear memory by %d pages", pages)
	}
	return prev, nil
}

// StackSlots returns the current capacity of the instance's execution stack in 16-byte slots.
func (inst *Instance) StackSlots() int {
	if inst.env == nil {
		return 0
	}
	return len(inst.env.StackSlots())
}

// Data returns user-defined context or state attached to this instance, or nil if not set.
func (inst *Instance) Data() any {
	return inst.userData
}

// SetData attaches a value of the host's to this instance. Host functions read it
// with Caller.Data.
func (inst *Instance) SetData(data any) {
	inst.userData = data
}

// Caller returns the Caller execution context for host functions.
func (inst *Instance) Caller() *Caller {
	return (*Caller)(unsafe.Pointer(inst.env))
}

// Interrupt makes the call running on the instance, or the next one if none is
// running, fail with a TrapError of code TrapCodeInterrupted at its next
// preemption poll: within microseconds, or within about 10 ms of a host function
// returning if it is in one at the time. A host function is not cut short, unless it
// waits in Caller.Sleep, as WASI's poll_oneoff does. It may be called from any
// goroutine. Code compiled with Config.DisablePreemption does not poll, so only a
// later call is stopped.
func (inst *Instance) Interrupt() {
	if env := inst.env; env != nil {
		env.Interrupt()
	}
}

// Close releases the instance's resources at once: its virtual stack, and the
// memories it created, once every instance that imported them is closed too. The last
// instance of a module that Engine.Instantiate compiled releases the module's code as
// well, unless the module imports or exports a table. A memory
// a host made (NewMemory) is the host's to keep. Slices of a released memory's data
// (Memory.Bytes, Memory.View) are invalid afterwards, as a file's descriptor is after
// its Close: the memory's pages go back to a pool, and the next instance gets them.
func (inst *Instance) Close() error {
	if inst.env != nil {
		defer inst.mod.instanceClosed(inst.env.InCall())
		inst.env.ReleaseStack()
		// References to its functions are null from now on.
		inst.env.ReleaseRefs()
	}
	for i, mem := range inst.memories {
		if mem != nil && (inst.ownsMemory(i) || inst.imports.memories[i].inst != nil) {
			mem.release()
		}
	}
	inst.env = nil
	inst.mem = nil
	inst.memories = nil
	inst.globals = nil
	inst.tables = nil
	inst.funcs = nil
	inst.userData = nil
	return nil
}

// TrapError represents an unhandled execution trap accompanied by a captured stack trace.
type TrapError struct {
	Code       TrapCode
	Message    string
	StackTrace []StackFrame
}

func (e *TrapError) Error() string {
	if len(e.StackTrace) == 0 {
		return fmt.Sprintf("wasm trap: %s", e.Message)
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("wasm trap: %s\n", e.Message))
	sb.WriteString("WebAssembly Call Stack:\n")
	const maxFrames = 50
	if len(e.StackTrace) <= maxFrames {
		for i, f := range e.StackTrace {
			sb.WriteString(fmt.Sprintf("  [%d] %s\n", i, f.String()))
		}
	} else {
		for i := 0; i < 30; i++ {
			sb.WriteString(fmt.Sprintf("  [%d] %s\n", i, e.StackTrace[i].String()))
		}
		sb.WriteString(fmt.Sprintf("  ... [%d frames omitted] ...\n", len(e.StackTrace)-40))
		for i := len(e.StackTrace) - 10; i < len(e.StackTrace); i++ {
			sb.WriteString(fmt.Sprintf("  [%d] %s\n", i, e.StackTrace[i].String()))
		}
	}
	return sb.String()
}

// instanceHooks is how package vm reaches an instance: it implements vm.TrapHandler and
// vm.FuncCaller, whose methods would otherwise be part of Instance's API.
type instanceHooks Instance

// HandleTrap returns the error for a trap of the instance's code: a TrapError with the
// stack trace (see vm.TrapHandler).
func (h *instanceHooks) HandleTrap(code abi.TrapCode) error {
	inst := (*Instance)(h)
	inst.attributeFault()
	return inst.newTrapError(code)
}

// attributeFault makes an access that faulted in a guard region the active function,
// as a trap stub emitted in that function would have (the shared fault stubs do not
// know which function they were entered from).
//
// A stack overflow may fault on a call's store of its return address, after RSI moved
// to the callee's frame, which lies in the guard region; the active frame is then the
// caller's, one frame of the faulting function below.
func (inst *Instance) attributeFault() {
	env := inst.env
	pc := env.FaultPC
	if pc == 0 {
		return
	}
	env.FaultPC = 0
	if inst.mod == nil || inst.mod.funcs == nil {
		return
	}
	f := inst.mod.funcAt(pc)
	if f < 0 {
		return
	}
	env.EnvHeader.ActiveFunc = uint64(f)
	if lo := env.EnvHeader.StackGuardLo; lo != 0 && uintptr(env.Tmp)-abi.SlotSize >= lo {
		env.Tmp -= uint64(inst.mod.funcs[f].Frame*abi.SlotSize + abi.SlotSize)
	}
}

// newTrapError returns a TrapError for code with the instance's current stack trace.
func (inst *Instance) newTrapError(code TrapCode) *TrapError {
	return &TrapError{
		Code:       code,
		Message:    code.String(),
		StackTrace: inst.CaptureStackTrace(),
	}
}

// StackFrame represents a single frame in an active WebAssembly call stack.
type StackFrame struct {
	FuncIndex uint32
	FuncName  string
	PC        uintptr // Return address instruction pointer (0 for innermost active frame)
	FrameBase uintptr // Memory address of the frame base (%RSI)
}

// String returns a human-readable representation of the stack frame.
func (f StackFrame) String() string {
	if f.PC != 0 {
		return fmt.Sprintf("%s (func_idx: %d, pc: 0x%x, frame_base: 0x%x)", f.FuncName, f.FuncIndex, f.PC, f.FrameBase)
	}
	return fmt.Sprintf("%s (func_idx: %d, active, frame_base: 0x%x)", f.FuncName, f.FuncIndex, f.FrameBase)
}

// CaptureStackTrace inspects the virtual stack buffer (%RSI) and returns the current call chain.
// When called from within an imported host function callback, it reconstructs the exact caller hierarchy.
func (inst *Instance) CaptureStackTrace() []StackFrame {
	if inst.env == nil {
		return nil
	}
	activeVSP := inst.env.ActiveVSP()
	stackBase := inst.env.StackBase()
	if activeVSP == 0 || stackBase == 0 || activeVSP <= stackBase {
		return nil
	}

	var frames []StackFrame
	currFunc := inst.env.ActiveFunc()
	var currentName string
	if inst.mod != nil && inst.mod.funcs != nil && int(currFunc) < len(inst.mod.funcs) {
		currentName = inst.mod.funcs[currFunc].Name
	}
	if currentName == "" {
		currentName = fmt.Sprintf("func$%d", currFunc)
	}

	// Frame 0: The currently active function
	frames = append(frames, StackFrame{
		FuncIndex: currFunc,
		FuncName:  currentName,
		PC:        0,
		FrameBase: activeVSP,
	})

	// Walk backward through the return addresses at [abi.ReturnAddrOff]. The function
	// containing a return address is the caller, and every call advances RSI by the
	// caller's FrameSlots*16+16. A return address outside the module's code is a Go
	// trampoline's exit: the frame was entered from Go, which stored caller metadata at
	// [abi.CallerMetaOff], zero at the root and a link to the calling Wasm frame for a
	// nested (host to Wasm) entry.
	curr := activeVSP
	if lo := inst.env.EnvHeader.StackGuardLo; lo != 0 && curr-abi.SlotSize >= lo {
		return frames // defensive: never read the guard region
	}
	for curr > stackBase+16 && inst.mod != nil && inst.mod.funcs != nil {
		var currPtr unsafe.Pointer
		*(*uintptr)(unsafe.Pointer(&currPtr)) = curr
		returnAddr := *(*uintptr)(unsafe.Add(currPtr, abi.ReturnAddrOff))
		var callerFuncIdx, callerFrameBytes uint32
		if caller := inst.mod.funcAt(returnAddr); caller >= 0 {
			callerFuncIdx = uint32(caller)
			callerFrameBytes = uint32(inst.mod.funcs[caller].Frame*abi.SlotSize + abi.SlotSize)
		} else {
			callerFrameBytes = *(*uint32)(unsafe.Add(currPtr, abi.CallerMetaOff))
			callerFuncIdx = *(*uint32)(unsafe.Add(currPtr, abi.CallerMetaOff+4))
			if callerFrameBytes == 0 {
				break // Reached root frame called from Go
			}
		}

		var fnName string
		if inst.mod != nil && inst.mod.funcs != nil && int(callerFuncIdx) < len(inst.mod.funcs) {
			fnName = inst.mod.funcs[callerFuncIdx].Name
		}
		if fnName == "" {
			fnName = fmt.Sprintf("func$%d", callerFuncIdx)
		}

		frames = append(frames, StackFrame{
			FuncIndex: callerFuncIdx,
			FuncName:  fnName,
			PC:        returnAddr,
			FrameBase: curr - uintptr(callerFrameBytes),
		})

		curr -= uintptr(callerFrameBytes)
	}

	return frames
}

// FormatStackTrace formats the stack frames into a human-readable backtrace string.
func (inst *Instance) FormatStackTrace(frames []StackFrame) string {
	if len(frames) == 0 {
		return "WebAssembly Call Stack: <empty>"
	}
	var sb strings.Builder
	sb.WriteString("WebAssembly Call Stack:\n")
	for i, f := range frames {
		offsetStr := ""
		if inst.mod != nil && inst.mod.funcs != nil && int(f.FuncIndex) < len(inst.mod.funcs) {
			fn := &inst.mod.funcs[f.FuncIndex]
			if len(fn.Code) > 0 && f.PC != 0 {
				start := uintptr(unsafe.Pointer(unsafe.SliceData(fn.Code)))
				if f.PC >= start && f.PC < start+uintptr(len(fn.Code)) {
					offsetStr = fmt.Sprintf(" +0x%x", f.PC-start)
				}
			}
		}
		sb.WriteString(fmt.Sprintf("  [%d] %s%s\n", i, f.String(), offsetStr))
	}
	return sb.String()
}

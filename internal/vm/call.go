package vm

import (
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
)

// HostFunction is the signature for Go callbacks callable from JIT code.
type HostFunction func(env *Env, args []uint64) uint64

// A call that Go makes for compiled code, of a host function or of a function of another
// instance, returns its first result as a register does. The results after it go where
// a function of the instance itself would have left them: in the 16-byte slots just
// above the callee's parameters, counted from the end of the calling frame, where the
// code after the call loads them (ir.InstCallResult).

// CallFrameSize returns the size of the frame of the code that exited for the call
// being served. With it SetCallResult finds the frame again after the stack has moved,
// which a call back into the instance can cause.
func (env *Env) CallFrameSize() uintptr {
	return env.HostArgsPtr - uintptr(env.Tmp)
}

// SetCallResult stores v as the result in slot (the parameter count plus the result's
// index, less one) of the call being served, whose frame size CallFrameSize gave.
func (env *Env) SetCallResult(frameSize uintptr, slot int, v uint64) {
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = uintptr(env.Tmp) + frameSize + uintptr(slot)*abi.SlotSize
	*(*uint64)(p) = v
}

// PushResults returns n zeroed words for a host function to write its results to, until
// PopResults. They nest, as host functions do when one calls back into the instance.
func (env *Env) PushResults(n int) []uint64 {
	at := len(env.results)
	for range n {
		env.results = append(env.results, 0)
	}
	return env.results[at : at+n : at+n]
}

// PopResults gives back the last n words of PushResults.
func (env *Env) PopResults(n int) {
	env.results = env.results[:len(env.results)-n]
}

// dispatchHostCall executes the host callback registered for env.HostFuncID on a clean Go stack.
//
//go:nosplit
func (env *Env) dispatchHostCall() uint64 {
	funcID := env.HostFuncID
	funcs := env.hostFuncs
	if funcs == nil || int(funcID) >= len(*funcs) {
		env.EnvHeader.TrapCode = uint64(abi.TrapCodeIndirectCallSignatureMismatch)
		return 0
	}
	fn := (*funcs)[funcID]
	if fn == nil {
		env.EnvHeader.TrapCode = uint64(abi.TrapCodeIndirectCallSignatureMismatch)
		return 0
	}
	var args []uint64
	if env.HostNumArgs > 0 && env.HostArgsPtr != 0 {
		var rawPtr unsafe.Pointer
		*(*uintptr)(unsafe.Pointer(&rawPtr)) = env.HostArgsPtr
		args = unsafe.Slice((*uint64)(rawPtr), int(env.HostNumArgs))
	}
	return fn(env, args)
}

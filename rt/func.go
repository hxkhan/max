package rt

import (
	"fmt"

	"github.com/hxkhan/max/internal/vm"
	"github.com/hxkhan/max/internal/wasm"
)

// Func represents an instantiated, callable JIT-compiled WebAssembly function.
type Func struct {
	inst *Instance
	fn   *function

	// result says how the call returns the result, worked out once (see call).
	result vm.Result
	// argMask masks each of the first arguments to its type's width (see setArg), so
	// the fixed-arity calls mask without a branch or another call.
	argMask [4]uint64
}

func newFunc(inst *Instance, fn *function) *Func {
	f := &Func{}
	initFunc(f, inst, fn)
	return f
}

// initFunc makes f the callable function fn of inst (see newFunc).
func initFunc(f *Func, inst *Instance, fn *function) {
	*f = Func{inst: inst, fn: fn}
	switch {
	case len(fn.Results) > 0 && fn.Results[0] == wasm.ValTypeI32:
		f.result = vm.ResultI32
	case len(fn.Results) > 0:
		f.result = vm.Result64
	}
	for _, t := range fn.Params {
		if t != wasm.ValTypeI32 && t != wasm.ValTypeI64 && !t.IsRef() {
			f.result |= vm.FloatArgs
		}
	}
	for i := range f.argMask {
		f.argMask[i] = ^uint64(0)
		if i < len(fn.Params) && fn.Params[i] == wasm.ValTypeI32 {
			f.argMask[i] = 0xffffffff
		}
	}
}

// TableEntry returns f's entry for a host table (see HostModule.ExportTableWithEntries).
// Called through a table, f runs on its own instance's state, whichever instance calls.
func (f *Func) TableEntry() TableEntry {
	e, _ := f.inst.tableEntry(f.fn.Index)
	return TableEntry{e: e, runtime: f.inst.mod.runtime}
}

// Name returns the name of the function.
func (f *Func) Name() string {
	return f.fn.Name
}

// Signature returns the parameter and result value types of the function.
func (f *Func) Signature() FuncType {
	return wasm.FuncType{
		Params:  f.fn.Params,
		Results: f.fn.Results,
	}
}

//go:noinline
func (f *Func) errParamMismatch(got int) error {
	if f.fn.Name != "" {
		return fmt.Errorf("max: function %q expects %d arguments, but got %d", f.fn.Name, len(f.fn.Params), got)
	}
	return fmt.Errorf("max: function expects %d arguments, but got %d", len(f.fn.Params), got)
}

// setArg sets argument i. An i32 argument keeps only its low 32 bits: compiled code
// relies on i32 values being zero-extended in registers, for example when one is used
// as a memory address without a bounds check.
func (f *Func) setArg(i int, v uint64) {
	if i < len(f.fn.Params) && f.fn.Params[i] == wasm.ValTypeI32 {
		v = uint64(uint32(v))
	}
	f.inst.env.SetArg(i, v)
}

func (f *Func) call() (uint64, error) {
	return f.inst.env.Call(f.fn.Code, f.fn.Index, f.result)
}

// Call0 invokes a function taking 0 arguments. Zero heap allocations.
func (f *Func) Call0() (uint64, error) {
	if len(f.fn.Params) != 0 {
		return 0, f.errParamMismatch(0)
	}
	return f.call()
}

// Call1 invokes a function taking 1 argument. Zero heap allocations.
func (f *Func) Call1(arg0 uint64) (uint64, error) {
	if len(f.fn.Params) != 1 {
		return 0, f.errParamMismatch(1)
	}
	f.inst.env.Args(1)[0].Scalar = arg0 & f.argMask[0]
	return f.call()
}

// Call2 invokes a function taking 2 arguments. Zero heap allocations.
func (f *Func) Call2(arg0, arg1 uint64) (uint64, error) {
	if len(f.fn.Params) != 2 {
		return 0, f.errParamMismatch(2)
	}
	args := f.inst.env.Args(2)
	args[0].Scalar = arg0 & f.argMask[0]
	args[1].Scalar = arg1 & f.argMask[1]
	return f.call()
}

// Call3 invokes a function taking 3 arguments. Zero heap allocations.
func (f *Func) Call3(arg0, arg1, arg2 uint64) (uint64, error) {
	if len(f.fn.Params) != 3 {
		return 0, f.errParamMismatch(3)
	}
	args := f.inst.env.Args(3)
	args[0].Scalar = arg0 & f.argMask[0]
	args[1].Scalar = arg1 & f.argMask[1]
	args[2].Scalar = arg2 & f.argMask[2]
	return f.call()
}

// Call4 invokes a function taking 4 arguments. Zero heap allocations.
func (f *Func) Call4(arg0, arg1, arg2, arg3 uint64) (uint64, error) {
	if len(f.fn.Params) != 4 {
		return 0, f.errParamMismatch(4)
	}
	args := f.inst.env.Args(4)
	args[0].Scalar = arg0 & f.argMask[0]
	args[1].Scalar = arg1 & f.argMask[1]
	args[2].Scalar = arg2 & f.argMask[2]
	args[3].Scalar = arg3 & f.argMask[3]
	return f.call()
}

// Call invokes a function taking variadic arguments.
func (f *Func) Call(args ...uint64) (uint64, error) {
	if len(args) != len(f.fn.Params) {
		return 0, f.errParamMismatch(len(args))
	}
	for i, arg := range args {
		f.setArg(i, arg)
	}
	return f.call()
}

// CallV128 invokes a function returning a 128-bit vector result.
func (f *Func) CallV128(args ...uint64) ([16]byte, error) {
	if len(args) != len(f.fn.Params) {
		return [16]byte{}, f.errParamMismatch(len(args))
	}
	for i, arg := range args {
		f.setArg(i, arg)
	}
	if _, err := f.inst.env.Call(f.fn.Code, f.fn.Index, vm.Result64|f.result&vm.FloatArgs); err != nil {
		return [16]byte{}, err
	}
	return f.inst.env.V128Result(), nil
}

// SetArg sets argument i to the given 64-bit value.
func (f *Func) SetArg(i int, v uint64) {
	f.setArg(i, v)
}

// SetArgV128 sets argument i to the given 128-bit vector value.
func (f *Func) SetArgV128(i int, v [16]byte) {
	f.inst.env.SetArgV128(i, v)
}

// CallRaw invokes the function using arguments previously prepared with SetArg / SetArgV128.
func (f *Func) CallRaw() (uint64, error) {
	return f.call()
}

// V128Result returns the latest 128-bit vector result from the instance.
func (f *Func) V128Result() [16]byte {
	return f.inst.env.V128Result()
}

// CallMulti invokes a function and returns all its results, for one with several:
// each as Call returns the first, a v128 as its low 64 bits (see ResultV128).
func (f *Func) CallMulti(args ...uint64) ([]uint64, error) {
	first, err := f.Call(args...)
	if err != nil {
		return nil, err
	}
	res := make([]uint64, len(f.fn.Results))
	for i := range res {
		if i == 0 {
			res[0] = first
		} else {
			res[i] = f.Result(i)
		}
	}
	return res, nil
}

// Result returns result i, 1 or more, of the function's last call; the call itself
// returns result 0. An i32 or f32 is in the low 32 bits. It is valid until the next call
// on the instance.
func (f *Func) Result(i int) uint64 {
	if i < 1 || i >= len(f.fn.Results) {
		return 0
	}
	// The results after the first are in the frame, just above the parameters.
	n := len(f.fn.Params) + i
	v := f.inst.env.Args(n)[n-1].Scalar
	if t := f.fn.Results[i]; t == wasm.ValTypeI32 || t == wasm.ValTypeF32 {
		v = uint64(uint32(v))
	}
	return v
}

// ResultV128 returns result i of the function's last call as a 128-bit vector (see
// Result); result 0 is V128Result.
func (f *Func) ResultV128(i int) [16]byte {
	if i < 1 || i >= len(f.fn.Results) {
		return f.inst.env.V128Result()
	}
	n := len(f.fn.Params) + i
	return f.inst.env.Args(n)[n-1].V128()
}

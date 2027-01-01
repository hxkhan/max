package wasi

import (
	"runtime"

	"github.com/hxkhan/max/rt"
)

func (c *Context) argsSizesGet(caller *rt.Caller, argcPtr, argvBufSizePtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	totalLen := 0
	for _, arg := range c.args {
		totalLen += len(arg) + 1 // +1 for null terminator '\0'
	}

	if err := m.WriteUint32(argcPtr, uint32(len(c.args))); err != nil {
		return uint32(ErrnoFault)
	}
	if err := m.WriteUint32(argvBufSizePtr, uint32(totalLen)); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) argsGet(caller *rt.Caller, argvPtr, argvBufPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	currArgv := argvPtr
	currBuf := argvBufPtr

	for _, arg := range c.args {
		if err := m.WriteUint32(currArgv, currBuf); err != nil {
			return uint32(ErrnoFault)
		}
		currArgv += 4

		if err := m.Write(currBuf, []byte(arg)); err != nil {
			return uint32(ErrnoFault)
		}
		currBuf += uint32(len(arg))

		if err := m.WriteUint8(currBuf, 0); err != nil {
			return uint32(ErrnoFault)
		}
		currBuf++
	}

	return uint32(ErrnoSuccess)
}

func (c *Context) environSizesGet(caller *rt.Caller, envcPtr, envBufSizePtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	totalLen := 0
	for _, env := range c.env {
		totalLen += len(env) + 1 // +1 for null terminator '\0'
	}

	if err := m.WriteUint32(envcPtr, uint32(len(c.env))); err != nil {
		return uint32(ErrnoFault)
	}
	if err := m.WriteUint32(envBufSizePtr, uint32(totalLen)); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) environGet(caller *rt.Caller, environPtr, environBufPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	currEnviron := environPtr
	currBuf := environBufPtr

	for _, env := range c.env {
		if err := m.WriteUint32(currEnviron, currBuf); err != nil {
			return uint32(ErrnoFault)
		}
		currEnviron += 4

		if err := m.Write(currBuf, []byte(env)); err != nil {
			return uint32(ErrnoFault)
		}
		currBuf += uint32(len(env))

		if err := m.WriteUint8(currBuf, 0); err != nil {
			return uint32(ErrnoFault)
		}
		currBuf++
	}

	return uint32(ErrnoSuccess)
}

func (c *Context) procExit(caller *rt.Caller, rval uint32) uint32 {
	caller.Trap(&ExitError{Code: rval})
	return 0
}

func (c *Context) procRaise(caller *rt.Caller, sig uint32) uint32 {
	return uint32(ErrnoNosys)
}

func (c *Context) schedYield(caller *rt.Caller) uint32 {
	runtime.Gosched()
	return uint32(ErrnoSuccess)
}

package wasi

import (
	"github.com/hxkhan/max/rt"
)

func (c *Context) sockAccept(caller *rt.Caller, fd, flags, roFdPtr uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype != FiletypeSocketStream && entry.filetype != FiletypeSocketDgram {
		return uint32(ErrnoNotsock)
	}
	return uint32(ErrnoNosys)
}

func (c *Context) sockRecv(caller *rt.Caller, fd, riDataPtr, riDataLen, riFlags, roDataLenPtr, roFlagsPtr uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype != FiletypeSocketStream && entry.filetype != FiletypeSocketDgram {
		return uint32(ErrnoNotsock)
	}
	return uint32(ErrnoNosys)
}

func (c *Context) sockSend(caller *rt.Caller, fd, siDataPtr, siDataLen, siFlags, soDataLenPtr uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype != FiletypeSocketStream && entry.filetype != FiletypeSocketDgram {
		return uint32(ErrnoNotsock)
	}
	return uint32(ErrnoNosys)
}

func (c *Context) sockShutdown(caller *rt.Caller, fd, how uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if how == 0 || how > 3 {
		return uint32(ErrnoInval)
	}
	if entry.filetype != FiletypeSocketStream && entry.filetype != FiletypeSocketDgram {
		return uint32(ErrnoNotsock)
	}
	return uint32(ErrnoNosys)
}

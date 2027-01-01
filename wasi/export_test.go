package wasi

import "github.com/hxkhan/max"

// Export internal methods for external package tests (package wasi_test)

func (c *Context) ArgsSizesGetForTest(caller *max.Caller, argcPtr, argvBufSizePtr uint32) Errno {
	return Errno(c.argsSizesGet(caller, argcPtr, argvBufSizePtr))
}

func (c *Context) ArgsGetForTest(caller *max.Caller, argvPtr, argvBufPtr uint32) Errno {
	return Errno(c.argsGet(caller, argvPtr, argvBufPtr))
}

func (c *Context) EnvironSizesGetForTest(caller *max.Caller, envcPtr, envBufSizePtr uint32) Errno {
	return Errno(c.environSizesGet(caller, envcPtr, envBufSizePtr))
}

func (c *Context) EnvironGetForTest(caller *max.Caller, environPtr, environBufPtr uint32) Errno {
	return Errno(c.environGet(caller, environPtr, environBufPtr))
}

func (c *Context) ProcExitForTest(caller *max.Caller, rval uint32) {
	c.procExit(caller, rval)
}

func (c *Context) ClockResGetForTest(caller *max.Caller, id, resolutionPtr uint32) Errno {
	return Errno(c.clockResGet(caller, id, resolutionPtr))
}

func (c *Context) ClockTimeGetForTest(caller *max.Caller, id uint32, precision uint64, timePtr uint32) Errno {
	return Errno(c.clockTimeGet(caller, id, precision, timePtr))
}

func (c *Context) RandomGetForTest(caller *max.Caller, bufPtr, bufLen uint32) Errno {
	return Errno(c.randomGet(caller, bufPtr, bufLen))
}

func (c *Context) PollOneoffForTest(caller *max.Caller, inPtr, outPtr, nsubscriptions, neventsPtr uint32) Errno {
	return Errno(c.pollOneoff(caller, inPtr, outPtr, nsubscriptions, neventsPtr))
}

func (c *Context) FdWriteForTest(caller *max.Caller, fd, iovsPtr, iovsLen, nwrittenPtr uint32) Errno {
	return Errno(c.fdWrite(caller, fd, iovsPtr, iovsLen, nwrittenPtr))
}

func (c *Context) FdReadForTest(caller *max.Caller, fd, iovsPtr, iovsLen, nreadPtr uint32) Errno {
	return Errno(c.fdRead(caller, fd, iovsPtr, iovsLen, nreadPtr))
}

func (c *Context) FdSeekForTest(caller *max.Caller, fd uint32, offset int64, whence uint32, newoffsetPtr uint32) Errno {
	return Errno(c.fdSeek(caller, fd, offset, whence, newoffsetPtr))
}

func (c *Context) FdCloseForTest(caller *max.Caller, fd uint32) Errno {
	return Errno(c.fdClose(caller, fd))
}

func (c *Context) FdPrestatGetForTest(caller *max.Caller, fd, bufPtr uint32) Errno {
	return Errno(c.fdPrestatGet(caller, fd, bufPtr))
}

func (c *Context) FdPrestatDirNameForTest(caller *max.Caller, fd, pathPtr, pathLen uint32) Errno {
	return Errno(c.fdPrestatDirName(caller, fd, pathPtr, pathLen))
}

func (c *Context) FdReaddirForTest(caller *max.Caller, fd, bufPtr, bufLen uint32, cookie uint64, bufusedPtr uint32) Errno {
	return Errno(c.fdReaddir(caller, fd, bufPtr, bufLen, cookie, bufusedPtr))
}

func (c *Context) PathOpenForTest(
	caller *max.Caller,
	dirfd, dirflags, pathPtr, pathLen, oflags uint32,
	fsRightsBase, fsRightsInheriting uint64,
	fdflags, openedFdPtr uint32,
) Errno {
	return Errno(c.pathOpen(caller, dirfd, dirflags, pathPtr, pathLen, oflags, fsRightsBase, fsRightsInheriting, fdflags, openedFdPtr))
}

func (c *Context) PathCreateDirectoryForTest(caller *max.Caller, dirfd, pathPtr, pathLen uint32) Errno {
	return Errno(c.pathCreateDirectory(caller, dirfd, pathPtr, pathLen))
}

func (c *Context) PathRenameForTest(
	caller *max.Caller,
	oldDirfd, oldPathPtr, oldPathLen,
	newDirfd, newPathPtr, newPathLen uint32,
) Errno {
	return Errno(c.pathRename(caller, oldDirfd, oldPathPtr, oldPathLen, newDirfd, newPathPtr, newPathLen))
}

func (c *Context) PathUnlinkFileForTest(caller *max.Caller, dirfd, pathPtr, pathLen uint32) Errno {
	return Errno(c.pathUnlinkFile(caller, dirfd, pathPtr, pathLen))
}

func (c *Context) PathRemoveDirectoryForTest(caller *max.Caller, dirfd, pathPtr, pathLen uint32) Errno {
	return Errno(c.pathRemoveDirectory(caller, dirfd, pathPtr, pathLen))
}

func (c *Context) FdAllocateForTest(caller *max.Caller, fd uint32, offset, length uint64) Errno {
	return Errno(c.fdAllocate(caller, fd, offset, length))
}

func (c *Context) FdFdstatSetFlagsForTest(caller *max.Caller, fd, flags uint32) Errno {
	return Errno(c.fdFdstatSetFlags(caller, fd, flags))
}

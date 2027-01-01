package wasi

import (
	"encoding/binary"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hxkhan/max/rt"
)

func (c *Context) fdWrite(caller *rt.Caller, fd, iovsPtr, iovsLen, nwrittenPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype == FiletypeDirectory {
		return uint32(ErrnoIsdir)
	}
	if entry.rightsBase&RightFDWrite == 0 {
		return uint32(ErrnoNotcapable)
	}

	if entry.flags&FDAppend != 0 && entry.file != nil {
		if _, err := entry.file.Seek(0, io.SeekEnd); err != nil {
			return uint32(errnoFromOS(err))
		}
	}

	iovsView, err := iovecs(caller, iovsPtr, iovsLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	var totalWritten uint32
	for i := uint32(0); i < iovsLen; i++ {
		iov := iovsView[i*8 : (i+1)*8]
		bufPtr := binary.LittleEndian.Uint32(iov[0:])
		bufLen := binary.LittleEndian.Uint32(iov[4:])
		if bufLen == 0 {
			continue
		}

		// The count returned is 32 bits: stop where it is full.
		if bufLen > math.MaxUint32-totalWritten {
			if bufLen = math.MaxUint32 - totalWritten; bufLen == 0 {
				break
			}
		}
		view, err := caller.View(bufPtr, bufLen)
		if err != nil {
			return uint32(ErrnoFault)
		}

		var n int
		if entry.writer != nil {
			n, err = entry.writer.Write(view)
		} else if entry.file != nil {
			n, err = entry.file.Write(view)
		} else {
			return uint32(ErrnoBadf)
		}

		totalWritten += uint32(n)
		if err != nil {
			if totalWritten > 0 {
				break
			}
			return uint32(errnoFromOS(err))
		}
	}

	if err := m.WriteUint32(nwrittenPtr, totalWritten); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdRead(caller *rt.Caller, fd, iovsPtr, iovsLen, nreadPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype == FiletypeDirectory {
		return uint32(ErrnoIsdir)
	}
	if entry.rightsBase&RightFDRead == 0 {
		return uint32(ErrnoNotcapable)
	}

	iovsView, err := iovecs(caller, iovsPtr, iovsLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	var totalRead uint32
	for i := uint32(0); i < iovsLen; i++ {
		iov := iovsView[i*8 : (i+1)*8]
		bufPtr := binary.LittleEndian.Uint32(iov[0:])
		bufLen := binary.LittleEndian.Uint32(iov[4:])
		if bufLen == 0 {
			continue
		}

		// The count returned is 32 bits: stop where it is full.
		if bufLen > math.MaxUint32-totalRead {
			if bufLen = math.MaxUint32 - totalRead; bufLen == 0 {
				break
			}
		}
		view, err := caller.View(bufPtr, bufLen)
		if err != nil {
			return uint32(ErrnoFault)
		}

		var n int
		if entry.reader != nil {
			n, err = entry.input.read(caller, view)
		} else if entry.file != nil {
			n, err = entry.file.Read(view)
		} else if entry.vfile != nil {
			n, err = entry.vfile.Read(view)
		} else {
			return uint32(ErrnoBadf)
		}

		totalRead += uint32(n)
		if err != nil {
			if err == io.EOF {
				break
			}
			if totalRead > 0 {
				break
			}
			if err == errInterrupted {
				return uint32(ErrnoIntr)
			}
			return uint32(errnoFromOS(err))
		}
	}

	if err := m.WriteUint32(nreadPtr, totalRead); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdPwrite(caller *rt.Caller, fd, iovsPtr, iovsLen uint32, offset uint64, nwrittenPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype == FiletypeDirectory {
		return uint32(ErrnoIsdir)
	}
	if entry.rightsBase&RightFDWrite == 0 {
		return uint32(ErrnoNotcapable)
	}
	if entry.file == nil {
		return uint32(ErrnoSpipe)
	}

	iovsView, err := iovecs(caller, iovsPtr, iovsLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	var totalWritten uint32
	currOff := int64(offset)
	for i := uint32(0); i < iovsLen; i++ {
		iov := iovsView[i*8 : (i+1)*8]
		bufPtr := binary.LittleEndian.Uint32(iov[0:])
		bufLen := binary.LittleEndian.Uint32(iov[4:])
		if bufLen == 0 {
			continue
		}

		// The count returned is 32 bits: stop where it is full.
		if bufLen > math.MaxUint32-totalWritten {
			if bufLen = math.MaxUint32 - totalWritten; bufLen == 0 {
				break
			}
		}
		view, err := caller.View(bufPtr, bufLen)
		if err != nil {
			return uint32(ErrnoFault)
		}

		n, err := entry.file.WriteAt(view, currOff)
		totalWritten += uint32(n)
		currOff += int64(n)
		if err != nil {
			if totalWritten > 0 {
				break
			}
			return uint32(errnoFromOS(err))
		}
	}

	if err := m.WriteUint32(nwrittenPtr, totalWritten); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdPread(caller *rt.Caller, fd, iovsPtr, iovsLen uint32, offset uint64, nreadPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype == FiletypeDirectory {
		return uint32(ErrnoIsdir)
	}
	if entry.rightsBase&RightFDRead == 0 {
		return uint32(ErrnoNotcapable)
	}

	var readerAt io.ReaderAt
	if entry.file != nil {
		readerAt = entry.file
	} else if ra, ok := entry.vfile.(io.ReaderAt); ok {
		readerAt = ra
	} else {
		return uint32(ErrnoSpipe)
	}

	iovsView, err := iovecs(caller, iovsPtr, iovsLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	var totalRead uint32
	currOff := int64(offset)
	for i := uint32(0); i < iovsLen; i++ {
		iov := iovsView[i*8 : (i+1)*8]
		bufPtr := binary.LittleEndian.Uint32(iov[0:])
		bufLen := binary.LittleEndian.Uint32(iov[4:])
		if bufLen == 0 {
			continue
		}

		// The count returned is 32 bits: stop where it is full.
		if bufLen > math.MaxUint32-totalRead {
			if bufLen = math.MaxUint32 - totalRead; bufLen == 0 {
				break
			}
		}
		view, err := caller.View(bufPtr, bufLen)
		if err != nil {
			return uint32(ErrnoFault)
		}

		n, err := readerAt.ReadAt(view, currOff)
		totalRead += uint32(n)
		currOff += int64(n)
		if err != nil {
			if err == io.EOF {
				break
			}
			if totalRead > 0 {
				break
			}
			return uint32(errnoFromOS(err))
		}
	}

	if err := m.WriteUint32(nreadPtr, totalRead); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdSeek(caller *rt.Caller, fd uint32, offset int64, whence uint32, newoffsetPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype == FiletypeDirectory {
		return uint32(ErrnoIsdir)
	}
	// Asking where the offset is needs only the right to be told.
	need := RightFDSeek
	if offset == 0 && Whence(whence) == WhenceCur {
		need = RightFDTell
	}
	if entry.rightsBase&need == 0 && entry.rightsBase&RightFDSeek == 0 {
		return uint32(ErrnoNotcapable)
	}

	var seeker io.Seeker
	if entry.file != nil {
		seeker = entry.file
	} else if s, ok := entry.vfile.(io.Seeker); ok {
		seeker = s
	} else {
		return uint32(ErrnoSpipe)
	}

	var osWhence int
	switch Whence(whence) {
	case WhenceSet:
		osWhence = io.SeekStart
	case WhenceCur:
		osWhence = io.SeekCurrent
	case WhenceEnd:
		osWhence = io.SeekEnd
	default:
		return uint32(ErrnoInval)
	}

	newOff, err := seeker.Seek(offset, osWhence)
	if err != nil {
		return uint32(errnoFromOS(err))
	}

	if err := m.WriteUint64(newoffsetPtr, uint64(newOff)); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdTell(caller *rt.Caller, fd uint32, offsetPtr uint32) uint32 {
	return c.fdSeek(caller, fd, 0, uint32(WhenceCur), offsetPtr)
}

func (c *Context) fdClose(caller *rt.Caller, fd uint32) uint32 {
	return uint32(c.table.closeFD(fd))
}

func (c *Context) fdSync(caller *rt.Caller, fd uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.file != nil {
		if err := entry.file.Sync(); err != nil {
			return uint32(errnoFromOS(err))
		}
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdDatasync(caller *rt.Caller, fd uint32) uint32 {
	return c.fdSync(caller, fd)
}

func (c *Context) fdAdvise(caller *rt.Caller, fd uint32, offset, length uint64, advice uint32) uint32 {
	_, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdAllocate(caller *rt.Caller, fd uint32, offset, length uint64) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.rightsBase&RightFDAllocate == 0 {
		return uint32(ErrnoNotcapable)
	}
	if entry.file == nil {
		return uint32(ErrnoBadf)
	}

	// The sum is the guest's: one that wraps around would pass for a small size.
	if length == 0 {
		return uint32(ErrnoInval)
	}
	if offset > math.MaxInt64 || length > math.MaxInt64-offset {
		return uint32(ErrnoFbig)
	}
	targetSize := int64(offset + length)
	fi, err := entry.file.Stat()
	if err != nil {
		return uint32(errnoFromOS(err))
	}
	if fi.Size() < targetSize {
		if err := entry.file.Truncate(targetSize); err != nil {
			return uint32(errnoFromOS(err))
		}
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdRenumber(caller *rt.Caller, from, to uint32) uint32 {
	c.table.mu.Lock()
	defer c.table.mu.Unlock()

	if int(from) >= len(c.table.fds) || c.table.fds[from] == nil {
		return uint32(ErrnoBadf)
	}
	if int(to) >= len(c.table.fds) || c.table.fds[to] == nil {
		return uint32(ErrnoBadf)
	}
	if from == to {
		return uint32(ErrnoSuccess)
	}

	_ = c.table.fds[to].close()
	c.table.fds[to] = c.table.fds[from]
	c.table.fds[from] = nil
	c.table.freeFDs = append(c.table.freeFDs, from)
	return uint32(ErrnoSuccess)
}

func (c *Context) fdFdstatGet(caller *rt.Caller, fd, statPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}

	dest, err := caller.View(statPtr, 24)
	if err != nil {
		return uint32(ErrnoFault)
	}

	encodeFdstat(dest, entry.filetype, entry.flags, entry.rightsBase, entry.rightsInheriting)
	return uint32(ErrnoSuccess)
}

func (c *Context) fdFdstatSetFlags(caller *rt.Caller, fd uint32, flags uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.rightsBase&RightFDStatSetFlags == 0 {
		return uint32(ErrnoNotcapable)
	}
	if Fdflags(flags)&^(FDAppend|FDDsync|FDNonblock|FDRsync|FDSync) != 0 {
		return uint32(ErrnoInval)
	}
	entry.flags = Fdflags(flags)
	return uint32(ErrnoSuccess)
}

func (c *Context) fdFdstatSetRights(caller *rt.Caller, fd uint32, fsRightsBase, fsRightsInheriting uint64) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if (fsRightsBase &^ uint64(entry.rightsBase)) != 0 {
		return uint32(ErrnoNotcapable)
	}
	if (fsRightsInheriting &^ uint64(entry.rightsInheriting)) != 0 {
		return uint32(ErrnoNotcapable)
	}
	entry.rightsBase = Rights(fsRightsBase)
	entry.rightsInheriting = Rights(fsRightsInheriting)
	return uint32(ErrnoSuccess)
}

func (c *Context) fdFilestatGet(caller *rt.Caller, fd, bufPtr uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.rightsBase&RightFDFilestatGet == 0 && entry.filetype != FiletypeCharacterDevice {
		return uint32(ErrnoNotcapable)
	}

	dest, err := caller.View(bufPtr, 64)
	if err != nil {
		return uint32(ErrnoFault)
	}

	if entry.file != nil {
		fi, err := entry.file.Stat()
		if err != nil {
			return uint32(errnoFromOS(err))
		}
		dev, ino := getDevIno(fi, entry.file, nil, "")
		encodeFilestat(dest, fi, entry.filetype, dev, ino)
		return uint32(ErrnoSuccess)
	}

	if entry.mount != nil {
		root, rErr := entry.hostRoot()
		if rErr != ErrnoSuccess {
			return uint32(rErr)
		}
		fi, err := root.Stat(entry.rel)
		if err != nil {
			return uint32(errnoFromOS(err))
		}
		dev, ino := getDevIno(fi, nil, root, entry.rel)
		encodeFilestat(dest, fi, entry.filetype, dev, ino)
		return uint32(ErrnoSuccess)
	}

	if entry.vfile != nil {
		fi, err := entry.vfile.Stat()
		if err != nil {
			return uint32(errnoFromOS(err))
		}
		dev, ino := getDevIno(fi, nil, nil, "")
		encodeFilestat(dest, fi, entry.filetype, dev, ino)
		return uint32(ErrnoSuccess)
	}

	// Character device / fallback stat
	clear(dest[:64])
	dest[16] = byte(entry.filetype)
	return uint32(ErrnoSuccess)
}

func (c *Context) fdFilestatSetSize(caller *rt.Caller, fd uint32, size uint64) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.rightsBase&RightFDFilestatSetSize == 0 {
		return uint32(ErrnoNotcapable)
	}
	if entry.file == nil {
		return uint32(ErrnoBadf)
	}
	if err := entry.file.Truncate(int64(size)); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdFilestatSetTimes(caller *rt.Caller, fd uint32, atim, mtim uint64, fstflags uint32) uint32 {
	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.rightsBase&RightFDFilestatSetTimes == 0 {
		return uint32(ErrnoNotcapable)
	}
	if entry.file == nil && entry.mount == nil {
		return uint32(ErrnoBadf)
	}
	var root *os.Root
	if entry.mount != nil {
		var rErr Errno
		if root, rErr = entry.hostRoot(); rErr != ErrnoSuccess {
			return uint32(rErr)
		}
	}

	a, m, vErr := validateAndComputeTimes(atim, mtim, fstflags)
	if vErr != ErrnoSuccess {
		return uint32(vErr)
	}

	if err := setFileTimes(entry.file, root, entry.rel, a, m, true); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdPrestatGet(caller *rt.Caller, fd, bufPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess || entry.kind != fdKindPreopen {
		return uint32(ErrnoBadf)
	}

	dest, err := caller.View(bufPtr, 8)
	if err != nil {
		return uint32(ErrnoFault)
	}

	clear(dest[:8])
	dest[0] = byte(PreopenDir)
	binary.LittleEndian.PutUint32(dest[4:], uint32(len(entry.guestPath)))
	return uint32(ErrnoSuccess)
}

func (c *Context) fdPrestatDirName(caller *rt.Caller, fd, pathPtr, pathLen uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess || entry.kind != fdKindPreopen {
		return uint32(ErrnoBadf)
	}

	if uint32(len(entry.guestPath)) > pathLen {
		return uint32(ErrnoNametoolong)
	}

	if err := m.Write(pathPtr, []byte(entry.guestPath)); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) fdReaddir(caller *rt.Caller, fd, bufPtr, bufLen uint32, cookie uint64, bufusedPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	entry, errno := c.table.get(fd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if entry.filetype != FiletypeDirectory {
		return uint32(ErrnoNotdir)
	}
	if entry.rightsBase&RightFDReaddir == 0 {
		return uint32(ErrnoNotcapable)
	}

	var root *os.Root
	if entry.mount != nil {
		var rErr Errno
		if root, rErr = entry.hostRoot(); rErr != ErrnoSuccess {
			return uint32(rErr)
		}
	}

	// The listing is read when the guest starts from the top, and kept for the
	// calls that continue it.
	listing := entry.dir
	if listing == nil || cookie == 0 {
		var entries []fs.DirEntry
		if root != nil {
			dir, err := root.Open(entry.rel)
			if err != nil {
				return uint32(errnoFromOS(err))
			}
			entries, err = dir.ReadDir(-1)
			_ = dir.Close()
			if err != nil {
				return uint32(errnoFromOS(err))
			}
			slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
		} else if entry.file != nil {
			_, _ = entry.file.Seek(0, io.SeekStart)
			var err error
			if entries, err = entry.file.ReadDir(-1); err != nil {
				return uint32(errnoFromOS(err))
			}
		} else if entry.vfs != nil {
			vtarget := entry.vpath
			if vtarget == "" {
				vtarget = "."
			}
			var err error
			if entries, err = fs.ReadDir(entry.vfs, vtarget); err != nil {
				return uint32(errnoFromOS(err))
			}
		}
		// A listing is never changed once made, so that two instances sharing
		// the Context each see a whole one.
		listing = &entries
		entry.dir = listing
	}
	entries := *listing

	dest, err := caller.View(bufPtr, bufLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	// Entry n has cookie n+1: "." and ".." first, then the listing. An entry's
	// number is looked up only when it is written: a guest reading a large
	// directory through a small buffer would otherwise pay for all of them
	// on every call.
	var bufUsed uint32
	for n := cookie; n < uint64(len(entries))+2 && bufUsed < bufLen; n++ {
		if bufLen-bufUsed < 24 {
			bufUsed = bufLen
			break
		}

		var name string
		var filetype Filetype
		ino := n + 1
		switch n {
		case 0:
			name, filetype, ino = ".", FiletypeDirectory, 1
			if root != nil {
				_, ino = getDevIno(nil, nil, root, entry.rel)
			} else if entry.file != nil {
				_, ino = getDevIno(nil, entry.file, nil, "")
			}
		case 1:
			name, filetype, ino = "..", FiletypeDirectory, 1
			if root != nil {
				// The parent of the shared directory itself is not the guest's to see.
				parent := entry.rel
				if parent != "." {
					parent = filepath.Dir(parent)
				}
				_, ino = getDevIno(nil, nil, root, parent)
			}
		default:
			de := entries[n-2]
			name, filetype = de.Name(), filetypeFromDirEntry(de)
			if root != nil {
				if _, hostIno := getDevIno(nil, nil, root, filepath.Join(entry.rel, name)); hostIno != 0 {
					ino = hostIno
				}
			}
		}

		header := dest[bufUsed : bufUsed+24]
		binary.LittleEndian.PutUint64(header[0:], n+1)
		binary.LittleEndian.PutUint64(header[8:], ino)
		binary.LittleEndian.PutUint32(header[16:], uint32(len(name)))
		header[20] = byte(filetype)
		header[21], header[22], header[23] = 0, 0, 0
		bufUsed += 24
		bufUsed += uint32(copy(dest[bufUsed:], name))
	}

	if err := m.WriteUint32(bufusedPtr, bufUsed); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

// iovecs returns the guest's array of count I/O vectors, 8 bytes each.
// The count is the guest's: 8 times a large one wraps around in 32 bits to a
// small size, and the caller would then index past the view it got.
func iovecs(caller *rt.Caller, ptr, count uint32) ([]byte, error) {
	size := uint64(count) * 8
	if size > math.MaxUint32 {
		return nil, rt.ErrOutOfBounds
	}
	return caller.View(ptr, uint32(size))
}

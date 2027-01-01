package wasi

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/hxkhan/max/rt"
)

func (c *Context) pathOpen(
	caller *rt.Caller,
	dirfd, dirflags, pathPtr, pathLen, oflags uint32,
	fsRightsBase, fsRightsInheriting uint64,
	fdflags, openedFdPtr uint32,
) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathOpen == 0 {
		return uint32(ErrnoNotcapable)
	}

	pathBytes, err := caller.Read(pathPtr, pathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}
	relPath := string(pathBytes)
	hasTrailingSlash := strings.HasSuffix(relPath, "/") || strings.HasSuffix(relPath, "\\")

	name, resolvedVPath, isVirtual, jErr := jailPath(dirEntry, relPath)
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}

	var newEntry *fdEntry

	if isVirtual {
		if oflags&(uint32(OCreat)|uint32(OTrunc)) != 0 || fsRightsBase&uint64(RightFDWrite) != 0 {
			return uint32(ErrnoRofs)
		}

		vfile, err := dirEntry.vfs.Open(resolvedVPath)
		if err != nil {
			return uint32(errnoFromOS(err))
		}

		fi, err := vfile.Stat()
		if err != nil {
			_ = vfile.Close()
			return uint32(errnoFromOS(err))
		}

		ft := filetypeFromFileInfo(fi)
		if (oflags&uint32(ODirectory) != 0 || hasTrailingSlash) && ft != FiletypeDirectory {
			_ = vfile.Close()
			return uint32(ErrnoNotdir)
		}

		baseRights := Rights(fsRightsBase) & dirEntry.rightsInheriting
		if ft == FiletypeDirectory {
			baseRights &= RightsDirectory
		}

		newEntry = &fdEntry{
			kind:             fdKindVirtualFile,
			filetype:         ft,
			flags:            Fdflags(fdflags),
			rightsBase:       baseRights,
			rightsInheriting: Rights(fsRightsInheriting) & dirEntry.rightsInheriting,
			vfile:            vfile,
			vfs:              dirEntry.vfs,
			vpath:            resolvedVPath,
		}
	} else {
		root, rErr := dirEntry.hostRoot()
		if rErr != ErrnoSuccess {
			return uint32(rErr)
		}

		// O_NOFOLLOW / symlink check
		if Lookupflags(dirflags)&LookupSymlinkFollow == 0 {
			lfi, err := root.Lstat(name)
			if err == nil && lfi.Mode()&os.ModeSymlink != 0 {
				return uint32(ErrnoLoop)
			}
		}

		// Trailing slash requires target to be an existing directory
		if hasTrailingSlash {
			if oflags&uint32(OCreat) != 0 {
				return uint32(ErrnoNoent)
			}
			fi, err := root.Stat(name)
			if err != nil {
				return uint32(errnoFromOS(err))
			}
			if !fi.IsDir() {
				return uint32(ErrnoNotdir)
			}
		}

		var osFlags int
		wantsRead := fsRightsBase&uint64(RightFDRead) != 0
		wantsWrite := fsRightsBase&uint64(RightFDWrite) != 0

		if wantsRead && wantsWrite {
			osFlags = os.O_RDWR
		} else if wantsWrite {
			osFlags = os.O_WRONLY
		} else {
			osFlags = os.O_RDONLY
		}

		if oflags&uint32(OCreat) != 0 {
			osFlags |= os.O_CREATE
		}
		if oflags&uint32(OTrunc) != 0 {
			osFlags |= os.O_TRUNC
		}
		if oflags&uint32(OExcl) != 0 {
			osFlags |= os.O_EXCL
		}
		// Note: Do not pass os.O_APPEND to os.OpenFile, because Go's os.File disables WriteAt
		// when opened with O_APPEND. We emulate FDAppend in fdWrite by seeking to EOF.
		if fdflags&uint32(FDSync) != 0 || fdflags&uint32(FDDsync) != 0 {
			osFlags |= os.O_SYNC
		}

		if oflags&uint32(OCreat) != 0 && dirEntry.rightsBase&RightPathCreateFile == 0 {
			return uint32(ErrnoRofs)
		}
		if (osFlags&(os.O_WRONLY|os.O_RDWR|os.O_TRUNC)) != 0 && dirEntry.rightsInheriting&RightFDWrite == 0 {
			return uint32(ErrnoRofs)
		}

		if oflags&uint32(ODirectory) != 0 {
			fi, err := root.Stat(name)
			if err != nil {
				return uint32(errnoFromOS(err))
			}
			if !fi.IsDir() {
				return uint32(ErrnoNotdir)
			}
		}

		file, err := root.OpenFile(name, osFlags, 0666)
		if err != nil {
			return uint32(errnoFromOS(err))
		}

		fi, err := file.Stat()
		if err != nil {
			_ = file.Close()
			return uint32(errnoFromOS(err))
		}

		ft := filetypeFromFileInfo(fi)
		if ft == FiletypeDirectory {
			_ = file.Close()
			file = nil
		}
		baseRights := Rights(fsRightsBase) & dirEntry.rightsInheriting
		if ft == FiletypeDirectory {
			baseRights &= RightsDirectory
		}
		newEntry = &fdEntry{
			kind:             fdKindHostFile,
			filetype:         ft,
			flags:            Fdflags(fdflags),
			rightsBase:       baseRights,
			rightsInheriting: Rights(fsRightsInheriting) & dirEntry.rightsInheriting,
			mount:            dirEntry.mount,
			rel:              name,
			file:             file,
		}
	}

	newFD, allocErr := c.table.allocate(newEntry)
	if allocErr != ErrnoSuccess {
		_ = newEntry.close()
		return uint32(allocErr)
	}

	if err := m.WriteUint32(openedFdPtr, newFD); err != nil {
		_ = c.table.closeFD(newFD)
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathFilestatGet(caller *rt.Caller, dirfd, flags, pathPtr, pathLen, bufPtr uint32) uint32 {
	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathFilestatGet == 0 {
		return uint32(ErrnoNotcapable)
	}

	pathBytes, err := caller.Read(pathPtr, pathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	name, resolvedVPath, isVirtual, jErr := jailPath(dirEntry, string(pathBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}

	dest, err := caller.View(bufPtr, 64)
	if err != nil {
		return uint32(ErrnoFault)
	}

	if isVirtual {
		fi, err := fs.Stat(dirEntry.vfs, resolvedVPath)
		if err != nil {
			return uint32(errnoFromOS(err))
		}
		dev, ino := getDevIno(fi, nil, nil, "")
		encodeFilestat(dest, fi, filetypeFromFileInfo(fi), dev, ino)
		return uint32(ErrnoSuccess)
	}

	root, rErr := dirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}
	var fi os.FileInfo
	if Lookupflags(flags)&LookupSymlinkFollow != 0 {
		fi, err = root.Stat(name)
	} else {
		fi, err = root.Lstat(name)
	}
	if err != nil {
		return uint32(errnoFromOS(err))
	}

	dev, ino := getDevIno(fi, nil, root, name)
	encodeFilestat(dest, fi, filetypeFromFileInfo(fi), dev, ino)
	return uint32(ErrnoSuccess)
}

func (c *Context) pathFilestatSetTimes(caller *rt.Caller, dirfd, flags, pathPtr, pathLen uint32, atim, mtim uint64, fstflags uint32) uint32 {
	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathFilestatSetTimes == 0 {
		return uint32(ErrnoNotcapable)
	}

	pathBytes, err := caller.Read(pathPtr, pathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	name, _, isVirtual, jErr := jailPath(dirEntry, string(pathBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	if isVirtual {
		return uint32(ErrnoRofs)
	}
	root, rErr := dirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	a, m, vErr := validateAndComputeTimes(atim, mtim, fstflags)
	if vErr != ErrnoSuccess {
		return uint32(vErr)
	}

	followSymlinks := Lookupflags(flags)&LookupSymlinkFollow != 0
	if err := setFileTimes(nil, root, name, a, m, followSymlinks); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathCreateDirectory(caller *rt.Caller, dirfd, pathPtr, pathLen uint32) uint32 {
	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathCreateDirectory == 0 {
		return uint32(ErrnoNotcapable)
	}

	pathBytes, err := caller.Read(pathPtr, pathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	name, _, isVirtual, jErr := jailPath(dirEntry, string(pathBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	if isVirtual {
		return uint32(ErrnoRofs)
	}
	root, rErr := dirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	if err := root.Mkdir(name, 0777); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathRemoveDirectory(caller *rt.Caller, dirfd, pathPtr, pathLen uint32) uint32 {
	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathRemoveDirectory == 0 {
		return uint32(ErrnoNotcapable)
	}

	pathBytes, err := caller.Read(pathPtr, pathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	name, _, isVirtual, jErr := jailPath(dirEntry, string(pathBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	if isVirtual {
		return uint32(ErrnoRofs)
	}
	root, rErr := dirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	fi, err := root.Stat(name)
	if err != nil {
		return uint32(errnoFromOS(err))
	}
	if !fi.IsDir() {
		return uint32(ErrnoNotdir)
	}

	if err := root.Remove(name); err != nil {
		if errors.Is(err, os.ErrExist) || errnoFromOS(err) == ErrnoExist {
			return uint32(ErrnoNotempty)
		}
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathUnlinkFile(caller *rt.Caller, dirfd, pathPtr, pathLen uint32) uint32 {
	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathUnlinkFile == 0 {
		return uint32(ErrnoNotcapable)
	}

	pathBytes, err := caller.Read(pathPtr, pathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}
	rawPath := string(pathBytes)
	hasTrailingSlash := strings.HasSuffix(rawPath, "/") || strings.HasSuffix(rawPath, "\\")

	name, _, isVirtual, jErr := jailPath(dirEntry, rawPath)
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	if isVirtual {
		return uint32(ErrnoRofs)
	}
	root, rErr := dirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	fi, err := root.Lstat(name)
	if err != nil {
		return uint32(errnoFromOS(err))
	}
	if fi.IsDir() {
		return uint32(ErrnoIsdir)
	}
	if hasTrailingSlash {
		return uint32(ErrnoNotdir)
	}

	if err := root.Remove(name); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathRename(
	caller *rt.Caller,
	oldDirfd, oldPathPtr, oldPathLen,
	newDirfd, newPathPtr, newPathLen uint32,
) uint32 {
	oldDirEntry, errno := c.table.get(oldDirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	newDirEntry, errno := c.table.get(newDirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}

	if oldDirEntry.rightsBase&RightPathRenameSource == 0 || newDirEntry.rightsBase&RightPathRenameTarget == 0 {
		return uint32(ErrnoNotcapable)
	}

	oldBytes, err := caller.Read(oldPathPtr, oldPathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}
	newBytes, err := caller.Read(newPathPtr, newPathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	oldName, _, oldVirtual, jErr := jailPath(oldDirEntry, string(oldBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	newName, _, newVirtual, jErr := jailPath(newDirEntry, string(newBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}

	if oldVirtual || newVirtual {
		return uint32(ErrnoRofs)
	}
	// A root renames and links only within itself.
	if oldDirEntry.mount != newDirEntry.mount {
		return uint32(ErrnoXdev)
	}
	root, rErr := oldDirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	oldFi, oldErr := root.Lstat(oldName)
	if oldErr != nil {
		return uint32(errnoFromOS(oldErr))
	}

	newFi, newErr := root.Lstat(newName)
	if newErr == nil {
		if oldFi.IsDir() && !newFi.IsDir() {
			return uint32(ErrnoNotdir)
		}
		if !oldFi.IsDir() && newFi.IsDir() {
			return uint32(ErrnoIsdir)
		}
		if oldFi.IsDir() && newFi.IsDir() {
			// Removing a directory that is not empty fails, so there is
			// nothing to check first.
			if rmErr := root.Remove(newName); rmErr != nil {
				if errors.Is(rmErr, os.ErrExist) || errnoFromOS(rmErr) == ErrnoExist {
					return uint32(ErrnoNotempty)
				}
				return uint32(errnoFromOS(rmErr))
			}
		}
	}

	if err := root.Rename(oldName, newName); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathReadlink(caller *rt.Caller, dirfd, pathPtr, pathLen, bufPtr, bufLen, bufusedPtr uint32) uint32 {
	m := caller.Memory()
	if m == nil {
		return uint32(ErrnoBadf)
	}

	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathReadlink == 0 {
		return uint32(ErrnoNotcapable)
	}

	pathBytes, err := caller.Read(pathPtr, pathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	name, _, isVirtual, jErr := jailPath(dirEntry, string(pathBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	if isVirtual {
		return uint32(ErrnoInval)
	}
	root, rErr := dirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	target, err := root.Readlink(name)
	if err != nil {
		return uint32(errnoFromOS(err))
	}

	targetBytes := []byte(target)
	dest, err := caller.View(bufPtr, bufLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	copied := copy(dest, targetBytes)
	if err := m.WriteUint32(bufusedPtr, uint32(copied)); err != nil {
		return uint32(ErrnoFault)
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathLink(caller *rt.Caller, oldDirfd, oldFlags, oldPathPtr, oldPathLen, newDirfd, newPathPtr, newPathLen uint32) uint32 {
	oldDirEntry, errno := c.table.get(oldDirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	newDirEntry, errno := c.table.get(newDirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}

	if oldDirEntry.rightsBase&RightPathLinkSource == 0 || newDirEntry.rightsBase&RightPathLinkTarget == 0 {
		return uint32(ErrnoNotcapable)
	}

	// Linking to what a symbolic link names is not supported, as in other runtimes:
	// the link made is always to the name given.
	if Lookupflags(oldFlags)&LookupSymlinkFollow != 0 {
		return uint32(ErrnoInval)
	}

	oldBytes, err := caller.Read(oldPathPtr, oldPathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}
	newBytes, err := caller.Read(newPathPtr, newPathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	oldName, _, oldVirtual, jErr := jailPath(oldDirEntry, string(oldBytes))
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	// A link to a file is a file, so its name cannot end in a slash, which jailPath
	// would drop.
	rawNew := string(newBytes)
	if strings.HasSuffix(rawNew, "/") || strings.HasSuffix(rawNew, "\\") {
		return uint32(ErrnoNoent)
	}
	newName, _, newVirtual, jErr := jailPath(newDirEntry, rawNew)
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	if oldVirtual || newVirtual {
		return uint32(ErrnoRofs)
	}
	// A root renames and links only within itself.
	if oldDirEntry.mount != newDirEntry.mount {
		return uint32(ErrnoXdev)
	}
	root, rErr := oldDirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	if err := root.Link(oldName, newName); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

func (c *Context) pathSymlink(caller *rt.Caller, oldPathPtr, oldPathLen, dirfd, newPathPtr, newPathLen uint32) uint32 {
	dirEntry, errno := c.table.get(dirfd)
	if errno != ErrnoSuccess {
		return uint32(errno)
	}
	if dirEntry.rightsBase&RightPathSymlink == 0 {
		return uint32(ErrnoNotcapable)
	}

	oldBytes, err := caller.Read(oldPathPtr, oldPathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}
	newBytes, err := caller.Read(newPathPtr, newPathLen)
	if err != nil {
		return uint32(ErrnoFault)
	}

	rawNew := string(newBytes)
	if strings.HasSuffix(rawNew, "/") || strings.HasSuffix(rawNew, "\\") {
		return uint32(ErrnoNoent)
	}

	newName, _, isVirtual, jErr := jailPath(dirEntry, rawNew)
	if jErr != ErrnoSuccess {
		return uint32(jErr)
	}
	if isVirtual {
		return uint32(ErrnoRofs)
	}
	root, rErr := dirEntry.hostRoot()
	if rErr != ErrnoSuccess {
		return uint32(rErr)
	}

	// POSIX: if the link path already exists, symlink fails with EEXIST.
	if _, err := root.Lstat(newName); err == nil {
		return uint32(ErrnoExist)
	}

	// The guest could not follow a link out of the directory, but the host
	// and its other programs would: refuse to leave one for them.
	targetStr := string(oldBytes)
	if _, _, _, checkErr := jailPath(dirEntry, targetStr); checkErr != ErrnoSuccess {
		return uint32(ErrnoNotcapable)
	}

	if err := root.Symlink(targetStr, newName); err != nil {
		return uint32(errnoFromOS(err))
	}
	return uint32(ErrnoSuccess)
}

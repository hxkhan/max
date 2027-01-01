package wasi

import (
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type fdKind int

const (
	fdKindStdio fdKind = iota
	fdKindPreopen
	fdKindHostFile
	fdKindVirtualFile
)

type fdEntry struct {
	kind             fdKind
	filetype         Filetype
	flags            Fdflags
	rightsBase       Rights
	rightsInheriting Rights

	// For Stdio
	reader io.Reader
	input  *inputStream // reader, as fd_read and poll_oneoff use it
	writer io.Writer

	// For Preopens & Files
	mountIndex int
	guestPath  string
	mount      *hostMount // The host directory a file or directory was opened in
	rel        string     // Its path in that directory, as it was opened
	file       *os.File
	vfile      fs.File // For io/fs.FS files
	vfs        fs.FS   // For io/fs.FS preopens
	vpath      string  // Path relative to vfs

	// The listing fd_readdir is partway through; what it points to never changes.
	dir *[]fs.DirEntry
}

func (e *fdEntry) close() error {
	if e.file != nil {
		err := e.file.Close()
		e.file = nil
		return err
	}
	if e.vfile != nil {
		err := e.vfile.Close()
		e.vfile = nil
		return err
	}
	return nil
}

// hostMount is a host directory shared with the guest. Every path the guest
// names in it is opened through root, which refuses, as it opens, any path
// that leaves the directory: by "..", or through a symbolic link, including
// one swapped in while the call runs. Nothing is checked first and opened
// by name afterwards.
//
// A descriptor for a directory inside it holds the directory's path, not a
// root of its own, so that a file can be renamed or linked between two of
// them. The guest cannot name the parent of such a descriptor, but a link the
// host left there may lead anywhere in the shared directory.
type hostMount struct {
	path string

	mu   sync.Mutex
	root *os.Root
}

// open returns the mount's root, opening the directory the first time:
// it need not exist when the mount is configured.
func (m *hostMount) open() (*os.Root, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.root == nil {
		root, err := os.OpenRoot(m.path)
		if err != nil {
			return nil, err
		}
		m.root = root
	}
	return m.root, nil
}

func (m *hostMount) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.root != nil {
		_ = m.root.Close()
		m.root = nil
	}
}

// fdTable manages open file descriptors for a WASI instance.
type fdTable struct {
	mu           sync.Mutex
	fds          []*fdEntry
	freeFDs      []uint32
	maxOpenFiles int
	firstDynamic int
	initialFds   []*fdEntry
}

func newFDTable(cfg Config) (*fdTable, error) {
	maxFiles := cfg.MaxOpenFiles
	if maxFiles <= 0 {
		maxFiles = 1024
	}

	tbl := &fdTable{
		fds:          make([]*fdEntry, 3+len(cfg.Mounts), maxFiles),
		maxOpenFiles: maxFiles,
	}

	// 0 = Stdin
	tbl.fds[0] = &fdEntry{
		kind:             fdKindStdio,
		filetype:         FiletypeCharacterDevice,
		rightsBase:       RightFDRead | RightFDSync | RightFDDatasync,
		rightsInheriting: 0,
		reader:           cfg.Stdin,
		input:            &inputStream{r: cfg.Stdin},
	}

	// 1 = Stdout
	tbl.fds[1] = &fdEntry{
		kind:             fdKindStdio,
		filetype:         FiletypeCharacterDevice,
		rightsBase:       RightFDWrite | RightFDSync | RightFDDatasync,
		rightsInheriting: 0,
		writer:           cfg.Stdout,
	}

	// 2 = Stderr
	tbl.fds[2] = &fdEntry{
		kind:             fdKindStdio,
		filetype:         FiletypeCharacterDevice,
		rightsBase:       RightFDWrite | RightFDSync | RightFDDatasync,
		rightsInheriting: 0,
		writer:           cfg.Stderr,
	}

	// 3.. = Preopens
	for i, m := range cfg.Mounts {
		fd := 3 + i
		guest := m.GuestPath
		if guest == "" {
			guest = "."
		}

		entry := &fdEntry{
			kind:             fdKindPreopen,
			filetype:         FiletypeDirectory,
			mountIndex:       i,
			guestPath:        guest,
			rightsBase:       RightsDirectory,
			rightsInheriting: RightsDirectory | RightsRegularFile,
		}

		if m.FS != nil {
			entry.vfs = m.FS
		} else {
			absHost, err := filepath.Abs(m.HostPath)
			if err != nil {
				return nil, fmt.Errorf("mount %q (%s): %w", guest, m.HostPath, err)
			}
			evalHost, err := filepath.EvalSymlinks(absHost)
			if err != nil {
				// If directory doesn't exist yet, keep absHost
				evalHost = absHost
			}
			entry.mount = &hostMount{path: evalHost}
			entry.rel = "."
		}

		if m.ReadOnly {
			// Strip write rights
			writeRights := RightFDWrite | RightPathCreateDirectory | RightPathCreateFile |
				RightPathLinkSource | RightPathLinkTarget | RightPathRenameSource |
				RightPathRenameTarget | RightPathFilestatSetSize | RightPathFilestatSetTimes |
				RightPathSymlink | RightPathRemoveDirectory | RightPathUnlinkFile | RightFDAllocate
			entry.rightsBase &^= writeRights
			entry.rightsInheriting &^= writeRights
		}

		tbl.fds[fd] = entry
	}

	tbl.firstDynamic = 3 + len(cfg.Mounts)
	tbl.initialFds = make([]*fdEntry, tbl.firstDynamic)
	for i := 0; i < tbl.firstDynamic; i++ {
		if tbl.fds[i] != nil {
			clone := *tbl.fds[i]
			tbl.initialFds[i] = &clone
		}
	}
	return tbl, nil
}

func (t *fdTable) get(fd uint32) (*fdEntry, Errno) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if int(fd) >= len(t.fds) || t.fds[fd] == nil {
		return nil, ErrnoBadf
	}
	return t.fds[fd], ErrnoSuccess
}

func (t *fdTable) allocate(entry *fdEntry) (uint32, Errno) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.freeFDs) > 0 {
		last := len(t.freeFDs) - 1
		fd := t.freeFDs[last]
		t.freeFDs = t.freeFDs[:last]
		t.fds[fd] = entry
		return fd, ErrnoSuccess
	}

	if len(t.fds) >= t.maxOpenFiles {
		return 0, ErrnoNfile
	}

	fd := uint32(len(t.fds))
	t.fds = append(t.fds, entry)
	return fd, ErrnoSuccess
}

func (t *fdTable) closeFD(fd uint32) Errno {
	t.mu.Lock()
	defer t.mu.Unlock()

	if int(fd) >= len(t.fds) || t.fds[fd] == nil {
		return ErrnoBadf
	}

	entry := t.fds[fd]
	t.fds[fd] = nil
	t.freeFDs = append(t.freeFDs, fd)
	_ = entry.close()
	return ErrnoSuccess
}

func (t *fdTable) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Close what the guest opened. That may sit below firstDynamic: a guest can
	// close a standard stream or a preopened directory and have its number reused.
	for i := range t.fds {
		if t.fds[i] != nil {
			_ = t.fds[i].close()
			t.fds[i] = nil
		}
	}
	if cap(t.fds) < t.firstDynamic { // after closeAll
		t.fds = make([]*fdEntry, t.firstDynamic, max(t.maxOpenFiles, t.firstDynamic))
	}
	t.fds = t.fds[:t.firstDynamic]
	for i := 0; i < t.firstDynamic; i++ {
		if t.initialFds != nil && t.initialFds[i] != nil {
			clone := *t.initialFds[i]
			t.fds[i] = &clone
		}
	}
	t.freeFDs = nil
}

func (t *fdTable) closeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()

	for i := range t.fds {
		if t.fds[i] != nil {
			_ = t.fds[i].close()
			t.fds[i] = nil
		}
	}
	for _, e := range t.initialFds {
		if e != nil && e.mount != nil {
			e.mount.close()
		}
	}
	t.fds = nil
	t.freeFDs = nil
}

// jailPath turns the path relPath, which the guest gave relative to the
// directory descriptor dirEntry, into the path to use: for a host directory,
// name, relative to the root of dirEntry.mount; for a virtual one, vpath.
//
// It refuses what can be told from the text alone: absolute paths and paths
// that climb out of the directory. Links are the root's to refuse, as it opens.
func jailPath(dirEntry *fdEntry, relPath string) (name string, vpath string, isVirtual bool, err Errno) {
	if dirEntry.filetype != FiletypeDirectory {
		return "", "", false, ErrnoNotdir
	}

	if relPath == "" {
		relPath = "."
	}
	if strings.ContainsRune(relPath, 0) {
		return "", "", false, ErrnoInval
	}

	// Reject absolute paths (POSIX and Windows drive letters)
	if strings.HasPrefix(relPath, "/") || strings.HasPrefix(relPath, "\\") || filepath.IsAbs(relPath) || (len(relPath) >= 2 && relPath[1] == ':') {
		return "", "", false, ErrnoNotcapable
	}

	cleanRel := filepath.Clean(relPath)
	if cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) || strings.HasPrefix(cleanRel, "../") {
		return "", "", false, ErrnoNotcapable
	}

	// Virtual io/fs.FS mount
	if dirEntry.vfs != nil {
		var vTarget string
		if dirEntry.vpath == "" || dirEntry.vpath == "." {
			vTarget = filepath.ToSlash(cleanRel)
		} else {
			vTarget = filepath.ToSlash(filepath.Join(dirEntry.vpath, cleanRel))
		}
		if vTarget == "." {
			return "", vTarget, true, ErrnoSuccess
		}
		if !fs.ValidPath(vTarget) {
			return "", "", true, ErrnoNotcapable
		}
		return "", vTarget, true, ErrnoSuccess
	}

	// Host OS filesystem
	if dirEntry.mount == nil {
		return "", "", false, ErrnoBadf
	}
	return filepath.Join(dirEntry.rel, cleanRel), "", false, ErrnoSuccess
}

// hostRoot returns the root that the paths of a host descriptor are relative to.
func (e *fdEntry) hostRoot() (*os.Root, Errno) {
	if e.mount == nil {
		return nil, ErrnoBadf
	}
	root, err := e.mount.open()
	if err != nil {
		return nil, errnoFromOS(err)
	}
	return root, ErrnoSuccess
}

// encodeFdstat serializes a 24-byte fdstat structure into dest.
func encodeFdstat(dest []byte, filetype Filetype, flags Fdflags, rightsBase, rightsInheriting Rights) {
	clear(dest[:24])
	dest[0] = byte(filetype)
	binary.LittleEndian.PutUint16(dest[2:], uint16(flags))
	binary.LittleEndian.PutUint64(dest[8:], uint64(rightsBase))
	binary.LittleEndian.PutUint64(dest[16:], uint64(rightsInheriting))
}

// encodeFilestat serializes a 64-byte filestat structure into dest.
func encodeFilestat(dest []byte, fi fs.FileInfo, filetype Filetype, dev, ino uint64) {
	clear(dest[:64])
	binary.LittleEndian.PutUint64(dest[0:], dev)
	binary.LittleEndian.PutUint64(dest[8:], ino)
	dest[16] = byte(filetype)
	binary.LittleEndian.PutUint64(dest[24:], 1) // nlink
	binary.LittleEndian.PutUint64(dest[32:], uint64(fi.Size()))
	atim, mtim, ctim := extractTimestamps(fi)
	binary.LittleEndian.PutUint64(dest[40:], atim)
	binary.LittleEndian.PutUint64(dest[48:], mtim)
	binary.LittleEndian.PutUint64(dest[56:], ctim)
}

func filetypeFromFileInfo(fi fs.FileInfo) Filetype {
	m := fi.Mode()
	if m.IsDir() {
		return FiletypeDirectory
	}
	if m&fs.ModeSymlink != 0 {
		return FiletypeSymbolicLink
	}
	if m.IsRegular() {
		return FiletypeRegularFile
	}
	if m&fs.ModeCharDevice != 0 {
		return FiletypeCharacterDevice
	}
	if m&fs.ModeSocket != 0 {
		return FiletypeSocketStream
	}
	return FiletypeUnknown
}

func filetypeFromDirEntry(de fs.DirEntry) Filetype {
	t := de.Type()
	if t.IsDir() {
		return FiletypeDirectory
	}
	if t&fs.ModeSymlink != 0 {
		return FiletypeSymbolicLink
	}
	if t.IsRegular() {
		return FiletypeRegularFile
	}
	if t&fs.ModeCharDevice != 0 {
		return FiletypeCharacterDevice
	}
	if t&fs.ModeSocket != 0 {
		return FiletypeSocketStream
	}
	return FiletypeUnknown
}

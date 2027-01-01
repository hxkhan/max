package wasi_test

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hxkhan/max/wasi"
)

// A symbolic link that the jail cannot resolve must not get a path past it.
func TestWasiSymlinkEscape(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()

	base := t.TempDir()
	jail := filepath.Join(base, "jail")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{jail, outside} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	victim := filepath.Join(outside, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Links the host left in the directory it shares:
	links := map[string]string{
		"dangling": filepath.Join(outside, "created"), // to a file that does not exist
		"out":      outside,                           // to a directory outside
		"inside":   "missing",                         // dangling, but within the jail
		"loop":     "loop",                            // to itself
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(jail, name)); err != nil {
			t.Skipf("cannot create symbolic links: %v", err)
		}
	}
	// A link outside that cannot be resolved, reached through the link to its directory.
	if err := os.Symlink("outloop", filepath.Join(outside, "outloop")); err != nil {
		t.Fatal(err)
	}

	ctx, err := wasi.NewContext(wasi.DefaultConfig().WithDir(".", jail))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()
	m := caller.Memory()

	const oflagCreat = 1
	open := func(path string) wasi.Errno {
		_ = m.WriteString(100, path)
		errno := ctx.PathOpenForTest(caller, 3, 1, 100, uint32(len(path)), oflagCreat,
			uint64(wasi.RightsRegularFile), uint64(wasi.RightsRegularFile), 0, 200)
		if errno == wasi.ErrnoSuccess {
			fd, _ := m.ReadUint32(200)
			ctx.FdCloseForTest(caller, fd)
		}
		return errno
	}
	unlink := func(path string) wasi.Errno {
		_ = m.WriteString(100, path)
		return ctx.PathUnlinkFileForTest(caller, 3, 100, uint32(len(path)))
	}

	// Creating a file through a dangling link creates the file the link names.
	if errno := open("dangling"); errno != wasi.ErrnoNotcapable {
		t.Errorf("open dangling: got %v, want ENOTCAPABLE", errno)
	}
	if _, err := os.Lstat(filepath.Join(outside, "created")); err == nil {
		t.Error("a file was created outside the jail")
	}
	if errno := unlink("out/victim"); errno != wasi.ErrnoNotcapable {
		t.Errorf("unlink out/victim: got %v, want ENOTCAPABLE", errno)
	}
	if errno := unlink("out/outloop"); errno != wasi.ErrnoNotcapable {
		t.Errorf("unlink out/outloop: got %v, want ENOTCAPABLE", errno)
	}
	if _, err := os.Lstat(filepath.Join(outside, "outloop")); err != nil {
		t.Error("a link outside the jail was removed")
	}
	if data, _ := os.ReadFile(victim); string(data) != "keep" {
		t.Error("a file outside the jail was removed")
	}

	// Links that stay inside still work.
	if errno := open("inside"); errno != wasi.ErrnoSuccess {
		t.Errorf("open inside: got %v", errno)
	}
	if _, err := os.Lstat(filepath.Join(jail, "missing")); err != nil {
		t.Errorf("the file the link names was not created: %v", err)
	}
	if errno := unlink("loop"); errno != wasi.ErrnoSuccess {
		t.Errorf("unlink loop: got %v", errno)
	}
	if errno := unlink("inside"); errno != wasi.ErrnoSuccess {
		t.Errorf("unlink inside: got %v", errno)
	}
}

// A directory on the guest's path that is replaced by a link out of the jail
// while a call runs must not take the call with it: checking the path first
// and opening it by name afterwards would.
func TestWasiSymlinkRace(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()

	base := t.TempDir()
	jail := filepath.Join(base, "jail")
	outside := filepath.Join(base, "outside")
	parked := filepath.Join(jail, "parked")
	x := filepath.Join(jail, "x")
	for _, dir := range []string{jail, outside, x} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(jail, "probe")); err != nil {
		t.Skipf("cannot create symbolic links: %v", err)
	}
	os.Remove(filepath.Join(jail, "probe"))

	ctx, err := wasi.NewContext(wasi.DefaultConfig().WithDir(".", jail))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()
	m := caller.Memory()

	// The host swaps x between a directory and a link to the outside.
	stop := make(chan struct{})
	done := make(chan struct{})
	var escaped atomic.Bool
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if os.Rename(x, parked) == nil {
				os.Symlink(outside, x)
			}
			if _, err := os.Lstat(filepath.Join(outside, "new")); err == nil {
				escaped.Store(true)
				os.Remove(filepath.Join(outside, "new"))
			}
			os.Remove(filepath.Join(parked, "new"))
			if os.Remove(x) == nil {
				os.Rename(parked, x)
			}
		}
	}()

	const oflagCreat = 1
	const path = "x/new"
	_ = m.WriteString(100, path)
	var created int
	for deadline := time.Now().Add(500 * time.Millisecond); time.Now().Before(deadline); {
		errno := ctx.PathOpenForTest(caller, 3, 1, 100, uint32(len(path)), oflagCreat,
			uint64(wasi.RightsRegularFile), uint64(wasi.RightsRegularFile), 0, 200)
		if errno == wasi.ErrnoSuccess {
			created++
			fd, _ := m.ReadUint32(200)
			ctx.FdCloseForTest(caller, fd)
		}
	}
	close(stop)
	<-done

	if _, err := os.Lstat(filepath.Join(outside, "new")); err == nil {
		escaped.Store(true)
	}
	if escaped.Load() {
		t.Error("a file was created outside the jail")
	}
	if created == 0 {
		t.Error("no file was ever created inside the jail: the test raced nothing")
	}
}

// Renames work between directories of one preopen, through links that stay
// inside it, and are refused between two preopens.
func TestWasiRenameAcrossDirs(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()

	first, second := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(first, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(first, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ctx, err := wasi.NewContext(wasi.DefaultConfig().WithDir("first", first).WithDir("second", second))
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Close()
	m := caller.Memory()

	// A descriptor for first/sub.
	_ = m.WriteString(100, "sub")
	const oflagDirectory = 2
	if errno := ctx.PathOpenForTest(caller, 3, 1, 100, 3, oflagDirectory,
		uint64(wasi.RightsDirectory), uint64(wasi.RightsDirectory|wasi.RightsRegularFile), 0, 200); errno != wasi.ErrnoSuccess {
		t.Fatalf("open sub: %v", errno)
	}
	sub, _ := m.ReadUint32(200)

	rename := func(oldFD uint32, oldPath string, newFD uint32, newPath string) wasi.Errno {
		_ = m.WriteString(100, oldPath)
		_ = m.WriteString(300, newPath)
		return ctx.PathRenameForTest(caller, oldFD, 100, uint32(len(oldPath)), newFD, 300, uint32(len(newPath)))
	}

	if errno := rename(3, "a", sub, "moved"); errno != wasi.ErrnoSuccess {
		t.Errorf("rename into a subdirectory's descriptor: %v", errno)
	}
	if data, _ := os.ReadFile(filepath.Join(first, "sub", "moved")); string(data) != "a" {
		t.Errorf("the file did not arrive: %q", data)
	}
	if errno := rename(sub, "../b", sub, "b"); errno != wasi.ErrnoNotcapable {
		t.Errorf("rename from above a descriptor: got %v, want ENOTCAPABLE", errno)
	}
	if errno := rename(3, "b", 4, "b"); errno != wasi.ErrnoXdev {
		t.Errorf("rename between preopens: got %v, want EXDEV", errno)
	}
	if _, err := os.Lstat(filepath.Join(first, "b")); err != nil {
		t.Errorf("the file left its directory: %v", err)
	}
}

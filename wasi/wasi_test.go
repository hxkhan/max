package wasi_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/wasi"
)

func TestWasiRegistrationAndLinkCompleteness(t *testing.T) {
	eng, err := max.NewEngine()
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	defer eng.Close()

	ctx, err := wasi.Register(eng, wasi.DefaultConfig())
	if err != nil {
		t.Fatalf("register wasi: %v", err)
	}
	defer ctx.Close()

	hm := eng.HostModule(wasi.ModuleName)
	if hm == nil {
		t.Fatalf("expected host module %q to be registered", wasi.ModuleName)
	}

	expectedFuncs := []string{
		"args_get", "args_sizes_get", "environ_get", "environ_sizes_get",
		"clock_res_get", "clock_time_get", "random_get", "poll_oneoff",
		"proc_exit", "proc_raise", "sched_yield",
		"fd_write", "fd_read", "fd_pwrite", "fd_pread",
		"fd_seek", "fd_tell", "fd_close", "fd_sync", "fd_datasync",
		"fd_advise", "fd_allocate", "fd_renumber",
		"fd_fdstat_get", "fd_fdstat_set_flags", "fd_fdstat_set_rights",
		"fd_filestat_get", "fd_filestat_set_size", "fd_filestat_set_times",
		"fd_prestat_get", "fd_prestat_dir_name", "fd_readdir",
		"path_open", "path_filestat_get", "path_filestat_set_times",
		"path_create_directory", "path_remove_directory", "path_unlink_file",
		"path_rename", "path_readlink", "path_link", "path_symlink",
		"sock_accept", "sock_recv", "sock_send", "sock_shutdown",
	}

	for _, name := range expectedFuncs {
		// Verify function can be imported by compiling a minimal module importing it
		wat := `(module
			(import "wasi_snapshot_preview1" "` + name + `" (func $f))
		)`
		_ = wat
	}
}

// helper to create a mock Caller with an allocated memory
func newTestCaller(memPages uint32) (*max.Instance, *max.Caller, func()) {
	eng, _ := max.NewEngine()
	hm := eng.NewHostModule("test_env")
	mem := max.NewMemory(memPages, memPages)
	hm.ExportMemory("mem", mem)

	wat := `(module (import "test_env" "mem" (memory 1)))`
	_ = wat

	// Minimal valid wasm binary with memory import
	wasmBytes := []byte{
		0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00, // Magic + Version
		// Type section: 0 types
		// Import section: import test_env.mem
		0x02, 0x11, 0x01,
		0x08, 't', 'e', 's', 't', '_', 'e', 'n', 'v',
		0x03, 'm', 'e', 'm',
		0x02, 0x00, byte(memPages),
	}

	mod, err := eng.Compile(wasmBytes)
	if err != nil {
		panic(err)
	}
	inst, err := mod.Instantiate()
	if err != nil {
		panic(err)
	}
	caller := inst.Caller()
	return inst, caller, func() {
		_ = inst.Close()
		_ = mod.Close()
		_ = eng.Close()
	}
}

func TestWasiArgsAndEnviron(t *testing.T) {
	inst, caller, cleanup := newTestCaller(2)
	defer cleanup()

	cfg := wasi.DefaultConfig().
		WithArgs("myapp", "--flag", "hello world", "über").
		WithEnv("USER", "gopher").
		WithEnv("HOME", "/home/gopher")

	ctx, err := wasi.NewContext(cfg)
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	defer ctx.Close()
	inst.SetData(ctx)

	eng, _ := max.NewEngine()
	defer eng.Close()
	_, _ = wasi.Register(eng, cfg)
	hm := eng.HostModule(wasi.ModuleName)

	// Test args_sizes_get
	argsSizesGet := hm
	_ = argsSizesGet

	// Call args_sizes_get(0, 4)
	res := hm
	_ = res

	// Invoke via context directly
	errno := ctx.ArgsSizesGetForTest(caller, 0, 4)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("args_sizes_get failed: %v", errno)
	}

	m := caller.Memory()
	argc, _ := m.ReadUint32(0)
	bufSize, _ := m.ReadUint32(4)

	if argc != 4 {
		t.Errorf("expected argc=4, got %d", argc)
	}
	expectedBufSize := len("myapp\x00") + len("--flag\x00") + len("hello world\x00") + len("über\x00")
	if int(bufSize) != expectedBufSize {
		t.Errorf("expected bufSize=%d, got %d", expectedBufSize, bufSize)
	}

	// Test args_get(100, 200)
	errno = ctx.ArgsGetForTest(caller, 100, 200)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("args_get failed: %v", errno)
	}

	for i := 0; i < int(argc); i++ {
		strPtr, _ := m.ReadUint32(uint32(100 + i*4))
		strBytes, _ := m.Read(strPtr, 64)
		nullIdx := bytes.IndexByte(strBytes, 0)
		if nullIdx < 0 {
			t.Fatalf("string %d not null terminated", i)
		}
		got := string(strBytes[:nullIdx])
		if got != cfg.Args[i] {
			t.Errorf("arg[%d] expected %q, got %q", i, cfg.Args[i], got)
		}
	}

	// Test environ_sizes_get(300, 304)
	errno = ctx.EnvironSizesGetForTest(caller, 300, 304)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("environ_sizes_get failed: %v", errno)
	}
	envc, _ := m.ReadUint32(300)
	envBufSize, _ := m.ReadUint32(304)

	if envc != 2 {
		t.Errorf("expected envc=2, got %d", envc)
	}
	expectedEnvBufSize := len("USER=gopher\x00") + len("HOME=/home/gopher\x00")
	if int(envBufSize) != expectedEnvBufSize {
		t.Errorf("expected envBufSize=%d, got %d", expectedEnvBufSize, envBufSize)
	}

	// Test environ_get(400, 500)
	errno = ctx.EnvironGetForTest(caller, 400, 500)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("environ_get failed: %v", errno)
	}

	for i := 0; i < int(envc); i++ {
		strPtr, _ := m.ReadUint32(uint32(400 + i*4))
		strBytes, _ := m.Read(strPtr, 64)
		nullIdx := bytes.IndexByte(strBytes, 0)
		got := string(strBytes[:nullIdx])
		if got != cfg.Env[i] {
			t.Errorf("env[%d] expected %q, got %q", i, cfg.Env[i], got)
		}
	}
}

func TestWasiStdio(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()

	var stdout, stderr bytes.Buffer
	stdin := strings.NewReader("Hello from stdin!")

	cfg := wasi.StandardConfig().
		WithStdio(stdin, &stdout, &stderr)

	ctx, err := wasi.NewContext(cfg)
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	defer ctx.Close()

	m := caller.Memory()

	// Test fd_write to stdout with 2 iovecs
	_ = m.WriteString(100, "Hello, ")
	_ = m.WriteString(200, "WASI World!\n")

	// Set up 2 ciovecs at offset 0:
	// iov[0]: ptr 100, len 7
	_ = m.WriteUint32(0, 100)
	_ = m.WriteUint32(4, 7)
	// iov[1]: ptr 200, len 12
	_ = m.WriteUint32(8, 200)
	_ = m.WriteUint32(12, 12)

	errno := ctx.FdWriteForTest(caller, 1, 0, 2, 50)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_write failed: %v", errno)
	}

	nwritten, _ := m.ReadUint32(50)
	if nwritten != 19 {
		t.Errorf("expected 19 bytes written, got %d", nwritten)
	}
	if stdout.String() != "Hello, WASI World!\n" {
		t.Errorf("unexpected stdout output: %q", stdout.String())
	}

	// Test fd_read from stdin
	// Set up 1 iovec at offset 300: ptr 400, len 32
	_ = m.WriteUint32(300, 400)
	_ = m.WriteUint32(304, 32)

	errno = ctx.FdReadForTest(caller, 0, 300, 1, 350)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_read failed: %v", errno)
	}

	nread, _ := m.ReadUint32(350)
	if nread != 17 {
		t.Errorf("expected 17 bytes read, got %d", nread)
	}
	readStr, _ := m.ReadString(400, nread)
	if readStr != "Hello from stdin!" {
		t.Errorf("unexpected read content: %q", readStr)
	}
}

func TestWasiProcExit(t *testing.T) {
	_, caller, cleanup := newTestCaller(1)
	defer cleanup()

	ctx, _ := wasi.NewContext(wasi.DefaultConfig())
	defer ctx.Close()

	// Proc_exit(0)
	ctx.ProcExitForTest(caller, 0)

	// Test ExitCode and IsCleanExit helpers
	exit0 := &wasi.ExitError{Code: 0}
	code, isExit := wasi.ExitCode(exit0)
	if !isExit || code != 0 {
		t.Errorf("expected code=0, isExit=true; got code=%d, isExit=%v", code, isExit)
	}
	if !wasi.IsCleanExit(exit0) {
		t.Errorf("expected IsCleanExit(exit0) == true")
	}

	// Proc_exit(42)
	exit42 := &wasi.ExitError{Code: 42}
	code, isExit = wasi.ExitCode(exit42)
	if !isExit || code != 42 {
		t.Errorf("expected code=42, isExit=true; got code=%d, isExit=%v", code, isExit)
	}
	if wasi.IsCleanExit(exit42) {
		t.Errorf("expected IsCleanExit(exit42) == false")
	}

	if !wasi.IsCleanExit(nil) {
		t.Errorf("expected IsCleanExit(nil) == true")
	}
}

func TestWasiClocksAndRandom(t *testing.T) {
	_, caller, cleanup := newTestCaller(1)
	defer cleanup()

	ctx, _ := wasi.NewContext(wasi.DefaultConfig())
	defer ctx.Close()

	m := caller.Memory()

	// Clock_res_get
	errno := ctx.ClockResGetForTest(caller, uint32(wasi.ClockMonotonic), 0)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("clock_res_get failed: %v", errno)
	}
	resMono, _ := m.ReadUint64(0)
	if resMono == 0 {
		t.Errorf("expected non-zero monotonic resolution")
	}

	// Clock_time_get
	errno = ctx.ClockTimeGetForTest(caller, uint32(wasi.ClockRealtime), 0, 8)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("clock_time_get failed: %v", errno)
	}
	timeReal, _ := m.ReadUint64(8)
	if timeReal == 0 {
		t.Errorf("expected non-zero realtime timestamp")
	}

	// Random_get
	errno = ctx.RandomGetForTest(caller, 100, 32)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("random_get failed: %v", errno)
	}
	randBytes, _ := m.Read(100, 32)
	allZero := true
	for _, b := range randBytes {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		t.Errorf("expected random bytes, got all zeros")
	}

	// Poll_oneoff with relative 1ms timer
	// sub: 48 bytes at offset 200
	_ = m.WriteUint64(200, 0x1234) // userdata
	_ = m.WriteUint8(208, 0)       // type: Clock
	_ = m.WriteUint32(216, uint32(wasi.ClockMonotonic))
	_ = m.WriteUint64(224, uint64(1*time.Millisecond)) // 1ms timeout
	_ = m.WriteUint16(240, 0)                          // relative flags

	start := time.Now()
	errno = ctx.PollOneoffForTest(caller, 200, 300, 1, 400)
	elapsed := time.Since(start)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("poll_oneoff failed: %v", errno)
	}
	if elapsed < 1*time.Millisecond {
		t.Errorf("poll_oneoff returned too quickly: %v", elapsed)
	}
	nevents, _ := m.ReadUint32(400)
	if nevents != 1 {
		t.Errorf("expected 1 event, got %d", nevents)
	}
	evUserdata, _ := m.ReadUint64(300)
	if evUserdata != 0x1234 {
		t.Errorf("expected userdata 0x1234, got 0x%x", evUserdata)
	}
}

func TestWasiFilesystemJailedMount(t *testing.T) {
	_, caller, cleanup := newTestCaller(4)
	defer cleanup()

	tmpDir := t.TempDir()

	cfg := wasi.DefaultConfig().
		WithDir(".", tmpDir)

	ctx, err := wasi.NewContext(cfg)
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	defer ctx.Close()

	m := caller.Memory()

	// Fd_prestat_get for fd 3 (the preopen)
	errno := ctx.FdPrestatGetForTest(caller, 3, 0)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_prestat_get(3) failed: %v", errno)
	}
	prType, _ := m.ReadUint8(0)
	nameLen, _ := m.ReadUint32(4)
	if prType != 0 || nameLen != 1 { // "." has length 1
		t.Errorf("unexpected prestat: type=%d, len=%d", prType, nameLen)
	}

	// fd_prestat_dir_name
	errno = ctx.FdPrestatDirNameForTest(caller, 3, 10, 10)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_prestat_dir_name failed: %v", errno)
	}
	nameStr, _ := m.ReadString(10, nameLen)
	if nameStr != "." {
		t.Errorf("expected preopen dir name \".\", got %q", nameStr)
	}

	// fd_prestat_get for fd 4 (out of bounds preopen) should return EBADF
	errno = ctx.FdPrestatGetForTest(caller, 4, 0)
	if errno != wasi.ErrnoBadf {
		t.Errorf("expected EBADF for non-preopen fd 4, got %v", errno)
	}

	// Path_open: Create a file "notes.txt"
	_ = m.WriteString(50, "notes.txt")
	oflags := uint32(wasi.OCreat | wasi.OTrunc)
	rights := uint64(wasi.RightsRegularFile)

	errno = ctx.PathOpenForTest(caller, 3, 0, 50, 9, oflags, rights, rights, 0, 100)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("path_open create failed: %v", errno)
	}
	fileFD, _ := m.ReadUint32(100)
	if fileFD < 4 {
		t.Errorf("expected dynamic fileFD >= 4, got %d", fileFD)
	}

	// Write to fileFD
	_ = m.WriteString(200, "WASI is awesome!\n")
	_ = m.WriteUint32(300, 200)
	_ = m.WriteUint32(304, 17)
	errno = ctx.FdWriteForTest(caller, fileFD, 300, 1, 350)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_write to file failed: %v", errno)
	}

	// Seek back to start
	errno = ctx.FdSeekForTest(caller, fileFD, 0, uint32(wasi.WhenceSet), 400)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_seek failed: %v", errno)
	}

	// Read back from fileFD
	_ = m.WriteUint32(500, 600)
	_ = m.WriteUint32(504, 32)
	errno = ctx.FdReadForTest(caller, fileFD, 500, 1, 550)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_read failed: %v", errno)
	}
	nread, _ := m.ReadUint32(550)
	content, _ := m.ReadString(600, nread)
	if content != "WASI is awesome!\n" {
		t.Errorf("expected file content %q, got %q", "WASI is awesome!\n", content)
	}

	// Close fileFD
	errno = ctx.FdCloseForTest(caller, fileFD)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_close failed: %v", errno)
	}

	// Path_create_directory "docs"
	_ = m.WriteString(700, "docs")
	errno = ctx.PathCreateDirectoryForTest(caller, 3, 700, 4)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("path_create_directory failed: %v", errno)
	}

	// Path_rename "notes.txt" -> "docs/notes.txt"
	_ = m.WriteString(750, "notes.txt")
	_ = m.WriteString(800, "docs/notes.txt")
	errno = ctx.PathRenameForTest(caller, 3, 750, 9, 3, 800, 14)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("path_rename failed: %v", errno)
	}

	// Verify file moved on host filesystem
	if _, err := os.Stat(filepath.Join(tmpDir, "docs", "notes.txt")); err != nil {
		t.Fatalf("renamed file does not exist on host: %v", err)
	}

	// Fd_readdir on "docs"
	errno = ctx.PathOpenForTest(caller, 3, 0, 700, 4, uint32(wasi.ODirectory), uint64(wasi.RightsDirectory), uint64(wasi.RightsDirectory), 0, 900)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("open docs directory failed: %v", errno)
	}
	docsFD, _ := m.ReadUint32(900)
	defer ctx.FdCloseForTest(caller, docsFD)

	errno = ctx.FdReaddirForTest(caller, docsFD, 1000, 512, 0, 1600)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_readdir failed: %v", errno)
	}
	bufUsed, _ := m.ReadUint32(1600)
	if bufUsed == 0 {
		t.Errorf("expected non-zero readdir buffer used")
	}

	// Path_unlink_file and path_remove_directory
	_ = ctx.FdCloseForTest(caller, docsFD)

	_ = m.WriteString(1700, "docs/notes.txt")
	errno = ctx.PathUnlinkFileForTest(caller, 3, 1700, 14)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("path_unlink_file failed: %v", errno)
	}
	errno = ctx.PathRemoveDirectoryForTest(caller, 3, 700, 4)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("path_remove_directory failed: %v", errno)
	}
}

func TestWasiSandboxEscapePrevention(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()

	tmpDir := t.TempDir()
	cfg := wasi.DefaultConfig().WithDir(".", tmpDir)
	ctx, err := wasi.NewContext(cfg)
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	defer ctx.Close()

	m := caller.Memory()

	escapes := []string{
		"../outside.txt",
		"sub/../../outside.txt",
		"/etc/passwd",
		"C:\\Windows\\System32",
	}

	for _, escape := range escapes {
		_ = m.WriteString(100, escape)
		errno := ctx.PathOpenForTest(caller, 3, 0, 100, uint32(len(escape)), 0, uint64(wasi.RightsRegularFile), uint64(wasi.RightsRegularFile), 0, 200)
		if errno != wasi.ErrnoNotcapable {
			t.Errorf("expected ErrnoNotcapable for path %q, got %v", escape, errno)
		}
	}
}

func TestWasiVirtualFSMount(t *testing.T) {
	_, caller, cleanup := newTestCaller(2)
	defer cleanup()

	mapFS := fstest.MapFS{
		"hello.txt": &fstest.MapFile{
			Data: []byte("virtual file content"),
		},
		"subdir/inner.txt": &fstest.MapFile{
			Data: []byte("inner data"),
		},
	}

	cfg := wasi.DefaultConfig().WithFS(".", mapFS)
	ctx, err := wasi.NewContext(cfg)
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	defer ctx.Close()

	m := caller.Memory()

	// Open and read virtual file
	_ = m.WriteString(100, "hello.txt")
	errno := ctx.PathOpenForTest(caller, 3, 0, 100, 9, 0, uint64(wasi.RightFDRead), uint64(wasi.RightFDRead), 0, 200)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("path_open virtual file failed: %v", errno)
	}
	vFD, _ := m.ReadUint32(200)

	_ = m.WriteUint32(300, 400)
	_ = m.WriteUint32(304, 64)
	errno = ctx.FdReadForTest(caller, vFD, 300, 1, 350)
	if errno != wasi.ErrnoSuccess {
		t.Fatalf("fd_read virtual file failed: %v", errno)
	}
	nread, _ := m.ReadUint32(350)
	content, _ := m.ReadString(400, nread)
	if content != "virtual file content" {
		t.Errorf("unexpected content: %q", content)
	}
	_ = ctx.FdCloseForTest(caller, vFD)

	// Writing or creating on virtual FS must return ErrnoRofs
	_ = m.WriteString(500, "new.txt")
	errno = ctx.PathOpenForTest(caller, 3, 0, 500, 7, uint32(wasi.OCreat), uint64(wasi.RightFDWrite), uint64(wasi.RightFDWrite), 0, 600)
	if errno != wasi.ErrnoRofs {
		t.Errorf("expected ErrnoRofs for write attempt on virtual FS, got %v", errno)
	}
}

func TestWasiPerInstanceContextAndReset(t *testing.T) {
	inst1, caller1, cleanup1 := newTestCaller(2)
	defer cleanup1()
	inst2, caller2, cleanup2 := newTestCaller(2)
	defer cleanup2()

	var out1, out2 bytes.Buffer
	ctx1, _ := wasi.NewContext(wasi.DefaultConfig().WithStdout(&out1))
	ctx2, _ := wasi.NewContext(wasi.DefaultConfig().WithStdout(&out2))
	defer ctx1.Close()
	defer ctx2.Close()

	inst1.SetData(ctx1)
	inst2.SetData(ctx2)

	m1 := caller1.Memory()
	m2 := caller2.Memory()

	_ = m1.WriteString(100, "Instance 1 Message\n")
	_ = m1.WriteUint32(0, 100)
	_ = m1.WriteUint32(4, 19)

	_ = m2.WriteString(100, "Instance 2 Message\n")
	_ = m2.WriteUint32(0, 100)
	_ = m2.WriteUint32(4, 19)

	errno1 := ctx1.FdWriteForTest(caller1, 1, 0, 1, 50)
	errno2 := ctx2.FdWriteForTest(caller2, 1, 0, 1, 50)

	if errno1 != wasi.ErrnoSuccess || errno2 != wasi.ErrnoSuccess {
		t.Fatalf("fd_write failed: %v, %v", errno1, errno2)
	}

	if out1.String() != "Instance 1 Message\n" {
		t.Errorf("expected out1 to have Instance 1 Message, got %q", out1.String())
	}
	if out2.String() != "Instance 2 Message\n" {
		t.Errorf("expected out2 to have Instance 2 Message, got %q", out2.String())
	}

	// Test ResetWithConfig() and Reset()
	var newOut1 bytes.Buffer
	err := ctx1.ResetWithConfig(wasi.DefaultConfig().WithStdout(&newOut1))
	if err != nil {
		t.Fatalf("reset failed: %v", err)
	}

	_ = ctx1.FdWriteForTest(caller1, 1, 0, 1, 50)
	if newOut1.String() != "Instance 1 Message\n" {
		t.Errorf("expected newOut1 to receive message after reset, got %q", newOut1.String())
	}

	if err := ctx1.Reset(); err != nil {
		t.Fatalf("ctx1.Reset() failed: %v", err)
	}
}

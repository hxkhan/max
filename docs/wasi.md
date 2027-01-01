# WASI preview 1

[`package wasi`](../wasi) lets a module compiled for WASI preview 1 (`wasi_snapshot_preview1`) run in Max: programs built from C and C++ (`wasi-sdk`), Rust (`wasm32-wasip1`), Go (`GOOS=wasip1`) and AssemblyScript. A guest gets only what the host gives it: arguments, environment variables, streams and directories. All 46 functions of preview 1 are registered, so any such program links.

## Using it from Go

```go
package main

import (
    "log"
    "os"

    "github.com/hxkhan/max"
    "github.com/hxkhan/max/wasi"
)

func main() {
    eng, err := max.NewEngine()
    if err != nil {
        log.Fatal(err)
    }
    defer eng.Close()

    // Configure the WASI environment.
    cfg := wasi.StandardConfig().
        WithArgs("app.wasm", "--verbose").
        WithEnv("LOG_LEVEL", "info").
        WithDir("/workspace", ".") // guest path first, then host path

    // Register the WASI host module.
    ctx, err := wasi.Register(eng, cfg)
    if err != nil {
        log.Fatal(err)
    }
    defer ctx.Close()

    // Compile and instantiate the guest.
    wasmData, err := os.ReadFile("app.wasm")
    if err != nil {
        log.Fatal(err)
    }
    inst, err := eng.InstantiateNamed(wasmData, "app")
    if err != nil {
        log.Fatal(err)
    }
    defer inst.Close()

    // Run _start. A non-zero exit code comes back with a *wasi.ExitError;
    // any other error is a trap or a missing _start, and the code is -1.
    code, err := wasi.Run(inst)
    if _, exited := wasi.ExitCode(err); err != nil && !exited {
        log.Print(err)
    }
    os.Exit(code) // skips the deferred calls: close first in a real program
}
```

`wasi.Run` returns `(0, nil)` when `_start` returns or the guest calls `proc_exit(0)`, `(n, err)` with a `*wasi.ExitError` when it calls `proc_exit(n)` with `n` not 0, and `(-1, err)` for anything else. For a call made some other way, `wasi.ExitCode(err)` extracts the code from an error and `wasi.IsCleanExit(err)` reports whether it is nil or an exit with code 0.

### Configuration

`wasi.Config` is a plain struct, and each `With` method returns a changed copy. There are two starting points:

- `wasi.DefaultConfig()` gives the guest nothing: no arguments or environment, an empty standard input, discarded output, no directories.
- `wasi.StandardConfig()` is the same with the process's `os.Stdin`, `os.Stdout` and `os.Stderr`.

| Method | Effect |
| :--- | :--- |
| `WithArgs(args...)` | The guest's `argv`. By convention the first is the program name. |
| `WithEnv(key, value)` | Adds or replaces one environment variable. |
| `WithHostEnv()` | Replaces the guest's environment with the host process's. |
| `WithStdin(r)`, `WithStdout(w)`, `WithStderr(w)`, `WithStdio(in, out, err)` | The standard streams: any `io.Reader` and `io.Writer`. |
| `WithDir(guestPath, hostPath)` | Preopens a host directory for reading and writing. |
| `WithReadOnlyDir(guestPath, hostPath)` | Preopens a host directory without the rights to write, create, rename, link or remove. |
| `WithFS(guestPath, fsys)` | Preopens an `io/fs.FS`, such as an `embed.FS`, read-only. |
| `WithRandSource(r)` | The source of `random_get`. |
| `WithWallClock(fn)`, `WithMonotonicClock(fn)` | The realtime clock, and the monotonic clock in nanoseconds. |
| `WithMaxOpenFiles(n)` | The size of the descriptor table, standard streams and preopens included. The default is 1024; a guest that opens more gets `ErrnoNfile`. |

Preopened directories get descriptors from 3 on, in the order they were added.

### One context per instance

The `Context` that `Register` returns serves every instance of the engine, so they share one descriptor table. To give an instance its own arguments, streams and descriptors, make a context with `wasi.NewContext(cfg)` and attach it to the instance, with `Instance.SetData` or `InstanceConfig.Data`. The WASI functions use the context they find there, and the default one otherwise. If the instance's data is a type of your own, give it a method `WASIContext() *wasi.Context` and it is found through that.

`Context.Reset` closes what the guest opened and restores the standard streams and preopens, for reuse with a pooled instance. `Context.ResetWithConfig` also replaces the arguments, environment and streams.

## From the command line

`max run` registers WASI for every module, and runs `_start` when the module exports it:

```bash
# Run a WASI binary with standard I/O
max run ./app.wasm

# Share the host's current directory with the guest as "."
max run --dir . ./app.wasm

# guestPath:hostPath: share the host's /var/data as the guest's /data
max run --dir /data:/var/data ./app.wasm

# Pass an environment variable and arguments
max run --env DEBUG=1 ./app.wasm input.txt

# Arguments that begin with a dash go after "--", or max takes them for its own flags
max run --env DEBUG=1 examples/qjs.wasm -- --std -e "console.log(std.getenv('DEBUG'))"
```

The last command runs from the repository root and prints `1`.

On Windows a drive letter and its colon belong to the path: `--dir C:\data` mounts that directory as `.`, and `--dir /data:C:\data` as `/data`.

## The sandbox

A guest names files relative to a preopened directory. Two things keep those names inside it:

1. **The text of the path** (`jailPath`):
   Paths are cleaned with `filepath.Clean`. An absolute path, or one that climbs out with `..`, is refused with `ErrnoNotcapable` before anything is opened.
2. **The open itself** (`os.Root`):
   Each shared host directory is opened once as an [`os.Root`](https://pkg.go.dev/os#Root), and every path system call opens, stats, renames, links or removes through it. The root refuses, as it walks the path, any step that leaves the directory, including through a symbolic link; that refusal also reaches the guest as `ErrnoNotcapable`. Nothing is checked first and opened by name afterwards, so a link swapped onto the path while a call runs cannot take the call outside (`TestWasiSymlinkRace`).

What follows from that:

- A symbolic link whose target is an absolute path is never followed, even if the target is inside the shared directory.
- `path_rename` and `path_link` between two different preopened directories return `ErrnoXdev`.
- A descriptor for a subdirectory holds that directory's path in its preopen, not a root of its own. The guest cannot name its parent, but a link the host left there may lead elsewhere in the same preopened directory.
- `path_symlink` refuses a target that, read as a path, would leave the directory, so the guest cannot leave a link for the host's other programs to follow out.
- Setting the times of a symbolic link itself opens the link's directory through the root and names the link relative to that handle. This is implemented on Windows, Linux, macOS, FreeBSD and OpenBSD; on other systems the call fails rather than name the link by a host path.

## The functions

`wasi.Register` registers these 46 functions. The read and write calls and `random_get` work on the guest's memory in place (`Caller.View`), with no copy through a host buffer.

| Subsystem | Functions | Description |
| :--- | :--- | :--- |
| **Process & Lifecycle** | `proc_exit`, `proc_raise`, `sched_yield` | `proc_exit` ends the call with a `*wasi.ExitError`. `sched_yield` yields the goroutine. `proc_raise` is a stub: it returns `ErrnoNosys`. |
| **Arguments & Environment** | `args_get`, `args_sizes_get`, `environ_get`, `environ_sizes_get` | Command-line arguments and environment variable enumeration. |
| **Clocks & Timing** | `clock_res_get`, `clock_time_get` | The realtime clock and the monotonic clock. The process and thread CPU-time clock ids are accepted and answered with the monotonic clock. |
| **Random / Entropy** | `random_get` | Bytes from `Config.RandSource`, which is `crypto/rand` by default. |
| **Descriptor Lifecycle** | `fd_close`, `fd_fdstat_get`, `fd_fdstat_set_flags`, `fd_fdstat_set_rights`, `fd_renumber`, `fd_sync`, `fd_datasync`, `fd_allocate`, `fd_advise` | Descriptor flags, rights, and synchronization. `fd_advise` only checks that the descriptor exists; the advice is ignored. |
| **Descriptor I/O** | `fd_read`, `fd_write`, `fd_pread`, `fd_pwrite`, `fd_seek`, `fd_tell` | Scatter/gather I/O (`ciovec`), I/O at an offset that leaves the cursor alone, and seeking. |
| **File Status** | `fd_filestat_get`, `fd_filestat_set_size`, `fd_filestat_set_times` | Size, type, identity and times of an open descriptor; truncation; setting times. |
| **Directory Operations** | `fd_prestat_get`, `fd_prestat_dir_name`, `fd_readdir` | Preopened directory discovery and directory listing continued by cookie. |
| **Filesystem Path Ops** | `path_open`, `path_filestat_get`, `path_filestat_set_times`, `path_create_directory`, `path_remove_directory`, `path_unlink_file`, `path_rename`, `path_readlink`, `path_symlink`, `path_link` | Rights-checked open, stat, create, delete, rename and link, all inside a preopened directory. |
| **Polling** | `poll_oneoff` | Waits for clocks and for the standard input; see below. |
| **Sockets** | `sock_accept`, `sock_recv`, `sock_send`, `sock_shutdown` | Stubs. Max has no sockets, so no descriptor is one: these return `ErrnoBadf` for a descriptor that is not open and `ErrnoNotsock` for one that is (`sock_shutdown` returns `ErrnoInval` first for an invalid `how`). |

How `poll_oneoff` waits:

- It returns as soon as one subscription is ready, and otherwise waits for the earliest clock, or without limit if there is none. `Instance.Interrupt` ends the wait with `EINTR`.
- The standard input is any `io.Reader`, which cannot say whether a read would wait. The first poll that asks starts reading ahead (`inputStream`): a goroutine reads up to 4096 bytes, and the input is ready when that read returns. The event carries the number of bytes waiting, and the hangup flag at the end of the input. From then on `fd_read` takes from what was read ahead, and a read that waits for more can be interrupted.
- A guest that never polls the standard input reads from the reader directly, and takes exactly what it asks for. Once one has polled, up to 4096 bytes may have left the reader without being read by a guest: they stay with the `Context` for its next read, but a host that reads the same reader itself afterwards does not see them.
- Files, and the writers given for the standard output and error, count as always ready.

What these calls do not do:

- A read from the standard input by a guest that has not polled it waits in the host's reader, and cannot be interrupted.
- Nothing limits how much a guest writes to a directory it may write to, or how large it makes a file there.
- A `Context` shared by instances that run at the same time is only partly guarded: the table of descriptors is locked, the state of each descriptor (its flags, rights and offset) is not.

## Conformance

Max runs the official [**`WebAssembly/wasi-testsuite`**](https://github.com/WebAssembly/wasi-testsuite) in `test/wasitest`. The test binaries are fetched with `go generate ./wasitest` from the `test/` directory, which is a module of its own.

| Test Suite | Tests | Run | Passing |
| :--- | :---: | :---: | :---: |
| **AssemblyScript** | 12 | 12 | **12** |
| **C (`wasi-libc`)** | 14 | 14 | **14** |
| **Rust (`wasm32-wasip1`)** | 46 | 46 | **46** |
| **Total** | 72 | 72 | **72** |

No test is skipped: the `knownSkips` list in `test/wasitest/wasitest_test.go` is empty.

## Implementation notes

### File identity

In `wasi-libc`, `fstatat` and `readdir` check that file descriptors and directory entries reference matching `st_dev` and `st_ino` values:

- **Windows (`stat_windows.go`)**:
  Queries the Win32 API via `syscall.GetFileInformationByHandle` on the underlying file handle:
  `dev = VolumeSerialNumber`, `ino = FileIndexHigh<<32 | FileIndexLow`
  A file that is not open is opened through the root to ask. If the query fails, both values are reported as 1.

- **POSIX / Unix (`stat_unix.go`)**:
  Reads the kernel-assigned `st.Dev` and `st.Ino` from `syscall.Stat_t`.

### Appending

When a file is opened with `O_APPEND` (or `fd_flags` has `FDAppend`), POSIX requires each write to go to the end of the file, while `pwrite` (`fd_pwrite`) must still be able to write at arbitrary offsets without moving the cursor.

Go's `os.File` refuses `WriteAt` on a file opened with `os.O_APPEND`, so Max never passes that flag to the host. It emulates appending in `fdWrite` by seeking to the end of the file before each write, which keeps `file.WriteAt` usable for `fdPwrite`.

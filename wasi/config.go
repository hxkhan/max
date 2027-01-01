package wasi

import (
	"bytes"
	"crypto/rand"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
)

// ModuleName is the canonical WASI Preview 1 module name.
const ModuleName = "wasi_snapshot_preview1"

// Mount describes a preopened directory mounted into the guest filesystem.
type Mount struct {
	GuestPath string
	HostPath  string // Empty if FS is non-nil
	FS        fs.FS  // Non-nil for virtual/embedded io/fs.FS mounts (read-only)
	ReadOnly  bool
}

// Config specifies the runtime environment for a WASI guest.
type Config struct {
	Args           []string
	Env            []string // Entries formatted as "KEY=VALUE"
	Stdin          io.Reader
	Stdout         io.Writer
	Stderr         io.Writer
	Mounts         []Mount
	RandSource     io.Reader
	WallClock      func() time.Time
	MonotonicClock func() int64
	MaxOpenFiles   int // Defaults to 1024 if <= 0
}

var monotonicStart = time.Now()

// DefaultConfig returns a secure sandbox configuration:
// - Empty args and environment
// - Empty stdin (EOF)
// - Discarded stdout and stderr
// - No mounted directories
// - Cryptographic randomness (crypto/rand)
// - Standard host wall and monotonic clocks
func DefaultConfig() Config {
	return Config{
		Args:       nil,
		Env:        nil,
		Stdin:      bytes.NewReader(nil),
		Stdout:     io.Discard,
		Stderr:     io.Discard,
		Mounts:     nil,
		RandSource: rand.Reader,
		WallClock:  time.Now,
		MonotonicClock: func() int64 {
			return time.Since(monotonicStart).Nanoseconds()
		},
		MaxOpenFiles: 1024,
	}
}

// StandardConfig returns a CLI-friendly configuration:
// - os.Stdin, os.Stdout, os.Stderr
// - Cryptographic randomness
// - Standard clocks
func StandardConfig() Config {
	cfg := DefaultConfig()
	cfg.Stdin = os.Stdin
	cfg.Stdout = os.Stdout
	cfg.Stderr = os.Stderr
	return cfg
}

// WithArgs sets the command line arguments visible to the guest.
func (c Config) WithArgs(args ...string) Config {
	c.Args = append([]string(nil), args...)
	return c
}

// WithEnv adds or replaces an environment variable.
func (c Config) WithEnv(key, value string) Config {
	prefix := key + "="
	updated := false
	for i, entry := range c.Env {
		if strings.HasPrefix(entry, prefix) {
			c.Env[i] = prefix + value
			updated = true
			break
		}
	}
	if !updated {
		c.Env = append(c.Env, prefix+value)
	}
	return c
}

// WithHostEnv inherits the host process's environment variables.
func (c Config) WithHostEnv() Config {
	c.Env = os.Environ()
	return c
}

// WithStdin sets the standard input stream.
func (c Config) WithStdin(r io.Reader) Config {
	c.Stdin = r
	return c
}

// WithStdout sets the standard output stream.
func (c Config) WithStdout(w io.Writer) Config {
	c.Stdout = w
	return c
}

// WithStderr sets the standard error stream.
func (c Config) WithStderr(w io.Writer) Config {
	c.Stderr = w
	return c
}

// WithStdio sets stdin, stdout, and stderr in one call.
func (c Config) WithStdio(in io.Reader, out, err io.Writer) Config {
	c.Stdin = in
	c.Stdout = out
	c.Stderr = err
	return c
}

// WithDir mounts a host directory as a read-write preopened directory.
// The guest path is typically "." or an absolute guest path like "/data".
func (c Config) WithDir(guestPath, hostPath string) Config {
	c.Mounts = append(c.Mounts, Mount{
		GuestPath: guestPath,
		HostPath:  hostPath,
		ReadOnly:  false,
	})
	return c
}

// WithReadOnlyDir mounts a host directory as a read-only preopened directory.
func (c Config) WithReadOnlyDir(guestPath, hostPath string) Config {
	c.Mounts = append(c.Mounts, Mount{
		GuestPath: guestPath,
		HostPath:  hostPath,
		ReadOnly:  true,
	})
	return c
}

// WithFS mounts a Go io/fs.FS (e.g. embed.FS or fstest.MapFS) as a read-only preopened directory.
func (c Config) WithFS(guestPath string, fsys fs.FS) Config {
	c.Mounts = append(c.Mounts, Mount{
		GuestPath: guestPath,
		FS:        fsys,
		ReadOnly:  true,
	})
	return c
}

// WithRandSource sets the randomness source used by random_get.
func (c Config) WithRandSource(r io.Reader) Config {
	c.RandSource = r
	return c
}

// WithWallClock sets the real-time clock source.
func (c Config) WithWallClock(fn func() time.Time) Config {
	c.WallClock = fn
	return c
}

// WithMonotonicClock sets the monotonic clock source in nanoseconds.
func (c Config) WithMonotonicClock(fn func() int64) Config {
	c.MonotonicClock = fn
	return c
}

// WithMaxOpenFiles sets the maximum allowed simultaneously open file descriptors.
func (c Config) WithMaxOpenFiles(max int) Config {
	c.MaxOpenFiles = max
	return c
}

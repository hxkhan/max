package platform

import (
	"errors"
)

var (
	// ErrZeroSize is returned when attempting to allocate zero or negative code memory bytes.
	ErrZeroSize = errors.New("platform: allocation size must be positive")

	// ErrUnsupported is returned where compiled code cannot run: on any CPU but amd64
	// and, under Linux, macOS or Windows, arm64, and where executable memory cannot be
	// allocated. Package rt exports it as ErrUnsupportedPlatform.
	ErrUnsupported = errors.New("compiled code runs only on amd64 under Linux, Windows, macOS or a BSD, and on arm64 under Linux, macOS or Windows")
)

// AllocCode allocates a writable memory region suitable for storing machine code.
//
// Modern security models (W^X / Write XOR Execute) require that code memory is never
// simultaneously writable and executable. Therefore, the memory is initially allocated
// as read-write (RW). Callers must invoke MakeExecutable once code emission,
// internal fixups, and inter-function relocations are completed.
func AllocCode(size int) ([]byte, error) {
	if size <= 0 {
		return nil, ErrZeroSize
	}
	code, err := allocCode(size)
	if err == nil {
		registerJIT(code)
	}
	return code, err
}

// MakeExecutable transitions a code memory region from writable to read-executable (RX).
func MakeExecutable(code []byte) error {
	if len(code) == 0 {
		return nil
	}
	if err := makeExecutable(code); err != nil {
		return err
	}
	codeWritten(code)
	return nil
}

// FreeCode releases an executable code memory region previously allocated by AllocCode.
func FreeCode(code []byte) error {
	if len(code) == 0 {
		return nil
	}
	unregisterJIT(code)
	return freeCode(code)
}

package rt

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync/atomic"

	"github.com/hxkhan/max/internal/vm"
)

var (
	// ErrOutOfBounds is returned, as is, by a read or write that would reach past the end
	// of linear memory: the accessors allocate nothing, so a host may probe freely (see
	// Clamp for reading up to the end).
	ErrOutOfBounds = errors.New("wasm linear memory access out of bounds")
)

// Memory wraps WebAssembly linear memory with safe, bounds-checked, little-endian typed accessors.
type Memory struct {
	raw *vm.Memory

	// refs counts the instances holding a memory made for an instance: the one it was
	// made for and those that imported it. The last to close releases it (see
	// Instance.Close). It is 0 for a memory made by the host, which is never released
	// this way.
	refs atomic.Int32
}

// retain adds an instance to those holding the memory, unless it is the host's.
func (m *Memory) retain() {
	for {
		r := m.refs.Load()
		if r == 0 || m.refs.CompareAndSwap(r, r+1) {
			return
		}
	}
}

// release drops an instance's hold on the memory, and releases it with the last one.
func (m *Memory) release() {
	for {
		r := m.refs.Load()
		if r == 0 {
			return
		}
		if m.refs.CompareAndSwap(r, r-1) {
			if r == 1 {
				m.raw.Release()
			}
			return
		}
	}
}

// NewMemory allocates a new linear memory with initial min pages and optional max pages.
// Where guard pages are available it has guard regions, so modules compiled with guard
// pages can import it.
func NewMemory(min, max uint32) *Memory {
	if GuardPagesAvailable() {
		if raw, err := vm.NewGuardedMemory(min, max); err == nil {
			return &Memory{raw: raw}
		}
	}
	return &Memory{raw: vm.NewMemory(min, max)}
}

// newInstanceMemory allocates a memory for an instance of a module compiled with or
// without guard pages.
func newInstanceMemory(min, max uint32, guarded bool) (*Memory, error) {
	if !guarded {
		m := NewMemory(min, max)
		m.refs.Store(1)
		return m, nil
	}
	raw, err := vm.NewGuardedMemory(min, max)
	if err != nil {
		return nil, err
	}
	m := &Memory{raw: raw}
	m.refs.Store(1)
	return m, nil
}

// wrapMemory wraps an existing *vm.Memory.
func wrapMemory(raw *vm.Memory) *Memory {
	if raw == nil {
		return nil
	}
	return &Memory{raw: raw}
}

// Bytes returns linear memory as a byte slice, without copying. Grow may move the
// memory, after which slices returned earlier are stale. A large memory lives outside the Go heap and is released once the Memory is
// unreachable, so the slice must not be used after that.
func (m *Memory) Bytes() []byte {
	return m.raw.Data
}

// Size returns the current size of linear memory in 64 KiB pages.
func (m *Memory) Size() uint32 {
	return m.raw.Size()
}

// Min returns the minimum (initial) size of linear memory in 64 KiB pages.
func (m *Memory) Min() uint32 {
	return m.raw.Min
}

// Max returns the maximum size of linear memory in 64 KiB pages (0 if unbounded).
func (m *Memory) Max() uint32 {
	return m.raw.Max
}

// DataSize returns the length of linear memory in bytes.
func (m *Memory) DataSize() int {
	return len(m.raw.Data)
}

// Grow increases the memory size by delta pages (64 KiB each).
// Returns the previous page count, or -1 with an error if growth fails.
func (m *Memory) Grow(pages uint32) (int32, error) {
	prev := m.raw.Grow(pages)
	if prev < 0 {
		return -1, fmt.Errorf("failed to grow linear memory by %d pages (current: %d, max: %d)", pages, m.Size(), m.raw.Max)
	}
	return prev, nil
}

// Pin gives the memory an address it keeps for as long as it lives, and reports
// whether it has one. A small memory starts on the Go heap and is copied elsewhere
// when it grows; Pin moves it now, once, so that growing never moves it again. Slices
// from Bytes and View taken before the call are stale after it. Pin fails where the
// platform cannot reserve address space, and on a memory of no pages.
//
// Call it before giving the address of linear memory to anything that keeps it, such
// as a file mapping placed inside the memory.
func (m *Memory) Pin() bool {
	return m.raw != nil && m.raw.Pin()
}

// Reset restores linear memory back to its initial Min pages and clears all contents.
func (m *Memory) Reset() {
	if m.raw != nil {
		m.raw.Reset()
	}
}

// ReadUint8 reads a byte at the specified byte offset.
func (m *Memory) ReadUint8(offset uint32) (uint8, error) {
	if int(offset)+1 > len(m.raw.Data) {
		return 0, ErrOutOfBounds
	}
	return m.raw.Data[offset], nil
}

// WriteUint8 writes a byte at the specified byte offset.
func (m *Memory) WriteUint8(offset uint32, val uint8) error {
	if int(offset)+1 > len(m.raw.Data) {
		return ErrOutOfBounds
	}
	m.raw.Data[offset] = val
	return nil
}

// ReadUint16 reads a little-endian uint16 at the specified byte offset.
func (m *Memory) ReadUint16(offset uint32) (uint16, error) {
	if int(offset)+2 > len(m.raw.Data) {
		return 0, ErrOutOfBounds
	}
	return binary.LittleEndian.Uint16(m.raw.Data[offset:]), nil
}

// WriteUint16 writes a little-endian uint16 at the specified byte offset.
func (m *Memory) WriteUint16(offset uint32, val uint16) error {
	if int(offset)+2 > len(m.raw.Data) {
		return ErrOutOfBounds
	}
	binary.LittleEndian.PutUint16(m.raw.Data[offset:], val)
	return nil
}

// ReadUint32 reads a little-endian uint32 at the specified byte offset.
func (m *Memory) ReadUint32(offset uint32) (uint32, error) {
	if int(offset)+4 > len(m.raw.Data) {
		return 0, ErrOutOfBounds
	}
	return binary.LittleEndian.Uint32(m.raw.Data[offset:]), nil
}

// WriteUint32 writes a little-endian uint32 at the specified byte offset.
func (m *Memory) WriteUint32(offset uint32, val uint32) error {
	if int(offset)+4 > len(m.raw.Data) {
		return ErrOutOfBounds
	}
	binary.LittleEndian.PutUint32(m.raw.Data[offset:], val)
	return nil
}

// ReadUint64 reads a little-endian uint64 at the specified byte offset.
func (m *Memory) ReadUint64(offset uint32) (uint64, error) {
	if int(offset)+8 > len(m.raw.Data) {
		return 0, ErrOutOfBounds
	}
	return binary.LittleEndian.Uint64(m.raw.Data[offset:]), nil
}

// WriteUint64 writes a little-endian uint64 at the specified byte offset.
func (m *Memory) WriteUint64(offset uint32, val uint64) error {
	if int(offset)+8 > len(m.raw.Data) {
		return ErrOutOfBounds
	}
	binary.LittleEndian.PutUint64(m.raw.Data[offset:], val)
	return nil
}

// ReadFloat32 reads a little-endian IEEE 754 float32 at the specified byte offset.
func (m *Memory) ReadFloat32(offset uint32) (float32, error) {
	u, err := m.ReadUint32(offset)
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(u), nil
}

// WriteFloat32 writes a little-endian IEEE 754 float32 at the specified byte offset.
func (m *Memory) WriteFloat32(offset uint32, val float32) error {
	return m.WriteUint32(offset, math.Float32bits(val))
}

// ReadFloat64 reads a little-endian IEEE 754 float64 at the specified byte offset.
func (m *Memory) ReadFloat64(offset uint32) (float64, error) {
	u, err := m.ReadUint64(offset)
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(u), nil
}

// WriteFloat64 writes a little-endian IEEE 754 float64 at the specified byte offset.
func (m *Memory) WriteFloat64(offset uint32, val float64) error {
	return m.WriteUint64(offset, math.Float64bits(val))
}

// ReadString reads a UTF-8 string of length bytes from linear memory starting at offset.
func (m *Memory) ReadString(offset, length uint32) (string, error) {
	view, err := m.View(offset, length)
	if err != nil {
		return "", err
	}
	return string(view), nil
}

// WriteString writes a string to linear memory starting at offset.
func (m *Memory) WriteString(offset uint32, s string) error {
	return m.Write(offset, []byte(s))
}

// Read copies length bytes from linear memory starting at offset.
func (m *Memory) Read(offset uint32, length uint32) ([]byte, error) {
	end := uint64(offset) + uint64(length)
	if end > uint64(len(m.raw.Data)) {
		return nil, ErrOutOfBounds
	}
	res := make([]byte, length)
	copy(res, m.raw.Data[offset:end])
	return res, nil
}

// View returns a zero-copy subslice into linear memory for the given offset and length.
// Warning: mutating this slice modifies linear memory directly. Growing memory may invalidate this slice.
func (m *Memory) View(offset uint32, length uint32) ([]byte, error) {
	end := uint64(offset) + uint64(length)
	if end > uint64(len(m.raw.Data)) {
		return nil, ErrOutOfBounds
	}
	return m.raw.Data[offset:end:end], nil
}

// Clamp returns the bytes from offset up to length of them, fewer where memory ends
// first, and none at or past its end: a view, as View returns (see its warnings), for a
// host that wants up to length bytes, such as a C string of unknown length.
func (m *Memory) Clamp(offset, length uint32) []byte {
	data := m.raw.Data
	if uint64(offset) >= uint64(len(data)) {
		return nil
	}
	end := min(uint64(offset)+uint64(length), uint64(len(data)))
	return data[offset:end:end]
}

// Write copies data into linear memory starting at offset.
func (m *Memory) Write(offset uint32, data []byte) error {
	end := uint64(offset) + uint64(len(data))
	if end > uint64(len(m.raw.Data)) {
		return ErrOutOfBounds
	}
	copy(m.raw.Data[offset:end], data)
	return nil
}

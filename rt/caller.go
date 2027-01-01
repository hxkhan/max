package rt

import (
	"fmt"
	"time"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/vm"
)

// Caller gives a host function access to the instance that called it and to that
// instance's linear memory.
type Caller struct {
	env vm.Env
}

// Instance returns the calling Instance, or nil if not available.
func (c *Caller) Instance() *Instance {
	if inst, ok := c.env.UserData.(*Instance); ok {
		return inst
	}
	return nil
}

// Data returns user-defined context or state attached to the calling Instance, or nil if not set.
func (c *Caller) Data() any {
	if inst := c.Instance(); inst != nil {
		return inst.userData
	}
	return nil
}

// SetData updates the user-defined context or state attached to the calling Instance.
func (c *Caller) SetData(data any) {
	if inst := c.Instance(); inst != nil {
		inst.userData = data
	}
}

// Memory returns the primary linear memory of the calling WebAssembly instance, or nil if none is bound.
func (c *Caller) Memory() *Memory {
	if inst := c.Instance(); inst != nil && inst.mem != nil {
		return inst.mem
	}
	return wrapMemory(c.env.Memory)
}

// Trap terminates WebAssembly execution immediately and returns err to the caller of Func.Call.
func (c *Caller) Trap(err error) {
	if err != nil {
		c.env.HostErr = err
		c.env.SetTrap(abi.TrapCodeHostCall)
	}
}

// Sleep waits for d, or until the instance is interrupted (Instance.Interrupt), which
// it reports. A host function that waits should wait here: time.Sleep cannot be
// interrupted, and the guest may choose how long. The interrupt is not consumed, so
// the call still fails with TrapCodeInterrupted once the host function returns.
func (c *Caller) Sleep(d time.Duration) (interrupted bool) {
	return c.env.Sleep(d)
}

// Wait waits until ready receives or is closed, d passes (it does not if d is
// negative), or the instance is interrupted, which it reports. It is Sleep for a host
// function that waits for something to happen: input to arrive, say.
func (c *Caller) Wait(d time.Duration, ready <-chan struct{}) (interrupted bool) {
	return c.env.Wait(d, ready)
}

func (c *Caller) memOrErr() (*Memory, error) {
	m := c.Memory()
	if m == nil {
		return nil, fmt.Errorf("caller has no linear memory")
	}
	return m, nil
}

// View returns a zero-copy direct slice view into linear memory starting at offset for length bytes.
func (c *Caller) View(offset, length uint32) ([]byte, error) {
	m, err := c.memOrErr()
	if err != nil {
		return nil, err
	}
	return m.View(offset, length)
}

// Read reads length bytes from linear memory starting at offset into a newly allocated slice.
func (c *Caller) Read(offset, length uint32) ([]byte, error) {
	m, err := c.memOrErr()
	if err != nil {
		return nil, err
	}
	return m.Read(offset, length)
}

// Write writes b into linear memory starting at offset.
func (c *Caller) Write(offset uint32, b []byte) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.Write(offset, b)
}

// ReadUint8 reads a byte from linear memory at offset.
func (c *Caller) ReadUint8(offset uint32) (uint8, error) {
	m, err := c.memOrErr()
	if err != nil {
		return 0, err
	}
	return m.ReadUint8(offset)
}

// WriteUint8 writes a byte to linear memory at offset.
func (c *Caller) WriteUint8(offset uint32, val uint8) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.WriteUint8(offset, val)
}

// ReadUint16 reads a little-endian uint16 from linear memory at offset.
func (c *Caller) ReadUint16(offset uint32) (uint16, error) {
	m, err := c.memOrErr()
	if err != nil {
		return 0, err
	}
	return m.ReadUint16(offset)
}

// WriteUint16 writes a little-endian uint16 to linear memory at offset.
func (c *Caller) WriteUint16(offset uint32, val uint16) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.WriteUint16(offset, val)
}

// ReadUint32 reads a little-endian uint32 from linear memory at offset.
func (c *Caller) ReadUint32(offset uint32) (uint32, error) {
	m, err := c.memOrErr()
	if err != nil {
		return 0, err
	}
	return m.ReadUint32(offset)
}

// WriteUint32 writes a little-endian uint32 to linear memory at offset.
func (c *Caller) WriteUint32(offset uint32, val uint32) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.WriteUint32(offset, val)
}

// ReadUint64 reads a little-endian uint64 from linear memory at offset.
func (c *Caller) ReadUint64(offset uint32) (uint64, error) {
	m, err := c.memOrErr()
	if err != nil {
		return 0, err
	}
	return m.ReadUint64(offset)
}

// WriteUint64 writes a little-endian uint64 to linear memory at offset.
func (c *Caller) WriteUint64(offset uint32, val uint64) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.WriteUint64(offset, val)
}

// ReadFloat32 reads a little-endian IEEE 754 float32 from linear memory at offset.
func (c *Caller) ReadFloat32(offset uint32) (float32, error) {
	m, err := c.memOrErr()
	if err != nil {
		return 0, err
	}
	return m.ReadFloat32(offset)
}

// WriteFloat32 writes a little-endian IEEE 754 float32 to linear memory at offset.
func (c *Caller) WriteFloat32(offset uint32, val float32) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.WriteFloat32(offset, val)
}

// ReadFloat64 reads a little-endian IEEE 754 float64 from linear memory at offset.
func (c *Caller) ReadFloat64(offset uint32) (float64, error) {
	m, err := c.memOrErr()
	if err != nil {
		return 0, err
	}
	return m.ReadFloat64(offset)
}

// WriteFloat64 writes a little-endian IEEE 754 float64 to linear memory at offset.
func (c *Caller) WriteFloat64(offset uint32, val float64) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.WriteFloat64(offset, val)
}

// ReadString reads a UTF-8 string of length bytes from linear memory starting at offset.
func (c *Caller) ReadString(offset, length uint32) (string, error) {
	m, err := c.memOrErr()
	if err != nil {
		return "", err
	}
	return m.ReadString(offset, length)
}

// WriteString writes a string to linear memory starting at offset.
func (c *Caller) WriteString(offset uint32, s string) error {
	m, err := c.memOrErr()
	if err != nil {
		return err
	}
	return m.WriteString(offset, s)
}

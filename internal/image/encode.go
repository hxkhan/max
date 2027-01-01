package image

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"runtime"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/wasm"
)

// The encoded image is a fixed header and a payload:
//
//	offset size
//	0      8    magic "MAXIMAGE"
//	8      4    format version (Version)
//	12     1    architecture: 1 for amd64, 2 for arm64
//	13     1    flags: bit 0 set for code compiled with guard pages
//	14     2    zero
//	16     8    the Max ABI the code was compiled for (abi.Hash)
//	24     4    the CPU features the code uses (abi.CPUFeatures)
//	28     4    CRC-32C of the rest: the header without this field, and the payload
//	32     8    the payload's length
//	40          payload
//
// The payload holds Module's fields in declaration order, from Name to Patches. Integers
// are varints (signed ones zigzag-encoded), byte strings and lists are a length and then
// their contents, and an optional index is a presence byte and then the index. The
// encoding is deterministic: the same image always gives the same bytes.

// Version is the version of the encoding. It changes whenever the encoding does.
const Version = 2

const (
	magic      = "MAXIMAGE"
	headerSize = 40
	archAMD64  = 1
	archARM64  = 2

	flagGuardPages = 1 << 0
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// Encode returns the binary encoding of m.
func Encode(m *Module) []byte {
	var e encoder
	e.str(m.Name)
	e.uint(len(m.Types))
	for _, t := range m.Types {
		e.funcType(t)
	}
	e.uint(len(m.Imports))
	for _, imp := range m.Imports {
		e.str(imp.Module)
		e.str(imp.Name)
		e.byte(imp.Desc.Kind)
		e.uint32(imp.Desc.TypeIndex)
		e.table(imp.Desc.Table)
		e.memory(imp.Desc.Memory)
		e.global(imp.Desc.Global)
	}
	e.uint(len(m.Exports))
	for _, exp := range m.Exports {
		e.str(exp.Name)
		e.byte(exp.Kind)
		e.uint32(exp.Index)
	}
	e.uint(len(m.Memories))
	for _, mem := range m.Memories {
		e.memory(mem)
	}
	e.uint(len(m.Globals))
	for _, g := range m.Globals {
		e.global(g)
	}
	e.uint(len(m.Tables))
	for _, t := range m.Tables {
		e.table(t)
	}
	e.uint(len(m.Data))
	for _, d := range m.Data {
		e.uint32(d.MemIndex)
		e.int(int64(d.Offset))
		e.index(d.OffsetGlobal)
		e.bytes(d.Data)
		e.bool(d.Passive)
	}
	e.uint(len(m.Elements))
	for _, el := range m.Elements {
		e.uint32(el.TableIndex)
		e.int(int64(el.Offset))
		e.index(el.OffsetGlobal)
		e.byte(byte(el.Mode))
		e.byte(byte(el.ElemType))
		e.uint(len(el.Elements))
		for _, f := range el.Elements {
			e.uint32(f)
		}
	}
	e.index(m.Start)
	e.uint(len(m.Funcs))
	for _, f := range m.Funcs {
		e.str(f.Name)
		e.uint32(f.Type)
		e.uint(f.FrameSlots)
		e.uint(f.BackendSlots)
		e.int(int64(f.Offset))
		e.int(int64(f.Size))
	}
	e.bytes(m.Code)
	e.uint(len(m.Fixups))
	for _, f := range m.Fixups {
		e.int(int64(f.Offset))
		e.int(int64(f.Target))
	}
	e.uint(len(m.Patches))
	for _, p := range m.Patches {
		e.int(int64(p.Offset))
		e.byte(byte(p.Kind))
		e.uint32(p.Index)
	}

	out := make([]byte, headerSize, headerSize+len(e.b))
	copy(out, magic)
	binary.LittleEndian.PutUint32(out[8:], Version)
	out[12] = archByte(m.Arch)
	if m.GuardPages {
		out[13] |= flagGuardPages
	}
	binary.LittleEndian.PutUint64(out[16:], abi.Hash)
	binary.LittleEndian.PutUint32(out[24:], uint32(m.CPUFeatures))
	binary.LittleEndian.PutUint64(out[32:], uint64(len(e.b)))
	out = append(out, e.b...)
	binary.LittleEndian.PutUint32(out[28:], checksum(out))
	return out
}

// checksum returns the CRC-32C of an encoded image, but for the checksum's own field.
func checksum(data []byte) uint32 {
	return crc32.Update(crc32.Checksum(data[:28], castagnoli), castagnoli, data[32:])
}

// Decode decodes an image that Encode encoded, checking that this build of Max can run
// it: the format version, the architecture and the ABI must be this build's. Whether the
// CPU and the process can run the code (its CPU features and guard pages) is the
// loader's to check. The image shares data's bytes, which must not change while it is
// in use.
func Decode(data []byte) (*Module, error) {
	if len(data) < headerSize || string(data[:8]) != magic {
		return nil, errors.New("image: not a Max module image")
	}
	if v := binary.LittleEndian.Uint32(data[8:]); v != Version {
		return nil, fmt.Errorf("image: format version %d, but this build of Max reads version %d; compile the module again", v, Version)
	}
	if data[12] != archByte(runtime.GOARCH) {
		return nil, fmt.Errorf("image: compiled for architecture %d, which this process (%s) cannot run", data[12], runtime.GOARCH)
	}
	if data[13]&^flagGuardPages != 0 || data[14] != 0 || data[15] != 0 {
		return nil, errors.New("image: unknown flags in header")
	}
	if h := binary.LittleEndian.Uint64(data[16:]); h != abi.Hash {
		return nil, fmt.Errorf("image: compiled by a different build of Max (ABI %016x, this build's is %016x); compile the module again", h, abi.Hash)
	}
	payload := data[headerSize:]
	if n := binary.LittleEndian.Uint64(data[32:]); n != uint64(len(payload)) {
		return nil, fmt.Errorf("image: payload is %d bytes, the header says %d: truncated or corrupt", len(payload), n)
	}
	if checksum(data) != binary.LittleEndian.Uint32(data[28:]) {
		return nil, errors.New("image: checksum mismatch: corrupt")
	}

	m := &Module{
		Arch:        runtime.GOARCH,
		GuardPages:  data[13]&flagGuardPages != 0,
		CPUFeatures: abi.CPUFeatures(binary.LittleEndian.Uint32(data[24:])),
	}
	d := decoder{b: payload}
	m.Name = d.str()
	m.Types = make([]wasm.FuncType, d.count())
	for i := range m.Types {
		m.Types[i] = d.funcType()
	}
	m.Imports = make([]wasm.Import, d.count())
	for i := range m.Imports {
		imp := &m.Imports[i]
		imp.Module = d.str()
		imp.Name = d.str()
		imp.Desc.Kind = d.byte()
		imp.Desc.TypeIndex = d.uint32()
		imp.Desc.Table = d.table()
		imp.Desc.Memory = d.memory()
		imp.Desc.Global = d.global()
	}
	m.Exports = make([]wasm.Export, d.count())
	for i := range m.Exports {
		m.Exports[i] = wasm.Export{Name: d.str(), Kind: d.byte(), Index: d.uint32()}
	}
	m.Memories = make([]wasm.MemoryType, d.count())
	for i := range m.Memories {
		m.Memories[i] = d.memory()
	}
	m.Globals = make([]wasm.GlobalType, d.count())
	for i := range m.Globals {
		m.Globals[i] = d.global()
	}
	m.Tables = make([]wasm.TableType, d.count())
	for i := range m.Tables {
		m.Tables[i] = d.table()
	}
	m.Data = make([]wasm.DataSegment, d.count())
	for i := range m.Data {
		m.Data[i] = wasm.DataSegment{MemIndex: d.uint32(), Offset: d.int32(), OffsetGlobal: d.index(), Data: d.bytes(), Passive: d.bool()}
	}
	m.Elements = make([]wasm.ElementSegment, d.count())
	for i := range m.Elements {
		el := &m.Elements[i]
		el.TableIndex = d.uint32()
		el.Offset = d.int32()
		el.OffsetGlobal = d.index()
		el.Mode = wasm.ElemMode(d.byte())
		el.ElemType = wasm.ValType(d.byte())
		el.Elements = make([]uint32, d.count())
		for j := range el.Elements {
			el.Elements[j] = d.uint32()
		}
	}
	m.Start = d.index()
	m.Funcs = make([]Func, d.count())
	for i := range m.Funcs {
		m.Funcs[i] = Func{Name: d.str(), Type: d.uint32(), FrameSlots: d.int(), BackendSlots: d.int(), Offset: d.int32(), Size: d.int32()}
	}
	m.Code = d.bytes()
	m.Fixups = make([]Fixup, d.count())
	for i := range m.Fixups {
		m.Fixups[i] = Fixup{Offset: d.int32(), Target: d.int32()}
	}
	m.Patches = make([]Patch, d.count())
	for i := range m.Patches {
		m.Patches[i] = Patch{Offset: d.int32(), Kind: PatchKind(d.byte()), Index: d.uint32()}
	}
	if d.err == nil && len(d.b) != 0 {
		d.err = fmt.Errorf("%d bytes left over", len(d.b))
	}
	if d.err != nil {
		return nil, fmt.Errorf("image: corrupt: %w", d.err)
	}
	if err := m.check(); err != nil {
		return nil, fmt.Errorf("image: corrupt: %w", err)
	}
	return m, nil
}

// check checks that m's code layout is consistent: everything that placement writes or
// that calls jump to lies within the code. The rest of the description is checked when
// the module is instantiated, as a decoded module's is.
func (m *Module) check() error {
	size := int64(len(m.Code))
	in := func(off, n int64) bool { return off >= 0 && n >= 0 && off+n <= size }
	for i, f := range m.Funcs {
		if int(f.Type) >= len(m.Types) {
			return fmt.Errorf("function %d has type %d of %d", i, f.Type, len(m.Types))
		}
		if f.Size > 0 && !in(int64(f.Offset), int64(f.Size)) || f.Size < 0 {
			return fmt.Errorf("function %d's code [%d, +%d) is outside the module's %d bytes", i, f.Offset, f.Size, size)
		}
	}
	for _, f := range m.Fixups {
		if !in(int64(f.Offset), 8) || !in(int64(f.Target), 0) {
			return fmt.Errorf("fixup %+v is outside the module's %d bytes of code", f, size)
		}
	}
	for _, p := range m.Patches {
		if !in(int64(p.Offset), 4) {
			return fmt.Errorf("patch %+v is outside the module's %d bytes of code", p, size)
		}
	}
	return nil
}

type encoder struct{ b []byte }

func (e *encoder) byte(v byte)     { e.b = append(e.b, v) }
func (e *encoder) uint(v int)      { e.b = binary.AppendUvarint(e.b, uint64(v)) }
func (e *encoder) uint32(v uint32) { e.b = binary.AppendUvarint(e.b, uint64(v)) }
func (e *encoder) int(v int64)     { e.b = binary.AppendVarint(e.b, v) }
func (e *encoder) str(s string)    { e.uint(len(s)); e.b = append(e.b, s...) }
func (e *encoder) bytes(b []byte)  { e.uint(len(b)); e.b = append(e.b, b...) }

func (e *encoder) bool(v bool) {
	if v {
		e.byte(1)
	} else {
		e.byte(0)
	}
}

func (e *encoder) index(p *uint32) {
	if p == nil {
		e.byte(0)
		return
	}
	e.byte(1)
	e.uint32(*p)
}

func (e *encoder) valTypes(ts []wasm.ValType) {
	e.uint(len(ts))
	for _, t := range ts {
		e.byte(byte(t))
	}
}

func (e *encoder) funcType(t wasm.FuncType) { e.valTypes(t.Params); e.valTypes(t.Results) }
func (e *encoder) memory(t wasm.MemoryType) { e.uint32(t.Min); e.uint32(t.Max) }
func (e *encoder) table(t wasm.TableType)   { e.byte(t.ElemType); e.uint32(t.Min); e.uint32(t.Max) }
func (e *encoder) global(g wasm.GlobalType) {
	e.byte(byte(g.Type))
	e.bool(g.Mutable)
	e.b = binary.LittleEndian.AppendUint64(e.b, g.Init)
	e.index(g.InitGlobal)
	e.index(g.InitFunc)
	e.b = append(e.b, g.InitV128[:]...)
}

// decoder reads what encoder wrote. After the first error every read returns zero, and
// err says what went wrong; no read allocates more than the bytes left could hold.
type decoder struct {
	b   []byte
	err error
}

func (d *decoder) fail(what string) {
	if d.err == nil {
		d.err = fmt.Errorf("bad %s", what)
	}
	d.b = nil
}

func (d *decoder) byte() byte {
	if len(d.b) == 0 {
		d.fail("byte")
		return 0
	}
	v := d.b[0]
	d.b = d.b[1:]
	return v
}

func (d *decoder) uvarint(max uint64, what string) uint64 {
	v, n := binary.Uvarint(d.b)
	if n <= 0 || v > max {
		d.fail(what)
		return 0
	}
	d.b = d.b[n:]
	return v
}

func (d *decoder) varint(min, max int64, what string) int64 {
	v, n := binary.Varint(d.b)
	if n <= 0 || v < min || v > max {
		d.fail(what)
		return 0
	}
	d.b = d.b[n:]
	return v
}

func (d *decoder) uint32() uint32 { return uint32(d.uvarint(1<<32-1, "u32")) }
func (d *decoder) int32() int32   { return int32(d.varint(-1<<31, 1<<31-1, "i32")) }
func (d *decoder) int() int       { return int(d.uvarint(1<<31-1, "count")) }

// count reads a list's length, which cannot exceed the bytes left: every element takes
// at least one.
func (d *decoder) count() int { return int(d.uvarint(uint64(len(d.b)), "length")) }

func (d *decoder) bytes() []byte {
	n := d.count()
	v := d.b[:n:n]
	d.b = d.b[n:]
	return v
}

func (d *decoder) str() string { return string(d.bytes()) }

func (d *decoder) bool() bool {
	switch d.byte() {
	case 0:
		return false
	case 1:
		return true
	}
	d.fail("bool")
	return false
}

func (d *decoder) index() *uint32 {
	if !d.bool() {
		return nil
	}
	v := d.uint32()
	return &v
}

func (d *decoder) valTypes() []wasm.ValType {
	n := d.count()
	if n == 0 {
		return nil
	}
	ts := make([]wasm.ValType, n)
	for i := range ts {
		ts[i] = wasm.ValType(d.byte())
	}
	return ts
}

func (d *decoder) funcType() wasm.FuncType {
	return wasm.FuncType{Params: d.valTypes(), Results: d.valTypes()}
}

func (d *decoder) memory() wasm.MemoryType {
	return wasm.MemoryType{Min: d.uint32(), Max: d.uint32()}
}

func (d *decoder) table() wasm.TableType {
	return wasm.TableType{ElemType: d.byte(), Min: d.uint32(), Max: d.uint32()}
}

func (d *decoder) global() wasm.GlobalType {
	g := wasm.GlobalType{Type: wasm.ValType(d.byte()), Mutable: d.bool()}
	if len(d.b) < 8 {
		d.fail("global")
		return g
	}
	g.Init = binary.LittleEndian.Uint64(d.b)
	d.b = d.b[8:]
	g.InitGlobal = d.index()
	g.InitFunc = d.index()
	if len(d.b) < 16 {
		d.fail("global")
		return g
	}
	copy(g.InitV128[:], d.b)
	d.b = d.b[16:]
	return g
}

// archByte returns the header's byte for the architecture with the given GOARCH name
// (see Module.Arch), or 0 for one no image is for.
func archByte(goarch string) byte {
	switch goarch {
	case "", "amd64":
		return archAMD64
	case "arm64":
		return archARM64
	}
	return 0
}

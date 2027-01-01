// Package image defines the module image: a compiled module as the runtime needs it to
// place its code and instantiate it, with nothing of the decoder's code, the IR or the
// compiler. The compile side builds images (see package imagebuild); the runtime places
// their code with Place.
package image

import (
	"encoding/binary"
	"fmt"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/wasm"
)

// Module is a compiled module. Its module description uses the decoder's plain data
// types, and may share their slices with the module it was built from.
type Module struct {
	Name     string
	Types    []wasm.FuncType
	Imports  []wasm.Import
	Exports  []wasm.Export
	Memories []wasm.MemoryType
	Globals  []wasm.GlobalType
	Tables   []wasm.TableType
	Data     []wasm.DataSegment
	Elements []wasm.ElementSegment
	Start    *uint32 // the start function's index, if the module has one

	// Funcs describes every function, the imported ones (whose code is a host call)
	// first, as in the module's function index space.
	Funcs []Func

	// Arch is the architecture the code is for, by its GOARCH name. Empty means amd64.
	Arch string

	// GuardPages says the code has no bounds checks the guard regions make unnecessary,
	// so it must only run on guarded memories and stacks.
	GuardPages bool

	// CPUFeatures are the instruction set extensions the code uses, which the CPU that
	// runs it must have.
	CPUFeatures abi.CPUFeatures

	// Code is the module's code as laid out before placement: every function at its
	// offset, calls within the module resolved, and the values placement writes left as
	// recorded by Fixups and Patches.
	Code    []byte
	Fixups  []Fixup
	Patches []Patch
}

// Func describes one function of a module.
type Func struct {
	Name string
	Type uint32 // its signature, an index into Module.Types

	// FrameSlots is the IR's frame, and BackendSlots the callee-saved save area the
	// backend appends to it, in 16-byte slots.
	FrameSlots   int
	BackendSlots int

	// Offset and Size locate the function's code in Module.Code.
	Offset int32
	Size   int32
}

// Fixup is an 8-byte slot at Offset in a module's code that holds the absolute address
// of the code at Target once placed: a jump table entry.
type Fixup struct {
	Offset int32
	Target int32
}

// PatchKind is a kind of value that code refers to but whose number belongs to the
// runtime the code is placed in, not to the module.
type PatchKind uint8

const (
	// PatchHostFunc is the runtime's ID of a host function; the index is the imported
	// function's index in the module.
	PatchHostFunc PatchKind = iota + 1
	// PatchFuncType is the runtime's canonical ID of a function signature, which
	// call_indirect compares with a table entry's, so that a table can hold functions of
	// different modules; the index is the module's type index.
	PatchFuncType
)

// Patch is a 32-bit immediate at Offset in a module's code whose value is the runtime's
// number for the module's Index of Kind. Until it is patched, the immediate holds Index.
type Patch struct {
	Offset int32
	Kind   PatchKind
	Index  uint32
}

// Place copies code into newly allocated code memory and writes into it the address of
// every fixup's target and, from resolve, the runtime's number for every patch. The
// memory stays writable: make it executable with platform.MakeExecutable once
// everything else that writes to it is done.
func Place(code []byte, fixups []Fixup, patches []Patch, resolve func(PatchKind, uint32) (uint32, error)) ([]byte, error) {
	arena, err := platform.AllocCode(len(code))
	if err != nil {
		return nil, fmt.Errorf("alloc code arena (%d bytes): %w", len(code), err)
	}
	copy(arena, code)
	base := uintptr(unsafe.Pointer(&arena[0]))
	for _, f := range fixups {
		binary.LittleEndian.PutUint64(arena[f.Offset:], uint64(base+uintptr(f.Target)))
	}
	for _, p := range patches {
		v, err := resolve(p.Kind, p.Index)
		if err != nil {
			_ = platform.FreeCode(arena)
			return nil, err
		}
		binary.LittleEndian.PutUint32(arena[p.Offset:], v)
	}
	return arena, nil
}

package ir

import (
	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/image"
)

// Patches and fixups are defined by the image format, which the runtime places code from
// (see image.Patch and image.Fixup).
type (
	PatchKind = image.PatchKind
	Patch     = image.Patch
)

const (
	PatchHostFunc = image.PatchHostFunc
	PatchFuncType = image.PatchFuncType
)

// Layout is a module's code as laid out before placement: every function at its offset,
// calls within the module resolved, and the values placement writes recorded (see
// image.Place). The compiler keeps it when Options.KeepLayout or LayoutOnly is set.
type Layout struct {
	Code    []byte
	Fixups  []image.Fixup
	Patches []image.Patch

	// Arch is the architecture the code is for, by its GOARCH name.
	Arch string

	// FuncOffsets gives each function's offset in Code, by function index; -1 for a
	// function without code. FuncSizes gives the size of each one's code.
	FuncOffsets []int32
	FuncSizes   []int32

	// Features are the instruction set extensions the code uses.
	Features abi.CPUFeatures

	// ExternalCalls counts calls into other modules' code, which are linked by absolute
	// address after placement and so cannot be part of an image.
	ExternalCalls int
}

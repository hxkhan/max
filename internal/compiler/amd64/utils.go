package amd64

import (
	"math"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

func scalarDisp(arg ir.Arg) int32 {
	return int32(arg.Value * abi.SlotSize)
}

func regDisp(arg ir.Arg) int32 {
	return int32(arg.Value * abi.SlotSize)
}

func fits32bit(x int64) bool {
	return x >= math.MinInt32 && x <= math.MaxInt32
}

// usesXmm reports whether values of type t live in XMM registers: floats and vectors.
func usesXmm(t wasm.ValType) bool {
	return t == wasm.ValTypeF32 || t == wasm.ValTypeF64 || t == wasm.ValTypeV128
}

package amd64

import (
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/wasm"
)

// Moves of a value of type t between registers and frame slots. Values of usesXmm types
// are in XMM registers, the others in general-purpose registers; an i32 moves 32 bits.

func (b *Backend) moveReg(t wasm.ValType, src, dst uint8) {
	switch t {
	case wasm.ValTypeI32:
		b.asm.MovlRegReg(src, dst)
	case wasm.ValTypeF32:
		b.asm.MovssRegReg(src, dst)
	case wasm.ValTypeF64:
		b.asm.MovsdRegReg(src, dst)
	case wasm.ValTypeV128:
		b.asm.MovdquRegReg(src, dst)
	default:
		b.asm.MovqRegReg(src, dst)
	}
}

func (b *Backend) loadSlot(t wasm.ValType, disp int32, dst uint8) {
	switch t {
	case wasm.ValTypeI32:
		b.asm.MovlMemReg(amd64.RSI, dst, disp)
	case wasm.ValTypeF32:
		b.asm.MovssMemReg(amd64.RSI, dst, disp)
	case wasm.ValTypeF64:
		b.asm.MovsdMemReg(amd64.RSI, dst, disp)
	case wasm.ValTypeV128:
		b.asm.MovdquMemReg(amd64.RSI, dst, disp)
	default:
		b.asm.MovqMemReg(amd64.RSI, dst, disp)
	}
}

func (b *Backend) storeSlot(t wasm.ValType, src uint8, disp int32) {
	switch t {
	case wasm.ValTypeI32:
		b.asm.MovlRegMem(src, amd64.RSI, disp)
	case wasm.ValTypeF32:
		b.asm.MovssRegMem(src, amd64.RSI, disp)
	case wasm.ValTypeF64:
		b.asm.MovsdRegMem(src, amd64.RSI, disp)
	case wasm.ValTypeV128:
		b.asm.MovdquRegMem(src, amd64.RSI, disp)
	default:
		b.asm.MovqRegMem(src, amd64.RSI, disp)
	}
}

// slotDisp is the offset of slot v in the frame.
func slotDisp(v int) int32 { return int32(v * 16) }

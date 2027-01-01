package amd64

import (
	"encoding/binary"
	"math"

	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
)

func (b *Backend) loadVector(arg ir.Arg, dstXmm uint8) {
	switch arg.Kind {
	case ir.ArgV128Const:
		if b.fctx.Module != nil && int(arg.Value) < len(b.fctx.Module.VectorConstants) {
			val := b.fctx.Module.VectorConstants[arg.Value]
			low := int64(binary.LittleEndian.Uint64(val[0:8]))
			high := int64(binary.LittleEndian.Uint64(val[8:16]))
			if low == 0 && high == 0 {
				b.asm.PxorRegReg(dstXmm, dstXmm)
			} else if low == -1 && high == -1 {
				b.asm.PcmpeqdRegReg(dstXmm, dstXmm)
			} else {
				b.asm.MovqConst64Reg(low, amd64.RDX)
				b.asm.MovqRegXmm(amd64.RDX, dstXmm)
				b.asm.MovqConst64Reg(high, amd64.RDX)
				b.asm.PinsrqRegReg(amd64.RDX, dstXmm, 1)
			}
		} else {
			b.asm.PxorRegReg(dstXmm, dstXmm)
		}
	case ir.ArgReg:
		if phys, ok := b.ra.GetFloatPhys(arg); ok {
			if phys != dstXmm {
				b.asm.MovdqaRegReg(phys, dstXmm)
			}
			return
		}
		b.asm.MovdquMemReg(amd64.RSI, dstXmm, int32(arg.Value*16))
	}
}

func (b *Backend) storeVector(srcXmm uint8, dst ir.Arg) {
	if dst.Kind != ir.ArgReg {
		return
	}
	if phys, ok := b.ra.GetFloatPhys(dst); ok {
		if phys != srcXmm {
			b.asm.MovdqaRegReg(srcXmm, phys)
		}
		return
	}
	b.asm.MovdquRegMem(srcXmm, amd64.RSI, int32(dst.Value*16))
}

func (b *Backend) emitSIMDEffectiveAddress(addr ir.Arg, offset uint64, size int64) {
	if addr.Kind == ir.ArgReg {
		addrPhys, addrPromoted := b.ra.GetPhys(addr)
		addrReg := uint8(amd64.RAX)
		if addrPromoted {
			addrReg = addrPhys
		} else {
			b.loadReg32(addr, amd64.RAX) // zero-extends 32-bit addr to 64-bit RAX
		}
		b.emitMemoryBoundsCheck(addr, addrReg, offset, size)
		if offset <= math.MaxInt32 {
			b.asm.LeaqSIBDispReg(amd64.RBX, addrReg, amd64.RAX, 1, int32(offset))
		} else {
			b.asm.MovqConst64Reg(int64(offset), amd64.RCX)
			b.asm.AddqRegReg(addrReg, amd64.RCX)
			b.asm.LeaqSIBDispReg(amd64.RBX, amd64.RCX, amd64.RAX, 1, 0)
		}
	} else {
		effOffset := uint64(uint32(addr.Value)) + offset
		b.emitMemoryBoundsCheckConst(effOffset + uint64(size))
		b.asm.MovqConst64Reg(int64(effOffset), amd64.RAX)
		b.asm.AddqRegReg(amd64.RBX, amd64.RAX)
	}
}

func (b *Backend) assembleSIMD(inst ir.Inst) {
	switch inst.Kind {
	// Vector Loads
	case ir.InstV128Load:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 16)
		b.asm.MovdquMemReg(amd64.RAX, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load8x8S:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load8x8U:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PmovzxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load16x4S:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PmovsxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load16x4U:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PmovzxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load32x2S:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PmovsxdqRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load32x2U:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PmovzxdqRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load8Splat:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 1)
		b.asm.MovzbqMemReg(amd64.RAX, amd64.RCX, 0)
		b.asm.MovdRegXmm(amd64.RCX, amd64.XMM0)
		b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
		b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load16Splat:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 2)
		b.asm.MovzwqMemReg(amd64.RAX, amd64.RCX, 0)
		b.asm.PinsrwRegReg(amd64.RCX, amd64.XMM0, 0)
		b.asm.PshuflwRegReg(amd64.XMM0, amd64.XMM0, 0)
		b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load32Splat:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 4)
		b.asm.MovssMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load64Splat:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.MovddupRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load32Zero:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 4)
		b.asm.MovssMemReg(amd64.RAX, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load64Zero:
		offset := uint64(uint32(inst.Args[1].Value))
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load8Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 1)
		b.asm.MovzbqMemReg(amd64.RAX, amd64.RCX, 0)
		b.asm.PinsrbRegReg(amd64.RCX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load16Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 2)
		b.asm.MovzwqMemReg(amd64.RAX, amd64.RCX, 0)
		b.asm.PinsrwRegReg(amd64.RCX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load32Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 4)
		b.asm.MovlMemReg(amd64.RAX, amd64.RCX, 0)
		b.asm.PinsrdRegReg(amd64.RCX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Load64Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.MovqMemReg(amd64.RAX, amd64.RCX, 0)
		b.asm.PinsrqRegReg(amd64.RCX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	// Vector Stores
	case ir.InstV128Store:
		offset := uint64(uint32(inst.Args[1].Value))
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 16)
		b.asm.MovdquRegMem(amd64.XMM0, amd64.RAX, 0)
		return

	case ir.InstV128Store8Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 1)
		b.asm.PextrbRegReg(amd64.XMM0, amd64.RCX, lane)
		b.asm.MovbRegMem(amd64.RCX, amd64.RAX, 0)
		return

	case ir.InstV128Store16Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 2)
		b.asm.PextrwRegReg(amd64.XMM0, amd64.RCX, lane)
		b.asm.MovwRegMem(amd64.RCX, amd64.RAX, 0)
		return

	case ir.InstV128Store32Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 4)
		b.asm.PextrdRegReg(amd64.XMM0, amd64.RCX, lane)
		b.asm.MovlRegMem(amd64.RCX, amd64.RAX, 0)
		return

	case ir.InstV128Store64Lane:
		offset := uint64(uint32(inst.Args[1].Value))
		lane := byte(inst.Args[3].Value)
		b.loadVector(inst.Args[2], amd64.XMM0)
		b.emitSIMDEffectiveAddress(inst.Args[0], offset, 8)
		b.asm.PextrqRegReg(amd64.XMM0, amd64.RCX, lane)
		b.asm.MovqRegMem(amd64.RCX, amd64.RAX, 0)
		return

	// Splats
	case ir.InstI8x16Splat:
		b.loadReg32(inst.Args[0], amd64.RAX)
		b.asm.MovdRegXmm(amd64.RAX, amd64.XMM0)
		b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
		b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI16x8Splat:
		b.loadReg32(inst.Args[0], amd64.RAX)
		b.asm.PinsrwRegReg(amd64.RAX, amd64.XMM0, 0)
		b.asm.PshuflwRegReg(amd64.XMM0, amd64.XMM0, 0)
		b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI32x4Splat:
		b.loadReg32(inst.Args[0], amd64.RAX)
		b.asm.MovdRegXmm(amd64.RAX, amd64.XMM0)
		b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI64x2Splat:
		b.loadReg64(inst.Args[0], amd64.RAX)
		b.asm.MovqRegXmm(amd64.RAX, amd64.XMM0)
		b.asm.MovddupRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstF32x4Splat:
		b.loadFloat32(inst.Args[0], amd64.XMM0)
		b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstF64x2Splat:
		b.loadFloat64(inst.Args[0], amd64.XMM0)
		b.asm.MovddupRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	// Lane Extracts
	case ir.InstI8x16ExtractLaneS:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PextrbRegReg(amd64.XMM0, amd64.RAX, lane)
		b.asm.MovsbqRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		return

	case ir.InstI8x16ExtractLaneU:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PextrbRegReg(amd64.XMM0, amd64.RAX, lane)
		b.storeReg32(amd64.RAX, inst.Dst)
		return

	case ir.InstI16x8ExtractLaneS:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PextrwRegReg(amd64.XMM0, amd64.RAX, lane)
		b.asm.MovswqRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		return

	case ir.InstI16x8ExtractLaneU:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PextrwRegReg(amd64.XMM0, amd64.RAX, lane)
		b.storeReg32(amd64.RAX, inst.Dst)
		return

	case ir.InstI32x4ExtractLane:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PextrdRegReg(amd64.XMM0, amd64.RAX, lane)
		b.storeReg32(amd64.RAX, inst.Dst)
		return

	case ir.InstI64x2ExtractLane:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PextrqRegReg(amd64.XMM0, amd64.RAX, lane)
		b.storeReg64(amd64.RAX, inst.Dst)
		return

	case ir.InstF32x4ExtractLane:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		if lane > 0 {
			b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, lane)
		}
		b.storeFloat32(amd64.XMM0, inst.Dst)
		return

	case ir.InstF64x2ExtractLane:
		lane := byte(inst.Args[1].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		if lane == 1 {
			b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0xEE)
		}
		b.storeFloat64(amd64.XMM0, inst.Dst)
		return

	// Lane Replaces
	case ir.InstI8x16ReplaceLane:
		lane := byte(inst.Args[2].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadReg32(inst.Args[1], amd64.RAX)
		b.asm.PinsrbRegReg(amd64.RAX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI16x8ReplaceLane:
		lane := byte(inst.Args[2].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadReg32(inst.Args[1], amd64.RAX)
		b.asm.PinsrwRegReg(amd64.RAX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI32x4ReplaceLane:
		lane := byte(inst.Args[2].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadReg32(inst.Args[1], amd64.RAX)
		b.asm.PinsrdRegReg(amd64.RAX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI64x2ReplaceLane:
		lane := byte(inst.Args[2].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadReg64(inst.Args[1], amd64.RAX)
		b.asm.PinsrqRegReg(amd64.RAX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstF32x4ReplaceLane:
		lane := byte(inst.Args[2].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadFloat32(inst.Args[1], amd64.XMM1)
		b.asm.MovdXmmReg(amd64.XMM1, amd64.RAX)
		b.asm.PinsrdRegReg(amd64.RAX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstF64x2ReplaceLane:
		lane := byte(inst.Args[2].Value)
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadFloat64(inst.Args[1], amd64.XMM1)
		b.asm.MovqXmmReg(amd64.XMM1, amd64.RAX)
		b.asm.PinsrqRegReg(amd64.RAX, amd64.XMM0, lane)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	// Bitwise & Predicates
	case ir.InstV128Not:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PcmpeqdRegReg(amd64.XMM1, amd64.XMM1)
		b.asm.PxorRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128And:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVector(inst.Args[1], amd64.XMM1)
		b.asm.PandRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128AndNot:
		// WebAssembly: v128.andnot(a, b) = a & ~b
		// Intel PANDN dst, src => ~dst & src
		// So PANDN b, a => ~b & a = a & ~b
		b.loadVector(inst.Args[1], amd64.XMM0) // XMM0 = b
		b.loadVector(inst.Args[0], amd64.XMM1) // XMM1 = a
		b.asm.PandnRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Or:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVector(inst.Args[1], amd64.XMM1)
		b.asm.PorRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Xor:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVector(inst.Args[1], amd64.XMM1)
		b.asm.PxorRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128Bitselect:
		// WebAssembly: (v1 & mask) | (v2 & ~mask)
		// Intel PANDN dst, src => dst = ~dst & src
		// Args[0] = v1, Args[1] = v2, Args[2] = mask
		b.loadVector(inst.Args[2], amd64.XMM0)    // XMM0 = mask
		b.loadVector(inst.Args[1], amd64.XMM2)    // XMM2 = v2
		b.asm.PandnRegReg(amd64.XMM2, amd64.XMM0) // XMM0 = ~mask & v2

		b.loadVector(inst.Args[2], amd64.XMM1)   // XMM1 = mask
		b.loadVector(inst.Args[0], amd64.XMM2)   // XMM2 = v1
		b.asm.PandRegReg(amd64.XMM2, amd64.XMM1) // XMM1 = mask & v1

		b.asm.PorRegReg(amd64.XMM1, amd64.XMM0) // XMM0 = (~mask & v2) | (mask & v1)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstV128AnyTrue:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PtestRegReg(amd64.XMM0, amd64.XMM0)
		b.asm.MovlConst32Reg(0, amd64.RAX)
		b.asm.SetneReg(amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		return

	// Integer 8x16 Arithmetic & Comparison
	case ir.InstI8x16AllTrue:
		b.emitVectorAllTrue(inst, b.asm.PcmpeqbRegReg)
		return
	case ir.InstI8x16Bitmask:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PmovmskbRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		return
	case ir.InstI8x16Shl:
		b.emitVectorShl8(inst)
		return
	case ir.InstI8x16ShrS:
		b.emitVectorShrS8(inst)
		return
	case ir.InstI8x16ShrU:
		b.emitVectorShrU8(inst)
		return
	case ir.InstI8x16Add:
		b.emitVectorBinaryOp(inst, b.asm.PaddbRegReg)
		return
	case ir.InstI8x16AddSatS:
		b.emitVectorBinaryOp(inst, b.asm.PaddsbRegReg)
		return
	case ir.InstI8x16AddSatU:
		b.emitVectorBinaryOp(inst, b.asm.PaddusbRegReg)
		return
	case ir.InstI8x16Sub:
		b.emitVectorBinaryOp(inst, b.asm.PsubbRegReg)
		return
	case ir.InstI8x16SubSatS:
		b.emitVectorBinaryOp(inst, b.asm.PsubsbRegReg)
		return
	case ir.InstI8x16SubSatU:
		b.emitVectorBinaryOp(inst, b.asm.PsubusbRegReg)
		return
	case ir.InstI8x16MinS:
		b.emitVectorBinaryOp(inst, b.asm.PminsbRegReg)
		return
	case ir.InstI8x16MinU:
		b.emitVectorBinaryOp(inst, b.asm.PminubRegReg)
		return
	case ir.InstI8x16MaxS:
		b.emitVectorBinaryOp(inst, b.asm.PmaxsbRegReg)
		return
	case ir.InstI8x16MaxU:
		b.emitVectorBinaryOp(inst, b.asm.PmaxubRegReg)
		return
	case ir.InstI8x16AvgrU:
		b.emitVectorBinaryOp(inst, b.asm.PavgbRegReg)
		return
	case ir.InstI8x16Abs:
		b.emitVectorAbs(inst, b.asm.PabsbRegReg)
		return
	case ir.InstI8x16Neg:
		b.emitVectorNeg(inst, b.asm.PsubbRegReg)
		return
	case ir.InstI8x16Eq:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpeqbRegReg)
		return
	case ir.InstI8x16Ne:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpeqbRegReg)
		return
	case ir.InstI8x16LtS:
		b.emitVectorCompareSigned(inst, true, false, b.asm.PcmpgtbRegReg)
		return
	case ir.InstI8x16LtU:
		b.emitVectorCompareUnsigned(inst, 0x80808080, true, false, b.asm.PcmpgtbRegReg)
		return
	case ir.InstI8x16GtS:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpgtbRegReg)
		return
	case ir.InstI8x16GtU:
		b.emitVectorCompareUnsigned(inst, 0x80808080, false, false, b.asm.PcmpgtbRegReg)
		return
	case ir.InstI8x16LeS:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpgtbRegReg)
		return
	case ir.InstI8x16LeU:
		b.emitVectorCompareUnsigned(inst, 0x80808080, false, true, b.asm.PcmpgtbRegReg)
		return
	case ir.InstI8x16GeS:
		b.emitVectorCompareSigned(inst, true, true, b.asm.PcmpgtbRegReg)
		return
	case ir.InstI8x16GeU:
		b.emitVectorCompareUnsigned(inst, 0x80808080, true, true, b.asm.PcmpgtbRegReg)
		return

	// Integer 16x8 Arithmetic & Comparison
	case ir.InstI16x8AllTrue:
		b.emitVectorAllTrue(inst, b.asm.PcmpeqwRegReg)
		return
	case ir.InstI16x8Bitmask:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
		b.asm.PacksswbRegReg(amd64.XMM1, amd64.XMM0)
		b.asm.PmovmskbRegReg(amd64.XMM0, amd64.RAX)
		b.asm.MovlConst32Reg(0xFF, amd64.RCX)
		b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		return
	case ir.InstI16x8Shl:
		b.emitVectorShift16(inst, b.asm.PsllwRegReg)
		return
	case ir.InstI16x8ShrS:
		b.emitVectorShift16(inst, b.asm.PsrawRegReg)
		return
	case ir.InstI16x8ShrU:
		b.emitVectorShift16(inst, b.asm.PsrlwRegReg)
		return
	case ir.InstI16x8Add:
		b.emitVectorBinaryOp(inst, b.asm.PaddwRegReg)
		return
	case ir.InstI16x8AddSatS:
		b.emitVectorBinaryOp(inst, b.asm.PaddswRegReg)
		return
	case ir.InstI16x8AddSatU:
		b.emitVectorBinaryOp(inst, b.asm.PadduswRegReg)
		return
	case ir.InstI16x8Sub:
		b.emitVectorBinaryOp(inst, b.asm.PsubwRegReg)
		return
	case ir.InstI16x8SubSatS:
		b.emitVectorBinaryOp(inst, b.asm.PsubswRegReg)
		return
	case ir.InstI16x8SubSatU:
		b.emitVectorBinaryOp(inst, b.asm.PsubuswRegReg)
		return
	case ir.InstI16x8Mul:
		b.emitVectorBinaryOp(inst, b.asm.PmullwRegReg)
		return
	case ir.InstI16x8MinS:
		b.emitVectorBinaryOp(inst, b.asm.PminswRegReg)
		return
	case ir.InstI16x8MinU:
		b.emitVectorBinaryOp(inst, b.asm.PminuwRegReg)
		return
	case ir.InstI16x8MaxS:
		b.emitVectorBinaryOp(inst, b.asm.PmaxswRegReg)
		return
	case ir.InstI16x8MaxU:
		b.emitVectorBinaryOp(inst, b.asm.PmaxuwRegReg)
		return
	case ir.InstI16x8AvgrU:
		b.emitVectorBinaryOp(inst, b.asm.PavgwRegReg)
		return
	case ir.InstI16x8Q15mulrSatS:
		b.emitVectorQ15MulrSatS(inst)
		return
	case ir.InstI16x8Abs:
		b.emitVectorAbs(inst, b.asm.PabswRegReg)
		return
	case ir.InstI16x8Neg:
		b.emitVectorNeg(inst, b.asm.PsubwRegReg)
		return
	case ir.InstI16x8Eq:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpeqwRegReg)
		return
	case ir.InstI16x8Ne:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpeqwRegReg)
		return
	case ir.InstI16x8LtS:
		b.emitVectorCompareSigned(inst, true, false, b.asm.PcmpgtwRegReg)
		return
	case ir.InstI16x8LtU:
		b.emitVectorCompareUnsigned(inst, 0x80008000, true, false, b.asm.PcmpgtwRegReg)
		return
	case ir.InstI16x8GtS:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpgtwRegReg)
		return
	case ir.InstI16x8GtU:
		b.emitVectorCompareUnsigned(inst, 0x80008000, false, false, b.asm.PcmpgtwRegReg)
		return
	case ir.InstI16x8LeS:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpgtwRegReg)
		return
	case ir.InstI16x8LeU:
		b.emitVectorCompareUnsigned(inst, 0x80008000, false, true, b.asm.PcmpgtwRegReg)
		return
	case ir.InstI16x8GeS:
		b.emitVectorCompareSigned(inst, true, true, b.asm.PcmpgtwRegReg)
		return
	case ir.InstI16x8GeU:
		b.emitVectorCompareUnsigned(inst, 0x80008000, true, true, b.asm.PcmpgtwRegReg)
		return

	// Integer 32x4 Arithmetic & Comparison
	case ir.InstI32x4AllTrue:
		b.emitVectorAllTrue(inst, b.asm.PcmpeqdRegReg)
		return
	case ir.InstI32x4Bitmask:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.MovmskpsRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		return
	case ir.InstI32x4Shl:
		b.emitVectorShift32(inst, b.asm.PslldRegReg)
		return
	case ir.InstI32x4ShrS:
		b.emitVectorShift32(inst, b.asm.PsradRegReg)
		return
	case ir.InstI32x4ShrU:
		b.emitVectorShift32(inst, b.asm.PsrldRegReg)
		return
	case ir.InstI32x4Add:
		b.emitVectorBinaryOp(inst, b.asm.PadddRegReg)
		return
	case ir.InstI32x4Sub:
		b.emitVectorBinaryOp(inst, b.asm.PsubdRegReg)
		return
	case ir.InstI32x4Mul:
		b.emitVectorBinaryOp(inst, b.asm.PmulldRegReg)
		return
	case ir.InstI32x4MinS:
		b.emitVectorBinaryOp(inst, b.asm.PminsdRegReg)
		return
	case ir.InstI32x4MinU:
		b.emitVectorBinaryOp(inst, b.asm.PminudRegReg)
		return
	case ir.InstI32x4MaxS:
		b.emitVectorBinaryOp(inst, b.asm.PmaxsdRegReg)
		return
	case ir.InstI32x4MaxU:
		b.emitVectorBinaryOp(inst, b.asm.PmaxudRegReg)
		return
	case ir.InstI32x4DotI16x8S:
		b.emitVectorBinaryOp(inst, b.asm.PmaddwdRegReg)
		return
	case ir.InstI32x4Abs:
		b.emitVectorAbs(inst, b.asm.PabsdRegReg)
		return
	case ir.InstI32x4Neg:
		b.emitVectorNeg(inst, b.asm.PsubdRegReg)
		return
	case ir.InstI32x4Eq:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpeqdRegReg)
		return
	case ir.InstI32x4Ne:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpeqdRegReg)
		return
	case ir.InstI32x4LtS:
		b.emitVectorCompareSigned(inst, true, false, b.asm.PcmpgtdRegReg)
		return
	case ir.InstI32x4LtU:
		b.emitVectorCompareUnsigned(inst, 0x80000000, true, false, b.asm.PcmpgtdRegReg)
		return
	case ir.InstI32x4GtS:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpgtdRegReg)
		return
	case ir.InstI32x4GtU:
		b.emitVectorCompareUnsigned(inst, 0x80000000, false, false, b.asm.PcmpgtdRegReg)
		return
	case ir.InstI32x4LeS:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpgtdRegReg)
		return
	case ir.InstI32x4LeU:
		b.emitVectorCompareUnsigned(inst, 0x80000000, false, true, b.asm.PcmpgtdRegReg)
		return
	case ir.InstI32x4GeS:
		b.emitVectorCompareSigned(inst, true, true, b.asm.PcmpgtdRegReg)
		return
	case ir.InstI32x4GeU:
		b.emitVectorCompareUnsigned(inst, 0x80000000, true, true, b.asm.PcmpgtdRegReg)
		return

	// Integer 64x2 Arithmetic & Comparison
	case ir.InstI64x2AllTrue:
		b.emitVectorAllTrue(inst, b.asm.PcmpeqqRegReg)
		return
	case ir.InstI64x2Bitmask:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.MovmskpdRegReg(amd64.XMM0, amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		return
	case ir.InstI64x2Shl:
		b.emitVectorShift64(inst, b.asm.PsllqRegReg)
		return
	case ir.InstI64x2ShrS:
		b.emitVectorShrS64(inst)
		return
	case ir.InstI64x2ShrU:
		b.emitVectorShift64(inst, b.asm.PsrlqRegReg)
		return
	case ir.InstI64x2Add:
		b.emitVectorBinaryOp(inst, b.asm.PaddqRegReg)
		return
	case ir.InstI64x2Sub:
		b.emitVectorBinaryOp(inst, b.asm.PsubqRegReg)
		return
	case ir.InstI64x2Mul:
		b.emitVectorMul64(inst)
		return
	case ir.InstI64x2Abs:
		b.emitVectorAbs64(inst)
		return
	case ir.InstI64x2Neg:
		b.emitVectorNeg(inst, b.asm.PsubqRegReg)
		return
	case ir.InstI64x2Eq:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpeqqRegReg)
		return
	case ir.InstI64x2Ne:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpeqqRegReg)
		return
	case ir.InstI64x2LtS:
		b.emitVectorCompareSigned(inst, true, false, b.asm.PcmpgtqRegReg)
		return
	case ir.InstI64x2GtS:
		b.emitVectorCompareSigned(inst, false, false, b.asm.PcmpgtqRegReg)
		return
	case ir.InstI64x2LeS:
		b.emitVectorCompareSigned(inst, false, true, b.asm.PcmpgtqRegReg)
		return
	case ir.InstI64x2GeS:
		b.emitVectorCompareSigned(inst, true, true, b.asm.PcmpgtqRegReg)
		return

	// Shuffles & Swizzles
	case ir.InstI8x16Shuffle:
		b.emitVectorShuffle(inst)
		return
	case ir.InstI8x16Swizzle:
		b.emitVectorSwizzle(inst)
		return

	// Conversions, Narrowing & Widening
	case ir.InstI8x16NarrowI16x8S:
		b.emitVectorBinaryOp(inst, b.asm.PacksswbRegReg)
		return
	case ir.InstI8x16NarrowI16x8U:
		b.emitVectorBinaryOp(inst, b.asm.PackuswbRegReg)
		return
	case ir.InstI16x8NarrowI32x4S:
		b.emitVectorBinaryOp(inst, b.asm.PackssdwRegReg)
		return
	case ir.InstI16x8NarrowI32x4U:
		b.emitVectorBinaryOp(inst, b.asm.PackusdwRegReg)
		return

	case ir.InstI16x8ExtendLowI8x16S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI16x8ExtendHighI8x16S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI16x8ExtendLowI8x16U:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PmovzxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI16x8ExtendHighI8x16U:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.PmovzxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI32x4ExtendLowI16x8S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PmovsxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI32x4ExtendHighI16x8S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.PmovsxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI32x4ExtendLowI16x8U:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PmovzxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI32x4ExtendHighI16x8U:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.PmovzxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI64x2ExtendLowI32x4S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PmovsxdqRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI64x2ExtendHighI32x4S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.PmovsxdqRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI64x2ExtendLowI32x4U:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.PmovzxdqRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstI64x2ExtendHighI32x4U:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.PmovzxdqRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstI16x8ExtaddPairwiseI8x16S:
		b.emitVectorExtaddPairwise8S(inst)
		return
	case ir.InstI16x8ExtaddPairwiseI8x16U:
		b.emitVectorExtaddPairwise8U(inst)
		return
	case ir.InstI32x4ExtaddPairwiseI16x8S:
		b.emitVectorExtaddPairwise16S(inst)
		return
	case ir.InstI32x4ExtaddPairwiseI16x8U:
		b.emitVectorExtaddPairwise16U(inst)
		return

	case ir.InstI16x8ExtmulLowI8x16S:
		b.emitVectorExtmul16(inst, false, false)
		return
	case ir.InstI16x8ExtmulHighI8x16S:
		b.emitVectorExtmul16(inst, false, true)
		return
	case ir.InstI16x8ExtmulLowI8x16U:
		b.emitVectorExtmul16(inst, true, false)
		return
	case ir.InstI16x8ExtmulHighI8x16U:
		b.emitVectorExtmul16(inst, true, true)
		return

	case ir.InstI32x4ExtmulLowI16x8S:
		b.emitVectorExtmul32(inst, false, false)
		return
	case ir.InstI32x4ExtmulHighI16x8S:
		b.emitVectorExtmul32(inst, false, true)
		return
	case ir.InstI32x4ExtmulLowI16x8U:
		b.emitVectorExtmul32(inst, true, false)
		return
	case ir.InstI32x4ExtmulHighI16x8U:
		b.emitVectorExtmul32(inst, true, true)
		return

	case ir.InstI64x2ExtmulLowI32x4S:
		b.emitVectorExtmul64(inst, false, false)
		return
	case ir.InstI64x2ExtmulHighI32x4S:
		b.emitVectorExtmul64(inst, false, true)
		return
	case ir.InstI64x2ExtmulLowI32x4U:
		b.emitVectorExtmul64(inst, true, false)
		return
	case ir.InstI64x2ExtmulHighI32x4U:
		b.emitVectorExtmul64(inst, true, true)
		return

	case ir.InstI8x16Popcnt:
		b.emitVectorPopcnt8(inst)
		return

	// Float 32x4
	case ir.InstF32x4Add:
		b.emitVectorBinaryOp(inst, b.asm.AddpsRegReg)
		return
	case ir.InstF32x4Sub:
		b.emitVectorBinaryOp(inst, b.asm.SubpsRegReg)
		return
	case ir.InstF32x4Mul:
		b.emitVectorBinaryOp(inst, b.asm.MulpsRegReg)
		return
	case ir.InstF32x4Div:
		b.emitVectorBinaryOp(inst, b.asm.DivpsRegReg)
		return
	case ir.InstF32x4Sqrt:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.SqrtpsRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4Ceil:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpsRegReg(amd64.XMM0, amd64.XMM0, 0x02)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4Floor:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpsRegReg(amd64.XMM0, amd64.XMM0, 0x01)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4Trunc:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpsRegReg(amd64.XMM0, amd64.XMM0, 0x03)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4Nearest:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpsRegReg(amd64.XMM0, amd64.XMM0, 0x00)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4Abs:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.MovlConst32Reg(0x7FFFFFFF, amd64.RAX)
		b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
		b.asm.PshufdRegReg(amd64.XMM1, amd64.XMM1, 0)
		b.asm.AndpsRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4Neg:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.MovlConst32Reg(int32(-0x80000000), amd64.RAX)
		b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
		b.asm.PshufdRegReg(amd64.XMM1, amd64.XMM1, 0)
		b.asm.XorpsRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4PMin:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVector(inst.Args[1], amd64.XMM1)
		b.asm.MinpsRegReg(amd64.XMM0, amd64.XMM1)
		b.storeVector(amd64.XMM1, inst.Dst)
		return
	case ir.InstF32x4PMax:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVector(inst.Args[1], amd64.XMM1)
		b.asm.MaxpsRegReg(amd64.XMM0, amd64.XMM1)
		b.storeVector(amd64.XMM1, inst.Dst)
		return
	case ir.InstF32x4Min:
		b.emitVectorFMin32(inst)
		return
	case ir.InstF32x4Max:
		b.emitVectorFMax32(inst)
		return

	case ir.InstF32x4Eq:
		b.emitVectorFCmp32(inst, 0, false)
		return
	case ir.InstF32x4Ne:
		b.emitVectorFCmp32(inst, 4, false)
		return
	case ir.InstF32x4Lt:
		b.emitVectorFCmp32(inst, 1, false)
		return
	case ir.InstF32x4Le:
		b.emitVectorFCmp32(inst, 2, false)
		return
	case ir.InstF32x4Gt:
		b.emitVectorFCmp32(inst, 1, true)
		return
	case ir.InstF32x4Ge:
		b.emitVectorFCmp32(inst, 2, true)
		return

	// Float 64x2
	case ir.InstF64x2Add:
		b.emitVectorBinaryOp(inst, b.asm.AddpdRegReg)
		return
	case ir.InstF64x2Sub:
		b.emitVectorBinaryOp(inst, b.asm.SubpdRegReg)
		return
	case ir.InstF64x2Mul:
		b.emitVectorBinaryOp(inst, b.asm.MulpdRegReg)
		return
	case ir.InstF64x2Div:
		b.emitVectorBinaryOp(inst, b.asm.DivpdRegReg)
		return
	case ir.InstF64x2Sqrt:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.SqrtpdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2Ceil:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpdRegReg(amd64.XMM0, amd64.XMM0, 0x02)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2Floor:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpdRegReg(amd64.XMM0, amd64.XMM0, 0x01)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2Trunc:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpdRegReg(amd64.XMM0, amd64.XMM0, 0x03)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2Nearest:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.RoundpdRegReg(amd64.XMM0, amd64.XMM0, 0x00)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2Abs:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.MovqConst64Reg(0x7FFFFFFFFFFFFFFF, amd64.RAX)
		b.asm.MovqRegXmm(amd64.RAX, amd64.XMM1)
		b.asm.PinsrqRegReg(amd64.RAX, amd64.XMM1, 1)
		b.asm.AndpdRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2Neg:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.MovqConst64Reg(int64(-0x8000000000000000), amd64.RAX)
		b.asm.MovqRegXmm(amd64.RAX, amd64.XMM1)
		b.asm.PinsrqRegReg(amd64.RAX, amd64.XMM1, 1)
		b.asm.XorpdRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2PMin:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVector(inst.Args[1], amd64.XMM1)
		b.asm.MinpdRegReg(amd64.XMM0, amd64.XMM1)
		b.storeVector(amd64.XMM1, inst.Dst)
		return
	case ir.InstF64x2PMax:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVector(inst.Args[1], amd64.XMM1)
		b.asm.MaxpdRegReg(amd64.XMM0, amd64.XMM1)
		b.storeVector(amd64.XMM1, inst.Dst)
		return
	case ir.InstF64x2Min:
		b.emitVectorFMin64(inst)
		return
	case ir.InstF64x2Max:
		b.emitVectorFMax64(inst)
		return

	case ir.InstF64x2Eq:
		b.emitVectorFCmp64(inst, 0, false)
		return
	case ir.InstF64x2Ne:
		b.emitVectorFCmp64(inst, 4, false)
		return
	case ir.InstF64x2Lt:
		b.emitVectorFCmp64(inst, 1, false)
		return
	case ir.InstF64x2Le:
		b.emitVectorFCmp64(inst, 2, false)
		return
	case ir.InstF64x2Gt:
		b.emitVectorFCmp64(inst, 1, true)
		return
	case ir.InstF64x2Ge:
		b.emitVectorFCmp64(inst, 2, true)
		return

	// Float <-> Int Conversions & Demote / Promote
	case ir.InstF32x4DemoteF64x2Zero:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Cvtpd2psRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2PromoteLowF32x4Zero:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Cvtps2pdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstF32x4ConvertI32x4S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Cvtdq2psRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF32x4ConvertI32x4U:
		b.emitVectorConvertU32ToF32(inst)
		return

	case ir.InstF64x2ConvertLowI32x4S:
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.asm.Cvtdq2pdRegReg(amd64.XMM0, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	case ir.InstF64x2ConvertLowI32x4U:
		b.emitVectorConvertLowU32ToF64(inst)
		return

	case ir.InstI32x4TruncSatF32x4S:
		b.emitVectorTruncSatF32x4S(inst)
		return
	case ir.InstI32x4TruncSatF32x4U:
		b.emitVectorTruncSatF32x4U(inst)
		return
	case ir.InstI32x4TruncSatF64x2SZero:
		b.emitVectorTruncSatF64x2SZero(inst)
		return
	case ir.InstI32x4TruncSatF64x2UZero:
		b.emitVectorTruncSatF64x2UZero(inst)
		return
	}

	panic(unsupported(inst))
}

func (b *Backend) emitVectorBinaryOp(inst ir.Inst, emit func(src, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	emit(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorAbs(inst ir.Inst, pabs func(src, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	pabs(amd64.XMM0, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorNeg(inst ir.Inst, psub func(src, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
	psub(amd64.XMM0, amd64.XMM1)
	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorCompareSigned(inst ir.Inst, swap, invert bool, pcmp func(src, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	dstXmm := uint8(amd64.XMM0)
	if swap {
		pcmp(amd64.XMM0, amd64.XMM1)
		dstXmm = amd64.XMM1
	} else {
		pcmp(amd64.XMM1, amd64.XMM0)
		dstXmm = amd64.XMM0
	}
	if invert {
		b.asm.PcmpeqdRegReg(amd64.XMM2, amd64.XMM2)
		b.asm.PxorRegReg(amd64.XMM2, dstXmm)
	}
	b.storeVector(dstXmm, inst.Dst)
}

func (b *Backend) emitVectorCompareUnsigned(inst ir.Inst, signMask uint32, swap, invert bool, pcmp func(src, dst uint8)) {
	b.asm.MovlConst32Reg(int32(signMask), amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM2)
	b.asm.PshufdRegReg(amd64.XMM2, amd64.XMM2, 0)
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	b.asm.PxorRegReg(amd64.XMM2, amd64.XMM0)
	b.asm.PxorRegReg(amd64.XMM2, amd64.XMM1)
	dstXmm := uint8(amd64.XMM0)
	if swap {
		pcmp(amd64.XMM0, amd64.XMM1)
		dstXmm = amd64.XMM1
	} else {
		pcmp(amd64.XMM1, amd64.XMM0)
		dstXmm = amd64.XMM0
	}
	if invert {
		b.asm.PcmpeqdRegReg(amd64.XMM2, amd64.XMM2)
		b.asm.PxorRegReg(amd64.XMM2, dstXmm)
	}
	b.storeVector(dstXmm, inst.Dst)
}

func (b *Backend) emitVectorAllTrue(inst ir.Inst, pcmpeq func(src, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
	pcmpeq(amd64.XMM1, amd64.XMM0)
	b.asm.PtestRegReg(amd64.XMM0, amd64.XMM0)
	b.asm.MovlConst32Reg(0, amd64.RAX)
	b.asm.SeteReg(amd64.RAX)
	b.storeReg32(amd64.RAX, inst.Dst)
}

func (b *Backend) emitVectorShift16(inst ir.Inst, shift func(cnt, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadReg32(inst.Args[1], amd64.RAX)
	b.asm.MovlConst32Reg(15, amd64.RCX)
	b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
	shift(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorShift32(inst ir.Inst, shift func(cnt, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadReg32(inst.Args[1], amd64.RAX)
	b.asm.MovlConst32Reg(31, amd64.RCX)
	b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
	shift(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorShift64(inst ir.Inst, shift func(cnt, dst uint8)) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadReg32(inst.Args[1], amd64.RAX)
	b.asm.MovlConst32Reg(63, amd64.RCX)
	b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
	shift(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorShrS64(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadReg32(inst.Args[1], amd64.RAX)
	b.asm.MovlConst32Reg(63, amd64.RCX)
	b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
	b.asm.MovqRegReg(amd64.RAX, amd64.RCX)
	b.asm.MovqXmmReg(amd64.XMM0, amd64.RAX)
	b.asm.SarqCL(amd64.RAX)
	b.asm.PextrqRegReg(amd64.XMM0, amd64.RDX, 1)
	b.asm.SarqCL(amd64.RDX)
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM0)
	b.asm.PinsrqRegReg(amd64.RDX, amd64.XMM0, 1)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorShl8(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadReg32(inst.Args[1], amd64.RAX)
	b.asm.MovlConst32Reg(7, amd64.RCX)
	b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
	b.asm.PsllwRegReg(amd64.XMM1, amd64.XMM0)
	b.asm.MovlConst32Reg(0xFF, amd64.RDX)
	b.asm.MovqRegReg(amd64.RAX, amd64.RCX)
	b.asm.ShlqCL(amd64.RDX)
	b.asm.MovdRegXmm(amd64.RDX, amd64.XMM2)
	b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
	b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM2)
	b.asm.PandRegReg(amd64.XMM2, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorShrU8(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadReg32(inst.Args[1], amd64.RAX)
	b.asm.MovlConst32Reg(7, amd64.RCX)
	b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
	b.asm.PsrlwRegReg(amd64.XMM1, amd64.XMM0)
	b.asm.MovlConst32Reg(0xFF, amd64.RDX)
	b.asm.MovqRegReg(amd64.RAX, amd64.RCX)
	b.asm.ShrqCL(amd64.RDX)
	b.asm.MovdRegXmm(amd64.RDX, amd64.XMM2)
	b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
	b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM2)
	b.asm.PandRegReg(amd64.XMM2, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorShrS8(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadReg32(inst.Args[1], amd64.RAX)
	b.asm.MovlConst32Reg(7, amd64.RCX)
	b.asm.AndlRegReg(amd64.RCX, amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM2)
	b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.Psrldq(amd64.XMM0, 8)
	b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM0)
	b.asm.PsrawRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.PsrawRegReg(amd64.XMM2, amd64.XMM0)
	b.asm.PacksswbRegReg(amd64.XMM0, amd64.XMM1)
	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorMul64(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	b.asm.MovqXmmReg(amd64.XMM0, amd64.RAX)
	b.asm.MovqXmmReg(amd64.XMM1, amd64.RDX)
	b.asm.ImulqRegReg(amd64.RDX, amd64.RAX)
	b.asm.PextrqRegReg(amd64.XMM0, amd64.RCX, 1)
	b.asm.PextrqRegReg(amd64.XMM1, amd64.RDX, 1)
	b.asm.ImulqRegReg(amd64.RDX, amd64.RCX)
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM0)
	b.asm.PinsrqRegReg(amd64.RCX, amd64.XMM0, 1)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorAbs64(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	// lane 0
	b.asm.MovqXmmReg(amd64.XMM0, amd64.RAX)
	b.asm.MovqRegReg(amd64.RAX, amd64.RCX)
	b.asm.SarqConstReg(63, amd64.RCX)
	b.asm.XorqRegReg(amd64.RCX, amd64.RAX)
	b.asm.SubqRegReg(amd64.RCX, amd64.RAX)
	// lane 1
	b.asm.PextrqRegReg(amd64.XMM0, amd64.RDX, 1)
	b.asm.MovqRegReg(amd64.RDX, amd64.RCX)
	b.asm.SarqConstReg(63, amd64.RCX)
	b.asm.XorqRegReg(amd64.RCX, amd64.RDX)
	b.asm.SubqRegReg(amd64.RCX, amd64.RDX)
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM0)
	b.asm.PinsrqRegReg(amd64.RDX, amd64.XMM0, 1)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) loadVectorConstantDirect(val [16]byte, dstXmm uint8) {
	b.loadVectorConstantVia(val, dstXmm, amd64.RDX)
}

// loadVectorConstantVia sets dstXmm to val, through the general-purpose register scratch.
func (b *Backend) loadVectorConstantVia(val [16]byte, dstXmm, scratch uint8) {
	low := int64(binary.LittleEndian.Uint64(val[0:8]))
	high := int64(binary.LittleEndian.Uint64(val[8:16]))
	if low == 0 && high == 0 {
		b.asm.PxorRegReg(dstXmm, dstXmm)
		return
	}
	if low == -1 && high == -1 {
		b.asm.PcmpeqdRegReg(dstXmm, dstXmm)
		return
	}
	b.asm.MovqConst64Reg(low, scratch)
	b.asm.MovqRegXmm(scratch, dstXmm)
	b.asm.MovqConst64Reg(high, scratch)
	b.asm.PinsrqRegReg(scratch, dstXmm, 1)
}

func (b *Backend) emitVectorShuffle(inst ir.Inst) {
	var lanes [16]byte
	if b.fctx.Module != nil && int(inst.Args[2].Value) < len(b.fctx.Module.VectorConstants) {
		lanes = b.fctx.Module.VectorConstants[inst.Args[2].Value]
	}

	var mask1, mask2 [16]byte
	hasV1, hasV2 := false, false
	for i := 0; i < 16; i++ {
		idx := lanes[i]
		if idx < 16 {
			mask1[i] = idx
			mask2[i] = 0x80
			hasV1 = true
		} else {
			mask1[i] = 0x80
			mask2[i] = idx - 16
			hasV2 = true
		}
	}

	if !hasV2 {
		b.loadVector(inst.Args[0], amd64.XMM0)
		b.loadVectorConstantDirect(mask1, amd64.XMM1)
		b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	}
	if !hasV1 {
		b.loadVector(inst.Args[1], amd64.XMM0)
		b.loadVectorConstantDirect(mask2, amd64.XMM1)
		b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM0)
		b.storeVector(amd64.XMM0, inst.Dst)
		return
	}

	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVectorConstantDirect(mask1, amd64.XMM1)
	b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM0)

	b.loadVector(inst.Args[1], amd64.XMM2)
	b.loadVectorConstantDirect(mask2, amd64.XMM1)
	b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM2)

	b.asm.PorRegReg(amd64.XMM2, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorSwizzle(inst ir.Inst) {
	b.loadVector(inst.Args[1], amd64.XMM1)
	var c0x70 [16]byte
	for i := range c0x70 {
		c0x70[i] = 0x70
	}
	b.loadVectorConstantDirect(c0x70, amd64.XMM0)
	b.asm.PaddusbRegReg(amd64.XMM0, amd64.XMM1)
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorFCmp32(inst ir.Inst, pred byte, swap bool) {
	src0 := inst.Args[0]
	src1 := inst.Args[1]
	if swap {
		src0, src1 = src1, src0
	}
	b.loadVector(src0, amd64.XMM0)
	b.loadVector(src1, amd64.XMM1)
	b.asm.CmppsRegReg(amd64.XMM1, amd64.XMM0, pred)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorFCmp64(inst ir.Inst, pred byte, swap bool) {
	src0 := inst.Args[0]
	src1 := inst.Args[1]
	if swap {
		src0, src1 = src1, src0
	}
	b.loadVector(src0, amd64.XMM0)
	b.loadVector(src1, amd64.XMM1)
	b.asm.CmppdRegReg(amd64.XMM1, amd64.XMM0, pred)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorFMin32(inst ir.Inst) {
	scratchOff := int32(b.frameSize())
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	// Save arg0 to virtual stack scratch area
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff)

	// XMM0 = nanMask (UNORD)
	b.asm.CmppsRegReg(amd64.XMM1, amd64.XMM0, 3)
	// Save nanMask to virtual stack scratch area + 16
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff+16)

	// Restore arg0 into XMM0
	b.asm.MovdquMemReg(regVSP, amd64.XMM0, scratchOff)
	// Compute min: minps(a,b) | minps(b,a) correctly handles signed zeros (-0.0 | +0.0 = -0.0)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM2)
	b.asm.MinpsRegReg(amd64.XMM1, amd64.XMM0)
	b.asm.MinpsRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.OrpsRegReg(amd64.XMM1, amd64.XMM0) // XMM0 = val

	// Restore nanMask into XMM1
	b.asm.MovdquMemReg(regVSP, amd64.XMM1, scratchOff+16)
	// Load canonical NaN (0x7fc00000) into XMM2
	var canonNaN [16]byte
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(canonNaN[i*4:], 0x7fc00000)
	}
	b.loadVectorConstantDirect(canonNaN, amd64.XMM2)

	// Blend: (canonNaN & nanMask) | (~nanMask & val)
	b.asm.AndpsRegReg(amd64.XMM1, amd64.XMM2)
	b.asm.AndnpsRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.OrpsRegReg(amd64.XMM2, amd64.XMM1)

	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorFMax32(inst ir.Inst) {
	scratchOff := int32(b.frameSize())
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	// Save arg0 to virtual stack scratch area
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff)

	// XMM0 = nanMask (UNORD)
	b.asm.CmppsRegReg(amd64.XMM1, amd64.XMM0, 3)
	// Save nanMask to virtual stack scratch area + 16
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff+16)

	// Restore arg0 into XMM0
	b.asm.MovdquMemReg(regVSP, amd64.XMM0, scratchOff)
	// Compute max: maxps(a,b) & maxps(b,a) correctly handles signed zeros (-0.0 & +0.0 = +0.0)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM2)
	b.asm.MaxpsRegReg(amd64.XMM1, amd64.XMM0)
	b.asm.MaxpsRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.AndpsRegReg(amd64.XMM1, amd64.XMM0) // XMM0 = val

	// Restore nanMask into XMM1
	b.asm.MovdquMemReg(regVSP, amd64.XMM1, scratchOff+16)
	// Load canonical NaN (0x7fc00000) into XMM2
	var canonNaN [16]byte
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(canonNaN[i*4:], 0x7fc00000)
	}
	b.loadVectorConstantDirect(canonNaN, amd64.XMM2)

	// Blend: (canonNaN & nanMask) | (~nanMask & val)
	b.asm.AndpsRegReg(amd64.XMM1, amd64.XMM2)
	b.asm.AndnpsRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.OrpsRegReg(amd64.XMM2, amd64.XMM1)

	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorFMin64(inst ir.Inst) {
	scratchOff := int32(b.frameSize())
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	// Save arg0 to virtual stack scratch area
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff)

	// XMM0 = nanMask (UNORD)
	b.asm.CmppdRegReg(amd64.XMM1, amd64.XMM0, 3)
	// Save nanMask to virtual stack scratch area + 16
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff+16)

	// Restore arg0 into XMM0
	b.asm.MovdquMemReg(regVSP, amd64.XMM0, scratchOff)
	// Compute min: minpd(a,b) | minpd(b,a) correctly handles signed zeros (-0.0 | +0.0 = -0.0)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM2)
	b.asm.MinpdRegReg(amd64.XMM1, amd64.XMM0)
	b.asm.MinpdRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.OrpdRegReg(amd64.XMM1, amd64.XMM0) // XMM0 = val

	// Restore nanMask into XMM1
	b.asm.MovdquMemReg(regVSP, amd64.XMM1, scratchOff+16)
	// Load canonical NaN (0x7ff8000000000000) into XMM2
	var canonNaN [16]byte
	for i := 0; i < 2; i++ {
		binary.LittleEndian.PutUint64(canonNaN[i*8:], 0x7ff8000000000000)
	}
	b.loadVectorConstantDirect(canonNaN, amd64.XMM2)

	// Blend: (canonNaN & nanMask) | (~nanMask & val)
	b.asm.AndpdRegReg(amd64.XMM1, amd64.XMM2)
	b.asm.AndnpdRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.OrpdRegReg(amd64.XMM2, amd64.XMM1)

	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorFMax64(inst ir.Inst) {
	scratchOff := int32(b.frameSize())
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	// Save arg0 to virtual stack scratch area
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff)

	// XMM0 = nanMask (UNORD)
	b.asm.CmppdRegReg(amd64.XMM1, amd64.XMM0, 3)
	// Save nanMask to virtual stack scratch area + 16
	b.asm.MovdquRegMem(amd64.XMM0, regVSP, scratchOff+16)

	// Restore arg0 into XMM0
	b.asm.MovdquMemReg(regVSP, amd64.XMM0, scratchOff)
	// Compute max: maxpd(a,b) & maxpd(b,a) correctly handles signed zeros (-0.0 & +0.0 = +0.0)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM2)
	b.asm.MaxpdRegReg(amd64.XMM1, amd64.XMM0)
	b.asm.MaxpdRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.AndpdRegReg(amd64.XMM1, amd64.XMM0) // XMM0 = val

	// Restore nanMask into XMM1
	b.asm.MovdquMemReg(regVSP, amd64.XMM1, scratchOff+16)
	// Load canonical NaN (0x7ff8000000000000) into XMM2
	var canonNaN [16]byte
	for i := 0; i < 2; i++ {
		binary.LittleEndian.PutUint64(canonNaN[i*8:], 0x7ff8000000000000)
	}
	b.loadVectorConstantDirect(canonNaN, amd64.XMM2)

	// Blend: (canonNaN & nanMask) | (~nanMask & val)
	b.asm.AndpdRegReg(amd64.XMM1, amd64.XMM2)
	b.asm.AndnpdRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.OrpdRegReg(amd64.XMM2, amd64.XMM1)

	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorTruncSatF32x4S(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.CmppsRegReg(amd64.XMM0, amd64.XMM1, 0)
	b.asm.AndpsRegReg(amd64.XMM1, amd64.XMM0)

	b.asm.XorpsRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.Cvttps2dqRegReg(amd64.XMM0, amd64.XMM0)

	b.asm.AndpsRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.PsradImm(amd64.XMM1, 31)
	b.asm.PxorRegReg(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorTruncSatF32x4U(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	// Clamp lower bound: turning negative and NaNs into 0.0
	b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
	b.asm.MaxpsRegReg(amd64.XMM1, amd64.XMM0)

	// Clamp upper bound: floats >= 2^32 clamped to 2^32 (0x4f800000)
	b.asm.MovlConst32Reg(int32(math.Float32bits(4294967295.0)), amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM1)
	b.asm.PshufdRegReg(amd64.XMM1, amd64.XMM1, 0)
	b.asm.MinpsRegReg(amd64.XMM1, amd64.XMM0)

	// Lane 0
	b.asm.Cvttss2siqRegReg(amd64.XMM0, amd64.RAX)
	b.asm.MovqRegReg(amd64.RAX, amd64.RDX)
	b.asm.ShrqConstReg(32, amd64.RDX)
	b.asm.SubqRegReg(amd64.RDX, amd64.RAX)

	// Lane 1
	b.asm.PextrdRegReg(amd64.XMM0, amd64.RCX, 1)
	b.asm.MovdRegXmm(amd64.RCX, amd64.XMM1)
	b.asm.Cvttss2siqRegReg(amd64.XMM1, amd64.RCX)
	b.asm.MovqRegReg(amd64.RCX, amd64.RDX)
	b.asm.ShrqConstReg(32, amd64.RDX)
	b.asm.SubqRegReg(amd64.RDX, amd64.RCX)
	b.asm.ShlqConstReg(32, amd64.RCX)
	b.asm.OrqRegReg(amd64.RCX, amd64.RAX) // RAX has low 64 bits (lanes 0, 1)

	// Save low 64 bits into XMM2
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM2)

	// Lane 2
	b.asm.PextrdRegReg(amd64.XMM0, amd64.RCX, 2)
	b.asm.MovdRegXmm(amd64.RCX, amd64.XMM1)
	b.asm.Cvttss2siqRegReg(amd64.XMM1, amd64.RCX)
	b.asm.MovqRegReg(amd64.RCX, amd64.RDX)
	b.asm.ShrqConstReg(32, amd64.RDX)
	b.asm.SubqRegReg(amd64.RDX, amd64.RCX)

	// Lane 3
	b.asm.PextrdRegReg(amd64.XMM0, amd64.RDX, 3)
	b.asm.MovdRegXmm(amd64.RDX, amd64.XMM1)
	b.asm.Cvttss2siqRegReg(amd64.XMM1, amd64.RDX)
	b.asm.MovqRegReg(amd64.RDX, amd64.RAX)
	b.asm.ShrqConstReg(32, amd64.RAX)
	b.asm.SubqRegReg(amd64.RAX, amd64.RDX)
	b.asm.ShlqConstReg(32, amd64.RDX)
	b.asm.OrqRegReg(amd64.RDX, amd64.RCX) // RCX has high 64 bits (lanes 2, 3)

	// Combine into XMM2
	b.asm.PinsrqRegReg(amd64.RCX, amd64.XMM2, 1)
	b.storeVector(amd64.XMM2, inst.Dst)
}

func (b *Backend) emitVectorConvertU32ToF32(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.PsrldImm(amd64.XMM1, 16)

	b.asm.MovlConst32Reg(0xFFFF, amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM2)
	b.asm.PshufdRegReg(amd64.XMM2, amd64.XMM2, 0)
	b.asm.PandRegReg(amd64.XMM2, amd64.XMM0)

	b.asm.Cvtdq2psRegReg(amd64.XMM0, amd64.XMM0)
	b.asm.Cvtdq2psRegReg(amd64.XMM1, amd64.XMM1)

	b.asm.MovlConst32Reg(int32(math.Float32bits(65536.0)), amd64.RAX)
	b.asm.MovdRegXmm(amd64.RAX, amd64.XMM2)
	b.asm.PshufdRegReg(amd64.XMM2, amd64.XMM2, 0)
	b.asm.MulpsRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.AddpsRegReg(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorConvertLowU32ToF64(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.PmovzxdqRegReg(amd64.XMM0, amd64.XMM0)
	b.asm.MovqXmmReg(amd64.XMM0, amd64.RAX)
	b.asm.PextrqRegReg(amd64.XMM0, amd64.RDX, 1)
	b.asm.Cvtsi2sdqRegReg(amd64.RAX, amd64.XMM0)
	b.asm.Cvtsi2sdqRegReg(amd64.RDX, amd64.XMM1)
	b.asm.MovqXmmReg(amd64.XMM1, amd64.RDX)
	b.asm.PinsrqRegReg(amd64.RDX, amd64.XMM0, 1)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorTruncSatF64x2SZero(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.CmppdRegReg(amd64.XMM0, amd64.XMM1, 0)
	b.asm.AndpdRegReg(amd64.XMM1, amd64.XMM0)

	b.asm.MovqConst64Reg(int64(math.Float64bits(2147483647.0)), amd64.RAX)
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM1)
	b.asm.PinsrqRegReg(amd64.RAX, amd64.XMM1, 1)
	b.asm.MinpdRegReg(amd64.XMM1, amd64.XMM0)

	b.asm.MovqConst64Reg(int64(math.Float64bits(-2147483648.0)), amd64.RAX)
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM1)
	b.asm.PinsrqRegReg(amd64.RAX, amd64.XMM1, 1)
	b.asm.MaxpdRegReg(amd64.XMM1, amd64.XMM0)

	b.asm.Cvttpd2dqRegReg(amd64.XMM0, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorTruncSatF64x2UZero(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.PxorRegReg(amd64.XMM1, amd64.XMM1)
	b.asm.MaxpdRegReg(amd64.XMM1, amd64.XMM0)

	b.asm.MovqConst64Reg(int64(math.Float64bits(4294967295.0)), amd64.RAX)
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM1)
	b.asm.PinsrqRegReg(amd64.RAX, amd64.XMM1, 1)
	b.asm.MinpdRegReg(amd64.XMM1, amd64.XMM0)

	b.asm.Cvttsd2siqRegReg(amd64.XMM0, amd64.RAX)
	b.asm.Psrldq(amd64.XMM0, 8)
	b.asm.Cvttsd2siqRegReg(amd64.XMM0, amd64.RDX)

	b.asm.ShlqConstReg(32, amd64.RDX)
	b.asm.OrqRegReg(amd64.RDX, amd64.RAX)
	b.asm.MovqRegXmm(amd64.RAX, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorPopcnt8(inst ir.Inst) {
	// Only the scratch registers XMM0-XMM2 may be used: XMM3 and up hold allocated values.
	b.loadVector(inst.Args[0], amd64.XMM0)
	var mask0F [16]byte
	for i := range mask0F {
		mask0F[i] = 0x0F
	}
	b.loadVectorConstantDirect(mask0F, amd64.XMM2)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.PandRegReg(amd64.XMM2, amd64.XMM0) // low nibbles
	b.asm.PsrlwImm(amd64.XMM1, 4)
	b.asm.PandRegReg(amd64.XMM2, amd64.XMM1) // high nibbles

	lut := [16]byte{0, 1, 1, 2, 1, 2, 2, 3, 1, 2, 2, 3, 2, 3, 3, 4}
	b.loadVectorConstantDirect(lut, amd64.XMM2)
	b.asm.PshufbRegReg(amd64.XMM0, amd64.XMM2) // XMM2 = popcount of the low nibbles
	b.loadVectorConstantDirect(lut, amd64.XMM0)
	b.asm.PshufbRegReg(amd64.XMM1, amd64.XMM0) // XMM0 = popcount of the high nibbles
	b.asm.PaddbRegReg(amd64.XMM0, amd64.XMM2)
	b.storeVector(amd64.XMM2, inst.Dst)
}

func (b *Backend) emitVectorExtmul16(inst ir.Inst, unsigned, high bool) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	if high {
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.Psrldq(amd64.XMM1, 8)
	}
	if unsigned {
		b.asm.PmovzxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.asm.PmovzxbwRegReg(amd64.XMM1, amd64.XMM1)
	} else {
		b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM0)
		b.asm.PmovsxbwRegReg(amd64.XMM1, amd64.XMM1)
	}
	b.asm.PmullwRegReg(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorExtmul32(inst ir.Inst, unsigned, high bool) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	if high {
		b.asm.Psrldq(amd64.XMM0, 8)
		b.asm.Psrldq(amd64.XMM1, 8)
	}
	if unsigned {
		b.asm.PmovzxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.asm.PmovzxwdRegReg(amd64.XMM1, amd64.XMM1)
	} else {
		b.asm.PmovsxwdRegReg(amd64.XMM0, amd64.XMM0)
		b.asm.PmovsxwdRegReg(amd64.XMM1, amd64.XMM1)
	}
	b.asm.PmulldRegReg(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorExtmul64(inst ir.Inst, unsigned, high bool) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	imm := byte(0x10) // low: dw0 -> dw0, dw1 -> dw2
	if high {
		imm = byte(0x32) // high: dw2 -> dw0, dw3 -> dw2
	}
	b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, imm)
	b.asm.PshufdRegReg(amd64.XMM1, amd64.XMM1, imm)
	if unsigned {
		b.asm.PmuludqRegReg(amd64.XMM1, amd64.XMM0)
	} else {
		b.asm.PmuldqRegReg(amd64.XMM1, amd64.XMM0)
	}
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorExtaddPairwise8U(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	var ones [16]byte
	for i := range ones {
		ones[i] = 1
	}
	b.loadVectorConstantDirect(ones, amd64.XMM1)
	b.asm.PmaddubswRegReg(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorExtaddPairwise8S(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.Psrldq(amd64.XMM0, 8)
	b.asm.PmovsxbwRegReg(amd64.XMM0, amd64.XMM0)
	var ones [16]byte
	for i := 0; i < 8; i++ {
		ones[i*2] = 1
	}
	b.loadVectorConstantDirect(ones, amd64.XMM2)
	b.asm.PmaddwdRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.PmaddwdRegReg(amd64.XMM2, amd64.XMM0)
	b.asm.PackssdwRegReg(amd64.XMM0, amd64.XMM1)
	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorExtaddPairwise16S(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	var ones [16]byte
	for i := 0; i < 8; i++ {
		ones[i*2] = 1
	}
	b.loadVectorConstantDirect(ones, amd64.XMM1)
	b.asm.PmaddwdRegReg(amd64.XMM1, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

func (b *Backend) emitVectorExtaddPairwise16U(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.asm.PmovzxwdRegReg(amd64.XMM0, amd64.XMM1)
	b.asm.Psrldq(amd64.XMM0, 8)
	b.asm.PmovzxwdRegReg(amd64.XMM0, amd64.XMM0)
	b.asm.PshufdRegReg(amd64.XMM1, amd64.XMM2, 0xB1)
	b.asm.PadddRegReg(amd64.XMM2, amd64.XMM1)
	b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM2, 0xB1)
	b.asm.PadddRegReg(amd64.XMM2, amd64.XMM0)
	b.asm.PshufdRegReg(amd64.XMM1, amd64.XMM1, 0x88)
	b.asm.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0x88)
	b.asm.PunpcklqdqRegReg(amd64.XMM0, amd64.XMM1)
	b.storeVector(amd64.XMM1, inst.Dst)
}

func (b *Backend) emitVectorQ15MulrSatS(inst ir.Inst) {
	b.loadVector(inst.Args[0], amd64.XMM0)
	b.loadVector(inst.Args[1], amd64.XMM1)
	b.asm.PmulhrswRegReg(amd64.XMM1, amd64.XMM0)
	// PMULHRSW produces 0x8000 when both inputs are -32768 (0x8000).
	// In that case, Wasm saturates to 0x7FFF.
	// Since 0x8000 cannot be produced by any other inputs, we can fix it branchlessly:
	// mask = (XMM0 == 0x8000) ? 0xFFFF : 0x0000
	// result = XMM0 ^ mask (which turns 0x8000 into 0x7FFF, and leaves others unchanged).
	var neg32768 [16]byte
	for i := 0; i < 8; i++ {
		neg32768[i*2] = 0x00
		neg32768[i*2+1] = 0x80
	}
	b.loadVectorConstantDirect(neg32768, amd64.XMM1)
	b.asm.MovdqaRegReg(amd64.XMM0, amd64.XMM2)
	b.asm.PcmpeqwRegReg(amd64.XMM1, amd64.XMM2)
	b.asm.PxorRegReg(amd64.XMM2, amd64.XMM0)
	b.storeVector(amd64.XMM0, inst.Dst)
}

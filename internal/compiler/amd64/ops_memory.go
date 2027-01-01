package amd64

import (
	"math"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/platform"
)

func memoryOpSize(kind ir.InstKind) int64 {
	switch kind {
	case ir.InstI32Load8U, ir.InstI32Load8S, ir.InstI64Load8U, ir.InstI64Load8S,
		ir.InstI32Store8, ir.InstI64Store8:
		return 1
	case ir.InstI32Load16U, ir.InstI32Load16S, ir.InstI64Load16U, ir.InstI64Load16S,
		ir.InstI32Store16, ir.InstI64Store16:
		return 2
	case ir.InstI32Load, ir.InstI64Load32U, ir.InstI64Load32S, ir.InstF32Load,
		ir.InstI32Store, ir.InstI64Store32, ir.InstF32Store:
		return 4
	case ir.InstI64Load, ir.InstF64Load,
		ir.InstI64Store, ir.InstF64Store:
		return 8
	default:
		return 0
	}
}

func (b *Backend) emitMemoryBoundsCheck(addr ir.Arg, addrReg uint8, offset uint64, size int64) {
	req := offset + uint64(size)
	if b.opts.GuardPages && req <= platform.GuardSize {
		return // a 32-bit address plus req lands in the memory or its guard region
	}
	if b.bounds.Covered(addr, req) {
		return
	}
	if req <= math.MaxInt32 {
		b.asm.LeaqMemReg(addrReg, amd64.RCX, int32(req))
	} else {
		b.asm.MovqConst64Reg(int64(req), amd64.RCX)
		b.asm.AddqRegReg(addrReg, amd64.RCX)
	}

	// Bounds check: RCX (addr + offset + size) must be <= env.memLen (stored at abi.OffsetMemLen(%RDI))
	trapOOB := b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds)
	b.asm.CmpqRegMem(amd64.RCX, regEnv, abi.OffsetMemLen)
	b.asm.Ja(trapOOB)
}

func (b *Backend) emitMemoryBoundsCheckConst(effLimit uint64) {
	if b.opts.GuardPages && effLimit <= platform.MemorySpan+platform.GuardSize {
		return
	}
	if b.bounds.CoveredConst(effLimit) {
		return
	}
	b.asm.MovqConst64Reg(int64(effLimit), amd64.RCX)
	trapOOB := b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds)
	b.asm.CmpqRegMem(amd64.RCX, regEnv, abi.OffsetMemLen)
	b.asm.Ja(trapOOB)
}

func (b *Backend) assembleMemoryLoad(inst ir.Inst) {
	dst := inst.Dst
	addr := inst.Args[0]
	offset := uint64(uint32(inst.Args[1].Value))
	size := memoryOpSize(inst.Kind)

	dstPhys, dstPromoted := b.ra.GetPhys(dst)
	dstReg := uint8(amd64.RAX)
	if dstPromoted {
		dstReg = dstPhys
	}

	if addr.Kind == ir.ArgReg {
		addrPhys, addrPromoted := b.ra.GetPhys(addr)
		addrReg := uint8(amd64.RAX)
		if addrPromoted {
			addrReg = addrPhys
		} else {
			b.loadReg32(addr, amd64.RAX) // zero-extends 32-bit addr to 64-bit RAX
		}

		// Bounds check: [addrReg + offset + size] <= env.memLen
		b.emitMemoryBoundsCheck(addr, addrReg, offset, size)

		var disp int32
		if offset <= math.MaxInt32 {
			disp = int32(offset)
		} else {
			b.asm.MovqConst64Reg(int64(offset), amd64.RCX)
			b.asm.AddqRegReg(addrReg, amd64.RCX)
			addrReg = amd64.RCX
			disp = 0
		}

		// Load directly from [RBX + addrReg + disp] into dstReg
		switch inst.Kind {
		case ir.InstI32Load:
			b.asm.MovlMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI64Load:
			b.asm.MovqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI32Load8U:
			b.asm.MovzbqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI64Load8U:
			b.asm.MovzbqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI32Load8S:
			b.asm.MovsblMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI64Load8S:
			b.asm.MovsbqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI32Load16U:
			b.asm.MovzwqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI64Load16U:
			b.asm.MovzwqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI32Load16S:
			b.asm.MovswlMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI64Load16S:
			b.asm.MovswqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstI64Load32U:
			b.asm.MovlMemindexDispReg(amd64.RBX, addrReg, dstReg, disp) // zero-extends to 64-bit dstReg
		case ir.InstI64Load32S:
			b.asm.MovlqsxMemindexDispReg(amd64.RBX, addrReg, dstReg, disp) // sign-extends to 64-bit dstReg
		case ir.InstF32Load:
			b.asm.MovlMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		case ir.InstF64Load:
			b.asm.MovqMemindexDispReg(amd64.RBX, addrReg, dstReg, disp)
		default:
			panic(unsupported(inst))
		}
	} else {
		// Constant address: effOffset = uint64(uint32(addr.Value)) + offset
		effOffset := uint64(uint32(addr.Value)) + offset
		b.emitMemoryBoundsCheckConst(effOffset + uint64(size))

		if effOffset <= math.MaxInt32 {
			disp := int32(effOffset)
			switch inst.Kind {
			case ir.InstI32Load:
				b.asm.MovlMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI64Load:
				b.asm.MovqMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI32Load8U:
				b.asm.MovzbqMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI64Load8U:
				b.asm.MovzbqMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI32Load8S:
				b.asm.MovsblMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI64Load8S:
				b.asm.MovsbqMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI32Load16U:
				b.asm.MovzwqMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI64Load16U:
				b.asm.MovzwqMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI32Load16S:
				b.asm.MovswlMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI64Load16S:
				b.asm.MovswqMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI64Load32U:
				b.asm.MovlMemReg(amd64.RBX, dstReg, disp)
			case ir.InstI64Load32S:
				b.asm.MovlqsxMemReg(amd64.RBX, dstReg, disp)
			case ir.InstF32Load:
				b.asm.MovlMemReg(amd64.RBX, dstReg, disp)
			case ir.InstF64Load:
				b.asm.MovqMemReg(amd64.RBX, dstReg, disp)
			default:
				panic(unsupported(inst))
			}
		} else {
			b.asm.MovqConst64Reg(int64(effOffset), amd64.RAX)
			switch inst.Kind {
			case ir.InstI32Load:
				b.asm.MovlMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI64Load:
				b.asm.MovqMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI32Load8U, ir.InstI64Load8U:
				b.asm.MovzbqMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI32Load8S:
				b.asm.MovsblMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI64Load8S:
				b.asm.MovsbqMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI32Load16U, ir.InstI64Load16U:
				b.asm.MovzwqMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI32Load16S:
				b.asm.MovswlMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI64Load16S:
				b.asm.MovswqMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI64Load32U:
				b.asm.MovlMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstI64Load32S:
				b.asm.MovlqsxMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstF32Load:
				b.asm.MovlMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			case ir.InstF64Load:
				b.asm.MovqMemindexDispReg(amd64.RBX, amd64.RAX, dstReg, 0)
			default:
				panic(unsupported(inst))
			}
		}
	}

	// If not promoted, store from dstReg (RAX) into frame slot on virtual stack
	if !dstPromoted {
		switch inst.Kind {
		case ir.InstI32Load, ir.InstI32Load8U, ir.InstI32Load8S, ir.InstI32Load16U, ir.InstI32Load16S, ir.InstF32Load:
			b.storeReg32(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), false)
		case ir.InstI64Load, ir.InstI64Load8U, ir.InstI64Load8S, ir.InstI64Load16U, ir.InstI64Load16S, ir.InstI64Load32U, ir.InstI64Load32S, ir.InstF64Load:
			b.storeReg64(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), true)
		}
	}

}

func (b *Backend) assembleMemoryStore(inst ir.Inst) {
	addr := inst.Args[0]
	offset := uint64(uint32(inst.Args[1].Value))
	val := inst.Args[2]
	size := memoryOpSize(inst.Kind)

	// A constant that fits the store's immediate is stored as one.
	imm, immOK := int64(0), false
	if val.Kind != ir.ArgReg {
		switch inst.Kind {
		case ir.InstI32Store8, ir.InstI64Store8:
			imm, immOK = int64(int8(val.Value)), true
		case ir.InstI32Store16, ir.InstI64Store16:
			imm, immOK = int64(int16(val.Value)), true
		case ir.InstI32Store, ir.InstI64Store32, ir.InstF32Store:
			imm, immOK = int64(int32(val.Value)), true
		case ir.InstI64Store, ir.InstF64Store:
			imm, immOK = val.Value, fits32bit(val.Value)
		}
	}
	valPhys, valPromoted := b.ra.GetPhys(val)
	valReg := uint8(amd64.RDX)
	if valPromoted {
		valReg = valPhys
	} else if !immOK {
		switch inst.Kind {
		case ir.InstI32Store, ir.InstI32Store8, ir.InstI32Store16, ir.InstF32Store:
			b.loadReg32(val, amd64.RDX)
		case ir.InstI64Store, ir.InstI64Store8, ir.InstI64Store16, ir.InstI64Store32, ir.InstF64Store:
			b.loadReg64(val, amd64.RDX)
		}
	}

	if addr.Kind == ir.ArgReg {
		addrPhys, addrPromoted := b.ra.GetPhys(addr)
		addrReg := uint8(amd64.RAX)
		if addrPromoted {
			addrReg = addrPhys
		} else {
			b.loadReg32(addr, amd64.RAX) // zero-extends 32-bit addr to 64-bit RAX
		}

		// Bounds check: [addrReg + offset + size] <= env.memLen
		b.emitMemoryBoundsCheck(addr, addrReg, offset, size)

		var disp int32
		if offset <= math.MaxInt32 {
			disp = int32(offset)
		} else {
			b.asm.MovqConst64Reg(int64(offset), amd64.RCX)
			b.asm.AddqRegReg(addrReg, amd64.RCX)
			addrReg = amd64.RCX
			disp = 0
		}

		switch {
		case immOK && (inst.Kind == ir.InstI32Store8 || inst.Kind == ir.InstI64Store8):
			b.asm.MovbConst8MemindexDisp(int8(imm), amd64.RBX, addrReg, disp)
		case immOK && (inst.Kind == ir.InstI32Store16 || inst.Kind == ir.InstI64Store16):
			b.asm.MovwConst16MemindexDisp(int16(imm), amd64.RBX, addrReg, disp)
		case immOK && (inst.Kind == ir.InstI64Store || inst.Kind == ir.InstF64Store):
			b.asm.MovqConst32MemindexDisp(int32(imm), amd64.RBX, addrReg, disp)
		case immOK:
			b.asm.MovlConst32MemindexDisp(int32(imm), amd64.RBX, addrReg, disp)
		case inst.Kind == ir.InstI32Store8 || inst.Kind == ir.InstI64Store8:
			b.asm.MovbRegMemindexDisp(valReg, amd64.RBX, addrReg, disp)
		case inst.Kind == ir.InstI32Store16 || inst.Kind == ir.InstI64Store16:
			b.asm.MovwRegMemindexDisp(valReg, amd64.RBX, addrReg, disp)
		case inst.Kind == ir.InstI32Store || inst.Kind == ir.InstI64Store32 || inst.Kind == ir.InstF32Store:
			b.asm.MovlRegMemindexDisp(valReg, amd64.RBX, addrReg, disp)
		case inst.Kind == ir.InstI64Store || inst.Kind == ir.InstF64Store:
			b.asm.MovqRegMemindexDisp(valReg, amd64.RBX, addrReg, disp)
		default:
			panic(unsupported(inst))
		}
	} else {
		// Constant address: effOffset = uint64(uint32(addr.Value)) + offset
		effOffset := uint64(uint32(addr.Value)) + offset
		b.emitMemoryBoundsCheckConst(effOffset + uint64(size))

		if effOffset <= math.MaxInt32 {
			disp := int32(effOffset)
			switch {
			case immOK && (inst.Kind == ir.InstI32Store8 || inst.Kind == ir.InstI64Store8):
				b.asm.MovbConst8Mem(int8(imm), amd64.RBX, disp)
			case immOK && (inst.Kind == ir.InstI32Store16 || inst.Kind == ir.InstI64Store16):
				b.asm.MovwConst16Mem(int16(imm), amd64.RBX, disp)
			case immOK && (inst.Kind == ir.InstI64Store || inst.Kind == ir.InstF64Store):
				b.asm.MovqConst32Mem(int32(imm), amd64.RBX, disp)
			case immOK:
				b.asm.MovlConst32Mem(int32(imm), amd64.RBX, disp)
			case inst.Kind == ir.InstI32Store8 || inst.Kind == ir.InstI64Store8:
				b.asm.MovbRegMem(valReg, amd64.RBX, disp)
			case inst.Kind == ir.InstI32Store16 || inst.Kind == ir.InstI64Store16:
				b.asm.MovwRegMem(valReg, amd64.RBX, disp)
			case inst.Kind == ir.InstI32Store || inst.Kind == ir.InstI64Store32 || inst.Kind == ir.InstF32Store:
				b.asm.MovlRegMem(valReg, amd64.RBX, disp)
			case inst.Kind == ir.InstI64Store || inst.Kind == ir.InstF64Store:
				b.asm.MovqRegMem(valReg, amd64.RBX, disp)
			default:
				panic(unsupported(inst))
			}
		} else {
			b.asm.MovqConst64Reg(int64(effOffset), amd64.RAX)
			switch {
			case immOK && (inst.Kind == ir.InstI32Store8 || inst.Kind == ir.InstI64Store8):
				b.asm.MovbConst8MemindexDisp(int8(imm), amd64.RBX, amd64.RAX, 0)
			case immOK && (inst.Kind == ir.InstI32Store16 || inst.Kind == ir.InstI64Store16):
				b.asm.MovwConst16MemindexDisp(int16(imm), amd64.RBX, amd64.RAX, 0)
			case immOK && (inst.Kind == ir.InstI64Store || inst.Kind == ir.InstF64Store):
				b.asm.MovqConst32MemindexDisp(int32(imm), amd64.RBX, amd64.RAX, 0)
			case immOK:
				b.asm.MovlConst32MemindexDisp(int32(imm), amd64.RBX, amd64.RAX, 0)
			case inst.Kind == ir.InstI32Store8 || inst.Kind == ir.InstI64Store8:
				b.asm.MovbRegMemindexDisp(valReg, amd64.RBX, amd64.RAX, 0)
			case inst.Kind == ir.InstI32Store16 || inst.Kind == ir.InstI64Store16:
				b.asm.MovwRegMemindexDisp(valReg, amd64.RBX, amd64.RAX, 0)
			case inst.Kind == ir.InstI32Store || inst.Kind == ir.InstI64Store32 || inst.Kind == ir.InstF32Store:
				b.asm.MovlRegMemindexDisp(valReg, amd64.RBX, amd64.RAX, 0)
			case inst.Kind == ir.InstI64Store || inst.Kind == ir.InstF64Store:
				b.asm.MovqRegMemindexDisp(valReg, amd64.RBX, amd64.RAX, 0)
			default:
				panic(unsupported(inst))
			}
		}
	}

}

func (b *Backend) assembleMemoryControl(instIdx int, inst ir.Inst) {
	dst := inst.Dst

	switch inst.Kind {
	case ir.InstMemorySize:
		// memLen is at abi.OffsetMemLen(RDI). memLen >> 16 is the page count.
		b.asm.MovqMemReg(regEnv, amd64.RAX, abi.OffsetMemLen)
		b.asm.ShrqConstReg(16, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
		return

	case ir.InstMemoryGrow:
		delta := inst.Args[0]
		frameSize := b.frameSize()

		// Go returns the previous page count in RAX.
		b.emitRuntimeExit(instIdx, abi.TrapCodeMemoryGrow, frameSize, func() {
			b.emitArgToFrame(delta, int32(frameSize))
		})

		// Reload linear memory base pointer in case growing memory reallocated the underlying slice
		b.asm.MovqMemReg(regEnv, amd64.RBX, abi.OffsetMemBase)

		// Save previous page count in RAX to dst
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
		return
	}

	panic(unsupported(inst))
}

func (b *Backend) emitArgToFrame(arg ir.Arg, disp int32) {
	switch arg.Kind {
	case ir.ArgIntConst:
		b.asm.MovqConst64Reg(arg.Value, amd64.RAX)
		b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
	case ir.ArgReg:
		b.loadReg32(arg, amd64.RAX)
		b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
	}
}

func (b *Backend) assembleMemoryBulk(instIdx int, inst ir.Inst) {
	// Frame size is 16 bytes per every stack slot + 16-byte alignment
	frameSize := b.frameSize()

	var trapCode abi.TrapCode
	numArgs := 3
	switch inst.Kind {
	case ir.InstMemoryCopy:
		b.emitMemoryCopy(inst)
		return
	case ir.InstMemoryFill:
		b.emitMemoryFill(inst)
		return
	case ir.InstMemoryInit:
		trapCode, numArgs = abi.TrapCodeMemoryInit, 4
	case ir.InstDataDrop:
		trapCode, numArgs = abi.TrapCodeDataDrop, 1
	default:
		panic(unsupported(inst))
	}

	// Go returns its result in RAX.
	b.emitRuntimeExit(instIdx, trapCode, frameSize, func() {
		for i, a := range inst.Args[:numArgs] {
			b.emitArgToFrame(a, int32(frameSize+8*i))
		}
	})

	// Trap check: RAX == 1 on success, 0 on trap (data.drop doesn't trap)
	if inst.Kind != ir.InstDataDrop {
		trapOOB := b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds)
		b.asm.TestlRegReg(amd64.RAX, amd64.RAX)
		b.asm.Je(trapOOB)
	}

}

// assembleTableOp leaves a table operation to Go (see vm.TableOpGet and the rest): its
// arguments are written as 64-bit words, and the result, if any, comes back in RAX. An
// operation out of bounds traps in Go.
func (b *Backend) assembleTableOp(instIdx int, inst ir.Inst) {
	frameSize := b.frameSize()
	b.emitRuntimeExit(instIdx, abi.TrapCodeTableOp, frameSize, func() {
		for i, a := range inst.Args {
			disp := int32(frameSize + 8*i)
			switch a.Kind {
			case ir.ArgIntConst:
				b.asm.MovqConst64Reg(a.Value, amd64.RAX)
			default:
				b.loadReg64(a, amd64.RAX)
			}
			b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
		}
	})
	if inst.Dst.Kind != 0 {
		b.storeReg64(amd64.RAX, inst.Dst)
		b.setRaxReg(int32(inst.Dst.Value), true)
	}
}

func (b *Backend) assembleGlobal(inst ir.Inst) {
	gIdx := inst.Args[0].Value
	disp := int32(gIdx * 16)

	// Load globals pointer from abi.OffsetGlobals(%RDI) into RAX
	b.asm.MovqMemReg(regEnv, amd64.RAX, abi.OffsetGlobals)

	switch inst.Kind {
	case ir.InstGlobalGet32:
		if floatPhys, ok := b.ra.GetFloatPhys(inst.Dst); ok {
			b.asm.MovssMemReg(amd64.RAX, floatPhys, disp)
			return
		}
		b.asm.MovlMemReg(amd64.RAX, amd64.RAX, disp)
		b.storeReg32(amd64.RAX, inst.Dst)
		return

	case ir.InstGlobalGet64:
		if floatPhys, ok := b.ra.GetFloatPhys(inst.Dst); ok {
			b.asm.MovsdMemReg(amd64.RAX, floatPhys, disp)
			return
		}
		b.asm.MovqMemReg(amd64.RAX, amd64.RAX, disp)
		b.storeReg64(amd64.RAX, inst.Dst)
		return

	case ir.InstGlobalGet128:
		b.asm.MovdquMemReg(amd64.RAX, amd64.XMM0, disp)
		b.storeVector(amd64.XMM0, inst.Dst)
		return

	case ir.InstGlobalSet32:
		val := inst.Args[1]
		if floatPhys, ok := b.ra.GetFloatPhys(val); ok {
			b.asm.MovssRegMem(floatPhys, amd64.RAX, disp)
			return
		}
		b.loadReg32(val, amd64.RDX)
		b.asm.MovlRegMem(amd64.RDX, amd64.RAX, disp)
		return

	case ir.InstGlobalSet64:
		val := inst.Args[1]
		if floatPhys, ok := b.ra.GetFloatPhys(val); ok {
			b.asm.MovsdRegMem(floatPhys, amd64.RAX, disp)
			return
		}
		b.loadReg64(val, amd64.RDX)
		b.asm.MovqRegMem(amd64.RDX, amd64.RAX, disp)
		return

	case ir.InstGlobalSet128:
		val := inst.Args[1]
		b.loadVector(val, amd64.XMM0)
		b.asm.MovdquRegMem(amd64.XMM0, amd64.RAX, disp)
		return
	}

	panic(unsupported(inst))
}

// memory.copy and memory.fill are inline: C compiles every struct copy and memset to
// them, and SQLite ran one to three of them a row, each an exit to Go that also spilled
// the registers around it. The bounds are checked first, since the operation must
// trap without writing anything (a guard region does not help: it would fault
// halfway). Then a length up to 32 bytes is two overlapping moves, 16, 8 or 4 bytes
// each, that between them cover any length in their range; both loads happen before
// either store, so an overlap of source and destination needs no direction check.
// Longer lengths, and the one to three bytes below the moves, use rep movsb and rep
// stosb, which are fast on every recent core, backward when the destination overlaps
// the source from above. Only RAX, RCX, RDX and XMM0-XMM2 are written (RSI and RDI,
// which the string instructions use, are saved in XMM registers), so the register
// allocator need not treat the instruction as a call.

// bulkBounds loads the operands and traps unless [off, off+n) is in memory, for each
// off given (RCX = n, each register = off, zero-extended), then makes each one an
// address. A constant n is returned for the emitter to pick its case at compile time.
func (b *Backend) bulkBounds(n ir.Arg, offs ...struct {
	arg ir.Arg
	reg uint8
}) (constN int64) {
	constN = -1
	if n.Kind == ir.ArgIntConst {
		constN = int64(uint32(n.Value))
	}
	trap := b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds)
	b.loadReg32(n, amd64.RCX)
	for _, o := range offs {
		b.loadReg32(o.arg, o.reg)
		b.asm.AddqRegReg(amd64.RCX, o.reg)
		b.asm.CmpqRegMem(o.reg, regEnv, abi.OffsetMemLen)
		b.asm.Ja(trap)
		b.asm.SubqRegReg(amd64.RCX, o.reg)
		b.asm.AddqRegReg(regMem, o.reg)
	}
	return constN
}

// bulkCase says which moves copy or fill n bytes (see emitMemoryCopy).
type bulkCase uint8

const (
	bulkNone  bulkCase = iota // n == 0
	bulkBytes                 // 1 to 3: the string instructions
	bulk4                     // 4 to 7: two 4-byte moves
	bulk8                     // 8 to 15: two 8-byte moves
	bulk16                    // 16 to 32: two 16-byte moves
	bulkBig                   // more: the string instructions
)

func bulkCaseOf(n int64) bulkCase {
	switch {
	case n == 0:
		return bulkNone
	case n < 4:
		return bulkBytes
	case n < 8:
		return bulk4
	case n < 16:
		return bulk8
	case n <= 32:
		return bulk16
	}
	return bulkBig
}

// emitBulkCases emits the compare-and-branch tree over RCX that dispatches to the
// cases, calling emit for each, or just the one for a constant n. done is the label
// after the operation.
func (b *Backend) emitBulkCases(constN int64, done int64, emit func(bulkCase)) {
	if constN >= 0 {
		emit(bulkCaseOf(constN))
		return
	}
	a := b.asm
	big, lt16, lt8, lt4 := b.nextLabel(), b.nextLabel(), b.nextLabel(), b.nextLabel()
	a.CmpqConstReg(32, amd64.RCX)
	a.Ja(big)
	a.CmpqConstReg(16, amd64.RCX)
	a.Jb(lt16)
	emit(bulk16)
	a.Jmp(done)
	a.Label(lt16)
	a.CmpqConstReg(8, amd64.RCX)
	a.Jb(lt8)
	emit(bulk8)
	a.Jmp(done)
	a.Label(lt8)
	a.CmpqConstReg(4, amd64.RCX)
	a.Jb(lt4)
	emit(bulk4)
	a.Jmp(done)
	a.Label(lt4)
	a.TestqRegReg(amd64.RCX, amd64.RCX)
	a.Je(done)
	a.Label(big)
	emit(bulkBig) // 1 to 3 bytes too
}

// emitMemoryCopy emits memory.copy dst src n (see the comment above bulkBounds).
func (b *Backend) emitMemoryCopy(inst ir.Inst) {
	a := b.asm
	dst, src, n := inst.Args[0], inst.Args[1], inst.Args[2]
	constN := b.bulkBounds(n, struct {
		arg ir.Arg
		reg uint8
	}{src, amd64.RAX}, struct {
		arg ir.Arg
		reg uint8
	}{dst, amd64.RDX})
	// RAX = source address, RDX = destination address, RCX = n.
	done := b.nextLabel()
	b.emitBulkCases(constN, done, func(c bulkCase) {
		switch c {
		case bulkNone:
		case bulk16:
			a.MovdquMemReg(amd64.RAX, amd64.XMM0, 0)
			a.AddqRegReg(amd64.RCX, amd64.RAX)
			a.MovdquMemReg(amd64.RAX, amd64.XMM1, -16)
			a.MovdquRegMem(amd64.XMM0, amd64.RDX, 0)
			a.AddqRegReg(amd64.RCX, amd64.RDX)
			a.MovdquRegMem(amd64.XMM1, amd64.RDX, -16)
		case bulk8:
			a.MovsdMemReg(amd64.RAX, amd64.XMM0, 0)
			a.AddqRegReg(amd64.RCX, amd64.RAX)
			a.MovsdMemReg(amd64.RAX, amd64.XMM1, -8)
			a.MovsdRegMem(amd64.XMM0, amd64.RDX, 0)
			a.AddqRegReg(amd64.RCX, amd64.RDX)
			a.MovsdRegMem(amd64.XMM1, amd64.RDX, -8)
		case bulk4:
			a.MovssMemReg(amd64.RAX, amd64.XMM0, 0)
			a.AddqRegReg(amd64.RCX, amd64.RAX)
			a.MovssMemReg(amd64.RAX, amd64.XMM1, -4)
			a.MovssRegMem(amd64.XMM0, amd64.RDX, 0)
			a.AddqRegReg(amd64.RCX, amd64.RDX)
			a.MovssRegMem(amd64.XMM1, amd64.RDX, -4)
		case bulkBytes, bulkBig:
			// Backward when the destination starts inside the source, so that no
			// byte is overwritten before it is read: that is when dst-src, unsigned,
			// is less than n.
			forward, restore, strings := b.nextLabel(), b.nextLabel(), b.nextLabel()
			a.SubqRegReg(amd64.RAX, amd64.RDX)
			a.CmpqRegReg(amd64.RDX, amd64.RCX)
			a.LeaqSIBDispReg(amd64.RDX, amd64.RAX, amd64.RDX, 1, 0) // keeps the flags
			a.Jae(forward)
			if c == bulkBig {
				// 16 bytes at a time from the end, each read before the bytes above it
				// are written, and last the first 16, read before anything was
				// written. A backward rep movsb has no fast path in the processor:
				// it took a third of the time of SQLite's sqlite3BtreeInsert.
				loop := b.nextLabel()
				a.CmpqConstReg(16, amd64.RCX)
				a.Jb(strings) // 1 to 3 bytes
				a.MovdquMemReg(amd64.RAX, amd64.XMM1, 0)
				a.AddqRegReg(amd64.RCX, amd64.RAX)
				a.AddqRegReg(amd64.RCX, amd64.RDX)
				a.Label(loop)
				a.MovdquMemReg(amd64.RAX, amd64.XMM0, -16)
				a.MovdquRegMem(amd64.XMM0, amd64.RDX, -16)
				a.AddqConstReg(-16, amd64.RAX)
				a.AddqConstReg(-16, amd64.RDX)
				a.AddqConstReg(-16, amd64.RCX)
				a.CmpqConstReg(16, amd64.RCX)
				a.Ja(loop)
				a.SubqRegReg(amd64.RCX, amd64.RDX) // 1 to 16 bytes are left
				a.MovdquRegMem(amd64.XMM1, amd64.RDX, 0)
				a.Jmp(done)
			}
			// rep movsb from RSI to RDI.
			a.Label(strings)
			a.MovqRegXmm(regVSP, amd64.XMM0)
			a.MovqRegXmm(regEnv, amd64.XMM1)
			a.LeaqSIBDispReg(amd64.RAX, amd64.RCX, regVSP, 1, -1)
			a.LeaqSIBDispReg(amd64.RDX, amd64.RCX, regEnv, 1, -1)
			a.Std()
			a.RepMovsb()
			a.Cld()
			a.Jmp(restore)
			a.Label(forward)
			a.MovqRegXmm(regVSP, amd64.XMM0)
			a.MovqRegXmm(regEnv, amd64.XMM1)
			a.MovqRegReg(amd64.RAX, regVSP)
			a.MovqRegReg(amd64.RDX, regEnv)
			a.RepMovsb()
			a.Label(restore)
			a.MovqXmmReg(amd64.XMM0, regVSP)
			a.MovqXmmReg(amd64.XMM1, regEnv)
		}
	})
	a.Label(done)
}

// emitMemoryFill emits memory.fill dst val n (see the comment above bulkBounds).
func (b *Backend) emitMemoryFill(inst ir.Inst) {
	a := b.asm
	dst, val, n := inst.Args[0], inst.Args[1], inst.Args[2]
	constN := b.bulkBounds(n, struct {
		arg ir.Arg
		reg uint8
	}{dst, amd64.RDX})
	// RDX = destination address, RCX = n, RAX = the byte, XMM0 = 16 of it.
	b.loadReg32(val, amd64.RAX)
	if constN != 0 {
		a.MovdRegXmm(amd64.RAX, amd64.XMM0)
		a.PunpcklbwRegReg(amd64.XMM0, amd64.XMM0)
		a.PunpcklwdRegReg(amd64.XMM0, amd64.XMM0)
		a.PshufdRegReg(amd64.XMM0, amd64.XMM0, 0)
	}
	done := b.nextLabel()
	b.emitBulkCases(constN, done, func(c bulkCase) {
		switch c {
		case bulkNone:
		case bulk16:
			a.MovdquRegMem(amd64.XMM0, amd64.RDX, 0)
			a.AddqRegReg(amd64.RCX, amd64.RDX)
			a.MovdquRegMem(amd64.XMM0, amd64.RDX, -16)
		case bulk8:
			a.MovsdRegMem(amd64.XMM0, amd64.RDX, 0)
			a.AddqRegReg(amd64.RCX, amd64.RDX)
			a.MovsdRegMem(amd64.XMM0, amd64.RDX, -8)
		case bulk4:
			a.MovssRegMem(amd64.XMM0, amd64.RDX, 0)
			a.AddqRegReg(amd64.RCX, amd64.RDX)
			a.MovssRegMem(amd64.XMM0, amd64.RDX, -4)
		case bulkBytes, bulkBig:
			a.MovqRegXmm(regEnv, amd64.XMM1)
			a.MovqRegReg(amd64.RDX, regEnv)
			a.RepStosb() // AL is the byte
			a.MovqXmmReg(amd64.XMM1, regEnv)
		}
	})
	a.Label(done)
}

package amd64

import (
	"fmt"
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

// memOperand checks the bounds of the size bytes at addr+offset and returns them as an
// operand. It writes RAX and RCX only, and the operand may be based on either.
func (b *Backend) memOperand(addr ir.Arg, offset uint64, size int64) amd64.Mem {
	if addr.Kind != ir.ArgReg {
		offset += uint64(uint32(addr.Value))
		b.emitMemoryBoundsCheckConst(offset + uint64(size))
		if offset <= math.MaxInt32 {
			return amd64.Mem{Base: regMem, Disp: int32(offset)}
		}
		b.asm.MovqConst64Reg(int64(offset), amd64.RAX)
		return amd64.Mem{Base: regMem, Index: amd64.RAX, Indexed: true}
	}

	addrReg, promoted := b.ra.GetPhys(addr)
	if !promoted {
		addrReg = amd64.RAX
		b.loadReg32(addr, addrReg) // zero-extends to 64 bits, as an allocated i32 is
	}
	b.emitMemoryBoundsCheck(addr, addrReg, offset, size)
	if offset <= math.MaxInt32 {
		return amd64.Mem{Base: regMem, Index: addrReg, Indexed: true, Disp: int32(offset)}
	}
	b.asm.MovqConst64Reg(int64(offset), amd64.RCX)
	b.asm.AddqRegReg(addrReg, amd64.RCX)
	return amd64.Mem{Base: regMem, Index: amd64.RCX, Indexed: true}
}

// memOp returns the operation a load or store does on a general-purpose register. A
// float has the bits of the integer of its size (see xmmMemOp for the other way).
func memOp(kind ir.InstKind) amd64.MemOp {
	switch kind {
	case ir.InstI32Load8U, ir.InstI64Load8U, ir.InstI32Store8, ir.InstI64Store8:
		return amd64.Mem8U
	case ir.InstI32Load8S:
		return amd64.Mem8S32
	case ir.InstI64Load8S:
		return amd64.Mem8S64
	case ir.InstI32Load16U, ir.InstI64Load16U, ir.InstI32Store16, ir.InstI64Store16:
		return amd64.Mem16U
	case ir.InstI32Load16S:
		return amd64.Mem16S32
	case ir.InstI64Load16S:
		return amd64.Mem16S64
	case ir.InstI32Load, ir.InstF32Load, ir.InstI64Load32U,
		ir.InstI32Store, ir.InstF32Store, ir.InstI64Store32:
		return amd64.Mem32
	case ir.InstI64Load32S:
		return amd64.Mem32S64
	case ir.InstI64Load, ir.InstF64Load, ir.InstI64Store, ir.InstF64Store:
		return amd64.Mem64
	}
	panic(fmt.Sprintf("amd64: %v is not a load or a store", kind))
}

// xmmMemOp is memOp for a float load or store on an XMM register.
func xmmMemOp(kind ir.InstKind) amd64.MemOp {
	if kind == ir.InstF64Load || kind == ir.InstF64Store {
		return amd64.MemF64
	}
	return amd64.MemF32
}

func (b *Backend) assembleMemoryLoad(inst ir.Inst) {
	dst := inst.Dst
	m := b.memOperand(inst.Args[0], uint64(uint32(inst.Args[1].Value)), memoryOpSize(inst.Kind))

	if phys, ok := b.ra.GetPhys(dst); ok {
		b.asm.Load(memOp(inst.Kind), m, phys)
		return
	}
	if phys, ok := b.ra.GetFloatPhys(dst); ok {
		b.asm.Load(xmmMemOp(inst.Kind), m, phys)
		return
	}
	b.asm.Load(memOp(inst.Kind), m, amd64.RAX)
	switch inst.Kind {
	case ir.InstI32Load, ir.InstI32Load8U, ir.InstI32Load8S, ir.InstI32Load16U, ir.InstI32Load16S, ir.InstF32Load:
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	default:
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)
	}
}

func (b *Backend) assembleMemoryStore(inst ir.Inst) {
	offset := uint64(uint32(inst.Args[1].Value))
	val := inst.Args[2]
	op, size := memOp(inst.Kind), memoryOpSize(inst.Kind)

	// A constant that fits the store's immediate is stored as one.
	if val.Kind != ir.ArgReg && (size < 8 || fits32bit(val.Value)) {
		b.asm.StoreConst(op, int32(val.Value), b.memOperand(inst.Args[0], offset, size))
		return
	}
	if phys, ok := b.ra.GetFloatPhys(val); ok {
		b.asm.Store(xmmMemOp(inst.Kind), phys, b.memOperand(inst.Args[0], offset, size))
		return
	}
	valReg, promoted := b.ra.GetPhys(val)
	if !promoted {
		valReg = amd64.RDX
		switch inst.Kind {
		case ir.InstI32Store, ir.InstI32Store8, ir.InstI32Store16, ir.InstF32Store:
			b.loadReg32(val, valReg)
		default:
			b.loadReg64(val, valReg)
		}
	}
	b.asm.Store(op, valReg, b.memOperand(inst.Args[0], offset, size))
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
	case ir.InstMemoryCopy, ir.InstTryMemoryCopy:
		b.emitMemoryCopy(inst)
		return
	case ir.InstMemoryFill, ir.InstTryMemoryFill:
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
		d := b.xmmDst(inst.Dst)
		b.asm.MovdquMemReg(amd64.RAX, d, disp)
		b.storeVector(d, inst.Dst)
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
		b.asm.MovdquRegMem(b.vectorSrc(val, amd64.XMM0), amd64.RAX, disp)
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
// either store, so an overlap of source and destination needs no direction check. One to
// three bytes are moved the same way, in bytes and 2-byte words. Longer lengths use a
// loop of 32 bytes, backward when the destination overlaps the source from above, and
// forward above bulkLoopMax rep movsb and rep stosb: those are slow to start, and then
// move more at a time than the loop.
// Only RAX, RCX, RDX and XMM0-XMM2 are written (RSI and RDI, which the string
// instructions use, are saved in XMM registers), so the register allocator need not
// treat the instruction as a call.

// bulkLoopMax is the longest copy or fill done with a loop. Measured on an i5-13400F,
// the string instructions catch up with the loop at about 1 KB.
const bulkLoopMax = 1024

// bulkBounds loads the operands and goes to fail unless [off, off+n) is in memory, for each
// off given (RCX = n, each register = off, zero-extended), then makes each one an
// address. A constant n is returned for the emitter to pick its case at compile time.
func (b *Backend) bulkBounds(fail int64, n ir.Arg, offs ...struct {
	arg ir.Arg
	reg uint8
}) (constN int64) {
	constN = -1
	if n.Kind == ir.ArgIntConst {
		constN = int64(uint32(n.Value))
	}
	b.loadReg32(n, amd64.RCX)
	for _, o := range offs {
		b.loadReg32(o.arg, o.reg)
		b.asm.AddqRegReg(amd64.RCX, o.reg)
		b.asm.CmpqRegMem(o.reg, regEnv, abi.OffsetMemLen)
		b.asm.Ja(fail)
		b.asm.SubqRegReg(amd64.RCX, o.reg)
		b.asm.AddqRegReg(regMem, o.reg)
	}
	return constN
}

// bulkFail returns the label a bulk instruction goes to when it is out of bounds, and
// whether it is one of the two that try.
func (b *Backend) bulkFail(inst ir.Inst) (fail int64, try bool) {
	if inst.Kind == ir.InstTryMemoryCopy || inst.Kind == ir.InstTryMemoryFill {
		return b.nextLabel(), true
	}
	return b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds), false
}

// emitTryResult ends an InstTryMemoryCopy or InstTryMemoryFill: falling into it is
// success, and fail is the label to go to otherwise.
func (b *Backend) emitTryResult(dst ir.Arg, fail int64) {
	end := b.nextLabel()
	b.asm.MovlConst32Reg(1, amd64.RAX)
	b.asm.Jmp(end)
	b.asm.Label(fail)
	b.asm.XorlRegReg(amd64.RAX, amd64.RAX)
	b.asm.Label(end)
	b.storeReg32(amd64.RAX, dst)
	b.setRaxReg(int32(dst.Value), false)
}

// bulkCase says which moves copy or fill n bytes (see emitMemoryCopy).
type bulkCase uint8

const (
	bulkNone bulkCase = iota // n == 0
	bulk1                    // 1: a byte
	bulk2                    // 2 to 3: two 2-byte moves
	bulk4                    // 4 to 7: two 4-byte moves
	bulk8                    // 8 to 15: two 8-byte moves
	bulk16                   // 16 to 32: two 16-byte moves
	bulkBig                  // more: a loop, or the string instructions
)

func bulkCaseOf(n int64) bulkCase {
	switch {
	case n == 0:
		return bulkNone
	case n == 1:
		return bulk1
	case n < 4:
		return bulk2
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
// cases, calling emit for each, or just the one for a constant n, or, to try, those for
// ir.MinTryBytes or more. done is the label after the operation.
func (b *Backend) emitBulkCases(constN int64, try bool, done int64, emit func(bulkCase)) {
	if constN >= 0 {
		emit(bulkCaseOf(constN))
		return
	}
	a := b.asm
	big, lt16, lt8, lt4, lt2 := b.nextLabel(), b.nextLabel(), b.nextLabel(), b.nextLabel(), b.nextLabel()
	a.CmpqConstReg(32, amd64.RCX)
	a.Ja(big)
	if try {
		emit(bulk16)
		a.Jmp(done)
		a.Label(big)
		emit(bulkBig)
		return
	}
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
	a.CmpqConstReg(2, amd64.RCX)
	a.Jb(lt2)
	emit(bulk2)
	a.Jmp(done)
	a.Label(lt2)
	a.TestqRegReg(amd64.RCX, amd64.RCX)
	a.Je(done)
	emit(bulk1)
	a.Jmp(done)
	a.Label(big)
	emit(bulkBig)
}

// emitMemoryCopy emits memory.copy dst src n (see the comment above bulkBounds).
func (b *Backend) emitMemoryCopy(inst ir.Inst) {
	a := b.asm
	dst, src, n := inst.Args[0], inst.Args[1], inst.Args[2]
	fail, try := b.bulkFail(inst)
	constN := b.bulkBounds(fail, n, struct {
		arg ir.Arg
		reg uint8
	}{src, amd64.RAX}, struct {
		arg ir.Arg
		reg uint8
	}{dst, amd64.RDX})
	// RAX = source address, RDX = destination address, RCX = n.
	done := b.nextLabel()
	b.emitBulkCases(constN, try, done, func(c bulkCase) {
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
		case bulk2:
			a.PinsrwMem(amd64.Mem{Base: amd64.RAX}, amd64.XMM0)
			a.Load(amd64.Mem16U, bulkAt(amd64.RAX, -2), amd64.RAX)
			a.Store(amd64.Mem16U, amd64.RAX, bulkAt(amd64.RDX, -2))
			a.MovdXmmReg(amd64.XMM0, amd64.RAX)
			a.Store(amd64.Mem16U, amd64.RAX, amd64.Mem{Base: amd64.RDX})
		case bulk1:
			a.Load(amd64.Mem8U, amd64.Mem{Base: amd64.RAX}, amd64.RAX)
			a.Store(amd64.Mem8U, amd64.RAX, amd64.Mem{Base: amd64.RDX})
		case bulkBig:
			b.emitCopyBig(constN, done)
		}
	})
	a.Label(done)
	if try {
		b.emitTryResult(inst.Dst, fail)
	}
}

// bulkAt is the operand at reg+RCX+disp.
func bulkAt(reg uint8, disp int32) amd64.Mem {
	return amd64.Mem{Base: reg, Index: amd64.RCX, Indexed: true, Disp: disp}
}

// emitCopyBig copies the RCX bytes, more than 32, at RAX to RDX.
func (b *Backend) emitCopyBig(constN, done int64) {
	a := b.asm
	// Backward when the destination starts inside the source, so that no byte is
	// overwritten before it is read: that is when dst-src, unsigned, is less than n.
	forward := b.nextLabel()
	a.SubqRegReg(amd64.RAX, amd64.RDX)
	a.CmpqRegReg(amd64.RDX, amd64.RCX)
	a.LeaqSIBDispReg(amd64.RDX, amd64.RAX, amd64.RDX, 1, 0) // keeps the flags
	a.Jae(forward)

	// Both loops read 32 bytes before they write any, and what is left at the end, up to
	// 16 bytes, is written from the 16 at that end of the source, read before anything
	// was written. There is no backward rep movsb: it has no fast path in the processor,
	// and took a third of the time of SQLite's sqlite3BtreeInsert.
	loop, last := b.nextLabel(), b.nextLabel()
	a.MovdquMemReg(amd64.RAX, amd64.XMM2, 0)
	a.Label(loop)
	a.Load(amd64.MemV128, bulkAt(amd64.RAX, -16), amd64.XMM0)
	a.Load(amd64.MemV128, bulkAt(amd64.RAX, -32), amd64.XMM1)
	a.Store(amd64.MemV128, amd64.XMM0, bulkAt(amd64.RDX, -16))
	a.Store(amd64.MemV128, amd64.XMM1, bulkAt(amd64.RDX, -32))
	a.AddqConstReg(-32, amd64.RCX)
	a.CmpqConstReg(32, amd64.RCX)
	a.Jae(loop)
	a.CmpqConstReg(16, amd64.RCX)
	a.Jbe(last)
	a.Load(amd64.MemV128, bulkAt(amd64.RAX, -16), amd64.XMM0)
	a.Store(amd64.MemV128, amd64.XMM0, bulkAt(amd64.RDX, -16))
	a.Label(last)
	a.MovdquRegMem(amd64.XMM2, amd64.RDX, 0)
	a.Jmp(done)

	a.Label(forward)
	strings := b.nextLabel()
	if constN < 0 {
		a.CmpqConstReg(bulkLoopMax, amd64.RCX)
		a.Ja(strings)
	}
	if constN <= bulkLoopMax {
		// RCX counts up to zero from -n, with both addresses at the end.
		loop, last := b.nextLabel(), b.nextLabel()
		a.AddqRegReg(amd64.RCX, amd64.RAX)
		a.AddqRegReg(amd64.RCX, amd64.RDX)
		a.MovdquMemReg(amd64.RAX, amd64.XMM2, -16)
		a.NegqReg(amd64.RCX)
		a.Label(loop)
		a.Load(amd64.MemV128, bulkAt(amd64.RAX, 0), amd64.XMM0)
		a.Load(amd64.MemV128, bulkAt(amd64.RAX, 16), amd64.XMM1)
		a.Store(amd64.MemV128, amd64.XMM0, bulkAt(amd64.RDX, 0))
		a.Store(amd64.MemV128, amd64.XMM1, bulkAt(amd64.RDX, 16))
		a.AddqConstReg(32, amd64.RCX)
		a.CmpqConstReg(-32, amd64.RCX)
		a.Jle(loop)
		a.CmpqConstReg(-16, amd64.RCX)
		a.Jge(last)
		a.Load(amd64.MemV128, bulkAt(amd64.RAX, 0), amd64.XMM0)
		a.Store(amd64.MemV128, amd64.XMM0, bulkAt(amd64.RDX, 0))
		a.Label(last)
		a.MovdquRegMem(amd64.XMM2, amd64.RDX, -16)
		if constN >= 0 {
			return
		}
		a.Jmp(done)
	}
	a.Label(strings)
	a.MovqRegXmm(regVSP, amd64.XMM0)
	a.MovqRegXmm(regEnv, amd64.XMM1)
	a.MovqRegReg(amd64.RAX, regVSP)
	a.MovqRegReg(amd64.RDX, regEnv)
	a.RepMovsb()
	a.MovqXmmReg(amd64.XMM0, regVSP)
	a.MovqXmmReg(amd64.XMM1, regEnv)
}

// emitMemoryFill emits memory.fill dst val n (see the comment above bulkBounds).
func (b *Backend) emitMemoryFill(inst ir.Inst) {
	a := b.asm
	dst, val, n := inst.Args[0], inst.Args[1], inst.Args[2]
	fail, try := b.bulkFail(inst)
	constN := b.bulkBounds(fail, n, struct {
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
	b.emitBulkCases(constN, try, done, func(c bulkCase) {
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
		case bulk2:
			a.MovdXmmReg(amd64.XMM0, amd64.RAX)
			a.Store(amd64.Mem16U, amd64.RAX, amd64.Mem{Base: amd64.RDX})
			a.Store(amd64.Mem16U, amd64.RAX, bulkAt(amd64.RDX, -2))
		case bulk1:
			a.Store(amd64.Mem8U, amd64.RAX, amd64.Mem{Base: amd64.RDX})
		case bulkBig:
			b.emitFillBig(constN, done)
		}
	})
	a.Label(done)
	if try {
		b.emitTryResult(inst.Dst, fail)
	}
}

// emitFillBig fills the RCX bytes, more than 32, at RDX with AL, which fills XMM0 too.
func (b *Backend) emitFillBig(constN, done int64) {
	a := b.asm
	strings := b.nextLabel()
	if constN < 0 {
		a.CmpqConstReg(bulkLoopMax, amd64.RCX)
		a.Ja(strings)
	}
	if constN <= bulkLoopMax {
		// The last 32 bytes, then 32 at a time from the start until those are reached.
		loop := b.nextLabel()
		a.AddqRegReg(amd64.RCX, amd64.RDX)
		a.MovdquRegMem(amd64.XMM0, amd64.RDX, -32)
		a.MovdquRegMem(amd64.XMM0, amd64.RDX, -16)
		a.NegqReg(amd64.RCX)
		a.Label(loop)
		a.Store(amd64.MemV128, amd64.XMM0, bulkAt(amd64.RDX, 0))
		a.Store(amd64.MemV128, amd64.XMM0, bulkAt(amd64.RDX, 16))
		a.AddqConstReg(32, amd64.RCX)
		a.CmpqConstReg(-32, amd64.RCX)
		a.Jlt(loop)
		if constN >= 0 {
			return
		}
		a.Jmp(done)
	}
	a.Label(strings)
	a.MovqRegXmm(regEnv, amd64.XMM1)
	a.MovqRegReg(amd64.RDX, regEnv)
	a.RepStosb()
	a.MovqXmmReg(amd64.XMM1, regEnv)
}

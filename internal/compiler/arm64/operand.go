package arm64

import (
	"os"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/arm64"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

// A value lives in a general-purpose register, a vector register or its frame slot,
// whatever its type: the allocator decides by how it is used. So every emitter reads
// its operands through useInt or useVec, which bring a value into the kind of
// register the instruction needs, and writes its result through putInt or putVec.
//
// A 32-bit value in a general-purpose register is zero-extended to 64 bits, as on amd64:
// it is written by the 32-bit form of an instruction, which clears the upper half, and
// Go masks the arguments it passes (see rt.Func.setArg). So it can be added to the
// memory's base as it is. In its frame slot it may have anything in the upper half.

// checkZeroExtFromEnv has compiled code check, wherever it relies on that, that the
// register is zero-extended, and stop at a breakpoint if it is not:
// MAX_DEBUG_ZERO_EXT=1.
var checkZeroExtFromEnv = os.Getenv("MAX_DEBUG_ZERO_EXT") == "1"

// checkZeroExtended marks a place where the code relies on the 32-bit value in reg being
// zero-extended. It writes tmpAddr.
func (b *Backend) checkZeroExtended(reg uint8) {
	if !checkZeroExtFromEnv {
		return
	}
	ok := b.nextLabel()
	b.asm.LsrImm(true, tmpAddr, reg, 32)
	b.asm.Cbz(true, tmpAddr, ok)
	b.asm.Brk(1)
	b.asm.Label(ok)
}

// slotDisp is the offset of slot v in the frame.
func slotDisp(v int) int32 { return int32(v * 16) }

func (b *Backend) inReg(a ir.Arg) bool {
	if _, ok := b.ra.GetPhys(a); ok {
		return true
	}
	_, ok := b.ra.GetFloatPhys(a)
	return ok
}

// mem emits the load or store op of rt at [rn+disp], through tmpAddr when no
// instruction encodes disp.
func (b *Backend) mem(op arm64.MemOp, rt, rn uint8, disp int32) {
	if b.asm.Mem(op, rt, rn, disp) {
		return
	}
	isVec := op&(1<<26) != 0
	if rn == tmpAddr || (rt == tmpAddr && !isVec) {
		panic("arm64: tmpAddr is in use")
	}
	b.asm.MovConst(true, tmpAddr, uint64(int64(disp)))
	b.asm.MemIndex(op, rt, rn, tmpAddr)
}

// addConst emits rd = rn + v, through tmpAddr when no instruction encodes v.
func (b *Backend) addConst(is64 bool, rd, rn uint8, v int64) {
	a := b.asm
	switch {
	case v == 0:
		if rd != rn {
			a.Mov(is64, rd, rn)
		}
	case v > 0 && v < 4096:
		a.AddImm(is64, rd, rn, uint32(v), false)
	case v < 0 && v > -4096:
		a.SubImm(is64, rd, rn, uint32(-v), false)
	case v > 0 && v < 1<<24:
		a.AddImm(is64, rd, rn, uint32(v>>12), true)
		if v&0xFFF != 0 {
			a.AddImm(is64, rd, rd, uint32(v&0xFFF), false)
		}
	case v < 0 && v > -(1<<24):
		a.SubImm(is64, rd, rn, uint32(-v>>12), true)
		if -v&0xFFF != 0 {
			a.SubImm(is64, rd, rd, uint32(-v&0xFFF), false)
		}
	default:
		if rn == tmpAddr {
			panic("arm64: tmpAddr is in use")
		}
		a.MovConst(is64, tmpAddr, uint64(v))
		a.Add(is64, rd, rn, tmpAddr)
	}
}

func isConst(a ir.Arg) bool {
	switch a.Kind {
	case ir.ArgIntConst, ir.ArgFloatConst, ir.ArgDoubleConst:
		return true
	}
	return false
}

// constOf returns the value of a constant operand of an operation of the given width.
func constOf(a ir.Arg, is64 bool) int64 {
	if is64 {
		return a.Value
	}
	return int64(int32(a.Value))
}

func intLoad(is64 bool) arm64.MemOp {
	if is64 {
		return arm64.Ldrx
	}
	return arm64.Ldrw
}

func intStore(is64 bool) arm64.MemOp {
	if is64 {
		return arm64.Strx
	}
	return arm64.Strw
}

func vecLoad(is64 bool) arm64.MemOp {
	if is64 {
		return arm64.LdrD
	}
	return arm64.LdrS
}

func vecStore(is64 bool) arm64.MemOp {
	if is64 {
		return arm64.StrD
	}
	return arm64.StrS
}

// useInt returns a general-purpose register holding arg, 32 or 64 bits of it: the
// register it lives in, or scratch, loaded with it.
func (b *Backend) useInt(arg ir.Arg, is64 bool, scratch uint8) uint8 {
	switch {
	case arg.Kind == ir.ArgReg:
		if p, ok := b.ra.GetPhys(arg); ok {
			return p
		}
		if v, ok := b.ra.GetFloatPhys(arg); ok {
			b.asm.FmovFromFloat(is64, scratch, v)
			return scratch
		}
		b.mem(intLoad(is64), scratch, regVSP, slotDisp(int(arg.Value)))
	case isConst(arg):
		b.asm.MovConst(is64, scratch, uint64(arg.Value))
	default:
		panic(unsupported(arg))
	}
	return scratch
}

// loadInt puts arg in reg, zero-extended to 64 bits when it is 32 bits wide.
func (b *Backend) loadInt(arg ir.Arg, is64 bool, reg uint8) {
	if r := b.useInt(arg, is64, reg); r != reg {
		b.asm.Mov(is64, reg, r)
	}
}

// dstInt returns the register to compute dst's value in: its own, or scratch. putInt
// then finishes the write. An emitter of more than one instruction must not write a
// register returned by dstInt while it still reads its operands, which may be in it.
func (b *Backend) dstInt(dst ir.Arg, scratch uint8) uint8 {
	if p, ok := b.ra.GetPhys(dst); ok {
		return p
	}
	return scratch
}

// putInt makes reg's value, 32 or 64 bits, the value of dst.
func (b *Backend) putInt(dst ir.Arg, reg uint8, is64 bool) {
	if dst.Kind != ir.ArgReg {
		return
	}
	if p, ok := b.ra.GetPhys(dst); ok {
		if p != reg {
			b.asm.Mov(is64, p, reg)
		}
		return
	}
	if v, ok := b.ra.GetFloatPhys(dst); ok {
		b.asm.FmovToFloat(is64, v, reg)
		return
	}
	b.mem(intStore(is64), reg, regVSP, slotDisp(int(dst.Value)))
}

// useVec is useInt for a vector register holding arg as a float.
func (b *Backend) useVec(arg ir.Arg, is64 bool, scratch uint8) uint8 {
	switch {
	case arg.Kind == ir.ArgReg:
		if v, ok := b.ra.GetFloatPhys(arg); ok {
			return v
		}
		if p, ok := b.ra.GetPhys(arg); ok {
			b.asm.FmovToFloat(is64, scratch, p)
			return scratch
		}
		b.mem(vecLoad(is64), scratch, regVSP, slotDisp(int(arg.Value)))
	case isConst(arg):
		b.asm.MovConst(is64, tmpAddr, uint64(arg.Value))
		b.asm.FmovToFloat(is64, scratch, tmpAddr)
	default:
		panic(unsupported(arg))
	}
	return scratch
}

func (b *Backend) dstVec(dst ir.Arg, scratch uint8) uint8 {
	if v, ok := b.ra.GetFloatPhys(dst); ok {
		return v
	}
	return scratch
}

// putVec makes the float in vector register reg the value of dst.
func (b *Backend) putVec(dst ir.Arg, reg uint8, is64 bool) {
	if dst.Kind != ir.ArgReg {
		return
	}
	if v, ok := b.ra.GetFloatPhys(dst); ok {
		if v != reg {
			b.asm.Float1(arm64.Fmov, is64, v, reg)
		}
		return
	}
	if p, ok := b.ra.GetPhys(dst); ok {
		b.asm.FmovFromFloat(is64, p, reg)
		return
	}
	b.mem(vecStore(is64), reg, regVSP, slotDisp(int(dst.Value)))
}

// move copies src, 32 or 64 bits of it, to dst, wherever each lives.
func (b *Backend) move(is64 bool, src, dst ir.Arg) {
	if src == dst {
		return
	}
	if dv, ok := b.ra.GetFloatPhys(dst); ok {
		if v := b.useVec(src, is64, dv); v != dv {
			b.asm.Float1(arm64.Fmov, is64, dv, v)
		}
		return
	}
	if dp, ok := b.ra.GetPhys(dst); ok {
		b.loadInt(src, is64, dp)
		return
	}
	if sv, ok := b.ra.GetFloatPhys(src); ok {
		b.mem(vecStore(is64), sv, regVSP, slotDisp(int(dst.Value)))
		return
	}
	b.mem(intStore(is64), b.useInt(src, is64, tmpA), regVSP, slotDisp(int(dst.Value)))
}

// Moves of a value of a known type between registers of its class and frame slots.

func (b *Backend) moveReg(t wasm.ValType, src, dst uint8) {
	switch t {
	case wasm.ValTypeI32:
		b.asm.Mov(false, dst, src)
	case wasm.ValTypeF32:
		b.asm.Float1(arm64.Fmov, false, dst, src)
	case wasm.ValTypeF64:
		b.asm.Float1(arm64.Fmov, true, dst, src)
	case wasm.ValTypeV128:
		b.asm.Vec(arm64.VecOrr, dst, src, src)
	default:
		b.asm.Mov(true, dst, src)
	}
}

func (b *Backend) loadSlot(t wasm.ValType, disp int32, dst uint8) {
	switch t {
	case wasm.ValTypeI32:
		b.mem(arm64.Ldrw, dst, regVSP, disp)
	case wasm.ValTypeF32:
		b.mem(arm64.LdrS, dst, regVSP, disp)
	case wasm.ValTypeF64:
		b.mem(arm64.LdrD, dst, regVSP, disp)
	case wasm.ValTypeV128:
		b.mem(arm64.LdrQ, dst, regVSP, disp)
	default:
		b.mem(arm64.Ldrx, dst, regVSP, disp)
	}
}

func (b *Backend) storeSlot(t wasm.ValType, src uint8, disp int32) {
	switch t {
	case wasm.ValTypeI32:
		b.mem(arm64.Strw, src, regVSP, disp)
	case wasm.ValTypeF32:
		b.mem(arm64.StrS, src, regVSP, disp)
	case wasm.ValTypeF64:
		b.mem(arm64.StrD, src, regVSP, disp)
	case wasm.ValTypeV128:
		b.mem(arm64.StrQ, src, regVSP, disp)
	default:
		b.mem(arm64.Strx, src, regVSP, disp)
	}
}

func is64Type(t wasm.ValType) bool { return t != wasm.ValTypeI32 && t != wasm.ValTypeF32 }

// storeFrameValue stores arg, of type typ, at [VSP+disp].
func (b *Backend) storeFrameValue(arg ir.Arg, typ wasm.ValType, disp int32) {
	if typ == wasm.ValTypeV128 {
		b.mem(arm64.StrQ, b.useV(arg, vecA), regVSP, disp)
		return
	}
	is64 := is64Type(typ)
	if v, ok := b.ra.GetFloatPhys(arg); ok {
		b.mem(vecStore(is64), v, regVSP, disp)
		return
	}
	b.mem(intStore(is64), b.useInt(arg, is64, tmpA), regVSP, disp)
}

// --- Branches ---

// jcc emits a jump to label if cond.
func (b *Backend) jcc(cond arm64.Cond, label int64) {
	if !b.farJumps {
		b.asm.Bcond(cond, label)
		return
	}
	skip := b.nextLabel()
	b.asm.Bcond(cond.Invert(), skip)
	b.asm.B(label)
	b.asm.Label(skip)
}

// jz emits a jump to label if reg is zero, or with nonzero if it is not.
func (b *Backend) jz(is64 bool, reg uint8, nonzero bool, label int64) {
	if b.farJumps {
		skip := b.nextLabel()
		b.jz0(is64, reg, !nonzero, skip)
		b.asm.B(label)
		b.asm.Label(skip)
		return
	}
	b.jz0(is64, reg, nonzero, label)
}

func (b *Backend) jz0(is64 bool, reg uint8, nonzero bool, label int64) {
	if nonzero {
		b.asm.Cbnz(is64, reg, label)
	} else {
		b.asm.Cbz(is64, reg, label)
	}
}

// loadLiteral32 loads into reg a 32-bit word that the runtime replaces when patch is
// not zero (see ir.Patch).
func (b *Backend) loadLiteral32(reg uint8, value uint32, patch ir.PatchKind) {
	if !b.farJumps {
		b.asm.LdrLiteral(false, reg, b.literal32(value, patch))
		return
	}
	// The literals of a function this large are out of reach: this one goes here.
	l := literal{label: b.nextLabel(), value: uint64(value), patch: patch}
	over := b.nextLabel()
	b.asm.LdrLiteral(false, reg, l.label)
	b.asm.B(over)
	b.asm.Label(l.label)
	b.asm.Word(value)
	b.asm.Label(over)
	b.inlineLiterals = append(b.inlineLiterals, l)
}

// --- Traps and exits ---

func (b *Backend) getTrapLabel(code abi.TrapCode) int64 {
	idx := int(code)
	if idx < len(b.trapLabels) && b.trapLabels[idx] != 0 {
		return b.trapLabels[idx]
	}
	lbl := b.nextLabel()
	if idx < len(b.trapLabels) {
		b.trapLabels[idx] = lbl
	}
	b.trapsUsed = append(b.trapsUsed, usedTrap{label: lbl, code: code})
	return lbl
}

// setHeader64 stores the constant v in the 64-bit field of the Env at off.
func (b *Backend) setHeader64(off int32, v uint64) {
	b.asm.MovConst(true, tmpC, v)
	b.mem(arm64.Strx, tmpC, regEnv, off)
}

func (b *Backend) exitToGo() {
	b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetExitPC)
	b.asm.Br(tmpC)
}

func (b *Backend) emitTrap(code abi.TrapCode) {
	b.mem(arm64.Strx, regVSP, regEnv, abi.OffsetTmp)
	b.setHeader64(abi.OffsetActiveFunc, uint64(b.fctx.FuncID))
	b.setHeader64(abi.OffsetTrapCode, uint64(code))
	b.exitToGo()
}

// emitResumableExit leaves compiled code for Go with code in Env.TrapCode, recording
// in Env.ResumePC that Go re-enters at resumeLabel.
func (b *Backend) emitResumableExit(code abi.TrapCode, resumeLabel int64) {
	b.asm.Adr(tmpC, resumeLabel)
	b.mem(arm64.Strx, tmpC, regEnv, abi.OffsetResumePC)
	b.setHeader64(abi.OffsetTrapCode, uint64(code))
	b.exitToGo()
}

// emitRuntimeExit has Go service the instruction at instIdx (a host call or a helper)
// and resumes after it, with Go's result in X0. writeArgs stores the arguments in the
// area at [VSP+frameSize] and any other field of the Env. The registers that are lost
// at a call are lost here, and the allocator restores those it needs (see emitSpills).
func (b *Backend) emitRuntimeExit(instIdx int, code abi.TrapCode, writeArgs func()) {
	writeArgs()
	b.mem(arm64.Strx, regVSP, regEnv, abi.OffsetTmp)
	b.addConst(true, tmpC, regVSP, int64(b.frameSize()))
	b.mem(arm64.Strx, tmpC, regEnv, abi.OffsetHostArgsPtr)
	resume := b.nextLabel()
	b.emitResumableExit(code, resume)
	b.asm.Label(resume)
	if b.opts.DebugPoisonClobbers {
		b.emitPoison(true)
	}
}

// writeArgWord stores arg, zero-extended from 32 bits unless is64, in the 8-byte word
// at [VSP+disp].
func (b *Backend) writeArgWord(arg ir.Arg, is64 bool, disp int32) {
	b.loadInt(arg, is64, tmpA)
	b.mem(arm64.Strx, tmpA, regVSP, disp)
}

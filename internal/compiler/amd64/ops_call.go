package amd64

import (
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"math"
	"slices"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

func (b *Backend) pushReloc(src ir.SymbolID, offset int) {
	b.pushRelocKind(src, offset, false)
}

// pushRelocKind records a reference to src at the instruction with index offset: a 64-bit
// absolute address, or with pcRel a jmp rel32 displacement.
func (b *Backend) pushRelocKind(src ir.SymbolID, offset int, pcRel bool) {
	b.funcRelocs++
	b.relocs = append(b.relocs, Relocation{
		SourceID:     src,
		TargetID:     ir.NewSymbolID(uint32(b.fctx.ModuleID), uint32(b.fctx.FuncID)),
		TargetOffset: offset,
		PCRel:        pcRel,
	})
}

func (b *Backend) getFuncByID(id ir.SymbolID) *ir.CompiledFunc {
	mIdx := id.Module()
	fIdx := id.Func()
	return &b.fctx.State.Modules[mIdx].Funcs[fIdx]
}

var paramRegs = [...]uint8{
	amd64.RCX,
	amd64.RDX,
	amd64.R8,
	amd64.R9,
	amd64.R10,
	amd64.R11,
}

var paramFloatRegs = [...]uint8{
	amd64.XMM0,
	amd64.XMM1,
	amd64.XMM2,
	amd64.XMM3,
	amd64.XMM4,
	amd64.XMM5,
}

func isCalleeSavedGPR(reg uint8) bool {
	return reg == amd64.R12 || reg == amd64.R13 || reg == amd64.R15 || reg == amd64.RBP
}

// loadCallArgs loads the register-passed call arguments. Loads of values already held in
// their parameter register are elided and returned, so the stack-growth stub can reload
// them after its exit has clobbered the caller-saved registers.
func (b *Backend) loadCallArgs(args []ir.Arg, params []wasm.ValType) []callArgReload {
	var reloads []callArgReload
	n := len(params)
	if n > 6 {
		n = 6
	}
	for i := 0; i < n; i++ {
		typ := params[i]
		isFloat := usesXmm(typ)
		target := paramRegs[i]
		if isFloat {
			target = paramFloatRegs[i]
		}
		if b.loadCallArg(args[i], typ, target, isFloat) {
			reloads = append(reloads, callArgReload{arg: args[i], typ: typ, targetReg: target})
		}
	}
	return reloads
}

// loadCallArg loads one call argument into targetReg. It returns true when the load was
// elided because arg is promoted to targetReg itself.
func (b *Backend) loadCallArg(arg ir.Arg, typ wasm.ValType, targetReg uint8, isFloat bool) bool {
	if arg.Kind == ir.ArgReg {
		if isFloat {
			if floatPhys, ok := b.ra.GetFloatPhys(arg); ok && floatPhys == targetReg {
				return true
			}
		} else if phys, ok := b.ra.GetPhys(arg); ok && phys == targetReg {
			return true
		}
	}
	if !isFloat {
		switch arg.Kind {
		case ir.ArgIntConst:
			if typ == wasm.ValTypeI32 {
				b.asm.MovlConstReg(arg.Value, targetReg)
			} else {
				if !fits32bit(arg.Value) {
					b.asm.MovqConst64Reg(arg.Value, targetReg)
				} else {
					b.asm.MovqConstReg(arg.Value, targetReg)
				}
			}
		case ir.ArgReg:
			if phys, ok := b.ra.GetPhys(arg); ok && isCalleeSavedGPR(phys) {
				if typ == wasm.ValTypeI32 {
					b.asm.MovlRegReg(phys, targetReg)
				} else {
					b.asm.MovqRegReg(phys, targetReg)
				}
				return false
			}
			// Caller-saved promoted values were spilled by spillCallerSavedRegs.
			b.loadCallArgFromSlot(arg, typ, targetReg)
		}
	} else {
		switch arg.Kind {
		case ir.ArgFloatConst, ir.ArgDoubleConst, ir.ArgIntConst:
			if typ == wasm.ValTypeF32 {
				b.asm.MovlConstReg(arg.Value, amd64.RAX)
				b.asm.MovdRegXmm(amd64.RAX, targetReg)
			} else {
				b.asm.MovqConst64Reg(arg.Value, amd64.RAX)
				b.asm.MovqRegXmm(amd64.RAX, targetReg)
			}
		case ir.ArgV128Const:
			// Through RAX: RDX, which loadVector uses, may hold an argument by now.
			var val [16]byte
			if b.fctx.Module != nil && int(arg.Value) < len(b.fctx.Module.VectorConstants) {
				val = b.fctx.Module.VectorConstants[arg.Value]
			}
			b.loadVectorConstantVia(val, targetReg, amd64.RAX)
		case ir.ArgReg:
			b.loadCallArgFromSlot(arg, typ, targetReg)
		}
	}
	return false
}

// loadCallArgFromSlot loads a register argument from its caller frame slot.
func (b *Backend) loadCallArgFromSlot(arg ir.Arg, typ wasm.ValType, targetReg uint8) {
	b.loadSlot(typ, slotDisp(int(arg.Value)), targetReg)
}

// moveCallArgs puts the register-passed arguments in their parameter registers as one
// parallel assignment (see regalloc.ResolveMoves): a value in a register moves there directly,
// whichever register, and one in its slot is loaded; constants are set last. It is the
// call site's argument setup under guard pages, where no stack growth stub needs the
// arguments in their slots (see loadCallArgs for the other case): nothing is spilled.
// A value promoted to a register of the other class (an integer in an XMM register,
// or the reverse) goes through its slot.
func (b *Backend) moveCallArgs(args []ir.Arg, params []wasm.ValType) {
	var intMoves, floatMoves [6]regalloc.Move
	ints, floats := intMoves[:0], floatMoves[:0]
	var consts [6]int
	numConsts := 0
	for i := 0; i < len(params) && i < 6; i++ {
		typ := params[i]
		isFloat := usesXmm(typ)
		target := paramRegs[i]
		if isFloat {
			target = paramFloatRegs[i]
		}
		arg := args[i]
		if arg.Kind != ir.ArgReg {
			consts[numConsts] = i
			numConsts++
			continue
		}
		m := regalloc.Move{V: int(arg.Value), Typ: typ, Dst: target}
		phys, inGPR := b.ra.GetPhys(arg)
		floatPhys, inXMM := b.ra.GetFloatPhys(arg)
		switch {
		case inGPR && !isFloat:
			m.Src = phys
		case inXMM && isFloat:
			m.Src = floatPhys
		case inGPR:
			width := wasm.ValTypeI64
			if typ == wasm.ValTypeF32 {
				width = wasm.ValTypeI32
			}
			b.storeSlot(width, phys, slotDisp(m.V))
			m.FromSlot = true
		case inXMM:
			b.storeSlot(wasm.ValTypeF64, floatPhys, slotDisp(m.V))
			m.FromSlot = true
		default:
			m.FromSlot = true
		}
		if m.Src == m.Dst && !m.FromSlot {
			continue
		}
		if isFloat {
			floats = append(floats, m)
		} else {
			ints = append(ints, m)
		}
	}
	emit := func(k regalloc.MoveKind, m regalloc.Move) {
		switch k {
		case regalloc.MoveReg:
			b.moveReg(m.Typ, m.Src, m.Dst)
		case regalloc.MoveToSlot:
			b.storeSlot(m.Typ, m.Src, slotDisp(m.V))
		case regalloc.MoveFromSlot:
			b.loadSlot(m.Typ, slotDisp(m.V), m.Dst)
		}
	}
	// RAX is free here; a float cycle is broken through a slot, as at entry.
	regalloc.ResolveMoves(ints, amd64.RAX, emit)
	regalloc.ResolveMoves(floats, regalloc.NoPhys, emit)
	for _, i := range consts[:numConsts] {
		typ := params[i]
		target := paramRegs[i]
		if usesXmm(typ) {
			target = paramFloatRegs[i]
		}
		b.loadCallArg(args[i], typ, target, usesXmm(typ))
	}
}

// isTailCall reports whether the call at instIdx replaces the function's frame: it is
// marked as a tail call, and the instruction after it, which nothing else jumps to,
// returns its result. The callee then returns to this function's caller with the result
// where a return leaves it. A call to another instance's function is not one (see
// addForeignCall): it runs through Go, and the return after it is emitted as usual.
func (b *Backend) isTailCall(instIdx int, inst ir.Inst) bool {
	if !inst.Flags.IsTailCall() || instIdx+1 >= len(b.fn.Code) {
		return false
	}
	ret := &b.fn.Code[instIdx+1]
	if !ret.Kind.IsRet() || ret.Flags.IsJumpTarget() {
		return false
	}
	return len(ret.Args) == 0 || (inst.Dst.Kind == ir.ArgReg && ret.Args[0] == inst.Dst)
}

// emitTailCallFrame turns the function's frame into the callee's, for a tail call with
// params: the arguments beyond the sixth, already stored where a call puts them, in the
// frame frameSize bytes above (storeStackArgs), move down to this frame's parameter
// slots, after the callee-saved registers are restored as a return of this block would
// restore them, since the moves may overwrite the save area. The register arguments are
// in place by now (moveCallArgs), so nothing reads the frame's values afterwards. The
// return address stays where the caller put it, and the callee, entered by a jump,
// returns to it. XMM15 is free: no argument is passed in it.
//
// The frame starts where the caller's stack check allowed it to, and the limit leaves
// room for the largest frame of any function, so there is no check here.
func (b *Backend) emitTailCallFrame(instIdx int, params []wasm.ValType, frameSize int) {
	if b.shrink.SaveAt < 0 || b.shrink.Restores[b.blockOf[instIdx+1]] {
		b.emitCalleeRestores()
	}
	for i := 6; i < len(params); i++ {
		b.asm.MovdquMemReg(amd64.RSI, amd64.XMM15, int32(frameSize+i*16))
		b.asm.MovdquRegMem(amd64.XMM15, amd64.RSI, int32(i*16))
	}
}

func (b *Backend) assembleCallStatic(instIdx int, inst ir.Inst) {
	// Frame size is 16 bytes per every stack slot plus
	// one extra slot to store the return address.
	frameSize := b.frameSize()
	sym := inst.Args[0].SymbolID()
	targetFn := b.getFuncByID(sym)

	if b.isTailCall(instIdx, inst) {
		b.storeStackArgs(inst.Args[1:], targetFn.Params, frameSize)
		b.moveCallArgs(inst.Args[1:], targetFn.Params)
		b.emitTailCallFrame(instIdx, targetFn.Params, frameSize)
		if !b.opts.DisableDirectRecursionJumps && sym.Func() == uint32(b.fctx.FuncID) {
			b.asm.Jmp32(b.funcStartLabel)
		} else if sym.Module() == uint32(b.fctx.ModuleID) {
			b.pushRelocKind(sym, b.asm.JmpRel32Fixup(), true)
		} else {
			index := b.asm.MovqFixup64Reg(amd64.RAX)
			b.asm.JmpReg(amd64.RAX)
			b.pushReloc(sym, index)
		}
		return
	}

	// Pass arguments >= 6 on the virtual stack
	b.storeStackArgs(inst.Args[1:], targetFn.Params, frameSize)

	// Pass arguments < 6 in parameter registers. Under guard pages they move there
	// from wherever they are; otherwise the caller-saved ones go through their slots,
	// which the stack growth stub reloads them from (see loadCallArgs).
	var reloads []callArgReload
	var growLabel, okLabel int64
	if b.opts.GuardPages {
		b.moveCallArgs(inst.Args[1:], targetFn.Params)
	} else {
		b.spillCallerSavedRegs(instIdx)
		growLabel, okLabel = b.emitStackCheck(frameSize)
		reloads = b.loadCallArgs(inst.Args[1:], targetFn.Params)
	}

	// Advance VSP to callee frame
	b.asm.AddqConstReg(int64(frameSize), regVSP)

	// Write the return address (the label after the jump) and jump
	retLabel := b.nextLabel()
	b.asm.LeaqRipLabel(retLabel, amd64.RAX)
	b.asm.MovqRegMem(amd64.RAX, regVSP, abi.ReturnAddrOff)
	if !b.opts.DisableDirectRecursionJumps && sym.Func() == uint32(b.fctx.FuncID) {
		// Self-recursive call: direct relative jump without indirect pointer or relocation fixup.
		b.asm.Jmp32(b.funcStartLabel)
	} else if sym.Module() == uint32(b.fctx.ModuleID) {
		// The callee is in this module's code arena, within reach of a direct jump.
		b.pushRelocKind(sym, b.asm.JmpRel32Fixup(), true)
	} else {
		index := b.asm.MovqFixup64Reg(amd64.RAX)
		b.asm.JmpReg(amd64.RAX)
		b.pushReloc(inst.Args[0].SymbolID(), index)
	}
	b.asm.Label(retLabel)
	b.asm.AddqConstReg(int64(-frameSize), amd64.RSI)
	b.addGrowStub(growLabel, okLabel, reloads)

	b.storeCallResult(inst.Dst, targetFn.Results)
}

func (b *Backend) assembleCallIndirect(instIdx int, inst ir.Inst) {
	frameSize := b.frameSize()

	typeIdx := inst.Args[0].Value
	mod := b.fctx.State.Modules[b.fctx.ModuleID]
	if int(typeIdx) >= len(mod.Types) {
		panic(unsupported(inst))
	}
	targetSig := mod.Types[typeIdx]
	tail := b.isTailCall(instIdx, inst)

	if !b.opts.GuardPages && !tail {
		// The caller-saved arguments go through their slots (see assembleCallStatic).
		b.spillCallerSavedRegs(instIdx)
	}

	// Pass arguments >= 6 on the virtual stack
	b.storeStackArgs(inst.Args[3:], targetSig.Params, frameSize)

	// Resolve target function address from table
	elemArg := inst.Args[2]
	b.loadReg32(elemArg, amd64.RCX)

	// Bounds check: elemIdx must be < tableLen (stored at abi.OffsetTableLen(%RDI))
	trapTableOOB := b.getTrapLabel(abi.TrapCodeTableOutOfBounds)
	if tableIdx := inst.Args[1].Value; tableIdx == 0 {
		b.asm.CmpqRegMem(amd64.RCX, regEnv, abi.OffsetTableLen)
		b.asm.Jae(trapTableOOB)

		// Load table pointer from abi.OffsetTable(%RDI) into RAX
		b.asm.MovqMemReg(regEnv, amd64.RAX, abi.OffsetTable)
	} else {
		// Another table: its entries and length are a pair in the array at
		// abi.OffsetTables(%RDI).
		b.asm.MovqMemReg(regEnv, amd64.RDX, abi.OffsetTables)
		b.asm.CmpqRegMem(amd64.RCX, amd64.RDX, int32(tableIdx*16+8))
		b.asm.Jae(trapTableOOB)
		b.asm.MovqMemReg(amd64.RDX, amd64.RAX, int32(tableIdx*16))
	}
	// RAX points to the entry (vm.TableEntry)
	b.asm.ShlqConstReg(abi.TableEntryShift, amd64.RCX)
	b.asm.AddqRegReg(amd64.RCX, amd64.RAX)

	// Load target function code address into RDX
	b.asm.MovqMemReg(amd64.RAX, amd64.RDX, abi.TableEntryCodeAddr)
	// Check if uninitialized element (CodeAddr == 0)
	b.asm.TestqRegReg(amd64.RDX, amd64.RDX)
	b.asm.Je(trapTableOOB)

	// Signature check
	trapSigMismatch := b.getTrapLabel(abi.TrapCodeIndirectCallSignatureMismatch)
	b.emitPatched(ir.PatchFuncType, uint32(typeIdx), func() {
		b.asm.AluConst32Mem(amd64.AluCmp, false, int32(typeIdx), amd64.RAX, abi.TableEntryTypeIndex)
	})
	b.asm.Jne(trapSigMismatch)

	// A function of another instance must run on that instance's state, so a cold stub
	// has Go call it (see addForeignCall).
	b.asm.CmpqRegMem(regEnv, amd64.RAX, abi.TableEntryOwner)
	doneLabel := b.addForeignCall(instIdx, targetSig, frameSize)

	// Save target function code address in EnvHeader.ActiveFunc (56(%RDI))
	b.asm.MovqRegMem(amd64.RDX, regEnv, abi.OffsetActiveFunc)

	if tail {
		// The target is in ActiveFunc, so the arguments may take RCX and RDX. A call
		// that went through Go instead continues at doneLabel, and returns as usual.
		b.moveCallArgs(inst.Args[3:], targetSig.Params)
		b.emitTailCallFrame(instIdx, targetSig.Params, frameSize)
		b.asm.JmpMem(regEnv, abi.OffsetActiveFunc)
		b.asm.Label(doneLabel)
		b.storeCallResult(inst.Dst, targetSig.Results)
		return
	}

	// Stack limit check, and the arguments < 6 in parameter registers (see
	// assembleCallStatic):
	var reloads []callArgReload
	var growLabel, callOkLabel int64
	if b.opts.GuardPages {
		b.moveCallArgs(inst.Args[3:], targetSig.Params)
	} else {
		growLabel, callOkLabel = b.emitStackCheck(frameSize)
		reloads = b.loadCallArgs(inst.Args[3:], targetSig.Params)
	}

	// Advance VSP to callee frame
	b.asm.AddqConstReg(int64(frameSize), regVSP)

	// Write the return address (the label after the jump) and jump
	retLabel := b.nextLabel()
	b.asm.LeaqRipLabel(retLabel, amd64.RAX)
	b.asm.MovqRegMem(amd64.RAX, regVSP, abi.ReturnAddrOff)
	b.asm.JmpMem(regEnv, abi.OffsetActiveFunc)
	b.asm.Label(retLabel)
	b.asm.AddqConstReg(int64(-frameSize), regVSP)
	b.addGrowStub(growLabel, callOkLabel, reloads)

	// Save result
	b.asm.Label(doneLabel)
	b.storeCallResult(inst.Dst, targetSig.Results)
}

// pendingForeignCall is the cold stub of the call_indirect at instIdx for a table entry
// of another instance (see addForeignCall).
type pendingForeignCall struct {
	label, doneLabel int64
	instIdx          int
	sig              wasm.FuncType
	frameSize        int
}

// addForeignCall branches, when the flags say the table entry in RAX belongs to another
// instance, to a cold stub that has Go make the call (see vm.FuncCaller), and returns the
// label the stub resumes at, with the result where a call leaves it. Such a call carries
// its arguments and first result as a host call does, in 8-byte words, so for a signature
// with v128 values the branch goes to a trap instead. Go leaves the results after the
// first where the function would have (see vm.Env.SetCallResult).
func (b *Backend) addForeignCall(instIdx int, sig wasm.FuncType, frameSize int) (doneLabel int64) {
	doneLabel = b.nextLabel()
	if slices.Contains(sig.Params, wasm.ValTypeV128) || slices.Contains(sig.Results, wasm.ValTypeV128) {
		b.asm.Jne(b.getTrapLabel(abi.TrapCodeForeignCallUnsupported))
		return doneLabel
	}
	call := pendingForeignCall{label: b.nextLabel(), doneLabel: doneLabel, instIdx: instIdx, sig: sig, frameSize: frameSize}
	b.asm.Jne(call.label)
	b.pendingForeign = append(b.pendingForeign, call)
	return doneLabel
}

// emitForeignCall emits the stub of call (see addForeignCall).
func (b *Backend) emitForeignCall(call *pendingForeignCall) {
	b.asm.Label(call.label)
	b.ra.Pos = 2*call.instIdx + 1 // the call's operands, as when the call was emitted
	args := b.fn.Code[call.instIdx].Args[3:]
	b.asm.MovqRegMem(amd64.RAX, regEnv, abi.OffsetForeignEntry)
	b.emitRuntimeExit(call.instIdx, abi.TrapCodeForeignCall, call.frameSize, func() {
		b.writeHostCallArgs(args, call.sig.Params, call.frameSize)
		b.asm.MovqConst32Mem(int32(b.fctx.FuncID), regEnv, abi.OffsetActiveFunc)
		b.asm.MovlConst32Mem(int32(len(args)), regEnv, abi.OffsetHostNumArgs)
	})
	if len(call.sig.Results) > 0 {
		switch call.sig.Results[0] {
		case wasm.ValTypeF32:
			b.asm.MovdRegXmm(amd64.RAX, amd64.XMM0)
		case wasm.ValTypeF64:
			b.asm.MovqRegXmm(amd64.RAX, amd64.XMM0)
		}
	}
	b.asm.Jmp32(call.doneLabel)
}

// storeStackArgs stores the arguments beyond the sixth, args[6:], in the callee's frame,
// which starts frameSize bytes above the caller's.
func (b *Backend) storeStackArgs(args []ir.Arg, params []wasm.ValType, frameSize int) {
	for i := 6; i < len(params); i++ {
		b.storeFrameValue(args[i], params[i], int32(frameSize+i*16))
	}
}

// assembleCallResult loads a result after the first of the call before it, from the
// callee's frame, frameSize bytes above this one (see ir.InstCallResult). Nothing has
// written there since the callee returned: only loads of this kind follow a call.
func (b *Backend) assembleCallResult(inst ir.Inst) {
	typ := wasm.ValType(inst.Args[1].Value)
	disp := int32(b.frameSize() + int(inst.Args[0].Value)*16)
	reg := uint8(amd64.RAX)
	if usesXmm(typ) {
		reg = amd64.XMM0
	}
	b.loadSlot(typ, disp, reg)
	b.storeCallResult(inst.Dst, []wasm.ValType{typ})
}

// assembleResultStore stores a result after the first in the frame slot the caller
// reads it from (see ir.InstResultStore).
func (b *Backend) assembleResultStore(inst ir.Inst) {
	b.storeFrameValue(inst.Args[1], wasm.ValType(inst.Args[2].Value), int32(inst.Args[0].Value*16))
}

// storeFrameValue stores arg, of type typ, at [RSI+disp]. RAX and XMM0 are scratch.
func (b *Backend) storeFrameValue(arg ir.Arg, typ wasm.ValType, disp int32) {
	{
		switch typ {
		case wasm.ValTypeI32, wasm.ValTypeF32:
			switch arg.Kind {
			case ir.ArgIntConst, ir.ArgFloatConst:
				b.asm.MovlConstMem(arg.Value, amd64.RSI, disp)
			case ir.ArgReg:
				if phys, ok := b.ra.GetPhys(arg); ok {
					b.asm.MovlRegMem(phys, amd64.RSI, disp)
				} else {
					b.loadReg32(arg, amd64.RAX)
					b.asm.MovlRegMem(amd64.RAX, amd64.RSI, disp)
				}
			default:
				panic(unsupported(arg))
			}
		case wasm.ValTypeI64, wasm.ValTypeF64, wasm.ValTypeFuncRef, wasm.ValTypeExternRef:
			switch arg.Kind {
			case ir.ArgIntConst, ir.ArgDoubleConst:
				if !fits32bit(arg.Value) {
					b.asm.MovqConst64Reg(arg.Value, amd64.RAX)
					b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
				} else {
					b.asm.MovqConst32Mem(int32(arg.Value), amd64.RSI, disp)
				}
			case ir.ArgReg:
				if phys, ok := b.ra.GetPhys(arg); ok {
					b.asm.MovqRegMem(phys, amd64.RSI, disp)
				} else if phys, ok := b.ra.GetFloatPhys(arg); ok {
					b.asm.MovsdRegMem(phys, amd64.RSI, disp)
				} else {
					b.loadReg64(arg, amd64.RAX)
					b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
				}
			default:
				panic(unsupported(arg))
			}
		case wasm.ValTypeV128:
			b.loadVector(arg, amd64.XMM0)
			b.asm.MovdquRegMem(amd64.XMM0, amd64.RSI, disp)
		default:
			panic(unsupported(typ))
		}
	}
}

// storeCallResult stores a Wasm call's result, returned in RAX or XMM0, to dst.
func (b *Backend) storeCallResult(dst ir.Arg, results []wasm.ValType) {
	if dst.Kind == 0 || len(results) == 0 {
		return
	}
	switch results[0] {
	case wasm.ValTypeI32:
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case wasm.ValTypeI64, wasm.ValTypeFuncRef, wasm.ValTypeExternRef:
		b.storeReg64(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), true)
	case wasm.ValTypeF32:
		b.storeFloat32(amd64.XMM0, dst)
	case wasm.ValTypeF64:
		b.storeFloat64(amd64.XMM0, dst)
	case wasm.ValTypeV128:
		b.storeVector(amd64.XMM0, dst)
	default:
		panic(unsupported(results[0]))
	}
}

func (b *Backend) assembleCallHost(instIdx int, inst ir.Inst) {
	// Frame size is 16 bytes per stack slot + 16-byte alignment
	frameSize := b.frameSize()

	importIdx := uint32(inst.Args[0].Value)
	typeIdx := int(inst.Args[1].Value)
	paramArgs := inst.Args[2:]
	numArgs := len(paramArgs)

	mod := b.fctx.State.Modules[b.fctx.ModuleID]
	if typeIdx >= len(mod.Types) {
		panic(unsupported(inst))
	}
	sig := mod.Types[typeIdx]

	// Execution resumes with the host's return value in RAX.
	b.emitRuntimeExit(instIdx, abi.TrapCodeHostCall, frameSize, func() {
		b.writeHostCallArgs(paramArgs, sig.Params, frameSize)
		b.asm.MovqConst32Mem(int32(b.fctx.FuncID), regEnv, abi.OffsetActiveFunc)
		b.emitPatched(ir.PatchHostFunc, importIdx, func() {
			b.asm.MovlConst32Mem(int32(importIdx), regEnv, abi.OffsetHostFuncID)
		})
		b.asm.MovlConst32Mem(int32(numArgs), regEnv, abi.OffsetHostNumArgs)
	})

	// Return value in RAX (resumeJIT passes only RAX; float results arrive as raw bits)
	dst := inst.Dst
	if dst.Kind != 0 && len(sig.Results) > 0 {
		switch sig.Results[0] {
		case wasm.ValTypeI32:
			b.storeReg32(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), false)
		case wasm.ValTypeI64, wasm.ValTypeFuncRef, wasm.ValTypeExternRef:
			b.storeReg64(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), true)
		case wasm.ValTypeF32:
			b.asm.MovdRegXmm(amd64.RAX, amd64.XMM0)
			b.storeFloat32(amd64.XMM0, dst)
		case wasm.ValTypeF64:
			b.asm.MovqRegXmm(amd64.RAX, amd64.XMM0)
			b.storeFloat64(amd64.XMM0, dst)
		}
	}

}

// writeHostCallArgs writes a host call's arguments to consecutive 8-byte slots of the
// area at [RSI+frameSize], where the host reads them.
func (b *Backend) writeHostCallArgs(paramArgs []ir.Arg, params []wasm.ValType, frameSize int) {
	for i, arg := range paramArgs {
		disp := int32(frameSize + i*8)
		paramType := wasm.ValTypeI64
		if i < len(params) {
			paramType = params[i]
		}

		switch paramType {
		case wasm.ValTypeI32, wasm.ValTypeF32:
			if phys, ok := b.ra.GetPhys(arg); ok {
				b.asm.MovqRegMem(phys, amd64.RSI, disp)
				continue
			}
			if floatPhys, ok := b.ra.GetFloatPhys(arg); ok {
				b.asm.MovdXmmReg(floatPhys, amd64.RAX)
				b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
				continue
			}
			switch arg.Kind {
			case ir.ArgIntConst, ir.ArgFloatConst:
				val32 := uint32(arg.Value)
				if val32 <= math.MaxInt32 {
					b.asm.MovqConst32Mem(int32(val32), amd64.RSI, disp)
				} else {
					b.asm.MovlConst32Reg(int32(val32), amd64.RAX)
					b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
				}
			case ir.ArgReg:
				b.loadReg32(arg, amd64.RAX) // zero-extends to 64-bit RAX
				b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
			default:
				panic(unsupported(arg))
			}
		case wasm.ValTypeI64, wasm.ValTypeF64, wasm.ValTypeFuncRef, wasm.ValTypeExternRef:
			if phys, ok := b.ra.GetPhys(arg); ok {
				b.asm.MovqRegMem(phys, amd64.RSI, disp)
				continue
			}
			if floatPhys, ok := b.ra.GetFloatPhys(arg); ok {
				b.asm.MovqXmmReg(floatPhys, amd64.RAX)
				b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
				continue
			}
			switch arg.Kind {
			case ir.ArgIntConst, ir.ArgDoubleConst:
				if arg.Value >= 0 && arg.Value <= math.MaxInt32 {
					b.asm.MovqConst32Mem(int32(arg.Value), amd64.RSI, disp)
				} else if fits32bit(arg.Value) {
					b.asm.MovqConstReg(arg.Value, amd64.RAX)
					b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
				} else {
					b.asm.MovqConst64Reg(arg.Value, amd64.RAX)
					b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
				}
			case ir.ArgReg:
				b.loadReg64(arg, amd64.RAX)
				b.asm.MovqRegMem(amd64.RAX, amd64.RSI, disp)
			default:
				panic(unsupported(arg))
			}
		default:
			panic(unsupported(paramType))
		}
	}
}

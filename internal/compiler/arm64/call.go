package arm64

import (
	"slices"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/arm64"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

// A call puts the first six arguments in X0-X5 or V0-V5, by position, and the others
// in the callee's frame, which starts frameSize bytes above the caller's; moves the
// frame pointer there; and branches with BL. The callee returns the first result in X0
// or V0 (see docs/virtual_stack.md for the frames, which are amd64's).
//
// Before the frame pointer moves, the call checks that the callee's frame starts below
// Env.StackLimit, and otherwise has Go grow the stack. That exit loses the registers a
// call loses, so the arguments held in them are stored in their slots first (spillArgs)
// and the growth stub reloads them (reloadArgs).

type growStub struct {
	growLabel, okLabel int64
	instIdx            int
}

type foreignCall struct {
	label, doneLabel int64
	instIdx          int
	sig              wasm.FuncType
}

func wasmType(a ir.Arg) wasm.ValType { return wasm.ValType(a.Value) }

func (b *Backend) getFuncByID(id ir.SymbolID) *ir.CompiledFunc {
	return &b.fctx.State.Modules[id.Module()].Funcs[id.Func()]
}

// lostArgs calls f for each register argument of the instruction at instIdx that is
// held in a register a call loses.
func (b *Backend) lostArgs(instIdx int, f func(arg ir.Arg, phys uint8, isVec bool)) {
	inst := &b.fn.Code[instIdx]
	for k, a := range inst.Args {
		if a.Kind != ir.ArgReg || slices.Contains(inst.Args[:k], a) {
			continue
		}
		if phys, ok := b.ra.GetPhys(a); ok && !isCalleeSaved(phys) {
			f(a, phys, false)
		} else if phys, ok := b.ra.GetFloatPhys(a); ok {
			f(a, phys, true)
		}
	}
}

// spillArgs stores the arguments of the call or exit at instIdx that are in registers
// it loses to their slots.
func (b *Backend) spillArgs(instIdx int) {
	b.lostArgs(instIdx, func(arg ir.Arg, phys uint8, isVec bool) {
		if isVec {
			b.mem(arm64.StrQ, phys, regVSP, slotDisp(int(arg.Value)))
		} else {
			b.mem(arm64.Strx, phys, regVSP, slotDisp(int(arg.Value)))
		}
	})
}

// reloadArgs undoes an exit's loss of the registers spillArgs stored.
func (b *Backend) reloadArgs(instIdx int) {
	b.lostArgs(instIdx, func(arg ir.Arg, phys uint8, isVec bool) {
		if isVec {
			b.mem(arm64.LdrQ, phys, regVSP, slotDisp(int(arg.Value)))
		} else {
			b.mem(arm64.Ldrx, phys, regVSP, slotDisp(int(arg.Value)))
		}
	})
}

// emitStackCheck branches to a stack growth stub when the callee's frame would start
// at or past Env.StackLimit. The arguments must be spilled (see spillArgs).
//
// With guard pages there is no check: the virtual stack is followed by a guard region
// (see vm.NewGuardedEnv), so the callee's store of its return address faults instead,
// and the fault handler makes that a stack overflow in the caller.
func (b *Backend) emitStackCheck(instIdx int) {
	if b.opts.GuardPages {
		return
	}
	s := growStub{growLabel: b.nextLabel(), okLabel: b.nextLabel(), instIdx: instIdx}
	b.addConst(true, tmpA, regVSP, int64(b.frameSize()))
	b.mem(arm64.Ldrx, tmpB, regEnv, abi.OffsetStackLimit)
	b.asm.Cmp(true, tmpA, tmpB)
	b.jcc(arm64.HS, s.growLabel)
	b.asm.Label(s.okLabel)
	b.growStubs = append(b.growStubs, s)
}

// storeStackArgs stores the arguments beyond the sixth in the callee's frame.
func (b *Backend) storeStackArgs(args []ir.Arg, params []wasm.ValType) {
	for i := numRegParams; i < len(params); i++ {
		b.storeFrameValue(args[i], params[i], int32(b.frameSize())+slotDisp(i))
	}
}

// moveCallArgs puts the first six arguments in their parameter registers, as one
// parallel assignment: a value in a register moves there directly, one in its slot is
// loaded, and constants are set last. A value kept in a register of the other class
// goes through its slot.
func (b *Backend) moveCallArgs(args []ir.Arg, params []wasm.ValType) {
	var ints, vecs []regalloc.Move
	var consts []int
	for i := 0; i < len(params) && i < numRegParams; i++ {
		typ := params[i]
		isVec := isFloatType(typ)
		target := paramRegs[i]
		if isVec {
			target = paramVecRegs[i]
		}
		arg := args[i]
		if arg.Kind != ir.ArgReg {
			consts = append(consts, i)
			continue
		}
		m := regalloc.Move{V: int(arg.Value), Typ: typ, Dst: target}
		phys, inInt := b.ra.GetPhys(arg)
		vec, inVec := b.ra.GetFloatPhys(arg)
		switch {
		case inInt && !isVec:
			m.Src = phys
		case inVec && isVec:
			m.Src = vec
		case inInt:
			b.mem(arm64.Strx, phys, regVSP, slotDisp(m.V))
			m.FromSlot = true
		case inVec:
			b.mem(arm64.StrD, vec, regVSP, slotDisp(m.V))
			m.FromSlot = true
		default:
			m.FromSlot = true
		}
		if m.Src == m.Dst && !m.FromSlot {
			continue
		}
		if isVec {
			vecs = append(vecs, m)
		} else {
			ints = append(ints, m)
		}
	}
	regalloc.ResolveMoves(ints, tmpC, b.emitMove)
	regalloc.ResolveMoves(vecs, regalloc.NoPhys, b.emitMove)
	for _, i := range consts {
		typ := params[i]
		if typ == wasm.ValTypeV128 {
			b.loadVecConst(b.vecConst(args[i]), paramVecRegs[i])
			continue
		}
		if isFloatType(typ) {
			b.asm.MovConst(is64Type(typ), tmpC, uint64(args[i].Value))
			b.asm.FmovToFloat(is64Type(typ), paramVecRegs[i], tmpC)
		} else {
			b.asm.MovConst(is64Type(typ), paramRegs[i], uint64(args[i].Value))
		}
	}
}

// isTailCall reports whether the call at instIdx replaces the function's frame: it is
// marked as a tail call, and the instruction after it, which nothing else jumps to,
// returns its result.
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

// emitTailCallFrame turns the function's frame into the callee's: the callee-saved
// registers are restored, the arguments beyond the sixth move down from where a call
// puts them to this frame's parameter slots, and the link register holds the return
// address again. The register arguments are in place by now, and nothing reads the
// frame's values afterwards.
func (b *Backend) emitTailCallFrame(instIdx int, params []wasm.ValType) {
	if b.shrink.SaveAt < 0 || b.shrink.Restores[b.blockOf[instIdx+1]] {
		b.emitCalleeRestores()
	}
	for i := numRegParams; i < len(params); i++ {
		b.mem(arm64.LdrQ, vecA, regVSP, int32(b.frameSize())+slotDisp(i))
		b.mem(arm64.StrQ, vecA, regVSP, slotDisp(i))
	}
	b.mem(arm64.Ldrx, arm64.LR, regVSP, abi.ReturnAddrOff)
}

// branchTo emits the branch of a call (or, without link, of a tail call) to sym.
func (b *Backend) branchTo(sym ir.SymbolID, link bool) {
	a := b.asm
	switch {
	case !b.opts.DisableDirectRecursionJumps && sym.Module() == uint32(b.fctx.ModuleID) && sym.Func() == uint32(b.fctx.FuncID):
		if link {
			a.Bl(b.funcStartLabel)
		} else {
			a.B(b.funcStartLabel)
		}
	case sym.Module() == uint32(b.fctx.ModuleID):
		// In this module's code, in reach of a branch (see PatchLocalCall).
		at := 0
		if link {
			at = a.BlReloc()
		} else {
			at = a.BReloc()
		}
		b.relocs = append(b.relocs, pendingReloc{sym: sym, at: at, pcRel: true})
	default:
		// The address is a literal, written when the modules are linked.
		lit := b.nextLabel()
		over := b.nextLabel()
		a.LdrLiteral(true, tmpC, lit)
		if link {
			a.Blr(tmpC)
			a.B(over)
		} else {
			a.Br(tmpC)
		}
		a.Label(lit)
		a.Word(0)
		a.Word(0)
		a.Label(over)
		b.relocs = append(b.relocs, pendingReloc{sym: sym, label: lit})
	}
}

func (b *Backend) assembleCallStatic(instIdx int, inst ir.Inst) {
	sym := inst.Args[0].SymbolID()
	callee := b.getFuncByID(sym)
	args := inst.Args[1:]
	frame := int64(b.frameSize())

	b.storeStackArgs(args, callee.Params)
	if b.isTailCall(instIdx, inst) {
		b.moveCallArgs(args, callee.Params)
		b.emitTailCallFrame(instIdx, callee.Params)
		b.branchTo(sym, false)
		return
	}
	if !b.opts.GuardPages {
		b.spillArgs(instIdx) // for the stack growth stub, which reloads them
	}
	b.emitStackCheck(instIdx)
	b.moveCallArgs(args, callee.Params)
	b.addConst(true, regVSP, regVSP, frame)
	b.branchTo(sym, true)
	b.addConst(true, regVSP, regVSP, -frame)
	b.storeCallResult(inst.Dst, callee.Results)
}

func (b *Backend) assembleCallIndirect(instIdx int, inst ir.Inst) {
	a := b.asm
	typeIdx := inst.Args[0].Value
	mod := b.fctx.State.Modules[b.fctx.ModuleID]
	if int(typeIdx) >= len(mod.Types) {
		panic(unsupported(inst))
	}
	sig := mod.Types[typeIdx]
	args := inst.Args[3:]
	frame := int64(b.frameSize())
	tail := b.isTailCall(instIdx, inst)

	if !tail && !b.opts.GuardPages {
		b.spillArgs(instIdx) // for the stack growth stub, which reloads them
	}
	b.storeStackArgs(args, sig.Params)

	// The table entry (vm.TableEntry), in tmpB.
	outOfBounds := b.getTrapLabel(abi.TrapCodeTableOutOfBounds)
	b.loadInt(inst.Args[2], false, tmpA)
	if table := inst.Args[1].Value; table == 0 {
		b.mem(arm64.Ldrx, tmpB, regEnv, abi.OffsetTableLen)
		a.Cmp(true, tmpA, tmpB)
		b.jcc(arm64.HS, outOfBounds)
		b.mem(arm64.Ldrx, tmpB, regEnv, abi.OffsetTable)
	} else {
		// Another table: its entries and length are a pair in the array at Env.Tables.
		b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetTables)
		b.mem(arm64.Ldrx, tmpB, tmpC, int32(table*16+8))
		a.Cmp(true, tmpA, tmpB)
		b.jcc(arm64.HS, outOfBounds)
		b.mem(arm64.Ldrx, tmpB, tmpC, int32(table*16))
	}
	a.AddShifted(true, tmpB, tmpB, tmpA, arm64.LSL, abi.TableEntryShift)

	// An entry never set has no code.
	b.mem(arm64.Ldrx, tmpC, tmpB, abi.TableEntryCodeAddr)
	b.jz(true, tmpC, false, outOfBounds)
	// The function's type must be the call's. The runtime writes its number for the
	// type in the literal.
	b.mem(arm64.Ldrw, tmpA, tmpB, abi.TableEntryTypeIndex)
	b.loadLiteral32(tmpAddr, uint32(typeIdx), ir.PatchFuncType)
	a.Cmp(false, tmpA, tmpAddr)
	b.jcc(arm64.NE, b.getTrapLabel(abi.TrapCodeIndirectCallSignatureMismatch))
	// A function of another instance runs on that instance's state: Go calls it.
	b.mem(arm64.Ldrx, tmpA, tmpB, abi.TableEntryOwner)
	a.Cmp(true, tmpA, regEnv)
	done := b.nextLabel()
	if slices.Contains(sig.Params, wasm.ValTypeV128) || slices.Contains(sig.Results, wasm.ValTypeV128) {
		b.jcc(arm64.NE, b.getTrapLabel(abi.TrapCodeForeignCallUnsupported))
	} else {
		fc := foreignCall{label: b.nextLabel(), doneLabel: done, instIdx: instIdx, sig: sig}
		b.jcc(arm64.NE, fc.label)
		b.foreign = append(b.foreign, fc)
	}
	// The target waits in Env.ActiveFunc, which a stack growth keeps, while the
	// arguments take their registers.
	b.mem(arm64.Strx, tmpC, regEnv, abi.OffsetActiveFunc)

	if tail {
		b.moveCallArgs(args, sig.Params)
		b.emitTailCallFrame(instIdx, sig.Params)
		b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetActiveFunc)
		a.Br(tmpC)
		a.Label(done)
		b.storeCallResult(inst.Dst, sig.Results)
		return
	}
	b.emitStackCheck(instIdx)
	b.moveCallArgs(args, sig.Params)
	b.addConst(true, regVSP, regVSP, frame)
	b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetActiveFunc)
	a.Blr(tmpC)
	b.addConst(true, regVSP, regVSP, -frame)
	a.Label(done)
	b.storeCallResult(inst.Dst, sig.Results)
}

// emitForeignCall emits the cold stub of a call_indirect whose table entry, in tmpB,
// belongs to another instance: Go makes the call (see vm.FuncCaller), with the
// arguments and the first result passed as a host call's are.
func (b *Backend) emitForeignCall(fc *foreignCall) {
	b.asm.Label(fc.label)
	b.ra.Pos = 2*fc.instIdx + 1
	args := b.fn.Code[fc.instIdx].Args[3:]
	b.mem(arm64.Strx, tmpB, regEnv, abi.OffsetForeignEntry)
	b.spillArgs(fc.instIdx)
	b.emitRuntimeExit(fc.instIdx, abi.TrapCodeForeignCall, func() {
		b.writeHostCallArgs(args, fc.sig.Params)
		b.setHeader64(abi.OffsetActiveFunc, uint64(b.fctx.FuncID))
		b.asm.MovConst(false, tmpC, uint64(len(args)))
		b.mem(arm64.Strw, tmpC, regEnv, abi.OffsetHostNumArgs)
	})
	b.resultToVec(fc.sig.Results)
	b.asm.B(fc.doneLabel)
}

// resultToVec copies a float result that Go returned in X0 to V0, where a call
// leaves one.
func (b *Backend) resultToVec(results []wasm.ValType) {
	if len(results) > 0 && isFloatType(results[0]) {
		b.asm.FmovToFloat(results[0] == wasm.ValTypeF64, vecRet, regRet)
	}
}

// storeCallResult stores a call's first result, returned in X0 or V0, to dst.
func (b *Backend) storeCallResult(dst ir.Arg, results []wasm.ValType) {
	if dst.Kind == 0 || len(results) == 0 {
		return
	}
	switch t := results[0]; t {
	case wasm.ValTypeF32, wasm.ValTypeF64:
		b.putVec(dst, vecRet, t == wasm.ValTypeF64)
	case wasm.ValTypeV128:
		b.putV(dst, vecRet)
	default:
		b.putInt(dst, regRet, is64Type(t))
	}
}

// assembleCallResult loads a result after the first of the call before it, from the
// callee's frame (see ir.InstCallResult).
func (b *Backend) assembleCallResult(inst ir.Inst) {
	typ := wasmType(inst.Args[1])
	reg := uint8(regRet)
	if isFloatType(typ) {
		reg = vecRet
	}
	b.loadSlot(typ, int32(b.frameSize())+slotDisp(int(inst.Args[0].Value)), reg)
	b.storeCallResult(inst.Dst, []wasm.ValType{typ})
}

func (b *Backend) assembleCallHost(instIdx int, inst ir.Inst) {
	importIdx := uint32(inst.Args[0].Value)
	typeIdx := int(inst.Args[1].Value)
	args := inst.Args[2:]
	mod := b.fctx.State.Modules[b.fctx.ModuleID]
	if typeIdx >= len(mod.Types) {
		panic(unsupported(inst))
	}
	sig := mod.Types[typeIdx]

	b.spillArgs(instIdx)
	b.emitRuntimeExit(instIdx, abi.TrapCodeHostCall, func() {
		b.writeHostCallArgs(args, sig.Params)
		b.setHeader64(abi.OffsetActiveFunc, uint64(b.fctx.FuncID))
		// The runtime writes its number for the import in the literal.
		b.loadLiteral32(tmpC, importIdx, ir.PatchHostFunc)
		b.mem(arm64.Strw, tmpC, regEnv, abi.OffsetHostFuncID)
		b.asm.MovConst(false, tmpC, uint64(len(args)))
		b.mem(arm64.Strw, tmpC, regEnv, abi.OffsetHostNumArgs)
	})
	// Go returns the first result in X0, a float as its bits.
	if inst.Dst.Kind != 0 && len(sig.Results) > 0 {
		b.putInt(inst.Dst, regRet, is64Type(sig.Results[0]))
	}
}

// writeHostCallArgs writes a host call's arguments to consecutive 8-byte words of the
// area at [VSP+frameSize], where Go reads them.
func (b *Backend) writeHostCallArgs(args []ir.Arg, params []wasm.ValType) {
	for i, arg := range args {
		typ := wasm.ValTypeI64
		if i < len(params) {
			typ = params[i]
		}
		if typ == wasm.ValTypeV128 {
			// Refused when the module is loaded (imports) or trapped before the exit
			// (calls into another instance): Go's calls carry 64-bit values.
			panic(unsupported(typ))
		}
		b.writeArgWord(arg, is64Type(typ), int32(b.frameSize()+i*8))
	}
}

// helperExit has Go run the helper of the instruction at instIdx, with args as 32-bit
// values, and resumes with its answer in X0.
func (b *Backend) helperExit(instIdx int, code abi.TrapCode, args []ir.Arg) {
	b.spillArgs(instIdx)
	b.emitRuntimeExit(instIdx, code, func() {
		for i, arg := range args {
			b.writeArgWord(arg, false, int32(b.frameSize()+i*8))
		}
	})
}

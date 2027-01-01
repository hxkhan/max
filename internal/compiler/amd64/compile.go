package amd64

import (
	"fmt"
	"github.com/hxkhan/max/internal/compiler/regalloc"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/ir"
)

// CompileFunc translates an IR function into native AMD64 machine code.
func (b *Backend) CompileFunc(fn *ir.Func, fctx CompileContext) (_ CompiledFunc, err error) {
	defer ir.RecoverInternal("amd64 backend", &err)
	if len(fn.Code) == 0 {
		return CompiledFunc{}, nil
	}

	b.reset(fn, fctx)
	b.analyze()

	b.emitPrologue()
	prologueEnd := b.asm.PendingLen()
	instStart := b.emitBody()
	epilogueStart := b.asm.PendingLen()
	b.emitEpilogueBlock()
	b.emitColdCode()

	length := b.asm.Link()
	if length == 0 {
		return CompiledFunc{}, fmt.Errorf("no machine code is generated")
	}
	code := make([]byte, length)
	b.asm.Put(code)

	out := CompiledFunc{
		Code:           code,
		Relocs:         b.funcRelocations(),
		InternalFixups: b.jumpTableFixups(),
		BackendSlots:   b.ra.NumCalleeSavedUsed,
		Patches:        b.funcPatches(),
		Features:       b.asm.Features(),
	}
	if b.opts.GenerateDisasm {
		out.DisasmInfo = b.disasmInfo(length, prologueEnd, epilogueStart, instStart)
	}
	return out, nil
}

// reset prepares the backend for compiling fn, discarding the previous function's state.
func (b *Backend) reset(fn *ir.Func, fctx CompileContext) {
	b.asm.Reset()
	b.funcRelocs = 0
	b.fn = fn
	b.fctx = fctx
	b.opts = fctx.Options

	b.pendingGrow = b.pendingGrow[:0]
	b.pendingHostCalls = b.pendingHostCalls[:0]
	b.pendingForeign = b.pendingForeign[:0]
	b.spillNext = 0
	b.pendingJumpTables = b.pendingJumpTables[:0]
	b.pendingPolls = b.pendingPolls[:0]
	clear(b.trapLabels[:])
	b.trapsUsed = b.trapsUsed[:0]
	b.patches = b.patches[:0]
	b.raxReg = -1
	b.bounds.Reset()

	b.funcStartLabel = b.nextLabel()
	b.funcEpilogueLabel = b.nextLabel()
	b.funcReturnLabel = b.nextLabel()
}

// analyze decides the SIB fusions and the register allocation, and with them the frame.
func (b *Backend) analyze() {
	fn := b.fn
	// One CFG and liveness, built on first use, serves every analysis of this function.
	// (SIB fusion only skips emitting instructions; it does not change the IR.)
	fl := regalloc.NewFuncLiveness(fn.Code)

	// SIB fusion is decided before register allocation so that fused shift temporaries,
	// which are never materialized, do not consume physical registers.
	b.sibFused = nil
	if !b.opts.DisableSIBFusion {
		b.sibBuf = findSIBFusions(fn.Code, b.sibBuf, fl)
		b.sibFused = b.sibBuf
	}

	if !b.opts.DisableRegAlloc {
		b.ra = analyzeRegisters(fn, b.sibFused, fl)
	} else {
		b.ra = regalloc.Allocation{EntryLive: fl.EntryLive()}
	}

	b.origFrameSlots = 0
	if fn.Out != nil {
		b.origFrameSlots = fn.Out.FrameSlots
	}
	b.frameSlots = b.origFrameSlots + b.ra.NumCalleeSavedUsed

	b.shrink = regalloc.ShrinkWrap{SaveAt: -1}
	b.blockOf = nil
	if b.ra.NumCalleeSavedUsed > 0 && !b.opts.DisableShrinkWrap {
		cfg, _ := fl.Get()
		b.shrink = regalloc.PlanShrinkWrap(cfg, fn.Code, &b.ra)
		b.blockOf = cfg.BlockOf
	}

	b.findPollSites()
}

// emitBody emits the function's instructions, skipping unreachable ones. With
// GenerateDisasm it returns where each instruction's code starts (an index into the
// assembler's pending instructions, -1 for one not emitted).
func (b *Backend) emitBody() (instStart []int) {
	code := b.fn.Code
	if b.opts.GenerateDisasm {
		instStart = make([]int, len(code))
		for i := range instStart {
			instStart[i] = -1
		}
	}

	dead := false
	for i := 0; i < len(code); i++ {
		inst := code[i]
		if inst.Flags.IsJumpTarget() {
			dead = false
			b.raxReg = -1
			b.bounds.Reset() // other predecessors have checked nothing
			if b.pollAt != nil && b.pollAt[i] {
				// A loop header: aligned, so that the loop's fetch and the predictors do
				// not depend on where it fell (a poll's cost was seen to triple with
				// its address), and polled for preemption.
				b.asm.Align(loopAlign)
				b.asm.Label(int64(i))
				if !b.opts.DisablePreemption {
					b.emitPoll()
				}
			} else {
				b.asm.Label(int64(i))
			}
		}
		if dead {
			continue
		}
		if instStart != nil {
			instStart[i] = b.asm.PendingLen()
		}
		// RAX forwarding is owned here: each emitter sees the value the previous one left
		// in RAX and must call setRaxReg to forward a new one; anything else invalidates it.
		currentRax, currentRax64 := b.raxReg, b.raxReg64
		b.raxReg = -1
		if b.opts.DisablePeepholeForwarding {
			currentRax = -1
		}
		// Operands and results of instruction i are in their webs at 2i+1; a fused pair is
		// emitted at the second instruction, where the first one's operands are read too.
		b.ra.Pos = 2*i + 1
		if i == b.shrink.SaveAt {
			b.emitCalleeSaves()
		}
		b.emitSpills(2 * i)
		b.raxHolds, b.raxHolds64 = currentRax, currentRax64
		if b.sibFused != nil && b.sibFused[i] {
			b.ra.Pos = 2*(i+1) + 1
			b.emitSpills(2 * (i + 1))
			b.instStartLen = b.asm.PendingLen()
			b.assembleSIB(i)
			b.emitSpills(2*(i+1) + 1)
			b.bounds.Forget(code[i+1].Dst)
			i++ // skip next instruction as it was fused
			continue
		}
		b.instStartLen = b.asm.PendingLen()
		b.assembleInst(i, inst, currentRax)
		b.emitSpills(2*i + 1)
		b.bounds.Forget(inst.Dst)
		if inst.Kind.IsTerminator() {
			dead = true
		}
	}
	return instStart
}

// loopAlign is the alignment of loop headers (see emitBody).
const loopAlign = 16

// unsupported is the panic value for an instruction the emitters cannot lower. Validation
// admits no such instruction, so it is a compiler bug, and CompileFunc returns it as an
// *ir.InternalError.
func unsupported(what any) string { return fmt.Sprintf("can't assemble: %v", what) }

// emitColdCode emits, after the epilogue, the code the body branches to on rare paths:
// the trap stubs, the stack growth stubs, and the resume tails of host calls and runtime
// helpers.
func (b *Backend) emitColdCode() {
	// First, as they may use traps and add host call resume tails.
	for i := range b.pendingForeign {
		b.emitForeignCall(&b.pendingForeign[i])
	}

	for _, ut := range b.trapsUsed {
		b.asm.Label(ut.label)
		b.emitTrap(ut.code)
	}

	for i := range b.pendingGrow {
		stub := &b.pendingGrow[i]
		b.asm.Label(stub.growLabel)
		if stub.savedReg != 0 {
			b.asm.MovqRegMem(stub.savedReg, regEnv, abi.OffsetActiveFunc)
		}
		b.asm.MovqRegMem(regVSP, regEnv, abi.OffsetTmp)
		stub.resumeLabel = stub.okLabel
		if len(stub.reloads) > 0 || b.opts.DebugPoisonClobbers {
			stub.resumeLabel = b.nextLabel()
		}
		b.emitResumableExit(abi.TrapCodeGrowStack, stub.resumeLabel)
		if stub.resumeLabel != stub.okLabel {
			b.asm.Label(stub.resumeLabel)
			if b.opts.DebugPoisonClobbers {
				b.emitPoisonClobbers(false, false)
			}
			for _, r := range stub.reloads {
				b.loadCallArgFromSlot(r.arg, r.typ, r.targetReg)
			}
			b.asm.Jmp32(stub.okLabel)
		}
	}

	// A poll's stub (see emitPoll) records the active function for a stack trace, as a
	// host call's exit does, since an interrupt ends the call with one.
	for _, p := range b.pendingPolls {
		b.asm.Label(p.label)
		b.asm.MovqRegMem(amd64.RAX, regEnv, abi.OffsetPreemptGPRs)
		b.asm.MovqConst32Mem(int32(b.fctx.FuncID), regEnv, abi.OffsetActiveFunc)
		b.asm.LeaqRipLabel(p.resumeLabel, amd64.RAX)
		b.asm.MovqRegMem(amd64.RAX, regEnv, abi.OffsetPreemptResume)
		b.asm.JmpMem(regEnv, abi.OffsetPreemptSavePC)
	}

	// The resume tails exist only when poisoning.
	for i := range b.pendingHostCalls {
		call := &b.pendingHostCalls[i]
		if call.resumeLabel != call.okLabel {
			b.asm.Label(call.resumeLabel)
			b.emitPoisonClobbers(true, false) // RAX carries the host return value
			b.asm.Jmp32(call.okLabel)
		}
	}
}

// funcRelocations returns the function's relocations, with each target offset moved
// from an instruction index to the byte offset of the field to patch.
func (b *Backend) funcRelocations() []Relocation {
	relocs := make([]Relocation, b.funcRelocs)
	copy(relocs, b.relocs[len(b.relocs)-b.funcRelocs:])
	for i := range relocs {
		rel := &relocs[i]
		const mov64width, jmp32width = 2, 1 // opcode bytes before the patched field
		width := int32(mov64width)
		if rel.PCRel {
			width = jmp32width
		}
		rel.TargetOffset = int(b.asm.OffsetOf(rel.TargetOffset) + width)
	}
	return relocs
}

// emitPatched emits, with emit, one instruction whose last four bytes are an immediate
// holding index, to be replaced by the runtime's number for it (see ir.Patch).
func (b *Backend) emitPatched(kind ir.PatchKind, index uint32, emit func()) {
	b.patches = append(b.patches, pendingPatch{inst: b.asm.PendingLen(), kind: kind, index: index})
	emit()
}

// funcPatches returns the patches with their instruction indices turned into the byte
// offsets of the immediates.
func (b *Backend) funcPatches() []ir.Patch {
	if len(b.patches) == 0 {
		return nil
	}
	out := make([]ir.Patch, len(b.patches))
	for i, p := range b.patches {
		out[i] = ir.Patch{Offset: b.asm.EndOf(p.inst) - 4, Kind: p.kind, Index: p.index}
	}
	return out
}

// jumpTableFixups returns the jump table entries to patch with absolute addresses once
// the code is placed.
func (b *Backend) jumpTableFixups() []compiler.InternalFixup {
	fixups := make([]compiler.InternalFixup, 0, len(b.pendingJumpTables)*4)
	for _, jt := range b.pendingJumpTables {
		tableOffset := int(b.asm.OffsetOf(jt.instIndex))
		for i, targetLabel := range jt.targets {
			fixups = append(fixups, compiler.InternalFixup{
				Offset:       tableOffset + i*8,
				TargetOffset: int(b.asm.LabelOffset(targetLabel)),
			})
		}
	}
	return fixups
}

// disasmInfo describes the linked code of length bytes for disassembly: where the
// prologue ends and the epilogue starts, the jump tables, the register assignment and
// where each IR instruction's code starts (see emitBody).
func (b *Backend) disasmInfo(length, prologueEnd, epilogueStart int, instStart []int) *ir.DisasmInfo {
	offsetOf := func(idx int) int32 {
		if idx >= 0 && idx < b.asm.PendingLen() {
			return b.asm.OffsetOf(idx)
		}
		return int32(length)
	}

	disasm := &ir.DisasmInfo{
		PrologueEnd: offsetOf(prologueEnd),
		EpilogueOff: offsetOf(epilogueStart),
	}
	for _, jt := range b.pendingJumpTables {
		disasm.JumpTables = append(disasm.JumpTables, ir.JumpTableInfo{
			Offset:  b.asm.OffsetOf(jt.instIndex),
			Entries: len(jt.targets),
		})
	}
	for c := range b.ra.Class {
		isFloat := regalloc.Class(c) == regalloc.FloatClass
		for _, p := range b.ra.Class[c].Promoted {
			name := amd64.RegName(p.Phys)
			if isFloat {
				name = fmt.Sprintf("XMM%d", p.Phys)
			}
			disasm.PromotedRegs = append(disasm.PromotedRegs, ir.PromotedRegInfo{
				VReg:          p.Vreg,
				PhysReg:       name,
				IsFloat:       isFloat,
				IsCallerSaved: p.CallerSaved,
				FirstDef:      p.FirstDef,
				LastUse:       p.LastUse,
			})
		}
	}
	for i, start := range instStart {
		off := int32(-1)
		if start >= 0 {
			off = offsetOf(start)
		}
		inst := b.fn.Code[i]
		disasm.IRInsts = append(disasm.IRInsts, ir.IRInstInfo{
			Index:    i,
			Offset:   off,
			Text:     inst.Format(b.fctx.State),
			IsTarget: inst.Flags.IsJumpTarget(),
		})
	}
	return disasm
}

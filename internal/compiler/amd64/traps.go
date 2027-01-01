package amd64

import (
	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

type usedTrap struct {
	label int64
	code  abi.TrapCode
}

type pendingJumpTable struct {
	instIndex int
	targets   []int64
}

type pendingGrowStub struct {
	growLabel   int64
	okLabel     int64
	resumeLabel int64 // where execution resumes after the exit; okLabel unless reloads exist
	savedReg    uint8
	// reloads lists the register arguments whose loads were elided because the value
	// already sat in its parameter register. The exit clobbers every caller-saved
	// register, so the stub reloads them from their (spilled) slots before resuming.
	reloads []callArgReload
}

type callArgReload struct {
	arg       ir.Arg
	typ       wasm.ValType
	targetReg uint8
}

type pendingHostCall struct {
	okLabel     int64
	resumeLabel int64 // where execution resumes after the exit; okLabel unless poisoning
}

// emitStackCheck branches to a stack growth stub (see addGrowStub) when the callee's
// frame, frameSize bytes above the caller's, would start past Env.StackLimit, and
// returns the stub's label and the label it resumes at. With guard pages there is no
// check: the virtual stack is followed by a guard region, so a call past its end
// faults instead (see vm.NewGuardedEnv), and both labels are 0.
func (b *Backend) emitStackCheck(frameSize int) (growLabel, okLabel int64) {
	if b.opts.GuardPages {
		return 0, 0
	}
	growLabel, okLabel = b.nextLabel(), b.nextLabel()
	b.asm.LeaqMemReg(regVSP, amd64.RAX, int32(frameSize))
	b.asm.CmpqRegMem(amd64.RAX, regEnv, abi.OffsetStackLimit)
	b.asm.Jae(growLabel)
	b.asm.Label(okLabel)
	return growLabel, okLabel
}

// addGrowStub records the stack growth stub for a check emitted by emitStackCheck.
func (b *Backend) addGrowStub(growLabel, okLabel int64, reloads []callArgReload) {
	if growLabel == 0 {
		return
	}
	b.pendingGrow = append(b.pendingGrow, pendingGrowStub{
		growLabel: growLabel,
		okLabel:   okLabel,
		reloads:   reloads,
	})
}

// emitResumableExit leaves JIT code for Go with code in Env.trapCode, recording in
// Env.resumePC that Go re-enters at resumeLabel.
func (b *Backend) emitResumableExit(code abi.TrapCode, resumeLabel int64) {
	b.asm.LeaqRipLabel(resumeLabel, amd64.RAX)
	b.asm.MovqRegMem(amd64.RAX, regEnv, abi.OffsetResumePC)
	b.asm.MovqConst32Mem(int32(code), regEnv, abi.OffsetTrapCode)
	b.asm.JmpMem(regEnv, abi.OffsetExitPC)
}

// emitRuntimeExit has Go service the instruction at instIdx (a host call or memory
// helper) and resumes after it. It owns the whole round trip:
//
//   - register arguments in caller-saved registers are spilled first, so writeArgs
//     may read them from their slots (the other caller-saved values live across the
//     exit are reloaded after it by the allocator's spills; see spillCallerSavedRegs
//     and emitSpills);
//   - writeArgs stores the arguments in the area at [RSI+frameSize] (hostArgsPtr) and
//     any extra Env fields;
//   - Env.tmp saves RSI, and Go resumes at a label that poisons the clobberable
//     registers under DebugPoisonClobbers (see pendingHostCalls) before continuing;
//   - the caller then writes the result from RAX.
func (b *Backend) emitRuntimeExit(instIdx int, code abi.TrapCode, frameSize int, writeArgs func()) {
	b.spillCallerSavedRegs(instIdx)
	writeArgs()
	b.asm.MovqRegMem(regVSP, regEnv, abi.OffsetTmp)
	b.asm.LeaqMemReg(regVSP, amd64.RAX, int32(frameSize))
	b.asm.MovqRegMem(amd64.RAX, regEnv, abi.OffsetHostArgsPtr)
	call := pendingHostCall{okLabel: b.nextLabel()}
	call.resumeLabel = call.okLabel
	if b.opts.DebugPoisonClobbers {
		call.resumeLabel = b.nextLabel()
	}
	b.emitResumableExit(code, call.resumeLabel)
	b.pendingHostCalls = append(b.pendingHostCalls, call)
	b.asm.Label(call.okLabel)
}

// poisonGPR is written into clobberable general-purpose registers by DebugPoisonClobbers.
const poisonGPR = 0x0BADC0DE0BADC0DE

// emitPoisonClobbers overwrites the registers that the calling and exit conventions allow
// to be clobbered: RCX, RDX, R8-R11 and XMM0-XMM15, plus RAX unless keepRAX. XMM0 is kept
// when keepXMM0. Used only under DebugPoisonClobbers. (R14 is the goroutine, never
// clobbered; RBP is callee-saved.)
func (b *Backend) emitPoisonClobbers(keepRAX, keepXMM0 bool) {
	gprs := []uint8{amd64.RCX, amd64.RDX, amd64.R8, amd64.R9, amd64.R10, amd64.R11}
	if !keepRAX {
		gprs = append(gprs, amd64.RAX)
	}
	for _, r := range gprs {
		b.asm.MovqConst64Reg(poisonGPR, r)
	}
	for x := uint8(amd64.XMM0); x <= amd64.XMM15; x++ {
		if x == amd64.XMM0 && keepXMM0 {
			continue
		}
		b.asm.PcmpeqdRegReg(x, x) // all ones: a NaN for every float width
	}
}

func (b *Backend) nextLabel() int64 {
	b.labelSeq++
	return 1_000_000 + b.labelSeq
}

func (b *Backend) getTrapLabel(code abi.TrapCode) int64 {
	idx := int(code)
	if !b.opts.DisableColdTrapSinking && idx < len(b.trapLabels) && b.trapLabels[idx] != 0 {
		return b.trapLabels[idx]
	}
	lbl := b.nextLabel()
	if !b.opts.DisableColdTrapSinking && idx < len(b.trapLabels) {
		b.trapLabels[idx] = lbl
	}
	b.trapsUsed = append(b.trapsUsed, usedTrap{label: lbl, code: code})
	return lbl
}

func (b *Backend) emitTrap(code abi.TrapCode) {
	b.asm.MovqRegMem(regVSP, regEnv, abi.OffsetTmp)
	b.asm.MovqConst32Mem(int32(b.fctx.FuncID), regEnv, abi.OffsetActiveFunc)
	b.asm.MovqConst32Mem(int32(code), regEnv, abi.OffsetTrapCode)
	b.asm.JmpMem(regEnv, abi.OffsetExitPC)
	b.asm.Ud2()
}

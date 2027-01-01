// Package arm64 generates AArch64 machine code from the IR.
//
// Registers:
//
//	X19  the *vm.Env
//	X20  the virtual stack pointer: the base of the active frame
//	X21  the linear memory's base
//	X0   the first result; X0-X5 and V0-V5 carry the first six parameters
//	X0, X8, X9, X16, X17 and V0, V16-V18 are scratch
//	V0 carries a float or vector result, and V0-V5 such parameters
//	X1-X7, X10-X14 hold values, and are lost at a call
//	X15  the memory's base plus the address last accessed (see Backend.addrBase)
//	X22-X25 hold values, and are kept across calls
//	V1-V7, V19-V31 hold float values, and are lost at a call
//
// X28 (Go's goroutine), X29, the stack pointer and X18 are never written; X26 and X27
// are left alone as well. A call is a BL, and a function stores the return address at
// [X20-16] on entry and returns through it, so the frames are the same as amd64's (see
// docs/virtual_stack.md) and the Go runtime walks them the same way.
package arm64

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/asm/arm64"
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/compiler/bounds"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

type (
	Options        = compiler.Options
	CompileContext = compiler.CompileContext
	Relocation     = compiler.Relocation
	CompiledFunc   = compiler.CompiledFunc
)

var _ compiler.Backend = (*Backend)(nil)

const (
	regEnv = arm64.X19
	regVSP = arm64.X20
	regMem = arm64.X21

	regRet = arm64.X0 // the first result, and a scratch register
	tmpA   = arm64.X8
	tmpB   = arm64.X9
	tmpC   = arm64.X16
	// regBase holds the memory's base plus a 32-bit address, for the accesses that
	// follow the one that computed it (see Backend.addrBase). Nothing else writes it.
	regBase = arm64.X15
	// tmpAddr is written by the helpers that reach an offset or a constant no instruction
	// encodes (mem, addConst); nothing else may hold a value in it across them.
	tmpAddr = arm64.X17

	vecRet = 0 // V0: the first float result, and a scratch register
	vecA   = 16
	vecB   = 17
	vecC   = 18

	numRegParams = 6
)

var paramRegs = [numRegParams]uint8{arm64.X0, arm64.X1, arm64.X2, arm64.X3, arm64.X4, arm64.X5}
var paramVecRegs = [numRegParams]uint8{0, 1, 2, 3, 4, 5}

// target describes arm64's registers to the allocator (see the package comment).
var target = regalloc.Target{
	IntPool: []regalloc.PoolReg{
		{Reg: arm64.X1, CallerSaved: true}, {Reg: arm64.X2, CallerSaved: true},
		{Reg: arm64.X3, CallerSaved: true}, {Reg: arm64.X4, CallerSaved: true},
		{Reg: arm64.X5, CallerSaved: true}, {Reg: arm64.X6, CallerSaved: true},
		{Reg: arm64.X7, CallerSaved: true}, {Reg: arm64.X10, CallerSaved: true},
		{Reg: arm64.X11, CallerSaved: true}, {Reg: arm64.X12, CallerSaved: true},
		{Reg: arm64.X13, CallerSaved: true}, {Reg: arm64.X14, CallerSaved: true},
		{Reg: arm64.X22}, {Reg: arm64.X23}, {Reg: arm64.X24}, {Reg: arm64.X25},
	},
	FloatPool: []uint8{
		1, 2, 3, 4, 5, 6, 7,
		19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
	},
	ParamRegs:      paramRegs[:],
	ParamFloatRegs: paramVecRegs[:],
	IsCallSite:     isCallSite,
}

// isCallSite reports whether an instruction of kind k overwrites the caller-saved
// registers: the calls, and everything done by an exit to Go.
func isCallSite(k ir.InstKind) bool {
	switch k {
	case ir.InstCallStatic, ir.InstCallIndirect, ir.InstCallHost,
		ir.InstMemoryGrow, ir.InstMemoryInit, ir.InstDataDrop, ir.InstTableOp:
		return true
	}
	return false
}

func isCalleeSaved(reg uint8) bool { return reg >= arm64.X22 && reg <= arm64.X25 }

// Backend implements the arm64 code generator.
type Backend struct {
	asm        *arm64.Assembler
	relocs     []pendingReloc
	labelSeq   int64
	fn         *ir.Func
	fctx       CompileContext
	opts       Options
	bounds     bounds.State // how far from each address the block has checked or accessed (see wasmAddr)
	baseVreg   int64        // the register whose address regBase holds, when baseValid
	baseValid  bool
	ra         regalloc.Allocation
	spillNext  int
	farJumps   bool // conditional jumps are compiled as a skipped unconditional jump
	farTests   bool // no branch tests a bit, as that has the shortest reach
	origSlots  int  // the IR's frame
	frameSlots int  // the whole frame: the IR's and the callee-saved save area

	funcStartLabel    int64
	funcEpilogueLabel int64
	funcReturnLabel   int64
	shrink            regalloc.ShrinkWrap
	blockOf           []int

	trapLabels [32]int64
	trapsUsed  []usedTrap
	growStubs  []growStub
	foreign    []foreignCall
	literals   []literal
	// inlineLiterals are the literals emitted in the code of a function too large to
	// reach those after it (see loadLiteral32).
	inlineLiterals []literal
	instOffsets    []int32

	fused    []bool // fused[i]: fn.Code[i] and fn.Code[i+1] are emitted as one (see fusable; nil when disabled)
	fusedBuf []bool // reusable backing storage for fused

	pollAt    []bool // pollAt[i]: fn.Code[i] is a loop header, which polls for preemption
	pollBuf   []bool
	entryPoll bool
	polls     []pendingPoll
}

type usedTrap struct {
	label int64
	code  abi.TrapCode
}

// pendingReloc is a call whose target is another function: a BL at offset at, or the
// literal at label holding the function's address.
type pendingReloc struct {
	sym   ir.SymbolID
	at    int
	label int64
	pcRel bool
}

// literal is a word, two or (with vec) four, of data after the code that an
// instruction loads.
type literal struct {
	label int64
	value uint64
	high  uint64 // the upper two words of a vector
	wide  bool
	vec   bool
	patch ir.PatchKind // nonzero: the runtime writes its number for value here
}

func init() {
	compiler.RegisterBackend(asm.ARM64, func() compiler.Backend { return NewBackend() })
}

// NewBackend creates a new arm64 backend.
func NewBackend() *Backend {
	return &Backend{asm: arm64.NewAssembler()}
}

// Fork returns a new backend for compiling functions on another goroutine.
func (b *Backend) Fork() compiler.Backend { return NewBackend() }

// Arch returns the target architecture.
func (b *Backend) Arch() asm.Arch { return asm.ARM64 }

// frameSize is the distance in bytes from the frame to a callee's frame.
func (b *Backend) frameSize() int { return b.frameSlots*16 + 16 }

func (b *Backend) nextLabel() int64 {
	b.labelSeq++
	return 1_000_000 + b.labelSeq
}

func unsupported(what any) string { return fmt.Sprintf("can't assemble: %v", what) }

// notYet is the panic value for an instruction that validation admits and this backend
// does not compile yet. There is none today.
type notYet string

// farBranchesFromEnv compiles every function the way one over 1 MiB is compiled (see
// CompileFunc), so that the test suites can exercise it: MAX_DEBUG_FAR_BRANCHES=1.
var farBranchesFromEnv = os.Getenv("MAX_DEBUG_FAR_BRANCHES") == "1"

// CompileFunc translates an IR function into arm64 machine code.
func (b *Backend) CompileFunc(fn *ir.Func, fctx CompileContext) (_ CompiledFunc, err error) {
	defer ir.RecoverInternal("arm64 backend", &err)
	defer func() {
		// An instruction this backend does not compile yet is the module's to report,
		// not a compiler bug.
		if r := recover(); r != nil {
			nyi, ok := r.(notYet)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("arm64: %s is not supported yet", string(nyi))
		}
	}()
	if len(fn.Code) == 0 {
		return CompiledFunc{}, nil
	}
	// A branch on a bit reaches 32 KiB, and any other conditional branch 1 MiB. A
	// function with one that does not reach is compiled again without the first kind,
	// and one as large as the second's reach with every conditional jump as a branch
	// over an unconditional one.
	b.farTests, b.farJumps = false, farBranchesFromEnv
	for {
		out, err := b.compile(fn, fctx)
		if err != nil && !b.farJumps && errors.Is(err, arm64.ErrRange) {
			b.farJumps = b.farTests || b.asm.Len() >= 1<<20
			b.farTests = true
			continue
		}
		return out, err
	}
}

func (b *Backend) compile(fn *ir.Func, fctx CompileContext) (CompiledFunc, error) {
	b.reset(fn, fctx)
	b.analyze()

	b.findPollSites()
	b.emitPrologue()
	prologueEnd := b.asm.Len()
	b.emitBody()
	epilogueStart := b.asm.Len()
	b.emitEpilogue()
	b.emitColdCode()

	if err := b.asm.Link(); err != nil {
		return CompiledFunc{}, err
	}
	code := make([]byte, b.asm.Len())
	b.asm.Put(code)

	out := CompiledFunc{Code: code, BackendSlots: b.ra.NumCalleeSavedUsed}
	self := ir.NewSymbolID(uint32(fctx.ModuleID), uint32(fctx.FuncID))
	for _, r := range b.relocs {
		rel := Relocation{SourceID: r.sym, TargetID: self, TargetOffset: r.at, PCRel: r.pcRel}
		if !r.pcRel {
			rel.TargetOffset = b.asm.LabelOffset(r.label)
		}
		out.Relocs = append(out.Relocs, rel)
	}
	for _, lits := range [][]literal{b.literals, b.inlineLiterals} {
		for _, l := range lits {
			if l.patch != 0 {
				out.Patches = append(out.Patches, ir.Patch{Offset: int32(b.asm.LabelOffset(l.label)), Kind: l.patch, Index: uint32(l.value)})
			}
		}
	}
	if b.opts.GenerateDisasm {
		out.DisasmInfo = b.disasmInfo(prologueEnd, epilogueStart)
	}
	return out, nil
}

func (b *Backend) reset(fn *ir.Func, fctx CompileContext) {
	b.asm.Reset()
	b.relocs = b.relocs[:0]
	b.fn, b.fctx, b.opts = fn, fctx, fctx.Options
	b.spillNext = 0
	b.bounds.Reset()
	b.baseValid = false
	clear(b.trapLabels[:])
	b.trapsUsed = b.trapsUsed[:0]
	b.growStubs = b.growStubs[:0]
	b.foreign = b.foreign[:0]
	b.literals = b.literals[:0]
	b.inlineLiterals = b.inlineLiterals[:0]
	b.instOffsets = b.instOffsets[:0]
	b.polls = b.polls[:0]
	b.labelSeq = 0
	b.funcStartLabel = b.nextLabel()
	b.funcEpilogueLabel = b.nextLabel()
	b.funcReturnLabel = b.nextLabel()
}

func (b *Backend) analyze() {
	fn := b.fn
	fl := regalloc.NewFuncLiveness(fn.Code)
	// Before the registers, as the value a pair never materializes takes none.
	b.fused = nil
	if !b.opts.DisableSIBFusion {
		b.fusedBuf = regalloc.FindPairs(fn.Code, b.fusedBuf, fl, fusable)
		b.fused = b.fusedBuf
	}
	if !b.opts.DisableRegAlloc {
		b.ra = regalloc.Analyze(fn, b.fused, fl, &target)
	} else {
		b.ra = regalloc.Allocation{EntryLive: fl.EntryLive()}
	}
	b.origSlots = 0
	if fn.Out != nil {
		b.origSlots = fn.Out.FrameSlots
	}
	b.frameSlots = b.origSlots + b.ra.NumCalleeSavedUsed

	b.shrink = regalloc.ShrinkWrap{SaveAt: -1}
	b.blockOf = nil
	if b.ra.NumCalleeSavedUsed > 0 && !b.opts.DisableShrinkWrap {
		cfg, _ := fl.Get()
		b.shrink = regalloc.PlanShrinkWrap(cfg, fn.Code, &b.ra)
		b.blockOf = cfg.BlockOf
	}
}

func regArg(v int) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: int64(v)} }

func isFloatType(t wasm.ValType) bool { return ir.ClassOf(t) == ir.RegFloat }

func (b *Backend) emitPrologue() {
	a := b.asm
	a.Label(b.funcStartLabel)
	b.ra.Pos = 0
	b.mem(arm64.Strx, arm64.LR, regVSP, abi.ReturnAddrOff)

	// Locals start as zero. A slot is zeroed when its zero can be read from it: the
	// register is live at entry and not kept in a machine register.
	numParams := 0
	if b.fn.Out != nil {
		numParams = len(b.fn.Out.Params)
		numZero := max(b.fn.NumLocals, b.origSlots)
		for v := numParams; v < numZero; v++ {
			if b.inReg(regArg(v)) || !regalloc.LiveAtEntry(b.ra.EntryLive, int64(v)) {
				continue
			}
			b.mem(arm64.Strx, arm64.ZR, regVSP, slotDisp(v))
			if b.fn.Class(int64(v)) != ir.RegInt {
				b.mem(arm64.Strx, arm64.ZR, regVSP, slotDisp(v)+8)
			}
		}
	}

	if b.shrink.SaveAt < 0 {
		b.emitCalleeSaves()
	}

	// A parameter without a register at entry goes to its slot; then the others move
	// to their registers as one parallel assignment.
	for v := 0; v < numParams && v < numRegParams; v++ {
		t := b.fn.Out.Params[v]
		c, in := regalloc.IntClass, paramRegs[v]
		if isFloatType(t) {
			c, in = regalloc.FloatClass, paramVecRegs[v]
		}
		if _, ok := b.ra.Phys(c, regArg(v)); !ok {
			b.storeSlot(t, in, slotDisp(v))
		}
	}
	b.placeParams(regalloc.IntClass, numParams, tmpC)
	b.placeParams(regalloc.FloatClass, numParams, regalloc.NoPhys)

	zeroLimit := max(b.fn.NumLocals, b.origSlots)
	for c := range b.ra.Class {
		for i := range b.ra.Class[c].Promoted {
			p := &b.ra.Class[c].Promoted[i]
			if !p.AtEntry() || int(p.Vreg) < numParams || int(p.Vreg) >= zeroLimit || !regalloc.LiveAtEntry(b.ra.EntryLive, p.Vreg) {
				continue
			}
			if regalloc.Class(c) == regalloc.FloatClass {
				a.FmovToFloat(true, p.Phys, arm64.ZR)
			} else {
				a.MovConst(true, p.Phys, 0)
			}
		}
	}
	b.emitSpills(0)
	if b.entryPoll {
		b.emitPoll()
	}
}

// findPollSites decides where the function polls for preemption (see abi.EnvHeader.G):
// at every loop header, the target of a backward branch, so that every iteration of a
// loop passes a poll; and at its entry if a call can reach it again
// (CompileContext.EntryPoll), so that a recursion polls at every level. Any other
// function runs for a bounded time between polls.
func (b *Backend) findPollSites() {
	b.pollAt, b.entryPoll = nil, false
	if b.opts.DisablePreemption {
		return
	}
	b.entryPoll = b.fctx.EntryPoll
	code := b.fn.Code
	if cap(b.pollBuf) < len(code) {
		b.pollBuf = make([]bool, len(code))
	}
	b.pollAt = b.pollBuf[:len(code)]
	clear(b.pollAt)
	var targets [8]int
	for i := range code {
		inst := &code[i]
		if !inst.Kind.IsBranch() {
			continue
		}
		for _, t := range inst.BranchTargets(targets[:0]) {
			if t <= i && t >= 0 {
				b.pollAt[t] = true
			}
		}
	}
}

// pendingPoll is the cold stub of a preemption poll (see emitPoll).
type pendingPoll struct {
	label, resumeLabel int64
}

// emitPoll emits a preemption poll: a compare of the running goroutine's stack guard
// with abi.StackPreempt, and a branch to a cold stub when they are equal. X28 holds the
// goroutine, as in Go's own code: compiled code never writes it. The stub (see
// emitColdCode) stores the resume address and jumps to vm.preemptSave, which saves the
// registers that hold values and exits to Go; Go resumes through vm.preemptRestore,
// which restores them and continues at resumeLabel. So the poll preserves everything
// but tmpC and the flags, and goes between two instructions of the IR, where both are
// dead: it costs the hot path a load, a compare and a branch not taken.
func (b *Backend) emitPoll() {
	p := pendingPoll{label: b.nextLabel(), resumeLabel: b.nextLabel()}
	b.mem(arm64.Ldrx, tmpC, arm64.X28, abi.GStackGuard0)
	b.asm.CmnImm(true, tmpC, uint32(^abi.StackPreempt)+1) // the guard == StackPreempt
	b.jcc(arm64.EQ, p.label)
	b.asm.Label(p.resumeLabel)
	b.polls = append(b.polls, p)
}

// placeParams moves the parameters of class c that are kept in registers and live at
// entry from where they arrive to their registers.
func (b *Backend) placeParams(c regalloc.Class, numParams int, scratch uint8) {
	var moves []regalloc.Move
	for v := 0; v < numParams; v++ {
		t := b.fn.Out.Params[v]
		if isFloatType(t) != (c == regalloc.FloatClass) {
			continue
		}
		phys, ok := b.ra.Phys(c, regArg(v))
		if !ok || !regalloc.LiveAtEntry(b.ra.EntryLive, int64(v)) {
			continue
		}
		switch {
		case v >= numRegParams:
			moves = append(moves, regalloc.Move{V: v, Typ: t, Dst: phys, FromSlot: true})
		case c == regalloc.IntClass && paramRegs[v] != phys:
			moves = append(moves, regalloc.Move{V: v, Typ: t, Src: paramRegs[v], Dst: phys})
		case c == regalloc.FloatClass && paramVecRegs[v] != phys:
			moves = append(moves, regalloc.Move{V: v, Typ: t, Src: paramVecRegs[v], Dst: phys})
		}
	}
	regalloc.ResolveMoves(moves, scratch, b.emitMove)
}

// emitMove emits one instruction of a parallel assignment (see regalloc.ResolveMoves).
func (b *Backend) emitMove(k regalloc.MoveKind, m regalloc.Move) {
	switch k {
	case regalloc.MoveReg:
		b.moveReg(m.Typ, m.Src, m.Dst)
	case regalloc.MoveToSlot:
		b.storeSlot(m.Typ, m.Src, slotDisp(m.V))
	case regalloc.MoveFromSlot:
		b.loadSlot(m.Typ, slotDisp(m.V), m.Dst)
	}
}

func (b *Backend) emitCalleeSaves() {
	for i := 0; i < b.ra.NumCalleeSavedUsed; i++ {
		b.mem(arm64.Strx, b.ra.CalleeSavedUsed[i], regVSP, slotDisp(b.origSlots+i))
	}
}

func (b *Backend) emitCalleeRestores() {
	for i := 0; i < b.ra.NumCalleeSavedUsed; i++ {
		b.mem(arm64.Ldrx, b.ra.CalleeSavedUsed[i], regVSP, slotDisp(b.origSlots+i))
	}
}

func (b *Backend) emitEpilogue() {
	b.asm.Label(b.funcEpilogueLabel)
	b.emitCalleeRestores()
	b.asm.Label(b.funcReturnLabel)
	if b.opts.DebugPoisonClobbers {
		b.emitPoison(b.fn.Out != nil && len(b.fn.Out.Results) > 0)
	}
	b.mem(arm64.Ldrx, arm64.LR, regVSP, abi.ReturnAddrOff)
	b.asm.Ret()
}

// jumpToEpilogue ends the return at instIdx: a jump to the epilogue, or past its
// restores when the saves are shrink-wrapped and this return runs without them. The
// last instruction falls into the epilogue.
func (b *Backend) jumpToEpilogue(instIdx int) {
	label := b.funcEpilogueLabel
	if b.shrink.SaveAt >= 0 && !b.shrink.Restores[b.blockOf[instIdx]] {
		label = b.funcReturnLabel
	}
	if instIdx < len(b.fn.Code)-1 || label != b.funcEpilogueLabel {
		b.asm.B(label)
	}
}

func (b *Backend) emitBody() {
	code := b.fn.Code
	dead := false
	for i := 0; i < len(code); i++ {
		inst := code[i]
		if b.opts.GenerateDisasm {
			b.instOffsets = append(b.instOffsets, -1)
		}
		if inst.Flags.IsJumpTarget() {
			dead = false
			b.bounds.Reset() // other predecessors have checked nothing
			b.baseValid = false
			if b.pollAt != nil && b.pollAt[i] {
				// A loop header: aligned, so that the loop's fetch does not depend on
				// where it fell, and polled.
				b.asm.Align(loopAlign)
				b.asm.Label(int64(i))
				b.emitPoll()
			} else {
				b.asm.Label(int64(i))
			}
		}
		if dead {
			continue
		}
		if b.opts.GenerateDisasm {
			b.instOffsets[i] = int32(b.asm.Len())
		}
		b.ra.Pos = 2*i + 1
		if i == b.shrink.SaveAt {
			b.emitCalleeSaves()
		}
		b.emitSpills(2 * i)
		if b.fused != nil && b.fused[i] {
			// Emitted at the second instruction, where the first one's operands are
			// read too.
			i++
			inst = code[i]
			if b.opts.GenerateDisasm {
				b.instOffsets = append(b.instOffsets, -1)
			}
			b.ra.Pos = 2*i + 1
			b.emitSpills(2 * i)
			b.assemblePair(i - 1)
		} else {
			b.assembleInst(i, inst)
		}
		b.emitSpills(2*i + 1)
		b.bounds.Forget(inst.Dst)
		if isCallSite(inst.Kind) || (inst.Dst.Kind == ir.ArgReg && inst.Dst.Value == b.baseVreg) {
			b.baseValid = false // the call lost regBase, or the address changed
		}
		if inst.Kind.IsTerminator() {
			dead = true
		}
	}
}

// loopAlign is the alignment of loop headers (see emitBody).
const loopAlign = 16

// emitSpills emits the moves the allocator scheduled at position pos between the
// caller-saved registers and the slots of the values that lose their register at calls.
func (b *Backend) emitSpills(pos int) {
	spills := b.ra.Spills
	for b.spillNext < len(spills) && int(spills[b.spillNext].Pos) < pos {
		b.spillNext++
	}
	for ; b.spillNext < len(spills) && int(spills[b.spillNext].Pos) == pos; b.spillNext++ {
		op := spills[b.spillNext]
		if op.Store {
			b.mem(arm64.Strx, op.Phys, regVSP, slotDisp(int(op.Vreg)))
		} else {
			b.mem(arm64.Ldrx, op.Phys, regVSP, slotDisp(int(op.Vreg)))
		}
	}
}

// emitColdCode emits, after the epilogue, what the body branches to on rare paths, and
// then the literals.
func (b *Backend) emitColdCode() {
	for i := range b.foreign {
		b.emitForeignCall(&b.foreign[i])
	}
	for i := 0; i < len(b.trapsUsed); i++ {
		ut := b.trapsUsed[i]
		b.asm.Label(ut.label)
		b.emitTrap(ut.code)
	}
	// A poll's stub records the active function for a stack trace, as a host call's
	// exit does, since an interrupt ends the call with one.
	for _, p := range b.polls {
		b.asm.Label(p.label)
		b.setHeader64(abi.OffsetActiveFunc, uint64(b.fctx.FuncID))
		b.asm.Adr(tmpC, p.resumeLabel)
		b.mem(arm64.Strx, tmpC, regEnv, abi.OffsetPreemptResume)
		b.mem(arm64.Ldrx, tmpC, regEnv, abi.OffsetPreemptSavePC)
		b.asm.Br(tmpC)
	}
	for i := range b.growStubs {
		s := &b.growStubs[i]
		b.asm.Label(s.growLabel)
		b.mem(arm64.Strx, regVSP, regEnv, abi.OffsetTmp)
		resume := b.nextLabel()
		b.emitResumableExit(abi.TrapCodeGrowStack, resume)
		b.asm.Label(resume)
		if b.opts.DebugPoisonClobbers {
			b.emitPoison(false)
		}
		// The exit lost the caller-saved registers: the arguments the call reads from
		// them come back from their slots, where spillArgs put them.
		b.ra.Pos = 2*s.instIdx + 1
		b.reloadArgs(s.instIdx)
		b.asm.B(s.okLabel)
	}
	for _, l := range b.literals {
		b.asm.Label(l.label)
		b.asm.Word(uint32(l.value))
		if l.wide || l.vec {
			b.asm.Word(uint32(l.value >> 32))
		}
		if l.vec {
			b.asm.Word(uint32(l.high))
			b.asm.Word(uint32(l.high >> 32))
		}
	}
}

// literal32 returns the label of a 32-bit literal holding value, which the runtime
// replaces with its number for it when patch is not zero.
func (b *Backend) literal32(value uint32, patch ir.PatchKind) int64 {
	l := literal{label: b.nextLabel(), value: uint64(value), patch: patch}
	b.literals = append(b.literals, l)
	return l.label
}

func (b *Backend) disasmInfo(prologueEnd, epilogueStart int) *ir.DisasmInfo {
	d := &ir.DisasmInfo{PrologueEnd: int32(prologueEnd), EpilogueOff: int32(epilogueStart)}
	for c := range b.ra.Class {
		isFloat := regalloc.Class(c) == regalloc.FloatClass
		for _, p := range b.ra.Class[c].Promoted {
			name := fmt.Sprintf("X%d", p.Phys)
			if isFloat {
				name = fmt.Sprintf("V%d", p.Phys)
			}
			d.PromotedRegs = append(d.PromotedRegs, ir.PromotedRegInfo{
				VReg: p.Vreg, PhysReg: name, IsFloat: isFloat, IsCallerSaved: p.CallerSaved,
				FirstDef: p.FirstDef, LastUse: p.LastUse,
			})
		}
	}
	for i, off := range b.instOffsets {
		inst := b.fn.Code[i]
		d.IRInsts = append(d.IRInsts, ir.IRInstInfo{Index: i, Offset: off, Text: inst.Format(b.fctx.State), IsTarget: inst.Flags.IsJumpTarget()})
	}
	return d
}

// ApplyRelocation writes the address of a function of another module into the literal
// a call loads it from.
func (b *Backend) ApplyRelocation(code []byte, rel Relocation, targetAddr uintptr) error {
	if rel.TargetOffset < 0 || rel.TargetOffset+8 > len(code) {
		return fmt.Errorf("arm64: relocation offset %d out of bounds (code len %d)", rel.TargetOffset, len(code))
	}
	if rel.PCRel {
		at := uintptr(unsafe.Pointer(&code[0])) + uintptr(rel.TargetOffset)
		if !arm64.PatchBranch(code, rel.TargetOffset, int64(targetAddr)-int64(at)) {
			return fmt.Errorf("arm64: call out of a branch's reach")
		}
		return nil
	}
	binary.LittleEndian.PutUint64(code[rel.TargetOffset:], uint64(targetAddr))
	return nil
}

// PatchLocalCall sets the target of the call at code[field:] to the function at
// code[target:] of the same module (see compiler.LocalCallPatcher).
func (b *Backend) PatchLocalCall(code []byte, field, target int32) error {
	if !arm64.PatchBranch(code, int(field), int64(target)-int64(field)) {
		return fmt.Errorf("arm64: call of %d bytes out of a branch's reach", target-field)
	}
	return nil
}

// emitPoison overwrites every register a call or an exit to Go may change, but the
// result registers X0 and V0 when keepResult: under Options.DebugPoisonClobbers, code
// that wrongly relies on such a register then fails every time, not only when Go
// happens to use it.
func (b *Backend) emitPoison(keepResult bool) {
	const poison = 0x0BADC0DE0BADC0DE
	for r := uint8(arm64.X0); r <= arm64.X17; r++ {
		if r == arm64.X0 && keepResult {
			continue
		}
		b.asm.MovConst(true, r, poison)
	}
	// All ones in the low half is a NaN at either width.
	b.asm.Movn(true, tmpAddr, 0, 0)
	for v := uint8(0); v < 32; v++ {
		if v == vecRet && keepResult {
			continue
		}
		b.asm.FmovToFloat(true, v, tmpAddr)
	}
	b.asm.MovConst(true, tmpAddr, poison)
}

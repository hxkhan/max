package amd64

import (
	"encoding/binary"
	"fmt"
	"github.com/hxkhan/max/internal/compiler/bounds"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"slices"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/ir"
)

// Type aliases for architecture-neutral compiler types:
type (
	Options        = compiler.Options
	CompileContext = compiler.CompileContext
	Relocation     = compiler.Relocation
	CompiledFunc   = compiler.CompiledFunc
)

var _ compiler.Backend = (*Backend)(nil)

// Register roles for AMD64 execution ABI:
const (
	regEnv = amd64.RDI // *vm.Env context
	regVSP = amd64.RSI // Virtual Stack Pointer
	regMem = amd64.RBX // Linear memory base pointer
	regG   = amd64.R14 // The goroutine, as in Go's internal ABI; read by the preemption polls
)

// Backend implements the AMD64 (x86-64) code generator.
type Backend struct {
	asm               *amd64.Assembler
	relocs            []Relocation
	funcRelocs        int
	labelSeq          int64
	fn                *ir.Func
	fctx              CompileContext
	opts              Options
	ra                regalloc.Allocation
	origFrameSlots    int // the IR's frame
	frameSlots        int // the whole frame: the IR's and the callee-saved save area
	pendingGrow       []pendingGrowStub
	pendingHostCalls  []pendingHostCall
	pendingForeign    []pendingForeignCall
	pendingJumpTables []pendingJumpTable
	pendingPolls      []pendingPoll
	pollAt            []bool // pollAt[i]: fn.Code[i] is a loop header, which is aligned and polls for preemption
	pollBuf           []bool // reusable backing storage for pollAt
	entryPoll         bool   // the function makes calls, so its entry polls too
	spillNext         int    // the next of ra.Spills to emit (see emitSpills)
	trapLabels        [32]int64
	trapsUsed         []usedTrap
	patches           []pendingPatch
	fused             []bool // fused[i]: fn.Code[i] and fn.Code[i+1] are emitted as one (see fusable; nil when disabled)
	fusedBuf          []bool // reusable backing storage for fused

	funcStartLabel    int64
	funcEpilogueLabel int64
	funcReturnLabel   int64 // the epilogue's tail, after the callee-saved restores (see regalloc.ShrinkWrap)
	shrink            regalloc.ShrinkWrap
	blockOf           []int // the block of each instruction, for the returns (see regalloc.ShrinkWrap)
	raxReg            int32
	raxReg64          bool  // the value raxReg holds in RAX is 64 bits wide (else 32, zero-extended)
	raxHolds          int32 // while an instruction is emitted: the register whose value RAX held when it started, or -1
	raxHolds64        bool
	instStartLen      int // the assembler's length when the instruction's emission started (see loadReg32)

	// bounds remembers the memory accesses already bounds-checked in the current extended
	// basic block (see boundsChecked).
	bounds bounds.State
}

// pendingPatch is an instruction whose last four bytes are a patched immediate (see
// emitPatched).
type pendingPatch struct {
	inst  int
	kind  ir.PatchKind
	index uint32
}

func init() {
	compiler.RegisterBackend(asm.AMD64, func() compiler.Backend {
		return NewBackend()
	})
}

// NewBackend creates a new AMD64 JIT backend.
func NewBackend() *Backend {
	return &Backend{
		asm:    amd64.NewAssembler(),
		relocs: make([]Relocation, 0, 64),
		raxReg: -1,
	}
}

// Fork returns a new backend for compiling functions on another goroutine.
func (b *Backend) Fork() compiler.Backend {
	return NewBackend()
}

// Arch returns the target ISA architecture.
func (b *Backend) Arch() asm.Arch {
	return asm.AMD64
}

// frameSize is the distance in bytes from the frame to a callee's frame: the frame and the
// return address slot below the callee's.
func (b *Backend) frameSize() int { return b.frameSlots*16 + 16 }

// setRaxReg records that RAX holds the value of register val after the instruction
// being emitted, w64 saying whether all 64 bits or the low 32, zero-extended (see
// emitBody and loadReg32).
func (b *Backend) setRaxReg(val int32, w64 bool) {
	if !b.opts.DisablePeepholeForwarding {
		b.raxReg, b.raxReg64 = val, w64
	}
}

// isSlotZeroRequired checks if a virtual stack slot v must be zero-initialized in the prologue.
func (b *Backend) isSlotZeroRequired(v int) bool {
	// If promoted to an integer or float physical register, the register itself
	// is zero-initialized via XOR; the memory slot is never read.
	if _, ok := b.ra.GetPhys(ir.Arg{Kind: ir.ArgReg, Value: int64(v)}); ok {
		return false
	}
	if _, ok := b.ra.GetFloatPhys(ir.Arg{Kind: ir.ArgReg, Value: int64(v)}); ok {
		return false
	}

	// Otherwise the slot needs zeroing exactly when its implicit zero value can be read.
	return regalloc.LiveAtEntry(b.ra.EntryLive, int64(v))
}

func (b *Backend) emitPrologue() {
	b.asm.Label(b.funcStartLabel)
	b.ra.Pos = 0 // the webs live at entry

	// Zero-initialize non-parameter locals and inlined frame slots (WebAssembly spec
	// Section 4.3): one 8-byte store for an integer, whose slot's upper half is never
	// read, one 16-byte store otherwise (a vector, or a register whose class is not
	// recorded). XMM15 holds nothing at entry: parameters arrive in XMM0-XMM5, and the
	// promoted ones move to their registers below.
	numParams := 0
	if b.fn.Out != nil {
		numParams = len(b.fn.Out.Params)
		numZero := b.fn.NumLocals
		if b.origFrameSlots > numZero {
			numZero = b.origFrameSlots
		}
		zeroXMM := false
		for v := numParams; v < numZero; v++ {
			if !b.isSlotZeroRequired(v) {
				continue
			}
			if b.fn.Class(int64(v)) == ir.RegInt {
				b.asm.MovqConst32Mem(0, amd64.RSI, int32(v*16))
				continue
			}
			if !zeroXMM {
				b.asm.XorpsRegReg(amd64.XMM15, amd64.XMM15)
				zeroXMM = true
			}
			b.asm.MovdquRegMem(amd64.XMM15, amd64.RSI, int32(v*16))
		}
	}

	// Preserve callee-saved registers on the virtual stack frame, unless the saves are
	// shrink-wrapped to a later block (see emitCalleeSaves).
	if b.shrink.SaveAt < 0 {
		b.emitCalleeSaves()
	}

	// Parameters arrive in paramRegs and paramFloatRegs (the first six) or in their slots,
	// where the caller stores the rest. A parameter without a register at entry is stored
	// to its slot; then the promoted ones are moved to their registers, the general-purpose
	// ones first.
	for v := 0; v < numParams && v < 6; v++ {
		t := b.fn.Out.Params[v]
		c, in := regalloc.IntClass, paramRegs[v]
		if usesXmm(t) {
			c, in = regalloc.FloatClass, paramFloatRegs[v]
		}
		if _, ok := b.ra.Phys(c, ir.Arg{Kind: ir.ArgReg, Value: int64(v)}); !ok {
			b.storeSlot(t, in, slotDisp(v))
		}
	}
	// RAX is free at entry and holds no parameter. Every free XMM register does
	// (XMM0-XMM2), so a cycle of float moves is broken through a slot instead.
	b.placeParams(regalloc.IntClass, numParams, amd64.RAX)
	b.placeParams(regalloc.FloatClass, numParams, regalloc.NoPhys)

	// Zero-initialize promoted non-parameter locals whose initial zero may be observed.
	// (analyzeRegisters makes such registers live from entry, so the zero survives calls.)
	zeroLimit := zeroInitLimit(b.fn, b.origFrameSlots)
	// Only the web live at entry holds the zero; a later web of the same register is
	// another value, whose register may hold something else at entry.
	for c := range b.ra.Class {
		for i := range b.ra.Class[c].Promoted {
			p := &b.ra.Class[c].Promoted[i]
			if !p.AtEntry() || !b.needsRegZero(p.Vreg, numParams, zeroLimit) {
				continue
			}
			if regalloc.Class(c) == regalloc.FloatClass {
				b.asm.XorpsRegReg(p.Phys, p.Phys)
			} else {
				b.asm.XorqRegReg(p.Phys, p.Phys)
			}
		}
	}

	// The slots of the values live at entry that are kept by write-through.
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
	b.entryPoll = b.fctx.EntryPoll && !b.opts.DisablePreemption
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

// stackPreempt is abi.StackPreempt as the signed 64-bit value a compare immediate holds.
const stackPreempt = -int64(^abi.StackPreempt) - 1

// pendingPoll is the cold stub of a preemption poll (see emitPoll).
type pendingPoll struct {
	label, resumeLabel int64
}

// emitPoll emits a preemption poll: a compare of the running goroutine's stack guard
// with abi.StackPreempt, and a branch to a cold stub when they are equal. R14 holds the
// goroutine, as in Go's own code: compiled code never writes it, so the poll is one
// compare with a memory operand, as a Go function prologue's is. The stub (see
// emitColdCode) saves RAX and the resume address and jumps to vm.preemptSave, which
// saves the rest of the registers and exits to Go; Go resumes through
// vm.preemptRestore, which restores them all and continues at resumeLabel. So the poll
// preserves everything but the flags, and may go anywhere they are dead: it costs the
// hot path a load, a compare and a branch not taken.
func (b *Backend) emitPoll() {
	p := pendingPoll{label: b.nextLabel(), resumeLabel: b.nextLabel()}
	b.asm.AluConstMem(amd64.AluCmp, true, stackPreempt, regG, abi.GStackGuard0)
	b.asm.Je(p.label)
	b.asm.Label(p.resumeLabel)
	b.pendingPolls = append(b.pendingPolls, p)
}

// placeParams moves the parameters of class c that are promoted and live at entry from
// where they arrive to their registers (see regalloc.ResolveMoves).
func (b *Backend) placeParams(c regalloc.Class, numParams int, scratch uint8) {
	var moves []regalloc.Move
	for v := 0; v < numParams; v++ {
		t := b.fn.Out.Params[v]
		if usesXmm(t) != (c == regalloc.FloatClass) {
			continue
		}
		phys, ok := b.ra.Phys(c, ir.Arg{Kind: ir.ArgReg, Value: int64(v)})
		// A parameter dead at entry has no value to move, and its register may belong to
		// another value then (registers are shared by values with disjoint intervals).
		if !ok || !regalloc.LiveAtEntry(b.ra.EntryLive, int64(v)) {
			continue
		}
		switch {
		case v >= 6:
			moves = append(moves, regalloc.Move{V: v, Typ: t, Dst: phys, FromSlot: true})
		case c == regalloc.IntClass && paramRegs[v] != phys:
			moves = append(moves, regalloc.Move{V: v, Typ: t, Src: paramRegs[v], Dst: phys})
		case c == regalloc.FloatClass && paramFloatRegs[v] != phys:
			moves = append(moves, regalloc.Move{V: v, Typ: t, Src: paramFloatRegs[v], Dst: phys})
		}
	}
	regalloc.ResolveMoves(moves, scratch, func(k regalloc.MoveKind, m regalloc.Move) {
		switch k {
		case regalloc.MoveReg:
			b.moveReg(m.Typ, m.Src, m.Dst)
		case regalloc.MoveToSlot:
			b.storeSlot(m.Typ, m.Src, slotDisp(m.V))
		case regalloc.MoveFromSlot:
			b.loadSlot(m.Typ, slotDisp(m.V), m.Dst)
		}
	})
}

func (b *Backend) needsRegZero(vreg int64, numParams, zeroLimit int) bool {
	return int(vreg) >= numParams && int(vreg) < zeroLimit && regalloc.LiveAtEntry(b.ra.EntryLive, vreg)
}

// emitCalleeSaves stores the callee-saved registers the function uses to its frame's
// save area, after the IR's slots.
func (b *Backend) emitCalleeSaves() {
	for i := 0; i < b.ra.NumCalleeSavedUsed; i++ {
		reg := b.ra.CalleeSavedUsed[i]
		disp := int32((b.origFrameSlots + i) * 16)
		b.asm.MovqRegMem(reg, amd64.RSI, disp)
	}
}

// jumpToEpilogue ends the return at instIdx: a jump to the epilogue, or to its tail
// past the callee-saved restores when the saves are shrink-wrapped and this return runs
// without them (see regalloc.ShrinkWrap). The last instruction falls into the epilogue.
func (b *Backend) jumpToEpilogue(instIdx int) {
	label := b.funcEpilogueLabel
	if b.shrink.SaveAt >= 0 && !b.shrink.Restores[b.blockOf[instIdx]] {
		label = b.funcReturnLabel
	}
	if instIdx < len(b.fn.Code)-1 || label != b.funcEpilogueLabel {
		b.asm.Jmp(label)
	}
}

// emitCalleeRestores loads the callee-saved registers the function uses from its
// frame's save area (see emitCalleeSaves).
func (b *Backend) emitCalleeRestores() {
	for i := 0; i < b.ra.NumCalleeSavedUsed; i++ {
		reg := b.ra.CalleeSavedUsed[i]
		disp := int32((b.origFrameSlots + i) * 16)
		b.asm.MovqMemReg(amd64.RSI, reg, disp)
	}
}

func (b *Backend) emitEpilogueBlock() {
	b.asm.Label(b.funcEpilogueLabel)
	b.emitCalleeRestores()
	b.asm.Label(b.funcReturnLabel)
	if b.opts.DebugPoisonClobbers {
		hasResult := b.fn.Out != nil && len(b.fn.Out.Results) > 0
		b.emitPoisonClobbers(hasResult, hasResult)
	}
	b.asm.JmpMem(regVSP, abi.ReturnAddrOff)
}

// emitSpills emits the moves the allocator scheduled at position pos between the
// caller-saved registers and the slots of the values that lose their register at calls
// (see package regalloc): the prologue's end (0), and before (2i) and after (2i+1) each
// instruction i emitted. The moves scheduled at positions passed over, those of
// instructions not emitted, are dropped.
func (b *Backend) emitSpills(pos int) {
	spills := b.ra.Spills
	for b.spillNext < len(spills) && int(spills[b.spillNext].Pos) < pos {
		b.spillNext++
	}
	for ; b.spillNext < len(spills) && int(spills[b.spillNext].Pos) == pos; b.spillNext++ {
		op := spills[b.spillNext]
		if op.Store {
			b.asm.MovqRegMem(op.Phys, amd64.RSI, slotDisp(int(op.Vreg)))
		} else {
			b.asm.MovqMemReg(amd64.RSI, op.Phys, slotDisp(int(op.Vreg)))
		}
	}
}

// spillCallerSavedRegs stores the call or exit at instIdx's register arguments that are
// held in caller-saved registers, because argument loading and the stack-growth resume
// path read them from their slots. Values live across the call are the allocator's
// spills' (see emitSpills).
func (b *Backend) spillCallerSavedRegs(instIdx int) {
	inst := &b.fn.Code[instIdx]
	for k, a := range inst.Args {
		if a.Kind != ir.ArgReg || slices.Contains(inst.Args[:k], a) {
			continue
		}
		if phys, ok := b.ra.GetPhys(a); ok && !isCalleeSavedGPR(phys) {
			b.asm.MovqRegMem(phys, amd64.RSI, int32(a.Value*16))
		} else if phys, ok := b.ra.GetFloatPhys(a); ok {
			b.asm.MovdquRegMem(phys, amd64.RSI, int32(a.Value*16))
		}
	}
}

// ApplyRelocation patches an external call target address into the machine code.
func (b *Backend) ApplyRelocation(code []byte, rel Relocation, targetAddr uintptr) error {
	width := 8
	if rel.PCRel {
		width = 4
	}
	if rel.TargetOffset < 0 || rel.TargetOffset+width > len(code) {
		return fmt.Errorf("amd64: relocation offset %d out of bounds (code len %d)", rel.TargetOffset, len(code))
	}
	if !rel.PCRel {
		binary.LittleEndian.PutUint64(code[rel.TargetOffset:], uint64(targetAddr))
		return nil
	}
	// The displacement is relative to the end of the 4-byte field.
	next := uintptr(unsafe.Pointer(&code[0])) + uintptr(rel.TargetOffset) + 4
	delta := int64(targetAddr) - int64(next)
	if delta != int64(int32(delta)) {
		return fmt.Errorf("amd64: direct jump displacement %d does not fit in 32 bits", delta)
	}
	binary.LittleEndian.PutUint32(code[rel.TargetOffset:], uint32(int32(delta)))
	return nil
}

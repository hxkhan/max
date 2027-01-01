package amd64

import (
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"github.com/hxkhan/max/internal/ir"
)

// target describes amd64's registers to the allocator.
//
// Integer values are kept in R8-R11 (caller-saved), then R12, R13, R15 and RBP
// (callee-saved, saved in the prologue; the exit trampolines keep them for Go's sake
// too, RBP being Go's frame pointer). R14 is Go's goroutine register, and stays so: the
// preemption polls read the goroutine's stack guard through it (see emitPoll). RAX, RCX
// and RDX are scratch. Float and vector values are kept in XMM3-XMM15, all caller-saved,
// with XMM0-XMM2 as scratch.
var target = regalloc.Target{
	IntPool: []regalloc.PoolReg{
		{Reg: amd64.R8, CallerSaved: true}, {Reg: amd64.R9, CallerSaved: true},
		{Reg: amd64.R10, CallerSaved: true}, {Reg: amd64.R11, CallerSaved: true},
		{Reg: amd64.R12}, {Reg: amd64.R13}, {Reg: amd64.R15}, {Reg: amd64.RBP},
	},
	FloatPool: []uint8{
		amd64.XMM3, amd64.XMM4, amd64.XMM5,
		amd64.XMM6, amd64.XMM7, amd64.XMM8, amd64.XMM9,
		amd64.XMM10, amd64.XMM11, amd64.XMM12, amd64.XMM13,
		amd64.XMM14, amd64.XMM15,
	},
	ParamRegs:      paramRegs[:],
	ParamFloatRegs: paramFloatRegs[:],
	IsCallSite:     isCallSite,
}

// isCallSite reports whether an instruction of kind k overwrites the caller-saved
// registers.
func isCallSite(k ir.InstKind) bool {
	switch k {
	case ir.InstCallStatic, ir.InstCallIndirect, ir.InstCallHost,
		ir.InstMemoryGrow, ir.InstMemoryInit, ir.InstDataDrop, ir.InstTableOp:
		// memory.copy and memory.fill are inline and write only scratch registers.
		return true
	}
	return false
}

// analyzeRegisters allocates fn's registers for amd64 (see regalloc.Analyze).
func analyzeRegisters(fn *ir.Func, fused []bool, fl *regalloc.FuncLiveness) regalloc.Allocation {
	return regalloc.Analyze(fn, fused, fl, &target)
}

// zeroInitLimit returns the end of the slot range [numParams, limit) that is implicitly
// zero-initialized at entry: the function's locals plus any inlined callee frame slots.
func zeroInitLimit(fn *ir.Func, frameSlots int) int {
	if frameSlots > fn.NumLocals {
		return frameSlots
	}
	return fn.NumLocals
}

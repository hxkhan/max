package amd64

import (
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/compiler/condmove"
	"github.com/hxkhan/max/internal/ir"
)

// assembleSelect emits the select inst, at code[i], for the flags of its comparison: as a
// conditional move, or as a branch over a move (see package condmove).
func (b *Backend) assembleSelect(i int, inst ir.Inst) {
	w64 := inst.Kind == ir.InstI64Select
	ifTrue, ifFalse, cond := inst.SelectOperands()
	cc := condCode(cond)

	d, inReg := b.ra.GetPhys(inst.Dst)
	if !inReg {
		d = amd64.RAX
	}
	// d gets the value if false first, so the other must not be in it.
	if r, ok := b.ra.GetPhys(ifTrue); ok && r == d {
		ifTrue, ifFalse = ifFalse, ifTrue
		cc = cc.Invert()
	}
	b.loadIntKeepFlags(w64, ifFalse, d)

	if b.opts.DisableCondMoves || condmove.Chases(b.fn.Code, i) {
		skip := b.nextLabel()
		b.asm.Jcc(cc.Invert(), skip)
		b.loadInt(w64, ifTrue, d)
		b.asm.Label(skip)
	} else {
		src, ok := b.ra.GetPhys(ifTrue)
		if !ok {
			src = amd64.RCX
			b.loadIntKeepFlags(w64, ifTrue, src)
		}
		b.asm.CmovRegReg(w64, cc, src, d)
	}

	if !inReg {
		b.storeInt(w64, d, inst.Dst)
		b.setRaxReg(int32(inst.Dst.Value), w64)
	}
}

// loadIntKeepFlags is loadInt without changing the flags, which it does for a zero.
func (b *Backend) loadIntKeepFlags(w64 bool, arg ir.Arg, reg uint8) {
	if arg.Kind == ir.ArgIntConst && (arg.Value == 0 || !w64 && int32(arg.Value) == 0) {
		b.asm.MovlConstReg(0, reg)
		return
	}
	b.loadInt(w64, arg, reg)
}

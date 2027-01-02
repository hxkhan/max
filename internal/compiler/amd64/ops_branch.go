package amd64

import (
	"math"

	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
)

// fusable reports whether assemblePair can emit first and second as one instruction: a
// shift left by 1, 2 or 3 and the add of its result, as a lea, or an and whose result is
// only compared with zero, as a test (see regalloc.FindPairs).
func fusable(first, second *ir.Inst) bool {
	switch first.Kind {
	case ir.InstI32Shl, ir.InstI64Shl:
		add := ir.InstI32Add
		if first.Kind == ir.InstI64Shl {
			add = ir.InstI64Add
		}
		n := first.Args[1]
		return second.Kind == add && n.Kind == ir.ArgIntConst && n.Value >= 1 && n.Value <= 3
	case ir.InstI32And, ir.InstI64And:
		return second.ComparesWithZero(first.Dst, first.Kind == ir.InstI64And)
	}
	return false
}

// assemblePair emits the fused pair at code[i] and code[i+1] (see fusable).
func (b *Backend) assemblePair(i int) {
	first, second := b.fn.Code[i], b.fn.Code[i+1]
	switch first.Kind {
	case ir.InstI32And, ir.InstI64And:
		b.emitTest(first.Kind == ir.InstI64And, first.Args[0], first.Args[1])
		b.assembleConditional(i+1, second)
	default:
		b.assembleSIB(i)
	}
}

// emitTest sets the zero flag by whether x&y is zero.
func (b *Backend) emitTest(w64 bool, x, y ir.Arg) {
	// The constant, or else an operand in its slot, goes second.
	if _, ok := b.ra.GetPhys(x); x.Kind == ir.ArgIntConst || (!ok && y.Kind == ir.ArgReg) {
		x, y = y, x
	}
	r, ok := b.ra.GetPhys(x)
	if !ok {
		r = amd64.RAX
		b.loadInt(w64, x, r)
	}
	if y.Kind == ir.ArgIntConst {
		v := y.Value
		if !w64 {
			v = int64(uint32(v))
		}
		switch {
		case v >= 0 && v <= math.MaxUint32:
			// The upper half of x does not count, whatever the width.
			b.asm.TestlConstReg(uint32(v), r)
			return
		case fits32bit(v):
			b.asm.TestqConstReg(int32(v), r)
			return
		}
	}
	s, ok := b.ra.GetPhys(y)
	if !ok {
		s = amd64.RCX
		b.loadInt(w64, y, s)
	}
	if w64 {
		b.asm.TestqRegReg(s, r)
	} else {
		b.asm.TestlRegReg(s, r)
	}
}

// assembleSIB emits the fused shl+add pair at code[i], code[i+1] as a single LEA.
func (b *Backend) assembleSIB(i int) {
	inst := b.fn.Code[i]
	nextInst := b.fn.Code[i+1]
	is64 := inst.Kind == ir.InstI64Shl
	scale := byte(1 << inst.Args[1].Value)

	rBase := nextInst.Args[0]
	if rBase == inst.Dst {
		rBase = nextInst.Args[1]
	}
	rIdx := inst.Args[0]

	dst := nextInst.Dst

	if !is64 {
		dstPhys, dstPromoted := b.ra.GetPhys(dst)
		basePhys, basePromoted := b.ra.GetPhys(rBase)
		idxPhys, idxPromoted := b.ra.GetPhys(rIdx)

		var baseReg, idxReg uint8
		switch {
		case basePromoted && idxPromoted:
			baseReg = basePhys
			idxReg = idxPhys
		case basePromoted && !idxPromoted:
			baseReg = basePhys
			b.loadReg32(rIdx, amd64.RCX)
			idxReg = amd64.RCX
		case !basePromoted && idxPromoted:
			b.loadReg32(rBase, amd64.RAX)
			baseReg = amd64.RAX
			idxReg = idxPhys
		default:
			b.loadReg32(rBase, amd64.RAX)
			b.loadReg32(rIdx, amd64.RCX)
			baseReg = amd64.RAX
			idxReg = amd64.RCX
		}

		if dstPromoted {
			b.asm.LealSIBDispReg(baseReg, idxReg, dstPhys, scale, 0)
		} else {
			b.asm.LealSIBDispReg(baseReg, idxReg, amd64.RAX, scale, 0)
			b.storeReg32(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), false)
		}
	} else {
		dstPhys, dstPromoted := b.ra.GetPhys(dst)
		basePhys, basePromoted := b.ra.GetPhys(rBase)
		idxPhys, idxPromoted := b.ra.GetPhys(rIdx)

		var baseReg, idxReg uint8
		switch {
		case basePromoted && idxPromoted:
			baseReg = basePhys
			idxReg = idxPhys
		case basePromoted && !idxPromoted:
			baseReg = basePhys
			b.loadReg64(rIdx, amd64.RCX)
			idxReg = amd64.RCX
		case !basePromoted && idxPromoted:
			b.loadReg64(rBase, amd64.RAX)
			baseReg = amd64.RAX
			idxReg = idxPhys
		default:
			b.loadReg64(rBase, amd64.RAX)
			b.loadReg64(rIdx, amd64.RCX)
			baseReg = amd64.RAX
			idxReg = amd64.RCX
		}

		if dstPromoted {
			b.asm.LeaqSIBDispReg(baseReg, idxReg, dstPhys, scale, 0)
		} else {
			b.asm.LeaqSIBDispReg(baseReg, idxReg, amd64.RAX, scale, 0)
			b.storeReg64(amd64.RAX, dst)
			b.setRaxReg(int32(dst.Value), true)
		}
	}
}

func (b *Backend) assembleJumpTable(inst ir.Inst) {
	idxArg := inst.Args[0]
	defaultTarget := inst.Args[1].Value
	numTargets := len(inst.Args) - 2

	b.loadReg32(idxArg, amd64.RAX) // zero-extended 32-bit index into RAX

	if numTargets == 0 {
		b.asm.Jmp(defaultTarget)
		return
	}

	if b.opts.DisableJumpTables {
		// Linear dispatch fallback: sequential comparisons avoiding jump tables
		for i := 0; i < numTargets; i++ {
			b.asm.CmpqConstReg(int64(i), amd64.RAX)
			b.asm.Je(inst.Args[2+i].Value)
		}
		b.asm.Jmp(defaultTarget)
		return
	}

	// Bounds check: if RAX >= numTargets, jump to default
	b.asm.CmpqConstReg(int64(numTargets), amd64.RAX)
	b.asm.Jae(defaultTarget)

	// Inlined indirect jump table: rcx = &table; jmpq *(rcx, rax, 8); table follows.
	tableLabel := b.nextLabel()
	b.asm.LeaqRipLabel(tableLabel, amd64.RCX)
	b.asm.Raw(0xFF, 0x24, 0xC1) // jmp *(rcx, rax, 8)
	b.asm.Label(tableLabel)

	tableInstIndex := b.asm.PendingLen()
	for i := 0; i < numTargets; i++ {
		b.asm.Raw(0, 0, 0, 0, 0, 0, 0, 0)
	}

	targets := make([]int64, numTargets)
	for i := 0; i < numTargets; i++ {
		targets[i] = inst.Args[2+i].Value
	}

	b.pendingJumpTables = append(b.pendingJumpTables, pendingJumpTable{
		instIndex: tableInstIndex,
		targets:   targets,
	})
}

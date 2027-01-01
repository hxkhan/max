package amd64

import (
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"github.com/hxkhan/max/internal/ir"
)

// sibCandidate reports whether code[i] (shl by 1..3) and code[i+1] (add) have the shape of
// a fusable pair: the add reads the shifted temporary code[i].Dst exactly once, as the
// index, and is not a jump target. Fusing also requires the temporary to be dead after
// the add, which findSIBFusions checks with liveness.
func sibCandidate(code []ir.Inst, i int) bool {
	if i+1 >= len(code) {
		return false
	}
	inst := code[i]
	nextInst := code[i+1]

	switch inst.Kind {
	case ir.InstI32Shl:
		if nextInst.Kind != ir.InstI32Add {
			return false
		}
	case ir.InstI64Shl:
		if nextInst.Kind != ir.InstI64Add {
			return false
		}
	default:
		return false
	}

	if nextInst.Flags.IsJumpTarget() || inst.Dst.Kind != ir.ArgReg {
		return false
	}
	if len(inst.Args) < 2 || inst.Args[1].Kind != ir.ArgIntConst {
		return false
	}
	if shift := inst.Args[1].Value; shift < 1 || shift > 3 {
		return false
	}

	// The add must read the temporary exactly once; the other operand is the base.
	tmp := inst.Dst
	if len(nextInst.Args) < 2 || (nextInst.Args[0] == tmp) == (nextInst.Args[1] == tmp) {
		return false
	}

	return true
}

// findSIBFusions marks every instruction index i where code[i] and code[i+1] are fused into
// a LEA, which never materializes the shifted temporary: it must be dead after the add on
// every control-flow path.
func findSIBFusions(code []ir.Inst, fused []bool, fl *regalloc.FuncLiveness) []bool {
	if cap(fused) < len(code) {
		fused = make([]bool, len(code))
	} else {
		fused = fused[:len(code)]
		clear(fused)
	}

	var candidates []int
	for i := 0; i+1 < len(code); i++ {
		if sibCandidate(code, i) {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return fused
	}

	// A candidate at i is fusable when its temporary is not live after the add at i+1.
	// The pair never straddles blocks: the add is not a jump target and shl does not branch.
	if fl == nil {
		fl = regalloc.NewFuncLiveness(code)
	}
	cfg, lv := fl.Get()
	deadAfterAdd := make(map[int]bool, len(candidates))
	live := ir.NewRegSet(lv.NumRegs)
	visited := make([]bool, len(cfg.Blocks))
	for _, i := range candidates {
		b := cfg.BlockOf[i+1]
		if visited[b] {
			continue
		}
		visited[b] = true
		lv.WalkBlock(code, cfg, b, live, func(j int, liveOut ir.RegSet) {
			if j > 0 && sibCandidate(code, j-1) {
				deadAfterAdd[j-1] = !liveOut.Has(code[j-1].Dst.Value)
			}
		})
	}

	// Candidates never overlap: each starts with a shl, which cannot be another pair's add.
	for _, i := range candidates {
		fused[i] = deadAfterAdd[i]
	}
	return fused
}

// assembleSIB emits the fused shl+add pair at code[i], code[i+1] as a single LEA.
// The caller must have established fusability with findSIBFusions.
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

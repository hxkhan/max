package amd64

import (
	"fmt"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/testcorpus"
	"github.com/hxkhan/max/internal/wasm"
)

// checkAllocation verifies the register allocation for fn against CFG liveness:
//
//   - a caller-saved register holding a value live across a call or runtime exit is an
//     integer one that the allocator knows is live across it (regalloc.Promoted.LiveAcross:
//     the backend then saves and reloads it, see saveAcrossCall), never a float one;
//   - no two values sharing a register are live at once, and no write clobbers a live
//     value or an operand of the same (possibly fused) instruction;
//   - a non-parameter register or slot live into the entry block observes its implicit
//     zero value, so the prologue must zero-initialize it.
func checkAllocation(fn *ir.Func, fused []bool, ra regalloc.Allocation) []string {
	code := fn.Code
	cfg := ir.BuildCFG(code)
	lv := ir.ComputeLiveness(code, cfg)
	var errs []string

	reachable := make([]bool, len(cfg.Blocks))
	work := []int{0}
	reachable[0] = true
	for len(work) > 0 {
		b := work[len(work)-1]
		work = work[:len(work)-1]
		for _, s := range cfg.Blocks[b].Succs {
			if !reachable[s] {
				reachable[s] = true
				work = append(work, s)
			}
		}
	}

	type callerSavedReg struct {
		regalloc.Promoted
		float bool
	}
	var callerSaved []callerSavedReg
	for _, p := range ra.Class[regalloc.IntClass].Promoted {
		if p.CallerSaved {
			callerSaved = append(callerSaved, callerSavedReg{p, false})
		}
	}
	for _, p := range ra.Class[regalloc.FloatClass].Promoted {
		if p.CallerSaved {
			callerSaved = append(callerSaved, callerSavedReg{p, true})
		}
	}
	// Values sharing a register must never be live at once. regOf names the register
	// holding v at position pos, if its web there is promoted (int and XMM register numbers
	// overlap, so floats are offset).
	pos := 0
	regOf := func(v int64) (int, bool) {
		ra.Pos = pos
		if r, ok := ra.GetPhys(ir.Arg{Kind: ir.ArgReg, Value: v}); ok {
			return int(r), true
		}
		if r, ok := ra.GetFloatPhys(ir.Arg{Kind: ir.ArgReg, Value: v}); ok {
			return 256 + int(r), true
		}
		return 0, false
	}
	regName := func(r int) string {
		if r >= 256 {
			return fmt.Sprintf("XMM%d", r-256)
		}
		return amd64.RegName(uint8(r))
	}
	holder := map[int]int64{}
	// checkDisjoint ignores skip, a fused shift temporary that is never materialized (its
	// virtual register may be a reused slot whose other values do have a register).
	checkDisjoint := func(where string, set ir.RegSet, skip int64) {
		clear(holder)
		set.ForEach(func(v int64) {
			if r, ok := regOf(v); ok && v != skip {
				if w, dup := holder[r]; dup {
					errs = append(errs, fmt.Sprintf("r%d and r%d share %s and are both live %s", w, v, regName(r), where))
				}
				holder[r] = v
			}
		})
	}
	// clobbers reports a write of dst at i that overwrites another value in its register
	// which is live afterwards or read by the same (possibly fused) instruction.
	clobbers := func(i int, dst ir.Arg, reads []ir.Arg, liveOut ir.RegSet) {
		if dst.Kind != ir.ArgReg {
			return
		}
		r, ok := regOf(dst.Value)
		if !ok {
			return
		}
		for _, a := range reads {
			if ar, ok := regOf(a.Value); a.Kind == ir.ArgReg && a.Value != dst.Value && ok && ar == r {
				errs = append(errs, fmt.Sprintf("[%d] %s writes r%d in %s, which its operand r%d also holds", i, code[i].Kind, dst.Value, regName(r), a.Value))
			}
		}
		liveOut.ForEach(func(v int64) {
			if vr, ok := regOf(v); ok && v != dst.Value && vr == r {
				errs = append(errs, fmt.Sprintf("[%d] %s writes r%d in %s, clobbering live r%d", i, code[i].Kind, dst.Value, regName(r), v))
			}
		})
	}
	checkDisjoint("at entry", lv.LiveIn[0], -1)

	live := ir.NewRegSet(lv.NumRegs)
	for b := range cfg.Blocks {
		if !reachable[b] {
			continue
		}
		lv.WalkBlock(code, cfg, b, live, func(i int, liveOut ir.RegSet) {
			pos = 2*i + 1 // where i's operands, its result and what stays live are all held
			skipDst, tmp, skipArg := regalloc.FusedTmpRefs(code, fused, i)
			if skipDst {
				checkDisjoint(fmt.Sprintf("after [%d] %s", i, code[i].Kind), liveOut, code[i].Dst.Value)
			} else {
				checkDisjoint(fmt.Sprintf("after [%d] %s", i, code[i].Kind), liveOut, -1)
				var reads []ir.Arg
				for _, a := range code[i].Args {
					if !skipArg || a != tmp {
						reads = append(reads, a)
					}
				}
				if skipArg {
					reads = append(reads, code[i-1].Args...) // emitted as one instruction
				}
				clobbers(i, code[i].Dst, reads, liveOut)
			}
			if !isCallSite(code[i].Kind) {
				return
			}
			for _, p := range callerSaved {
				if code[i].Dst.Kind == ir.ArgReg && code[i].Dst.Value == p.Vreg {
					continue // defined by the call itself
				}
				if !regalloc.SpansCover(p.Ranges, 2*i, 2*i) {
					continue // another web of the register holds its value at this call
				}
				if liveOut.Has(p.Vreg) && (p.float || !p.LiveAcross(i, code[i].Dst)) {
					errs = append(errs, fmt.Sprintf("r%d in caller-saved %s is live across [%d] %s, which clobbers it (ranges %v, allocator says live across: %v)",
						p.Vreg, amd64.RegName(p.Phys), i, code[i].Kind, p.Ranges, p.LiveAcross(i, code[i].Dst)))
				}
			}
		})
	}

	errs = append(errs, checkSpills(fn, fused, ra, cfg, lv, reachable)...)

	numParams := 0
	frameSlots := 0
	if fn.Out != nil {
		numParams = len(fn.Out.Params)
		frameSlots = fn.Out.FrameSlots
	}
	b := NewBackend()
	b.fn, b.fused, b.ra = fn, fused, ra
	numZero := fn.NumLocals
	if frameSlots > numZero {
		numZero = frameSlots
	}
	zeroLimit := zeroInitLimit(fn, frameSlots)
	ra.Pos, b.ra.Pos = 0, 0 // the webs live at entry, as in the prologue
	lv.LiveIn[0].ForEach(func(v int64) {
		if v < int64(numParams) {
			return
		}
		arg := ir.Arg{Kind: ir.ArgReg, Value: v}
		_, isInt := ra.GetPhys(arg)
		_, isFloat := ra.GetFloatPhys(arg)
		switch {
		case isInt || isFloat:
			if !b.needsRegZero(v, numParams, zeroLimit) {
				errs = append(errs, fmt.Sprintf("r%d is promoted and live into the entry but its register is not zeroed", v))
			}
		case v >= int64(numZero) || !b.isSlotZeroRequired(int(v)):
			errs = append(errs, fmt.Sprintf("slot r%d is live into the entry but is not zeroed", v))
		}
	})
	return errs
}

// checkSpills runs the spill schedule (see spillPlanner) of the values in caller-saved
// registers that cross calls over every reachable block, and reports a read of such a
// register that a call clobbered and nothing reloaded, a reload from a slot that does
// not hold the value, a store from a register that does not, a value leaving a block
// without its register, and a write-through value whose definition is not stored.
func checkSpills(fn *ir.Func, fused []bool, ra regalloc.Allocation, cfg *ir.CFG, lv *ir.Liveness, reachable []bool) []string {
	code := fn.Code
	var errs []string
	type state struct {
		active, regValid, slotValid bool
	}
	var webs []*regalloc.Promoted
	for i := range ra.Class[regalloc.IntClass].Promoted {
		if p := &ra.Class[regalloc.IntClass].Promoted[i]; p.SpillMode != regalloc.SpillNone {
			webs = append(webs, p)
		}
	}
	if len(webs) == 0 {
		return nil
	}
	opsAt := map[int32][]regalloc.SpillOp{}
	for _, op := range ra.Spills {
		opsAt[op.Pos] = append(opsAt[op.Pos], op)
	}
	st := make([]state, len(webs))
	apply := func(pos int) {
		for _, op := range opsAt[int32(pos)] {
			found := false
			for k, p := range webs {
				if p.Vreg != int64(op.Vreg) || p.Phys != op.Phys || !st[k].active {
					continue
				}
				found = true
				switch {
				case op.Store && !st[k].regValid:
					errs = append(errs, fmt.Sprintf("spill at %d stores r%d from %s, which a call clobbered", pos, op.Vreg, amd64.RegName(op.Phys)))
				case op.Store:
					st[k].slotValid = true
				case !st[k].slotValid:
					errs = append(errs, fmt.Sprintf("spill at %d reloads r%d from its slot, which is stale", pos, op.Vreg))
				default:
					st[k].regValid = true
				}
			}
			if !found {
				errs = append(errs, fmt.Sprintf("spill at %d of r%d in %s, which holds no value there", pos, op.Vreg, amd64.RegName(op.Phys)))
			}
		}
	}
	for b := range cfg.Blocks {
		if !reachable[b] {
			continue
		}
		blk := cfg.Blocks[b]
		for k := range st {
			st[k] = state{}
		}
		for i := blk.Start; i < blk.End; i++ {
			for k, p := range webs {
				if !st[k].active && regalloc.SpansCover(p.Ranges, 2*i, 2*i) {
					// Live into the block in its register; its slot is current under
					// write-through (every definition is stored), unknown otherwise.
					st[k] = state{active: true, regValid: true, slotValid: p.SpillMode == regalloc.SpillWriteThrough}
					if i == 0 {
						st[k].slotValid = false // a parameter's or a zero's slot is the prologue's to store
					}
				}
			}
			if i == 0 {
				apply(0)
				for k, p := range webs {
					if st[k].active && p.SpillMode == regalloc.SpillWriteThrough && !st[k].slotValid {
						errs = append(errs, fmt.Sprintf("r%d is live at entry under write-through but the prologue does not store it", p.Vreg))
					}
				}
			}
			apply(2 * i)
			skipDst, tmp, skipArg := regalloc.FusedTmpRefs(code, fused, i)
			for k, p := range webs {
				if !st[k].active {
					continue
				}
				for _, a := range code[i].Args {
					if a.Kind == ir.ArgReg && a.Value == p.Vreg && !(skipArg && a == tmp) && !st[k].regValid {
						errs = append(errs, fmt.Sprintf("[%d] %s reads r%d in %s, which a call clobbered and nothing reloaded", i, code[i].Kind, p.Vreg, amd64.RegName(p.Phys)))
						break
					}
				}
				if isCallSite(code[i].Kind) && p.LiveAcross(i, code[i].Dst) {
					st[k].regValid = false
				}
			}
			defined := false
			for k, p := range webs {
				if d := code[i].Dst; !skipDst && d.Kind == ir.ArgReg && d.Value == p.Vreg && regalloc.SpansCover(p.Ranges, 2*i+1, 2*i+1) {
					st[k] = state{active: true, regValid: true, slotValid: false}
					defined = true
				}
			}
			apply(2*i + 1)
			for k, p := range webs {
				if !st[k].active {
					continue
				}
				if defined && p.SpillMode == regalloc.SpillWriteThrough && code[i].Dst.Value == p.Vreg && !st[k].slotValid {
					errs = append(errs, fmt.Sprintf("[%d] %s defines write-through r%d but the definition is not stored", i, code[i].Kind, p.Vreg))
				}
				if !regalloc.SpansCover(p.Ranges, 2*i+1, 2*i+1) {
					st[k].active = false
					continue
				}
				if i == blk.End-1 && lv.LiveOut[b].Has(p.Vreg) && !st[k].regValid {
					errs = append(errs, fmt.Sprintf("r%d leaves block %d (ending at [%d] %s) with %s clobbered", p.Vreg, b, i, code[i].Kind, amd64.RegName(p.Phys)))
				}
			}
		}
	}
	return errs
}

func TestRegAllocAgreesWithLiveness(t *testing.T) {
	configs := []struct {
		name string
		opts irgen.Options
	}{
		{"default", irgen.Options{}},
		{"no-inline", irgen.Options{DisableInlining: true}},
		{"no-slot-reuse", irgen.Options{DisableSlotReuse: true}},
	}
	checkedFuncs := 0
	for _, file := range testcorpus.Files(filepath.Join("..", "..", "..")) {
		bin, err := wasm.DecodeFile(file)
		if err != nil {
			continue // malformed modules from assert_malformed
		}
		for _, c := range configs {
			var st ir.State
			st.Init()
			mod, err := irgen.GenerateModule(&st, bin, c.opts)
			if err != nil {
				continue // invalid modules from assert_invalid
			}
			var problems []string
			for i := range mod.Funcs {
				fn := &mod.Funcs[i]
				if len(fn.Code) == 0 {
					continue
				}
				fused := regalloc.FindPairs(fn.Code, nil, nil, fusable)
				for _, e := range checkAllocation(fn, fused, analyzeRegisters(fn, fused, nil)) {
					problems = append(problems, fmt.Sprintf("  %s: %s", fn.Out.Name, e))
				}
				checkedFuncs++
			}
			if len(problems) > 0 {
				if len(problems) > 15 {
					problems = append(problems[:15], fmt.Sprintf("  ... %d more", len(problems)-15))
				}
				t.Errorf("%s (%s):\n%s", filepath.Base(file), c.name, strings.Join(problems, "\n"))
			}
		}
	}
	t.Logf("checked %d function compilations", checkedFuncs)
}

package regalloc

import (
	"cmp"
	"slices"

	"github.com/hxkhan/max/internal/ir"
)

// A value in a caller-saved register loses it at every call it is live across. The
// allocator gives such a value the register when that costs less than its uses from a
// slot would (see Analyze), and schedules the moves that keep it right (see
// spillPlanner): its slot is its home, and the register a copy. The copy is lost at a
// call and loaded back right after it (on every control-flow edge the value is in its
// register). The slot is kept current in one of two ways, whichever costs less for the value: a
// store after each of its definitions (write-through, for a value written rarely, such
// as an interpreter's state pointers), or a store before the first call it crosses after
// a definition, or after entering a block (store-at-call, for one written often, such as
// an induction variable). The backend emits the moves between the instructions (see
// Backend.emitSpills).

// SpillMode says how a value's slot is kept current (see spillPlanner).
type SpillMode uint8

const (
	SpillNone         SpillMode = iota // the value never loses its register
	SpillWriteThrough                  // stored after every definition
	SpillStoreAtCall                   // stored before the first call after a definition
)

// SpillOp is a scheduled move between a value's register and its slot at a position
// (see buildWebs): 2i is before instruction i, 2i+1 after it, and 0 the end of the
// prologue.
type SpillOp struct {
	Pos   int32
	Vreg  int32
	Phys  uint8
	Store bool // register to slot; otherwise slot to register
}

// spillPlanner schedules the spills of a function's webs (see spillPlanner.plan).
type spillPlanner struct {
	code       []ir.Inst
	cfg        *ir.CFG
	fused      []bool
	instWeight []int32
	isCallSite func(ir.InstKind) bool
}

// spillPlan is the loop-weighted cost of a web's spills: its reloads, and its stores in
// each mode.
type spillPlan struct {
	reloads, writeThrough, storeAtCall int
}

// cost is the cost of the cheaper mode, 0 for a web that crosses no call.
func (p spillPlan) cost() int { return p.reloads + min(p.writeThrough, p.storeAtCall) }

// mode is the cheaper mode.
func (p spillPlan) mode() SpillMode {
	if p.writeThrough <= p.storeAtCall {
		return SpillWriteThrough
	}
	return SpillStoreAtCall
}

// plan walks the references of the web of vreg with the ranges spans, and the calls it
// crosses, and returns the cost of its spills. With emit, it also emits the moves of
// mode, for the value in phys.
func (sp *spillPlanner) plan(vreg int32, spans []span, mode SpillMode, phys uint8, emit func(SpillOp)) (p spillPlan) {
	code, cfg := sp.code, sp.cfg
	v := int64(vreg)
	op := func(pos int, store bool, weight int32) {
		if emit != nil {
			emit(SpillOp{Pos: int32(pos), Vreg: vreg, Phys: phys, Store: store})
		}
		if store {
			if mode == SpillWriteThrough {
				p.writeThrough += int(weight)
			} else {
				p.storeAtCall += int(weight)
			}
		} else {
			p.reloads += int(weight)
		}
	}
	// The counts of both modes come from one walk: a store only one mode makes is
	// counted for it without being emitted.
	count := func(m SpillMode, weight int32) {
		if m == SpillWriteThrough {
			p.writeThrough += int(weight)
		} else {
			p.storeAtCall += int(weight)
		}
	}
	defines := func(i int) bool {
		skipDst, _, _ := FusedTmpRefs(code, sp.fused, i)
		return code[i].Dst.Kind == ir.ArgReg && code[i].Dst.Value == v && !skipDst
	}
	// crosses reports whether the call at i, if it is one, clobbers the value: it is live
	// after it (s covers 2i+2) and not defined by it.
	crosses := func(i int, s span) bool {
		return sp.isCallSite(code[i].Kind) && 2*i+2 <= s.last && !defines(i)
	}
	for _, s := range spans {
		// Whether the slot is current at a block's start or after a definition, where
		// every span starts, is unknown (store-at-call assumes not).
		dirty := true
		for i := s.first / 2; i <= s.last/2; i++ {
			w := sp.instWeight[i]
			blk := &cfg.Blocks[cfg.BlockOf[i]]
			if i == blk.Start {
				dirty = true
			}
			if 2*i >= s.first && crosses(i, s) {
				if dirty {
					if mode == SpillStoreAtCall {
						op(2*i, true, w)
					} else {
						count(SpillStoreAtCall, w)
					}
					dirty = false
				}
				// The register is reloaded right after the call, well ahead of the next
				// read: a load just before the read exposes its latency, and reloading
				// lazily, only before a read or at the block's end, measured slower on
				// SQLite for the few loads it saves.
				op(2*i+1, false, w)
			}
			if defines(i) {
				if mode == SpillWriteThrough {
					op(2*i+1, true, w)
				} else {
					count(SpillWriteThrough, w)
				}
				dirty = true
			}
		}
	}
	if len(spans) > 0 && spans[0].first == 0 && p.reloads > 0 {
		// A web live at entry (a parameter, or a local whose zero is observed) is defined
		// by the prologue.
		if mode == SpillWriteThrough {
			op(0, true, 1)
		} else {
			count(SpillWriteThrough, 1)
		}
	}
	return p
}

// scheduleSpills emits the spills of the promoted webs that lose their register at calls,
// in position order.
func (sp *spillPlanner) scheduleSpills(promoted []Promoted) []SpillOp {
	var ops []SpillOp
	for i := range promoted {
		p := &promoted[i]
		if p.SpillMode == SpillNone {
			continue
		}
		sp.plan(int32(p.Vreg), p.Ranges, p.SpillMode, p.Phys, func(op SpillOp) { ops = append(ops, op) })
	}
	slices.SortStableFunc(ops, func(a, b SpillOp) int { return cmp.Compare(a.Pos, b.Pos) })
	return ops
}

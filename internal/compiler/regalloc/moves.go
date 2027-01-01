package regalloc

import "github.com/hxkhan/max/internal/wasm"

// Move moves the value of virtual register V, of type Typ, to register Dst, from
// register Src or, when FromSlot, from its slot.
type Move struct {
	V        int
	Typ      wasm.ValType
	Src, Dst uint8
	FromSlot bool
}

// MoveKind is an instruction of ResolveMoves: a move from Src to Dst, a store of Src
// to V's slot, or a load of V's slot into Dst.
type MoveKind uint8

const (
	MoveReg MoveKind = iota
	MoveToSlot
	MoveFromSlot
)

// ResolveMoves emits the moves as one parallel assignment: every destination receives
// the value its source held before any move. A register move is emitted once no pending
// move still reads its destination. When all pending ones are blocked they form cycles,
// and one is broken by moving its source to scratch, or to its slot when scratch is
// NoPhys. Loads from slots come last, as they read no register. Destinations are
// distinct, and scratch is none of the registers.
func ResolveMoves(moves []Move, scratch uint8, emit func(MoveKind, Move)) {
	// blocked reports whether a pending register move other than moves[i] reads its
	// destination.
	blocked := func(i int) bool {
		for j, o := range moves {
			if j != i && !o.FromSlot && o.Src == moves[i].Dst {
				return true
			}
		}
		return false
	}
	for {
		ready, pending := -1, -1
		for i, m := range moves {
			if m.FromSlot {
				continue
			}
			if pending < 0 {
				pending = i
			}
			if !blocked(i) {
				ready = i
				break
			}
		}
		if pending < 0 {
			break // only loads from slots remain
		}
		if ready >= 0 {
			emit(MoveReg, moves[ready])
			moves = append(moves[:ready], moves[ready+1:]...)
			continue
		}
		m := &moves[pending]
		if scratch != NoPhys {
			emit(MoveReg, Move{V: m.V, Typ: m.Typ, Src: m.Src, Dst: scratch})
			m.Src = scratch
		} else {
			emit(MoveToSlot, *m)
			m.FromSlot = true
		}
	}
	for _, m := range moves {
		emit(MoveFromSlot, m)
	}
}

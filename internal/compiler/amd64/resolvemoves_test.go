package amd64

import (
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"math/rand"
	"testing"
)

// TestResolveMoves runs random parallel assignments, many of them with cycles, on a
// simulated register file and checks that every destination ends up with the value its
// source held at the start, with and without a scratch register.
func TestResolveMoves(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	const scratch = 15
	for iter := 0; iter < 5000; iter++ {
		// Registers 0..n-1 hold the incoming values; destinations are a random
		// injection into 0..14, so moves chain and close cycles.
		n := 1 + rng.Intn(8)
		dsts := rng.Perm(15)[:n]
		var moves []regalloc.Move
		var want []regalloc.Move
		for v := 0; v < n; v++ {
			m := regalloc.Move{V: v, Src: uint8(v), Dst: uint8(dsts[v])}
			if rng.Intn(4) == 0 {
				m.Src, m.FromSlot = 0, true // arrives in its slot
			} else if m.Src == m.Dst {
				continue
			}
			moves = append(moves, m)
			want = append(want, m)
		}
		for _, useScratch := range []bool{true, false} {
			sc := uint8(regalloc.NoPhys)
			if useScratch {
				sc = scratch
			}
			reg := map[uint8]int{} // register -> parameter whose value it holds
			slot := map[int]int{}  // parameter -> value in its slot
			for _, m := range want {
				if m.FromSlot {
					slot[m.V] = m.V
				} else {
					reg[m.Src] = m.V
				}
			}
			regalloc.ResolveMoves(append([]regalloc.Move(nil), moves...), sc, func(k regalloc.MoveKind, m regalloc.Move) {
				switch k {
				case regalloc.MoveReg:
					reg[m.Dst] = reg[m.Src]
				case regalloc.MoveToSlot:
					slot[m.V] = reg[m.Src]
				case regalloc.MoveFromSlot:
					reg[m.Dst] = slot[m.V]
				}
			})
			for _, m := range want {
				if got, ok := reg[m.Dst]; !ok || got != m.V {
					t.Fatalf("moves %+v (scratch %t): register %d holds parameter %d, want %d", want, useScratch, m.Dst, got, m.V)
				}
			}
		}
	}
}

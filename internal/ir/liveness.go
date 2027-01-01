package ir

import "math/bits"

// RegSet is a set of virtual register numbers.
type RegSet []uint64

// NewRegSet returns an empty set able to hold registers 0..n-1.
func NewRegSet(n int) RegSet { return make(RegSet, (n+63)/64) }

func (s RegSet) Has(v int64) bool { return s[v>>6]&(1<<(uint64(v)&63)) != 0 }
func (s RegSet) Add(v int64)      { s[v>>6] |= 1 << (uint64(v) & 63) }
func (s RegSet) Remove(v int64)   { s[v>>6] &^= 1 << (uint64(v) & 63) }
func (s RegSet) Copy(src RegSet)  { copy(s, src) }

// Union adds src to s and reports whether s changed.
func (s RegSet) Union(src RegSet) bool {
	changed := false
	for i, w := range src {
		if n := s[i] | w; n != s[i] {
			s[i] = n
			changed = true
		}
	}
	return changed
}

// ForEach calls fn for every register in s in increasing order.
func (s RegSet) ForEach(fn func(v int64)) {
	for i, w := range s {
		for w != 0 {
			b := bits.TrailingZeros64(w)
			fn(int64(i*64 + b))
			w &^= 1 << uint(b)
		}
	}
}

// Liveness holds, for every block of a CFG, the virtual registers live on entry to and
// exit from the block. A register is live at a point if some path from that point reads
// it before writing it. Registers live into the entry block are read before any write
// on some path: incoming parameters, or locals relying on their implicit zero value.
type Liveness struct {
	NumRegs int
	LiveIn  []RegSet
	LiveOut []RegSet
}

// NumRegs returns one more than the highest virtual register referenced by code.
func NumRegs(code []Inst) int {
	max := int64(-1)
	for i := range code {
		if d := code[i].Dst; d.Kind == ArgReg && d.Value > max {
			max = d.Value
		}
		for _, a := range code[i].Args {
			if a.Kind == ArgReg && a.Value > max {
				max = a.Value
			}
		}
	}
	return int(max + 1)
}

// ComputeLiveness runs backward dataflow liveness over cfg. Each instruction uses the
// registers among its Args and defines its Dst register.
func ComputeLiveness(code []Inst, cfg *CFG) *Liveness {
	n := NumRegs(code)
	lv := &Liveness{NumRegs: n, LiveIn: make([]RegSet, len(cfg.Blocks)), LiveOut: make([]RegSet, len(cfg.Blocks))}

	// Per-block upward-exposed uses and definitions. All per-block sets are carved from
	// one allocation.
	use := make([]RegSet, len(cfg.Blocks))
	def := make([]RegSet, len(cfg.Blocks))
	words := (n + 63) / 64
	slab := make([]uint64, 4*words*len(cfg.Blocks))
	next := func() RegSet {
		s := RegSet(slab[:words:words])
		slab = slab[words:]
		return s
	}
	for b, blk := range cfg.Blocks {
		use[b], def[b] = next(), next()
		lv.LiveIn[b], lv.LiveOut[b] = next(), next()
		for i := blk.Start; i < blk.End; i++ {
			for _, a := range code[i].Args {
				if a.Kind == ArgReg && !def[b].Has(a.Value) {
					use[b].Add(a.Value)
				}
			}
			if d := code[i].Dst; d.Kind == ArgReg {
				def[b].Add(d.Value)
			}
		}
	}

	// Iterate to a fixed point, visiting blocks in reverse order (roughly post-order for
	// the mostly forward-flowing code irgen produces).
	in := NewRegSet(n)
	for changed := true; changed; {
		changed = false
		for b := len(cfg.Blocks) - 1; b >= 0; b-- {
			out := lv.LiveOut[b]
			for _, s := range cfg.Blocks[b].Succs {
				out.Union(lv.LiveIn[s])
			}
			// in = use ∪ (out − def)
			for w := range in {
				in[w] = use[b][w] | (out[w] &^ def[b][w])
			}
			if lv.LiveIn[b].Union(in) {
				changed = true
			}
		}
	}
	return lv
}

// WalkBlock visits the instructions of block b from last to first, passing each one's
// live-out set (the registers live immediately after it executes). live is scratch
// storage of at least NewRegSet(NumRegs) size; fn must not retain it.
func (lv *Liveness) WalkBlock(code []Inst, cfg *CFG, b int, live RegSet, fn func(i int, liveOut RegSet)) {
	live.Copy(lv.LiveOut[b])
	blk := cfg.Blocks[b]
	for i := blk.End - 1; i >= blk.Start; i-- {
		fn(i, live)
		if d := code[i].Dst; d.Kind == ArgReg {
			live.Remove(d.Value)
		}
		for _, a := range code[i].Args {
			if a.Kind == ArgReg {
				live.Add(a.Value)
			}
		}
	}
}

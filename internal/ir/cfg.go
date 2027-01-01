package ir

// Block is a maximal straight-line run of instructions Code[Start:End]: control enters
// only at Start and leaves only after End-1.
type Block struct {
	Start, End int
	Succs      []int // successor block indices
	Preds      []int // predecessor block indices
}

// CFG is the control-flow graph of a function's flat instruction stream. Block 0 is the
// entry. Branches to an index outside the code (e.g. one past the end) leave the function
// and contribute no successor.
type CFG struct {
	Blocks  []Block
	BlockOf []int // instruction index -> index of the block containing it
}

// BuildCFG partitions code into basic blocks and links them.
func BuildCFG(code []Inst) *CFG {
	n := len(code)
	cfg := &CFG{BlockOf: make([]int, n)}
	if n == 0 {
		return cfg
	}

	leader := make([]bool, n+1)
	leader[0] = true
	numBlocks := 1
	var targets []int
	mark := func(i int) {
		if !leader[i] {
			leader[i] = true
			if i < n {
				numBlocks++
			}
		}
	}
	for i := range code {
		inst := &code[i]
		targets = inst.BranchTargets(targets[:0])
		for _, t := range targets {
			if t >= 0 && t < n {
				mark(t)
			}
		}
		if inst.Kind.IsBranch() || inst.Kind.IsTerminator() {
			mark(i + 1)
		}
	}

	cfg.Blocks = make([]Block, 0, numBlocks)
	for i := 0; i < n; i++ {
		if leader[i] {
			cfg.Blocks = append(cfg.Blocks, Block{Start: i})
		}
		cfg.BlockOf[i] = len(cfg.Blocks) - 1
	}
	for b := range cfg.Blocks {
		if b+1 < len(cfg.Blocks) {
			cfg.Blocks[b].End = cfg.Blocks[b+1].Start
		} else {
			cfg.Blocks[b].End = n
		}
	}

	// Successor lists are carved from one flat array (offsets recorded first, since it
	// may grow), and predecessor lists from another sized by counting.
	succs := make([]int, 0, 2*numBlocks)
	succEnd := make([]int, numBlocks)
	predCount := make([]int, numBlocks)
	for b := range cfg.Blocks {
		blk := &cfg.Blocks[b]
		start := len(succs)
		last := &code[blk.End-1]
		targets = last.BranchTargets(targets[:0])
		if !last.Kind.IsTerminator() && blk.End < n {
			targets = append(targets, blk.End)
		}
		for _, t := range targets {
			if t < 0 || t >= n {
				continue
			}
			succ := cfg.BlockOf[t]
			if containsInt(succs[start:], succ) {
				continue // e.g. a jump table listing the same target twice
			}
			succs = append(succs, succ)
			predCount[succ]++
		}
		succEnd[b] = len(succs)
	}
	preds := make([]int, len(succs))
	predPos := make([]int, numBlocks)
	for b, pos := 0, 0; b < numBlocks; b++ {
		predPos[b] = pos
		pos += predCount[b]
	}
	start := 0
	for b := range cfg.Blocks {
		if start < succEnd[b] {
			cfg.Blocks[b].Succs = succs[start:succEnd[b]:succEnd[b]]
		}
		for _, s := range cfg.Blocks[b].Succs {
			preds[predPos[s]] = b
			predPos[s]++
		}
		start = succEnd[b]
	}
	for b, pos := 0, 0; b < numBlocks; b++ {
		if predCount[b] > 0 {
			cfg.Blocks[b].Preds = preds[pos : pos+predCount[b] : pos+predCount[b]]
		}
		pos += predCount[b]
	}
	return cfg
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

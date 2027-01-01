package ir

import (
	"reflect"
	"testing"
)

func reg(v int64) Arg   { return Arg{Kind: ArgReg, Value: v} }
func imm(v int64) Arg   { return Arg{Kind: ArgIntConst, Value: v} }
func label(v int64) Arg { return Arg{Kind: ArgBranch, Value: v} }

// sumLoop:
//
//	0: r1 = 0
//	1: r2 = 1
//	2: jgt.i64 6 r2, r0   <- loop header
//	3: r1 = r1 + r2
//	4: r2 = r2 + 1
//	5: jmp 2
//	6: ret r1
func sumLoop() []Inst {
	return []Inst{
		{Kind: InstI64Mov, Dst: reg(1), Args: []Arg{imm(0)}},
		{Kind: InstI64Mov, Dst: reg(2), Args: []Arg{imm(1)}},
		NewCondJump(InstJumpGt, label(6), reg(2), reg(0), true),
		{Kind: InstI64Add, Dst: reg(1), Args: []Arg{reg(1), reg(2)}},
		{Kind: InstI64Add, Dst: reg(2), Args: []Arg{reg(2), imm(1)}},
		{Kind: InstJump, Args: []Arg{label(2)}},
		{Kind: InstI64Ret, Args: []Arg{reg(1)}},
	}
}

func TestBuildCFGLoop(t *testing.T) {
	cfg := BuildCFG(sumLoop())
	type blk struct {
		start, end   int
		succs, preds []int
	}
	var got []blk
	for _, b := range cfg.Blocks {
		got = append(got, blk{b.Start, b.End, b.Succs, b.Preds})
	}
	want := []blk{
		{0, 2, []int{1}, nil},
		{2, 3, []int{3, 2}, []int{0, 2}},
		{3, 6, []int{1}, []int{1}},
		{6, 7, nil, []int{1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("blocks = %+v\nwant     %+v", got, want)
	}
	if !reflect.DeepEqual(cfg.BlockOf, []int{0, 0, 1, 2, 2, 2, 3}) {
		t.Errorf("BlockOf = %v", cfg.BlockOf)
	}
}

func TestBuildCFGJumpTable(t *testing.T) {
	code := []Inst{
		{Kind: InstJumpTable, Args: []Arg{reg(0), label(3), label(1), label(3)}},
		{Kind: InstI32Mov, Dst: reg(1), Args: []Arg{imm(1)}},
		{Kind: InstUnreachable},
		{Kind: InstRet},
	}
	cfg := BuildCFG(code)
	if len(cfg.Blocks) != 3 {
		t.Fatalf("got %d blocks, want 3", len(cfg.Blocks))
	}
	if !reflect.DeepEqual(cfg.Blocks[0].Succs, []int{2, 1}) {
		t.Errorf("jump table succs = %v, want [2 1] (duplicates merged, no fallthrough)", cfg.Blocks[0].Succs)
	}
	if cfg.Blocks[1].Succs != nil {
		t.Errorf("unreachable block succs = %v, want none", cfg.Blocks[1].Succs)
	}
}

func TestLivenessLoop(t *testing.T) {
	code := sumLoop()
	cfg := BuildCFG(code)
	lv := ComputeLiveness(code, cfg)
	set := func(s RegSet) []int64 {
		var vs []int64
		s.ForEach(func(v int64) { vs = append(vs, v) })
		return vs
	}
	if got := set(lv.LiveIn[0]); !reflect.DeepEqual(got, []int64{0}) {
		t.Errorf("entry live-in = %v, want [0] (the parameter)", got)
	}
	if got := set(lv.LiveIn[1]); !reflect.DeepEqual(got, []int64{0, 1, 2}) {
		t.Errorf("loop header live-in = %v, want [0 1 2]", got)
	}
	if got := set(lv.LiveIn[3]); !reflect.DeepEqual(got, []int64{1}) {
		t.Errorf("exit live-in = %v, want [1]", got)
	}

	// Inside the body, r2 is live after "r1 = r1 + r2" (it is incremented next) but r1
	// is live after every body instruction because of the back-edge.
	live := NewRegSet(lv.NumRegs)
	after := map[int][]int64{}
	lv.WalkBlock(code, cfg, 2, live, func(i int, out RegSet) { after[i] = set(out) })
	want := map[int][]int64{3: {0, 1, 2}, 4: {0, 1, 2}, 5: {0, 1, 2}}
	if !reflect.DeepEqual(after, want) {
		t.Errorf("body live-out = %v, want %v", after, want)
	}
}

// A local read on a path that skips its only write is live into the entry block: it
// relies on the implicit zero initialization.
func TestLivenessReadBeforeWrite(t *testing.T) {
	code := []Inst{
		NewCondJump(InstJumpNotEqual, label(2), reg(0), imm(0), false),
		{Kind: InstI32Mov, Dst: reg(1), Args: []Arg{imm(1)}},
		{Kind: InstI32Ret, Args: []Arg{reg(1)}},
	}
	cfg := BuildCFG(code)
	lv := ComputeLiveness(code, cfg)
	if !lv.LiveIn[0].Has(1) {
		t.Error("r1 should be live into the entry block")
	}
}

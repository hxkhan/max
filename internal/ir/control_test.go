package ir

import (
	"reflect"
	"testing"
)

func TestControlPredicates(t *testing.T) {
	cases := []struct {
		k                                  InstKind
		ret, cond, jump, branch, terminate bool
	}{
		{InstJump, false, false, true, true, true},
		{InstJumpLt, false, true, true, true, false},
		{InstJumpTable, false, false, false, true, true},
		{InstI64Ret, true, false, false, false, true},
		{InstUnreachable, false, false, false, false, true},
		{InstI64Add, false, false, false, false, false},
	}
	for _, c := range cases {
		got := [5]bool{c.k.IsRet(), c.k.IsCondJump(), c.k.IsJump(), c.k.IsBranch(), c.k.IsTerminator()}
		want := [5]bool{c.ret, c.cond, c.jump, c.branch, c.terminate}
		if got != want {
			t.Errorf("%v: got %v, want %v (ret, cond, jump, branch, terminator)", c.k, got, want)
		}
	}
}

func TestBranchTargets(t *testing.T) {
	br := func(v int64) Arg { return Arg{Kind: ArgBranch, Value: v} }
	jt := Inst{Kind: InstJumpTable, Args: []Arg{{Kind: ArgReg, Value: 3}, br(9), br(4), br(7)}}
	if got := jt.BranchTargets(nil); !reflect.DeepEqual(got, []int{9, 4, 7}) {
		t.Errorf("jump table targets = %v, want [9 4 7]", got)
	}
	j := Inst{Kind: InstJumpGt, Args: []Arg{br(5)}}
	if got := j.BranchTargets([]int{1}); !reflect.DeepEqual(got, []int{1, 5}) {
		t.Errorf("jump targets = %v, want [1 5]", got)
	}
	add := Inst{Kind: InstI64Add}
	if got := add.BranchTargets(nil); got != nil {
		t.Errorf("non-branch targets = %v, want none", got)
	}
}

func TestCondJumpAndSetLayout(t *testing.T) {
	a := Arg{Kind: ArgReg, Value: 1}
	b := Arg{Kind: ArgIntConst, Value: 7}

	j := NewCondJump(InstJumpLtEq, Arg{Kind: ArgBranch, Value: 9}, a, b, true)
	if got := j.BranchTargets(nil); !reflect.DeepEqual(got, []int{9}) {
		t.Errorf("cond jump targets = %v, want [9]", got)
	}
	if x, y, is64 := j.CmpOperands(); x != a || y != b || !is64 {
		t.Errorf("cond jump operands = %v %v %v, want r1 7 true", x, y, is64)
	}
	if got := j.Format(nil); got != "JumpLtEq.i64 .L9 r1 7" {
		t.Errorf("cond jump format = %q", got)
	}

	s := NewSet(InstSetLtU, Arg{Kind: ArgReg, Value: 2}, a, b, false)
	if !s.Kind.IsSet() || s.Kind.IsBranch() {
		t.Errorf("SetLtU: IsSet=%v IsBranch=%v", s.Kind.IsSet(), s.Kind.IsBranch())
	}
	if x, y, is64 := s.CmpOperands(); x != a || y != b || is64 {
		t.Errorf("set operands = %v %v %v, want r1 7 false", x, y, is64)
	}
	if got := s.Format(nil); got != "r2 = SetLtU.i32 r1 7" {
		t.Errorf("set format = %q", got)
	}
}

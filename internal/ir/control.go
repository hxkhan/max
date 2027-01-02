package ir

// Control-flow classification of instruction kinds. Branch targets are instruction
// indices: Args[0] for jumps, and Args[1] (default) followed by Args[2:] (cases) for
// InstJumpTable.

// IsRet reports whether k returns from the function.
func (k InstKind) IsRet() bool {
	switch k {
	case InstRet, InstI32Ret, InstI64Ret, InstF32Ret, InstF64Ret, InstV128Ret:
		return true
	}
	return false
}

// IsCondJump reports whether k is a conditional jump, which compares its operands (see
// NewCondJump) and falls through when the condition does not hold.
func (k InstKind) IsCondJump() bool {
	switch k {
	case InstJumpEqual, InstJumpNotEqual,
		InstJumpGt, InstJumpGtEq,
		InstJumpLt, InstJumpLtEq,
		InstJumpAbove, InstJumpAboveEq,
		InstJumpBelow, InstJumpBelowEq:
		return true
	}
	return false
}

// IsJump reports whether k is a single-target jump (InstJump or a conditional jump).
// It excludes InstJumpTable; see IsBranch.
func (k InstKind) IsJump() bool {
	return k == InstJump || k.IsCondJump()
}

// IsBranch reports whether k transfers control to one or more explicit targets.
func (k InstKind) IsBranch() bool {
	return k.IsJump() || k == InstJumpTable
}

// IsTerminator reports whether control never falls through k to the next instruction.
func (k InstKind) IsTerminator() bool {
	return k == InstJump || k == InstJumpTable || k == InstUnreachable || k.IsRet()
}

// BranchTargets appends the instruction indices inst may branch to (not including
// fallthrough) to dst and returns the extended slice.
func (inst *Inst) BranchTargets(dst []int) []int {
	switch {
	case inst.Kind == InstJumpTable:
		for _, a := range inst.Args[1:] {
			dst = append(dst, int(a.Value))
		}
	case inst.Kind.IsJump():
		if len(inst.Args) > 0 {
			dst = append(dst, int(inst.Args[0].Value))
		}
	}
	return dst
}

// IsSet reports whether k is an integer comparison producing 0 or 1 (InstSetEq..InstSetGeU).
func (k InstKind) IsSet() bool {
	return k >= InstSetEq && k <= InstSetGeU
}

// NewCondJump returns a conditional jump of kind k to target taken when comparing a with
// b (as 64-bit integers if is64, else 32-bit) satisfies the condition.
func NewCondJump(k InstKind, target, a, b Arg, is64 bool) Inst {
	return Inst{Kind: k, Args: []Arg{target, a, b, cmpWidth(is64)}}
}

// NewSet returns a comparison of kind k writing 1 to dst when comparing a with b (as 64-bit
// integers if is64, else 32-bit) satisfies the condition, and 0 otherwise.
func NewSet(k InstKind, dst, a, b Arg, is64 bool) Inst {
	return Inst{Kind: k, Dst: dst, Args: []Arg{a, b, cmpWidth(is64)}}
}

// NewSelect returns an instruction that sets dst to ifTrue when comparing a with b (as
// 64-bit integers if cmp64, else 32-bit) satisfies the condition of cond, the kind of a
// Set, and to ifFalse otherwise. The two are 64 bits wide if is64, else 32.
//
// A backend emits it as a conditional move or as a branch (see package condmove).
func NewSelect(dst, ifTrue, ifFalse Arg, is64 bool, cond InstKind, a, b Arg, cmp64 bool) Inst {
	kind := InstI32Select
	if is64 {
		kind = InstI64Select
	}
	return Inst{Kind: kind, Dst: dst, Args: []Arg{a, b, cmpWidth(cmp64), ifTrue, ifFalse, {Kind: ArgIntConst, Value: int64(cond)}}}
}

// IsSelect reports whether k chooses between two integers (see NewSelect).
func (k InstKind) IsSelect() bool { return k == InstI32Select || k == InstI64Select }

// SelectOperands returns the two values a select chooses between, and its condition as the
// kind of a Set. CmpOperands returns what the condition compares.
func (inst *Inst) SelectOperands() (ifTrue, ifFalse Arg, cond InstKind) {
	return inst.Args[3], inst.Args[4], InstKind(inst.Args[5].Value)
}

func cmpWidth(is64 bool) Arg {
	if is64 {
		return Arg{Kind: ArgIntConst, Value: 64}
	}
	return Arg{Kind: ArgIntConst, Value: 32}
}

// CmpOperands returns the compared operands and width of a conditional jump, Set or select.
func (inst *Inst) CmpOperands() (a, b Arg, is64 bool) {
	args := inst.Args
	if inst.Kind.IsCondJump() {
		args = args[1:]
	}
	return args[0], args[1], args[2].Value == 64
}

// ComparesWithZero reports whether inst is a conditional jump, Set or select on whether r
// equals zero, compared as a 64-bit integer if is64, else as a 32-bit one.
func (inst *Inst) ComparesWithZero(r Arg, is64 bool) bool {
	kind := inst.Kind
	if kind.IsSelect() {
		_, _, kind = inst.SelectOperands()
	}
	switch kind {
	case InstJumpEqual, InstJumpNotEqual, InstSetEq, InstSetNe:
		x, y, w64 := inst.CmpOperands()
		return x == r && w64 == is64 && y.Kind == ArgIntConst && y.Value == 0
	}
	return false
}

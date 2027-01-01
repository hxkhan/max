package irgen

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/hxkhan/max/internal/ir"

	. "github.com/hxkhan/max/internal/wasm"
)

// Multi-value: blocks with parameters or several results, and functions with several
// results.
//
// A block with at most one result and no parameters is lowered as it always was (see
// genControl): its result goes to one register, allocated at the block's start. The
// others, marked ctrlFrame.multi, use the registers of the operand stack itself. A
// value at stack position p lives in tmpSlot(p), or is a constant, a local or a
// deferred comparison; so the values a label takes, which sit at positions base, base+1
// and so on once the branch is taken, have the registers tmpSlot(base+i) for their own.
// A branch moves its values there (moveValues), and the code at the label finds them
// on the stack. A one-result block's register is tmpSlot(base) too, so one branch table
// may target blocks of both kinds.
//
// A conditional branch makes the moves only on the path that takes it, since the
// registers it writes may hold values the code after it still wants.

// readBlockType reads a block type: no result, one result, or the index of a function
// type, whose parameters the block takes from the stack.
func (g *funcGen) readBlockType(r *bytes.Reader) (params, results []ValType, err error) {
	b, err := r.ReadByte()
	if err != nil {
		return nil, nil, err
	}
	if b == 0x40 {
		return nil, nil, nil
	}
	if ValType(b).IsValue() {
		return nil, []ValType{ValType(b)}, nil
	}
	if err := r.UnreadByte(); err != nil {
		return nil, nil, err
	}
	before := r.Len()
	idx, err := ReadVarInt64(r)
	if err != nil {
		return nil, nil, err
	}
	if idx < 0 || before-r.Len() > 5 {
		return nil, nil, fmt.Errorf("invalid block type 0x%02x", b)
	}
	if idx >= int64(len(g.mod.Types)) {
		return nil, nil, fmt.Errorf("unknown type %d", idx)
	}
	ft := g.mod.Types[idx]
	return ft.Params, ft.Results, nil
}

// isMultiBlock reports whether a block of this type is lowered as a multi frame.
func isMultiBlock(params, results []ValType) bool {
	return len(params) > 0 || len(results) > 1
}

// labelTypes returns the types of the values a branch to f carries: a loop's
// parameters, any other frame's results.
func labelTypes(f *ctrlFrame) []ValType {
	switch {
	case f.multi && f.kind == ctrlLoop:
		return f.params
	case f.multi:
		return f.results
	case f.hasResult && f.kind != ctrlLoop:
		return []ValType{f.resultType}
	}
	return nil
}

// operandType returns the type of a value on the stack.
func operandType(op operand) ValType {
	if op.kind == opCmp {
		return ValTypeI32
	}
	return op.vType
}

// stackOperand is the operand for the value of type t at stack position pos, in its
// own register.
func (g *funcGen) stackOperand(pos int, t ValType) operand {
	return operand{kind: opReg, vType: t, reg: g.tmpSlot(pos, t), isBlockResult: true}
}

// popValues pops values of the given types, the last on top, and returns them in order.
func (g *funcGen) popValues(types []ValType) []operand {
	vals := make([]operand, len(types))
	for i := len(types) - 1; i >= 0; i-- {
		vals[i] = g.popType(types[i])
	}
	return vals
}

// takeResults removes the values a frame leaves at its end (or at its else) from the
// stack and returns them: exactly its results above its base, or, in unreachable code,
// any number of the last ones, the rest being whatever is wanted. f need not be on the
// control stack.
func (g *funcGen) takeResults(f *ctrlFrame, types []ValType, unreachable bool) []operand {
	have := len(g.st) - f.stackDepth
	if have > len(types) {
		panic(invalidModule("type mismatch: leftover values on block stack"))
	}
	if have < len(types) && !unreachable {
		panic(invalidModule("type mismatch: missing block result"))
	}
	vals := make([]operand, len(types))
	missing := len(types) - have
	for i, t := range types {
		if i < missing {
			vals[i] = operand{kind: opConst, vType: t}
			continue
		}
		op := g.st[f.stackDepth+i-missing]
		if op.anyType {
			op = operand{kind: opConst, vType: t}
		} else if operandType(op) != t {
			panic(invalidModule(fmt.Sprintf("type mismatch: expected %v, got %v", t, operandType(op))))
		}
		vals[i] = op
	}
	g.st = g.st[:f.stackDepth]
	return vals
}

// moveValues moves vals to the registers of stack positions base, base+1 and so on, as
// one parallel assignment. The values come from positions at or above those, each in
// its own position's register, so moving them in order overwrites none that is still
// to be read; if one would be, they all go through registers above top, the height of
// the stack with vals on it, first.
func (g *funcGen) moveValues(base int, types []ValType, vals []operand, top int) {
	n := len(vals)
	if n == 0 {
		return
	}
	srcs := make([]ir.Arg, n)
	dsts := make([]ir.Arg, n)
	for i := range vals {
		srcs[i] = g.toIrArg(vals[i])
		dsts[i] = ir.Arg{Kind: ir.ArgReg, Value: g.tmpSlot(base+i, types[i])}
	}
	hazard := false
	for i := range dsts {
		if srcs[i] == dsts[i] {
			continue
		}
		for j := i + 1; j < n; j++ {
			if srcs[j] == dsts[i] {
				hazard = true
			}
		}
	}
	if hazard {
		for i := range srcs {
			if srcs[i].Kind != ir.ArgReg {
				continue
			}
			tmp := ir.Arg{Kind: ir.ArgReg, Value: g.tmpSlot(top+i, types[i])}
			g.out = append(g.out, ir.Inst{Kind: movInstForType(types[i]), Dst: tmp, Args: []ir.Arg{srcs[i]}})
			srcs[i] = tmp
		}
	}
	for i := range dsts {
		if srcs[i] != dsts[i] {
			g.out = append(g.out, ir.Inst{Kind: movInstForType(types[i]), Dst: dsts[i], Args: []ir.Arg{srcs[i]}})
		}
	}
}

// pushStackOperands pushes the values of the given types that moveValues left in the
// registers of the positions they are pushed at.
func (g *funcGen) pushStackOperands(types []ValType) {
	for _, t := range types {
		g.st = append(g.st, g.stackOperand(len(g.st), t))
	}
}

// openMulti opens a block or loop with parameters or several results. The caller has
// spilled the stack (spillLocalsOnStack).
func (g *funcGen) openMulti(kind ctrlKind, params, results []ValType) {
	vals := g.popValues(params)
	base := len(g.st)
	frame := ctrlFrame{kind: kind, multi: true, params: params, results: results, stackDepth: base}
	if kind == ctrlLoop {
		// A branch back brings new parameters, in the registers of their positions.
		g.moveValues(base, params, vals, base+len(vals))
		frame.labelID = g.nextLabel()
		frame.endLabelID = g.nextLabel()
		g.label2index[frame.labelID] = len(g.out)
		g.pushStackOperands(params)
	} else {
		frame.labelID = g.nextLabel()
		frame.endLabelID = frame.labelID
		g.st = append(g.st, vals...)
	}
	g.ctrlStack = append(g.ctrlStack, frame)
}

// openMultiIf opens an if with parameters or several results; cond has been popped and
// the stack spilled. The parameters are kept for the else arm, which starts with them.
func (g *funcGen) openMultiIf(cond operand, params, results []ValType) {
	vals := g.popValues(params)
	frame := ctrlFrame{
		kind: ctrlIf, multi: true, params: params, results: results, stackDepth: len(g.st),
		elseLabel: g.nextLabel(), ifParams: slices.Clone(vals),
	}
	frame.labelID = g.nextLabel()
	frame.endLabelID = frame.labelID
	g.emitBranchIfFalse(cond, frame.elseLabel)
	g.st = append(g.st, vals...)
	g.ctrlStack = append(g.ctrlStack, frame)
}

// elseMulti ends the then arm of the multi if top and starts its else arm.
func (g *funcGen) elseMulti(top *ctrlFrame) {
	g.endArm(top, top.unreachable)
	g.emitJump(top.endLabelID)
	top.endReachable = top.endReachable || !top.unreachable
	top.hasElse = true
	top.unreachable = false
	g.label2index[top.elseLabel] = len(g.out)
	g.st = append(g.st[:top.stackDepth], top.ifParams...)
}

// endArm takes the results an arm or a block leaves and moves them to their registers.
func (g *funcGen) endArm(top *ctrlFrame, unreachable bool) {
	vals := g.takeResults(top, top.results, unreachable)
	if !unreachable {
		g.moveValues(top.stackDepth, top.results, vals, top.stackDepth+len(vals))
	}
}

// endMulti ends the multi frame top, which has been popped from the control stack:
// a block, a loop or an if. The caller defines its end label.
func (g *funcGen) endMulti(top *ctrlFrame) {
	endReachable := true
	if top.kind == ctrlIf {
		if !top.hasElse {
			// The missing else arm leaves the parameters as the results.
			if !slices.Equal(top.params, top.results) {
				panic(invalidModule("type mismatch: if without else must leave its parameters as its results"))
			}
			g.endArm(top, top.unreachable)
			g.emitJump(top.endLabelID)
			g.label2index[top.elseLabel] = len(g.out)
			g.moveValues(top.stackDepth, top.results, top.ifParams, top.stackDepth+len(top.ifParams))
		} else {
			endReachable = top.endReachable || !top.unreachable
			g.endArm(top, top.unreachable)
		}
	} else {
		g.endArm(top, top.unreachable)
	}
	g.st = g.st[:top.stackDepth]
	g.pushStackOperands(top.results)
	if !endReachable && len(g.ctrlStack) > 0 {
		g.ctrlStack[len(g.ctrlStack)-1].unreachable = true
	}
}

// branchMulti lowers an unconditional branch to target, a multi frame: br, or return
// from a function with several results.
func (g *funcGen) branchMulti(target *ctrlFrame) {
	types := labelTypes(target)
	top := len(g.st)
	vals := g.popValues(types)
	g.moveValues(target.stackDepth, types, vals, max(top, len(g.st)+len(vals)))
	g.emitJump(target.labelID)
	g.setUnreachable()
}

// branchIfMulti lowers br_if to target, a multi frame; cond has been popped and the
// stack spilled. The values stay on the stack for the code after it.
func (g *funcGen) branchIfMulti(cond operand, target *ctrlFrame) {
	types := labelTypes(target)
	vals := g.popValues(types)
	g.st = append(g.st, vals...)
	skip := g.nextLabel()
	g.emitBranchIfFalse(cond, skip)
	g.moveValues(target.stackDepth, types, vals, len(g.st))
	g.emitJump(target.labelID)
	g.label2index[skip] = len(g.out)
}

// branchTableMulti lowers br_table when one of its targets is a multi frame; idx has
// been popped. Each target gets a stub that moves the values to its registers.
func (g *funcGen) branchTableMulti(idx operand, ctrls []*ctrlFrame) error {
	types := labelTypes(ctrls[0])
	for _, c := range ctrls[1:] {
		if !slices.Equal(labelTypes(c), types) {
			return fmt.Errorf("type mismatch: br_table target labels have inconsistent result types")
		}
	}
	g.spillLocalsOnStack()
	idxArg := g.toIrArg(idx)
	top := len(g.st)
	vals := g.popValues(types)
	top = max(top, len(g.st)+len(vals))

	stubs := make(map[int]int) // a target's label to its stub's
	args := make([]ir.Arg, 1+len(ctrls))
	args[0] = idxArg
	for i, c := range ctrls {
		if _, ok := stubs[c.labelID]; !ok {
			stubs[c.labelID] = g.nextLabel()
		}
		args[1+i] = ir.Arg{Kind: ir.ArgBranch, Value: 0}
		g.unresolved = append(g.unresolved, unresolvedBranch{instIndex: len(g.out), argIndex: 1 + i, labelID: stubs[c.labelID]})
	}
	g.out = append(g.out, ir.Inst{Kind: ir.InstJumpTable, Args: args})
	done := make(map[int]bool)
	for _, c := range ctrls {
		if done[c.labelID] {
			continue
		}
		done[c.labelID] = true
		g.label2index[stubs[c.labelID]] = len(g.out)
		g.moveValues(c.stackDepth, types, vals, top)
		g.emitJump(c.labelID)
	}
	g.setUnreachable()
	return nil
}

// resultSlot returns the frame slot of a function's result k (1 or more), given how
// many parameters it has: the slots just above them. The function stores them there
// before it returns (ir.InstResultStore) and its caller loads them from there
// (ir.InstCallResult); the first result is returned in a register.
func resultSlot(numParams, k int) int64 { return int64(numParams + k - 1) }

// emitCallResults emits the loads of a call's results after the first into dsts[1:].
func (g *funcGen) emitCallResults(sig FuncType, dsts []ir.Arg) {
	for k := 1; k < len(sig.Results); k++ {
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstCallResult,
			Dst:  dsts[k],
			Args: []ir.Arg{
				{Kind: ir.ArgIntConst, Value: resultSlot(len(sig.Params), k)},
				{Kind: ir.ArgIntConst, Value: int64(sig.Results[k])},
			},
		})
	}
}

// callDsts allocates the registers of a call's results, the stack positions they are
// pushed at, before the call is emitted: nothing may come between a call and the loads
// of its results.
func (g *funcGen) callDsts(results []ValType) []ir.Arg {
	dsts := make([]ir.Arg, len(results))
	for k, t := range results {
		reg := g.tmpSlot(len(g.st)+k, t)
		g.materializeCmpsReading(reg)
		dsts[k] = ir.Arg{Kind: ir.ArgReg, Value: reg}
	}
	return dsts
}

// pushCallResults pushes a call's results, in dsts.
func (g *funcGen) pushCallResults(results []ValType, dsts []ir.Arg) {
	for k, t := range results {
		g.st = append(g.st, operand{kind: opReg, vType: t, reg: dsts[k].Value})
	}
}

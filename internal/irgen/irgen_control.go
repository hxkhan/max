package irgen

import (
	"bytes"
	"fmt"
	"github.com/hxkhan/max/internal/ir"

	. "github.com/hxkhan/max/internal/wasm"
)

// genControl lowers the parametric and control-flow instructions: unreachable, nop, drop,
// select, block, loop, if, else, end, br, br_if, br_table and return.
// It reports whether op belongs to this group.
func (g *funcGen) genControl(op Opcode, r *bytes.Reader) (bool, error) {
	switch op {
	case OpUnreachable:
		g.out = append(g.out, ir.Inst{Kind: ir.InstUnreachable})
		g.setUnreachable()

	case OpNop:
		// No-op

	case OpDrop:
		g.pop()

	case OpSelect, OpSelectT:
		// select with its type written out names exactly one type, which its
		// operands must have.
		var named ValType
		if op == OpSelectT {
			n, err := ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			t, err := r.ReadByte()
			if err != nil {
				return true, err
			}
			if named = ValType(t); n != 1 || !named.IsValue() {
				panic(invalidModule("invalid result arity"))
			}
		}
		c := g.popType(ValTypeI32)
		var v1, v2 operand
		if named != 0 {
			v2 = g.popType(named)
			v1 = g.popType(named)
		} else {
			v2 = g.pop()
			v1 = g.pop()
		}
		if g.isUnreachable() {
			if !v1.anyType && !v2.anyType && operandType(v1) != operandType(v2) {
				panic(invalidModule("type mismatch"))
			}
			// select without a type is for numbers and vectors only.
			if named == 0 && (!v1.anyType && operandType(v1).IsRef() || !v2.anyType && operandType(v2).IsRef()) {
				panic(invalidModule("type mismatch"))
			}
			// The result has the type of an operand that has one. With neither,
			// it has whichever type the code after it takes it for.
			resType := v1.vType
			if v1.anyType {
				resType = v2.vType
			}
			if named != 0 {
				resType = named
			}
			if v1.anyType && v2.anyType && named == 0 {
				g.st = append(g.st, operand{kind: opConst, vType: ValTypeI32, val: 0, anyType: true})
				break
			}
			g.st = append(g.st, operand{
				kind:  opReg,
				vType: resType,
				reg:   g.allocTmp(resType).Value,
			})
			break
		}
		t1 := v1.vType
		if v1.kind == opCmp {
			t1 = ValTypeI32
		}
		t2 := v2.vType
		if v2.kind == opCmp {
			t2 = ValTypeI32
		}
		if t1 != t2 || named == 0 && t1.IsRef() {
			panic(invalidModule("type mismatch"))
		}
		dst := g.allocTmp(t1)
		if ir.ClassOf(t1) == ir.RegInt {
			// Deferred comparisons among the values are materialized first, which writes
			// their own stack positions; c's operands lie above those.
			a1, a2 := g.toIrArg(v1), g.toIrArg(v2)
			is64 := movInstForType(t1) == ir.InstI64Mov
			if c.kind == opCmp {
				g.out = append(g.out, ir.NewSelect(dst, a1, a2, is64, c.cmp.setKind(), c.cmpA, c.cmpB, c.cmpIs64))
			} else {
				zero := ir.Arg{Kind: ir.ArgIntConst}
				g.out = append(g.out, ir.NewSelect(dst, a1, a2, is64, ir.InstSetNe, g.toIrArg(c), zero, false))
			}
			g.st = append(g.st, operand{kind: opReg, vType: t1, reg: dst.Value})
			break
		}

		// Floats and vectors: a branch over a move.
		movKind := movInstForType(t1)
		doneLabel := g.nextLabel()

		if (v1.kind == opReg || v1.kind == opCmp) && v1.reg == dst.Value {
			// v1 already occupies the result slot (it was the temp at this stack
			// position): keep it unless c is false, in which case dst = v2. A
			// deferred comparison is materialized into that slot first; it has no
			// side effects, and c's operands lie above it on the stack.
			g.toIrArg(v1)
			g.emitBranchIfTrue(c, doneLabel)
			g.out = append(g.out, ir.Inst{
				Kind: movKind,
				Dst:  dst,
				Args: []ir.Arg{g.toIrArg(v2)},
			})
			g.label2index[doneLabel] = len(g.out)
			g.st = append(g.st, operand{
				kind:          opReg,
				vType:         t1,
				reg:           dst.Value,
				isBlockResult: true,
			})
			break
		}

		falseLabel := g.nextLabel()

		// If c is false (0), jump to falseLabel
		g.emitBranchIfFalse(c, falseLabel)

		// True branch: dst = v1
		g.out = append(g.out, ir.Inst{
			Kind: movKind,
			Dst:  dst,
			Args: []ir.Arg{g.toIrArg(v1)},
		})
		g.unresolved = append(g.unresolved, unresolvedBranch{
			instIndex: len(g.out),
			argIndex:  0,
			labelID:   doneLabel,
		})
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstJump,
			Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 0}},
		})

		// False branch: dst = v2
		g.label2index[falseLabel] = len(g.out)
		g.out = append(g.out, ir.Inst{
			Kind: movKind,
			Dst:  dst,
			Args: []ir.Arg{g.toIrArg(v2)},
		})

		// Done
		g.label2index[doneLabel] = len(g.out)
		g.st = append(g.st, operand{
			kind:          opReg,
			vType:         t1,
			reg:           dst.Value,
			isBlockResult: true,
		})

	case OpBlock:
		params, results, err := g.readBlockType(r)
		if err != nil {
			return true, err
		}
		g.spillLocalsOnStack()
		if isMultiBlock(params, results) {
			g.openMulti(ctrlBlock, params, results)
			break
		}
		endLabel := g.nextLabel()
		frame := ctrlFrame{
			kind:       ctrlBlock,
			labelID:    endLabel,
			endLabelID: endLabel,
			stackDepth: len(g.st),
		}
		if len(results) == 1 {
			vType := results[0]
			frame.hasResult = true
			frame.resultType = vType
			frame.resultReg = g.allocTmp(vType)
		}
		g.ctrlStack = append(g.ctrlStack, frame)

	case OpLoop:
		params, results, err := g.readBlockType(r)
		if err != nil {
			return true, err
		}
		g.spillLocalsOnStack()
		if isMultiBlock(params, results) {
			g.openMulti(ctrlLoop, params, results)
			break
		}
		startLabel := g.nextLabel()
		g.label2index[startLabel] = len(g.out)
		frame := ctrlFrame{
			kind:       ctrlLoop,
			labelID:    startLabel,
			endLabelID: g.nextLabel(),
			stackDepth: len(g.st),
		}
		if len(results) == 1 {
			vType := results[0]
			frame.hasResult = true
			frame.resultType = vType
			frame.resultReg = g.allocTmp(vType)
		}
		g.ctrlStack = append(g.ctrlStack, frame)

	case OpIf:
		params, results, err := g.readBlockType(r)
		if err != nil {
			return true, err
		}
		cond := g.popType(ValTypeI32)
		g.spillLocalsOnStack()
		if isMultiBlock(params, results) {
			g.openMultiIf(cond, params, results)
			break
		}
		elseLabel := g.nextLabel()
		endLabel := g.nextLabel()

		g.emitBranchIfFalse(cond, elseLabel)

		frame := ctrlFrame{
			kind:       ctrlIf,
			labelID:    endLabel,
			endLabelID: endLabel,
			elseLabel:  elseLabel,
			stackDepth: len(g.st),
		}
		if len(results) == 1 {
			vType := results[0]
			frame.hasResult = true
			frame.resultType = vType
			frame.resultReg = g.allocTmp(vType)
		}
		g.ctrlStack = append(g.ctrlStack, frame)

	case OpElse:
		if len(g.ctrlStack) == 0 {
			return true, fmt.Errorf("unexpected else")
		}
		top := &g.ctrlStack[len(g.ctrlStack)-1]
		if top.kind != ctrlIf {
			return true, fmt.Errorf("else outside if")
		}
		if top.multi {
			g.elseMulti(top)
			break
		}
		top.hasElse = true
		if top.hasResult {
			if len(g.st) > top.stackDepth {
				thenVal := g.popType(top.resultType)
				if len(g.st) > top.stackDepth {
					panic(invalidModule("type mismatch: if then branch has leftover values"))
				}
				if !top.unreachable {
					arg := g.toIrArg(thenVal)
					if arg != top.resultReg {
						g.out = append(g.out, ir.Inst{
							Kind: movInstForType(top.resultType),
							Dst:  top.resultReg,
							Args: []ir.Arg{arg},
						})
					}
				}
			} else {
				if !top.unreachable {
					panic(invalidModule("type mismatch: if then branch missing result"))
				}
			}
		} else {
			if len(g.st) > top.stackDepth {
				panic(invalidModule("type mismatch: if then branch without result has leftover values"))
			}
		}
		// Unconditional jump over the else block
		g.unresolved = append(g.unresolved, unresolvedBranch{
			instIndex: len(g.out),
			argIndex:  0,
			labelID:   top.endLabelID,
		})
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstJump,
			Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 0}},
		})
		top.endReachable = top.endReachable || !top.unreachable // the then arm falls through
		g.setUnreachable()
		// Else branch starts here
		g.label2index[top.elseLabel] = len(g.out)
		top.unreachable = false
		g.st = g.st[:top.stackDepth]

	case OpEnd:
		if len(g.ctrlStack) == 0 {
			break
		}
		top := g.ctrlStack[len(g.ctrlStack)-1]
		g.ctrlStack = g.ctrlStack[:len(g.ctrlStack)-1]
		if top.kind == ctrlFunction {
			g.funcUnreachable = top.unreachable
		}

		if top.multi && top.kind != ctrlFunction {
			g.endMulti(&top)
		} else if top.kind == ctrlIf {
			endReachable := top.endReachable
			if !top.hasElse {
				if top.hasResult {
					panic(invalidModule("type mismatch: if with result must have else branch"))
				}
				if !top.unreachable && len(g.st) > top.stackDepth {
					panic(invalidModule("type mismatch: if then branch without result has leftover values"))
				}
				g.label2index[top.elseLabel] = len(g.out)
				endReachable = true // the implicit else falls through
			} else {
				endReachable = endReachable || !top.unreachable // the else arm falls through
				if top.hasResult {
					if len(g.st) > top.stackDepth {
						elseVal := g.popType(top.resultType)
						if len(g.st) > top.stackDepth {
							panic(invalidModule("type mismatch: if else branch has leftover values"))
						}
						if !top.unreachable {
							arg := g.toIrArg(elseVal)
							if arg != top.resultReg {
								g.out = append(g.out, ir.Inst{
									Kind: movInstForType(top.resultType),
									Dst:  top.resultReg,
									Args: []ir.Arg{arg},
								})
							}
						}
					} else {
						if !top.unreachable {
							panic(invalidModule("type mismatch: if else branch missing result"))
						}
					}
				} else {
					if len(g.st) > top.stackDepth {
						panic(invalidModule("type mismatch: if else branch without result has leftover values"))
					}
				}
			}
			g.st = g.st[:top.stackDepth]
			if top.hasResult {
				g.st = append(g.st, operand{
					kind:          opReg,
					vType:         top.resultType,
					reg:           top.resultReg.Value,
					isBlockResult: true,
				})
			}
			if !endReachable {
				if len(g.ctrlStack) > 0 {
					g.ctrlStack[len(g.ctrlStack)-1].unreachable = true
				}
			}
		} else if top.kind == ctrlBlock || top.kind == ctrlLoop {
			if top.hasResult {
				if len(g.st) > top.stackDepth {
					resVal := g.popType(top.resultType)
					if len(g.st) > top.stackDepth {
						panic(invalidModule("type mismatch: leftover operands on block stack"))
					}
					if !top.unreachable {
						arg := g.toIrArg(resVal)
						if arg != top.resultReg {
							g.out = append(g.out, ir.Inst{
								Kind: movInstForType(top.resultType),
								Dst:  top.resultReg,
								Args: []ir.Arg{arg},
							})
						}
					}
				} else {
					if !top.unreachable {
						panic(invalidModule("type mismatch: missing block result"))
					}
				}
				g.st = g.st[:top.stackDepth]
				g.st = append(g.st, operand{
					kind:          opReg,
					vType:         top.resultType,
					reg:           top.resultReg.Value,
					isBlockResult: true,
				})
			} else {
				if len(g.st) > top.stackDepth {
					panic(invalidModule("type mismatch: block without result has leftover operands"))
				}
				g.st = g.st[:top.stackDepth]
			}
		}
		g.label2index[top.endLabelID] = len(g.out)

	case OpBr:
		depth, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		if int(depth) >= len(g.ctrlStack) {
			return true, fmt.Errorf("unknown label %d", depth)
		}
		target := &g.ctrlStack[len(g.ctrlStack)-1-int(depth)]
		g.markBranchTo(target)
		if target.multi {
			g.branchMulti(target)
			break
		}
		if target.hasResult && target.kind != ctrlLoop {
			val := g.popType(target.resultType)
			g.emitMoveTo(target.resultReg, target.resultType, val)
		}
		g.unresolved = append(g.unresolved, unresolvedBranch{
			instIndex: len(g.out),
			argIndex:  0,
			labelID:   target.labelID,
		})
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstJump,
			Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 0}},
		})
		g.setUnreachable()

	case OpBrIf:
		depth, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		if int(depth) >= len(g.ctrlStack) {
			return true, fmt.Errorf("unknown label %d", depth)
		}
		cond := g.popType(ValTypeI32)
		g.spillLocalsOnStack()
		target := &g.ctrlStack[len(g.ctrlStack)-1-int(depth)]
		g.markBranchTo(target)
		if target.multi {
			g.branchIfMulti(cond, target)
			break
		}
		if target.hasResult && target.kind != ctrlLoop {
			val := g.popType(target.resultType)
			g.st = append(g.st, val)
			if arg := g.toIrArg(val); arg != target.resultReg && g.onStack(target.resultReg) {
				// The value may only be moved if the branch is taken: the slot it
				// goes to holds a value the code after the branch still wants.
				skip := g.nextLabel()
				g.emitBranchIfFalse(cond, skip)
				g.out = append(g.out, ir.Inst{Kind: movInstForType(target.resultType), Dst: target.resultReg, Args: []ir.Arg{arg}})
				g.emitJump(target.labelID)
				g.label2index[skip] = len(g.out)
				break
			}
			g.emitMoveTo(target.resultReg, target.resultType, val)
		}
		g.emitBranchIfTrue(cond, target.labelID)

	case OpBrTable:
		count, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		targets := make([]uint32, count)
		for i := 0; i < int(count); i++ {
			targets[i], err = ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			if int(targets[i]) >= len(g.ctrlStack) {
				return true, fmt.Errorf("unknown label %d", targets[i])
			}
		}
		defaultTarget, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		if int(defaultTarget) >= len(g.ctrlStack) {
			return true, fmt.Errorf("unknown label %d", defaultTarget)
		}
		defaultCtrl := &g.ctrlStack[len(g.ctrlStack)-1-int(defaultTarget)]
		g.markBranchTo(defaultCtrl)
		for _, t := range targets {
			ctrl := &g.ctrlStack[len(g.ctrlStack)-1-int(t)]
			g.markBranchTo(ctrl)
		}
		anyMulti := defaultCtrl.multi
		for _, t := range targets {
			anyMulti = anyMulti || g.ctrlStack[len(g.ctrlStack)-1-int(t)].multi
		}
		if anyMulti {
			ctrls := []*ctrlFrame{defaultCtrl}
			for _, t := range targets {
				ctrls = append(ctrls, &g.ctrlStack[len(g.ctrlStack)-1-int(t)])
			}
			return true, g.branchTableMulti(g.popType(ValTypeI32), ctrls)
		}
		var expectedResultType ValType = ValTypeEmpty
		hasExpectedResult := false
		if defaultCtrl.kind != ctrlLoop && defaultCtrl.hasResult {
			expectedResultType = defaultCtrl.resultType
			hasExpectedResult = true
		}
		for _, t := range targets {
			ctrl := g.ctrlStack[len(g.ctrlStack)-1-int(t)]
			var tType ValType = ValTypeEmpty
			tHasResult := false
			if ctrl.kind != ctrlLoop && ctrl.hasResult {
				tType = ctrl.resultType
				tHasResult = true
			}
			if hasExpectedResult != tHasResult {
				return true, fmt.Errorf("type mismatch: br_table target labels have inconsistent result types")
			}
			if hasExpectedResult && expectedResultType != tType {
				// Labels that take different types are satisfied only by the value
				// that unreachable code has for any type. Nothing runs here then.
				g.popType(ValTypeI32)
				if v := g.pop(); !v.anyType {
					return true, fmt.Errorf("type mismatch: br_table target labels have inconsistent result types")
				}
				g.setUnreachable()
				return true, nil
			}
		}

		idxOp := g.popType(ValTypeI32)
		idxArg := g.toIrArg(idxOp)

		// stubs maps a target's label to one that moves the value to the target's
		// result slot first, when that cannot be done before the jump.
		var stubs map[int]int
		var stubVal ir.Arg
		if defaultCtrl.hasResult && defaultCtrl.kind != ctrlLoop {
			val := g.popType(defaultCtrl.resultType)
			stubVal = g.toIrArg(val)
			// Moving the value to every target's slot before the jump writes
			// the slots of the targets not taken. If one of them holds a value
			// that the code after the taken target still wants, each target
			// gets the move on its own path.
			ctrls := []*ctrlFrame{defaultCtrl}
			for _, t := range targets {
				ctrls = append(ctrls, &g.ctrlStack[len(g.ctrlStack)-1-int(t)])
			}
			for _, ctrl := range ctrls {
				if ctrl.resultReg != stubVal && g.onStack(ctrl.resultReg) {
					stubs = make(map[int]int)
				}
			}
			for _, ctrl := range ctrls {
				if stubs != nil {
					if _, ok := stubs[ctrl.labelID]; !ok {
						stubs[ctrl.labelID] = g.nextLabel()
					}
				} else if ctrl.resultReg != stubVal {
					// From stubVal: a deferred comparison is evaluated only once,
					// since doing so may overwrite one of its operands.
					g.out = append(g.out, ir.Inst{Kind: movInstForType(defaultCtrl.resultType), Dst: ctrl.resultReg, Args: []ir.Arg{stubVal}})
				}
			}
		}
		jumpLabel := func(ctrl *ctrlFrame) int {
			if stub, ok := stubs[ctrl.labelID]; ok {
				return stub
			}
			return ctrl.labelID
		}

		args := make([]ir.Arg, 2+len(targets))
		args[0] = idxArg
		args[1] = ir.Arg{Kind: ir.ArgBranch, Value: 0}
		g.unresolved = append(g.unresolved, unresolvedBranch{
			instIndex: len(g.out),
			argIndex:  1,
			labelID:   jumpLabel(defaultCtrl),
		})
		for i, t := range targets {
			ctrl := &g.ctrlStack[len(g.ctrlStack)-1-int(t)]
			args[2+i] = ir.Arg{Kind: ir.ArgBranch, Value: 0}
			g.unresolved = append(g.unresolved, unresolvedBranch{
				instIndex: len(g.out),
				argIndex:  2 + i,
				labelID:   jumpLabel(ctrl),
			})
		}
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstJumpTable,
			Args: args,
		})
		if stubs != nil {
			done := make(map[int]bool)
			for _, ctrl := range append([]*ctrlFrame{defaultCtrl}, func() (cs []*ctrlFrame) {
				for _, t := range targets {
					cs = append(cs, &g.ctrlStack[len(g.ctrlStack)-1-int(t)])
				}
				return cs
			}()...) {
				if done[ctrl.labelID] {
					continue
				}
				done[ctrl.labelID] = true
				g.label2index[stubs[ctrl.labelID]] = len(g.out)
				if ctrl.resultReg != stubVal {
					g.out = append(g.out, ir.Inst{Kind: movInstForType(defaultCtrl.resultType), Dst: ctrl.resultReg, Args: []ir.Arg{stubVal}})
				}
				g.emitJump(ctrl.labelID)
			}
		}
		g.setUnreachable()

	case OpReturn:
		g.genReturn()

	default:
		return false, nil
	}
	return true, nil
}

// genReturn lowers return.
func (g *funcGen) genReturn() {
	{
		if g.ctrlStack[0].multi {
			g.branchMulti(&g.ctrlStack[0])
			return
		}
		if g.ctrlStack[0].hasResult {
			res := g.popType(g.ctrlStack[0].resultType)
			g.emitMoveTo(g.ctrlStack[0].resultReg, g.ctrlStack[0].resultType, res)
		}
		g.unresolved = append(g.unresolved, unresolvedBranch{
			instIndex: len(g.out),
			argIndex:  0,
			labelID:   g.ctrlStack[0].labelID,
		})
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstJump,
			Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 0}},
		})
		g.setUnreachable()
	}
}

package irgen

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/hxkhan/max/internal/ir"

	. "github.com/hxkhan/max/internal/wasm"
)

// genCall lowers call and call_indirect, and the tail calls return_call and
// return_call_indirect. It reports whether op belongs to this group.
func (g *funcGen) genCall(op Opcode, r *bytes.Reader) (bool, error) {
	switch op {
	case OpReturnCall, OpReturnCallIndirect:
		// The call, marked as a tail call, and the return of its result right after
		// it, which is what lets the backend replace this function's frame with the
		// callee's (see ir.InstFlags.IsTailCall). A call of a host function is an
		// ordinary call followed by the return: it runs on the Go stack.
		call := OpCall
		if op == OpReturnCallIndirect {
			call = OpCallIndirect
		}
		start := len(g.out)
		if _, err := g.genCall(call, r); err != nil {
			return true, err
		}
		callee := g.lastCallResults
		if !slices.Equal(callee, g.sig.Results) {
			return true, fmt.Errorf("type mismatch: tail call returns %v, function returns %v", callee, g.sig.Results)
		}
		if len(callee) > 1 {
			// The results after the first come back in the callee's frame, at slots
			// that depend on its parameter count: an ordinary call, and a return.
			g.genReturn()
			break
		}
		if len(g.out) > start {
			g.out[len(g.out)-1].Flags.SetTailCall(true)
		}
		if len(callee) == 0 {
			g.out = append(g.out, ir.Inst{Kind: ir.InstRet})
		} else {
			res := g.popType(callee[0])
			g.out = append(g.out, ir.Inst{Kind: retInstForType(callee[0]), Args: []ir.Arg{g.toIrArg(res)}})
		}
		g.setUnreachable()

	case OpCall:
		funcIdx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		numImported := uint32(g.mod.NumImportedFuncs())
		if funcIdx >= numImported+uint32(len(g.mod.Functions)) {
			return true, fmt.Errorf("unknown function %d", funcIdx)
		}
		if funcIdx < numImported {
			// Call imported host function directly
			imp := g.mod.ImportedFuncs()[funcIdx]
			targetSig := g.mod.Types[imp.Desc.TypeIndex]
			g.lastCallResults = targetSig.Results
			paramCount := len(targetSig.Params)
			args := make([]ir.Arg, 2+paramCount)
			args[0] = ir.Arg{Kind: ir.ArgIntConst, Value: int64(funcIdx)} // the import (ir.PatchHostFunc)
			args[1] = ir.Arg{Kind: ir.ArgIntConst, Value: int64(imp.Desc.TypeIndex)}

			for p := paramCount - 1; p >= 0; p-- {
				op := g.popType(targetSig.Params[p])
				args[2+p] = g.toIrArg(op)
			}
			if len(targetSig.Results) > 1 {
				// Go leaves the results after the first where a function of the
				// module would have (see vm.Env.SetCallResult).
				dsts := g.callDsts(targetSig.Results)
				g.out = append(g.out, ir.Inst{Kind: ir.InstCallHost, Dst: dsts[0], Args: args})
				g.emitCallResults(targetSig, dsts)
				g.pushCallResults(targetSig.Results, dsts)
				break
			}

			var dst ir.Arg
			var resultType ValType
			if len(targetSig.Results) > 0 {
				resultType = targetSig.Results[0]
				dst = g.allocTmp(resultType)
			}

			g.out = append(g.out, ir.Inst{
				Kind: ir.InstCallHost,
				Dst:  dst,
				Args: args,
			})

			if len(targetSig.Results) > 0 {
				g.st = append(g.st, operand{
					kind:  opReg,
					vType: resultType,
					reg:   dst.Value,
				})
			}
		} else {
			// Call internal function
			localIdx := funcIdx - numImported
			targetSig := g.mod.Types[g.mod.Functions[localIdx]]
			g.lastCallResults = targetSig.Results
			targetSym := ir.NewSymbolID(g.irMod.Out.ID, funcIdx)

			paramCount := len(targetSig.Params)
			args := make([]ir.Arg, 1+paramCount)
			args[0] = ir.Arg{Kind: ir.ArgSymbolID, Value: int64(targetSym)}

			// Pop params in reverse
			for p := paramCount - 1; p >= 0; p-- {
				op := g.popType(targetSig.Params[p])
				args[1+p] = g.toIrArg(op)
			}
			if len(targetSig.Results) > 1 {
				dsts := g.callDsts(targetSig.Results)
				g.out = append(g.out, ir.Inst{Kind: ir.InstCallStatic, Dst: dsts[0], Args: args})
				g.emitCallResults(targetSig, dsts)
				g.pushCallResults(targetSig.Results, dsts)
				break
			}

			var dst ir.Arg
			var resultType ValType
			if len(targetSig.Results) > 0 {
				resultType = targetSig.Results[0]
				dst = g.allocTmp(resultType)
			}

			g.out = append(g.out, ir.Inst{
				Kind: ir.InstCallStatic,
				Dst:  dst,
				Args: args,
			})

			if len(targetSig.Results) > 0 {
				g.st = append(g.st, operand{
					kind:  opReg,
					vType: resultType,
					reg:   dst.Value,
				})
			}
		}

	case OpCallIndirect:
		typeIdx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		tableIdx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		if g.tableElem(tableIdx) != ValTypeFuncRef {
			return true, fmt.Errorf("type mismatch: call_indirect through a table of external references")
		}
		if int(typeIdx) >= len(g.mod.Types) {
			return true, fmt.Errorf("unknown type %d", typeIdx)
		}
		targetSig := g.mod.Types[typeIdx]
		g.lastCallResults = targetSig.Results

		// Dynamic element index popped from stack
		elemIdx := g.popType(ValTypeI32)
		elemArg := g.toIrArg(elemIdx)

		paramCount := len(targetSig.Params)
		// The type index is patched to the runtime's canonical ID (ir.PatchFuncType).
		args := make([]ir.Arg, 3+paramCount)
		args[0] = ir.Arg{Kind: ir.ArgIntConst, Value: int64(typeIdx)}
		args[1] = ir.Arg{Kind: ir.ArgIntConst, Value: int64(tableIdx)}
		args[2] = elemArg

		// Pop params in reverse
		for p := paramCount - 1; p >= 0; p-- {
			op := g.popType(targetSig.Params[p])
			args[3+p] = g.toIrArg(op)
		}
		if len(targetSig.Results) > 1 {
			dsts := g.callDsts(targetSig.Results)
			g.out = append(g.out, ir.Inst{Kind: ir.InstCallIndirect, Dst: dsts[0], Args: args})
			g.emitCallResults(targetSig, dsts)
			g.pushCallResults(targetSig.Results, dsts)
			break
		}

		var dst ir.Arg
		var resultType ValType
		if len(targetSig.Results) > 0 {
			resultType = targetSig.Results[0]
			dst = g.allocTmp(resultType)
		}

		g.out = append(g.out, ir.Inst{
			Kind: ir.InstCallIndirect,
			Dst:  dst,
			Args: args,
		})

		if len(targetSig.Results) > 0 {
			g.st = append(g.st, operand{
				kind:  opReg,
				vType: resultType,
				reg:   dst.Value,
			})
		}

	default:
		return false, nil
	}
	return true, nil
}

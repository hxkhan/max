package irgen

import (
	"bytes"
	"fmt"
	"github.com/hxkhan/max/internal/ir"

	. "github.com/hxkhan/max/internal/wasm"
)

// genMemory lowers variable access (locals and globals), loads and stores, memory.size,
// memory.grow and the 0xFC prefix (saturating truncations and bulk memory).
// It reports whether op belongs to this group.
func (g *funcGen) genMemory(op Opcode, r *bytes.Reader) (bool, error) {
	numParams := len(g.sig.Params)
	switch op {
	case OpLocalGet:
		idx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		var vType ValType
		if int(idx) < numParams {
			vType = g.sig.Params[idx]
		} else if int(idx)-numParams < len(g.code.Locals) {
			vType = g.code.Locals[int(idx)-numParams]
		} else {
			return true, fmt.Errorf("unknown local %d", idx)
		}
		g.st = append(g.st, operand{
			kind:  opReg,
			vType: vType,
			reg:   int64(idx),
		})

	case OpLocalSet, OpLocalTee:
		idx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		var expectedType ValType
		if int(idx) < numParams {
			expectedType = g.sig.Params[idx]
		} else if int(idx)-numParams < len(g.code.Locals) {
			expectedType = g.code.Locals[int(idx)-numParams]
		} else {
			return true, fmt.Errorf("unknown local %d", idx)
		}
		val := g.popType(expectedType)
		targetArg := ir.Arg{Kind: ir.ArgReg, Value: int64(idx)}

		// If any operand still on the evaluation stack refers to this local,
		// spill it to a fresh temporary so overwriting targetArg does not corrupt it.
		for i := range g.st {
			if g.st[i].kind == opCmp {
				if (g.st[i].cmpA.Kind == ir.ArgReg && g.st[i].cmpA.Value == int64(idx)) ||
					(g.st[i].cmpB.Kind == ir.ArgReg && g.st[i].cmpB.Value == int64(idx)) {
					arg := g.toIrArg(g.st[i])
					g.st[i] = operand{
						kind:  opReg,
						vType: ValTypeI32,
						reg:   arg.Value,
					}
				}
			} else if g.st[i].kind == opReg && g.st[i].reg == int64(idx) {
				slot := g.tmpSlot(i, g.st[i].vType)
				g.materializeCmpsReading(slot)
				slotArg := ir.Arg{Kind: ir.ArgReg, Value: slot}
				g.out = append(g.out, ir.Inst{
					Kind: movInstForType(g.st[i].vType),
					Dst:  slotArg,
					Args: []ir.Arg{{Kind: ir.ArgReg, Value: int64(idx)}},
				})
				g.st[i].reg = slot
			}
		}

		// Optimization: if the value on top of the stack is an intermediate
		// temporary produced by the immediately preceding instruction, write
		// directly to targetArg and eliminate the redundant load.
		if !val.isBlockResult && val.kind == opReg && val.reg >= int64(g.tmpBase) && len(g.out) > 0 {
			last := &g.out[len(g.out)-1]
			if last.Dst.Kind == ir.ArgReg && last.Dst.Value == val.reg && isDirectCombinable(last.Kind) {
				last.Dst = targetArg
				if op == OpLocalTee {
					g.st = append(g.st, operand{
						kind:  opReg,
						vType: expectedType,
						reg:   int64(idx),
					})
				}
				return true, nil
			}
		}

		valArg := g.toIrArg(val)
		g.out = append(g.out, ir.Inst{
			Kind: movInstForType(expectedType),
			Dst:  targetArg,
			Args: []ir.Arg{valArg},
		})
		if op == OpLocalTee {
			// Put operand back onto stack pointing to the local reg
			g.st = append(g.st, operand{
				kind:  opReg,
				vType: expectedType,
				reg:   int64(idx),
			})
		}

	case OpGlobalGet:
		idx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		gType, err := g.mod.GlobalType(idx)
		if err != nil {
			return true, fmt.Errorf("unknown global %d: %w", idx, err)
		}
		vType := gType.Type
		dst := g.allocTmp(vType)
		instKind := ir.InstGlobalGet32
		switch vType {
		case ValTypeI64, ValTypeF64, ValTypeFuncRef, ValTypeExternRef:
			instKind = ir.InstGlobalGet64
		case ValTypeV128:
			instKind = ir.InstGlobalGet128
		}
		g.out = append(g.out, ir.Inst{
			Kind: instKind,
			Dst:  dst,
			Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: int64(idx)}},
		})
		g.st = append(g.st, operand{
			kind:  opReg,
			vType: vType,
			reg:   dst.Value,
		})

	case OpGlobalSet:
		idx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		gType, err := g.mod.GlobalType(idx)
		if err != nil {
			return true, fmt.Errorf("unknown global %d: %w", idx, err)
		}
		if !gType.Mutable {
			return true, fmt.Errorf("global is immutable")
		}
		val := g.popType(gType.Type)
		instKind := ir.InstGlobalSet32
		switch gType.Type {
		case ValTypeI64, ValTypeF64, ValTypeFuncRef, ValTypeExternRef:
			instKind = ir.InstGlobalSet64
		case ValTypeV128:
			instKind = ir.InstGlobalSet128
		}
		g.out = append(g.out, ir.Inst{
			Kind: instKind,
			Args: []ir.Arg{
				{Kind: ir.ArgIntConst, Value: int64(idx)},
				g.toIrArg(val),
			},
		})

	case OpI32Load:
		if err := g.emitLoad(ir.InstI32Load, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI64Load:
		if err := g.emitLoad(ir.InstI64Load, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI32Load8S:
		if err := g.emitLoad(ir.InstI32Load8S, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI32Load8U:
		if err := g.emitLoad(ir.InstI32Load8U, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI32Load16S:
		if err := g.emitLoad(ir.InstI32Load16S, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI32Load16U:
		if err := g.emitLoad(ir.InstI32Load16U, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI64Load8S:
		if err := g.emitLoad(ir.InstI64Load8S, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI64Load8U:
		if err := g.emitLoad(ir.InstI64Load8U, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI64Load16S:
		if err := g.emitLoad(ir.InstI64Load16S, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI64Load16U:
		if err := g.emitLoad(ir.InstI64Load16U, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI64Load32S:
		if err := g.emitLoad(ir.InstI64Load32S, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI64Load32U:
		if err := g.emitLoad(ir.InstI64Load32U, ValTypeI64, r); err != nil {
			return true, err
		}

	case OpI32Store:
		if err := g.emitStore(ir.InstI32Store, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI64Store:
		if err := g.emitStore(ir.InstI64Store, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI32Store8:
		if err := g.emitStore(ir.InstI32Store8, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI32Store16:
		if err := g.emitStore(ir.InstI32Store16, ValTypeI32, r); err != nil {
			return true, err
		}
	case OpI64Store8:
		if err := g.emitStore(ir.InstI64Store8, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI64Store16:
		if err := g.emitStore(ir.InstI64Store16, ValTypeI64, r); err != nil {
			return true, err
		}
	case OpI64Store32:
		if err := g.emitStore(ir.InstI64Store32, ValTypeI64, r); err != nil {
			return true, err
		}

	case OpF32Load:
		if err := g.emitLoad(ir.InstF32Load, ValTypeF32, r); err != nil {
			return true, err
		}
	case OpF64Load:
		if err := g.emitLoad(ir.InstF64Load, ValTypeF64, r); err != nil {
			return true, err
		}
	case OpF32Store:
		if err := g.emitStore(ir.InstF32Store, ValTypeF32, r); err != nil {
			return true, err
		}
	case OpF64Store:
		if err := g.emitStore(ir.InstF64Store, ValTypeF64, r); err != nil {
			return true, err
		}

	case OpMemorySize:
		flag, err := r.ReadByte() // reserved 0x00
		if err != nil {
			return true, err
		}
		if flag != 0x00 {
			return true, fmt.Errorf("zero flag expected")
		}
		if g.mod.NumMemories() == 0 {
			return true, fmt.Errorf("unknown memory")
		}
		dst := g.allocTmp(ValTypeI32)
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstMemorySize,
			Dst:  dst,
		})
		g.st = append(g.st, operand{
			kind:  opReg,
			vType: ValTypeI32,
			reg:   dst.Value,
		})

	case OpMemoryGrow:
		flag, err := r.ReadByte() // reserved 0x00
		if err != nil {
			return true, err
		}
		if flag != 0x00 {
			return true, fmt.Errorf("zero flag expected")
		}
		if g.mod.NumMemories() == 0 {
			return true, fmt.Errorf("unknown memory")
		}
		delta := g.popType(ValTypeI32)
		dst := g.allocTmp(ValTypeI32)
		g.out = append(g.out, ir.Inst{
			Kind: ir.InstMemoryGrow,
			Dst:  dst,
			Args: []ir.Arg{g.toIrArg(delta)},
		})
		g.st = append(g.st, operand{
			kind:  opReg,
			vType: ValTypeI32,
			reg:   dst.Value,
		})

	case OpPrefixFC:
		subOp, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		if subOp > 0xFF {
			// Not an Opcode: it must not be taken for the one its low byte is.
			return true, fmt.Errorf("unsupported opcode 0xFC %d", subOp)
		}
		if ok, err := g.genTableFC(Opcode(subOp), r); ok {
			return true, err
		}
		switch Opcode(subOp) {
		case OpI32TruncSatF32S:
			g.emitConversion(ir.InstI32TruncSatF32S, ValTypeF32, ValTypeI32)
		case OpI32TruncSatF32U:
			g.emitConversion(ir.InstI32TruncSatF32U, ValTypeF32, ValTypeI32)
		case OpI32TruncSatF64S:
			g.emitConversion(ir.InstI32TruncSatF64S, ValTypeF64, ValTypeI32)
		case OpI32TruncSatF64U:
			g.emitConversion(ir.InstI32TruncSatF64U, ValTypeF64, ValTypeI32)
		case OpI64TruncSatF32S:
			g.emitConversion(ir.InstI64TruncSatF32S, ValTypeF32, ValTypeI64)
		case OpI64TruncSatF32U:
			g.emitConversion(ir.InstI64TruncSatF32U, ValTypeF32, ValTypeI64)
		case OpI64TruncSatF64S:
			g.emitConversion(ir.InstI64TruncSatF64S, ValTypeF64, ValTypeI64)
		case OpI64TruncSatF64U:
			g.emitConversion(ir.InstI64TruncSatF64U, ValTypeF64, ValTypeI64)

		case OpMemoryCopy:
			if g.mod.NumMemories() == 0 {
				return true, fmt.Errorf("unknown memory")
			}
			// memory.copy dst_mem src_mem
			dstMem, err := ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			srcMem, err := ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			if dstMem != 0 || srcMem != 0 {
				return true, fmt.Errorf("unknown memory")
			}
			lenOp := g.popType(ValTypeI32)
			srcOp := g.popType(ValTypeI32)
			dstOp := g.popType(ValTypeI32)
			g.out = append(g.out, ir.Inst{
				Kind: ir.InstMemoryCopy,
				Args: []ir.Arg{g.toIrArg(dstOp), g.toIrArg(srcOp), g.toIrArg(lenOp)},
			})

		case OpMemoryFill:
			if g.mod.NumMemories() == 0 {
				return true, fmt.Errorf("unknown memory")
			}
			// memory.fill mem
			memIdx, err := ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			if memIdx != 0 {
				return true, fmt.Errorf("unknown memory %d", memIdx)
			}
			lenOp := g.popType(ValTypeI32)
			valOp := g.popType(ValTypeI32)
			dstOp := g.popType(ValTypeI32)
			g.out = append(g.out, ir.Inst{
				Kind: ir.InstMemoryFill,
				Args: []ir.Arg{g.toIrArg(dstOp), g.toIrArg(valOp), g.toIrArg(lenOp)},
			})

		case OpMemoryInit:
			if g.mod.NumMemories() == 0 {
				return true, fmt.Errorf("unknown memory")
			}
			dataIdx, err := ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			if g.mod.DataCount == nil {
				return true, fmt.Errorf("data count section required")
			}
			if int(dataIdx) >= len(g.mod.DataSegments) {
				return true, fmt.Errorf("unknown data segment %d", dataIdx)
			}
			memIdx, err := ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			if memIdx != 0 {
				return true, fmt.Errorf("unknown memory %d", memIdx)
			}
			lenOp := g.popType(ValTypeI32)
			srcOp := g.popType(ValTypeI32)
			dstOp := g.popType(ValTypeI32)
			g.out = append(g.out, ir.Inst{
				Kind: ir.InstMemoryInit,
				Args: []ir.Arg{
					g.toIrArg(dstOp),
					g.toIrArg(srcOp),
					g.toIrArg(lenOp),
					{Kind: ir.ArgIntConst, Value: int64(dataIdx)},
				},
			})

		case OpDataDrop:
			dataIdx, err := ReadVarUint32(r)
			if err != nil {
				return true, err
			}
			if g.mod.DataCount == nil {
				return true, fmt.Errorf("data count section required")
			}
			if int(dataIdx) >= len(g.mod.DataSegments) {
				return true, fmt.Errorf("unknown data segment %d", dataIdx)
			}
			g.out = append(g.out, ir.Inst{
				Kind: ir.InstDataDrop,
				Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: int64(dataIdx)}},
			})

		default:
			return true, fmt.Errorf("unimplemented wasm 0xfc sub-opcode: 0x%02x", subOp)
		}

	default:
		return false, nil
	}
	return true, nil
}

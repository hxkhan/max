package irgen

import (
	"bytes"
	"fmt"
	"github.com/hxkhan/max/internal/ir"
	"io"

	. "github.com/hxkhan/max/internal/wasm"
)

// genSIMD lowers the 0xFD prefix (SIMD).
// It reports whether op belongs to this group.
func (g *funcGen) genSIMD(op Opcode, r *bytes.Reader) (bool, error) {
	switch op {
	case OpPrefixFD:
		subOp, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		if subOp > 0xFF {
			// Not an Opcode: it must not be taken for the one its low byte is.
			return true, fmt.Errorf("unsupported SIMD opcode 0xFD %d", subOp)
		}
		switch Opcode(subOp) {
		case OpV128Load:
			if err := g.emitLoad(ir.InstV128Load, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load8x8S:
			if err := g.emitLoad(ir.InstV128Load8x8S, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load8x8U:
			if err := g.emitLoad(ir.InstV128Load8x8U, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load16x4S:
			if err := g.emitLoad(ir.InstV128Load16x4S, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load16x4U:
			if err := g.emitLoad(ir.InstV128Load16x4U, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load32x2S:
			if err := g.emitLoad(ir.InstV128Load32x2S, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load32x2U:
			if err := g.emitLoad(ir.InstV128Load32x2U, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load8Splat:
			if err := g.emitLoad(ir.InstV128Load8Splat, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load16Splat:
			if err := g.emitLoad(ir.InstV128Load16Splat, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load32Splat:
			if err := g.emitLoad(ir.InstV128Load32Splat, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load64Splat:
			if err := g.emitLoad(ir.InstV128Load64Splat, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Store:
			if err := g.emitStore(ir.InstV128Store, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Const:
			var buf [16]byte
			if _, err := io.ReadFull(r, buf[:]); err != nil {
				return true, err
			}
			cArg := g.allocVector(buf)
			g.st = append(g.st, operand{
				kind:  opConst,
				vType: ValTypeV128,
				val:   cArg.Value,
			})

		case OpI8x16Splat:
			g.emitVectorUnary(ir.InstI8x16Splat, ValTypeI32, ValTypeV128)
		case OpI16x8Splat:
			g.emitVectorUnary(ir.InstI16x8Splat, ValTypeI32, ValTypeV128)
		case OpI32x4Splat:
			g.emitVectorUnary(ir.InstI32x4Splat, ValTypeI32, ValTypeV128)
		case OpI64x2Splat:
			g.emitVectorUnary(ir.InstI64x2Splat, ValTypeI64, ValTypeV128)
		case OpF32x4Splat:
			g.emitVectorUnary(ir.InstF32x4Splat, ValTypeF32, ValTypeV128)
		case OpF64x2Splat:
			g.emitVectorUnary(ir.InstF64x2Splat, ValTypeF64, ValTypeV128)

		case OpI8x16ExtractLaneS:
			if err := g.emitExtractLane(ir.InstI8x16ExtractLaneS, ValTypeI32, 16, r); err != nil {
				return true, err
			}
		case OpI8x16ExtractLaneU:
			if err := g.emitExtractLane(ir.InstI8x16ExtractLaneU, ValTypeI32, 16, r); err != nil {
				return true, err
			}
		case OpI8x16ReplaceLane:
			if err := g.emitReplaceLane(ir.InstI8x16ReplaceLane, ValTypeI32, 16, r); err != nil {
				return true, err
			}
		case OpI16x8ExtractLaneS:
			if err := g.emitExtractLane(ir.InstI16x8ExtractLaneS, ValTypeI32, 8, r); err != nil {
				return true, err
			}
		case OpI16x8ExtractLaneU:
			if err := g.emitExtractLane(ir.InstI16x8ExtractLaneU, ValTypeI32, 8, r); err != nil {
				return true, err
			}
		case OpI16x8ReplaceLane:
			if err := g.emitReplaceLane(ir.InstI16x8ReplaceLane, ValTypeI32, 8, r); err != nil {
				return true, err
			}
		case OpI32x4ExtractLane:
			if err := g.emitExtractLane(ir.InstI32x4ExtractLane, ValTypeI32, 4, r); err != nil {
				return true, err
			}
		case OpI32x4ReplaceLane:
			if err := g.emitReplaceLane(ir.InstI32x4ReplaceLane, ValTypeI32, 4, r); err != nil {
				return true, err
			}
		case OpI64x2ExtractLane:
			if err := g.emitExtractLane(ir.InstI64x2ExtractLane, ValTypeI64, 2, r); err != nil {
				return true, err
			}
		case OpI64x2ReplaceLane:
			if err := g.emitReplaceLane(ir.InstI64x2ReplaceLane, ValTypeI64, 2, r); err != nil {
				return true, err
			}
		case OpF32x4ExtractLane:
			if err := g.emitExtractLane(ir.InstF32x4ExtractLane, ValTypeF32, 4, r); err != nil {
				return true, err
			}
		case OpF32x4ReplaceLane:
			if err := g.emitReplaceLane(ir.InstF32x4ReplaceLane, ValTypeF32, 4, r); err != nil {
				return true, err
			}
		case OpF64x2ExtractLane:
			if err := g.emitExtractLane(ir.InstF64x2ExtractLane, ValTypeF64, 2, r); err != nil {
				return true, err
			}
		case OpF64x2ReplaceLane:
			if err := g.emitReplaceLane(ir.InstF64x2ReplaceLane, ValTypeF64, 2, r); err != nil {
				return true, err
			}

		case OpV128Not:
			g.emitVectorUnary(ir.InstV128Not, ValTypeV128, ValTypeV128)
		case OpV128And:
			g.emitVectorBinary(ir.InstV128And, ValTypeV128, ValTypeV128)
		case OpV128AndNot:
			g.emitVectorBinary(ir.InstV128AndNot, ValTypeV128, ValTypeV128)
		case OpV128Or:
			g.emitVectorBinary(ir.InstV128Or, ValTypeV128, ValTypeV128)
		case OpV128Xor:
			g.emitVectorBinary(ir.InstV128Xor, ValTypeV128, ValTypeV128)
		case OpV128Bitselect:
			c := g.popType(ValTypeV128)
			v2 := g.popType(ValTypeV128)
			v1 := g.popType(ValTypeV128)
			dst := g.allocTmp(ValTypeV128)
			g.out = append(g.out, ir.Inst{
				Kind: ir.InstV128Bitselect,
				Dst:  dst,
				Args: []ir.Arg{g.toIrArg(v1), g.toIrArg(v2), g.toIrArg(c)},
			})
			g.st = append(g.st, operand{
				kind:  opReg,
				vType: ValTypeV128,
				reg:   dst.Value,
			})
		case OpV128AnyTrue:
			g.emitVectorUnary(ir.InstV128AnyTrue, ValTypeV128, ValTypeI32)

		case OpV128Load8Lane:
			if err := g.emitLoadLane(ir.InstV128Load8Lane, 0, 16, r); err != nil {
				return true, err
			}
		case OpV128Load16Lane:
			if err := g.emitLoadLane(ir.InstV128Load16Lane, 1, 8, r); err != nil {
				return true, err
			}
		case OpV128Load32Lane:
			if err := g.emitLoadLane(ir.InstV128Load32Lane, 2, 4, r); err != nil {
				return true, err
			}
		case OpV128Load64Lane:
			if err := g.emitLoadLane(ir.InstV128Load64Lane, 3, 2, r); err != nil {
				return true, err
			}
		case OpV128Store8Lane:
			if err := g.emitStoreLane(ir.InstV128Store8Lane, 0, 16, r); err != nil {
				return true, err
			}
		case OpV128Store16Lane:
			if err := g.emitStoreLane(ir.InstV128Store16Lane, 1, 8, r); err != nil {
				return true, err
			}
		case OpV128Store32Lane:
			if err := g.emitStoreLane(ir.InstV128Store32Lane, 2, 4, r); err != nil {
				return true, err
			}
		case OpV128Store64Lane:
			if err := g.emitStoreLane(ir.InstV128Store64Lane, 3, 2, r); err != nil {
				return true, err
			}
		case OpV128Load32Zero:
			if err := g.emitLoad(ir.InstV128Load32Zero, ValTypeV128, r); err != nil {
				return true, err
			}
		case OpV128Load64Zero:
			if err := g.emitLoad(ir.InstV128Load64Zero, ValTypeV128, r); err != nil {
				return true, err
			}

		// Integer 8x16
		case OpI8x16AllTrue:
			g.emitVectorUnary(ir.InstI8x16AllTrue, ValTypeV128, ValTypeI32)
		case OpI8x16Bitmask:
			g.emitVectorUnary(ir.InstI8x16Bitmask, ValTypeV128, ValTypeI32)
		case OpI8x16Shl:
			g.emitVectorShift(ir.InstI8x16Shl)
		case OpI8x16ShrS:
			g.emitVectorShift(ir.InstI8x16ShrS)
		case OpI8x16ShrU:
			g.emitVectorShift(ir.InstI8x16ShrU)
		case OpI8x16Add:
			g.emitVectorBinary(ir.InstI8x16Add, ValTypeV128, ValTypeV128)
		case OpI8x16AddSatS:
			g.emitVectorBinary(ir.InstI8x16AddSatS, ValTypeV128, ValTypeV128)
		case OpI8x16AddSatU:
			g.emitVectorBinary(ir.InstI8x16AddSatU, ValTypeV128, ValTypeV128)
		case OpI8x16Sub:
			g.emitVectorBinary(ir.InstI8x16Sub, ValTypeV128, ValTypeV128)
		case OpI8x16SubSatS:
			g.emitVectorBinary(ir.InstI8x16SubSatS, ValTypeV128, ValTypeV128)
		case OpI8x16SubSatU:
			g.emitVectorBinary(ir.InstI8x16SubSatU, ValTypeV128, ValTypeV128)
		case OpI8x16MinS:
			g.emitVectorBinary(ir.InstI8x16MinS, ValTypeV128, ValTypeV128)
		case OpI8x16MinU:
			g.emitVectorBinary(ir.InstI8x16MinU, ValTypeV128, ValTypeV128)
		case OpI8x16MaxS:
			g.emitVectorBinary(ir.InstI8x16MaxS, ValTypeV128, ValTypeV128)
		case OpI8x16MaxU:
			g.emitVectorBinary(ir.InstI8x16MaxU, ValTypeV128, ValTypeV128)
		case OpI8x16AvgrU:
			g.emitVectorBinary(ir.InstI8x16AvgrU, ValTypeV128, ValTypeV128)
		case OpI8x16Abs:
			g.emitVectorUnary(ir.InstI8x16Abs, ValTypeV128, ValTypeV128)
		case OpI8x16Neg:
			g.emitVectorUnary(ir.InstI8x16Neg, ValTypeV128, ValTypeV128)
		case OpI8x16Eq:
			g.emitVectorBinary(ir.InstI8x16Eq, ValTypeV128, ValTypeV128)
		case OpI8x16Ne:
			g.emitVectorBinary(ir.InstI8x16Ne, ValTypeV128, ValTypeV128)
		case OpI8x16LtS:
			g.emitVectorBinary(ir.InstI8x16LtS, ValTypeV128, ValTypeV128)
		case OpI8x16LtU:
			g.emitVectorBinary(ir.InstI8x16LtU, ValTypeV128, ValTypeV128)
		case OpI8x16GtS:
			g.emitVectorBinary(ir.InstI8x16GtS, ValTypeV128, ValTypeV128)
		case OpI8x16GtU:
			g.emitVectorBinary(ir.InstI8x16GtU, ValTypeV128, ValTypeV128)
		case OpI8x16LeS:
			g.emitVectorBinary(ir.InstI8x16LeS, ValTypeV128, ValTypeV128)
		case OpI8x16LeU:
			g.emitVectorBinary(ir.InstI8x16LeU, ValTypeV128, ValTypeV128)
		case OpI8x16GeS:
			g.emitVectorBinary(ir.InstI8x16GeS, ValTypeV128, ValTypeV128)
		case OpI8x16GeU:
			g.emitVectorBinary(ir.InstI8x16GeU, ValTypeV128, ValTypeV128)

		// Integer 16x8
		case OpI16x8AllTrue:
			g.emitVectorUnary(ir.InstI16x8AllTrue, ValTypeV128, ValTypeI32)
		case OpI16x8Bitmask:
			g.emitVectorUnary(ir.InstI16x8Bitmask, ValTypeV128, ValTypeI32)
		case OpI16x8Shl:
			g.emitVectorShift(ir.InstI16x8Shl)
		case OpI16x8ShrS:
			g.emitVectorShift(ir.InstI16x8ShrS)
		case OpI16x8ShrU:
			g.emitVectorShift(ir.InstI16x8ShrU)
		case OpI16x8Add:
			g.emitVectorBinary(ir.InstI16x8Add, ValTypeV128, ValTypeV128)
		case OpI16x8AddSatS:
			g.emitVectorBinary(ir.InstI16x8AddSatS, ValTypeV128, ValTypeV128)
		case OpI16x8AddSatU:
			g.emitVectorBinary(ir.InstI16x8AddSatU, ValTypeV128, ValTypeV128)
		case OpI16x8Sub:
			g.emitVectorBinary(ir.InstI16x8Sub, ValTypeV128, ValTypeV128)
		case OpI16x8SubSatS:
			g.emitVectorBinary(ir.InstI16x8SubSatS, ValTypeV128, ValTypeV128)
		case OpI16x8SubSatU:
			g.emitVectorBinary(ir.InstI16x8SubSatU, ValTypeV128, ValTypeV128)
		case OpI16x8Mul:
			g.emitVectorBinary(ir.InstI16x8Mul, ValTypeV128, ValTypeV128)
		case OpI16x8MinS:
			g.emitVectorBinary(ir.InstI16x8MinS, ValTypeV128, ValTypeV128)
		case OpI16x8MinU:
			g.emitVectorBinary(ir.InstI16x8MinU, ValTypeV128, ValTypeV128)
		case OpI16x8MaxS:
			g.emitVectorBinary(ir.InstI16x8MaxS, ValTypeV128, ValTypeV128)
		case OpI16x8MaxU:
			g.emitVectorBinary(ir.InstI16x8MaxU, ValTypeV128, ValTypeV128)
		case OpI16x8AvgrU:
			g.emitVectorBinary(ir.InstI16x8AvgrU, ValTypeV128, ValTypeV128)
		case OpI16x8Q15mulrSatS:
			g.emitVectorBinary(ir.InstI16x8Q15mulrSatS, ValTypeV128, ValTypeV128)
		case OpI16x8Abs:
			g.emitVectorUnary(ir.InstI16x8Abs, ValTypeV128, ValTypeV128)
		case OpI16x8Neg:
			g.emitVectorUnary(ir.InstI16x8Neg, ValTypeV128, ValTypeV128)
		case OpI16x8Eq:
			g.emitVectorBinary(ir.InstI16x8Eq, ValTypeV128, ValTypeV128)
		case OpI16x8Ne:
			g.emitVectorBinary(ir.InstI16x8Ne, ValTypeV128, ValTypeV128)
		case OpI16x8LtS:
			g.emitVectorBinary(ir.InstI16x8LtS, ValTypeV128, ValTypeV128)
		case OpI16x8LtU:
			g.emitVectorBinary(ir.InstI16x8LtU, ValTypeV128, ValTypeV128)
		case OpI16x8GtS:
			g.emitVectorBinary(ir.InstI16x8GtS, ValTypeV128, ValTypeV128)
		case OpI16x8GtU:
			g.emitVectorBinary(ir.InstI16x8GtU, ValTypeV128, ValTypeV128)
		case OpI16x8LeS:
			g.emitVectorBinary(ir.InstI16x8LeS, ValTypeV128, ValTypeV128)
		case OpI16x8LeU:
			g.emitVectorBinary(ir.InstI16x8LeU, ValTypeV128, ValTypeV128)
		case OpI16x8GeS:
			g.emitVectorBinary(ir.InstI16x8GeS, ValTypeV128, ValTypeV128)
		case OpI16x8GeU:
			g.emitVectorBinary(ir.InstI16x8GeU, ValTypeV128, ValTypeV128)

		// Integer 32x4
		case OpI32x4AllTrue:
			g.emitVectorUnary(ir.InstI32x4AllTrue, ValTypeV128, ValTypeI32)
		case OpI32x4Bitmask:
			g.emitVectorUnary(ir.InstI32x4Bitmask, ValTypeV128, ValTypeI32)
		case OpI32x4Shl:
			g.emitVectorShift(ir.InstI32x4Shl)
		case OpI32x4ShrS:
			g.emitVectorShift(ir.InstI32x4ShrS)
		case OpI32x4ShrU:
			g.emitVectorShift(ir.InstI32x4ShrU)
		case OpI32x4Add:
			g.emitVectorBinary(ir.InstI32x4Add, ValTypeV128, ValTypeV128)
		case OpI32x4Sub:
			g.emitVectorBinary(ir.InstI32x4Sub, ValTypeV128, ValTypeV128)
		case OpI32x4Mul:
			g.emitVectorBinary(ir.InstI32x4Mul, ValTypeV128, ValTypeV128)
		case OpI32x4MinS:
			g.emitVectorBinary(ir.InstI32x4MinS, ValTypeV128, ValTypeV128)
		case OpI32x4MinU:
			g.emitVectorBinary(ir.InstI32x4MinU, ValTypeV128, ValTypeV128)
		case OpI32x4MaxS:
			g.emitVectorBinary(ir.InstI32x4MaxS, ValTypeV128, ValTypeV128)
		case OpI32x4MaxU:
			g.emitVectorBinary(ir.InstI32x4MaxU, ValTypeV128, ValTypeV128)
		case OpI32x4DotI16x8S:
			g.emitVectorBinary(ir.InstI32x4DotI16x8S, ValTypeV128, ValTypeV128)
		case OpI32x4Abs:
			g.emitVectorUnary(ir.InstI32x4Abs, ValTypeV128, ValTypeV128)
		case OpI32x4Neg:
			g.emitVectorUnary(ir.InstI32x4Neg, ValTypeV128, ValTypeV128)
		case OpI32x4Eq:
			g.emitVectorBinary(ir.InstI32x4Eq, ValTypeV128, ValTypeV128)
		case OpI32x4Ne:
			g.emitVectorBinary(ir.InstI32x4Ne, ValTypeV128, ValTypeV128)
		case OpI32x4LtS:
			g.emitVectorBinary(ir.InstI32x4LtS, ValTypeV128, ValTypeV128)
		case OpI32x4LtU:
			g.emitVectorBinary(ir.InstI32x4LtU, ValTypeV128, ValTypeV128)
		case OpI32x4GtS:
			g.emitVectorBinary(ir.InstI32x4GtS, ValTypeV128, ValTypeV128)
		case OpI32x4GtU:
			g.emitVectorBinary(ir.InstI32x4GtU, ValTypeV128, ValTypeV128)
		case OpI32x4LeS:
			g.emitVectorBinary(ir.InstI32x4LeS, ValTypeV128, ValTypeV128)
		case OpI32x4LeU:
			g.emitVectorBinary(ir.InstI32x4LeU, ValTypeV128, ValTypeV128)
		case OpI32x4GeS:
			g.emitVectorBinary(ir.InstI32x4GeS, ValTypeV128, ValTypeV128)
		case OpI32x4GeU:
			g.emitVectorBinary(ir.InstI32x4GeU, ValTypeV128, ValTypeV128)

		// Integer 64x2
		case OpI64x2AllTrue:
			g.emitVectorUnary(ir.InstI64x2AllTrue, ValTypeV128, ValTypeI32)
		case OpI64x2Bitmask:
			g.emitVectorUnary(ir.InstI64x2Bitmask, ValTypeV128, ValTypeI32)
		case OpI64x2Shl:
			g.emitVectorShift(ir.InstI64x2Shl)
		case OpI64x2ShrS:
			g.emitVectorShift(ir.InstI64x2ShrS)
		case OpI64x2ShrU:
			g.emitVectorShift(ir.InstI64x2ShrU)
		case OpI64x2Add:
			g.emitVectorBinary(ir.InstI64x2Add, ValTypeV128, ValTypeV128)
		case OpI64x2Sub:
			g.emitVectorBinary(ir.InstI64x2Sub, ValTypeV128, ValTypeV128)
		case OpI64x2Mul:
			g.emitVectorBinary(ir.InstI64x2Mul, ValTypeV128, ValTypeV128)
		case OpI64x2Abs:
			g.emitVectorUnary(ir.InstI64x2Abs, ValTypeV128, ValTypeV128)
		case OpI64x2Neg:
			g.emitVectorUnary(ir.InstI64x2Neg, ValTypeV128, ValTypeV128)
		case OpI64x2Eq:
			g.emitVectorBinary(ir.InstI64x2Eq, ValTypeV128, ValTypeV128)
		case OpI64x2Ne:
			g.emitVectorBinary(ir.InstI64x2Ne, ValTypeV128, ValTypeV128)
		case OpI64x2LtS:
			g.emitVectorBinary(ir.InstI64x2LtS, ValTypeV128, ValTypeV128)
		case OpI64x2GtS:
			g.emitVectorBinary(ir.InstI64x2GtS, ValTypeV128, ValTypeV128)
		case OpI64x2LeS:
			g.emitVectorBinary(ir.InstI64x2LeS, ValTypeV128, ValTypeV128)
		case OpI64x2GeS:
			g.emitVectorBinary(ir.InstI64x2GeS, ValTypeV128, ValTypeV128)

		// Shuffles & Swizzles
		case OpI8x16Shuffle:
			var lanes [16]byte
			if _, err := io.ReadFull(r, lanes[:]); err != nil {
				return true, fmt.Errorf("failed to read i8x16.shuffle bytes: %w", err)
			}
			for _, l := range lanes {
				if l >= 32 {
					return true, fmt.Errorf("invalid lane index %d", l)
				}
			}
			cArg := g.allocVector(lanes)
			v2 := g.popType(ValTypeV128)
			v1 := g.popType(ValTypeV128)
			dst := g.allocTmp(ValTypeV128)
			g.out = append(g.out, ir.Inst{
				Kind: ir.InstI8x16Shuffle,
				Dst:  dst,
				Args: []ir.Arg{g.toIrArg(v1), g.toIrArg(v2), cArg},
			})
			g.st = append(g.st, operand{
				kind:  opReg,
				vType: ValTypeV128,
				reg:   dst.Value,
			})
		case OpI8x16Swizzle:
			g.emitVectorBinary(ir.InstI8x16Swizzle, ValTypeV128, ValTypeV128)

		// Conversions, Narrowing & Widening
		case OpI8x16NarrowI16x8S:
			g.emitVectorBinary(ir.InstI8x16NarrowI16x8S, ValTypeV128, ValTypeV128)
		case OpI8x16NarrowI16x8U:
			g.emitVectorBinary(ir.InstI8x16NarrowI16x8U, ValTypeV128, ValTypeV128)
		case OpI16x8NarrowI32x4S:
			g.emitVectorBinary(ir.InstI16x8NarrowI32x4S, ValTypeV128, ValTypeV128)
		case OpI16x8NarrowI32x4U:
			g.emitVectorBinary(ir.InstI16x8NarrowI32x4U, ValTypeV128, ValTypeV128)

		case OpI16x8ExtendLowI8x16S:
			g.emitVectorUnary(ir.InstI16x8ExtendLowI8x16S, ValTypeV128, ValTypeV128)
		case OpI16x8ExtendHighI8x16S:
			g.emitVectorUnary(ir.InstI16x8ExtendHighI8x16S, ValTypeV128, ValTypeV128)
		case OpI16x8ExtendLowI8x16U:
			g.emitVectorUnary(ir.InstI16x8ExtendLowI8x16U, ValTypeV128, ValTypeV128)
		case OpI16x8ExtendHighI8x16U:
			g.emitVectorUnary(ir.InstI16x8ExtendHighI8x16U, ValTypeV128, ValTypeV128)

		case OpI32x4ExtendLowI16x8S:
			g.emitVectorUnary(ir.InstI32x4ExtendLowI16x8S, ValTypeV128, ValTypeV128)
		case OpI32x4ExtendHighI16x8S:
			g.emitVectorUnary(ir.InstI32x4ExtendHighI16x8S, ValTypeV128, ValTypeV128)
		case OpI32x4ExtendLowI16x8U:
			g.emitVectorUnary(ir.InstI32x4ExtendLowI16x8U, ValTypeV128, ValTypeV128)
		case OpI32x4ExtendHighI16x8U:
			g.emitVectorUnary(ir.InstI32x4ExtendHighI16x8U, ValTypeV128, ValTypeV128)

		case OpI64x2ExtendLowI32x4S:
			g.emitVectorUnary(ir.InstI64x2ExtendLowI32x4S, ValTypeV128, ValTypeV128)
		case OpI64x2ExtendHighI32x4S:
			g.emitVectorUnary(ir.InstI64x2ExtendHighI32x4S, ValTypeV128, ValTypeV128)
		case OpI64x2ExtendLowI32x4U:
			g.emitVectorUnary(ir.InstI64x2ExtendLowI32x4U, ValTypeV128, ValTypeV128)
		case OpI64x2ExtendHighI32x4U:
			g.emitVectorUnary(ir.InstI64x2ExtendHighI32x4U, ValTypeV128, ValTypeV128)

		case OpI16x8ExtaddPairwiseI8x16S:
			g.emitVectorUnary(ir.InstI16x8ExtaddPairwiseI8x16S, ValTypeV128, ValTypeV128)
		case OpI16x8ExtaddPairwiseI8x16U:
			g.emitVectorUnary(ir.InstI16x8ExtaddPairwiseI8x16U, ValTypeV128, ValTypeV128)
		case OpI32x4ExtaddPairwiseI16x8S:
			g.emitVectorUnary(ir.InstI32x4ExtaddPairwiseI16x8S, ValTypeV128, ValTypeV128)
		case OpI32x4ExtaddPairwiseI16x8U:
			g.emitVectorUnary(ir.InstI32x4ExtaddPairwiseI16x8U, ValTypeV128, ValTypeV128)

		case OpI16x8ExtmulLowI8x16S:
			g.emitVectorBinary(ir.InstI16x8ExtmulLowI8x16S, ValTypeV128, ValTypeV128)
		case OpI16x8ExtmulHighI8x16S:
			g.emitVectorBinary(ir.InstI16x8ExtmulHighI8x16S, ValTypeV128, ValTypeV128)
		case OpI16x8ExtmulLowI8x16U:
			g.emitVectorBinary(ir.InstI16x8ExtmulLowI8x16U, ValTypeV128, ValTypeV128)
		case OpI16x8ExtmulHighI8x16U:
			g.emitVectorBinary(ir.InstI16x8ExtmulHighI8x16U, ValTypeV128, ValTypeV128)

		case OpI32x4ExtmulLowI16x8S:
			g.emitVectorBinary(ir.InstI32x4ExtmulLowI16x8S, ValTypeV128, ValTypeV128)
		case OpI32x4ExtmulHighI16x8S:
			g.emitVectorBinary(ir.InstI32x4ExtmulHighI16x8S, ValTypeV128, ValTypeV128)
		case OpI32x4ExtmulLowI16x8U:
			g.emitVectorBinary(ir.InstI32x4ExtmulLowI16x8U, ValTypeV128, ValTypeV128)
		case OpI32x4ExtmulHighI16x8U:
			g.emitVectorBinary(ir.InstI32x4ExtmulHighI16x8U, ValTypeV128, ValTypeV128)

		case OpI64x2ExtmulLowI32x4S:
			g.emitVectorBinary(ir.InstI64x2ExtmulLowI32x4S, ValTypeV128, ValTypeV128)
		case OpI64x2ExtmulHighI32x4S:
			g.emitVectorBinary(ir.InstI64x2ExtmulHighI32x4S, ValTypeV128, ValTypeV128)
		case OpI64x2ExtmulLowI32x4U:
			g.emitVectorBinary(ir.InstI64x2ExtmulLowI32x4U, ValTypeV128, ValTypeV128)
		case OpI64x2ExtmulHighI32x4U:
			g.emitVectorBinary(ir.InstI64x2ExtmulHighI32x4U, ValTypeV128, ValTypeV128)

		case OpI8x16Popcnt:
			g.emitVectorUnary(ir.InstI8x16Popcnt, ValTypeV128, ValTypeV128)

		// Float 32x4
		case OpF32x4Abs:
			g.emitVectorUnary(ir.InstF32x4Abs, ValTypeV128, ValTypeV128)
		case OpF32x4Neg:
			g.emitVectorUnary(ir.InstF32x4Neg, ValTypeV128, ValTypeV128)
		case OpF32x4Sqrt:
			g.emitVectorUnary(ir.InstF32x4Sqrt, ValTypeV128, ValTypeV128)
		case OpF32x4Ceil:
			g.emitVectorUnary(ir.InstF32x4Ceil, ValTypeV128, ValTypeV128)
		case OpF32x4Floor:
			g.emitVectorUnary(ir.InstF32x4Floor, ValTypeV128, ValTypeV128)
		case OpF32x4Trunc:
			g.emitVectorUnary(ir.InstF32x4Trunc, ValTypeV128, ValTypeV128)
		case OpF32x4Nearest:
			g.emitVectorUnary(ir.InstF32x4Nearest, ValTypeV128, ValTypeV128)
		case OpF32x4Add:
			g.emitVectorBinary(ir.InstF32x4Add, ValTypeV128, ValTypeV128)
		case OpF32x4Sub:
			g.emitVectorBinary(ir.InstF32x4Sub, ValTypeV128, ValTypeV128)
		case OpF32x4Mul:
			g.emitVectorBinary(ir.InstF32x4Mul, ValTypeV128, ValTypeV128)
		case OpF32x4Div:
			g.emitVectorBinary(ir.InstF32x4Div, ValTypeV128, ValTypeV128)
		case OpF32x4Min:
			g.emitVectorBinary(ir.InstF32x4Min, ValTypeV128, ValTypeV128)
		case OpF32x4Max:
			g.emitVectorBinary(ir.InstF32x4Max, ValTypeV128, ValTypeV128)
		case OpF32x4PMin:
			g.emitVectorBinary(ir.InstF32x4PMin, ValTypeV128, ValTypeV128)
		case OpF32x4PMax:
			g.emitVectorBinary(ir.InstF32x4PMax, ValTypeV128, ValTypeV128)

		case OpF32x4Eq:
			g.emitVectorBinary(ir.InstF32x4Eq, ValTypeV128, ValTypeV128)
		case OpF32x4Ne:
			g.emitVectorBinary(ir.InstF32x4Ne, ValTypeV128, ValTypeV128)
		case OpF32x4Lt:
			g.emitVectorBinary(ir.InstF32x4Lt, ValTypeV128, ValTypeV128)
		case OpF32x4Gt:
			g.emitVectorBinary(ir.InstF32x4Gt, ValTypeV128, ValTypeV128)
		case OpF32x4Le:
			g.emitVectorBinary(ir.InstF32x4Le, ValTypeV128, ValTypeV128)
		case OpF32x4Ge:
			g.emitVectorBinary(ir.InstF32x4Ge, ValTypeV128, ValTypeV128)

		// Float 64x2
		case OpF64x2Abs:
			g.emitVectorUnary(ir.InstF64x2Abs, ValTypeV128, ValTypeV128)
		case OpF64x2Neg:
			g.emitVectorUnary(ir.InstF64x2Neg, ValTypeV128, ValTypeV128)
		case OpF64x2Sqrt:
			g.emitVectorUnary(ir.InstF64x2Sqrt, ValTypeV128, ValTypeV128)
		case OpF64x2Ceil:
			g.emitVectorUnary(ir.InstF64x2Ceil, ValTypeV128, ValTypeV128)
		case OpF64x2Floor:
			g.emitVectorUnary(ir.InstF64x2Floor, ValTypeV128, ValTypeV128)
		case OpF64x2Trunc:
			g.emitVectorUnary(ir.InstF64x2Trunc, ValTypeV128, ValTypeV128)
		case OpF64x2Nearest:
			g.emitVectorUnary(ir.InstF64x2Nearest, ValTypeV128, ValTypeV128)
		case OpF64x2Add:
			g.emitVectorBinary(ir.InstF64x2Add, ValTypeV128, ValTypeV128)
		case OpF64x2Sub:
			g.emitVectorBinary(ir.InstF64x2Sub, ValTypeV128, ValTypeV128)
		case OpF64x2Mul:
			g.emitVectorBinary(ir.InstF64x2Mul, ValTypeV128, ValTypeV128)
		case OpF64x2Div:
			g.emitVectorBinary(ir.InstF64x2Div, ValTypeV128, ValTypeV128)
		case OpF64x2Min:
			g.emitVectorBinary(ir.InstF64x2Min, ValTypeV128, ValTypeV128)
		case OpF64x2Max:
			g.emitVectorBinary(ir.InstF64x2Max, ValTypeV128, ValTypeV128)
		case OpF64x2PMin:
			g.emitVectorBinary(ir.InstF64x2PMin, ValTypeV128, ValTypeV128)
		case OpF64x2PMax:
			g.emitVectorBinary(ir.InstF64x2PMax, ValTypeV128, ValTypeV128)

		case OpF64x2Eq:
			g.emitVectorBinary(ir.InstF64x2Eq, ValTypeV128, ValTypeV128)
		case OpF64x2Ne:
			g.emitVectorBinary(ir.InstF64x2Ne, ValTypeV128, ValTypeV128)
		case OpF64x2Lt:
			g.emitVectorBinary(ir.InstF64x2Lt, ValTypeV128, ValTypeV128)
		case OpF64x2Gt:
			g.emitVectorBinary(ir.InstF64x2Gt, ValTypeV128, ValTypeV128)
		case OpF64x2Le:
			g.emitVectorBinary(ir.InstF64x2Le, ValTypeV128, ValTypeV128)
		case OpF64x2Ge:
			g.emitVectorBinary(ir.InstF64x2Ge, ValTypeV128, ValTypeV128)

		// Float <-> Int Conversions & Demote / Promote
		case OpF32x4DemoteF64x2Zero:
			g.emitVectorUnary(ir.InstF32x4DemoteF64x2Zero, ValTypeV128, ValTypeV128)
		case OpF64x2PromoteLowF32x4Zero:
			g.emitVectorUnary(ir.InstF64x2PromoteLowF32x4Zero, ValTypeV128, ValTypeV128)

		case OpI32x4TruncSatF32x4S:
			g.emitVectorUnary(ir.InstI32x4TruncSatF32x4S, ValTypeV128, ValTypeV128)
		case OpI32x4TruncSatF32x4U:
			g.emitVectorUnary(ir.InstI32x4TruncSatF32x4U, ValTypeV128, ValTypeV128)
		case OpF32x4ConvertI32x4S:
			g.emitVectorUnary(ir.InstF32x4ConvertI32x4S, ValTypeV128, ValTypeV128)
		case OpF32x4ConvertI32x4U:
			g.emitVectorUnary(ir.InstF32x4ConvertI32x4U, ValTypeV128, ValTypeV128)

		case OpI32x4TruncSatF64x2SZero:
			g.emitVectorUnary(ir.InstI32x4TruncSatF64x2SZero, ValTypeV128, ValTypeV128)
		case OpI32x4TruncSatF64x2UZero:
			g.emitVectorUnary(ir.InstI32x4TruncSatF64x2UZero, ValTypeV128, ValTypeV128)
		case OpF64x2ConvertLowI32x4S:
			g.emitVectorUnary(ir.InstF64x2ConvertLowI32x4S, ValTypeV128, ValTypeV128)
		case OpF64x2ConvertLowI32x4U:
			g.emitVectorUnary(ir.InstF64x2ConvertLowI32x4U, ValTypeV128, ValTypeV128)

		default:
			return true, fmt.Errorf("unimplemented wasm 0xfd sub-opcode: 0x%02x", subOp)
		}

	default:
		return false, nil
	}
	return true, nil
}

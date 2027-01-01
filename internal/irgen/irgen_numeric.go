package irgen

import (
	"bytes"
	"encoding/binary"
	"github.com/hxkhan/max/internal/ir"
	"io"

	. "github.com/hxkhan/max/internal/wasm"
)

// genNumeric lowers the numeric instructions: constants, integer and float arithmetic,
// comparisons and conversions.
// It reports whether op belongs to this group.
func (g *funcGen) genNumeric(op Opcode, r *bytes.Reader) (bool, error) {
	switch op {
	case OpI32Const:
		v, err := ReadVarInt32(r)
		if err != nil {
			return true, err
		}
		g.st = append(g.st, operand{
			kind:  opConst,
			vType: ValTypeI32,
			val:   int64(v),
		})

	case OpI64Const:
		v, err := ReadVarInt64(r)
		if err != nil {
			return true, err
		}
		g.st = append(g.st, operand{
			kind:  opConst,
			vType: ValTypeI64,
			val:   v,
		})

	case OpF32Const:
		var buf [4]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return true, err
		}
		bits := binary.LittleEndian.Uint32(buf[:])
		g.st = append(g.st, operand{
			kind:  opConst,
			vType: ValTypeF32,
			val:   int64(bits),
		})

	case OpF64Const:
		var buf [8]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return true, err
		}
		bits := binary.LittleEndian.Uint64(buf[:])
		g.st = append(g.st, operand{
			kind:  opConst,
			vType: ValTypeF64,
			val:   int64(bits),
		})

	case OpI32Add, OpI64Add:
		g.emitBinary(ir.InstI32Add, ir.InstI64Add, op == OpI64Add)

	case OpI32Sub, OpI64Sub:
		g.emitBinary(ir.InstI32Sub, ir.InstI64Sub, op == OpI64Sub)

	case OpI32Mul, OpI64Mul:
		g.emitBinary(ir.InstI32Mul, ir.InstI64Mul, op == OpI64Mul)

	case OpI32DivS, OpI64DivS:
		g.emitBinary(ir.InstI32DivS, ir.InstI64DivS, op == OpI64DivS)

	case OpI32DivU, OpI64DivU:
		g.emitBinary(ir.InstI32DivU, ir.InstI64DivU, op == OpI64DivU)

	case OpI32RemS, OpI64RemS:
		g.emitBinary(ir.InstI32RemS, ir.InstI64RemS, op == OpI64RemS)

	case OpI32RemU, OpI64RemU:
		g.emitBinary(ir.InstI32RemU, ir.InstI64RemU, op == OpI64RemU)

	case OpI32And, OpI64And:
		g.emitBinary(ir.InstI32And, ir.InstI64And, op == OpI64And)

	case OpI32Or, OpI64Or:
		g.emitBinary(ir.InstI32Or, ir.InstI64Or, op == OpI64Or)

	case OpI32Xor, OpI64Xor:
		g.emitBinary(ir.InstI32Xor, ir.InstI64Xor, op == OpI64Xor)

	case OpI32Shl, OpI64Shl:
		g.emitBinary(ir.InstI32Shl, ir.InstI64Shl, op == OpI64Shl)

	case OpI32ShrS, OpI64ShrS:
		g.emitBinary(ir.InstI32ShrS, ir.InstI64ShrS, op == OpI64ShrS)

	case OpI32ShrU, OpI64ShrU:
		g.emitBinary(ir.InstI32ShrU, ir.InstI64ShrU, op == OpI64ShrU)

	case OpI32Rotl, OpI64Rotl:
		g.emitBinary(ir.InstI32Rotl, ir.InstI64Rotl, op == OpI64Rotl)

	case OpI32Rotr, OpI64Rotr:
		g.emitBinary(ir.InstI32Rotr, ir.InstI64Rotr, op == OpI64Rotr)

	case OpI32Clz:
		g.emitUnary(ir.InstI32Clz, ValTypeI32, ValTypeI32)
	case OpI32Ctz:
		g.emitUnary(ir.InstI32Ctz, ValTypeI32, ValTypeI32)
	case OpI32Popcnt:
		g.emitUnary(ir.InstI32Popcnt, ValTypeI32, ValTypeI32)

	case OpI64Clz:
		g.emitUnary(ir.InstI64Clz, ValTypeI64, ValTypeI64)
	case OpI64Ctz:
		g.emitUnary(ir.InstI64Ctz, ValTypeI64, ValTypeI64)
	case OpI64Popcnt:
		g.emitUnary(ir.InstI64Popcnt, ValTypeI64, ValTypeI64)

	case OpI32WrapI64:
		g.emitUnary(ir.InstI32WrapI64, ValTypeI64, ValTypeI32)

	case OpI64ExtendI32S:
		g.emitUnary(ir.InstI64ExtendI32S, ValTypeI32, ValTypeI64)

	case OpI64ExtendI32U:
		g.emitUnary(ir.InstI64ExtendI32U, ValTypeI32, ValTypeI64)

	case OpI32Extend8S:
		g.emitUnary(ir.InstI32Extend8S, ValTypeI32, ValTypeI32)
	case OpI32Extend16S:
		g.emitUnary(ir.InstI32Extend16S, ValTypeI32, ValTypeI32)
	case OpI64Extend8S:
		g.emitUnary(ir.InstI64Extend8S, ValTypeI64, ValTypeI64)
	case OpI64Extend16S:
		g.emitUnary(ir.InstI64Extend16S, ValTypeI64, ValTypeI64)
	case OpI64Extend32S:
		g.emitUnary(ir.InstI64Extend32S, ValTypeI64, ValTypeI64)

	case OpI32Eqz, OpI64Eqz:
		expected := ValTypeI32
		if op == OpI64Eqz {
			expected = ValTypeI64
		}
		aOp := g.popType(expected)
		cmpA := g.toIrArg(aOp)
		dst := g.allocTmp(ValTypeI32)
		g.st = append(g.st, operand{
			kind:    opCmp,
			reg:     dst.Value,
			cmp:     cmpEq,
			cmpIs64: op == OpI64Eqz,
			cmpA:    cmpA,
			cmpB:    ir.Arg{Kind: ir.ArgIntConst, Value: 0},
			vType:   ValTypeI32,
		})

	case OpI32Eq, OpI64Eq:
		g.emitIntCmp(cmpEq, op == OpI64Eq)

	case OpI32Ne, OpI64Ne:
		g.emitIntCmp(cmpNe, op == OpI64Ne)

	case OpI32LtS, OpI64LtS:
		g.emitIntCmp(cmpLtS, op == OpI64LtS)

	case OpI32LtU, OpI64LtU:
		g.emitIntCmp(cmpLtU, op == OpI64LtU)

	case OpI32GtS, OpI64GtS:
		g.emitIntCmp(cmpGtS, op == OpI64GtS)

	case OpI32GtU, OpI64GtU:
		g.emitIntCmp(cmpGtU, op == OpI64GtU)

	case OpI32LeS, OpI64LeS:
		g.emitIntCmp(cmpLeS, op == OpI64LeS)

	case OpI32LeU, OpI64LeU:
		g.emitIntCmp(cmpLeU, op == OpI64LeU)

	case OpI32GeS, OpI64GeS:
		g.emitIntCmp(cmpGeS, op == OpI64GeS)

	case OpI32GeU, OpI64GeU:
		g.emitIntCmp(cmpGeU, op == OpI64GeU)

	case OpF32Eq:
		g.emitFloatCmp(ir.InstF32Eq, ValTypeF32)
	case OpF32Ne:
		g.emitFloatCmp(ir.InstF32Ne, ValTypeF32)
	case OpF32Lt:
		g.emitFloatCmp(ir.InstF32Lt, ValTypeF32)
	case OpF32Gt:
		g.emitFloatCmp(ir.InstF32Gt, ValTypeF32)
	case OpF32Le:
		g.emitFloatCmp(ir.InstF32Le, ValTypeF32)
	case OpF32Ge:
		g.emitFloatCmp(ir.InstF32Ge, ValTypeF32)

	case OpF64Eq:
		g.emitFloatCmp(ir.InstF64Eq, ValTypeF64)
	case OpF64Ne:
		g.emitFloatCmp(ir.InstF64Ne, ValTypeF64)
	case OpF64Lt:
		g.emitFloatCmp(ir.InstF64Lt, ValTypeF64)
	case OpF64Gt:
		g.emitFloatCmp(ir.InstF64Gt, ValTypeF64)
	case OpF64Le:
		g.emitFloatCmp(ir.InstF64Le, ValTypeF64)
	case OpF64Ge:
		g.emitFloatCmp(ir.InstF64Ge, ValTypeF64)

	case OpF32Abs:
		g.emitFloatUnary(ir.InstF32Abs, ValTypeF32)
	case OpF32Neg:
		g.emitFloatUnary(ir.InstF32Neg, ValTypeF32)
	case OpF32Ceil:
		g.emitFloatUnary(ir.InstF32Ceil, ValTypeF32)
	case OpF32Floor:
		g.emitFloatUnary(ir.InstF32Floor, ValTypeF32)
	case OpF32Trunc:
		g.emitFloatUnary(ir.InstF32Trunc, ValTypeF32)
	case OpF32Nearest:
		g.emitFloatUnary(ir.InstF32Nearest, ValTypeF32)
	case OpF32Sqrt:
		g.emitFloatUnary(ir.InstF32Sqrt, ValTypeF32)

	case OpF32Add:
		g.emitFloatBinary(ir.InstF32Add, ValTypeF32)
	case OpF32Sub:
		g.emitFloatBinary(ir.InstF32Sub, ValTypeF32)
	case OpF32Mul:
		g.emitFloatBinary(ir.InstF32Mul, ValTypeF32)
	case OpF32Div:
		g.emitFloatBinary(ir.InstF32Div, ValTypeF32)
	case OpF32Min:
		g.emitFloatBinary(ir.InstF32Min, ValTypeF32)
	case OpF32Max:
		g.emitFloatBinary(ir.InstF32Max, ValTypeF32)
	case OpF32Copysign:
		g.emitFloatBinary(ir.InstF32Copysign, ValTypeF32)

	case OpF64Abs:
		g.emitFloatUnary(ir.InstF64Abs, ValTypeF64)
	case OpF64Neg:
		g.emitFloatUnary(ir.InstF64Neg, ValTypeF64)
	case OpF64Ceil:
		g.emitFloatUnary(ir.InstF64Ceil, ValTypeF64)
	case OpF64Floor:
		g.emitFloatUnary(ir.InstF64Floor, ValTypeF64)
	case OpF64Trunc:
		g.emitFloatUnary(ir.InstF64Trunc, ValTypeF64)
	case OpF64Nearest:
		g.emitFloatUnary(ir.InstF64Nearest, ValTypeF64)
	case OpF64Sqrt:
		g.emitFloatUnary(ir.InstF64Sqrt, ValTypeF64)

	case OpF64Add:
		g.emitFloatBinary(ir.InstF64Add, ValTypeF64)
	case OpF64Sub:
		g.emitFloatBinary(ir.InstF64Sub, ValTypeF64)
	case OpF64Mul:
		g.emitFloatBinary(ir.InstF64Mul, ValTypeF64)
	case OpF64Div:
		g.emitFloatBinary(ir.InstF64Div, ValTypeF64)
	case OpF64Min:
		g.emitFloatBinary(ir.InstF64Min, ValTypeF64)
	case OpF64Max:
		g.emitFloatBinary(ir.InstF64Max, ValTypeF64)
	case OpF64Copysign:
		g.emitFloatBinary(ir.InstF64Copysign, ValTypeF64)

	case OpI32TruncF32S:
		g.emitConversion(ir.InstI32TruncF32S, ValTypeF32, ValTypeI32)
	case OpI32TruncF32U:
		g.emitConversion(ir.InstI32TruncF32U, ValTypeF32, ValTypeI32)
	case OpI32TruncF64S:
		g.emitConversion(ir.InstI32TruncF64S, ValTypeF64, ValTypeI32)
	case OpI32TruncF64U:
		g.emitConversion(ir.InstI32TruncF64U, ValTypeF64, ValTypeI32)
	case OpI64TruncF32S:
		g.emitConversion(ir.InstI64TruncF32S, ValTypeF32, ValTypeI64)
	case OpI64TruncF32U:
		g.emitConversion(ir.InstI64TruncF32U, ValTypeF32, ValTypeI64)
	case OpI64TruncF64S:
		g.emitConversion(ir.InstI64TruncF64S, ValTypeF64, ValTypeI64)
	case OpI64TruncF64U:
		g.emitConversion(ir.InstI64TruncF64U, ValTypeF64, ValTypeI64)
	case OpF32ConvertI32S:
		g.emitConversion(ir.InstF32ConvertI32S, ValTypeI32, ValTypeF32)
	case OpF32ConvertI32U:
		g.emitConversion(ir.InstF32ConvertI32U, ValTypeI32, ValTypeF32)
	case OpF32ConvertI64S:
		g.emitConversion(ir.InstF32ConvertI64S, ValTypeI64, ValTypeF32)
	case OpF32ConvertI64U:
		g.emitConversion(ir.InstF32ConvertI64U, ValTypeI64, ValTypeF32)
	case OpF32DemoteF64:
		g.emitConversion(ir.InstF32DemoteF64, ValTypeF64, ValTypeF32)
	case OpF64ConvertI32S:
		g.emitConversion(ir.InstF64ConvertI32S, ValTypeI32, ValTypeF64)
	case OpF64ConvertI32U:
		g.emitConversion(ir.InstF64ConvertI32U, ValTypeI32, ValTypeF64)
	case OpF64ConvertI64S:
		g.emitConversion(ir.InstF64ConvertI64S, ValTypeI64, ValTypeF64)
	case OpF64ConvertI64U:
		g.emitConversion(ir.InstF64ConvertI64U, ValTypeI64, ValTypeF64)
	case OpF64PromoteF32:
		g.emitConversion(ir.InstF64PromoteF32, ValTypeF32, ValTypeF64)
	case OpI32ReinterpretF32:
		g.emitConversion(ir.InstI32ReinterpretF32, ValTypeF32, ValTypeI32)
	case OpI64ReinterpretF64:
		g.emitConversion(ir.InstI64ReinterpretF64, ValTypeF64, ValTypeI64)
	case OpF32ReinterpretI32:
		g.emitConversion(ir.InstF32ReinterpretI32, ValTypeI32, ValTypeF32)
	case OpF64ReinterpretI64:
		g.emitConversion(ir.InstF64ReinterpretI64, ValTypeI64, ValTypeF64)

	default:
		return false, nil
	}
	return true, nil
}

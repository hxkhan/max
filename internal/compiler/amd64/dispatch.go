package amd64

import (
	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/ir"
)

func (b *Backend) assembleInst(instIdx int, inst ir.Inst, currentRax int32) {
	a := b.asm

	var a1, a2 ir.Arg
	dst := inst.Dst
	if len(inst.Args) > 0 {
		a1 = inst.Args[0]
	}
	if len(inst.Args) > 1 {
		a2 = inst.Args[1]
	}

	// Conditional jumps and Sets carry their comparison: emit it, then the jcc/setcc below
	// consumes the flags. Nothing else may run in between.
	if inst.Kind.IsCondJump() || inst.Kind.IsSet() {
		x, y, is64 := inst.CmpOperands()
		b.assembleIntCmp(is64, x, y)
	}

	switch inst.Kind {
	// Jumps & Branches
	case ir.InstJumpGtEq:
		a.Jge(a1.Value)
	case ir.InstJumpGt:
		a.Jgt(a1.Value)
	case ir.InstJumpLtEq:
		a.Jle(a1.Value)
	case ir.InstJumpLt:
		a.Jlt(a1.Value)
	case ir.InstJumpEqual:
		a.Je(a1.Value)
	case ir.InstJumpNotEqual:
		a.Jne(a1.Value)
	case ir.InstJumpAbove:
		a.Ja(a1.Value)
	case ir.InstJumpAboveEq:
		a.Jae(a1.Value)
	case ir.InstJumpBelow:
		a.Jb(a1.Value)
	case ir.InstJumpBelowEq:
		a.Jbe(a1.Value)
	case ir.InstJump:
		a.Jmp(a1.Value)
	case ir.InstJumpTable:
		b.assembleJumpTable(inst)

	// Setcc
	case ir.InstSetEq:
		a.SeteReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetNe:
		a.SetneReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetLtS:
		a.SetlReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetGtS:
		a.SetgReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetLeS:
		a.SetleReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetGeS:
		a.SetgeReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetLtU:
		a.SetbReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetGtU:
		a.SetaReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetLeU:
		a.SetbeReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)
	case ir.InstSetGeU:
		a.SetaeReg(amd64.RAX)
		a.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, dst)
		b.setRaxReg(int32(dst.Value), false)

	// Returns - route to unified epilogue label
	case ir.InstI32Ret:
		if a1.Kind != ir.ArgReg || currentRax != int32(a1.Value) {
			b.loadReg32(a1, amd64.RAX)
		}
		b.jumpToEpilogue(instIdx)
	case ir.InstI64Ret:
		if a1.Kind != ir.ArgReg || currentRax != int32(a1.Value) {
			b.loadReg64(a1, amd64.RAX)
		}
		b.jumpToEpilogue(instIdx)
	case ir.InstF32Ret:
		b.loadReg32(a1, amd64.RAX)
		a.MovdRegXmm(amd64.RAX, amd64.XMM0)
		b.jumpToEpilogue(instIdx)
	case ir.InstF64Ret:
		b.loadReg64(a1, amd64.RAX)
		a.MovqRegXmm(amd64.RAX, amd64.XMM0)
		b.jumpToEpilogue(instIdx)
	case ir.InstV128Ret:
		b.loadVector(a1, amd64.XMM0)
		b.asm.MovqXmmReg(amd64.XMM0, amd64.RAX)
		b.jumpToEpilogue(instIdx)
	case ir.InstRet:
		b.jumpToEpilogue(instIdx)

	// Traps
	case ir.InstUnreachable:
		a.Jmp(b.getTrapLabel(abi.TrapCodeUnreachable))
		return

	// Calls
	case ir.InstCallStatic:
		b.assembleCallStatic(instIdx, inst)
	case ir.InstCallIndirect:
		b.assembleCallIndirect(instIdx, inst)
	case ir.InstCallHost:
		b.assembleCallHost(instIdx, inst)
	case ir.InstCallResult:
		b.assembleCallResult(inst)
	case ir.InstResultStore:
		b.assembleResultStore(inst)

	// Memory Load
	case ir.InstI32Load, ir.InstI64Load,
		ir.InstI32Load8S, ir.InstI32Load8U,
		ir.InstI32Load16S, ir.InstI32Load16U,
		ir.InstI64Load8S, ir.InstI64Load8U,
		ir.InstI64Load16S, ir.InstI64Load16U,
		ir.InstI64Load32S, ir.InstI64Load32U,
		ir.InstF32Load, ir.InstF64Load:
		b.assembleMemoryLoad(inst)

	// Memory Store
	case ir.InstI32Store, ir.InstI64Store,
		ir.InstI32Store8, ir.InstI32Store16,
		ir.InstI64Store8, ir.InstI64Store16, ir.InstI64Store32,
		ir.InstF32Store, ir.InstF64Store:
		b.assembleMemoryStore(inst)

	// Memory Control & Bulk
	case ir.InstMemorySize, ir.InstMemoryGrow:
		b.assembleMemoryControl(instIdx, inst)
	case ir.InstTableOp:
		b.assembleTableOp(instIdx, inst)
	case ir.InstMemoryCopy, ir.InstMemoryFill, ir.InstMemoryInit, ir.InstDataDrop:
		b.assembleMemoryBulk(instIdx, inst)

	// Globals
	case ir.InstGlobalGet32, ir.InstGlobalGet64, ir.InstGlobalGet128,
		ir.InstGlobalSet32, ir.InstGlobalSet64, ir.InstGlobalSet128:
		b.assembleGlobal(inst)

	// Floating-point Binary & Unary & Cmp & Conv
	case ir.InstF32Add, ir.InstF32Sub, ir.InstF32Mul, ir.InstF32Div,
		ir.InstF64Add, ir.InstF64Sub, ir.InstF64Mul, ir.InstF64Div,
		ir.InstF32Min, ir.InstF64Min, ir.InstF32Max, ir.InstF64Max,
		ir.InstF32Copysign, ir.InstF64Copysign:
		b.assembleFloatBinary(inst)

	case ir.InstF32Sqrt, ir.InstF64Sqrt,
		ir.InstF32Neg, ir.InstF64Neg, ir.InstF32Abs, ir.InstF64Abs,
		ir.InstF32Ceil, ir.InstF64Ceil, ir.InstF32Floor, ir.InstF64Floor,
		ir.InstF32Trunc, ir.InstF64Trunc, ir.InstF32Nearest, ir.InstF64Nearest:
		b.assembleFloatUnary(inst)

	case ir.InstF32Eq, ir.InstF32Ne, ir.InstF32Lt, ir.InstF32Gt, ir.InstF32Le, ir.InstF32Ge,
		ir.InstF64Eq, ir.InstF64Ne, ir.InstF64Lt, ir.InstF64Gt, ir.InstF64Le, ir.InstF64Ge:
		b.assembleFloatCmp(inst)

	case ir.InstI32TruncF32S, ir.InstI32TruncF32U,
		ir.InstI32TruncF64S, ir.InstI32TruncF64U,
		ir.InstI64TruncF32S, ir.InstI64TruncF32U,
		ir.InstI64TruncF64S, ir.InstI64TruncF64U,
		ir.InstI32TruncSatF32S, ir.InstI32TruncSatF32U,
		ir.InstI32TruncSatF64S, ir.InstI32TruncSatF64U,
		ir.InstI64TruncSatF32S, ir.InstI64TruncSatF32U,
		ir.InstI64TruncSatF64S, ir.InstI64TruncSatF64U,
		ir.InstF32ConvertI32S, ir.InstF32ConvertI32U,
		ir.InstF32ConvertI64S, ir.InstF32ConvertI64U,
		ir.InstF64ConvertI32S, ir.InstF64ConvertI32U,
		ir.InstF64ConvertI64S, ir.InstF64ConvertI64U,
		ir.InstF32DemoteF64, ir.InstF64PromoteF32,
		ir.InstI32ReinterpretF32, ir.InstI64ReinterpretF64,
		ir.InstF32ReinterpretI32, ir.InstF64ReinterpretI64:
		b.assembleFloatConv(inst)

	// Integer Operations
	case ir.InstI32Mov, ir.InstI64Mov:
		b.assembleIntMov(inst, a1, dst)

	case ir.InstI32Neg, ir.InstI64Neg:
		b.assembleIntNeg(inst, a1, dst)

	case ir.InstI32Add, ir.InstI64Add:
		b.emitIntBinary(opAdd, inst.Kind == ir.InstI64Add, a1, a2, dst, currentRax)
	case ir.InstI32Sub, ir.InstI64Sub:
		b.emitIntBinary(opSub, inst.Kind == ir.InstI64Sub, a1, a2, dst, currentRax)
	case ir.InstI32And, ir.InstI64And:
		b.emitIntBinary(opAnd, inst.Kind == ir.InstI64And, a1, a2, dst, currentRax)
	case ir.InstI32Or, ir.InstI64Or:
		b.emitIntBinary(opOr, inst.Kind == ir.InstI64Or, a1, a2, dst, currentRax)
	case ir.InstI32Xor, ir.InstI64Xor:
		b.emitIntBinary(opXor, inst.Kind == ir.InstI64Xor, a1, a2, dst, currentRax)

	case ir.InstI32Mul, ir.InstI64Mul:
		b.assembleIntMul(inst, a1, a2, dst, currentRax)

	case ir.InstI32DivS, ir.InstI32DivU, ir.InstI32RemS, ir.InstI32RemU:
		b.assembleIntDivRem32(inst, a1, a2, dst)

	case ir.InstI64DivS, ir.InstI64DivU, ir.InstI64RemS, ir.InstI64RemU:
		b.assembleIntDivRem64(inst, a1, a2, dst)

	case ir.InstI32Shl, ir.InstI32ShrS, ir.InstI32ShrU, ir.InstI32Rotl, ir.InstI32Rotr,
		ir.InstI64Shl, ir.InstI64ShrS, ir.InstI64ShrU, ir.InstI64Rotl, ir.InstI64Rotr:
		b.assembleIntShiftRotate(inst, a1, a2, dst)

	case ir.InstI32Clz, ir.InstI32Ctz, ir.InstI32Popcnt,
		ir.InstI64Clz, ir.InstI64Ctz, ir.InstI64Popcnt:
		b.assembleIntBitcount(inst, a1, dst)

	case ir.InstI32WrapI64, ir.InstI64ExtendI32S, ir.InstI64ExtendI32U,
		ir.InstI32Extend8S, ir.InstI32Extend16S,
		ir.InstI64Extend8S, ir.InstI64Extend16S, ir.InstI64Extend32S:
		b.assembleIntExtend(inst, a1, dst)

	case ir.InstV128Mov:
		b.loadVector(a1, amd64.XMM0)
		b.storeVector(amd64.XMM0, dst)

	default:
		b.assembleSIMD(inst)
	}

}

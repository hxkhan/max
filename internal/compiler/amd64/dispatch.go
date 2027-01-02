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

	// Conditional jumps, Sets and selects carry their comparison: emit it, then the jcc,
	// setcc or cmov that reads the flags. Nothing that writes them may run in between.
	if inst.Kind.IsCondJump() || inst.Kind.IsSet() || inst.Kind.IsSelect() {
		x, y, is64 := inst.CmpOperands()
		b.assembleIntCmp(is64, x, y)
		b.assembleConditional(instIdx, inst)
		return
	}

	switch inst.Kind {
	// Jumps & Branches
	case ir.InstJump:
		a.Jmp(a1.Value)
	case ir.InstJumpTable:
		b.assembleJumpTable(inst)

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
	case ir.InstMemoryCopy, ir.InstMemoryFill, ir.InstTryMemoryCopy, ir.InstTryMemoryFill,
		ir.InstMemoryInit, ir.InstDataDrop:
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

// assembleConditional emits the jump, the set or the select of inst, at code[i], for the
// flags of its comparison.
func (b *Backend) assembleConditional(i int, inst ir.Inst) {
	switch {
	case inst.Kind.IsSet():
		b.asm.SetccReg(0x90|uint8(condCode(inst.Kind)), amd64.RAX)
		b.asm.MovzblRegReg(amd64.RAX, amd64.RAX)
		b.storeReg32(amd64.RAX, inst.Dst)
		b.setRaxReg(int32(inst.Dst.Value), false)
	case inst.Kind.IsSelect():
		b.assembleSelect(i, inst)
	default:
		b.asm.Jcc(condCode(inst.Kind), inst.Args[0].Value)
	}
}

// condCode returns the condition of the flags, after a compare of a with b, for the
// conditional jump or the Set k.
func condCode(k ir.InstKind) amd64.Cond {
	switch k {
	case ir.InstJumpEqual, ir.InstSetEq:
		return amd64.CondE
	case ir.InstJumpNotEqual, ir.InstSetNe:
		return amd64.CondNE
	case ir.InstJumpLt, ir.InstSetLtS:
		return amd64.CondL
	case ir.InstJumpGtEq, ir.InstSetGeS:
		return amd64.CondGE
	case ir.InstJumpLtEq, ir.InstSetLeS:
		return amd64.CondLE
	case ir.InstJumpGt, ir.InstSetGtS:
		return amd64.CondG
	case ir.InstJumpBelow, ir.InstSetLtU:
		return amd64.CondB
	case ir.InstJumpAboveEq, ir.InstSetGeU:
		return amd64.CondAE
	case ir.InstJumpBelowEq, ir.InstSetLeU:
		return amd64.CondBE
	case ir.InstJumpAbove, ir.InstSetGtU:
		return amd64.CondA
	}
	panic(unsupported(k))
}

package ir

import (
	"strings"
)

// Inst is a single IR instruction.
//
// If instruction has explicit output, Dst represents
// output assignment destination.
type Inst struct {
	Kind  InstKind
	Dst   Arg
	Args  []Arg
	Flags InstFlags
}

func (inst Inst) String() string {
	var buf strings.Builder
	if inst.Dst.Kind != 0 {
		buf.WriteString(inst.Dst.String())
		buf.WriteString(" = ")
	}
	buf.WriteString(inst.Kind.String())
	for _, arg := range inst.Args {
		buf.WriteByte(' ')
		buf.WriteString(arg.String())
	}
	return buf.String()
}

// MinTryBytes is the fewest bytes InstTryMemoryCopy and InstTryMemoryFill are for.
const MinTryBytes = 16

// InstKind describes instruction operation.
// It can be treated as an "opcode" of IR abstract machine.
type InstKind int

const (
	InstInvalid InstKind = iota

	InstUnreachable
	InstI32Mov
	InstI64Mov
	InstRet
	InstI32Ret
	InstI64Ret
	InstF32Ret
	InstF64Ret
	InstV128Ret
	InstCallStatic

	// InstCallResult loads a result after the first of the call just before it:
	// Dst = the value of type Args[1] (a wasm.ValType) in slot Args[0] of the
	// callee's frame. The loads of a call follow it directly.
	InstCallResult
	// InstResultStore stores a result after the first of the function, before it
	// returns: slot Args[0] of the frame = Args[1], of type Args[2] (a
	// wasm.ValType). The slots are the ones just above the parameters, where the
	// caller reads them (see InstCallResult); the function's own values there are
	// lost, so Args[1] is never one of them.
	InstResultStore

	InstJump

	// Conditional jumps compare two integers and branch on the result, with
	// Args = [target, a, b, width] (see NewCondJump). The comparison is part of the
	// instruction: no condition flags flow between IR instructions.
	InstJumpEqual
	InstJumpNotEqual
	InstJumpGtEq
	InstJumpGt
	InstJumpLt
	InstJumpLtEq
	InstJumpAbove
	InstJumpAboveEq
	InstJumpBelow
	InstJumpBelowEq
	InstJumpTable

	// Integer arithmetic
	InstI32Add
	InstI64Add
	InstI32Sub
	InstI64Sub
	InstI32Neg
	InstI64Neg
	InstI32Mul
	InstI64Mul
	InstI32DivS // signed i32 div
	InstI32DivU // unsigned i32 div
	InstI32RemS // signed i32 rem
	InstI32RemU // unsigned i32 rem
	InstI64DivS // signed i64 div
	InstI64DivU // unsigned i64 div
	InstI64RemS // signed i64 rem
	InstI64RemU // unsigned i64 rem

	// Bitwise & shifts
	InstI32And
	InstI64And
	InstI32Or
	InstI64Or
	InstI32Xor
	InstI64Xor
	InstI32Shl
	InstI64Shl
	InstI32ShrS
	InstI64ShrS
	InstI32ShrU
	InstI64ShrU
	InstI32Rotl
	InstI64Rotl
	InstI32Rotr
	InstI64Rotr

	// Bit counting
	InstI32Clz
	InstI64Clz
	InstI32Ctz
	InstI64Ctz
	InstI32Popcnt
	InstI64Popcnt

	// Conversions
	InstI32WrapI64    // wrap i64 to i32
	InstI64ExtendI32S // sign extend i32 to i64
	InstI64ExtendI32U // zero extend i32 to i64
	InstI32Extend8S
	InstI32Extend16S
	InstI64Extend8S
	InstI64Extend16S
	InstI64Extend32S
	InstConvF2I
	InstConvD2I

	// Integer comparisons producing 0 or 1, with Args = [a, b, width] (see NewSet).
	InstSetEq
	InstSetNe
	InstSetLtS
	InstSetGtS
	InstSetLeS
	InstSetGeS
	InstSetLtU
	InstSetGtU
	InstSetLeU
	InstSetGeU

	// Dst = one of two integers, by a comparison of two others (see NewSelect).
	InstI32Select
	InstI64Select

	// Linear Memory instructions
	// Loads: Dst = target slot, Args[0] = addr, Args[1] = static offset
	InstI32Load
	InstI64Load
	InstI32Load8S
	InstI32Load8U
	InstI32Load16S
	InstI32Load16U
	InstI64Load8S
	InstI64Load8U
	InstI64Load16S
	InstI64Load16U
	InstI64Load32S
	InstI64Load32U

	// Stores: Args[0] = addr, Args[1] = static offset, Args[2] = value
	InstI32Store
	InstI64Store
	InstI32Store8
	InstI32Store16
	InstI64Store8
	InstI64Store16
	InstI64Store32

	// Memory control
	InstMemorySize
	InstMemoryGrow
	InstMemoryCopy
	InstMemoryFill
	// InstTryMemoryCopy and InstTryMemoryFill are the two above for MinTryBytes or more,
	// with Dst = 1. Out of bounds they do nothing but set Dst = 0.
	InstTryMemoryCopy
	InstTryMemoryFill
	InstMemoryInit
	InstDataDrop
	// InstTableOp is a table operation that Go performs: Args[0] is the operation
	// (vm.TableOpGet and the rest), the others its arguments, and Dst its result if it
	// has one.
	InstTableOp

	// Globals
	InstGlobalGet32
	InstGlobalGet64
	InstGlobalSet32
	InstGlobalSet64

	// Tables / Indirect Calls
	InstCallIndirect

	// Host Functions
	InstCallHost

	// Floating Point Arithmetic (f32)
	InstF32Add
	InstF32Sub
	InstF32Mul
	InstF32Div
	InstF32Sqrt
	InstF32Neg
	InstF32Abs
	InstF32Ceil
	InstF32Floor
	InstF32Trunc
	InstF32Nearest
	InstF32Min
	InstF32Max
	InstF32Copysign

	// Floating Point Arithmetic (f64)
	InstF64Add
	InstF64Sub
	InstF64Mul
	InstF64Div
	InstF64Sqrt
	InstF64Neg
	InstF64Abs
	InstF64Ceil
	InstF64Floor
	InstF64Trunc
	InstF64Nearest
	InstF64Min
	InstF64Max
	InstF64Copysign

	// Floating Point Comparisons
	InstF32Eq
	InstF32Ne
	InstF32Lt
	InstF32Gt
	InstF32Le
	InstF32Ge
	InstF64Eq
	InstF64Ne
	InstF64Lt
	InstF64Gt
	InstF64Le
	InstF64Ge

	// Floating Point Conversions
	InstI32TruncF32S
	InstI32TruncF32U
	InstI32TruncF64S
	InstI32TruncF64U
	InstI64TruncF32S
	InstI64TruncF32U
	InstI64TruncF64S
	InstI64TruncF64U
	InstI32TruncSatF32S
	InstI32TruncSatF32U
	InstI32TruncSatF64S
	InstI32TruncSatF64U
	InstI64TruncSatF32S
	InstI64TruncSatF32U
	InstI64TruncSatF64S
	InstI64TruncSatF64U
	InstF32ConvertI32S
	InstF32ConvertI32U
	InstF32ConvertI64S
	InstF32ConvertI64U
	InstF32DemoteF64
	InstF64ConvertI32S
	InstF64ConvertI32U
	InstF64ConvertI64S
	InstF64ConvertI64U
	InstF64PromoteF32
	InstI32ReinterpretF32
	InstI64ReinterpretF64
	InstF32ReinterpretI32
	InstF64ReinterpretI64

	// Floating Point Loads and Stores
	InstF32Load
	InstF64Load
	InstF32Store
	InstF64Store

	// SIMD 128-bit Vector Instructions
	// Moves & Constants
	InstV128Const
	InstV128Mov

	// Memory Loads and Stores
	InstV128Load
	InstV128Store
	InstV128Load8x8S
	InstV128Load8x8U
	InstV128Load16x4S
	InstV128Load16x4U
	InstV128Load32x2S
	InstV128Load32x2U
	InstV128Load8Splat
	InstV128Load16Splat
	InstV128Load32Splat
	InstV128Load64Splat
	InstV128Load32Zero
	InstV128Load64Zero
	InstV128Load8Lane
	InstV128Load16Lane
	InstV128Load32Lane
	InstV128Load64Lane
	InstV128Store8Lane
	InstV128Store16Lane
	InstV128Store32Lane
	InstV128Store64Lane

	// Bitwise & Predicates
	InstV128Not
	InstV128And
	InstV128AndNot
	InstV128Or
	InstV128Xor
	InstV128Bitselect
	InstV128AnyTrue
	InstI8x16AllTrue
	InstI16x8AllTrue
	InstI32x4AllTrue
	InstI64x2AllTrue
	InstI8x16Bitmask
	InstI16x8Bitmask
	InstI32x4Bitmask
	InstI64x2Bitmask

	// Splat & Lane Extract / Replace
	InstI8x16Splat
	InstI16x8Splat
	InstI32x4Splat
	InstI64x2Splat
	InstF32x4Splat
	InstF64x2Splat
	InstI8x16ExtractLaneS
	InstI8x16ExtractLaneU
	InstI8x16ReplaceLane
	InstI16x8ExtractLaneS
	InstI16x8ExtractLaneU
	InstI16x8ReplaceLane
	InstI32x4ExtractLane
	InstI32x4ReplaceLane
	InstI64x2ExtractLane
	InstI64x2ReplaceLane
	InstF32x4ExtractLane
	InstF32x4ReplaceLane
	InstF64x2ExtractLane
	InstF64x2ReplaceLane

	// Shuffles & Swizzles
	InstI8x16Shuffle
	InstI8x16Swizzle

	// Packed Integer Arithmetic
	InstI8x16Add
	InstI16x8Add
	InstI32x4Add
	InstI64x2Add
	InstI8x16Sub
	InstI16x8Sub
	InstI32x4Sub
	InstI64x2Sub
	InstI16x8Mul
	InstI32x4Mul
	InstI64x2Mul
	InstI8x16Neg
	InstI16x8Neg
	InstI32x4Neg
	InstI64x2Neg
	InstI8x16Abs
	InstI16x8Abs
	InstI32x4Abs
	InstI64x2Abs
	InstI8x16Popcnt
	InstI8x16AddSatS
	InstI8x16AddSatU
	InstI16x8AddSatS
	InstI16x8AddSatU
	InstI8x16SubSatS
	InstI8x16SubSatU
	InstI16x8SubSatS
	InstI16x8SubSatU
	InstI8x16MinS
	InstI8x16MinU
	InstI8x16MaxS
	InstI8x16MaxU
	InstI8x16AvgrU
	InstI16x8MinS
	InstI16x8MinU
	InstI16x8MaxS
	InstI16x8MaxU
	InstI16x8AvgrU
	InstI32x4MinS
	InstI32x4MinU
	InstI32x4MaxS
	InstI32x4MaxU
	InstI8x16Shl
	InstI8x16ShrS
	InstI8x16ShrU
	InstI16x8Shl
	InstI16x8ShrS
	InstI16x8ShrU
	InstI32x4Shl
	InstI32x4ShrS
	InstI32x4ShrU
	InstI64x2Shl
	InstI64x2ShrS
	InstI64x2ShrU
	InstI16x8Q15mulrSatS
	InstI32x4DotI16x8S
	InstI16x8ExtaddPairwiseI8x16S
	InstI16x8ExtaddPairwiseI8x16U
	InstI32x4ExtaddPairwiseI16x8S
	InstI32x4ExtaddPairwiseI16x8U
	InstI16x8ExtmulLowI8x16S
	InstI16x8ExtmulHighI8x16S
	InstI16x8ExtmulLowI8x16U
	InstI16x8ExtmulHighI8x16U
	InstI32x4ExtmulLowI16x8S
	InstI32x4ExtmulHighI16x8S
	InstI32x4ExtmulLowI16x8U
	InstI32x4ExtmulHighI16x8U
	InstI64x2ExtmulLowI32x4S
	InstI64x2ExtmulHighI32x4S
	InstI64x2ExtmulLowI32x4U
	InstI64x2ExtmulHighI32x4U

	// Packed Integer Comparisons
	InstI8x16Eq
	InstI8x16Ne
	InstI8x16LtS
	InstI8x16LtU
	InstI8x16GtS
	InstI8x16GtU
	InstI8x16LeS
	InstI8x16LeU
	InstI8x16GeS
	InstI8x16GeU
	InstI16x8Eq
	InstI16x8Ne
	InstI16x8LtS
	InstI16x8LtU
	InstI16x8GtS
	InstI16x8GtU
	InstI16x8LeS
	InstI16x8LeU
	InstI16x8GeS
	InstI16x8GeU
	InstI32x4Eq
	InstI32x4Ne
	InstI32x4LtS
	InstI32x4LtU
	InstI32x4GtS
	InstI32x4GtU
	InstI32x4LeS
	InstI32x4LeU
	InstI32x4GeS
	InstI32x4GeU
	InstI64x2Eq
	InstI64x2Ne
	InstI64x2LtS
	InstI64x2GtS
	InstI64x2LeS
	InstI64x2GeS

	// Packed Float Arithmetic
	InstF32x4Add
	InstF32x4Sub
	InstF32x4Mul
	InstF32x4Div
	InstF32x4Sqrt
	InstF32x4Neg
	InstF32x4Abs
	InstF32x4Min
	InstF32x4Max
	InstF32x4PMin
	InstF32x4PMax
	InstF32x4Ceil
	InstF32x4Floor
	InstF32x4Trunc
	InstF32x4Nearest
	InstF64x2Add
	InstF64x2Sub
	InstF64x2Mul
	InstF64x2Div
	InstF64x2Sqrt
	InstF64x2Neg
	InstF64x2Abs
	InstF64x2Min
	InstF64x2Max
	InstF64x2PMin
	InstF64x2PMax
	InstF64x2Ceil
	InstF64x2Floor
	InstF64x2Trunc
	InstF64x2Nearest

	// Packed Float Comparisons
	InstF32x4Eq
	InstF32x4Ne
	InstF32x4Lt
	InstF32x4Gt
	InstF32x4Le
	InstF32x4Ge
	InstF64x2Eq
	InstF64x2Ne
	InstF64x2Lt
	InstF64x2Gt
	InstF64x2Le
	InstF64x2Ge

	// Conversions, Narrowing & Widening
	InstI8x16NarrowI16x8S
	InstI8x16NarrowI16x8U
	InstI16x8NarrowI32x4S
	InstI16x8NarrowI32x4U
	InstI16x8ExtendLowI8x16S
	InstI16x8ExtendHighI8x16S
	InstI16x8ExtendLowI8x16U
	InstI16x8ExtendHighI8x16U
	InstI32x4ExtendLowI16x8S
	InstI32x4ExtendHighI16x8S
	InstI32x4ExtendLowI16x8U
	InstI32x4ExtendHighI16x8U
	InstI64x2ExtendLowI32x4S
	InstI64x2ExtendHighI32x4S
	InstI64x2ExtendLowI32x4U
	InstI64x2ExtendHighI32x4U
	InstI32x4TruncSatF32x4S
	InstI32x4TruncSatF32x4U
	InstF32x4ConvertI32x4S
	InstF32x4ConvertI32x4U
	InstI32x4TruncSatF64x2SZero
	InstI32x4TruncSatF64x2UZero
	InstF64x2ConvertLowI32x4S
	InstF64x2ConvertLowI32x4U
	InstF32x4DemoteF64x2Zero
	InstF64x2PromoteLowF32x4Zero

	// Vector Globals
	InstGlobalGet128
	InstGlobalSet128
)

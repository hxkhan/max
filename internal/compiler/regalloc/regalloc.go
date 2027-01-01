// Package regalloc assigns the virtual registers of an IR function to the machine
// registers a backend describes (Target): linear scan over webs with lifetime holes,
// the saves that keep values in caller-saved registers across calls, and where the
// callee-saved registers are saved (shrink-wrapping). It knows no instruction set.
package regalloc

import (
	"cmp"
	"slices"
	"sort"

	"github.com/hxkhan/max/internal/ir"
)

// Target describes the registers of a backend to the allocator.
type Target struct {
	// IntPool lists the general-purpose registers values may be kept in, in the order
	// they are tried within the caller-saved ones and within the callee-saved ones.
	IntPool []PoolReg
	// FloatPool lists the float and vector registers values may be kept in, all
	// caller-saved, in the order they are tried.
	FloatPool []uint8
	// ParamRegs[v] and ParamFloatRegs[v] are the registers parameter v arrives in, for
	// the parameters passed in registers.
	ParamRegs, ParamFloatRegs []uint8
	// IsCallSite reports whether an instruction of the kind overwrites the caller-saved
	// registers, as a call does.
	IsCallSite func(ir.InstKind) bool
}

// PoolReg is a general-purpose register of a Target's pool.
type PoolReg struct {
	Reg         uint8
	CallerSaved bool
}

// MaxCalleeSaved is the most callee-saved registers a Target's IntPool may have.
const MaxCalleeSaved = 12

type Promoted struct {
	Vreg        int64
	Phys        uint8
	CallerSaved bool
	SpillMode   SpillMode // how the value survives the calls it crosses (see spillPlanner)
	FirstDef    int       // first and last instruction of the live ranges (for disassembly)
	LastUse     int
	Ranges      []span // where the value must be kept, in positions (see buildLiveRanges)
}

// liveAcross reports whether p's value must survive instruction i: it is live both where
// i reads its operands and where the next instruction reads its own, and i (whose
// result is dst) does not define it.
func (p *Promoted) LiveAcross(i int, dst ir.Arg) bool {
	if dst.Kind == ir.ArgReg && dst.Value == p.Vreg {
		return false
	}
	return SpansCover(p.Ranges, 2*i, 2*i+2)
}

// SpansCover reports whether one span of the ascending, disjoint list rs contains both
// positions a and b (a <= b).
func SpansCover(rs []span, a, b int) bool {
	k := sort.Search(len(rs), func(k int) bool { return rs[k].last >= b })
	return k < len(rs) && rs[k].first <= a
}

// Class is a register file: the general-purpose registers or the float and vector registers.
type Class uint8

const (
	IntClass Class = iota
	FloatClass
	NumClasses
)

// ClassAlloc is the register assignment of one register class.
type ClassAlloc struct {
	// promoted holds the webs given a register. Several values may share a register when
	// their intervals are disjoint, so it can have more entries than there are registers.
	Promoted []Promoted

	// whole gives the register of each virtual register whose webs all share one register
	// (NoPhys otherwise): its location does not depend on the position. loc gives, for the
	// others, the position ranges where one of their webs is held in a register
	// (ascending; see physLocations).
	whole []uint8
	loc   [][]physSpan
}

// Allocation is the register assignment of one function.
type Allocation struct {
	Class              [NumClasses]ClassAlloc
	HasCalls           bool
	NumCalleeSavedUsed int
	CalleeSavedUsed    [MaxCalleeSaved]uint8

	// pos is the position being emitted: getPhys and getFloatPhys answer for it. The
	// backend sets it to 0 in the prologue and to 2i+1 for instruction i, where both the
	// operands and the result of i are in their webs (see buildLiveRanges).
	Pos int

	// EntryLive holds the registers live into the function entry (see FuncLiveness).
	EntryLive ir.RegSet

	// spills are the moves that keep the values in caller-saved registers right across
	// the calls they cross, in position order (see spillPlanner).
	Spills []SpillOp
}

// physSpan records that a virtual register is in phys over positions [first, last].
type physSpan struct {
	first, last int32
	phys        uint8
}

const NoPhys = 0xFF

func lookupPhys(whole []uint8, table [][]physSpan, arg ir.Arg, pos int) (uint8, bool) {
	if arg.Kind != ir.ArgReg || arg.Value < 0 || arg.Value >= int64(len(whole)) {
		return 0, false
	}
	if r := whole[arg.Value]; r != NoPhys {
		return r, true
	}
	ls := table[arg.Value]
	k := 0
	if len(ls) > 8 {
		k = sort.Search(len(ls), func(k int) bool { return int(ls[k].last) >= pos })
	}
	for ; k < len(ls); k++ {
		if int(ls[k].last) >= pos {
			return ls[k].phys, int(ls[k].first) <= pos
		}
	}
	return 0, false
}

// Phys returns the register of class c that holds arg at the current position.
func (ra *Allocation) Phys(c Class, arg ir.Arg) (uint8, bool) {
	if ra == nil {
		return 0, false
	}
	ca := &ra.Class[c]
	return lookupPhys(ca.whole, ca.loc, arg, ra.Pos)
}

// GetPhys returns the general-purpose register that holds arg, if any.
func (ra *Allocation) GetPhys(arg ir.Arg) (uint8, bool) { return ra.Phys(IntClass, arg) }

// GetFloatPhys returns the float or vector register that holds arg, if any.
func (ra *Allocation) GetFloatPhys(arg ir.Arg) (uint8, bool) { return ra.Phys(FloatClass, arg) }

// atEntry reports whether p is the web holding its register's value at function entry
// (a parameter, or a local whose implicit zero is observed).
func (p *Promoted) AtEntry() bool { return len(p.Ranges) > 0 && p.Ranges[0].first == 0 }

func MarkFloatVregs(inst ir.Inst, isFloat, isInt []bool) {
	setFloat := func(arg ir.Arg) {
		if arg.Kind == ir.ArgReg && int(arg.Value) < len(isFloat) {
			isFloat[arg.Value] = true
		}
	}
	setInt := func(arg ir.Arg) {
		if arg.Kind == ir.ArgReg && int(arg.Value) < len(isInt) {
			isInt[arg.Value] = true
		}
	}

	switch inst.Kind {
	case ir.InstF32Add, ir.InstF32Sub, ir.InstF32Mul, ir.InstF32Div,
		ir.InstF64Add, ir.InstF64Sub, ir.InstF64Mul, ir.InstF64Div,
		ir.InstF32Min, ir.InstF64Min, ir.InstF32Max, ir.InstF64Max,
		ir.InstF32Copysign, ir.InstF64Copysign,
		ir.InstF32Sqrt, ir.InstF64Sqrt,
		ir.InstF32Neg, ir.InstF64Neg, ir.InstF32Abs, ir.InstF64Abs,
		ir.InstF32Ceil, ir.InstF64Ceil, ir.InstF32Floor, ir.InstF64Floor,
		ir.InstF32Trunc, ir.InstF64Trunc, ir.InstF32Nearest, ir.InstF64Nearest,
		ir.InstF32DemoteF64, ir.InstF64PromoteF32:
		setFloat(inst.Dst)
		for _, a := range inst.Args {
			setFloat(a)
		}

	case ir.InstF32Eq, ir.InstF32Ne, ir.InstF32Lt, ir.InstF32Gt, ir.InstF32Le, ir.InstF32Ge,
		ir.InstF64Eq, ir.InstF64Ne, ir.InstF64Lt, ir.InstF64Gt, ir.InstF64Le, ir.InstF64Ge:
		setInt(inst.Dst)
		for _, a := range inst.Args {
			setFloat(a)
		}

	case ir.InstF32Load, ir.InstF64Load:
		setFloat(inst.Dst)
		for _, a := range inst.Args {
			setInt(a)
		}

	case ir.InstF32Store, ir.InstF64Store:
		if len(inst.Args) > 0 {
			setInt(inst.Args[0])
		}
		if len(inst.Args) > 1 {
			setInt(inst.Args[1])
		}
		if len(inst.Args) > 2 {
			setFloat(inst.Args[2])
		}

	case ir.InstF32Ret, ir.InstF64Ret:
		if len(inst.Args) > 0 {
			setFloat(inst.Args[0])
		}

	case ir.InstF32ConvertI32S, ir.InstF32ConvertI32U, ir.InstF32ConvertI64S, ir.InstF32ConvertI64U,
		ir.InstF64ConvertI32S, ir.InstF64ConvertI32U, ir.InstF64ConvertI64S, ir.InstF64ConvertI64U:
		setFloat(inst.Dst)
		for _, a := range inst.Args {
			setInt(a)
		}

	case ir.InstI32TruncF32S, ir.InstI32TruncF32U, ir.InstI32TruncF64S, ir.InstI32TruncF64U,
		ir.InstI64TruncF32S, ir.InstI64TruncF32U, ir.InstI64TruncF64S, ir.InstI64TruncF64U,
		ir.InstI32TruncSatF32S, ir.InstI32TruncSatF32U, ir.InstI32TruncSatF64S, ir.InstI32TruncSatF64U,
		ir.InstI64TruncSatF32S, ir.InstI64TruncSatF32U, ir.InstI64TruncSatF64S, ir.InstI64TruncSatF64U:
		setInt(inst.Dst)
		for _, a := range inst.Args {
			setFloat(a)
		}

	case ir.InstI32ReinterpretF32, ir.InstI64ReinterpretF64:
		setInt(inst.Dst)
		for _, a := range inst.Args {
			setFloat(a)
		}

	case ir.InstF32ReinterpretI32, ir.InstF64ReinterpretI64:
		setFloat(inst.Dst)
		for _, a := range inst.Args {
			setInt(a)
		}

	case ir.InstV128AnyTrue, ir.InstI8x16AllTrue, ir.InstI16x8AllTrue, ir.InstI32x4AllTrue, ir.InstI64x2AllTrue,
		ir.InstI8x16Bitmask, ir.InstI16x8Bitmask, ir.InstI32x4Bitmask, ir.InstI64x2Bitmask:
		setInt(inst.Dst)
		for _, a := range inst.Args {
			setFloat(a)
		}

	case ir.InstI8x16ExtractLaneS, ir.InstI8x16ExtractLaneU,
		ir.InstI16x8ExtractLaneS, ir.InstI16x8ExtractLaneU,
		ir.InstI32x4ExtractLane, ir.InstI64x2ExtractLane:
		setInt(inst.Dst)
		if len(inst.Args) > 0 {
			setFloat(inst.Args[0])
		}

	case ir.InstF32x4ExtractLane, ir.InstF64x2ExtractLane:
		setFloat(inst.Dst)
		if len(inst.Args) > 0 {
			setFloat(inst.Args[0])
		}

	case ir.InstV128Load, ir.InstV128Load8x8S, ir.InstV128Load8x8U,
		ir.InstV128Load16x4S, ir.InstV128Load16x4U, ir.InstV128Load32x2S, ir.InstV128Load32x2U,
		ir.InstV128Load8Splat, ir.InstV128Load16Splat, ir.InstV128Load32Splat, ir.InstV128Load64Splat,
		ir.InstV128Load32Zero, ir.InstV128Load64Zero,
		ir.InstV128Load8Lane, ir.InstV128Load16Lane, ir.InstV128Load32Lane, ir.InstV128Load64Lane:
		setFloat(inst.Dst)
		for i, a := range inst.Args {
			if i == 2 && inst.Kind >= ir.InstV128Load8Lane && inst.Kind <= ir.InstV128Load64Lane {
				setFloat(a) // the vector whose lane is replaced: [addr, offset, vec, lane]
			} else {
				setInt(a)
			}
		}

	case ir.InstV128Store, ir.InstV128Store8Lane, ir.InstV128Store16Lane,
		ir.InstV128Store32Lane, ir.InstV128Store64Lane:
		if len(inst.Args) > 0 {
			setInt(inst.Args[0])
		}
		if len(inst.Args) > 1 {
			setInt(inst.Args[1])
		}
		if len(inst.Args) > 2 {
			setFloat(inst.Args[2])
		}

	case ir.InstI8x16ReplaceLane, ir.InstI16x8ReplaceLane,
		ir.InstI32x4ReplaceLane, ir.InstI64x2ReplaceLane:
		setFloat(inst.Dst)
		if len(inst.Args) > 0 {
			setFloat(inst.Args[0])
		}
		if len(inst.Args) > 1 {
			setInt(inst.Args[1])
		}

	case ir.InstF32x4ReplaceLane, ir.InstF64x2ReplaceLane:
		setFloat(inst.Dst)
		if len(inst.Args) > 0 {
			setFloat(inst.Args[0])
		}
		if len(inst.Args) > 1 {
			setFloat(inst.Args[1])
		}

	case ir.InstI8x16Splat, ir.InstI16x8Splat, ir.InstI32x4Splat, ir.InstI64x2Splat:
		setFloat(inst.Dst)
		if len(inst.Args) > 0 {
			setInt(inst.Args[0])
		}

	case ir.InstF32x4Splat, ir.InstF64x2Splat:
		setFloat(inst.Dst)
		if len(inst.Args) > 0 {
			setFloat(inst.Args[0])
		}

	case ir.InstI8x16Shl, ir.InstI8x16ShrS, ir.InstI8x16ShrU,
		ir.InstI16x8Shl, ir.InstI16x8ShrS, ir.InstI16x8ShrU,
		ir.InstI32x4Shl, ir.InstI32x4ShrS, ir.InstI32x4ShrU,
		ir.InstI64x2Shl, ir.InstI64x2ShrS, ir.InstI64x2ShrU:
		setFloat(inst.Dst)
		if len(inst.Args) > 0 {
			setFloat(inst.Args[0])
		}
		if len(inst.Args) > 1 {
			setInt(inst.Args[1])
		}

	case ir.InstV128Mov:
		setFloat(inst.Dst)
		for _, a := range inst.Args {
			setFloat(a)
		}

	case ir.InstI32Mov, ir.InstI64Mov:
		if len(inst.Args) > 0 {
			switch inst.Args[0].Kind {
			case ir.ArgFloatConst, ir.ArgDoubleConst, ir.ArgV128Const:
				setFloat(inst.Dst)
			case ir.ArgIntConst:
				setInt(inst.Dst)
			}
		}

	case ir.InstCallStatic, ir.InstCallIndirect, ir.InstCallHost, ir.InstCallResult, ir.InstResultStore:
		// Do not force int or float classification on call arguments or result;
		// caller-saved registers are cleanly spilled and reloaded at call sites.

	case ir.InstGlobalGet32, ir.InstGlobalGet64, ir.InstGlobalSet32, ir.InstGlobalSet64:
		// Untyped global scalar moves: do not force int or float classification.

	case ir.InstJumpEqual, ir.InstJumpNotEqual,
		ir.InstJumpGt, ir.InstJumpGtEq, ir.InstJumpLt, ir.InstJumpLtEq,
		ir.InstJumpAbove, ir.InstJumpAboveEq, ir.InstJumpBelow, ir.InstJumpBelowEq:
		// Conditional jumps compare integer operands.
		x, y, _ := inst.CmpOperands()
		setInt(x)
		setInt(y)

	case ir.InstJump, ir.InstJumpTable, ir.InstRet, ir.InstUnreachable:
		// Control flow instructions with no compared operands.

	default:
		if inst.Kind == ir.InstV128Ret || (inst.Kind >= ir.InstV128Const && inst.Kind <= ir.InstGlobalSet128) {
			setFloat(inst.Dst)
			for _, a := range inst.Args {
				setFloat(a)
			}
		} else {
			setInt(inst.Dst)
			for _, a := range inst.Args {
				setInt(a)
			}
		}
	}
}

// FusedTmpRefs reports which references of code[i] belong to the temporary of a fused pair
// (fused[i]: instructions i and i+1 are emitted as one, as amd64 does a shift and add)
// that the backend never materializes: the shl's Dst (skipDst) and the add's read of it (tmp).
func FusedTmpRefs(code []ir.Inst, fused []bool, i int) (skipDst bool, tmp ir.Arg, skipArg bool) {
	if fused == nil {
		return false, ir.Arg{}, false
	}
	if fused[i] {
		skipDst = true
	}
	if i > 0 && fused[i-1] {
		return skipDst, code[i-1].Dst, true
	}
	return skipDst, ir.Arg{}, false
}

// FuncLiveness lazily builds and caches the CFG and liveness of one function's code, so
// the analyses of a compilation (instruction fusion, register allocation, entry zeroing) share it.
// A nil *FuncLiveness passed to an analysis means "compute it for this call".
type FuncLiveness struct {
	code []ir.Inst
	cfg  *ir.CFG
	lv   *ir.Liveness
}

func NewFuncLiveness(code []ir.Inst) *FuncLiveness { return &FuncLiveness{code: code} }

// get returns the CFG and liveness of the code, computing them on first use.
func (f *FuncLiveness) Get() (*ir.CFG, *ir.Liveness) {
	if f.cfg == nil {
		f.cfg = ir.BuildCFG(f.code)
		f.lv = ir.ComputeLiveness(f.code, f.cfg)
	}
	return f.cfg, f.lv
}

// entryLive returns the virtual registers live into the entry of the code: those some
// path from entry reads before writing. For a non-parameter that is exactly when its
// implicit zero initialization can be observed.
func (f *FuncLiveness) EntryLive() ir.RegSet {
	if len(f.code) == 0 {
		return nil
	}
	_, lv := f.Get()
	return lv.LiveIn[0]
}

// LiveAtEntry reports whether v is in entryLive (which may be nil or shorter than v).
func LiveAtEntry(entryLive ir.RegSet, v int64) bool {
	return v >= 0 && int(v>>6) < len(entryLive) && entryLive.Has(v)
}

// Analyze performs linear-scan live-range analysis and register allocation.
// fused (may be nil) marks fused pairs (see FusedTmpRefs); their
// temporaries are excluded from live ranges and use counts so they consume no register.
func Analyze(fn *ir.Func, fused []bool, fl *FuncLiveness, target *Target) Allocation {
	if len(fn.Code) == 0 {
		return Allocation{}
	}

	maxVreg := int64(-1)
	for _, inst := range fn.Code {
		if inst.Dst.Kind == ir.ArgReg && inst.Dst.Value > maxVreg {
			maxVreg = inst.Dst.Value
		}
		for _, a := range inst.Args {
			if a.Kind == ir.ArgReg && a.Value > maxVreg {
				maxVreg = a.Value
			}
		}
	}
	if maxVreg < 0 {
		return Allocation{}
	}

	numVregs := int(maxVreg) + 1

	// Fast stack allocation for standard functions (<= 128 virtual registers)
	var (
		stackIsFloat [128]bool
		stackIsInt   [128]bool

		isFloat []bool
		isInt   []bool
	)

	if numVregs <= 128 {
		isFloat = stackIsFloat[:numVregs]
		isInt = stackIsInt[:numVregs]
	} else {
		isFloat = make([]bool, numVregs)
		isInt = make([]bool, numVregs)
	}

	if fn.Out != nil {
		for v, ptype := range fn.Out.Params {
			if v < numVregs {
				if ir.ClassOf(ptype) == ir.RegFloat {
					isFloat[v] = true
				} else {
					isInt[v] = true
				}
			}
		}
	}
	HasCalls := false

	// Identify call sites and classify float vs integer registers
	for _, inst := range fn.Code {
		if target.IsCallSite(inst.Kind) {
			HasCalls = true
		}
		MarkFloatVregs(inst, isFloat, isInt)
	}

	// irgen records each register's class; it is exact, while the use-site guess above
	// cannot classify values that are only moved, stored or passed to calls. The guess
	// remains for registers without a recorded class (e.g. hand-built IR).
	for v := 0; v < numVregs; v++ {
		switch fn.Class(int64(v)) {
		case ir.RegInt:
			isInt[v], isFloat[v] = true, false
		case ir.RegFloat:
			isInt[v], isFloat[v] = false, true
		}
	}

	if fl == nil {
		fl = NewFuncLiveness(fn.Code)
	}
	entryLive := fl.EntryLive()

	// Identify loop ranges (backward jumps)
	type loopRange struct {
		start int
		end   int
	}
	var stackLoops [32]loopRange
	loops := stackLoops[:0]
	for i, inst := range fn.Code {
		if inst.Kind.IsJump() && len(inst.Args) > 0 {
			target := int(inst.Args[0].Value)
			if target <= i && target >= 0 {
				loops = append(loops, loopRange{start: target, end: i})
			}
		} else if inst.Kind == ir.InstJumpTable && len(inst.Args) > 1 {
			for _, a := range inst.Args[1:] {
				target := int(a.Value)
				if target <= i && target >= 0 {
					loops = append(loops, loopRange{start: target, end: i})
				}
			}
		}
	}

	// Loop weights: an instruction inside d loops weighs 10^min(d, 4); d comes from a
	// running sum over loop start/end markers. (Weighting blocks by the odds of reaching
	// them, with every successor of a branch as likely as the others, was tried: it
	// gives an interpreter's dispatch more weight than its handlers, but lost SQLite's
	// aggregate and sort gains from the saves around calls.)
	depthDelta := make([]int32, len(fn.Code)+1)
	for _, l := range loops {
		depthDelta[l.start]++
		depthDelta[l.end+1]--
	}
	instWeight := make([]int32, len(fn.Code))
	depth := int32(0)
	for i := range fn.Code {
		depth += depthDelta[i]
		weight := int32(1)
		for d := int32(0); d < depth && weight < 10000; d++ {
			weight *= 10
		}
		instWeight[i] = weight
	}

	// Each register's live ranges, with holes where its value is dead, split into webs
	// (one per value it carries) with their loop-weighted reference counts (see buildWebs).
	cfg, lv := fl.Get()
	// A register used as both classes, or as neither, is never promoted (weight 0).
	classify := func(webs []web) []web {
		for w := range webs {
			if v := webs[w].vreg; isFloat[v] != isInt[v] {
				webs[w].weight = webs[w].refs
				if isFloat[v] {
					webs[w].class = FloatClass
				}
			}
		}
		return webs
	}
	webs := classify(buildWebs(fn.Code, fused, cfg, lv, numVregs, instWeight))

	minThreshold := 3
	if len(loops) > 0 {
		minThreshold = 1
	}

	var ra Allocation
	ra.HasCalls = HasCalls
	ra.EntryLive = entryLive

	// A web crosses a call c when it is live both before and after c (one of its ranges
	// covers positions 2c and 2c+2) and c does not itself define it. spillCost is the
	// loop-weighted number of moves that keeping its value right across the calls it
	// crosses would cost if it took a caller-saved register (see spillPlanner).
	sp := spillPlanner{code: fn.Code, cfg: cfg, fused: fused, instWeight: instWeight, isCallSite: target.IsCallSite}
	spillCost := func(w *web) int {
		if !w.planned {
			w.spill, w.planned = sp.plan(w.vreg, w.spans, SpillNone, 0, nil), true
		}
		return w.spill.cost()
	}

	// Pack webs into registers, hottest first. A web goes to the first register it may
	// use whose occupants' live ranges are all disjoint from its own, so values share a
	// register in each other's holes, but never where both are live (and never with an
	// operand of the instruction that defines them; see buildLiveRanges). A web keeps one
	// register over all of its ranges, so no moves are needed on control-flow edges, but
	// the webs of one virtual register are independent: some may be in registers (each
	// its own) and others in the register's stack slot.
	//
	// Integer registers are tried in the target's order, the caller-saved ones and the
	// callee-saved ones (saved in the prologue) apart. A web crossing a call prefers a
	// callee-saved register, and takes a caller-saved one, kept right across the calls it
	// crosses by stores and reloads (see spillPlanner), when it is used more than those
	// cost. Opening an unused callee-saved register takes minThreshold uses. Float webs
	// use the target's float registers, all caller-saved, and never cross a call.
	numPos := 2 * len(fn.Code)
	intPool := make([]poolReg, len(target.IntPool))
	for i, r := range target.IntPool {
		intPool[i] = poolReg{reg: r.Reg, callerSaved: r.CallerSaved, occupied: ir.NewRegSet(numPos)}
	}
	floatPool := make([]poolReg, len(target.FloatPool))
	for i, r := range target.FloatPool {
		floatPool[i] = poolReg{reg: r, callerSaved: true, occupied: ir.NewRegSet(numPos)}
	}

	// Placement happens in two passes. The webs of one register never overlap, so a
	// register can take all of them: first each register's webs are placed together,
	// hottest register (total weight) first. This keeps an operand-stack temporary, a
	// hot value in every opcode handler of an interpreter loop, in one register instead
	// of losing each small web to a long one. Then the webs of registers that did not fit
	// are tried one at a time, hottest first.
	// buildWebs numbers webs register by register, so a register's webs are a contiguous
	// run webs[lo:hi].
	type bundle struct {
		lo, hi int32
		weight int
	}
	var bundles []bundle
	for lo := 0; lo < len(webs); {
		hi, wt := lo, 0
		for ; hi < len(webs) && webs[hi].vreg == webs[lo].vreg; hi++ {
			wt += webs[hi].weight
		}
		if wt > 0 {
			bundles = append(bundles, bundle{int32(lo), int32(hi), wt})
		}
		lo = hi
	}
	slices.SortStableFunc(bundles, func(a, b bundle) int { return cmp.Compare(b.weight, a.weight) })

	// tryPlace puts the webs ws (all of one register, so of one class) into the first
	// register of their pool they may use and whose occupied positions none of them
	// touches.
	tryPlace := func(ws []web) bool {
		count, saves := 0, 0
		for w := range ws {
			count += ws[w].weight
			if HasCalls {
				saves += spillCost(&ws[w])
			}
		}
		crosses := saves > 0
		fits := func(r *poolReg) bool {
			for w := range ws {
				if !r.free(ws[w].spans) {
					return false
				}
			}
			for w := range ws {
				r.take(ws[w].spans)
			}
			return true
		}
		promote := func(phys uint8, callerSaved bool, list *[]Promoted) {
			for w := range ws {
				wr := ws[w].spans
				mode := SpillNone
				if callerSaved && ws[w].spill.cost() > 0 {
					mode = ws[w].spill.mode()
				}
				*list = append(*list, Promoted{
					Vreg: int64(ws[w].vreg), Phys: phys, CallerSaved: callerSaved, SpillMode: mode,
					FirstDef: wr[0].first / 2, LastUse: wr[len(wr)-1].last / 2, Ranges: wr,
				})
			}
		}
		if ws[0].class == FloatClass {
			if crosses {
				return false
			}
			for i := range floatPool {
				if r := &floatPool[i]; fits(r) {
					promote(r.reg, true, &ra.Class[FloatClass].Promoted)
					return true
				}
			}
			return false
		}
		tryInt := func(callerSaved bool) bool {
			for i := range intPool {
				r := &intPool[i]
				if r.callerSaved != callerSaved {
					continue
				}
				if !r.callerSaved && !r.used && count < minThreshold {
					continue
				}
				if fits(r) {
					promote(r.reg, r.callerSaved, &ra.Class[IntClass].Promoted)
					return true
				}
			}
			return false
		}
		if !crosses {
			return tryInt(true) || tryInt(false)
		}
		return tryInt(false) || (count > saves && tryInt(true))
	}

	var leftover []int32
	for _, bd := range bundles {
		if !tryPlace(webs[bd.lo:bd.hi]) {
			for w := bd.lo; w < bd.hi; w++ {
				if webs[w].weight > 0 {
					leftover = append(leftover, w)
				}
			}
		}
	}
	slices.SortStableFunc(leftover, func(a, b int32) int { return cmp.Compare(webs[b].weight, webs[a].weight) })
	for _, w := range leftover {
		tryPlace(webs[w : w+1])
	}

	if fn.Out != nil {
		numParams := len(fn.Out.Params)
		var callerSaved [16]uint8
		pool := callerSaved[:0]
		for _, r := range target.IntPool {
			if r.CallerSaved {
				pool = append(pool, r.Reg)
			}
		}
		hintParamRegisters(ra.Class[IntClass].Promoted, numParams, target.ParamRegs, pool)
		hintParamRegisters(ra.Class[FloatClass].Promoted, numParams, target.ParamFloatRegs, target.FloatPool)
	}
	if HasCalls {
		ra.Spills = sp.scheduleSpills(ra.Class[IntClass].Promoted)
	}

	websOf := make([]int32, numVregs)
	for w := range webs {
		websOf[webs[w].vreg]++
	}
	for c := range ra.Class {
		ca := &ra.Class[c]
		ca.whole, ca.loc = physLocations(numVregs, ca.Promoted, websOf)
	}
	for _, r := range intPool {
		if !r.callerSaved && r.used {
			ra.CalleeSavedUsed[ra.NumCalleeSavedUsed] = r.reg
			ra.NumCalleeSavedUsed++
		}
	}
	return ra
}

// span is a closed interval of positions (see buildLiveRanges).
type span struct{ first, last int }

// poolReg is a physical register being packed by Analyze, with the positions
// where a value placed in it so far is live.
type poolReg struct {
	reg         uint8
	callerSaved bool
	used        bool
	occupied    ir.RegSet
}

// free reports whether none of the positions in rs is occupied.
func (r *poolReg) free(rs []span) bool {
	for _, s := range rs {
		if anySet(r.occupied, s.first, s.last) {
			return false
		}
	}
	return true
}

// take occupies the positions in rs.
func (r *poolReg) take(rs []span) {
	for _, s := range rs {
		setRange(r.occupied, s.first, s.last)
	}
	r.used = true
}

// setRange sets the bits [lo, hi] of set, a word at a time.
func setRange(set ir.RegSet, lo, hi int) {
	for w := lo >> 6; w <= hi>>6; w++ {
		bits := ^uint64(0)
		if w == lo>>6 {
			bits &= ^uint64(0) << (uint(lo) & 63)
		}
		if w == hi>>6 {
			bits &= ^uint64(0) >> (63 - uint(hi)&63)
		}
		set[w] |= bits
	}
}

// anySet reports whether set has a bit in [lo, hi], a word at a time.
func anySet(set ir.RegSet, lo, hi int) bool {
	for w := lo >> 6; w <= hi>>6; w++ {
		bits := set[w]
		if w == lo>>6 {
			bits &= ^uint64(0) << (uint(lo) & 63)
		}
		if w == hi>>6 {
			bits &= ^uint64(0) >> (63 - uint(hi)&63)
		}
		if bits != 0 {
			return true
		}
	}
	return false
}

// physLocations maps the virtual registers below numVregs to their locations. A register
// all of whose websOf[v] webs are promoted to one physical register gets it in whole
// (the common case, from the first placement pass); the others get the position ranges
// of their promoted webs with their registers, in ascending order.
func physLocations(numVregs int, promoted []Promoted, websOf []int32) (whole []uint8, loc [][]physSpan) {
	whole = make([]uint8, numVregs)
	count := make([]int32, numVregs)
	for v := range whole {
		whole[v] = NoPhys
	}
	split := false
	for _, p := range promoted {
		if count[p.Vreg] == 0 {
			whole[p.Vreg] = p.Phys
		} else if whole[p.Vreg] != p.Phys {
			whole[p.Vreg] = NoPhys - 1 // webs in different registers
		}
		count[p.Vreg]++
	}
	for v := range whole {
		if whole[v] != NoPhys && (whole[v] == NoPhys-1 || count[v] != websOf[v]) {
			whole[v] = NoPhys
			split = true
		} else if whole[v] == NoPhys {
			count[v] = 0
		}
	}
	loc = make([][]physSpan, numVregs)
	if !split {
		return whole, loc
	}
	n := make([]int32, numVregs+1)
	for _, p := range promoted {
		if whole[p.Vreg] == NoPhys {
			n[p.Vreg+1] += int32(len(p.Ranges))
		}
	}
	for v := range numVregs {
		n[v+1] += n[v]
	}
	flat := make([]physSpan, n[numVregs])
	for v := range loc {
		loc[v] = flat[n[v]:n[v]:n[v+1]]
	}
	for _, p := range promoted {
		if whole[p.Vreg] == NoPhys {
			for _, r := range p.Ranges {
				loc[p.Vreg] = append(loc[p.Vreg], physSpan{int32(r.first), int32(r.last), p.Phys})
			}
		}
	}
	for _, s := range loc {
		if len(s) > 1 {
			slices.SortFunc(s, func(a, b physSpan) int { return cmp.Compare(a.first, b.first) })
		}
	}
	return whole, loc
}

// web is one value of a virtual register: live ranges joined by the control flow that
// carries the value between them, so they must share a location. refs is the
// loop-weighted count of its references, and weight is refs for a register of one class
// (class) and 0 for a register that cannot be promoted.
type web struct {
	vreg   int32
	spans  []span
	refs   int
	weight int
	class  Class

	// spill is the cost of keeping the web right across the calls it crosses in a
	// caller-saved register, once planned (see spillPlanner).
	spill   spillPlan
	planned bool
}

// liveEdge records the range of register v that is live at a block boundary.
type liveEdge struct {
	v  int32
	id int32
}

// buildWebs returns the webs of the virtual registers below numVregs: their live ranges,
// split into the values they carry, with loop-weighted reference counts (instWeight[i]
// for each reference at instruction i).
//
// Live ranges are ascending, disjoint closed ranges of positions where a register holds
// a value that is still needed. Instruction i reads its operands at position 2i and
// writes its result at 2i+1. A read keeps its value through 2i+1, so a result never
// shares a register with an operand of the same instruction (emitters may write the
// result before reading every operand), and a result is written at 2i+1 even if it is
// never read. The ranges follow the CFG liveness, so they include loop-carried values
// and implicit zeros live from entry. A fused pair is emitted as one instruction at
// the second index, so the first one's operands are read there too, and its shift
// temporary has no range.
//
// Within a block a value's range is contiguous, so ranges only join across control-flow
// edges: a register's range live at the end of a block joins its range live at the start
// of each successor it is live into. Ranges get an id when created (a merge keeps the
// existing one), each block records the ids live at its start and end in ascending
// register order, and edges join them with a union-find.
func buildWebs(code []ir.Inst, fused []bool, cfg *ir.CFG, lv *ir.Liveness, numVregs int, instWeight []int32) []web {
	// Ranges live in flat arrays, numbered as created. Walking backwards, each register's
	// new range lies below its previous one: head[v] is the lowest so far, and up links a
	// range to the one above it.
	n := 2 * len(code)
	rFirst, rLast, up := make([]int32, 0, n), make([]int32, 0, n), make([]int32, 0, n)
	refs := make([]int, 0, n)
	head := make([]int32, numVregs)
	for v := range head {
		head[v] = -1
	}
	add := func(v int64, first, last int) int32 {
		if h := head[v]; h >= 0 && int(rFirst[h]) <= last+1 {
			rFirst[h] = min(rFirst[h], int32(first)) // overlaps or touches the next range
			return h
		}
		id := int32(len(rFirst))
		rFirst, rLast, up = append(rFirst, int32(first)), append(rLast, int32(last)), append(up, head[v])
		refs = append(refs, 0)
		head[v] = id
		return id
	}
	// The ranges live at each block's end and start, in ascending register order.
	var edges []liveEdge
	outAt := make([][2]int32, len(cfg.Blocks))
	inAt := make([][2]int32, len(cfg.Blocks))
	live := ir.NewRegSet(lv.NumRegs)
	for b := len(cfg.Blocks) - 1; b >= 0; b-- {
		blk := cfg.Blocks[b]
		start := 2 * blk.Start
		live.Copy(lv.LiveOut[b])
		outAt[b][0] = int32(len(edges))
		live.ForEach(func(v int64) {
			if v < int64(numVregs) {
				edges = append(edges, liveEdge{int32(v), add(v, start, 2*blk.End-1)})
			}
		})
		outAt[b][1] = int32(len(edges))
		for i := blk.End - 1; i >= blk.Start; i-- {
			inst := &code[i]
			w := int(instWeight[i])
			skipDst, tmp, skipArg := FusedTmpRefs(code, fused, i)
			if d := inst.Dst; !skipDst && d.Kind == ir.ArgReg && d.Value < int64(numVregs) {
				var id int32
				if live.Has(d.Value) {
					id = head[d.Value]
					rFirst[id] = int32(2*i + 1)
					live.Remove(d.Value)
				} else {
					id = add(d.Value, 2*i+1, 2*i+1)
				}
				refs[id] += w
			}
			readUntil := 2*i + 1
			if fused != nil && fused[i] {
				readUntil = 2*i + 3
			}
			for _, a := range inst.Args {
				if a.Kind != ir.ArgReg || a.Value >= int64(numVregs) || (skipArg && a == tmp) {
					continue
				}
				refs[add(a.Value, start, readUntil)] += w
				live.Add(a.Value)
			}
		}
		inAt[b][0] = int32(len(edges))
		live.ForEach(func(v int64) {
			if v < int64(numVregs) {
				edges = append(edges, liveEdge{int32(v), head[v]})
			}
		})
		inAt[b][1] = int32(len(edges))
	}

	parent := make([]int32, len(rFirst))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for b, blk := range cfg.Blocks {
		out := edges[outAt[b][0]:outAt[b][1]]
		for _, c := range blk.Succs {
			in := edges[inAt[c][0]:inAt[c][1]]
			for j, k := 0, 0; j < len(out) && k < len(in); {
				switch {
				case out[j].v < in[k].v:
					j++
				case out[j].v > in[k].v:
					k++
				default:
					parent[find(out[j].id)] = find(in[k].id)
					j, k = j+1, k+1
				}
			}
		}
	}

	// Number the webs in order of their first range (by register, then position), count
	// their ranges, and lay all spans out in one array.
	webOf := make([]int32, len(rFirst))
	for i := range webOf {
		webOf[i] = -1
	}
	var webs []web
	var counts []int32
	for v := range head {
		for id := head[v]; id >= 0; id = up[id] {
			root := find(id)
			if webOf[root] < 0 {
				webOf[root] = int32(len(webs))
				webs = append(webs, web{vreg: int32(v)})
				counts = append(counts, 0)
			}
			w := webOf[root]
			counts[w]++
			webs[w].refs += refs[id]
		}
	}
	flat := make([]span, len(rFirst))
	off := 0
	for w := range webs {
		webs[w].spans = flat[off : off : off+int(counts[w])]
		off += int(counts[w])
	}
	for v := range head {
		for id := head[v]; id >= 0; id = up[id] {
			w := webOf[find(id)]
			webs[w].spans = append(webs[w].spans, span{int(rFirst[id]), int(rLast[id])})
		}
	}
	return webs
}

// hintParamRegisters renames caller-saved registers in promoted so that promoted
// parameters sit in the register they arrive in (argRegs[v] for parameter v), which saves
// the prologue copy. The caller-saved registers of pool are interchangeable for every
// value placed in them, so exchanging two of them throughout changes nothing else. Only
// the web live at entry holds a parameter's incoming value; its register's later webs,
// and a parameter dead at entry, are not hinted.
func hintParamRegisters(promoted []Promoted, numParams int, argRegs, pool []uint8) {
	isParam := func(v int64) bool { return v < int64(numParams) && v < int64(len(argRegs)) }
	for i := range promoted {
		p := &promoted[i]
		if !p.CallerSaved || !isParam(p.Vreg) || !p.AtEntry() {
			continue
		}
		have, want := p.Phys, argRegs[p.Vreg]
		if have == want || !slices.Contains(pool, have) || !slices.Contains(pool, want) {
			continue // a scratch register, outside the pool
		}
		settled := false
		for j := range promoted {
			q := &promoted[j]
			if j != i && (q.Phys == have || q.Phys == want) && isParam(q.Vreg) && q.AtEntry() && argRegs[q.Vreg] == q.Phys {
				settled = true // another parameter already sits in its own register
				break
			}
		}
		if settled {
			continue
		}
		for j := range promoted {
			switch promoted[j].Phys {
			case have:
				promoted[j].Phys = want
			case want:
				promoted[j].Phys = have
			}
		}
	}
}

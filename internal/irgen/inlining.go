package irgen

import (
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

const (
	// MaxInlineInstructions is the maximum inlineSize of a callee function for it
	// to be considered a candidate for inlining.
	MaxInlineInstructions = 40

	// MaxInliningDepth is the maximum number of recursive inlining passes.
	MaxInliningDepth = 3

	// MaxRecursiveDepth is how many levels of a small self-recursive function's calls of
	// itself are inlined.
	MaxRecursiveDepth = 3

	// MaxRecursiveInstructions is the largest size, as inlineSize measures it, that
	// unrolling its recursion may give a function.
	MaxRecursiveInstructions = 300

	// MaxRecursiveGrowth is how many instructions, by the same measure, unrolling may
	// add to a module. Programs have a handful of such functions; the limit is for a
	// module made of them, which would otherwise take a hundred times its size to compile.
	MaxRecursiveGrowth = 1 << 16

	// MaxCallerFrameSlots is the upper limit on frame slots in a caller after inlining.
	MaxCallerFrameSlots = 512
)

// inlineSmallFunctions runs an inlining optimization pass across all functions in an ir.Module.
func inlineSmallFunctions(irMod *ir.Module, numImported int, opts Options) {
	if !opts.DisableInlining {
		for pass := 0; pass < MaxInliningDepth; pass++ {
			inlinedAny := false

			for callerIdx := numImported; callerIdx < len(irMod.Funcs); callerIdx++ {
				caller := &irMod.Funcs[callerIdx]
				if len(caller.Code) == 0 {
					continue
				}

				var sites []inlineSite
				for i, inst := range caller.Code {
					if inst.Kind != ir.InstCallStatic {
						continue
					}

					sym := inst.Args[0].SymbolID()
					calleeIdx := int(sym.Func())
					if calleeIdx == callerIdx {
						continue // Do not inline recursive self-calls in leaf pass
					}
					if calleeIdx < numImported || calleeIdx >= len(irMod.Funcs) {
						continue // Cannot inline host imports or out-of-bounds functions
					}

					callee := &irMod.Funcs[calleeIdx]
					if !isLeafCandidate(callee) {
						continue
					}

					if caller.Out.FrameSlots+callee.Out.FrameSlots > MaxCallerFrameSlots {
						continue
					}

					if site, ok := prepareInline(caller, i, callee); ok {
						sites = append(sites, site)
					}
				}
				if len(sites) > 0 {
					spliceInlines(caller, sites)
					inlinedAny = true
				}
			}

			if !inlinedAny {
				break
			}
		}
	}

	if !opts.DisableRecursiveInlining {
		inlineRecursiveSelfCalls(irMod, numImported)
	}
}

// inlineRecursiveSelfCalls unrolls small self-recursive functions: the function's own code
// replaces its calls of itself, and then the calls in those copies, for up to
// MaxRecursiveDepth levels while the result stays within MaxRecursiveInstructions.
func inlineRecursiveSelfCalls(irMod *ir.Module, numImported int) {
	growth := 0
	for fnIdx := numImported; fnIdx < len(irMod.Funcs); fnIdx++ {
		fn := &irMod.Funcs[fnIdx]
		if !isRecursiveCandidate(fn, fnIdx) {
			continue
		}

		original := cloneFunc(fn)
		size := inlineSize(original.Code)
		for level := 0; level < MaxRecursiveDepth; level++ {
			// A level is unrolled whole or not at all: every call left is then equally deep.
			var calls []int
			for i, inst := range fn.Code {
				if inst.Kind == ir.InstCallStatic {
					calls = append(calls, i)
				}
			}
			added := len(calls) * size
			if inlineSize(fn.Code)+added > MaxRecursiveInstructions || growth+added > MaxRecursiveGrowth ||
				fn.Out.FrameSlots+len(calls)*original.Out.FrameSlots > MaxCallerFrameSlots {
				break
			}
			sites := make([]inlineSite, 0, len(calls))
			for _, i := range calls {
				if site, ok := prepareInline(fn, i, original); ok {
					sites = append(sites, site)
				}
			}
			if len(sites) == 0 {
				break
			}
			spliceInlines(fn, sites)
			growth += added
		}
	}
}

// inlineSize measures code against the inlining thresholds. A conditional jump or Set counts
// as two instructions, the compare and branch (or setcc) it emits, which is also what it
// was in the IR before comparisons were fused into their consumers. A select counts as
// three: a compare, a move and a conditional move.
func inlineSize(code []ir.Inst) int {
	n := len(code)
	for i := range code {
		switch k := code[i].Kind; {
		case k.IsCondJump() || k.IsSet():
			n++
		case k.IsSelect():
			n += 2
		}
	}
	return n
}

// isRecursiveCandidate checks if fn is a small self-recursive function suitable for unrolling.
func isRecursiveCandidate(fn *ir.Func, fnIdx int) bool {
	if fn == nil || len(fn.Code) == 0 || inlineSize(fn.Code) > 30 {
		return false
	}
	if len(fn.Out.Results) > 1 {
		return false
	}

	numSelfCalls := 0
	for _, inst := range fn.Code {
		switch inst.Kind {
		case ir.InstCallIndirect, ir.InstCallHost, ir.InstJumpTable:
			return false
		case ir.InstCallStatic:
			sym := inst.Args[0].SymbolID()
			if int(sym.Func()) != fnIdx {
				return false // Only functions whose calls are strictly self-recursive
			}
			if inst.Flags.IsTailCall() {
				// Unrolled, the copy's call would no longer be followed by the return,
				// and a tail recursion would use a frame every second level.
				return false
			}
			numSelfCalls++
		}
	}

	return numSelfCalls > 0 && numSelfCalls <= 4
}

func cloneFunc(fn *ir.Func) *ir.Func {
	codeCopy := make([]ir.Inst, len(fn.Code))
	for i, inst := range fn.Code {
		argsCopy := make([]ir.Arg, len(inst.Args))
		copy(argsCopy, inst.Args)
		codeCopy[i] = inst
		codeCopy[i].Args = argsCopy
	}
	outCopy := *fn.Out
	return &ir.Func{
		Code:      codeCopy,
		NumLocals: fn.NumLocals,
		RegClass:  append([]ir.RegClass(nil), fn.RegClass...),
		Out:       &outCopy,
	}
}

// isLeafCandidate returns true if callee is a non-call leaf function within size thresholds.
func isLeafCandidate(fn *ir.Func) bool {
	if fn == nil || len(fn.Code) == 0 || inlineSize(fn.Code) > MaxInlineInstructions {
		return false
	}
	if len(fn.Out.Results) > 1 {
		return false
	}

	for _, inst := range fn.Code {
		switch inst.Kind {
		case ir.InstCallStatic, ir.InstCallIndirect, ir.InstCallHost, ir.InstJumpTable:
			return false
		}
	}

	return true
}

// usesVectors reports whether code contains any 128-bit vector instruction.
func usesVectors(code []ir.Inst) bool {
	for _, inst := range code {
		if inst.Kind >= ir.InstV128Const || inst.Kind == ir.InstV128Ret {
			return true
		}
	}
	return false
}

func movInstForType(t wasm.ValType) ir.InstKind {
	switch t {
	case wasm.ValTypeI32, wasm.ValTypeF32:
		return ir.InstI32Mov
	case wasm.ValTypeI64, wasm.ValTypeF64, wasm.ValTypeFuncRef, wasm.ValTypeExternRef:
		return ir.InstI64Mov
	case wasm.ValTypeV128:
		return ir.InstV128Mov
	default:
		return ir.InstI64Mov
	}
}

// retInstForType returns the return instruction for a result of type t.
func retInstForType(t wasm.ValType) ir.InstKind {
	switch t {
	case wasm.ValTypeI32:
		return ir.InstI32Ret
	case wasm.ValTypeI64, wasm.ValTypeFuncRef, wasm.ValTypeExternRef:
		return ir.InstI64Ret
	case wasm.ValTypeF32:
		return ir.InstF32Ret
	case wasm.ValTypeF64:
		return ir.InstF64Ret
	default:
		return ir.InstV128Ret
	}
}

// inlineSite is a call site prepared for inlining: code replaces the call at callIdx,
// with every branch target relative to the start of code (len(code) is the instruction
// after it).
type inlineSite struct {
	callIdx      int
	code         []ir.Inst
	earlyReturns bool // some branch in code targets len(code)
}

// prepareInline builds the inlined body of callee for the call at caller.Code[callIdx],
// allocating the caller frame slots it needs. It reads but does not change caller.Code.
func prepareInline(caller *ir.Func, callIdx int, callee *ir.Func) (inlineSite, bool) {
	callInst := caller.Code[callIdx]
	paramArgs := callInst.Args[1:]
	calleeParams := callee.Out.Params
	callerDst := callInst.Dst

	hasResult := len(callee.Out.Results) > 0
	var resultType wasm.ValType
	if hasResult {
		resultType = callee.Out.Results[0]
	}

	// Identify which callee parameters are mutated in the body
	paramCount := len(calleeParams)
	mutated := make([]bool, paramCount)
	for _, inst := range callee.Code {
		if inst.Dst.Kind == ir.ArgReg && inst.Dst.Value < int64(paramCount) {
			mutated[inst.Dst.Value] = true
		}
	}

	// Declared callee locals start at zero on every call. Once inlined they live in fresh
	// caller slots that nothing re-zeroes (and which slot compression treats as temps), so
	// each one that may be read before written gets an explicit zeroing move. Vector code is
	// declined rather than zeroed, since local types are not recorded in the IR.
	var zeroLocals []int64
	entryLive := ir.ComputeLiveness(callee.Code, ir.BuildCFG(callee.Code)).LiveIn[0]
	for r := paramCount; r < callee.NumLocals; r++ {
		if int(r>>6) < len(entryLive) && entryLive.Has(int64(r)) {
			zeroLocals = append(zeroLocals, int64(r))
		}
	}
	if len(zeroLocals) > 0 && usesVectors(callee.Code) {
		return inlineSite{}, false
	}

	// Build register mapping
	regBase := caller.Out.FrameSlots
	allocatedSlots := 0
	regMap := make(map[int64]ir.Arg, callee.Out.FrameSlots)
	var newClasses []ir.RegClass // classes of the caller slots allocated below
	var paramSetup []ir.Inst

	for p := 0; p < paramCount; p++ {
		arg := paramArgs[p]
		if !mutated[p] && arg.Kind == ir.ArgReg {
			// Read-only parameter passed as register: alias directly!
			regMap[int64(p)] = arg
		} else {
			// Allocate new register in caller and copy argument into it
			callerReg := regBase + allocatedSlots
			allocatedSlots++
			dstArg := ir.Arg{Kind: ir.ArgReg, Value: int64(callerReg)}
			newClasses = append(newClasses, ir.ClassOf(calleeParams[p]))
			regMap[int64(p)] = dstArg

			paramSetup = append(paramSetup, ir.Inst{
				Kind: movInstForType(calleeParams[p]),
				Dst:  dstArg,
				Args: []ir.Arg{arg},
			})
		}
	}

	for r := paramCount; r < callee.Out.FrameSlots; r++ {
		callerReg := regBase + allocatedSlots
		allocatedSlots++
		regMap[int64(r)] = ir.Arg{Kind: ir.ArgReg, Value: int64(callerReg)}
		newClasses = append(newClasses, callee.Class(int64(r)))
	}

	caller.Out.FrameSlots = regBase + allocatedSlots
	for len(caller.RegClass) < regBase {
		caller.RegClass = append(caller.RegClass, ir.RegUnknown)
	}
	caller.RegClass = append(caller.RegClass[:regBase], newClasses...)

	for _, r := range zeroLocals {
		paramSetup = append(paramSetup, ir.Inst{
			Kind: ir.InstI64Mov,
			Dst:  regMap[r],
			Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 0}},
		})
	}

	// Translate callee instructions
	setupCount := len(paramSetup)
	calleeIdxToInlinedIdx := make([]int, len(callee.Code))
	var body []ir.Inst
	earlyReturnIndices := make([]int, 0, 2)

	for cIdx := 0; cIdx < len(callee.Code); cIdx++ {
		inst := callee.Code[cIdx]
		calleeIdxToInlinedIdx[cIdx] = setupCount + len(body)

		if inst.Kind.IsRet() {
			isLast := (cIdx == len(callee.Code)-1)
			if hasResult && len(inst.Args) > 0 && callerDst.Kind != 0 {
				retArg := inst.Args[0]
				if retArg.Kind == ir.ArgReg {
					retArg = regMap[retArg.Value]
				}
				body = append(body, ir.Inst{
					Kind: movInstForType(resultType),
					Dst:  callerDst,
					Args: []ir.Arg{retArg},
				})
			}
			if !isLast {
				// Early return: jump to end of inlined block
				earlyReturnIndices = append(earlyReturnIndices, setupCount+len(body))
				body = append(body, ir.Inst{
					Kind: ir.InstJump,
					Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 0}}, // placeholder
				})
			}
			continue
		}

		newInst := inst
		if newInst.Dst.Kind == ir.ArgReg {
			newInst.Dst = regMap[newInst.Dst.Value]
		}
		newArgs := make([]ir.Arg, len(newInst.Args))
		copy(newArgs, newInst.Args)
		for aIdx, a := range newArgs {
			if a.Kind == ir.ArgReg {
				newArgs[aIdx] = regMap[a.Value]
			}
		}
		newInst.Args = newArgs
		body = append(body, newInst)
	}

	code := append(paramSetup, body...)
	n := len(code)

	// Make branch targets relative to the start of code: early returns jump past its
	// end, callee branches go to the inlined copy of their target.
	early := make([]bool, n)
	for _, idx := range earlyReturnIndices {
		early[idx] = true
		code[idx].Args[0].Value = int64(n)
	}
	remap := func(t int64) int64 {
		if t >= 0 && t < int64(len(calleeIdxToInlinedIdx)) {
			return int64(calleeIdxToInlinedIdx[t])
		}
		return int64(n)
	}
	for i := setupCount; i < n; i++ {
		inst := &code[i]
		switch {
		case early[i]:
		case inst.Kind == ir.InstJumpTable:
			for a := 1; a < len(inst.Args); a++ {
				inst.Args[a].Value = remap(inst.Args[a].Value)
			}
		case inst.Kind.IsJump() && len(inst.Args) > 0:
			inst.Args[0].Value = remap(inst.Args[0].Value)
		}
	}
	return inlineSite{callIdx: callIdx, code: code, earlyReturns: len(earlyReturnIndices) > 0}, true
}

// spliceInlines replaces each site's call with its prepared code in one pass over the
// caller, remapping the caller's own branches (a branch to a call lands on the start of
// its inlined code) and refreshing jump-target flags. sites are in increasing callIdx.
func spliceInlines(caller *ir.Func, sites []inlineSite) {
	n := len(caller.Code)
	oldToNew := make([]int64, n+1)
	pos, si := 0, 0
	for j := 0; j < n; j++ {
		oldToNew[j] = int64(pos)
		if si < len(sites) && sites[si].callIdx == j {
			pos += len(sites[si].code)
			si++
		} else {
			pos++
		}
	}
	oldToNew[n] = int64(pos)
	remap := func(t int64) int64 {
		if t >= 0 && t <= int64(n) {
			return oldToNew[t]
		}
		return t
	}

	newCode := make([]ir.Inst, 0, pos+1)
	needRet := false
	si = 0
	for j := 0; j < n; j++ {
		if si < len(sites) && sites[si].callIdx == j {
			site := sites[si]
			si++
			start := int64(len(newCode))
			for _, inst := range site.code {
				switch {
				case inst.Kind == ir.InstJumpTable:
					for a := 1; a < len(inst.Args); a++ {
						inst.Args[a].Value += start
					}
				case inst.Kind.IsJump() && len(inst.Args) > 0:
					inst.Args[0].Value += start
				}
				newCode = append(newCode, inst)
			}
			if site.earlyReturns && len(newCode) == pos {
				needRet = true // early returns jump past the end of the function
			}
			continue
		}
		inst := caller.Code[j]
		switch {
		case inst.Kind == ir.InstJumpTable:
			args := append([]ir.Arg(nil), inst.Args...)
			for a := 1; a < len(args); a++ {
				args[a].Value = remap(args[a].Value)
			}
			inst.Args = args
		case inst.Kind.IsJump() && len(inst.Args) > 0:
			args := append([]ir.Arg(nil), inst.Args...)
			args[0].Value = remap(args[0].Value)
			inst.Args = args
		}
		newCode = append(newCode, inst)
	}
	if needRet {
		newCode = append(newCode, ir.Inst{Kind: ir.InstRet})
	}

	for i := range newCode {
		newCode[i].Flags.SetJumpTarget(false)
	}
	var targets []int
	for i := range newCode {
		targets = newCode[i].BranchTargets(targets[:0])
		for _, t := range targets {
			if t >= 0 && t < len(newCode) {
				newCode[t].Flags.SetJumpTarget(true)
			}
		}
	}
	caller.Code = newCode
}

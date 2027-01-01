package irgen

import (
	"bytes"
	"fmt"
	"github.com/hxkhan/max/internal/ir"
	"slices"

	. "github.com/hxkhan/max/internal/wasm"
)

type cmpOp int

const (
	cmpEq cmpOp = iota
	cmpNe
	cmpLtS
	cmpLtU
	cmpGtS
	cmpGtU
	cmpLeS
	cmpLeU
	cmpGeS
	cmpGeU
)

type operandKind int

const (
	opReg operandKind = iota
	opConst
	opCmp
)

type operand struct {
	kind  operandKind
	vType ValType
	// anyType marks a value of unreachable code that nothing has given a type
	// yet: one popped from below what the code pushed, or selected among two
	// such. It has whichever type its user wants.
	anyType       bool
	reg           int64
	val           int64
	cmp           cmpOp
	cmpIs64       bool
	cmpA          ir.Arg
	cmpB          ir.Arg
	isBlockResult bool
}

type ctrlKind int

const (
	ctrlBlock ctrlKind = iota
	ctrlLoop
	ctrlIf
	ctrlFunction
)

type ctrlFrame struct {
	kind       ctrlKind
	labelID    int
	endLabelID int
	elseLabel  int
	hasElse    bool
	stackDepth int
	hasResult  bool
	resultType ValType
	resultReg  ir.Arg
	// multi marks a block with parameters or several results, or a function with
	// several results, whose label values live in the registers of their stack
	// positions (see irgen_multi.go); params and results are its types, and ifParams
	// the parameters of an if, which its else arm starts with.
	multi    bool
	params   []ValType
	results  []ValType
	ifParams []operand
	// unreachable records whether the current position in the frame is unreachable.
	unreachable bool
	// endReachable records whether a path reaching the frame's end label has been seen:
	// a branch to it, or (for an if) a then arm that falls through. Only if frames use
	// it; at their end, the else arm's fall-through is the remaining path.
	endReachable bool
}

type unresolvedBranch struct {
	instIndex int
	argIndex  int
	labelID   int
}

// GenerateModule translates a parsed Module into an executable ir.Module: it checks
// the module's index references, generates a stub for each imported function and the
// code of each local one, inlines small functions, then optimizes each function's code
// and compresses its frame.
func GenerateModule(st *ir.State, mod *Module, opts Options) (_ *ir.Module, err error) {
	// Validation failures inside a function are returned by generate; any other panic
	// in irgen's passes (inlining, compaction, slot compression) is a compiler bug.
	defer ir.RecoverInternal("irgen", &err)
	if err := validateModule(mod); err != nil {
		return nil, err
	}

	importedFuncs := mod.ImportedFuncs()
	totalFuncs := len(importedFuncs) + len(mod.Functions)
	irMod := &ir.Module{
		Name:  mod.Name,
		Out:   st.NewModule(mod.Name),
		Funcs: make([]ir.Func, totalFuncs),
	}
	irMod.Out.Funcs = make([]ir.CompiledFunc, totalFuncs)
	irMod.Out.Types = make([]FuncType, len(mod.Types))
	copy(irMod.Out.Types, mod.Types)
	names := funcNames(mod)

	for i, imp := range importedFuncs {
		if err := genHostStub(st, irMod, mod, i, imp, names[i]); err != nil {
			return nil, err
		}
	}
	if len(mod.Functions) != len(mod.Codes) {
		return nil, fmt.Errorf("function and code section have inconsistent lengths")
	}
	if err := genLocalFuncs(st, irMod, mod, names); err != nil {
		return nil, err
	}
	inlineSmallFunctions(irMod, len(importedFuncs), opts)
	if err := optimizeFuncs(irMod, len(importedFuncs), opts); err != nil {
		return nil, err
	}
	return irMod, nil
}

// validateModule checks the module-level index references: the start function and its
// signature, the element and data segments, and the exports. Only one
// memory is supported. It also records the functions ref.func may name.
func validateModule(mod *Module) error {
	totalFuncs := len(mod.ImportedFuncs()) + len(mod.Functions)
	for _, imp := range mod.ImportedFuncs() {
		if int(imp.Desc.TypeIndex) >= len(mod.Types) {
			return fmt.Errorf("unknown type %d", imp.Desc.TypeIndex)
		}
	}
	for _, typeIdx := range mod.Functions {
		if int(typeIdx) >= len(mod.Types) {
			return fmt.Errorf("unknown type %d", typeIdx)
		}
	}
	if mod.StartFunc != nil {
		startIdx := *mod.StartFunc
		if int(startIdx) >= totalFuncs {
			return fmt.Errorf("unknown function %d: start function index out of range", startIdx)
		}
		sig, err := mod.FunctionType(startIdx)
		if err != nil {
			return fmt.Errorf("unknown function %d: %w", startIdx, err)
		}
		if len(sig.Params) > 0 || len(sig.Results) > 0 {
			return fmt.Errorf("start function %d must be nullary (params=%d, results=%d)", startIdx, len(sig.Params), len(sig.Results))
		}
	}

	if mod.NumMemories() > 1 {
		return fmt.Errorf("multiple memories")
	}

	// The functions ref.func may name are those the module mentions outside its code.
	mod.DeclaredFuncs = make(map[uint32]struct{})
	for _, seg := range mod.ElementSegments {
		if seg.Mode == ElemActive {
			t, err := mod.TableType(seg.TableIndex)
			if err != nil {
				return fmt.Errorf("unknown table %d", seg.TableIndex)
			}
			if ValType(t.ElemType) != seg.ElemType {
				return fmt.Errorf("type mismatch: element segment of %v for a table of %v", seg.ElemType, ValType(t.ElemType))
			}
		}
		for _, el := range seg.Elements {
			switch {
			case el == ElemNull:
			case el&ElemGlobal != 0:
				gt, err := mod.GlobalType(el &^ ElemGlobal)
				if err != nil {
					return fmt.Errorf("unknown global %d", el&^ElemGlobal)
				}
				if gt.Type != seg.ElemType {
					return fmt.Errorf("type mismatch: element segment of %v has an element of %v", seg.ElemType, gt.Type)
				}
			default:
				if int(el) >= totalFuncs {
					return fmt.Errorf("unknown function %d", el)
				}
				if seg.ElemType != ValTypeFuncRef {
					return fmt.Errorf("type mismatch: element segment of %v has a function", seg.ElemType)
				}
				mod.DeclaredFuncs[el] = struct{}{}
			}
		}
	}
	for _, gl := range mod.Globals {
		if gl.InitFunc != nil {
			if int(*gl.InitFunc) >= totalFuncs {
				return fmt.Errorf("unknown function %d", *gl.InitFunc)
			}
			mod.DeclaredFuncs[*gl.InitFunc] = struct{}{}
		}
	}
	for _, exp := range mod.Exports {
		if exp.Kind == ExternalKindFunc {
			mod.DeclaredFuncs[exp.Index] = struct{}{}
		}
	}

	for _, data := range mod.DataSegments {
		if !data.Passive && int(data.MemIndex) >= mod.NumMemories() {
			return fmt.Errorf("unknown memory %d", data.MemIndex)
		}
	}

	for _, exp := range mod.Exports {
		switch exp.Kind {
		case ExternalKindFunc:
			if int(exp.Index) >= totalFuncs {
				return fmt.Errorf("unknown function %d", exp.Index)
			}
		case ExternalKindTable:
			if int(exp.Index) >= mod.NumTables() {
				return fmt.Errorf("unknown table %d", exp.Index)
			}
		case ExternalKindMemory:
			if int(exp.Index) >= mod.NumMemories() {
				return fmt.Errorf("unknown memory %d", exp.Index)
			}
		case ExternalKindGlobal:
			if int(exp.Index) >= mod.NumGlobals() {
				return fmt.Errorf("unknown global %d", exp.Index)
			}
		}
	}
	return nil
}

// funcNames returns the name of every function: its name section entry, else its export
// name, else module.name for an import and func$i for local function i.
func funcNames(mod *Module) []string {
	importedFuncs := mod.ImportedFuncs()
	numImported := len(importedFuncs)
	numLocal := len(mod.Functions)
	totalFuncs := numImported + numLocal
	funcNames := make([]string, totalFuncs)
	for i, imp := range importedFuncs {
		funcNames[i] = fmt.Sprintf("%s.%s", imp.Module, imp.Name)
	}
	for i := 0; i < numLocal; i++ {
		funcNames[numImported+i] = fmt.Sprintf("func$%d", i)
	}
	for _, exp := range mod.Exports {
		if exp.Kind == ExternalKindFunc && int(exp.Index) < totalFuncs {
			funcNames[exp.Index] = exp.Name
		}
	}
	for idx, name := range mod.FuncNames {
		if int(idx) < totalFuncs {
			funcNames[idx] = name
		}
	}
	return funcNames
}

// genHostStub generates function i, which imports imp: a call into the host that
// returns the host's result.
func genHostStub(st *ir.State, irMod *ir.Module, mod *Module, i int, imp Import, name string) error {
	typeIdx := imp.Desc.TypeIndex
	if int(typeIdx) >= len(mod.Types) {
		return fmt.Errorf("unknown type %d", typeIdx)
	}
	sig := mod.Types[typeIdx]
	// A call Go makes carries its values in 64-bit words.
	if slices.Contains(sig.Params, ValTypeV128) || slices.Contains(sig.Results, ValTypeV128) {
		return fmt.Errorf("import %s.%s: an imported function with v128 values is not supported", imp.Module, imp.Name)
	}

	fn := &irMod.Funcs[i]
	out := &irMod.Out.Funcs[i]
	out.Name = name
	out.Params = sig.Params
	out.Results = sig.Results
	out.ID = ir.NewSymbolID(irMod.Out.ID, uint32(i))
	fn.Out = out

	paramCount := len(sig.Params)
	paramArgs := make([]ir.Arg, paramCount)
	for p := 0; p < paramCount; p++ {
		paramArgs[p] = ir.Arg{Kind: ir.ArgReg, Value: int64(p)}
	}
	callArgs := make([]ir.Arg, 2+paramCount)
	callArgs[0] = ir.Arg{Kind: ir.ArgIntConst, Value: int64(i)} // the import, patched to the host function (ir.PatchHostFunc)
	callArgs[1] = ir.Arg{Kind: ir.ArgIntConst, Value: int64(typeIdx)}
	copy(callArgs[2:], paramArgs)

	// The stub returns several results as any function does: the first in a register,
	// the others in its frame just above the parameters. The call leaves those above the
	// stub's frame, so they are loaded into registers past the result slots and stored.
	nres := len(sig.Results)
	extra := max(nres-1, 0)
	var dst ir.Arg
	if nres > 0 {
		dst = ir.Arg{Kind: ir.ArgReg, Value: int64(paramCount + extra)}
	}

	fn.Code = append(fn.Code, ir.Inst{
		Kind: ir.InstCallHost,
		Dst:  dst,
		Args: callArgs,
	})
	for k := 1; k < nres; k++ {
		fn.Code = append(fn.Code, ir.Inst{
			Kind: ir.InstCallResult,
			Dst:  ir.Arg{Kind: ir.ArgReg, Value: int64(paramCount + extra + k)},
			Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: resultSlot(paramCount, k)}, {Kind: ir.ArgIntConst, Value: int64(sig.Results[k])}},
		})
	}
	for k := 1; k < nres; k++ {
		fn.Code = append(fn.Code, ir.Inst{
			Kind: ir.InstResultStore,
			Args: []ir.Arg{
				{Kind: ir.ArgIntConst, Value: resultSlot(paramCount, k)},
				{Kind: ir.ArgReg, Value: int64(paramCount + extra + k)},
				{Kind: ir.ArgIntConst, Value: int64(sig.Results[k])},
			},
		})
	}

	if len(sig.Results) == 0 {
		fn.Code = append(fn.Code, ir.Inst{Kind: ir.InstRet})
	} else {
		switch sig.Results[0] {
		case ValTypeI32:
			fn.Code = append(fn.Code, ir.Inst{Kind: ir.InstI32Ret, Args: []ir.Arg{dst}})
		case ValTypeI64, ValTypeFuncRef, ValTypeExternRef:
			fn.Code = append(fn.Code, ir.Inst{Kind: ir.InstI64Ret, Args: []ir.Arg{dst}})
		case ValTypeF32:
			fn.Code = append(fn.Code, ir.Inst{Kind: ir.InstF32Ret, Args: []ir.Arg{dst}})
		case ValTypeF64:
			fn.Code = append(fn.Code, ir.Inst{Kind: ir.InstF64Ret, Args: []ir.Arg{dst}})
		}
	}
	fn.NumLocals = paramCount + extra
	fn.Out.FrameSlots = paramCount + extra + max(nres, 1)
	fn.RegClass = make([]ir.RegClass, fn.Out.FrameSlots)
	for p, t := range sig.Params {
		fn.RegClass[p] = ir.ClassOf(t)
	}
	for k := range extra {
		fn.RegClass[paramCount+k] = ir.RegInt // a result slot, which no instruction names
	}
	for k, t := range sig.Results {
		fn.RegClass[paramCount+extra+k] = ir.ClassOf(t)
	}
	return nil
}

// genLocalFuncs generates the code of every local function, concurrently: generation
// reads the Wasm module and writes only its own function. Each function collects its own
// vector constants, merged into the module's pool in function order afterwards.
func genLocalFuncs(st *ir.State, irMod *ir.Module, mod *Module, funcNames []string) error {
	numImported := len(mod.ImportedFuncs())
	numLocal := len(mod.Functions)
	vectors := make([][][16]byte, numLocal)
	err := parallelFuncs(numLocal, "irgen", func(localIdx int) error {
		funcIdx := numImported + localIdx
		fn := &irMod.Funcs[funcIdx]
		out := &irMod.Out.Funcs[funcIdx]
		out.Name = funcNames[funcIdx]

		typeIdx := mod.Functions[localIdx]
		if int(typeIdx) >= len(mod.Types) {
			return fmt.Errorf("unknown type %d", typeIdx)
		}
		sig := mod.Types[typeIdx]
		out.Params = sig.Params
		out.Results = sig.Results
		out.ID = ir.NewSymbolID(irMod.Out.ID, uint32(funcIdx))
		fn.Out = out

		gen := &funcGen{
			mod:         mod,
			funcIdx:     funcIdx,
			sig:         sig,
			code:        mod.Codes[localIdx],
			irMod:       irMod,
			state:       st,
			label2index: make(map[int]int),
		}
		if err := gen.generate(fn); err != nil {
			return fmt.Errorf("generate func %s (idx %d): %w", out.Name, funcIdx, err)
		}
		vectors[localIdx] = gen.vectors
		return nil
	})
	if err != nil {
		return err
	}
	for localIdx, vs := range vectors {
		if len(vs) > 0 {
			mergeVectorConstants(irMod, &irMod.Funcs[numImported+localIdx], vs)
		}
	}
	return nil
}

// optimizeFuncs eliminates jumps to returns, compacts the code and, unless disabled,
// compresses the frame slots of every local function, concurrently.
func optimizeFuncs(irMod *ir.Module, numImported int, opts Options) error {
	numLocal := len(irMod.Funcs) - numImported
	return parallelFuncs(numLocal, "irgen", func(localIdx int) error {
		fn := &irMod.Funcs[numImported+localIdx]
		optimizeJumpToReturn(fn)
		compactCode(fn)
		if !opts.DisableSlotReuse {
			compressFuncSlots(fn)
		}
		return nil
	})
}

// mergeVectorConstants adds the vector constants fn collected, vs, to the module's pool
// and renumbers fn's references to them. Merging functions in order builds the same
// pool as allocating each constant in the module while generating serially.
func mergeVectorConstants(irMod *ir.Module, fn *ir.Func, vs [][16]byte) {
	index := make([]int64, len(vs))
	for i, v := range vs {
		index[i] = irMod.AllocVectorConstant(v).Value
	}
	for i := range fn.Code {
		for j, a := range fn.Code[i].Args {
			if a.Kind == ir.ArgV128Const {
				fn.Code[i].Args[j].Value = index[a.Value]
			}
		}
	}
}

func isMovInst(k ir.InstKind) bool {
	switch k {
	case ir.InstI32Mov, ir.InstI64Mov, ir.InstV128Mov:
		return true
	default:
		return false
	}
}

// optimizeJumpToReturn replaces jumps to a return with the return itself. When the
// jump is preceded by a move into the returned register (r = mov src; jump L; L: ret r),
// the move becomes "ret src" and the jump a dead self-move, which compactCode removes.
func optimizeJumpToReturn(fn *ir.Func) {
	if len(fn.Code) < 2 {
		return
	}
	for i := 1; i < len(fn.Code); i++ {
		inst := &fn.Code[i]
		if inst.Kind != ir.InstJump || len(inst.Args) == 0 {
			continue
		}
		target := int(inst.Args[0].Value)
		if target < 0 || target >= len(fn.Code) {
			continue
		}
		targetInst := fn.Code[target]
		if !targetInst.Kind.IsRet() {
			continue
		}
		prev := &fn.Code[i-1]
		if len(targetInst.Args) > 0 && targetInst.Args[0].Kind == ir.ArgReg && !inst.Flags.IsJumpTarget() &&
			isMovInst(prev.Kind) && prev.Dst.Kind == ir.ArgReg && prev.Dst.Value == targetInst.Args[0].Value && len(prev.Args) > 0 {
			src := prev.Args[0]
			prev.Kind = targetInst.Kind
			prev.Dst = ir.Arg{}
			prev.Args = []ir.Arg{src}

			if targetInst.Kind == ir.InstI32Ret || targetInst.Kind == ir.InstF32Ret {
				inst.Kind = ir.InstI32Mov
			} else if targetInst.Kind == ir.InstI64Ret || targetInst.Kind == ir.InstF64Ret {
				inst.Kind = ir.InstI64Mov
			} else {
				inst.Kind = ir.InstV128Mov
			}
			inst.Dst = src
			inst.Args = []ir.Arg{src}
			continue
		}
		// Return directly instead of jumping to the return.
		inst.Kind = targetInst.Kind
		inst.Args = append([]ir.Arg(nil), targetInst.Args...)
	}
}

// compactCode removes unreachable instructions and self-moves (r = mov r, left by
// inlining and by result moves whose value already sits in place), remapping branches.
func compactCode(fn *ir.Func) {
	if len(fn.Code) == 0 {
		return
	}

	reachable := make([]bool, len(fn.Code))
	reachable[0] = true
	queue := []int{0}

	for len(queue) > 0 {
		idx := queue[0]
		queue = queue[1:]
		inst := fn.Code[idx]

		// Fallthrough to next instruction if not an unconditional terminator
		if !inst.Kind.IsTerminator() {
			next := idx + 1
			if next < len(fn.Code) && !reachable[next] {
				reachable[next] = true
				queue = append(queue, next)
			}
		}

		// Branch targets
		if inst.Kind.IsBranch() {
			if inst.Kind == ir.InstJumpTable {
				for _, arg := range inst.Args[1:] {
					target := int(arg.Value)
					if target >= 0 && target < len(fn.Code) && !reachable[target] {
						reachable[target] = true
						queue = append(queue, target)
					}
				}
			} else if len(inst.Args) > 0 {
				target := int(inst.Args[0].Value)
				if target >= 0 && target < len(fn.Code) && !reachable[target] {
					reachable[target] = true
					queue = append(queue, target)
				}
			}
		}
	}

	isSelfMove := func(inst *ir.Inst) bool {
		return isMovInst(inst.Kind) && inst.Dst.Kind == ir.ArgReg && len(inst.Args) == 1 && inst.Args[0] == inst.Dst
	}
	changed := false
	for i, r := range reachable {
		if !r || isSelfMove(&fn.Code[i]) {
			changed = true
			break
		}
	}
	if !changed {
		return
	}

	// Compact. A removed self-move falls through, so a branch to it is remapped to the
	// next kept instruction (the index the next appended instruction will get).
	oldToNew := make([]int, len(fn.Code))
	newCode := make([]ir.Inst, 0, len(fn.Code))
	for i, r := range reachable {
		switch {
		case !r:
			oldToNew[i] = -1
		case isSelfMove(&fn.Code[i]):
			oldToNew[i] = len(newCode)
		default:
			oldToNew[i] = len(newCode)
			newCode = append(newCode, fn.Code[i])
		}
	}

	// Remap jump target arguments and refresh JumpTarget flags
	for i := range newCode {
		newCode[i].Flags.SetJumpTarget(false)
	}

	for i := range newCode {
		inst := &newCode[i]
		if inst.Kind.IsBranch() {
			if inst.Kind == ir.InstJumpTable {
				for j := 1; j < len(inst.Args); j++ {
					oldTarget := int(inst.Args[j].Value)
					newTarget := oldToNew[oldTarget]
					inst.Args[j].Value = int64(newTarget)
					newCode[newTarget].Flags.SetJumpTarget(true)
				}
			} else if len(inst.Args) > 0 {
				oldTarget := int(inst.Args[0].Value)
				newTarget := oldToNew[oldTarget]
				inst.Args[0].Value = int64(newTarget)
				newCode[newTarget].Flags.SetJumpTarget(true)
			}
		}
	}

	fn.Code = newCode
}

type funcGen struct {
	mod     *Module
	funcIdx int
	sig     FuncType
	code    FuncCode
	irMod   *ir.Module
	state   *ir.State

	out         []ir.Inst
	st          []operand
	ctrlStack   []ctrlFrame
	unresolved  []unresolvedBranch
	label2index map[int]int
	labelSeq    int

	tmpBase  int
	maxSlots int

	// funcUnreachable records whether the end of the function body is unreachable.
	funcUnreachable bool

	// lastCallResults are the result types of the callee of the last call genCall lowered.
	lastCallResults []ValType

	// vectors are the function's vector constants; an ArgV128Const indexes them until
	// mergeVectorConstants moves them into the module's pool.
	vectors [][16]byte
}

// allocVector returns the argument for vector constant val, deduplicated within the
// function.
func (g *funcGen) allocVector(val [16]byte) ir.Arg {
	idx := slices.Index(g.vectors, val)
	if idx < 0 {
		idx = len(g.vectors)
		g.vectors = append(g.vectors, val)
	}
	return ir.Arg{Kind: ir.ArgV128Const, Value: int64(idx)}
}

func (g *funcGen) nextLabel() int {
	g.labelSeq++
	return g.labelSeq
}

// tmpSlot returns the temp slot for a value of type t at stack position pos. Each
// position has one slot per register class (int at tmpBase+2*pos, float one above), so a
// virtual register only ever holds values of one class.
func (g *funcGen) tmpSlot(pos int, t ValType) int64 {
	reg := g.tmpBase + 2*pos
	if ir.ClassOf(t) == ir.RegFloat {
		reg++
	}
	if reg+1 > g.maxSlots {
		g.maxSlots = reg + 1
	}
	return int64(reg)
}

func (g *funcGen) allocTmp(vType ValType) ir.Arg {
	reg := g.tmpSlot(len(g.st), vType)
	g.materializeCmpsReading(reg)
	return ir.Arg{Kind: ir.ArgReg, Value: reg}
}

// materializeCmpsReading materializes every deferred comparison on the stack that reads
// slot reg, which is about to be handed out again as a temporary. A comparison's operand
// temps sit at or above its own stack position, so once the operands are popped the next
// push reuses their slots before the comparison itself is consumed.
func (g *funcGen) materializeCmpsReading(reg int64) {
	for i := range g.st {
		op := &g.st[i]
		if op.kind != opCmp {
			continue
		}
		if (op.cmpA.Kind == ir.ArgReg && op.cmpA.Value == reg) ||
			(op.cmpB.Kind == ir.ArgReg && op.cmpB.Value == reg) {
			arg := g.toIrArg(*op)
			*op = operand{kind: opReg, vType: ValTypeI32, reg: arg.Value}
		}
	}
}

func (g *funcGen) spillLocalsOnStack() {
	for i := range g.st {
		if g.st[i].kind == opCmp {
			arg := g.toIrArg(g.st[i])
			g.st[i] = operand{
				kind:  opReg,
				vType: ValTypeI32,
				reg:   arg.Value,
			}
		} else if g.st[i].kind == opReg && g.st[i].reg < int64(g.tmpBase) {
			slot := g.tmpSlot(i, g.st[i].vType)
			slotArg := ir.Arg{Kind: ir.ArgReg, Value: slot}
			g.out = append(g.out, ir.Inst{
				Kind: movInstForType(g.st[i].vType),
				Dst:  slotArg,
				Args: []ir.Arg{{Kind: ir.ArgReg, Value: g.st[i].reg}},
			})
			g.st[i].reg = slot
		}
	}
}

func (g *funcGen) toIrArg(op operand) ir.Arg {
	switch op.kind {
	case opConst:
		switch op.vType {
		case ValTypeF32:
			return ir.Arg{Kind: ir.ArgFloatConst, Value: op.val}
		case ValTypeF64:
			return ir.Arg{Kind: ir.ArgDoubleConst, Value: op.val}
		case ValTypeV128:
			return ir.Arg{Kind: ir.ArgV128Const, Value: op.val}
		default:
			return ir.Arg{Kind: ir.ArgIntConst, Value: op.val}
		}
	case opReg:
		return ir.Arg{Kind: ir.ArgReg, Value: op.reg}
	case opCmp:
		dst := ir.Arg{Kind: ir.ArgReg, Value: op.reg}
		var setKind ir.InstKind
		switch op.cmp {
		case cmpEq:
			setKind = ir.InstSetEq
		case cmpNe:
			setKind = ir.InstSetNe
		case cmpLtS:
			setKind = ir.InstSetLtS
		case cmpGtS:
			setKind = ir.InstSetGtS
		case cmpLeS:
			setKind = ir.InstSetLeS
		case cmpGeS:
			setKind = ir.InstSetGeS
		case cmpLtU:
			setKind = ir.InstSetLtU
		case cmpGtU:
			setKind = ir.InstSetGtU
		case cmpLeU:
			setKind = ir.InstSetLeU
		case cmpGeU:
			setKind = ir.InstSetGeU
		default:
			setKind = ir.InstSetNe
		}
		g.out = append(g.out, ir.NewSet(setKind, dst, op.cmpA, op.cmpB, op.cmpIs64))
		return dst
	default:
		panic("unknown operand kind")
	}
}

func (g *funcGen) generate(fn *ir.Func) (err error) {
	defer recoverGenerate(&err)
	numParams := len(g.sig.Params)
	numLocals := len(g.code.Locals)
	totalLocals := numParams + numLocals

	g.tmpBase = totalLocals
	if n := len(g.sig.Results); n > 1 {
		// The slots the results after the first are returned in (see resultSlot) must
		// hold none of the values being returned, which are in temporaries.
		g.tmpBase = max(g.tmpBase, int(resultSlot(numParams, n-1))+1)
	}
	g.maxSlots = g.tmpBase

	g.funcUnreachable = false

	// Push outer function control frame
	funcEndLabel := g.nextLabel()
	rootFrame := ctrlFrame{
		kind:       ctrlFunction,
		labelID:    funcEndLabel,
		endLabelID: funcEndLabel,
		stackDepth: 0,
	}
	if len(g.sig.Results) > 1 {
		rootFrame.multi = true
		rootFrame.results = g.sig.Results
	} else if len(g.sig.Results) > 0 {
		rootFrame.hasResult = true
		rootFrame.resultType = g.sig.Results[0]
		rootFrame.resultReg = g.allocTmp(rootFrame.resultType)
	}
	g.ctrlStack = append(g.ctrlStack, rootFrame)

	r := bytes.NewReader(g.code.Body)
	for r.Len() > 0 {
		b, err := r.ReadByte()
		if err != nil {
			break
		}
		op := Opcode(b)

		if len(g.ctrlStack) == 0 {
			// The end that closed the function was not the last instruction.
			panic(invalidModule("operators remaining after end of function"))
		}
		if err := g.genOp(op, r); err != nil {
			return err
		}
	}
	if len(g.ctrlStack) != 0 {
		panic(invalidModule("unexpected end of function: a block is not closed"))
	}

	// Implicit return at end if not present
	if rootFrame.multi {
		vals := g.takeResults(&rootFrame, rootFrame.results, g.funcUnreachable)
		if !g.funcUnreachable {
			g.moveValues(0, rootFrame.results, vals, len(vals))
		}
	} else if rootFrame.hasResult {
		if !g.funcUnreachable && len(g.st) == 0 {
			panic(invalidModule("type mismatch: missing return value"))
		}
		if len(g.st) > 0 {
			res := g.popType(rootFrame.resultType)
			if len(g.st) > 0 {
				panic(invalidModule("type mismatch: leftover values on stack"))
			}
			if !g.funcUnreachable {
				arg := g.toIrArg(res)
				if arg != rootFrame.resultReg {
					instKind := ir.InstI32Mov
					if rootFrame.resultType == ValTypeI64 || rootFrame.resultType == ValTypeF64 || rootFrame.resultType.IsRef() {
						instKind = ir.InstI64Mov
					} else if rootFrame.resultType == ValTypeV128 {
						instKind = ir.InstV128Mov
					}
					g.out = append(g.out, ir.Inst{
						Kind: instKind,
						Dst:  rootFrame.resultReg,
						Args: []ir.Arg{arg},
					})
				}
			}
		}
	} else {
		if len(g.st) > 0 {
			panic(invalidModule("type mismatch: leftover values on stack for void return"))
		}
	}

	g.label2index[rootFrame.labelID] = len(g.out)
	if rootFrame.multi {
		// The results are in the registers of stack positions 0, 1 and so on.
		for k := 1; k < len(rootFrame.results); k++ {
			t := rootFrame.results[k]
			g.out = append(g.out, ir.Inst{Kind: ir.InstResultStore, Args: []ir.Arg{
				{Kind: ir.ArgIntConst, Value: resultSlot(numParams, k)},
				{Kind: ir.ArgReg, Value: g.tmpSlot(k, t)},
				{Kind: ir.ArgIntConst, Value: int64(t)},
			}})
		}
		t := rootFrame.results[0]
		g.out = append(g.out, ir.Inst{Kind: retInstForType(t), Args: []ir.Arg{{Kind: ir.ArgReg, Value: g.tmpSlot(0, t)}}})
	} else if rootFrame.hasResult {
		switch rootFrame.resultType {
		case ValTypeI32:
			g.out = append(g.out, ir.Inst{Kind: ir.InstI32Ret, Args: []ir.Arg{rootFrame.resultReg}})
		case ValTypeI64, ValTypeFuncRef, ValTypeExternRef:
			g.out = append(g.out, ir.Inst{Kind: ir.InstI64Ret, Args: []ir.Arg{rootFrame.resultReg}})
		case ValTypeF32:
			g.out = append(g.out, ir.Inst{Kind: ir.InstF32Ret, Args: []ir.Arg{rootFrame.resultReg}})
		case ValTypeF64:
			g.out = append(g.out, ir.Inst{Kind: ir.InstF64Ret, Args: []ir.Arg{rootFrame.resultReg}})
		case ValTypeV128:
			g.out = append(g.out, ir.Inst{Kind: ir.InstV128Ret, Args: []ir.Arg{rootFrame.resultReg}})
		}
	} else {
		g.out = append(g.out, ir.Inst{Kind: ir.InstRet})
	}

	// Resolve branches
	// Make sure any target index pointing past the end has an instruction to anchor to
	maxTarget := len(g.out) - 1
	for _, u := range g.unresolved {
		targetIdx, ok := g.label2index[u.labelID]
		if !ok || targetIdx >= len(g.out) {
			// Append nop / ret
			g.out = append(g.out, ir.Inst{Kind: ir.InstRet})
			targetIdx = len(g.out) - 1
			g.label2index[u.labelID] = targetIdx
		}
		if targetIdx > maxTarget {
			maxTarget = targetIdx
		}
		g.out[u.instIndex].Args[u.argIndex].Value = int64(targetIdx)
		g.out[targetIdx].Flags.SetJumpTarget(true)
	}

	fn.Code = g.out
	fn.NumLocals = g.tmpBase
	fn.Out.FrameSlots = g.maxSlots
	fn.RegClass = make([]ir.RegClass, g.maxSlots)
	for v := range fn.RegClass {
		switch {
		case v < numParams:
			fn.RegClass[v] = ir.ClassOf(g.sig.Params[v])
		case v < totalLocals:
			fn.RegClass[v] = ir.ClassOf(g.code.Locals[v-numParams])
		case v < g.tmpBase:
			fn.RegClass[v] = ir.RegInt // a result slot, which no instruction names
		case (v-g.tmpBase)%2 == 0:
			fn.RegClass[v] = ir.RegInt
		default:
			fn.RegClass[v] = ir.RegFloat
		}
	}
	compactCode(fn)
	return nil
}

// genOp lowers one instruction whose opcode op has been read from r, dispatching to the
// method of its group.
func (g *funcGen) genOp(op Opcode, r *bytes.Reader) error {
	for _, gen := range [...]func(*funcGen, Opcode, *bytes.Reader) (bool, error){
		(*funcGen).genNumeric,
		(*funcGen).genMemory,
		(*funcGen).genControl,
		(*funcGen).genCall,
		(*funcGen).genRef,
		(*funcGen).genSIMD,
	} {
		if ok, err := gen(g, op, r); ok {
			return err
		}
	}
	return fmt.Errorf("unimplemented wasm opcode: 0x%02x", byte(op))
}

func (g *funcGen) emitBinary(inst32, inst64 ir.InstKind, is64 bool) {
	vType := ValTypeI32
	instKind := inst32
	if is64 {
		vType = ValTypeI64
		instKind = inst64
	}
	bOp := g.popType(vType)
	aOp := g.popType(vType)
	dst := g.allocTmp(vType)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{g.toIrArg(aOp), g.toIrArg(bOp)},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: vType,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitUnary(inst ir.InstKind, inType, outType ValType) {
	aOp := g.popType(inType)
	dst := g.allocTmp(outType)
	g.out = append(g.out, ir.Inst{
		Kind: inst,
		Dst:  dst,
		Args: []ir.Arg{g.toIrArg(aOp)},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: outType,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitIntCmp(cmp cmpOp, is64 bool) {
	expected := ValTypeI32
	if is64 {
		expected = ValTypeI64
	}
	bOp := g.popType(expected)
	aOp := g.popType(expected)
	cmpA := g.toIrArg(aOp)
	cmpB := g.toIrArg(bOp)
	dst := g.allocTmp(ValTypeI32)
	g.st = append(g.st, operand{
		kind:    opCmp,
		reg:     dst.Value,
		cmp:     cmp,
		cmpIs64: is64,
		cmpA:    cmpA,
		cmpB:    cmpB,
		vType:   ValTypeI32,
	})
}

// markBranchTo records a branch to target, which makes an if frame's end reachable.
func (g *funcGen) markBranchTo(target *ctrlFrame) {
	if target.kind == ctrlIf {
		target.endReachable = true
	}
}

func (g *funcGen) setUnreachable() {
	if len(g.ctrlStack) > 0 {
		top := &g.ctrlStack[len(g.ctrlStack)-1]
		top.unreachable = true
		g.st = g.st[:top.stackDepth]
	}
}

func (g *funcGen) isUnreachable() bool {
	if len(g.ctrlStack) > 0 {
		return g.ctrlStack[len(g.ctrlStack)-1].unreachable
	}
	return false
}

func (g *funcGen) pop() operand {
	if len(g.ctrlStack) > 0 {
		top := &g.ctrlStack[len(g.ctrlStack)-1]
		if len(g.st) <= top.stackDepth {
			if top.unreachable {
				return operand{kind: opConst, vType: ValTypeI32, val: 0, anyType: true}
			}
			panic(invalidModule("wasm stack underflow"))
		}
	} else if len(g.st) == 0 {
		panic(invalidModule("wasm stack underflow"))
	}
	op := g.st[len(g.st)-1]
	g.st = g.st[:len(g.st)-1]
	return op
}

func (g *funcGen) popType(expected ValType) operand {
	if len(g.ctrlStack) > 0 {
		top := &g.ctrlStack[len(g.ctrlStack)-1]
		if len(g.st) <= top.stackDepth && top.unreachable {
			return operand{kind: opConst, vType: expected, val: 0}
		}
	}
	op := g.pop()
	if op.anyType {
		return operand{kind: opConst, vType: expected, val: 0}
	}
	if op.vType != expected {
		panic(invalidModule(fmt.Sprintf("type mismatch: expected %v, got %v", expected, op.vType)))
	}
	return op
}

func (g *funcGen) emitBranchIfFalse(cond operand, targetLabel int) {
	if cond.kind != opCmp {
		// Jump if cond == 0
		g.emitCondJump(ir.InstJumpEqual, g.toIrArg(cond), ir.Arg{Kind: ir.ArgIntConst, Value: 0}, false, targetLabel)
		return
	}
	// Jump when the inverted condition holds
	var jumpKind ir.InstKind
	switch cond.cmp {
	case cmpEq:
		jumpKind = ir.InstJumpNotEqual
	case cmpNe:
		jumpKind = ir.InstJumpEqual
	case cmpLtS:
		jumpKind = ir.InstJumpGtEq
	case cmpGtS:
		jumpKind = ir.InstJumpLtEq
	case cmpLeS:
		jumpKind = ir.InstJumpGt
	case cmpGeS:
		jumpKind = ir.InstJumpLt
	case cmpLtU:
		jumpKind = ir.InstJumpAboveEq
	case cmpGtU:
		jumpKind = ir.InstJumpBelowEq
	case cmpLeU:
		jumpKind = ir.InstJumpAbove
	case cmpGeU:
		jumpKind = ir.InstJumpBelow
	default:
		jumpKind = ir.InstJumpGtEq
	}
	g.emitCondJump(jumpKind, cond.cmpA, cond.cmpB, cond.cmpIs64, targetLabel)
}

func (g *funcGen) emitBranchIfTrue(cond operand, targetLabel int) {
	if cond.kind != opCmp {
		// Jump if cond != 0
		g.emitCondJump(ir.InstJumpNotEqual, g.toIrArg(cond), ir.Arg{Kind: ir.ArgIntConst, Value: 0}, false, targetLabel)
		return
	}
	var jumpKind ir.InstKind
	switch cond.cmp {
	case cmpEq:
		jumpKind = ir.InstJumpEqual
	case cmpNe:
		jumpKind = ir.InstJumpNotEqual
	case cmpLtS:
		jumpKind = ir.InstJumpLt
	case cmpGtS:
		jumpKind = ir.InstJumpGt
	case cmpLeS:
		jumpKind = ir.InstJumpLtEq
	case cmpGeS:
		jumpKind = ir.InstJumpGtEq
	case cmpLtU:
		jumpKind = ir.InstJumpBelow
	case cmpGtU:
		jumpKind = ir.InstJumpAbove
	case cmpLeU:
		jumpKind = ir.InstJumpBelowEq
	case cmpGeU:
		jumpKind = ir.InstJumpAboveEq
	default:
		jumpKind = ir.InstJumpNotEqual
	}
	g.emitCondJump(jumpKind, cond.cmpA, cond.cmpB, cond.cmpIs64, targetLabel)
}

// emitMoveTo copies val into the result register dst, unless val already lives there
// (including a deferred comparison that toIrArg materializes straight into dst).
func (g *funcGen) emitMoveTo(dst ir.Arg, t ValType, val operand) {
	if arg := g.toIrArg(val); arg != dst {
		g.out = append(g.out, ir.Inst{Kind: movInstForType(t), Dst: dst, Args: []ir.Arg{arg}})
	}
}

// emitJump emits a jump to targetLabel (resolved later).
func (g *funcGen) emitJump(targetLabel int) {
	g.unresolved = append(g.unresolved, unresolvedBranch{instIndex: len(g.out), argIndex: 0, labelID: targetLabel})
	g.out = append(g.out, ir.Inst{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 0}}})
}

// onStack reports whether a value on the operand stack lives in reg, or is a deferred
// comparison that reads it: whether writing reg would change what a later pop gets.
func (g *funcGen) onStack(reg ir.Arg) bool {
	for i := range g.st {
		switch op := &g.st[i]; op.kind {
		case opReg:
			if op.reg == reg.Value {
				return true
			}
		case opCmp:
			if op.reg == reg.Value || op.cmpA == reg || op.cmpB == reg {
				return true
			}
		}
	}
	return false
}

// emitCondJump emits a conditional jump comparing a with b to targetLabel (resolved later).
func (g *funcGen) emitCondJump(kind ir.InstKind, a, b ir.Arg, is64 bool, targetLabel int) {
	g.unresolved = append(g.unresolved, unresolvedBranch{
		instIndex: len(g.out),
		argIndex:  0,
		labelID:   targetLabel,
	})
	g.out = append(g.out, ir.NewCondJump(kind, ir.Arg{Kind: ir.ArgBranch, Value: 0}, a, b, is64))
}

func maxAlignForLoad(kind ir.InstKind) uint32 {
	switch kind {
	case ir.InstI32Load8S, ir.InstI32Load8U, ir.InstI64Load8S, ir.InstI64Load8U, ir.InstV128Load8Splat:
		return 0
	case ir.InstI32Load16S, ir.InstI32Load16U, ir.InstI64Load16S, ir.InstI64Load16U, ir.InstV128Load16Splat:
		return 1
	case ir.InstI32Load, ir.InstF32Load, ir.InstI64Load32S, ir.InstI64Load32U, ir.InstV128Load32Splat, ir.InstV128Load32Zero:
		return 2
	case ir.InstI64Load, ir.InstF64Load, ir.InstV128Load8x8S, ir.InstV128Load8x8U, ir.InstV128Load16x4S, ir.InstV128Load16x4U, ir.InstV128Load32x2S, ir.InstV128Load32x2U, ir.InstV128Load64Splat, ir.InstV128Load64Zero:
		return 3
	case ir.InstV128Load:
		return 4
	default:
		return 3
	}
}

func maxAlignForStore(kind ir.InstKind) uint32 {
	switch kind {
	case ir.InstI32Store8, ir.InstI64Store8:
		return 0
	case ir.InstI32Store16, ir.InstI64Store16:
		return 1
	case ir.InstI32Store, ir.InstF32Store, ir.InstI64Store32:
		return 2
	case ir.InstI64Store, ir.InstF64Store:
		return 3
	case ir.InstV128Store:
		return 4
	default:
		return 3
	}
}

func (g *funcGen) emitLoad(instKind ir.InstKind, resType ValType, r *bytes.Reader) error {
	if g.mod.NumMemories() == 0 {
		return fmt.Errorf("unknown memory")
	}
	align, err := ReadVarUint32(r) // align
	if err != nil {
		return err
	}
	if align > maxAlignForLoad(instKind) {
		return fmt.Errorf("alignment must not be larger than natural")
	}
	offset, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	addr := g.popType(ValTypeI32)
	addrArg := g.toIrArg(addr)
	dst := g.allocTmp(resType)

	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{
			addrArg,
			{Kind: ir.ArgIntConst, Value: int64(offset)},
		},
	})

	g.st = append(g.st, operand{
		kind:  opReg,
		vType: resType,
		reg:   dst.Value,
	})
	return nil
}

func (g *funcGen) emitStore(instKind ir.InstKind, valType ValType, r *bytes.Reader) error {
	if g.mod.NumMemories() == 0 {
		return fmt.Errorf("unknown memory")
	}
	align, err := ReadVarUint32(r) // align
	if err != nil {
		return err
	}
	if align > maxAlignForStore(instKind) {
		return fmt.Errorf("alignment must not be larger than natural")
	}
	if err != nil {
		return err
	}
	offset, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	val := g.popType(valType)
	addr := g.popType(ValTypeI32)
	valArg := g.toIrArg(val)
	addrArg := g.toIrArg(addr)

	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Args: []ir.Arg{
			addrArg,
			{Kind: ir.ArgIntConst, Value: int64(offset)},
			valArg,
		},
	})
	return nil
}

func (g *funcGen) emitLoadLane(instKind ir.InstKind, maxAlign uint32, maxLane byte, r *bytes.Reader) error {
	if g.mod.NumMemories() == 0 {
		return fmt.Errorf("unknown memory")
	}
	align, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if align > maxAlign {
		return fmt.Errorf("alignment must not be larger than natural")
	}
	offset, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	laneIdx, err := r.ReadByte()
	if err != nil {
		return err
	}
	if laneIdx >= maxLane {
		return fmt.Errorf("lane index out of bounds: %d >= %d", laneIdx, maxLane)
	}
	vecOp := g.popType(ValTypeV128)
	addrOp := g.popType(ValTypeI32)
	dst := g.allocTmp(ValTypeV128)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{
			g.toIrArg(addrOp),
			{Kind: ir.ArgIntConst, Value: int64(offset)},
			g.toIrArg(vecOp),
			{Kind: ir.ArgIntConst, Value: int64(laneIdx)},
		},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: ValTypeV128,
		reg:   dst.Value,
	})
	return nil
}

func (g *funcGen) emitStoreLane(instKind ir.InstKind, maxAlign uint32, maxLane byte, r *bytes.Reader) error {
	if g.mod.NumMemories() == 0 {
		return fmt.Errorf("unknown memory")
	}
	align, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	if align > maxAlign {
		return fmt.Errorf("alignment must not be larger than natural")
	}
	offset, err := ReadVarUint32(r)
	if err != nil {
		return err
	}
	laneIdx, err := r.ReadByte()
	if err != nil {
		return err
	}
	if laneIdx >= maxLane {
		return fmt.Errorf("lane index out of bounds: %d >= %d", laneIdx, maxLane)
	}
	vecOp := g.popType(ValTypeV128)
	addrOp := g.popType(ValTypeI32)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Args: []ir.Arg{
			g.toIrArg(addrOp),
			{Kind: ir.ArgIntConst, Value: int64(offset)},
			g.toIrArg(vecOp),
			{Kind: ir.ArgIntConst, Value: int64(laneIdx)},
		},
	})
	return nil
}

func (g *funcGen) emitVectorUnary(instKind ir.InstKind, inType, outType ValType) {
	a := g.popType(inType)
	dst := g.allocTmp(outType)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{g.toIrArg(a)},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: outType,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitVectorBinary(instKind ir.InstKind, inType, outType ValType) {
	b := g.popType(inType)
	a := g.popType(inType)
	dst := g.allocTmp(outType)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{g.toIrArg(a), g.toIrArg(b)},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: outType,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitVectorShift(instKind ir.InstKind) {
	amt := g.popType(ValTypeI32)
	vec := g.popType(ValTypeV128)
	dst := g.allocTmp(ValTypeV128)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{g.toIrArg(vec), g.toIrArg(amt)},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: ValTypeV128,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitExtractLane(instKind ir.InstKind, outType ValType, maxLane byte, r *bytes.Reader) error {
	lane, err := r.ReadByte()
	if err != nil {
		return err
	}
	if lane >= maxLane {
		return fmt.Errorf("lane index out of bounds: %d >= %d", lane, maxLane)
	}
	vec := g.popType(ValTypeV128)
	dst := g.allocTmp(outType)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{g.toIrArg(vec), {Kind: ir.ArgIntConst, Value: int64(lane)}},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: outType,
		reg:   dst.Value,
	})
	return nil
}

func (g *funcGen) emitReplaceLane(instKind ir.InstKind, valType ValType, maxLane byte, r *bytes.Reader) error {
	lane, err := r.ReadByte()
	if err != nil {
		return err
	}
	if lane >= maxLane {
		return fmt.Errorf("lane index out of bounds: %d >= %d", lane, maxLane)
	}
	val := g.popType(valType)
	vec := g.popType(ValTypeV128)
	dst := g.allocTmp(ValTypeV128)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{g.toIrArg(vec), g.toIrArg(val), {Kind: ir.ArgIntConst, Value: int64(lane)}},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: ValTypeV128,
		reg:   dst.Value,
	})
	return nil
}

func (g *funcGen) emitFloatBinary(instKind ir.InstKind, resType ValType) {
	b := g.popType(resType)
	a := g.popType(resType)
	bArg := g.toIrArg(b)
	aArg := g.toIrArg(a)
	dst := g.allocTmp(resType)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{aArg, bArg},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: resType,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitFloatUnary(instKind ir.InstKind, resType ValType) {
	a := g.popType(resType)
	aArg := g.toIrArg(a)
	dst := g.allocTmp(resType)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{aArg},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: resType,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitFloatCmp(instKind ir.InstKind, argType ValType) {
	b := g.popType(argType)
	a := g.popType(argType)
	bArg := g.toIrArg(b)
	aArg := g.toIrArg(a)
	dst := g.allocTmp(ValTypeI32)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{aArg, bArg},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: ValTypeI32,
		reg:   dst.Value,
	})
}

func (g *funcGen) emitConversion(instKind ir.InstKind, inType, outType ValType) {
	a := g.popType(inType)
	aArg := g.toIrArg(a)
	dst := g.allocTmp(outType)
	g.out = append(g.out, ir.Inst{
		Kind: instKind,
		Dst:  dst,
		Args: []ir.Arg{aArg},
	})
	g.st = append(g.st, operand{
		kind:  opReg,
		vType: outType,
		reg:   dst.Value,
	})
}

func isDirectCombinable(kind ir.InstKind) bool {
	switch kind {
	case ir.InstI32Add, ir.InstI64Add, ir.InstI32Sub, ir.InstI64Sub,
		ir.InstI32Mul, ir.InstI64Mul, ir.InstI32DivS, ir.InstI32DivU,
		ir.InstI64DivS, ir.InstI64DivU, ir.InstI32RemS, ir.InstI32RemU,
		ir.InstI64RemS, ir.InstI64RemU, ir.InstI32And, ir.InstI64And,
		ir.InstI32Or, ir.InstI64Or, ir.InstI32Xor, ir.InstI64Xor,
		ir.InstI32Shl, ir.InstI64Shl, ir.InstI32ShrS, ir.InstI64ShrS,
		ir.InstI32ShrU, ir.InstI64ShrU, ir.InstI32Rotl, ir.InstI64Rotl,
		ir.InstI32Rotr, ir.InstI64Rotr, ir.InstI32Neg, ir.InstI64Neg,
		ir.InstI32Clz, ir.InstI64Clz, ir.InstI32Ctz, ir.InstI64Ctz,
		ir.InstI32Popcnt, ir.InstI64Popcnt,
		ir.InstI32Load, ir.InstI64Load, ir.InstF32Load, ir.InstF64Load,
		ir.InstI32Load8S, ir.InstI32Load8U, ir.InstI32Load16S, ir.InstI32Load16U,
		ir.InstI64Load8S, ir.InstI64Load8U, ir.InstI64Load16S, ir.InstI64Load16U,
		ir.InstI64Load32S, ir.InstI64Load32U,
		ir.InstV128Load, ir.InstV128Load8x8S, ir.InstV128Load8x8U,
		ir.InstV128Load16x4S, ir.InstV128Load16x4U, ir.InstV128Load32x2S, ir.InstV128Load32x2U,
		ir.InstV128Load8Splat, ir.InstV128Load16Splat, ir.InstV128Load32Splat, ir.InstV128Load64Splat,
		ir.InstV128Load32Zero, ir.InstV128Load64Zero,
		ir.InstV128Not, ir.InstV128And, ir.InstV128AndNot, ir.InstV128Or, ir.InstV128Xor,
		ir.InstI8x16Splat, ir.InstI16x8Splat, ir.InstI32x4Splat, ir.InstI64x2Splat,
		ir.InstF32x4Splat, ir.InstF64x2Splat:
		return true
	default:
		return false
	}
}

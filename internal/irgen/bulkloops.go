package irgen

import (
	"github.com/hxkhan/max/internal/ir"
)

// maxBulkLoop is the most instructions a loop rewriteBulkLoops looks at can have.
const maxBulkLoop = 14

// rewriteBulkLoops finds the loops that fill or copy memory a byte at a time, which
// modules built without the bulk memory instructions are full of, and puts a guard in
// front of each that does the work with memory.fill or memory.copy and skips the loop.
//
// The loop itself stays, and the guard falls back to it whenever the two could differ:
// when a byte is out of bounds, since the loop writes the bytes before it and then
// traps; when the ranges of a copy overlap so that it reads bytes it has written; and
// when the loop wraps around. It falls back for a few bytes too.
func rewriteBulkLoops(fn *ir.Func) {
	var loops []bulkLoop
	for i := range fn.Code {
		inst := &fn.Code[i]
		if !inst.Kind.IsJump() {
			continue
		}
		if head := int(inst.Args[0].Value); head < i && i-head < maxBulkLoop {
			if l, ok := matchBulkLoop(fn.Code, head, i); ok {
				loops = append(loops, l)
			}
		}
	}
	if len(loops) == 0 {
		return
	}

	cfg := ir.BuildCFG(fn.Code)
	live := ir.ComputeLiveness(fn.Code, cfg)
	kept := loops[:0]
	for _, l := range loops {
		if l.isolated(cfg) && l.finish(cfg, live) {
			kept = append(kept, l)
		}
	}
	if len(kept) > 0 {
		insertBulkGuards(fn, kept)
	}
}

// bulkLoop is a loop Code[head:end+1] that stores one byte in every iteration.
type bulkLoop struct {
	head, end int
	exit      int // the instruction after the loop
	test      int // the jump that decides whether to go on

	// The loop goes on while x != y or, if cond is a jump kind other than
	// InstJumpNotEqual, while that jump's condition holds for x and y. They are in terms
	// of the registers at the start of an iteration, like everything here.
	cond ir.InstKind
	x, y linear

	store  linear // the address of the byte
	value  linear // what is stored, or
	load   linear // the address it is copied from
	isCopy bool

	regs []regValue // the registers the loop changes, at the end of an iteration
	step linear     // how far store moves in an iteration: 1, -1 or a register
}

// linear is the 32-bit sum of a constant and multiples of registers.
type linear struct {
	c     uint32
	n     int
	terms [4]term
}

type term struct {
	reg  int64
	coef uint32
}

func constant(c uint32) linear { return linear{c: c} }

func register(r int64) linear { return linear{n: 1, terms: [4]term{{r, 1}}} }

// addScaled returns l + k*m, or false if it has too many terms.
func (l linear) addScaled(m linear, k uint32) (linear, bool) {
	l.c += m.c * k
next:
	for _, t := range m.terms[:m.n] {
		for i := range l.terms[:l.n] {
			if l.terms[i].reg != t.reg {
				continue
			}
			l.terms[i].coef += t.coef * k
			if l.terms[i].coef == 0 {
				l.n--
				l.terms[i] = l.terms[l.n]
				l.terms[l.n] = term{}
			}
			continue next
		}
		if l.n == len(l.terms) {
			return l, false
		}
		l.terms[l.n] = term{t.reg, t.coef * k}
		l.n++
	}
	return l, true
}

func (l linear) isConst(c uint32) bool { return l.n == 0 && l.c == c }

// isStep reports whether l is 1, -1, or a register or its negation, which can be either
// of those when the program runs.
func (l linear) isStep() bool {
	if l.n == 0 {
		return l.c == 1 || l.c == ^uint32(0)
	}
	return l.n == 1 && l.c == 0 && (l.terms[0].coef == 1 || l.terms[0].coef == ^uint32(0))
}

// regValue is what a register holds: a linear sum, a byte loaded from the address in
// lin, or the result of comparing lin with y.
type regValue struct {
	reg  int64
	kind valueKind
	set  ir.InstKind
	lin  linear
	y    linear
}

type valueKind uint8

const (
	valueLinear valueKind = iota
	valueByte
	valueCompare
)

// matchBulkLoop runs one iteration of the loop symbolically and reports whether it only
// stores a byte, loading it first or not, and counts.
func matchBulkLoop(code []ir.Inst, head, end int) (bulkLoop, bool) {
	l := bulkLoop{head: head, end: end, test: -1}
	stores := 0
	for i := head; i <= end; i++ {
		if code[i].Kind == ir.InstI32Store8 {
			stores++
		}
	}
	if stores != 1 {
		return l, false
	}

	value := func(a ir.Arg) (regValue, bool) {
		switch a.Kind {
		case ir.ArgIntConst:
			return regValue{lin: constant(uint32(a.Value))}, true
		case ir.ArgReg:
			for _, v := range l.regs {
				if v.reg == a.Value {
					return v, true
				}
			}
			return regValue{lin: register(a.Value)}, true
		}
		return regValue{}, false
	}
	number := func(a ir.Arg) (linear, bool) {
		v, ok := value(a)
		return v.lin, ok && v.kind == valueLinear
	}
	define := func(dst ir.Arg, v regValue) {
		v.reg = dst.Value
		for i := range l.regs {
			if l.regs[i].reg == v.reg {
				l.regs[i] = v
				return
			}
		}
		l.regs = append(l.regs, v)
	}

	loaded, stored := false, false
	for i := head; i <= end; i++ {
		inst := &code[i]
		switch k := inst.Kind; {
		case k == ir.InstI32Mov:
			v, ok := value(inst.Args[0])
			if !ok {
				return l, false
			}
			define(inst.Dst, v)

		case k == ir.InstI32Add, k == ir.InstI32Sub:
			a, ok1 := number(inst.Args[0])
			b, ok2 := number(inst.Args[1])
			sign := uint32(1)
			if k == ir.InstI32Sub {
				sign = ^uint32(0)
			}
			sum, ok3 := a.addScaled(b, sign)
			if !ok1 || !ok2 || !ok3 {
				return l, false
			}
			define(inst.Dst, regValue{lin: sum})

		case k.IsSet():
			a, b, is64 := inst.CmpOperands()
			x, ok1 := number(a)
			y, ok2 := number(b)
			if is64 || !ok1 || !ok2 {
				return l, false
			}
			define(inst.Dst, regValue{kind: valueCompare, set: k, lin: x, y: y})

		case k == ir.InstI32Load8U, k == ir.InstI32Load8S:
			addr, ok := number(inst.Args[0])
			if !ok || loaded || stored || inst.Args[1].Value != 0 {
				return l, false
			}
			loaded = true
			l.load = addr
			define(inst.Dst, regValue{kind: valueByte, lin: addr})

		case k == ir.InstI32Store8:
			addr, ok1 := number(inst.Args[0])
			v, ok2 := value(inst.Args[2])
			if !ok1 || !ok2 || v.kind == valueCompare || loaded != (v.kind == valueByte) || inst.Args[1].Value != 0 {
				return l, false
			}
			stored = true
			l.store, l.value, l.isCopy = addr, v.lin, loaded

		case k == ir.InstJump && i == end:
			if l.test < 0 {
				return l, false
			}

		case k.IsCondJump():
			// The test comes first, before anything lasting, or last.
			if l.test >= 0 || i != end && (loaded || stored) {
				return l, false
			}
			a, b, is64 := inst.CmpOperands()
			if is64 {
				return l, false
			}
			l.test, l.exit = i, end+1
			goesOn := i == end // whether the loop goes on when the jump is taken
			if !goesOn {
				l.exit = int(inst.Args[0].Value)
				if l.exit >= head && l.exit <= end {
					return l, false
				}
				// What is left of the registers then is checked by finish.
				for _, v := range l.regs {
					if v.kind == valueLinear {
						return l, false
					}
				}
			}
			cmp, ok := value(a)
			if !ok {
				return l, false
			}
			if cmp.kind == valueCompare {
				// r = x < y; if (r == 0) ...
				if b.Kind != ir.ArgIntConst || b.Value != 0 || k != ir.InstJumpEqual && k != ir.InstJumpNotEqual {
					return l, false
				}
				l.cond, l.x, l.y = jumpOfSet(cmp.set), cmp.lin, cmp.y
				if k == ir.InstJumpEqual {
					l.cond = oppositeJump(l.cond)
				}
			} else {
				y, ok := number(b)
				if !ok || cmp.kind != valueLinear {
					return l, false
				}
				l.cond, l.x, l.y = k, cmp.lin, y
			}
			if !goesOn {
				l.cond = oppositeJump(l.cond)
			}
			switch l.cond {
			case ir.InstJumpGt: // x > y is y < x
				l.cond, l.x, l.y = ir.InstJumpLt, l.y, l.x
			case ir.InstJumpAbove:
				l.cond, l.x, l.y = ir.InstJumpBelow, l.y, l.x
			case ir.InstJumpNotEqual, ir.InstJumpLt, ir.InstJumpBelow:
			default:
				return l, false
			}

		default:
			return l, false
		}
	}
	return l, stored && l.test >= 0
}

// jumpOfSet returns the conditional jump taken when the comparison k gives 1.
func jumpOfSet(k ir.InstKind) ir.InstKind {
	switch k {
	case ir.InstSetEq:
		return ir.InstJumpEqual
	case ir.InstSetNe:
		return ir.InstJumpNotEqual
	case ir.InstSetLtS:
		return ir.InstJumpLt
	case ir.InstSetLtU:
		return ir.InstJumpBelow
	case ir.InstSetGtS:
		return ir.InstJumpGt
	case ir.InstSetGtU:
		return ir.InstJumpAbove
	case ir.InstSetLeS:
		return ir.InstJumpLtEq
	case ir.InstSetLeU:
		return ir.InstJumpBelowEq
	case ir.InstSetGeS:
		return ir.InstJumpGtEq
	case ir.InstSetGeU:
		return ir.InstJumpAboveEq
	}
	return ir.InstInvalid
}

// oppositeJump returns the conditional jump taken when k is not.
func oppositeJump(k ir.InstKind) ir.InstKind {
	switch k {
	case ir.InstJumpEqual:
		return ir.InstJumpNotEqual
	case ir.InstJumpNotEqual:
		return ir.InstJumpEqual
	case ir.InstJumpLt:
		return ir.InstJumpGtEq
	case ir.InstJumpGtEq:
		return ir.InstJumpLt
	case ir.InstJumpGt:
		return ir.InstJumpLtEq
	case ir.InstJumpLtEq:
		return ir.InstJumpGt
	case ir.InstJumpBelow:
		return ir.InstJumpAboveEq
	case ir.InstJumpAboveEq:
		return ir.InstJumpBelow
	case ir.InstJumpAbove:
		return ir.InstJumpBelowEq
	case ir.InstJumpBelowEq:
		return ir.InstJumpAbove
	}
	return ir.InstInvalid
}

// isolated reports whether the loop is entered only at its head and has one way back.
func (l *bulkLoop) isolated(cfg *ir.CFG) bool {
	if l.exit >= len(cfg.BlockOf) {
		return false
	}
	first, last := cfg.BlockOf[l.head], cfg.BlockOf[l.end]
	if cfg.Blocks[last].End != l.end+1 {
		return false
	}
	for b := first + 1; b <= last; b++ {
		if p := cfg.Blocks[b].Preds; len(p) != 1 || p[0] != b-1 {
			return false
		}
	}
	return true
}

// finish checks that the registers the loop changes either count by a fixed step or are
// of no use outside an iteration, and that the loop walks memory a byte at a time.
func (l *bulkLoop) finish(cfg *ir.CFG, live *ir.Liveness) bool {
	atHead, atExit := live.LiveIn[cfg.BlockOf[l.head]], live.LiveIn[cfg.BlockOf[l.exit]]
	counters := l.regs[:0:0]
	for _, v := range l.regs {
		if !atHead.Has(v.reg) {
			if atExit.Has(v.reg) {
				return false
			}
			continue
		}
		step, ok := v.lin.addScaled(register(v.reg), ^uint32(0))
		if !ok || v.kind != valueLinear {
			return false
		}
		if step.isConst(0) {
			continue
		}
		v.lin = step
		counters = append(counters, v)
	}
	for _, v := range counters {
		for _, t := range v.lin.terms[:v.lin.n] {
			if l.changes(t.reg) {
				return false
			}
		}
	}
	l.regs = counters

	// stepOf is how much m changes in an iteration.
	stepOf := func(m linear) (linear, bool) {
		sum := linear{}
		for _, t := range m.terms[:m.n] {
			for _, v := range counters {
				if v.reg == t.reg {
					var ok bool
					if sum, ok = sum.addScaled(v.lin, t.coef); !ok {
						return sum, false
					}
				}
			}
		}
		return sum, true
	}
	var ok bool
	if l.step, ok = stepOf(l.store); !ok || !l.step.isStep() || l.step.n == 1 && l.step.terms[0].coef != 1 {
		return false
	}
	if l.isCopy {
		if s, ok := stepOf(l.load); !ok || s != l.step {
			return false
		}
	} else if s, ok := stepOf(l.value); !ok || !s.isConst(0) {
		return false
	}
	// Every counter moves by a constant or by a multiple of the step.
	for _, v := range counters {
		if v.lin.n != 0 && (v.lin.n != 1 || v.lin.c != 0 || l.step.n != 1 || v.lin.terms[0].reg != l.step.terms[0].reg) {
			return false
		}
	}

	sx, ok1 := stepOf(l.x)
	sy, ok2 := stepOf(l.y)
	if !ok1 || !ok2 {
		return false
	}
	if l.cond == ir.InstJumpNotEqual {
		// Until x - y, which moves by 1 or -1, is zero.
		d, ok := sx.addScaled(sy, ^uint32(0))
		return ok && d.isStep()
	}
	// Until x reaches y, one of them moving toward the other.
	return sx.isConst(1) && sy.isConst(0) || sx.isConst(0) && sy.isConst(^uint32(0))
}

func (l *bulkLoop) changes(reg int64) bool {
	for _, v := range l.regs {
		if v.reg == reg {
			return true
		}
	}
	return false
}

// Branch targets in a guard, until insertBulkGuards knows where everything lands.
const (
	guardToLoop = -1 // the loop
	guardToExit = -2 // the instruction after it
)

// guardGen emits the guard of a loop.
type guardGen struct {
	code []ir.Inst
	next int64 // the next unused register
}

func imm(c uint32) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: int64(int32(c))} }

func (g *guardGen) emit(kind ir.InstKind, args ...ir.Arg) ir.Arg {
	dst := ir.Arg{Kind: ir.ArgReg, Value: g.next}
	g.next++
	g.code = append(g.code, ir.Inst{Kind: kind, Dst: dst, Args: args})
	return dst
}

// unless emits a jump to the loop.
func (g *guardGen) unless(kind ir.InstKind, a, b ir.Arg) {
	target := ir.Arg{Kind: ir.ArgBranch, Value: guardToLoop}
	if a.Kind == ir.ArgIntConst {
		a = g.emit(ir.InstI32Mov, a)
	}
	g.code = append(g.code, ir.NewCondJump(kind, target, a, b, false))
}

func (g *guardGen) mul(a, b ir.Arg) ir.Arg {
	for range 2 {
		if b.Kind == ir.ArgIntConst {
			switch uint32(b.Value) {
			case 1:
				return a
			case ^uint32(0):
				return g.emit(ir.InstI32Sub, imm(0), a)
			}
			if a.Kind == ir.ArgIntConst {
				return imm(uint32(a.Value) * uint32(b.Value))
			}
		}
		a, b = b, a
	}
	return g.emit(ir.InstI32Mul, a, b)
}

func (g *guardGen) add(a, b ir.Arg) ir.Arg {
	if a.Kind == ir.ArgIntConst {
		a, b = b, a
	}
	if b.Kind == ir.ArgIntConst {
		if a.Kind == ir.ArgIntConst {
			return imm(uint32(a.Value) + uint32(b.Value))
		}
		if b.Value == 0 {
			return a
		}
	}
	return g.emit(ir.InstI32Add, a, b)
}

// value emits l, adding up first and then subtracting.
func (g *guardGen) value(l linear) ir.Arg {
	sum, started := ir.Arg{}, false
	for _, t := range l.terms[:l.n] {
		if t.coef == ^uint32(0) {
			continue
		}
		v := g.mul(ir.Arg{Kind: ir.ArgReg, Value: t.reg}, imm(t.coef))
		if started {
			v = g.add(sum, v)
		}
		sum, started = v, true
	}
	if !started {
		sum = imm(l.c)
	} else {
		sum = g.add(sum, imm(l.c))
	}
	for _, t := range l.terms[:l.n] {
		if t.coef == ^uint32(0) {
			sum = g.emit(ir.InstI32Sub, sum, ir.Arg{Kind: ir.ArgReg, Value: t.reg})
		}
	}
	return sum
}

// guard returns the code that does the loop's work, or jumps to the loop. next is the
// first register it may use.
func (l *bulkLoop) guard(next int64) ([]ir.Inst, int64) {
	g := &guardGen{next: next}
	minus1 := ^uint32(0)
	step := g.value(l.step)
	if l.step.n != 0 {
		// Only 1 and -1, for which step+1 is 2 and 0.
		t := g.emit(ir.InstI32Add, step, imm(1))
		t = g.emit(ir.InstI32And, t, imm(^uint32(2)))
		g.unless(ir.InstJumpNotEqual, t, imm(0))
	}

	// n is the number of bytes. A test at the end lets one iteration through before it.
	// Where 2^32 iterations are meant, n is 0, which the comparison with MinTryBytes
	// leaves to the loop.
	var n ir.Arg
	if l.cond == ir.InstJumpNotEqual {
		// x-y moves by d, 1 or -1, so it takes (y-x)*d iterations to reach zero.
		d := l.distanceStep()
		diff, _ := l.y.addScaled(l.x, minus1)
		if d.n == 0 && d.c == minus1 {
			diff, _ = l.x.addScaled(l.y, minus1)
			d = constant(1)
		}
		n = g.mul(g.value(diff), g.value(d))
	} else {
		x, y := g.value(l.x), g.value(l.y)
		g.unless(oppositeJump(l.cond), x, y)
		n = g.emit(ir.InstI32Sub, y, x)
	}
	if l.test == l.end {
		n = g.add(n, imm(1))
	}
	if l.changes(n.Value) {
		n = g.emit(ir.InstI32Mov, n) // it is needed after that counter has moved
	}
	g.unless(ir.InstJumpBelow, n, imm(ir.MinTryBytes))

	// The lowest address: where the loop starts or, going down, n-1 below that.
	back := imm(0)
	switch {
	case l.step.n != 0:
		t := g.emit(ir.InstI32Sub, imm(1), n)
		sign := g.emit(ir.InstI32ShrS, step, imm(31))
		back = g.emit(ir.InstI32And, t, sign)
	case l.step.c == minus1:
		back = g.emit(ir.InstI32Sub, imm(1), n)
	}
	dst := g.add(g.value(l.store), back)

	var done ir.Arg
	if l.isCopy {
		src := g.add(g.value(l.load), back)
		// memory.copy reads everything before it writes anything. The loop does not when
		// dst is 1 to n-1 bytes ahead of src in the direction it goes.
		ahead := g.mul(g.emit(ir.InstI32Sub, dst, src), step)
		ahead = g.add(ahead, imm(minus1))
		g.unless(ir.InstJumpBelow, ahead, g.add(n, imm(minus1)))
		done = g.emit(ir.InstTryMemoryCopy, dst, src, n)
	} else {
		done = g.emit(ir.InstTryMemoryFill, dst, g.value(l.value), n)
	}
	g.unless(ir.InstJumpEqual, done, imm(0))

	// The counters end as the loop leaves them. Their steps are not counters.
	for _, v := range l.regs {
		r := ir.Arg{Kind: ir.ArgReg, Value: v.reg}
		if d := v.lin; d.isConst(minus1) {
			g.code = append(g.code, ir.Inst{Kind: ir.InstI32Sub, Dst: r, Args: []ir.Arg{r, n}})
		} else {
			moved := g.mul(n, g.value(d))
			g.code = append(g.code, ir.Inst{Kind: ir.InstI32Add, Dst: r, Args: []ir.Arg{r, moved}})
		}
	}
	g.code = append(g.code, ir.Inst{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgBranch, Value: guardToExit}}})
	return g.code, g.next
}

// distanceStep is how much x-y moves in an iteration.
func (l *bulkLoop) distanceStep() linear {
	diff, _ := l.x.addScaled(l.y, ^uint32(0))
	sum := linear{}
	for _, t := range diff.terms[:diff.n] {
		for _, v := range l.regs {
			if v.reg == t.reg {
				sum, _ = sum.addScaled(v.lin, t.coef)
			}
		}
	}
	return sum
}

// insertBulkGuards puts the guard of each loop, in the order of the code, before its
// head. Whatever jumped or fell into the head now gets to the guard, except the loop.
func insertBulkGuards(fn *ir.Func, loops []bulkLoop) {
	first := int64(max(fn.Out.FrameSlots, ir.NumRegs(fn.Code), len(fn.RegClass)))
	next := first
	code := make([]ir.Inst, 0, len(fn.Code)+40*len(loops))
	moved := make([]int, len(fn.Code)) // where each instruction went
	entry := make([]int, len(fn.Code)) // where jumps to it go: the guard of a loop's head
	guards := make([]int, len(loops))  // where each guard starts
	backEdge := make(map[int]bool, len(loops))
	for i, k := 0, 0; i < len(fn.Code); i++ {
		entry[i] = len(code)
		if k < len(loops) && loops[k].head == i {
			var guard []ir.Inst
			guard, next = loops[k].guard(next)
			guards[k] = len(code)
			backEdge[loops[k].end] = true
			code = append(code, guard...)
			k++
		}
		moved[i] = len(code)
		code = append(code, fn.Code[i])
	}

	for i := range code {
		code[i].Flags.SetJumpTarget(false)
	}
	setTarget := func(arg *ir.Arg, target int) {
		arg.Value = int64(target)
		code[target].Flags.SetJumpTarget(true)
	}
	for i, at := range moved {
		inst := &code[at]
		switch {
		case inst.Kind == ir.InstJumpTable:
			for a := range inst.Args[1:] {
				arg := &inst.Args[1+a]
				setTarget(arg, entry[arg.Value])
			}
		case backEdge[i]:
			setTarget(&inst.Args[0], moved[inst.Args[0].Value])
		case inst.Kind.IsJump():
			setTarget(&inst.Args[0], entry[inst.Args[0].Value])
		}
	}
	for k, l := range loops {
		for i := guards[k]; i < moved[l.head]; i++ {
			if !code[i].Kind.IsJump() {
				continue
			}
			if arg := &code[i].Args[0]; arg.Value == guardToExit {
				setTarget(arg, entry[l.exit])
			} else {
				setTarget(arg, moved[l.head])
			}
		}
	}
	fn.Code = code
	fn.Out.FrameSlots = max(fn.Out.FrameSlots, int(next))

	if fn.RegClass != nil {
		for int64(len(fn.RegClass)) < first {
			fn.RegClass = append(fn.RegClass, ir.RegUnknown)
		}
		for range next - first {
			fn.RegClass = append(fn.RegClass, ir.RegInt)
		}
	}
}

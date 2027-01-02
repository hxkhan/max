package arm64

import (
	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm/arm64"
	"github.com/hxkhan/max/internal/ir"
)

// memory.copy and memory.fill are inline, as on amd64: C compiles every struct copy and
// memset to them, and each was an exit to Go that also lost the caller-saved registers.
// The bounds are checked first, since the operation must trap without writing anything
// (a guard region does not help: it would fault halfway). Then a length up to 32 bytes
// is two overlapping moves, of 16, 8, 4 or 2 bytes each, that between them cover any
// length in their range; both loads happen before either store, so an overlap of
// source and destination needs no direction check. A longer copy goes 64 bytes at a
// time, backward when the destination starts inside the source, and its last 16 bytes
// (the first, going backward) are loaded before anything is written and stored last.
//
// Only X0, tmpA, tmpB, tmpC, tmpAddr, vecA, vecB and vecC are written, so the register
// allocator need not treat the instruction as a call.

// bulkBounds leaves the length in tmpC and each offset's address in its register,
// after going to fail unless [offset, offset+n) is in the memory. It writes X0 and tmpAddr.
// A constant n is returned for the emitter to pick its case at compile time, else -1.
func (b *Backend) bulkBounds(fail int64, n ir.Arg, offs ...struct {
	arg ir.Arg
	reg uint8
}) (constN int64) {
	a := b.asm
	constN = -1
	if isConst(n) {
		constN = int64(uint32(n.Value))
	}
	b.loadInt(n, false, tmpC)
	for _, o := range offs {
		b.loadInt(o.arg, false, o.reg)
	}
	b.mem(arm64.Ldrx, tmpAddr, regEnv, abi.OffsetMemLen)
	for _, o := range offs {
		a.Add(true, regRet, o.reg, tmpC)
		a.Cmp(true, regRet, tmpAddr)
		b.jcc(arm64.HI, fail)
	}
	for _, o := range offs {
		a.Add(true, o.reg, o.reg, regMem)
	}
	return constN
}

// bulkFail returns the label a bulk instruction goes to when it is out of bounds, and
// whether it is one of the two that try.
func (b *Backend) bulkFail(inst ir.Inst) (fail int64, try bool) {
	if inst.Kind == ir.InstTryMemoryCopy || inst.Kind == ir.InstTryMemoryFill {
		return b.nextLabel(), true
	}
	return b.getTrapLabel(abi.TrapCodeMemoryOutOfBounds), false
}

// emitTryResult ends an InstTryMemoryCopy or InstTryMemoryFill: falling into it is
// success, and fail is the label to go to otherwise.
func (b *Backend) emitTryResult(dst ir.Arg, fail int64) {
	end := b.nextLabel()
	b.asm.Movz(false, regRet, 1, 0)
	b.asm.B(end)
	b.asm.Label(fail)
	b.asm.Movz(false, regRet, 0, 0)
	b.asm.Label(end)
	b.putInt(dst, regRet, false)
}

// bulkCase says which moves copy or fill n bytes.
type bulkCase uint8

const (
	bulkNone bulkCase = iota // n == 0
	bulk1                    // 1: one byte
	bulk2                    // 2 to 3: two 2-byte moves
	bulk4                    // 4 to 7: two 4-byte moves
	bulk8                    // 8 to 15: two 8-byte moves
	bulk16                   // 16 to 32: two 16-byte moves
	bulkBig                  // more: a loop
)

func bulkCaseOf(n int64) bulkCase {
	switch {
	case n == 0:
		return bulkNone
	case n < 2:
		return bulk1
	case n < 4:
		return bulk2
	case n < 8:
		return bulk4
	case n < 16:
		return bulk8
	case n <= 32:
		return bulk16
	}
	return bulkBig
}

// emitBulkCases emits the compare-and-branch tree over tmpC that dispatches to the
// cases, calling emit for each, or just the one for a constant n, or, to try, those for
// ir.MinTryBytes or more. done is the label after the operation.
func (b *Backend) emitBulkCases(constN int64, try bool, done int64, emit func(bulkCase)) {
	if constN >= 0 {
		emit(bulkCaseOf(constN))
		return
	}
	a := b.asm
	big := b.nextLabel()
	a.CmpImm(true, tmpC, 32)
	b.jcc(arm64.HI, big)
	if try {
		emit(bulk16)
		a.B(done)
		a.Label(big)
		emit(bulkBig)
		return
	}
	for _, c := range []struct {
		min  uint32
		kind bulkCase
	}{{16, bulk16}, {8, bulk8}, {4, bulk4}, {2, bulk2}} {
		next := b.nextLabel()
		a.CmpImm(true, tmpC, c.min)
		b.jcc(arm64.LO, next)
		emit(c.kind)
		a.B(done)
		a.Label(next)
	}
	b.jz(true, tmpC, false, done)
	emit(bulk1)
	a.B(done)
	a.Label(big)
	emit(bulkBig)
}

// bulkMoves are the loads and stores of the overlapping moves, by case.
var bulkMoves = map[bulkCase]struct {
	load, store arm64.MemOp
	size        int32
	vec         bool
}{
	bulk16: {arm64.LdrQ, arm64.StrQ, 16, true},
	bulk8:  {arm64.Ldrx, arm64.Strx, 8, false},
	bulk4:  {arm64.Ldrw, arm64.Strw, 4, false},
	bulk2:  {arm64.Ldrh, arm64.Strh, 2, false},
}

// emitMemoryCopy emits memory.copy dst src n.
func (b *Backend) emitMemoryCopy(inst ir.Inst) {
	a := b.asm
	dst, src, n := inst.Args[0], inst.Args[1], inst.Args[2]
	const s, d = tmpA, tmpB
	fail, try := b.bulkFail(inst)
	constN := b.bulkBounds(fail, n, struct {
		arg ir.Arg
		reg uint8
	}{src, s}, struct {
		arg ir.Arg
		reg uint8
	}{dst, d})
	// s = source address, d = destination address, tmpC = n.
	done := b.nextLabel()
	b.emitBulkCases(constN, try, done, func(c bulkCase) {
		switch c {
		case bulkNone:
		case bulk1:
			b.mem(arm64.Ldrb, regRet, s, 0)
			b.mem(arm64.Strb, regRet, d, 0)
		case bulkBig:
			// Backward when the destination starts inside the source, so that no
			// byte is overwritten before it is read: that is when dst-src, unsigned,
			// is less than n. Either way 64 bytes go at a time, as two pairs of
			// vectors, each pair loaded and then stored: the store of the first
			// cannot reach the bytes of the second, which lie further on in the
			// direction of the copy. Then 32 bytes, 16, and the 16 that end the copy,
			// which were loaded into vecC before anything was written.
			backward := b.nextLabel()
			a.Sub(true, regRet, d, s)
			a.Cmp(true, regRet, tmpC)
			b.jcc(arm64.LO, backward)
			// Forward: regRet is the end of the destination.
			a.Add(true, regRet, s, tmpC)
			b.mem(arm64.LdrQ, vecC, regRet, -16)
			a.Add(true, regRet, d, tmpC)
			b.emitCopyBlocks(s, d, 1)
			b.mem(arm64.StrQ, vecC, regRet, -16) // 1 to 16 bytes were left
			a.B(done)
			// Backward: regRet is the start of the destination.
			a.Label(backward)
			b.mem(arm64.LdrQ, vecC, s, 0)
			a.Mov(true, regRet, d)
			a.Add(true, s, s, tmpC)
			a.Add(true, d, d, tmpC)
			b.emitCopyBlocks(s, d, -1)
			b.mem(arm64.StrQ, vecC, regRet, 0)
		default:
			// Two moves: the first bytes and the last, both loaded before either
			// is stored.
			m := bulkMoves[c]
			r1, r2 := uint8(regRet), uint8(tmpAddr)
			if m.vec {
				r1, r2 = vecA, vecB
			}
			b.mem(m.load, r1, s, 0)
			a.Add(true, s, s, tmpC)
			b.mem(m.load, r2, s, -m.size)
			b.mem(m.store, r1, d, 0)
			a.Add(true, d, d, tmpC)
			b.mem(m.store, r2, d, -m.size)
		}
	})
	a.Label(done)
	if try {
		b.emitTryResult(inst.Dst, fail)
	}
}

// emitCopyBlocks copies all but the last 1 to 16 of the tmpC bytes (more than 32) at s
// to d, forward (dir 1), or backward (dir -1) from the ends that s and d then point at.
// It moves s and d over what it copied, except the last block, and writes vecA and vecB.
func (b *Backend) emitCopyBlocks(s, d uint8, dir int32) {
	a := b.asm
	// at is the displacement of block i of a step, from where s and d are before it.
	at := func(i, size int32) int32 {
		if dir > 0 {
			return i * size
		}
		return -(i + 1) * size
	}
	step := func(n uint32) {
		if dir > 0 {
			a.AddImm(true, s, s, n, false)
			a.AddImm(true, d, d, n, false)
		} else {
			a.SubImm(true, s, s, n, false)
			a.SubImm(true, d, d, n, false)
		}
		a.SubImm(true, tmpC, tmpC, n, false)
	}
	// pair copies 32 bytes. Going backward, the pair is the 32 bytes below at+32.
	pair := func(i int32) {
		disp := at(i, 32)
		a.PairQ(true, vecA, vecB, s, disp)
		a.PairQ(false, vecA, vecB, d, disp)
	}
	loop, to32, to16, last := b.nextLabel(), b.nextLabel(), b.nextLabel(), b.nextLabel()
	a.CmpImm(true, tmpC, 64)
	b.jcc(arm64.LS, to32)
	a.Label(loop)
	pair(0)
	pair(1)
	step(64)
	a.CmpImm(true, tmpC, 64)
	b.jcc(arm64.HI, loop)
	a.Label(to32) // 1 to 64 bytes are left
	a.CmpImm(true, tmpC, 32)
	b.jcc(arm64.LS, to16)
	pair(0)
	step(32)
	a.Label(to16) // 1 to 32
	a.CmpImm(true, tmpC, 16)
	b.jcc(arm64.LS, last)
	b.mem(arm64.LdrQ, vecA, s, at(0, 16))
	b.mem(arm64.StrQ, vecA, d, at(0, 16))
	a.Label(last)
}

// emitMemoryFill emits memory.fill dst val n.
func (b *Backend) emitMemoryFill(inst ir.Inst) {
	a := b.asm
	dst, val, n := inst.Args[0], inst.Args[1], inst.Args[2]
	const d = tmpB
	fail, try := b.bulkFail(inst)
	constN := b.bulkBounds(fail, n, struct {
		arg ir.Arg
		reg uint8
	}{dst, d})
	// d = destination address, tmpC = n; then tmpA = the byte in each of its eight,
	// vecA = 16 of it.
	if constN != 0 {
		b.loadInt(val, false, tmpA)
		a.VDup(arm64.B, vecA, tmpA)
		a.FmovFromFloat(true, tmpA, vecA)
	}
	done := b.nextLabel()
	b.emitBulkCases(constN, try, done, func(c bulkCase) {
		switch c {
		case bulkNone:
		case bulk1:
			b.mem(arm64.Strb, tmpA, d, 0)
		case bulkBig:
			// 64 bytes at a time, then 32 if more than that are left, then the 32
			// that end the fill.
			loop, to32, last := b.nextLabel(), b.nextLabel(), b.nextLabel()
			a.Add(true, regRet, d, tmpC) // the end
			a.CmpImm(true, tmpC, 64)
			b.jcc(arm64.LS, to32)
			a.Label(loop)
			a.PairQ(false, vecA, vecA, d, 0)
			a.PairQ(false, vecA, vecA, d, 32)
			a.AddImm(true, d, d, 64, false)
			a.SubImm(true, tmpC, tmpC, 64, false)
			a.CmpImm(true, tmpC, 64)
			b.jcc(arm64.HI, loop)
			a.Label(to32) // 1 to 64 bytes are left
			a.CmpImm(true, tmpC, 32)
			b.jcc(arm64.LS, last)
			a.PairQ(false, vecA, vecA, d, 0)
			a.Label(last)
			a.PairQ(false, vecA, vecA, regRet, -32)
		default:
			m := bulkMoves[c]
			r := uint8(tmpA)
			if m.vec {
				r = vecA
			}
			b.mem(m.store, r, d, 0)
			a.Add(true, d, d, tmpC)
			b.mem(m.store, r, d, -m.size)
		}
	})
	a.Label(done)
	if try {
		b.emitTryResult(inst.Dst, fail)
	}
}

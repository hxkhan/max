package differential

import (
	"encoding/binary"
	"math"
	"slices"
)

// This file generates valid WebAssembly modules from a string of bytes, for
// running on Max and on wazero and comparing what they do.
//
// A generated module always terminates and always does the same thing:
//
//   - Fuel. Global 0 counts down at every function entry and loop iteration, and
//     the module traps when it is spent. Loops and recursion are free otherwise.
//   - NaNs. The bits of a NaN that arithmetic produces are not fixed by the
//     specification, so every such result is replaced by the canonical NaN.
//
// The bytes steer every choice. When they run out every choice is the first
// one, which is always the smallest, so generation ends.

const (
	tI32  byte = 0x7f
	tI64  byte = 0x7e
	tF32  byte = 0x7d
	tF64  byte = 0x7c
	tV128 byte = 0x7b
	// tExtRef is an external reference. Only the host makes one that is not null, and
	// only the host can tell two apart (see the imports hostref and refval).
	tExtRef byte = 0x6f
)

// valTypes holds the scalar types first: the first four are all of them.
var valTypes = [6]byte{tI32, tI64, tF32, tF64, tV128, tV128}

type source struct {
	data []byte
	pos  int
}

func (s *source) byte() byte {
	if s.pos >= len(s.data) {
		return 0
	}
	b := s.data[s.pos]
	s.pos++
	return b
}

// intn returns a number in [0, n), 0 once the bytes are spent.
func (s *source) intn(n int) int {
	if n <= 1 {
		return 0
	}
	if n <= 256 {
		return int(s.byte()) % n
	}
	return (int(s.byte())<<8 | int(s.byte())) % n
}

// rare is true one time in n, and never once the bytes are spent.
func (s *source) rare(n int) bool { return s.intn(n) == n-1 }

func (s *source) u64() uint64 {
	var v uint64
	for range 8 {
		v = v<<8 | uint64(s.byte())
	}
	return v
}

var interestingInts = []uint64{
	0, 1, 2, 3, 7, 8, 31, 32, 63, 64, 255, 256, 0x7fff, 0x8000, 0xffff, 0x10000,
	0x7fffffff, 0x80000000, 0xffffffff, 0x100000000, math.MaxInt64, 1 << 63, math.MaxUint64,
	math.MaxUint64 - 1, 0xfffffffffffffff0, 0x5555555555555555, 0xaaaaaaaaaaaaaaaa,
}

var interestingFloats = []float64{
	0, math.Copysign(0, -1), 1, -1, 0.5, -0.5, 1.5, 2, 1e10, -1e10, 2147483647, 2147483648, -2147483648, -2147483649,
	4294967295, 4294967296, 9223372036854775807, -9223372036854775808, 1.8446744073709552e19,
	math.MaxFloat32, math.SmallestNonzeroFloat32, math.MaxFloat64, math.SmallestNonzeroFloat64,
	math.Inf(1), math.Inf(-1), math.NaN(), 0.1, 1e-40, 16777216, 16777217, 9007199254740993,
}

func (s *source) int() uint64 {
	if s.intn(3) != 2 {
		return interestingInts[s.intn(len(interestingInts))]
	}
	return s.u64()
}

// sigType returns a type for a parameter, result or local: any value type, or now and
// then an external reference.
func (s *source) sigType() byte {
	if s.intn(8) == 7 {
		return tExtRef
	}
	return s.valType()
}

// valType returns any value type, a vector one time in three.
func (s *source) valType() byte { return valTypes[s.intn(len(valTypes))] }

func (s *source) float() float64 {
	if s.intn(3) != 2 {
		return interestingFloats[s.intn(len(interestingFloats))]
	}
	f := math.Float64frombits(s.u64())
	if f != f {
		return math.NaN()
	}
	return f
}

type funcType struct {
	params, results []byte
}

type global struct {
	typ     byte
	mutable bool
	init    []byte // a constant expression, without its end
}

type label struct {
	result byte // 0 if none
	loop   bool
	// multi are the values a branch to a block with a function type carries: its
	// results, or a loop's parameters. Such a label has no result.
	multi []byte
}

// values returns the types of the values a branch to l carries.
func (l label) values() []byte {
	if l.result != 0 {
		return []byte{l.result}
	}
	return l.multi
}

type module struct {
	s       *source
	types   []funcType
	funcs   []int // the type of each generated function; function i has index i+1
	globals []global
	entries int
	bodies  [][]byte
	data    []byte
}

// Indexes fixed by the layout of a generated module.
const (
	typeEntry   = 0 // () -> i64
	typeHost    = 1 // (i64, i64) -> i64
	typeHost2   = 2 // (i64, i64) -> (i64, i64)
	typeHostF   = 3 // (f32, f64, i32, f64) -> f64
	typeHostMix = 4 // (i32, f32, i64, f64, f32, f64, i32, i64) -> (f64, f32, i32)
	typeHostRef = 5 // (externref, i64) -> externref
	typeRefVal  = 6 // (externref) -> i64
	typeVoid    = 7 // () -> ()
	firstType   = 8 // the first generated type
	funcHost    = 0
	funcHost2   = 1 // an import with two results
	funcHostF   = 2 // floats to the host and back
	funcHostMix = 3 // eight parameters of every scalar type, the last two on the stack, and three results
	funcHostRef = 4 // makes an external reference from one and a number
	funcRefVal  = 5 // the number that tells an external reference from another
	numImports  = 6
	globalFuel  = 0
	fuelAmount  = 300
	memPages    = 1
	maxPages    = 3
)

// fixedTypes are the types at the indexes above.
var fixedTypes = []funcType{
	{nil, []byte{tI64}},
	{[]byte{tI64, tI64}, []byte{tI64}},
	{[]byte{tI64, tI64}, []byte{tI64, tI64}},
	{[]byte{tF32, tF64, tI32, tF64}, []byte{tF64}},
	{[]byte{tI32, tF32, tI64, tF64, tF32, tF64, tI32, tI64}, []byte{tF64, tF32, tI32}},
	{[]byte{tExtRef, tI64}, []byte{tExtRef}},
	{[]byte{tExtRef}, []byte{tI64}},
	{nil, nil},
}

type funcGen struct {
	m      *module
	s      *source
	code   []byte
	locals []byte // types, parameters first
	nparam int
	labels []label
	budget int
	tmp32  int // locals for making NaNs canonical
	tmp64  int
	tmpV   int // a v128 local, for the same and for folding
	tmpRef int // a funcref local
	tmpExt int // an externref local
	bytes  int // three i32 locals for byteLoop, which other code uses too
	ft     funcType
}

func uleb(b []byte, v uint64) []byte { return binary.AppendUvarint(b, v) }

func sleb(b []byte, v int64) []byte {
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if (v == 0 && c&0x40 == 0) || (v == -1 && c&0x40 != 0) {
			return append(b, c)
		}
		b = append(b, c|0x80)
	}
}

func (c *funcGen) op(b ...byte) { c.code = append(c.code, b...) }
func (c *funcGen) u(v int)      { c.code = uleb(c.code, uint64(v)) }
func (c *funcGen) i32(v int32)  { c.op(0x41); c.code = sleb(c.code, int64(v)) }
func (c *funcGen) i64(v int64)  { c.op(0x42); c.code = sleb(c.code, v) }
func (c *funcGen) f32(v float32) {
	c.op(0x43)
	c.code = binary.LittleEndian.AppendUint32(c.code, math.Float32bits(v))
}
func (c *funcGen) f64(v float64) {
	c.op(0x44)
	c.code = binary.LittleEndian.AppendUint64(c.code, math.Float64bits(v))
}

func (c *funcGen) constant(t byte) {
	switch t {
	case tI32:
		c.i32(int32(c.s.int()))
	case tI64:
		c.i64(int64(c.s.int()))
	case tF32:
		c.f32(float32(c.s.float()))
	case tF64:
		c.f64(c.s.float())
	case tV128:
		c.simd(0x0c)
		c.code = append(c.code, c.s.vector()...)
	case tExtRef:
		c.op(0xd0, tExtRef) // ref.null
	}
}

// pickLocal returns a local of type t, or -1.
func (c *funcGen) pickLocal(t byte) int {
	start := c.s.intn(len(c.locals))
	for i := range c.locals {
		if j := (start + i) % len(c.locals); c.locals[j] == t && j != c.tmp32 && j != c.tmp64 && j != c.tmpV {
			return j
		}
	}
	return -1
}

func (c *funcGen) pickGlobal(t byte, mutable bool) int {
	globals := c.m.globals
	start := c.s.intn(len(globals))
	for i := range globals {
		j := (start + i) % len(globals)
		if j != globalFuel && globals[j].typ == t && (!mutable || globals[j].mutable) {
			return j
		}
	}
	return -1
}

func (c *funcGen) leaf(t byte) {
	switch c.s.intn(3) {
	case 1:
		if l := c.pickLocal(t); l >= 0 {
			c.op(0x20)
			c.u(l)
			return
		}
	case 2:
		if g := c.pickGlobal(t, false); g >= 0 {
			c.op(0x23)
			c.u(g)
			return
		}
	}
	c.constant(t)
}

// canonical replaces a NaN on top of the stack by the canonical one.
func (c *funcGen) canonical(t byte) {
	if t == tF32 {
		c.op(0x22)
		c.u(c.tmp32)
		c.op(0x43, 0x00, 0x00, 0xc0, 0x7f)
		c.op(0x20)
		c.u(c.tmp32)
		c.op(0x20)
		c.u(c.tmp32)
		c.op(0x5b, 0x1b) // f32.eq, select
	} else {
		c.op(0x22)
		c.u(c.tmp64)
		c.op(0x44, 0, 0, 0, 0, 0, 0, 0xf8, 0x7f)
		c.op(0x20)
		c.u(c.tmp64)
		c.op(0x20)
		c.u(c.tmp64)
		c.op(0x61, 0x1b) // f64.eq, select
	}
}

type conversion struct {
	op       []byte
	from, to byte
	nan      bool // the result may be a NaN whose bits are not fixed
}

var conversions = func() []conversion {
	list := []conversion{
		{[]byte{0xa7}, tI64, tI32, false},
		{[]byte{0xa8}, tF32, tI32, false}, {[]byte{0xa9}, tF32, tI32, false},
		{[]byte{0xaa}, tF64, tI32, false}, {[]byte{0xab}, tF64, tI32, false},
		{[]byte{0xac}, tI32, tI64, false}, {[]byte{0xad}, tI32, tI64, false},
		{[]byte{0xae}, tF32, tI64, false}, {[]byte{0xaf}, tF32, tI64, false},
		{[]byte{0xb0}, tF64, tI64, false}, {[]byte{0xb1}, tF64, tI64, false},
		{[]byte{0xb2}, tI32, tF32, false}, {[]byte{0xb3}, tI32, tF32, false},
		{[]byte{0xb4}, tI64, tF32, false}, {[]byte{0xb5}, tI64, tF32, false},
		{[]byte{0xb6}, tF64, tF32, true},
		{[]byte{0xb7}, tI32, tF64, false}, {[]byte{0xb8}, tI32, tF64, false},
		{[]byte{0xb9}, tI64, tF64, false}, {[]byte{0xba}, tI64, tF64, false},
		{[]byte{0xbb}, tF32, tF64, true},
		{[]byte{0xbc}, tF32, tI32, false}, {[]byte{0xbd}, tF64, tI64, false},
		{[]byte{0xbe}, tI32, tF32, false}, {[]byte{0xbf}, tI64, tF64, false},
	}
	// The saturating truncations.
	for i, ft := range []struct{ from, to byte }{
		{tF32, tI32}, {tF32, tI32}, {tF64, tI32}, {tF64, tI32},
		{tF32, tI64}, {tF32, tI64}, {tF64, tI64}, {tF64, tI64},
	} {
		list = append(list, conversion{[]byte{0xfc, byte(i)}, ft.from, ft.to, false})
	}
	return list
}()

type load struct {
	op    byte
	typ   byte
	align int // log2 of the width
}

var loads = []load{
	{0x28, tI32, 2}, {0x29, tI64, 3}, {0x2a, tF32, 2}, {0x2b, tF64, 3},
	{0x2c, tI32, 0}, {0x2d, tI32, 0}, {0x2e, tI32, 1}, {0x2f, tI32, 1},
	{0x30, tI64, 0}, {0x31, tI64, 0}, {0x32, tI64, 1}, {0x33, tI64, 1}, {0x34, tI64, 2}, {0x35, tI64, 2},
}

var stores = []load{
	{0x36, tI32, 2}, {0x37, tI64, 3}, {0x38, tF32, 2}, {0x39, tF64, 3},
	{0x3a, tI32, 0}, {0x3b, tI32, 1}, {0x3c, tI64, 0}, {0x3d, tI64, 1}, {0x3e, tI64, 2},
}

// address emits an address, nearly always within the first page. Now and then it is the
// low half of a 64-bit value, whose upper half must not count.
func (c *funcGen) address(d int) {
	if c.s.intn(5) == 4 {
		c.expr(tI64, d)
		c.i64(-1<<32 | 0xffff)
		c.op(0x83, 0xa7) // i64.and, i32.wrap_i64
		return
	}
	c.expr(tI32, d)
	if !c.s.rare(8) {
		c.i32(0xffff)
		c.op(0x71)
	}
}

// pair emits an operation on integers of type t with a constant and a second one on its
// result: the shapes the backends emit as one instruction (see regalloc.FindPairs).
func (c *funcGen) pair(t byte, d int) {
	konst, base := func(v int64) { c.i32(int32(v)) }, byte(0x6a) // i32.add
	eqz, ne := byte(0x45), byte(0x47)
	if t == tI64 {
		konst, base = c.i64, 0x7c
		eqz, ne = 0x50, 0x52
	}
	const add, sub, mul, and, or, xor, shl, rotr = 0, 1, 2, 7, 8, 9, 10, 14
	if c.s.intn(3) == 2 {
		// A test of some bits, often a single one.
		c.expr(t, d)
		mask := int64(1) << c.s.intn(64)
		if c.s.intn(3) == 2 {
			mask = int64(c.s.intn(1 << 16))
		}
		konst(mask)
		c.op(base + and)
		if c.s.intn(2) == 1 {
			c.op(eqz)
		} else {
			konst(0)
			c.op(ne)
		}
		if t == tI64 {
			c.op(0xad) // i64.extend_i32_u
		}
		return
	}
	first := func() {
		c.expr(t, d)
		konst(int64(c.s.intn(64)))
		if op := shl + c.s.intn(rotr-shl+2); op <= rotr {
			c.op(base + byte(op))
		} else {
			c.op(base + mul)
		}
	}
	second := base + [...]byte{add, sub, and, or, xor}[c.s.intn(5)]
	if c.s.intn(2) == 1 {
		c.expr(t, d)
		first()
	} else {
		first()
		c.expr(t, d)
	}
	c.op(second)
}

func (c *funcGen) memarg(align int) {
	c.u(c.s.intn(align + 1))
	switch c.s.intn(8) {
	case 0, 1, 2, 3:
		c.u(0)
	case 7:
		c.u(0xfff0 + c.s.intn(32))
	default:
		c.u(c.s.intn(64))
	}
}

// pickFunc returns a generated function whose first result is t (any function
// if t is 0), or -1. The result is an index into m.funcs.
func (c *funcGen) pickFunc(t byte) int {
	funcs := c.m.funcs
	start := c.s.intn(len(funcs))
	for i := range funcs {
		j := (start + i) % len(funcs)
		results := c.m.types[funcs[j]].results
		if t == 0 || (len(results) > 0 && results[0] == t) {
			return j
		}
	}
	return -1
}

// tailCall ends the function with a tail call (return_call, or return_call_indirect
// through the table) of a generated function with the same results, itself included,
// and reports whether there is one. The fuel ends a tail recursion.
func (c *funcGen) tailCall(d int) bool {
	funcs := c.m.funcs
	j, start := -1, c.s.intn(len(funcs))
	for i := range funcs {
		k := (start + i) % len(funcs)
		if slices.Equal(c.m.types[funcs[k]].results, c.ft.results) {
			j = k
			break
		}
	}
	if j < 0 {
		return false
	}
	for _, p := range c.m.types[funcs[j]].params {
		c.expr(p, d)
	}
	if c.s.intn(3) == 2 {
		// Now and then some other element, which may be empty or of another type.
		if c.s.rare(6) {
			c.expr(tI32, d)
			c.i32(int32(len(funcs) + 1))
			c.op(0x70) // i32.rem_u
		} else {
			c.i32(int32(j))
		}
		c.op(0x13)
		c.u(funcs[j])
		c.u(0)
	} else {
		c.op(0x12)
		c.u(j + numImports)
	}
	return true
}

// call calls generated function j, directly or through the table, and leaves
// its first keep results.
func (c *funcGen) call(j, keep, d int) {
	ft := c.m.types[c.m.funcs[j]]
	for _, p := range ft.params {
		c.expr(p, d)
	}
	if c.s.intn(4) == 3 {
		// Through the table, where function j is element j; now and then some
		// other element, whose type may not match.
		if c.s.rare(6) {
			c.expr(tI32, d)
			c.i32(int32(len(c.m.funcs) + 1))
			c.op(0x70) // i32.rem_u
		} else {
			c.i32(int32(j))
		}
		c.op(0x11)
		c.u(c.m.funcs[j])
		c.u(0)
	} else {
		c.op(0x10)
		c.u(j + numImports)
	}
	for range len(ft.results) - keep {
		c.op(0x1a)
	}
}

func (c *funcGen) push(l label) { c.labels = append(c.labels, l) }
func (c *funcGen) pop()         { c.labels = c.labels[:len(c.labels)-1] }

// expr emits code that leaves one value of type t.
func (c *funcGen) expr(t byte, d int) {
	c.budget--
	if d <= 0 || c.budget <= 0 {
		c.leaf(t)
		return
	}
	d--
	if t == tExtRef {
		c.extRef(d)
		return
	}
	if t == tI64 && c.s.intn(24) == 23 {
		// The number of an external reference.
		c.extRef(d)
		c.op(0x10, funcRefVal)
		return
	}
	if t == tI32 && c.tmpRef != 0 && c.s.intn(16) == 0 {
		c.refInt(d)
		return
	}
	float := t == tF32 || t == tF64
	choice := c.s.intn(21)
	if t == tV128 {
		switch choice {
		case 2, 3, 4, 5, 6, 7, 8, 9, 15, 17, 19, 20: // what is made for scalars only
			c.vector(d)
			return
		}
	}
	switch choice {
	default:
		c.leaf(t)

	case 19, 20: // out of a vector
		c.fromVector(t, d)

	case 2, 3, 4: // a binary operation
		if (t == tI32 || t == tI64) && c.s.intn(4) == 3 {
			c.pair(t, d)
			return
		}
		c.expr(t, d)
		c.expr(t, d)
		switch t {
		case tI32:
			c.op(0x6a + byte(c.s.intn(15)))
		case tI64:
			c.op(0x7c + byte(c.s.intn(15)))
		default:
			base := byte(0x92)
			if t == tF64 {
				base = 0xa0
			}
			n := c.s.intn(7)
			c.op(base + byte(n))
			if n != 6 { // copysign moves bits, and makes no NaN of its own
				c.canonical(t)
			}
		}

	case 5: // a unary operation
		c.expr(t, d)
		switch t {
		case tI32:
			c.op([]byte{0x67, 0x68, 0x69, 0xc0, 0xc1}[c.s.intn(5)])
		case tI64:
			c.op([]byte{0x79, 0x7a, 0x7b, 0xc2, 0xc3, 0xc4}[c.s.intn(6)])
		default:
			base := byte(0x8b)
			if t == tF64 {
				base = 0x99
			}
			n := c.s.intn(7)
			c.op(base + byte(n))
			if n >= 2 { // not abs and neg, which move bits
				c.canonical(t)
			}
		}

	case 6: // a comparison
		if t != tI32 {
			c.leaf(t)
			return
		}
		u := valTypes[c.s.intn(4)]
		c.expr(u, d)
		switch u {
		case tI32, tI64:
			base := byte(0x45)
			if u == tI64 {
				base = 0x50
			}
			n := c.s.intn(11)
			if n > 0 {
				c.expr(u, d)
			}
			c.op(base + byte(n))
		case tF32:
			c.expr(u, d)
			c.op(0x5b + byte(c.s.intn(6)))
		case tF64:
			c.expr(u, d)
			c.op(0x61 + byte(c.s.intn(6)))
		}

	case 7, 8: // a conversion
		start := c.s.intn(len(conversions))
		for i := range conversions {
			cv := conversions[(start+i)%len(conversions)]
			if cv.to == t {
				c.expr(cv.from, d)
				c.op(cv.op...)
				if cv.nan {
					c.canonical(t)
				}
				return
			}
		}

	case 9: // a load
		start := c.s.intn(len(loads))
		for i := range loads {
			l := loads[(start+i)%len(loads)]
			if l.typ == t {
				c.address(d)
				c.op(l.op)
				c.memarg(l.align)
				return
			}
		}

	case 10: // select
		c.expr(t, d)
		c.expr(t, d)
		c.expr(tI32, d)
		if c.s.intn(2) == 1 {
			c.op(0x1c, 0x01, t) // with its type written out
		} else {
			c.op(0x1b)
		}

	case 11: // if
		c.expr(tI32, d)
		c.op(0x04, t)
		c.push(label{result: t})
		c.stmts(d, 2)
		c.expr(t, d)
		c.op(0x05)
		c.stmts(d, 2)
		c.expr(t, d)
		c.pop()
		c.op(0x0b)

	case 12: // a block, which a branch may leave early with a value
		c.op(0x02, t)
		c.push(label{result: t})
		c.stmts(d, 3)
		if c.s.intn(2) == 1 {
			c.expr(t, d)
			c.expr(tI32, d)
			c.op(0x0d, 0x00, 0x1a) // br_if 0, drop
		}
		c.expr(t, d)
		c.pop()
		c.op(0x0b)

	case 13: // a call
		if t == tI64 && c.s.intn(4) == 3 {
			c.expr(tI64, d)
			c.expr(tI64, d)
			if c.s.intn(2) == 1 {
				// The import with two results, of which one is kept or both.
				c.op(0x10, funcHost2)
				c.op([]byte{0x85, 0x7d, 0x1a}[c.s.intn(3)]) // xor, sub, drop
				return
			}
			c.op(0x10, funcHost)
			return
		}
		if t == tF64 && c.s.intn(4) == 3 {
			if c.s.intn(2) == 1 {
				// The import with eight parameters, keeping its first result.
				c.hostMix(d)
				c.op(0x1a, 0x1a)
				return
			}
			for _, p := range fixedTypes[typeHostF].params {
				c.expr(p, d)
			}
			c.op(0x10, funcHostF)
			return
		}
		j := c.pickFunc(t)
		if j < 0 {
			c.leaf(t)
			return
		}
		c.call(j, 1, d)

	case 14: // local.tee
		l := c.pickLocal(t)
		if l < 0 {
			c.leaf(t)
			return
		}
		c.expr(t, d)
		c.op(0x22)
		c.u(l)

	case 15: // the size of memory, or growing it
		if t != tI32 {
			c.leaf(t)
			return
		}
		if c.s.intn(2) == 1 {
			c.i32(int32(c.s.intn(3)))
			c.op(0x40, 0x00)
		} else {
			c.op(0x3f, 0x00)
		}

	case 16: // statements first
		c.stmts(d, 2)
		c.expr(t, d)

	case 18: // br_table with a value, among the labels that want one of this type
		c.op(0x02, t)
		c.push(label{result: t})
		var targets []int
		for i, l := range c.labels {
			if l.result == t && !l.loop {
				targets = append(targets, len(c.labels)-1-i)
			}
		}
		c.stmts(d, 2)
		c.expr(t, d)
		c.expr(tI32, d)
		n := c.s.intn(4)
		c.op(0x0e)
		c.u(n)
		for range n {
			c.u(targets[c.s.intn(len(targets))])
		}
		// Mostly out of this block, so that what follows it runs.
		if c.s.intn(4) == 3 {
			c.u(targets[c.s.intn(len(targets))])
		} else {
			c.u(0)
		}
		c.pop()
		c.op(0x0b)

	case 17: // a float through its bits, and the other way
		switch t {
		case tI32:
			c.expr(tF32, d)
			c.op(0xbc)
		case tI64:
			c.expr(tF64, d)
			c.op(0xbd)
		case tF32:
			c.expr(tI32, d)
			c.op(0xbe)
		case tF64:
			c.expr(tI64, d)
			c.op(0xbf)
		}
	}
	_ = float
}

// byteLoop emits a loop that fills or copies memory a byte at a time, which the compiler
// replaces (see irgen.rewriteBulkLoops), or now and then one that is almost that. It
// needs no fuel: a count goes down, and where it starts at zero and passes it, the
// addresses leave the memory.
func (c *funcGen) byteLoop(d int) {
	dst, src, n := c.bytes, c.bytes+1, c.bytes+2
	get := func(l int) { c.op(0x20); c.u(l) }
	set := func(l int) { c.op(0x21); c.u(l) }
	move := func(l int, by int32) { get(l); c.i32(by); c.op(0x6a); set(l) }

	isCopy, near := c.s.intn(2) == 1, c.s.intn(2) == 1
	c.address(d)
	set(dst)
	if isCopy && near {
		get(dst)
		c.i32(int32(c.s.intn(80)) - 40)
		c.op(0x6a)
	} else {
		c.address(d)
	}
	set(src)
	if c.s.intn(2) == 1 {
		c.i32(int32(c.s.intn(200)))
	} else {
		c.expr(tI32, d)
		c.i32(0x7f)
		c.op(0x71)
	}
	set(n)

	form, testFirst := c.s.intn(3), c.s.intn(2) == 1 // 0: pointers up, 1: down, 2: indexed by the count
	compare := []byte{0x47, 0x4b, 0x4a}[c.s.intn(3)] // ne, gt_u, gt_s
	offset := func() {
		c.op(0x00)
		if c.s.rare(16) {
			c.u(c.s.intn(64))
		} else {
			c.u(0)
		}
	}
	address := func(l int) {
		get(l)
		if form == 2 {
			get(n)
			c.op(0x6a)
		}
	}
	step := func() {
		move(n, -1)
		if form != 2 {
			by := int32(1 - 2*form)
			move(dst, by)
			if isCopy {
				move(src, by)
			}
		}
	}
	store := func() {
		address(dst)
		if isCopy {
			address(src)
			c.op(0x2c + byte(c.s.intn(2)))
			offset()
		} else {
			get(src)
		}
		if c.s.rare(8) { // keep the byte
			if l := c.pickLocal(tI32); l >= 0 && l != dst && l != src && l != n {
				c.op(0x22)
				c.u(l)
			}
		}
		c.op(0x3a)
		offset()
	}
	test := func() { get(n); c.i32(0); c.op(compare) }

	if testFirst {
		c.op(0x02, 0x40, 0x03, 0x40)
		test()
		c.op(0x45, 0x0d, 0x01) // br_if out unless
	} else {
		c.op(0x03, 0x40)
	}
	if form == 0 || c.s.rare(4) {
		store()
		step()
	} else {
		step()
		store()
	}
	if testFirst {
		c.op(0x0c, 0x00, 0x0b, 0x0b)
	} else {
		test()
		c.op(0x0d, 0x00, 0x0b)
	}
}

// stmts emits up to limit statements.
func (c *funcGen) stmts(d, limit int) {
	for n := c.s.intn(limit + 1); n > 0; n-- {
		c.stmt(d)
	}
}

// fuel emits the check that ends a module that runs too long.
func (c *funcGen) fuel() {
	c.op(0x23, globalFuel, 0x45, 0x04, 0x40, 0x00, 0x0b) // if (fuel == 0) unreachable
	c.op(0x23, globalFuel, 0x41, 0x01, 0x6b, 0x24, globalFuel)
}

// branch emits a branch to an enclosing label, with the value it wants.
func (c *funcGen) branch(d int) {
	if len(c.labels) == 0 {
		return
	}
	i := c.s.intn(len(c.labels))
	l := c.labels[i]
	depth := len(c.labels) - 1 - i
	for _, t := range l.values() {
		c.expr(t, d)
	}
	// To a loop only on a condition: a loop is ended by its fuel otherwise.
	if l.loop || c.s.intn(3) != 2 {
		c.expr(tI32, d)
		c.op(0x0d)
		c.u(depth)
		for range l.values() {
			c.op(0x1a)
		}
	} else {
		c.op(0x0c)
		c.u(depth)
	}
}

// take consumes the values of the given types from the stack, the last on top: each
// into a local of its type, so that it is seen, or dropped.
func (c *funcGen) take(types []byte) {
	for i := len(types) - 1; i >= 0; i-- {
		if l := c.pickLocal(types[i]); l >= 0 && c.s.intn(5) != 4 {
			c.op(0x21)
			c.u(l)
		} else {
			c.op(0x1a)
		}
	}
}

// typedBlock emits a block, loop or if whose type is one of the function types: it
// takes that type's parameters from the stack and leaves its results. A body takes
// the parameters and makes the results, or, when the two are the same, may pass
// them through.
func (c *funcGen) typedBlock(d int) {
	ti := firstType + c.s.intn(len(c.m.types)-firstType)
	ft := c.m.types[ti]
	same := slices.Equal(ft.params, ft.results)
	body := func(limit int) {
		if same && c.s.intn(3) == 2 {
			return
		}
		c.take(ft.params)
		c.stmts(d, limit)
		for _, r := range ft.results {
			c.expr(r, d)
		}
	}
	for _, p := range ft.params {
		c.expr(p, d)
	}
	switch c.s.intn(3) {
	case 0:
		c.op(0x02)
		c.u(ti)
		c.push(label{multi: ft.results})
		body(3)
	case 1:
		c.op(0x03)
		c.u(ti)
		c.push(label{loop: true, multi: ft.params})
		c.fuel()
		body(3)
	default:
		c.expr(tI32, d)
		c.op(0x04)
		c.u(ti)
		c.push(label{multi: ft.results})
		body(2)
		if !same || c.s.intn(2) == 1 {
			c.op(0x05)
			body(2)
		}
	}
	c.pop()
	c.op(0x0b)
	c.take(ft.results)
}

// Reference types. Table 1 holds function references and is the one the generated code
// writes; table 0, which call_indirect goes through, is only copied into now and then,
// so that what the table instructions did is called. Indexes are mostly small
// constants, in the table or just outside it.
const (
	tFuncRef    = 0x70
	refTable    = 1
	refTableMin = 4
	refTableMax = 9
	refSegment  = 1 // the passive element segment: every generated function, then null
)

// tableIndex emits an i32 that is usually an index into the reference table.
func (c *funcGen) tableIndex(d int) {
	if c.s.intn(5) == 4 {
		c.expr(tI32, d)
		c.i32(7)
		c.op(0x71)
		return
	}
	c.i32(int32(c.s.intn(refTableMax + 2)))
}

// funcRef emits a function reference.
func (c *funcGen) funcRef(d int) {
	if d <= 0 {
		c.op(0x20)
		c.u(c.tmpRef)
		return
	}
	d--
	switch c.s.intn(8) {
	case 0:
		c.op(0xd0, tFuncRef) // ref.null
	case 1, 2:
		c.op(0xd2) // ref.func
		c.u(numImports + c.s.intn(len(c.m.funcs)))
	case 3, 4:
		c.tableIndex(d)
		c.op(0x25) // table.get
		c.u(c.s.intn(2))
	case 5:
		c.funcRef(d)
		c.op(0x22) // local.tee
		c.u(c.tmpRef)
	case 6:
		c.funcRef(d)
		c.funcRef(d)
		c.expr(tI32, d)
		c.op(0x1c, 1, tFuncRef) // select, with its type
	default:
		c.op(0x20)
		c.u(c.tmpRef)
	}
}

// Table 2 holds external references.
const (
	extTable    = 2
	extTableMin = 3
	extTableMax = 6
)

// extIndex emits an index into the table of external references, or one just outside it.
func (c *funcGen) extIndex() { c.i32(int32(c.s.intn(extTableMax + 2))) }

// extRef emits an external reference: null, or what the host made of another.
func (c *funcGen) extRef(d int) {
	c.budget--
	if d <= 0 || c.budget <= 0 {
		c.leaf(tExtRef)
		return
	}
	d--
	switch c.s.intn(9) {
	default:
		c.leaf(tExtRef)
	case 1, 2, 3:
		c.extRef(d)
		c.expr(tI64, d)
		c.op(0x10, funcHostRef)
	case 4:
		c.extIndex()
		c.op(0x25, extTable) // table.get
	case 5:
		if c.tmpExt == 0 {
			c.leaf(tExtRef)
			return
		}
		c.extRef(d)
		c.op(0x22) // local.tee
		c.u(c.tmpExt)
	case 6:
		c.extRef(d)
		c.extRef(d)
		c.expr(tI32, d)
		c.op(0x1c, 1, tExtRef) // select, with its type
	case 7:
		if j := c.pickFunc(tExtRef); j >= 0 {
			c.call(j, 1, d)
		} else {
			c.leaf(tExtRef)
		}
	}
}

// hostMix calls the import with eight parameters and leaves its three results.
func (c *funcGen) hostMix(d int) {
	for _, p := range fixedTypes[typeHostMix].params {
		c.expr(p, d)
	}
	c.op(0x10, funcHostMix)
}

// refInt emits an i32 made from the tables and references.
func (c *funcGen) refInt(d int) {
	switch c.s.intn(7) {
	case 4:
		c.extRef(d)
		c.op(0xd1) // ref.is_null
	case 5:
		c.extRef(d)
		c.i32(int32(c.s.intn(3)))
		c.op(0xfc, 0x0f, extTable) // table.grow
	case 6:
		c.op(0xfc, 0x10, extTable) // table.size
	case 0:
		c.funcRef(d)
		c.op(0xd1) // ref.is_null
	case 1:
		c.op(0xfc, 0x10) // table.size
		c.u(c.s.intn(2))
	case 2:
		c.funcRef(d)
		c.i32(int32(c.s.intn(3)))
		c.op(0xfc, 0x0f, refTable) // table.grow
	default:
		c.tableIndex(d)
		c.op(0x25, refTable, 0xd1)
	}
}

// refStmt emits a statement that writes a table or the reference local.
func (c *funcGen) refStmt(d int) {
	if c.tmpRef == 0 { // an entry function, which has no reference local
		c.op(0x01)
		return
	}
	count := func() { c.i32(int32(c.s.intn(4))) }
	switch c.s.intn(14) {
	case 9:
		c.extIndex()
		c.extRef(d)
		c.op(0x26, extTable) // table.set
	case 10:
		c.extRef(d)
		c.op(0x21)
		c.u(c.tmpExt)
	case 11:
		c.extIndex()
		c.extRef(d)
		count()
		c.op(0xfc, 0x11, extTable) // table.fill
	case 12:
		c.extIndex()
		c.extIndex()
		count()
		c.op(0xfc, 0x0e, extTable, extTable) // table.copy
	case 13:
		if g := c.pickGlobal(tExtRef, true); g >= 0 {
			c.extRef(d)
			c.op(0x24)
			c.u(g)
		}
	case 0, 1:
		c.tableIndex(d)
		c.funcRef(d)
		c.op(0x26, refTable) // table.set
	case 2:
		c.funcRef(d)
		c.op(0x21)
		c.u(c.tmpRef)
	case 3:
		c.tableIndex(d)
		c.funcRef(d)
		count()
		c.op(0xfc, 0x11, refTable) // table.fill
	case 4: // table.copy, within the reference table or from table 0
		c.tableIndex(d)
		c.tableIndex(d)
		count()
		c.op(0xfc, 0x0e, refTable)
		c.u(c.s.intn(2))
	case 5: // table.copy into the table that is called through
		c.i32(int32(c.s.intn(len(c.m.funcs) + 1)))
		c.tableIndex(d)
		c.i32(int32(c.s.intn(2)))
		c.op(0xfc, 0x0e, 0, refTable)
	case 6:
		c.tableIndex(d)
		c.i32(int32(c.s.intn(len(c.m.funcs) + 2)))
		count()
		c.op(0xfc, 0x0c, refSegment, refTable) // table.init
	case 7:
		if c.s.intn(4) == 0 {
			c.op(0xfc, 0x0d, refSegment) // elem.drop
		} else {
			c.op(0x01)
		}
	default:
		c.funcRef(d)
		c.i32(int32(c.s.intn(3)))
		c.op(0xfc, 0x0f, refTable, 0x1a) // table.grow, dropped
	}
}

// stmt emits code that leaves the stack as it found it.
func (c *funcGen) stmt(d int) {
	c.budget--
	if d <= 0 || c.budget <= 0 {
		c.op(0x01)
		return
	}
	d--
	switch c.s.intn(30) {
	case 28, 29: // a loop over bytes
		c.byteLoop(d)

	case 26, 27: // the import with eight parameters and three results
		c.hostMix(d)
		c.take(fixedTypes[typeHostMix].results)

	case 22, 23: // a block, loop or if with parameters and results
		c.typedBlock(d)

	case 24, 25: // a table or a reference
		c.refStmt(d)

	case 3, 4: // global.set
		t := c.s.valType()
		if g := c.pickGlobal(t, true); g >= 0 {
			c.expr(t, d)
			c.op(0x24)
			c.u(g)
		}

	case 5, 6, 7: // a store
		st := stores[c.s.intn(len(stores))]
		c.address(d)
		c.expr(st.typ, d)
		c.op(st.op)
		c.memarg(st.align)

	case 8: // drop
		c.expr(c.s.valType(), d)
		c.op(0x1a)

	case 9, 10: // if
		c.expr(tI32, d)
		c.op(0x04, 0x40)
		c.push(label{})
		c.stmts(d, 3)
		if c.s.intn(2) == 1 {
			c.op(0x05)
			c.stmts(d, 3)
		}
		c.pop()
		c.op(0x0b)

	case 11, 12: // a loop
		c.op(0x03, 0x40)
		c.push(label{loop: true})
		c.fuel()
		c.stmts(d, 3)
		c.expr(tI32, d)
		c.op(0x0d, 0x00)
		c.pop()
		c.op(0x0b)

	case 13: // a block
		c.op(0x02, 0x40)
		c.push(label{})
		c.stmts(d, 4)
		c.pop()
		c.op(0x0b)

	case 14: // a branch
		c.branch(d)

	case 15: // br_table, among the labels that want no value
		// Inside a block of its own, so that the code after it is reached.
		c.op(0x02, 0x40)
		c.push(label{})
		var targets []int
		for i, l := range c.labels {
			if l.result == 0 && len(l.multi) == 0 && !l.loop {
				targets = append(targets, len(c.labels)-1-i)
			}
		}
		c.expr(tI32, d)
		n := c.s.intn(4)
		c.op(0x0e)
		c.u(n)
		for range n {
			c.u(targets[c.s.intn(len(targets))])
		}
		c.u(0)
		c.pop()
		c.op(0x0b)

	case 16: // a call
		if j := c.pickFunc(0); j >= 0 {
			c.call(j, 0, d)
		}

	case 17: // memory.fill or memory.copy, of at most 255 bytes
		c.address(d)
		if c.s.intn(2) == 1 {
			c.expr(tI32, d)
			c.expr(tI32, d)
			c.i32(0xff)
			c.op(0x71, 0xfc, 0x0b, 0x00)
		} else {
			c.address(d)
			c.expr(tI32, d)
			c.i32(0xff)
			c.op(0x71, 0xfc, 0x0a, 0x00, 0x00)
		}

	case 18: // return
		if !c.s.rare(4) {
			c.op(0x01)
			return
		}
		if c.s.intn(2) == 1 && c.tailCall(d) {
			return
		}
		for _, r := range c.ft.results {
			c.expr(r, d)
		}
		c.op(0x0f)

	case 19: // unreachable
		if c.s.rare(8) {
			c.op(0x00)
		} else {
			c.op(0x01)
		}

	case 20, 21: // a vector store, whole or of one lane
		c.address(d)
		c.expr(tV128, d)
		if n := c.s.intn(5); n == 0 {
			c.simd(0x0b)
			c.memarg(4)
		} else {
			c.simd(0x58 + n - 1)
			c.memarg(n - 1)
			c.op(byte(c.s.intn(16 >> (n - 1))))
		}

	default: // local.set
		t := c.s.sigType()
		if l := c.pickLocal(t); l >= 0 {
			c.expr(t, d)
			c.op(0x21)
			c.u(l)
		}
	}
}

// body encodes a function body: its locals, code and end.
func body(nparam int, locals []byte, code []byte) []byte {
	var b []byte
	b = uleb(b, uint64(len(locals)-nparam))
	for _, t := range locals[nparam:] {
		b = append(b, 1, t)
	}
	b = append(b, code...)
	b = append(b, 0x0b)
	return append(uleb(nil, uint64(len(b))), b...)
}

func section(out []byte, id byte, content []byte) []byte {
	out = append(out, id)
	out = uleb(out, uint64(len(content)))
	return append(out, content...)
}

func name(b []byte, s string) []byte {
	b = uleb(b, uint64(len(s)))
	return append(b, s...)
}

// generate builds a module from data, and returns it with the number of entry
// functions it exports: "e0", "e1", ..., each () -> i64, and "state", () -> i64,
// which folds the globals into one value.
func generate(data []byte) (wasm []byte, entries int) {
	s := &source{data: data}
	m := &module{s: s}
	m.types = slices.Clone(fixedTypes)

	// Globals: the fuel, then some of each kind.
	m.globals = []global{{tI32, true, []byte{0x41, 0x00}}}
	for n := 2 + s.intn(6); n > 0; n-- {
		g := global{typ: s.valType(), mutable: s.intn(4) != 3}
		c := &funcGen{m: m, s: s}
		c.constant(g.typ)
		g.init = c.code
		m.globals = append(m.globals, g)
	}

	// One global always holds an external reference.
	m.globals = append(m.globals, global{tExtRef, true, []byte{0xd0, tExtRef}})

	// Function types and functions.
	for n := 1 + s.intn(5); n > 0; n-- {
		var ft funcType
		for p := s.intn(9); p > 0; p-- { // beyond six they are passed on the stack
			ft.params = append(ft.params, s.sigType())
		}
		for r := s.intn(4); r > 0; r-- {
			ft.results = append(ft.results, s.sigType())
		}
		m.types = append(m.types, ft)
	}
	for n := 1 + s.intn(6); n > 0; n-- {
		m.funcs = append(m.funcs, firstType+s.intn(len(m.types)-firstType))
	}

	for _, ti := range m.funcs {
		ft := m.types[ti]
		c := &funcGen{m: m, s: s, ft: ft, nparam: len(ft.params), budget: 30 + s.intn(120)}
		c.locals = append(c.locals, ft.params...)
		for n := s.intn(6); n > 0; n-- {
			c.locals = append(c.locals, s.sigType())
		}
		c.tmp32, c.tmp64, c.tmpV, c.tmpRef, c.tmpExt = len(c.locals), len(c.locals)+1, len(c.locals)+2, len(c.locals)+3, len(c.locals)+4
		c.bytes = len(c.locals) + 5
		c.locals = append(c.locals, tF32, tF64, tV128, tFuncRef, tExtRef, tI32, tI32, tI32)
		c.fuel()
		c.stmts(5, 5)
		if c.s.intn(4) != 3 || !c.tailCall(5) {
			for _, r := range ft.results {
				c.expr(r, 5)
			}
		}
		m.bodies = append(m.bodies, body(c.nparam, c.locals, c.code))
	}

	// Entries: each fills the fuel, calls a function with arguments of its
	// own, and folds the results into an i64.
	m.entries = len(m.funcs)
	for j, ti := range m.funcs {
		ft := m.types[ti]
		c := &funcGen{m: m, s: s}
		c.locals = []byte{tI64, tV128} // the fold, and a place to take a vector apart
		c.tmpV = 1
		c.i32(fuelAmount)
		c.op(0x24, globalFuel)
		for _, p := range ft.params {
			c.constant(p)
		}
		c.op(0x10)
		c.u(j + numImports)
		for i := len(ft.results) - 1; i >= 0; i-- {
			c.toI64(ft.results[i])
			c.op(0x20, 0x00, 0x42, 0x1f, 0x89, 0x85, 0x21, 0x00) // fold = rotl(fold, 31) ^ value
		}
		c.op(0x20, 0x00)
		m.bodies = append(m.bodies, body(0, c.locals, c.code))
	}
	{
		c := &funcGen{m: m, s: s, locals: []byte{tV128}}
		c.i64(0)
		for g := 1; g < len(m.globals); g++ {
			c.op(0x42, 0x1f, 0x89, 0x23)
			c.u(g)
			c.toI64(m.globals[g].typ)
			c.op(0x85)
		}
		m.bodies = append(m.bodies, body(0, c.locals, c.code))
	}

	// "fuel" fills the fuel, for the host to call a generated function itself.
	m.bodies = append(m.bodies, body(0, nil, []byte{0x41, 0xac, 0x02, 0x24, globalFuel}))

	m.data = make([]byte, s.intn(200))
	for i := range m.data {
		m.data[i] = s.byte()
	}
	return m.encode(), m.entries
}

// toI64 turns the value of type t on top of the stack into an i64 with the same bits.
func (c *funcGen) toI64(t byte) {
	switch t {
	case tI32:
		c.op(0xad)
	case tF32:
		c.op(0xbc, 0xad)
	case tF64:
		c.op(0xbd)
	case tExtRef:
		c.op(0x10, funcRefVal)
	case tV128:
		c.op(0x22)
		c.u(c.tmpV)
		c.simd(0x1d)
		c.op(0)
		c.op(0x42, 0x1f, 0x89, 0x20) // rotl 31
		c.u(c.tmpV)
		c.simd(0x1d)
		c.op(1)
		c.op(0x85)
	}
}

func (m *module) encode() []byte {
	out := []byte("\x00asm\x01\x00\x00\x00")

	var b []byte
	b = uleb(b, uint64(len(m.types)))
	for _, ft := range m.types {
		b = append(b, 0x60)
		b = uleb(b, uint64(len(ft.params)))
		b = append(b, ft.params...)
		b = uleb(b, uint64(len(ft.results)))
		b = append(b, ft.results...)
	}
	out = section(out, 1, b)

	b = []byte{numImports}
	for i, n := range []string{"host", "host2", "hostf", "hostmix", "hostref", "refval"} {
		b = name(b, "env")
		b = name(b, n)
		b = append(b, 0x00, byte(typeHost+i))
	}
	out = section(out, 2, b)

	nfuncs := len(m.funcs) + m.entries + 2
	b = uleb(nil, uint64(nfuncs))
	for _, ti := range m.funcs {
		b = uleb(b, uint64(ti))
	}
	for range m.entries + 1 {
		b = append(b, typeEntry)
	}
	b = append(b, typeVoid) // "fuel"
	out = section(out, 3, b)

	// A table with every generated function, and one element left empty; then the
	// table of references that the code writes.
	b = []byte{3, 0x70, 0x00}
	b = uleb(b, uint64(len(m.funcs)+1))
	b = append(b, 0x70, 0x01, refTableMin, refTableMax)
	b = append(b, tExtRef, 0x01, extTableMin, extTableMax)
	out = section(out, 4, b)

	out = section(out, 5, []byte{1, 0x01, memPages, maxPages})

	b = uleb(nil, uint64(len(m.globals)))
	for _, g := range m.globals {
		mut := byte(0)
		if g.mutable {
			mut = 1
		}
		b = append(b, g.typ, mut)
		b = append(b, g.init...)
		b = append(b, 0x0b)
	}
	out = section(out, 6, b)

	b = uleb(nil, uint64(2*m.entries+2))
	for i := range m.entries {
		b = name(b, "e"+string(rune('0'+i)))
		b = append(b, 0x00)
		b = uleb(b, uint64(numImports+len(m.funcs)+i))
	}
	b = name(b, "state")
	b = append(b, 0x00)
	b = uleb(b, uint64(numImports+len(m.funcs)+m.entries))
	// The generated functions themselves, for the host to call with arguments of its own.
	for j := range m.funcs {
		b = name(b, "f"+string(rune('0'+j)))
		b = append(b, 0x00)
		b = uleb(b, uint64(numImports+j))
	}
	b = name(b, "fuel")
	b = append(b, 0x00)
	b = uleb(b, uint64(numImports+len(m.funcs)+m.entries+1))
	out = section(out, 7, b)

	b = []byte{2, 0x00, 0x41, 0x00, 0x0b}
	b = uleb(b, uint64(len(m.funcs)))
	for j := range m.funcs {
		b = uleb(b, uint64(j+numImports))
	}
	// The passive segment, its elements written as expressions.
	b = append(b, 0x05, tFuncRef)
	b = uleb(b, uint64(len(m.funcs)+1))
	for j := range m.funcs {
		b = append(b, 0xd2)
		b = uleb(b, uint64(j+numImports))
		b = append(b, 0x0b)
	}
	b = append(b, 0xd0, tFuncRef, 0x0b)
	out = section(out, 9, b)

	b = uleb(nil, uint64(len(m.bodies)))
	for _, body := range m.bodies {
		b = append(b, body...)
	}
	out = section(out, 10, b)

	b = []byte{1, 0x00, 0x41, 0x00, 0x0b}
	b = uleb(b, uint64(len(m.data)))
	b = append(b, m.data...)
	out = section(out, 11, b)
	return out
}

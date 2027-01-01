package differential

import (
	"encoding/binary"
	"math"
)

// This file is the vector part of the generator: every instruction of the
// fixed-width SIMD proposal. The relaxed ones are left out, as their results
// are not fixed.

// simd emits the vector instruction n.
func (c *funcGen) simd(n int) {
	c.op(0xfd)
	c.u(n)
}

// vector returns the sixteen bytes of a vector constant.
func (s *source) vector() []byte {
	b := make([]byte, 0, 16)
	switch s.intn(6) {
	case 0:
		for range 2 {
			b = binary.LittleEndian.AppendUint64(b, s.int())
		}
	case 1:
		for range 4 {
			b = binary.LittleEndian.AppendUint32(b, uint32(s.int()))
		}
	case 2:
		for range 4 {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(s.float())))
		}
	case 3:
		for range 2 {
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(s.float()))
		}
	case 4:
		for range 8 {
			b = binary.LittleEndian.AppendUint16(b, uint16(s.int()))
		}
	default:
		for range 16 {
			b = append(b, s.byte())
		}
	}
	return b
}

// canonicalV replaces the NaN lanes of the vector on top of the stack by the
// canonical NaN; the lanes are f32 or f64.
func (c *funcGen) canonicalV(f32 bool) {
	c.op(0x22)
	c.u(c.tmpV)
	c.simd(0x0c)
	if f32 {
		for range 4 {
			c.op(0x00, 0x00, 0xc0, 0x7f)
		}
	} else {
		for range 2 {
			c.op(0, 0, 0, 0, 0, 0, 0xf8, 0x7f)
		}
	}
	c.op(0x20)
	c.u(c.tmpV)
	c.op(0x20)
	c.u(c.tmpV)
	if f32 {
		c.simd(0x41) // f32x4.eq
	} else {
		c.simd(0x47) // f64x2.eq
	}
	c.simd(0x52) // v128.bitselect: the value where it equals itself
}

// vecOp is a vector instruction and the lanes whose NaNs it may make: 0 for
// none, 32 or 64.
type vecOp struct {
	op  int
	nan int
}

func vecOps(nan int, ranges ...[2]int) []vecOp {
	var list []vecOp
	for _, r := range ranges {
		for op := r[0]; op <= r[1]; op++ {
			list = append(list, vecOp{op, nan})
		}
	}
	return list
}

// vecUnary are the instructions from one vector to one vector.
var vecUnary = append(append(
	vecOps(0, [2]int{0x4d, 0x4d}, [2]int{0x60, 0x62}, [2]int{0x7c, 0x81}, [2]int{0x87, 0x8a},
		[2]int{0xa0, 0xa1}, [2]int{0xa7, 0xaa}, [2]int{0xc0, 0xc1}, [2]int{0xc7, 0xca},
		[2]int{0xe0, 0xe1}, [2]int{0xec, 0xed}, [2]int{0xf8, 0xff}),
	vecOps(32, [2]int{0x67, 0x6a}, [2]int{0xe3, 0xe3}, [2]int{0x5e, 0x5e})...),
	vecOps(64, [2]int{0x74, 0x75}, [2]int{0x7a, 0x7a}, [2]int{0x94, 0x94}, [2]int{0xef, 0xef}, [2]int{0x5f, 0x5f})...)

// vecBinary are the instructions from two vectors to one vector.
var vecBinary = append(append(
	vecOps(0, [2]int{0x0e, 0x0e}, [2]int{0x23, 0x4c}, [2]int{0x4e, 0x51}, [2]int{0x65, 0x66},
		[2]int{0x6e, 0x73}, [2]int{0x76, 0x79}, [2]int{0x7b, 0x7b}, [2]int{0x82, 0x82}, [2]int{0x85, 0x86},
		[2]int{0x8e, 0x93}, [2]int{0x95, 0x99}, [2]int{0x9b, 0x9f}, [2]int{0xae, 0xae}, [2]int{0xb1, 0xb1},
		[2]int{0xb5, 0xba}, [2]int{0xbc, 0xbf}, [2]int{0xce, 0xce}, [2]int{0xd1, 0xd1}, [2]int{0xd5, 0xdf},
		[2]int{0xea, 0xeb}, [2]int{0xf6, 0xf7}),
	vecOps(32, [2]int{0xe4, 0xe9})...),
	vecOps(64, [2]int{0xf0, 0xf5})...)

// vecShifts take a vector and an i32.
var vecShifts = vecOps(0, [2]int{0x6b, 0x6d}, [2]int{0x8b, 0x8d}, [2]int{0xab, 0xad}, [2]int{0xcb, 0xcd})

// vecTests go from a vector to an i32: any_true, and all_true and bitmask
// of each shape.
var vecTests = []int{0x53, 0x63, 0x64, 0x83, 0x84, 0xa3, 0xa4, 0xc3, 0xc4}

// lane describes the instructions that read or write one lane.
type lane struct {
	extract []int // one, or the signed and the unsigned
	replace int
	splat   int
	typ     byte
	count   int
}

var lanes = []lane{
	{[]int{0x15, 0x16}, 0x17, 0x0f, tI32, 16},
	{[]int{0x18, 0x19}, 0x1a, 0x10, tI32, 8},
	{[]int{0x1b}, 0x1c, 0x11, tI32, 4},
	{[]int{0x1d}, 0x1e, 0x12, tI64, 2},
	{[]int{0x1f}, 0x20, 0x13, tF32, 4},
	{[]int{0x21}, 0x22, 0x14, tF64, 2},
}

// vecLoads are the loads that make a vector, with the log2 of their width.
var vecLoads = []struct{ op, align int }{
	{0x00, 4}, {0x01, 3}, {0x02, 3}, {0x03, 3}, {0x04, 3}, {0x05, 3}, {0x06, 3},
	{0x07, 0}, {0x08, 1}, {0x09, 2}, {0x0a, 3}, {0x5c, 2}, {0x5d, 3},
}

func (c *funcGen) vecOp(o vecOp) {
	c.simd(o.op)
	if o.nan != 0 {
		c.canonicalV(o.nan == 32)
	}
}

// vector emits code that leaves one v128, made by a vector instruction.
func (c *funcGen) vector(d int) {
	switch c.s.intn(16) {
	default:
		c.expr(tV128, d)
		c.expr(tV128, d)
		c.vecOp(vecBinary[c.s.intn(len(vecBinary))])

	case 4, 5, 6:
		c.expr(tV128, d)
		c.vecOp(vecUnary[c.s.intn(len(vecUnary))])

	case 7: // a shift, mostly by a small count
		c.expr(tV128, d)
		c.expr(tI32, d)
		c.vecOp(vecShifts[c.s.intn(len(vecShifts))])

	case 8: // a splat
		l := lanes[c.s.intn(len(lanes))]
		c.expr(l.typ, d)
		c.simd(l.splat)

	case 9, 10: // one lane replaced
		l := lanes[c.s.intn(len(lanes))]
		c.expr(tV128, d)
		c.expr(l.typ, d)
		c.simd(l.replace)
		c.op(byte(c.s.intn(l.count)))

	case 11:
		c.expr(tV128, d)
		c.expr(tV128, d)
		c.expr(tV128, d)
		c.simd(0x52) // v128.bitselect

	case 12:
		c.expr(tV128, d)
		c.expr(tV128, d)
		c.simd(0x0d) // i8x16.shuffle
		for range 16 {
			c.op(byte(c.s.intn(32)))
		}

	case 13:
		l := vecLoads[c.s.intn(len(vecLoads))]
		c.address(d)
		c.simd(l.op)
		c.memarg(l.align)

	case 14: // one lane loaded
		n := c.s.intn(4)
		c.address(d)
		c.expr(tV128, d)
		c.simd(0x54 + n)
		c.memarg(n)
		c.op(byte(c.s.intn(16 >> n)))

	case 15:
		c.constant(tV128)
	}
}

// fromVector emits code that leaves a scalar of type t taken out of a vector.
func (c *funcGen) fromVector(t byte, d int) {
	if t == tI32 && c.s.intn(2) == 1 {
		c.expr(tV128, d)
		c.simd(vecTests[c.s.intn(len(vecTests))])
		return
	}
	start := c.s.intn(len(lanes))
	for i := range lanes {
		if l := lanes[(start+i)%len(lanes)]; l.typ == t {
			c.expr(tV128, d)
			c.simd(l.extract[c.s.intn(len(l.extract))])
			c.op(byte(c.s.intn(l.count)))
			return
		}
	}
	c.leaf(t)
}

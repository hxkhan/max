// Package divmagic computes the magic numbers that turn a division by a constant into
// a multiply and a shift: Granlund and Montgomery's method, with the numbers computed
// as in Hacker's Delight (figures 10-1 and 10-2; the unsigned one is magicu2, which
// has an answer for every divisor). A divide takes 20 to 40 cycles on amd64 where the
// multiply takes 3 or 4, and C divides by constants all the time: every pointer
// difference is one. The backends emit the operations (see their divByConst).
package divmagic

// Signed returns the magic number and shift for the signed division of n-bit values
// by d, which must not be 0, 1, -1 or the most negative value. The quotient is
//
//	q = mulhi(x, m); q += x if d > 0 && m < 0; q -= x if d < 0 && m > 0; q >>= s (arithmetic); q += q >>> (n-1)
//
// with mulhi the high n bits of the signed 2n-bit product.
func Signed(n uint, d int64) (m int64, s uint) {
	mask := uint64(1)<<(n-1)<<1 - 1 // n ones (n may be 64)
	two := uint64(1) << (n - 1)
	ad := uint64(d)
	if d < 0 {
		ad = uint64(-d)
	}
	ad &= mask
	t := two + uint64(d)>>63 // 2^(n-1), plus 1 for a negative d
	anc := t - 1 - t%ad      // |nc|: the largest multiple of ad below 2^(n-1), minus 1
	p := n - 1
	q1, r1 := two/anc, two-(two/anc)*anc
	q2, r2 := two/ad, two-(two/ad)*ad
	for {
		p++
		q1, r1 = 2*q1&mask, 2*r1&mask
		if r1 >= anc {
			q1++
			r1 -= anc
		}
		q2, r2 = 2*q2&mask, 2*r2&mask
		if r2 >= ad {
			q2++
			r2 -= ad
		}
		if delta := ad - r2; !(q1 < delta || (q1 == delta && r1 == 0)) {
			break
		}
	}
	m = signExtend(q2+1, n)
	if d < 0 {
		m = signExtend(uint64(-m), n)
	}
	return m, p - n
}

// Unsigned returns the magic number and shift for the unsigned division of n-bit values
// by d, which must be greater than 1. The quotient is
//
//	q = mulhi(x, m) >> s
//
// or, when add is set (the magic number needed n+1 bits),
//
//	t = mulhi(x, m); q = (((x - t) >> 1) + t) >> (s - 1)
//
// with mulhi the high n bits of the unsigned 2n-bit product.
func Unsigned(n uint, d uint64) (m uint64, s uint, add bool) {
	mask := uint64(1)<<(n-1)<<1 - 1
	two := uint64(1) << (n - 1)
	d &= mask
	nc := mask - (mask-d+1)%d // -1 - (-d mod d), in n bits
	p := n - 1
	q1, r1 := two/nc, two-(two/nc)*nc
	q2, r2 := (two-1)/d, (two-1)-((two-1)/d)*d
	for {
		p++
		if r1 >= nc-r1 {
			q1, r1 = (2*q1+1)&mask, (2*r1-nc)&mask
		} else {
			q1, r1 = 2*q1&mask, 2*r1&mask
		}
		if r2+1 >= d-r2 {
			if q2 >= two-1 {
				add = true
			}
			q2, r2 = (2*q2+1)&mask, (2*r2+1-d)&mask
		} else {
			if q2 >= two {
				add = true
			}
			q2, r2 = 2*q2&mask, (2*r2+1)&mask
		}
		if delta := d - 1 - r2; !(p < 2*n && (q1 < delta || (q1 == delta && r1 == 0))) {
			break
		}
	}
	return (q2 + 1) & mask, p - n, add
}

// signExtend returns the n-bit value v as a signed integer.
func signExtend(v uint64, n uint) int64 {
	return int64(v<<(64-n)) >> (64 - n)
}

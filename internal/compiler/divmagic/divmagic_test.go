package divmagic

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"testing"
)

// The magic numbers are checked by running the quotient sequences the emitters use
// (see assembleIntDivRem64), step for step, against Go's division.

func sdiv64(x, d int64) int64 {
	m, s := Signed(64, d)
	hi, _ := bits.Mul64(uint64(x), uint64(m))
	q := int64(hi)
	// The unsigned product's high half, corrected to the signed one.
	if x < 0 {
		q -= m
	}
	if m < 0 {
		q -= x
	}
	if d > 0 && m < 0 {
		q += x
	}
	if d < 0 && m > 0 {
		q -= x
	}
	q >>= s
	return q + int64(uint64(q)>>63)
}

func sdiv32(x, d int32) int32 {
	m, s := Signed(32, int64(d))
	q := int32((int64(x) * m) >> 32)
	if d > 0 && m < 0 {
		q += x
	}
	if d < 0 && m > 0 {
		q -= x
	}
	q >>= s
	return q + int32(uint32(q)>>31)
}

func udiv64(x, d uint64) uint64 {
	m, s, add := Unsigned(64, d)
	t, _ := bits.Mul64(x, m)
	if !add {
		return t >> s
	}
	return (((x - t) >> 1) + t) >> (s - 1)
}

func udiv32(x, d uint32) uint32 {
	m, s, add := Unsigned(32, uint64(d))
	t := uint32((uint64(x) * m) >> 32)
	if !add {
		return t >> s
	}
	return (((x - t) >> 1) + t) >> (s - 1)
}

func TestDivisionMagic(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	divisors := []int64{2, 3, 5, 6, 7, 9, 10, 11, 12, 13, 25, 40, 100, 125, 641, 1000, 1023, 1025, 65535, 65537,
		math.MaxInt32 - 1, math.MaxInt32, math.MaxInt32 + 1, math.MaxUint32, math.MaxUint32 + 2,
		1<<40 + 3, math.MaxInt64 - 1, math.MaxInt64}
	for i := 0; i < 200; i++ {
		divisors = append(divisors, r.Int64N(1<<20)+2, r.Int64())
	}
	dividends := []int64{0, 1, -1, 2, -2, 7, -7, math.MaxInt32, math.MinInt32, math.MaxInt64, math.MinInt64, math.MinInt64 + 1, -1 << 40}
	for i := 0; i < 2000; i++ {
		dividends = append(dividends, r.Int64(), r.Int64N(1<<32), -r.Int64N(1<<32), r.Int64N(1000)-500)
	}
	for _, d := range divisors {
		for _, sign := range []int64{1, -1} {
			d := d * sign
			if d == 0 || d == 1 || d == -1 || d == math.MinInt64 {
				continue
			}
			for _, x := range dividends {
				if got, want := sdiv64(x, d), x/d; got != want {
					t.Fatalf("64-bit %d / %d = %d, want %d", x, d, got, want)
				}
				if d32, x32 := int32(d), int32(x); int64(d32) == d && d32 != 0 && d32 != 1 && d32 != -1 && d32 != math.MinInt32 {
					if got, want := sdiv32(x32, d32), x32/d32; got != want {
						t.Fatalf("32-bit %d / %d = %d, want %d", x32, d32, got, want)
					}
				}
			}
		}
		if ud := uint64(d); ud > 1 {
			for _, x := range dividends {
				ux := uint64(x)
				if got, want := udiv64(ux, ud), ux/ud; got != want {
					t.Fatalf("unsigned 64-bit %d / %d = %d, want %d", ux, ud, got, want)
				}
				if ud32, ux32 := uint32(ud), uint32(ux); uint64(ud32) == ud && ud32 > 1 {
					if got, want := udiv32(ux32, ud32), ux32/ud32; got != want {
						t.Fatalf("unsigned 32-bit %d / %d = %d, want %d", ux32, ud32, got, want)
					}
				}
			}
		}
	}
	// Every 32-bit unsigned divisor up to a limit, with a few dividends each.
	for d := uint32(2); d < 5000; d++ {
		for _, x := range []uint32{0, 1, d - 1, d, d + 1, 2*d - 1, math.MaxUint32, math.MaxUint32 - d, 123456789} {
			if got, want := udiv32(x, d), x/d; got != want {
				t.Fatalf("unsigned 32-bit %d / %d = %d, want %d", x, d, got, want)
			}
		}
		for _, x := range []int32{0, 1, -1, int32(d) - 1, int32(d), -int32(d), math.MaxInt32, math.MinInt32, math.MinInt32 + 1} {
			if got, want := sdiv32(x, int32(d)), x/int32(d); got != want {
				t.Fatalf("32-bit %d / %d = %d, want %d", x, d, got, want)
			}
			if got, want := sdiv32(x, -int32(d)), x/-int32(d); got != want {
				t.Fatalf("32-bit %d / %d = %d, want %d", x, -int32(d), got, want)
			}
		}
	}
}

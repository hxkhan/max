package max_test

import (
	"math"
	"testing"

	"github.com/hxkhan/max"
)

func TestEncodeDecode(t *testing.T) {
	// i32
	i32s := []int32{0, 1, -1, 42, -42, math.MaxInt32, math.MinInt32}
	for _, v := range i32s {
		encoded := max.EncodeI32(v)
		decoded := max.DecodeI32(encoded)
		if decoded != v {
			t.Fatalf("i32 mismatch: have %d, got %d", v, decoded)
		}
	}

	// u32
	u32s := []uint32{0, 1, 42, math.MaxUint32}
	for _, v := range u32s {
		encoded := max.EncodeU32(v)
		decoded := max.DecodeU32(encoded)
		if decoded != v {
			t.Fatalf("u32 mismatch: have %d, got %d", v, decoded)
		}
	}

	// i64
	i64s := []int64{0, 1, -1, 42, -42, math.MaxInt64, math.MinInt64}
	for _, v := range i64s {
		encoded := max.EncodeI64(v)
		decoded := max.DecodeI64(encoded)
		if decoded != v {
			t.Fatalf("i64 mismatch: have %d, got %d", v, decoded)
		}
	}

	// f32
	f32s := []float32{0, 1.5, -1.5, 42.125, float32(math.Pi)}
	for _, v := range f32s {
		encoded := max.EncodeF32(v)
		decoded := max.DecodeF32(encoded)
		if decoded != v {
			t.Fatalf("f32 mismatch: have %f, got %f", v, decoded)
		}
	}

	// f64
	f64s := []float64{0, 1.5, -1.5, 42.125, math.Pi, math.E}
	for _, v := range f64s {
		encoded := max.EncodeF64(v)
		decoded := max.DecodeF64(encoded)
		if decoded != v {
			t.Fatalf("f64 mismatch: have %f, got %f", v, decoded)
		}
	}
}

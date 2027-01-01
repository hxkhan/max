package wasm

import (
	"bytes"
	"math"
	"testing"
)

func TestReadVarUint32(t *testing.T) {
	tests := []struct {
		input []byte
		want  uint32
	}{
		{[]byte{0x00}, 0},
		{[]byte{0x01}, 1},
		{[]byte{0x7F}, 127},
		{[]byte{0x80, 0x01}, 128},
		{[]byte{0xE5, 0x8E, 0x26}, 624485},
		{[]byte{0xFF, 0xFF, 0xFF, 0xFF, 0x0F}, math.MaxUint32},
	}

	for _, tc := range tests {
		r := bytes.NewReader(tc.input)
		got, err := ReadVarUint32(r)
		if err != nil {
			t.Fatalf("ReadVarUint32(%v) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Errorf("ReadVarUint32(%v) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestReadVarInt32(t *testing.T) {
	tests := []struct {
		input []byte
		want  int32
	}{
		{[]byte{0x00}, 0},
		{[]byte{0x01}, 1},
		{[]byte{0x7F}, -1},
		{[]byte{0x80, 0x7F}, -128},
		{[]byte{0xC0, 0x00}, 64},
		{[]byte{0x9B, 0xF1, 0x59}, -624485},
	}

	for _, tc := range tests {
		r := bytes.NewReader(tc.input)
		got, err := ReadVarInt32(r)
		if err != nil {
			t.Fatalf("ReadVarInt32(%v) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Errorf("ReadVarInt32(%v) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestReadVarInt64(t *testing.T) {
	tests := []struct {
		input []byte
		want  int64
	}{
		{[]byte{0x00}, 0},
		{[]byte{0x01}, 1},
		{[]byte{0x7F}, -1},
		{[]byte{0x80, 0x7F}, -128},
		{[]byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x7F}, math.MinInt64},
	}

	for _, tc := range tests {
		r := bytes.NewReader(tc.input)
		got, err := ReadVarInt64(r)
		if err != nil {
			t.Fatalf("ReadVarInt64(%v) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Errorf("ReadVarInt64(%v) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

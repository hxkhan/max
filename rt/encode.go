package rt

import "math"

// EncodeI32 encodes an int32 as a 64-bit Wasm value slot.
func EncodeI32(input int32) uint64 {
	return uint64(uint32(input))
}

// DecodeI32 decodes a 64-bit Wasm value slot as an int32.
func DecodeI32(input uint64) int32 {
	return int32(input)
}

// EncodeU32 encodes a uint32 as a 64-bit Wasm value slot.
func EncodeU32(input uint32) uint64 {
	return uint64(input)
}

// DecodeU32 decodes a 64-bit Wasm value slot as a uint32.
func DecodeU32(input uint64) uint32 {
	return uint32(input)
}

// EncodeI64 encodes an int64 as a 64-bit Wasm value slot.
func EncodeI64(input int64) uint64 {
	return uint64(input)
}

// DecodeI64 decodes a 64-bit Wasm value slot as an int64.
func DecodeI64(input uint64) int64 {
	return int64(input)
}

// EncodeF32 encodes a float32 as a 64-bit Wasm value slot.
func EncodeF32(input float32) uint64 {
	return uint64(math.Float32bits(input))
}

// DecodeF32 decodes a 64-bit Wasm value slot as a float32.
func DecodeF32(input uint64) float32 {
	return math.Float32frombits(uint32(input))
}

// EncodeF64 encodes a float64 as a 64-bit Wasm value slot.
func EncodeF64(input float64) uint64 {
	return math.Float64bits(input)
}

// DecodeF64 decodes a 64-bit Wasm value slot as a float64.
func DecodeF64(input uint64) float64 {
	return math.Float64frombits(input)
}

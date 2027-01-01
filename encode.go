package max

import "github.com/hxkhan/max/rt"

// The slot encodings, which package rt defines; see there.

func EncodeI32(input int32) uint64   { return rt.EncodeI32(input) }
func DecodeI32(input uint64) int32   { return rt.DecodeI32(input) }
func EncodeU32(input uint32) uint64  { return rt.EncodeU32(input) }
func DecodeU32(input uint64) uint32  { return rt.DecodeU32(input) }
func EncodeI64(input int64) uint64   { return rt.EncodeI64(input) }
func DecodeI64(input uint64) int64   { return rt.DecodeI64(input) }
func EncodeF32(input float32) uint64 { return rt.EncodeF32(input) }
func DecodeF32(input uint64) float32 { return rt.DecodeF32(input) }
func EncodeF64(input float64) uint64 { return rt.EncodeF64(input) }
func DecodeF64(input uint64) float64 { return rt.DecodeF64(input) }

package wasm

import (
	"errors"
	"io"
)

var (
	ErrIntegerRepresentationTooLong = errors.New("integer representation too long")
	ErrIntegerTooLarge              = errors.New("integer too large")
	ErrOverflow                     = ErrIntegerTooLarge
	ErrUnexpectedEOF                = errors.New("leb128: unexpected EOF")
)

// ByteReader represents a reader capable of reading byte-by-byte.
type ByteReader interface {
	io.Reader
	io.ByteReader
}

// ReadVarUint32 reads an unsigned 32-bit LEB128 integer.
func ReadVarUint32(r io.ByteReader) (uint32, error) {
	var result uint32
	var shift uint
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		if shift == 28 {
			if (b & 0x80) != 0 {
				return 0, ErrIntegerRepresentationTooLong
			}
			if (b & 0x70) != 0 {
				return 0, ErrIntegerTooLarge
			}
		} else if shift >= 35 {
			return 0, ErrIntegerRepresentationTooLong
		}
		result |= uint32(b&0x7f) << shift
		if (b & 0x80) == 0 {
			break
		}
		shift += 7
	}
	return result, nil
}

// ReadVarInt32 reads a signed 32-bit LEB128 integer.
func ReadVarInt32(r io.ByteReader) (int32, error) {
	var result int32
	var shift uint
	var b byte
	var err error
	for {
		b, err = r.ReadByte()
		if err != nil {
			return 0, err
		}
		if shift == 28 {
			if (b & 0x80) != 0 {
				return 0, ErrIntegerRepresentationTooLong
			}
			signBit := (b & 0x08) != 0
			unused := b & 0x70
			if (!signBit && unused != 0) || (signBit && unused != 0x70) {
				return 0, ErrIntegerTooLarge
			}
		} else if shift >= 35 {
			return 0, ErrIntegerRepresentationTooLong
		}
		result |= int32(b&0x7f) << shift
		shift += 7
		if (b & 0x80) == 0 {
			break
		}
	}
	if shift < 32 && (b&0x40) != 0 {
		result |= -1 << shift
	}
	return result, nil
}

// ReadVarInt64 reads a signed 64-bit LEB128 integer.
func ReadVarInt64(r io.ByteReader) (int64, error) {
	var result int64
	var shift uint
	var b byte
	var err error
	for {
		b, err = r.ReadByte()
		if err != nil {
			return 0, err
		}
		if shift == 63 {
			if (b & 0x80) != 0 {
				return 0, ErrIntegerRepresentationTooLong
			}
			signBit := (b & 0x01) != 0
			unused := b & 0x7e
			if (!signBit && unused != 0) || (signBit && unused != 0x7e) {
				return 0, ErrIntegerTooLarge
			}
		} else if shift >= 70 {
			return 0, ErrIntegerRepresentationTooLong
		}
		result |= int64(b&0x7f) << shift
		shift += 7
		if (b & 0x80) == 0 {
			break
		}
	}
	if shift < 64 && (b&0x40) != 0 {
		result |= -1 << shift
	}
	return result, nil
}

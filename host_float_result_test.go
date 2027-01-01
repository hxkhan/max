package max_test

import (
	"math"
	"testing"

	"github.com/hxkhan/max"
)

// hostFloatWasm encodes
//
//	(import "env" "h" (func (result <float>)))
//	(func (export "f") (result <int>) (<int>.reinterpret_<float> (call 0)))
func hostFloatWasm(floatType, intType, reinterpret byte) []byte {
	return []byte{
		0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
		0x01, 0x09, 0x02, 0x60, 0x00, 0x01, floatType, 0x60, 0x00, 0x01, intType,
		0x02, 0x09, 0x01, 0x03, 'e', 'n', 'v', 0x01, 'h', 0x00, 0x00,
		0x03, 0x02, 0x01, 0x01,
		0x07, 0x05, 0x01, 0x01, 'f', 0x00, 0x01,
		0x0a, 0x07, 0x01, 0x05, 0x00, 0x10, 0x00, reinterpret, 0x0b,
	}
}

// Host functions return float results as raw bits in RAX; the JIT must not read them
// from XMM0, which holds whatever the Go runtime left there.
func TestHostCallFloatResults(t *testing.T) {
	cases := []struct {
		name   string
		typ    max.ValType
		wasm   []byte
		bits   uint64
		result uint64
	}{
		{"f64", max.ValTypeF64, hostFloatWasm(0x7c, 0x7e, 0xbd), math.Float64bits(2.5), math.Float64bits(2.5)},
		{"f32", max.ValTypeF32, hostFloatWasm(0x7d, 0x7f, 0xbc), uint64(math.Float32bits(-1.25)), uint64(math.Float32bits(-1.25))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eng, err := max.NewEngine()
			if err != nil {
				t.Fatal(err)
			}
			defer eng.Close()
			eng.NewHostModule("env").ExportFunc("h", nil, []max.ValType{tc.typ}, func(c *max.Caller, args []uint64) uint64 {
				return tc.bits
			})
			inst, err := eng.InstantiateNamed(tc.wasm, "host_"+tc.name)
			if err != nil {
				t.Fatal(err)
			}
			defer inst.Close()
			got, err := inst.Func("f").Call0()
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.result {
				t.Errorf("host %s result bits = %#x, want %#x", tc.name, got, tc.result)
			}
		})
	}
}

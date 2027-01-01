package differential

import (
	"context"
	"encoding/binary"
	"math"
	"math/rand"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// This file is the host's side of the generated modules beyond the two integer imports:
// imports that take and return floats and external references, and calls of the
// generated functions themselves with arguments of every type.
//
// A host function here works on the 64-bit words both runtimes hand it, an i32 or f32 in
// the low half of its word, so that one function serves both and nothing is converted
// on the way. A word with anything in its upper half where an i32 or f32 belongs makes
// the result different, so it shows.

func f32of(w uint64) float64 { return float64(math.Float32frombits(uint32(w))) }
func f64of(w uint64) float64 { return math.Float64frombits(w) }

// f64bits and f32bits return the bits of a result, with one NaN for all of them.
func f64bits(f float64) uint64 {
	if f != f {
		return 0x7ff8000000000000
	}
	return math.Float64bits(f)
}

func f32bits(f float32) uint64 {
	if f != f {
		return 0x7fc00000
	}
	return uint64(math.Float32bits(f))
}

// dirty is not zero if any of the words has something above its low 32 bits.
func dirty(words ...uint64) uint64 {
	var d uint64
	for _, w := range words {
		d |= w >> 32
	}
	return d
}

type hostImport struct {
	name string
	typ  int // its type, an index into fixedTypes
	fn   func(args, res []uint64)
}

var hostImports = []hostImport{
	{"hostf", typeHostF, func(a, res []uint64) {
		res[0] = f64bits(f32of(a[0]) + f64of(a[1])*float64(int32(a[2])) - f64of(a[3]))
		if dirty(a[0], a[2]) != 0 {
			res[0] = math.Float64bits(12345)
		}
	}},
	{"hostmix", typeHostMix, func(a, res []uint64) {
		res[0] = f64bits(f64of(a[3]) + f32of(a[1])*f64of(a[5]))
		res[1] = f32bits(float32(f32of(a[4])) - float32(int32(a[6])))
		res[2] = uint64(uint32(a[0])*31 + uint32(a[6]) + uint32(a[2]>>7) + uint32(a[7]))
		if dirty(a[0], a[1], a[4], a[6]) != 0 {
			res[2] ^= 0xdead
		}
	}},
	// A reference is a number here. Zero is the null reference.
	{"hostref", typeHostRef, func(a, res []uint64) {
		if (a[0]+a[1])%5 == 0 {
			res[0] = 0
			return
		}
		res[0] = (a[0]*7+a[1]%13)<<1 | 1
	}},
	{"refval", typeRefVal, func(a, res []uint64) { res[0] = a[0]*1000003 + 1 }},
}

func maxTypes(types []byte) []max.ValType {
	out := make([]max.ValType, len(types))
	for i, t := range types {
		out[i] = max.ValType(t)
	}
	return out
}

func registerOnMax(m *max.HostModule) {
	for _, h := range hostImports {
		ft := fixedTypes[h.typ]
		m.ExportFuncN(h.name, maxTypes(ft.params), maxTypes(ft.results),
			func(c *max.Caller, args, res []uint64) { h.fn(args, res) })
	}
}

func registerOnWazero(b wazero.HostModuleBuilder) wazero.HostModuleBuilder {
	for _, h := range hostImports {
		ft := fixedTypes[h.typ]
		np, nr := len(ft.params), len(ft.results)
		b = b.NewFunctionBuilder().WithGoModuleFunction(api.GoModuleFunc(func(_ context.Context, _ api.Module, stack []uint64) {
			args := append([]uint64(nil), stack[:np]...)
			res := make([]uint64, nr)
			h.fn(args, res)
			copy(stack, res)
		}), ft.params, ft.results).Export(h.name)
	}
	return b
}

// A directCall is a generated function the module exports as "f0", "f1", ..., for the
// host to call with arguments of its own.
type directCall struct {
	name            string
	params, results []byte
}

// directCalls reads them from the module, so that a module kept as a file is called
// the same way as when it was made.
func directCalls(wasmBytes []byte) []directCall {
	mod, err := wasm.DecodeModule(wasmBytes, "")
	if err != nil {
		return nil
	}
	var calls []directCall
	for _, e := range mod.Exports {
		if e.Kind != 0 || len(e.Name) != 2 || e.Name[0] != 'f' {
			continue
		}
		ft, err := mod.FunctionType(e.Index)
		if err != nil {
			continue
		}
		c := directCall{name: e.Name}
		for _, p := range ft.Params {
			c.params = append(c.params, byte(p))
		}
		for _, r := range ft.Results {
			c.results = append(c.results, byte(r))
		}
		calls = append(calls, c)
	}
	return calls
}

// args returns the argument words of the call in the given round: one for each
// parameter, two for a vector, low half first. They depend on nothing but the
// function's name, its types and the round.
func (d directCall) args(round int) []uint64 {
	data := make([]byte, 40*len(d.params))
	rand.New(rand.NewSource(int64(d.name[1])*1000 + int64(round))).Read(data)
	s := &source{data: data}
	var words []uint64
	for _, p := range d.params {
		switch p {
		case tI32:
			words = append(words, uint64(uint32(s.int())))
		case tI64:
			words = append(words, s.int())
		case tF32:
			words = append(words, uint64(math.Float32bits(float32(s.float()))))
		case tF64:
			words = append(words, math.Float64bits(s.float()))
		case tV128:
			v := s.vector()
			words = append(words, binary.LittleEndian.Uint64(v), binary.LittleEndian.Uint64(v[8:]))
		default: // a reference: null or one of three
			words = append(words, uint64(s.intn(4)))
		}
	}
	return words
}

// foldWords folds result words into one, an i32 or f32 by its low half.
func (d directCall) foldWords(words []uint64) uint64 {
	var h uint64
	i := 0
	for _, r := range d.results {
		n := 1
		if r == tV128 {
			n = 2
		}
		for ; n > 0 && i < len(words); n-- {
			w := words[i]
			i++
			if r == tI32 || r == tF32 {
				w = uint64(uint32(w))
			}
			h = (h<<31 | h>>33) ^ w
			h *= 0x9e3779b97f4a7c15
		}
	}
	return h
}

func (d directCall) onWazero(ctx context.Context, mod api.Module, round int) outcome {
	if _, err := mod.ExportedFunction("fuel").Call(ctx); err != nil {
		return outcome{trapped: true}
	}
	res, err := mod.ExportedFunction(d.name).Call(ctx, d.args(round)...)
	if err != nil {
		return outcome{trapped: true}
	}
	return outcome{result: d.foldWords(res)}
}

func (d directCall) onMax(inst *max.Instance, round int) outcome {
	if _, err := inst.Func("fuel").Call(); err != nil {
		return outcome{trapped: true}
	}
	f := inst.Func(d.name)
	words := d.args(round)
	for i, p := range d.params {
		if p == tV128 {
			var v [16]byte
			binary.LittleEndian.PutUint64(v[:], words[0])
			binary.LittleEndian.PutUint64(v[8:], words[1])
			f.SetArgV128(i, v)
			words = words[2:]
			continue
		}
		f.SetArg(i, words[0])
		words = words[1:]
	}
	first, err := f.CallRaw()
	if err != nil {
		return outcome{trapped: true}
	}
	var res []uint64
	for i, r := range d.results {
		if r == tV128 {
			v := f.V128Result()
			if i > 0 {
				v = f.ResultV128(i)
			}
			res = append(res, binary.LittleEndian.Uint64(v[:]), binary.LittleEndian.Uint64(v[8:]))
		} else if i == 0 {
			res = append(res, first)
		} else {
			res = append(res, f.Result(i))
		}
	}
	return outcome{result: d.foldWords(res)}
}

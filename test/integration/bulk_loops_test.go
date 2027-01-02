package integration_test

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/testcfg"
	"github.com/hxkhan/max/internal/wasm"
)

// The locals of a byte loop: the destination, the source or the byte to fill with, a
// count or end, the step of the loops that take one, and an index that starts at zero.
const (
	lDst = iota
	lSrc
	lN
	lStep
	lI
	numLoopLocals
)

// A byteLoop is a loop over local variables that stores a byte, as WebAssembly code and
// as the same thing in Go.
type byteLoop struct {
	name  string
	plain bool // it must stay a loop
	code  []byte
	run   func(v *[numLoopLocals]uint32, m *loopMemory)
}

// loopMemory is one page. An access outside it panics, as the loop traps.
type loopMemory [1 << 16]byte

func wasmCode(parts ...any) (b []byte) {
	for _, p := range parts {
		switch p := p.(type) {
		case int:
			b = append(b, byte(p))
		case []byte:
			b = append(b, p...)
		}
	}
	return b
}

// byteLoops returns loops of every form the compiler replaces, and a few that only look
// like them.
func byteLoops() (loops []byteLoop) {
	const plus, eqz, end = 0x6A, 0x45, 0x0B
	get := func(l int) []byte { return []byte{0x20, byte(l)} }
	num := func(n int) []byte { return []byte{0x41, byte(n) & 0x7F} } // -64 to 63
	move := func(l int, by []byte) []byte { return wasmCode(get(l), by, plus, 0x21, l) }
	index := func(base, i int) []byte {
		if i < 0 {
			return get(base)
		}
		return wasmCode(get(base), get(i), plus)
	}

	type compare struct {
		name  string
		op    int
		holds func(x, y uint32) bool
	}
	ne := compare{"ne", 0x47, func(x, y uint32) bool { return x != y }}
	up := []compare{
		ne,
		{"lt_u", 0x49, func(x, y uint32) bool { return x < y }},
		{"lt_s", 0x48, func(x, y uint32) bool { return int32(x) < int32(y) }},
	}
	down := []compare{
		ne,
		{"gt_u", 0x4B, func(x, y uint32) bool { return x > y }},
		{"gt_s", 0x4A, func(x, y uint32) bool { return int32(x) > int32(y) }},
	}

	// The loop that stores this way leaves the last byte in the step local.
	const keepsByte = "keeps the byte"

	// A loop goes on while cmp holds for x and y, tested before or after an iteration,
	// and in one moves some of the locals, before or after the byte is stored.
	type change struct {
		local int
		by    int // 1, -1, or 0 for the step local
	}
	add := func(name string, plain, isCopy, testFirst, moveFirst bool, i int, changes []change, cmp compare, x, y int) {
		var moves, body []byte
		for _, c := range changes {
			by := num(c.by)
			if c.by == 0 {
				by = get(lStep)
			}
			moves = append(moves, move(c.local, by)...)
		}
		value := get(lSrc)
		if isCopy {
			value = wasmCode(index(lSrc, i), 0x2D, 0, 0)
		}
		if name == keepsByte {
			value = wasmCode(value, 0x22, lStep)
		}
		store := wasmCode(index(lDst, i), value, 0x3A, 0, 0)
		if moveFirst {
			body = wasmCode(moves, store)
		} else {
			body = wasmCode(store, moves)
		}
		right := num(0)
		if y >= 0 {
			right = get(y)
		}
		test := wasmCode(get(x), right, cmp.op)
		var code []byte
		if testFirst {
			code = wasmCode(0x02, 0x40, 0x03, 0x40, test, eqz, 0x0D, 1, body, 0x0C, 0, end, end)
		} else {
			code = wasmCode(0x03, 0x40, body, test, 0x0D, 0, end)
		}
		kind, when := "fill", "after"
		if isCopy {
			kind = "copy"
		}
		if testFirst {
			when = "before"
		}
		loops = append(loops, byteLoop{
			name:  fmt.Sprintf("%s/%s/%s/%s", kind, name, cmp.name, when),
			plain: plain,
			code:  code,
			run: func(v *[numLoopLocals]uint32, m *loopMemory) {
				holds := func() bool {
					if y < 0 {
						return cmp.holds(v[x], 0)
					}
					return cmp.holds(v[x], v[y])
				}
				advance := func() {
					for _, c := range changes {
						if c.by == 0 {
							v[c.local] += v[lStep]
						} else {
							v[c.local] += uint32(c.by)
						}
					}
				}
				for !testFirst || holds() {
					if moveFirst {
						advance()
					}
					off := uint32(0)
					if i >= 0 {
						off = v[i]
					}
					b := byte(v[lSrc])
					if isCopy {
						b = m[v[lSrc]+off]
					}
					if name == keepsByte {
						v[lStep] = uint32(b)
						if !isCopy {
							v[lStep] = v[lSrc]
						}
					}
					m[v[lDst]+off] = b
					if !moveFirst {
						advance()
					}
					if !testFirst && !holds() {
						break
					}
				}
			},
		})
	}

	for _, isCopy := range []bool{false, true} {
		for _, first := range []bool{false, true} {
			pointers := func(by int) []change {
				if isCopy {
					return []change{{lDst, by}, {lSrc, by}}
				}
				return []change{{lDst, by}}
			}
			for _, cmp := range up {
				add("range", false, isCopy, first, false, -1, append(pointers(1), change{lStep, 1}), cmp, lStep, lN)
				add("index", false, isCopy, first, false, lI, []change{{lI, 1}}, cmp, lI, lN)
			}
			for _, cmp := range down {
				add("count", false, isCopy, first, true, lN, []change{{lN, -1}}, cmp, lN, -1)
				add("pointers", false, isCopy, first, false, -1, append(pointers(1), change{lN, -1}), cmp, lN, -1)
				add("count and pointers", false, isCopy, first, false, -1, append([]change{{lN, -1}}, pointers(1)...), cmp, lN, -1)
				add("pointers down", false, isCopy, first, true, -1, append(pointers(-1), change{lN, -1}), cmp, lN, -1)
			}
			add("step", false, isCopy, first, false, lI, []change{{lI, 0}}, ne, lI, lN)
			add("step pointers", false, isCopy, first, false, -1, append([]change{{lDst, 0}}, append(pointers(0)[1:], change{lN, -1})...), ne, lN, -1)
			add(keepsByte, true, isCopy, first, false, -1, append(pointers(1), change{lN, -1}), ne, lN, -1)
			// The pointers move by one byte and the count by anything.
			add("other count", true, isCopy, first, false, -1, append(pointers(1), change{lN, 0}), down[1], lN, -1)
		}
	}
	return loops
}

// loopModule returns a module with a page of memory that exports the loops by number.
// Each takes the first four locals and returns a sum that shows what all end as.
func loopModule(loops []byteLoop) []byte {
	uleb := func(b []byte, v int) []byte {
		for ; v >= 0x80; v >>= 7 {
			b = append(b, byte(v)|0x80)
		}
		return append(b, byte(v))
	}
	section := func(b []byte, id int, content []byte) []byte {
		return append(uleb(append(b, byte(id)), len(content)), content...)
	}
	funcs, exports, code := uleb(nil, len(loops)), uleb(nil, len(loops)+1), uleb(nil, len(loops))
	exports = append(exports, 3, 'm', 'e', 'm', 2, 0)
	for i, l := range loops {
		funcs = append(funcs, 0)
		name := fmt.Sprintf("f%d", i)
		exports = append(uleb(append(append(exports, byte(len(name))), name...), 0), uleb(nil, i)...)
		body := wasmCode(1, 1, 0x7F, l.code, 0x41, 0)
		for v := range numLoopLocals {
			body = wasmCode(body, 0x20, v, 0x41, 2*v+1, 0x6C, 0x6A)
		}
		body = append(body, 0x0B)
		code = append(uleb(code, len(body)), body...)
	}
	bin := []byte{0, 'a', 's', 'm', 1, 0, 0, 0}
	bin = section(bin, 1, []byte{1, 0x60, 4, 0x7F, 0x7F, 0x7F, 0x7F, 1, 0x7F})
	bin = section(bin, 3, funcs)
	bin = section(bin, 5, []byte{1, 1, 1, 1})
	bin = section(bin, 7, exports)
	return section(bin, 10, code)
}

// runGo runs the loop in Go, and returns the sum of its locals and whether it traps.
func (l *byteLoop) runGo(args [4]uint32, m *loopMemory) (sum uint32, trap bool) {
	defer func() {
		if recover() != nil {
			trap = true
		}
	}()
	v := [numLoopLocals]uint32{args[0], args[1], args[2], args[3]}
	l.run(&v, m)
	for i, x := range v {
		sum += x * uint32(2*i+1)
	}
	return sum, false
}

// loopArgs returns arguments for a loop: mostly short ranges, often overlapping, at the
// end of the memory or reaching past it, and now and then ones that wrap around.
func loopArgs(r *rand.Rand) [4]uint32 {
	n := uint32(r.IntN(70))
	if r.IntN(3) == 0 {
		n = uint32(r.IntN(3000))
	}
	place := func() uint32 {
		switch r.IntN(6) {
		case 0:
			return 1<<16 - n + uint32(r.IntN(5)) - 2
		case 1:
			return n + uint32(r.IntN(5)) - 2 // the start, for a loop that goes down
		case 2:
			return uint32(r.IntN(40)) - 20
		}
		return 5000 + uint32(r.IntN(50000))
	}
	dst, src := place(), place()
	if r.IntN(2) == 0 {
		src = dst + uint32(r.IntN(81)) - 40
	}
	step := []uint32{1, 1, 1, ^uint32(0), ^uint32(0), 2, 5, ^uint32(2)}[r.IntN(8)]
	switch r.IntN(20) {
	case 0:
		n = 0
	case 1:
		n = -n
	case 2:
		n |= 1 << 31
	}
	if r.IntN(4) == 0 {
		// For the loops that count from the step to n, past the largest number too.
		if r.IntN(2) == 0 {
			n = 1<<31 + uint32(r.IntN(100)) - 50
		}
		if step = n - uint32(r.IntN(100)); step == 0 {
			step = 1
		}
	}
	return [4]uint32{dst, src, n, step}
}

func TestByteLoops(t *testing.T) {
	loops := byteLoops()
	bin := loopModule(loops)
	for _, c := range testcfg.Matrix() {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			eng, err := max.NewEngineWithConfig(c.Cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer eng.Close()
			inst, err := eng.Instantiate(bin)
			if err != nil {
				t.Fatal(err)
			}
			defer inst.Close()
			mem := inst.Memory()
			r := rand.New(rand.NewPCG(1, 2))
			want := new(loopMemory)
			for i := range loops {
				fn := inst.Func(fmt.Sprintf("f%d", i))
				traps := 0
				for range 150 {
					for j := range want {
						want[j] = byte(j*7 ^ j>>8)
					}
					copy(mem.Bytes(), want[:])
					args := loopArgs(r)
					sum, trap := loops[i].runGo(args, want)
					got, err := fn.Call(uint64(args[0]), uint64(args[1]), uint64(args[2]), uint64(args[3]))
					var te *max.TrapError
					switch {
					case trap && !(errors.As(err, &te) && te.Code == max.TrapCodeMemoryOutOfBounds):
						t.Fatalf("%s%v: %v, want a trap", loops[i].name, args, err)
					case !trap && (err != nil || uint32(got) != sum):
						t.Fatalf("%s%v = %#x, %v, want %#x", loops[i].name, args, got, err, sum)
					case !bytes.Equal(mem.Bytes(), want[:]):
						t.Fatalf("%s%v: wrong memory", loops[i].name, args)
					}
					if trap {
						traps++
					}
				}
				if traps == 0 || traps == 150 {
					t.Errorf("%s: %d of 150 calls trapped", loops[i].name, traps)
				}
			}
		})
	}
}

// Every loop above that should be replaced is.
func TestByteLoopsReplaced(t *testing.T) {
	loops := byteLoops()
	mod, err := wasm.DecodeModule(loopModule(loops), "loops")
	if err != nil {
		t.Fatal(err)
	}
	var st ir.State
	st.Init()
	m, err := irgen.GenerateModule(&st, mod, irgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range loops {
		replaced := false
		for _, inst := range m.Funcs[i].Code {
			replaced = replaced || inst.Kind == ir.InstTryMemoryFill || inst.Kind == ir.InstTryMemoryCopy
		}
		if replaced == l.plain {
			t.Errorf("%s: replaced %t", l.name, replaced)
		}
	}
}

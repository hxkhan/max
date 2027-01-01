package arm64

import (
	"bufio"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"math/bits"
	"os"
	"strings"
	"testing"
)

var writeCases = flag.Bool("cases", false, "write testdata/cases.s, the input of testdata/golden.sh")

// Each case is an instruction as an assembler writes it and the call that encodes it.
// testdata/golden.txt holds what LLVM's assembler makes of each (see testdata/golden.sh).
type encCase struct {
	text string
	emit func(a *Assembler)
}

func encCases() []encCase {
	var cs []encCase
	add := func(text string, emit func(a *Assembler)) { cs = append(cs, encCase{text, emit}) }
	x := func(is64 bool, r uint8) string {
		if r == ZR {
			if is64 {
				return "xzr"
			}
			return "wzr"
		}
		if is64 {
			return fmt.Sprintf("x%d", r)
		}
		return fmt.Sprintf("w%d", r)
	}
	regs := [][3]uint8{{0, 1, 2}, {16, 17, 30}, {7, 20, 28}, {30, 0, 15}}
	for _, is64 := range []bool{false, true} {
		for _, rr := range regs {
			d, n, m := rr[0], rr[1], rr[2]
			D, N, M := x(is64, d), x(is64, n), x(is64, m)
			add(fmt.Sprintf("add %s, %s, %s", D, N, M), func(a *Assembler) { a.Add(is64, d, n, m) })
			add(fmt.Sprintf("sub %s, %s, %s", D, N, M), func(a *Assembler) { a.Sub(is64, d, n, m) })
			add(fmt.Sprintf("adds %s, %s, %s", D, N, M), func(a *Assembler) { a.Adds(is64, d, n, m) })
			add(fmt.Sprintf("subs %s, %s, %s", D, N, M), func(a *Assembler) { a.Subs(is64, d, n, m) })
			add(fmt.Sprintf("add %s, %s, %s, lsl #3", D, N, M), func(a *Assembler) { a.AddShifted(is64, d, n, m, LSL, 3) })
			add(fmt.Sprintf("cmp %s, %s", N, M), func(a *Assembler) { a.Cmp(is64, n, m) })
			add(fmt.Sprintf("neg %s, %s", D, M), func(a *Assembler) { a.Neg(is64, d, m) })
			add(fmt.Sprintf("add %s, %s, #4095", D, N), func(a *Assembler) { a.AddImm(is64, d, n, 4095, false) })
			add(fmt.Sprintf("add %s, %s, #5, lsl #12", D, N), func(a *Assembler) { a.AddImm(is64, d, n, 5, true) })
			add(fmt.Sprintf("sub %s, %s, #16", D, N), func(a *Assembler) { a.SubImm(is64, d, n, 16, false) })
			add(fmt.Sprintf("subs %s, %s, #1", D, N), func(a *Assembler) { a.SubsImm(is64, d, n, 1, false) })
			add(fmt.Sprintf("adds %s, %s, #1", D, N), func(a *Assembler) { a.AddsImm(is64, d, n, 1, false) })
			add(fmt.Sprintf("cmp %s, #77", N), func(a *Assembler) { a.CmpImm(is64, n, 77) })
			add(fmt.Sprintf("cmn %s, #1", N), func(a *Assembler) { a.CmnImm(is64, n, 1) })
			add(fmt.Sprintf("mul %s, %s, %s", D, N, M), func(a *Assembler) { a.Mul(is64, d, n, m) })
			add(fmt.Sprintf("madd %s, %s, %s, %s", D, N, M, x(is64, 9)), func(a *Assembler) { a.Madd(is64, d, n, m, 9) })
			add(fmt.Sprintf("msub %s, %s, %s, %s", D, N, M, x(is64, 9)), func(a *Assembler) { a.Msub(is64, d, n, m, 9) })
			add(fmt.Sprintf("udiv %s, %s, %s", D, N, M), func(a *Assembler) { a.Udiv(is64, d, n, m) })
			add(fmt.Sprintf("sdiv %s, %s, %s", D, N, M), func(a *Assembler) { a.Sdiv(is64, d, n, m) })
			add(fmt.Sprintf("lsl %s, %s, %s", D, N, M), func(a *Assembler) { a.Lslv(is64, d, n, m) })
			add(fmt.Sprintf("lsr %s, %s, %s", D, N, M), func(a *Assembler) { a.Lsrv(is64, d, n, m) })
			add(fmt.Sprintf("asr %s, %s, %s", D, N, M), func(a *Assembler) { a.Asrv(is64, d, n, m) })
			add(fmt.Sprintf("ror %s, %s, %s", D, N, M), func(a *Assembler) { a.Rorv(is64, d, n, m) })
			add(fmt.Sprintf("clz %s, %s", D, N), func(a *Assembler) { a.Clz(is64, d, n) })
			add(fmt.Sprintf("rbit %s, %s", D, N), func(a *Assembler) { a.Rbit(is64, d, n) })
			for _, sh := range []uint8{1, 7, 31} {
				add(fmt.Sprintf("lsl %s, %s, #%d", D, N, sh), func(a *Assembler) { a.LslImm(is64, d, n, sh) })
				add(fmt.Sprintf("lsr %s, %s, #%d", D, N, sh), func(a *Assembler) { a.LsrImm(is64, d, n, sh) })
				add(fmt.Sprintf("asr %s, %s, #%d", D, N, sh), func(a *Assembler) { a.AsrImm(is64, d, n, sh) })
				add(fmt.Sprintf("ror %s, %s, #%d", D, N, sh), func(a *Assembler) { a.RorImm(is64, d, n, sh) })
				add(fmt.Sprintf("sub %s, %s, %s, lsl #%d", D, N, M, sh), func(a *Assembler) { a.SubShifted(is64, d, n, m, LSL, sh) })
				add(fmt.Sprintf("sub %s, %s, %s, asr #%d", D, N, M, sh), func(a *Assembler) { a.SubShifted(is64, d, n, m, ASR, sh) })
				add(fmt.Sprintf("and %s, %s, %s, lsr #%d", D, N, M, sh), func(a *Assembler) { a.LogicReg(AndReg, is64, d, n, m, LSR, sh) })
				add(fmt.Sprintf("orr %s, %s, %s, ror #%d", D, N, M, sh), func(a *Assembler) { a.LogicReg(OrrReg, is64, d, n, m, ROR, sh) })
				add(fmt.Sprintf("eor %s, %s, %s, lsl #%d", D, N, M, sh), func(a *Assembler) { a.LogicReg(EorReg, is64, d, n, m, LSL, sh) })
				add(fmt.Sprintf("ubfx %s, %s, #%d, #1", D, N, sh), func(a *Assembler) { a.Ubfm(is64, d, n, sh, sh) })
			}
			add(fmt.Sprintf("and %s, %s, %s", D, N, M), func(a *Assembler) { a.And(is64, d, n, m) })
			add(fmt.Sprintf("orr %s, %s, %s", D, N, M), func(a *Assembler) { a.Orr(is64, d, n, m) })
			add(fmt.Sprintf("eor %s, %s, %s", D, N, M), func(a *Assembler) { a.Eor(is64, d, n, m) })
			add(fmt.Sprintf("ands %s, %s, %s", D, N, M), func(a *Assembler) { a.Ands(is64, d, n, m) })
			add(fmt.Sprintf("bic %s, %s, %s", D, N, M), func(a *Assembler) { a.Bic(is64, d, n, m) })
			add(fmt.Sprintf("tst %s, %s", N, M), func(a *Assembler) { a.Tst(is64, n, m) })
			add(fmt.Sprintf("mvn %s, %s", D, M), func(a *Assembler) { a.Mvn(is64, d, m) })
			add(fmt.Sprintf("mov %s, %s", D, M), func(a *Assembler) { a.Mov(is64, d, m) })
			add(fmt.Sprintf("csel %s, %s, %s, lt", D, N, M), func(a *Assembler) { a.Csel(is64, d, n, m, LT) })
			add(fmt.Sprintf("csinc %s, %s, %s, hi", D, N, M), func(a *Assembler) { a.Csinc(is64, d, n, m, HI) })
			add(fmt.Sprintf("sxtb %s, w%d", D, n), func(a *Assembler) { a.Sxtb(is64, d, n) })
			add(fmt.Sprintf("sxth %s, w%d", D, n), func(a *Assembler) { a.Sxth(is64, d, n) })
			add(fmt.Sprintf("movz %s, #0x1234, lsl #16", D), func(a *Assembler) { a.Movz(is64, d, 0x1234, 1) })
			add(fmt.Sprintf("movk %s, #0xffff", D), func(a *Assembler) { a.Movk(is64, d, 0xFFFF, 0) })
			add(fmt.Sprintf("movn %s, #0x12", D), func(a *Assembler) { a.Movn(is64, d, 0x12, 0) })
		}
		masks := []uint64{1, 0xFF, 0xFFFF, 0xFF00, 0x0F0F0F0F, 0x7FFFFFFF, 0x80000000, 0xFFFFFFFE, 0x55555555, 0x3FFC, 0xF000000F}
		if is64 {
			masks = append(masks, 0xFFFFFFFF, 0xFFFFFFFF00000000, 0x8000000000000000, 0x7FFFFFFFFFFFFFFF, 0x0F0F0F0F0F0F0F0F, 0xFFFF0000FFFF0000, 0x00FFFFFFFFFFFF00, 0xFFFFFFFFFFFFFFFE)
		}
		for _, v := range masks {
			val := v
			if !is64 {
				val &= 0xFFFFFFFF
			} else if v <= 0xFFFFFFFF && v != 0xFFFFFFFF && v != 1 && v != 0xFF && v != 0xFFFF && v != 0xFF00 && v != 0x3FFC && v != 0x7FFFFFFF && v != 0x80000000 && v != 0xFFFFFFFE {
				continue // repeats only within 32 bits
			}
			add(fmt.Sprintf("and %s, %s, #0x%x", x(is64, 3), x(is64, 4), val), func(a *Assembler) {
				if !a.LogicImm(AndImm, is64, 3, 4, val) {
					a.Word(0)
				}
			})
			add(fmt.Sprintf("orr %s, %s, #0x%x", x(is64, 3), x(is64, 4), val), func(a *Assembler) {
				if !a.LogicImm(OrrImm, is64, 3, 4, val) {
					a.Word(0)
				}
			})
			add(fmt.Sprintf("eor %s, %s, #0x%x", x(is64, 3), x(is64, 4), val), func(a *Assembler) {
				if !a.LogicImm(EorImm, is64, 3, 4, val) {
					a.Word(0)
				}
			})
			add(fmt.Sprintf("tst %s, #0x%x", x(is64, 4), val), func(a *Assembler) {
				if !a.LogicImm(AndsImm, is64, ZR, 4, val) {
					a.Word(0)
				}
			})
		}
	}
	add("sxtw x3, w9", func(a *Assembler) { a.Sxtw(3, 9) })
	add("uxtb w3, w9", func(a *Assembler) { a.Uxtb(3, 9) })
	add("uxth w3, w9", func(a *Assembler) { a.Uxth(3, 9) })
	add("umulh x1, x2, x3", func(a *Assembler) { a.Umulh(1, 2, 3) })
	add("smulh x1, x2, x3", func(a *Assembler) { a.Smulh(1, 2, 3) })
	add("cset w5, eq", func(a *Assembler) { a.Cset(5, EQ) })
	add("cset w5, lo", func(a *Assembler) { a.Cset(5, LO) })
	add("br x16", func(a *Assembler) { a.Br(16) })
	add("blr x17", func(a *Assembler) { a.Blr(17) })
	add("ret", func(a *Assembler) { a.Ret() })
	add("brk #0x1", func(a *Assembler) { a.Brk(1) })

	type mem struct {
		op   MemOp
		name string
		reg  string
	}
	mems := []mem{
		{Strb, "strb", "w"}, {Ldrb, "ldrb", "w"}, {Ldrsb, "ldrsb", "x"}, {Ldrsbw, "ldrsb", "w"},
		{Strh, "strh", "w"}, {Ldrh, "ldrh", "w"}, {Ldrsh, "ldrsh", "x"}, {Ldrshw, "ldrsh", "w"},
		{Strw, "str", "w"}, {Ldrw, "ldr", "w"}, {Ldrsw, "ldrsw", "x"},
		{Strx, "str", "x"}, {Ldrx, "ldr", "x"},
		{StrS, "str", "s"}, {LdrS, "ldr", "s"}, {StrD, "str", "d"}, {LdrD, "ldr", "d"},
		{StrQ, "str", "q"}, {LdrQ, "ldr", "q"},
	}
	for _, disp := range []int32{0, 32, -32, -64, 1008, -1024} {
		add(fmt.Sprintf("ldp q16, q17, [x8, #%d]", disp), func(a *Assembler) { a.PairQ(true, 16, 17, 8, disp) })
		add(fmt.Sprintf("stp q16, q16, [x0, #%d]", disp), func(a *Assembler) { a.PairQ(false, 16, 16, 0, disp) })
	}
	for _, m := range mems {
		s := int32(1) << m.op.scale()
		for _, disp := range []int32{0, s, 4095 * s, -s, -256, 255, 16, 560} {
			if disp > 255 && disp%s != 0 {
				continue
			}
			ldur := (disp < 0 || disp%s != 0)
			name := m.name
			if ldur {
				name = strings.Replace(strings.Replace(name, "ldr", "ldur", 1), "str", "stur", 1)
			}
			add(fmt.Sprintf("%s %s5, [x20, #%d]", name, m.reg, disp), func(a *Assembler) {
				if !a.Mem(m.op, 5, 20, disp) {
					a.Word(0)
				}
			})
		}
		add(fmt.Sprintf("%s %s5, [x21, x16]", m.name, m.reg), func(a *Assembler) { a.MemIndex(m.op, 5, 21, 16) })
	}

	for _, d := range []bool{false, true} {
		p := "s"
		if d {
			p = "d"
		}
		for _, op := range []struct {
			op   FloatOp2
			name string
		}{{Fadd, "fadd"}, {Fsub, "fsub"}, {Fmul, "fmul"}, {Fdiv, "fdiv"}, {Fmax, "fmax"}, {Fmin, "fmin"}} {
			add(fmt.Sprintf("%s %s1, %s2, %s31", op.name, p, p, p), func(a *Assembler) { a.Float2(op.op, d, 1, 2, 31) })
		}
		for _, op := range []struct {
			op   FloatOp1
			name string
		}{{Fmov, "fmov"}, {Fabs, "fabs"}, {Fneg, "fneg"}, {Fsqrt, "fsqrt"}, {Frintn, "frintn"}, {Frintp, "frintp"}, {Frintm, "frintm"}, {Frintz, "frintz"}} {
			add(fmt.Sprintf("%s %s1, %s17", op.name, p, p), func(a *Assembler) { a.Float1(op.op, d, 1, 17) })
		}
		add(fmt.Sprintf("fcmp %s3, %s4", p, p), func(a *Assembler) { a.Fcmp(d, 3, 4) })
		g := "w"
		if d {
			g = "x"
		}
		add(fmt.Sprintf("fmov %s3, %s9", p, g), func(a *Assembler) { a.FmovToFloat(d, 3, 9) })
		add(fmt.Sprintf("fmov %s9, %s3", g, p), func(a *Assembler) { a.FmovFromFloat(d, 9, 3) })
		for _, i64 := range []bool{false, true} {
			ig := "w"
			if i64 {
				ig = "x"
			}
			add(fmt.Sprintf("scvtf %s3, %s9", p, ig), func(a *Assembler) { a.IntToFloat(i64, true, d, 3, 9) })
			add(fmt.Sprintf("ucvtf %s3, %s9", p, ig), func(a *Assembler) { a.IntToFloat(i64, false, d, 3, 9) })
			add(fmt.Sprintf("fcvtzs %s9, %s3", ig, p), func(a *Assembler) { a.FloatToInt(i64, true, d, 9, 3) })
			add(fmt.Sprintf("fcvtzu %s9, %s3", ig, p), func(a *Assembler) { a.FloatToInt(i64, false, d, 9, 3) })
		}
	}
	add("fcvt d1, s2", func(a *Assembler) { a.FcvtSD(1, 2) })
	add("fcvt s1, d2", func(a *Assembler) { a.FcvtDS(1, 2) })
	add("cnt v1.8b, v2.8b", func(a *Assembler) { a.Cnt8(1, 2) })
	add("addv b1, v2.8b", func(a *Assembler) { a.Addv8(1, 2) })
	add("and v1.16b, v2.16b, v3.16b", func(a *Assembler) { a.Vec(VecAnd, 1, 2, 3) })
	add("orr v1.16b, v2.16b, v3.16b", func(a *Assembler) { a.Vec(VecOrr, 1, 2, 3) })
	add("eor v1.16b, v2.16b, v3.16b", func(a *Assembler) { a.Vec(VecEor, 1, 2, 3) })
	add("bic v1.16b, v2.16b, v3.16b", func(a *Assembler) { a.Vec(VecBic, 1, 2, 3) })
	add("bsl v1.16b, v2.16b, v3.16b", func(a *Assembler) { a.Vec(VecBsl, 1, 2, 3) })
	cs = append(cs, neonCases()...)
	return cs
}

func TestEncodings(t *testing.T) {
	cases := encCases()
	if *writeCases {
		var sb strings.Builder
		for _, c := range cases {
			sb.WriteString(c.text + "\n")
		}
		if err := os.WriteFile("testdata/cases.s", []byte(sb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.Open("testdata/golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	golden := map[string]uint32{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var w uint32
		hex, text, ok := strings.Cut(sc.Text(), "\t")
		if !ok {
			continue
		}
		if _, err := fmt.Sscanf(hex, "%08x", &w); err != nil {
			t.Fatalf("golden line %q: %v", sc.Text(), err)
		}
		golden[text] = w
	}
	a := NewAssembler()
	for _, c := range cases {
		want, ok := golden[c.text]
		if !ok {
			t.Errorf("%s: not in testdata/golden.txt; run testdata/golden.sh", c.text)
			continue
		}
		a.Reset()
		c.emit(a)
		if a.Len() != 4 {
			t.Errorf("%s: %d bytes emitted", c.text, a.Len())
			continue
		}
		var buf [4]byte
		a.Put(buf[:])
		if got := binary.LittleEndian.Uint32(buf[:]); got != want {
			t.Errorf("%s: encoded %08x, want %08x", c.text, got, want)
		}
	}
}

// decodeBitmask is the architecture's DecodeBitMasks for a logical immediate.
func decodeBitmask(n, immr, imms uint32, is64 bool) uint64 {
	length := 31 - bits.LeadingZeros32(n<<6|(^imms&0x3F))
	size := uint(1) << length
	levels := uint32(size - 1)
	s, r := uint(imms&levels), uint(immr&levels)
	elem := uint64(1)<<(s+1) - 1
	if r != 0 {
		elem = (elem>>r | elem<<(size-r))
	}
	if size < 64 {
		elem &= uint64(1)<<size - 1
	}
	var v uint64
	for i := uint(0); i < 64; i += size {
		v |= elem << i
	}
	if !is64 {
		v &= 0xFFFFFFFF
	}
	return v
}

// run executes the constant-building instructions MovConst emits and returns the
// register's value.
func runMovConst(t *testing.T, words []uint32) uint64 {
	var v uint64
	for _, w := range words {
		is64 := w>>31 != 0
		imm16 := uint64(w >> 5 & 0xFFFF)
		sh := uint(w>>21&3) * 16
		switch w & 0x7F800000 {
		case 0x52800000: // movz
			v = imm16 << sh
		case 0x12800000: // movn
			v = ^(imm16 << sh)
		case 0x72800000: // movk
			v = v&^(0xFFFF<<sh) | imm16<<sh
		case 0x32000000: // orr with the zero register
			v = decodeBitmask(w>>22&1, w>>16&0x3F, w>>10&0x3F, is64)
		default:
			t.Fatalf("unexpected instruction %08x", w)
		}
		if !is64 {
			v &= 0xFFFFFFFF
		}
	}
	return v
}

func TestMovConst(t *testing.T) {
	vals := []uint64{0, 1, 0xFFFF, 0x10000, 0x12345678, 0xFFFFFFFF, 0x100000000, 0xFFFFFFFFFFFFFFFF,
		0xFFFFFFFFFFFF0000, 0x8000000000000000, 0x7FFFFFFFFFFFFFFF, 0x0000FFFF0000FFFF, 0x123456789ABCDEF0,
		0xFFFF1234FFFFFFFF, 0x00FF00FF00FF00FF, 0xAAAAAAAAAAAAAAAA, 0xFFFFFFFF00000000, 0x0000000080000000,
		0xFFFFFFFF80000000, 0x3FF0000000000000, 0xC1E0000000200000, 0x41F0000000000000}
	rng := uint64(0x9E3779B97F4A7C15)
	for i := 0; i < 2000; i++ {
		rng ^= rng << 13
		rng ^= rng >> 7
		rng ^= rng << 17
		v := rng
		switch i % 4 {
		case 1:
			v &= 0xFFFFFFFF
		case 2:
			v |= 0xFFFFFFFF00000000
		case 3:
			v &^= 0xFFFF << (16 * (i / 4 % 4))
		}
		vals = append(vals, v)
	}
	a := NewAssembler()
	for _, v := range vals {
		for _, is64 := range []bool{true, false} {
			a.Reset()
			a.MovConst(is64, 3, v)
			want := v
			if !is64 {
				want &= 0xFFFFFFFF
			}
			if got := runMovConst(t, a.code); got != want {
				t.Errorf("MovConst(%v, %#x) built %#x in %d instructions", is64, v, got, len(a.code))
			}
			if max := map[bool]int{true: 4, false: 2}[is64]; len(a.code) > max {
				t.Errorf("MovConst(%v, %#x) took %d instructions", is64, v, len(a.code))
			}
		}
	}
}

func TestBitmaskRoundTrip(t *testing.T) {
	for size := uint(2); size <= 64; size *= 2 {
		for ones := uint(1); ones < size; ones++ {
			for rot := uint(0); rot < size; rot++ {
				elem := uint64(1)<<ones - 1
				if rot != 0 {
					elem = elem>>rot | elem<<(size-rot)
				}
				if size < 64 {
					elem &= uint64(1)<<size - 1
				}
				var v uint64
				for i := uint(0); i < 64; i += size {
					v |= elem << i
				}
				n, immr, imms, ok := EncodeBitmask(v, true)
				if !ok {
					t.Fatalf("%#x has no encoding", v)
				}
				if got := decodeBitmask(n, immr, imms, true); got != v {
					t.Fatalf("%#x encoded as N=%d immr=%d imms=%d, which is %#x", v, n, immr, imms, got)
				}
			}
		}
	}
	for _, v := range []uint64{0, ^uint64(0), 5, 0x123, 0xFFFF0001} {
		if _, _, _, ok := EncodeBitmask(v, true); ok {
			t.Errorf("%#x is not a bitmask immediate", v)
		}
	}
}

func TestLink(t *testing.T) {
	a := NewAssembler()
	a.B(1)
	a.Bcond(NE, 1)
	a.Adr(5, 2)
	a.Label(1)
	a.Ret()
	a.Label(2)
	a.RelWord(1, 2)
	a.Bl(1)
	if err := a.Link(); err != nil {
		t.Fatal(err)
	}
	// b +12; b.ne +8; adr x5, +8; ret; .word -4; bl -8
	want := []uint32{0x14000003, 0x54000041, 0x10000045, 0xD65F03C0, 0xFFFFFFFC, 0x97FFFFFE}
	for i, w := range want {
		if a.code[i] != w {
			t.Errorf("word %d: %08x, want %08x", i, a.code[i], w)
		}
	}
	a.Reset()
	a.Bcond(EQ, 1)
	for i := 0; i < 1<<18; i++ {
		a.Word(0)
	}
	a.Label(1)
	if err := a.Link(); !errors.Is(err, ErrRange) {
		t.Errorf("a conditional branch of 1 MiB: %v, want ErrRange", err)
	}
	a.Reset()
	a.Label(1)
	a.TestBranch(3, 5, false, 2)
	a.TestBranch(30, 63, true, 1)
	a.Align(16)
	a.Label(2)
	a.Ret()
	if err := a.Link(); err != nil {
		t.Fatal(err)
	}
	// tbz w3, #5, +16; tbnz x30, #63, -4; nop; nop; ret
	want = []uint32{0x36280083, 0xB7FFFFFE, 0xD503201F, 0xD503201F, 0xD65F03C0}
	for i, w := range want {
		if a.code[i] != w {
			t.Errorf("word %d: %08x, want %08x", i, a.code[i], w)
		}
	}
	a.Reset()
	a.TestBranch(0, 0, true, 1)
	for i := 0; i < 1<<13; i++ {
		a.Word(0)
	}
	a.Label(1)
	if err := a.Link(); !errors.Is(err, ErrRange) {
		t.Errorf("a test-bit branch of 32 KiB: %v, want ErrRange", err)
	}
}

package arm64

import "fmt"

// neonCases are the vector instructions' cases of TestEncodings.
func neonCases() []encCase {
	var cs []encCase
	add := func(text string, emit func(a *Assembler)) { cs = append(cs, encCase{text, emit}) }
	full := [4]string{"16b", "8h", "4s", "2d"}
	half := [4]string{"8b", "4h", "2s", "1d"}
	lane := [4]string{"b", "h", "s", "d"}
	regs := [][3]uint8{{0, 1, 2}, {31, 16, 17}, {5, 5, 30}}

	for _, c := range []struct {
		op    Vec3
		name  string
		sizes []uint8
	}{
		{VAdd, "add", []uint8{B, H, S, D}}, {VSub, "sub", []uint8{B, H, S, D}}, {VMul, "mul", []uint8{B, H, S}},
		{VCmeq, "cmeq", []uint8{B, H, S, D}}, {VCmgt, "cmgt", []uint8{B, H, S, D}}, {VCmhi, "cmhi", []uint8{B, H, S, D}},
		{VCmge, "cmge", []uint8{B, H, S, D}}, {VCmhs, "cmhs", []uint8{B, H, S, D}},
		{VSqadd, "sqadd", []uint8{B, H}}, {VUqadd, "uqadd", []uint8{B, H}},
		{VSqsub, "sqsub", []uint8{B, H}}, {VUqsub, "uqsub", []uint8{B, H}},
		{VSmin, "smin", []uint8{B, H, S}}, {VUmin, "umin", []uint8{B, H, S}},
		{VSmax, "smax", []uint8{B, H, S}}, {VUmax, "umax", []uint8{B, H, S}},
		{VUrhadd, "urhadd", []uint8{B, H}}, {VSshl, "sshl", []uint8{B, H, S, D}}, {VUshl, "ushl", []uint8{B, H, S, D}},
		{VSqrdmulh, "sqrdmulh", []uint8{H}}, {VAddp, "addp", []uint8{S}},
	} {
		for _, size := range c.sizes {
			for _, rr := range regs {
				add(fmt.Sprintf("%s v%d.%s, v%d.%s, v%d.%s", c.name, rr[0], full[size], rr[1], full[size], rr[2], full[size]),
					func(a *Assembler) { a.V3(c.op, size, rr[0], rr[1], rr[2]) })
			}
		}
	}
	for _, c := range []struct {
		op   Vec3
		name string
	}{{VSmull, "smull"}, {VUmull, "umull"}} {
		for _, size := range []uint8{B, H, S} {
			rr := regs[1]
			add(fmt.Sprintf("%s v%d.%s, v%d.%s, v%d.%s", c.name, rr[0], full[size+1], rr[1], half[size], rr[2], half[size]),
				func(a *Assembler) { a.V3(c.op, size, rr[0], rr[1], rr[2]) })
			add(fmt.Sprintf("%s2 v%d.%s, v%d.%s, v%d.%s", c.name, rr[0], full[size+1], rr[1], full[size], rr[2], full[size]),
				func(a *Assembler) { a.V3(c.op|VecHigh, size, rr[0], rr[1], rr[2]) })
		}
	}
	for _, c := range []struct {
		op   VecF3
		name string
	}{{VFadd, "fadd"}, {VFsub, "fsub"}, {VFmul, "fmul"}, {VFdiv, "fdiv"}, {VFmax, "fmax"}, {VFmin, "fmin"},
		{VFcmeq, "fcmeq"}, {VFcmge, "fcmge"}, {VFcmgt, "fcmgt"}} {
		for _, size := range []uint8{S, D} {
			for _, rr := range regs {
				add(fmt.Sprintf("%s v%d.%s, v%d.%s, v%d.%s", c.name, rr[0], full[size], rr[1], full[size], rr[2], full[size]),
					func(a *Assembler) { a.VF3(c.op, size, rr[0], rr[1], rr[2]) })
			}
		}
	}
	for _, c := range []struct {
		op    Vec2
		name  string
		sizes []uint8
	}{
		{VAbs, "abs", []uint8{B, H, S, D}}, {VNeg, "neg", []uint8{B, H, S, D}}, {VCnt, "cnt", []uint8{B}}, {VNot, "mvn", []uint8{B}},
	} {
		for _, size := range c.sizes {
			for _, rr := range regs {
				add(fmt.Sprintf("%s v%d.%s, v%d.%s", c.name, rr[0], full[size], rr[1], full[size]),
					func(a *Assembler) { a.V2(c.op, size, rr[0], rr[1]) })
			}
		}
	}
	for _, size := range []uint8{B, H, S, D} {
		add(fmt.Sprintf("cmeq v3.%s, v19.%s, #0", full[size], full[size]), func(a *Assembler) { a.V2(VCmeq0, size, 3, 19) })
	}
	for _, size := range []uint8{B, H, S} {
		add(fmt.Sprintf("saddlp v3.%s, v19.%s", full[size+1], full[size]), func(a *Assembler) { a.V2(VSaddlp, size, 3, 19) })
		add(fmt.Sprintf("uaddlp v3.%s, v19.%s", full[size+1], full[size]), func(a *Assembler) { a.V2(VUaddlp, size, 3, 19) })
		add(fmt.Sprintf("addv %s3, v19.%s", lane[size], full[size]), func(a *Assembler) { a.V2(VAddv, size, 3, 19) })
		add(fmt.Sprintf("uminv %s3, v19.%s", lane[size], full[size]), func(a *Assembler) { a.V2(VUminv, size, 3, 19) })
		add(fmt.Sprintf("umaxv %s3, v19.%s", lane[size], full[size]), func(a *Assembler) { a.V2(VUmaxv, size, 3, 19) })
		for _, c := range []struct {
			op   Vec2
			name string
		}{{VSqxtn, "sqxtn"}, {VUqxtn, "uqxtn"}, {VSqxtun, "sqxtun"}} {
			add(fmt.Sprintf("%s v3.%s, v19.%s", c.name, half[size], full[size+1]), func(a *Assembler) { a.V2(c.op, size, 3, 19) })
			add(fmt.Sprintf("%s2 v3.%s, v19.%s", c.name, full[size], full[size+1]), func(a *Assembler) { a.V2(c.op|VecHigh, size, 3, 19) })
		}
		for _, signed := range []bool{true, false} {
			name := "ushll"
			if signed {
				name = "sshll"
			}
			add(fmt.Sprintf("%s v3.%s, v19.%s, #0", name, full[size+1], half[size]), func(a *Assembler) { a.VExtend(signed, false, size, 3, 19) })
			add(fmt.Sprintf("%s2 v3.%s, v19.%s, #0", name, full[size+1], full[size]), func(a *Assembler) { a.VExtend(signed, true, size, 3, 19) })
		}
	}
	for _, c := range []struct {
		op   VecF2
		name string
	}{{VFabs, "fabs"}, {VFneg, "fneg"}, {VFsqrt, "fsqrt"}, {VFrintn, "frintn"}, {VFrintm, "frintm"}, {VFrintp, "frintp"},
		{VFrintz, "frintz"}, {VFcvtzs, "fcvtzs"}, {VFcvtzu, "fcvtzu"}, {VScvtf, "scvtf"}, {VUcvtf, "ucvtf"}} {
		for _, size := range []uint8{S, D} {
			for _, rr := range regs {
				add(fmt.Sprintf("%s v%d.%s, v%d.%s", c.name, rr[0], full[size], rr[1], full[size]),
					func(a *Assembler) { a.VF2(c.op, size, rr[0], rr[1]) })
			}
		}
	}
	add("fcvtn v3.2s, v19.2d", func(a *Assembler) { a.VFcvtn(3, 19) })
	add("fcvtl v3.2d, v19.2s", func(a *Assembler) { a.VFcvtl(3, 19) })

	for _, size := range []uint8{B, H, S, D} {
		bits := uint8(8) << size
		for _, n := range []uint8{1, bits / 2, bits - 1} {
			add(fmt.Sprintf("shl v3.%s, v19.%s, #%d", full[size], full[size], n), func(a *Assembler) { a.VShiftImm(VShl, size, 3, 19, n) })
			add(fmt.Sprintf("sshr v3.%s, v19.%s, #%d", full[size], full[size], n), func(a *Assembler) { a.VShiftImm(VSshr, size, 3, 19, n) })
			add(fmt.Sprintf("ushr v3.%s, v19.%s, #%d", full[size], full[size], n), func(a *Assembler) { a.VShiftImm(VUshr, size, 3, 19, n) })
			add(fmt.Sprintf("usra v3.%s, v19.%s, #%d", full[size], full[size], n), func(a *Assembler) { a.VShiftImm(VUsra, size, 3, 19, n) })
		}
		g := "w9"
		if size == D {
			g = "x9"
		}
		last := 16>>size - 1
		add(fmt.Sprintf("dup v3.%s, %s", full[size], g), func(a *Assembler) { a.VDup(size, 3, 9) })
		for _, idx := range []uint8{0, uint8(last)} {
			add(fmt.Sprintf("dup v3.%s, v19.%s[%d]", full[size], lane[size], idx), func(a *Assembler) { a.VDupLane(size, 3, 19, idx) })
			add(fmt.Sprintf("mov v3.%s[%d], %s", lane[size], idx, g), func(a *Assembler) { a.VIns(size, 3, idx, 9) })
			add(fmt.Sprintf("mov v3.%s[%d], v19.%s[0]", lane[size], idx, lane[size]), func(a *Assembler) { a.VInsLane(size, 3, idx, 19, 0) })
			add(fmt.Sprintf("mov v3.%s[0], v19.%s[%d]", lane[size], lane[size], idx), func(a *Assembler) { a.VInsLane(size, 3, 0, 19, idx) })
			add(fmt.Sprintf("umov %s, v19.%s[%d]", g, lane[size], idx), func(a *Assembler) { a.VUmov(size, 9, 19, idx) })
			add(fmt.Sprintf("mov %s3, v19.%s[%d]", lane[size], lane[size], idx), func(a *Assembler) { a.VLane(size, 3, 19, idx) })
			if size <= H {
				add(fmt.Sprintf("smov w9, v19.%s[%d]", lane[size], idx), func(a *Assembler) { a.VSmov(size, 9, 19, idx) })
			}
		}
	}
	add("tbl v3.16b, {v19.16b}, v7.16b", func(a *Assembler) { a.VTbl(false, 3, 19, 7) })
	add("tbl v3.16b, {v16.16b, v17.16b}, v18.16b", func(a *Assembler) { a.VTbl(true, 3, 16, 18) })
	add("movi v3.16b, #0", func(a *Assembler) { a.VMovi(3, 0) })
	add("movi v31.16b, #255", func(a *Assembler) { a.VMovi(31, 255) })
	add("movi v7.16b, #0xa5", func(a *Assembler) { a.VMovi(7, 0xa5) })
	return cs
}

package integration_test

import (
	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/wasm"
	"math"
	"testing"
)

func TestIntegerArithmetic(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigI32 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32, max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}
	sigI64 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
		Results: []max.ValType{max.ValTypeI64},
	}

	t.Run("i32.mul", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Mul)}
		inst, err := r.InstantiateNamed(buildWasmBinary("test", sigI32, body), "test")
		if err != nil {
			t.Fatalf("instantiate error: %v", err)
		}
		fn := inst.Func("test")

		tests := []struct{ a, b, want int64 }{
			{6, 7, 42},
			{-6, 7, -42},
			{-6, -7, 42},
			{100, 0, 0},
			{0x10000, 0x10000, 0}, // overflow wraps around in 32-bit
		}
		for _, tc := range tests {
			got, _ := fn.Call2(max.EncodeI32(int32(tc.a)), max.EncodeI32(int32(tc.b)))
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("mul(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeI32(got), tc.want)
			}
		}
	})

	t.Run("i64.mul", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64Mul)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("test", sigI64, body), "test")
		fn := inst.Func("test")

		tests := []struct{ a, b, want int64 }{
			{1000000, 2000000, 2000000000000},
			{-50, 100, -5000},
			{0x12345678, 2, 0x2468acf0},
		}
		for _, tc := range tests {
			got, _ := fn.Call2(max.EncodeI64(tc.a), max.EncodeI64(tc.b))
			if max.DecodeI64(got) != tc.want {
				t.Errorf("i64.mul(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeI64(got), tc.want)
			}
		}
	})

	t.Run("i32.div_s", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32DivS)}
		inst, err := r.InstantiateNamed(buildWasmBinary("test", sigI32, body), "test")
		if err != nil {
			t.Fatalf("instantiate error: %v", err)
		}
		fn := inst.Func("test")

		tests := []struct{ a, b, want int64 }{
			{42, 6, 7},
			{-42, 6, -7},
			{42, -6, -7},
			{-42, -6, 7},
			{7, 2, 3},
		}
		for _, tc := range tests {
			got, _ := fn.Call2(max.EncodeI32(int32(tc.a)), max.EncodeI32(int32(tc.b)))
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("div_s(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeI32(got), tc.want)
			}
		}
	})

	t.Run("i32.div_u", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32DivU)}
		inst, err := r.InstantiateNamed(buildWasmBinary("test", sigI32, body), "test")
		if err != nil {
			t.Fatalf("instantiate error: %v", err)
		}
		fn := inst.Func("test")

		tests := []struct{ a, b, want int64 }{
			{42, 6, 7},
			{0xFFFFFFFF, 2, 0x7FFFFFFF}, // 4294967295 / 2 = 2147483647
			{100, 3, 33},
		}
		for _, tc := range tests {
			got, _ := fn.Call2(max.EncodeU32(uint32(tc.a)), max.EncodeU32(uint32(tc.b)))
			if int64(max.DecodeU32(got)) != tc.want {
				t.Errorf("div_u(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeU32(got), tc.want)
			}
		}
	})

	t.Run("i32.rem_s", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32RemS)}
		inst, err := r.InstantiateNamed(buildWasmBinary("test", sigI32, body), "test")
		if err != nil {
			t.Fatalf("instantiate error: %v", err)
		}
		fn := inst.Func("test")

		tests := []struct{ a, b, want int64 }{
			{10, 3, 1},
			{-10, 3, -1},
			{10, -3, 1},
			{-10, -3, -1},
			{9, 3, 0},
		}
		for _, tc := range tests {
			got, _ := fn.Call2(max.EncodeI32(int32(tc.a)), max.EncodeI32(int32(tc.b)))
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("rem_s(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeI32(got), tc.want)
			}
		}
	})

	t.Run("i32.rem_u", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32RemU)}
		inst, err := r.InstantiateNamed(buildWasmBinary("test", sigI32, body), "test")
		if err != nil {
			t.Fatalf("instantiate error: %v", err)
		}
		fn := inst.Func("test")

		tests := []struct{ a, b, want int64 }{
			{10, 3, 1},
			{0xFFFFFFFF, 10, 5}, // 4294967295 % 10 = 5
		}
		for _, tc := range tests {
			got, _ := fn.Call2(max.EncodeU32(uint32(tc.a)), max.EncodeU32(uint32(tc.b)))
			if int64(max.DecodeU32(got)) != tc.want {
				t.Errorf("rem_u(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeU32(got), tc.want)
			}
		}
	})

	t.Run("i64.div_s and rem_s", func(t *testing.T) {
		bodyDiv := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64DivS)}
		instDiv, _ := r.InstantiateNamed(buildWasmBinary("div", sigI64, bodyDiv), "div")
		fnDiv := instDiv.Func("div")

		bodyRem := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64RemS)}
		instRem, _ := r.InstantiateNamed(buildWasmBinary("rem", sigI64, bodyRem), "rem")
		fnRem := instRem.Func("rem")

		tests := []struct{ a, b, wantDiv, wantRem int64 }{
			{100000000000, 3, 33333333333, 1},
			{-100000000000, 3, -33333333333, -1},
		}
		for _, tc := range tests {
			gotDiv, _ := fnDiv.Call2(max.EncodeI64(tc.a), max.EncodeI64(tc.b))
			if max.DecodeI64(gotDiv) != tc.wantDiv {
				t.Errorf("i64.div_s(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeI64(gotDiv), tc.wantDiv)
			}
			gotRem, _ := fnRem.Call2(max.EncodeI64(tc.a), max.EncodeI64(tc.b))
			if max.DecodeI64(gotRem) != tc.wantRem {
				t.Errorf("i64.rem_s(%d, %d) = %d, want %d", tc.a, tc.b, max.DecodeI64(gotRem), tc.wantRem)
			}
		}
	})

	t.Run("i64.div_u and rem_u", func(t *testing.T) {
		bodyDiv := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64DivU)}
		instDiv, _ := r.InstantiateNamed(buildWasmBinary("div", sigI64, bodyDiv), "div")
		fnDiv := instDiv.Func("div")

		bodyRem := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64RemU)}
		instRem, _ := r.InstantiateNamed(buildWasmBinary("rem", sigI64, bodyRem), "rem")
		fnRem := instRem.Func("rem")

		// -1 as uint64 is 0xFFFFFFFFFFFFFFFF
		gotDiv, _ := fnDiv.Call2(max.EncodeI64(-1), 2)
		if gotDiv != uint64(math.MaxUint64)/2 {
			t.Errorf("i64.div_u(-1, 2) = %x, want %x", gotDiv, uint64(math.MaxUint64)/2)
		}
		gotRem, _ := fnRem.Call2(max.EncodeI64(-1), 10)
		if max.DecodeI64(gotRem) != 5 {
			t.Errorf("i64.rem_u(-1, 10) = %d, want 5", max.DecodeI64(gotRem))
		}
	})
}

func TestBitwiseAndShifts(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigI32 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32, max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}
	sigI64 := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64, max.ValTypeI64},
		Results: []max.ValType{max.ValTypeI64},
	}

	t.Run("i32.bitwise", func(t *testing.T) {
		bodyAnd := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32And)}
		instAnd, _ := r.InstantiateNamed(buildWasmBinary("and", sigI32, bodyAnd), "and")
		fnAnd := instAnd.Func("and")

		bodyOr := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Or)}
		instOr, _ := r.InstantiateNamed(buildWasmBinary("or", sigI32, bodyOr), "or")
		fnOr := instOr.Func("or")

		bodyXor := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Xor)}
		instXor, _ := r.InstantiateNamed(buildWasmBinary("xor", sigI32, bodyXor), "xor")
		fnXor := instXor.Func("xor")

		const a, b = 0b1100, 0b1010
		if got, _ := fnAnd.Call2(a, b); max.DecodeU32(got) != 0b1000 {
			t.Errorf("and = %b, want 1000", max.DecodeU32(got))
		}
		if got, _ := fnOr.Call2(a, b); max.DecodeU32(got) != 0b1110 {
			t.Errorf("or = %b, want 1110", max.DecodeU32(got))
		}
		if got, _ := fnXor.Call2(a, b); max.DecodeU32(got) != 0b0110 {
			t.Errorf("xor = %b, want 0110", max.DecodeU32(got))
		}
	})

	t.Run("i64.bitwise", func(t *testing.T) {
		bodyXor := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64Xor)}
		instXor, _ := r.InstantiateNamed(buildWasmBinary("xor", sigI64, bodyXor), "xor")
		fnXor := instXor.Func("xor")

		var a uint64 = 0xAAAAAAAAAAAAAAAA
		var b uint64 = 0x5555555555555555
		if got, _ := fnXor.Call2(a, b); max.DecodeI64(got) != -1 { // all 1s in 64-bit signed is -1
			t.Errorf("i64.xor = %x, want -1", max.DecodeI64(got))
		}
	})

	t.Run("i32.shifts", func(t *testing.T) {
		bodyShl := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Shl)}
		instShl, _ := r.InstantiateNamed(buildWasmBinary("shl", sigI32, bodyShl), "shl")
		fnShl := instShl.Func("shl")

		bodyShrS := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32ShrS)}
		instShrS, _ := r.InstantiateNamed(buildWasmBinary("shr_s", sigI32, bodyShrS), "shr_s")
		fnShrS := instShrS.Func("shr_s")

		bodyShrU := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32ShrU)}
		instShrU, _ := r.InstantiateNamed(buildWasmBinary("shr_u", sigI32, bodyShrU), "shr_u")
		fnShrU := instShrU.Func("shr_u")

		// 1 << 4 = 16
		if got, _ := fnShl.Call2(1, 4); max.DecodeU32(got) != 16 {
			t.Errorf("shl(1, 4) = %d, want 16", max.DecodeU32(got))
		}
		// -16 >> 2 (arithmetic) = -4
		if got, _ := fnShrS.Call2(max.EncodeI32(-16), 2); max.DecodeI32(got) != -4 {
			t.Errorf("shr_s(-16, 2) = %d, want -4", max.DecodeI32(got))
		}
		// 0xFFFFFFFF >>> 1 (logical) = 0x7FFFFFFF
		if got, _ := fnShrU.Call2(max.EncodeU32(0xFFFFFFFF), 1); max.DecodeU32(got) != 0x7FFFFFFF {
			t.Errorf("shr_u(0xFFFFFFFF, 1) = %x, want 7FFFFFFF", max.DecodeU32(got))
		}
	})

	t.Run("i32.rotates", func(t *testing.T) {
		bodyRotl := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Rotl)}
		instRotl, _ := r.InstantiateNamed(buildWasmBinary("rotl", sigI32, bodyRotl), "rotl")
		fnRotl := instRotl.Func("rotl")

		bodyRotr := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI32Rotr)}
		instRotr, _ := r.InstantiateNamed(buildWasmBinary("rotr", sigI32, bodyRotr), "rotr")
		fnRotr := instRotr.Func("rotr")

		// 0x80000001 rotl 1 = 0x00000003
		if got, _ := fnRotl.Call2(max.EncodeU32(0x80000001), 1); max.DecodeU32(got) != 3 {
			t.Errorf("rotl(0x80000001, 1) = %x, want 3", max.DecodeU32(got))
		}
		// 0x00000003 rotr 1 = 0x80000001 (-2147483647 signed)
		if got, _ := fnRotr.Call2(3, 1); max.DecodeI32(got) != -2147483647 {
			t.Errorf("rotr(3, 1) = %x, want 80000001", max.DecodeI32(got))
		}
	})

	t.Run("i64.shifts", func(t *testing.T) {
		bodyShl := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpLocalGet), 1, byte(wasm.OpI64Shl)}
		instShl, _ := r.InstantiateNamed(buildWasmBinary("shl", sigI64, bodyShl), "shl")
		fnShl := instShl.Func("shl")

		// 1 << 35 = 0x800000000
		if got, _ := fnShl.Call2(1, 35); got != 0x800000000 {
			t.Errorf("i64.shl(1, 35) = %x, want 800000000", got)
		}
	})
}

func TestTypeConversions(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigWrap := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64},
		Results: []max.ValType{max.ValTypeI32},
	}
	sigExtend := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI64},
	}

	t.Run("i32.wrap_i64", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32WrapI64)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("wrap", sigWrap, body), "wrap")
		fn := inst.Func("wrap")

		v := int64(0x1234567890abcdef)
		var val32 uint32 = 0x90abcdef
		want := int32(val32)
		if got, _ := fn.Call1(max.EncodeI64(v)); max.DecodeI32(got) != want {
			t.Errorf("wrap = %x, want %x", max.DecodeI32(got), want)
		}
	})

	t.Run("i64.extend_i32_s", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64ExtendI32S)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("ext_s", sigExtend, body), "ext_s")
		fn := inst.Func("ext_s")

		if got, _ := fn.Call1(max.EncodeI32(-5)); max.DecodeI64(got) != -5 {
			t.Errorf("extend_i32_s(-5) = %d, want -5", max.DecodeI64(got))
		}
	})

	t.Run("i64.extend_i32_u", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64ExtendI32U)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("ext_u", sigExtend, body), "ext_u")
		fn := inst.Func("ext_u")

		// -1 as i32 zero-extended to i64 is 4294967295 (0x00000000FFFFFFFF)
		if got, _ := fn.Call1(max.EncodeI32(-1)); got != 0xFFFFFFFF {
			t.Errorf("extend_i32_u(-1) = %x, want 0xFFFFFFFF", got)
		}
	})
}

func TestBitCounting(t *testing.T) {
	r, err := max.NewEngine()
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	defer r.Close()

	sigI32Unary := max.FuncType{
		Params:  []max.ValType{max.ValTypeI32},
		Results: []max.ValType{max.ValTypeI32},
	}
	sigI64Unary := max.FuncType{
		Params:  []max.ValType{max.ValTypeI64},
		Results: []max.ValType{max.ValTypeI64},
	}

	t.Run("i32.clz", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Clz)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("clz", sigI32Unary, body), "clz")
		fn := inst.Func("clz")

		tests := []struct{ in, want int64 }{
			{0, 32},
			{1, 31},
			{0x80000000, 0},
			{0x00010000, 15},
			{0x00008000, 16},
			{0x7FFFFFFF, 1},
		}
		for _, tc := range tests {
			got, _ := fn.Call1(max.EncodeI32(int32(tc.in)))
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("i32.clz(0x%x) = %d, want %d", tc.in, max.DecodeI32(got), tc.want)
			}
		}
	})

	t.Run("i32.ctz", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Ctz)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("ctz", sigI32Unary, body), "ctz")
		fn := inst.Func("ctz")

		tests := []struct{ in, want int64 }{
			{0, 32},
			{1, 0},
			{2, 1},
			{16, 4},
			{0x80000000, 31},
			{0x00010000, 16},
		}
		for _, tc := range tests {
			got, _ := fn.Call1(max.EncodeI32(int32(tc.in)))
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("i32.ctz(0x%x) = %d, want %d", tc.in, max.DecodeI32(got), tc.want)
			}
		}
	})

	t.Run("i32.popcnt", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI32Popcnt)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("popcnt", sigI32Unary, body), "popcnt")
		fn := inst.Func("popcnt")

		tests := []struct{ in, want int64 }{
			{0, 0},
			{1, 1},
			{7, 3},
			{0xFFFFFFFF, 32},
			{0x0F0F0F0F, 16},
			{0x55555555, 16},
		}
		for _, tc := range tests {
			got, _ := fn.Call1(max.EncodeI32(int32(tc.in)))
			if int64(max.DecodeI32(got)) != tc.want {
				t.Errorf("i32.popcnt(0x%x) = %d, want %d", tc.in, max.DecodeI32(got), tc.want)
			}
		}
	})

	t.Run("i64.clz", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64Clz)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("clz64", sigI64Unary, body), "clz64")
		fn := inst.Func("clz64")

		var topBit uint64 = 0x8000000000000000
		tests := []struct{ in, want int64 }{
			{0, 64},
			{1, 63},
			{int64(topBit), 0},
			{0x0000000100000000, 31},
			{0x0000000080000000, 32},
		}
		for _, tc := range tests {
			got, _ := fn.Call1(max.EncodeI64(tc.in))
			if max.DecodeI64(got) != tc.want {
				t.Errorf("i64.clz(0x%x) = %d, want %d", tc.in, max.DecodeI64(got), tc.want)
			}
		}
	})

	t.Run("i64.ctz", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64Ctz)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("ctz64", sigI64Unary, body), "ctz64")
		fn := inst.Func("ctz64")

		var topBit uint64 = 0x8000000000000000
		tests := []struct{ in, want int64 }{
			{0, 64},
			{1, 0},
			{int64(topBit), 63},
			{0x100000000, 32},
			{16, 4},
		}
		for _, tc := range tests {
			got, _ := fn.Call1(max.EncodeI64(tc.in))
			if max.DecodeI64(got) != tc.want {
				t.Errorf("i64.ctz(0x%x) = %d, want %d", tc.in, max.DecodeI64(got), tc.want)
			}
		}
	})

	t.Run("i64.popcnt", func(t *testing.T) {
		body := []byte{byte(wasm.OpLocalGet), 0, byte(wasm.OpI64Popcnt)}
		inst, _ := r.InstantiateNamed(buildWasmBinary("popcnt64", sigI64Unary, body), "popcnt64")
		fn := inst.Func("popcnt64")

		var allOnes uint64 = 0xFFFFFFFFFFFFFFFF
		var alternating uint64 = 0xAAAAAAAAAAAAAAAA
		tests := []struct{ in, want int64 }{
			{0, 0},
			{1, 1},
			{7, 3},
			{int64(allOnes), 64},
			{int64(alternating), 32},
		}
		for _, tc := range tests {
			got, _ := fn.Call1(max.EncodeI64(tc.in))
			if max.DecodeI64(got) != tc.want {
				t.Errorf("i64.popcnt(0x%x) = %d, want %d", tc.in, max.DecodeI64(got), tc.want)
			}
		}
	})
}

//go:generate go run fetch.go

package spectest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hxkhan/max/internal/testcfg"
)

var specCoreCases = []string{
	"fac",
	"i32",
	"i64",
	"f32",
	"f64",
	"f32_bitwise",
	"f32_cmp",
	"f64_bitwise",
	"f64_cmp",
	"const",
	"int_exprs",
	"int_literals",
	"float_literals",
	"float_misc",
	"nop",
	"break-drop",
	"labels",
	"local_get",
	"local_set",
	"local_tee",
	"stack",
	"start",
	"unreachable",
	"return",
	"block",
	"loop",
	"br",
	"br_if",
	"br_table",
	"call",
	"call_indirect",
	"globals",
	"switch",
	"if",
	"select",
	"endianness",
	"float_exprs",
	"func_ptrs",
	"forward",
	"comments",
	"names",
	"memory",
	"memory_size",
	"memory_grow",
	"memory_trap",
	"memory_redundancy",
	"load",
	"store",
	"align",
	"address",
	"float_memory",
	"data",
	"elem",
	"conversions",
	"custom",
	"exports",
	"traps",
	"unwind",
	"binary",
	"binary-leb128",
	"inline-module",
	"left-to-right",
	"skip-stack-guard-page",
	"token",
	"utf8-custom-section-id",
	"utf8-import-field",
	"utf8-import-module",
	"utf8-invalid-encoding",
}

func TestSpecCore(t *testing.T) {
	if _, err := os.Stat("testdata"); os.IsNotExist(err) {
		t.Skip("testdata not found; run 'go generate ./test/spectest' to fetch official spec test suite")
	}

	for _, tc := range specCoreCases {
		tc := tc
		t.Run(tc, func(t *testing.T) {
			jsonPath := filepath.Join("testdata", tc+".json")
			RunSpecTest(t, jsonPath)
		})
	}
}

var specSIMDCases = []string{
	"simd_linking",
	"simd_address",
	"simd_align",
	"simd_bitwise",
	"simd_bit_shift",
	"simd_boolean",
	"simd_const",
	"simd_conversions",
	"simd_f32x4",
	"simd_f32x4_arith",
	"simd_f32x4_cmp",
	"simd_f32x4_pmin_pmax",
	"simd_f32x4_rounding",
	"simd_f64x2",
	"simd_f64x2_arith",
	"simd_f64x2_cmp",
	"simd_f64x2_pmin_pmax",
	"simd_f64x2_rounding",
	"simd_i16x8_arith",
	"simd_i16x8_arith2",
	"simd_i16x8_cmp",
	"simd_i16x8_extadd_pairwise_i8x16",
	"simd_i16x8_extmul_i8x16",
	"simd_i16x8_q15mulr_sat_s",
	"simd_i16x8_sat_arith",
	"simd_i32x4_arith",
	"simd_i32x4_arith2",
	"simd_i32x4_cmp",
	"simd_i32x4_dot_i16x8",
	"simd_i32x4_extadd_pairwise_i16x8",
	"simd_i32x4_extmul_i16x8",
	"simd_i32x4_trunc_sat_f32x4",
	"simd_i32x4_trunc_sat_f64x2",
	"simd_i64x2_arith",
	"simd_i64x2_arith2",
	"simd_i64x2_cmp",
	"simd_i64x2_extmul_i32x4",
	"simd_i8x16_arith",
	"simd_i8x16_arith2",
	"simd_i8x16_cmp",
	"simd_i8x16_sat_arith",
	"simd_int_to_int_extend",
	"simd_lane",
	"simd_load",
	"simd_load16_lane",
	"simd_load32_lane",
	"simd_load64_lane",
	"simd_load8_lane",
	"simd_load_extend",
	"simd_load_splat",
	"simd_load_zero",
	"simd_select",
	"simd_splat",
	"simd_store",
	"simd_store16_lane",
	"simd_store32_lane",
	"simd_store64_lane",
	"simd_store8_lane",
}

// specV2Cases are the manifests of WebAssembly 2.0, all of them, and of the tail call
// proposal. The 2.0 ones are the 1.0 ones with multi-value, bulk memory and reference
// types added. Five are run only here, since their 1.0 versions assert what 2.0
// reversed: func and type (several results are invalid), imports (a second table is
// invalid), linking (a segment that does not fit writes nothing) and unreached-invalid
// (the labels of a br_table in unreachable code must agree).
var specV2Cases = []string{
	"v2/address",
	"v2/align",
	"v2/binary-leb128",
	"v2/block",
	"v2/br",
	"v2/br_if",
	"v2/call",
	"v2/comments",
	"v2/const",
	"v2/conversions",
	"v2/custom",
	"v2/data",
	"v2/endianness",
	"v2/f32",
	"v2/f32_bitwise",
	"v2/f32_cmp",
	"v2/f64",
	"v2/f64_bitwise",
	"v2/f64_cmp",
	"v2/fac",
	"v2/float_exprs",
	"v2/float_literals",
	"v2/float_memory",
	"v2/float_misc",
	"v2/forward",
	"v2/func",
	"v2/func_ptrs",
	"v2/i32",
	"v2/i64",
	"v2/if",
	"v2/inline-module",
	"v2/int_exprs",
	"v2/int_literals",
	"v2/labels",
	"v2/left-to-right",
	"v2/load",
	"v2/local_get",
	"v2/local_set",
	"v2/local_tee",
	"v2/loop",
	"v2/memory",
	"v2/memory_copy",
	"v2/memory_fill",
	"v2/memory_grow",
	"v2/memory_init",
	"v2/memory_redundancy",
	"v2/memory_size",
	"v2/memory_trap",
	"v2/names",
	"v2/nop",
	"v2/obsolete-keywords",
	"v2/return",
	"v2/skip-stack-guard-page",
	"v2/stack",
	"v2/start",
	"v2/store",
	"v2/switch",
	"v2/table-sub",
	"v2/token",
	"v2/traps",
	"v2/type",
	"v2/unreachable",
	"v2/unreached-invalid",
	"v2/unwind",
	"v2/utf8-custom-section-id",
	"v2/utf8-import-field",
	"v2/utf8-import-module",
	"v2/utf8-invalid-encoding",
	"v2/binary",
	"v2/br_table",
	"v2/bulk",
	"v2/call_indirect",
	"v2/elem",
	"v2/exports",
	"v2/global",
	"v2/imports",
	"v2/linking",
	"v2/ref_func",
	"v2/ref_is_null",
	"v2/ref_null",
	"v2/select",
	"v2/table",
	"v2/table_copy",
	"v2/table_fill",
	"v2/table_get",
	"v2/table_grow",
	"v2/table_init",
	"v2/table_set",
	"v2/table_size",
	"v2/unreached-valid",
	"tail-call/return_call",
	"tail-call/return_call_indirect",
}

func TestSpecV2(t *testing.T) {
	if _, err := os.Stat(filepath.Join("testdata", "v2")); os.IsNotExist(err) {
		t.Skip("testdata/v2 not found; run 'go generate ./test/spectest' to fetch official spec test suite")
	}

	for _, tc := range specV2Cases {
		tc := tc
		t.Run(tc, func(t *testing.T) {
			jsonPath := filepath.Join("testdata", filepath.FromSlash(tc)+".json")
			if _, err := os.Stat(jsonPath); os.IsNotExist(err) {
				t.Skipf("%s not found", jsonPath)
			}
			RunSpecTest(t, jsonPath)
		})
	}
}

func TestSpecSIMD(t *testing.T) {
	if _, err := os.Stat("testdata"); os.IsNotExist(err) {
		t.Skip("testdata not found; run 'go generate ./test/spectest' to fetch official spec test suite")
	}

	for _, tc := range specSIMDCases {
		tc := tc
		t.Run(tc, func(t *testing.T) {
			jsonPath := filepath.Join("testdata", tc+".json")
			if _, err := os.Stat(jsonPath); os.IsNotExist(err) {
				t.Skipf("%s not found", jsonPath)
			}
			RunSpecTest(t, jsonPath)
		})
	}
}

// TestSpecConfigMatrix runs every spec manifest under every oracle configuration
// (unoptimized, register-clobber poisoning, each optimization disabled on its own).
// Expected values come from the spec, so any configuration that diverges is wrong.
func TestSpecConfigMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("config matrix skipped in -short mode")
	}
	if _, err := os.Stat("testdata"); os.IsNotExist(err) {
		t.Skip("testdata not found; run 'go generate ./test/spectest' to fetch official spec test suite")
	}
	cases := append(append(append([]string(nil), specCoreCases...), specSIMDCases...), specV2Cases...)
	for _, nc := range testcfg.Matrix()[1:] { // the default config is covered by TestSpecCore/TestSpecSIMD
		nc := nc
		t.Run(nc.Name, func(t *testing.T) {
			for _, tc := range cases {
				jsonPath := filepath.Join("testdata", tc+".json")
				if _, err := os.Stat(jsonPath); os.IsNotExist(err) {
					continue
				}
				t.Run(tc, func(t *testing.T) {
					RunSpecTestWithConfig(t, jsonPath, nc.Cfg)
				})
			}
		})
	}
}

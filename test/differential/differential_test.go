// Package differential runs the same Wasm call sequences through Max under every oracle
// configuration and through the wazero interpreter, and requires identical observable
// behavior: results, traps and final linear memory.
package differential

import (
	"context"
	"crypto/sha256"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/testcfg"

	"github.com/tetratelabs/wazero"
)

type call struct {
	fn   string
	args []uint64
}

type outcome struct {
	result  uint64
	trapped bool
}

type trace struct {
	outcomes []outcome
	memHash  [32]byte
}

// floatResult lists exports returning f64, whose NaN results compare by NaN-ness only:
// NaN payload bits are nondeterministic in Wasm.
var floatResult = map[string]bool{"fadd": true, "fsub": true, "fmul": true, "fdiv": true, "fsqrt": true}

func benchmarkCalls() []call {
	rng := rand.New(rand.NewSource(1))
	edges := []uint64{0, 1, 2, 3, 7, 0x7fffffff, 0x80000000, 0xffffffff, math.MaxInt64, 1 << 63, math.MaxUint64}
	word := func() uint64 {
		if rng.Intn(3) == 0 {
			return edges[rng.Intn(len(edges))]
		}
		return rng.Uint64()
	}
	f64 := func() uint64 {
		specials := []float64{0, math.Copysign(0, -1), 1, -1, 0.5, 1e308, -1e-308, math.Inf(1), math.Inf(-1), math.NaN()}
		if rng.Intn(2) == 0 {
			return math.Float64bits(specials[rng.Intn(len(specials))])
		}
		return math.Float64bits((rng.Float64() - 0.5) * math.Pow(10, float64(rng.Intn(40)-20)))
	}

	var calls []call
	add := func(fn string, args ...uint64) { calls = append(calls, call{fn, args}) }
	for i := 0; i < 40; i++ {
		add("add", word(), word())
		add("call_host_add", word(), word())
		add("clamp", word(), word(), word())
		add("gcd", word()%100000, word()%100000)
		add("hash_mix", word())
		add("pow", word()%17, uint64(rng.Intn(70)))
		for _, fn := range []string{"fadd", "fsub", "fmul", "fdiv"} {
			add(fn, f64(), f64())
		}
		add("fsqrt", f64())
	}
	for n := uint64(0); n <= 22; n++ {
		add("fib", n)
	}
	for _, n := range []uint64{0, 1, 2, 100, 10000, math.MaxUint64 /* -1 */} {
		add("sum", n)
	}
	for n := uint64(1); n <= 300; n += 7 {
		add("collatz", n)
	}
	for n := uint64(0); n <= 1000; n += 13 {
		add("is_prime", n)
	}

	// Memory: fills, copies and sums over in-bounds ranges, then out-of-bounds traps.
	for i := 0; i < 30; i++ {
		ptr := uint64(rng.Intn(16000)) * 4
		n := uint64(rng.Intn(500))
		add("mem_fill", ptr, n, word()&0xffffffff)
		add("mem_copy", ptr, uint64(rng.Intn(16000))*4, uint64(rng.Intn(200)))
		add("bulk_mem_fill", uint64(rng.Intn(60000)), word()&0xff, uint64(rng.Intn(4000)))
		add("bulk_mem_copy", uint64(rng.Intn(60000)), uint64(rng.Intn(60000)), uint64(rng.Intn(4000)))
		add("mem_sum", ptr, n)
	}
	add("mem_sum", 65532, 2)
	add("mem_fill", 65000, 1000, 1)
	add("bulk_mem_fill", 65000, 1, 1000)
	add("bulk_mem_copy", 0, 65000, 1000)
	add("mem_sum", 0, 16384)
	return calls
}

func runMax(t *testing.T, wasmBytes []byte, cfg max.Config, calls []call) trace {
	t.Helper()
	eng, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.NewHostModule("env").ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(c *max.Caller, args []uint64) uint64 { return args[0] + args[1] })
	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()

	var tr trace
	for _, c := range calls {
		res, err := inst.Func(c.fn).Call(c.args...)
		tr.outcomes = append(tr.outcomes, outcome{result: res, trapped: err != nil})
	}
	tr.memHash = sha256.Sum256(inst.Memory().Bytes())
	return tr
}

func runWazero(t *testing.T, wasmBytes []byte, calls []call) trace {
	t.Helper()
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter())
	defer rt.Close(ctx)
	_, err := rt.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithFunc(func(a, b int64) int64 { return a + b }).
		Export("host_add").
		Instantiate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := rt.Instantiate(ctx, wasmBytes)
	if err != nil {
		t.Fatal(err)
	}

	var tr trace
	for _, c := range calls {
		res, err := mod.ExportedFunction(c.fn).Call(ctx, c.args...)
		o := outcome{trapped: err != nil}
		if err == nil && len(res) > 0 {
			o.result = res[0]
		}
		tr.outcomes = append(tr.outcomes, o)
	}
	mem, _ := mod.Memory().Read(0, mod.Memory().Size())
	tr.memHash = sha256.Sum256(mem)
	return tr
}

func sameOutcome(fn string, a, b outcome) bool {
	if a.trapped || b.trapped {
		return a.trapped == b.trapped
	}
	if floatResult[fn] {
		fa, fb := math.Float64frombits(a.result), math.Float64frombits(b.result)
		if math.IsNaN(fa) || math.IsNaN(fb) {
			return math.IsNaN(fa) && math.IsNaN(fb)
		}
	}
	return a.result == b.result
}

func TestBenchmarkModuleAgainstWazero(t *testing.T) {
	wasmBytes, err := os.ReadFile(filepath.Join("..", "..", "benchmark", "benchmark.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	calls := benchmarkCalls()
	want := runWazero(t, wasmBytes, calls)

	for _, nc := range testcfg.Matrix() {
		t.Run(nc.Name, func(t *testing.T) {
			got := runMax(t, wasmBytes, nc.Cfg, calls)
			mismatches := 0
			for i, c := range calls {
				if !sameOutcome(c.fn, got.outcomes[i], want.outcomes[i]) {
					if mismatches++; mismatches <= 10 {
						t.Errorf("call %d %s%v: max %+v, wazero %+v", i, c.fn, c.args, got.outcomes[i], want.outcomes[i])
					}
				}
			}
			if got.memHash != want.memHash {
				t.Errorf("final linear memory differs from wazero")
			}
		})
	}
}

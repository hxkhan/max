package differential

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/internal/testcfg"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// rounds is how often each entry of a generated module is called: the globals
// and the memory carry over, so a later call sees what an earlier one left.
const rounds = 3

func hostFunc(a, b uint64) uint64 { return a*31 + b }

// hostFunc2 is the import with two results.
func hostFunc2(a, b uint64) (uint64, uint64) { return a ^ b<<7, a*b + 3 }

// behavior is what a generated module did: per call the result or a trap,
// then the fold of its globals and its memory.
type behavior struct {
	outcomes []outcome
	state    uint64
	memSize  int
	memHash  [32]byte
}

func (a *behavior) diff(b *behavior) string {
	for i := range a.outcomes {
		if a.outcomes[i] != b.outcomes[i] {
			return fmt.Sprintf("call %d (round %d, e%d): max %+v, wazero %+v",
				i, i/(len(a.outcomes)/rounds), i%(len(a.outcomes)/rounds), a.outcomes[i], b.outcomes[i])
		}
	}
	if a.state != b.state {
		return fmt.Sprintf("globals: max %#x, wazero %#x", a.state, b.state)
	}
	if a.memSize != b.memSize {
		return fmt.Sprintf("memory size: max %d, wazero %d", a.memSize, b.memSize)
	}
	if a.memHash != b.memHash {
		return "memory contents differ"
	}
	return ""
}

// oracleConfig is wazero's interpreter with the tail call proposal, which the generated
// modules use.
func oracleConfig() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfigInterpreter().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesTailCall)
}

func generatedOnWazero(wasmBytes []byte, entries int) (*behavior, error) {
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, oracleConfig())
	defer rt.Close(ctx)
	if _, err := registerOnWazero(rt.NewHostModuleBuilder("env").NewFunctionBuilder().
		WithFunc(func(a, b uint64) uint64 { return hostFunc(a, b) }).Export("host").NewFunctionBuilder().
		WithFunc(func(a, b uint64) (uint64, uint64) { return hostFunc2(a, b) }).Export("host2")).Instantiate(ctx); err != nil {
		return nil, err
	}
	mod, err := rt.Instantiate(ctx, wasmBytes)
	if err != nil {
		return nil, err
	}
	var b behavior
	direct := directCalls(wasmBytes)
	for round := range rounds {
		for e := range entries {
			res, err := mod.ExportedFunction("e" + strconv.Itoa(e)).Call(ctx)
			o := outcome{trapped: err != nil}
			if err == nil {
				o.result = res[0]
			}
			b.outcomes = append(b.outcomes, o)
		}
		for _, d := range direct {
			b.outcomes = append(b.outcomes, d.onWazero(ctx, mod, round))
		}
	}
	res, err := mod.ExportedFunction("state").Call(ctx)
	if err != nil {
		return nil, err
	}
	b.state = res[0]
	mem, _ := mod.Memory().Read(0, mod.Memory().Size())
	b.memSize, b.memHash = len(mem), sha256.Sum256(mem)
	return &b, nil
}

func generatedOnMax(wasmBytes []byte, entries int, cfg max.Config) (*behavior, error) {
	eng, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		return nil, err
	}
	defer eng.Close()
	registerOnMax(eng.NewHostModule("env").ExportFunc("host", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64},
		func(c *max.Caller, args []uint64) uint64 { return hostFunc(args[0], args[1]) }).
		ExportFuncN("host2", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64, max.ValTypeI64},
			func(c *max.Caller, args, res []uint64) { res[0], res[1] = hostFunc2(args[0], args[1]) }))
	inst, err := eng.Instantiate(wasmBytes)
	if err != nil {
		return nil, err
	}
	defer inst.Close()
	var b behavior
	direct := directCalls(wasmBytes)
	for round := range rounds {
		for e := range entries {
			res, err := inst.Func("e" + strconv.Itoa(e)).Call()
			o := outcome{trapped: err != nil}
			if err == nil {
				o.result = res
			}
			b.outcomes = append(b.outcomes, o)
		}
		for _, d := range direct {
			b.outcomes = append(b.outcomes, d.onMax(inst, round))
		}
	}
	if b.state, err = inst.Func("state").Call(); err != nil {
		return nil, err
	}
	mem := inst.Memory().Bytes()
	b.memSize, b.memHash = len(mem), sha256.Sum256(mem)
	return &b, nil
}

// compare generates a module from data and says how Max, under cfg, differs
// from wazero in what it does with it: "" if it does not. returned is whether
// any call ran to its end, as a measure of what the module is worth.
func compare(data []byte, cfg max.Config) (difference string, returned bool) {
	wasmBytes, entries := generate(data)
	want, err := generatedOnWazero(wasmBytes, entries)
	if err != nil {
		// The generator's fault: it is to make valid modules.
		return fmt.Sprintf("wazero refuses the module: %v", err), false
	}
	for _, o := range want.outcomes {
		returned = returned || !o.trapped
	}
	got, err := generatedOnMax(wasmBytes, entries, cfg)
	if err != nil {
		return fmt.Sprintf("max refuses a module wazero runs: %v", err), returned
	}
	return got.diff(want), returned
}

// reduce makes data smaller while fails holds: it cuts the end off, where the
// generator then makes the smallest choice every time, and zeroes single bytes.
func reduce(data []byte, fails func([]byte) bool) []byte {
	data = append([]byte(nil), data...)
	for lo, hi := 0, len(data); lo < hi; {
		if mid := (lo + hi) / 2; fails(data[:mid]) {
			data, hi = data[:mid], mid
		} else {
			lo = mid + 1
		}
	}
	for changed := true; changed; {
		changed = false
		for i := len(data) - 1; i >= 0; i-- {
			if data[i] == 0 {
				continue
			}
			old := data[i]
			if data[i] = 0; fails(data) {
				changed = true
			} else {
				data[i] = old
			}
		}
	}
	return data
}

// checkGenerated requires Max, under each of cfgs, to do with the module made
// from data what wazero does. A module that shows a difference is reduced
// and written out.
func checkGenerated(t *testing.T, data []byte, cfgs []testcfg.Named) (returned bool) {
	t.Helper()
	for _, nc := range cfgs {
		difference, ret := compare(data, nc.Cfg)
		returned = ret
		if difference == "" {
			continue
		}
		small := reduce(data, func(d []byte) bool { diff, _ := compare(d, nc.Cfg); return diff != "" })
		reduced, _ := compare(small, nc.Cfg)
		wasmBytes, _ := generate(small)
		dir := os.Getenv("MAX_GEN_KEEP")
		if dir == "" {
			dir = os.TempDir()
		}
		path := filepath.Join(dir, fmt.Sprintf("max-gen-%x", sha256.Sum256(wasmBytes))[:24]+".wasm")
		_ = os.WriteFile(path, wasmBytes, 0o644)
		t.Errorf("%s: %s\nreduced to %d bytes of input: %s\nthe reduced module is in %s", nc.Name, difference, len(small), reduced, path)
		return returned
	}
	return returned
}

// TestGeneratedModules runs generated modules through Max and wazero.
// MAX_GEN_MODULES sets how many (300 if unset) and MAX_GEN_SEED where to
// start; a module is run under the default configuration and one other.
func TestGeneratedModules(t *testing.T) {
	count, first := 300, int64(1)
	if v, err := strconv.Atoi(os.Getenv("MAX_GEN_MODULES")); err == nil {
		count = v
	}
	if v, err := strconv.ParseInt(os.Getenv("MAX_GEN_SEED"), 10, 64); err == nil {
		first = v
	}
	matrix := testcfg.Matrix()
	returned := 0
	for seed := first; seed < first+int64(count) && !t.Failed(); seed++ {
		data := make([]byte, 3000)
		rand.New(rand.NewSource(seed)).Read(data)
		cfgs := []testcfg.Named{matrix[0], matrix[1+int(seed)%(len(matrix)-1)]}
		t.Run(strconv.FormatInt(seed, 10), func(t *testing.T) {
			if checkGenerated(t, data, cfgs) {
				returned++
			}
		})
	}
	t.Logf("%d of %d modules had a call that returned", returned, count)
	if returned < count/4 {
		t.Errorf("only %d of %d modules had a call that returned: the generator makes little that runs", returned, count)
	}
}

// FuzzGeneratedModules lets the fuzzer choose the bytes a module is made from.
//
//	go test ./differential -run '^$' -fuzz FuzzGeneratedModules -fuzztime 10m
func FuzzGeneratedModules(f *testing.F) {
	for seed := int64(1); seed <= 8; seed++ {
		data := make([]byte, 1500)
		rand.New(rand.NewSource(seed)).Read(data)
		f.Add(data)
	}
	matrix := testcfg.Matrix()
	cfgs := []testcfg.Named{matrix[0], matrix[1]}
	f.Fuzz(func(t *testing.T, data []byte) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			checkGenerated(t, data, cfgs)
		}()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			// Fuel bounds what a module does: one that runs on is a finding.
			t.Fatalf("a module made from %d bytes did not finish in 30 s", len(data))
		}
	})
}

// TestFoundModules runs the modules in testdata/found, which are generated
// modules, reduced, that Max once compiled wrongly or refused, under every
// configuration.
func TestFoundModules(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "found", "*.wasm"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no modules found: %v", err)
	}
	ctx := context.Background()
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			wasmBytes, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			rt := wazero.NewRuntimeWithConfig(ctx, oracleConfig())
			compiled, err := rt.CompileModule(ctx, wasmBytes)
			if err != nil {
				t.Fatal(err)
			}
			entries := 0 // "e0", "e1", ...
			for name := range compiled.ExportedFunctions() {
				if len(name) == 2 && name[0] == 'e' {
					entries++
				}
			}
			rt.Close(ctx)

			want, err := generatedOnWazero(wasmBytes, entries)
			if err != nil {
				t.Fatal(err)
			}
			for _, nc := range testcfg.Matrix() {
				got, err := generatedOnMax(wasmBytes, entries, nc.Cfg)
				if err != nil {
					t.Errorf("%s: %v", nc.Name, err)
				} else if d := got.diff(want); d != "" {
					t.Errorf("%s: %s", nc.Name, d)
				}
			}
		})
	}
}

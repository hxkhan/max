package max_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hxkhan/max"
	"github.com/hxkhan/max/rt"
)

// cacheEngine returns an engine that keeps its modules in dir.
func cacheEngine(t *testing.T, dir string, cfg max.Config) *max.Engine {
	t.Helper()
	cfg.CacheDir = dir
	eng, err := max.NewEngineWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { eng.Close() })
	eng.NewHostModule("env").
		ExportFunc("host_add", []max.ValType{max.ValTypeI64, max.ValTypeI64}, []max.ValType{max.ValTypeI64}, func(c *max.Caller, args []uint64) uint64 {
			return args[0] + args[1]
		})
	return eng
}

// checkFib compiles the benchmark module with eng and checks that it runs.
func checkFib(t *testing.T, eng *max.Engine, data []byte, name string) {
	t.Helper()
	mod, err := eng.CompileNamed(data, name)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := mod.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	defer inst.Close()
	if got, err := inst.Func("fib").Call(20); err != nil || got != 6765 {
		t.Fatalf("fib(20) = %d, %v; want 6765", got, err)
	}
	if mod.Name() != name {
		t.Fatalf("the module is named %q, want %q", mod.Name(), name)
	}
}

// entries lists the cache's files.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func wantStats(t *testing.T, eng *max.Engine, want max.CacheStats) {
	t.Helper()
	if got := eng.CacheStats(); got != want {
		t.Fatalf("cache stats are %+v, want %+v", got, want)
	}
}

// A module is compiled once and loaded from the cache after that, by any engine with the
// same configuration; another name or configuration is another entry.
func TestModuleCache(t *testing.T) {
	data, err := os.ReadFile("benchmark/benchmark.wasm")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "made", "on", "demand")

	first := cacheEngine(t, dir, max.DefaultConfig())
	checkFib(t, first, data, "bench")
	wantStats(t, first, max.CacheStats{Misses: 1})
	if n := len(entries(t, dir)); n != 1 {
		t.Fatalf("the cache has %d files after one compile, want 1", n)
	}
	checkFib(t, first, data, "bench")
	wantStats(t, first, max.CacheStats{Hits: 1, Misses: 1})

	second := cacheEngine(t, dir, max.DefaultConfig())
	checkFib(t, second, data, "bench")
	wantStats(t, second, max.CacheStats{Hits: 1})

	checkFib(t, second, data, "other")
	wantStats(t, second, max.CacheStats{Hits: 1, Misses: 1})

	// Each of these is another configuration, and so another entry, unless the suite
	// runs with it already forced on every engine (MAX_GUARD_PAGES=0, MAX_DISABLE and
	// the like, or a platform without guard pages): then the entry is there already.
	forced := !rt.GuardPagesAvailable()
	for _, kv := range os.Environ() {
		forced = forced || strings.HasPrefix(kv, "MAX_")
	}
	for i, cfg := range []max.Config{max.NoOptConfig(), {DisableRegAlloc: true}, {DisableGuardPages: true}, {DebugPoisonClobbers: true}} {
		before := len(entries(t, dir))
		eng := cacheEngine(t, dir, cfg)
		checkFib(t, eng, data, "bench")
		stats := eng.CacheStats()
		added := len(entries(t, dir)) - before
		switch {
		case stats == max.CacheStats{Misses: 1} && added == 1:
		case forced && stats == max.CacheStats{Hits: 1} && added == 0:
		default:
			t.Fatalf("configuration %d: cache stats are %+v with %d files added", i, stats, added)
		}
		checkFib(t, eng, data, "bench")
		stats.Hits++
		wantStats(t, eng, stats)
	}

	// A changed module is another entry too.
	changed := append(append([]byte{}, data...), 0, 4, 1, 'x', 0, 0) // a custom section
	checkFib(t, second, changed, "bench")
	wantStats(t, second, max.CacheStats{Hits: 1, Misses: 2})

	file := cacheEngine(t, dir, max.DefaultConfig())
	for i := range 2 {
		mod, err := file.CompileFile("benchmark/benchmark.wasm")
		if err != nil {
			t.Fatal(err)
		}
		if mod.Name() != "benchmark/benchmark.wasm" {
			t.Fatalf("the module is named %q", mod.Name())
		}
		wantStats(t, file, max.CacheStats{Hits: uint64(i), Misses: 1})
	}
}

// An entry that is truncated, corrupt or not an image at all is compiled again and
// replaced, never loaded.
func TestModuleCacheCorruptEntries(t *testing.T) {
	data, err := os.ReadFile("benchmark/benchmark.wasm")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	checkFib(t, cacheEngine(t, dir, max.DefaultConfig()), data, "bench")
	files := entries(t, dir)
	if len(files) != 1 {
		t.Fatalf("the cache has %d files, want 1", len(files))
	}
	good, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}

	flipped := func(i int) []byte {
		b := append([]byte{}, good...)
		b[i] ^= 0x10
		return b
	}
	for name, bad := range map[string][]byte{
		"empty":          {},
		"truncated":      good[:len(good)/2],
		"one byte short": good[:len(good)-1],
		"extended":       append(append([]byte{}, good...), 0),
		"header":         flipped(9),
		"checksum":       flipped(28),
		"code":           flipped(len(good) / 2),
		"last byte":      flipped(len(good) - 1),
		"not an image":   data,
	} {
		if err := os.WriteFile(files[0], bad, 0o600); err != nil {
			t.Fatal(err)
		}
		eng := cacheEngine(t, dir, max.DefaultConfig())
		checkFib(t, eng, data, "bench")
		wantStats(t, eng, max.CacheStats{Misses: 1, Errors: 1})
		if got, err := os.ReadFile(files[0]); err != nil || string(got) != string(good) {
			t.Fatalf("%s: the entry was not replaced by the image (%d bytes, %v)", name, len(got), err)
		}
		checkFib(t, eng, data, "bench")
		wantStats(t, eng, max.CacheStats{Hits: 1, Misses: 1, Errors: 1})
	}
}

// A module that does not compile leaves nothing behind, and an engine whose cache
// directory cannot exist does not open.
func TestModuleCacheFailures(t *testing.T) {
	dir := t.TempDir()
	eng := cacheEngine(t, dir, max.DefaultConfig())
	if _, err := eng.Compile([]byte("not wasm")); err == nil {
		t.Fatal("compiled a module that is not WebAssembly")
	}
	if files := entries(t, dir); len(files) != 0 {
		t.Fatalf("a failed compile left %v in the cache", files)
	}

	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if eng, err := max.NewEngineWithConfig(max.Config{CacheDir: filepath.Join(file, "cache")}); err == nil {
		eng.Close()
		t.Fatal("opened an engine whose cache directory is under a file")
	}

	// An engine that generates disassembly has no use for images, which carry none.
	disasm := cacheEngine(t, dir, max.Config{GenerateDisasm: true})
	data, err := os.ReadFile("benchmark/benchmark.wasm")
	if err != nil {
		t.Fatal(err)
	}
	checkFib(t, disasm, data, "bench")
	wantStats(t, disasm, max.CacheStats{})
}

// Engines that compile the same module at the same time, as processes that start
// together do, all get it, and leave one complete entry.
func TestModuleCacheConcurrent(t *testing.T) {
	data, err := os.ReadFile("benchmark/benchmark.wasm")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const engines = 8
	engs := make([]*max.Engine, engines)
	for i := range engs {
		engs[i] = cacheEngine(t, dir, max.DefaultConfig())
	}
	var wg sync.WaitGroup
	errs := make([]error, engines)
	for i, eng := range engs {
		wg.Go(func() {
			for range 5 {
				mod, err := eng.CompileNamed(data, "bench")
				if err != nil {
					errs[i] = err
					return
				}
				mod.Close()
			}
		})
	}
	wg.Wait()
	var hits, misses uint64
	for i, eng := range engs {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		s := eng.CacheStats()
		hits, misses = hits+s.Hits, misses+s.Misses
	}
	if hits+misses != engines*5 || hits == 0 || misses == 0 {
		t.Fatalf("%d hits and %d misses for %d compiles", hits, misses, engines*5)
	}
	if files := entries(t, dir); len(files) != 1 {
		t.Fatalf("the cache holds %v, want one entry", files)
	}
	checkFib(t, cacheEngine(t, dir, max.DefaultConfig()), data, "bench")
}

// A cache past its limit loses the entries used longest ago, and only its own files.
func TestModuleCacheTrim(t *testing.T) {
	data, err := os.ReadFile("benchmark/benchmark.wasm")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// add compiles the module under name and returns the entry that appears.
	add := func(eng *max.Engine, name string) string {
		t.Helper()
		before := entries(t, dir)
		checkFib(t, eng, data, name)
		for _, f := range entries(t, dir) {
			if !slices.Contains(before, f) {
				return f
			}
		}
		t.Fatalf("compiling %q added no entry", name)
		return ""
	}
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	age := func(path string, d time.Duration) {
		t.Helper()
		at := time.Now().Add(-d)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}

	a := add(cacheEngine(t, dir, max.Config{CacheMaxBytes: -1}), "a")
	fi, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	size := fi.Size()

	// Room for three entries and a half.
	cfg := max.Config{CacheMaxBytes: size*3 + size/2}
	eng := cacheEngine(t, dir, cfg)
	b, c := add(eng, "b"), add(eng, "c")
	age(a, 3*time.Hour)
	age(b, 30*time.Minute)
	age(c, 20*time.Minute)

	foreign := filepath.Join(dir, "notes.txt")
	staleTemp, freshTemp := filepath.Join(dir, "tmp-stale"), filepath.Join(dir, "tmp-fresh")
	for _, f := range []string{foreign, staleTemp, freshTemp} {
		if err := os.WriteFile(f, make([]byte, size*10), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	age(foreign, 100*time.Hour)
	age(staleTemp, 2*time.Hour)

	// Using a makes it the newest, so that b is what the fourth entry pushes out.
	checkFib(t, eng, data, "a")
	wantStats(t, eng, max.CacheStats{Hits: 1, Misses: 2})
	d := add(eng, "d")
	for _, f := range []string{a, c, d, foreign, freshTemp} {
		if !exists(f) {
			t.Errorf("%s is gone", filepath.Base(f))
		}
	}
	for _, f := range []string{b, staleTemp} {
		if exists(f) {
			t.Errorf("%s is still there", filepath.Base(f))
		}
	}
	if t.Failed() {
		t.FailNow()
	}

	// An engine that has not listed the directory yet does so at its first store, and
	// keeps what it stored even where that alone is past the limit.
	tiny := cacheEngine(t, dir, max.Config{CacheMaxBytes: 1})
	e := add(tiny, "e")
	for _, f := range []string{a, c, d} {
		if exists(f) {
			t.Errorf("%s survived a limit of one byte", filepath.Base(f))
		}
	}
	if !exists(e) || !exists(foreign) {
		t.Error("the entry just stored, or a file that is not the cache's, was removed")
	}
	checkFib(t, tiny, data, "e")
	wantStats(t, tiny, max.CacheStats{Hits: 1, Misses: 1})

	// No limit: nothing goes.
	none := cacheEngine(t, dir, max.Config{CacheMaxBytes: -1})
	for _, name := range []string{"f", "g", "h", "i", "j"} {
		add(none, name)
	}
	if n := len(entries(t, dir)); n != 6+2 {
		t.Fatalf("the directory holds %d files, want 6 entries and 2 others", n)
	}
}

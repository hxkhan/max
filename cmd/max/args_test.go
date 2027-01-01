package main

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/hxkhan/max/rt"
)

func runMax(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := run(args, &stdout, &stderr)
	return stdout.String(), err
}

func mustRunMax(t *testing.T, args ...string) string {
	t.Helper()
	out, err := runMax(t, args...)
	if err != nil {
		t.Fatalf("max %s: %v", strings.Join(args, " "), err)
	}
	return out
}

func repoFile(t *testing.T, elem ...string) string {
	t.Helper()
	return filepath.Join(append([]string{filepath.Dir(getBenchmarkWasmPath(t)), ".."}, elem...)...)
}

func TestFlagsFirst(t *testing.T) {
	newFS := func() *flag.FlagSet {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.Bool("raw", false, "")
		fs.String("arch", "", "")
		fs.Int("n", 0, "")
		return fs
	}
	tests := []struct{ in, want []string }{
		{[]string{"a.wasm", "fib", "-raw"}, []string{"-raw", "--", "a.wasm", "fib"}},
		{[]string{"a.wasm", "-arch", "arm64", "fib"}, []string{"-arch", "arm64", "--", "a.wasm", "fib"}},
		{[]string{"a.wasm", "--arch=arm64", "fib"}, []string{"--arch=arm64", "--", "a.wasm", "fib"}},
		// A value that looks like a flag is still the value.
		{[]string{"a.wasm", "-n", "-5"}, []string{"-n", "-5", "--", "a.wasm"}},
		// A negative number is an argument, and a boolean flag takes none.
		{[]string{"a.wasm", "add", "-raw", "-5", "7"}, []string{"-raw", "--", "a.wasm", "add", "-5", "7"}},
		// Nothing after "--" is a flag of max's.
		{[]string{"-raw", "a.wasm", "--", "-arch", "x", "--"}, []string{"-raw", "--", "a.wasm", "-arch", "x", "--"}},
		{nil, []string{"--"}},
	}
	for _, tt := range tests {
		if got := flagsFirst(newFS(), tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("flagsFirst(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSplitDirMount(t *testing.T) {
	tests := []struct {
		value       string
		drives      bool
		guest, host string
	}{
		{"data", false, ".", "data"},
		{"/data:/var/data", false, "/data", "/var/data"},
		{"/data:/var/data", true, "/data", "/var/data"},
		{`C:\data`, true, ".", `C:\data`},
		{"c:/data", true, ".", "c:/data"},
		{"C:", true, ".", "C:"},
		{`/data:C:\data`, true, "/data", `C:\data`},
		{`C:\data`, false, "C", `\data`}, // no drives elsewhere: guest C, host \data
		{"ab:/x", true, "ab", "/x"},
		{"1:/x", true, "1", "/x"},
		{"C:data", true, "C", "data"},
	}
	for _, tt := range tests {
		guest, host := splitDirMount(tt.value, tt.drives)
		if guest != tt.guest || host != tt.host {
			t.Errorf("splitDirMount(%q, %v) = %q, %q, want %q, %q", tt.value, tt.drives, guest, host, tt.guest, tt.host)
		}
	}
}

// A host directory given by its absolute path is mounted, drive letter and all.
func TestRunDirAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("from the host"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := mustRunMax(t, "run", "-dir", dir, repoFile(t, "examples", "qjs.wasm"), "--",
		"--std", "-e", `console.log(std.loadFile("hello.txt"))`)
	if !strings.Contains(out, "from the host") {
		t.Errorf("the program did not read the mounted file; output: %q", out)
	}
}

func TestVersionNamesThePlatform(t *testing.T) {
	out := mustRunMax(t, "version")
	if want := "(" + runtime.GOOS + "/" + runtime.GOARCH + ")"; !strings.Contains(out, want) {
		t.Errorf("version = %q, want it to contain %q", out, want)
	}
}

// ir, stats and info take their flags after the file as well as before it.
func TestFlagsAfterTheFile(t *testing.T) {
	wasm := getBenchmarkWasmPath(t)

	before := mustRunMax(t, "ir", "-no-opt", wasm, "fib")
	if after := mustRunMax(t, "ir", wasm, "fib", "-no-opt"); after != before {
		t.Errorf("ir: -no-opt after the file gave other output than before it")
	}
	if before == mustRunMax(t, "ir", wasm, "fib") {
		t.Fatalf("ir: -no-opt changes nothing for fib, so this test shows nothing")
	}

	before = nativeCodeLine(t, mustRunMax(t, "stats", "-no-opt", wasm))
	if after := nativeCodeLine(t, mustRunMax(t, "stats", wasm, "-no-opt")); after != before {
		t.Errorf("stats: -no-opt after the file gave %q, before it %q", after, before)
	}
	if before == nativeCodeLine(t, mustRunMax(t, "stats", wasm)) {
		t.Fatalf("stats: -no-opt does not change the code size, so this test shows nothing")
	}

	if _, err := runMax(t, "info", wasm, "-no-such-flag"); err == nil {
		t.Errorf("info: an unknown flag after the file was ignored")
	}
	if _, err := runMax(t, "ir", wasm, "-no-such-flag"); err == nil {
		t.Errorf("ir: an unknown flag after the file was ignored")
	}
}

func nativeCodeLine(t *testing.T, stats string) string {
	t.Helper()
	for line := range strings.SplitSeq(stats, "\n") {
		if strings.Contains(line, "Native Code") {
			return strings.TrimSpace(line)
		}
	}
	t.Fatalf("no Native Code line in:\n%s", stats)
	return ""
}

// stats measures the code an engine would run: with guard pages where the host has
// them, and for the host's architecture unless told otherwise.
func TestStatsCompilesAsAnEngineDoes(t *testing.T) {
	wasm := getBenchmarkWasmPath(t)
	def := nativeCodeLine(t, mustRunMax(t, "stats", wasm))
	if !strings.Contains(def, "("+runtime.GOARCH+")") {
		t.Errorf("default target: %q, want %s", def, runtime.GOARCH)
	}
	checked := nativeCodeLine(t, mustRunMax(t, "stats", wasm, "-no-guard-pages"))
	if rt.GuardPagesAvailable() && def == checked {
		t.Errorf("stats compiled with explicit bounds checks although guard pages are available: %q", def)
	}
	t.Setenv("MAX_DISABLE", "no-guard-pages")
	if got := nativeCodeLine(t, mustRunMax(t, "stats", wasm)); got != checked {
		t.Errorf("MAX_DISABLE=no-guard-pages: %q, want %q", got, checked)
	}
	t.Setenv("MAX_DISABLE", "no-such-switch")
	if _, err := runMax(t, "stats", wasm); err == nil {
		t.Errorf("stats accepted an unknown switch in MAX_DISABLE")
	}
}

// asm shows the code an engine would run: it reads MAX_DISABLE as an engine does.
func TestAsmReadsMaxDisable(t *testing.T) {
	wasm := repoFile(t, "examples", "math.wasm")
	def := mustRunMax(t, "asm", wasm)
	flagged := mustRunMax(t, "asm", wasm, "-no-regalloc")
	if def == flagged {
		t.Fatalf("-no-regalloc changes nothing for math.wasm, so this test shows nothing")
	}
	t.Setenv("MAX_DISABLE", "no-regalloc")
	if got := mustRunMax(t, "asm", wasm); got != flagged {
		t.Errorf("MAX_DISABLE=no-regalloc gave other code than -no-regalloc")
	}
	t.Setenv("MAX_DISABLE", "no-such-switch")
	if _, err := runMax(t, "asm", wasm); err == nil {
		t.Errorf("asm accepted an unknown switch in MAX_DISABLE")
	}
}

// A program's exit status is max's: the error run returns carries it.
func TestRunExitStatus(t *testing.T) {
	qjs := repoFile(t, "examples", "qjs.wasm")
	_, err := runMax(t, "run", qjs, "--", "--std", "-e", "std.exit(3)")
	var status exitStatus
	if !errors.As(err, &status) || status != 3 {
		t.Errorf("exit(3): err = %v, want exit status 3", err)
	}
	if _, err := runMax(t, "run", qjs, "--", "--std", "-e", "std.exit(0)"); err != nil {
		t.Errorf("exit(0): err = %v, want nil", err)
	}
}

// twoExports is a module that exports _start, which does nothing, and hello, which
// returns 7.
var twoExports = []byte("\x00asm\x01\x00\x00\x00" +
	"\x01\x08\x02\x60\x00\x00\x60\x00\x01\x7f" + // types: () -> (), () -> (i32)
	"\x03\x03\x02\x00\x01" +
	"\x07\x12\x02\x06_start\x00\x00\x05hello\x00\x01" +
	"\x0a\x09\x02\x02\x00\x0b\x04\x00\x41\x07\x0b")

// The arguments of a program with _start are the program's, also one that is the name
// of another export; -func calls that export.
func TestRunArgumentNamedLikeAnExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "two.wasm")
	if err := os.WriteFile(path, twoExports, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := mustRunMax(t, "run", path, "hello"); out != "" {
		t.Errorf("run two.wasm hello printed %q: it called hello, not _start", out)
	}
	if out := mustRunMax(t, "run", "-func", "hello", path); strings.TrimSpace(out) != "7" {
		t.Errorf("run -func hello printed %q, want 7", out)
	}
}

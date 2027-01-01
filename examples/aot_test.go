package examples_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The aot example's binary runs QuickJS from an embedded image, links none of the
// compiler, and prints what the JIT host prints.
func TestAOTHost(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two programs")
	}
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go command")
	}
	goCmd := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command(gobin, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	bin := t.TempDir()
	exe := func(name string) string {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		return filepath.Join(bin, name)
	}
	goCmd("aot", "generate")
	goCmd("aot", "build", "-o", exe("aot"), ".")
	goCmd("aot", "build", "-o", exe("jit"), "./jit")

	checkRuntimeOnly(t, gobin, exe("aot"))

	const script = `
		function fib(n) { return n < 2 ? n : fib(n - 1) + fib(n - 2) }
		const words = "the quick brown fox jumps over the lazy dog".split(" ")
		console.log(fib(20), words.sort().join(","), JSON.stringify({a: [1, 2.5, "x"]}))
		console.log(/(\d+)-(\d+)/.exec("10-20").slice(1).map(Number).reduce((a, b) => a + b))
	`
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", filepath.Base(args[0]), err, out)
		}
		return string(out)
	}
	aot := run(exe("aot"), "-e", script)
	jit := run(exe("jit"), "qjs.wasm", "-e", script)
	if aot != jit {
		t.Fatalf("aot printed\n%s\njit printed\n%s", aot, jit)
	}
	if want := "6765 brown,dog,fox,jumps,lazy,over,quick,the,the {\"a\":[1,2.5,\"x\"]}\n30\n"; strings.ReplaceAll(aot, "\r\n", "\n") != want {
		t.Fatalf("aot printed %q, want %q", aot, want)
	}
}

// compileSide matches the packages a host that only runs images must not link.
var compileSide = regexp.MustCompile(`^github.com/hxkhan/max/internal/(ir|irgen|compiler|asm|imagebuild)[./]`)

// wasmAllowed matches what of the decoder's package an AOT host may link: the value
// types' methods and package data, none of the decoder.
var wasmAllowed = regexp.MustCompile(`^github.com/hxkhan/max/internal/wasm\.(\(\*?(FuncType|ValType)\)\.\w+|(FuncType|ValType)\.\w+|ExternalKindName|Err\w+|init|\.inittask)$`)

func checkRuntimeOnly(t *testing.T, gobin, exe string) {
	t.Helper()
	out, err := exec.Command(gobin, "tool", "nm", exe).Output()
	if err != nil {
		t.Fatalf("go tool nm: %v", err)
	}
	var bad []string
	for _, line := range bytes.Split(out, []byte("\n")) {
		f := strings.Fields(string(line))
		if len(f) == 0 {
			continue
		}
		sym := f[len(f)-1]
		if compileSide.MatchString(sym) || strings.HasPrefix(sym, "github.com/hxkhan/max/internal/wasm.") && !wasmAllowed.MatchString(sym) {
			bad = append(bad, sym)
		}
	}
	if len(bad) > 0 {
		t.Fatalf("the AOT host links %d symbols of the compile side, such as %v", len(bad), bad[:min(len(bad), 10)])
	}
	if info, err := os.Stat(exe); err == nil {
		t.Logf("AOT host: %d bytes", info.Size())
	}
}

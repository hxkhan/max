// Command asmdiff compares the machine code Max generates for Wasm modules between the
// working tree and a base git revision. It is the golden check for compiler changes:
// a refactor must report "identical", and an optimization should change only the
// functions it targets.
//
//	go run ./cmd/asmdiff [-base REV] [-asm-flags "-no-inline"] [-show NAME] file.wasm...
//
// The base revision is checked out into a temporary git worktree and both trees are dumped
// with `max asm -no-bytes -no-ir`. Absolute addresses (code arena locations) and per-line
// offsets are masked, so only real code changes remain. The exit status is 1 when any
// function differs. Bases older than the commit that renders jump tables as .quad data
// report spurious text changes in functions with jump tables, and bases older than the
// one that compiles `max asm` with guard pages (as the engine does) report every memory
// access: compare those with MAX_GUARD_PAGES=0.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type function struct {
	header string
	size   int
	body   []string
}

var (
	absAddr    = regexp.MustCompile(`0x[0-9a-f]{9,}`)
	lineOffset = regexp.MustCompile(`^\s*0x[0-9a-f]+:\s*`)
	codeSize   = regexp.MustCompile(`code size: (\d+) bytes`)
)

func main() {
	os.Exit(run())
}

func run() int {
	base := flag.String("base", "HEAD", "git revision to compare the working tree against")
	asmFlags := flag.String("asm-flags", "", "extra flags passed to `max asm` (e.g. \"-no-inline\")")
	show := flag.String("show", "", "print a line diff for the function with this name")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: asmdiff [-base REV] [-asm-flags FLAGS] [-show NAME] file.wasm...")
		return 2
	}

	root, err := gitOutput(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return fail(err)
	}
	tmp, err := os.MkdirTemp("", "asmdiff-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(tmp)
	baseTree := filepath.Join(tmp, "base")
	if _, err := gitOutput(root, "worktree", "add", "--detach", baseTree, *base); err != nil {
		return fail(err)
	}
	defer gitOutput(root, "worktree", "remove", "--force", baseTree)

	differs := false
	for _, file := range flag.Args() {
		abs, err := filepath.Abs(file)
		if err != nil {
			return fail(err)
		}
		before, err := dump(baseTree, abs, *asmFlags)
		if err != nil {
			return fail(err)
		}
		after, err := dump(root, abs, *asmFlags)
		if err != nil {
			return fail(err)
		}
		if report(file, *base, before, after, *show) {
			differs = true
		}
	}
	if differs {
		return 1
	}
	return 0
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "asmdiff:", err)
	return 2
}

func dump(tree, wasm, asmFlags string) (map[string]*function, error) {
	args := append([]string{"run", "./cmd/max", "asm", "-no-bytes", "-no-ir"}, strings.Fields(asmFlags)...)
	cmd := exec.Command("go", append(args, wasm)...)
	cmd.Dir = tree
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("max asm in %s: %v\n%s", tree, err, stderr.String())
	}

	funcs := make(map[string]*function)
	var cur *function
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "func $") {
			name := strings.TrimPrefix(line[:strings.IndexAny(line, "(")], "func $")
			cur = &function{header: line}
			if m := codeSize.FindStringSubmatch(line); m != nil {
				cur.size, _ = strconv.Atoi(m[1])
			}
			funcs[name] = cur
			continue
		}
		if cur != nil {
			line = lineOffset.ReplaceAllString(line, "")
			cur.body = append(cur.body, absAddr.ReplaceAllString(line, "ADDR"))
		}
	}
	return funcs, sc.Err()
}

type change struct {
	name          string
	before, after int
}

func report(file, base string, before, after map[string]*function, show string) bool {
	var changes []change
	totalBefore, totalAfter := 0, 0
	names := make(map[string]bool)
	for n := range before {
		names[n] = true
	}
	for n := range after {
		names[n] = true
	}
	for n := range names {
		b, a := before[n], after[n]
		bs, as := 0, 0
		if b != nil {
			bs = b.size
		}
		if a != nil {
			as = a.size
		}
		totalBefore += bs
		totalAfter += as
		if b == nil || a == nil || b.header != a.header || !equal(b.body, a.body) {
			changes = append(changes, change{n, bs, as})
		}
	}

	fmt.Printf("%s vs %s: ", file, base)
	if len(changes) == 0 {
		fmt.Printf("identical (%d functions, %d bytes)\n", len(names), totalAfter)
		return false
	}
	grew, shrank := 0, 0
	for _, c := range changes {
		if c.after > c.before {
			grew++
		} else if c.after < c.before {
			shrank++
		}
	}
	fmt.Printf("%d of %d functions changed (%d grew, %d shrank, %d same size), %d -> %d bytes (%+d)\n",
		len(changes), len(names), grew, shrank, len(changes)-grew-shrank, totalBefore, totalAfter, totalAfter-totalBefore)
	sort.Slice(changes, func(i, j int) bool {
		di, dj := abs(changes[i].after-changes[i].before), abs(changes[j].after-changes[j].before)
		if di != dj {
			return di > dj
		}
		return changes[i].name < changes[j].name
	})
	for i, c := range changes {
		if i == 25 {
			fmt.Printf("  ... %d more\n", len(changes)-i)
			break
		}
		fmt.Printf("  %-40s %6d -> %6d (%+d)\n", c.name, c.before, c.after, c.after-c.before)
	}
	if grew > 0 {
		fmt.Println("  grew:")
		for _, c := range changes {
			if c.after > c.before {
				fmt.Printf("    %-38s %6d -> %6d (%+d)\n", c.name, c.before, c.after, c.after-c.before)
			}
		}
	}
	if show != "" {
		if b, a := before[show], after[show]; b != nil && a != nil {
			fmt.Printf("\n--- %s (%s)\n+++ %s (working tree)\n", show, base, show)
			printDiff(append([]string{b.header}, b.body...), append([]string{a.header}, a.body...))
		}
	}
	return true
}

// printDiff prints a minimal line diff of a and b (LCS-based).
func printDiff(a, b []string) {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			i++
			j++
		case j < m && (i == n || lcs[i][j+1] >= lcs[i+1][j]):
			fmt.Printf("+ %s\n", b[j])
			j++
		default:
			fmt.Printf("- %s\n", a[i])
			i++
		}
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

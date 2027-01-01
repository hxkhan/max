// Command maxbench records and compares Max's performance baseline.
//
//	go run ./cmd/maxbench [-count 5] [-sqlite ../sqlite] [-affinity 0xFFF] [-o results.txt]
//	go run ./cmd/maxbench -compare old.txt new.txt
//
// Recording runs, with -count repetitions each:
//   - the Max variants of the benchmark package (compute, memory, instantiation, and
//     compiling speedtest1),
//   - the QuickJS benchmarks in test/integration,
//   - SQLite's speedtest1 benchmark, when -sqlite names the sqlite repository (it builds
//     against this checkout through its replace directive).
//
// The output is plain `go test -bench` text (benchstat can read it too), written by
// default to maxbench-<commit>.txt. -compare prints each benchmark's median time per
// operation in both files, the change, and each side's spread (max-min over median), so
// a change smaller than the spread can be read as noise.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	count := flag.Int("count", 5, "repetitions of each benchmark")
	sqlite := flag.String("sqlite", filepath.Join("..", "sqlite"), "sqlite repository for speedtest1 (skipped if missing)")
	out := flag.String("o", "", "output file (default maxbench-<commit>.txt)")
	compare := flag.Bool("compare", false, "compare two result files: -compare old.txt new.txt")
	affinity := flag.String("affinity", "", "Windows: hex CPU mask to pin benchmarks to, e.g. 0xFFF for the performance cores of a hybrid CPU")
	flag.Parse()

	if *compare {
		if flag.NArg() != 2 {
			fmt.Fprintln(os.Stderr, "usage: maxbench -compare old.txt new.txt")
			os.Exit(2)
		}
		if err := compareFiles(os.Stdout, flag.Arg(0), flag.Arg(1)); err != nil {
			fmt.Fprintln(os.Stderr, "maxbench:", err)
			os.Exit(1)
		}
		return
	}
	if *affinity != "" {
		mask, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(*affinity), "0x"), 16, 64)
		if err == nil {
			err = setAffinity(mask)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "maxbench:", err)
			os.Exit(1)
		}
	}
	if err := record(*count, *sqlite, *out); err != nil {
		fmt.Fprintln(os.Stderr, "maxbench:", err)
		os.Exit(1)
	}
}

type run struct {
	dir  string
	args []string
}

func record(count int, sqliteDir, out string) error {
	n := strconv.Itoa(count)
	runs := []run{
		{".", []string{"test", "-run", "^$", "-bench", "Max$", "-benchmem", "-count", n, "./benchmark"}},
		{".", []string{"test", "-run", "^$", "-bench", "^BenchmarkQJS_", "-benchmem", "-count", n, "./test/integration"}},
	}
	if st, err := os.Stat(filepath.Join(sqliteDir, "vfs", "tests", "speedtest1")); err == nil && st.IsDir() {
		// b.N is speedtest1's --size, so a fixed count keeps the workload identical.
		runs = append(runs, run{sqliteDir, []string{"test", "-run", "^$", "-bench", "^Benchmark_speedtest1$", "-benchtime", "10x", "-count", n, "./vfs/tests/speedtest1"}})
	} else {
		fmt.Fprintf(os.Stderr, "maxbench: %s not found, skipping speedtest1\n", sqliteDir)
	}

	if out == "" {
		commit, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
		if err != nil {
			return fmt.Errorf("git rev-parse: %v", err)
		}
		out = "maxbench-" + strings.TrimSpace(string(commit)) + ".txt"
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()

	for _, r := range runs {
		fmt.Fprintf(os.Stderr, "maxbench: (in %s) go %s\n", r.dir, strings.Join(r.args, " "))
		cmd := exec.Command("go", r.args...)
		cmd.Dir = r.dir
		cmd.Stderr = os.Stderr
		var buf bytes.Buffer
		cmd.Stdout = io.MultiWriter(&buf, os.Stderr)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go %s: %v", strings.Join(r.args, " "), err)
		}
		fmt.Fprintf(f, "# go %s (in %s)\n", strings.Join(r.args, " "), r.dir)
		f.Write(buf.Bytes())
	}
	fmt.Fprintf(os.Stderr, "maxbench: wrote %s\n", out)
	return nil
}

// parse returns the ns/op samples of every benchmark in a result file.
func parse(path string) (map[string][]float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	samples := map[string][]float64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}
		for i := 2; i+1 < len(fields); i++ {
			if fields[i+1] == "ns/op" {
				if v, err := strconv.ParseFloat(fields[i], 64); err == nil {
					samples[fields[0]] = append(samples[fields[0]], v)
				}
			}
		}
	}
	return samples, sc.Err()
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func spread(v []float64) float64 {
	lo, hi := v[0], v[0]
	for _, x := range v {
		lo, hi = min(lo, x), max(hi, x)
	}
	return (hi - lo) / median(v) * 100
}

func formatNs(ns float64) string {
	switch {
	case ns >= 1e9:
		return fmt.Sprintf("%.3fs", ns/1e9)
	case ns >= 1e6:
		return fmt.Sprintf("%.2fms", ns/1e6)
	case ns >= 1e3:
		return fmt.Sprintf("%.2fµs", ns/1e3)
	default:
		return fmt.Sprintf("%.1fns", ns)
	}
}

func compareFiles(w io.Writer, oldPath, newPath string) error {
	oldS, err := parse(oldPath)
	if err != nil {
		return err
	}
	newS, err := parse(newPath)
	if err != nil {
		return err
	}
	var names []string
	for name := range newS {
		if _, ok := oldS[name]; ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return fmt.Errorf("no benchmarks in common")
	}
	fmt.Fprintf(w, "%-40s %12s %7s %12s %7s %9s\n", "benchmark", "old", "±", "new", "±", "change")
	for _, name := range names {
		o, n := median(oldS[name]), median(newS[name])
		fmt.Fprintf(w, "%-40s %12s %6.1f%% %12s %6.1f%% %+8.1f%%\n",
			strings.TrimPrefix(name, "Benchmark"), formatNs(o), spread(oldS[name]),
			formatNs(n), spread(newS[name]), (n-o)/o*100)
	}
	return nil
}

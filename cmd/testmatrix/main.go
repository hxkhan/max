// Command testmatrix runs a test suite once for each pairwise configuration (see
// testcfg.Pairwise), so that every test, not only the spec and differential tests that
// loop over testcfg.Matrix, runs with every pair of optimization switches and poisoning:
//
//	go run ./cmd/testmatrix [go test arguments]
//
// The arguments default to ./... ./benchmark/... ./test/... , every package of the
// workspace (go.work), since ./... stops at the nested modules. Each run sets MAX_DISABLE and
// MAX_DEBUG_POISON_CLOBBERS (see testcfg.Env); the exit status is 1 if any run failed.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/hxkhan/max/internal/testcfg"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"./...", "./benchmark/...", "./test/..."}
	}
	var failed []string
	for _, row := range testcfg.Pairwise() {
		env := testcfg.Env(row.Cfg)
		fmt.Printf("=== %s (%s)\n", row.Name, strings.Join(env, " "))
		cmd := exec.Command("go", append([]string{"test"}, args...)...)
		cmd.Env = append(os.Environ(), env...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		start := time.Now()
		if err := cmd.Run(); err != nil {
			failed = append(failed, row.Name)
			fmt.Printf("--- FAIL %s (%v)\n", row.Name, time.Since(start).Round(time.Second))
			continue
		}
		fmt.Printf("--- ok   %s (%v)\n", row.Name, time.Since(start).Round(time.Second))
	}
	if len(failed) > 0 {
		fmt.Printf("FAIL in %d of %d configurations: %s\n", len(failed), len(testcfg.Pairwise()), strings.Join(failed, ", "))
		os.Exit(1)
	}
	fmt.Printf("ok in all %d configurations\n", len(testcfg.Pairwise()))
}

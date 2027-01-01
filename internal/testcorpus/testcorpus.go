// Package testcorpus lists the Wasm modules that compiler checkers run over.
package testcorpus

import (
	"os"
	"path/filepath"
)

// Files returns the checker corpus, given the repository root: benchmark.wasm, the
// example modules (QuickJS, SQLite), SQLite's speedtest1, the spec suite's binary
// modules (if fetched), and any files listed in MAX_CHECK_WASM (separated by the OS path
// list separator). Some spec modules are intentionally malformed or invalid; callers
// skip modules that fail to decode or compile.
func Files(root string) []string {
	files := []string{
		filepath.Join(root, "benchmark", "benchmark.wasm"),
		filepath.Join(root, "test", "testdata", "speedtest1.wasm"),
	}
	examples, _ := filepath.Glob(filepath.Join(root, "examples", "*.wasm"))
	files = append(files, examples...)
	spec, _ := filepath.Glob(filepath.Join(root, "test", "spectest", "testdata", "*.wasm"))
	files = append(files, spec...)
	if extra := os.Getenv("MAX_CHECK_WASM"); extra != "" {
		files = append(files, filepath.SplitList(extra)...)
	}
	return files
}

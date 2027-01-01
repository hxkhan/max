//go:generate go run fetch.go

package wasitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// knownSkips documents tests that are intentionally skipped or platform-limited.
var knownSkips = map[string]string{}

func TestWasiAssemblyScript(t *testing.T) {
	runSuite(t, "assemblyscript")
}

func TestWasiC(t *testing.T) {
	runSuite(t, "c")
}

func TestWasiRust(t *testing.T) {
	runSuite(t, "rust")
}

func runSuite(t *testing.T, suiteName string) {
	suiteDir := filepath.Join("testdata", suiteName, "wasm32-wasip1")
	if _, err := os.Stat(suiteDir); os.IsNotExist(err) {
		t.Skipf("%s testdata not found; run 'go generate ./test/wasitest' to fetch official wasi-testsuite", suiteName)
	}

	entries, err := os.ReadDir(suiteDir)
	if err != nil {
		t.Fatalf("read suite dir %s: %v", suiteDir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".wasm") {
			continue
		}

		name := entry.Name()
		testName := strings.TrimSuffix(name, ".wasm")

		if reason, ok := knownSkips[name]; ok {
			t.Run(testName, func(t *testing.T) {
				t.Skip("skipping known restriction: " + reason)
			})
			continue
		}

		wasmPath := filepath.Join(suiteDir, name)
		t.Run(testName, func(t *testing.T) {
			RunWasiTest(t, wasmPath)
		})
	}
}

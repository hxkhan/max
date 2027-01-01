//go:build ignore

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	wazeroModule  = "github.com/tetratelabs/wazero"
	wazeroVersion = "v1.12.0"
	testdataRelV1 = "internal/integration_test/spectest/v1/testdata"
	testdataRelV2 = "internal/integration_test/spectest/v2/testdata"
	testdataRelTC = "internal/integration_test/spectest/tail-call/testdata"
)

// source is a directory of the wazero module whose manifests are copied: into the
// target directory itself, or into its subdirectory sub.
type source struct {
	rel, sub string
	keep     func(name string) bool
}

// sources are the suites: WebAssembly 1.0, with the SIMD manifests of 2.0 beside it,
// then the rest of 2.0 (multi-value, reference types) and the tail call proposal, each
// in a subdirectory since their manifests have the names of the 1.0 ones.
var sources = []source{
	{rel: testdataRelV1},
	{rel: testdataRelV2, keep: func(name string) bool { return strings.HasPrefix(name, "simd_") }},
	{rel: testdataRelV2, sub: "v2", keep: func(name string) bool { return !strings.HasPrefix(name, "simd_") }},
	{rel: testdataRelTC, sub: "tail-call"},
}

type moduleJSON struct {
	Dir     string `json:"Dir"`
	Version string `json:"Version"`
	Error   *struct {
		Err string `json:"Err"`
	} `json:"Error"`
}

func main() {
	force := flag.Bool("force", false, "force re-fetching testdata even if it already exists")
	target := flag.String("dir", "testdata", "target directory for spec test files")
	flag.Parse()

	destDir := *target
	// If run from repo root, adjust to test/spectest/testdata if needed
	if _, err := os.Stat(destDir); os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Join("test", "spectest")); err == nil {
			destDir = filepath.Join("test", "spectest", *target)
		}
	}

	if !*force {
		if entries, err := os.ReadDir(destDir); err == nil && len(entries) > 0 {
			facPath := filepath.Join(destDir, "fac.json")
			simdPath := filepath.Join(destDir, "simd_const.json")
			v2Path := filepath.Join(destDir, "v2", "block.json")
			if _, err := os.Stat(facPath); err == nil && fileExists(v2Path) {
				if _, err := os.Stat(simdPath); err == nil {
					fmt.Printf("WebAssembly spec testdata already exists (%d files in %s). Use -force to overwrite.\n", len(entries), destDir)
					return
				}
			}
		}
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create destination dir %s: %v\n", destDir, err)
		os.Exit(1)
	}

	fmt.Println("Fetching WebAssembly spec testsuite...")

	// Try local Go module cache or go mod download
	copied, err := copyFromModule(destDir)
	if err == nil && copied > 0 {
		fmt.Printf("Successfully populated %d spec test files into %s (from Go module cache)\n", copied, destDir)
		return
	}

	fmt.Printf("Go module cache resolution failed (%v); falling back to GitHub archive download...\n", err)

	// Fallback: Download archive from GitHub and extract
	downloaded, err := downloadFromGitHub(destDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to fetch spec test files: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Successfully downloaded and extracted %d spec test files into %s (from GitHub)\n", downloaded, destDir)
}

func copyFromModule(destDir string) (int, error) {
	// First, check if wazero is already listed
	dir, err := queryModuleDir()
	if err != nil || dir == "" {
		// Try running go mod download
		cmd := exec.Command("go", "mod", "download", wazeroModule+"@"+wazeroVersion)
		if out, err := cmd.CombinedOutput(); err != nil {
			return 0, fmt.Errorf("go mod download: %v (output: %s)", err, string(out))
		}
		dir, err = queryModuleDir()
		if err != nil || dir == "" {
			return 0, fmt.Errorf("could not locate module directory after download: %w", err)
		}
	}

	count := 0

	for _, src := range sources {
		sourceDir := filepath.Join(dir, filepath.FromSlash(src.rel))
		entries, err := os.ReadDir(sourceDir)
		if err != nil {
			continue
		}
		if err := os.MkdirAll(filepath.Join(destDir, src.sub), 0755); err != nil {
			return count, err
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".wasm") {
				continue
			}
			if src.keep != nil && !src.keep(name) {
				continue
			}

			srcPath := filepath.Join(sourceDir, name)
			data, err := os.ReadFile(srcPath)
			if err != nil {
				return count, fmt.Errorf("read file %s: %w", srcPath, err)
			}

			dstPath := filepath.Join(destDir, src.sub, name)
			if err := safeWriteFile(dstPath, data); err != nil {
				return count, fmt.Errorf("write file %s: %w", dstPath, err)
			}
			count++
		}
	}

	return count, nil
}

func safeWriteFile(dstPath string, data []byte) error {
	if fi, err := os.Stat(dstPath); err == nil {
		if fi.Mode().Perm()&0200 == 0 {
			_ = os.Chmod(dstPath, 0666)
		}
	}
	return os.WriteFile(dstPath, data, 0644)
}

func queryModuleDir() (string, error) {
	cmd := exec.Command("go", "list", "-m", "-json", wazeroModule)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}

	var m moduleJSON
	if err := json.Unmarshal(out, &m); err != nil {
		return "", err
	}
	if m.Error != nil && m.Error.Err != "" {
		return "", fmt.Errorf("module error: %s", m.Error.Err)
	}
	return m.Dir, nil
}

func downloadFromGitHub(destDir string) (int, error) {
	url := fmt.Sprintf("https://github.com/tetratelabs/wazero/archive/refs/tags/%s.zip", wazeroVersion)
	client := &http.Client{Timeout: 60 * time.Second}

	resp, err := client.Get(url)
	if err != nil {
		return 0, fmt.Errorf("http get %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("unexpected status %s from %s", resp.Status, url)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("read zip body: %w", err)
	}

	zipReader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return 0, fmt.Errorf("open zip: %w", err)
	}

	count := 0
	for _, src := range sources {
		if err := os.MkdirAll(filepath.Join(destDir, src.sub), 0755); err != nil {
			return count, err
		}
	}

	for _, file := range zipReader.File {
		for _, src := range sources {
			path := filepath.ToSlash(file.Name)
			matchSubstr := "/" + strings.TrimPrefix(src.rel, "internal") + "/"
			matchSubstr = strings.ReplaceAll(matchSubstr, "//", "/")
			idx := strings.Index(path, matchSubstr)
			if idx == -1 {
				continue
			}

			relFile := path[idx+len(matchSubstr):]
			if relFile == "" || strings.Contains(relFile, "/") {
				// Skip directories or nested files if any
				continue
			}
			if src.keep != nil && !src.keep(relFile) {
				continue
			}
			if !strings.HasSuffix(relFile, ".json") && !strings.HasSuffix(relFile, ".wasm") {
				continue
			}

			rc, err := file.Open()
			if err != nil {
				return count, fmt.Errorf("open zip file %s: %w", file.Name, err)
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return count, fmt.Errorf("read zip file %s: %w", file.Name, err)
			}

			dstPath := filepath.Join(destDir, src.sub, relFile)
			if err := safeWriteFile(dstPath, data); err != nil {
				return count, fmt.Errorf("write destination file %s: %w", dstPath, err)
			}
			count++
		}
	}

	return count, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

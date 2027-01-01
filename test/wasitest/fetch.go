//go:build ignore

package main

import (
	"archive/zip"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	repoURL = "https://github.com/WebAssembly/wasi-testsuite/archive/refs/heads/prod/testsuite-base.zip"
)

func main() {
	force := flag.Bool("force", false, "force re-fetching testdata even if it already exists")
	target := flag.String("dir", "testdata", "target directory for wasi test files")
	flag.Parse()

	destDir := *target
	if _, err := os.Stat(destDir); os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Join("test", "wasitest")); err == nil {
			destDir = filepath.Join("test", "wasitest", *target)
		}
	}

	if !*force {
		// Check if testdata is already populated
		if entries, err := os.ReadDir(destDir); err == nil && len(entries) > 0 {
			fmt.Printf("WASI testdata already exists (%d entries in %s). Use -force to overwrite.\n", len(entries), destDir)
			return
		}
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create destination dir %s: %v\n", destDir, err)
		os.Exit(1)
	}

	fmt.Printf("Fetching WASI testsuite from %s...\n", repoURL)
	count, err := downloadAndExtract(destDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to fetch wasi test files: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Successfully populated %d WASI test files into %s\n", count, destDir)
}

func downloadAndExtract(destDir string) (int, error) {
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Get(repoURL)
	if err != nil {
		return 0, fmt.Errorf("http get %s: %w", repoURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("unexpected status %s from %s", resp.Status, repoURL)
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
	// We want to extract tests from:
	// - tests/assemblyscript/testsuite/ -> destDir/assemblyscript/
	// - tests/c/testsuite/              -> destDir/c/
	// - tests/rust/testsuite/          -> destDir/rust/
	// Also if rust has subfolders like tests/rust/wasm32-wasip1/testsuite/
	prefixMap := []struct {
		substr string
		target string
	}{
		{"/tests/assemblyscript/testsuite/", "assemblyscript"},
		{"/tests/c/testsuite/", "c"},
		{"/tests/rust/wasm32-wasip1/testsuite/", "rust"},
		{"/tests/rust/testsuite/", "rust"},
	}

	for _, file := range zipReader.File {
		path := filepath.ToSlash(file.Name)

		var targetSub string
		var relPath string

		for _, p := range prefixMap {
			idx := strings.Index(path, p.substr)
			if idx != -1 {
				targetSub = p.target
				relPath = path[idx+len(p.substr):]
				break
			}
		}

		if targetSub == "" || relPath == "" {
			continue
		}

		outPath := filepath.Join(destDir, targetSub, filepath.FromSlash(relPath))

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(outPath, 0755); err != nil {
				return count, fmt.Errorf("mkdir %s: %w", outPath, err)
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return count, fmt.Errorf("mkdir parent %s: %w", filepath.Dir(outPath), err)
		}

		rc, err := file.Open()
		if err != nil {
			return count, fmt.Errorf("open zip file %s: %w", file.Name, err)
		}

		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return count, fmt.Errorf("read file %s: %w", file.Name, err)
		}

		if err := safeWriteFile(outPath, data); err != nil {
			return count, fmt.Errorf("write %s: %w", outPath, err)
		}
		count++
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

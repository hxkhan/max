//go:build !windows

package main

import "fmt"

func setAffinity(mask uint64) error {
	return fmt.Errorf("-affinity is only supported on Windows; use taskset on Linux")
}

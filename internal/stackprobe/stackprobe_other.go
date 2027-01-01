//go:build !amd64

// Package stackprobe measures how much of a goroutine's stack something uses, for
// tests of how deep the operating system writes when it delivers a fault.
package stackprobe

// Supported reports whether Measure works on this architecture.
const Supported = false

// Measure is not implemented on this architecture, and returns -1.
func Measure(f func()) int { return -1 }

// Reserve does nothing on this architecture, where a fault's context is small.
func Reserve() {}

// XSaveSize is not implemented on this architecture, and returns 0.
func XSaveSize() int { return 0 }

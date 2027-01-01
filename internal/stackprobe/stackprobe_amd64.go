// Package stackprobe measures how much of a goroutine's stack something uses, for
// tests of how deep the operating system writes when it delivers a fault.
package stackprobe

import (
	"runtime"
	"runtime/debug"
)

// Supported reports whether Measure works on this architecture.
const Supported = true

// span is how far below the caller Measure looks.
const span = 160 << 10

// Measure runs f and returns how many bytes of the goroutine's stack below Measure's
// own frame were written while it ran, by f or by anything delivered on the stack in
// the meantime: the frames of what f calls, and on Windows the context the system
// pushes for an exception. It returns -1 if more than 160 KiB were written.
//
// It fills the unused part of the stack with a marker, runs f, and finds the lowest
// word that no longer holds the marker. The stack must not move in between, so the
// collector, which shrinks stacks, is off while it runs, and the stack is grown first
// to hold the whole span.
//
//go:noinline
func Measure(f func()) int {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	runtime.GC()
	reserve()
	sp := mark(span)
	f()
	d := depth(sp, span)
	if d >= span {
		return -1
	}
	return int(d)
}

// Reserve grows the goroutine's stack until 160 KiB fit below the caller. Go leaves
// the stack that size when the function returns, until the collector shrinks it. A
// test that faults in Go code on purpose calls it first: on Windows the Go runtime
// keeps about 5 KiB for the exception, and a processor with AMX state needs 13.
func Reserve() { reserve() }

// reserve grows the stack until the span fits below the caller. It takes the room in
// steps: a frame of the whole span is too large for the compiler to keep on the stack.
func reserve() { reserveSteps(span/reserveStep + 1) }

const reserveStep = 16 << 10

//go:noinline
func reserveSteps(n int) {
	var frame [reserveStep]byte
	keep(&frame)
	if n > 1 {
		reserveSteps(n - 1)
	}
}

//go:noinline
func keep(*[reserveStep]byte) {}

// XSaveSize returns the size in bytes of the processor state the operating system has
// enabled (CPUID leaf 0xD): what one saved context holds beyond the integer registers.
func XSaveSize() int { return int(xsaveSize()) }

// mark fills the n bytes below its stack pointer with a marker and returns the stack
// pointer.
func mark(n uintptr) (sp uintptr)

// depth returns how far below sp the lowest word of the n bytes below it is that does
// not hold the marker.
func depth(sp, n uintptr) uintptr

func xsaveSize() uint32

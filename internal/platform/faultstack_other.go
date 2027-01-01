//go:build !(windows && amd64) || tinygo

package platform

// FaultStackRoom is the number of bytes a goroutine's stack must have below the
// trampoline that enters compiled code. Only Windows on amd64 needs any: elsewhere a
// fault is delivered on a signal stack, or its context is small.
const FaultStackRoom = 0

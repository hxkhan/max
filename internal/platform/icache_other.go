//go:build !arm64

package platform

// codeWritten tells the processor that code holds new instructions: nothing to do
// where the instruction cache follows writes to memory, as on x86.
func codeWritten(code []byte) {}

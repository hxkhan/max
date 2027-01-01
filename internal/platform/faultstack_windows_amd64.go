//go:build windows && !tinygo

package platform

// FaultStackRoom is the number of bytes a goroutine's stack must have below the
// trampoline that enters compiled code.
//
// Windows delivers an exception on the stack of the code that raised it, which for a
// fault in compiled code is the goroutine's stack: compiled code keeps its own frames
// elsewhere and leaves RSP in the trampoline's frame. Before any handler runs, Windows
// has pushed a CONTEXT with the processor's extended state and RtlDispatchException
// has called the handlers. Together that is about 1.9 KB and the size of the extended
// state: 2.7 KB measured with AVX (832 bytes of state), 4.3 KB measured with AVX-512
// (2.4 KB), and so about 13 KB with AMX (11 KB). The Go runtime keeps about 5 KB below a Go function
// for the purpose. What does not fit is written below the stack, over whatever is
// there, and Go 1.27.5 and later end the process when they see it ("exception
// dispatched below goroutine stack bottom").
//
// TestFaultDepth in package rt measures the depth and fails if it passes half of this.
const FaultStackRoom = 32 << 10

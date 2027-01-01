//go:build !amd64 && !arm64

package vm

// Compiled code runs only on amd64 and arm64. Elsewhere the runtime refuses to load a module (see
// rt.Runtime.Load), so nothing reaches these; they exist so that the packages that use
// Max still build on every platform.

// servicesInTrampoline says the trampolines return to Go at every exit of compiled
// code, and Env.Call serves it and resumes.
const servicesInTrampoline = false

func enterJIT(e *Env, code *byte, floats bool)                    { unsupported() }
func resumeJIT(e *Env, code *byte, retVal uint64)                 { unsupported() }
func enterNestedJIT(e *Env, code *byte, vsp uintptr, floats bool) { unsupported() }
func resumeNestedJIT(e *Env, code *byte, retVal uint64, vsp uintptr) {
	unsupported()
}
func preemptSave()    { unsupported() }
func preemptRestore() { unsupported() }
func getg() uintptr   { return 0 }

func unsupported() { panic("max: compiled WebAssembly runs only on amd64 and arm64") }

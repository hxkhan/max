package vm

// The routines call_amd64.s implements.

// servicesInTrampoline says the trampolines return to Go at every exit of compiled
// code, and Env.Call serves it and resumes.
const servicesInTrampoline = false

// enterJIT enters root Wasm function execution inside the env context. floats says the
// function has float or vector parameters, which are loaded from the slots as well.
func enterJIT(e *Env, code *byte, floats bool)

// resumeJIT resumes function execution in an active frame after suspension (stack growth, host call, or helper trap).
func resumeJIT(e *Env, code *byte, retVal uint64)

// enterNestedJIT enters a nested Wasm function execution on the contiguous virtual stack.
func enterNestedJIT(e *Env, code *byte, vsp uintptr, floats bool)

// resumeNestedJIT resumes a nested function execution after suspension.
func resumeNestedJIT(e *Env, code *byte, retVal uint64, vsp uintptr)

// preemptSave and preemptRestore are the routines compiled code jumps to on a poll that
// found the guard set, and resumes at (see call_amd64.s). preemptSavePC is the address
// of preemptSave, set by the assembly. getg returns the current goroutine.
func preemptSave()
func preemptRestore()
func getg() uintptr

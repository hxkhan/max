package vm

// The routines call_arm64.s implements.

// servicesInTrampoline says enterJIT and enterNestedJIT serve the exits of compiled code
// themselves (see call_arm64.s) and return only when the call has: with no trap code
// when the function returned, or with the code of a trap.
const servicesInTrampoline = true

// enterJIT enters root Wasm function execution inside the env context. floats says the
// function has float or vector parameters, which are loaded from the slots as well.
func enterJIT(e *Env, code *byte, floats bool)

// enterNestedJIT enters a nested Wasm function execution on the contiguous virtual stack.
func enterNestedJIT(e *Env, code *byte, vsp uintptr, floats bool)

// serviceExit is Env.service for the trampolines, which call it on the goroutine's
// stack with compiled code's registers saved in the Env.
func serviceExit(env *Env) (retVal uint64, ok bool) {
	return env.service()
}

func resumeJIT(e *Env, code *byte, retVal uint64)                    { panic("max: unreachable") }
func resumeNestedJIT(e *Env, code *byte, retVal uint64, vsp uintptr) { panic("max: unreachable") }

// preemptSave and preemptRestore are the routines compiled code jumps to on a poll that
// found the guard set, and resumes at (see call_arm64.s). preemptSavePC is the address
// of preemptSave, set by the assembly. getg returns the current goroutine.
func preemptSave()
func preemptRestore()
func getg() uintptr

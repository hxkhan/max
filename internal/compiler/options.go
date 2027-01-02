package compiler

// Options specifies optimization settings for the machine code compilation stage.
type Options struct {
	DisableRegAlloc             bool
	DisablePeepholeForwarding   bool
	DisableIdentityMoveElim     bool
	DisableSIBFusion            bool
	DisableCondMoves            bool
	DisableJumpTables           bool
	DisableColdTrapSinking      bool
	DisableDirectRecursionJumps bool
	GenerateDisasm              bool
	DebugPoisonClobbers         bool

	// DisablePreemption leaves out the polls that let Go preempt a running call (see
	// abi.EnvHeader.G): a garbage collection then waits for the call to return, and
	// Instance.Interrupt stops it only at a host call.
	DisablePreemption bool

	// DisableShrinkWrap saves the callee-saved registers a function uses in its
	// prologue, on every path, instead of at the first block that dominates their uses
	// (see regalloc.PlanShrinkWrap).
	DisableShrinkWrap bool

	// GuardPages compiles memory accesses for guarded memories (platform.GuardedReservation):
	// an access whose static offset plus size fits in platform.GuardSize skips its bounds
	// check, since it can only reach the memory or fault in a guard region. Calls also skip
	// the stack limit check, for a virtual stack followed by a guard region
	// (vm.NewGuardedEnv).
	GuardPages bool

	// KeepLayout keeps each module's code as laid out before placement in
	// ir.CompiledModule.Layout, for building a module image (see package imagebuild).
	KeepLayout bool

	// LayoutOnly lays modules out without placing them: their layout is kept, and the
	// caller places it (see image.Place). Calls into other modules, which are linked after
	// placement, are an error.
	LayoutOnly bool
}

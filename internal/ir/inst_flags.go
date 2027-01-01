package ir

// InstFlags is a set of instruction bit fields.
type InstFlags uint64

const (
	// flagBlockLead bit is set when instructions is a block leader.
	// A block leader is a first instruction in a basic block.
	flagBlockLead uint64 = 1 << iota

	// flagJumpTarget bit is set when instruction is a jump
	// target of some other instruction. First instruction
	// in a function body is also marked as such.
	// Mostly needed for alignment: if instruction is a
	// jump target, it can be beneficial to align it.
	flagJumpTarget

	// flagTailCall bit is set on a call that is a tail call in the source
	// (return_call, return_call_indirect). It asks for the call to replace the
	// caller's frame, which a backend does when the return of the call's result
	// follows it directly; that condition alone makes it correct, so a pass may
	// copy or move the instruction without clearing the flag.
	flagTailCall
)

func (f InstFlags) IsBlockLead() bool    { return f.getFlag(flagBlockLead) }
func (f *InstFlags) SetBlockLead(v bool) { f.setFlag(v, flagBlockLead) }

func (f InstFlags) IsJumpTarget() bool    { return f.getFlag(flagJumpTarget) }
func (f *InstFlags) SetJumpTarget(v bool) { f.setFlag(v, flagJumpTarget) }

func (f InstFlags) IsTailCall() bool    { return f.getFlag(flagTailCall) }
func (f *InstFlags) SetTailCall(v bool) { f.setFlag(v, flagTailCall) }

func (f *InstFlags) setFlag(v bool, mask uint64) {
	if v {
		*f |= InstFlags(mask)
	} else {
		*f &^= InstFlags(mask)
	}
}

func (f *InstFlags) getFlag(mask uint64) bool {
	return *f&InstFlags(mask) != 0
}

package irgen

// Options specifies optimization settings for the IR generation stage.
type Options struct {
	// DisableInlining disables leaf function inlining into caller frames.
	DisableInlining bool

	// DisableRecursiveInlining disables the unrolling of small self-recursive functions.
	DisableRecursiveInlining bool

	// DisableBulkLoops leaves loops that fill or copy memory byte by byte as they are.
	DisableBulkLoops bool

	// DisableSlotReuse disables virtual stack slot reuse and frame compression.
	DisableSlotReuse bool

	// DisableColdTrapSinking leaves every unreachable where the module has it, instead of
	// one at the end of the function for all the checks that trap.
	DisableColdTrapSinking bool
}

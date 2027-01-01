package irgen

// Options specifies optimization settings for the IR generation stage.
type Options struct {
	// DisableInlining disables leaf function inlining into caller frames.
	DisableInlining bool

	// DisableRecursiveInlining disables 1-level unrolling of small self-recursive functions.
	DisableRecursiveInlining bool

	// DisableSlotReuse disables virtual stack slot reuse and frame compression.
	DisableSlotReuse bool
}

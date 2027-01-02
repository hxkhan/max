package max

import (
	"os"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/irgen"
)

// Config holds the settings of an engine. The zero value, which DefaultConfig returns,
// has every optimization on. Most Disable* fields turn one optimization off, to find
// which one a fault comes from; docs/cli.md lists the command-line flag for each.
type Config struct {
	// DisableInlining keeps calls to small functions that call nothing themselves (up
	// to about 40 IR instructions), which are otherwise inlined into their callers.
	DisableInlining bool

	// DisableRecursiveInlining keeps every call of small self-recursive functions,
	// which are otherwise unrolled up to three levels deep.
	DisableRecursiveInlining bool

	// DisableBulkLoops leaves loops that fill or copy memory a byte at a time as they
	// are. By default they are done as memory.fill and memory.copy are.
	DisableBulkLoops bool

	// DisableSlotReuse gives every temporary a stack slot of its own. By default
	// temporaries that are not live at the same time share slots, which makes frames
	// smaller.
	DisableSlotReuse bool

	// DisableRegAlloc keeps every value in its slot on the virtual stack instead of in
	// machine registers. See docs/register_allocation.md.
	DisableRegAlloc bool

	// DisablePeepholeForwarding makes every instruction load its operands from the
	// stack, even one the previous instruction left in RAX. No effect on arm64.
	DisablePeepholeForwarding bool

	// DisableIdentityMoveElim emits moves whose source and destination are the same
	// register, which inlining produces. No effect on arm64.
	DisableIdentityMoveElim bool

	// DisableSIBFusion emits each instruction of a pair that the backend would emit as
	// one on its own. On amd64 those are a shift by 1, 2 or 3 and the add that follows
	// it, which make a LEA, and an and whose result only decides a branch, which makes a
	// TEST; on arm64 also other shifts, and a multiplication and an addition.
	DisableSIBFusion bool

	// DisableCondMoves compiles select to a branch instead of a conditional move.
	DisableCondMoves bool

	// DisableJumpTables compiles br_table to a chain of comparisons instead of an
	// indirect jump through a table. No effect on arm64.
	DisableJumpTables bool

	// DisableColdTrapSinking gives every trap site its own handler. By default the
	// sites of a function share one per kind of trap, after its code. On arm64 it only
	// affects unreachable instructions.
	DisableColdTrapSinking bool

	// DisableDirectRecursionJumps makes a function call itself the way it calls others,
	// instead of with a jump straight to its own start.
	DisableDirectRecursionJumps bool

	// GenerateDisasm keeps what is needed to print the machine code beside the IR it
	// came from, as "max asm" does. It makes compiling slower.
	GenerateDisasm bool

	// DebugPoisonClobbers overwrites every register that the calling convention lets a
	// call or an exit to Go clobber, at each point where it may. Code that wrongly
	// relies on one then fails every time, instead of only when Go happens to use the
	// register. It is for testing the compiler. MAX_DEBUG_POISON_CLOBBERS=1 in the
	// environment turns it on for every engine in the process.
	DebugPoisonClobbers bool

	// DisableGuardPages compiles an explicit bounds check for every memory access.
	//
	// By default, on Windows, Linux and macOS (amd64 and arm64), memories are followed
	// by inaccessible guard regions, most accesses carry no check, and a fault handler
	// installed in the process turns a fault in a guard region into the usual
	// out-of-bounds trap. Elsewhere accesses are always checked. Turning guard pages
	// off is for a process in which other code must own the handling of access
	// violations. MAX_GUARD_PAGES=0 in the environment turns them off for every engine
	// and memory in the process. See docs/guard_pages.md.
	DisableGuardPages bool

	// DisablePreemption leaves out the polls, at loop headers and at the entry of
	// functions that can recurse, that let Go preempt a running call.
	//
	// Without them a garbage collection waits for the longest running call, and
	// Instance.Interrupt cannot stop a call that is running, only the next one. It is
	// for code known to return quickly, and for measuring what the polls cost.
	DisablePreemption bool

	// DisableShrinkWrap saves the callee-saved registers a function uses in its prologue,
	// on every path. By default they are saved at the first block that dominates their
	// uses, so that a path that does not use them (an early return, say) does not pay
	// for saving and restoring them.
	DisableShrinkWrap bool

	// CacheDir is a directory in which the engine keeps the modules it compiles, so
	// that compiling the same module again, in this process or a later one, loads it
	// from there instead: for SQLite, about 3 ms in place of 70.
	// Empty for no cache, unless the environment variable MAX_CACHE_DIR names one for
	// every engine in the process.
	//
	// An entry is used only by the same build of Max's compiler with the same
	// configuration, so the directory can be shared between programs and survives
	// upgrades; deleting it or any file in it is always safe.
	// What it holds is native code that the process runs: it must be writable only by
	// users who are trusted to run code as this process. The engine creates it private
	// to the user. See docs/cache.md.
	CacheDir string

	// CacheMaxBytes is the most the entries of CacheDir may take up: when a new entry
	// takes them past it, the entries used longest ago are removed. Zero is 1 GiB, and
	// a negative value is no limit. The directory should hold nothing but the cache:
	// the limit counts, and trimming removes, only the cache's own files.
	CacheMaxBytes int64
}

// poisonClobbersFromEnv reports whether MAX_DEBUG_POISON_CLOBBERS forces DebugPoisonClobbers.
var poisonClobbersFromEnv = os.Getenv("MAX_DEBUG_POISON_CLOBBERS") == "1"

// DefaultConfig returns the standard configuration with all optimizations enabled.
func DefaultConfig() Config {
	return Config{}
}

// NoOptConfig returns an unoptimized baseline configuration with all optimizations disabled.
// It is useful for debugging, regression isolation, and diagnostics.
func NoOptConfig() Config {
	var c Config
	for _, s := range switches {
		*s.Field(&c) = true
	}
	return c
}

// irGenOptions converts Config to irgen.Options.
func (c Config) irGenOptions() irgen.Options {
	return irgen.Options{
		DisableInlining:          c.DisableInlining,
		DisableRecursiveInlining: c.DisableRecursiveInlining,
		DisableBulkLoops:         c.DisableBulkLoops,
		DisableSlotReuse:         c.DisableSlotReuse,
		DisableColdTrapSinking:   c.DisableColdTrapSinking,
	}
}

// compilerOptions converts Config to compiler.Options.
func (c Config) compilerOptions() compiler.Options {
	return compiler.Options{
		DisableRegAlloc:             c.DisableRegAlloc,
		DisablePeepholeForwarding:   c.DisablePeepholeForwarding,
		DisableIdentityMoveElim:     c.DisableIdentityMoveElim,
		DisableSIBFusion:            c.DisableSIBFusion,
		DisableCondMoves:            c.DisableCondMoves,
		DisableJumpTables:           c.DisableJumpTables,
		DisableColdTrapSinking:      c.DisableColdTrapSinking,
		DisableDirectRecursionJumps: c.DisableDirectRecursionJumps,
		GenerateDisasm:              c.GenerateDisasm,
		DebugPoisonClobbers:         c.DebugPoisonClobbers || poisonClobbersFromEnv,
		DisablePreemption:           c.DisablePreemption,
		DisableShrinkWrap:           c.DisableShrinkWrap,
	}
}

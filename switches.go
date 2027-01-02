package max

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/enginecfg"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/rt"
)

// Switch is one of Config's optimization switches: a boolean that turns one optimization
// off. Tools that expose or vary them, such as the max command's flags and the test
// matrix, take them from Switches.
type Switch struct {
	Flag  string // the command-line flag that sets it, as in "no-inline"
	Help  string
	Field func(*Config) *bool
}

// Switches lists Config's optimization switches, in the order help texts show them.
// NoOptConfig sets every one.
func Switches() []Switch { return slices.Clone(switches) }

var switches = []Switch{
	{"no-regalloc", "Disable loop physical register promotion",
		func(c *Config) *bool { return &c.DisableRegAlloc }},
	{"no-sib", "Disable emitting pairs such as shift and add as one instruction",
		func(c *Config) *bool { return &c.DisableSIBFusion }},
	{"no-cond-move", "Disable conditional moves for select",
		func(c *Config) *bool { return &c.DisableCondMoves }},
	{"no-inline", "Disable leaf function inlining",
		func(c *Config) *bool { return &c.DisableInlining }},
	{"no-recursive-inline", "Disable recursive unrolling",
		func(c *Config) *bool { return &c.DisableRecursiveInlining }},
	{"no-bulk-loops", "Leave byte by byte fill and copy loops as they are",
		func(c *Config) *bool { return &c.DisableBulkLoops }},
	{"no-slot-reuse", "Disable virtual stack slot compression",
		func(c *Config) *bool { return &c.DisableSlotReuse }},
	{"no-peephole", "Disable RAX forwarding across adjacent instructions",
		func(c *Config) *bool { return &c.DisablePeepholeForwarding }},
	{"no-identity-move", "Disable identity move elimination",
		func(c *Config) *bool { return &c.DisableIdentityMoveElim }},
	{"no-jump-table", "Disable hardware indirect jump tables",
		func(c *Config) *bool { return &c.DisableJumpTables }},
	{"no-direct-recursion", "Disable direct relative near jumps for recursive calls",
		func(c *Config) *bool { return &c.DisableDirectRecursionJumps }},
	{"no-trap-sinking", "Disable shared cold trap handler deduplication",
		func(c *Config) *bool { return &c.DisableColdTrapSinking }},
	{"no-guard-pages", "Keep an explicit bounds check on every memory access",
		func(c *Config) *bool { return &c.DisableGuardPages }},
	{"no-preempt", "Leave out the polls that let Go preempt a running call",
		func(c *Config) *bool { return &c.DisablePreemption }},
	{"no-shrink-wrap", "Save callee-saved registers in the prologue on every path",
		func(c *Config) *bool { return &c.DisableShrinkWrap }},
}

// disableFromEnv turns on the switches MAX_DISABLE names, by flag and separated by
// commas (MAX_DISABLE=no-sib,no-regalloc), for every engine of the process: a whole test
// suite can then run under any configuration, as MAX_GUARD_PAGES=0 and
// MAX_DEBUG_POISON_CLOBBERS=1 do for theirs.
func (c Config) disableFromEnv() (Config, error) {
	for name := range strings.SplitSeq(os.Getenv("MAX_DISABLE"), ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		i := slices.IndexFunc(switches, func(s Switch) bool { return s.Flag == name })
		if i < 0 {
			return c, fmt.Errorf("MAX_DISABLE: unknown switch %q", name)
		}
		*switches[i].Field(&c) = true
	}
	return c, nil
}

func init() {
	enginecfg.Options = func(cfg any) (irgen.Options, compiler.Options, bool, error) {
		c, err := cfg.(Config).disableFromEnv()
		if err != nil {
			return irgen.Options{}, compiler.Options{}, false, err
		}
		return c.irGenOptions(), c.compilerOptions(), !c.DisableGuardPages && rt.GuardPagesAvailable(), nil
	}
}

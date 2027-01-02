package max

import (
	"testing"
)

func TestConfig_InternalOptions(t *testing.T) {
	noOpt := NoOptConfig()
	irOpts := noOpt.irGenOptions()
	if !irOpts.DisableInlining || !irOpts.DisableRecursiveInlining || !irOpts.DisableBulkLoops || !irOpts.DisableSlotReuse ||
		!irOpts.DisableColdTrapSinking {
		t.Fatalf("irGenOptions failed to reflect NoOptConfig: %+v", irOpts)
	}

	clOpts := noOpt.compilerOptions()
	if !clOpts.DisableRegAlloc || !clOpts.DisablePeepholeForwarding ||
		!clOpts.DisableIdentityMoveElim || !clOpts.DisableSIBFusion || !clOpts.DisableCondMoves ||
		!clOpts.DisableJumpTables || !clOpts.DisableColdTrapSinking ||
		!clOpts.DisableDirectRecursionJumps {
		t.Fatalf("compilerOptions failed to reflect NoOptConfig: %+v", clOpts)
	}
}

func TestDisableGuardPagesTurnsThemOff(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DisableGuardPages = true
	eng, err := NewEngineWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if eng.guardPages {
		t.Fatal("DisableGuardPages left guard pages on")
	}
}

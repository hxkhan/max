package max

import (
	"testing"

	"github.com/hxkhan/max/internal/enginecfg"
)

// Every switch changes the options the tools compile with (max asm, max stats), so
// none can be accepted by them and ignored.
func TestToolOptionsFollowEverySwitch(t *testing.T) {
	defIR, defComp, defGuard, err := enginecfg.Options(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range Switches() {
		cfg := DefaultConfig()
		*s.Field(&cfg) = true
		irOpts, compOpts, guard, err := enginecfg.Options(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if s.Flag == "no-guard-pages" {
			if guard {
				t.Errorf("-%s: the tools would still compile for guard pages", s.Flag)
			}
			continue
		}
		if irOpts == defIR && compOpts == defComp && guard == defGuard {
			t.Errorf("-%s changes none of the options the tools compile with", s.Flag)
		}
	}

	t.Setenv("MAX_DISABLE", "no-shrink-wrap")
	if _, compOpts, _, err := enginecfg.Options(DefaultConfig()); err != nil || !compOpts.DisableShrinkWrap {
		t.Errorf("MAX_DISABLE=no-shrink-wrap: DisableShrinkWrap = %v, err = %v", compOpts.DisableShrinkWrap, err)
	}
	t.Setenv("MAX_DISABLE", "no-such-switch")
	if _, _, _, err := enginecfg.Options(DefaultConfig()); err == nil {
		t.Errorf("an unknown switch in MAX_DISABLE was accepted")
	}
}

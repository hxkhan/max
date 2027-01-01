package testcfg

import (
	"testing"

	"github.com/hxkhan/max"
)

// The pairwise configurations cover both settings of every pair of factors: the switches
// and poisoning.
func TestPairwiseCoversEveryPair(t *testing.T) {
	sws := max.Switches()
	setting := func(cfg max.Config, i int) bool {
		if i == len(sws) {
			return cfg.DebugPoisonClobbers
		}
		return *sws[i].Field(&cfg)
	}
	rows := Pairwise()
	k := len(sws) + 1
	for i := 0; i < k; i++ {
		for j := i + 1; j < k; j++ {
			for v := 0; v < 4; v++ {
				vi, vj := v>>1 == 1, v&1 == 1
				found := false
				for _, r := range rows {
					if setting(r.Cfg, i) == vi && setting(r.Cfg, j) == vj {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("no configuration has factor %d = %t and factor %d = %t", i, vi, j, vj)
				}
			}
		}
	}
	t.Logf("%d pairwise configurations", len(rows))
	for _, r := range rows {
		t.Log(r.Name)
	}
}

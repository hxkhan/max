// Package testcfg provides the engine configurations that oracle tests run under.
package testcfg

import (
	"slices"
	"strings"

	"github.com/hxkhan/max"
)

// Named is an engine configuration with a short name for subtest labels.
type Named struct {
	Name string
	Cfg  max.Config
}

// Matrix returns the configurations every oracle test should agree across: the default
// and fully unoptimized pipelines, each with and without register-clobber poisoning, the
// default pipeline with each optimization switch (see max.Switches) turned off on its
// own, and the pairwise configurations.
func Matrix() []Named {
	poison := max.DefaultConfig()
	poison.DebugPoisonClobbers = true
	noOptPoison := max.NoOptConfig()
	noOptPoison.DebugPoisonClobbers = true

	m := []Named{
		{"default", max.DefaultConfig()},
		{"noopt", max.NoOptConfig()},
		{"poison", poison},
		{"noopt+poison", noOptPoison},
	}
	for _, sw := range max.Switches() {
		cfg := max.DefaultConfig()
		*sw.Field(&cfg) = true
		m = append(m, Named{sw.Flag, cfg})
	}
	for _, p := range Pairwise() {
		if !slices.ContainsFunc(m, func(n Named) bool { return n.Cfg == p.Cfg }) {
			m = append(m, p)
		}
	}
	return m
}

// Pairwise returns configurations that together cover both settings of every pair of
// switches, and of every switch with clobber poisoning: a bug that shows only with two
// optimizations off, or with one off and the clobbers poisoned, shows in one of them.
// Each is chosen greedily among all combinations to cover the most pairs still
// uncovered, the first in order on a tie, so the set is small and the same every time.
func Pairwise() []Named {
	sws := max.Switches()
	k := len(sws) + 1 // the switches, then poisoning
	type pair struct{ i, j, vi, vj int }
	uncovered := map[pair]bool{}
	for i := 0; i < k; i++ {
		for j := i + 1; j < k; j++ {
			for v := 0; v < 4; v++ {
				uncovered[pair{i, j, v >> 1, v & 1}] = true
			}
		}
	}
	bit := func(row, i int) int { return row >> i & 1 }
	gain := func(row int) int {
		n := 0
		for i := 0; i < k; i++ {
			for j := i + 1; j < k; j++ {
				if uncovered[pair{i, j, bit(row, i), bit(row, j)}] {
					n++
				}
			}
		}
		return n
	}

	var rows []Named
	for len(uncovered) > 0 {
		best, bestGain := 0, -1
		for row := 0; row < 1<<k; row++ {
			if g := gain(row); g > bestGain {
				best, bestGain = row, g
			}
		}
		for i := 0; i < k; i++ {
			for j := i + 1; j < k; j++ {
				delete(uncovered, pair{i, j, bit(best, i), bit(best, j)})
			}
		}
		cfg := max.DefaultConfig()
		var name []string
		for i, sw := range sws {
			if bit(best, i) == 1 {
				*sw.Field(&cfg) = true
				name = append(name, sw.Flag)
			}
		}
		if bit(best, k-1) == 1 {
			cfg.DebugPoisonClobbers = true
			name = append(name, "poison")
		}
		if len(name) == 0 {
			name = append(name, "default")
		}
		rows = append(rows, Named{"pairwise/" + strings.Join(name, "+"), cfg})
	}
	return rows
}

// Env returns the environment variables that make every engine of a process use cfg's
// switches and poisoning (see max.Switches): run a test suite with them to test it under
// cfg.
func Env(cfg max.Config) []string {
	var disable []string
	for _, sw := range max.Switches() {
		if *sw.Field(&cfg) {
			disable = append(disable, sw.Flag)
		}
	}
	env := []string{"MAX_DISABLE=" + strings.Join(disable, ",")}
	if cfg.DebugPoisonClobbers {
		env = append(env, "MAX_DEBUG_POISON_CLOBBERS=1")
	}
	return env
}

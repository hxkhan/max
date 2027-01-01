package main

import (
	"flag"

	"github.com/hxkhan/max"
)

// configFlags registers -no-opt and a flag for every optimization switch on fs, and
// returns a function that builds the Config they select once fs is parsed.
func configFlags(fs *flag.FlagSet) func() max.Config {
	noOpt := fs.Bool("no-opt", false, "disable all optimizations")
	set := make([]*bool, len(max.Switches()))
	for i, s := range max.Switches() {
		set[i] = fs.Bool(s.Flag, false, s.Help)
	}
	return func() max.Config {
		if *noOpt {
			return max.NoOptConfig()
		}
		cfg := max.DefaultConfig()
		for i, s := range max.Switches() {
			*s.Field(&cfg) = *set[i]
		}
		return cfg
	}
}

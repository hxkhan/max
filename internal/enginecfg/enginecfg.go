// Package enginecfg gives this module's tools the options an engine compiles with.
//
// The max command shows what the compiler makes of a module (max asm, max stats) by
// driving the compiler itself, and must then compile as an engine would: with the
// switches of its Config, those MAX_DISABLE names, and register poisoning if the
// environment asks for it. Package max knows how, and sets Options when it is loaded.
package enginecfg

import (
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/irgen"
)

// Options returns the options an engine made with cfg, a max.Config, generates IR and
// compiles with, and whether it would compile for guard pages on this host. The
// compiler options do not have GuardPages set: an engine sets it only when it compiles
// for the architecture it runs on.
var Options func(cfg any) (irgen.Options, compiler.Options, bool, error)

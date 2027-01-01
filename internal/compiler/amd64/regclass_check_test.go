package amd64

import (
	"fmt"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"path/filepath"
	"sort"
	"testing"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/testcorpus"
	"github.com/hxkhan/max/internal/wasm"
)

// guessedClasses runs the backend's use-site classification (as analyzeRegisters does)
// and returns, per register, whether its uses looked float and whether they looked int.
func guessedClasses(fn *ir.Func) (isFloat, isInt []bool) {
	n := ir.NumRegs(fn.Code)
	if fn.Out != nil && len(fn.Out.Params) > n {
		n = len(fn.Out.Params)
	}
	isFloat, isInt = make([]bool, n), make([]bool, n)
	if fn.Out != nil {
		for v, t := range fn.Out.Params {
			if ir.ClassOf(t) == ir.RegFloat {
				isFloat[v] = true
			} else {
				isInt[v] = true
			}
		}
	}
	for _, inst := range fn.Code {
		regalloc.MarkFloatVregs(inst, isFloat, isInt)
	}
	return isFloat, isInt
}

// TestRegClassMatchesBackendGuess reports where the backend's use-site guess contradicts
// the class irgen recorded. Every contradiction is listed by instruction kind so the
// cases can be reviewed before the backend switches to the recorded classes.
func TestRegClassMatchesBackendGuess(t *testing.T) {
	type key struct{ recorded, guessed string }
	conflicts := map[key]int{}
	examples := map[key]string{}
	checked := 0
	for _, file := range testcorpus.Files(filepath.Join("..", "..", "..")) {
		bin, err := wasm.DecodeFile(file)
		if err != nil {
			continue
		}
		for _, opts := range []irgen.Options{{}, {DisableInlining: true, DisableSlotReuse: true}} {
			var st ir.State
			st.Init()
			mod, err := irgen.GenerateModule(&st, bin, opts)
			if err != nil {
				continue
			}
			for i := range mod.Funcs {
				fn := &mod.Funcs[i]
				if len(fn.Code) == 0 {
					continue
				}
				checked++
				isFloat, isInt := guessedClasses(fn)
				for v := range isFloat {
					rc := fn.Class(int64(v))
					var k key
					switch {
					case rc == ir.RegInt && isFloat[v]:
						k = key{"int", "float"}
					case rc == ir.RegFloat && isInt[v]:
						k = key{"float", "int"}
					default:
						continue
					}
					conflicts[k]++
					if _, ok := examples[k]; !ok {
						examples[k] = fmt.Sprintf("%s %s r%d", filepath.Base(file), fn.Out.Name, v)
					}
				}
			}
		}
	}
	var keys []key
	for k := range conflicts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].recorded < keys[j].recorded })
	for _, k := range keys {
		t.Errorf("recorded %s but guessed %s: %d registers (e.g. %s)", k.recorded, k.guessed, conflicts[k], examples[k])
	}
	t.Logf("checked %d functions", checked)
}

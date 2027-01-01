package irgen

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/testcorpus"
	"github.com/hxkhan/max/internal/wasm"
)

// checkCompression verifies that compressFuncSlots's renaming of orig (whose instruction
// stream it preserves) never assigns one slot to two values live at the same time: at
// every reachable instruction, the registers live after it, and the one it defines, must
// keep distinct slots, as must the registers live into the entry.
func checkCompression(orig, compressed []ir.Inst) []string {
	rename := map[int64]int64{}
	note := func(a, b ir.Arg) {
		if a.Kind == ir.ArgReg {
			rename[a.Value] = b.Value
		}
	}
	for i := range orig {
		note(orig[i].Dst, compressed[i].Dst)
		for j := range orig[i].Args {
			note(orig[i].Args[j], compressed[i].Args[j])
		}
	}

	cfg := ir.BuildCFG(orig)
	lv := ir.ComputeLiveness(orig, cfg)
	var errs []string
	conflicts := func(where string, regs []int64) {
		owner := map[int64]int64{}
		for _, r := range regs {
			slot := rename[r]
			if o, ok := owner[slot]; ok && o != r {
				errs = append(errs, fmt.Sprintf("%s: r%d and r%d are both live but share slot %d", where, o, r, slot))
				continue
			}
			owner[slot] = r
		}
	}

	var entry []int64
	lv.LiveIn[0].ForEach(func(v int64) { entry = append(entry, v) })
	conflicts("entry", entry)

	reachable := make([]bool, len(cfg.Blocks))
	reachable[0] = true
	for work := []int{0}; len(work) > 0; {
		b := work[len(work)-1]
		work = work[:len(work)-1]
		for _, s := range cfg.Blocks[b].Succs {
			if !reachable[s] {
				reachable[s] = true
				work = append(work, s)
			}
		}
	}
	live := ir.NewRegSet(lv.NumRegs)
	var regs []int64
	for b := range cfg.Blocks {
		if !reachable[b] {
			continue
		}
		lv.WalkBlock(orig, cfg, b, live, func(i int, liveOut ir.RegSet) {
			regs = regs[:0]
			if d := orig[i].Dst; d.Kind == ir.ArgReg {
				regs = append(regs, d.Value)
			}
			liveOut.ForEach(func(v int64) { regs = append(regs, v) })
			conflicts(fmt.Sprintf("after [%d] %s", i, orig[i].Kind), regs)
		})
	}
	return errs
}

func TestSlotCompressionAgreesWithLiveness(t *testing.T) {
	files := testcorpus.Files(filepath.Join("..", ".."))

	checked := 0
	for _, file := range files {
		bin, err := wasm.DecodeFile(file)
		if err != nil {
			continue
		}
		for _, noInline := range []bool{false, true} {
			var st ir.State
			st.Init()
			mod, err := GenerateModule(&st, bin, Options{DisableSlotReuse: true, DisableInlining: noInline})
			if err != nil {
				continue
			}
			var problems []string
			for i := range mod.Funcs {
				fn := &mod.Funcs[i]
				if len(fn.Code) == 0 {
					continue
				}
				c := cloneFunc(fn)
				compressFuncSlots(c)
				for _, e := range checkCompression(fn.Code, c.Code) {
					problems = append(problems, fmt.Sprintf("  %s: %s", fn.Out.Name, e))
				}
				checked++
			}
			if len(problems) > 0 {
				if len(problems) > 15 {
					problems = append(problems[:15], fmt.Sprintf("  ... %d more", len(problems)-15))
				}
				t.Errorf("%s (inlining=%v):\n%s", filepath.Base(file), !noInline, strings.Join(problems, "\n"))
			}
		}
	}
	t.Logf("checked %d functions", checked)
}

// After compression every register an instruction references has a known class: slots
// are only shared between temps of the same class.
func TestCompressedRegistersHaveOneClass(t *testing.T) {
	for _, file := range testcorpus.Files(filepath.Join("..", "..")) {
		bin, err := wasm.DecodeFile(file)
		if err != nil {
			continue
		}
		var st ir.State
		st.Init()
		mod, err := GenerateModule(&st, bin, Options{})
		if err != nil {
			continue
		}
		bad := 0
		for _, fn := range mod.Funcs {
			check := func(a ir.Arg) {
				if a.Kind == ir.ArgReg && fn.Class(a.Value) == ir.RegUnknown {
					if bad++; bad <= 3 {
						t.Errorf("%s %s: r%d has no register class", filepath.Base(file), fn.Out.Name, a.Value)
					}
				}
			}
			for _, inst := range fn.Code {
				check(inst.Dst)
				for _, a := range inst.Args {
					check(a)
				}
			}
		}
	}
}

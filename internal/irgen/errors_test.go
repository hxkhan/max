package irgen

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/testcorpus"
	"github.com/hxkhan/max/internal/wasm"
)

func TestRecoverGenerate(t *testing.T) {
	run := func(fn func()) (err error) {
		defer recoverGenerate(&err)
		fn()
		return nil
	}

	err := run(func() { panic(invalidModule("type mismatch: expected i32, got f64")) })
	var ie *ir.InternalError
	if err == nil || errors.As(err, &ie) || err.Error() != "irgen: type mismatch: expected i32, got f64" {
		t.Errorf("validation failure: got %v, want a plain irgen error", err)
	}

	err = run(func() {
		var s []int
		_ = s[3]
	})
	if !errors.As(err, &ie) {
		t.Fatalf("runtime panic: got %v, want *InternalError", err)
	}
	if !strings.Contains(err.Error(), "internal compiler error") || len(ie.Stack) == 0 {
		t.Errorf("internal error lacks label or stack: %v", err)
	}
}

// Every corpus module, including the spec suite's deliberately malformed and invalid
// ones, must either generate or be rejected as invalid: an *InternalError means irgen
// crashed on it.
func TestCorpusHasNoInternalErrors(t *testing.T) {
	for _, file := range testcorpus.Files(filepath.Join("..", "..")) {
		bin, err := wasm.DecodeFile(file)
		if err != nil {
			continue
		}
		for _, opts := range []Options{{}, {DisableInlining: true, DisableSlotReuse: true}} {
			var st ir.State
			st.Init()
			_, err := GenerateModule(&st, bin, opts)
			var ie *ir.InternalError
			if errors.As(err, &ie) {
				t.Errorf("%s: %v", filepath.Base(file), ie.Value)
			}
		}
	}
}

package rt_test

import (
	"os/exec"
	"strings"
	"testing"
)

// A host that only runs images compiled ahead of time links the runtime and WASI, and so
// must not link the compiler: no package of it may be among their dependencies.
func TestRuntimeDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "github.com/hxkhan/max/rt", "github.com/hxkhan/max/wasi").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	forbidden := []string{"github.com/hxkhan/max/internal/ir", "github.com/hxkhan/max/internal/irgen", "github.com/hxkhan/max/internal/compiler", "github.com/hxkhan/max/internal/asm", "github.com/hxkhan/max/internal/imagebuild"}
	for _, pkg := range strings.Fields(string(out)) {
		for _, f := range forbidden {
			if pkg == f || strings.HasPrefix(pkg, f+"/") {
				t.Errorf("the runtime depends on %s", pkg)
			}
		}
	}
}

package rt

import (
	"encoding/binary"
	"os"
	"testing"

	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/wasm"
)

// Compiled code refers to host functions and signatures by the module's own indices, and
// every such immediate is recorded as a patch that loading fills with the runtime's IDs.
// QuickJS has both kinds; compiling it needs no host module, since the IDs are allocated
// when the image is loaded.
func TestPatchesHoldEngineIDs(t *testing.T) {
	data, err := os.ReadFile("../examples/qjs.wasm")
	if err != nil {
		t.Fatal(err)
	}
	binMod, err := wasm.DecodeModule(data, "qjs")
	if err != nil {
		t.Fatal(err)
	}
	r := New()
	defer r.Close()
	// Intern another signature first, so the runtime's type IDs are not the module's indices.
	r.internType(wasm.FuncType{Params: []wasm.ValType{wasm.ValTypeF64}})
	img := compileImage(t, data, false)
	mod, err := r.loadImage(img)
	if err != nil {
		t.Fatal(err)
	}
	defer mod.Close()

	imported := binMod.ImportedFuncs()
	seen := map[image.PatchKind]int{}
	for _, p := range img.Patches {
		seen[p.Kind]++
		got := binary.LittleEndian.Uint32(mod.code[p.Offset:])
		var want uint32
		switch p.Kind {
		case image.PatchHostFunc:
			imp := imported[p.Index]
			want = uint32(r.getOrAllocHostFuncID(imp.Module, imp.Name))
		case image.PatchFuncType:
			want = r.internType(img.Types[p.Index])
		default:
			t.Fatalf("patch of unknown kind %d", p.Kind)
		}
		if got != want {
			t.Fatalf("patch %+v holds %d, want %d", p, got, want)
		}
	}
	if seen[image.PatchHostFunc] == 0 || seen[image.PatchFuncType] == 0 {
		t.Fatalf("patches by kind = %v, want both kinds", seen)
	}
	t.Logf("patches by kind: %v", seen)
}

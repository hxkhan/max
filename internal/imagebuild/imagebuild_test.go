package imagebuild_test

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"reflect"
	"testing"
	"unsafe"

	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/imagebuild"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/testcorpus"
	"github.com/hxkhan/max/internal/wasm"
)

// Each patch kind resolves to a number of its own, so that a patch written with the
// wrong kind or index shows.
func resolve(_ *ir.Module, kind ir.PatchKind, index uint32) (uint32, error) {
	return uint32(kind)<<24 | index, nil
}

// For every module of the corpus, the image describes the decoded module, and its code
// with the fixups and patches applied is exactly the code that was placed and runs.
func TestImagesMatchCompiledModules(t *testing.T) {
	built, fixups, patches := 0, 0, 0
	for _, path := range testcorpus.Files(filepath.Join("..", "..")) {
		mod, err := wasm.DecodeFile(path)
		if err != nil {
			continue
		}
		var st ir.State
		st.Init()
		irMod, err := irgen.GenerateModule(&st, mod, irgen.Options{})
		if err != nil {
			continue
		}
		comp := compiler.New(hostBackend(t))
		comp.Options.KeepLayout = true
		if err := comp.Compile(compiler.Context{State: &st, Resolve: resolve}, []*ir.Module{irMod}); err != nil {
			continue
		}
		img, err := imagebuild.Build(mod, irMod, false)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		checkImage(t, filepath.Base(path), mod, irMod, img)
		checkRoundTrip(t, filepath.Base(path), img)
		fixups += len(img.Fixups)
		patches += len(img.Patches)
		if len(irMod.Out.CodeMemory) > 0 {
			_ = platform.FreeCode(irMod.Out.CodeMemory)
		}
		built++
	}
	// Only amd64 code has fixups: its jump tables hold addresses.
	if built < 5 || (fixups == 0) == (asm.Host() == asm.AMD64) || patches == 0 {
		t.Fatalf("checked only %d images, %d fixups and %d patches", built, fixups, patches)
	}
	t.Logf("checked %d images, %d fixups and %d patches", built, fixups, patches)
}

func checkImage(t *testing.T, name string, mod *wasm.Module, irMod *ir.Module, img *image.Module) {
	t.Helper()
	for _, c := range []struct {
		field     string
		got, want any
	}{
		{"Types", img.Types, mod.Types},
		{"Imports", img.Imports, mod.Imports},
		{"Exports", img.Exports, mod.Exports},
		{"Memories", img.Memories, mod.Memories},
		{"Globals", img.Globals, mod.Globals},
		{"Tables", img.Tables, mod.Tables},
		{"Data", img.Data, mod.DataSegments},
		{"Elements", img.Elements, mod.ElementSegments},
		{"Start", img.Start, mod.StartFunc},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Fatalf("%s: image %s differs from the module's", name, c.field)
		}
	}

	out := irMod.Out
	numImported := mod.NumImportedFuncs()
	if len(img.Funcs) != len(out.Funcs) {
		t.Fatalf("%s: %d functions in the image, %d compiled", name, len(img.Funcs), len(out.Funcs))
	}
	arena := out.CodeMemory
	if len(img.Code) == 0 {
		if len(arena) != 0 {
			t.Fatalf("%s: placed %d bytes of code for an image without code", name, len(arena))
		}
		return
	}
	base := uintptr(unsafe.Pointer(&arena[0]))
	for i, f := range img.Funcs {
		cf := &out.Funcs[i]
		var sig wasm.FuncType
		if i < numImported {
			sig = mod.Types[mod.ImportedFuncs()[i].Desc.TypeIndex]
		} else {
			sig = mod.Types[mod.Functions[i-numImported]]
		}
		if f.Name != cf.Name || !sig.Equals(img.Types[f.Type]) || f.FrameSlots != cf.FrameSlots || f.BackendSlots != cf.BackendSlots {
			t.Fatalf("%s: function %d is %+v in the image, compiled as %s %v frame %d+%d", name, i, f, cf.Name, sig, cf.FrameSlots, cf.BackendSlots)
		}
		if int(f.Size) != len(cf.Code) || (f.Size > 0 && uintptr(unsafe.Pointer(&cf.Code[0])) != base+uintptr(f.Offset)) {
			t.Fatalf("%s: function %d's code is at %d (+%d) in the image but elsewhere in the arena", name, i, f.Offset, f.Size)
		}
	}

	// Undo placement in a copy of the arena: it must give back the image's code.
	placed := bytes.Clone(arena[:len(img.Code)])
	for _, fx := range img.Fixups {
		if got := binary.LittleEndian.Uint64(placed[fx.Offset:]); got != uint64(base+uintptr(fx.Target)) {
			t.Fatalf("%s: fixup %+v holds %#x, not the target's address", name, fx, got)
		}
		copy(placed[fx.Offset:fx.Offset+8], img.Code[fx.Offset:fx.Offset+8])
	}
	for _, p := range img.Patches {
		want, _ := resolve(irMod, p.Kind, p.Index)
		if got := binary.LittleEndian.Uint32(placed[p.Offset:]); got != want {
			t.Fatalf("%s: patch %+v holds %#x, want %#x", name, p, got, want)
		}
		if got := binary.LittleEndian.Uint32(img.Code[p.Offset:]); got != p.Index {
			t.Fatalf("%s: patch %+v holds %#x in the image, not its index", name, p, got)
		}
		copy(placed[p.Offset:p.Offset+4], img.Code[p.Offset:p.Offset+4])
	}
	if !bytes.Equal(placed, img.Code) {
		t.Fatalf("%s: the placed code differs from the image's beyond its fixups and patches", name)
	}
}

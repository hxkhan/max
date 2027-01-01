package imagebuild_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/compiler"
	_ "github.com/hxkhan/max/internal/compiler/amd64"
	_ "github.com/hxkhan/max/internal/compiler/arm64"
	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/imagebuild"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/irgen"
	"github.com/hxkhan/max/internal/wasm"
)

// checkRoundTrip checks that img decodes from its encoding as it was.
func checkRoundTrip(t *testing.T, name string, img *image.Module) {
	t.Helper()
	enc := image.Encode(img)
	dec, err := image.Decode(enc)
	if err != nil {
		t.Fatalf("%s: decode: %v", name, err)
	}
	if got, want := normalize(reflect.ValueOf(*dec)), normalize(reflect.ValueOf(*img)); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: the decoded image differs from the encoded one", name)
	}
	if !bytes.Equal(image.Encode(dec), enc) {
		t.Fatalf("%s: encoding the decoded image gives different bytes", name)
	}
}

// normalize returns a copy of v with empty slices made nil, which the encoding does not
// tell apart.
func normalize(v reflect.Value) any {
	var walk func(v reflect.Value) reflect.Value
	walk = func(v reflect.Value) reflect.Value {
		switch v.Kind() {
		case reflect.Slice:
			if v.Len() == 0 {
				return reflect.Zero(v.Type())
			}
			out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			for i := 0; i < v.Len(); i++ {
				out.Index(i).Set(walk(v.Index(i)))
			}
			return out
		case reflect.Struct:
			out := reflect.New(v.Type()).Elem()
			for i := 0; i < v.NumField(); i++ {
				out.Field(i).Set(walk(v.Field(i)))
			}
			return out
		}
		return v
	}
	return walk(v).Interface()
}

// compileQJS compiles QuickJS to an image with GOMAXPROCS set to procs.
func compileQJS(t *testing.T, procs int, guardPages bool) *image.Module {
	t.Helper()
	data, err := os.ReadFile("../../examples/qjs.wasm")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := wasm.DecodeModule(data, "qjs")
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
	var st ir.State
	st.Init()
	img, err := imagebuild.Compile(&st, compiler.New(hostBackend(t)), mod, irgen.Options{}, compiler.Options{}, guardPages)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// The same module and options give the same bytes, however many workers compile it.
func TestEncodingDeterministic(t *testing.T) {
	a := image.Encode(compileQJS(t, 1, true))
	b := image.Encode(compileQJS(t, runtime.NumCPU(), true))
	if !bytes.Equal(a, b) {
		t.Fatalf("QuickJS's image differs between GOMAXPROCS 1 and %d (%d and %d bytes)", runtime.NumCPU(), len(a), len(b))
	}
	if c := image.Encode(compileQJS(t, runtime.NumCPU(), false)); bytes.Equal(a, c) {
		t.Fatal("the images with and without guard pages are the same")
	}
}

// smallImage returns the encoded image of a small corpus module with imports, a memory,
// a table, data and code.
func smallImage(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile("../../testdata/reset_state.wasm")
	if err != nil {
		t.Fatal(err)
	}
	mod, err := wasm.DecodeModule(data, "small")
	if err != nil {
		t.Fatal(err)
	}
	var st ir.State
	st.Init()
	img, err := imagebuild.Compile(&st, compiler.New(hostBackend(t)), mod, irgen.Options{}, compiler.Options{}, false)
	if err != nil {
		t.Fatal(err)
	}
	return image.Encode(img)
}

// reseal recomputes the checksum of an image whose bytes a test changed.
func reseal(b []byte) []byte {
	tab := crc32.MakeTable(crc32.Castagnoli)
	binary.LittleEndian.PutUint32(b[28:], crc32.Update(crc32.Checksum(b[:28], tab), tab, b[32:]))
	return b
}

// A truncated or corrupt image is an error, never a crash or a module.
func TestDecodeRejectsCorruptImages(t *testing.T) {
	enc := smallImage(t)
	if _, err := image.Decode(enc); err != nil {
		t.Fatal(err)
	}
	for n := range len(enc) {
		if _, err := image.Decode(enc[:n]); err == nil {
			t.Fatalf("decoded the image truncated to %d of %d bytes", n, len(enc))
		}
	}
	for i := range enc {
		b := bytes.Clone(enc)
		b[i] ^= 0x41
		if _, err := image.Decode(b); err == nil {
			t.Fatalf("decoded the image with byte %d changed", i)
		}
	}
	// With the checksum made to match, a changed payload byte must still not crash the
	// decoder; it may decode to another valid image.
	for i := 40; i < len(enc); i++ {
		for _, x := range []byte{0x01, 0x80, 0xff} {
			b := bytes.Clone(enc)
			b[i] ^= x
			_, _ = image.Decode(reseal(b))
		}
	}
}

// Images Max cannot run here are rejected with an error that says why.
func TestDecodeRejectsForeignImages(t *testing.T) {
	enc := smallImage(t)
	for _, c := range []struct {
		name   string
		change func(b []byte)
		want   string
	}{
		{"not an image", func(b []byte) { b[0] = 'X' }, "not a Max module image"},
		{"newer format", func(b []byte) { binary.LittleEndian.PutUint32(b[8:], image.Version+1) }, "format version"},
		{"other architecture", func(b []byte) { b[12] ^= 3 }, "architecture"},
		{"other Max", func(b []byte) { b[16] ^= 1 }, "different build of Max"},
		{"unknown flags", func(b []byte) { b[13] |= 0x80 }, "unknown flags"},
	} {
		b := bytes.Clone(enc)
		c.change(b)
		if _, err := image.Decode(reseal(b)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one about %q", c.name, err, c.want)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte("MAXIMAGE"))
	f.Add(smallImage(f))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) >= 40 {
			data = reseal(data)
		}
		_, _ = image.Decode(data)
	})
}

// hostBackend returns the backend for the machine the tests run on, whose images Decode
// accepts.
func hostBackend(t testing.TB) compiler.Backend {
	t.Helper()
	b, err := compiler.NewBackend(asm.Host())
	if err != nil {
		t.Skip(err)
	}
	return b
}

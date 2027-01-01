package rt

import "testing"

// Instance.Close releases the memories the instance made, once every instance that
// imported them is closed too, and never one the host made.

var (
	// (module (memory (export "mem") 1))
	memExporter = []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
		5, 3, 1, 0, 1, // memory section: one memory, min 1
		7, 7, 1, 3, 'm', 'e', 'm', 2, 0, // export section: "mem", a memory, index 0
	}
	// (module (import "a" "mem" (memory 1)))
	memImporter = []byte{0, 0x61, 0x73, 0x6d, 1, 0, 0, 0,
		2, 10, 1, 1, 'a', 3, 'm', 'e', 'm', 2, 0, 1, // import section: "a"."mem", a memory, min 1
	}
)

func TestCloseReleasesMemory(t *testing.T) {
	for _, guardPages := range []bool{false, true} {
		if guardPages && !GuardPagesAvailable() {
			continue
		}
		r := New()
		t.Cleanup(func() { r.Close() })
		a, err := compile(t, r, memExporter, guardPages).Instantiate()
		if err != nil {
			t.Fatal(err)
		}
		mem := a.Memory()
		if mem.DataSize() == 0 {
			t.Fatal("no memory")
		}
		a.Close()
		if mem.DataSize() != 0 {
			t.Errorf("guard pages %v: the memory still has %d bytes after Close", guardPages, mem.DataSize())
		}
	}
}

func TestSharedMemoryReleasedByLastInstance(t *testing.T) {
	r := New()
	t.Cleanup(func() { r.Close() })
	a, err := compile(t, r, memExporter, false).Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	r.RegisterInstance("a", a)
	b, err := compile(t, r, memImporter, false).Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	mem := a.Memory()
	if b.Memory() != mem {
		t.Fatal("the importer has another memory")
	}
	a.Close()
	if mem.DataSize() == 0 {
		t.Fatal("the memory was released while an importer held it")
	}
	b.Close()
	if mem.DataSize() != 0 {
		t.Error("the memory was not released by the last instance's Close")
	}
}

func TestHostMemoryNotReleasedByClose(t *testing.T) {
	r := New()
	t.Cleanup(func() { r.Close() })
	host := NewMemory(1, 0)
	r.NewHostModule("a").ExportMemory("mem", host)
	b, err := compile(t, r, memImporter, false).Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	if b.Memory() != host {
		t.Fatal("the importer has another memory")
	}
	b.Close()
	if host.DataSize() == 0 {
		t.Error("the host's memory was released by the instance's Close")
	}
}

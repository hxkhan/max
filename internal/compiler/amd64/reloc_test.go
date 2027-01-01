package amd64

import (
	"encoding/binary"
	"testing"
	"unsafe"
)

// A PC-relative relocation patches a jmp rel32 displacement, counted from the end of
// its 4-byte field; one that does not fit in 32 bits is refused.
func TestApplyRelocationPCRel(t *testing.T) {
	code := make([]byte, 16)
	base := uintptr(unsafe.Pointer(&code[0]))
	b := NewBackend()

	rel := Relocation{TargetOffset: 3, PCRel: true}
	if err := b.ApplyRelocation(code, rel, base+100); err != nil {
		t.Fatal(err)
	}
	if got, want := int32(binary.LittleEndian.Uint32(code[3:])), int32(100-(3+4)); got != want {
		t.Fatalf("displacement %d, want %d", got, want)
	}
	if err := b.ApplyRelocation(code, rel, base-200); err != nil {
		t.Fatal(err)
	}
	if got, want := int32(binary.LittleEndian.Uint32(code[3:])), int32(-200-(3+4)); got != want {
		t.Fatalf("backward displacement %d, want %d", got, want)
	}
	if err := b.ApplyRelocation(code, rel, base+1<<33); err == nil {
		t.Fatal("expected an error for a displacement beyond 32 bits")
	}
	if err := b.ApplyRelocation(code, Relocation{TargetOffset: 13, PCRel: true}, base); err == nil {
		t.Fatal("expected an error for a field past the end of the code")
	}
}

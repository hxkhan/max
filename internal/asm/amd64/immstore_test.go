package amd64

import (
	"fmt"
	"testing"
)

// The immediate store forms, against hand-assembled encodings.
func TestStoreConst(t *testing.T) {
	asm := NewAssembler()
	at := func(disp int32) Mem { return Mem{Base: RBX, Disp: disp} }
	indexed := func(index uint8, disp int32) Mem {
		return Mem{Base: RBX, Index: index, Indexed: true, Disp: disp}
	}
	asm.StoreConst(Mem8U, 1, at(8))                // c6 43 08 01
	asm.StoreConst(Mem8U, 0x2a, indexed(RAX, 0))   // c6 04 03 2a
	asm.StoreConst(Mem8U, -1, indexed(R9, 8))      // 42 c6 44 0b 08 ff
	asm.StoreConst(Mem32, 0x10, indexed(RAX, 8))   // c7 44 03 08 10 00 00 00
	asm.StoreConst(Mem64, -2, indexed(R10, 0x100)) // 4a c7 84 13 00 01 00 00 fe ff ff ff
	asm.StoreConst(Mem16U, 0x1234, at(8))          // 66 c7 43 08 34 12
	asm.StoreConst(Mem16U, -1, indexed(RAX, 0))    // 66 c7 04 03 ff ff
	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "c6430801" + "c604032a" + "42c6440b08ff" + "c744030810000000" + "4ac7841300010000feffffff" +
		"66c743083412" + "66c70403ffff"
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

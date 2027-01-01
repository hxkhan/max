package amd64

import (
	"fmt"
	"testing"
)

// The immediate store forms, against hand-assembled encodings.
func TestImmediateStores(t *testing.T) {
	asm := NewAssembler()
	asm.MovbConst8Mem(1, RBX, 8)                     // c6 43 08 01
	asm.MovbConst8MemindexDisp(0x2a, RBX, RAX, 0)    // c6 04 03 2a
	asm.MovbConst8MemindexDisp(-1, RBX, R9, 8)       // 42 c6 44 0b 08 ff
	asm.MovlConst32MemindexDisp(0x10, RBX, RAX, 8)   // c7 44 03 08 10 00 00 00
	asm.MovqConst32MemindexDisp(-2, RBX, R10, 0x100) // 4a c7 84 13 00 01 00 00 fe ff ff ff
	asm.MovwConst16Mem(0x1234, RBX, 8)               // 66 c7 43 08 34 12
	asm.MovwConst16MemindexDisp(-1, RBX, RAX, 0)     // 66 c7 04 03 ff ff
	got := fmt.Sprintf("%x", linkToBytes(asm))
	want := "c6430801" + "c604032a" + "42c6440b08ff" + "c744030810000000" + "4ac7841300010000feffffff" +
		"66c743083412" + "66c70403ffff"
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

package ir

import "fmt"

// SymbolID is a compact and globally unique symbol identifier.
//
// SymbolID layout:
//   - high 32 bits: module index (within State)
//   - low  32 bits: func index (within module)
type SymbolID uint64

// NewSymbolID constructs a symbol ID from module and func indices.
func NewSymbolID(mod, fn uint32) SymbolID {
	return SymbolID((uint64(mod) << 32) | uint64(fn))
}

// Module returns the module index encoded in the SymbolID.
func (id SymbolID) Module() uint32 { return uint32(id >> 32) }

// Func returns the function index encoded in the SymbolID.
func (id SymbolID) Func() uint32 { return uint32(id) }

// String returns a human-readable representation: "m<mod>:f<func>".
func (id SymbolID) String() string {
	return fmt.Sprintf("m%d:f%d", id.Module(), id.Func())
}

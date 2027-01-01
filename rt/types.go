package rt

import (
	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/vm"
	"github.com/hxkhan/max/internal/wasm"
)

// ValType represents a WebAssembly value type (i32, i64, f32, f64, v128).
type ValType = wasm.ValType

const (
	ValTypeI32  = wasm.ValTypeI32
	ValTypeI64  = wasm.ValTypeI64
	ValTypeF32  = wasm.ValTypeF32
	ValTypeF64  = wasm.ValTypeF64
	ValTypeV128 = wasm.ValTypeV128
	// The reference types: 64-bit values in which zero is the null reference. A
	// funcref names a function and means something only to Max; an externref is any
	// other value the host chooses.
	ValTypeFuncRef   = wasm.ValTypeFuncRef
	ValTypeExternRef = wasm.ValTypeExternRef
)

// ExternalKind represents WebAssembly external entity kinds (imports and exports).
type ExternalKind = abi.ExternalKind

const (
	ExternalKindFunc   = abi.ExternalKindFunc
	ExternalKindTable  = abi.ExternalKindTable
	ExternalKindMemory = abi.ExternalKindMemory
	ExternalKindGlobal = abi.ExternalKindGlobal
)

// FuncType represents a WebAssembly function signature.
type FuncType = wasm.FuncType

// TableEntry is an entry of a function table: a function of an instance (see
// Func.TableEntry), or, as the zero TableEntry, none.
type TableEntry struct {
	e       vm.TableEntry
	runtime *Runtime
}

// TrapCode represents a WebAssembly execution trap condition.
type TrapCode = abi.TrapCode

const (
	TrapCodeUnreachable                   = abi.TrapCodeUnreachable
	TrapCodeIntegerDivisionByZero         = abi.TrapCodeIntegerDivisionByZero
	TrapCodeIntegerOverflow               = abi.TrapCodeIntegerOverflow
	TrapCodeMemoryOutOfBounds             = abi.TrapCodeMemoryOutOfBounds
	TrapCodeTableOutOfBounds              = abi.TrapCodeTableOutOfBounds
	TrapCodeIndirectCallSignatureMismatch = abi.TrapCodeIndirectCallSignatureMismatch
	TrapCodeStackOverflow                 = abi.TrapCodeStackOverflow
	TrapCodeInvalidConversionToInteger    = abi.TrapCodeInvalidConversionToInteger
	TrapCodeInterrupted                   = abi.TrapCodeInterrupted // Instance.Interrupt stopped the call
)

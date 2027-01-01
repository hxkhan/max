package max

import (
	"sync"

	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/rt"
)

var (
	defaultEngineMu sync.Mutex
	defaultEngine   *Engine
)

// DefaultEngine returns the shared default Engine instance, which the package-level
// Compile and Instantiate functions use. It panics where NewEngine fails, as it does on
// a platform that cannot run compiled code (see ErrUnsupportedPlatform); the
// package-level functions return that error instead.
func DefaultEngine() *Engine {
	eng, err := defaultEngineOrErr()
	if err != nil {
		panic("max: failed to initialize default engine: " + err.Error())
	}
	return eng
}

func defaultEngineOrErr() (*Engine, error) {
	defaultEngineMu.Lock()
	defer defaultEngineMu.Unlock()
	if defaultEngine == nil {
		eng, err := NewEngine()
		if err != nil {
			return nil, err
		}
		defaultEngine = eng
	}
	return defaultEngine, nil
}

// Compile compiles raw WASM binary bytes using the DefaultEngine.
func Compile(data []byte) (*Module, error) {
	eng, err := defaultEngineOrErr()
	if err != nil {
		return nil, err
	}
	return eng.Compile(data)
}

// CompileNamed compiles raw WASM binary bytes with an assigned module name using the DefaultEngine.
func CompileNamed(data []byte, name string) (*Module, error) {
	eng, err := defaultEngineOrErr()
	if err != nil {
		return nil, err
	}
	return eng.CompileNamed(data, name)
}

// CompileFile reads and compiles a WASM file using the DefaultEngine.
func CompileFile(filename string) (*Module, error) {
	eng, err := defaultEngineOrErr()
	if err != nil {
		return nil, err
	}
	return eng.CompileFile(filename)
}

// Instantiate compiles and instantiates raw WASM binary bytes using the DefaultEngine.
func Instantiate(data []byte) (*Instance, error) {
	eng, err := defaultEngineOrErr()
	if err != nil {
		return nil, err
	}
	return eng.Instantiate(data)
}

// InstantiateNamed compiles and instantiates raw WASM binary bytes with an assigned module name using the DefaultEngine.
func InstantiateNamed(data []byte, name string) (*Instance, error) {
	eng, err := defaultEngineOrErr()
	if err != nil {
		return nil, err
	}
	return eng.InstantiateNamed(data, name)
}

// InstantiateFile reads, compiles, and instantiates a WASM file using the DefaultEngine.
func InstantiateFile(filename string) (*Instance, error) {
	eng, err := defaultEngineOrErr()
	if err != nil {
		return nil, err
	}
	return eng.InstantiateFile(filename)
}

// ValType represents a WebAssembly value type (i32, i64, f32, f64, v128).
type ValType = rt.ValType

const (
	ValTypeI32  = rt.ValTypeI32
	ValTypeI64  = rt.ValTypeI64
	ValTypeF32  = rt.ValTypeF32
	ValTypeF64  = rt.ValTypeF64
	ValTypeV128 = rt.ValTypeV128
	// The reference types: 64-bit values in which zero is the null reference.
	ValTypeFuncRef   = rt.ValTypeFuncRef
	ValTypeExternRef = rt.ValTypeExternRef
)

// ExternalKind represents WebAssembly external entity kinds (imports and exports).
type ExternalKind = rt.ExternalKind

const (
	ExternalKindFunc   = rt.ExternalKindFunc
	ExternalKindTable  = rt.ExternalKindTable
	ExternalKindMemory = rt.ExternalKindMemory
	ExternalKindGlobal = rt.ExternalKindGlobal
)

// FuncType represents a WebAssembly function signature.
type FuncType = rt.FuncType

// TableEntry represents a single entry in a WebAssembly function table.
type TableEntry = rt.TableEntry

// TrapCode represents a WebAssembly execution trap condition.
type TrapCode = rt.TrapCode

const (
	TrapCodeUnreachable                   = rt.TrapCodeUnreachable
	TrapCodeIntegerDivisionByZero         = rt.TrapCodeIntegerDivisionByZero
	TrapCodeIntegerOverflow               = rt.TrapCodeIntegerOverflow
	TrapCodeMemoryOutOfBounds             = rt.TrapCodeMemoryOutOfBounds
	TrapCodeTableOutOfBounds              = rt.TrapCodeTableOutOfBounds
	TrapCodeIndirectCallSignatureMismatch = rt.TrapCodeIndirectCallSignatureMismatch
	TrapCodeStackOverflow                 = rt.TrapCodeStackOverflow
	TrapCodeInvalidConversionToInteger    = rt.TrapCodeInvalidConversionToInteger
	TrapCodeInterrupted                   = rt.TrapCodeInterrupted
)

// The runtime's types, which package rt defines; see there.
type (
	Module         = rt.Module
	Instance       = rt.Instance
	InstanceConfig = rt.InstanceConfig
	InstancePool   = rt.InstancePool
	Func           = rt.Func
	Memory         = rt.Memory
	Caller         = rt.Caller
	HostModule     = rt.HostModule
	HostFunc       = rt.HostFunc
	HostFuncN      = rt.HostFuncN
	HostGlobalDesc = rt.HostGlobalDesc
	HostTableDesc  = rt.HostTableDesc
	TrapError      = rt.TrapError
	StackFrame     = rt.StackFrame
	GlobalType     = rt.GlobalType
	MemoryType     = rt.MemoryType
	TableType      = rt.TableType
	ImportDesc     = rt.ImportDesc
	ExportDesc     = rt.ExportDesc
)

// ErrOutOfBounds is returned when a memory read or write exceeds linear memory bounds.
var ErrOutOfBounds = rt.ErrOutOfBounds

// ErrUnsupportedPlatform is wrapped by the errors NewEngine and Compile return where
// this process cannot run compiled code: on any CPU but amd64 and arm64 (the latter under
// Linux, macOS or Windows), and on operating systems where Max cannot allocate executable
// memory (see rt.ErrUnsupportedPlatform).
var ErrUnsupportedPlatform = rt.ErrUnsupportedPlatform

// NewMemory allocates a new linear memory with initial min pages and optional max pages.
// Where guard pages are available it has guard regions, so modules compiled with guard
// pages can import it.
func NewMemory(min, max uint32) *Memory { return rt.NewMemory(min, max) }

// Arch identifies a CPU target architecture.
type Arch = asm.Arch

const (
	ArchUnknown = asm.ArchUnknown
	ArchAMD64   = asm.ArchAMD64
	ArchARM64   = asm.ArchARM64
)

// HostArch returns the host CPU architecture.
func HostArch() Arch {
	return asm.Host()
}

// ArchFromString parses an architecture name string ("x86_64", "amd64", "arm64", "aarch64").
func ArchFromString(s string) (Arch, error) {
	return asm.FromString(s)
}

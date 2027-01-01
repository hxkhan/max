package compiler

import (
	"fmt"
	"sync"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/asm"
	"github.com/hxkhan/max/internal/ir"
)

var (
	backendMu       sync.RWMutex
	backendRegistry = make(map[asm.Arch]func() Backend)
)

// RegisterBackend registers a factory constructor for a target architecture backend.
func RegisterBackend(arch asm.Arch, factory func() Backend) {
	backendMu.Lock()
	defer backendMu.Unlock()
	backendRegistry[arch] = factory
}

// NewBackend creates a new Backend for the specified architecture.
func NewBackend(arch asm.Arch) (Backend, error) {
	backendMu.RLock()
	factory, ok := backendRegistry[arch]
	backendMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unsupported target arch: %s", arch)
	}
	return factory(), nil
}

// Context encapsulates shared runtime state.
type Context struct {
	State *ir.State

	// Resolve returns the runtime's number for module m's index of kind (see ir.Patch).
	// Without it, patched immediates keep the module's own index, which suits a listing
	// but not code that runs alongside other modules.
	Resolve func(m *ir.Module, kind ir.PatchKind, index uint32) (uint32, error)
}

// CompileContext encapsulates all contextual information needed to lower a single IR function.
type CompileContext struct {
	Context
	Module   *ir.Module
	ModuleID uint64
	FuncID   uint64
	Options  Options
	// EntryPoll asks for a preemption poll at the function's entry: a call can reach it
	// again (see mayRecurse).
	EntryPoll bool
}

// Relocation represents an external cross-function call fixup.
type Relocation struct {
	SourceID     ir.SymbolID
	TargetID     ir.SymbolID
	TargetOffset int
	// PCRel marks a 32-bit displacement relative to the end of the field (a direct
	// jump) rather than a 64-bit absolute address.
	PCRel bool
}

// InternalFixup represents a target address patch within a function's code
// that is resolved when the function is placed into an executable memory arena.
type InternalFixup struct {
	Offset       int // Byte offset within function code to write the 64-bit address
	TargetOffset int // Byte offset within function code of the destination target
}

// CompiledFunc contains the emitted machine code and metadata for a compiled function.
type CompiledFunc struct {
	Code           []byte
	Relocs         []Relocation
	InternalFixups []InternalFixup
	DisasmInfo     *ir.DisasmInfo
	// BackendSlots is the number of slots the code uses beyond the IR's frame (see
	// ir.CompiledFunc.BackendSlots).
	BackendSlots int
	// Patches are the immediates the driver writes the runtime's IDs into.
	Patches []ir.Patch
	// Features are the instruction set extensions the code uses.
	Features abi.CPUFeatures
}

// Forker is implemented by backends that can compile functions concurrently. Fork
// returns a new backend with no shared mutable state, for use by another goroutine.
type Forker interface {
	Fork() Backend
}

// Backend defines the architecture-neutral interface implemented by target code generators (e.g. AMD64, ARM64).
type Backend interface {
	// Arch returns the target ISA identifier.
	Arch() asm.Arch

	// CompileFunc lowers an IR function into machine code.
	CompileFunc(fn *ir.Func, fctx CompileContext) (CompiledFunc, error)

	// ApplyRelocation patches an external call or symbol reference in code with targetAddr.
	ApplyRelocation(code []byte, rel Relocation, targetAddr uintptr) error
}

// LocalCallPatcher is implemented by a backend whose call to a function of the same
// module is not x86's: a 32-bit displacement from the end of its field. PatchLocalCall
// sets the call at code[field:] to reach the function at code[target:].
type LocalCallPatcher interface {
	PatchLocalCall(code []byte, field, target int32) error
}

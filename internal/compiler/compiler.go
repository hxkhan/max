package compiler

import (
	"encoding/binary"
	"fmt"
	"github.com/hxkhan/max/internal/image"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/platform"
)

// Compiler coordinates IR function compilation and module-level symbol resolution.
type Compiler struct {
	backend Backend
	ctx     Context
	Options Options

	moduleID uint64
	relocs   []Relocation

	// workers are the forked backends that compile functions concurrently (see
	// compileFuncs), kept across compilations so their buffers are reused.
	workers []Backend
}

// New constructs a Compiler with default options for the specified ISA backend.
func New(backend Backend) *Compiler {
	return NewWithOptions(backend, Options{})
}

// NewWithOptions constructs a Compiler with custom options for the specified ISA backend.
func NewWithOptions(backend Backend, opts Options) *Compiler {
	return &Compiler{
		backend: backend,
		relocs:  make([]Relocation, 0, 64),
		Options: opts,
	}
}

type compiledFuncEntry struct {
	fn       *ir.Func
	index    int // the function's index in the module
	compiled CompiledFunc
}

// Compile compiles all functions across the given IR modules and resolves cross-module calls.
func (cl *Compiler) Compile(ctx Context, modules []*ir.Module) error {
	cl.ctx = ctx
	cl.relocs = cl.relocs[:0]
	for _, m := range modules {
		cl.moduleID = uint64(m.Out.ID)
		if err := cl.compileModule(m); err != nil {
			return fmt.Errorf("module %s: %w", m.Out.Name, err)
		}
	}
	if err := cl.link(); err != nil {
		return err
	}
	for _, m := range modules {
		if m.Out != nil && len(m.Out.CodeMemory) > 0 {
			if err := platform.MakeExecutable(m.Out.CodeMemory); err != nil {
				return fmt.Errorf("protect code memory: %w", err)
			}
		}
	}
	return nil
}

// compileModule compiles m's functions, lays them out (see layout) and places the
// layout in code memory.
func (cl *Compiler) compileModule(m *ir.Module) error {
	if cl.backend == nil {
		return fmt.Errorf("compiler: no target backend configured")
	}
	results, err := cl.compileFuncs(m)
	if err != nil {
		return err
	}
	entries, layout, err := cl.layout(m, results)
	if err != nil {
		return err
	}
	if layout == nil { // no code to place
		if (cl.Options.KeepLayout || cl.Options.LayoutOnly) && m.Out != nil {
			m.Out.Layout = &ir.Layout{FuncOffsets: make([]int32, len(m.Funcs)), FuncSizes: make([]int32, len(m.Funcs)), Arch: cl.backend.Arch().String()}
			for i := range m.Out.Layout.FuncOffsets {
				m.Out.Layout.FuncOffsets[i] = -1
			}
		}
		return nil
	}

	for _, e := range entries {
		if e.fn.Out != nil {
			e.fn.Out.DisasmInfo = e.compiled.DisasmInfo
			e.fn.Out.BackendSlots = e.compiled.BackendSlots
			e.fn.Out.Patches = e.compiled.Patches
		}
	}
	if cl.Options.LayoutOnly {
		if layout.ExternalCalls > 0 {
			return fmt.Errorf("compiler: %d calls into other modules, which a layout cannot hold", layout.ExternalCalls)
		}
		if m.Out != nil {
			m.Out.Layout = layout
		}
		return nil
	}
	arena, err := image.Place(layout.Code, layout.Fixups, layout.Patches, func(kind ir.PatchKind, index uint32) (uint32, error) {
		if cl.ctx.Resolve == nil {
			return index, nil
		}
		return cl.ctx.Resolve(m, kind, index)
	})
	if err != nil {
		return err
	}
	if m.Out != nil {
		m.Out.CodeMemory = arena
		if cl.Options.KeepLayout {
			m.Out.Layout = layout
		}
	}
	for _, e := range entries {
		if e.fn.Out == nil {
			continue
		}
		off := layout.FuncOffsets[e.index]
		e.fn.Out.Code = arena[off : off+layout.FuncSizes[e.index]]
	}
	return nil
}

// layout lays out the compiled functions of m in one buffer, each on a funcAlign
// boundary, in function order: it resolves the calls between them as relative
// displacements and records, relative to the buffer, the jump table entries and patched
// immediates that placement fills in. Calls into other modules are kept for link. It
// returns a nil layout for a module without code.
func (cl *Compiler) layout(m *ir.Module, results []CompiledFunc) ([]compiledFuncEntry, *ir.Layout, error) {
	offsets := make([]int32, len(m.Funcs))
	sizes := make([]int32, len(m.Funcs))
	entries := make([]compiledFuncEntry, 0, len(m.Funcs))
	size := 0
	for j := range m.Funcs {
		offsets[j] = -1
		if len(results[j].Code) == 0 {
			continue
		}
		size = (size + funcAlign - 1) &^ (funcAlign - 1)
		offsets[j] = int32(size)
		sizes[j] = int32(len(results[j].Code))
		size += len(results[j].Code)
		entries = append(entries, compiledFuncEntry{fn: &m.Funcs[j], index: j, compiled: results[j]})
	}
	if size == 0 {
		return nil, nil, nil
	}

	l := &ir.Layout{Code: make([]byte, size), FuncOffsets: offsets, FuncSizes: sizes, Arch: cl.backend.Arch().String()}
	patcher, _ := cl.backend.(LocalCallPatcher)
	for _, e := range entries {
		off := offsets[e.index]
		copy(l.Code[off:], e.compiled.Code)
		l.Features |= e.compiled.Features
		for _, f := range e.compiled.InternalFixups {
			l.Fixups = append(l.Fixups, image.Fixup{Offset: off + int32(f.Offset), Target: off + int32(f.TargetOffset)})
		}
		for _, p := range e.compiled.Patches {
			p.Offset += off
			l.Patches = append(l.Patches, p)
		}
		for _, rel := range e.compiled.Relocs {
			if !rel.PCRel || m.Out == nil || rel.SourceID.Module() != m.Out.ID {
				l.ExternalCalls++
				cl.relocs = append(cl.relocs, rel)
				continue
			}
			// A call within the module: a displacement relative to the end of the field.
			target := offsets[rel.SourceID.Func()]
			if target < 0 {
				return nil, nil, fmt.Errorf("compiler: call to function %d, which has no code", rel.SourceID.Func())
			}
			field := off + int32(rel.TargetOffset)
			if patcher != nil {
				if err := patcher.PatchLocalCall(l.Code, field, target); err != nil {
					return nil, nil, err
				}
				continue
			}
			binary.LittleEndian.PutUint32(l.Code[field:], uint32(target-(field+4)))
		}
	}
	return entries, l, nil
}

// minParallelFuncs is the number of functions in a module from which compileFuncs uses
// more than one worker, and the least each extra worker is given.
const minParallelFuncs = 8

// compileFuncs compiles the functions of m, returning each one's code at its index.
//
// Functions compile independently: a backend writes only its own function's frame size
// and reads other functions' signatures, which do not change. So when the backend can
// Fork, functions are spread over up to GOMAXPROCS workers, each with its own backend.
// The results are laid out in function order regardless, so the code is the same as a
// serial compilation's.
func (cl *Compiler) compileFuncs(m *ir.Module) ([]CompiledFunc, error) {
	results := make([]CompiledFunc, len(m.Funcs))
	errs := make([]error, len(m.Funcs))
	var recurses []bool
	if !cl.Options.DisablePreemption {
		recurses = mayRecurse(m, cl.moduleID)
	}
	compile := func(b Backend, j int) {
		fn := &m.Funcs[j]
		if len(fn.Code) == 0 {
			return
		}
		fctx := CompileContext{
			Context:   cl.ctx,
			Module:    m,
			ModuleID:  cl.moduleID,
			FuncID:    uint64(fn.Out.ID.Func()),
			Options:   cl.Options,
			EntryPoll: recurses != nil && recurses[j],
		}
		results[j], errs[j] = b.CompileFunc(fn, fctx)
	}

	forker, canFork := cl.backend.(Forker)
	n := min(runtime.GOMAXPROCS(0), len(m.Funcs)/minParallelFuncs)
	if !canFork || n < 2 {
		for j := range m.Funcs {
			compile(cl.backend, j)
		}
	} else {
		for len(cl.workers) < n-1 {
			cl.workers = append(cl.workers, forker.Fork())
		}
		var next atomic.Int64
		run := func(b Backend) {
			for j := int(next.Add(1) - 1); j < len(m.Funcs); j = int(next.Add(1) - 1) {
				compile(b, j)
			}
		}
		var wg sync.WaitGroup
		for _, b := range cl.workers[:n-1] {
			wg.Add(1)
			go func() {
				defer wg.Done()
				run(b)
			}()
		}
		run(cl.backend)
		wg.Wait()
	}

	for j, err := range errs {
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", m.Name, m.Funcs[j].Out.Name, err)
		}
	}
	return results, nil
}

func (cl *Compiler) link() error {
	for _, rel := range cl.relocs {
		dstFunc := cl.getFuncByID(rel.TargetID)
		srcFunc := cl.getFuncByID(rel.SourceID)
		if len(srcFunc.Code) == 0 {
			return fmt.Errorf("compiler: relocation target %v has no emitted code", rel.SourceID)
		}
		addr := uintptr(unsafe.Pointer(&srcFunc.Code[0]))
		if err := cl.backend.ApplyRelocation(dstFunc.Code, rel, addr); err != nil {
			return fmt.Errorf("compiler: link relocation %v -> %v: %w", rel.TargetID, rel.SourceID, err)
		}
	}
	return nil
}

func (cl *Compiler) getFuncByID(id ir.SymbolID) *ir.CompiledFunc {
	return &cl.ctx.State.Modules[id.Module()].Funcs[id.Func()]
}

// funcAlign is the alignment of every function in the code arena. The CPU fetches and
// caches decoded instructions in aligned 64-byte blocks, so with 16-byte alignment where
// a function's loops fall in those blocks depended on the sizes of all the functions
// before it: one 3-byte change elsewhere moved QuickJS's interpreter loop by 5%, and a
// 38-byte loop took 3x as long when padding made it straddle a block. Starting every
// function on a block makes its layout its own, at about 1% more code memory (24 bytes
// per function on average instead of 8).
const funcAlign = 64

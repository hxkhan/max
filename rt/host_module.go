package rt

import (
	"fmt"
	"unsafe"

	"github.com/hxkhan/max/internal/wasm"

	"github.com/hxkhan/max/internal/vm"
)

// HostFunc is the signature for Go host callbacks exported by a HostModule.
// Arguments and return values are raw 64-bit WebAssembly value slots; encoding
// and decoding sub-word integers or floats is the caller's responsibility.
type HostFunc func(caller *Caller, args []uint64) uint64

// HostFuncN is a host function with any number of results: it writes them to results,
// which has one word for each and starts as zeros. ExportFuncN exports one.
type HostFuncN func(caller *Caller, args, results []uint64)

// HostGlobalDesc describes a host global exported by a HostModule.
type HostGlobalDesc struct {
	Type    ValType
	Mutable bool
	Val     uint64
}

// HostTableDesc describes a host table: its limits and its first entries.
type HostTableDesc struct {
	Min   uint32
	Max   uint32
	Table []TableEntry
}

type hostFunc struct {
	fn  HostFunc
	sig FuncType
}

// HostModule represents a named collection of host-defined functions, globals,
// memories, and tables that can be imported by WebAssembly modules.
type HostModule struct {
	runtime  *Runtime
	name     string
	funcs    map[string]hostFunc
	globals  map[string]HostGlobalDesc
	memories map[string]*Memory
	tables   map[string]hostTable
}

func newHostModule(r *Runtime, name string) *HostModule {
	return &HostModule{
		runtime:  r,
		name:     name,
		funcs:    make(map[string]hostFunc),
		globals:  make(map[string]HostGlobalDesc),
		memories: make(map[string]*Memory),
		tables:   make(map[string]hostTable),
	}
}

// Name returns the module namespace name.
func (m *HostModule) Name() string {
	return m.name
}

// ExportFunc exports a host function with its WebAssembly parameter and result types.
func (m *HostModule) ExportFunc(name string, params, results []ValType, fn HostFunc) *HostModule {
	if len(results) > 1 {
		// What it returns is its first result; the others are zero.
		return m.ExportFuncN(name, params, results, func(c *Caller, args, res []uint64) { res[0] = fn(c, args) })
	}
	return m.exportFunc(name, params, results, fn)
}

// ExportFuncN exports a host function that has several results, or any other number.
func (m *HostModule) ExportFuncN(name string, params, results []ValType, fn HostFuncN) *HostModule {
	nparams, nresults := len(params), len(results)
	return m.exportFunc(name, params, results, func(c *Caller, args []uint64) uint64 {
		if nresults == 0 {
			fn(c, args, nil)
			return 0
		}
		env := &c.env
		frame := env.CallFrameSize()
		res := env.PushResults(nresults)
		fn(c, args, res)
		for k := 1; k < nresults; k++ {
			env.SetCallResult(frame, nparams+k-1, res[k])
		}
		first := res[0]
		env.PopResults(nresults)
		return first
	})
}

func (m *HostModule) exportFunc(name string, params, results []ValType, fn HostFunc) *HostModule {
	m.runtime.mu.Lock()
	defer m.runtime.mu.Unlock()

	m.funcs[name] = hostFunc{
		fn: fn,
		sig: FuncType{
			Params:  params,
			Results: results,
		},
	}
	vmFn := *(*vm.HostFunction)(unsafe.Pointer(&fn))
	id := m.runtime.getOrAllocHostFuncID(m.name, name)
	m.runtime.setHostFunc(id, vmFn)
	return m
}

// ExportGlobal exports a host global with its value type, mutability, and initial value.
func (m *HostModule) ExportGlobal(name string, valType ValType, mutable bool, val uint64) *HostModule {
	m.runtime.mu.Lock()
	defer m.runtime.mu.Unlock()

	m.globals[name] = HostGlobalDesc{
		Type:    valType,
		Mutable: mutable,
		Val:     val,
	}
	return m
}

// ExportMemory exports a host linear memory.
func (m *HostModule) ExportMemory(name string, mem *Memory) *HostModule {
	m.runtime.mu.Lock()
	defer m.runtime.mu.Unlock()

	m.memories[name] = mem
	return m
}

// ExportTable exports a host table with min and max element limits.
func (m *HostModule) ExportTable(name string, min, max uint32) *HostModule {
	return m.ExportTableWithEntries(name, min, max, nil)
}

// ExportTableWithEntries exports a host table with min and max element limits, whose
// first entries are entries. Each entry must be a function of an instance of this host
// module's runtime (see Func.TableEntry), or the zero TableEntry; ExportTableWithEntries
// panics otherwise, because signatures are numbered per runtime.
func (m *HostModule) ExportTableWithEntries(name string, min, max uint32, entries []TableEntry) *HostModule {
	size := int(min)
	if len(entries) > size {
		size = len(entries)
	}
	t := vm.NewTable(uint32(size), max, byte(wasm.ValTypeFuncRef))
	tbl := t.Entries
	for i, e := range entries {
		if e.runtime != nil && e.runtime != m.runtime {
			panic(fmt.Sprintf("rt: entry %d of table %s.%s is a function of another runtime", i, m.name, name))
		}
		tbl[i] = e.e
	}

	m.runtime.mu.Lock()
	defer m.runtime.mu.Unlock()
	m.tables[name] = hostTable{table: t}
	return m
}

// hostTable is a table a host module exports. Instances that import it share entries.
type hostTable struct {
	table *vm.Table
}

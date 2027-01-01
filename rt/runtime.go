// Package rt is Max's runtime: it loads compiled module images, instantiates them and
// runs their code. It holds none of the compiler, so a host that only runs images
// compiled ahead of time links none of it; package max adds the compiler (max.Engine)
// and re-exports these types.
package rt

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"weak"

	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/platform"
	"github.com/hxkhan/max/internal/vm"
	"github.com/hxkhan/max/internal/wasm"
)

// Runtime holds what modules loaded into it share: host modules, registered instances,
// and the numbering of host functions and signatures that their code is patched with.
type Runtime struct {
	// refs holds the function references of every instance of the runtime.
	refs        *vm.Refs
	instances   map[string]*Instance
	hostModules map[string]*HostModule
	hostFuncs   []vm.HostFunction
	mu          sync.Mutex

	// ids numbers what generated code refers to across modules (see image.Patch): host
	// functions by module and name, indexing hostFuncs, and function signatures,
	// interned so that a table can hold functions of different modules.
	ids struct {
		sync.Mutex
		host  map[string]int32
		types map[string]uint32
	}

	// open holds the placed code of every module loaded and not yet closed, by its
	// first byte, so that Close can release it. The module is held weakly: one that is
	// dropped without Close is collected, and its code released with the runtime.
	open struct {
		sync.Mutex
		code map[*byte]openCode
	}
}

type openCode struct {
	code []byte
	mod  weak.Pointer[Module]
}

// track records m's code as open.
func (r *Runtime) track(m *Module) {
	if len(m.code) == 0 {
		return
	}
	r.open.Lock()
	defer r.open.Unlock()
	if r.open.code == nil {
		r.open.code = make(map[*byte]openCode)
	}
	r.open.code[&m.code[0]] = openCode{m.code, weak.Make(m)}
}

// untrack forgets code, which its module is releasing.
func (r *Runtime) untrack(code []byte) {
	r.open.Lock()
	defer r.open.Unlock()
	delete(r.open.code, &code[0])
}

// ErrUnsupportedPlatform is wrapped by the error Load returns where this process cannot
// run compiled code: on any CPU but amd64 and arm64 (the latter under Linux, macOS or
// Windows), and on an operating system where Max cannot allocate executable memory. Max's packages build on every 64-bit platform, and
// compiling, including ahead of time (max.NewEngineForArch, max.Engine.CompileImage),
// works on all of them.
var ErrUnsupportedPlatform = platform.ErrUnsupported

// CheckPlatform returns nil if this process can run compiled code, and otherwise an
// error that wraps ErrUnsupportedPlatform.
func CheckPlatform() error {
	if runtime.GOARCH != "amd64" && !(runtime.GOARCH == "arm64" && (runtime.GOOS == "linux" || runtime.GOOS == "darwin" || runtime.GOOS == "windows")) {
		return fmt.Errorf("%w; this is %s/%s", ErrUnsupportedPlatform, runtime.GOOS, runtime.GOARCH)
	}
	return nil
}

// New returns an empty runtime.
func New() *Runtime {
	return &Runtime{
		instances:   make(map[string]*Instance),
		hostModules: make(map[string]*HostModule),
		hostFuncs:   make([]vm.HostFunction, 0, 32),
		refs:        vm.NewRefs(),
	}
}

// guardPagesOffFromEnv reports whether MAX_GUARD_PAGES=0 forces guard pages off.
var guardPagesOffFromEnv = os.Getenv("MAX_GUARD_PAGES") == "0"

// GuardPagesAvailable reports whether guard pages can be used in this process: not
// forced off by MAX_GUARD_PAGES=0, and the fault handler is installed. Modules compiled
// with guard pages load only where they are.
func GuardPagesAvailable() bool {
	return !guardPagesOffFromEnv && platform.InstallFaultHandler()
}

// hostCPU returns the instruction set extensions this CPU has; tests fake it.
var hostCPU = platform.CPUFeatures

// getOrAllocHostFuncID returns the ID of host function mod.name, allocating the next one
// and a slot in hostFuncs the first time.
func (r *Runtime) getOrAllocHostFuncID(mod, name string) int32 {
	r.ids.Lock()
	defer r.ids.Unlock()
	key := mod + "." + name
	id, ok := r.ids.host[key]
	if !ok {
		if r.ids.host == nil {
			r.ids.host = map[string]int32{}
		}
		id = int32(len(r.ids.host))
		r.ids.host[key] = id
	}
	if int(id) >= len(r.hostFuncs) {
		newFuncs := make([]vm.HostFunction, id+1)
		copy(newFuncs, r.hostFuncs)
		r.hostFuncs = newFuncs
	}
	return id
}

// internType returns the canonical ID of signature sig, the same for every module.
func (r *Runtime) internType(sig wasm.FuncType) uint32 {
	r.ids.Lock()
	defer r.ids.Unlock()
	key := sig.String()
	id, ok := r.ids.types[key]
	if !ok {
		if r.ids.types == nil {
			r.ids.types = map[string]uint32{}
		}
		id = uint32(len(r.ids.types))
		r.ids.types[key] = id
	}
	return id
}

func (r *Runtime) setHostFunc(id int32, fn vm.HostFunction) {
	if int(id) >= len(r.hostFuncs) {
		newFuncs := make([]vm.HostFunction, id+1)
		copy(newFuncs, r.hostFuncs)
		r.hostFuncs = newFuncs
	}
	r.hostFuncs[id] = fn
}

// Close drops the runtime's host modules and registered instances, and closes every
// module loaded into it that is still open, releasing its code: no instance of the
// runtime's modules may be called afterwards.
func (r *Runtime) Close() error {
	r.open.Lock()
	open := r.open.code
	r.open.code = nil
	r.open.Unlock()
	for _, oc := range open {
		if m := oc.mod.Value(); m != nil {
			_ = m.Close()
		} else {
			_ = platform.FreeCode(oc.code)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.instances = nil
	r.hostModules = nil
	r.hostFuncs = nil
	return nil
}

// NewHostModule creates and registers a host module under the given name,
// or returns the existing host module if one is already registered with that name.
func (r *Runtime) NewHostModule(name string) *HostModule {
	r.mu.Lock()
	defer r.mu.Unlock()
	if hm, ok := r.hostModules[name]; ok {
		return hm
	}
	hm := newHostModule(r, name)
	r.hostModules[name] = hm
	return hm
}

// HostModule returns the registered host module by name, or nil if not found.
func (r *Runtime) HostModule(name string) *HostModule {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.hostModules[name]
}

// RegisterInstance registers an instantiated module by name, making its exports available for import by other modules.
func (r *Runtime) RegisterInstance(name string, inst *Instance) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.instances[name] = inst

	for _, exp := range inst.mod.Exports() {
		if exp.Kind == abi.ExternalKindFunc {
			if fn := inst.Func(exp.Name); fn != nil {
				targetFn := fn
				id := r.getOrAllocHostFuncID(name, exp.Name)
				r.setHostFunc(id, func(callerEnv *vm.Env, args []uint64) uint64 {
					return targetFn.callFor(callerEnv, args)
				})
			}
		}
	}
}

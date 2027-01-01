package max

import (
	"cmp"
	"fmt"
	"os"
	"sync"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/image"
	"github.com/hxkhan/max/internal/imagebuild"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/rtlink"
	"github.com/hxkhan/max/internal/wasm"
	"github.com/hxkhan/max/rt"
)

// Engine compiles WebAssembly modules and runs them: it is a runtime (see package rt),
// whose host modules and registered instances it shares, with a compiler.
type Engine struct {
	*rt.Runtime

	state      ir.State
	compiler   *compiler.Compiler
	cfg        Config
	guardPages bool         // compile without the bounds checks guard regions make unnecessary
	cache      *moduleCache // where compiled modules are kept between runs; nil for nowhere
	mu         sync.Mutex   // serializes compilation
}

// NewEngine initializes a new WebAssembly JIT engine with default configuration.
func NewEngine() (*Engine, error) {
	return NewEngineWithConfig(DefaultConfig())
}

// NewEngineWithConfig initializes a new WebAssembly JIT engine for the host ISA with a
// custom configuration. Where this process cannot run compiled code it returns an error
// that wraps ErrUnsupportedPlatform; NewEngineForArch(ArchAMD64, cfg) still compiles
// images there, for amd64 hosts to load, and NewEngineForArch(ArchARM64, cfg) for arm64
// ones.
func NewEngineWithConfig(cfg Config) (*Engine, error) {
	if err := rt.CheckPlatform(); err != nil {
		return nil, fmt.Errorf("open engine: %w", err)
	}
	return NewEngineForArch(HostArch(), cfg)
}

// NewEngineForArch initializes a new WebAssembly JIT engine targeting a specific
// architecture. An engine for another architecture than the host's can compile images
// (CompileImage) but not modules to run.
func NewEngineForArch(target Arch, cfg Config) (*Engine, error) {
	cfg, err := cfg.disableFromEnv()
	if err != nil {
		return nil, fmt.Errorf("open engine: %w", err)
	}
	backend, err := newBackend(target)
	if err != nil {
		return nil, fmt.Errorf("open engine: %w", err)
	}
	comp := compiler.New(backend)
	comp.Options = cfg.compilerOptions()

	eng := &Engine{Runtime: rt.New(), compiler: comp, cfg: cfg}
	eng.guardPages = !cfg.DisableGuardPages && target == HostArch() && rt.GuardPagesAvailable()
	eng.state.Init()
	// A cache holds what this process can load, and an image has no disassembly.
	if dir := cmp.Or(cfg.CacheDir, cacheDirFromEnv); dir != "" && target == HostArch() && !cfg.GenerateDisasm {
		if eng.cache, err = newModuleCache(dir, eng, target); err != nil {
			return nil, fmt.Errorf("open engine: %w", err)
		}
	}
	return eng, nil
}

// Config returns the configuration used by this engine.
func (e *Engine) Config() Config {
	return e.cfg
}

// Close releases all JIT-compiled machine code and resources managed by this engine.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.Runtime.Close()
}

// Compile parses and JIT-compiles raw WebAssembly binary bytes into an immutable, thread-safe Module.
func (e *Engine) Compile(data []byte) (*Module, error) {
	return e.CompileNamed(data, "")
}

// CompileNamed parses and JIT-compiles raw WebAssembly binary bytes with an assigned module name.
func (e *Engine) CompileNamed(data []byte, name string) (*Module, error) {
	return e.compileBytes(data, name, "decode wasm")
}

// CompileFile reads, decodes, and JIT-compiles a .wasm file from disk into a Module.
func (e *Engine) CompileFile(filename string) (*Module, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("read wasm file: %w", err)
	}
	return e.compileBytes(data, filename, "read wasm file")
}

// compileBytes returns the module that data holds: from the engine's cache if it is
// there, and compiled otherwise. A decoding error is reported as a failure to do what.
func (e *Engine) compileBytes(data []byte, name, what string) (*Module, error) {
	var entry string
	if e.cache != nil {
		entry = e.cache.path(data, name)
		if m := e.cache.load(e, entry); m != nil {
			return m, nil
		}
	}
	binMod, err := wasm.DecodeModule(data, name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return e.compileModule(binMod, entry)
}

// CompileImage compiles a WebAssembly module ahead of time: it returns the module's
// image, which rt.Runtime.Load loads in a process that has no compiler (see docs/aot.md).
// The image runs only on the Max build that compiled it and on CPUs with the features
// its code uses; with guard pages on (Config.DisableGuardPages unset), only where Max
// can install its fault handler.
func (e *Engine) CompileImage(data []byte, name string) ([]byte, error) {
	binMod, err := wasm.DecodeModule(data, name)
	if err != nil {
		return nil, fmt.Errorf("decode wasm: %w", err)
	}
	img, err := e.compileImage(binMod)
	if err != nil {
		return nil, err
	}
	return image.Encode(img), nil
}

// aotFromEnv reports whether MAX_AOT=1 makes every engine load what it compiles through
// the image's binary encoding, as a host loads an image compiled ahead of time.
var aotFromEnv = os.Getenv("MAX_AOT") == "1"

// compileModule compiles binMod to a module image and loads it, as a host loads an image
// compiled ahead of time. The engine keeps the image's description of the module but not
// its code, which is in code memory once placed. With a cache entry named, it stores the
// image there once it has loaded.
func (e *Engine) compileModule(binMod *wasm.Module, entry string) (*Module, error) {
	img, err := e.compileImage(binMod)
	if err != nil {
		return nil, err
	}
	var m *Module
	if aotFromEnv {
		m, err = e.Load(image.Encode(img))
	} else {
		var loaded any
		if loaded, err = rtlink.LoadImage(e.Runtime, img); err == nil {
			m = loaded.(*Module)
		}
	}
	if err != nil {
		return nil, err
	}
	if entry != "" {
		e.cache.store(entry, img)
	}
	img.Code, img.Fixups, img.Patches = nil, nil, nil
	return m, nil
}

// compileImage compiles binMod to a module image.
func (e *Engine) compileImage(binMod *wasm.Module) (*image.Module, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return imagebuild.Compile(&e.state, e.compiler, binMod, e.cfg.irGenOptions(), e.cfg.compilerOptions(), e.guardPages)
}

// Instantiate decodes, compiles, and instantiates a WebAssembly module in a single step.
// The module's code is released when the instance is closed (or the last instance, if
// more are made from Instance.Module), and with the engine at the latest.
func (e *Engine) Instantiate(data []byte) (*Instance, error) {
	return e.InstantiateNamed(data, "")
}

// InstantiateNamed decodes, compiles, and instantiates a WebAssembly module with an assigned name,
// registering the instance in the engine under that name if non-empty.
func (e *Engine) InstantiateNamed(data []byte, name string) (*Instance, error) {
	mod, err := e.CompileNamed(data, name)
	if err != nil {
		return nil, err
	}
	rtlink.CloseWithInstances(mod)
	inst, err := mod.Instantiate()
	if err != nil {
		return nil, err
	}
	if name != "" {
		e.RegisterInstance(name, inst)
	}
	return inst, nil
}

// InstantiateFile reads, compiles, and instantiates a WebAssembly file in a single step.
func (e *Engine) InstantiateFile(filename string) (*Instance, error) {
	mod, err := e.CompileFile(filename)
	if err != nil {
		return nil, err
	}
	rtlink.CloseWithInstances(mod)
	inst, err := mod.Instantiate()
	if err != nil {
		return nil, err
	}
	if mod.Name() != "" {
		e.RegisterInstance(mod.Name(), inst)
	}
	return inst, nil
}

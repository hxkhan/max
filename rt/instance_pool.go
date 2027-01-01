package rt

import "sync"

// InstancePool keeps instances of one compiled Module for reuse, and is safe for
// concurrent use. Taking an instance from the pool costs a reset, not an instantiation.
type InstancePool struct {
	mod  *Module
	cfg  InstanceConfig
	pool sync.Pool
}

// NewPool creates an InstancePool for this compiled module using default configuration.
func (m *Module) NewPool() *InstancePool {
	return m.NewPoolWithConfig(InstanceConfig{})
}

// NewPoolWithConfig creates an InstancePool for this compiled module with explicit instance configuration.
func (m *Module) NewPoolWithConfig(cfg InstanceConfig) *InstancePool {
	return &InstancePool{mod: m, cfg: cfg}
}

// Get returns a clean, reset instance from the pool, or instantiates a new one if the
// pool is empty, which can fail as Instantiate can.
func (p *InstancePool) Get() (*Instance, error) {
	if inst, ok := p.pool.Get().(*Instance); ok {
		return inst, nil
	}
	return p.mod.InstantiateWithConfig(p.cfg)
}

// Put resets the instance to its initial state and returns it to the pool. An instance
// of another module, or a closed one, is dropped.
func (p *InstancePool) Put(inst *Instance) {
	if inst == nil || inst.mod != p.mod || inst.env == nil {
		return
	}
	_ = inst.Reset()
	p.pool.Put(inst)
}

// Run executes fn with an instance loaned from the pool, automatically resetting
// and returning the instance when fn completes.
func (p *InstancePool) Run(fn func(inst *Instance) error) error {
	inst, err := p.Get()
	if err != nil {
		return err
	}
	defer p.Put(inst)
	return fn(inst)
}

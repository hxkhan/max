package ir

import "sync"

// State maintains the modules compiled so far.
type State struct {
	mu            sync.RWMutex
	Modules       []*CompiledModule
	modname2index map[string]uint32
}

func (st *State) Init() {
	st.Modules = make([]*CompiledModule, 0, 32)
	st.modname2index = map[string]uint32{}
}

func (st *State) FindModule(name string) *CompiledModule {
	st.mu.RLock()
	defer st.mu.RUnlock()
	index, ok := st.modname2index[name]
	if !ok {
		return nil
	}
	return st.Modules[index]
}

// Mark returns how many modules the state holds, for Release.
func (st *State) Mark() int {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return len(st.Modules)
}

// Release drops the modules added since Mark returned mark. A compilation needs its
// module in the state only while it runs: one that kept it would keep the IR and
// metadata of every module an engine ever compiled. Their IDs are used again.
func (st *State) Release(mark int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := mark; i < len(st.Modules); i++ {
		if mod := st.Modules[i]; mod != nil && st.modname2index[mod.Name] == uint32(i) {
			delete(st.modname2index, mod.Name)
		}
		st.Modules[i] = nil
	}
	st.Modules = st.Modules[:mark]
}

func (st *State) NewModule(name string) *CompiledModule {
	st.mu.Lock()
	defer st.mu.Unlock()
	index := uint32(len(st.Modules))
	mod := &CompiledModule{
		ID:   index,
		Name: name,
	}
	st.modname2index[name] = index
	st.Modules = append(st.Modules, mod)
	return mod
}

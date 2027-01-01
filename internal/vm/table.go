package vm

import (
	"sync"
	"unsafe"
	"weak"

	"github.com/hxkhan/max/internal/abi"
)

// MaxTableEntries is the most entries a table grows to, whatever maximum it declares.
const MaxTableEntries = 1 << 24

// A Table is a table of references, which the instances that define, import or export
// it share. Its entries move when it grows, so every Env that uses it is told.
type Table struct {
	Entries  []TableEntry
	Max      uint32 // the declared maximum, or 0 for none
	ElemType byte   // 0x70 for function references, 0x6f for external ones
	users    []tableUser
}

// tableUser is an Env in which the table has the index idx.
type tableUser struct {
	env weak.Pointer[Env]
	idx int
}

// NewTable returns a table of min null entries.
func NewTable(min, max uint32, elemType byte) *Table {
	return &Table{Entries: make([]TableEntry, min), Max: max, ElemType: elemType}
}

// Grow adds delta entries holding init and returns the size before, or -1 if the table
// cannot grow that far.
func (t *Table) Grow(delta uint32, init TableEntry) int64 {
	old := uint64(len(t.Entries))
	limit := uint64(MaxTableEntries)
	if t.Max != 0 && uint64(t.Max) < limit {
		limit = uint64(t.Max)
	}
	if old+uint64(delta) > limit {
		return -1
	}
	if delta == 0 {
		return int64(old)
	}
	entries := make([]TableEntry, old+uint64(delta))
	copy(entries, t.Entries)
	for i := old; i < uint64(len(entries)); i++ {
		entries[i] = init
	}
	t.Entries = entries
	t.rebind()
	return int64(old)
}

// Resize sets the table back to n null entries.
func (t *Table) Resize(n uint32) {
	if uint64(len(t.Entries)) == uint64(n) {
		clear(t.Entries)
		return
	}
	t.Entries = make([]TableEntry, n)
	t.rebind()
}

// rebind points every Env that uses the table at its entries, and forgets the Envs
// that are gone.
func (t *Table) rebind() {
	live := t.users[:0]
	for _, u := range t.users {
		if env := u.env.Value(); env != nil && u.idx < len(env.Tables) && env.Tables[u.idx] == t {
			env.bindTable(u.idx)
			live = append(live, u)
		}
	}
	clear(t.users[len(live):])
	t.users = live
}

// SetTables binds the instance's tables, in the order of its table index space.
func (env *Env) SetTables(tables []*Table) {
	env.Tables = tables
	env.tableHeaders = make([][2]uint64, len(tables))
	env.TablesPtr = 0
	if len(tables) > 0 {
		env.TablesPtr = uintptr(unsafe.Pointer(&env.tableHeaders[0]))
	}
	env.TablePtr, env.TableLen = 0, 0
	for i, t := range tables {
		// Forget the Envs that are gone, so a table that outlives its instances does
		// not collect them.
		live := t.users[:0]
		for _, u := range t.users {
			if u.env.Value() != nil {
				live = append(live, u)
			}
		}
		clear(t.users[len(live):])
		t.users = append(live, tableUser{env: weak.Make(env), idx: i})
		env.bindTable(i)
	}
}

// bindTable writes where table idx's entries are, and how many, where compiled code
// reads them: the header of every table, and the Env's own fields for table 0.
func (env *Env) bindTable(idx int) {
	t := env.Tables[idx]
	var ptr uintptr
	if len(t.Entries) > 0 {
		ptr = uintptr(unsafe.Pointer(&t.Entries[0]))
	}
	env.tableHeaders[idx] = [2]uint64{uint64(ptr), uint64(len(t.Entries))}
	if idx == 0 {
		env.TablePtr, env.TableLen = ptr, uint64(len(t.Entries))
	}
}

// Refs holds the records that function references point to. A funcref value is the
// address of a record, a TableEntry that says what a table entry made from it holds;
// compiled code never reads through one, and Go only after finding it here, so a value
// that is no reference, or one whose record is gone, is a null reference. A record keeps
// its function's instance alive until Release.
type Refs struct {
	mu      sync.Mutex
	recs    map[uintptr]*TableEntry
	byFunc  map[refKey]uintptr
	byOwner map[*Env][]uintptr
}

type refKey struct {
	owner *Env
	code  uintptr
}

// NewRefs returns an empty set of function references.
func NewRefs() *Refs {
	return &Refs{recs: map[uintptr]*TableEntry{}, byFunc: map[refKey]uintptr{}, byOwner: map[*Env][]uintptr{}}
}

// Of returns the reference to the function e holds, or 0 if e is null.
func (r *Refs) Of(e TableEntry) uint64 {
	if e.CodeAddr == 0 {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := refKey{e.Owner, e.CodeAddr}
	if ref, ok := r.byFunc[key]; ok {
		return uint64(ref)
	}
	rec := new(TableEntry)
	*rec = e
	ref := uintptr(unsafe.Pointer(rec))
	rec.Ref = ref
	r.recs[ref] = rec
	r.byFunc[key] = ref
	r.byOwner[e.Owner] = append(r.byOwner[e.Owner], ref)
	return uint64(ref)
}

// Entry returns the table entry for the reference ref: the null entry for a null
// reference and for a value that is not a reference.
func (r *Refs) Entry(ref uint64) TableEntry {
	if ref == 0 {
		return TableEntry{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec := r.recs[uintptr(ref)]; rec != nil {
		return *rec
	}
	return TableEntry{}
}

// Release drops the references to owner's functions: they are null from now on.
func (r *Refs) Release(owner *Env) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ref := range r.byOwner[owner] {
		if rec := r.recs[ref]; rec != nil {
			delete(r.byFunc, refKey{rec.Owner, rec.CodeAddr})
			delete(r.recs, ref)
		}
	}
	delete(r.byOwner, owner)
}

// ReleaseRefs makes every reference to the Env's functions null.
func (env *Env) ReleaseRefs() {
	if env.refs != nil {
		env.refs.Release(env)
	}
}

// SetRefs sets where the Env's function references are kept: the one place for every
// instance that can exchange them.
func (env *Env) SetRefs(r *Refs) { env.refs = r }

func (env *Env) refStore() *Refs {
	if env.refs == nil {
		env.refs = NewRefs()
	}
	return env.refs
}

// A FuncSource gives the table entry of a function of the Env's instance, by its index
// (see SetFuncSource).
type FuncSource interface {
	FuncEntry(fIdx uint32) (TableEntry, bool)
}

// SetFuncSource sets where ref.func finds the instance's functions.
func (env *Env) SetFuncSource(fs FuncSource) { env.funcSource = fs }

// RefOf returns the reference value for an entry of table t.
func (env *Env) RefOf(t *Table, e TableEntry) uint64 {
	if t.ElemType != 0x70 {
		return uint64(e.Ref)
	}
	if e.Ref != 0 || e.CodeAddr == 0 {
		return uint64(e.Ref)
	}
	return env.refStore().Of(e)
}

// EntryOf returns the entry that holds the reference ref in a table of elemType.
func (env *Env) EntryOf(elemType byte, ref uint64) TableEntry {
	if elemType != 0x70 {
		return TableEntry{Ref: uintptr(ref)}
	}
	return env.refStore().Entry(ref)
}

// FuncRef returns the reference to function fIdx of the Env's instance.
func (env *Env) FuncRef(fIdx uint32) uint64 {
	if env.funcSource == nil {
		return 0
	}
	e, ok := env.funcSource.FuncEntry(fIdx)
	if !ok {
		return 0
	}
	return env.refStore().Of(e)
}

// The operations compiled code leaves to Go with TrapCodeTableOp. The first argument
// word is the operation, and the rest are its own.
const (
	TableOpGet      = iota // table, index: the reference
	TableOpSet             // table, index, reference
	TableOpSize            // table: its size
	TableOpGrow            // table, reference, delta: the size before, or -1
	TableOpFill            // table, index, reference, count
	TableOpCopy            // destination table, source table, destination, source, count
	TableOpInit            // table, segment, destination, source, count
	TableOpElemDrop        // segment
	TableOpRefFunc         // function index: the reference
	TableOpArgs     = 6    // the argument words of every operation
)

// tableOp performs a table operation. ok is false if it is out of bounds.
func (env *Env) tableOp(a []uint64) (ret uint64, ok bool) {
	switch a[0] {
	case TableOpRefFunc:
		return env.FuncRef(uint32(a[1])), true
	case TableOpElemDrop:
		if seg := a[1]; seg < uint64(len(env.Elems)) {
			env.Elems[seg] = nil
		}
		return 0, true
	}
	if a[1] >= uint64(len(env.Tables)) {
		return 0, false
	}
	t := env.Tables[a[1]]
	size := uint64(len(t.Entries))
	switch a[0] {
	case TableOpGet:
		i := uint64(uint32(a[2]))
		if i >= size {
			return 0, false
		}
		ref := env.RefOf(t, t.Entries[i])
		if t.ElemType == 0x70 {
			t.Entries[i].Ref = uintptr(ref)
		}
		return ref, true
	case TableOpSet:
		i := uint64(uint32(a[2]))
		if i >= size {
			return 0, false
		}
		t.Entries[i] = env.EntryOf(t.ElemType, a[3])
	case TableOpSize:
		return size, true
	case TableOpGrow:
		return uint64(uint32(t.Grow(uint32(a[3]), env.EntryOf(t.ElemType, a[2])))), true
	case TableOpFill:
		i, n := uint64(uint32(a[2])), uint64(uint32(a[4]))
		if i+n > size {
			return 0, false
		}
		e := env.EntryOf(t.ElemType, a[3])
		for j := i; j < i+n; j++ {
			t.Entries[j] = e
		}
	case TableOpCopy:
		if a[2] >= uint64(len(env.Tables)) {
			return 0, false
		}
		src := env.Tables[a[2]]
		d, s, n := uint64(uint32(a[3])), uint64(uint32(a[4])), uint64(uint32(a[5]))
		if d+n > size || s+n > uint64(len(src.Entries)) {
			return 0, false
		}
		copy(t.Entries[d:d+n], src.Entries[s:s+n])
	case TableOpInit:
		var seg []TableEntry
		if a[2] < uint64(len(env.Elems)) {
			seg = env.Elems[a[2]]
		}
		d, s, n := uint64(uint32(a[3])), uint64(uint32(a[4])), uint64(uint32(a[5]))
		if d+n > size || s+n > uint64(len(seg)) {
			return 0, false
		}
		copy(t.Entries[d:d+n], seg[s:s+n])
	}
	return 0, true
}

var _ [0]struct{} = [abi.TableEntrySize - unsafe.Sizeof(TableEntry{})]struct{}{}

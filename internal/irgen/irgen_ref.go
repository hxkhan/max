package irgen

import (
	"bytes"
	"fmt"

	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/vm"
	. "github.com/hxkhan/max/internal/wasm"
)

// Reference types. A reference is a 64-bit value, zero for null (see ValTypeFuncRef), so
// ref.null is a constant and ref.is_null a comparison. Everything that reads or writes a
// table, and ref.func, is left to Go (ir.InstTableOp): compiled code never looks inside
// a reference.

// tableElem returns the element type of table idx.
func (g *funcGen) tableElem(idx uint32) ValType {
	t, err := g.mod.TableType(idx)
	if err != nil {
		panic(invalidModule(fmt.Sprintf("unknown table %d", idx)))
	}
	return ValType(t.ElemType)
}

// elemSegType returns the element type of element segment idx.
func (g *funcGen) elemSegType(idx uint32) ValType {
	if int(idx) >= len(g.mod.ElementSegments) {
		panic(invalidModule(fmt.Sprintf("unknown elem segment %d", idx)))
	}
	return g.mod.ElementSegments[idx].ElemType
}

// tableOp emits the table operation op with the given arguments, and pushes its result
// if result is a type.
func (g *funcGen) tableOp(op int64, result ValType, args ...ir.Arg) {
	inst := ir.Inst{Kind: ir.InstTableOp, Args: append([]ir.Arg{{Kind: ir.ArgIntConst, Value: op}}, args...)}
	if result != 0 {
		inst.Dst = g.allocTmp(result)
	}
	g.out = append(g.out, inst)
	if result != 0 {
		g.st = append(g.st, operand{kind: opReg, vType: result, reg: inst.Dst.Value})
	}
}

func constArg(v uint32) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: int64(v)} }

func (g *funcGen) genRef(op Opcode, r *bytes.Reader) (bool, error) {
	switch op {
	case OpRefNull:
		t, err := r.ReadByte()
		if err != nil {
			return true, err
		}
		if !ValType(t).IsRef() {
			return true, fmt.Errorf("malformed reference type: 0x%02x", t)
		}
		g.st = append(g.st, operand{kind: opConst, vType: ValType(t), val: 0})

	case OpRefIsNull:
		v := g.pop()
		if !v.anyType && !v.vType.IsRef() {
			panic(invalidModule(fmt.Sprintf("type mismatch: expected a reference, got %v", v.vType)))
		}
		if v.anyType {
			v = operand{kind: opConst, vType: ValTypeFuncRef, val: 0}
		}
		cmpA := g.toIrArg(v)
		dst := g.allocTmp(ValTypeI32)
		g.st = append(g.st, operand{
			kind:    opCmp,
			reg:     dst.Value,
			cmp:     cmpEq,
			cmpIs64: true,
			cmpA:    cmpA,
			cmpB:    ir.Arg{Kind: ir.ArgIntConst, Value: 0},
			vType:   ValTypeI32,
		})

	case OpRefFunc:
		fIdx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		if int(fIdx) >= g.mod.NumImportedFuncs()+len(g.mod.Functions) {
			return true, fmt.Errorf("unknown function %d", fIdx)
		}
		if _, ok := g.mod.DeclaredFuncs[fIdx]; !ok {
			return true, fmt.Errorf("undeclared function reference: function %d", fIdx)
		}
		g.tableOp(vm.TableOpRefFunc, ValTypeFuncRef, constArg(fIdx))

	case OpTableGet:
		idx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		t := g.tableElem(idx)
		i := g.toIrArg(g.popType(ValTypeI32))
		g.tableOp(vm.TableOpGet, t, constArg(idx), i)

	case OpTableSet:
		idx, err := ReadVarUint32(r)
		if err != nil {
			return true, err
		}
		v := g.toIrArg(g.popType(g.tableElem(idx)))
		i := g.toIrArg(g.popType(ValTypeI32))
		g.tableOp(vm.TableOpSet, 0, constArg(idx), i, v)

	default:
		return false, nil
	}
	return true, nil
}

// genTableFC lowers the table instructions under the 0xFC prefix. It reports whether
// subOp is one.
func (g *funcGen) genTableFC(subOp Opcode, r *bytes.Reader) (bool, error) {
	read := func() uint32 {
		v, err := ReadVarUint32(r)
		if err != nil {
			panic(invalidModule(err.Error()))
		}
		return v
	}
	i32 := func() ir.Arg { return g.toIrArg(g.popType(ValTypeI32)) }
	switch subOp {
	case OpTableInit:
		seg, idx := read(), read()
		if g.tableElem(idx) != g.elemSegType(seg) {
			panic(invalidModule("type mismatch: element segment and table hold different types"))
		}
		n, s, d := i32(), i32(), i32()
		g.tableOp(vm.TableOpInit, 0, constArg(idx), constArg(seg), d, s, n)
	case OpElemDrop:
		seg := read()
		g.elemSegType(seg)
		g.tableOp(vm.TableOpElemDrop, 0, constArg(seg))
	case OpTableCopy:
		dst, src := read(), read()
		if g.tableElem(dst) != g.tableElem(src) {
			panic(invalidModule("type mismatch: tables hold different types"))
		}
		n, s, d := i32(), i32(), i32()
		g.tableOp(vm.TableOpCopy, 0, constArg(dst), constArg(src), d, s, n)
	case OpTableGrow:
		idx := read()
		t := g.tableElem(idx)
		n := i32()
		v := g.toIrArg(g.popType(t))
		g.tableOp(vm.TableOpGrow, ValTypeI32, constArg(idx), v, n)
	case OpTableSize:
		idx := read()
		g.tableElem(idx)
		g.tableOp(vm.TableOpSize, ValTypeI32, constArg(idx))
	case OpTableFill:
		idx := read()
		t := g.tableElem(idx)
		n := i32()
		v := g.toIrArg(g.popType(t))
		i := i32()
		g.tableOp(vm.TableOpFill, 0, constArg(idx), i, v, n)
	default:
		return false, nil
	}
	return true, nil
}

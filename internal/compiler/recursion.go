package compiler

import "github.com/hxkhan/max/internal/ir"

// mayRecurse reports, for each function of m, whether a call can reach it again from
// itself, so that a recursion could run for an unbounded time without passing a loop
// header: the function is in a cycle of the module's static call graph, or makes a
// call whose target the graph does not know (an indirect call, or a call into another
// module). Such a function polls for preemption at its entry (see Options
// .DisablePreemption); any other runs for a bounded time between the polls of its
// loops and of the functions it calls.
//
// The cycles are the strongly connected components of more than one function, plus
// the functions that call themselves (Tarjan's algorithm, iterative).
func mayRecurse(m *ir.Module, moduleID uint64) []bool {
	n := len(m.Funcs)
	may := make([]bool, n)
	callees := func(j int, yield func(int)) {
		for i := range m.Funcs[j].Code {
			inst := &m.Funcs[j].Code[i]
			switch inst.Kind {
			case ir.InstCallIndirect:
				may[j] = true
			case ir.InstCallStatic:
				sym := inst.Args[0].SymbolID()
				if uint64(sym.Module()) != moduleID || int(sym.Func()) >= n {
					may[j] = true
					continue
				}
				if int(sym.Func()) == j {
					may[j] = true
				}
				yield(int(sym.Func()))
			}
		}
	}

	// Tarjan's SCC, with an explicit stack of (function, next callee position).
	index := make([]int32, n) // 0: unvisited; else visit order + 1
	low := make([]int32, n)
	onStack := make([]bool, n)
	var stack []int32
	var next int32
	type frame struct {
		fn   int32
		pos  int // the next instruction to look at for a callee
		edge int32
	}
	var frames []frame
	for root := range n {
		if index[root] != 0 {
			continue
		}
		frames = append(frames[:0], frame{fn: int32(root), edge: -1})
		next++
		index[root], low[root] = next, next
		stack = append(stack, int32(root))
		onStack[root] = true
		for len(frames) > 0 {
			f := &frames[len(frames)-1]
			j := int(f.fn)
			if f.edge >= 0 { // back from a callee
				low[j] = min(low[j], low[f.edge])
				f.edge = -1
			}
			// Find the next callee from pos.
			callee := -1
			code := m.Funcs[j].Code
			for f.pos < len(code) {
				inst := &code[f.pos]
				f.pos++
				if inst.Kind == ir.InstCallStatic {
					sym := inst.Args[0].SymbolID()
					if uint64(sym.Module()) == moduleID && int(sym.Func()) < n && int(sym.Func()) != j {
						callee = int(sym.Func())
						break
					}
				}
			}
			if callee >= 0 {
				if index[callee] == 0 {
					next++
					index[callee], low[callee] = next, next
					stack = append(stack, int32(callee))
					onStack[callee] = true
					f.edge = int32(callee)
					frames = append(frames, frame{fn: int32(callee), edge: -1})
				} else if onStack[callee] {
					low[j] = min(low[j], index[callee])
				}
				continue
			}
			// All callees seen: j is done.
			if low[j] == index[j] {
				// Pop the component; it recurses if it has more than one function.
				top := len(stack) - 1
				for ; stack[top] != int32(j); top-- {
				}
				if len(stack)-top > 1 {
					for _, k := range stack[top:] {
						may[k] = true
					}
				}
				for _, k := range stack[top:] {
					onStack[k] = false
				}
				stack = stack[:top]
			}
			frames = frames[:len(frames)-1]
			if len(frames) > 0 {
				frames[len(frames)-1].edge = int32(j)
			}
		}
	}
	for j := range n {
		callees(j, func(int) {}) // marks the self and unknown calls
	}
	return may
}

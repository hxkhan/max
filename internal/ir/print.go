package ir

import (
	"fmt"
	"io"
	"strings"
)

// Format returns a string representation of the instruction, resolving symbol IDs
// to function names using the provided State if available.
func (inst Inst) Format(st *State) string {
	var buf strings.Builder
	if inst.Dst.Kind != 0 {
		buf.WriteString(inst.Dst.String())
		buf.WriteString(" = ")
	}
	buf.WriteString(inst.Kind.String())
	args := inst.Args
	if inst.Kind.IsSelect() {
		// The value if true, the value if false, and the condition: r3 = I32Select r1 r2 SetLtS.i32 r1 r2
		ifTrue, ifFalse, cond := inst.SelectOperands()
		x, y, is64 := inst.CmpOperands()
		cmp := NewSet(cond, Arg{}, x, y, is64)
		return buf.String() + " " + ifTrue.String() + " " + ifFalse.String() + " " + cmp.Format(st)
	}
	if (inst.Kind.IsCondJump() || inst.Kind.IsSet()) && len(args) > 0 {
		// The trailing width operand is shown as a suffix: JumpLt.i64 .L5 r0 r1
		if _, _, is64 := inst.CmpOperands(); is64 {
			buf.WriteString(".i64")
		} else {
			buf.WriteString(".i32")
		}
		args = args[:len(args)-1]
	}
	for _, arg := range args {
		buf.WriteByte(' ')
		switch arg.Kind {
		case ArgSymbolID:
			if st != nil {
				id := arg.SymbolID()
				if int(id.Module()) < len(st.Modules) {
					mod := st.Modules[id.Module()]
					if int(id.Func()) < len(mod.Funcs) {
						buf.WriteString(mod.Funcs[id.Func()].Name)
						break
					}
				}
			}
			buf.WriteString(arg.String())
		default:
			buf.WriteString(arg.String())
		}
	}
	return buf.String()
}

// Format returns a formatted multi-line string representation of the IR function,
// including signatures, basic block labels, and instructions.
func (fn Func) Format(st *State) string {
	var buf strings.Builder
	fn.WriteTo(&buf, st)
	return buf.String()
}

// WriteTo writes the formatted IR function to w.
func (fn Func) WriteTo(w io.Writer, st *State) {
	name := "func"
	if fn.Out != nil && fn.Out.Name != "" {
		name = fn.Out.Name
	}
	fmt.Fprintf(w, "func $%s", name)

	if fn.Out != nil && len(fn.Out.Params) > 0 {
		var params []string
		for i, p := range fn.Out.Params {
			params = append(params, fmt.Sprintf("r%d: %s", i, p.String()))
		}
		fmt.Fprintf(w, "(%s)", strings.Join(params, ", "))
	} else {
		fmt.Fprint(w, "()")
	}

	if fn.Out != nil && len(fn.Out.Results) > 0 {
		var results []string
		for _, r := range fn.Out.Results {
			results = append(results, r.String())
		}
		fmt.Fprintf(w, " -> (%s)", strings.Join(results, ", "))
	}

	slots := 0
	if fn.Out != nil {
		slots = fn.Out.FrameSlots
	}
	fmt.Fprintf(w, "  [slots: %d, instructions: %d]\n", slots, len(fn.Code))

	if len(fn.Code) == 0 {
		return
	}

	// Identify all jump targets
	targets := make(map[int]bool)
	for _, inst := range fn.Code {
		for _, arg := range inst.Args {
			if arg.Kind == ArgBranch {
				targets[int(arg.Value)] = true
			}
		}
	}

	for i, inst := range fn.Code {
		if targets[i] {
			fmt.Fprintf(w, "  .L%d:\n", i)
		}
		fmt.Fprintf(w, "    %s\n", inst.Format(st))
	}
}

// Format returns a formatted multi-line string representation of the entire IR module.
func (m Module) Format(st *State) string {
	var buf strings.Builder
	m.WriteTo(&buf, st)
	return buf.String()
}

// WriteTo writes the formatted IR module to w.
func (m Module) WriteTo(w io.Writer, st *State) {
	name := m.Name
	if name == "" && m.Out != nil {
		name = m.Out.Name
	}
	if name != "" {
		fmt.Fprintf(w, "Module: %s\n", name)
		fmt.Fprintf(w, "Functions (%d):\n", len(m.Funcs))
		fmt.Fprintln(w, "--------------------------------------------------------------------------------")
	}

	for i, fn := range m.Funcs {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fn.WriteTo(w, st)
	}
}

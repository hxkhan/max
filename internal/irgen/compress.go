package irgen

import (
	"sort"

	"github.com/hxkhan/max/internal/ir"
)

// compressFuncSlots analyzes live intervals of virtual registers >= fn.NumLocals
// and compresses the function's virtual stack frame by reusing expired slots.
func compressFuncSlots(fn *ir.Func) {
	if len(fn.Code) == 0 {
		return
	}

	numLocals := fn.NumLocals
	if numLocals < 0 {
		numLocals = 0
	}

	// Discover the maximum virtual register index used in the function.
	maxVReg := -1
	for _, inst := range fn.Code {
		if inst.Dst.Kind == ir.ArgReg {
			if v := int(inst.Dst.Value); v > maxVReg {
				maxVReg = v
			}
		}
		for _, arg := range inst.Args {
			if arg.Kind == ir.ArgReg {
				if v := int(arg.Value); v > maxVReg {
					maxVReg = v
				}
			}
		}
	}

	// If no temporary registers exist above declared locals, nothing to compress.
	if maxVReg < numLocals {
		fn.Out.FrameSlots = numLocals
		if len(fn.RegClass) > numLocals {
			fn.RegClass = fn.RegClass[:numLocals]
		}
		return
	}

	totalVRegs := maxVReg + 1
	def := make([]int, totalVRegs)
	lastUse := make([]int, totalVRegs)
	for i := range def {
		def[i] = -1
		lastUse[i] = -1
	}

	// Compute first definition and last use for each temporary register >= numLocals.
	for i, inst := range fn.Code {
		// Uses in arguments
		for _, arg := range inst.Args {
			if arg.Kind == ir.ArgReg {
				v := int(arg.Value)
				if v >= numLocals {
					if def[v] == -1 {
						def[v] = i
					}
					if lastUse[v] < i {
						lastUse[v] = i
					}
				}
			}
		}

		// Definition in destination
		if inst.Dst.Kind == ir.ArgReg {
			v := int(inst.Dst.Value)
			if v >= numLocals {
				if def[v] == -1 {
					def[v] = i
				}
				if lastUse[v] < i {
					lastUse[v] = i
				}
			}
		}
	}

	// Extend live intervals across loop boundaries.
	// If a register is live into a loop (defined before or inside and used inside or after),
	// its lifetime must extend to at least the loop's back-edge: any jump or jump-table
	// target at or before the branch itself.
	var targets []int
	// Iterate to a fixed point: extending one interval can bring it into an enclosing loop.
	// lastUse only grows, so this terminates.
	for changed := true; changed; {
		changed = false
		for i := range fn.Code {
			targets = fn.Code[i].BranchTargets(targets[:0])
			for _, target := range targets {
				if target < 0 || target > i {
					continue
				}
				for v := numLocals; v < totalVRegs; v++ {
					if def[v] != -1 && def[v] <= i && lastUse[v] >= target && lastUse[v] < i {
						lastUse[v] = i
						changed = true
					}
				}
			}
		}
	}

	// Collect active temporary registers and sort by definition order.
	type regInterval struct {
		vreg    int
		def     int
		lastUse int
	}

	intervals := make([]regInterval, 0, totalVRegs-numLocals)
	for v := numLocals; v < totalVRegs; v++ {
		if def[v] != -1 {
			intervals = append(intervals, regInterval{
				vreg:    v,
				def:     def[v],
				lastUse: lastUse[v],
			})
		}
	}

	sort.Slice(intervals, func(i, j int) bool {
		if intervals[i].def == intervals[j].def {
			return intervals[i].vreg < intervals[j].vreg
		}
		return intervals[i].def < intervals[j].def
	})

	// Linear Scan Slot Allocation with greedy interval reuse. A freed slot is reused only
	// by a temp of the same register class, so every slot keeps a single class.
	type activeReg struct {
		assignedSlot int
		lastUse      int
		class        ir.RegClass
	}

	active := make([]activeReg, 0, 16)
	var freeByClass [ir.RegFloat + 1][]int
	slotMap := make(map[int]int, len(intervals))
	nextSlot := numLocals

	for _, interval := range intervals {
		class := fn.Class(int64(interval.vreg))
		// Expire active registers whose lifetime ended strictly before this definition.
		remainingActive := active[:0]
		for _, act := range active {
			if act.lastUse < interval.def {
				freeByClass[act.class] = append(freeByClass[act.class], act.assignedSlot)
			} else {
				remainingActive = append(remainingActive, act)
			}
		}
		active = remainingActive

		// Pick the smallest available reusable slot of this class, or allocate a new one.
		freeSlots := freeByClass[class]
		var assigned int
		if len(freeSlots) > 0 {
			// Find and remove minimum free slot to keep layout densely packed.
			minIdx := 0
			for idx := 1; idx < len(freeSlots); idx++ {
				if freeSlots[idx] < freeSlots[minIdx] {
					minIdx = idx
				}
			}
			assigned = freeSlots[minIdx]
			freeByClass[class] = append(freeSlots[:minIdx], freeSlots[minIdx+1:]...)
		} else {
			assigned = nextSlot
			nextSlot++
		}

		slotMap[interval.vreg] = assigned
		active = append(active, activeReg{
			assignedSlot: assigned,
			lastUse:      interval.lastUse,
			class:        class,
		})
	}

	// Rewrite all temporary registers in the function to their compressed slot.
	for i := range fn.Code {
		inst := &fn.Code[i]
		if inst.Dst.Kind == ir.ArgReg {
			v := int(inst.Dst.Value)
			if v >= numLocals {
				if mapped, ok := slotMap[v]; ok {
					inst.Dst.Value = int64(mapped)
				}
			}
		}
		for a := range inst.Args {
			arg := &inst.Args[a]
			if arg.Kind == ir.ArgReg {
				v := int(arg.Value)
				if v >= numLocals {
					if mapped, ok := slotMap[v]; ok {
						arg.Value = int64(mapped)
					}
				}
			}
		}
	}

	// Update FrameSlots to the true maximum number of allocated slots.
	if nextSlot > fn.Out.FrameSlots {
		fn.Out.FrameSlots = nextSlot
	} else if nextSlot >= numLocals {
		fn.Out.FrameSlots = nextSlot
	}

	// Rename the register classes: a slot keeps its temps' class, or RegUnknown if
	// temps of different classes share it.
	if fn.RegClass != nil {
		classes := make([]ir.RegClass, fn.Out.FrameSlots)
		copy(classes, fn.RegClass[:min(numLocals, len(fn.RegClass))])
		assigned := make([]bool, len(classes))
		for v, slot := range slotMap {
			c := fn.Class(int64(v))
			if !assigned[slot] {
				classes[slot], assigned[slot] = c, true
			} else if classes[slot] != c {
				classes[slot] = ir.RegUnknown
			}
		}
		fn.RegClass = classes
	}
}

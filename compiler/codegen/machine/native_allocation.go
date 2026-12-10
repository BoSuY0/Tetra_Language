package machine

import (
	"fmt"
	"slices"
	"sort"
	"strconv"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

type NativeRegisterSet struct {
	GPR, XMM               []PhysReg
	Volatile               []PhysReg
	RematerializeConstants bool
	WeightLoopSpills       bool
}

type NativeHome struct {
	Register PhysReg
	Spill    int
}

type NativeAllocation struct {
	Homes        []NativeHome
	Immediates   map[ssair.NativeValue]uint64
	LocalAliases map[ssair.NativeValue]PhysReg
	FrameHomes   map[ssair.NativeValue]int
	SpillSlots   int
	PhiSlots     int
	Saved        []PhysReg
	LocalHomes   map[int]PhysReg
}

type NativeAllocationTrace struct {
	Intervals []Interval
	Liveness  Liveness
}

// AllocateNative builds live intervals from explicit uses, including phi
// operands on CFG edges and values that stay live across blocks.
// Clobbering operations (including calls) constrain the intervals that cross
// them; an operand that dies at the operation can still use a volatile register.
func AllocateNative(
	fn *NativeFunction, registers NativeRegisterSet, clobbers func(*NativeInstruction) bool,
	trace *NativeAllocationTrace,
) (NativeAllocation, error) {
	out := NativeAllocation{Homes: make([]NativeHome, len(fn.Types))}
	saved := make(map[PhysReg]bool)
	gprs := registers.GPR
	if len(fn.HotLocals) != 0 {
		out.LocalHomes = make(map[int]PhysReg)
		gprs = make([]PhysReg, 0, len(registers.GPR))
		for _, reg := range registers.GPR {
			if i := len(out.LocalHomes); i < len(fn.HotLocals) && !slices.Contains(registers.Volatile, reg) {
				out.LocalHomes[fn.HotLocals[i]] = reg
				saved[reg] = true
			} else {
				gprs = append(gprs, reg)
			}
		}
		out.LocalAliases = nativeLocalAliases(fn, out.LocalHomes)
	}
	out.FrameHomes = nativeTransferHomes(fn, out.LocalHomes)
	if registers.RematerializeConstants {
		for _, op := range fn.Ops {
			var bits uint64
			switch op.Encoding.Kind {
			case ir.IRConstI32:
				bits = uint64(uint32(op.Encoding.Imm))
			case ir.IRConstI64, ir.IRConstU32:
				bits = op.Encoding.Imm64
			default:
				continue
			}
			if out.Immediates == nil {
				out.Immediates = make(map[ssair.NativeValue]uint64)
			}
			out.Immediates[op.Defs[0]] = bits
		}
	}
	names := make([]VReg, len(fn.Types))
	intervals := make([]Interval, len(fn.Types))
	defBlock := make([]int, len(fn.Types))
	var weights []uint64
	if registers.WeightLoopSpills {
		weights = nativeBlockWeights(fn)
	}
	touch := func(v ssair.NativeValue, pos int) {
		if _, ok := out.Immediates[v]; ok || out.LocalAliases[v] != "" {
			return
		}
		if _, ok := out.FrameHomes[v]; ok {
			return
		}
		interval := &intervals[v]
		if interval.Reg == "" {
			names[v] = VReg(strconv.Itoa(int(v)))
			*interval = Interval{Reg: names[v], Start: pos, End: pos}
		} else {
			interval.Start = min(interval.Start, pos)
			interval.End = max(interval.End, pos)
		}
	}
	for b, block := range fn.Blocks {
		var weight uint64
		if weights != nil {
			weight = weights[b]
		}
		out.PhiSlots = max(out.PhiSlots, len(block.Params))
		for _, v := range block.Params {
			touch(v, block.Start*2)
			intervals[v].SpillCost += weight
			defBlock[v] = b
		}
		for i := block.Start; i < block.End; i++ {
			op := &fn.Ops[i]
			for arg, v := range op.Uses {
				touch(v, i*2+1)
				if weight != 0 {
					intervals[v].SpillCost += nativeOperandWeight(op, arg, weight)
				}
			}
			for _, v := range op.Defs {
				touch(v, i*2+2)
				intervals[v].SpillCost += weight
				defBlock[v] = b
			}
			if len(op.Defs) == 1 && len(op.Uses) > 0 {
				intervals[op.Defs[0]].Copy = names[op.Uses[0]]
			}
		}
		for _, edge := range block.Edges {
			for _, v := range edge.Args {
				touch(v, block.End*2)
				intervals[v].SpillCost += weight
			}
		}
	}
	liveIn, liveOut := extendNativeLifetimes(fn, defBlock, touch)
	crossesClobber := liveThroughClobbers(fn, names, liveOut, clobbers)
	var gpr, xmm []Interval
	for i, interval := range intervals {
		if interval.Reg == "" {
			continue
		}
		if crossesClobber[i] {
			interval.Avoid = registers.Volatile
		}
		if trace != nil {
			trace.Intervals = append(trace.Intervals, interval)
		}
		switch fn.Types[i] {
		case ssair.TypeF32, ssair.TypeF64:
			xmm = append(xmm, interval)
		default:
			gpr = append(gpr, interval)
		}
	}
	allocate := func(intervals []Interval, regs []PhysReg) error {
		if len(intervals) == 0 {
			return nil
		}
		allocation, err := LinearScan(intervals, regs)
		if err != nil {
			return err
		}
		if weights != nil && len(allocation.Spills) != 0 {
			weighted, err := linearScan(intervals, regs, true)
			if err != nil {
				return err
			}
			if totalSpillCost(intervals, weighted) < totalSpillCost(intervals, allocation) {
				allocation = weighted
			}
		}
		spills := 0
		for _, interval := range intervals {
			v, _ := strconv.Atoi(string(interval.Reg))
			if r, ok := allocation.Assignments[interval.Reg]; ok {
				out.Homes[v] = NativeHome{Register: r, Spill: -1}
				if !slices.Contains(registers.Volatile, r) {
					saved[r] = true
				}
			} else {
				slot := allocation.Spills[interval.Reg]
				out.Homes[v] = NativeHome{Spill: out.SpillSlots + slot}
				spills = max(spills, slot+1)
			}
		}
		out.SpillSlots += spills
		return nil
	}
	if err := allocate(gpr, gprs); err != nil {
		return NativeAllocation{}, err
	}
	if err := allocate(xmm, registers.XMM); err != nil {
		return NativeAllocation{}, err
	}
	for _, regs := range [][]PhysReg{registers.GPR, registers.XMM} {
		for _, r := range regs {
			if saved[r] {
				out.Saved = append(out.Saved, r)
			}
		}
	}
	if trace != nil {
		trace.Liveness = nativeLiveness(fn, names, liveIn, liveOut)
		if err := verifyNativeHomes(trace.Intervals, out); err != nil {
			return NativeAllocation{}, err
		}
	}
	return out, nil
}

// A local in a saved register can supply same-block uses directly until its
// next write. A definition immediately followed by a store to that local can
// also use the local's register.
func nativeLocalAliases(body *NativeFunction, homes map[int]PhysReg) map[ssair.NativeValue]PhysReg {
	if len(homes) == 0 {
		return nil
	}
	uses := make([]localUseRange, len(body.Types))
	record := func(v ssair.NativeValue, pos int) {
		r := &uses[v]
		if r.first == 0 || pos < r.first {
			r.first = pos
		}
		r.last = max(r.last, pos)
	}
	for i, op := range body.Ops {
		for _, v := range op.Defs {
			uses[v].definition = i + 1
		}
		for _, v := range op.Uses {
			record(v, i+1)
		}
	}
	for _, b := range body.Blocks {
		for _, edge := range b.Edges {
			for _, v := range edge.Args {
				record(v, b.End+1)
			}
		}
	}
	aliases := make(map[ssair.NativeValue]PhysReg)
	written := make(map[int]int, len(homes))
	for _, b := range body.Blocks {
		clear(written)
		for i := b.End - 1; i >= b.Start; i-- {
			op := &body.Ops[i]
			switch op.Encoding.Kind {
			case ir.IRStoreLocal:
				slot, v := op.Encoding.Local, op.Uses[0]
				if reg := homes[slot]; reg != "" {
					r := uses[v]
					write := i
					if i > b.Start && r.first > b.Start && r.last <= b.End &&
						(written[slot] == 0 || r.last <= written[slot]) {
						prev := &body.Ops[i-1]
						if len(prev.Defs) == 1 && prev.Defs[0] == v && canWriteLocalRegister(prev) {
							aliases[v] = reg
							write = localArithmeticChain(body, uses, aliases, b.Start, i-1, slot, reg)
						}
					}
					written[slot] = write + 1
				}
			case ir.IRLoadLocal:
				slot, v := op.Encoding.Local, op.Defs[0]
				r := uses[v]
				if reg := homes[slot]; reg != "" && r.first > i+1 && r.last <= b.End &&
					(written[slot] == 0 || r.last <= written[slot]) {
					aliases[v] = reg
				}
			}
		}
	}
	return aliases
}

func canWriteLocalRegister(op *NativeInstruction) bool {
	switch op.Encoding.Kind {
	case ir.IRConstI32, ir.IRConstU32, ir.IRConstI64, ir.IRLoadLocal:
		// The selector can rematerialize a constant or defer the load.
		return false
	default:
		return true
	}
}

func verifyNativeHomes(intervals []Interval, allocation NativeAllocation) error {
	ordered := slices.Clone(intervals)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Start < ordered[j].Start })
	regEnds, slotEnds := map[PhysReg]int{}, map[int]int{}
	for _, interval := range ordered {
		v, _ := strconv.Atoi(string(interval.Reg))
		home := allocation.Homes[v]
		if r := home.Register; r != "" {
			if regEnds[r] > interval.Start || slices.Contains(interval.Avoid, r) {
				return fmt.Errorf("native allocation: value %d cannot use %s", v, r)
			}
			regEnds[r] = interval.End + 1
		} else {
			slot := home.Spill
			if slot < 0 || slot >= allocation.SpillSlots || slotEnds[slot] > interval.Start {
				return fmt.Errorf("native allocation: value %d cannot use spill slot %d", v, slot)
			}
			slotEnds[slot] = interval.End + 1
		}
	}
	return nil
}

type crossBlockValues []map[ssair.NativeValue]bool

func extendNativeLifetimes(
	fn *NativeFunction, defs []int, touch func(ssair.NativeValue, int),
) (crossBlockValues, crossBlockValues) {
	var uses crossBlockValues
	for b, block := range fn.Blocks {
		add := func(v ssair.NativeValue) {
			if defs[v] == b {
				return
			}
			if uses == nil {
				uses = make(crossBlockValues, len(fn.Blocks))
			}
			if uses[b] == nil {
				uses[b] = make(map[ssair.NativeValue]bool)
			}
			uses[b][v] = true
		}
		for i := block.Start; i < block.End; i++ {
			for _, v := range fn.Ops[i].Uses {
				add(v)
			}
		}
		for _, edge := range block.Edges {
			for _, v := range edge.Args {
				add(v)
			}
		}
	}
	if uses == nil {
		return nil, nil
	}
	liveIn, liveOut := uses, make(crossBlockValues, len(fn.Blocks))
	for changed := true; changed; {
		changed = false
		for b := len(fn.Blocks) - 1; b >= 0; b-- {
			for _, edge := range fn.Blocks[b].Edges {
				for v := range liveIn[edge.To] {
					if liveOut[b] == nil {
						liveOut[b] = make(map[ssair.NativeValue]bool)
					}
					liveOut[b][v] = true
					if defs[v] != b && !liveIn[b][v] {
						if liveIn[b] == nil {
							liveIn[b] = make(map[ssair.NativeValue]bool)
						}
						liveIn[b][v], changed = true, true
					}
				}
			}
		}
	}
	for b, block := range fn.Blocks {
		for v := range liveIn[b] {
			touch(v, block.Start*2)
		}
		for v := range liveOut[b] {
			touch(v, block.End*2)
		}
	}
	return liveIn, liveOut
}

func nativeLiveness(fn *NativeFunction, names []VReg, liveIn, liveOut crossBlockValues) Liveness {
	liveness := Liveness{Blocks: make(map[string]BlockLiveness, len(fn.Blocks))}
	for i, b := range fn.Blocks {
		defs, uses, in, out := map[VReg]bool{}, map[VReg]bool{}, map[VReg]bool{}, map[VReg]bool{}
		for _, v := range b.Params {
			defs[names[v]], in[names[v]] = true, true
		}
		for j := b.Start; j < b.End; j++ {
			for _, v := range fn.Ops[j].Uses {
				if !defs[names[v]] {
					uses[names[v]], in[names[v]] = true, true
				}
			}
			for _, v := range fn.Ops[j].Defs {
				defs[names[v]] = true
			}
		}
		for _, e := range b.Edges {
			for _, v := range e.Args {
				out[names[v]] = true
			}
		}
		if liveIn != nil {
			for v := range liveIn[i] {
				in[names[v]] = true
			}
			for v := range liveOut[i] {
				out[names[v]] = true
			}
		}
		liveness.Blocks[strconv.Itoa(i)] = BlockLiveness{
			Use: setToSortedRegs(uses), Def: setToSortedRegs(defs),
			LiveIn: setToSortedRegs(in), LiveOut: setToSortedRegs(out),
		}
	}
	return liveness
}

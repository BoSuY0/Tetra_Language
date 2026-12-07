package ssa

import (
	"math/bits"
	"sort"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/optlevel"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/ssair"
)

type valueKey struct {
	kind ir.IRInstrKind
	imm  int32
	bits uint64
	args [2]ssair.NativeValue
}

// localBlocks identifies private frame slots. A slot that is addressed or
// used implicitly by a runtime operation must stay in memory.
func localBlocks(fn *ssair.NativeFunction) (map[int]int, bool) {
	body := &fn.Source.Body
	if body.Policy.HasBudget || body.Policy.HasConsent || body.RequiresPrivacyContext ||
		body.RequiresMemDomain && len(body.OwnedParams) != 0 {
		return nil, false
	}
	// A slot used by more than one block keeps its stores. Its loads can
	// still reuse the nearest definition in the same block.
	const escaped = -2
	slots := make(map[int]int)
	if body.RequiresMemDomain {
		// An ambient domain argument alone does not make source locals
		// addressable. Preserve all slots that carry hidden authority.
		for i := range body.SourceValueBaseLocal {
			slots[i] = escaped
		}
		slots[body.MemoryDomainLocal] = escaped
		slots[body.AllocatorAuthorityLocal] = escaped
	}
	for i, b := range fn.Blocks {
		for j := range b.Instructions {
			in := fn.Encoding(&b.Instructions[j])
			if in.HasMemoryRawBounds || in.HasAsyncSuspendPoint || in.SurfaceTextIntrinsicV1 != nil ||
				body.RequiresMemDomain && !usesOnlyExplicitLocals(in) {
				return nil, false
			}
			switch in.Kind {
			case ir.IRLoadLocal, ir.IRStoreLocal:
				if old, known := slots[in.Local]; !known {
					slots[in.Local] = i
				} else if old >= 0 && old != i {
					slots[in.Local] = -1
				}
			case ir.IRLocalAddr:
				return nil, false
			case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
				if in.ArgSlots < 0 || in.Local < 0 || in.ArgSlots > fn.Source.Body.LocalSlots-in.Local {
					return nil, false
				}
				for k := 0; k < in.ArgSlots; k++ {
					slots[in.Local+k] = escaped
				}
			case ir.IRCollectionMakeV1, ir.IRCollectionLoadV1, ir.IRCollectionTakeV1,
				ir.IRCollectionPutV1, ir.IRCollectionSwap, ir.IRCollectionTransfer,
				ir.IRCollectionDropPrefix, ir.IRCollectionSlotLive,
				ir.IRMemoryRawAllocateV1, ir.IRMemoryRawBorrowV1, ir.IRMemorySliceU8BorrowV1,
				ir.IRMemoryRawFreeV1, ir.IRReleaseAllocation, ir.IRDropOwned, ir.IRCtxSwitch,
				ir.IRRegionEnter, ir.IRRegionReset, ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16,
				ir.IRRegionMakeSliceI32:
				return nil, false
			}
		}
	}
	return slots, true
}

// A function that carries hidden authority only uses this optimization if
// each instruction accesses its frame through explicit local operands.
func usesOnlyExplicitLocals(in *ir.IRInstr) bool {
	switch in.Kind {
	case ir.IRLoadLocal, ir.IRStoreLocal, ir.IRConstI32, ir.IRConstU32, ir.IRConstI64,
		ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero, ir.IRReturn, ir.IRTrap, ir.IRScalar,
		ir.IRI64FromI32, ir.IRI64FromU32,
		ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
		ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked,
		ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		return true
	default:
		_, ok := ir.LegacyIntegerOperation(in.Kind)
		return ok
	}
}

// preferHotLocals selects still-addressable local values that survived block
// promotion and can stay in one of the frame's saved registers.
func preferHotLocals(fn *ssair.NativeFunction, limit int) {
	private, ok := localBlocks(fn)
	if !ok {
		return
	}
	counts := make(map[int]int)
	depthChange := make([]int, len(fn.Blocks)+1)
	for i, block := range fn.Blocks {
		for _, edge := range block.Edges {
			if edge.To <= i {
				depthChange[edge.To]++
				depthChange[i+1]--
			}
		}
	}
	depth := 0
	for i, block := range fn.Blocks {
		depth += depthChange[i]
		if depth == 0 {
			continue
		}
		weight := 1 << min(depth, 5)
		for j := range block.Instructions {
			in := fn.Encoding(&block.Instructions[j])
			if in.Kind == ir.IRCall {
				// Leave saved registers available for values live across calls.
				limit = min(limit, 4)
			}
			if (in.Kind == ir.IRLoadLocal || in.Kind == ir.IRStoreLocal) && private[in.Local] != -2 {
				counts[in.Local] += weight
			}
		}
	}
	for slot, uses := range counts {
		if uses > 1 {
			fn.HotLocals = append(fn.HotLocals, slot)
		}
	}
	sort.Slice(fn.HotLocals, func(i, j int) bool {
		left, right := fn.HotLocals[i], fn.HotLocals[j]
		if counts[left] == counts[right] {
			return left < right
		}
		return counts[left] > counts[right]
	})
	if len(fn.HotLocals) > limit {
		fn.HotLocals = fn.HotLocals[:limit]
	}
}

func pureValue(in *ir.IRInstr) bool {
	if _, ok := literal(in); ok {
		return true
	}
	if sc, ok := scalarOperation(in); ok {
		return !sc.CanTrap()
	}
	switch in.Kind {
	case ir.IRI64FromI32, ir.IRI64FromU32, ir.IRTestBitI64:
		return true
	default:
		return false
	}
}

func numberDominatedValues(fn *ssair.NativeFunction) {
	if len(fn.Blocks) < 2 {
		return
	}
	flow := ssair.AnalyzeNativeFlow(fn)
	children := make([][]int, len(fn.Blocks))
	for _, b := range flow.Order[1:] {
		p := flow.Immediate[b]
		children[p] = append(children[p], b)
	}
	known := make(map[valueKey]ssair.NativeValue)
	aliases := make([]ssair.NativeValue, len(fn.Types))
	resolve := func(v ssair.NativeValue) ssair.NativeValue {
		for aliases[v] != 0 {
			v = aliases[v]
		}
		return v
	}
	var visit func(int)
	visit = func(i int) {
		b := &fn.Blocks[i]
		type entry struct {
			key valueKey
			old ssair.NativeValue
		}
		var keys []entry
		out := b.Instructions[:0]
		for _, op := range b.Instructions {
			for j, v := range op.Uses {
				op.Uses[j] = resolve(v)
			}
			in := fn.Encoding(&op)
			if len(op.Defs) == 1 && len(op.Uses) <= 2 && op.Effect == ssair.EffectNone && pureValue(in) {
				key := valueKey{kind: in.Kind, imm: in.Imm, bits: in.Imm64}
				copy(key.args[:], op.Uses)
				old := known[key]
				if old != 0 && fn.Types[old] == fn.Types[op.Defs[0]] {
					aliases[op.Defs[0]] = old
					fn.Changed = true
					continue
				}
				keys = append(keys, entry{key, old})
				known[key] = op.Defs[0]
			}
			out = append(out, op)
		}
		b.Instructions = out
		for j := range b.Edges {
			for k, v := range b.Edges[j].Args {
				b.Edges[j].Args[k] = resolve(v)
			}
		}
		for _, child := range children[i] {
			visit(child)
		}
		for j := len(keys) - 1; j >= 0; j-- {
			e := keys[j]
			if e.old != 0 {
				known[e.key] = e.old
			} else {
				delete(known, e.key)
			}
		}
	}
	visit(0)
}

// promoteAndNumber forwards private frame definitions within a block and
// assigns a single value to each equivalent pure expression in that block.
func promoteAndNumber(fn *ssair.NativeFunction, opt Options) {
	slots, canPromote := localBlocks(fn)
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		known := make(map[valueKey]ssair.NativeValue)
		aliases := make(map[ssair.NativeValue]ssair.NativeValue)
		locals := make(map[int]ssair.NativeValue)
		readBeforeStore := make(map[int]bool)
		out := b.Instructions[:0]
		// Inlining can append more instructions than it consumes. Iterate a
		// separate source slice only when that pass is enabled.
		if opt.Resolve != nil && opt.Level.ReleasePasses() {
			out = make([]ssair.NativeInstruction, 0, len(b.Instructions))
		}
		resolve := func(v ssair.NativeValue) ssair.NativeValue {
			for aliases[v] != 0 {
				v = aliases[v]
			}
			return v
		}
		for j := range b.Instructions {
			in := b.Instructions[j]
			raw := fn.Encoding(&in)
			for k, v := range in.Uses {
				in.Uses[k] = resolve(v)
			}
			if canPromote && slots[raw.Local] != -2 {
				switch raw.Kind {
				case ir.IRLoadLocal:
					if v := locals[raw.Local]; v != 0 {
						aliases[in.Defs[0]] = v
						fn.Changed = true
						continue
					}
					readBeforeStore[raw.Local] = true
					locals[raw.Local] = in.Defs[0]
					// This load cannot trap or observe a store through an
					// alias. It can be moved or removed.
					in.Effect, in.MemoryIn, in.MemoryOut = ssair.EffectNone, 0, 0
				case ir.IRStoreLocal:
					locals[raw.Local] = in.Uses[0]
					if slots[raw.Local] == i && !readBeforeStore[raw.Local] {
						fn.Changed = true
						continue
					}
				}
			}
			if raw.Kind == ir.IRCall && opt.Level.ReleasePasses() {
				if replacement, result, ok := inlineCall(fn, in, opt); ok {
					out = append(out, replacement...)
					aliases[in.Defs[0]] = result
					fn.Changed = true
					continue
				}
			}
			if len(in.Defs) == 1 && len(in.Uses) <= 2 && in.Effect == ssair.EffectNone && pureValue(raw) {
				key := valueKey{kind: raw.Kind, imm: raw.Imm, bits: raw.Imm64}
				copy(key.args[:], in.Uses)
				if v, found := known[key]; found && fn.Types[v] == fn.Types[in.Defs[0]] {
					aliases[in.Defs[0]] = v
					fn.Changed = true
					continue
				}
				known[key] = in.Defs[0]
			}
			out = append(out, in)
		}
		b.Instructions = out
		for e := range b.Edges {
			for j, v := range b.Edges[e].Args {
				b.Edges[e].Args[j] = resolve(v)
			}
		}
	}
}

func inlineCall(
	fn *ssair.NativeFunction, call ssair.NativeInstruction, opt Options,
) ([]ssair.NativeInstruction, ssair.NativeValue, bool) {
	in := fn.Encoding(&call)
	if opt.Resolve == nil || in.Name == fn.Source.Body.Name || in.CABI != nil ||
		in.RequiresMemDomain || in.RequiresPrivacyContext || len(call.Defs) != 1 {
		return nil, 0, false
	}
	callee, ok := opt.Resolve(in.Name)
	if !ok || callee.ParamSlots != len(call.Uses) || callee.ReturnSlots != 1 ||
		callee.RequiresMemDomain || callee.RequiresPrivacyContext || callee.Policy.HasBudget ||
		callee.Policy.HasConsent || len(callee.OwnedParams) != 0 {
		return nil, 0, false
	}
	limit := 4 + len(call.Uses)
	switch opt.Level {
	case optlevel.Os:
		limit = 2
	case optlevel.O3:
		limit += 12
	}
	if len(callee.Instrs) > 2*limit+1 {
		return nil, 0, false
	}
	for _, raw := range callee.Instrs {
		switch raw.Kind {
		case ir.IRLoadLocal, ir.IRStoreLocal, ir.IRReturn:
			continue
		}
		if !pureValue(&raw) {
			return nil, 0, false
		}
		limit--
		if limit < 0 {
			return nil, 0, false
		}
	}
	body, err := plir.NativeFromLegalized(callee)
	if err != nil || len(body.Blocks) != 1 {
		return nil, 0, false
	}
	ssa := ssair.NativeFromPLIR(body)
	bindings := make([]ssair.NativeValue, len(ssa.Types))
	locals := make(map[int]ssair.NativeValue)
	for i, v := range call.Uses {
		locals[i] = v
	}
	var cloned []ssair.NativeInstruction
	for _, op := range ssa.Blocks[0].Instructions {
		raw := ssa.Encoding(&op)
		switch raw.Kind {
		case ir.IRLoadLocal:
			v := locals[raw.Local]
			if v == 0 {
				return nil, 0, false
			}
			bindings[op.Defs[0]] = v
		case ir.IRStoreLocal:
			locals[raw.Local] = bindings[op.Uses[0]]
		case ir.IRReturn:
			v := bindings[op.Uses[0]]
			return cloned, v, v != 0
		default:
			uses := make([]ssair.NativeValue, len(op.Uses))
			for i, v := range op.Uses {
				uses[i] = bindings[v]
			}
			v := fn.NewValue(ssa.Types[op.Defs[0]])
			bindings[op.Defs[0]] = v
			cloned = append(cloned, ssair.NativeInstruction{
				Source: call.Source, Replacement: raw, Uses: uses, Defs: []ssair.NativeValue{v},
			})
		}
	}
	return nil, 0, false
}

func reduceStrength(fn *ssair.NativeFunction) {
	constants := make(map[ssair.NativeValue]uint64)
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		out := make([]ssair.NativeInstruction, 0, len(b.Instructions))
		for _, op := range b.Instructions {
			in := fn.Encoding(&op)
			if v, ok := literal(in); ok {
				constants[op.Defs[0]] = v
			}
			sc, ok := scalarOperation(in)
			if ok && (sc.Op == ir.ScalarMul || sc.Op == ir.ScalarDiv || sc.Op == ir.ScalarRem) &&
				sc.Kind.Integer() {
				value, match := constants[op.Uses[1]]
				left := op.Uses[0]
				if !match && sc.Op == ir.ScalarMul {
					value, match = constants[op.Uses[0]]
					left = op.Uses[1]
				}
				value = truncate(value, sc.Kind.Bits())
				if match && bits.OnesCount64(value) == 1 &&
					(sc.Op == ir.ScalarMul || !sc.Kind.Signed()) {
					amount, opcode := uint64(bits.TrailingZeros64(value)), ir.ScalarShl
					if sc.Op == ir.ScalarDiv {
						opcode = ir.ScalarShr
					} else if sc.Op == ir.ScalarRem {
						amount, opcode = value-1, ir.ScalarAnd
					}
					v := fn.NewValue(ssair.TypeU64)
					out = append(out, constantAt(op.Source, in, v, amount))
					shift := ir.ScalarInstruction(opcode, sc.Kind, scalar.U64, in.Pos)
					if opcode == ir.ScalarAnd {
						shift = ir.ScalarInstruction(opcode, sc.Kind, scalar.Invalid, in.Pos)
					}
					op.Replacement, op.Uses = &shift, []ssair.NativeValue{left, v}
					op.Effect, op.MemoryIn, op.MemoryOut = ssair.EffectNone, 0, 0
					fn.Changed = true
				}
			}
			out = append(out, op)
		}
		b.Instructions = out
	}
}

func constantAt(
	source int, in *ir.IRInstr, result ssair.NativeValue, v uint64,
) ssair.NativeInstruction {
	mov := ir.IRInstr{Kind: ir.IRConstI64, Imm64: v, Pos: in.Pos}
	return ssair.NativeInstruction{
		Source: source, Replacement: &mov, Defs: []ssair.NativeValue{result},
	}
}

func markSelfTailCalls(fn *ssair.NativeFunction) {
	source := &fn.Source.Body
	if len(source.OwnedParams) != 0 || source.RequiresMemDomain || source.RequiresPrivacyContext ||
		source.Policy.HasBudget || source.Policy.HasConsent || source.ReturnSlots != 1 {
		return
	}
	// Tail re-entry reuses the physical frame. Only functions whose locals
	// cannot survive through a pointer or an implicit runtime reference qualify.
	slots, safe := localBlocks(fn)
	if !safe {
		return
	}
	for _, state := range slots {
		if state == -2 {
			return
		}
	}
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		n := len(b.Instructions)
		if n < 2 {
			continue
		}
		call, ret := &b.Instructions[n-2], &b.Instructions[n-1]
		in := fn.Encoding(call)
		if in.Kind != ir.IRCall || in.Name != source.Name || in.CABI != nil || in.HasAsyncSuspendPoint ||
			fn.Encoding(ret).Kind != ir.IRReturn || len(call.Uses) != source.ParamSlots ||
			len(call.Defs) != 1 || len(ret.Uses) != 1 || call.Defs[0] != ret.Uses[0] {
			continue
		}
		call.TailSelf = true
		b.Instructions = b.Instructions[:n-1]
		fn.Changed = true
	}
}

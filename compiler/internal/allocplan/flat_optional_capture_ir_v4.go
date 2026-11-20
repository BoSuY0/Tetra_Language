package allocplan

import (
	"slices"

	"tetra_language/compiler/internal/ir"
)

func (p *Plan) BindFlatOptionalCaptureLocalsV4(mappings []FlatOptionalCaptureLocalsV4) error {
	if len(mappings) != len(p.flatOptionalCapturesV4) {
		return flatOptionalErrorV4("", "missing or extra local mappings")
	}
	for i := range p.flatOptionalCapturesV4 {
		row := &p.flatOptionalCapturesV4[i]
		for _, mapping := range mappings {
			if mapping.Function != row.function {
				continue
			}
			if row.mapped || mapping.Bindings != row.locals.Bindings || mapping.Backing < 0 {
				return flatOptionalErrorV4(row.function, "invalid backing mapping")
			}
			used := map[int]bool{mapping.Backing: true, mapping.Backing + 1: true}
			for i, token := range mapping.Tokens {
				if mapping.Bindings[i] == "" {
					if token != 0 {
						return flatOptionalErrorV4(row.function, "mapping for absent capture token")
					}
					continue
				}
				if token < 0 || used[token] {
					return flatOptionalErrorV4(row.function, "invalid token mapping")
				}
				used[token] = true
			}
			row.locals, row.mapped = mapping, true
		}
		if !row.mapped {
			return flatOptionalErrorV4(row.function, "missing local mapping")
		}
	}
	return nil
}

func VerifyFlatOptionalCaptureIRV4(p *Plan, prog *ir.IRProgram) error {
	if !p.HasFlatOptionalCapturesV4() {
		return nil
	}
	for _, row := range p.flatOptionalCapturesV4 {
		var found bool
		var seen [2]bool
		if prog != nil {
			for i := range prog.Funcs {
				fn := &prog.Funcs[i]
				for index, producer := range row.producers {
					if producer.callee == "" || fn.Name != producer.callee {
						continue
					}
					if seen[index] || !producer.matches(fn) {
						return flatOptionalErrorV4(row.function, "IR disagrees with planned member producer")
					}
					seen[index] = true
				}
				if fn.Name != row.function {
					continue
				}
				if found || !row.mapped || !row.matches(fn) {
					return flatOptionalErrorV4(row.function, "IR disagrees with planned guarded slot capture")
				}
				found = true
			}
		}
		if !found || !seen[0] || row.producers[1].callee != "" && !seen[1] {
			return flatOptionalErrorV4(row.function, "missing backing or member producer IR")
		}
	}
	return nil
}

func (row flatOptionalProducerV4) matches(fn *ir.IRFunc) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.RequiresMemDomain || fn.ParamSlots != 2 ||
		fn.ReturnSlots != 3 || fn.LogicalCallABIDigest != row.abi ||
		len(fn.Instrs) < 4 || fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 {
		return false
	}
	end := len(fn.Instrs)
	alloc, token, ret := &fn.Instrs[end-3], &fn.Instrs[end-2], &fn.Instrs[end-1]
	var none ir.IRReleasePlanRefV1
	owner := alloc.OwnerTokenLocal
	if alloc.Kind != ir.IRMakeSliceU8 || alloc.ReleasePlan != row.allocate ||
		!alloc.HasOwnerToken || owner < 2 || owner >= fn.LocalSlots ||
		alloc.ReleaseProducePlan != none || alloc.ReleaseTransferPlan != none || alloc.ReleaseConsumePlan != none ||
		alloc.OwnershipDomain != ir.IROwnershipDomainHeap ||
		alloc.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
		!alloc.RequiresMemDomain || alloc.MemoryDomainLocal != fn.MemoryDomainLocal ||
		alloc.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal ||
		token.Kind != ir.IRLoadLocal || token.Local != owner || token.HasReleaseAuthorityV1() ||
		ret.Kind != ir.IRReturn || ret.ReleaseTransferPlan != row.handoff ||
		!ret.HasOwnerToken || ret.OwnerTokenLocal != owner ||
		ret.ReleasePlan != none || ret.ReleaseProducePlan != none || ret.ReleaseConsumePlan != none {
		return false
	}
	var value int32
	onStack := false
	locals := map[int]int32{}
	for i := range fn.Instrs[:end-3] {
		op := &fn.Instrs[i]
		if op.HasReleaseAuthorityV1() {
			return false
		}
		switch op.Kind {
		case ir.IRConstI32:
			if onStack {
				return false
			}
			value, onStack = int32(op.Imm), true
		case ir.IRStoreLocal:
			if !onStack || op.Local < 2 || op.Local >= fn.LocalSlots {
				return false
			}
			locals[op.Local], onStack = value, false
		case ir.IRLoadLocal:
			cached, ok := locals[op.Local]
			if onStack || !ok {
				return false
			}
			value, onStack = cached, true
		default:
			return false
		}
	}
	return onStack && value == row.size
}

type flatOptionalValueV4 struct {
	kind    uint8
	literal int32
}

const (
	flatOptionalUnknownV4 uint8 = iota
	flatOptionalLiteralV4
	flatOptionalBackingV4
	flatOptionalBackingTokenV4
	flatOptionalMemberV4
	flatOptionalMemberTokenV4
	flatOptionalMemDomainV4
	flatOptionalAllocatorV4
	flatOptionalBoolParamV4
	flatOptionalIncomingMemberV4
	flatOptionalIncomingTokenV4
)

type flatOptionalPhaseV4 uint8

const (
	flatOptionalEntryV4 flatOptionalPhaseV4 = iota
	flatOptionalMadeV4
	flatOptionalMemberReturnedV4
	flatOptionalMemberMovedV4
	flatOptionalPresentBornV4
	flatOptionalPresentStoredV4
	flatOptionalIncomingReturnedV4
	flatOptionalIncomingMovedV4
	flatOptionalSecondBornV4
	flatOptionalSecondStoredV4
	flatOptionalContentsDroppedV4
	flatOptionalBackingReleasedV4
	flatOptionalReturnedV4
)

func (row flatOptionalCaptureV4) matches(fn *ir.IRFunc) bool {
	mapping := row.locals
	domain, authority := fn.MemoryDomainLocal, fn.AllocatorAuthorityLocal
	params := 2
	if row.conditional {
		params++
	}
	if row.conditional || row.retirement.InitialPutID != "" {
		if fn.SourceValueBaseLocal != 2 || domain != 0 || authority != 1 ||
			fn.RequiresPrivacyContext || fn.LogicalCallABIDigest != row.callerABI ||
			fn.CallABIDigest != row.callerPhysicalABI || len(fn.OwnedParams) != 0 {
			return false
		}
	}
	if !fn.ExplicitMemoryRuntimeV2 || !fn.RequiresMemDomain || fn.ParamSlots != params ||
		fn.ReturnSlots != 1 || domain < 0 || authority < 0 || authority == domain ||
		domain >= fn.ParamSlots || authority >= fn.ParamSlots ||
		mapping.Backing < fn.ParamSlots || mapping.Backing >= fn.LocalSlots-1 {
		return false
	}
	for i, token := range mapping.Tokens {
		if mapping.Bindings[i] == "" && token == 0 {
			continue
		}
		if token < fn.ParamSlots || token >= fn.LocalSlots {
			return false
		}
	}
	labels := map[int]int{}
	for i, op := range fn.Instrs {
		if op.Kind == ir.IRLabel {
			if _, duplicate := labels[op.Label]; duplicate {
				return false
			}
			labels[op.Label] = i
		}
	}
	passed := make([]bool, len(fn.Instrs))
	cleanup := -1
	if !row.matchesPath(fn, labels, passed, true, &cleanup) ||
		row.conditional && !row.matchesPath(fn, labels, passed, false, &cleanup) {
		return false
	}
	for i, visited := range passed {
		if !visited && fn.Instrs[i].HasReleaseAuthorityV1() {
			return false
		}
	}
	return true
}

func (row flatOptionalCaptureV4) matchesPath(
	fn *ir.IRFunc, labels map[int]int, passed []bool, present bool, cleanup *int,
) bool {
	mapping := row.locals
	domain, authority := fn.MemoryDomainLocal, fn.AllocatorAuthorityLocal
	locals := make([]flatOptionalValueV4, fn.LocalSlots)
	locals[domain].kind, locals[authority].kind = flatOptionalMemDomainV4, flatOptionalAllocatorV4
	atom := func(kind uint8) flatOptionalValueV4 { return flatOptionalValueV4{kind: kind} }
	number := func(value int32) flatOptionalValueV4 {
		return flatOptionalValueV4{kind: flatOptionalLiteralV4, literal: value}
	}
	if row.conditional {
		locals[fn.SourceValueBaseLocal] = atom(flatOptionalBoolParamV4)
	}
	pointer, backingToken := atom(flatOptionalBackingV4), atom(flatOptionalBackingTokenV4)
	member, memberToken := atom(flatOptionalMemberV4), atom(flatOptionalMemberTokenV4)
	memberLength := number(row.producers[0].size)
	incoming := atom(flatOptionalIncomingMemberV4)
	incomingToken := atom(flatOptionalIncomingTokenV4)
	incomingLength := number(row.producers[1].size)
	hasIncoming := row.producers[1].callee != ""
	secondPayload, secondToken := [3]flatOptionalValueV4{number(0), number(0), number(0)}, number(0)
	if hasIncoming {
		secondPayload = [3]flatOptionalValueV4{incoming, incomingLength, number(1)}
		secondToken = incomingToken
	}
	length := number(row.length)
	inRange := func(local int) bool { return local >= 0 && local < len(locals) }
	backingLive := func() bool {
		return locals[mapping.Backing] == pointer && locals[mapping.Backing+1] == length &&
			locals[mapping.Tokens[0]] == backingToken
	}
	mem := func(op *ir.IRInstr) bool {
		return op.RequiresMemDomain && op.MemoryDomainLocal == domain &&
			op.AllocatorAuthorityLocal == authority &&
			locals[domain].kind == flatOptionalMemDomainV4 && locals[authority].kind == flatOptionalAllocatorV4
	}
	isToken := func(op *ir.IRInstr, local int) bool {
		return op.HasOwnerToken && op.OwnerTokenLocal == local
	}
	layout := func(op *ir.IRInstr) bool {
		guard := op.CollectionOptionalV4
		return ir.ValidateCollectionOptionalInstructionV4(*op) == nil &&
			guard.ValueBytes == 24 && guard.TagOffset == 16 && guard.FilledOffset == 24 &&
			guard.Stride == 48 && guard.PresentValue == 1 &&
			slices.Equal(guard.Leaves, []ir.CollectionOptionalLeafV4{row.layout}) &&
			op.CollectionEnumV7 == nil && op.CollectionNestedV7 == nil &&
			len(op.CollectionIslandLeavesV12) == 0
	}
	var stack []flatOptionalValueV4
	pop := func() flatOptionalValueV4 {
		value := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return value
	}
	stage := flatOptionalEntryV4
	selected := !row.conditional
	var none ir.IRReleasePlanRefV1
	retirement := row.retirement
	replaces := retirement.InitialPutID != ""
	var resident struct {
		payload [3]flatOptionalValueV4
		token   flatOptionalValueV4
		put     ir.IRReleasePlanRefV1
	}
	retired := false
	for pc := 0; pc < len(fn.Instrs); pc++ {
		op := &fn.Instrs[pc]
		passed[pc] = true
		primary, produce, transfer := none, none, none
		owner := -1
		switch op.Kind {
		case ir.IRConstI32:
			stack = append(stack, number(int32(op.Imm)))
		case ir.IRLoadLocal:
			if !inRange(op.Local) {
				return false
			}
			if op.ReleaseTransferPlan != none {
				if op.ReleaseLeafPath != "" || op.ReleaseLeafDescriptor != "" {
					return false
				}
				switch {
				case stage == flatOptionalMemberReturnedV4 && op.Local == mapping.Tokens[1] &&
					locals[op.Local] == memberToken:
					transfer, owner, stage = row.producers[0].move, op.Local, flatOptionalMemberMovedV4
				case hasIncoming && stage == flatOptionalIncomingReturnedV4 &&
					op.Local == mapping.Tokens[4] && locals[op.Local] == incomingToken:
					transfer, owner, stage = row.producers[1].move, op.Local, flatOptionalIncomingMovedV4
				default:
					return false
				}
			}
			stack = append(stack, locals[op.Local])
		case ir.IRStoreLocal:
			if !inRange(op.Local) || len(stack) == 0 {
				return false
			}
			value := pop()
			if op.ReleaseProducePlan != none {
				switch {
				case stage == flatOptionalMemberMovedV4 && op.Local == mapping.Tokens[2] && value == memberToken:
					produce, owner, stage = row.birth[0], op.Local, flatOptionalPresentBornV4
				case hasIncoming && stage == flatOptionalIncomingMovedV4 &&
					op.Local == mapping.Tokens[3] && value == incomingToken:
					produce, owner, stage = row.birth[1], op.Local, flatOptionalSecondBornV4
				case !hasIncoming && ((!row.conditional && stage == flatOptionalPresentStoredV4) ||
					(row.conditional && selected && !present && stage == flatOptionalMadeV4)) &&
					op.Local == mapping.Tokens[3] && value == number(0):
					produce, owner, stage = row.birth[1], op.Local, flatOptionalSecondBornV4
				default:
					return false
				}
				if op.ReleaseLeafPath != row.leafPath ||
					op.ReleaseLeafDescriptor != row.producers[0].member.DescriptorID {
					return false
				}
			}
			locals[op.Local] = value
		case ir.IRCollectionMakeV1:
			if stage != flatOptionalEntryV4 || len(stack) != 1 || pop() != length || !layout(op) || !mem(op) ||
				op.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
				op.OwnershipDomain != ir.IROwnershipDomainHeap {
				return false
			}
			primary, owner, stage = row.make, mapping.Tokens[0], flatOptionalMadeV4
			locals[owner] = backingToken
			stack = append(stack, pointer, length)
		case ir.IRCall:
			i := 0
			if hasIncoming && stage == flatOptionalPresentStoredV4 {
				i = 1
			} else if stage != flatOptionalMadeV4 || !selected || !present {
				return false
			}
			producer := row.producers[i]
			if !backingLive() || op.Name != producer.callee || op.LogicalCallABIDigest != producer.abi ||
				op.ArgSlots != 2 || op.RetSlots != 3 || len(stack) != 2 ||
				stack[0].kind != flatOptionalMemDomainV4 || stack[1].kind != flatOptionalAllocatorV4 {
				return false
			}
			produce, owner = producer.member, mapping.Tokens[[2]int{1, 4}[i]]
			if i == 1 {
				stage = flatOptionalIncomingReturnedV4
				stack = append(stack[:0], incoming, incomingLength, incomingToken)
			} else {
				stage = flatOptionalMemberReturnedV4
				stack = append(stack[:0], member, memberLength, memberToken)
			}
		case ir.IRCollectionPutV1:
			if stage != flatOptionalPresentBornV4 && stage != flatOptionalSecondBornV4 ||
				len(stack) != 3 || !layout(op) ||
				!op.CollectionPutEmptyOnly && !mem(op) || !backingLive() {
				return false
			}
			i := 0
			if stage == flatOptionalSecondBornV4 {
				i = 1
			}
			slot := pop()
			if slot != number(row.slots[i]) || pop() != length || pop() != pointer ||
				!slices.Equal(op.CollectionTokenLocals, []int{mapping.Tokens[2+i]}) ||
				len(op.CollectionValueLocals) != 3 || !inRange(op.CollectionAddressLocal) ||
				op.CollectionAddressLocal <= mapping.Backing+1 ||
				slices.Contains(mapping.Tokens[:], op.CollectionAddressLocal) {
				return false
			}
			expected := [3]flatOptionalValueV4{member, memberLength, number(1)}
			wantToken := memberToken
			if i == 1 {
				expected, wantToken = secondPayload, secondToken
			}
			used := map[int]bool{op.CollectionAddressLocal: true, mapping.Tokens[2+i]: true}
			var payload [3]flatOptionalValueV4
			for j, local := range op.CollectionValueLocals {
				if !inRange(local) || used[local] || locals[local] != expected[j] {
					return false
				}
				used[local] = true
				payload[j] = locals[local]
			}
			token := locals[mapping.Tokens[2+i]]
			if token != wantToken {
				return false
			}
			if replaces {
				if slot != number(retirement.Slot) || retired {
					return false
				}
				if i == 0 {
					if resident.put != none {
						return false
					}
				} else {
					if op.CollectionPutEmptyOnly || !mem(op) ||
						resident.put != row.put[0] || resident.put.ActionID != retirement.InitialPutID ||
						resident.payload != [3]flatOptionalValueV4{member, memberLength, number(1)} ||
						resident.token != memberToken {
						return false
					}
					retired = true
				}
				resident.payload, resident.token, resident.put = payload, token, op.ReleaseTransferPlan
			}
			locals[mapping.Tokens[2+i]] = number(0)
			locals[op.CollectionAddressLocal] = flatOptionalValueV4{}
			transfer, stage = row.put[i], stage+1
		case ir.IRDropOwned, ir.IRReleaseAllocation:
			if len(stack) == 0 || stack[len(stack)-1] != pointer || !backingLive() ||
				!mem(op) || op.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
				op.OwnershipDomain != ir.IROwnershipDomainHeap || op.LayoutID != "layout:owned-allocation:v2" {
				return false
			}
			next := flatOptionalBackingReleasedV4
			if op.Kind == ir.IRDropOwned {
				base := op.CollectionBaseLocal
				want := flatOptionalSecondStoredV4
				if row.conditional && present {
					want = flatOptionalPresentStoredV4
				}
				if stage != want || !layout(op) ||
					op.CollectionLengthLocal != mapping.Backing+1 ||
					base <= mapping.Backing+1 || base >= fn.LocalSlots-2 ||
					op.CollectionIndexLocal != base+1 || op.CollectionAddressLocal != base+2 ||
					(*cleanup >= 0 && *cleanup != pc) {
					return false
				}
				if replaces && (!retired || resident.put != row.put[1] ||
					resident.token != secondToken || resident.payload != secondPayload) {
					return false
				}
				*cleanup = pc
				next = flatOptionalContentsDroppedV4
				for _, token := range mapping.Tokens {
					if token >= base && token <= base+2 {
						return false
					}
				}
			} else if stage != flatOptionalContentsDroppedV4 || pc == 0 ||
				fn.Instrs[pc-1].Kind != ir.IRDropOwned ||
				op.CollectionOptionalV4 != nil || op.CollectionStride != 0 {
				return false
			} else {
				pop()
				locals[mapping.Tokens[0]] = number(0)
			}
			primary, owner, stage = row.drop, mapping.Tokens[0], next
		case ir.IRSubI32:
			if len(stack) < 2 {
				return false
			}
			right, left := pop(), pop()
			if right.kind != flatOptionalLiteralV4 || left.kind != flatOptionalLiteralV4 {
				return false
			}
			stack = append(stack, number(left.literal-right.literal))
		case ir.IRLabel:
		case ir.IRJmp, ir.IRJmpIfZero:
			destination, ok := labels[op.Label]
			if !ok || destination <= pc {
				return false
			}
			take := true
			if op.Kind == ir.IRJmpIfZero {
				if len(stack) == 0 {
					return false
				}
				condition := pop()
				switch condition.kind {
				case flatOptionalBoolParamV4:
					if selected || stage != flatOptionalMadeV4 || len(stack) != 0 || !backingLive() {
						return false
					}
					selected, take = true, !present
				case flatOptionalLiteralV4:
					take = condition.literal == 0
				default:
					return false
				}
			}
			if take {
				pc = destination - 1
			}
		case ir.IRReturn:
			if stage != flatOptionalBackingReleasedV4 || len(stack) != 1 ||
				stack[0] != number(row.result) || pc != len(fn.Instrs)-1 {
				return false
			}
			stage = flatOptionalReturnedV4
		default:
			return false
		}
		if op.ReleasePlan != primary || op.ReleaseProducePlan != produce ||
			op.ReleaseTransferPlan != transfer || op.ReleaseConsumePlan != none ||
			op.HasConsumeOwnerToken || len(op.IslandResultPlansV2) != 0 ||
			(owner < 0 && op.HasOwnerToken || owner >= 0 && !isToken(op, owner)) ||
			(produce != row.birth[0] && produce != row.birth[1] &&
				(op.ReleaseLeafPath != "" || op.ReleaseLeafDescriptor != "")) {
			return false
		}
	}
	return stage == flatOptionalReturnedV4
}

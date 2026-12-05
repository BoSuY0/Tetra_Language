package allocplan

import (
	"maps"
	"math"
	"slices"

	"tetra_language/compiler/internal/frontend"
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
			if row.mapped || !slices.Equal(mapping.Bindings, row.locals.Bindings) ||
				len(mapping.Tokens) != len(mapping.Bindings) || mapping.Backing < 0 {
				return flatOptionalErrorV4(row.function, "invalid backing mapping")
			}
			used := map[int]bool{mapping.Backing: true, mapping.Backing + 1: true}
			if row.takeSite.id != "" {
				if mapping.Taken <= 0 || mapping.Taken > math.MaxInt-2 {
					return flatOptionalErrorV4(row.function, "invalid taken local mapping")
				}
				for offset := range 3 {
					local := mapping.Taken + offset
					if used[local] {
						return flatOptionalErrorV4(row.function, "overlapping taken local mapping")
					}
					used[local] = true
				}
			}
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
			row.locals.Backing, row.locals.Tokens = mapping.Backing, slices.Clone(mapping.Tokens)
			row.locals.Taken = mapping.Taken
			row.mapped = true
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
	byName := map[string]*ir.IRFunc{}
	if prog != nil {
		for i := range prog.Funcs {
			fn := &prog.Funcs[i]
			if _, duplicate := byName[fn.Name]; duplicate {
				byName[fn.Name] = nil
			} else {
				byName[fn.Name] = fn
			}
		}
	}
	type producerProof struct {
		name, abi, physicalABI string
		size                   int32
		allocate, handoff      ir.IRReleasePlanRefV1
	}
	seen := map[producerProof]bool{}
	for _, row := range p.flatOptionalCapturesV4 {
		for _, step := range row.steps {
			producer := step.producer
			key := producerProof{
				producer.callee, producer.abi, producer.physicalABI,
				producer.size, producer.allocate, producer.handoff,
			}
			if producer.callee == "" || seen[key] {
				continue
			}
			fn := byName[producer.callee]
			if fn == nil || !producer.matches(fn) {
				return flatOptionalErrorV4(row.function, "IR disagrees with planned member producer")
			}
			seen[key] = true
		}
		fn := byName[row.function]
		if fn == nil || !row.mapped || !row.matches(fn) {
			return flatOptionalErrorV4(row.function, "IR disagrees with planned guarded slot capture")
		}
	}
	return nil
}

func (row flatOptionalProducerV4) matches(fn *ir.IRFunc) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.RequiresMemDomain || fn.ParamSlots != 2 ||
		fn.ReturnSlots != 3 || fn.LogicalCallABIDigest != row.abi ||
		fn.CallABIDigest != row.physicalABI || fn.RequiresPrivacyContext ||
		fn.SourceValueBaseLocal != 2 || len(fn.OwnedParams) != 0 ||
		len(fn.Instrs) < 4 || fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 {
		return false
	}
	end := len(fn.Instrs)
	alloc, token, ret := &fn.Instrs[end-3], &fn.Instrs[end-2], &fn.Instrs[end-1]
	var none ir.IRReleasePlanRefV1
	owner := alloc.OwnerTokenLocal
	if alloc.Kind != ir.IRMakeSliceU8 || alloc.ReleasePlan != row.allocate ||
		!alloc.HasOwnerToken || owner < 2 || owner >= fn.LocalSlots ||
		alloc.ReleaseProducePlan != none || alloc.ReleaseTransferPlan != none ||
		alloc.ReleaseConsumePlan != none ||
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
	step    int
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
	flatOptionalObservedTagV4
	flatOptionalObservedLengthV4
	flatOptionalInactiveViewV4
	flatOptionalScalarDefaultV4
	flatOptionalSelectedIndexV4
	flatOptionalTakenTagV4
	flatOptionalMemberLengthV4
	flatOptionalProjectedLengthV4
)

type flatOptionalPhaseV4 uint8

const (
	flatOptionalEntryV4 flatOptionalPhaseV4 = iota
	flatOptionalReadyV4
	flatOptionalMemberReturnedV4
	flatOptionalMemberMovedV4
	flatOptionalSlotBornV4
	flatOptionalObservedV4
	flatOptionalTakenV4
	flatOptionalTakenGuardedV4
	flatOptionalTakenDroppedV4
	flatOptionalTakenReleasedV4
	flatOptionalContentsDroppedV4
	flatOptionalBackingReleasedV4
	flatOptionalReturnedV4
)

type flatOptionalReplaySitesV4 struct {
	choice, read, guard, take, refill, takenCleanup, cleanup int
}

func bindFlatOptionalReplaySiteV4(site *int, pc int) bool {
	if *site >= 0 && *site != pc {
		return false
	}
	*site = pc
	return true
}

func (row flatOptionalCaptureV4) matches(fn *ir.IRFunc) bool {
	mapping := row.locals
	domain, authority := fn.MemoryDomainLocal, fn.AllocatorAuthorityLocal
	params := 2
	hasBool := row.conditional || row.read.choiceGuard != "" || row.takeSite.choiceGuard != ""
	if hasBool {
		params++
	}
	if row.callerABI != "" {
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
	if row.takeSite.id != "" &&
		(mapping.Taken < fn.ParamSlots || mapping.Taken >= fn.LocalSlots-2) {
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
	takes := 0
	for i, op := range fn.Instrs {
		if op.Kind == ir.IRCollectionTakeV1 {
			takes++
		}
		if op.Kind == ir.IRLabel {
			if _, duplicate := labels[op.Label]; duplicate {
				return false
			}
			labels[op.Label] = i
		}
	}
	if row.takeSite.id != "" && takes != 1 {
		return false
	}
	passed := make([]bool, len(fn.Instrs))
	sites := flatOptionalReplaySitesV4{
		choice: -1, read: -1, guard: -1, take: -1, refill: -1, takenCleanup: -1, cleanup: -1,
	}
	if !row.matchesPath(fn, labels, passed, true, &sites) ||
		hasBool && !row.matchesPath(fn, labels, passed, false, &sites) {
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
	fn *ir.IRFunc, labels map[int]int, passed []bool, onTrue bool, sites *flatOptionalReplaySitesV4,
) bool {
	mapping := row.locals
	domain, authority := fn.MemoryDomainLocal, fn.AllocatorAuthorityLocal
	locals := make([]flatOptionalValueV4, fn.LocalSlots)
	locals[domain].kind, locals[authority].kind = flatOptionalMemDomainV4, flatOptionalAllocatorV4
	atom := func(kind uint8) flatOptionalValueV4 { return flatOptionalValueV4{kind: kind} }
	number := func(value int32) flatOptionalValueV4 {
		return flatOptionalValueV4{kind: flatOptionalLiteralV4, literal: value}
	}
	taking := row.takeSite.id != ""
	choiceGuard, targets := row.read.choiceGuard, row.read.targets
	if taking {
		choiceGuard, targets = row.takeSite.choiceGuard, row.takeSite.targets
	}
	choosing := choiceGuard != "" && !row.conditional
	choosingTake := taking && choosing
	conditionalTake := taking && row.conditional
	if row.conditional || choosing {
		locals[fn.SourceValueBaseLocal] = atom(flatOptionalBoolParamV4)
	}
	pointer, backingToken := atom(flatOptionalBackingV4), atom(flatOptionalBackingTokenV4)
	tokenLocals := make(map[int]bool, len(mapping.Tokens))
	for i, token := range mapping.Tokens {
		if mapping.Bindings[i] != "" {
			tokenLocals[token] = true
		}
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
			locals[domain].kind == flatOptionalMemDomainV4 && locals[authority].kind ==
			flatOptionalAllocatorV4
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
	var slots flatOptionalSlotsV4
	var memberRef ir.IRReleasePlanRefV1
	var resident [3]flatOptionalValueV4
	var residentToken, takenIndex flatOptionalValueV4
	takenToken, takenSkip := -1, -1
	takenReadJoin := -1
	takenProjected := false
	if taking {
		dest := slices.Index(mapping.Bindings, row.take.BindingID)
		if dest < 0 {
			return false
		}
		takenToken = mapping.Tokens[dest]
	}
	takenLive := func() bool {
		return locals[mapping.Taken] == resident[0] &&
			locals[mapping.Taken+1] == resident[1] && locals[mapping.Taken+2] == resident[2] &&
			locals[takenToken] == residentToken
	}
	reading := row.read.source != ""
	readGuarded := false
	choiceTaken := false
	var noStep flatOptionalStepV4
	path, cursor, end := 0, 0, len(row.steps)
	if row.conditional {
		end = 1
		if !onTrue {
			path, cursor, end = 1, 1, 2
		}
	}
	target := targets[0]
	if (choosing || conditionalTake) && !onTrue {
		target = targets[1]
		if choosingTake {
			path = 1
		}
	}
	wantIndex := number(target.index)
	if choosing {
		wantIndex.kind, wantIndex.step = flatOptionalSelectedIndexV4, target.step
	}
	takeAt := end
	if row.refill.TakeID != "" {
		if row.conditional {
			end = len(row.steps)
		} else {
			takeAt--
		}
	}
	plannedSlots := row.terminalSlots[path]
	takingNone := taking && plannedSlots.moved.source.kind == flatOptionalSlotNoneV4
	plannedRead := plannedSlots.cells[target.index]
	for pc := 0; pc < len(fn.Instrs); pc++ {
		op := &fn.Instrs[pc]
		passed[pc] = true
		primary, produce, transfer := none, none, none
		owner := -1
		leafRef := false
		step := &noStep
		if cursor < end {
			step = &row.steps[cursor]
		}
		producer := &step.producer
		transition := step.transitions[path]
		refill := transition.afterTake != none
		member := flatOptionalValueV4{kind: flatOptionalMemberV4, step: cursor}
		memberToken := flatOptionalValueV4{kind: flatOptionalMemberTokenV4, step: cursor}
		memberLength := number(producer.size)
		if row.takenGuard != "" {
			memberLength.kind, memberLength.step = flatOptionalMemberLengthV4, cursor
		}
		switch op.Kind {
		case ir.IRConstI32:
			value := number(int32(op.Imm))
			if choosing {
				source := frontend.FormatPos(op.Pos)
				for _, alternative := range targets {
					if source == alternative.source {
						if value.literal != alternative.index {
							return false
						}
						value.kind, value.step = flatOptionalSelectedIndexV4, alternative.step
					}
				}
			}
			if reading && (row.conditional || plannedRead.kind == flatOptionalSlotNoneV4) &&
				frontend.FormatPos(op.Pos) == row.read.defaultSource {
				if value.literal != row.read.defaultValue {
					return false
				}
				value.kind = flatOptionalScalarDefaultV4
			}
			if takingNone && frontend.FormatPos(op.Pos) == row.takenDefaultAt {
				if value.literal != row.takenDefault {
					return false
				}
				value.kind = flatOptionalScalarDefaultV4
			}
			stack = append(stack, value)
		case ir.IRLoadLocal:
			if !inRange(op.Local) {
				return false
			}
			value := locals[op.Local]
			if row.takenProjection != "" && frontend.FormatPos(op.Pos) == row.takenProjection {
				if takenReadJoin < 0 || pc >= takenReadJoin || takenProjected || cursor != end ||
					stage != flatOptionalTakenV4 || value != resident[1] ||
					value.kind != flatOptionalMemberLengthV4 {
					return false
				}
				value.kind = flatOptionalProjectedLengthV4
				takenProjected = true
			}
			if value.kind == flatOptionalInactiveViewV4 ||
				value.kind == flatOptionalObservedLengthV4 && !readGuarded {
				return false
			}
			if op.ReleaseTransferPlan != none {
				if stage != flatOptionalMemberReturnedV4 ||
					op.Local != mapping.Tokens[step.memberAt] || locals[op.Local] != memberToken {
					return false
				}
				transfer, owner, stage = producer.move, op.Local, flatOptionalMemberMovedV4
			}
			stack = append(stack, value)
		case ir.IRStoreLocal:
			if !inRange(op.Local) || len(stack) == 0 {
				return false
			}
			value := pop()
			if op.ReleaseProducePlan != none {
				if cursor == end || !selected || op.Local != mapping.Tokens[step.guardedAt] ||
					!(producer.callee == "" && stage == flatOptionalReadyV4 && value == number(0) ||
						producer.callee != "" && stage == flatOptionalMemberMovedV4 && value == memberToken) ||
					op.ReleaseLeafPath != row.leafPath || op.ReleaseLeafDescriptor != row.leafDescriptor {
					return false
				}
				leafRef = true
				produce, owner, stage = step.birth, op.Local, flatOptionalSlotBornV4
			}
			locals[op.Local] = value
		case ir.IRCollectionMakeV1:
			if stage != flatOptionalEntryV4 || len(stack) != 1 || !layout(op) || !mem(op) ||
				op.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
				op.OwnershipDomain != ir.IROwnershipDomainHeap {
				return false
			}
			extent := pop()
			if extent != length || extent.literal <= 0 {
				return false
			}
			primary, owner, stage = row.make, mapping.Tokens[0], flatOptionalReadyV4
			slots = flatOptionalSlotsV4{
				backing: op.ReleasePlan.BindingID, length: extent.literal,
			}
			locals[owner] = backingToken
			stack = append(stack, pointer, extent)
		case ir.IRCall:
			wantStage := flatOptionalReadyV4
			if refill {
				wantStage = flatOptionalTakenV4
				if !takenLive() || slots.moved != plannedSlots.moved {
					return false
				}
			}
			if stage != wantStage || !selected || cursor == end || producer.callee == "" ||
				!backingLive() || op.Name != producer.callee || op.LogicalCallABIDigest != producer.abi ||
				op.CallABIDigest != producer.physicalABI ||
				op.ArgSlots != 2 || op.RetSlots != 3 || len(stack) != 2 ||
				stack[0].kind != flatOptionalMemDomainV4 || stack[1].kind != flatOptionalAllocatorV4 {
				return false
			}
			produce, owner = producer.member, mapping.Tokens[step.memberAt]
			stage = flatOptionalMemberReturnedV4
			memberRef = op.ReleaseProducePlan
			stack = append(stack[:0], member, memberLength, memberToken)
		case ir.IRCollectionPutV1:
			if stage != flatOptionalSlotBornV4 || len(stack) != 3 || !layout(op) ||
				!op.CollectionPutEmptyOnly && !mem(op) || !backingLive() {
				return false
			}
			if refill && (!op.CollectionPutEmptyOnly || !mem(op) || !takenLive()) {
				return false
			}
			guarded := mapping.Tokens[step.guardedAt]
			slot := pop()
			if refill {
				if slot != takenIndex || (choosingTake || conditionalTake) && op.ProofID != "" ||
					!bindFlatOptionalReplaySiteV4(&sites.refill, pc) {
					return false
				}
			} else if slot.kind != flatOptionalLiteralV4 {
				return false
			}
			if pop() != length || pop() != pointer ||
				!slices.Equal(op.CollectionTokenLocals, []int{guarded}) ||
				len(op.CollectionValueLocals) != 3 || !inRange(op.CollectionAddressLocal) ||
				op.CollectionAddressLocal <= mapping.Backing+1 ||
				tokenLocals[op.CollectionAddressLocal] {
				return false
			}
			expected, wantToken := [3]flatOptionalValueV4{number(0), number(0), number(0)}, number(0)
			if producer.callee != "" {
				expected = [3]flatOptionalValueV4{member, memberLength, number(1)}
				wantToken = memberToken
			}
			used := map[int]bool{op.CollectionAddressLocal: true, guarded: true}
			var actual [3]flatOptionalValueV4
			for j, local := range op.CollectionValueLocals {
				if !inRange(local) || used[local] || locals[local] != expected[j] {
					return false
				}
				used[local] = true
				actual[j] = locals[local]
			}
			token := locals[guarded]
			if token != wantToken {
				return false
			}
			value := flatOptionalSlotValueV4{kind: flatOptionalSlotNoneV4, put: op.ReleaseTransferPlan}
			if token == memberToken {
				value.kind, value.member = flatOptionalSlotPresentV4, memberRef
			}
			if !slots.put(transition, slot.literal, value, !op.CollectionPutEmptyOnly) {
				return false
			}
			if reading && slot.literal == target.index {
				resident = actual
			}
			if taking && !refill && slot.literal == target.index {
				resident, residentToken = actual, token
			}
			locals[guarded] = number(0)
			locals[op.CollectionAddressLocal] = flatOptionalValueV4{}
			transfer, stage = step.put, flatOptionalReadyV4
			if refill {
				stage = flatOptionalTakenV4
			}
			cursor++
		case ir.IRCollectionLoadV1:
			if !reading || frontend.FormatPos(op.Pos) != row.read.source ||
				stage != flatOptionalReadyV4 || cursor != end ||
				len(stack) != 3 || !layout(op) || !backingLive() ||
				choosing && (!choiceTaken || op.ProofID != "") ||
				len(op.CollectionTokenLocals) != 0 || !bindFlatOptionalReplaySiteV4(&sites.read, pc) {
				return false
			}
			slot := pop()
			if slot != wantIndex || slot.literal < 0 || slot.literal >= slots.length ||
				pop() != length || pop() != pointer {
				return false
			}
			cell := slots.cells[slot.literal]
			if cell != plannedRead {
				return false
			}
			switch cell.kind {
			case flatOptionalSlotPresentV4:
				if resident[0].kind != flatOptionalMemberV4 || resident[0].step != target.step ||
					resident[1].kind != flatOptionalLiteralV4 || resident[2] != number(1) {
					return false
				}
				resident[1].kind, resident[1].step = flatOptionalObservedLengthV4, resident[0].step
			case flatOptionalSlotNoneV4:
				if resident != [3]flatOptionalValueV4{number(0), number(0), number(0)} {
					return false
				}
				resident[0].kind, resident[1].kind = flatOptionalInactiveViewV4, flatOptionalInactiveViewV4
			default:
				return false
			}
			resident[2].kind = flatOptionalObservedTagV4
			stack = append(stack, resident[:]...)
			stage = flatOptionalObservedV4
		case ir.IRCollectionTakeV1:
			if choosingTake && !choiceTaken || (choosingTake || conditionalTake) && op.ProofID != "" {
				return false
			}
			if !taking || stage != flatOptionalReadyV4 || cursor != takeAt ||
				frontend.FormatPos(op.Pos) != row.takeSite.source ||
				len(stack) != 3 || !layout(op) || !backingLive() ||
				!bindFlatOptionalReplaySiteV4(&sites.take, pc) ||
				!slices.Equal(op.CollectionTokenLocals, []int{takenToken}) {
				return false
			}
			slot := pop()
			if slot != wantIndex || pop() != length || pop() != pointer ||
				!slots.take(row.steps[target.step].transitions[path], slot.literal, op.ReleaseProducePlan) ||
				slots.moved != plannedSlots.moved {
				return false
			}
			if takingNone {
				if slots.moved.source.kind != flatOptionalSlotNoneV4 || residentToken != number(0) ||
					resident != [3]flatOptionalValueV4{number(0), number(0), number(0)} {
					return false
				}
			} else if slots.moved.source.kind != flatOptionalSlotPresentV4 ||
				resident[0].kind != flatOptionalMemberV4 || resident[0].step != target.step ||
				residentToken.kind != flatOptionalMemberTokenV4 ||
				residentToken.step != resident[0].step || resident[2] != number(1) {
				return false
			}
			takenIndex = slot
			if conditionalTake && row.refill.TakeID != "" {
				cursor = end - 1
			}
			locals[takenToken] = residentToken
			resident[2].kind = flatOptionalTakenTagV4
			stack = append(stack, resident[:]...)
			produce, stage = row.take, flatOptionalTakenV4
		case ir.IRDropOwned, ir.IRReleaseAllocation:
			if stage == flatOptionalTakenGuardedV4 || stage == flatOptionalTakenDroppedV4 {
				if len(stack) == 0 || stack[len(stack)-1] != resident[0] ||
					locals[takenToken] != residentToken || !mem(op) ||
					op.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
					op.OwnershipDomain != ir.IROwnershipDomainHeap ||
					op.LayoutID != "layout:owned-allocation:v2" || op.CollectionOptionalV4 != nil ||
					op.CollectionStride != 0 || op.ReleaseLeafPath != row.leafPath ||
					op.ReleaseLeafDescriptor != row.leafDescriptor {
					return false
				}
				if stage == flatOptionalTakenGuardedV4 {
					if op.Kind != ir.IRDropOwned || pc != takenSkip-2 ||
						fn.Instrs[pc-1].Kind != ir.IRLoadLocal ||
						fn.Instrs[pc-1].Local != mapping.Taken {
						return false
					}
					stage = flatOptionalTakenDroppedV4
				} else {
					if op.Kind != ir.IRReleaseAllocation || pc != takenSkip-1 {
						return false
					}
					pop()
					locals[takenToken] = number(0)
					stage = flatOptionalTakenReleasedV4
				}
				primary, owner, leafRef = row.takenDrop, takenToken, true
				break
			}
			if len(stack) == 0 || stack[len(stack)-1] != pointer || !backingLive() ||
				!mem(op) || op.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
				op.OwnershipDomain != ir.IROwnershipDomainHeap || op.LayoutID != "layout:owned-allocation:v2" {
				return false
			}
			next := flatOptionalBackingReleasedV4
			if op.Kind == ir.IRDropOwned {
				base := op.CollectionBaseLocal
				want := flatOptionalReadyV4
				if reading {
					want = flatOptionalObservedV4
					if !readGuarded {
						return false
					}
				}
				if taking {
					want = flatOptionalTakenReleasedV4
				}
				if stage != want || cursor != end || !layout(op) ||
					op.CollectionLengthLocal != mapping.Backing+1 ||
					base <= mapping.Backing+1 || base >= fn.LocalSlots-2 ||
					op.CollectionIndexLocal != base+1 || op.CollectionAddressLocal != base+2 ||
					!bindFlatOptionalReplaySiteV4(&sites.cleanup, pc) {
					return false
				}
				if slots.backing != plannedSlots.backing || slots.length != plannedSlots.length ||
					!maps.Equal(slots.cells, plannedSlots.cells) ||
					!maps.Equal(slots.members, plannedSlots.members) ||
					slots.moved != plannedSlots.moved ||
					op.ReleasePlan.BindingID != slots.backing {
					return false
				}
				next = flatOptionalContentsDroppedV4
				if tokenLocals[base] || tokenLocals[base+1] || tokenLocals[base+2] {
					return false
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
					if stage != flatOptionalReadyV4 || len(stack) != 0 || !backingLive() {
						return false
					}
					if choosing {
						if choiceTaken || cursor != takeAt ||
							frontend.FormatPos(op.Pos) != choiceGuard ||
							!bindFlatOptionalReplaySiteV4(&sites.choice, pc) {
							return false
						}
						choiceTaken = true
					} else {
						if selected || conditionalTake && (cursor != path ||
							frontend.FormatPos(op.Pos) != choiceGuard ||
							!bindFlatOptionalReplaySiteV4(&sites.choice, pc)) {
							return false
						}
						selected = true
					}
					take = !onTrue
				case flatOptionalLiteralV4:
					take = condition.literal == 0
				case flatOptionalObservedTagV4:
					if stage != flatOptionalObservedV4 || readGuarded || len(stack) != 0 ||
						frontend.FormatPos(op.Pos) != row.read.guard ||
						!bindFlatOptionalReplaySiteV4(&sites.guard, pc) {
						return false
					}
					readGuarded, take = true, condition.literal == 0
				case flatOptionalTakenTagV4:
					if stage != flatOptionalTakenV4 || cursor != end || pc == 0 ||
						condition != resident[2] || !takenLive() {
						return false
					}
					if row.takenGuard != "" && frontend.FormatPos(op.Pos) == row.takenGuard {
						if takenReadJoin >= 0 || takenProjected || len(stack) != 0 ||
							!bindFlatOptionalReplaySiteV4(&sites.guard, pc) {
							return false
						}
						takenReadJoin, take = destination, condition.literal == 0
						break
					}
					if destination != pc+4 || fn.Instrs[pc-1].Kind != ir.IRLoadLocal ||
						fn.Instrs[pc-1].Local != mapping.Taken+2 ||
						!bindFlatOptionalReplaySiteV4(&sites.takenCleanup, pc) ||
						row.takenGuard != "" &&
							(takenReadJoin < 0 || pc <= takenReadJoin || takenProjected == takingNone) {
						return false
					}
					if condition.literal == 0 {
						stage, take = flatOptionalTakenReleasedV4, true
					} else {
						stage, takenSkip, take = flatOptionalTakenGuardedV4, destination, false
					}
				default:
					return false
				}
			}
			if take {
				pc = destination - 1
			}
		case ir.IRReturn:
			want := number(row.result)
			if takingNone {
				want = flatOptionalValueV4{
					kind: flatOptionalScalarDefaultV4, literal: row.takenDefault,
				}
			} else if row.takenProjection != "" {
				if !takenProjected {
					return false
				}
				want = resident[1]
				want.kind = flatOptionalProjectedLengthV4
			}
			if reading {
				switch plannedRead.kind {
				case flatOptionalSlotPresentV4:
					want.kind, want.literal, want.step = flatOptionalObservedLengthV4,
						row.steps[target.step].producer.size, target.step
				case flatOptionalSlotNoneV4:
					want = flatOptionalValueV4{
						kind: flatOptionalScalarDefaultV4, literal: row.read.defaultValue,
					}
				default:
					return false
				}
			}
			if stage != flatOptionalBackingReleasedV4 || len(stack) != 1 ||
				stack[0] != want || pc != len(fn.Instrs)-1 {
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
			(!leafRef &&
				(op.ReleaseLeafPath != "" || op.ReleaseLeafDescriptor != "")) {
			return false
		}
	}
	return stage == flatOptionalReturnedV4
}

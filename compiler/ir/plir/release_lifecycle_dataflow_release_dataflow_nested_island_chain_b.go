package plir

import (
	"errors"
	"fmt"
	"strings"
	"tetra_language/compiler/ir/releasecontract"
	"unicode"
)

// The only non-new old birth in this grammar is the target Produce of the
// immediately preceding checked active overwrite of the same root. This is
// deliberately a two-site, same-block chain; a third generation, branch, or
// loop needs a separate path-sensitive proof.
func releaseDataflowNestedIslandChainBirthV3(
	fn Function, old ReleaseBindingV1, birth Operation,
	block BasicBlock, markerIndex int, ops map[string]Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	root, _, found := releaseDataflowNestedIslandOldRootV2(old)
	if !found || birth.Kind != OpAssign || birth.Note != "local assignment" ||
		birth.Block != block.ID || len(birth.ReleaseUses) != 2 ||
		birth.ReleaseUses[0].Role != ReleaseUseTransfer ||
		birth.ReleaseUses[1].Role != ReleaseUseProduce ||
		birth.ReleaseUses[1].BindingID != old.ID ||
		birth.ReleaseUses[1].DescriptorID != old.DescriptorID {
		return false
	}
	priorIndex := -1
	rootMarkers := 0
	for index, id := range block.Ops {
		op := ops[id]
		if op.Note != nestedIslandActiveRootRebindNoteV2 ||
			len(op.Outputs) != 1 || op.Outputs[0] != root {
			continue
		}
		rootMarkers++
		if index < markerIndex && index > 0 &&
			block.Ops[index-1] == birth.ID {
			priorIndex = index
		}
	}
	if rootMarkers != 2 || priorIndex < 5 || priorIndex >= markerIndex-5 ||
		len(ops[block.Ops[priorIndex]].Inputs) != 1 ||
		ops[block.Ops[priorIndex]].Inputs[0] !=
			ops[block.Ops[markerIndex]].Inputs[0] {
		return false
	}
	priorProducer := ops[block.Ops[priorIndex-5]]
	currentProducer := ops[block.Ops[markerIndex-5]]
	currentMove := ops[block.Ops[markerIndex-1]]
	if priorProducer.ID == currentProducer.ID ||
		priorProducer.Source == "" || currentProducer.Source == "" ||
		priorProducer.Source == currentProducer.Source ||
		ops[block.Ops[priorIndex]].Source == "" ||
		ops[block.Ops[priorIndex]].Source ==
			ops[block.Ops[markerIndex]].Source ||
		len(currentMove.ReleaseUses) != 2 ||
		birth.ReleaseUses[0].BindingID ==
			currentMove.ReleaseUses[0].BindingID {
		return false
	}
	priorDrop := ops[block.Ops[priorIndex-2]]
	if len(priorDrop.ReleaseUses) != 1 ||
		priorDrop.ReleaseUses[0].Role != ReleaseUseDrop {
		return false
	}
	predecessors := 0
	for _, binding := range fn.ReleaseBindings {
		if binding.ID != priorDrop.ReleaseUses[0].BindingID {
			continue
		}
		predecessors++
		if !releaseDataflowNestedIslandActiveRebindV2(
			fn, binding, block, priorIndex, ops, descriptors,
		) {
			return false
		}
	}
	return predecessors == 1
}

// Require one acyclic old-owner path from its birth to the replacement.
// Branches that return before the replacement are outside this path and may
// clean up the old owner. A copied old root on a joining path is not safe.
func releaseDataflowNestedIslandOldPathV2(
	fn Function, old ReleaseBindingV1, birth Operation,
	markerBlock BasicBlock, markerIndex int, ops map[string]Operation,
) bool {
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	fromBirth := map[string]bool{}
	queue := []string{birth.Block}
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		if fromBirth[id] {
			continue
		}
		block, found := blocks[id]
		if !found {
			return false
		}
		fromBirth[id] = true
		if id != markerBlock.ID {
			queue = append(queue, block.Succs...)
		}
	}
	toMarker := map[string]bool{}
	queue = []string{markerBlock.ID}
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		if toMarker[id] {
			continue
		}
		block, found := blocks[id]
		if !found {
			return false
		}
		toMarker[id] = true
		if id != birth.Block {
			queue = append(queue, block.Preds...)
		}
	}
	onPath := map[string]bool{}
	for id := range fromBirth {
		onPath[id] = toMarker[id]
	}
	if !onPath[birth.Block] || !onPath[markerBlock.ID] {
		return false
	}
	color := map[string]uint8{}
	var acyclic func(string) bool
	acyclic = func(id string) bool {
		if !onPath[id] || id == markerBlock.ID {
			return true
		}
		if color[id] == 1 {
			return false
		}
		if color[id] == 2 {
			return true
		}
		color[id] = 1
		for _, next := range blocks[id].Succs {
			if !acyclic(next) {
				return false
			}
		}
		color[id] = 2
		return true
	}
	if !acyclic(birth.Block) {
		return false
	}
	root, _, _ := releaseDataflowNestedIslandOldRootV2(old)
	leaf := releaseDataflowValuePathV1(old.ValueID)
	for id := range onPath {
		if !onPath[id] {
			continue
		}
		block := blocks[id]
		start, end := 0, len(block.Ops)
		if id == birth.Block {
			start = -1
			for index, opID := range block.Ops {
				if opID == birth.ID {
					start = index + 1
				}
			}
			if start < 0 {
				return false
			}
		}
		if id == markerBlock.ID {
			end = markerIndex - 5
		}
		if start > end || end < 0 {
			return false
		}
		for _, opID := range block.Ops[start:end] {
			op := ops[opID]
			for _, use := range op.ReleaseUses {
				if use.BindingID == old.ID {
					return false
				}
			}
			readsOld := false
			for _, input := range op.Inputs {
				path := releaseDataflowValuePathV1(input)
				readsOld = readsOld || path == root || path == root+".value" || path == leaf
			}
			if !readsOld {
				continue
			}
			if op.Kind == OpGuard && len(op.Outputs) == 0 {
				continue
			}
			if op.Kind == OpAggregate && len(op.Inputs) == 1 && len(op.Outputs) == 1 &&
				(op.Inputs[0] == leaf && op.Outputs[0] == root+".value" ||
					op.Inputs[0] == root+".value" && op.Outputs[0] == root) {
				continue
			}
			return false
		}
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == old.ID && onPath[action.Block] {
			return false
		}
	}
	return true
}

// The old binding remains Released after the checked root rebind. Scan the
// marker suffix and every reachable successor. A backedge to the marker
// would require a loop-carried generation/phi proof and is not this case.
func releaseDataflowNestedIslandRetiresOldV2(
	fn Function, oldID string, markerBlock BasicBlock, markerIndex int,
	ops map[string]Operation,
) bool {
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	postOps := map[string]bool{markerBlock.Ops[markerIndex]: true}
	for _, opID := range markerBlock.Ops[markerIndex+1:] {
		postOps[opID] = true
		for _, use := range ops[opID].ReleaseUses {
			if use.BindingID == oldID {
				return false
			}
		}
	}
	postBlocks := map[string]bool{}
	queue := append([]string(nil), markerBlock.Succs...)
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		if id == markerBlock.ID {
			return false
		}
		if postBlocks[id] {
			continue
		}
		block, found := blocks[id]
		if !found {
			return false
		}
		postBlocks[id] = true
		for _, opID := range block.Ops {
			postOps[opID] = true
			for _, use := range ops[opID].ReleaseUses {
				if use.BindingID == oldID {
					return false
				}
			}
		}
		queue = append(queue, block.Succs...)
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != oldID {
			continue
		}
		if postBlocks[action.Block] || postOps[action.AfterOp] {
			return false
		}
		if action.Block != "" {
			continue
		}
		for opID := range postOps {
			op := ops[opID]
			if (op.Kind == OpReturn || op.Kind == OpThrow) &&
				action.Source == string(op.Kind)+"@"+op.Source {
				return false
			}
		}
	}
	return true
}

func releaseDataflowReadAliasesAtOpsV1(
	fn Function,
	binding ReleaseBindingV1,
	group map[string]bool,
	aliases map[string]bool,
	ops map[string]Operation,
	cleanup map[string][]CleanupAction,
	initialState releaseStateV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) map[string]map[string]bool {
	blockKinds := map[string]string{}
	for _, block := range fn.Blocks {
		blockKinds[block.ID] = block.Kind
	}
	type assignment struct {
		target     string
		sources    []string
		zeroRebind bool
	}
	assignments := map[string][]assignment{}
	prior := newReleaseDataflowPriorOpsV1(fn.Blocks, ops)
	oldPath := releaseDataflowValuePathV1(binding.ValueID)
	nestedRoot, _, nestedIsland := releaseDataflowNestedIslandOldRootV2(binding)
	for _, op := range fn.Ops {
		if op.Kind != OpAssign || len(op.Inputs) != 1 || len(op.Outputs) != 1 ||
			len(op.ReleaseUses) != 0 {
			continue
		}
		output := releaseDataflowValuePathV1(op.Outputs[0])
		zeroRebind := nestedIsland && releaseDataflowNestedIslandZeroRebindV2(
			fn, binding, op, prior.previousOf(op.ID), prior.beforePreviousOf(op.ID), descriptors,
		)
		// An ordinary assignment cannot forge a zero-owner replacement of
		// this released nested Island. Only the adjacent checked root rebind
		// detaches the old physical leaf from its root; saved views persist.
		if nestedIsland && (output == oldPath ||
			strings.HasPrefix(oldPath, output+".")) &&
			(!zeroRebind || output != nestedRoot) {
			continue
		}
		for alias := range aliases {
			path := releaseDataflowValuePathV1(alias)
			if path != output && !strings.HasPrefix(path, output+".") {
				continue
			}
			input := releaseDataflowValuePathV1(op.Inputs[0]) + strings.TrimPrefix(path, output)
			item := assignment{target: alias, zeroRebind: zeroRebind}
			for source := range aliases {
				if releaseDataflowValuePathV1(source) == input {
					item.sources = append(item.sources, source)
				}
			}
			assignments[op.ID] = append(assignments[op.ID], item)
		}
	}
	if len(assignments) == 0 && !ownedStringHasSuccessorV8(fn, prior.previousOf) {
		return nil
	}
	birthAliases := map[string][]string{}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if !group[use.BindingID] || use.Role != ReleaseUseProduce {
				continue
			}
			for _, member := range fn.ReleaseBindings {
				if member.ID != use.BindingID {
					continue
				}
				for alias := range aliases {
					if releaseOperationValueMatches(member.ValueID,
						releaseDataflowValuePathV1(alias)) {
						birthAliases[op.ID] = append(birthAliases[op.ID], alias)
					}
				}
			}
		}
	}
	copyAliases := func(from map[string]bool) map[string]bool {
		to := make(map[string]bool, len(from))
		for alias := range from {
			to[alias] = true
		}
		return to
	}
	apply := func(id string, state releaseStateV1, active map[string]bool) map[string]bool {
		if len(assignments[id]) == 0 && len(birthAliases[id]) == 0 {
			return ownedStringSuccessorAliasesV8(
				fn, group, aliases, ops[id], prior.previousOf(id), active,
			)
		}
		next := copyAliases(active)
		for _, item := range assignments[id] {
			if item.zeroRebind && state != releaseReleasedV1 {
				continue
			}
			delete(next, item.target)
			for _, source := range item.sources {
				if active[source] {
					next[item.target] = true
				}
			}
		}
		for _, alias := range birthAliases[id] {
			next[alias] = true
		}
		return ownedStringSuccessorAliasesV8(
			fn, group, aliases, ops[id], prior.previousOf(id), next,
		)
	}
	initial := copyAliases(aliases)
	canonical := map[string]bool{}
	for _, binding := range fn.ReleaseBindings {
		if group[binding.ID] {
			canonical[releaseDataflowValuePathV1(binding.ValueID)] = true
		}
	}
	for _, items := range assignments {
		for _, item := range items {
			if !canonical[releaseDataflowValuePathV1(item.target)] {
				delete(initial, item.target)
			}
		}
	}
	// Keep alias identity correlated with liveness. If one arm replaces a
	// field and another retains it, the old name is valid only on the live arm.
	type paths map[releaseStateV1]map[string]bool
	incoming := map[string]paths{}
	for _, block := range fn.Blocks {
		if block.Entry {
			incoming[block.ID] = paths{initialState: copyAliases(initial)}
		}
	}
	walk := func(
		block BasicBlock, state releaseStateV1, active map[string]bool,
		reads map[string]map[string]bool,
	) (releaseStateV1, releaseStateV1, map[string]bool) {
		errorState := releaseStateV1(0)
		state, _ = releaseDataflowOperationV1(
			fn, binding, group, nil, Operation{}, cleanup[block.ID+"@entry"], state, false,
			descriptors,
		)
		for _, id := range block.Ops {
			if reads != nil && state != releaseLiveV1 {
				if reads[id] == nil {
					reads[id] = map[string]bool{}
				}
				for alias := range active {
					reads[id][alias] = true
				}
			}
			active = apply(id, state, active)
			before := state
			state, _ = releaseDataflowOperationV1(
				fn, binding, group, nil, ops[id], cleanup[id], state, false, descriptors,
			)
			if id == block.Ops[len(block.Ops)-1] && ops[id].Kind == OpCall {
				errorState = releaseTryErrorStateV1(
					fn, binding, group, ops[id], cleanup[id], before, descriptors,
				)
			}
		}
		return state, errorState, active
	}
	for changed := true; changed; {
		changed = false
		for _, block := range fn.Blocks {
			for state, active := range incoming[block.ID] {
				state, errorState, active := walk(block, state, active, nil)
				for _, successor := range block.Succs {
					next := state
					if blockKinds[successor] == "try_error" {
						next = errorState
					}
					if incoming[successor] == nil {
						incoming[successor] = paths{}
					}
					if incoming[successor][next] == nil {
						incoming[successor][next] = map[string]bool{}
						changed = true
					}
					for alias := range active {
						if !incoming[successor][next][alias] {
							incoming[successor][next][alias] = true
							changed = true
						}
					}
				}
			}
		}
	}
	reads := map[string]map[string]bool{}
	for _, block := range fn.Blocks {
		for state, active := range incoming[block.ID] {
			walk(block, state, active, reads)
		}
	}
	return reads
}

func releaseDataflowValuePathV1(value string) string {
	if prefix, path, found := strings.Cut(value, ":"); found {
		switch prefix {
		case "local", "param", "view", "alloc_intent":
			return path
		}
	}
	return value
}

func releaseDataflowInputReadsV1(valueID string, inputs []string) bool {
	_, owner, _ := strings.Cut(valueID, ":")
	for _, input := range inputs {
		if releaseOperationValueMatches(valueID, input) {
			return true
		}
		// exprPath separates operators with spaces. Literal labels replace
		// spaces with underscores; their payload is text, not value names.
		for operand := range strings.SplitSeq(input, " ") {
			if strings.HasPrefix(operand, "string:") {
				continue
			}
			for token := range strings.FieldsFuncSeq(operand, releaseDataflowTokenBreakV1) {
				if prefix, path, found := strings.Cut(token, ":"); found {
					switch prefix {
					case "param", "local", "view", "alloc_intent":
						token = path
					default:
						continue
					}
				}
				if token == owner || releaseDataflowFieldOfV1(token, owner) ||
					releaseDataflowFieldOfV1(owner, token) {
					return true
				}
			}
		}
	}
	return false
}

// releaseDataflowTokenBreakV1 reports whether a rune ends a value name inside
// an expression path operand.
func releaseDataflowTokenBreakV1(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) &&
		r != '_' && r != '$' && r != '.' && r != ':'
}

// releaseDataflowFieldOfV1 reports whether path starts with root followed by
// a dot.
func releaseDataflowFieldOfV1(path string, root string) bool {
	return len(path) > len(root) && path[len(root)] == '.' && path[:len(root)] == root
}

// A tagged return reads only the payload selected by its discriminant. The
// return operation carries both the sum root and the exact active leaf. Nested
// aggregate construction can likewise name an ancestor of an inactive leaf.
// The exact leaf still needs a birth and transfer; physical lifetime validation
// proves the active discriminator after lowering.
func releaseDataflowInactiveSumReturnLeafV1(
	fn Function,
	binding ReleaseBindingV1,
	op Operation,
	state releaseStateV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if state != releaseUnbornV1 || fn.Summary == nil || fn.Summary.ReturnReleaseDescriptor == nil ||
		(op.Kind != OpReturn && op.Kind != OpThrow && op.Kind != OpAggregate) ||
		descriptors == nil {
		return false
	}
	ref := fn.Summary.ReturnReleaseDescriptor
	descriptor, found := descriptors[ref.DescriptorID]
	if !found || descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		(descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum &&
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional) {
		return false
	}
	owner := releaseDataflowValuePathV1(binding.ValueID)
	if !strings.HasPrefix(owner, "$return.") {
		return false
	}
	if op.Kind == OpAggregate && !aggregateBirthNoteV1(op.Note) {
		return false
	}
	rootRead := false
	exactLeafRead := false
	for _, input := range op.Inputs {
		inputPath := releaseDataflowValuePathV1(input)
		exactLeafRead = exactLeafRead || releaseOperationValueMatches(binding.ValueID, input)
		if op.Kind != OpAggregate {
			rootRead = rootRead || inputPath == "$return"
		} else if strings.HasPrefix(owner, inputPath+".") {
			for _, output := range op.Outputs {
				outputPath := releaseDataflowValuePathV1(output)
				rootRead = rootRead || outputPath != "" &&
					strings.HasPrefix(owner, outputPath+".")
			}
		}
	}
	return rootRead && !exactLeafRead
}

func releaseDataflowAliasesV1(
	fn Function, binding ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	group := releaseDataflowBindingGroupV1(fn, binding)
	transfers := false
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID == binding.ID && use.Role == ReleaseUseTransfer {
				transfers = true
			}
		}
	}
	for _, op := range fn.Ops {
		bound := false
		for _, use := range op.ReleaseUses {
			if group[use.BindingID] || use.Role == ReleaseUseProduce {
				bound = true
			}
		}
		if bound {
			continue
		}
		if releaseOperationValuesContain(binding.ValueID, op.Outputs) {
			if op.Kind == OpAssign {
				// A borrowed field may be initialized before its owned birth.
				// The lattice rejects this write when an allocation is live.
				continue
			}
			if releaseDataflowLeafPhaseOpV16(fn, binding, group, op, descriptors) {
				continue
			}
			return fmt.Errorf("plir verifier: %s unbound owner write at %s (%s)",
				fn.Name, op.ID, binding.ValueID)
		}
		if !releaseOperationValuesContain(binding.ValueID, op.Inputs) {
			continue
		}
		switch op.Kind {
		case OpAllocIntent:
			if releaseDataflowIslandAllocationV2(fn, op, binding) {
				continue
			}
		case OpIndexLoad, OpIndexStore:
			if releaseDataflowCollectionElementReadV2(binding, op) {
				continue
			}
			if releaseDataflowCollectionElementStoreV2(fn, binding, op) {
				continue
			}
			if len(op.Inputs) != 2 ||
				!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) ||
				releaseOperationValueMatches(binding.ValueID, op.Inputs[1]) ||
				!canonicalLoopScalarElementOwnerTypeV1(binding.TypeName) {
				return fmt.Errorf("plir verifier: %s invalid element use at %s", fn.Name, op.ID)
			}
			continue
		case OpCall, OpGuard, OpForSlice:
			continue
		case OpPrint:
			if releaseDataflowPrintBorrowV1(fn, binding, op) {
				continue
			}
		case OpAssign:
			if len(op.Inputs) == 1 && len(op.Outputs) == 1 {
				for _, value := range fn.Values {
					if value.Kind == ValueView && value.Borrow == BorrowImm &&
						!canonicalLoopValueEscapesV1(value) &&
						releaseOperationValueMatches(value.ID, op.Outputs[0]) &&
						value.Type == binding.TypeName {
						bound = true
					}
				}
			}
			if bound {
				continue
			}
		case OpSliceWindow:
			for _, output := range op.Outputs {
				found := false
				for _, value := range fn.Values {
					found = found || value.ID == output && value.Kind == ValueView &&
						value.Borrow == BorrowImm &&
						!canonicalLoopValueEscapesV1(value)
				}
				if !found {
					return fmt.Errorf("plir verifier: %s unbound owner view at %s", fn.Name, op.ID)
				}
			}
			continue
		case OpAggregate:
			if canonicalAggregateAliasUseV1(fn, op, binding) || transfers ||
				releaseDataflowLeafPhaseOpV16(fn, binding, group, op, descriptors) ||
				releaseDataflowOwnerAggregateUseV1(
					fn, op, binding.ValueID, binding.TypeName,
				) {
				continue
			}
		case OpReturn, OpThrow:
			// The state check diagnoses an unbound terminal mention.
			continue
		}
		return fmt.Errorf("plir verifier: %s owner %s is taken by %s at %s",
			fn.Name, binding.ValueID, op.Kind, op.ID)
	}
	for _, value := range fn.Values {
		if value.ID == binding.ValueID || value.Kind == ValueOwnerToken ||
			!releaseOperationValueMatches(binding.ValueID, value.Lifetime.Owner) ||
			containsString(valueIDsForPath(value.Lifetime.Owner), value.ID) {
			continue
		}
		if value.Kind != ValueView || value.Borrow != BorrowImm || canonicalLoopValueEscapesV1(value) {
			return fmt.Errorf("plir verifier: %s owner %s is aliased by %s",
				fn.Name, binding.ValueID, value.ID)
		}
	}
	return nil
}

// Print lowers to a synchronous byte write. It borrows a typed string or byte
// slice and creates no alias; the lifetime lattice still rejects a dead owner.
func releaseDataflowPrintBorrowV1(fn Function, binding ReleaseBindingV1, op Operation) bool {
	if len(op.Inputs) != 1 || len(op.Outputs) != 0 || len(op.ReleaseUses) != 0 ||
		(binding.TypeName != "str" && binding.TypeName != "[]u8") ||
		!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) {
		return false
	}
	for _, value := range fn.Values {
		if value.ID == binding.ValueID && value.Type == binding.TypeName {
			return true
		}
	}
	return false
}

// Assignment births replace the contents of an existing owner slot. Their
// binding IDs remain distinct in the plan, but a loop can reach a release site
// with either generation in that slot. The transfer-continuity verifier checks
// every assignment; this lattice checks the slot is released before rebinding.
func releaseDataflowBindingGroupV1(fn Function, binding ReleaseBindingV1) map[string]bool {
	group := map[string]bool{binding.ID: true}
	_, owner, ok := strings.Cut(binding.ValueID, ":")
	if !ok {
		return group
	}
	for _, other := range fn.ReleaseBindings {
		_, name, _ := strings.Cut(other.ValueID, ":")
		if name == owner && other.TypeName == binding.TypeName &&
			other.DescriptorID == binding.DescriptorID && len(other.DropFlags) == 0 {
			group[other.ID] = true
		}
	}
	return group
}

func releaseDataflowErrorV1(
	fn Function, binding ReleaseBindingV1, defect, source string,
) error {
	owner := binding.ValueID
	if _, name, ok := strings.Cut(owner, ":"); ok {
		owner = name
	}
	return &releaseLifecycleDiagnosticV1{fn.Name, owner, defect, source}
}

type releaseLifecycleDiagnosticV1 struct {
	function, owner, defect, source string
}

func (e *releaseLifecycleDiagnosticV1) Error() string {
	return fmt.Sprintf("plir verifier: %s owned allocation '%s' %s (%s)",
		e.function, e.owner, e.defect, e.source)
}

// ReleaseLifecycleUserDiagnosticV1 translates ownership failures at the
// compiler boundary, retaining internal verifier errors for malformed PLIR.
func ReleaseLifecycleUserDiagnosticV1(err error) error {
	var lifecycle *releaseLifecycleDiagnosticV1
	if !errors.As(err, &lifecycle) {
		return err
	}
	return fmt.Errorf("%s: owned allocation '%s' %s (%s)",
		lifecycle.source, lifecycle.owner, lifecycle.defect, lifecycle.function)
}

func ReleaseLifecycleHasCanonicalDataflowReleaseV1(fn Function) bool {
	return len(fn.ReleaseBindings) != 0 && verifyCanonicalReleaseLifecycleV1(fn) == nil
}

// ReleaseLifecycleHasCanonicalGuardedDataflowReleaseV1 also authenticates the
// discriminant guards of an enum or optional release against the descriptor
// pool. Unguarded lifecycles have the same result as the descriptor-free
// predicate above.
func ReleaseLifecycleHasCanonicalGuardedDataflowReleaseV1(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	return len(fn.ReleaseBindings) != 0 &&
		verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn, descriptors) == nil
}

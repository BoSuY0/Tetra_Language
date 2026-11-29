package plir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// A set of possible states is the merge lattice. Zero is an unreachable point.
// Keeping the alternatives distinguishes an absent loop-local owner from a leak.
type releaseStateV1 uint8

const (
	releaseUnbornV1 releaseStateV1 = 1 << iota
	releaseLiveV1
	releaseReleasedV1
)

// Scope exits need an exact operation position: a source position alone can
// identify both arms of an if. Return and throw already have unique operations.
type releaseCleanupPointV1 struct {
	block string
	after string
	// joins is set only on the entry filed under conditionalConsumeJoinsKeyV1.
	joins []conditionalConsumeJoinReleaseV1
}

// A loop may execute an overwrite zero or more times. Its exit releases the
// current contents of the owner slot. Name the latest static generation so
// its plan has a terminal site; lowering shares that slot's token local.
func (p *cleanupPlanBuilder) releaseDataflowCleanupGenerationV1(
	item cleanupPlanItem,
) cleanupPlanItem {
	item = p.heapEnumFrameCleanupGenerationV10c(item)
	item = p.heapStructCatchCleanupOwnerV4(item)
	item = p.ownedStringCleanupGenerationV7(item)
	if p.builder != nil && p.builder.loopCurrentOwnerPhiV1 != nil {
		row := p.builder.loopCurrentOwnerPhiV1
		if item.ownerPath == row.RootName+"."+row.LeafPath &&
			item.releaseDescriptorID == row.DescriptorID {
			item.releaseBindingID = row.CurrentBindingID
			return item
		}
	}
	if p.builder == nil || len(item.guardIDs) != 0 {
		return item
	}
	births := p.builder.releaseBirthByOwner[item.ownerPath]
	index := p.releaseBirthIndex[item.ownerPath] - 1
	if index < 0 || index >= len(births) {
		return item
	}
	old := p.builder.releaseBindingByID[item.releaseBindingID]
	latest := p.builder.releaseBindingByID[births[index]]
	if plirOwnedAllocationSliceType(old.TypeName) && old.TypeName == latest.TypeName &&
		old.DescriptorID == latest.DescriptorID && len(latest.DropFlags) == 0 {
		item.releaseBindingID = latest.ID
	}
	return item
}

func releaseDataflowMaterializedCFGV1(fn Function) error {
	for _, op := range fn.Ops {
		if op.Kind != OpControlFlowBoundary {
			continue
		}
		return fmt.Errorf(
			("plir verifier: %s block-local release lifecycle has " +
				"unmaterialized control flow at %q"),
			fn.Name,
			op.ID,
		)
	}
	return nil
}

func releaseDataflowOperationMembershipV1(
	fn Function,
	blocks map[string]BasicBlock,
) error {
	counts := map[string]int{}
	for _, block := range fn.Blocks {
		for _, opID := range block.Ops {
			counts[opID]++
		}
	}
	for _, op := range fn.Ops {
		if op.Block == "" || counts[op.ID] != 1 ||
			!containsString(blocks[op.Block].Ops, op.ID) {
			return fmt.Errorf(
				"plir verifier: %s block operation %q has invalid block membership",
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

func releaseDataflowCaughtCallV1(
	blocks map[string]BasicBlock,
	blockID string,
	opID string,
	kind OperationKind,
) bool {
	if kind != OpCall {
		return false
	}
	block := blocks[blockID]
	if len(block.Ops) == 0 || block.Ops[len(block.Ops)-1] != opID {
		return false
	}
	for _, succ := range block.Succs {
		if blocks[succ].Kind == "catch_test" || blocks[succ].Kind == "try_error" {
			return true
		}
	}
	return false
}

// A try split is identified by both outcome blocks. Checking only the error
// successor would let a forged CFG hide a result birth on an exceptional path.
func verifyTryOutcomeEdgesV1(
	fn Function, blocks map[string]BasicBlock, ops map[string]Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	// The shape resolver is non-recursive: it checks only CFG, alternatives,
	// pure propagation and the finite corridor, never this outcome verifier.
	_, _, pairs, groups, err := conditionalDeferredShapeV1(fn)
	if err != nil {
		return err
	}
	if err := conditionalDeferredCleanupActionCorridorsV1(fn, blocks, ops, pairs, groups); err != nil {
		return err
	}
	exceptional := map[string]conditionalDeferredCleanupGroupV1{}
	for _, group := range groups {
		if strings.HasPrefix(group.source, "try_error@") {
			if exceptional[group.root].continuation != "" {
				return fmt.Errorf("plir verifier: %s duplicated conditional try error corridor", fn.Name)
			}
			exceptional[group.root] = group
		}
	}
	paired := map[string]bool{}
	errorBySource := map[string]string{}
	for _, block := range fn.Blocks {
		if block.Kind != "try_error" {
			continue
		}
		if errorBySource[block.Source] != "" {
			return fmt.Errorf("plir verifier: %s duplicate try error source", fn.Name)
		}
		errorBySource[block.Source] = block.ID
		group, split := exceptional[block.ID]
		if block.Entry || len(block.Preds) != 1 ||
			!split && (len(block.Succs) != 0 || len(block.Ops) != 1) {
			return fmt.Errorf("plir verifier: %s malformed try error edge", fn.Name)
		}
		terminalID := group.terminal
		if !split {
			terminalID = block.Ops[0]
		}
		if !conditionalDeferredTryThrowV1(ops[terminalID], block.Source) {
			return fmt.Errorf("plir verifier: %s forged try error terminal", fn.Name)
		}
		parent := blocks[block.Preds[0]]
		if len(parent.Ops) == 0 || len(parent.Succs) != 2 ||
			!containsString(parent.Succs, block.ID) || paired[parent.ID] {
			return fmt.Errorf("plir verifier: %s malformed try call edge", fn.Name)
		}
		call := ops[parent.Ops[len(parent.Ops)-1]]
		if call.Kind != OpCall || call.CallDispatch != CallDispatchDirect ||
			call.CallTarget == "" || call.CallNoUnwind ||
			fn.Summary == nil || fn.Summary.ThrowsType == "" {
			return fmt.Errorf("plir verifier: %s try edge has no direct throwing call", fn.Name)
		}
		for _, use := range call.ReleaseUses {
			if use.Role == ReleaseUseConsume {
				if !verifiedThrowingClosureFrameOwnerInputV12(fn, call, descriptors) &&
					!verifiedScalarThrowConsumeCallV3(fn, call, descriptors) &&
					!verifiedConsumeArgTemporaryTryV2(fn, call, descriptors) &&
					!verifiedScalarThrowingHeapConsumeV3(fn, call, descriptors) &&
					!verifiedScalarThrowConsumedGeneralV2(fn, call, descriptors) {
					return fmt.Errorf("plir verifier: %s try call consumes unsupported release owner", fn.Name)
				}
				break
			}
		}
		other := parent.Succs[0]
		if other == block.ID {
			other = parent.Succs[1]
		}
		success := blocks[other]
		if success.Kind != "try_success" || success.Source != block.Source ||
			len(success.Preds) != 1 || success.Preds[0] != parent.ID {
			return fmt.Errorf("plir verifier: %s malformed try success edge", fn.Name)
		}
		// A call's outputs and produced owner bindings exist only on success.
		// Scan the whole split error path, including its root and terminal.
		errorNodes := map[string]bool{block.ID: true}
		if split {
			for node := range group.nodes {
				errorNodes[node] = true
			}
			errorNodes[group.continuation] = true
		}
		produced := map[string]bool{}
		for _, use := range call.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				produced[use.BindingID] = true
			}
		}
		for node := range errorNodes {
			for _, id := range blocks[node].Ops {
				op := ops[id]
				for _, output := range call.Outputs {
					if releaseDataflowInputReadsV1(output, op.Inputs) {
						return fmt.Errorf("plir verifier: %s try error path reads a success result", fn.Name)
					}
				}
				for _, use := range op.ReleaseUses {
					if produced[use.BindingID] {
						return fmt.Errorf("plir verifier: %s try error path uses a success birth", fn.Name)
					}
				}
			}
		}
		for _, action := range fn.CleanupPlan {
			if errorNodes[action.Block] && produced[action.ReleaseBindingID] {
				return fmt.Errorf("plir verifier: %s try error cleanup owns a success result", fn.Name)
			}
		}
		paired[parent.ID] = true
	}
	for _, block := range fn.Blocks {
		if block.Kind != "try_success" {
			continue
		}
		if len(block.Preds) != 1 || !paired[block.Preds[0]] {
			return fmt.Errorf("plir verifier: %s unpaired try success edge", fn.Name)
		}
	}
	for _, action := range fn.CleanupPlan {
		if !strings.HasPrefix(action.Source, "try_error@") ||
			action.ReleaseBindingID == "" {
			continue
		}
		source := strings.TrimPrefix(action.Source, "try_error@")
		if errorBySource[source] == "" {
			// Legacy/raw try calls do not use the aggregate outcome CFG.
			continue
		}
		root := errorBySource[source]
		if group, split := exceptional[root]; split {
			if action.Source != group.source || !group.nodes[action.Block] || action.AfterOp != "" {
				return fmt.Errorf("plir verifier: %s try error cleanup escaped its exact corridor", fn.Name)
			}
			continue
		}
		block, found := blocks[action.Block]
		if !found || block.Kind != "try_error" ||
			block.Source != source ||
			action.AfterOp != "" {
			return fmt.Errorf("plir verifier: %s unmaterialized try error cleanup", fn.Name)
		}
	}
	return nil
}

// The call is one physical transfer point shared by success and error. The
// checked-source producer and plan replay remain separate requirements; this
// structural gate must not admit another try or a partly consumed root.
func verifiedScalarThrowConsumeCallV3(
	fn Function, call Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if fn.Summary == nil || fn.ReleaseUnsupported != nil ||
		fn.Summary.ReturnType != "i32" || fn.Summary.ThrowsType == "" ||
		call.CallDispatch != CallDispatchDirect || call.CallNoUnwind ||
		call.CallTarget == "" || call.Source == "" ||
		len(call.CallArgDirectLocalsV2) != 2 ||
		len(call.Outputs) != 1 || len(call.ReleaseUses) != 2 ||
		len(descriptors) == 0 {
		return false
	}
	root := call.CallArgDirectLocalsV2[0]
	if root == "" || !containsString(call.Inputs, root) {
		return false
	}
	valueByID := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		if _, duplicate := valueByID[value.ID]; duplicate {
			return false
		}
		valueByID[value.ID] = value
	}
	rootValue := valueByID[valueID(ValueLocal, root)]
	if rootValue.Kind != ValueLocal || !strings.HasSuffix(rootValue.Type, "?") ||
		rootValue.Source == "" || call.Outputs[0] == valueID(ValueLocal, root) ||
		valueByID[call.Outputs[0]].Kind != ValueLocal ||
		valueByID[call.Outputs[0]].Type != "i32" {
		return false
	}
	bindings := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == "" || bindings[binding.ID].ID != "" {
			return false
		}
		bindings[binding.ID] = binding
	}
	if len(bindings) != 2 {
		return false
	}
	paths := []struct{ valueID, typeName string }{
		{valueID(ValueLocal, root+".value.held.0"), "island"},
		{valueID(ValueAllocIntent, root+".value.held.1"), "[]u8"},
	}
	used := map[string]bool{}
	usedPaths := map[string]bool{}
	for _, use := range call.ReleaseUses {
		if use.Role != ReleaseUseConsume || use.BindingID == "" ||
			use.DescriptorID == "" || used[use.BindingID] {
			return false
		}
		binding, found := bindings[use.BindingID]
		if !found || binding.FunctionID != fn.Name ||
			binding.DescriptorID != use.DescriptorID ||
			!containsString(call.Inputs, binding.ValueID) {
			return false
		}
		matched := false
		for _, path := range paths {
			if binding.ValueID == path.valueID && binding.TypeName == path.typeName &&
				!usedPaths[path.valueID] {
				matched = true
				usedPaths[path.valueID] = true
			}
		}
		if !matched {
			return false
		}
		used[use.BindingID] = true
	}
	if len(used) != 2 || len(usedPaths) != 2 {
		return false
	}
	rootMatches := 0
	for rootID := range descriptors {
		leaves, supported := nestedConsumedParamDescriptorLeavesV2(rootID, descriptors)
		if !supported || len(leaves) != 2 {
			continue
		}
		island, islandOK := leaves["value.held.0"]
		heap, heapOK := leaves["value.held.1"]
		if !islandOK || !heapOK || island.typeName != "island" ||
			heap.typeName != "allocation" {
			continue
		}
		matched := 0
		for _, use := range call.ReleaseUses {
			binding := bindings[use.BindingID]
			switch binding.ValueID {
			case paths[0].valueID:
				if use.DescriptorID == island.descriptorID {
					matched++
				}
			case paths[1].valueID:
				if use.DescriptorID == heap.descriptorID {
					matched++
				}
			}
		}
		if matched == 2 {
			rootMatches++
		}
	}
	return rootMatches == 1
}

func releaseTryErrorStateV1(
	fn Function, binding ReleaseBindingV1, group map[string]bool,
	op Operation, cleanup []CleanupAction, before releaseStateV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) releaseStateV1 {
	filtered := op
	filtered.ReleaseUses = nil
	for _, use := range op.ReleaseUses {
		if group[use.BindingID] && use.Role == ReleaseUseProduce {
			continue
		}
		filtered.ReleaseUses = append(filtered.ReleaseUses, use)
	}
	state, _ := releaseDataflowOperationV1(
		fn, binding, group, nil, filtered, cleanup, before, false, descriptors,
	)
	return state
}

func releaseDataflowNoUnwindV1(fn Function) bool {
	return fn.Summary != nil && fn.Summary.ThrowsType == "" && !fn.Summary.Async
}

func releaseDataflowOwnerAggregateUseV1(
	fn Function,
	op Operation,
	valueID string,
	typeName string,
) bool {
	if ownedStringAssemblyUseV7(fn, op, valueID, typeName) ||
		heapSumStorageAssemblyUseV10c(fn, op, valueID, typeName) {
		return true
	}
	if op.Kind != OpAggregate || !aggregateBirthNoteV1(op.Note) {
		return false
	}
	if releaseOperationValuesContain(valueID, op.Outputs) {
		return false
	}
	if len(op.Outputs) != 1 || op.Outputs[0] == "" ||
		strings.ContainsRune(op.Outputs[0], '.') {
		return false
	}
	if !canonicalLoopScalarElementOwnerTypeV1(typeName) {
		return false
	}
	still, unwrapped := releaseDataflowAggregateIsElementReadOnlyV1(
		fn,
		op.ID,
		op.Outputs[0],
	)
	if !still {
		return false
	}
	if !unwrapped {
		return true
	}
	return releaseDataflowUnwrappedLocalsAreReadOnlyV1(
		fn,
		op.ID,
		valueID,
		typeName,
	)
}

func releaseDataflowUnwrappedLocalsAreReadOnlyV1(
	fn Function,
	birthID string,
	valueID string,
	typeName string,
) bool {
	for _, value := range fn.Values {
		if value.Kind != ValueLocal || value.Type != typeName {
			continue
		}
		name := value.Lifetime.Owner
		if name == "" || releaseOperationValueMatches(valueID, name) {
			continue
		}
		if !releaseDataflowSliceLocalIsElementReadOnlyV1(
			fn,
			birthID,
			name,
		) {
			return false
		}
	}
	return true
}

const structAggregateBirthNoteV1 = "struct aggregate"

// sumAggregateBirthNoteV1 marks an enum or optional value built into a local
// from payloads, which releases like a struct aggregate.
const sumAggregateBirthNoteV1 = "sum aggregate"

func aggregateBirthNoteV1(note string) bool {
	return note == structAggregateBirthNoteV1 || note == sumAggregateBirthNoteV1
}

func canonicalLoopScalarElementOwnerTypeV1(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

func canonicalLoopValueEscapesV1(value Value) bool {
	switch value.Escape {
	case EscapeNoEscape, EscapeUnknown, EscapeConservative:
		return false
	default:
		return true
	}
}

func releaseDataflowAggregateIsElementReadOnlyV1(
	fn Function,
	birthID string,
	name string,
) (bool, bool) {
	unwrapped := false
	for _, op := range fn.Ops {
		if op.ID == birthID {
			continue
		}
		for _, path := range op.Outputs {
			if releasePathIsRootedAtV1(path, name) {
				return false, false
			}
		}
		for index, path := range op.Inputs {
			if !releasePathIsRootedAtV1(path, name) {
				continue
			}
			if releaseDataflowUnwrapGuardV1(op, path, name) {
				unwrapped = true
				continue
			}
			if op.Kind != OpIndexLoad || index != 0 ||
				len(op.Inputs) != 2 || path == name {
				return false, false
			}
		}
	}
	return true, unwrapped
}

func releaseDataflowSliceLocalIsElementReadOnlyV1(
	fn Function,
	birthID string,
	name string,
) bool {
	for _, op := range fn.Ops {
		if op.ID == birthID {
			continue
		}
		for _, path := range op.Outputs {
			if releasePathIsRootedAtV1(path, name) {
				return false
			}
		}
		for index, path := range op.Inputs {
			if !releasePathIsRootedAtV1(path, name) {
				continue
			}
			if op.Kind != OpIndexLoad || index != 0 ||
				len(op.Inputs) != 2 {
				return false
			}
		}
	}
	return true
}

func releaseDataflowUnwrapGuardV1(
	op Operation,
	path string,
	name string,
) bool {
	return op.Kind == OpGuard && path != name &&
		len(op.Inputs) == 1 && len(op.Outputs) == 0 &&
		op.Inputs[0] == path && op.Note == path
}

func releasePathIsRootedAtV1(path string, name string) bool {
	return path == name || strings.HasPrefix(path, name+".")
}

func (b *builder) rememberReleaseCleanupPointV1(stmt frontend.Stmt) {
	if b.releaseCleanupPoints == nil {
		b.releaseCleanupPoints = map[frontend.Stmt]releaseCleanupPointV1{}
	}
	b.releaseCleanupPoints[stmt] = b.currentReleaseCleanupPointV1()
}

func (b *builder) currentReleaseCleanupPointV1() releaseCleanupPointV1 {
	point := releaseCleanupPointV1{block: b.current}
	block := b.blocks[b.blockIndex[b.current]]
	if len(block.Ops) != 0 {
		point.after = block.Ops[len(block.Ops)-1]
	}
	return point
}

func (p *cleanupPlanBuilder) bindReleaseCleanupPointV1(start int, stmt frontend.Stmt) {
	if p.builder == nil {
		return
	}
	bindAutomatic := p.builder.releaseLifecycleHasControlFlow() ||
		len(p.builder.conditionalDeferredSourcesV1) != 0
	point, found := p.builder.releaseCleanupPoints[stmt]
	if found {
		p.bindDeferredReleaseExitV2(start, point)
		for i := start; i < len(p.actions); i++ {
			if p.actions[i].ReleaseBindingID != "" &&
				(bindAutomatic || p.actions[i].Kind == cleanupKindDeferredOwned) {
				p.actions[i].Block = point.block
				p.actions[i].AfterOp = point.after
			}
		}
	}
	// After the rebinding above, so the join releases keep their own points.
	p.flushConditionalConsumeJoinReleasesV1()
}

// conditionalConsumeJoinReleaseV1 is one release that
// releaseConditionalConsumeAtIfJoinV1 placed on an arm's edge into an if join.
type conditionalConsumeJoinReleaseV1 struct {
	source    string
	ownerPath string
	binding   ReleaseBindingV1
	point     releaseCleanupPointV1
}

// conditionalConsumeJoinsKeyV1 files the pending join releases in the
// builder's cleanup point map, the one builder table that outlives the walk
// and is read by the planner. Its type is no statement type, so no statement
// point is shadowed and a type switch over the keys never mistakes it for one.
type conditionalConsumeJoinsKeyV1 struct {
	frontend.Stmt
}

func (b *builder) recordConditionalConsumeJoinReleaseV1(
	release conditionalConsumeJoinReleaseV1,
) {
	if b.releaseCleanupPoints == nil {
		b.releaseCleanupPoints = map[frontend.Stmt]releaseCleanupPointV1{}
	}
	key := conditionalConsumeJoinsKeyV1{}
	pending := b.releaseCleanupPoints[key]
	pending.joins = append(pending.joins, release)
	b.releaseCleanupPoints[key] = pending
}

// flushConditionalConsumeJoinReleasesV1 appends, once, the join releases the
// walk recorded. The walk finishes before planning starts, so the first
// planner edge to bind a point sees every one of them; the walk order fixes
// their order, so the plan digest stays deterministic. Each release keeps the
// binding and point the builder chose: it is appended after the rebinding of
// the edge that flushed it, and every later edge takes its start index after
// this append, so no later edge renames it to another generation or point.
// A release that is never flushed leaves its path open, which the dataflow
// verifier refuses. The builder already refuses to place a release in a
// function with a closed conditional defer, or in one checked without an
// explicit V2 memory runtime choice; the checks here are the backstop.
// An owner the finished walk consumes at more than one site is dropped too,
// so it keeps that refusal rather than reach lowering's one-site owner token.
func (p *cleanupPlanBuilder) flushConditionalConsumeJoinReleasesV1() {
	if p == nil || p.builder == nil || p.builder.releaseCleanupPoints == nil {
		return
	}
	key := conditionalConsumeJoinsKeyV1{}
	pending, found := p.builder.releaseCleanupPoints[key]
	if !found {
		return
	}
	delete(p.builder.releaseCleanupPoints, key)
	if len(p.builder.conditionalDeferredSourcesV1) != 0 ||
		!p.builder.fn.ExplicitMemoryRuntimeV2 {
		return
	}
	for _, release := range pending.joins {
		if p.builder.conditionalConsumeSitesV1(release.binding.ID) != 1 {
			continue
		}
		p.actions = append(p.actions, CleanupAction{
			Kind:                cleanupKindOwnedValue,
			OwnerPath:           release.ownerPath,
			Source:              release.source,
			Order:               len(p.actions),
			ReleaseBindingID:    release.binding.ID,
			ReleaseDescriptorID: release.binding.DescriptorID,
			Block:               release.point.block,
			AfterOp:             release.point.after,
		})
	}
}

// verifyCanonicalReleaseLifecycleV1 computes a least fixed point before checking
// obligations. Checking during propagation would depend on predecessor order.
func verifyCanonicalReleaseLifecycleV1(fn Function) error {
	return verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn, nil)
}

func verifyCanonicalReleaseLifecycleWithDescriptorsV1(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if len(fn.LoopCurrentOwnerPhisV1) != 0 {
		return verifyLoopCurrentOwnerPhiV1(fn, descriptors)
	}
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return err
	}
	if err := verifyTryOutcomeEdgesV1(fn, blocks, ops, descriptors); err != nil {
		return err
	}
	if err := releaseDataflowMaterializedCFGV1(fn); err != nil {
		return err
	}
	if err := releaseDataflowOperationMembershipV1(fn, blocks); err != nil {
		return err
	}
	if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
		return err
	}
	if err := releaseDataflowMaterializationV1(fn); err != nil {
		return err
	}
	if err := releaseDataflowNestedIslandZeroMarkersV2(fn, ops, descriptors); err != nil {
		return err
	}
	if err := releaseDataflowNestedIslandActiveMarkersV2(fn, ops, descriptors); err != nil {
		return err
	}
	for _, block := range fn.Blocks {
		for index, id := range block.Ops {
			if ops[id].Kind != OpReturn && ops[id].Kind != OpThrow {
				continue
			}
			if index != len(block.Ops)-1 || len(block.Succs) != 0 {
				return fmt.Errorf("plir verifier: %s invalid terminal position at %s",
					fn.Name, ops[id].Source)
			}
		}
	}
	seen := map[string]bool{}
	for _, binding := range fn.ReleaseBindings {
		if seen[binding.ID] {
			continue
		}
		group := releaseDataflowBindingGroupV1(fn, binding)
		for id := range group {
			seen[id] = true
		}
		for _, member := range fn.ReleaseBindings {
			if !group[member.ID] {
				continue
			}
			if err := releaseDataflowAliasesV1(fn, member, descriptors); err != nil {
				return err
			}
		}
		if err := verifyCanonicalGuardedReleaseGroupV1(
			fn,
			group,
			descriptors,
		); err != nil {
			return err
		}
		cleanup := map[string][]CleanupAction{}
		for _, action := range fn.CleanupPlan {
			if !group[action.ReleaseBindingID] {
				continue
			}
			if action.Kind != cleanupKindOwnedValue &&
				action.Kind != cleanupKindOwnedAllocation &&
				action.Kind != cleanupKindDeferredOwned {
				return fmt.Errorf("plir verifier: %s invalid owned cleanup kind", fn.Name)
			}
			matched := false
			if action.Block != "" {
				block, found := blocks[action.Block]
				if !found || action.AfterOp != "" &&
					!containsString(block.Ops, action.AfterOp) {
					return fmt.Errorf("plir verifier: %s invalid cleanup point", fn.Name)
				}
				if releaseCleanupPointMatchesSourceV1(action, ops) {
					key := action.AfterOp
					if key == "" {
						key = block.ID + "@entry"
					}
					cleanup[key] = append(cleanup[key], action)
					matched = true
				}
			}
			for position := range fn.Ops {
				op := &fn.Ops[position]
				if !matched && (op.Kind == OpReturn || op.Kind == OpThrow) &&
					action.Source == string(op.Kind)+"@"+op.Source {
					cleanup[op.ID] = append(cleanup[op.ID], action)
					matched = true
				}
			}
			if !matched {
				return fmt.Errorf(
					"plir verifier: %s unmaterialized cleanup edge %q",
					fn.Name, action.Source,
				)
			}
		}
		aliases := releaseDataflowReadAliasesV1(fn, group)
		incoming := map[string]releaseStateV1{}
		initial := releaseUnbornV1
		for _, member := range fn.ReleaseBindings {
			if group[member.ID] && strings.HasPrefix(member.BirthID, "entry:param:") {
				initial = releaseLiveV1
			}
		}
		readAliases := releaseDataflowReadAliasesAtOpsV1(
			fn, binding, group, aliases, ops, cleanup, initial, descriptors,
		)
		for _, block := range fn.Blocks {
			if block.Entry {
				incoming[block.ID] = initial
			}
		}
		changed := true
		for changed {
			changed = false
			for _, block := range fn.Blocks {
				state := incoming[block.ID]
				if state == 0 {
					continue
				}
				state, _ = releaseDataflowOperationV1(
					fn, binding, group, aliases, Operation{}, cleanup[block.ID+"@entry"], state,
					false, descriptors,
				)
				errorState := releaseStateV1(0)
				for _, id := range block.Ops {
					before := state
					state, _ = releaseDataflowOperationV1(
						fn, binding, group, aliases, ops[id], cleanup[id], state, false, descriptors,
					)
					if id == block.Ops[len(block.Ops)-1] && ops[id].Kind == OpCall {
						errorState = releaseTryErrorStateV1(
							fn, binding, group, ops[id], cleanup[id], before, descriptors,
						)
					}
				}
				for _, successor := range block.Succs {
					next := state
					if blocks[successor].Kind == "try_error" {
						next = errorState
					}
					joined := incoming[successor] | next
					if joined != incoming[successor] {
						incoming[successor] = joined
						changed = true
					}
				}
			}
		}
		for _, block := range fn.Blocks {
			state := incoming[block.ID]
			if state == 0 {
				continue
			}
			state, err = releaseDataflowOperationV1(
				fn, binding, group, aliases, Operation{}, cleanup[block.ID+"@entry"], state,
				true, descriptors,
			)
			if err != nil {
				return err
			}
			for _, id := range block.Ops {
				activeAliases := aliases
				if readAliases != nil {
					activeAliases = readAliases[id]
				}
				activeAliases = ownedStringSuccessorReadAliasesV8(fn, group, ops[id], activeAliases)
				state, err = releaseDataflowOperationV1(
					fn, binding, group, activeAliases, ops[id], cleanup[id], state, true,
					descriptors,
				)
				if err != nil {
					return err
				}
			}
			if len(block.Succs) == 0 && state&releaseLiveV1 != 0 {
				return releaseDataflowErrorV1(
					fn, binding, "is not released on every path", block.Source,
				)
			}
		}
	}
	return nil
}

// verifyCanonicalGuardedReleaseGroupV1 admits only a whole enum or optional
// claim whose authenticated descriptor supplies its runtime discriminant.
// verifyProgramReleaseContracts has already checked that each use and cleanup
// carries the descriptor's exact guard set. The dataflow lattice can therefore
// treat a guarded terminal as closing the one root claim: the descriptor, not
// the static control-flow path, decides which child action runs at runtime.
func verifyCanonicalGuardedReleaseGroupV1(
	fn Function,
	group map[string]bool,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	guarded := false
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			guarded = guarded || group[use.BindingID] && len(use.GuardIDs) != 0
		}
	}
	for _, action := range fn.CleanupPlan {
		guarded = guarded || group[action.ReleaseBindingID] && len(action.GuardIDs) != 0
	}
	for _, binding := range fn.ReleaseBindings {
		if group[binding.ID] && len(binding.DropFlags) != 0 {
			guarded = true
		}
	}
	if !guarded {
		return nil
	}
	if descriptors == nil {
		return fmt.Errorf("plir verifier: %s guarded release lifecycle lacks descriptor proof", fn.Name)
	}
	for _, binding := range fn.ReleaseBindings {
		if !group[binding.ID] {
			continue
		}
		descriptor, found := descriptors[binding.DescriptorID]
		if !found || descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
			(descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum &&
				descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional &&
				!guardedStructSumDescriptorV15(descriptor, descriptors)) {
			return fmt.Errorf(
				"plir verifier: %s guarded release binding %q is not a sum descriptor",
				fn.Name,
				binding.ID,
			)
		}
		if len(binding.DropFlags) != 0 {
			return fmt.Errorf(
				"plir verifier: %s guarded release binding %q has mutable drop state",
				fn.Name,
				binding.ID,
			)
		}
		guards := descriptorScopedReleaseGuardIDs(binding.DescriptorID, descriptors)
		if len(guards) == 0 || len(binding.Tokens) == 0 {
			return fmt.Errorf(
				"plir verifier: %s guarded release binding %q lacks discriminant authority",
				fn.Name,
				binding.ID,
			)
		}
		for _, token := range binding.Tokens {
			if token.LeafPath == "" {
				return fmt.Errorf(
					"plir verifier: %s guarded release binding %q has an unscoped token",
					fn.Name,
					binding.ID,
				)
			}
		}
	}
	return nil
}

func releaseDataflowOperationV1(
	fn Function,
	binding ReleaseBindingV1,
	group map[string]bool,
	aliases map[string]bool,
	op Operation,
	cleanup []CleanupAction,
	state releaseStateV1,
	check bool,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (releaseStateV1, error) {
	mentioned := false
	for _, use := range op.ReleaseUses {
		if !group[use.BindingID] {
			continue
		}
		mentioned = true
		if use.Role == ReleaseUseProduce {
			if check && state&releaseLiveV1 != 0 {
				return state, releaseDataflowErrorV1(
					fn, binding, "is not released on every path", op.Source,
				)
			}
			state = releaseLiveV1
		} else {
			if check && state == releaseUnbornV1 {
				return state, fmt.Errorf("plir verifier: %s owner %s released before birth at %s",
					fn.Name, binding.ValueID, op.Source)
			}
			if check && state != releaseLiveV1 {
				return state, releaseDataflowErrorV1(
					fn, binding, releaseDataflowNotLiveDefectV1(state, "release"), op.Source,
				)
			}
			state = releaseReleasedV1
		}
	}
	if check && !mentioned && state&releaseLiveV1 != 0 {
		for _, member := range fn.ReleaseBindings {
			if group[member.ID] && releaseOperationValuesContain(member.ValueID, op.Outputs) {
				return state, releaseDataflowErrorV1(
					fn, binding, "is not released on every path", op.Source,
				)
			}
		}
	}
	if check && state&releaseLiveV1 != 0 && op.Kind == OpCall &&
		!op.CallNoUnwind && !releaseDataflowNoUnwindV1(fn) {
		blocks := map[string]BasicBlock{}
		for _, block := range fn.Blocks {
			blocks[block.ID] = block
		}
		if !releaseDataflowCaughtCallV1(blocks, op.Block, op.ID, op.Kind) {
			return state, fmt.Errorf("plir verifier: %s unmaterialized call unwind at %s",
				fn.Name, op.Source)
		}
	}
	if check && !mentioned && state != releaseLiveV1 {
		for alias := range aliases {
			if releaseDataflowInputReadsV1(alias, op.Inputs) &&
				!releaseDataflowInactiveSumReturnLeafV1(fn, binding, op, state, descriptors) &&
				!releaseDataflowInactiveSumRootReadV16(fn, group, alias, op, state) &&
				!releaseDataflowLeafPhaseAssemblyV16(fn, binding, group, op, state, descriptors) &&
				!releaseDataflowTransferredHeaderLengthV13(fn, group, aliases, op, state) {
				return state, releaseDataflowErrorV1(
					fn, binding, releaseDataflowNotLiveDefectV1(state, "use"), op.Source,
				)
			}
		}
	}
	for _, action := range cleanup {
		if check && state == releaseUnbornV1 {
			return state, fmt.Errorf("plir verifier: %s owner %s released before birth at %s",
				fn.Name, binding.ValueID, action.Source)
		}
		if check && state != releaseLiveV1 {
			return state, releaseDataflowErrorV1(
				fn, binding, releaseDataflowNotLiveDefectV1(state, "release"), action.Source,
			)
		}
		state = releaseReleasedV1
	}
	return state, nil
}

// releaseDataflowNotLiveDefectV1 names why an owner is not live on every
// incoming path of a release or use. A path that already released it wins;
// otherwise some path reaches the site before the owner was created.
func releaseDataflowNotLiveDefectV1(state releaseStateV1, site string) string {
	if state&releaseReleasedV1 != 0 {
		if site == "release" {
			return "is released twice"
		}
		return "is used after release"
	}
	return "is not created on every path before " + site
}

func releaseDataflowMaterializationV1(fn Function) error {
	births := map[string]int{}
	exits := map[string]bool{}
	for _, op := range fn.Ops {
		if op.Kind == OpReturn || op.Kind == OpThrow {
			key := string(op.Kind) + "@" + op.Source
			if exits[key] {
				return fmt.Errorf("plir verifier: %s has two exits at %s", fn.Name, op.Source)
			}
			exits[key] = true
		}
		switch op.Kind {
		case OpAllocIntent, OpAggregate, OpAssign, OpClosure, OpForSlice,
			OpGlobalStore, OpGuard, OpIndexLoad, OpIndexStore, OpPrint, OpRelease,
			OpSliceWindow, OpReturn, OpThrow, OpUnsafe:
		case OpCatchResult:
			if _, err := ownedSliceCatchResultCallV2(fn, op); err != nil {
				return err
			}
		case OpHeapStructCatchResultV4:
			if _, err := heapStructCatchResultCallV4(fn, op); err != nil {
				return err
			}
		case OpCall:
			if op.CallDispatch == CallDispatchIndirect {
				if op.RuntimeCallbackTransferV12 == nil {
					return fmt.Errorf(
						"plir verifier: %s indirect release call at %s", fn.Name, op.ID,
					)
				}
				if err := verifyRuntimeCallbackTransferV12(fn, op, nil); err != nil {
					return err
				}
			}
			if op.CallNoUnwind && (op.CallDispatch != CallDispatchDirect || op.CallTarget == "") {
				return fmt.Errorf("plir verifier: %s invalid non-unwinding call at %s", fn.Name, op.ID)
			}
		default:
			return fmt.Errorf("plir verifier: %s unsupported release operation %s", fn.Name, op.Kind)
		}
		for _, use := range op.ReleaseUses {
			valid := false
			switch use.Role {
			case ReleaseUseProduce:
				births[use.BindingID]++
				valid = op.Kind == OpAllocIntent || op.Kind == OpAssign ||
					op.Kind == OpCatchResult && OwnedSliceCatchResultBirthV2(fn, op) ||
					op.Kind == OpHeapStructCatchResultV4 && HeapStructCatchResultBirthV4(fn, op) ||
					op.Kind == OpIndexLoad ||
					op.Kind == OpCall && op.CallDispatch == CallDispatchDirect && op.CallTarget != ""
			case ReleaseUseDrop:
				valid = op.Kind == OpRelease
			case ReleaseUseConsume:
				valid = op.Kind == OpCall
			case ReleaseUseTransfer:
				valid = op.Kind == OpReturn || op.Kind == OpThrow || op.Kind == OpAssign ||
					op.Kind == OpIndexStore
			}
			if !valid {
				return fmt.Errorf("plir verifier: %s invalid %s at %s", fn.Name, use.Role, op.ID)
			}
		}
	}
	for _, binding := range fn.ReleaseBindings {
		want := 1
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			want = 0
		}
		if births[binding.ID] != want {
			return fmt.Errorf("plir verifier: %s invalid release birth count for %s",
				fn.Name, binding.ValueID)
		}
	}
	return nil
}

func releaseCleanupPointMatchesSourceV1(
	action CleanupAction,
	ops map[string]Operation,
) bool {
	if action.AfterOp == "" {
		return true
	}
	op, found := ops[action.AfterOp]
	if !found || op.Kind != OpReturn && op.Kind != OpThrow {
		return found
	}
	return action.Source == string(op.Kind)+"@"+op.Source
}

// Alias closure depends on the function, not the evolving lattice state.
// Compute it once per binding group instead of once per operation and pass.
func releaseDataflowReadAliasesV1(fn Function, group map[string]bool) map[string]bool {
	aliases := map[string]bool{}
	for _, binding := range fn.ReleaseBindings {
		if group[binding.ID] {
			aliases[binding.ValueID] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, value := range fn.Values {
			if value.Kind != ValueView || aliases[value.ID] {
				continue
			}
			for alias := range aliases {
				if releaseOperationValueMatches(alias, value.Lifetime.Owner) {
					aliases[value.ID] = true
					changed = true
				}
			}
		}
		for position := range fn.Ops {
			op := &fn.Ops[position]
			if op.Kind == OpAllocIntent {
				for _, binding := range fn.ReleaseBindings {
					if group[binding.ID] && releaseDataflowIslandAllocationV2(fn, *op, binding) {
						output := op.Outputs[0]
						if !aliases[output] {
							aliases[output], changed = true, true
						}
					}
				}
			}
			if op.Kind != OpSliceWindow && op.Kind != OpCall && op.Kind != OpAssign {
				continue
			}
			if op.Kind == OpAssign && len(op.ReleaseUses) != 0 {
				continue
			}
			reads := false
			for alias := range aliases {
				reads = reads || releaseDataflowInputReadsV1(alias, op.Inputs)
			}
			if reads {
				for _, output := range op.Outputs {
					if op.Kind == OpCall || op.Kind == OpAssign {
						view := false
						for _, value := range fn.Values {
							view = view || value.Kind == ValueView &&
								releaseOperationValueMatches(value.ID, output)
						}
						if !view {
							continue
						}
					}
					id := output
					if !strings.ContainsRune(id, ':') {
						id = "view:" + id
					}
					if !aliases[id] {
						aliases[id] = true
						changed = true
					}
				}
			}
		}
	}
	return aliases
}

// An overwritten field stops naming its previous allocation. Saved views keep
// their old identity. Union at a join retains every possible alias, so a read
// remains an error if any reaching path still names a released allocation.
func releaseDataflowNestedIslandOldRootV2(
	binding ReleaseBindingV1,
) (string, string, bool) {
	if binding.TypeName != "island" ||
		!strings.HasPrefix(binding.ValueID, "local:") {
		return "", "", false
	}
	path := releaseDataflowValuePathV1(binding.ValueID)
	root, suffix, found := strings.Cut(path, ".value.")
	if !found || root == "" || strings.Contains(root, ".") ||
		!strings.HasSuffix(suffix, ".0") {
		return "", "", false
	}
	caseName := strings.TrimSuffix(suffix, ".0")
	if caseName == "" || strings.Contains(caseName, ".") {
		return "", "", false
	}
	return root, caseName, true
}

// The semantic descriptor pool binds the checked optional/enum shape by its
// stable shape key. Recompute only those two closed shape IDs here, so a PLIR
// marker cannot choose the other enum's empty ordinal in the same program.
func releaseDataflowSumShapeIDV2(
	layout releasecontract.ReleaseLayoutKind, typeName string, arity uint32,
) string {
	payload := struct {
		Schema string                            `json:"schema"`
		Layout releasecontract.ReleaseLayoutKind `json:"layout"`
		Key    string                            `json:"key"`
		Arity  uint32                            `json:"arity"`
		Length uint32                            `json:"length"`
	}{
		Schema: "tetra.release-shape.v1", Layout: layout,
		Key: "tetra.owned-aggregate." + typeName + ".v1", Arity: arity,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return releasecontract.ReleaseShapeDigestPrefix + hex.EncodeToString(sum[:])
}

func releaseDataflowNestedIslandZeroRebindV2(
	fn Function,
	binding ReleaseBindingV1,
	op Operation,
	previous Operation,
	rhs Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	root, oldCase, found := releaseDataflowNestedIslandOldRootV2(binding)
	if !found || op.Kind != OpAssign ||
		op.Note != nestedIslandZeroRootRebindNoteV2 ||
		len(op.Inputs) != 1 || len(op.Outputs) != 1 ||
		op.Outputs[0] != root || len(op.ReleaseUses) != 0 ||
		op.Source == "" || op.Source != previous.Source ||
		previous.Kind != OpRelease || previous.Block != op.Block ||
		previous.Note != "owned overwrite drops previous value after RHS evaluation" ||
		len(previous.Inputs) != 1 || previous.Inputs[0] != binding.ValueID ||
		len(previous.Outputs) != 0 || len(previous.ReleaseUses) != 1 ||
		previous.ReleaseUses[0].Role != ReleaseUseDrop ||
		previous.ReleaseUses[0].BindingID != binding.ID ||
		previous.ReleaseUses[0].DescriptorID != binding.DescriptorID ||
		rhs.Kind != OpAggregate || rhs.Block != op.Block ||
		rhs.Source != op.Source || rhs.Note != nestedIslandZeroRHSNoteV2 ||
		len(rhs.Inputs) != 1 || len(rhs.Outputs) != 1 ||
		len(rhs.ReleaseUses) != 0 || rhs.Outputs[0] != op.Inputs[0] ||
		!strings.HasPrefix(rhs.Outputs[0], root+"$overwrite") ||
		descriptors == nil {
		return false
	}
	outerType := ""
	for _, value := range fn.Values {
		if value.ID == valueID(ValueLocal, root) && value.Kind == ValueLocal {
			if outerType != "" {
				return false
			}
			outerType = value.Type
		}
	}
	if !strings.HasSuffix(outerType, "?") {
		return false
	}
	innerType := strings.TrimSuffix(outerType, "?")
	if innerType == "" {
		return false
	}
	outerShape := releaseDataflowSumShapeIDV2(
		releasecontract.ReleaseLayoutOptional, outerType, 1,
	)
	innerShape := releaseDataflowSumShapeIDV2(
		releasecontract.ReleaseLayoutEnum, innerType, 2,
	)
	matching := 0
	oldOrdinal := int32(-1)
	for _, outer := range descriptors {
		if outer.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
			outer.Layout.ShapeID != outerShape || outer.Layout.Arity != 1 ||
			len(outer.Children) != 1 {
			continue
		}
		child := outer.Children[0]
		if child.Path != "value" || len(child.Guards) != 1 ||
			child.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent {
			continue
		}
		inner, exists := descriptors[child.DescriptorID]
		if !exists || inner.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			inner.Layout.ShapeID != innerShape || inner.Layout.Arity != 2 ||
			len(inner.Children) != 1 {
			continue
		}
		owned := inner.Children[0]
		if owned.Path != oldCase+".0" || owned.DescriptorID != binding.DescriptorID ||
			len(owned.Guards) != 1 ||
			owned.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			owned.Guards[0].ExpectedOrdinal == nil {
			continue
		}
		ordinal := *owned.Guards[0].ExpectedOrdinal
		if ordinal != 0 && ordinal != 1 {
			return false
		}
		matching++
		oldOrdinal = ordinal
	}
	if matching != 1 {
		return false
	}
	if rhs.Inputs[0] == "zero_sum:none" {
		return true
	}
	return rhs.Inputs[0] == fmt.Sprintf(
		"zero_sum:enum:%s.empty:%d", innerType, 1-oldOrdinal,
	)
}

func releaseDataflowNestedIslandZeroMarkersV2(
	fn Function,
	ops map[string]Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	paired := map[string]bool{}
	for _, block := range fn.Blocks {
		for index, id := range block.Ops {
			op := ops[id]
			candidate := op.Note == nestedIslandZeroRootRebindNoteV2
			if op.Kind == OpAssign && len(op.Inputs) == 1 {
				candidate = candidate || strings.HasPrefix(op.Inputs[0], "zero_sum:")
			}
			if !candidate {
				continue
			}
			if index < 2 {
				return fmt.Errorf(
					"plir verifier: %s zero-owner root rebind lacks ordered RHS and release",
					fn.Name,
				)
			}
			previous := ops[block.Ops[index-1]]
			rhs := ops[block.Ops[index-2]]
			if paired[previous.ID] {
				return fmt.Errorf("plir verifier: %s duplicate zero-owner root rebind", fn.Name)
			}
			valid := false
			for _, binding := range fn.ReleaseBindings {
				if releaseDataflowNestedIslandZeroRebindV2(
					fn, binding, op, previous, rhs, descriptors,
				) {
					if valid {
						return fmt.Errorf("plir verifier: %s ambiguous zero-owner root rebind", fn.Name)
					}
					valid = true
				}
			}
			if !valid {
				return fmt.Errorf("plir verifier: %s invalid zero-owner root rebind", fn.Name)
			}
			paired[previous.ID] = true
		}
	}
	return nil
}

// The direct active overwrite is one straight-line generation change. The
// old capability is released only after a distinct direct birth, and the
// scratch binding transfers exactly once into a new target binding. The
// final root marker cannot be used without that complete ordered sequence.
func releaseDataflowNestedIslandActiveMarkersV2(
	fn Function,
	ops map[string]Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	for _, block := range fn.Blocks {
		for index, id := range block.Ops {
			op := ops[id]
			candidate := op.Note == nestedIslandActiveRootRebindNoteV2 ||
				op.Kind == OpAssign && len(op.Inputs) == 1 &&
					strings.HasPrefix(op.Inputs[0], "active_sum:")
			if !candidate {
				continue
			}
			valid := false
			for _, binding := range fn.ReleaseBindings {
				if releaseDataflowNestedIslandActiveRebindV2(
					fn, binding, block, index, ops, descriptors,
				) {
					if valid {
						return fmt.Errorf("plir verifier: %s ambiguous active Island root rebind", fn.Name)
					}
					valid = true
				}
			}
			if !valid {
				return fmt.Errorf("plir verifier: %s invalid active Island root rebind", fn.Name)
			}
		}
		for index, id := range block.Ops {
			op := ops[id]
			if op.Kind != OpAssign || len(op.Inputs) != 1 ||
				len(op.ReleaseUses) != 2 ||
				op.ReleaseUses[0].Role != ReleaseUseTransfer ||
				op.ReleaseUses[1].Role != ReleaseUseProduce ||
				!strings.Contains(op.Inputs[0], "$overwrite") {
				continue
			}
			staged := false
			for _, binding := range fn.ReleaseBindings {
				if binding.ID == op.ReleaseUses[0].BindingID &&
					binding.TypeName == "island" &&
					strings.Contains(binding.ValueID, "$overwrite") {
					staged = true
				}
			}
			if staged && (index+1 >= len(block.Ops) ||
				ops[block.Ops[index+1]].Note != nestedIslandActiveRootRebindNoteV2) {
				return fmt.Errorf("plir verifier: %s active Island transfer lacks root rebind", fn.Name)
			}
		}
	}
	return nil
}

func releaseDataflowNestedIslandActiveRebindV2(
	fn Function,
	old ReleaseBindingV1,
	block BasicBlock,
	index int,
	ops map[string]Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if releaseDataflowDirectIslandEnumActiveRebindV13(
		fn, old, block, index, ops, descriptors,
	) {
		return true
	}
	root, oldCase, found := releaseDataflowNestedIslandOldRootV2(old)
	if !found || oldCase != "held" || index < 5 || descriptors == nil {
		return false
	}
	producer := ops[block.Ops[index-5]]
	inner := ops[block.Ops[index-4]]
	outer := ops[block.Ops[index-3]]
	drop := ops[block.Ops[index-2]]
	move := ops[block.Ops[index-1]]
	marker := ops[block.Ops[index]]
	if marker.Kind != OpAssign || marker.Note != nestedIslandActiveRootRebindNoteV2 ||
		len(marker.Inputs) != 1 || len(marker.Outputs) != 1 ||
		marker.Outputs[0] != root || len(marker.ReleaseUses) != 0 ||
		marker.Source == "" || marker.Source != drop.Source ||
		marker.Source != move.Source ||
		producer.Kind != OpCall || producer.Note != "core.island_new" ||
		len(producer.Inputs) != 1 || len(producer.Outputs) != 1 ||
		len(producer.ReleaseUses) != 1 ||
		producer.ReleaseUses[0].Role != ReleaseUseProduce ||
		inner.Kind != OpAggregate || inner.Note != sumAggregateBirthNoteV1 ||
		len(inner.Inputs) != 1 || len(inner.Outputs) != 1 ||
		len(inner.ReleaseUses) != 0 ||
		outer.Kind != OpAggregate || outer.Note != sumAggregateBirthNoteV1 ||
		len(outer.Inputs) != 1 || len(outer.Outputs) != 1 ||
		len(outer.ReleaseUses) != 0 ||
		drop.Kind != OpRelease ||
		drop.Note != "owned overwrite drops previous value after RHS evaluation" ||
		len(drop.Inputs) != 1 || drop.Inputs[0] != old.ValueID ||
		len(drop.Outputs) != 0 || len(drop.ReleaseUses) != 1 ||
		drop.ReleaseUses[0].Role != ReleaseUseDrop ||
		drop.ReleaseUses[0].BindingID != old.ID ||
		drop.ReleaseUses[0].DescriptorID != old.DescriptorID ||
		move.Kind != OpAssign || move.Note != "local assignment" ||
		len(move.Inputs) != 1 || len(move.Outputs) != 1 ||
		move.Outputs[0] != releaseDataflowValuePathV1(old.ValueID) ||
		len(move.ReleaseUses) != 2 ||
		move.ReleaseUses[0].Role != ReleaseUseTransfer ||
		move.ReleaseUses[1].Role != ReleaseUseProduce {
		return false
	}
	stagedLeaf := releaseDataflowValuePathV1(producer.Outputs[0])
	stagedRoot, suffix, ok := strings.Cut(stagedLeaf, ".value.held.0")
	if !ok || suffix != "" ||
		!strings.HasPrefix(stagedRoot, root+"$overwrite") ||
		inner.Inputs[0] != stagedLeaf ||
		inner.Outputs[0] != stagedRoot+".value" ||
		outer.Inputs[0] != inner.Outputs[0] ||
		outer.Outputs[0] != stagedRoot ||
		move.Inputs[0] != stagedLeaf {
		return false
	}
	var staged, next ReleaseBindingV1
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == producer.ReleaseUses[0].BindingID {
			staged = binding
		}
		if binding.ID == move.ReleaseUses[1].BindingID {
			next = binding
		}
	}
	if staged.ID == "" || next.ID == "" ||
		staged.ID == old.ID || next.ID == old.ID || staged.ID == next.ID ||
		staged.ValueID != producer.Outputs[0] ||
		staged.BirthID != producer.ID+":output:0" ||
		staged.TypeName != "island" || staged.DescriptorID != old.DescriptorID ||
		move.ReleaseUses[0].BindingID != staged.ID ||
		move.ReleaseUses[0].DescriptorID != old.DescriptorID ||
		next.ValueID != old.ValueID || next.BirthID != move.ID+":output:0" ||
		next.TypeName != "island" || next.DescriptorID != old.DescriptorID ||
		move.ReleaseUses[1].DescriptorID != old.DescriptorID {
		return false
	}
	rootType := ""
	for _, value := range fn.Values {
		if value.ID == valueID(ValueLocal, root) && value.Kind == ValueLocal {
			if rootType != "" {
				return false
			}
			rootType = value.Type
		}
	}
	if !strings.HasSuffix(rootType, "?") {
		return false
	}
	innerType := strings.TrimSuffix(rootType, "?")
	outerShape := releaseDataflowSumShapeIDV2(
		releasecontract.ReleaseLayoutOptional, rootType, 1,
	)
	innerShape := releaseDataflowSumShapeIDV2(
		releasecontract.ReleaseLayoutEnum, innerType, 2,
	)
	ordinal := int32(-1)
	matches := 0
	for _, outerDescriptor := range descriptors {
		if outerDescriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
			outerDescriptor.Layout.ShapeID != outerShape ||
			outerDescriptor.Layout.Arity != 1 ||
			len(outerDescriptor.Children) != 1 {
			continue
		}
		child := outerDescriptor.Children[0]
		if child.Path != "value" || len(child.Guards) != 1 ||
			child.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent {
			continue
		}
		innerDescriptor, exists := descriptors[child.DescriptorID]
		if !exists || innerDescriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			innerDescriptor.Layout.ShapeID != innerShape ||
			innerDescriptor.Layout.Arity != 2 || len(innerDescriptor.Children) != 1 {
			continue
		}
		owned := innerDescriptor.Children[0]
		if owned.Path != "held.0" || owned.DescriptorID != old.DescriptorID ||
			len(owned.Guards) != 1 ||
			owned.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			owned.Guards[0].ExpectedOrdinal == nil {
			continue
		}
		ordinal = *owned.Guards[0].ExpectedOrdinal
		matches++
	}
	if matches != 1 || ordinal != 0 && ordinal != 1 ||
		marker.Inputs[0] != fmt.Sprintf(
			"active_sum:enum:%s.held:%d", innerType, ordinal,
		) {
		return false
	}
	// The old birth must dominate the replacement. An early return before
	// replacement can still clean up the old generation on its own path.
	oldBirth := Operation{}
	oldBirthCount := 0
	for _, candidate := range fn.Ops {
		for _, use := range candidate.ReleaseUses {
			if use.BindingID == old.ID && use.Role == ReleaseUseProduce {
				oldBirth = candidate
				oldBirthCount++
			}
		}
	}
	if oldBirthCount != 1 || len(oldBirth.Outputs) != 1 ||
		old.BirthID != oldBirth.ID+":output:0" ||
		!Dominates(fn, oldBirth.Block, block.ID) {
		return false
	}
	if oldBirth.Kind == OpCall && oldBirth.Note == "core.island_new" {
		if oldBirth.Outputs[0] != old.ValueID {
			return false
		}
	} else if releaseDataflowValuePathV1(oldBirth.Outputs[0]) !=
		releaseDataflowValuePathV1(old.ValueID) ||
		!(releaseDataflowNestedIslandRootMarkerCountV4(fn, root) == 2 &&
			releaseDataflowNestedIslandChainBirthV3(
				fn, old, oldBirth, block, index, ops, descriptors,
			) || releaseDataflowNestedIslandRootMarkerCountV4(fn, root) > 2 &&
			releaseDataflowNestedIslandGenerationBirthV4(
				fn, old, oldBirth, block, index, ops, descriptors,
			)) {
		return false
	}
	if oldBirth.Block == block.ID {
		foundBefore := false
		for prior := 0; prior < index-5; prior++ {
			foundBefore = foundBefore || block.Ops[prior] == oldBirth.ID
		}
		if !foundBefore {
			return false
		}
	}
	return releaseDataflowNestedIslandOldPathV2(
		fn, old, oldBirth, block, index, ops,
	) && releaseDataflowNestedIslandRetiresOldV2(fn, old.ID, block, index, ops)
}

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

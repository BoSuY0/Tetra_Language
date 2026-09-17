package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func VerifyProgram(prog *Program) error {
	if prog == nil {
		return fmt.Errorf("plir verifier: missing program")
	}
	if err := verifyProgramReleaseContracts(prog); err != nil {
		return err
	}
	names := map[string]bool{}
	for _, fn := range prog.Funcs {
		if fn.Name == "" {
			return fmt.Errorf("plir verifier: function with empty name")
		}
		if names[fn.Name] {
			return fmt.Errorf("plir verifier: duplicate function %q", fn.Name)
		}
		names[fn.Name] = true
		if err := VerifyFunction(fn); err != nil {
			return err
		}
	}
	return verifyRawOwnerCallTargetsV3(prog)
}

func verifyProgramReleaseContracts(prog *Program) error {
	if !ProgramHasReleaseMetadata(prog) {
		return nil
	}
	if prog.Schema != PLIRSchemaV2 {
		return fmt.Errorf(
			"plir verifier: program schema %q, want %q for release metadata",
			prog.Schema,
			PLIRSchemaV2,
		)
	}
	if prog.ReleaseABI != releasecontract.ReleaseABIV1 {
		return fmt.Errorf(
			"plir verifier: release ABI %q, want %q",
			prog.ReleaseABI,
			releasecontract.ReleaseABIV1,
		)
	}
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(
		prog.ReleaseDescriptorPool,
	); err != nil {
		return fmt.Errorf("plir verifier: release descriptor pool: %w", err)
	}
	descriptors := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(prog.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	for _, fn := range prog.Funcs {
		if fn.Summary == nil {
			return fmt.Errorf(
				("plir verifier: %s release ABI function is missing authenticated " +
					"function summary"),
				fn.Name,
			)
		}
	}
	bindings := map[string]releasecontract.ReleaseBindingV1{}
	for _, fn := range prog.Funcs {
		values := make(map[string]Value, len(fn.Values))
		operations := make(map[string]Operation, len(fn.Ops))
		tokenOwners := make(map[string]string)
		functionBindings := make(
			map[string]releasecontract.ReleaseBindingV1,
			len(fn.ReleaseBindings),
		)
		for _, value := range fn.Values {
			values[value.ID] = value
		}
		for _, op := range fn.Ops {
			operations[op.ID] = op
		}
		for _, binding := range fn.ReleaseBindings {
			if binding.FunctionID != fn.Name {
				return fmt.Errorf(
					"plir verifier: %s release binding %q names function %q",
					fn.Name,
					binding.ID,
					binding.FunctionID,
				)
			}
			if _, duplicate := bindings[binding.ID]; duplicate {
				return fmt.Errorf("plir verifier: duplicate release binding %q", binding.ID)
			}
			if err := releasecontract.ValidateReleaseBindingV1(
				binding,
				prog.ReleaseDescriptorPool,
			); err != nil {
				return fmt.Errorf("plir verifier: %s: %w", fn.Name, err)
			}
			for _, token := range binding.Tokens {
				if prior, duplicate := tokenOwners[token.TokenValueID]; duplicate {
					return fmt.Errorf(
						("plir verifier: %s owner token value %q is reused by release " +
							"bindings %q and %q"),
						fn.Name,
						token.TokenValueID,
						prior,
						binding.ID,
					)
				}
				tokenOwners[token.TokenValueID] = binding.ID
			}
			if err := verifyReleaseBindingValues(
				fn.Name,
				binding,
				values,
				operations,
			); err != nil {
				return err
			}
			bindings[binding.ID] = binding
			functionBindings[binding.ID] = binding
		}
		if err := verifyReleaseMoveTokenContinuity(fn, functionBindings); err != nil {
			return err
		}
		if err := verifyReleaseAssignContinuity(fn, functionBindings); err != nil {
			return err
		}
		if err := verifyAggregateReleaseContinuityV1(fn, functionBindings, descriptors); err != nil {
			return err
		}
		if err := VerifyInactiveInoutInputsV1(fn, prog.ReleaseDescriptorPool); err != nil {
			return err
		}
		if err := verifyFunctionReleaseSummary(fn, descriptors); err != nil {
			return err
		}
	}
	for _, fn := range prog.Funcs {
		for _, op := range fn.Ops {
			for _, use := range op.ReleaseUses {
				if err := verifyReleaseUse(
					fn.Name,
					op.ID,
					use,
					bindings,
					descriptors,
					&op,
					"",
				); err != nil {
					return err
				}
			}
		}
		for _, action := range fn.CleanupPlan {
			if action.ReleaseBindingID == "" && action.ReleaseDescriptorID == "" &&
				len(action.GuardIDs) == 0 && action.LeafPath == "" && len(action.AggregateFieldCleanup) == 0 {
				continue
			}
			use := ReleaseUseV1{
				Role:         ReleaseUseDrop,
				BindingID:    action.ReleaseBindingID,
				DescriptorID: action.ReleaseDescriptorID,
				GuardIDs:     action.GuardIDs,
				LeafPath:     action.LeafPath,
			}
			if err := verifyReleaseUse(
				fn.Name,
				action.Source,
				use,
				bindings,
				descriptors,
				nil,
				action.OwnerPath,
			); err != nil {
				return err
			}
		}
		if err := verifyStraightLineReleaseLifecycle(fn); err != nil {
			return err
		}
		if err := verifyCanonicalLoopLocalAllocationDropLifecycle(fn); err != nil &&
			!ReleaseLifecycleHasCanonicalAllocationEarlyReturnV1(fn) &&
			!ReleaseLifecycleHasCanonicalRawTryV1(fn, prog.ReleaseDescriptorPool) {
			return err
		}
		if hasRawTryMetadataV1(fn) {
			if err := verifyCanonicalRawTryReleaseV1(fn, prog.ReleaseDescriptorPool); err != nil {
				return err
			}
		}
	}
	return nil
}

// verifyCanonicalLoopLocalAllocationDropLifecycle proves the bounded loop CFG
// release shape. The header has an absent owner on the preheader edge.
// The body transfer is absent -> present -> absent. Its backedge therefore
// reaches the same header state, and the zero-iteration exit is also absent.
func verifyCanonicalLoopLocalAllocationDropLifecycle(fn Function) error {
	if len(fn.ReleaseBindings) == 0 || releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	if len(blocks) != 4 {
		return fmt.Errorf(
			"plir verifier: %s non-linear release lifecycle is not a canonical loop",
			fn.Name,
		)
	}
	var header, body, after BasicBlock
	for _, block := range fn.Blocks {
		switch block.Kind {
		case "while_header":
			if header.ID != "" {
				return fmt.Errorf("plir verifier: %s has multiple release loop headers", fn.Name)
			}
			header = block
		case "while_body":
			if body.ID != "" {
				return fmt.Errorf("plir verifier: %s has multiple release loop bodies", fn.Name)
			}
			body = block
		case "while_after":
			if after.ID != "" {
				return fmt.Errorf("plir verifier: %s has multiple release loop exits", fn.Name)
			}
			after = block
		}
	}
	if header.ID == "" || body.ID == "" || after.ID == "" ||
		len(header.Preds) != 2 || len(header.Succs) != 2 ||
		len(body.Preds) != 1 || len(body.Succs) != 1 ||
		len(after.Preds) != 1 || len(after.Succs) != 0 ||
		!containsPLIRBlockID(header.Preds, body.ID) ||
		!containsPLIRBlockID(header.Succs, body.ID) ||
		!containsPLIRBlockID(header.Succs, after.ID) ||
		body.Preds[0] != header.ID || body.Succs[0] != header.ID ||
		after.Preds[0] != header.ID {
		return fmt.Errorf("plir verifier: %s has invalid canonical release loop edges", fn.Name)
	}
	var entry BasicBlock
	for _, block := range fn.Blocks {
		if block.Entry {
			if entry.ID != "" {
				return fmt.Errorf("plir verifier: %s has multiple loop entries", fn.Name)
			}
			entry = block
		}
	}
	if entry.ID == "" || entry.Kind != "entry" || len(entry.Preds) != 0 ||
		!sameUniquePLIRIDs(entry.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(header.Preds, []string{entry.ID, body.ID}) ||
		!sameUniquePLIRIDs(header.Succs, []string{body.ID, after.ID}) ||
		!sameUniquePLIRIDs(body.Preds, []string{header.ID}) ||
		!sameUniquePLIRIDs(body.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(after.Preds, []string{header.ID}) {
		return fmt.Errorf(
			"plir verifier: %s has invalid canonical release loop entry edges",
			fn.Name,
		)
	}
	for _, block := range fn.Blocks {
		if block.ID != entry.ID && block.Entry {
			return fmt.Errorf("plir verifier: %s has misplaced loop entry", fn.Name)
		}
	}
	if err := verifyCanonicalLoopOperationMembership(fn, blocks); err != nil {
		return err
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != "" {
			return fmt.Errorf("plir verifier: %s loop-local release binding has cleanup", fn.Name)
		}
	}
	bodyOrder := make(map[string]int, len(body.Ops))
	for index, id := range body.Ops {
		bodyOrder[id] = index
	}
	uses := make(map[string][]struct {
		op  Operation
		use ReleaseUseV1
	}, len(fn.ReleaseBindings))
	guardCount := 0
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	for _, op := range fn.Ops {
		if op.Kind == OpGuard {
			guardCount++
		}
		if op.Kind == OpForSlice || op.Kind == OpControlFlowBoundary ||
			(op.Kind == OpGuard && op.Block != header.ID) ||
			(op.Block == body.ID && op.Kind == OpReturn) {
			return fmt.Errorf("plir verifier: %s has unsupported release control flow", fn.Name)
		}
		for _, use := range op.ReleaseUses {
			uses[use.BindingID] = append(uses[use.BindingID], struct {
				op  Operation
				use ReleaseUseV1
			}{op: op, use: use})
		}
	}
	if guardCount != 1 {
		return fmt.Errorf(
			"plir verifier: %s canonical release loop must have one header guard",
			fn.Name,
		)
	}
	for _, binding := range fn.ReleaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			return fmt.Errorf("plir verifier: %s loop lifecycle has entry binding %q", fn.Name, binding.ID)
		}
		bindingUses := uses[binding.ID]
		value, exists := values[binding.ValueID]
		if !exists || value.Escape != EscapeNoEscape || value.Borrow != BorrowNone {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q can escape or borrow",
				fn.Name,
				binding.ID,
			)
		}
		if len(bindingUses) != 2 {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q must have one produce and one drop",
				fn.Name,
				binding.ID,
			)
		}
		produce, drop := -1, -1
		for _, event := range bindingUses {
			if event.op.Block != body.ID || event.use.LeafPath != "" {
				return fmt.Errorf("plir verifier: %s loop binding %q escapes its body", fn.Name, binding.ID)
			}
			ordinal, exists := bodyOrder[event.op.ID]
			if !exists {
				return fmt.Errorf(
					"plir verifier: %s loop binding %q has an unbound body operation",
					fn.Name,
					binding.ID,
				)
			}
			switch event.use.Role {
			case ReleaseUseProduce:
				if produce >= 0 {
					return fmt.Errorf(
						"plir verifier: %s loop binding %q has duplicate produce",
						fn.Name,
						binding.ID,
					)
				}
				birthOrdinal := exactReleaseOutputOrdinal(binding.ValueID, event.op.Outputs)
				wantBirth := fmt.Sprintf("%s:output:%d", event.op.ID, birthOrdinal)
				if birthOrdinal < 0 || binding.BirthID != wantBirth {
					return fmt.Errorf(
						"plir verifier: %s loop binding %q has invalid produce birth",
						fn.Name,
						binding.ID,
					)
				}
				produce = ordinal
			case ReleaseUseDrop:
				if drop >= 0 {
					return fmt.Errorf("plir verifier: %s loop binding %q has duplicate drop", fn.Name, binding.ID)
				}
				drop = ordinal
			default:
				return fmt.Errorf(
					"plir verifier: %s loop binding %q has unsupported role %q",
					fn.Name,
					binding.ID,
					event.use.Role,
				)
			}
		}
		if produce < 0 || drop < 0 || produce >= drop {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q does not return to the absent state",
				fn.Name,
				binding.ID,
			)
		}
		if err := verifyCanonicalLoopBindingDoesNotEscape(
			fn,
			binding.ValueID,
			bindingUses[0].op.ID,
			bindingUses[1].op.ID,
		); err != nil {
			return err
		}
		// The unique produce/drop pair has no bypass or escape. Starting
		// absent on the preheader edge therefore gives absent on each
		// backedge, by induction, and on the zero-iteration exit.
	}
	return nil
}

func sameUniquePLIRIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := make(map[string]bool, len(got))
	for _, id := range got {
		if id == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			return false
		}
	}
	return true
}

func verifyCanonicalLoopOperationMembership(fn Function, blocks map[string]BasicBlock) error {
	counts := map[string]int{}
	for _, block := range fn.Blocks {
		for _, opID := range block.Ops {
			counts[opID]++
		}
	}
	for _, op := range fn.Ops {
		if op.Block == "" || counts[op.ID] != 1 {
			return fmt.Errorf(
				"plir verifier: %s loop operation %q has invalid block membership",
				fn.Name,
				op.ID,
			)
		}
		block := blocks[op.Block]
		if !containsPLIRBlockID(block.Ops, op.ID) {
			return fmt.Errorf("plir verifier: %s loop operation %q is not in its block", fn.Name, op.ID)
		}
	}
	return nil
}

func verifyCanonicalLoopBindingDoesNotEscape(fn Function, valueID, firstID, secondID string) error {
	for _, op := range fn.Ops {
		if op.ID == firstID || op.ID == secondID {
			continue
		}
		if releaseOperationValuesContain(valueID, op.Inputs) ||
			releaseOperationValuesContain(valueID, op.Outputs) {
			return fmt.Errorf(
				"plir verifier: %s loop owner value %q escapes through %s",
				fn.Name,
				valueID,
				op.ID,
			)
		}
	}
	return nil
}

// verifyStraightLineReleaseLifecycle deliberately proves only functions whose
// PLIR has no control-flow split. Branch/loop path soundness requires a
// separate CFG dataflow lattice and is not approximated by counting uses.
func verifyStraightLineReleaseLifecycle(fn Function) error {
	if err := VerifyAggregateOverwriteContinuityV1(fn); err != nil {
		return err
	}
	if len(fn.ReleaseBindings) == 0 || !releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	type lifecycleState struct {
		entry         bool
		needsTerminal bool
		produced      bool
		terminal      bool
	}
	states := make(map[string]lifecycleState, len(fn.ReleaseBindings))
	partialLeaves := map[string]map[string]bool{}
	bindings := make(map[string]releasecontract.ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		entry := strings.HasPrefix(binding.BirthID, "entry:param:")
		states[binding.ID] = lifecycleState{
			entry:         entry,
			needsTerminal: !entry || entryReleaseBindingNeedsTerminal(fn, binding),
		}
		bindings[binding.ID] = binding
	}
	produceCounts := map[string]int{}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				produceCounts[use.BindingID]++
			}
		}
	}
	for _, binding := range fn.ReleaseBindings {
		state := states[binding.ID]
		count := produceCounts[binding.ID]
		if !state.entry && count == 0 {
			return fmt.Errorf(
				"plir verifier: %s release binding %q is missing produce",
				fn.Name,
				binding.ID,
			)
		}
		if (!state.entry && count != 1) || (state.entry && count != 0) {
			return fmt.Errorf(
				"plir verifier: %s release binding %q has invalid produce count %d",
				fn.Name,
				binding.ID,
				count,
			)
		}
	}
	apply := func(actionID string, use ReleaseUseV1, cleanup bool) error {
		if use.LeafPath != "" && use.Role != ReleaseUseDrop {
			return fmt.Errorf("plir verifier: scoped release must be a leaf drop")
		}
		state, ok := states[use.BindingID]
		if !ok {
			return nil
		}
		if use.Role == ReleaseUseProduce {
			if state.entry {
				return fmt.Errorf(
					"plir verifier: %s release binding %q produces an entry value",
					fn.Name,
					use.BindingID,
				)
			}
			if state.produced || state.terminal {
				return fmt.Errorf(
					"plir verifier: %s release binding %q has duplicate/late produce at %s",
					fn.Name,
					use.BindingID,
					actionID,
				)
			}
			state.produced = true
			states[use.BindingID] = state
			return nil
		}
		if !state.entry && !state.produced {
			return fmt.Errorf(
				"plir verifier: %s release binding %q is used before produce at %s",
				fn.Name,
				use.BindingID,
				actionID,
			)
		}
		if state.terminal {
			return fmt.Errorf(
				"plir verifier: %s release binding %q is used after terminal at %s",
				fn.Name,
				use.BindingID,
				actionID,
			)
		}
		if use.LeafPath != "" {
			if partialLeaves[use.BindingID] == nil {
				partialLeaves[use.BindingID] = map[string]bool{}
			}
			if partialLeaves[use.BindingID][use.LeafPath] {
				return fmt.Errorf("plir verifier: duplicate partial drop of %s", use.LeafPath)
			}
			partialLeaves[use.BindingID][use.LeafPath] = true
			state.needsTerminal = true
			states[use.BindingID] = state
			return nil
		}
		if len(partialLeaves[use.BindingID]) != 0 && !cleanup {
			return fmt.Errorf("plir verifier: partially dropped binding %s escapes", use.BindingID)
		}
		state.terminal = true
		states[use.BindingID] = state
		return nil
	}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				binding := bindings[use.BindingID]
				ordinal := exactReleaseOutputOrdinal(binding.ValueID, op.Outputs)
				wantBirth := fmt.Sprintf("%s:output:%d", op.ID, ordinal)
				if ordinal < 0 || binding.BirthID != wantBirth {
					return fmt.Errorf(
						"plir verifier: %s release binding %q birth %q does not match %s",
						fn.Name,
						binding.ID,
						binding.BirthID,
						wantBirth,
					)
				}
			}
			restored := op.AggregateFieldRestore != nil && use.Role == ReleaseUseTransfer &&
				use.BindingID == op.AggregateFieldRestore.PreviousBindingID
			if err := apply(op.ID, use, op.AggregateOverwriteOrigin != "" || restored); err != nil {
				return err
			}
		}
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == "" {
			continue
		}
		if err := apply(action.Source, ReleaseUseV1{
			Role:         ReleaseUseDrop,
			BindingID:    action.ReleaseBindingID,
			DescriptorID: action.ReleaseDescriptorID,
			GuardIDs:     action.GuardIDs,
			LeafPath:     action.LeafPath,
		}, true); err != nil {
			return err
		}
	}
	for _, binding := range fn.ReleaseBindings {
		state := states[binding.ID]
		if !state.entry && !state.produced {
			return fmt.Errorf(
				"plir verifier: %s release binding %q is missing produce",
				fn.Name,
				binding.ID,
			)
		}
		if state.needsTerminal && !state.terminal {
			return fmt.Errorf(
				"plir verifier: %s release binding %q is missing terminal",
				fn.Name,
				binding.ID,
			)
		}
	}
	return nil
}

func exactReleaseOutputOrdinal(bindingValue string, outputs []string) int {
	ordinal := -1
	for index, output := range outputs {
		if !releaseOperationValueMatches(bindingValue, output) {
			continue
		}
		if ordinal >= 0 {
			return -1
		}
		ordinal = index
	}
	return ordinal
}

func releaseLifecycleIsStraightLine(fn Function) bool {
	if hasRawOwnerEntryV1(fn) {
		return false
	}
	if len(fn.Blocks) > 1 {
		return false
	}
	for _, block := range fn.Blocks {
		if len(block.Succs) > 1 {
			return false
		}
	}
	for _, op := range fn.Ops {
		if op.Kind == OpGuard || op.Kind == OpForSlice ||
			op.Kind == OpControlFlowBoundary || op.CallOutcome != nil || op.Kind == OpTryFailure ||
			op.Kind == OpRawMatch || op.RawMatch != nil || op.RawCall != nil || op.Kind == OpRawFreed ||
			op.RawBorrow != nil || op.RawAccess != nil ||
			op.Kind == OpCall && op.CallTarget == "core.allocate_raw" {
			return false
		}
	}
	return true
}

// ReleaseLifecycleIsStraightLineV1 exposes the exact proof boundary used by
// the v1 release-lifecycle verifier. Callers must not infer CFG soundness when
// this returns false.
func ReleaseLifecycleIsStraightLineV1(fn Function) bool {
	return releaseLifecycleIsStraightLine(fn)
}

// ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1 reports whether the
// non-linear release metadata satisfies the closed loop-local lifecycle proof.
// Lowering uses this exact verifier boundary before it emits owner-token code.
func ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1(fn Function) bool {
	return len(fn.ReleaseBindings) != 0 && !releaseLifecycleIsStraightLine(fn) &&
		verifyCanonicalLoopLocalAllocationDropLifecycle(fn) == nil
}

func entryReleaseBindingNeedsTerminal(
	fn Function,
	binding releasecontract.ReleaseBindingV1,
) bool {
	if fn.Summary == nil {
		return true
	}
	for index, name := range fn.Summary.ParamNames {
		if binding.ValueID != valueID(ValueParam, name) {
			continue
		}
		return index < len(fn.Summary.ParamOwnership) &&
			fn.Summary.ParamOwnership[index] == "consume"
	}
	return true
}

func ProgramHasReleaseMetadata(prog *Program) bool {
	if prog == nil {
		return false
	}
	if prog.ReleaseABI != "" || prog.ReleaseDescriptorPool.Schema != "" ||
		len(prog.ReleaseDescriptorPool.Descriptors) > 0 {
		return true
	}
	for _, fn := range prog.Funcs {
		if hasRawTryMetadataV1(fn) || fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) > 0 ||
			functionSummaryHasReleaseRefs(fn.Summary) {
			return true
		}
		for _, op := range fn.Ops {
			if len(op.ReleaseUses) > 0 || len(op.InactiveInout) != 0 ||
				op.AggregateOverwriteOrigin != "" ||
				op.AggregateFieldReplacement != nil || op.AggregateFieldRestore != nil ||
				op.AggregateFieldStage != nil || op.AggregateStageDrop != nil {
				return true
			}
		}
		for _, action := range fn.CleanupPlan {
			if action.ReleaseBindingID != "" ||
				action.ReleaseDescriptorID != "" || len(action.GuardIDs) != 0 ||
				action.LeafPath != "" || len(action.AggregateFieldCleanup) != 0 {
				return true
			}
		}
	}
	return false
}

func functionSummaryHasReleaseRefs(summary *FunctionSummary) bool {
	return summary != nil && (summary.ReleaseLifecycleUnsupported != "" ||
		len(summary.ParamReleaseDescriptors) > 0 ||
		summary.ReturnReleaseDescriptor != nil || summary.ThrowReleaseDescriptor != nil)
}

func verifyFunctionReleaseSummary(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if fn.Summary == nil {
		return nil
	}
	if len(fn.Summary.ParamReleaseDescriptors) != 0 &&
		len(fn.Summary.ParamReleaseDescriptors) != len(fn.Summary.ParamTypes) {
		return fmt.Errorf(
			"plir verifier: %s param release descriptor count %d, want 0 or %d",
			fn.Name,
			len(fn.Summary.ParamReleaseDescriptors),
			len(fn.Summary.ParamTypes),
		)
	}
	for i, ref := range fn.Summary.ParamReleaseDescriptors {
		if err := verifyReleaseDescriptorRef(
			fn.Name,
			fmt.Sprintf("parameter %d", i),
			ref,
			fn.Summary.GenericArity,
			descriptors,
		); err != nil {
			return err
		}
	}
	if err := verifyReleaseDescriptorRef(
		fn.Name,
		"return",
		fn.Summary.ReturnReleaseDescriptor,
		fn.Summary.GenericArity,
		descriptors,
	); err != nil {
		return err
	}
	return verifyReleaseDescriptorRef(
		fn.Name,
		"throw",
		fn.Summary.ThrowReleaseDescriptor,
		fn.Summary.GenericArity,
		descriptors,
	)
}

func verifyReleaseDescriptorRef(
	functionName string,
	scope string,
	ref *releasecontract.ReleaseDescriptorRefV1,
	genericArity int,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if ref == nil {
		return nil
	}
	switch ref.Kind {
	case releasecontract.DescriptorRefConcrete:
		if ref.TypeParamIndex != nil {
			return fmt.Errorf(
				"plir verifier: %s %s release descriptor concrete ref has type parameter",
				functionName,
				scope,
			)
		}
		if _, ok := descriptors[ref.DescriptorID]; !ok {
			return fmt.Errorf(
				"plir verifier: %s %s release descriptor references unknown descriptor %q",
				functionName,
				scope,
				ref.DescriptorID,
			)
		}
		if err := verifyNestedReleaseTypeParameters(
			functionName,
			scope,
			ref.DescriptorID,
			genericArity,
			descriptors,
		); err != nil {
			return err
		}
	case releasecontract.DescriptorRefTypeParam:
		if genericArity <= 0 || ref.TypeParamIndex == nil || *ref.TypeParamIndex < 0 ||
			ref.DescriptorID != "" {
			return fmt.Errorf(
				"plir verifier: %s %s release descriptor has invalid type parameter ref",
				functionName,
				scope,
			)
		}
		if *ref.TypeParamIndex >= genericArity {
			return fmt.Errorf(
				"plir verifier: %s %s release descriptor type_param_index %d is outside generic arity %d",
				functionName,
				scope,
				*ref.TypeParamIndex,
				genericArity,
			)
		}
	default:
		return fmt.Errorf(
			"plir verifier: %s %s release descriptor has unknown ref kind %q",
			functionName,
			scope,
			ref.Kind,
		)
	}
	return nil
}

func verifyNestedReleaseTypeParameters(
	functionName string,
	scope string,
	descriptorID string,
	genericArity int,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	seen := map[string]struct{}{}
	var visit func(string, string) error
	visit = func(id, path string) error {
		if _, exists := seen[id]; exists {
			return nil
		}
		seen[id] = struct{}{}
		for _, child := range descriptors[id].Children {
			childPath := releasecontract.AppendReleasePathSegmentV1(
				path,
				child.Path,
			)
			if child.TypeParamIndex != nil {
				if genericArity <= 0 || *child.TypeParamIndex >= genericArity {
					return fmt.Errorf(
						("plir verifier: %s %s release descriptor child %q " +
							"type_param_index %d is outside generic arity %d"),
						functionName,
						scope,
						childPath,
						*child.TypeParamIndex,
						genericArity,
					)
				}
				continue
			}
			if err := visit(child.DescriptorID, childPath); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(descriptorID, "")
}

func verifyReleaseUse(
	functionName string,
	operationID string,
	use ReleaseUseV1,
	bindings map[string]releasecontract.ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	op *Operation,
	cleanupOwnerPath string,
) error {
	switch use.Role {
	case ReleaseUseProduce, ReleaseUseConsume, ReleaseUseTransfer, ReleaseUseDrop:
	default:
		return fmt.Errorf(
			"plir verifier: %s operation %s has invalid release role %q",
			functionName,
			operationID,
			use.Role,
		)
	}
	binding, ok := bindings[use.BindingID]
	if !ok {
		return fmt.Errorf(
			"plir verifier: %s operation %s references unknown release binding %q",
			functionName,
			operationID,
			use.BindingID,
		)
	}
	if binding.FunctionID != functionName || binding.DescriptorID != use.DescriptorID {
		return fmt.Errorf(
			"plir verifier: %s operation %s release descriptor does not match binding %q",
			functionName,
			operationID,
			use.BindingID,
		)
	}
	descriptor, ok := descriptors[use.DescriptorID]
	if !ok {
		return fmt.Errorf(
			"plir verifier: %s operation %s references unknown release descriptor %q",
			functionName,
			operationID,
			use.DescriptorID,
		)
	}
	seen := map[string]struct{}{}
	for _, guardID := range use.GuardIDs {
		if _, duplicate := seen[guardID]; duplicate {
			return fmt.Errorf(
				"plir verifier: %s operation %s duplicates release guard %q",
				functionName,
				operationID,
				guardID,
			)
		}
		seen[guardID] = struct{}{}
	}
	expectedGuards := descriptorScopedReleaseGuardIDs(
		descriptor.ID,
		descriptors,
	)
	actualGuards := append([]string(nil), use.GuardIDs...)
	sort.Strings(actualGuards)
	if !equalStrings(actualGuards, expectedGuards) {
		return fmt.Errorf(
			"plir verifier: %s operation %s release guard set %v, want %v",
			functionName,
			operationID,
			actualGuards,
			expectedGuards,
		)
	}
	if use.LeafPath != "" {
		matched := op == nil && releaseOperationValueMatches(binding.ValueID, cleanupOwnerPath)
		if op != nil {
			matched = op.Kind == OpRelease &&
				releaseLeafOperationMatchesV1(binding.ValueID, use.LeafPath, op.Inputs)
		}
		if use.Role != ReleaseUseDrop || !matched {
			return fmt.Errorf("plir verifier: partial drop scope does not match source operation")
		}
		return releasecontract.ValidateLeafDropV1(binding, use.LeafPath, descriptors)
	}
	if op == nil {
		if use.Role != ReleaseUseDrop ||
			!releaseOperationValueMatches(binding.ValueID, cleanupOwnerPath) {
			return fmt.Errorf(
				"plir verifier: %s cleanup %s release role/value mismatch",
				functionName,
				operationID,
			)
		}
		return nil
	}
	return verifyReleaseUseOperationRole(functionName, *op, use, binding)
}

func verifyReleaseBindingValues(
	functionName string,
	binding releasecontract.ReleaseBindingV1,
	values map[string]Value,
	operations map[string]Operation,
) error {
	if _, ok := values[binding.ValueID]; !ok {
		return fmt.Errorf(
			"plir verifier: %s release binding %q references missing value %q",
			functionName,
			binding.ID,
			binding.ValueID,
		)
	}
	for _, token := range binding.Tokens {
		value, ok := values[token.TokenValueID]
		if !ok || value.Kind != ValueOwnerToken || value.Type != "u64" {
			return fmt.Errorf(
				"plir verifier: %s release binding %q has missing/invalid token value %q",
				functionName,
				binding.ID,
				token.TokenValueID,
			)
		}
		if value.Lifetime.Birth != binding.BirthID {
			return fmt.Errorf(
				("plir verifier: %s release binding %q token value %q lifetime " +
					"birth %q, want %q"),
				functionName,
				binding.ID,
				token.TokenValueID,
				value.Lifetime.Birth,
				binding.BirthID,
			)
		}
		if value.Lifetime.Owner != binding.ValueID {
			return fmt.Errorf(
				("plir verifier: %s release binding %q token value %q lifetime " +
					"owner %q, want %q"),
				functionName,
				binding.ID,
				token.TokenValueID,
				value.Lifetime.Owner,
				binding.ValueID,
			)
		}
		if token.Allocation.Kind != releasecontract.ReleaseAllocationIntent {
			continue
		}
		allocation, ok := values[token.Allocation.AllocationValueID]
		if !ok || allocation.Kind != ValueAllocIntent || allocation.Alloc == nil {
			return fmt.Errorf(
				"plir verifier: %s release binding %q references invalid allocation %q",
				functionName,
				binding.ID,
				token.Allocation.AllocationValueID,
			)
		}
	}
	if err := verifyReleaseTokenBirthShape(
		functionName,
		binding,
		operations,
	); err != nil {
		return err
	}
	for _, flag := range binding.DropFlags {
		if flag.Mode != releasecontract.ReleaseDropFlagBitset {
			continue
		}
		value, ok := values[flag.StateValueID]
		if !ok || value.Kind != ValueDropState || value.Type != "u64" {
			return fmt.Errorf(
				"plir verifier: %s release binding %q has missing/invalid drop state %q",
				functionName,
				binding.ID,
				flag.StateValueID,
			)
		}
		if value.Lifetime.Birth != binding.BirthID {
			return fmt.Errorf(
				("plir verifier: %s release binding %q drop state %q lifetime " +
					"birth %q, want %q"),
				functionName,
				binding.ID,
				flag.StateValueID,
				value.Lifetime.Birth,
				binding.BirthID,
			)
		}
		if value.Lifetime.Owner != binding.ValueID {
			return fmt.Errorf(
				("plir verifier: %s release binding %q drop state %q lifetime " +
					"owner %q, want %q"),
				functionName,
				binding.ID,
				flag.StateValueID,
				value.Lifetime.Owner,
				binding.ValueID,
			)
		}
	}
	return nil
}

func verifyReleaseTokenBirthShape(
	functionName string,
	binding releasecontract.ReleaseBindingV1,
	operations map[string]Operation,
) error {
	if strings.HasPrefix(binding.BirthID, "entry:param:") {
		for _, token := range binding.Tokens {
			if token.Allocation.Kind != releasecontract.ReleaseAllocationInherited {
				return fmt.Errorf(
					"plir verifier: %s release binding %q entry token lacks inherited authority",
					functionName,
					binding.ID,
				)
			}
		}
		return nil
	}
	op, output, ok := releaseBindingBirthOperation(binding, operations)
	if !ok {
		return fmt.Errorf(
			"plir verifier: %s release binding %q has no exact birth operation",
			functionName,
			binding.ID,
		)
	}
	switch op.Kind {
	case OpAllocIntent:
		hasExactAllocation := false
		for _, token := range binding.Tokens {
			switch token.Allocation.Kind {
			case releasecontract.ReleaseAllocationInherited:
				continue
			case releasecontract.ReleaseAllocationIntent:
				if token.Allocation.AllocationValueID == output {
					hasExactAllocation = true
					continue
				}
			}
			return fmt.Errorf(
				"plir verifier: %s release binding %q token does not name exact allocation birth %q",
				functionName,
				binding.ID,
				output,
			)
		}
		if !hasExactAllocation {
			return fmt.Errorf(
				"plir verifier: %s release binding %q allocation birth %q lacks exact allocation authority",
				functionName,
				binding.ID,
				output,
			)
		}
	case OpAggregate:
		if len(binding.Tokens) != 0 && len(op.AggregateTransfers) == 0 &&
			op.AggregateFieldRestore == nil {
			return fmt.Errorf(
				("plir verifier: %s release binding %q owned allocation aggregate " +
					"birth is unsupported without exact input-binding continuity"),
				functionName,
				binding.ID,
			)
		}
	case OpAssign:
		// Local moves are authenticated against their source binding below.
	default:
		for _, token := range binding.Tokens {
			if token.Allocation.Kind != releasecontract.ReleaseAllocationInherited {
				return fmt.Errorf(
					"plir verifier: %s release binding %q non-allocation birth forged local allocation authority",
					functionName,
					binding.ID,
				)
			}
		}
	}
	return nil
}

func releaseBindingBirthOperation(
	binding releasecontract.ReleaseBindingV1,
	operations map[string]Operation,
) (Operation, string, bool) {
	for _, op := range operations {
		for ordinal, output := range op.Outputs {
			if binding.BirthID == fmt.Sprintf("%s:output:%d", op.ID, ordinal) &&
				releaseOperationValueMatches(binding.ValueID, output) {
				return op, output, true
			}
		}
	}
	return Operation{}, "", false
}

func verifyReleaseMoveTokenContinuity(
	fn Function,
	bindings map[string]releasecontract.ReleaseBindingV1,
) error {
	for _, op := range fn.Ops {
		if op.Kind != OpAssign {
			continue
		}
		var sourceID string
		var targetID string
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseTransfer:
				sourceID = use.BindingID
			case ReleaseUseProduce:
				targetID = use.BindingID
			}
		}
		if sourceID == "" || targetID == "" {
			continue
		}
		source := bindings[sourceID]
		target := bindings[targetID]
		if !sameReleaseTokenAuthority(source.Tokens, target.Tokens) {
			return fmt.Errorf(
				"plir verifier: %s operation %s local move changes release allocation authority",
				fn.Name,
				op.ID,
			)
		}
		if !sameReleaseDropFlagTransferV1(source.DropFlags, target.DropFlags) {
			return fmt.Errorf("plir verifier: %s operation %s assignment changes release drop state",
				fn.Name, op.ID)
		}
	}
	return nil
}

func verifyReleaseAssignContinuity(
	fn Function,
	bindings map[string]releasecontract.ReleaseBindingV1,
) error {
	for _, op := range fn.Ops {
		if op.Kind != OpAssign {
			continue
		}
		transfers := make([]ReleaseUseV1, 0, 1)
		produces := make([]ReleaseUseV1, 0, 1)
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseTransfer:
				transfers = append(transfers, use)
			case ReleaseUseProduce:
				produces = append(produces, use)
			}
		}
		if len(transfers) == 0 && len(produces) == 0 {
			continue
		}
		if len(transfers) != 1 {
			return fmt.Errorf(
				("plir verifier: %s operation %s assignment-born release binding " +
					"requires exactly one source transfer, got %d"),
				fn.Name,
				op.ID,
				len(transfers),
			)
		}
		if len(produces) != 1 {
			if len(produces) == 0 {
				return fmt.Errorf(
					("plir verifier: %s operation %s allocation transfer-only " +
						"assignment is unsupported without destination token sidecars"),
					fn.Name,
					op.ID,
				)
			}
			return fmt.Errorf(
				("plir verifier: %s operation %s assignment-born release binding " +
					"requires exactly one target produce, got %d"),
				fn.Name,
				op.ID,
				len(produces),
			)
		}
		source, sourceOK := bindings[transfers[0].BindingID]
		target, targetOK := bindings[produces[0].BindingID]
		if !sourceOK || !targetOK {
			continue
		}
		birthOp, _, exactBirth := releaseBindingBirthOperation(
			target,
			map[string]Operation{op.ID: op},
		)
		if !exactBirth || birthOp.ID != op.ID {
			return fmt.Errorf(
				("plir verifier: %s operation %s target release binding %q " +
					"does not have an exact assignment birth"),
				fn.Name,
				op.ID,
				target.ID,
			)
		}
		if !sameReleaseTokenAuthority(source.Tokens, target.Tokens) {
			return fmt.Errorf(
				("plir verifier: %s operation %s assignment changes release " +
					"allocation authority"),
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

func sameReleaseTokenAuthority(
	left []releasecontract.ReleaseTokenBindingV1,
	right []releasecontract.ReleaseTokenBindingV1,
) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].LeafPath != right[index].LeafPath ||
			left[index].TokenOrdinal != right[index].TokenOrdinal ||
			left[index].Allocation != right[index].Allocation {
			return false
		}
	}
	return true
}

func descriptorScopedReleaseGuardIDs(
	descriptorID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) []string {
	seenDescriptors := map[string]struct{}{}
	guardIDs := map[string]struct{}{}
	var visit func(string)
	visit = func(id string) {
		if _, seen := seenDescriptors[id]; seen {
			return
		}
		seenDescriptors[id] = struct{}{}
		descriptor, ok := descriptors[id]
		if !ok {
			return
		}
		for _, guard := range descriptor.Guards {
			guardIDs[guard.ID] = struct{}{}
		}
		for _, child := range descriptor.Children {
			for _, guard := range child.Guards {
				guardIDs[guard.ID] = struct{}{}
			}
			if child.DescriptorID != "" {
				visit(child.DescriptorID)
			}
		}
	}
	visit(descriptorID)
	out := make([]string, 0, len(guardIDs))
	for guardID := range guardIDs {
		out = append(out, guardID)
	}
	sort.Strings(out)
	return out
}

func verifyReleaseUseOperationRole(
	functionName string,
	op Operation,
	use ReleaseUseV1,
	binding releasecontract.ReleaseBindingV1,
) error {
	valid := false
	switch use.Role {
	case ReleaseUseProduce:
		valid = releaseOperationValuesContain(binding.ValueID, op.Outputs)
	case ReleaseUseConsume:
		valid = (op.Kind == OpCall || op.Kind == OpRawMatch) &&
			releaseOperationValuesContain(binding.ValueID, op.Inputs)
	case ReleaseUseTransfer:
		valid = op.Kind != OpRelease &&
			releaseOperationValuesContain(binding.ValueID, op.Inputs)
	case ReleaseUseDrop:
		valid = op.Kind == OpRelease &&
			releaseOperationValuesContain(binding.ValueID, op.Inputs)
	}
	if valid {
		return nil
	}
	return fmt.Errorf(
		"plir verifier: %s operation %s release role %q does not match operation/value",
		functionName,
		op.ID,
		use.Role,
	)
}

func releaseOperationValuesContain(bindingValue string, values []string) bool {
	for _, value := range values {
		if releaseOperationValueMatches(bindingValue, value) {
			return true
		}
	}
	return false
}

func releaseOperationValueMatches(bindingValue string, operationValue string) bool {
	if bindingValue == operationValue {
		return true
	}
	for _, candidate := range valueIDsForPath(operationValue) {
		if candidate == bindingValue {
			return true
		}
	}
	return false
}

func equalStrings(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func VerifyFunction(fn Function) error {
	if err := verifyReleaseUnsupportedMarker(fn); err != nil {
		return err
	}
	if err := verifyFunctionSummaryGenericArity(fn); err != nil {
		return err
	}
	if fn.Summary != nil && plirOwnedAllocationSliceType(fn.Summary.ThrowsType) {
		return fmt.Errorf(
			("plir verifier: %s owned allocation slice throws require " +
				"authenticated throw release ABI"),
			fn.Name,
		)
	}
	values := map[string]Value{}
	for _, value := range fn.Values {
		if value.ID == "" {
			return fmt.Errorf("plir verifier: %s has value with empty id", fn.Name)
		}
		if _, exists := values[value.ID]; exists {
			return fmt.Errorf("plir verifier: %s duplicate value %q", fn.Name, value.ID)
		}
		if value.Type == "" {
			return fmt.Errorf(
				"plir verifier: %s value %q has empty type",
				fn.Name,
				value.ID,
			)
		}
		if value.Kind == ValueAllocIntent {
			if value.Alloc == nil {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q has nil alloc metadata",
					fn.Name,
					value.ID,
				)
			}
			if value.Alloc.ElementType == "" || value.Alloc.ElementSize <= 0 {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q has invalid element metadata",
					fn.Name,
					value.ID,
				)
			}
			if value.Alloc.LengthExpr == "" {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q has empty length expression",
					fn.Name,
					value.ID,
				)
			}
			if value.Alloc.ZeroGuardStatus == "" ||
				value.Alloc.NegativeGuardStatus == "" ||
				value.Alloc.OverflowGuardStatus == "" {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q missing allocation length guard status",
					fn.Name,
					value.ID,
				)
			}
		}
		values[value.ID] = value
	}
	for _, op := range fn.Ops {
		if op.Kind != OpCall || op.CallDispatch != CallDispatchIndirect {
			continue
		}
		for _, output := range op.Outputs {
			value, ok := values[output]
			if ok && plirOwnedAllocationSliceType(value.Type) &&
				value.Borrow == BorrowNone {
				return fmt.Errorf(
					("plir verifier: %s indirect call returns owned allocation " +
						"slice %q without authenticated function-type release ABI"),
					fn.Name,
					value.Type,
				)
			}
		}
	}
	if err := verifyCleanupPlan(fn); err != nil {
		return err
	}
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return err
	}
	proofGuards, err := verifyProofWiring(fn, blocks, ops)
	if err != nil {
		return err
	}
	proofTerms, err := verifyProofTerms(fn, proofGuards)
	if err != nil {
		return err
	}
	rangeProofs := map[string]bool{}
	indexFactsByProof := map[string][]Fact{}
	for _, fact := range fn.RangeFacts {
		if fact.Value == "" {
			return fmt.Errorf("plir verifier: %s range fact has empty value", fn.Name)
		}
		if fact.Source == "" {
			return fmt.Errorf(
				"plir verifier: %s range fact for %q requires source",
				fn.Name,
				fact.Value,
			)
		}
		if fact.Lower.Kind == BoundConst && fact.Upper.Kind == BoundConst &&
			fact.Lower.Const > fact.Upper.Const {
			return fmt.Errorf(
				"plir verifier: %s range fact for %q lower bound exceeds upper bound",
				fn.Name,
				fact.Value,
			)
		}
		if fact.ProofID != "" {
			if _, ok := proofGuards[fact.ProofID]; !ok {
				return fmt.Errorf(
					"plir verifier: %s range fact for %q references unknown proof id %q",
					fn.Name,
					fact.Value,
					fact.ProofID,
				)
			}
			rangeProofs[fact.ProofID] = true
		}
	}
	for _, fact := range fn.Facts {
		if fact.ID == "" {
			return fmt.Errorf("plir verifier: %s has fact with empty id", fn.Name)
		}
		value, hasValue := values[fact.ValueID]
		if fact.ValueID != "" && !hasValue {
			return fmt.Errorf(
				"plir verifier: %s fact %q references unknown value %q",
				fn.Name,
				fact.ID,
				fact.ValueID,
			)
		}
		if fact.IslandID != "" {
			if fact.Epoch <= 0 {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_id requires positive epoch",
					fn.Name,
					fact.ID,
				)
			}
			if fact.BaseID == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_id requires base_id",
					fn.Name,
					fact.ID,
				)
			}
			if hasValue && value.Provenance.Kind != ProvenanceIsland {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_id contradicts non-island value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		}
		if fact.Epoch > 0 && fact.IslandID == "" {
			return fmt.Errorf(
				"plir verifier: %s fact %q epoch requires island_id",
				fn.Name,
				fact.ID,
			)
		}
		switch fact.Kind {
		case FactLenStable:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q len_stable requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Provenance.Kind == ProvenanceUnknown ||
				value.Provenance.Kind == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q len_stable requires known provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactIndexInRange:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range requires an index value",
					fn.Name,
					fact.ID,
				)
			}
			if fact.Range == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range requires a range",
					fn.Name,
					fact.ID,
				)
			}
			if fact.ProofID == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range requires proof id",
					fn.Name,
					fact.ID,
				)
			}
			if _, ok := proofGuards[fact.ProofID]; !ok {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range references unknown proof id %q",
					fn.Name,
					fact.ID,
					fact.ProofID,
				)
			}
			rangeProofs[fact.ProofID] = true
			indexFactsByProof[fact.ProofID] = append(
				indexFactsByProof[fact.ProofID],
				fact,
			)
		case FactProvenanceKnown:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Provenance.Kind == ProvenanceUnknown ||
				value.Provenance.Kind == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known contradicts unknown provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactProvenanceUnknown:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_unknown requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Provenance.Kind != ProvenanceUnknown &&
				value.Provenance.Kind != ProvenanceExternal {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_unknown contradicts known provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactNoAlias:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Borrow != BorrowMut {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires mutable borrow for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
			if value.Kind != ValueParam || value.Provenance.Kind != ProvenanceParam {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires parameter provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
			if value.Lifetime.Birth == "" || value.Lifetime.Death == "" ||
				value.Lifetime.Owner == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires bounded lifetime for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactDerivedWindow:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q derived_window requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if fact.Range == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q derived_window requires a range",
					fn.Name,
					fact.ID,
				)
			}
			if fact.Source == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q derived_window requires source",
					fn.Name,
					fact.ID,
				)
			}
		case FactMoved:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Source) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved requires source",
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Reason) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved requires reason",
					fn.Name,
					fact.ID,
				)
			}
			if value.Borrow == BorrowImm || value.Borrow == BorrowMut {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved contradicts borrowed value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactIslandEpochAdvanced:
			if fact.IslandID == "" || fact.Epoch <= 0 || fact.BaseID == "" {
				return fmt.Errorf(
					("plir verifier: %s fact %q island_epoch_advanced requires island_" +
						"id, positive epoch, and base_id"),
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Source) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_epoch_advanced requires source",
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Reason) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_epoch_advanced requires reason",
					fn.Name,
					fact.ID,
				)
			}
		}
	}
	for _, use := range fn.ProofUses {
		if !rangeProofs[use.ProofID] {
			return fmt.Errorf(
				"plir verifier: %s proof use %q has no explicit range proof fact",
				fn.Name,
				use.ProofID,
			)
		}
		if _, ok := proofTerms[use.ProofID]; !ok {
			return fmt.Errorf(
				"plir verifier: %s proof use %q has no typed proof term",
				fn.Name,
				use.ProofID,
			)
		}
	}
	for _, term := range fn.ProofTerms {
		if term.Kind != "bounds_check" {
			continue
		}
		if !typedProofTermMatchesIndexFact(term, indexFactsByProof[term.ID]) {
			return fmt.Errorf(
				("plir verifier: %s typed proof term %q subject base/index/range " +
					"does not match index_in_range fact"),
				fn.Name,
				term.ID,
			)
		}
	}
	if err := verifyFunctionFactConsistency(fn, values); err != nil {
		return err
	}
	if err := verifyFunctionSummaryCompleteness(fn, values); err != nil {
		return err
	}
	if err := validateFunctionSummarySemanticContract(fn.Name, fn.Summary); err != nil {
		return fmt.Errorf("plir verifier: %w", err)
	}
	return nil
}

func plirOwnedAllocationSliceType(typeName string) bool {
	return typeName == "[]u8" || typeName == "[]u16" || typeName == "[]i32"
}

func verifyReleaseUnsupportedMarker(fn Function) error {
	if fn.ReleaseUnsupported == nil {
		if fn.Summary != nil && fn.Summary.ReleaseLifecycleUnsupported != "" {
			return fmt.Errorf(
				("plir verifier: %s function summary requires release lifecycle " +
					"unsupported marker"),
				fn.Name,
			)
		}
		return nil
	}
	if err := ValidateReleaseLifecycleUnsupportedV1(
		fn.ReleaseUnsupported,
	); err != nil {
		return fmt.Errorf(
			"plir verifier: %s invalid release lifecycle marker: %w",
			fn.Name,
			err,
		)
	}
	semanticMarker := fn.Summary != nil &&
		fn.Summary.ReleaseLifecycleUnsupported ==
			fn.ReleaseUnsupported.Reason
	if !semanticMarker {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle marker is not authenticated " +
				"by the function summary"),
			fn.Name,
		)
	}
	if fn.ReleaseUnsupported.FunctionID != fn.Name ||
		fn.ReleaseUnsupported.ContractDigest != fn.Summary.ContractDigest {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle marker is not bound to " +
				"the authenticated function contract"),
			fn.Name,
		)
	}
	switch fn.ReleaseUnsupported.Reason {
	case ReleaseLifecycleUnsupportedAggregateTransferReasonV1:
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				fn.ReleaseUnsupported.Reason {
			return fmt.Errorf(
				("plir verifier: %s aggregate-transfer release lifecycle marker " +
					"does not match the authenticated function summary"),
				fn.Name,
			)
		}
	case ReleaseLifecycleUnsupportedControlFlowReasonV1:
		if fn.Summary != nil &&
			fn.Summary.ReleaseLifecycleUnsupported != "" &&
			fn.Summary.ReleaseLifecycleUnsupported !=
				fn.ReleaseUnsupported.Reason {
			return fmt.Errorf(
				("plir verifier: %s control-flow release lifecycle marker does " +
					"not match the authenticated function summary"),
				fn.Name,
			)
		}
	case ReleaseLifecycleUnsupportedCleanupFrameReasonV1:
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				fn.ReleaseUnsupported.Reason {
			return fmt.Errorf(
				("plir verifier: %s cleanup-frame release lifecycle marker does " +
					"not match the authenticated function summary"),
				fn.Name,
			)
		}
	}
	if len(fn.ReleaseBindings) != 0 {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle unsupported marker cannot " +
				"coexist with release bindings"),
			fn.Name,
		)
	}
	for _, op := range fn.Ops {
		if len(op.ReleaseUses) != 0 {
			return fmt.Errorf(
				("plir verifier: %s release lifecycle unsupported marker cannot " +
					"coexist with release uses"),
				fn.Name,
			)
		}
	}
	if len(fn.CleanupPlan) != 0 || fn.CleanupDigest != "" {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle unsupported marker cannot " +
				"coexist with cleanup actions"),
			fn.Name,
		)
	}
	for _, value := range fn.Values {
		if value.Kind == ValueOwnerToken || value.Kind == ValueDropState {
			return fmt.Errorf(
				("plir verifier: %s release lifecycle unsupported marker cannot " +
					"coexist with hidden release values"),
				fn.Name,
			)
		}
	}
	return nil
}

func verifyFunctionSummaryGenericArity(fn Function) error {
	if fn.Summary == nil {
		return nil
	}
	if fn.Summary.GenericArity < 0 {
		return fmt.Errorf(
			"plir verifier: %s generic arity must be non-negative",
			fn.Name,
		)
	}
	if fn.Summary.Generic && fn.Summary.GenericArity == 0 {
		return fmt.Errorf(
			"plir verifier: %s generic function requires positive generic arity",
			fn.Name,
		)
	}
	if !fn.Summary.Generic && fn.Summary.GenericArity != 0 {
		return fmt.Errorf(
			"plir verifier: %s non-generic function requires generic arity 0",
			fn.Name,
		)
	}
	return nil
}

func verifyProofTerms(
	fn Function,
	guards map[string]ProofGuard,
) (map[string]ProofTerm, error) {
	terms := map[string]ProofTerm{}
	for _, term := range fn.ProofTerms {
		if strings.TrimSpace(term.ID) == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s has typed proof term with empty id",
				fn.Name,
			)
		}
		if _, exists := terms[term.ID]; exists {
			return nil, fmt.Errorf(
				"plir verifier: %s duplicate typed proof term %q",
				fn.Name,
				term.ID,
			)
		}
		if _, ok := guards[term.ID]; !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q references unknown proof guard",
				fn.Name,
				term.ID,
			)
		}
		switch term.Kind {
		case "bounds_check":
			if strings.TrimSpace(term.SubjectBaseID) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires subject base",
					fn.Name,
					term.ID,
				)
			}
			if strings.TrimSpace(term.IndexValueID) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires index value",
					fn.Name,
					term.ID,
				)
			}
			if strings.TrimSpace(term.Operation) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires operation",
					fn.Name,
					term.ID,
				)
			}
			if strings.TrimSpace(term.Range) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires range",
					fn.Name,
					term.ID,
				)
			}
		default:
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q has unknown kind %q",
				fn.Name,
				term.ID,
				term.Kind,
			)
		}
		if term.Epoch > 0 && strings.TrimSpace(term.IslandID) == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q epoch requires island_id",
				fn.Name,
				term.ID,
			)
		}
		if strings.TrimSpace(term.IslandID) != "" &&
			(term.Epoch <= 0 || strings.TrimSpace(term.BaseID) == "") {
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q island proof requires positive epoch and base_id",
				fn.Name,
				term.ID,
			)
		}
		terms[term.ID] = term
	}
	return terms, nil
}

func typedProofTermMatchesIndexFact(term ProofTerm, facts []Fact) bool {
	for _, fact := range facts {
		if fact.ValueID != term.IndexValueID {
			continue
		}
		if fact.Range != term.Range {
			continue
		}
		if rangeSubjectBase(fact.Range) != term.SubjectBaseID {
			continue
		}
		return true
	}
	return false
}

func rangeSubjectBase(rangeText string) string {
	text := strings.TrimSpace(rangeText)
	if parts := strings.Split(text, ".."); len(parts) == 2 {
		return baseFromRangeUpper(parts[1])
	}
	if comma := strings.LastIndex(text, ","); comma >= 0 {
		upper := strings.TrimRight(strings.TrimSpace(text[comma+1:]), ")] ")
		return baseFromRangeUpper(upper)
	}
	return ""
}

func baseFromRangeUpper(upper string) string {
	upper = strings.TrimSpace(upper)
	if minus := strings.Index(upper, " - "); minus >= 0 {
		upper = strings.TrimSpace(upper[:minus])
	}
	upper = strings.TrimSuffix(upper, ".len")
	return strings.TrimSpace(upper)
}

func VerifyFunctionSummaryCompleteness(fn Function) error {
	values := map[string]Value{}
	for _, value := range fn.Values {
		if value.ID == "" {
			continue
		}
		values[value.ID] = value
	}
	return verifyFunctionSummaryCompleteness(fn, values)
}

func verifyCFG(fn Function) (map[string]BasicBlock, map[string]Operation, error) {
	blocks := map[string]BasicBlock{}
	for _, block := range fn.Blocks {
		if block.ID == "" {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s has block with empty id",
				fn.Name,
			)
		}
		if _, exists := blocks[block.ID]; exists {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s duplicate block %q",
				fn.Name,
				block.ID,
			)
		}
		blocks[block.ID] = block
	}
	ops := map[string]Operation{}
	for _, op := range fn.Ops {
		if op.ID == "" {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s has operation with empty id",
				fn.Name,
			)
		}
		if _, exists := ops[op.ID]; exists {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s duplicate operation %q",
				fn.Name,
				op.ID,
			)
		}
		if op.Block != "" {
			if _, ok := blocks[op.Block]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s operation %q references unknown block %q",
					fn.Name,
					op.ID,
					op.Block,
				)
			}
		}
		ops[op.ID] = op
	}
	for _, block := range fn.Blocks {
		for _, pred := range block.Preds {
			if _, ok := blocks[pred]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown predecessor %q",
					fn.Name,
					block.ID,
					pred,
				)
			}
		}
		for _, succ := range block.Succs {
			if _, ok := blocks[succ]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown successor %q",
					fn.Name,
					block.ID,
					succ,
				)
			}
		}
		for _, opID := range block.Ops {
			op, ok := ops[opID]
			if !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown operation %q",
					fn.Name,
					block.ID,
					opID,
				)
			}
			if op.Block != "" && op.Block != block.ID {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q contains operation %q assigned to block %q",
					fn.Name,
					block.ID,
					opID,
					op.Block,
				)
			}
		}
	}
	return blocks, ops, nil
}

func verifyProofWiring(
	fn Function,
	blocks map[string]BasicBlock,
	ops map[string]Operation,
) (map[string]ProofGuard, error) {
	guards := map[string]ProofGuard{}
	for _, guard := range fn.ProofGuards {
		if guard.ID == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s has proof guard with empty id",
				fn.Name,
			)
		}
		if _, exists := guards[guard.ID]; exists {
			return nil, fmt.Errorf(
				"plir verifier: %s duplicate proof id %q",
				fn.Name,
				guard.ID,
			)
		}
		if guard.Block == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s proof guard %q missing block",
				fn.Name,
				guard.ID,
			)
		}
		if _, ok := blocks[guard.Block]; !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s proof guard %q references unknown block %q",
				fn.Name,
				guard.ID,
				guard.Block,
			)
		}
		if guard.OpID != "" {
			if _, ok := ops[guard.OpID]; !ok {
				return nil, fmt.Errorf(
					"plir verifier: %s proof guard %q references unknown operation %q",
					fn.Name,
					guard.ID,
					guard.OpID,
				)
			}
		}
		guards[guard.ID] = guard
	}
	for _, use := range fn.ProofUses {
		guard, ok := guards[use.ProofID]
		if !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s proof use references unknown proof id %q",
				fn.Name,
				use.ProofID,
			)
		}
		if use.Block == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s proof use %q missing block",
				fn.Name,
				use.ProofID,
			)
		}
		if _, ok := blocks[use.Block]; !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s proof use %q references unknown block %q",
				fn.Name,
				use.ProofID,
				use.Block,
			)
		}
		if use.OpID != "" {
			if _, ok := ops[use.OpID]; !ok {
				return nil, fmt.Errorf(
					"plir verifier: %s proof use %q references unknown operation %q",
					fn.Name,
					use.ProofID,
					use.OpID,
				)
			}
		}
		if !Dominates(fn, guard.Block, use.Block) {
			return nil, fmt.Errorf(
				"plir verifier: %s proof id %q guard block %q does not dominate use block %q",
				fn.Name,
				use.ProofID,
				guard.Block,
				use.Block,
			)
		}
	}
	return guards, nil
}

func verifyFunctionFactConsistency(fn Function, values map[string]Value) error {
	provenanceKnown := map[string]string{}
	provenanceUnknown := map[string]string{}
	noEscape := map[string]string{}
	regionAlive := map[string]string{}
	owned := map[string]string{}
	moved := map[string]string{}
	borrowed := map[string]Fact{}
	noAlias := map[string]Fact{}
	for _, fact := range fn.Facts {
		value, hasValue := values[fact.ValueID]
		switch fact.Kind {
		case FactOwned:
			owned[fact.ValueID] = fact.ID
			if hasValue && value.Borrow != BorrowNone {
				return fmt.Errorf(
					"plir verifier: %s fact %q owned contradicts borrowed value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactBorrowedImm, FactBorrowedMut:
			borrowed[fact.ValueID] = fact
			if previous := moved[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q %s contradicts moved fact %q for %q",
					fn.Name,
					fact.ID,
					fact.Kind.String(),
					previous,
					fact.ValueID,
				)
			}
			if hasValue && value.Borrow == BorrowNone {
				return fmt.Errorf(
					"plir verifier: %s fact %q %s contradicts non-borrowed value %q",
					fn.Name,
					fact.ID,
					fact.Kind.String(),
					fact.ValueID,
				)
			}
		case FactNoEscape:
			noEscape[fact.ValueID] = fact.ID
			if previous := moved[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_escape contradicts moved fact %q for %q",
					fn.Name,
					fact.ID,
					previous,
					fact.ValueID,
				)
			}
			if hasValue && value.Escape != "" && value.Escape != EscapeNoEscape {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_escape contradicts escaping value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactMoved:
			moved[fact.ValueID] = fact.ID
			if previous := borrowed[fact.ValueID]; previous.ID != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved contradicts %s fact %q for %q",
					fn.Name,
					fact.ID,
					previous.Kind.String(),
					previous.ID,
					fact.ValueID,
				)
			}
			if previous := noEscape[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved contradicts no_escape fact %q for %q",
					fn.Name,
					fact.ID,
					previous,
					fact.ValueID,
				)
			}
		case FactRegionAlive:
			regionAlive[fact.ValueID] = fact.ID
		case FactNoAlias:
			noAlias[fact.ValueID] = fact
		case FactNoHeapAllocation:
			if hasValue && (value.Kind == ValueAllocIntent || value.Alloc != nil) {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_heap_allocation contradicts allocation intent %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactProvenanceKnown:
			if previous := provenanceUnknown[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known contradicts provenance_unknown fact %q for %q",
					fn.Name,
					fact.ID,
					previous,
					fact.ValueID,
				)
			}
			provenanceKnown[fact.ValueID] = fact.ID
		case FactProvenanceUnknown:
			if previous := provenanceKnown[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known contradicts provenance_unknown fact %q for %q",
					fn.Name,
					previous,
					fact.ID,
					fact.ValueID,
				)
			}
			provenanceUnknown[fact.ValueID] = fact.ID
		}
	}
	for valueID, fact := range noAlias {
		if borrowed[valueID].Kind != FactBorrowedMut {
			return fmt.Errorf(
				"plir verifier: %s fact %q no_alias requires borrowed_mut fact for %q",
				fn.Name,
				fact.ID,
				valueID,
			)
		}
		if regionAlive[valueID] == "" {
			return fmt.Errorf(
				"plir verifier: %s fact %q no_alias requires region_alive fact for %q",
				fn.Name,
				fact.ID,
				valueID,
			)
		}
		if provenanceKnown[valueID] == "" {
			return fmt.Errorf(
				"plir verifier: %s fact %q no_alias requires provenance_known fact for %q",
				fn.Name,
				fact.ID,
				valueID,
			)
		}
	}
	for valueID, fact := range borrowed {
		if value := values[valueID]; value.Kind != ValueParam {
			if noEscape[valueID] == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q %s requires no_escape fact for %q",
					fn.Name,
					fact.ID,
					fact.Kind.String(),
					valueID,
				)
			}
		}
	}
	for _, value := range values {
		if value.Kind != ValueAllocIntent || value.Alloc == nil ||
			!isCopyAllocBuiltin(value.Alloc.Builtin) {
			continue
		}
		if owned[value.ID] == "" {
			return fmt.Errorf(
				"plir verifier: %s copy allocation intent requires owned fact for %q",
				fn.Name,
				value.ID,
			)
		}
	}
	return nil
}

func isCopyAllocBuiltin(name string) bool {
	return name == "core.string_copy" ||
		(strings.HasPrefix(name, "core.slice_copy_") && !strings.HasPrefix(name, "core.slice_copy_into_"))
}

func verifyFunctionSummaryCompleteness(fn Function, values map[string]Value) error {
	if err := verifyInoutSliceOwnerSummary(fn); err != nil {
		return err
	}
	if err := verifyReturnOwnerSummary(fn); err != nil {
		return err
	}
	moduleBoundary := strings.TrimSpace(fn.Module) != "" ||
		(fn.Summary != nil && fn.Summary.Public)
	if !moduleBoundary {
		return nil
	}
	if fn.Summary == nil {
		if functionHasSummaryObligation(fn, values) {
			return fmt.Errorf(
				("plir verifier: %s summary completeness: module-boundary memory-" +
					"bearing function requires FunctionSummary"),
				fn.Name,
			)
		}
		return nil
	}
	if err := verifySummaryParameterMetadata(fn, values); err != nil {
		return err
	}
	if fn.ReleaseUnsupported != nil {
		// Quarantined functions intentionally expose no release binding or
		// transfer use. Their authenticated marker makes the path unlowerable,
		// so normal-path return ownership cannot be reconstructed from PLIR.
		return nil
	}
	if err := verifySummaryReturnMetadata(fn, values); err != nil {
		return err
	}
	return nil
}

func verifyReturnOwnerSummary(fn Function) error {
	if fn.Summary == nil || len(fn.Summary.ReturnOwnerSummary) == 0 {
		return nil
	}
	paramCount := len(fn.Summary.ParamTypes)
	paths := make([]string, 0, len(fn.Summary.ReturnOwnerSummary))
	for path := range fn.Summary.ReturnOwnerSummary {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		if err := verifyOwnerSummaryPath(fn.Name, "return_owner_summary", path); err != nil {
			return err
		}
		seen := map[ResourceProvenance]struct{}{}
		for _, provenance := range fn.Summary.ReturnOwnerSummary[path] {
			if provenance.ParamIndex < 0 || provenance.ParamIndex >= paramCount {
				return fmt.Errorf(
					("plir verifier: %s return_owner_summary[%q] has invalid " +
						"source parameter %d"),
					fn.Name,
					path,
					provenance.ParamIndex,
				)
			}
			if err := verifyOwnerSummaryPath(
				fn.Name,
				"return_owner_summary",
				provenance.ParamPath,
			); err != nil {
				return err
			}
			if _, duplicate := seen[provenance]; duplicate {
				return fmt.Errorf(
					("plir verifier: %s return_owner_summary[%q] contains " +
						"duplicate provenance %#v"),
					fn.Name,
					path,
					provenance,
				)
			}
			seen[provenance] = struct{}{}
		}
	}
	return nil
}

func verifyInoutSliceOwnerSummary(fn Function) error {
	if fn.Summary == nil || len(fn.Summary.InoutSliceOwnerSummary) == 0 {
		return nil
	}
	paramCount := len(fn.Summary.ParamTypes)
	destinations := make([]int, 0, len(fn.Summary.InoutSliceOwnerSummary))
	for destination := range fn.Summary.InoutSliceOwnerSummary {
		destinations = append(destinations, destination)
	}
	sort.Ints(destinations)
	for _, destination := range destinations {
		if destination < 0 || destination >= paramCount {
			return fmt.Errorf(
				("plir verifier: %s inout_slice_owner_summary has invalid " +
					"destination parameter %d"),
				fn.Name,
				destination,
			)
		}
		if destination >= len(fn.Summary.ParamOwnership) ||
			fn.Summary.ParamOwnership[destination] != "inout" {
			return fmt.Errorf(
				("plir verifier: %s inout_slice_owner_summary destination " +
					"parameter %d is not inout"),
				fn.Name,
				destination,
			)
		}
		summary := fn.Summary.InoutSliceOwnerSummary[destination]
		paths := make([]string, 0, len(summary))
		for path := range summary {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			if err := verifySummaryPath(fn.Name, path); err != nil {
				return err
			}
			seen := map[ResourceProvenance]struct{}{}
			for _, provenance := range summary[path] {
				if !validInoutSourceParameter(provenance.ParamIndex, paramCount) {
					return fmt.Errorf(
						("plir verifier: %s inout_slice_owner_summary[%d][%q] " +
							"has invalid source parameter %d"),
						fn.Name,
						destination,
						path,
						provenance.ParamIndex,
					)
				}
				if provenance.ParamIndex < 0 && provenance.ParamPath != "" {
					return fmt.Errorf(
						("plir verifier: %s inout_slice_owner_summary[%d][%q] " +
							"marker source cannot have path %q"),
						fn.Name,
						destination,
						path,
						provenance.ParamPath,
					)
				}
				if err := verifySummaryPath(fn.Name, provenance.ParamPath); err != nil {
					return err
				}
				if _, duplicate := seen[provenance]; duplicate {
					return fmt.Errorf(
						("plir verifier: %s inout_slice_owner_summary[%d][%q] " +
							"contains duplicate provenance %#v"),
						fn.Name,
						destination,
						path,
						provenance,
					)
				}
				seen[provenance] = struct{}{}
			}
		}
	}
	return nil
}

func validInoutSourceParameter(index, paramCount int) bool {
	return index == semantics.SummaryParamNone ||
		index == semantics.SummaryParamUnknown ||
		(index >= 0 && index < paramCount)
}

func verifySummaryPath(functionName, path string) error {
	return verifyOwnerSummaryPath(functionName, "inout_slice_owner_summary", path)
}

func verifyOwnerSummaryPath(functionName, summaryName, path string) error {
	if path == "" {
		return nil
	}
	if strings.HasPrefix(path, ".") ||
		strings.HasSuffix(path, ".") ||
		strings.Contains(path, "..") ||
		strings.Contains(path, " ") {
		return fmt.Errorf(
			"plir verifier: %s %s has non-canonical path %q",
			functionName,
			summaryName,
			path,
		)
	}
	return nil
}

func functionHasSummaryObligation(fn Function, values map[string]Value) bool {
	for _, op := range fn.Ops {
		switch op.Kind {
		case OpReturn:
			for _, input := range op.Inputs {
				for _, value := range summaryValuesForPath(input, values) {
					if memoryBearingSummaryType(value.Type) {
						return true
					}
				}
			}
		case OpGlobalStore, OpActorSend, OpClosure:
			if operationHasMemoryBearingInput(op, values) {
				return true
			}
		case OpCall:
			if isTaskSummaryOperation(op) || isUnknownExternalSummaryOperation(op) {
				if operationHasMemoryBearingInput(op, values) {
					return true
				}
			}
		}
	}
	for _, fact := range fn.Facts {
		value, ok := values[fact.ValueID]
		if !ok || !memoryBearingSummaryType(value.Type) {
			continue
		}
		switch fact.Kind {
		case FactMoved, FactBorrowedMut, FactNoAlias, FactProvenanceUnknown:
			return true
		}
	}
	return false
}

func verifySummaryParameterMetadata(fn Function, values map[string]Value) error {
	for _, value := range values {
		if value.Kind != ValueParam || !memoryBearingSummaryType(value.Type) {
			continue
		}
		name := summaryParamNameForValue(value)
		index := indexOfString(fn.Summary.ParamNames, name)
		if index < 0 {
			return fmt.Errorf(
				"plir verifier: %s summary completeness: param_names missing memory-bearing parameter %q",
				fn.Name,
				name,
			)
		}
		if index >= len(fn.Summary.ParamTypes) ||
			strings.TrimSpace(fn.Summary.ParamTypes[index]) == "" {
			return fmt.Errorf(
				"plir verifier: %s summary completeness: param_types missing memory-bearing parameter %q",
				fn.Name,
				name,
			)
		}
		if (value.Borrow == BorrowMut || value.Borrow == BorrowMove) &&
			(index >= len(
				fn.Summary.ParamOwnership,
			) || strings.TrimSpace(
				fn.Summary.ParamOwnership[index],
			) == "") {
			return fmt.Errorf(
				("plir verifier: %s summary completeness: param_ownership missing " +
					"borrowed/moved memory-bearing parameter %q"),
				fn.Name,
				name,
			)
		}
	}
	return nil
}

func verifySummaryReturnMetadata(fn Function, values map[string]Value) error {
	for _, op := range fn.Ops {
		if op.Kind != OpReturn {
			continue
		}
		for _, input := range op.Inputs {
			for _, value := range summaryValuesForPath(input, values) {
				if !borrowedRegionSummaryType(value.Type) ||
					!summaryReturnIsBorrowed(fn, op, value) {
					continue
				}
				if fn.Summary.ReturnOwnership != "borrow" {
					return fmt.Errorf(
						("plir verifier: %s summary completeness: borrowed memory return " +
							"%q requires return_ownership borrow"),
						fn.Name,
						value.ID,
					)
				}
				if len(fn.Summary.ReturnRegionSummary) == 0 &&
					!fn.Summary.ReturnRegionUnknown {
					return fmt.Errorf(
						("plir verifier: %s summary completeness: borrowed memory return " +
							"%q requires return_region_summary or return_region_unknown"),
						fn.Name,
						value.ID,
					)
				}
			}
		}
	}
	return nil
}

func operationHasMemoryBearingInput(op Operation, values map[string]Value) bool {
	for _, input := range op.Inputs {
		for _, value := range summaryValuesForPath(input, values) {
			if memoryBearingSummaryType(value.Type) {
				return true
			}
		}
	}
	return false
}

func summaryValuesForPath(path string, values map[string]Value) []Value {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if value, ok := values[path]; ok {
		return []Value{value}
	}
	owner := summaryOwnerPath(path)
	candidates := []string{owner}
	for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
		candidates = append(candidates, prefix+owner)
	}
	if owner != path {
		candidates = append(candidates, path)
		for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
			candidates = append(candidates, prefix+path)
		}
	}
	out := []Value(nil)
	seen := map[string]bool{}
	for _, candidate := range candidates {
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		if value, ok := values[candidate]; ok {
			out = append(out, value)
		}
	}
	return out
}

func summaryOwnerPath(path string) string {
	path = strings.TrimSpace(path)
	for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
		path = strings.TrimPrefix(path, prefix)
	}
	for strings.HasPrefix(path, "derived:") {
		path = strings.TrimPrefix(path, "derived:")
	}
	return path
}

func summaryParamNameForValue(value Value) string {
	name := summaryOwnerPath(value.ID)
	if name == "" {
		name = summaryOwnerPath(value.Provenance.Root)
	}
	if name == "" {
		name = summaryOwnerPath(value.Lifetime.Owner)
	}
	return name
}

func summaryReturnIsBorrowed(fn Function, returnOp Operation, value Value) bool {
	bindings := make(map[string]releasecontract.ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for _, use := range returnOp.ReleaseUses {
		binding, ok := bindings[use.BindingID]
		if use.Role == ReleaseUseTransfer && ok &&
			summaryOwnerPath(binding.ValueID) == summaryOwnerPath(value.ID) {
			return false
		}
	}
	for _, binding := range fn.ReleaseBindings {
		if summaryOwnerPath(binding.ValueID) == summaryOwnerPath(value.ID) {
			// Historical ownership is not authority for the current generation.
			// Without an exact return transfer, fail closed as borrowed/unknown.
			return true
		}
	}
	if value.Borrow != BorrowNone {
		return true
	}
	if value.Provenance.Kind == ProvenanceParam &&
		strings.TrimSpace(value.Provenance.Root) != "" {
		return true
	}
	return strings.Contains(summaryOwnerPath(value.Provenance.Root), ".")
}

func memoryBearingSummaryType(typeName string) bool {
	typeName = strings.TrimSpace(typeName)
	baseName := summaryTypeBaseName(typeName)
	return typeName == "ptr" ||
		typeName == "String" ||
		typeName == "island" ||
		strings.HasPrefix(typeName, "[]") ||
		strings.Contains(strings.ToLower(baseName), "resource")
}

func borrowedRegionSummaryType(typeName string) bool {
	typeName = strings.TrimSpace(typeName)
	baseName := summaryTypeBaseName(typeName)
	return typeName == "String" ||
		strings.HasPrefix(typeName, "[]") ||
		strings.Contains(strings.ToLower(baseName), "resource")
}

func summaryTypeBaseName(typeName string) string {
	typeName = strings.TrimSpace(typeName)
	if generic := strings.Index(typeName, "<"); generic >= 0 {
		typeName = typeName[:generic]
	}
	if dot := strings.LastIndex(typeName, "."); dot >= 0 {
		typeName = typeName[dot+1:]
	}
	return typeName
}

func isTaskSummaryOperation(op Operation) bool {
	note := strings.ToLower(strings.TrimSpace(op.Note))
	return strings.Contains(note, "task_spawn") || strings.Contains(note, "task_group")
}

func isUnknownExternalSummaryOperation(op Operation) bool {
	note := strings.ToLower(strings.TrimSpace(op.Note))
	return strings.Contains(note, "unknown external") ||
		strings.Contains(note, "external call") ||
		strings.HasPrefix(note, "ffi.") ||
		strings.Contains(note, " extern")
}

func indexOfString(values []string, want string) int {
	for index, value := range values {
		if value == want {
			return index
		}
	}
	return -1
}

func DominatorRows(fn Function) []DominatorRow {
	sets := computeDominators(fn)
	rows := make([]DominatorRow, 0, len(sets))
	for _, block := range fn.Blocks {
		doms := make([]string, 0, len(sets[block.ID]))
		for dom := range sets[block.ID] {
			doms = append(doms, dom)
		}
		sort.Strings(doms)
		rows = append(rows, DominatorRow{Block: block.ID, Dominators: doms})
	}
	return rows
}

func Dominates(fn Function, dominator string, block string) bool {
	if dominator == "" || block == "" {
		return false
	}
	sets := computeDominators(fn)
	return sets[block][dominator]
}

func computeDominators(fn Function) map[string]map[string]bool {
	blocks := map[string]BasicBlock{}
	all := map[string]bool{}
	entry := ""
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
		all[block.ID] = true
		if block.Entry && entry == "" {
			entry = block.ID
		}
	}
	if entry == "" && len(fn.Blocks) > 0 {
		entry = fn.Blocks[0].ID
	}
	doms := map[string]map[string]bool{}
	for id := range blocks {
		doms[id] = cloneStringSet(all)
	}
	if entry != "" {
		doms[entry] = map[string]bool{entry: true}
	}
	changed := true
	for changed {
		changed = false
		for _, block := range fn.Blocks {
			if block.ID == entry {
				continue
			}
			next := cloneStringSet(all)
			if len(block.Preds) == 0 {
				next = map[string]bool{}
			}
			for i, pred := range block.Preds {
				predSet, ok := doms[pred]
				if !ok {
					continue
				}
				if i == 0 {
					next = cloneStringSet(predSet)
					continue
				}
				next = intersectStringSets(next, predSet)
			}
			next[block.ID] = true
			if !equalStringSets(doms[block.ID], next) {
				doms[block.ID] = next
				changed = true
			}
		}
	}
	return doms
}

func cloneStringSet(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func intersectStringSets(left map[string]bool, right map[string]bool) map[string]bool {
	out := map[string]bool{}
	for key := range left {
		if right[key] {
			out[key] = true
		}
	}
	return out
}

func equalStringSets(left map[string]bool, right map[string]bool) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

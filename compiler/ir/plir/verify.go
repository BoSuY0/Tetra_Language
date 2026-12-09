package plir

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func VerifyProgram(prog *Program) error {
	if prog == nil {
		return fmt.Errorf("plir verifier: missing program")
	}
	if prog.Schema != PLIRSchemaV3 {
		return fmt.Errorf(
			"plir verifier: program schema %q, want %q",
			prog.Schema,
			PLIRSchemaV3,
		)
	}
	if prog.MemoryCallABI != callabi.MemoryCallABIContractDigestV3 {
		return fmt.Errorf(
			"plir verifier: Memory CallABI %q, want %q",
			prog.MemoryCallABI,
			callabi.MemoryCallABIContractDigestV3,
		)
	}
	if err := verifyProgramReleaseContracts(prog); err != nil {
		return err
	}
	if err := verifyProgramActorStateContractsV2(prog); err != nil {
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
	if err := verifyGuardedConsumeCallArgOriginsV2(prog); err != nil {
		return err
	}
	if err := verifyNamedNestedIslandSourcesV12(prog); err != nil {
		return err
	}
	if err := verifyConsumeArgTemporaryCallsV2(prog); err != nil {
		return err
	}
	if err := verifySendTypedOwnedOperationsV2(prog); err != nil {
		return err
	}
	if _, err := CheckedGuardedConsumedViewCFGV3(prog); err != nil {
		return err
	}
	if err := verifyProgramCallABIIdentities(prog); err != nil {
		return err
	}
	return nil
}

func verifyGuardedConsumeCallArgOriginsV2(prog *Program) error {
	functions := make(map[string]Function, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		functions[fn.Name] = fn
	}
	for _, fn := range prog.Funcs {
		for position := range fn.Ops {
			// Read the operation in place: it is large and only inspected.
			op := &fn.Ops[position]
			if len(op.CallArgDirectLocalsV2) == 0 {
				if op.GuardedCallExplicitV2 {
					return fmt.Errorf(
						"plir verifier: %s explicit guarded call %q lacks source arguments", fn.Name, op.ID,
					)
				}
				continue
			}
			callee, found := functions[op.CallTarget]
			if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
				!found || callee.Summary == nil ||
				len(op.CallArgDirectLocalsV2) != len(callee.Summary.ParamTypes) {
				return fmt.Errorf(
					"plir verifier: %s call %q guarded argument origins have wrong target or arity",
					fn.Name,
					op.ID,
				)
			}
			for _, name := range op.CallArgDirectLocalsV2 {
				if name != strings.TrimSpace(name) ||
					strings.ContainsAny(name, ".:/\\ \t\n\r") {
					return fmt.Errorf("plir verifier: %s call %q malformed direct argument name", fn.Name, op.ID)
				}
			}
		}
	}
	return nil
}

func verifyProgramActorStateContractsV2(prog *Program) error {
	if prog == nil {
		return fmt.Errorf("plir verifier: missing Actor state program")
	}
	hasState := false
	registry := prog.ActorSendableRegistry
	descriptors := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(prog.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	for _, fn := range prog.Funcs {
		if fn.Summary == nil || fn.Summary.SemanticContract == nil ||
			fn.Summary.SemanticContract.ActorTask == nil ||
			fn.Summary.SemanticContract.ActorTask.StateDescriptor == nil {
			continue
		}
		hasState = true
		state := fn.Summary.SemanticContract.ActorTask.StateDescriptor
		if registry.Schema == "" {
			return fmt.Errorf(
				"plir verifier: %s Actor state is missing the Sendable registry",
				fn.Name,
			)
		}
		if state.ReleasePoolDigest != prog.ReleaseDescriptorPool.Digest ||
			state.SendableRegistryDigest != registry.Digest {
			return fmt.Errorf(
				"plir verifier: %s Actor state registry/release binding mismatch",
				fn.Name,
			)
		}
		if _, ok := descriptors[state.ReleaseDescriptorID]; !ok {
			return fmt.Errorf(
				"plir verifier: %s Actor state release root %q is missing",
				fn.Name,
				state.ReleaseDescriptorID,
			)
		}
		for _, field := range state.Fields {
			if _, err := semantics.ValidateActorSendableRootV1(
				registry,
				field.TypeDigest,
				field.Slots*8,
			); err != nil {
				return fmt.Errorf(
					"plir verifier: %s Actor state field %s: %w",
					fn.Name,
					field.Name,
					err,
				)
			}
		}
	}
	if !hasState {
		if registry.Schema != "" {
			return fmt.Errorf("plir verifier: unused Actor Sendable registry")
		}
		return nil
	}
	if err := runtimeabi.ValidateActorSendableRegistryWithPoolV1(
		registry,
		prog.ReleaseDescriptorPool,
	); err != nil {
		return fmt.Errorf("plir verifier: Actor Sendable registry: %w", err)
	}
	if registry.ReleasePoolDigest != prog.ReleaseDescriptorPool.Digest {
		return fmt.Errorf("plir verifier: Actor Sendable registry release pool mismatch")
	}
	return nil
}

func verifyProgramReleaseContracts(prog *Program) error {
	if !ProgramHasReleaseMetadata(prog) {
		return nil
	}
	if prog.Schema != PLIRSchemaV3 {
		return fmt.Errorf(
			"plir verifier: program schema %q, want %q for release metadata",
			prog.Schema,
			PLIRSchemaV3,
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
		var verifiedLoopPhi *LoopCurrentOwnerPhiV1
		if len(fn.LoopCurrentOwnerPhisV1) != 0 {
			if err := verifyLoopCurrentOwnerPhiV1(fn, descriptors); err != nil {
				return err
			}
			verifiedLoopPhi = &fn.LoopCurrentOwnerPhisV1[0]
		}
		values := make(map[string]Value, len(fn.Values))
		operations := newOperationIndex(fn.Ops)
		tokenOwners := make(map[string]string)
		functionBindings := make(
			map[string]releasecontract.ReleaseBindingV1,
			len(fn.ReleaseBindings),
		)
		for _, value := range fn.Values {
			values[value.ID] = value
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
				verifiedLoopPhi,
			); err != nil {
				return err
			}
			bindings[binding.ID] = binding
			functionBindings[binding.ID] = binding
		}
		if err := verifyReleaseLeafProofsV1(
			fn.Name, values, operations, functionBindings,
		); err != nil {
			return err
		}
		if err := verifyRuntimeCallbackTransfersV12(fn, descriptors); err != nil {
			return err
		}
		if err := verifyGlobalOwnedImageStringSitesV12(
			fn, descriptors, operations, functionBindings,
		); err != nil {
			return err
		}
		if err := verifyOptionalRootSlotSitesV2(
			fn, descriptors, operations, functionBindings,
		); err != nil {
			return err
		}
		if err := verifyNominalOptionalRetirementV4(fn, descriptors, functionBindings); err != nil {
			return err
		}
		if err := verifyNominalOptionalMoveOutV4(fn, descriptors, functionBindings); err != nil {
			return err
		}
		if err := verifyCollectionEnumBirthSitesV7(fn, descriptors); err != nil {
			return err
		}
		if err := verifyReleaseMoveTokenContinuity(fn, functionBindings); err != nil {
			return err
		}
		if err := verifyReleaseAssignContinuity(fn, functionBindings); err != nil {
			return err
		}
		if err := verifyFunctionReleaseSummary(fn, descriptors); err != nil {
			return err
		}
		if err := verifyBorrowReturnReleaseBindingsV2(fn); err != nil {
			return err
		}
		if err := verifyOwnedSliceCatchResultsV2(prog, fn); err != nil {
			return err
		}
		if err := verifyHeapStructCatchResultsV4(prog, fn, descriptors); err != nil {
			return err
		}
		if err := verifyNestedConsumedParamBindingsV2(fn, descriptors); err != nil {
			return err
		}
	}
	for _, fn := range prog.Funcs {
		for position := range fn.Ops {
			// verifyReleaseUse only reads the operation, so no copy is needed.
			op := &fn.Ops[position]
			for _, use := range op.ReleaseUses {
				if err := verifyReleaseUse(
					fn.Name,
					op.ID,
					use,
					bindings,
					descriptors,
					op,
					"",
					false,
				); err != nil {
					return err
				}
			}
		}
		for _, action := range fn.CleanupPlan {
			if action.ReleaseBindingID == "" && action.ReleaseDescriptorID == "" &&
				len(action.GuardIDs) == 0 {
				continue
			}
			use := ReleaseUseV1{
				Role:         ReleaseUseDrop,
				BindingID:    action.ReleaseBindingID,
				DescriptorID: action.ReleaseDescriptorID,
				GuardIDs:     action.GuardIDs,
			}
			if err := verifyReleaseUse(
				fn.Name,
				action.Source,
				use,
				bindings,
				descriptors,
				nil,
				action.OwnerPath,
				memoryRawFreeResultCleanupAliasV1(fn, action, bindings),
			); err != nil {
				return err
			}
		}
		if err := verifyDeferredReleaseExitV2(fn, descriptors); err != nil {
			return err
		}
		if err := verifyStraightLineReleaseLifecycle(fn, descriptors); err != nil {
			return err
		}
		if len(fn.ReleaseBindings) != 0 && !releaseLifecycleIsStraightLine(fn) {
			if rawErr := verifyClosedMemoryRawReleaseLifecycleV1(fn); rawErr != nil {
				if releaseBindingsAreAllMemoryRawV1(fn) {
					return rawErr
				}
				if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
					fn,
					descriptors,
				); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func verifyReleaseLeafProofsV1(
	functionName string,
	values map[string]Value,
	operations operationIndex,
	bindings map[string]releasecontract.ReleaseBindingV1,
) error {
	const prefix = "view:release_leaf@"
	for id, value := range values {
		if value.Type != "release_leaf" {
			continue
		}
		payload, found := strings.CutPrefix(id, prefix)
		opID, leafPath, split := strings.Cut(payload, "@")
		if !found || !split || opID == "" || leafPath == "" {
			return fmt.Errorf(
				"plir verifier: %s release leaf proof %q has invalid identity",
				functionName,
				id,
			)
		}
		binding := releasecontract.ReleaseBindingV1{}
		for _, candidate := range bindings {
			if candidate.ValueID == value.Lifetime.Owner {
				binding = candidate
				break
			}
		}
		validLeaf := false
		for _, token := range binding.Tokens {
			validLeaf = validLeaf || token.LeafPath == leafPath
		}
		op, opFound := operations.find(opID)
		inputName := strings.TrimPrefix(id, "view:")
		inputFound := false
		for _, input := range op.Inputs {
			inputFound = inputFound || input == inputName
		}
		consumeFound := false
		for _, use := range op.ReleaseUses {
			consumeFound = consumeFound ||
				use.Role == ReleaseUseConsume && use.BindingID == binding.ID
		}
		if binding.ID == "" || !validLeaf || !opFound || op.Kind != OpCall ||
			!inputFound || !consumeFound ||
			value.Provenance.Kind != ProvenanceStack ||
			value.Provenance.Root != binding.ValueID+"."+leafPath {
			return fmt.Errorf(
				"plir verifier: %s release leaf proof %q does not match its consume",
				functionName,
				id,
			)
		}
	}
	return nil
}

// verifyStraightLineReleaseLifecycle deliberately proves only functions whose
// PLIR has no control-flow split. Branch/loop path soundness requires a
// separate CFG dataflow lattice and is not approximated by counting uses.
func verifyStraightLineReleaseLifecycle(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if len(fn.ReleaseBindings) == 0 || !releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	for _, binding := range fn.ReleaseBindings {
		group := releaseDataflowBindingGroupV1(fn, binding)
		for _, op := range fn.Ops {
			consumes, produces := false, false
			for _, use := range op.ReleaseUses {
				if group[use.BindingID] {
					consumes = consumes || use.Role == ReleaseUseConsume
					produces = produces || use.Role == ReleaseUseProduce
				}
			}
			if op.Kind == OpCall && consumes && produces {
				return verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn, descriptors)
			}
		}
	}
	type lifecycleState struct {
		entry         bool
		needsTerminal bool
		produced      bool
		terminal      bool
	}
	states := make(map[string]lifecycleState, len(fn.ReleaseBindings))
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
	apply := func(actionID string, use ReleaseUseV1) error {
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
			if err := apply(op.ID, use); err != nil {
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
		}); err != nil {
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
			op.Kind == OpControlFlowBoundary {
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

func releaseBindingsAreAllMemoryRawV1(fn Function) bool {
	if len(fn.ReleaseBindings) == 0 {
		return false
	}
	for _, binding := range fn.ReleaseBindings {
		if !memoryRawReleaseTypeV1(binding.TypeName) {
			return false
		}
	}
	return true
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
		if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) > 0 ||
			len(fn.LoopCurrentOwnerPhisV1) > 0 ||
			functionSummaryHasReleaseRefs(fn.Summary) {
			return true
		}
		for _, op := range fn.Ops {
			if len(op.ReleaseUses) > 0 {
				return true
			}
		}
		for _, action := range fn.CleanupPlan {
			if action.ReleaseBindingID != "" ||
				action.ReleaseDescriptorID != "" || len(action.GuardIDs) != 0 {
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
	allowCleanupOwnerAlias bool,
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
	if op == nil {
		if use.Role != ReleaseUseDrop ||
			(!releaseOperationValueMatches(binding.ValueID, cleanupOwnerPath) &&
				!allowCleanupOwnerAlias) {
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
	operations operationIndex,
	verifiedLoopPhi *LoopCurrentOwnerPhiV1,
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
	if verifiedLoopPhi == nil || binding.ID != verifiedLoopPhi.CurrentBindingID ||
		binding.BirthID != verifiedLoopPhi.CurrentBirthID {
		if err := verifyReleaseTokenBirthShape(
			functionName,
			binding,
			operations,
		); err != nil {
			return err
		}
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
	operations operationIndex,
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
		if len(binding.Tokens) != 0 {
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

// releaseBindingBirthOperation finds the operation that gave birth to the
// binding's value, and the output that is the value. Operations are found by
// ID, so no two of them can claim one birth ID.
func releaseBindingBirthOperation(
	binding releasecontract.ReleaseBindingV1,
	operations operationIndex,
) (*Operation, string, bool) {
	for _, op := range operations {
		if output, ok := releaseBindingBirthOutput(binding, op); ok {
			return op, output, true
		}
	}
	return nil, "", false
}

// releaseBindingBirthOutput reports the output of op that is the birth of the
// binding's value, if op has one.
func releaseBindingBirthOutput(
	binding releasecontract.ReleaseBindingV1,
	op *Operation,
) (string, bool) {
	for ordinal, output := range op.Outputs {
		if binding.BirthID == fmt.Sprintf("%s:output:%d", op.ID, ordinal) &&
			releaseOperationValueMatches(binding.ValueID, output) {
			return output, true
		}
	}
	return "", false
}

// operationIndex finds the operations of one function by ID. It points into
// the function's operation list, so building it copies no operation; the list
// must not change while the index is in use. Of two operations with one ID it
// finds the later one.
type operationIndex map[string]*Operation

func newOperationIndex(ops []Operation) operationIndex {
	index := make(operationIndex, len(ops))
	for position := range ops {
		index[ops[position].ID] = &ops[position]
	}
	return index
}

// find returns a copy of the operation with this ID. An ID no operation has
// gives the zero operation.
func (index operationIndex) find(id string) (Operation, bool) {
	if op := index[id]; op != nil {
		return *op, true
	}
	return Operation{}, false
}

// at is find for a caller that reads the zero operation for an unknown ID.
func (index operationIndex) at(id string) Operation {
	op, _ := index.find(id)
	return op
}

func verifyReleaseMoveTokenContinuity(
	fn Function,
	bindings map[string]releasecontract.ReleaseBindingV1,
) error {
	for position := range fn.Ops {
		if fn.Ops[position].Kind != OpAssign {
			continue
		}
		op := fn.Ops[position]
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
		if !sameReleaseTokenAuthority(source.Tokens, target.Tokens) &&
			!optionalRootSlotAssignProofV2(fn, op, bindings) &&
			!collectionEnumBirthAssignProofV7(fn, op, bindings) {
			return fmt.Errorf(
				"plir verifier: %s operation %s local move changes release allocation authority",
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

func verifyReleaseAssignContinuity(
	fn Function,
	bindings map[string]releasecontract.ReleaseBindingV1,
) error {
	for position := range fn.Ops {
		if fn.Ops[position].Kind != OpAssign {
			continue
		}
		op := fn.Ops[position]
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
		if globalOwnedImageStringAssignProofV12(fn, op, bindings) ||
			optionalRootSlotAssignProofV2(fn, op, bindings) ||
			collectionEnumBirthAssignProofV7(fn, op, bindings) {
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
		if _, exactBirth := releaseBindingBirthOutput(target, &op); !exactBirth {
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
		valid = op.Kind == OpCall &&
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
	return bindingValue == operationValue || valueIDIsForPath(bindingValue, operationValue)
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

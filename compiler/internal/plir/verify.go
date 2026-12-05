package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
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

func VerifyFunction(fn Function) error {
	if err := verifyCollectionElementReadsV2(fn); err != nil {
		return err
	}
	if err := verifyIslandCollectionTransportsV12(fn); err != nil {
		return err
	}
	if err := verifyCollectionElementStoresV2(fn); err != nil {
		return err
	}
	if err := verifyReleaseUnsupportedMarker(fn); err != nil {
		return err
	}
	if err := verifyFunctionSummaryGenericArity(fn); err != nil {
		return err
	}
	if fn.Summary != nil && plirOwnedAllocationSliceType(fn.Summary.ThrowsType) &&
		fn.Summary.ThrowReleaseDescriptor == nil {
		return fmt.Errorf(
			"plir verifier: %s owned allocation slice throw is missing authenticated release metadata",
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
	for position := range fn.Ops {
		op := &fn.Ops[position]
		if err := verifyOperationMemoryCallABI(fn.Name, op); err != nil {
			return err
		}
		if err := verifyOperationAsyncSuspendPointV1(&fn, op); err != nil {
			return err
		}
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
	blocks, ops, err := verifyCFGPositions(fn)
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
			if term, ok := proofTerms[fact.ProofID]; ok && term.Kind == "bounds_check" &&
				(term.IndexValueID != fact.Value || (fact.Lower.Kind == BoundConst && fact.Lower.Const < 0)) {
				return fmt.Errorf("plir verifier: %s range fact for %q does not authorize proof %q",
					fn.Name, fact.Value, fact.ProofID)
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

func verifyOperationMemoryCallABI(functionName string, op *Operation) error {
	if op.CallNoUnwind && (op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallTarget == "") {
		return fmt.Errorf("plir verifier: %s invalid non-unwinding call at %s", functionName, op.ID)
	}
	if !op.RequiresMemDomain && !op.RequiresPrivacyContext {
		if op.CallContractDigest != "" || op.MemoryCallABIContract != "" ||
			op.PrivacyCallABIContract != "" || op.LogicalCallABIDigest != "" {
			return fmt.Errorf(
				"plir verifier: %s operation %q carries partial CallABI metadata",
				functionName,
				op.ID,
			)
		}
		return nil
	}
	if op.Kind != OpCall {
		return fmt.Errorf(
			"plir verifier: %s non-call operation %q requires a memory domain",
			functionName,
			op.ID,
		)
	}
	if op.CallDispatch == CallDispatchExternal {
		return fmt.Errorf(
			"plir verifier: %s external authority-bearing call %q is forbidden by CallABI v3",
			functionName,
			op.ID,
		)
	}
	if op.RequiresMemDomain &&
		op.MemoryCallABIContract != callabi.MemoryCallABIContractDigestV3 {
		return fmt.Errorf(
			"plir verifier: %s call %q Memory CallABI %q, want %q",
			functionName,
			op.ID,
			op.MemoryCallABIContract,
			callabi.MemoryCallABIContractDigestV3,
		)
	}
	if !op.RequiresMemDomain && op.MemoryCallABIContract != "" {
		return fmt.Errorf(
			"plir verifier: %s call %q has Memory metadata without Memory authority",
			functionName,
			op.ID,
		)
	}
	if op.RequiresPrivacyContext &&
		op.PrivacyCallABIContract != callabi.PrivacyCallABIContractDigestV1 {
		return fmt.Errorf(
			"plir verifier: %s call %q privacy CallABI %q, want %q",
			functionName,
			op.ID,
			op.PrivacyCallABIContract,
			callabi.PrivacyCallABIContractDigestV1,
		)
	}
	if !op.RequiresPrivacyContext && op.PrivacyCallABIContract != "" {
		return fmt.Errorf(
			"plir verifier: %s call %q has privacy metadata without privacy authority",
			functionName,
			op.ID,
		)
	}
	expected, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: op.CallContractDigest,
			RequiresMemDomain:      op.RequiresMemDomain,
			RequiresPrivacyContext: op.RequiresPrivacyContext,
		},
	)
	if err != nil {
		return fmt.Errorf(
			"plir verifier: %s call %q semantic contract identity: %w",
			functionName,
			op.ID,
			err,
		)
	}
	if op.LogicalCallABIDigest != expected {
		return fmt.Errorf(
			"plir verifier: %s call %q logical CallABI digest %q, want %q",
			functionName,
			op.ID,
			op.LogicalCallABIDigest,
			expected,
		)
	}
	return nil
}

func verifyOperationAsyncSuspendPointV1(fn *Function, op *Operation) error {
	point := op.AsyncSuspendPoint
	if point == nil {
		return nil
	}
	if op.Kind != OpCall || point.Schema != AsyncSuspendPointSchemaV1 ||
		point.ResumeOwnerSource != AsyncResumeOwnerSourceV1 {
		return fmt.Errorf(
			"plir verifier: %s operation %q has a noncanonical async suspend point",
			fn.Name,
			op.ID,
		)
	}
	if fn.Summary == nil || !fn.Summary.Async {
		return fmt.Errorf(
			("plir verifier: %s operation %q has async suspend metadata " +
				"outside an async function"),
			fn.Name,
			op.ID,
		)
	}
	if point.FrameStoresMemoryBinding {
		return fmt.Errorf(
			("plir verifier: %s operation %q async suspend frame stores " +
				"a forgeable Memory binding"),
			fn.Name,
			op.ID,
		)
	}
	if err := verifyAsyncCleanupFrameV1(*fn, *op); err != nil {
		return err
	}
	if fn.Summary.RequiresMemDomain {
		if !point.ResumeReacquiresMemoryBinding ||
			point.MemoryProviderDigest != runtimeabi.MemoryRuntimeV2FullProviderDigestHex ||
			point.CallerLogicalCallABIDigest != fn.Summary.LogicalCallABIDigest ||
			point.AwaitedLogicalCallABIDigest != op.LogicalCallABIDigest {
			return fmt.Errorf(
				("plir verifier: %s operation %q async suspend point has stale " +
					"or substituted identity"),
				fn.Name,
				op.ID,
			)
		}
		return nil
	}
	if point.ResumeReacquiresMemoryBinding || point.MemoryProviderDigest != "" ||
		point.CallerLogicalCallABIDigest != "" || point.AwaitedLogicalCallABIDigest != "" {
		return fmt.Errorf(
			("plir verifier: %s operation %q async suspend point has " +
				"partial Memory identity"),
			fn.Name,
			op.ID,
		)
	}
	return nil
}

func verifyAsyncCleanupFrameV1(fn Function, op Operation) error {
	point := op.AsyncSuspendPoint
	if point == nil {
		return nil
	}
	if point.CleanupDigest != fn.CleanupDigest ||
		point.ResumeEdgeID != op.ID+":resume" ||
		point.CancelEdgeID != op.ID+":cancel" ||
		point.DestroyEdgeID != op.ID+":destroy" ||
		point.TerminalPolicy != AsyncFrameTerminalPolicyV1 {
		return fmt.Errorf(
			"plir verifier: %s operation %q has incomplete async cleanup edges",
			fn.Name,
			op.ID,
		)
	}
	digest, err := AsyncFrameLayoutDigestV1(*point)
	if err != nil || digest != point.FrameLayoutDigest {
		return fmt.Errorf(
			"plir verifier: %s operation %q async frame layout digest mismatch",
			fn.Name,
			op.ID,
		)
	}
	bindingByID := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	birthAt := map[string]int{}
	for _, binding := range fn.ReleaseBindings {
		bindingByID[binding.ID] = binding
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			birthAt[binding.ID] = -1
		}
	}
	opIndex := -1
	for index, candidate := range fn.Ops {
		for _, use := range candidate.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				birthAt[use.BindingID] = index
			}
		}
		if candidate.ID == op.ID {
			opIndex = index
		}
	}
	if opIndex < 0 {
		return fmt.Errorf("plir verifier: %s missing async operation %q", fn.Name, op.ID)
	}
	roles := map[string]string{}
	for _, use := range op.ReleaseUses {
		switch use.Role {
		case ReleaseUseProduce:
			roles[use.BindingID] = AsyncFrameBindingAdoptV1
		case ReleaseUseConsume, ReleaseUseTransfer:
			roles[use.BindingID] = AsyncFrameBindingTransferV1
		}
	}
	var expected []ReleaseBindingV1
	for _, binding := range fn.ReleaseBindings {
		born, known := birthAt[binding.ID]
		_, usedAtSuspend := roles[binding.ID]
		if !known && !usedAtSuspend || known && born > opIndex {
			continue
		}
		expected = append(expected, binding)
	}
	sort.Slice(expected, func(i, j int) bool { return expected[i].ID < expected[j].ID })
	if len(point.ReleaseBindings) != len(expected) {
		return fmt.Errorf(
			"plir verifier: %s operation %q async frame binding count mismatch",
			fn.Name,
			op.ID,
		)
	}
	for index, frameBinding := range point.ReleaseBindings {
		binding, ok := bindingByID[frameBinding.BindingID]
		if !ok || binding.ID != expected[index].ID ||
			frameBinding.ValueID != binding.ValueID ||
			frameBinding.DescriptorID != binding.DescriptorID {
			return fmt.Errorf(
				"plir verifier: %s operation %q has substituted async frame binding",
				fn.Name,
				op.ID,
			)
		}
		role := roles[binding.ID]
		if role == "" {
			role = AsyncFrameBindingCaptureV1
		}
		if frameBinding.Role != role ||
			!asyncFrameBindingSlotsMatchV1(binding, frameBinding) {
			return fmt.Errorf(
				"plir verifier: %s operation %q has incomplete async frame authority",
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

func asyncFrameBindingSlotsMatchV1(
	binding ReleaseBindingV1,
	frame AsyncFrameReleaseBindingV1,
) bool {
	var tokens, live []string
	for _, token := range binding.Tokens {
		tokens = append(tokens, token.TokenValueID)
	}
	for _, flag := range binding.DropFlags {
		if flag.StateValueID != "" {
			live = append(live, flag.StateValueID)
		}
	}
	if len(tokens) != len(frame.TokenValueIDs) ||
		len(live) != len(frame.LiveStateValueIDs) ||
		frame.TokenIsLiveState != (len(live) == 0) {
		return false
	}
	for index := range tokens {
		if tokens[index] != frame.TokenValueIDs[index] {
			return false
		}
	}
	for index := range live {
		if live[index] != frame.LiveStateValueIDs[index] {
			return false
		}
	}
	return true
}

func verifyProgramCallABIIdentities(prog *Program) error {
	functions := make(map[string]Function, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		functions[fn.Name] = fn
	}
	for _, caller := range prog.Funcs {
		for position := range caller.Ops {
			if caller.Ops[position].Kind != OpCall || caller.Ops[position].CallTarget == "" {
				continue
			}
			op := caller.Ops[position]
			target, known := functions[op.CallTarget]
			if !known || target.Summary == nil {
				continue
			}
			expected := target.Summary
			if op.CallNoUnwind && (expected.ThrowsType != "" || expected.Async) {
				return fmt.Errorf("plir verifier: %s call %s hides an unwind edge",
					caller.Name, op.ID)
			}
			if op.RequiresMemDomain != expected.RequiresMemDomain {
				return fmt.Errorf(
					"plir verifier: %s call %q requires_mem_domain does not match target %s",
					caller.Name,
					op.ID,
					target.Name,
				)
			}
			if op.RequiresPrivacyContext != expected.RequiresPrivacyContext {
				return fmt.Errorf(
					"plir verifier: %s call %q requires_privacy_context does not match target %s",
					caller.Name,
					op.ID,
					target.Name,
				)
			}
			if !expected.RequiresMemDomain && !expected.RequiresPrivacyContext {
				continue
			}
			memoryContract := ""
			if expected.RequiresMemDomain {
				memoryContract = expected.MemoryCallABIContract
			}
			privacyContract := ""
			if expected.RequiresPrivacyContext {
				privacyContract = expected.PrivacyCallABIContract
			}
			if op.CallContractDigest != expected.ContractDigest ||
				op.MemoryCallABIContract != memoryContract ||
				op.PrivacyCallABIContract != privacyContract ||
				op.LogicalCallABIDigest != expected.LogicalCallABIDigest {
				return fmt.Errorf(
					"plir verifier: %s call %q CallABI identity does not match target %s",
					caller.Name,
					op.ID,
					target.Name,
				)
			}
		}
	}
	return nil
}

// plirOwnedAllocationSliceType names the slice types an allocation is born
// into, and it must name exactly the set the checker names in
// ownedAllocationSliceType. The two are read by different halves of the same
// decision -- the checker decides which frames carry a claim, this file
// decides which of them the plan is allowed to leave unauthenticated -- so a
// type in one list and not the other is a hole rather than a difference of
// opinion. []bool was missing here while core.make_bool sat beside the other
// three in the allocation plan, the release materializer and the release
// proofs; the two refusals that read this predicate therefore let a []bool
// throw and a []bool indirect call through without release metadata.
func plirOwnedAllocationSliceType(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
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

// verifyCFG is verifyCFGPositions for a caller that reads the blocks and the
// operations themselves: it copies every one of them into the maps it returns.
func verifyCFG(fn Function) (map[string]BasicBlock, map[string]Operation, error) {
	if _, _, err := verifyCFGPositions(fn); err != nil {
		return nil, nil, err
	}
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	ops := make(map[string]Operation, len(fn.Ops))
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	return blocks, ops, nil
}

// verifyCFGPositions checks that the blocks and operations of fn form one
// control-flow graph, and returns where each block ID is in fn.Blocks and each
// operation ID in fn.Ops. It copies neither a block nor an operation: every
// function of every program goes through it each time the program is
// verified.
func verifyCFGPositions(fn Function) (blocks, ops map[string]int, err error) {
	blocks = make(map[string]int, len(fn.Blocks))
	for position := range fn.Blocks {
		block := &fn.Blocks[position]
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
		blocks[block.ID] = position
	}
	ops = make(map[string]int, len(fn.Ops))
	for position := range fn.Ops {
		op := &fn.Ops[position]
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
		ops[op.ID] = position
	}
	// For each operation, by its position: one more than the position of the
	// block that lists it, and zero while no block does.
	opOwner := make([]int, len(fn.Ops))
	for position := range fn.Blocks {
		block := &fn.Blocks[position]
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
			opPosition, ok := ops[opID]
			if !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown operation %q",
					fn.Name,
					block.ID,
					opID,
				)
			}
			op := &fn.Ops[opPosition]
			if op.Block != "" && op.Block != block.ID {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q contains operation %q assigned to block %q",
					fn.Name,
					block.ID,
					opID,
					op.Block,
				)
			}
			// An operation is a member of exactly one block. Two blocks
			// listing the same operation would let a path-sensitive proof read
			// the same effect as happening on two different paths.
			if owner := opOwner[opPosition]; owner != 0 {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s operation %q is listed by blocks %q and %q",
					fn.Name,
					opID,
					fn.Blocks[owner-1].ID,
					block.ID,
				)
			}
			opOwner[opPosition] = position + 1
		}
	}
	if err := verifyCFGStructure(fn, blocks); err != nil {
		return nil, nil, err
	}
	return blocks, ops, nil
}

// verifyCFGStructure checks the properties every path-sensitive PLIR proof
// reads off the CFG without re-deriving them: that the edge relation agrees
// with itself, that the function has one entry, and that no reachable block
// hides in a disconnected region.
//
// blocks holds the position in fn.Blocks of every block ID, and every
// predecessor and successor is one of those IDs: verifyCFGPositions has
// checked both.
func verifyCFGStructure(fn Function, blocks map[string]int) error {
	if len(fn.Blocks) == 0 {
		return nil
	}
	for position := range fn.Blocks {
		block := &fn.Blocks[position]
		for _, succ := range block.Succs {
			if !containsString(fn.Blocks[blocks[succ]].Preds, block.ID) {
				return fmt.Errorf(
					("plir verifier: %s block %q lists successor %q that does not " +
						"list it as a predecessor"),
					fn.Name,
					block.ID,
					succ,
				)
			}
		}
		for _, pred := range block.Preds {
			if !containsString(fn.Blocks[blocks[pred]].Succs, block.ID) {
				return fmt.Errorf(
					("plir verifier: %s block %q lists predecessor %q that does not " +
						"list it as a successor"),
					fn.Name,
					block.ID,
					pred,
				)
			}
		}
	}
	entry := -1
	for position := range fn.Blocks {
		if !fn.Blocks[position].Entry {
			continue
		}
		if entry >= 0 {
			return fmt.Errorf(
				"plir verifier: %s has entry blocks %q and %q, want exactly one",
				fn.Name,
				fn.Blocks[entry].ID,
				fn.Blocks[position].ID,
			)
		}
		entry = position
	}
	if entry < 0 {
		return fmt.Errorf("plir verifier: %s has no entry block", fn.Name)
	}
	if preds := fn.Blocks[entry].Preds; len(preds) != 0 {
		return fmt.Errorf(
			"plir verifier: %s entry block %q has predecessor %q",
			fn.Name,
			fn.Blocks[entry].ID,
			preds[0],
		)
	}
	// reached marks, by position, the blocks the entry reaches, and then also
	// the blocks a dead continuation reaches. pending is the worklist of both
	// walks.
	reached := make([]bool, len(fn.Blocks))
	pending := make([]int, 0, len(fn.Blocks))
	reached[entry] = true
	pending = reachCFGBlocks(fn, blocks, reached, append(pending, entry))
	// Blocks the entry cannot reach are admitted only as dead continuations.
	// The builder materializes a join block before it walks the branches, so
	// an if whose branches all return leaves that join -- and anything the
	// source wrote after it -- with no path from entry. Such a region always
	// starts at a block with no predecessors. A region that has no such root
	// is instead a cycle disconnected from entry, which no builder path can
	// emit and which pred/succ symmetry alone does not catch.
	for position := range fn.Blocks {
		if !reached[position] && len(fn.Blocks[position].Preds) == 0 {
			reached[position] = true
			pending = append(pending, position)
		}
	}
	reachCFGBlocks(fn, blocks, reached, pending)
	for position := range fn.Blocks {
		if reached[position] {
			continue
		}
		return fmt.Errorf(
			("plir verifier: %s block %q is unreachable from entry block %q and " +
				"from every dead continuation"),
			fn.Name,
			fn.Blocks[position].ID,
			fn.Blocks[entry].ID,
		)
	}
	return nil
}

// reachCFGBlocks marks every block that the pending blocks reach through
// successors and that is not marked yet. The pending blocks are marked by the
// caller. It returns the emptied worklist.
func reachCFGBlocks(fn Function, blocks map[string]int, reached []bool, pending []int) []int {
	for len(pending) != 0 {
		position := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, succ := range fn.Blocks[position].Succs {
			next := blocks[succ]
			if reached[next] {
				continue
			}
			reached[next] = true
			pending = append(pending, next)
		}
	}
	return pending
}

// blocks and ops are the positions verifyCFGPositions returns; only the IDs
// they know are read.
func verifyProofWiring(
	fn Function,
	blocks map[string]int,
	ops map[string]int,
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
	var dominators dominatorMatrix
	if len(fn.ProofUses) != 0 {
		dominators = computeDominatorMatrix(fn)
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
			at, ok := ops[use.OpID]
			if !ok {
				return nil, fmt.Errorf(
					"plir verifier: %s proof use %q references unknown operation %q",
					fn.Name,
					use.ProofID,
					use.OpID,
				)
			}
			if use.UseKind == "bounds_check" {
				operation := &fn.Ops[at]
				// ForSlice represents its guard and the body load as one operation.
				edgeUse := operation.Kind == OpForSlice && guard.OpID == use.OpID &&
					guard.Block == use.Block && dominators.dominates(operation.Block, use.Block)
				if operation.Block != "" && operation.Block != use.Block && !edgeUse {
					return nil, fmt.Errorf("plir verifier: %s proof use %q is in the wrong block",
						fn.Name, use.ProofID)
				}
				if guardAt, ok := ops[guard.OpID]; ok && fn.Ops[guardAt].Block == use.Block && guardAt > at {
					return nil, fmt.Errorf("plir verifier: %s proof use %q precedes its guard",
						fn.Name, use.ProofID)
				}
			}
		}
		if !dominators.dominates(guard.Block, use.Block) {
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
			if root, inside := summaryParamFieldRootV1(name); inside {
				if rootIndex := indexOfString(
					fn.Summary.ParamNames,
					root,
				); rootIndex >= 0 {
					name = root
					index = rootIndex
				}
			}
		}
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
	for position := range fn.Ops {
		if fn.Ops[position].Kind != OpReturn {
			continue
		}
		op := fn.Ops[position]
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
	// The candidates are the owner, the owner under each value-kind prefix,
	// and, for a path that is not its own owner, the path under each prefix.
	// The path itself is known to be absent here, so it is not looked up
	// again, and no other two candidates can be equal.
	owner := summaryOwnerPath(path)
	out := []Value(nil)
	if owner != "" {
		if value, ok := values[owner]; ok {
			out = append(out, value)
		}
	}
	out = appendSummaryPrefixedValuesV1(out, owner, values)
	if owner != path {
		out = appendSummaryPrefixedValuesV1(out, path, values)
	}
	return out
}

// summaryValuePrefixesV1 lists the value-kind prefixes a summary path is
// looked up under, in lookup order.
var summaryValuePrefixesV1 = [...]string{"view:", "alloc_intent:", "local:", "param:"}

// appendSummaryPrefixedValuesV1 appends the values named prefix+name for each
// summary prefix in order. It writes each prefix right in front of the name
// in one buffer, so no candidate string is built.
func appendSummaryPrefixedValuesV1(out []Value, name string, values map[string]Value) []Value {
	const longest = len("alloc_intent:")
	var buffer [longest + 83]byte
	key := append(buffer[:longest], name...)
	for _, prefix := range summaryValuePrefixesV1 {
		start := longest - len(prefix)
		copy(key[start:longest], prefix)
		if value, ok := values[string(key[start:])]; ok {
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

// summaryParamFieldRootV1 names the parameter a field path stands inside.
//
// A consumed aggregate's owned field is a value of the frame -- the release
// plan binds it, so it has to exist -- but it is not a parameter of its own.
// The parameter is the aggregate the field lives in, and that is the entry
// the summary carries a type and an ownership under. So the field is checked
// against its root instead of being looked for under a name no signature ever
// declared.
func summaryParamFieldRootV1(name string) (string, bool) {
	root, _, inside := strings.Cut(name, ".")
	if !inside || root == "" {
		return "", false
	}
	return root, true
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
	dominators := computeDominatorMatrix(fn)
	rows := make([]DominatorRow, 0, len(dominators.index))
	for _, block := range fn.Blocks {
		blockIndex, ok := dominators.index[block.ID]
		if !ok {
			continue
		}
		doms := make([]string, 0)
		for index, id := range dominators.ids {
			if dominators.contains(blockIndex, index) {
				doms = append(doms, id)
			}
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
	return computeDominatorMatrix(fn).dominates(dominator, block)
}

type dominatorMatrix struct {
	ids   []string
	index map[string]int
	rows  [][]uint64
}

func computeDominatorMatrix(fn Function) dominatorMatrix {
	matrix := dominatorMatrix{index: make(map[string]int, len(fn.Blocks))}
	entry := ""
	for _, block := range fn.Blocks {
		if _, exists := matrix.index[block.ID]; !exists {
			matrix.index[block.ID] = len(matrix.ids)
			matrix.ids = append(matrix.ids, block.ID)
		}
		if block.Entry && entry == "" {
			entry = block.ID
		}
	}
	if entry == "" && len(fn.Blocks) > 0 {
		entry = fn.Blocks[0].ID
	}
	wordCount := (len(matrix.ids) + 63) / 64
	matrix.rows = make([][]uint64, len(matrix.ids))
	for index := range matrix.rows {
		matrix.rows[index] = make([]uint64, wordCount)
		for word := range matrix.rows[index] {
			matrix.rows[index][word] = ^uint64(0)
		}
		if remainder := len(matrix.ids) % 64; remainder != 0 && wordCount != 0 {
			matrix.rows[index][wordCount-1] = uint64(1)<<remainder - 1
		}
	}
	if entryIndex, ok := matrix.index[entry]; ok {
		zeroUint64s(matrix.rows[entryIndex])
		matrix.set(entryIndex, entryIndex)
	}
	next := make([]uint64, wordCount)
	changed := true
	for changed {
		changed = false
		for _, block := range fn.Blocks {
			if block.ID == entry {
				continue
			}
			blockIndex, ok := matrix.index[block.ID]
			if !ok {
				continue
			}
			if len(block.Preds) == 0 {
				zeroUint64s(next)
			} else {
				for word := range next {
					next[word] = ^uint64(0)
				}
				if remainder := len(matrix.ids) % 64; remainder != 0 && wordCount != 0 {
					next[wordCount-1] = uint64(1)<<remainder - 1
				}
			}
			for i, pred := range block.Preds {
				predIndex, ok := matrix.index[pred]
				if !ok {
					continue
				}
				if i == 0 {
					copy(next, matrix.rows[predIndex])
					continue
				}
				for word := range next {
					next[word] &= matrix.rows[predIndex][word]
				}
			}
			if wordCount != 0 {
				next[blockIndex/64] |= uint64(1) << uint(blockIndex%64)
			}
			if !equalUint64Slices(matrix.rows[blockIndex], next) {
				copy(matrix.rows[blockIndex], next)
				changed = true
			}
		}
	}
	return matrix
}

func (matrix dominatorMatrix) set(blockIndex int, dominatorIndex int) {
	if blockIndex < 0 || blockIndex >= len(matrix.rows) ||
		dominatorIndex < 0 || dominatorIndex >= len(matrix.ids) {
		return
	}
	matrix.rows[blockIndex][dominatorIndex/64] |= uint64(1) << uint(dominatorIndex%64)
}

func (matrix dominatorMatrix) contains(blockIndex int, dominatorIndex int) bool {
	if blockIndex < 0 || blockIndex >= len(matrix.rows) ||
		dominatorIndex < 0 || dominatorIndex >= len(matrix.ids) {
		return false
	}
	return matrix.rows[blockIndex][dominatorIndex/64]&
		(uint64(1)<<uint(dominatorIndex%64)) != 0
}

func (matrix dominatorMatrix) dominates(dominator string, block string) bool {
	dominatorIndex, dominatorOK := matrix.index[dominator]
	blockIndex, blockOK := matrix.index[block]
	if !dominatorOK || !blockOK {
		return false
	}
	return matrix.contains(blockIndex, dominatorIndex)
}

func equalUint64Slices(left []uint64, right []uint64) bool {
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

func zeroUint64s(values []uint64) {
	for index := range values {
		values[index] = 0
	}
}

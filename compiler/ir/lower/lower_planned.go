package lower

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"maps"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/loweringevidence"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	corerangeproof "tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/sema/semantics"
)

type ProgramResult struct {
	Program        *ir.IRProgram
	Evidence       LoweringEvidence
	moduleIndex    map[string][]int
	columnarModule map[string]bool
	directBranches bool
	loopPrefixes   bool
	scalarRecords  bool
	dispatchTypes  map[string]map[string]string
}

// DynamicDispatchChanged reports a physical dependency even when the
// function's source did not change.
func (r *ProgramResult) DynamicDispatchChanged(previous *ProgramResult, function string) bool {
	return previous != nil && !maps.Equal(r.dispatchTypes[function], previous.dispatchTypes[function])
}

type LoweringEvidence = loweringevidence.Evidence
type AllocationLoweringEvidence = loweringevidence.Allocation

func checkedLoopCurrentOwnerRefusalShapeV1(checked *semantics.CheckedProgram) bool {
	if checked == nil {
		return false
	}
	for _, fn := range checked.Funcs {
		if semantics.CheckedLoopCurrentOwnerRefusalShapeV1(fn, checked.Types) {
			return true
		}
	}
	return false
}

func refuseLoopCurrentOwnerPhysicalV1(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	programIR *plir.Program,
) error {
	if checkedLoopCurrentOwnerRefusalShapeV1(checked) ||
		plan != nil && (len(plan.LoopCurrentOwnerPhisV1) != 0 ||
			len(plan.LoopCurrentOwnerPhysicalV1) != 0) {
		return fmt.Errorf("lower: loop current owner physical proof is unavailable")
	}
	if programIR != nil {
		for _, fn := range programIR.Funcs {
			if len(fn.LoopCurrentOwnerPhisV1) != 0 {
				return fmt.Errorf("lower: loop current owner physical proof is unavailable")
			}
		}
	}
	return nil
}

func LowerPlannedProgram(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
) (*ProgramResult, error) {
	if opt.PortableTodex &&
		(opt.Target != "" || opt.PhysicalOwnerTokenABI || !opt.CanonicalReleaseLowering) {
		return nil, fmt.Errorf("lower: portable buffer results require a target-neutral release plan")
	}
	if checked == nil {
		return nil, fmt.Errorf("missing checked program")
	}
	if len(checked.Funcs) == 0 {
		return nil, fmt.Errorf("expected at least one function")
	}
	if plan == nil {
		return nil, fmt.Errorf("lower: missing allocation plan")
	}
	if err := allocplan.VerifyPlanned(plan); err != nil {
		return nil, err
	}
	if !opt.CanonicalReleaseLowering {
		if err := refuseLoopCurrentOwnerPhysicalV1(checked, plan, nil); err != nil {
			return nil, err
		}
	}
	if err := refuseNoncanonicalGuardedConsumedParamsV2(checked, opt); err != nil {
		return nil, err
	}
	if opt.CanonicalReleaseLowering &&
		(checkedLoopCurrentOwnerRefusalShapeV1(checked) ||
			len(plan.LoopCurrentOwnerPhisV1) != 0 ||
			len(plan.LoopCurrentOwnerPhysicalV1) != 0) {
		return lowerLoopCurrentOwnerCandidateV1(checked, plan, opt)
	}
	var canonicalRelease *canonicalReleaseProgram
	if opt.CanonicalReleaseLowering {
		programIR, err := plir.FromCheckedProgram(checked)
		if err != nil {
			return nil, err
		}
		if err := plir.VerifyProgram(programIR); err != nil {
			return nil, plir.ReleaseLifecycleUserDiagnosticV1(err)
		}
		if err := allocplan.VerifyReleasePlanForProgram(plan, programIR); err != nil {
			return nil, err
		}
		if err := refuseLoopCurrentOwnerPhysicalV1(checked, plan, programIR); err != nil {
			return nil, err
		}
		if opt.OwnedAllocDropLowering && plan.ReleaseABI != "" {
			return nil, fmt.Errorf(
				"lower: canonical release lowering conflicts with legacy OwnedAllocDropLowering",
			)
		}
		canonicalRelease, err = buildCanonicalReleaseProgramWithOptions(
			checked,
			programIR,
			plan,
			opt.AllowIsolatedLegacyIslandLowering,
		)
		if err != nil {
			return nil, err
		}
	}
	return lowerWithVerifiedPlan(checked, plan, opt, canonicalRelease)
}

// LowerPlannedProgramIncremental reuses IR only for modules whose source and
// dependency contracts were verified unchanged by the caller. The merged
// program and evidence still pass the same whole-program verification.
func LowerPlannedProgramIncremental(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
	previous *ProgramResult,
	changedModules map[string]bool,
) (*ProgramResult, error) {
	return LowerPlannedProgramIncrementalFunctions(
		checked,
		plan,
		opt,
		previous,
		changedModules,
		nil,
	)
}

// LowerPlannedProgramIncrementalFunctions reuses caller-verified immutable IR
// for unchanged functions even when another function in the same module
// changed. A nil function set preserves conservative module-level behavior.
func LowerPlannedProgramIncrementalFunctions(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
	previous *ProgramResult,
	changedModules map[string]bool,
	changedFunctions map[string]bool,
) (*ProgramResult, error) {
	if previous == nil || previous.Program == nil {
		if err := refuseLoopCurrentOwnerPhysicalV1(checked, plan, nil); err != nil {
			return nil, err
		}
		return LowerPlannedProgram(checked, plan, opt)
	}
	if checked == nil {
		return nil, fmt.Errorf("missing checked program")
	}
	if len(checked.Funcs) == 0 {
		return nil, fmt.Errorf("expected at least one function")
	}
	if plan == nil {
		return nil, fmt.Errorf("lower: missing allocation plan")
	}
	if err := allocplan.VerifyPlanned(plan); err != nil {
		return nil, err
	}
	if !opt.CanonicalReleaseLowering {
		if err := refuseLoopCurrentOwnerPhysicalV1(checked, plan, nil); err != nil {
			return nil, err
		}
	}
	if err := refuseNoncanonicalGuardedConsumedParamsV2(checked, opt); err != nil {
		return nil, err
	}
	var canonicalRelease *canonicalReleaseProgram
	if opt.CanonicalReleaseLowering {
		programIR, err := plir.FromCheckedProgram(checked)
		if err != nil {
			return nil, err
		}
		if err := plir.VerifyProgram(programIR); err != nil {
			return nil, plir.ReleaseLifecycleUserDiagnosticV1(err)
		}
		if err := allocplan.VerifyReleasePlanForProgram(plan, programIR); err != nil {
			return nil, err
		}
		if err := refuseLoopCurrentOwnerPhysicalV1(checked, plan, programIR); err != nil {
			return nil, err
		}
		if opt.OwnedAllocDropLowering && plan.ReleaseABI != "" {
			return nil, fmt.Errorf(
				"lower: canonical release lowering conflicts with legacy OwnedAllocDropLowering",
			)
		}
		canonicalRelease, err = buildCanonicalReleaseProgramWithOptions(
			checked,
			programIR,
			plan,
			opt.AllowIsolatedLegacyIslandLowering,
		)
		if err != nil {
			return nil, err
		}
	}
	return lowerWithVerifiedPlanIncremental(
		checked,
		plan,
		opt,
		canonicalRelease,
		previous,
		changedModules,
		changedFunctions,
	)
}

func lowerWithVerifiedPlan(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
	canonicalRelease *canonicalReleaseProgram,
) (*ProgramResult, error) {
	return lowerWithVerifiedPlanIncremental(
		checked,
		plan,
		opt,
		canonicalRelease,
		nil,
		nil,
		nil,
	)
}

func lowerWithVerifiedPlanIncremental(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
	canonicalRelease *canonicalReleaseProgram,
	previous *ProgramResult,
	changedModules map[string]bool,
	changedFunctions map[string]bool,
) (*ProgramResult, error) {
	if err := refuseLoopCurrentOwnerPhysicalV1(checked, plan, nil); err != nil {
		return nil, err
	}
	return lowerWithVerifiedPlanIncrementalCore(
		checked, plan, opt, canonicalRelease, previous,
		changedModules, changedFunctions, nil,
	)
}

// The private candidate path passes a checked row only after canonical
// source/PLIR/Plan replay. It must still produce and verify the complete
// physical function before returning. Public lower entries pass nil above.
func lowerWithVerifiedPlanIncrementalCore(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
	canonicalRelease *canonicalReleaseProgram,
	previous *ProgramResult,
	changedModules map[string]bool,
	changedFunctions map[string]bool,
	candidate *allocplan.LoopCurrentOwnerPhiPlanV1,
) (*ProgramResult, error) {
	if candidate != nil &&
		(previous != nil || !opt.CanonicalReleaseLowering ||
			!opt.PhysicalOwnerTokenABI || opt.Target != "linux-x64" ||
			plan == nil || len(plan.LoopCurrentOwnerPhisV1) != 1 ||
			!reflect.DeepEqual(*candidate, plan.LoopCurrentOwnerPhisV1[0])) {
		return nil, fmt.Errorf("lower: loop current owner candidate lacks exact canonical plan")
	}
	if opt.Target == "linux-x64" && opt.CanonicalReleaseLowering && opt.PhysicalOwnerTokenABI {
		if err := allocplan.BindIslandBorrowedParamSourcesV10(plan, checked); err != nil {
			return nil, err
		}
	}
	allocationsByFunction := allocationPlanByFunction(plan)
	callBoundaryProofs := corerangeproof.CollectCallBoundaryLenProofs(checked)
	helperSummaryProofs := corerangeproof.CollectHelperSummaryProofs(checked)
	helperOffsetProofs := corerangeproof.CollectHelperOffsetProofs(checked)
	rawPointerReturnParams := collectRawPointerIdentityReturnParams(checked)
	summaryOptions := opt
	if opt.AllowIsolatedLegacyIslandLowering {
		summaryOptions.OwnedAllocDropLowering = true
	}
	ownedReturnSummaries := collectOwnedReturnSummaries(checked, summaryOptions)
	ownedThrowSummaries := collectOwnedThrowSummaries(
		checked,
		summaryOptions,
		ownedReturnSummaries,
	)

	prog := ir.IRProgram{
		MainIndex: physicalMainIndexWithoutSurfaceTextDeclarationsV1(checked),
		MainName:  checked.MainName,
	}
	moduleIndex := map[string][]int{}
	columnar := collectColumnarArrays(checked, opt.ColumnarArrayLowering)
	columnarModule := make(map[string]bool, len(columnar))
	for module := range columnar {
		columnarModule[module] = true
	}
	guardedCallers := make(map[string]bool, len(plan.GuardedConsumeSourcesV2))
	for _, row := range plan.GuardedConsumeSourcesV2 {
		guardedCallers[row.Caller] = true
	}
	guardedViewSources := make(map[string]allocplan.GuardedConsumeViewCFGV3,
		len(plan.GuardedConsumeViewCFGV3))
	for _, row := range plan.GuardedConsumeViewCFGV3 {
		key := row.Source.Module + "\x00" + row.Source.Function
		if _, duplicate := guardedViewSources[key]; duplicate {
			return nil, fmt.Errorf("lower: duplicate guarded view function %q", row.Source.Function)
		}
		guardedViewSources[key] = row
	}
	guardedPhysicalBySource := make(map[string]allocplan.GuardedConsumePhysicalV2,
		len(plan.GuardedConsumeSourcesV2))
	guardedViewPhysicalBySource := make(map[string]allocplan.GuardedConsumeViewPhysicalV3,
		len(plan.GuardedConsumeViewCFGV3))
	loopCurrentPhysicalBySource := make(map[string]allocplan.LoopCurrentOwnerPhysicalV1,
		len(plan.LoopCurrentOwnerPhisV1))
	nativeIslandCapability := opt.Target == "linux-x64" &&
		opt.CanonicalReleaseLowering && opt.PhysicalOwnerTokenABI
	recordFunc := func(module string, irFunc ir.IRFunc) {
		// The verified program also admits isolated scoped Island functions.
		// Their local legacy cleanup strategy does not select the pointer ABI.
		irFunc.NativeIslandCapabilityV2 = nativeIslandCapability
		index := len(prog.Funcs)
		prog.Funcs = append(prog.Funcs, irFunc)
		moduleIndex[module] = append(moduleIndex[module], index)
	}
	previousByName := map[string]ir.IRFunc{}
	if previous != nil && previous.Program != nil {
		for _, fn := range previous.Program.Funcs {
			previousByName[fn.Name] = cloneIRFunc(fn)
		}
	}

	wrappers := collectTypedTaskWrappers(checked, "")
	stagedTargets := collectStagedTypedTaskTargets(wrappers)
	callableTargets := collectFunctionTypedParamTargets(checked, "")
	var dispatchTypes map[string]map[string]string
	if opt.DynamicDispatchLowering {
		dispatchTypes = collectDynamicDispatchProofs(checked)
	}
	for _, fn := range checked.Funcs {
		if surfaceTextIntrinsicDeclarationV1(fn) {
			continue
		}
		releaseFn := canonicalRelease.function(fn.Name)
		viewSource, guardedViewFunction := guardedViewSources[fn.Module+"\x00"+fn.Name]
		functionOptions := opt
		functionOptions.ArrayColumns = columnar[fn.Module]
		if canonicalRelease.usesLegacy(fn.Name) {
			functionOptions.CanonicalReleaseLowering = false
			functionOptions.OwnedAllocDropLowering = true
		}
		ownedErrorCatch, ownedErrorCatchSupported :=
			throwingOwnedErrorCatchLoweringV12(fn, checked, ownedThrowSummaries)
		if ownedErrorCatch {
			if !ownedErrorCatchSupported || releaseFn != nil && len(releaseFn.bindings) != 0 {
				return nil, fmt.Errorf(
					"lower: throwing owned error V12 catch requires an isolated scalar frame",
				)
			}
			functionOptions.CanonicalReleaseLowering = false
			functionOptions.OwnedAllocDropLowering = true
			releaseFn = nil
		}
		_, newBoundaryProof := callBoundaryProofs[fn.Name]
		newBoundaryProof = newBoundaryProof || !helperOffsetProofs[fn.Name].Empty()
		// Release proofs have lowering-local instruction anchors. Rebuild
		// release-bearing functions so cached code cannot lose those proofs.
		if previous != nil && previous.directBranches == opt.DirectBranchLowering &&
			previous.loopPrefixes == opt.LoopPrefixSpecialization &&
			previous.scalarRecords == opt.ScalarRecordLowering &&
			!columnarModule[fn.Module] && !previous.columnarModule[fn.Module] &&
			maps.Equal(dispatchTypes[fn.Name], previous.dispatchTypes[fn.Name]) &&
			!newBoundaryProof && !guardedCallers[fn.Name] && !guardedViewFunction &&
			!ownedErrorCatch &&
			(releaseFn == nil || len(releaseFn.bindings) == 0) &&
			(!changedModules[fn.Module] ||
				changedFunctions != nil && !changedFunctions[fn.Name]) {
			cached, ok := previousByName[fn.Name]
			if !ok {
				return nil, fmt.Errorf(
					"lower: verified unchanged module %q is missing cached function %q",
					fn.Module,
					fn.Name,
				)
			}
			// A new lane needs new lowering evidence, even for scoped functions
			// whose canonical schedule delegates local cleanup to the legacy path.
			if cached.NativeIslandCapabilityV2 == nativeIslandCapability &&
				cached.ExplicitMemoryRuntimeV2 == islandExplicitMemoryRuntimeV2(fn) &&
				!hasCallerBoundsProof(cached) {
				if err := VerifyFunc(cached); err != nil {
					return nil, err
				}
				if err := releaseFn.validateIR(cached); err != nil {
					return nil, err
				}
				recordFunc(fn.Module, cached)
				continue
			}
		}
		irFunc, err := lowerCheckedFuncWithOptions(
			fn,
			checked.Types,
			checked.ReleaseDescriptors,
			checked.FuncSigs,
			checked.GlobalsByModule[fn.Module],
			stagedTargets[fn.Name],
			&functionCallTargets{callable: callableTargets[fn.Name], dynamic: dispatchTypes[fn.Name]},
			ownedReturnSummaries,
			ownedThrowSummaries,
			rawPointerReturnParams,
			functionOptions,
			releaseFn,
			allocationsByFunction[fn.Name],
			callBoundaryProofs[fn.Name],
			helperSummaryProofs[fn.Name],
			helperOffsetProofs[fn.Name],
		)
		if err != nil {
			return nil, err
		}
		// The complete function wire is captured below. Record the selected
		// native capability lane before any release or physical-row proof.
		irFunc.NativeIslandCapabilityV2 = nativeIslandCapability
		if ownedErrorCatch {
			if err := validateThrowingOwnedErrorCatchIRV12(
				fn, checked, ownedThrowSummaries, irFunc,
			); err != nil {
				return nil, err
			}
		}
		if err := releaseFn.rebaseGuardedCallTransportsV2(&irFunc); err != nil {
			return nil, err
		}
		if err := VerifyFunc(irFunc); err != nil {
			return nil, err
		}
		if err := releaseFn.validateIR(irFunc); err != nil {
			return nil, err
		}
		if candidate != nil && fn.Name == candidate.Source.FunctionID &&
			fn.Module == candidate.Source.Module {
			if releaseFn == nil || releaseFn.loopCurrentOwnerV1 == nil ||
				!reflect.DeepEqual(*releaseFn.loopCurrentOwnerV1, *candidate) {
				return nil, fmt.Errorf("lower: loop current owner lost its checked release source")
			}
			if err := verifyLoopCurrentOwnerCheckedABIV1(checked, irFunc); err != nil {
				return nil, err
			}
			row, err := releaseFn.loopCurrentOwnerPhysicalRowV1(irFunc)
			if err != nil {
				return nil, err
			}
			if _, duplicate := loopCurrentPhysicalBySource[row.SourcePlanDigest]; duplicate {
				return nil, fmt.Errorf("lower: duplicate loop current owner physical evidence")
			}
			loopCurrentPhysicalBySource[row.SourcePlanDigest] = row
		} else if releaseFn != nil && releaseFn.loopCurrentOwnerV1 != nil {
			return nil, fmt.Errorf("lower: unexpected loop current owner function %q", fn.Name)
		}
		physical, err := guardedConsumePhysicalFromLoweringV2(
			plan, fn.Module, irFunc, releaseFn,
		)
		if err != nil {
			return nil, err
		}
		for _, row := range physical {
			if _, duplicate := guardedPhysicalBySource[row.SourceDigest]; duplicate {
				return nil, fmt.Errorf("lower: duplicate guarded source physical evidence")
			}
			guardedPhysicalBySource[row.SourceDigest] = row
		}
		if guardedViewFunction {
			if releaseFn == nil || releaseFn.guardedViewV3 == nil {
				return nil, fmt.Errorf("lower: missing checked guarded view function %q", fn.Name)
			}
			row, err := releaseFn.guardedConsumedViewPhysicalRowV3(irFunc)
			if err != nil {
				return nil, err
			}
			if row.SourceDigest != viewSource.Digest || row.Module != fn.Module ||
				row.Function != fn.Name ||
				!releaseFn.guardedConsumedViewSourceAccessesV3(irFunc, row) {
				return nil, fmt.Errorf("lower: guarded view lost checked source access in %q", fn.Name)
			}
			candidate := &allocplan.Plan{
				GuardedConsumeViewCFGV3:      []allocplan.GuardedConsumeViewCFGV3{viewSource},
				GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{row},
			}
			if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(candidate,
				&ir.IRProgram{Funcs: []ir.IRFunc{irFunc}}); err != nil {
				return nil, fmt.Errorf("lower: %w", err)
			}
			if _, duplicate := guardedViewPhysicalBySource[row.SourceDigest]; duplicate {
				return nil, fmt.Errorf("lower: duplicate guarded view physical evidence")
			}
			guardedViewPhysicalBySource[row.SourceDigest] = row
		} else if releaseFn != nil && releaseFn.guardedViewV3 != nil {
			return nil, fmt.Errorf("lower: guarded view has no checked source row in %q", fn.Name)
		}
		if nativeIslandCapability && !opt.StackAllocationLowering {
			allocs := allocationsByFunction[fn.Name]
			for _, alloc := range allocs {
				if alloc.PlannedStorage != allocplan.StorageStack {
					continue
				}
				local, ok := lowerLeafStack(irFunc, alloc)
				if releaseFn == nil || len(allocs) != 1 || !ok {
					return nil, ErrLeafStackUnavailable
				}
				irFunc = local
			}
		}
		recordFunc(fn.Module, irFunc)
	}
	for _, wrapper := range wrappers {
		if previous != nil && !changedModules[wrapper.Module] {
			cached, ok := previousByName[wrapper.Name]
			if !ok {
				return nil, fmt.Errorf(
					"lower: verified unchanged module %q is missing cached wrapper %q",
					wrapper.Module, wrapper.Name,
				)
			}
			recordFunc(wrapper.Module, cached)
			continue
		}
		irFunc, err := lowerTypedTaskWrapper(wrapper)
		if err != nil {
			return nil, err
		}
		if err := VerifyFunc(irFunc); err != nil {
			return nil, err
		}
		recordFunc(wrapper.Module, irFunc)
	}
	if err := lowerFutureEntries(prog.Funcs, checked, opt.Target, recordFunc); err != nil {
		return nil, err
	}
	if err := VerifyProgram(&prog); err != nil {
		return nil, err
	}
	evidence, err := loweringEvidenceFromProgram(plan, &prog)
	if err != nil {
		return nil, err
	}
	for _, fn := range prog.Funcs {
		releaseFn := canonicalRelease.function(fn.Name)
		if ids, capture := plan.FlatOptionalCaptureBindingsV4(fn.Name); capture {
			if releaseFn == nil {
				return nil, fmt.Errorf("%w: %s lacks canonical release bindings",
					allocplan.ErrFlatOptionalCaptureV4, fn.Name)
			}
			mapping := allocplan.FlatOptionalCaptureLocalsV4{
				Function: fn.Name, Bindings: ids, Tokens: make([]int, len(ids)),
			}
			for i, id := range ids {
				if id == "" {
					continue
				}
				binding, found := releaseFn.bindings[id]
				token, mapped := releaseFn.tokenLocals[binding.tokenValueID]
				if found && len(binding.leaves) == 1 {
					token, mapped = binding.leaves[0].tokenLocal, true
				}
				if !found || !mapped || token < 0 {
					return nil, fmt.Errorf("%w: %s lacks a mapped capture token",
						allocplan.ErrFlatOptionalCaptureV4, fn.Name)
				}
				mapping.Tokens[i] = token
				if i == 0 {
					mapping.Backing = binding.local
				}
				birth := releaseFn.operations[strings.TrimSuffix(binding.binding.BirthID, ":output:0")]
				if fact := birth.CollectionOptionalMoveOutV4; fact != nil &&
					fact.TakenBindingID == id {
					mapping.Taken = binding.local
				}
			}
			evidence.FlatOptionalCapturesV4 = append(evidence.FlatOptionalCapturesV4, mapping)
		}
		if releaseFn == nil || len(releaseFn.collectionFieldLayoutsV1) == 0 {
			continue
		}
		for id, binding := range releaseFn.bindings {
			if _, field := releaseFn.collectionFieldLayoutsV1[id]; !field {
				continue
			}
			token, ok := releaseFn.tokenLocals[binding.tokenValueID]
			if !ok || binding.local < 0 || binding.slots != 2 {
				return nil, fmt.Errorf("%w: %s lacks mapped cleanup locals",
					allocplan.ErrCollectionFieldCleanupV1, fn.Name)
			}
			evidence.CollectionFieldCleanupsV1 = append(
				evidence.CollectionFieldCleanupsV1, allocplan.CollectionFieldCleanupLocalsV1{
					Function: fn.Name, BindingID: id, TokenValueID: binding.tokenValueID,
					Pointer: binding.local, Length: binding.local + 1, Token: token,
				},
			)
		}
	}
	for _, source := range plan.GuardedConsumeSourcesV2 {
		row, found := guardedPhysicalBySource[source.Digest]
		if !found {
			return nil, fmt.Errorf("lower: missing guarded physical evidence for %s/%s",
				source.Caller, source.CallSource)
		}
		evidence.GuardedConsumePhysicalV2 = append(
			evidence.GuardedConsumePhysicalV2,
			allocplan.CloneGuardedConsumePhysicalV2(row),
		)
	}
	for _, source := range plan.GuardedConsumeViewCFGV3 {
		row, found := guardedViewPhysicalBySource[source.Digest]
		if !found {
			return nil, fmt.Errorf("lower: missing guarded view physical evidence for %s/%s",
				source.Source.Module, source.Source.Function)
		}
		evidence.GuardedConsumeViewPhysicalV3 = append(
			evidence.GuardedConsumeViewPhysicalV3,
			allocplan.CloneGuardedConsumeViewPhysicalV3(row),
		)
	}
	if candidate != nil {
		for _, source := range plan.LoopCurrentOwnerPhisV1 {
			row, found := loopCurrentPhysicalBySource[source.Digest]
			if !found {
				return nil, fmt.Errorf("lower: missing loop current owner physical evidence")
			}
			evidence.LoopCurrentOwnerPhysicalV1 = append(
				evidence.LoopCurrentOwnerPhysicalV1,
				allocplan.CloneLoopCurrentOwnerPhysicalV1(row),
			)
		}
		physicalPlan := allocplan.ClonePlan(plan)
		physicalPlan.LoopCurrentOwnerPhysicalV1 = evidence.LoopCurrentOwnerPhysicalV1
		if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(physicalPlan, &prog); err != nil {
			return nil, fmt.Errorf("lower: %w", err)
		}
	}
	if len(plan.GuardedConsumeViewCFGV3) != 0 {
		candidate := allocplan.ClonePlan(plan)
		candidate.GuardedConsumeViewPhysicalV3 = evidence.GuardedConsumeViewPhysicalV3
		if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(candidate, &prog); err != nil {
			return nil, fmt.Errorf("lower: %w", err)
		}
	}
	return &ProgramResult{
		Program:        &prog,
		Evidence:       evidence,
		moduleIndex:    moduleIndex,
		columnarModule: columnarModule,
		directBranches: opt.DirectBranchLowering,
		loopPrefixes:   opt.LoopPrefixSpecialization,
		scalarRecords:  opt.ScalarRecordLowering,
		dispatchTypes:  dispatchTypes,
	}, nil
}

func guardedConsumePhysicalFromLoweringV2(
	plan *allocplan.Plan,
	module string,
	fn ir.IRFunc,
	releaseFn *canonicalReleaseFunction,
) ([]allocplan.GuardedConsumePhysicalV2, error) {
	var sources []allocplan.GuardedConsumeSourceV2
	for _, source := range plan.GuardedConsumeSourcesV2 {
		if source.Caller == fn.Name {
			if source.CallerModule != module {
				return nil, fmt.Errorf("lower: guarded caller module changed for %q", fn.Name)
			}
			sources = append(sources, source)
		}
	}
	if len(sources) == 0 {
		if releaseFn != nil && len(releaseFn.guardedCallTransports) != 0 {
			return nil, fmt.Errorf("lower: guarded call has no checked source row in %q", fn.Name)
		}
		return nil, nil
	}
	if releaseFn == nil || len(releaseFn.guardedCallTransports) != len(sources) {
		return nil, fmt.Errorf("lower: guarded call and checked source counts differ in %q", fn.Name)
	}
	rows := make([]allocplan.GuardedConsumePhysicalV2, 0, len(sources))
	used := make(map[int]bool, len(sources))
	for _, source := range sources {
		matched := -1
		var witness ir.IRGuardedConsumeTransportV2
		for index, candidate := range releaseFn.guardedCallTransports {
			if index < 0 || index >= len(fn.Instrs) {
				return nil, fmt.Errorf("lower: guarded call index outside %q", fn.Name)
			}
			call := fn.Instrs[index]
			if call.Kind != ir.IRCall || call.Name != source.CallTarget ||
				frontend.FormatPos(call.Pos) != source.CallSource ||
				candidate.ParamIndex != source.ParamIndex {
				continue
			}
			if matched >= 0 || used[index] {
				return nil, fmt.Errorf("lower: ambiguous guarded call source in %q", fn.Name)
			}
			matched, witness = index, candidate
		}
		if matched < 0 || witness.SourceRootName != source.SourceRootName ||
			witness.SourceRootType != source.SourceRootType ||
			witness.RootDescriptor != source.RootDescriptor ||
			witness.SourceRootLocal < 0 || witness.RootSlots <= 0 ||
			witness.SourceRootLocal+witness.RootSlots > len(fn.LocalScalarKinds) ||
			!ir.VerifyGuardedConsumeTransportV2(fn, matched, witness) {
			return nil, fmt.Errorf("lower: guarded call has no checked physical root in %q", fn.Name)
		}
		used[matched] = true
		call := fn.Instrs[matched]
		tokenKinds := make([]ir.IRScalarKindV1, len(witness.Tokens))
		for index, token := range witness.Tokens {
			if token.Zero {
				continue
			}
			if token.SourceLocal < 0 || token.SourceLocal >= len(fn.LocalScalarKinds) {
				return nil, fmt.Errorf("lower: guarded token source outside physical layout in %q", fn.Name)
			}
			tokenKinds[index] = fn.LocalScalarKinds[token.SourceLocal]
		}
		var hiddenKinds [2]ir.IRScalarKindV1
		if call.RequiresMemDomain {
			if call.MemoryDomainLocal < 0 || call.AllocatorAuthorityLocal < 0 ||
				call.MemoryDomainLocal >= len(fn.LocalScalarKinds) ||
				call.AllocatorAuthorityLocal >= len(fn.LocalScalarKinds) {
				return nil, fmt.Errorf(
					"lower: guarded hidden Memory lane outside physical layout in %q",
					fn.Name,
				)
			}
			hiddenKinds = [2]ir.IRScalarKindV1{
				fn.LocalScalarKinds[call.MemoryDomainLocal],
				fn.LocalScalarKinds[call.AllocatorAuthorityLocal],
			}
		}
		row, err := allocplan.FinalizeGuardedConsumePhysicalV2(
			allocplan.GuardedConsumePhysicalV2{
				Schema:       allocplan.GuardedConsumePhysicalSchemaV2,
				SourceDigest: source.Digest,
				CallerModule: module, Caller: fn.Name,
				CallSource: source.CallSource,
				CallTarget: source.CallTarget,
				ParamIndex: source.ParamIndex,
				Transport:  witness,
				RootScalarKinds: append([]ir.IRScalarKindV1(nil),
					fn.LocalScalarKinds[witness.SourceRootLocal:witness.SourceRootLocal+witness.RootSlots]...),
				TokenSourceScalarKinds:  tokenKinds,
				SourceValueBaseLocal:    fn.SourceValueBaseLocal,
				CallABIDigest:           call.CallABIDigest,
				LogicalCallABIDigest:    call.LogicalCallABIDigest,
				RequiresMemDomain:       call.RequiresMemDomain,
				MemoryDomainLocal:       call.MemoryDomainLocal,
				AllocatorAuthorityLocal: call.AllocatorAuthorityLocal,
				HiddenScalarKinds:       hiddenKinds,
			},
		)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (r *ProgramResult) ModuleFuncs(module string) ([]ir.IRFunc, error) {
	view, err := r.ModuleFuncsReadOnly(module)
	if err != nil {
		return nil, err
	}
	out := make([]ir.IRFunc, 0, len(view))
	for _, fn := range view {
		out = append(out, cloneIRFunc(fn))
	}
	return out, nil
}

// ModuleFuncsReadOnly returns a shallow module view for compiler phases that
// only inspect IR. Callers must not mutate the returned functions or their
// nested slices. Use ModuleFuncs when a defensive copy is required.
func (r *ProgramResult) ModuleFuncsReadOnly(module string) ([]ir.IRFunc, error) {
	if r == nil || r.Program == nil {
		return nil, fmt.Errorf("lower: nil program result")
	}
	indexes, ok := r.moduleIndex[module]
	if !ok {
		return nil, nil
	}
	out := make([]ir.IRFunc, 0, len(indexes))
	for _, index := range indexes {
		if index < 0 || index >= len(r.Program.Funcs) {
			return nil, fmt.Errorf(
				"lower: invalid module index %d for module %q",
				index,
				module,
			)
		}
		out = append(out, r.Program.Funcs[index])
	}
	return out, nil
}

func (r *ProgramResult) ModuleLoweringDigest(module string) (string, error) {
	digests, err := r.ModuleLoweringDigests([]string{module})
	if err != nil {
		return "", err
	}
	return digests[module], nil
}

// ModuleLoweringDigests derives the canonical per-module identities with one
// evidence index. Duplicate module inputs coalesce to one result.
func (r *ProgramResult) ModuleLoweringDigests(modules []string) (map[string]string, error) {
	if r == nil || r.Program == nil {
		return nil, fmt.Errorf("lower: nil program result")
	}
	evidenceByFunction := make(map[string][]AllocationLoweringEvidence)
	for _, row := range r.Evidence.Allocations {
		evidenceByFunction[row.Function] = append(evidenceByFunction[row.Function], row)
	}
	guardedPhysicalByModule := make(map[string][]allocplan.GuardedConsumePhysicalV2)
	for _, row := range r.Evidence.GuardedConsumePhysicalV2 {
		guardedPhysicalByModule[row.CallerModule] = append(
			guardedPhysicalByModule[row.CallerModule],
			allocplan.CloneGuardedConsumePhysicalV2(row),
		)
	}
	guardedViewPhysicalByModule := make(map[string][]allocplan.GuardedConsumeViewPhysicalV3)
	for _, row := range r.Evidence.GuardedConsumeViewPhysicalV3 {
		guardedViewPhysicalByModule[row.Module] = append(
			guardedViewPhysicalByModule[row.Module],
			allocplan.CloneGuardedConsumeViewPhysicalV3(row),
		)
	}
	loopCurrentPhysicalByModule := make(map[string][]allocplan.LoopCurrentOwnerPhysicalV1)
	for _, row := range r.Evidence.LoopCurrentOwnerPhysicalV1 {
		loopCurrentPhysicalByModule[row.Module] = append(
			loopCurrentPhysicalByModule[row.Module],
			allocplan.CloneLoopCurrentOwnerPhysicalV1(row),
		)
	}
	digests := make(map[string]string, len(modules))
	for _, module := range modules {
		if _, ok := digests[module]; ok {
			continue
		}
		indexes := r.moduleIndex[module]
		funcs := make([]ir.IRFunc, 0, len(indexes))
		for _, index := range indexes {
			if index < 0 || index >= len(r.Program.Funcs) {
				return nil, fmt.Errorf(
					"lower: invalid module index %d for module %q",
					index,
					module,
				)
			}
			// JSON encoding is read-only. A shallow function value preserves the
			// exact digest bytes without allocating a second full IR closure.
			funcs = append(funcs, r.Program.Funcs[index])
		}
		evidence := make([]AllocationLoweringEvidence, 0)
		for _, fn := range funcs {
			evidence = append(evidence, evidenceByFunction[fn.Name]...)
		}
		sortLoweringEvidence(evidence)
		payload := moduleLoweringDigestPayload{
			Schema:                       "tetra.lowering.module.v1",
			Module:                       module,
			Funcs:                        funcs,
			Evidence:                     evidence,
			GuardedConsumePhysicalV2:     guardedPhysicalByModule[module],
			GuardedConsumeViewPhysicalV3: guardedViewPhysicalByModule[module],
			LoopCurrentOwnerPhysicalV1:   loopCurrentPhysicalByModule[module],
		}
		sum, err := moduleLoweringPayloadSHA256(payload)
		if err != nil {
			return nil, err
		}
		digests[module] = "lowering:sha256:" + hex.EncodeToString(sum[:])
	}
	return digests, nil
}

type moduleLoweringDigestPayload struct {
	Schema   string                       `json:"schema"`
	Module   string                       `json:"module"`
	Funcs    []ir.IRFunc                  `json:"funcs"`
	Evidence []AllocationLoweringEvidence `json:"evidence"`
	// line-length: ignore-next-line
	GuardedConsumePhysicalV2 []allocplan.GuardedConsumePhysicalV2 `json:"guarded_consume_physical_v2,omitempty"`
	// line-length: ignore-next-line
	GuardedConsumeViewPhysicalV3 []allocplan.GuardedConsumeViewPhysicalV3 `json:"guarded_consume_view_physical_v3,omitempty"`
	// line-length: ignore-next-line
	LoopCurrentOwnerPhysicalV1 []allocplan.LoopCurrentOwnerPhysicalV1 `json:"loop_current_owner_physical_v1,omitempty"`
}

func moduleLoweringPayloadSHA256(
	payload moduleLoweringDigestPayload,
) ([32]byte, error) {
	encoder := newJSONDigestEncoder()
	if err := encoder.writePart(`{"schema":`); err != nil {
		return [32]byte{}, err
	}
	if err := encoder.writeValue(payload.Schema); err != nil {
		return [32]byte{}, err
	}
	if err := encoder.writePart(`,"module":`); err != nil {
		return [32]byte{}, err
	}
	if err := encoder.writeValue(payload.Module); err != nil {
		return [32]byte{}, err
	}
	if err := encoder.writePart(`,"funcs":`); err != nil {
		return [32]byte{}, err
	}
	if err := writeIRFuncDigestArray(encoder, payload.Funcs); err != nil {
		return [32]byte{}, err
	}
	if err := encoder.writePart(`,"evidence":`); err != nil {
		return [32]byte{}, err
	}
	if err := writeJSONDigestArray(encoder, payload.Evidence); err != nil {
		return [32]byte{}, err
	}
	if len(payload.GuardedConsumePhysicalV2) != 0 {
		if err := encoder.writePart(`,"guarded_consume_physical_v2":`); err != nil {
			return [32]byte{}, err
		}
		if err := writeJSONDigestArray(encoder, payload.GuardedConsumePhysicalV2); err != nil {
			return [32]byte{}, err
		}
	}
	if len(payload.GuardedConsumeViewPhysicalV3) != 0 {
		if err := encoder.writePart(`,"guarded_consume_view_physical_v3":`); err != nil {
			return [32]byte{}, err
		}
		if err := writeJSONDigestArray(encoder, payload.GuardedConsumeViewPhysicalV3); err != nil {
			return [32]byte{}, err
		}
	}
	if len(payload.LoopCurrentOwnerPhysicalV1) != 0 {
		if err := encoder.writePart(`,"loop_current_owner_physical_v1":`); err != nil {
			return [32]byte{}, err
		}
		if err := writeJSONDigestArray(encoder, payload.LoopCurrentOwnerPhysicalV1); err != nil {
			return [32]byte{}, err
		}
	}
	if err := encoder.writePart(`}`); err != nil {
		return [32]byte{}, err
	}
	var sum [32]byte
	copy(sum[:], encoder.digest.Sum(nil))
	return sum, nil
}

type jsonDigestEncoder struct {
	digest  hash.Hash
	writer  *jsonDigestWriter
	encoder *json.Encoder
	// instrs holds instruction text on its way to the digest.
	instrs []byte
}

type jsonDigestWriter struct {
	digest  hash.Hash
	tail    byte
	hasTail bool
}

func newJSONDigestEncoder() *jsonDigestEncoder {
	digest := sha256.New()
	writer := &jsonDigestWriter{digest: digest}
	return &jsonDigestEncoder{
		digest:  digest,
		writer:  writer,
		encoder: json.NewEncoder(writer),
	}
}

func (writer *jsonDigestWriter) Write(raw []byte) (int, error) {
	length := len(raw)
	if length == 0 {
		return 0, nil
	}
	if writer.hasTail {
		previous := [1]byte{writer.tail}
		if _, err := writer.digest.Write(previous[:]); err != nil {
			return 0, err
		}
	}
	if length > 1 {
		if _, err := writer.digest.Write(raw[:length-1]); err != nil {
			return 0, err
		}
	}
	writer.tail = raw[length-1]
	writer.hasTail = true
	return length, nil
}

func (encoder *jsonDigestEncoder) writeValue(value any) error {
	encoder.writer.hasTail = false
	if err := encoder.encoder.Encode(value); err != nil {
		return err
	}
	if !encoder.writer.hasTail || encoder.writer.tail != '\n' {
		return fmt.Errorf("lower: JSON encoder omitted terminal newline")
	}
	encoder.writer.hasTail = false
	return nil
}

func (encoder *jsonDigestEncoder) writePart(raw string) error {
	if encoder.writer.hasTail {
		return fmt.Errorf("lower: JSON digest writer has an unconsumed tail")
	}
	_, err := encoder.digest.Write([]byte(raw))
	return err
}

func writeJSONDigestArray[T any](encoder *jsonDigestEncoder, values []T) error {
	if values == nil {
		return encoder.writePart("null")
	}
	if err := encoder.writePart("["); err != nil {
		return err
	}
	for index := range values {
		if index != 0 {
			if err := encoder.writePart(","); err != nil {
				return err
			}
		}
		if err := encoder.writeValue(&values[index]); err != nil {
			return err
		}
	}
	return encoder.writePart("]")
}

// irInstrDigestChunkBytes is how much instruction text is gathered before it
// goes to the digest.
const irInstrDigestChunkBytes = 32 << 10

// writeIRInstrDigestArray writes the bytes writeJSONDigestArray writes for
// the same instructions. Each instruction's fields are written by name
// instead of being found by reflection.
func writeIRInstrDigestArray(encoder *jsonDigestEncoder, instrs []ir.IRInstr) error {
	if instrs == nil {
		return encoder.writePart("null")
	}
	if encoder.writer.hasTail {
		return fmt.Errorf("lower: JSON digest writer has an unconsumed tail")
	}
	text := append(encoder.instrs[:0], '[')
	for index := range instrs {
		if index != 0 {
			text = append(text, ',')
		}
		var err error
		text, err = ir.AppendInstrJSONV1(text, &instrs[index])
		if err != nil {
			return err
		}
		if len(text) >= irInstrDigestChunkBytes {
			if _, err := encoder.digest.Write(text); err != nil {
				return err
			}
			text = text[:0]
		}
	}
	text = append(text, ']')
	encoder.instrs = text[:0]
	_, err := encoder.digest.Write(text)
	return err
}

func writeIRFuncDigestArray(encoder *jsonDigestEncoder, funcs []ir.IRFunc) error {
	if funcs == nil {
		return encoder.writePart("null")
	}
	if err := encoder.writePart("["); err != nil {
		return err
	}
	for index, fn := range funcs {
		if index != 0 {
			if err := encoder.writePart(","); err != nil {
				return err
			}
		}
		if err := writeIRFuncDigest(encoder, fn); err != nil {
			return err
		}
	}
	return encoder.writePart("]")
}

func writeIRFuncDigest(encoder *jsonDigestEncoder, fn ir.IRFunc) error {
	fields := []struct {
		name  string
		value any
	}{
		{"Name", fn.Name},
		{"ExportName", fn.ExportName},
		{"ParamSlots", fn.ParamSlots},
		{"LocalSlots", fn.LocalSlots},
		{"ReturnSlots", fn.ReturnSlots},
		{"ContractDigest", fn.ContractDigest},
		{"RequiresContractDigest", fn.RequiresContractDigest},
		{"CallABIDigest", fn.CallABIDigest},
		{"RequiresCallABIDigest", fn.RequiresCallABIDigest},
		{"LogicalCallABIDigest", fn.LogicalCallABIDigest},
		{"RequiresMemDomain", fn.RequiresMemDomain},
		{"MemoryDomainLocal", fn.MemoryDomainLocal},
		{"AllocatorAuthorityLocal", fn.AllocatorAuthorityLocal},
	}
	if fn.RequiresPrivacyContext || fn.PrivacyContextBaseLocal != 0 ||
		fn.PrivacyContextDigest != "" {
		fields = append(fields,
			struct {
				name  string
				value any
			}{"RequiresPrivacyContext", fn.RequiresPrivacyContext},
			struct {
				name  string
				value any
			}{"PrivacyContextBaseLocal", fn.PrivacyContextBaseLocal},
			struct {
				name  string
				value any
			}{"PrivacyContextDigest", fn.PrivacyContextDigest},
		)
	}
	fields = append(fields, []struct {
		name  string
		value any
	}{
		{"SourceValueBaseLocal", fn.SourceValueBaseLocal},
		{"ParamScalarKinds", fn.ParamScalarKinds},
		{"LocalScalarKinds", fn.LocalScalarKinds},
		{"ReturnScalarKinds", fn.ReturnScalarKinds},
		{"OwnedParams", fn.OwnedParams},
		{"Policy", fn.Policy},
	}...)
	if err := encoder.writePart("{"); err != nil {
		return err
	}
	for index, field := range fields {
		prefix := `"` + field.name + `":`
		if index != 0 {
			prefix = "," + prefix
		}
		if err := encoder.writePart(prefix); err != nil {
			return err
		}
		if err := encoder.writeValue(field.value); err != nil {
			return err
		}
	}
	if err := encoder.writePart(`,"Instrs":`); err != nil {
		return err
	}
	if err := writeIRInstrDigestArray(encoder, fn.Instrs); err != nil {
		return err
	}
	if err := encoder.writePart(`,"NativeIslandCapabilityV2":`); err != nil {
		return err
	}
	if err := encoder.writeValue(fn.NativeIslandCapabilityV2); err != nil {
		return err
	}
	if err := writeIslandExplicitMemoryRuntimeV2DigestV2(encoder, fn); err != nil {
		return err
	}
	return encoder.writePart("}")
}

func loweringEvidenceFromProgram(
	plan *allocplan.Plan,
	prog *ir.IRProgram,
) (LoweringEvidence, error) {
	rowsByKey := map[string]AllocationLoweringEvidence{}
	planByFunction := allocationPlanByFunction(plan)
	for _, fn := range prog.Funcs {
		allocations := planByFunction[fn.Name]
		if len(allocations) == 0 {
			continue
		}
		for index, instr := range fn.Instrs {
			actual, ok := actualStorageForAllocationInstr(instr)
			if !ok || instr.Name == "" {
				continue
			}
			alloc, ok := allocations[instr.Name]
			if !ok {
				continue
			}
			row := loweringEvidenceRow(fn.Name, alloc, actual, index, index)
			key := loweringEvidenceKey(fn.Name, alloc.ID)
			if previous, exists := rowsByKey[key]; exists {
				return LoweringEvidence{}, fmt.Errorf(
					"lower: allocation %s/%s emitted multiple evidence rows: %q and %q",
					fn.Name,
					alloc.ID,
					previous.ArtifactID,
					row.ArtifactID,
				)
			}
			rowsByKey[key] = row
		}
	}

	rows := make([]AllocationLoweringEvidence, 0)
	for _, fn := range plan.Functions {
		for _, alloc := range fn.Allocations {
			key := loweringEvidenceKey(fn.Name, alloc.ID)
			if row, ok := rowsByKey[key]; ok {
				rows = append(rows, row)
				continue
			}
			actual := allocplan.StorageUnknownConservative
			first := -1
			last := -1
			if plannedStorageForEvidence(alloc) == allocplan.StorageEliminated {
				actual = allocplan.StorageEliminated
			}
			rows = append(
				rows,
				loweringEvidenceRow(fn.Name, alloc, actual, first, last),
			)
		}
	}
	sortLoweringEvidence(rows)
	return LoweringEvidence{Allocations: rows}, nil
}

func loweringEvidenceRow(
	function string,
	alloc allocplan.Allocation,
	actual allocplan.StorageClass,
	first int,
	last int,
) AllocationLoweringEvidence {
	planned := plannedStorageForEvidence(alloc)
	artifactID := fmt.Sprintf("ir:%s:%d:%d:%s", function, first, last, alloc.ID)
	if actual == allocplan.StorageEliminated {
		artifactID = fmt.Sprintf("ir:%s:eliminated:%s", function, alloc.ID)
	}
	decisionCode := "lowering:emitted:" + string(actual)
	reason := "emitted branch matched planned storage"
	if actual != planned {
		decisionCode = fmt.Sprintf("lowering:fallback:%s->%s", planned, actual)
		reason = "emitted branch differed from planned storage"
		if actual == allocplan.StorageUnknownConservative {
			reason = "allocation branch did not emit a lowered artifact"
		}
	}
	if alloc.DecisionCode != "" {
		decisionCode = alloc.DecisionCode + "|" + decisionCode
	}
	return AllocationLoweringEvidence{
		Function:         function,
		AllocationID:     alloc.ID,
		ValueID:          alloc.ValueID,
		PlannedStorage:   planned,
		ActualStorage:    actual,
		ArtifactID:       artifactID,
		DecisionCode:     decisionCode,
		Reason:           reason,
		SourceFactIDs:    append([]string(nil), alloc.SourceFactIDs...),
		ProofIDs:         append([]string(nil), alloc.ProofIDs...),
		PlanDigest:       alloc.PlanDigest,
		FirstInstruction: first,
		LastInstruction:  last,
	}
}

func actualStorageForAllocationInstr(instr ir.IRInstr) (allocplan.StorageClass, bool) {
	switch instr.Kind {
	case ir.IRAllocBytes, ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRCollectionMakeV1:
		return allocplan.StorageHeap, true
	case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
		if instr.Local < 0 && instr.ArgSlots == 0 && instr.Imm == 0 {
			return allocplan.StorageEliminated, true
		}
		return allocplan.StorageStack, true
	case ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16, ir.IRRegionMakeSliceI32:
		return allocplan.StorageFunctionTempRegion, true
	case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
		return allocplan.StorageExplicitIsland, true
	default:
		return "", false
	}
}

func plannedStorageForEvidence(alloc allocplan.Allocation) allocplan.StorageClass {
	if alloc.PlannedStorage != "" {
		return alloc.PlannedStorage
	}
	if alloc.Storage != "" {
		return alloc.Storage
	}
	return allocplan.StorageUnknownConservative
}

func loweringEvidenceKey(function, allocationID string) string {
	return function + "\x00" + allocationID
}

func sortLoweringEvidence(rows []AllocationLoweringEvidence) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Function != rows[j].Function {
			return rows[i].Function < rows[j].Function
		}
		if rows[i].AllocationID != rows[j].AllocationID {
			return rows[i].AllocationID < rows[j].AllocationID
		}
		return rows[i].ArtifactID < rows[j].ArtifactID
	})
}

func cloneIRFunc(fn ir.IRFunc) ir.IRFunc {
	fn.OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
	for i := range fn.OwnedParams {
		fn.OwnedParams[i].Guards = append(
			[]ir.IRIslandResultGuardV2(nil), fn.OwnedParams[i].Guards...,
		)
	}
	fn.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
	for i := range fn.Instrs {
		fn.Instrs[i].SurfaceTextIntrinsicV1 = ir.CloneSurfaceTextIntrinsicV1(
			fn.Instrs[i].SurfaceTextIntrinsicV1,
		)
		fn.Instrs[i].IslandResultPlansV2 = ir.CloneIslandResultPlansV2(fn.Instrs[i].IslandResultPlansV2)
		fn.Instrs[i].GuardedConsumeTransportV2.Tokens = append(
			[]ir.IRGuardedConsumeTokenV2(nil), fn.Instrs[i].GuardedConsumeTransportV2.Tokens...,
		)
		fn.Instrs[i].Str = append([]byte(nil), fn.Instrs[i].Str...)
		fn.Instrs[i].CollectionSlotOffsets = append(
			[]uint32(nil),
			fn.Instrs[i].CollectionSlotOffsets...,
		)
		fn.Instrs[i].CollectionValueOffsets = append(
			[]uint32(nil),
			fn.Instrs[i].CollectionValueOffsets...,
		)
		fn.Instrs[i].CollectionTokenOffsets = append(
			[]uint32(nil),
			fn.Instrs[i].CollectionTokenOffsets...,
		)
		fn.Instrs[i].CollectionLiveOffsets = append(
			[]uint32(nil),
			fn.Instrs[i].CollectionLiveOffsets...,
		)
		fn.Instrs[i].CollectionValueLocals = append(
			[]int(nil),
			fn.Instrs[i].CollectionValueLocals...,
		)
		fn.Instrs[i].CollectionTokenLocals = append(
			[]int(nil),
			fn.Instrs[i].CollectionTokenLocals...,
		)
	}
	return fn
}

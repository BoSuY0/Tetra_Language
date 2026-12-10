package driver

import (
	"fmt"
	"reflect"
	"runtime"
	"sync"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/driver/buildplan"
	"tetra_language/compiler/driver/cache"
	"tetra_language/compiler/driver/deps"
	"tetra_language/compiler/driver/version"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/memoryfacts/fromoptimizer"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/validation"
	optimizer "tetra_language/compiler/opt/passes"
	"tetra_language/compiler/sema/semantics"
	ctarget "tetra_language/compiler/target"
)

// freshLoopCurrentOwnerFacadeV1 selects only the exact checked source whose
// logical row can be replayed. Lowering and State still prove the physical row.
func freshLoopCurrentOwnerFacadeV1(
	checked *semantics.CheckedProgram,
	state *memorypipeline.State,
	target string,
	opt BuildOptions,
	prepared *lower.ProgramResult,
	previousCache *validation.AllocationSummaryCache,
	changedFunctions map[string]bool,
) (bool, error) {
	if !checkedLoopCurrentOwnerFacadeShapeV1(checked) {
		return false, nil
	}
	var selected *semantics.CheckedFunc
	var candidate semantics.LoopCurrentOwnerCandidateV1
	for index := range checked.Funcs {
		fn := &checked.Funcs[index]
		if !semantics.CheckedLoopCurrentOwnerRefusalShapeV1(*fn, checked.Types) {
			continue
		}
		shape, ok := semantics.CheckedLoopCurrentOwnerCandidateV1(*fn, checked.Types)
		if selected != nil || !ok {
			return false, fmt.Errorf(
				"compiler: loop current owner physical proof is unavailable: checked source is not unique " +
					"and canonical",
			)
		}
		selected, candidate = fn, shape
	}
	if selected == nil || state == nil || state.Plan == nil || state.PLIR == nil ||
		state.Phase != memorypipeline.PhasePlanned ||
		target != "linux-x64" || state.Target != target ||
		opt.Emit != EmitExe || opt.InterfaceOnly ||
		opt.MemoryRuntimePolicy != MemoryRuntimeV2 || !opt.MemoryRuntimeV2 ||
		opt.OwnedAllocDropLowering ||
		len(opt.LinkObjectPaths) != 0 || opt.RuntimeObjectPath != "" ||
		opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" ||
		prepared != nil || previousCache != nil || changedFunctions != nil ||
		len(state.Plan.LoopCurrentOwnerPhisV1) != 1 ||
		len(state.Plan.LoopCurrentOwnerPhysicalV1) != 0 {
		return false, fmt.Errorf(
			"compiler: loop current owner physical proof is unavailable: expected a fresh explicit Linux " +
				"x64 MemoryRuntimeV2 State",
		)
	}
	row := state.Plan.LoopCurrentOwnerPhisV1[0].Source
	if row.FunctionID != selected.Name || row.Module != selected.Module ||
		row.RootName != candidate.RootName || row.RootType != candidate.RootType ||
		row.HeldOrdinal != candidate.HeldOrdinal {
		return false, fmt.Errorf(
			"compiler: loop current owner physical proof is unavailable: checked source and Plan differ",
		)
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhiForPLIRV1(state.Plan, state.PLIR); err != nil {
		return false, fmt.Errorf(
			"compiler: loop current owner physical proof is unavailable: Plan replay: %w",
			err,
		)
	}
	return true, nil
}

func optimizeFreshLoopCurrentOwnerForBuildV1(
	state *memorypipeline.State,
	result *lower.ProgramResult,
	opt BuildOptions,
) error {
	if state == nil || result == nil || result.Program == nil {
		return fmt.Errorf("compiler: missing fresh loop current owner optimization input")
	}
	ticket, err := state.LoopCurrentOwnerOptimizerTicketV1()
	if err != nil {
		return err
	}
	if ticket == nil {
		return fmt.Errorf("compiler: missing loop current owner optimizer ticket")
	}
	if !opt.ReleaseOptimize {
		return state.SkipOptimizationWithLoopCurrentOwnerTicketV1(ticket, result.Program)
	}
	snapshot, err := state.Snapshot()
	if err != nil {
		return err
	}
	report, err := optimizer.NewManager().RunWithOptions(
		result.Program,
		optimizer.Options{MemoryFacts: snapshot, OmitDumps: true, LoopCurrentOwnerV1: ticket},
		optimizer.RegisteredPasses()...,
	)
	if err != nil {
		return err
	}
	delta, err := fromoptimizer.Delta(report)
	if err != nil {
		return err
	}
	return state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(ticket, result.Program, delta)
}

func lowerMemoryStateForBuildWithSummaryCache(
	checked *semantics.CheckedProgram,
	state *memorypipeline.State,
	target string,
	opt BuildOptions,
	prepared *lower.ProgramResult,
	previousCache *validation.AllocationSummaryCache,
	changedFunctions map[string]bool,
) (*lower.ProgramResult, *validation.AllocationSummaryCache, error) {
	if state == nil {
		return nil, nil, fmt.Errorf("compiler: missing memory pipeline state")
	}
	if checked == nil {
		return nil, nil, fmt.Errorf("compiler: missing checked program")
	}
	loopCurrent, err := freshLoopCurrentOwnerFacadeV1(
		checked, state, target, opt, prepared, previousCache, changedFunctions,
	)
	if err != nil {
		return nil, nil, err
	}
	if !loopCurrent {
		if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err != nil {
			return nil, nil, fmt.Errorf("compiler: %w", err)
		}
	}
	result := prepared
	if result == nil {
		lowerOptions := lowerOptionsForBuild(target, opt)
		if loopCurrent {
			lowerOptions.AllowIsolatedLegacyIslandLowering = false
		}
		result, err = lower.LowerPlannedProgram(
			checked,
			state.Plan,
			lowerOptions,
		)
		if err != nil {
			return nil, nil, err
		}
	}
	if loopCurrent {
		if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
			return nil, nil, err
		}
		if err := optimizeFreshLoopCurrentOwnerForBuildV1(state, result, opt); err != nil {
			return nil, nil, err
		}
		capability, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program)
		if err != nil {
			return nil, nil, err
		}
		if capability == nil {
			return nil, nil, fmt.Errorf("compiler: loop current owner final capability is missing")
		}
		if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
			capability, state.Plan, result.Program, result.Program,
		); err != nil {
			return nil, nil, err
		}
		if err := validation.ValidateBoundsForBuild(result.Program, state.PLIR, false, nil); err != nil {
			return nil, nil, err
		}
		cache := validation.BuildAllocationSummaryCache(result.Program, nil, nil)
		return result, cache, nil
	}
	if state.Phase != memorypipeline.PhaseLowered &&
		state.Phase != memorypipeline.PhaseOptimized {
		if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
			return nil, nil, err
		}
	}
	if err := optimizeMemoryStateForBuild(state, result, opt); err != nil {
		return nil, nil, err
	}
	if err := state.CheckCollectionFieldCleanupPlanV1(); err != nil {
		return nil, nil, err
	}
	if err := state.CheckFlatOptionalCapturePlanV4(); err != nil {
		return nil, nil, err
	}
	cache := validation.BuildAllocationSummaryCache(result.Program, previousCache, changedFunctions)
	if err := validation.ValidateAllocationLoweringWithSummaryCache(state.Plan, result.Program, cache); err != nil {
		return nil, nil, err
	}
	bind := false
	if opt.Optimization.Effective(opt.ReleaseOptimize).ReleasePasses() {
		switch target {
		case "linux-x64", "macos-x64", "windows-x64", "linux-x32",
			"linux-arm64", "macos-arm64", "aarch64-freestanding", "wasm32-web", "wasm32-wasi":
			bind = true
		}
	}
	var protected map[string]bool
	if bind && len(state.Plan.GuardedConsumeViewCFGV3) != 0 {
		// The memory optimizer retains an exact copy of these functions.
		// Verify their existing checks without adding optimization metadata.
		protected = make(map[string]bool, len(state.Plan.GuardedConsumeViewCFGV3))
		for _, row := range state.Plan.GuardedConsumeViewCFGV3 {
			protected[row.Source.Function] = true
		}
	}
	if err := validation.ValidateBoundsForBuild(
		result.Program, state.PLIR, bind, protected,
	); err != nil {
		return nil, nil, err
	}
	if bind {
		bindNativeNoAlias(checked, state.PLIR, result.Program, protected)
	}
	return result, cache, nil
}

func optimizeMemoryStateForBuild(
	state *memorypipeline.State,
	result *lower.ProgramResult,
	opt BuildOptions,
) error {
	if state == nil {
		return fmt.Errorf("compiler: missing memory pipeline state")
	}
	if result == nil || result.Program == nil {
		return fmt.Errorf("compiler: missing lowering result")
	}
	if state.Phase == memorypipeline.PhaseOptimized {
		if state.Plan != nil && len(state.Plan.GuardedConsumeViewCFGV3) != 0 {
			return state.VerifyOptimizedGuardedConsumeViewProgramV3(result.Program)
		}
		// A private V3 seal must not disappear through a changed public Plan.
		_, err := state.GuardedConsumeViewOptimizerTicketV3()
		return err
	}
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil {
		return err
	}
	// Optimized debug builds keep source frame slots and call boundaries.
	// The executable SSA applies its debug-safe transformations later.
	if !opt.ReleaseOptimize || opt.DebugInfo {
		if ticket != nil {
			return state.SkipOptimizationWithGuardedConsumeViewTicketV3(ticket, result.Program)
		}
		return state.SkipOptimization()
	}
	snapshot, err := state.Snapshot()
	if err != nil {
		return err
	}
	report, err := optimizer.NewManager().RunWithOptions(
		result.Program,
		optimizer.Options{
			MemoryFacts: snapshot, OmitDumps: true, GuardedConsumeViewV3: ticket,
			OmitReports: !opt.Explain && !opt.EmitMemoryReport && !ramContractRequested(opt),
		},
		optimizer.RegisteredPasses()...,
	)
	if err != nil {
		return err
	}
	delta, err := fromoptimizer.Delta(report)
	if err != nil {
		return err
	}
	if ticket != nil {
		return state.ApplyOptimizationWithGuardedConsumeViewTicketV3(ticket, result.Program, delta)
	}
	return state.ApplyOptimization(delta)
}

func planNativeModuleBuild(
	world *World,
	checked *semantics.CheckedProgram,
	target string,
	opt BuildOptions,
	linkedObjects []linkedObject,
	memoryState *memorypipeline.State,
	expectedLowering *lower.ProgramResult,
) (moduleBuildPlan, *BuildStats, error) {
	tgt, err := ctarget.Parse(target)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	selection, err := nativeCodegenSelectionForTarget(tgt, opt)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	return planNativeModuleBuildWithCodegenSelection(
		world,
		checked,
		target,
		opt,
		linkedObjects,
		memoryState,
		expectedLowering,
		selection,
	)
}

func planNativeModuleBuildWithCodegenSelection(
	world *World,
	checked *semantics.CheckedProgram,
	target string,
	opt BuildOptions,
	linkedObjects []linkedObject,
	memoryState *memorypipeline.State,
	expectedLowering *lower.ProgramResult,
	selection buildnative.CodegenSelection,
) (moduleBuildPlan, *BuildStats, error) {
	if err := refuseLoopCurrentOwnerSelectedOutputV1(checked, memoryState); err != nil {
		return moduleBuildPlan{}, nil, err
	}
	return planNativeModuleBuildWithReuse(
		world,
		checked,
		target,
		opt,
		linkedObjects,
		memoryState,
		expectedLowering,
		nil,
		nil,
		selection,
	)
}

func planNativeModuleBuildWithReuse(
	world *World,
	checked *semantics.CheckedProgram,
	target string,
	opt BuildOptions,
	linkedObjects []linkedObject,
	memoryState *memorypipeline.State,
	expectedLowering *lower.ProgramResult,
	reuse *incrementalNativePlanState,
	changedModules map[string]bool,
	selections ...buildnative.CodegenSelection,
) (moduleBuildPlan, *BuildStats, error) {
	if err := refuseLoopCurrentOwnerSelectedOutputV1(checked, memoryState); err != nil {
		return moduleBuildPlan{}, nil, err
	}
	return planNativeModuleBuildWithReuseCore(
		world, checked, target, opt, linkedObjects, memoryState,
		expectedLowering, reuse, changedModules, nil, selections...,
	)
}

// The only non-nil permit is minted from original checked source and complete
// committed IR. Ordinary callers keep their refusal and cache behavior.
func planNativeModuleBuildWithReuseCore(
	world *World,
	checked *semantics.CheckedProgram,
	target string,
	opt BuildOptions,
	linkedObjects []linkedObject,
	memoryState *memorypipeline.State,
	expectedLowering *lower.ProgramResult,
	reuse *incrementalNativePlanState,
	changedModules map[string]bool,
	permit *loopCurrentOwnerNativeSourceIRPermitV1,
	selections ...buildnative.CodegenSelection,
) (moduleBuildPlan, *BuildStats, error) {
	if permit == nil {
		if err := refuseLoopCurrentOwnerSelectedOutputV1(checked, memoryState); err != nil {
			return moduleBuildPlan{}, nil, err
		}
	}
	if permit != nil {
		if err := permit.verifyPlanningInputsV1(
			world, checked, target, opt, linkedObjects, memoryState,
			expectedLowering, reuse, changedModules,
		); err != nil {
			return moduleBuildPlan{}, nil, err
		}
	}
	if memoryState == nil {
		return moduleBuildPlan{}, nil, fmt.Errorf(
			"compiler: missing memory pipeline state",
		)
	}
	cacheAllowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(permit, opt)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	sigMap := cache.BuildSigMap(checked)
	depsByModule := deps.CollectExternalCalleesByModule(checked)
	typeDepsByModule := deps.CollectExternalTypesByModule(checked)
	tgt, err := ctarget.Parse(target)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	selection, err := nativeCodegenSelectionForTarget(tgt, opt)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	if len(selections) > 1 {
		return moduleBuildPlan{}, nil, fmt.Errorf(
			"compiler: multiple native codegen selections",
		)
	}
	if len(selections) == 1 {
		selection = selections[0]
	}
	if err := selection.ValidateForTarget(tgt); err != nil {
		return moduleBuildPlan{}, nil, err
	}
	if permit != nil {
		if err := permit.verifySelectionV1(selection); err != nil {
			return moduleBuildPlan{}, nil, err
		}
	}
	if expectedLowering == nil {
		expectedLowering, err = lowerMemoryStateForBuild(
			checked,
			memoryState,
			target,
			opt,
			nil,
		)
		if err != nil {
			return moduleBuildPlan{}, nil, err
		}
	}
	typeSigMap, err := cache.BuildTypeSigMap(checked.Types)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	stats := &BuildStats{InterfaceModules: sortedInterfaceModules(world)}
	applyBuildSourceProvenance(stats, world)

	modules := buildplan.SourceModules(world)
	publicAPIHashes := make(map[string]string, len(modules))
	objectRequirementProfiles := make(
		map[string]tobj.ObjectRequirementProfileV1,
		len(modules),
	)
	for _, module := range modules {
		file := world.ByModule[module]
		if file == nil {
			return moduleBuildPlan{}, nil, fmt.Errorf("missing module '%s'", module)
		}
		if reuse != nil && !changedModules[module] {
			if hash, ok := reuse.publicAPIHashes[module]; ok {
				publicAPIHashes[module] = hash
			}
			if profile, ok := reuse.objectRequirementProfiles[module]; ok {
				objectRequirementProfiles[module] =
					tobj.CloneObjectRequirementProfileV1(profile)
			}
		}
		if _, ok := publicAPIHashes[module]; !ok {
			hash, err := interfaceFingerprintFromCheckedProgram(file, checked)
			if err != nil {
				return moduleBuildPlan{}, nil, err
			}
			publicAPIHashes[module] = hash
		}
		if _, ok := objectRequirementProfiles[module]; !ok {
			funcs, err := expectedLowering.ModuleFuncsReadOnly(module)
			if err != nil {
				return moduleBuildPlan{}, nil, err
			}
			profile, err := tobj.DeriveObjectRequirementsV1(target, funcs)
			if err != nil {
				return moduleBuildPlan{}, nil, fmt.Errorf(
					"derive typed TOBJ requirements for cache module %q: %w",
					module,
					err,
				)
			}
			objectRequirementProfiles[module] = profile
		}
	}

	buildTag := buildTagFromOptions(opt, linkedObjects)
	if targetSupportsStackAllocationLowering(target) && !opt.MemoryRuntimeV2 {
		buildTag = buildplan.WithStackAllocationBuildTag(buildTag)
	}
	releaseReachable, err := releaseExecutableFunctionNames(expectedLowering.Program, checked, opt)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	objectCacheTag := releaseReachabilityCacheTag(buildTag, releaseReachable)
	objectsByModule := make(map[string]*Object, len(modules))
	memoryPlanDigests := map[string]string{}
	memoryLoweringDigests := map[string]string{}
	if reuse != nil {
		memoryPlanDigests = cloneStringMap(reuse.memoryPlanDigests)
		memoryLoweringDigests = cloneStringMap(reuse.memoryLoweringDigests)
	}
	planDigestModules := modulesMissingOrChanged(
		modules,
		changedModules,
		memoryPlanDigests,
	)
	computedPlanDigests, err := memoryState.ModulePlanDigests(planDigestModules)
	if err != nil {
		return moduleBuildPlan{}, nil, err
	}
	for module, digest := range computedPlanDigests {
		memoryPlanDigests[module] = digest
	}
	if expectedLowering != nil {
		loweringDigestModules := modulesMissingOrChanged(
			modules,
			changedModules,
			memoryLoweringDigests,
		)
		computedLoweringDigests, digestErr :=
			expectedLowering.ModuleLoweringDigests(loweringDigestModules)
		err = digestErr
		if err != nil {
			return moduleBuildPlan{}, nil, err
		}
		for module, digest := range computedLoweringDigests {
			memoryLoweringDigests[module] = digest
		}
	}
	var toCompile []moduleBuildJob

	for _, module := range modules {
		file := world.ByModule[module]
		if file == nil {
			return moduleBuildPlan{}, nil, fmt.Errorf("missing module '%s'", module)
		}
		memoryPlanDigest := memoryPlanDigests[module]
		expectedMemoryLoweringDigest := memoryLoweringDigests[module]
		srcHash, err := sourceCacheHashV1(file)
		if err != nil {
			return moduleBuildPlan{}, nil, err
		}
		depSet := depsByModule[module]
		var callees []string
		for name := range depSet {
			callees = append(callees, name)
		}
		typeSet := typeDepsByModule[module]
		var typeDeps []string
		for name := range typeSet {
			typeDeps = append(typeDeps, name)
		}
		callees = append(callees, moduleLocalFunctionSigDeps(module, sigMap)...)
		typeDeps = append(typeDeps, moduleLocalTypeSigDeps(module, typeSigMap)...)
		depHash, err := cache.DepSigHashFromDepsWithInterfaceHashes(
			callees,
			typeDeps,
			sigMap,
			typeSigMap,
			world.InterfaceHashes,
		)
		if err != nil {
			return moduleBuildPlan{}, nil, err
		}
		if cacheAllowed {
			requirementProfile, ok := objectRequirementProfiles[module]
			if !ok {
				return moduleBuildPlan{}, nil, fmt.Errorf(
					"missing TOBJ v9 cache profile for module %q",
					module,
				)
			}
			obj, hit, err := cache.LoadCachedObjectForCodegenVariant(
				world.Root,
				target,
				objectCacheTag,
				module,
				srcHash,
				depHash,
				selection.CacheVariant(),
				memoryPlanDigest,
				expectedMemoryLoweringDigest,
				requirementProfile,
			)
			if err != nil {
				return moduleBuildPlan{}, nil, err
			}
			if hit {
				stats.CacheHits = append(stats.CacheHits, module)
				objectsByModule[module] = obj
				continue
			}
		}
		toCompile = append(
			toCompile,
			moduleBuildJob{Module: module, SrcHash: srcHash, DepHash: depHash},
		)
	}

	plan := moduleBuildPlan{
		Modules:                   modules,
		PublicAPIHashes:           publicAPIHashes,
		MemoryPlanDigests:         memoryPlanDigests,
		MemoryLoweringDigests:     memoryLoweringDigests,
		ObjectRequirementProfiles: objectRequirementProfiles,
		BuildTag:                  buildTag,
		ObjectCacheTag:            objectCacheTag,
		TargetTriple:              selection.TargetTriple(),
		CodegenCacheVariant:       selection.CacheVariant(),
		ObjectsByModule:           objectsByModule,
		ObjectlessModules:         make(map[string]bool),
		ToCompile:                 toCompile,
	}
	if permit != nil {
		if err := permit.verifySourceIRV1(); err != nil {
			return moduleBuildPlan{}, nil, err
		}
	}
	return plan, stats, nil
}

func modulesMissingOrChanged(
	modules []string,
	changedModules map[string]bool,
	existing map[string]string,
) []string {
	out := make([]string, 0, len(modules))
	for _, module := range modules {
		if changedModules == nil || changedModules[module] || existing[module] == "" {
			out = append(out, module)
		}
	}
	return out
}

func cloneStringMap(input map[string]string) map[string]string {
	out := make(map[string]string, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func moduleLocalFunctionSigDeps(
	module string,
	sigMap map[string]semantics.FuncSig,
) []string {
	return buildplan.ModuleLocalFunctionSigDeps(module, sigMap)
}

func moduleLocalTypeSigDeps(module string, typeSigMap map[string]string) []string {
	return buildplan.ModuleLocalTypeSigDeps(module, typeSigMap)
}

func compileNativeModulePlan(
	world *World,
	checked *semantics.CheckedProgram,
	native nativeBuildTarget,
	opt BuildOptions,
	plan moduleBuildPlan,
	stats *BuildStats,
	profiler *compilerPhaseProfiler,
	memoryState *memorypipeline.State,
	preparedLowering *lower.ProgramResult,
) (*lower.ProgramResult, error) {
	selection := native.selection
	var err error
	if selection.TargetTriple() == "" {
		selection, err = nativeCodegenSelectionForTarget(native.target, opt)
	} else {
		selection, err = selection.WithBuildOptions(opt)
	}
	if err != nil {
		return nil, err
	}
	return compileNativeModulePlanWithCodegenSelection(
		world,
		checked,
		native,
		opt,
		plan,
		stats,
		profiler,
		memoryState,
		preparedLowering,
		selection,
	)
}

func compileNativeModulePlanWithCodegenSelection(
	world *World,
	checked *semantics.CheckedProgram,
	native nativeBuildTarget,
	opt BuildOptions,
	plan moduleBuildPlan,
	stats *BuildStats,
	profiler *compilerPhaseProfiler,
	memoryState *memorypipeline.State,
	preparedLowering *lower.ProgramResult,
	selection buildnative.CodegenSelection,
	privateProbeV9 ...bool,
) (*lower.ProgramResult, error) {
	if err := refuseLoopCurrentOwnerSelectedOutputV1(checked, memoryState); err != nil {
		return nil, err
	}
	return compileNativeModulePlanWithCodegenSelectionCore(
		world, checked, native, opt, plan, stats, profiler,
		memoryState, preparedLowering, selection, nil, privateProbeV9...,
	)
}

func compileNativeModulePlanWithCodegenSelectionCore(
	world *World,
	checked *semantics.CheckedProgram,
	native nativeBuildTarget,
	opt BuildOptions,
	plan moduleBuildPlan,
	stats *BuildStats,
	profiler *compilerPhaseProfiler,
	memoryState *memorypipeline.State,
	preparedLowering *lower.ProgramResult,
	selection buildnative.CodegenSelection,
	permit *loopCurrentOwnerNativeSourceIRPermitV1,
	privateProbeV9 ...bool,
) (*lower.ProgramResult, error) {
	if permit == nil {
		if err := refuseLoopCurrentOwnerSelectedOutputV1(checked, memoryState); err != nil {
			return nil, err
		}
	} else {
		if err := permit.verifyPlanningInputsV1(
			world, checked, native.triple, opt, nil, memoryState,
			preparedLowering, nil, nil,
		); err != nil {
			return nil, err
		}
		if err := permit.verifySelectionV1(selection); err != nil {
			return nil, err
		}
		if err := permit.verifyCompilePlanV1(plan); err != nil {
			return nil, err
		}
		if stats == nil || len(stats.CacheHits) != 0 ||
			len(stats.CompiledModules) != 0 || len(stats.LoweredModules) != 0 {
			return nil, fmt.Errorf(
				"compiler: loop current owner native compilation requires fresh statistics",
			)
		}
		// A caller-supplied backend cannot replace the target's constructor.
		target, err := ctarget.Parse(permit.target)
		if err != nil || !reflect.DeepEqual(native.target, target) {
			return nil, fmt.Errorf("compiler: loop current owner native target changed")
		}
		backend, ok := nativeExecutableBackendForTarget(target)
		if !ok {
			return nil, fmt.Errorf("compiler: loop current owner native backend is absent")
		}
		native.backend = backend
	}
	cacheAllowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(permit, opt)
	if err != nil {
		return nil, err
	}
	if err := selection.ValidateForTarget(native.target); err != nil {
		return nil, err
	}
	if plan.CodegenCacheVariant.Discriminator() != selection.CacheDiscriminator() {
		return nil, fmt.Errorf(
			"compiler: module plan codegen cache variant %q does not match selection %q",
			plan.CodegenCacheVariant.Discriminator(),
			selection.CacheDiscriminator(),
		)
	}
	if plan.TargetTriple != selection.TargetTriple() {
		return nil, fmt.Errorf(
			"compiler: module plan target %q does not match selection target %q",
			plan.TargetTriple,
			selection.TargetTriple(),
		)
	}
	if memoryState == nil {
		return nil, fmt.Errorf("compiler: missing memory pipeline state")
	}
	if len(plan.ToCompile) == 0 {
		if profiler != nil {
			counts := withRetainedCompilerStateCounts(compilerPhaseProfileCounts{
				ModuleCount:                    len(plan.Modules),
				ModulesToCompile:               len(plan.ToCompile),
				CacheHitCount:                  len(stats.CacheHits),
				CompiledModuleCount:            len(stats.CompiledModules),
				LoweredModuleCount:             len(stats.LoweredModules),
				ObjectCount:                    len(plan.ObjectsByModule),
				IRFunctionCount:                len(memoryState.PLIR.Funcs),
				AllocationPlanFunctionCount:    len(memoryState.PLIR.Funcs),
				SetAllocationPlanFunctionCount: true,
			}, world, checked)
			profiler.capture("plir_construction", counts)
			profiler.capture("allocation_planning", counts)
			profiler.capture("ir_lowering", counts)
			profiler.capture("module_codegen", counts)
		}
		sortBuildStats(stats)
		return preparedLowering, nil
	}
	allocationPlanFunctionCount := 0
	if profiler != nil {
		profiler.capture(
			"plir_construction",
			withRetainedCompilerStateCounts(
				compilerPhaseProfileCounts{
					ModuleCount:                    len(plan.Modules),
					ModulesToCompile:               len(plan.ToCompile),
					CacheHitCount:                  len(stats.CacheHits),
					IRFunctionCount:                len(memoryState.PLIR.Funcs),
					TransientIRFunctionCount:       len(memoryState.PLIR.Funcs),
					SetTransientIRFunctionCount:    true,
					AllocationPlanFunctionCount:    0,
					SetAllocationPlanFunctionCount: true,
				},
				world,
				checked,
			),
		)
	}
	allocationPlanFunctionCount = len(memoryState.PLIR.Funcs)
	if profiler != nil {
		profiler.capture(
			"allocation_planning",
			withRetainedCompilerStateCounts(
				compilerPhaseProfileCounts{
					ModuleCount:                    len(plan.Modules),
					ModulesToCompile:               len(plan.ToCompile),
					CacheHitCount:                  len(stats.CacheHits),
					IRFunctionCount:                len(memoryState.PLIR.Funcs),
					TransientIRFunctionCount:       len(memoryState.PLIR.Funcs),
					SetTransientIRFunctionCount:    true,
					AllocationPlanFunctionCount:    allocationPlanFunctionCount,
					SetAllocationPlanFunctionCount: true,
				},
				world,
				checked,
			),
		)
	}
	loweringResult := preparedLowering
	if permit == nil {
		loweringResult, err = lowerMemoryStateForBuild(
			checked,
			memoryState,
			native.triple,
			opt,
			preparedLowering,
		)
		if err != nil {
			return nil, err
		}
	}
	moduleFuncViews := make(map[string][]ir.IRFunc, len(plan.Modules))
	for _, moduleName := range plan.Modules {
		funcs, err := loweringResult.ModuleFuncsReadOnly(moduleName)
		if err != nil {
			return nil, err
		}
		moduleFuncViews[moduleName] = funcs
		profile, err := tobj.DeriveObjectRequirementsV1(native.triple, funcs)
		if err != nil {
			return nil, fmt.Errorf(
				"derive typed TOBJ requirements for module %q: %w",
				moduleName,
				err,
			)
		}
		plan.ObjectRequirementProfiles[moduleName] = profile
	}
	if profiler != nil {
		profiler.capture(
			"ir_lowering",
			withRetainedCompilerStateCounts(
				compilerPhaseProfileCounts{
					ModuleCount:                    len(plan.Modules),
					ModulesToCompile:               len(plan.ToCompile),
					CacheHitCount:                  len(stats.CacheHits),
					IRFunctionCount:                len(loweringResult.Program.Funcs),
					TransientIRFunctionCount:       len(loweringResult.Program.Funcs),
					SetTransientIRFunctionCount:    true,
					AllocationPlanFunctionCount:    allocationPlanFunctionCount,
					SetAllocationPlanFunctionCount: true,
				},
				world,
				checked,
			),
		)
	}
	decision := buildplan.EffectiveWorkerDecision(
		opt.Jobs,
		len(plan.ToCompile),
		runtime.NumCPU(),
		opt.MemoryBudgetBytes,
		0,
	)
	jobs := decision.Count
	if profiler != nil {
		profiler.setWorkerDecision(decision.Count, decision.Reason)
	}

	jobsCh := make(chan moduleBuildJob)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errMu sync.Mutex
	var firstErr error

	setErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	getErr := func() error {
		errMu.Lock()
		defer errMu.Unlock()
		return firstErr
	}

	if permit != nil {
		if err := permit.verifySourceIRV1(); err != nil {
			return nil, err
		}
	}
	codegenOptions := selection.Options()
	codegenOptions.Profile = native.profile
	codegen := native.backend.codegen(codegenOptions)
	releaseReachable, err := releaseExecutableFunctionNames(loweringResult.Program, checked, opt)
	if err != nil {
		return nil, err
	}

	worker := func() {
		defer wg.Done()
		for job := range jobsCh {
			if getErr() != nil {
				continue
			}
			funcs, ok := moduleFuncViews[job.Module]
			if !ok {
				setErr(fmt.Errorf("compile module %q: missing read-only IR view", job.Module))
				continue
			}
			profile, ok := plan.ObjectRequirementProfiles[job.Module]
			if !ok {
				setErr(fmt.Errorf(
					"compile module %q: missing typed TOBJ requirement profile",
					job.Module,
				))
				continue
			}
			if releaseReachable != nil {
				funcs = filterReleaseReachableFunctions(funcs, releaseReachable)
				retainedProfile, err := tobj.DeriveObjectRequirementsV1(
					native.triple,
					funcs,
				)
				if err != nil {
					setErr(fmt.Errorf(
						"derive retained typed TOBJ requirements for module %q: %w",
						job.Module,
						err,
					))
					continue
				}
				profile, err = tobj.MergeObjectRequirementProfilesV1(
					profile,
					retainedProfile,
				)
				if err != nil {
					setErr(fmt.Errorf(
						"preserve eliminated typed TOBJ requirements for module %q: %w",
						job.Module,
						err,
					))
					continue
				}
			}
			if err := validateTargetAtomicIR(funcs, native.target); err != nil {
				setErr(err)
				continue
			}
			mu.Lock()
			stats.LoweredModules = append(stats.LoweredModules, job.Module)
			mu.Unlock()

			dataPrefix := checked.GlobalDataByModule[job.Module]
			if len(funcs) == 0 {
				mu.Lock()
				plan.ObjectlessModules[job.Module] = true
				mu.Unlock()
				continue
			}
			obj, err := codegen(funcs, dataPrefix)
			if err != nil {
				setErr(err)
				continue
			}
			memoryLoweringDigest, ok := plan.MemoryLoweringDigests[job.Module]
			if !ok || memoryLoweringDigest == "" {
				setErr(fmt.Errorf(
					"compile module %q: missing memory lowering digest",
					job.Module,
				))
				continue
			}
			if err := buildplan.ApplyModuleObjectMetadata(obj, buildplan.ModuleObjectMetadata{
				Target:               native.triple,
				Module:               job.Module,
				CompilerVersion:      version.CompilerVersion,
				PublicAPIHash:        plan.PublicAPIHashes[job.Module],
				MemoryPlanSchema:     tobj.MemoryPlanSchemaV2,
				MemoryPlanDigest:     plan.MemoryPlanDigests[job.Module],
				MemoryLoweringSchema: tobj.MemoryLoweringSchemaV2,
				MemoryLoweringDigest: memoryLoweringDigest,
				CodegenCacheVariant:  selection.CacheDiscriminator(),
				RequirementProfile:   &profile,
				SrcHash:              job.SrcHash,
				WorldSigHash:         job.DepHash,
			}); err != nil {
				setErr(fmt.Errorf("compile module %q: %w", job.Module, err))
				continue
			}
			if cacheAllowed && !privateProbeSkipsCachePublicationV9(privateProbeV9) {
				if err := cache.StoreCachedObjectForCodegenVariant(
					world.Root,
					native.triple,
					plan.ObjectCacheTag,
					selection.CacheVariant(),
					obj,
				); err != nil {
					setErr(err)
					continue
				}
			}
			mu.Lock()
			stats.CompiledModules = append(stats.CompiledModules, job.Module)
			plan.ObjectsByModule[job.Module] = obj
			mu.Unlock()
		}
	}

	wg.Add(jobs)
	for i := 0; i < jobs; i++ {
		go worker()
	}
	for _, job := range plan.ToCompile {
		jobsCh <- job
	}
	close(jobsCh)
	wg.Wait()
	if err := getErr(); err != nil {
		return nil, err
	}
	if permit != nil {
		if err := permit.verifySourceIRV1(); err != nil {
			return nil, err
		}
	}
	sortBuildStats(stats)
	if profiler != nil {
		profiler.capture(
			"module_codegen",
			withRetainedCompilerStateCounts(
				compilerPhaseProfileCounts{
					ModuleCount:                    len(plan.Modules),
					ModulesToCompile:               len(plan.ToCompile),
					CacheHitCount:                  len(stats.CacheHits),
					CompiledModuleCount:            len(stats.CompiledModules),
					LoweredModuleCount:             len(stats.LoweredModules),
					ObjectCount:                    len(plan.ObjectsByModule),
					IRFunctionCount:                len(checked.Funcs),
					TransientIRFunctionCount:       0,
					SetTransientIRFunctionCount:    true,
					AllocationPlanFunctionCount:    0,
					SetAllocationPlanFunctionCount: true,
				},
				world,
				checked,
			),
		)
	}
	return loweringResult, nil
}

func sortBuildStats(stats *BuildStats) {
	buildplan.SortStats(stats)
}

func objectsFromModulePlan(plan moduleBuildPlan) ([]*Object, error) {
	return buildplan.ObjectsFromModulePlan(plan)
}

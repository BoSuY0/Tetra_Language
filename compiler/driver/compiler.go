package driver

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/driver/buildplan"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/opt/pgo"
	"tetra_language/compiler/runtime/actorsrt"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
	semanticsworld "tetra_language/compiler/sema/semantics/world"
	ctarget "tetra_language/compiler/target"
)

func BuildFile(inputPath, outputPath, target string) error {
	_, err := BuildFileWithStats(inputPath, outputPath, target)
	return err
}

type linkedObject struct {
	path        string
	obj         *Object
	contentHash [32]byte
}

type nativeCodegenFunc = buildnative.CodegenFunc

type nativeExecutableBackend struct {
	name         string
	os           ctarget.OS
	format       ctarget.Format
	codegen      func(x64.CodegenOptions) nativeCodegenFunc
	link         func(outputPath string, objects []*Object, mainName string) error
	actorRuntime func(actorEntries []string) (*Object, error)
}

type nativeBuildTarget struct {
	target    ctarget.Target
	triple    string
	backend   nativeExecutableBackend
	selection buildnative.CodegenSelection
	codegen   nativeCodegenFunc
	profile   *pgo.Profile
}

type checkedBuildWorld struct {
	world                              *World
	checked                            *semantics.CheckedProgram
	autoMemoryRuntimeRoute             autoMemoryRuntimeRoute
	closedIslandSourceSnapshot         *autoIslandClosedSourceSnapshotV2
	explicitIslandStaticSourceSnapshot *explicitIslandStaticSourceSnapshotV2
}

type autoMemoryRuntimeRoute uint8

const (
	autoMemoryRuntimeNone autoMemoryRuntimeRoute = iota
	autoMemoryRuntimeOrdinary
	autoMemoryRuntimeIslandStandalone
	autoMemoryRuntimeIslandClosedV2
)

func resolveMemoryRuntimePolicyForBuild(opt *BuildOptions) error {
	if opt == nil {
		return fmt.Errorf("memory runtime policy has no build options")
	}
	switch opt.MemoryRuntimePolicy {
	case MemoryRuntimeAuto:
		if opt.MemoryRuntimeV2 {
			// The old bool remains an explicit positive choice, not Auto.
			opt.MemoryRuntimePolicy = MemoryRuntimeV2
		}
	case MemoryRuntimeLegacy:
		if opt.MemoryRuntimeV2 {
			return fmt.Errorf("legacy memory runtime conflicts with MemoryRuntimeV2")
		}
	case MemoryRuntimeV2:
		opt.MemoryRuntimeV2 = true
	case MemoryRuntimeNone:
		if opt.MemoryRuntimeV2 {
			return fmt.Errorf("allocator none conflicts with MemoryRuntimeV2")
		}
	default:
		return fmt.Errorf("invalid memory runtime policy %d", opt.MemoryRuntimePolicy)
	}
	return nil
}

type moduleBuildJob = buildplan.ModuleBuildJob

type moduleBuildPlan = buildplan.ModuleBuildPlan

func BuildFileWithStats(inputPath, outputPath, target string) (*BuildStats, error) {
	return BuildFileWithStatsOpt(inputPath, outputPath, target, BuildOptions{Jobs: 1})
}

// BuildFileWithStatsOpt compiles from an entry file path and always uses the
// module loader graph rooted at that entry path.
// Boundary: for in-memory single-source semantic checks use Parse + Check.
func BuildFileWithStatsOpt(
	inputPath, outputPath, target string,
	opt BuildOptions,
) (*BuildStats, error) {
	return buildFileWithStatsOptAndCodegenSelection(
		inputPath,
		outputPath,
		target,
		opt,
		nil,
	)
}

// buildFileWithStatsOptAndCodegenSelection is the internal executable-build
// boundary for an explicit sealed target-feature selection. The public entry
// passes nil and therefore keeps the portable baseline.
func buildFileWithStatsOptAndSingleMemoryRouteV8(
	inputPath, outputPath, target string,
	opt BuildOptions,
	explicitSelection *buildnative.CodegenSelection,
	defaultBuildV10 ...memoryDefaultBuildV10,
) (stats *BuildStats, err error) {
	publicationV10, err := memoryDefaultPublicationForBuildV10(defaultBuildV10)
	if err != nil {
		return nil, err
	}
	privateProbeV9 := []bool{publicationV10 != nil}
	requestedExplicitMemoryRuntimeV2 := opt.MemoryRuntimePolicy == MemoryRuntimeV2
	if err := resolveMemoryRuntimePolicyForBuild(&opt); err != nil {
		return nil, err
	}
	if explicitSelection != nil && (opt.Emit != EmitExe || opt.InterfaceOnly) {
		return nil, fmt.Errorf(
			"compiler: explicit codegen selection requires executable codegen",
		)
	}
	if explicitSelection != nil && opt.UsesSystemLinker() {
		return nil, fmt.Errorf("a sealed codegen selection requires the internal linker")
	}
	profiler := newCompilerPhaseProfiler(inputPath, outputPath, target, opt)
	profileWritten := false
	var build checkedBuildWorld
	var linkedObjects []linkedObject
	var plan moduleBuildPlan
	var memoryState *memorypipeline.State
	var loweringResult *lower.ProgramResult
	var objects []*Object
	defer func() {
		if profiler == nil || profileWritten || err == nil {
			return
		}
		profiler.addNote("build ended before successful completion: " + err.Error())
		build = checkedBuildWorld{}
		linkedObjects = nil
		objects = nil
		plan.PublicAPIHashes = nil
		plan.MemoryPlanDigests = nil
		plan.MemoryLoweringDigests = nil
		plan.ObjectsByModule = nil
		plan.ObjectlessModules = nil
		plan.Modules = nil
		plan.ToCompile = nil
		memoryState = nil
		loweringResult = nil
		if compilerProcessMemoryRelease != nil {
			compilerProcessMemoryRelease()
		}
		profiler.capture("final_cleanup", compilerPhaseProfileCounts{
			ObjectCount:                    0,
			SetObjectCount:                 true,
			SourceFileCount:                0,
			SetSourceFileCount:             true,
			CheckedFunctionCount:           0,
			SetCheckedFunctionCount:        true,
			CheckedTypeCount:               0,
			SetCheckedTypeCount:            true,
			TransientIRFunctionCount:       0,
			SetTransientIRFunctionCount:    true,
			AllocationPlanFunctionCount:    0,
			SetAllocationPlanFunctionCount: true,
		})
		profilePath := compilerPhaseProfilePath(outputPath, opt)
		writtenPath, writeErr := profiler.write(publicationV10.profilePath(profilePath))
		if writeErr == nil && stats != nil {
			stats.CompilerPhaseProfilePath = publicationV10.publishedProfilePath(
				profilePath, writtenPath,
			)
		}
	}()
	native, handled, stats, err := resolveExecutableBuildTarget(
		inputPath,
		outputPath,
		target,
		opt,
	)
	if handled || err != nil {
		return stats, err
	}
	if explicitSelection != nil {
		if err := explicitSelection.ValidateForTarget(native.target); err != nil {
			return nil, err
		}
		native.selection = *explicitSelection
	}

	build, err = loadCheckedBuildWorldProfiled(
		inputPath,
		opt,
		!opt.InterfaceOnly,
		native.triple,
		profiler,
	)
	if err != nil {
		return nil, translateTargetExportedFFISemanticError(err, native.triple)
	}
	if err := validateProfileProduct(build, opt); err != nil {
		return nil, err
	}
	if build.autoMemoryRuntimeRoute != autoMemoryRuntimeNone {
		opt.MemoryRuntimeV2 = true
	}
	opt, err = lower.SelectSendTypedOwnedActorRuntimeV2(build.checked, native.triple, opt)
	if err != nil {
		return nil, err
	}
	if !opt.InterfaceOnly && opt.Emit == EmitExe &&
		lower.CheckedSendTypedOwnedMailboxNeedV2(build.checked) {
		native.backend.actorRuntime = actorsrt.BuildLinuxX64SendTypedOwnedV2
	}
	if err := requireExplicitLoopCurrentOwnerPolicyV1(
		build.checked, requestedExplicitMemoryRuntimeV2,
	); err != nil {
		return nil, err
	}
	if checkedLoopCurrentOwnerFacadeShapeV1(build.checked) && !opt.InterfaceOnly &&
		(len(opt.LinkObjectPaths) != 0 || opt.RuntimeObjectPath != "" ||
			opt.TrustedRuntimeBundleID != "" ||
			opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "") {
		return nil, fmt.Errorf("compiler: loop current owner cannot use linked objects")
	}
	if opt.InterfaceOnly {
		return interfaceOnlyBuildStats(build.world), nil
	}
	if err := validateTargetExportedFFIABI(build.checked, native.triple); err != nil {
		return nil, err
	}
	if err := validateNativeRuntimeBeforeCodegen(build.checked, native.triple); err != nil {
		return nil, err
	}
	if opt.UsesSystemLinker() {
		if err := validateSystemLinkBuild(opt, build); err != nil {
			return nil, err
		}
	}
	if opt.EmitRuntimeHeapTelemetry {
		if strings.TrimSpace(opt.RuntimeHeapTelemetryProgram) == "" {
			opt.RuntimeHeapTelemetryProgram = filepath.Base(outputPath)
		}
		opt.RuntimeHeapTelemetryMain = build.checked.MainName
		actorDomains, err := runtimeHeapTelemetryActorDomainsForBuild(
			native,
			opt,
			build.checked,
		)
		if err != nil {
			return nil, err
		}
		opt.RuntimeHeapTelemetryActorDomains = actorDomains
	}
	ordinaryNative := native.triple == "linux-x64" && !opt.UsesSystemLinker() &&
		build.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandClosedV2 &&
		build.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandStandalone &&
		build.closedIslandSourceSnapshot == nil && build.explicitIslandStaticSourceSnapshot == nil
	opt.NativeFaultDiagnostics = ordinaryNative
	if err := configureNativeBuildTargetCodegen(&native, opt); err != nil {
		return nil, err
	}
	linkedObjects, err = prepareLinkedObjects(
		build.world,
		build.checked,
		opt.LinkObjectPaths,
		native.triple,
	)
	if err != nil {
		return nil, err
	}
	if checkedLoopCurrentOwnerFacadeShapeV1(build.checked) && len(linkedObjects) != 0 {
		return nil, fmt.Errorf("compiler: loop current owner cannot use linked objects")
	}
	// Keep explicit allocator events, heap traces and sealed Island plan digests intact.
	tryLeaf := ordinaryNative && publicationV10 != nil && requestedExplicitMemoryRuntimeV2 &&
		opt.Emit == EmitExe && !opt.EmitRuntimeHeapTelemetry &&
		!opt.DebugInfo && len(linkedObjects) == 0 && opt.RuntimeObjectPath == ""
	for {
		options := allocationPlanOptionsForBuild(native.triple, opt)
		options.EnableLeafStack = tryLeaf
		memoryState, err = memorypipeline.Build(build.checked, memorypipeline.Options{
			Target: native.triple, AllocPlan: options,
		})
		if err != nil {
			return nil, err
		}
		if profileRequested(opt) && len(memoryState.Plan.GuardedConsumeViewCFGV3) != 0 {
			return nil, fmt.Errorf("PGO: unavailable for the sealed guarded-consume route")
		}
		loweringResult, err = lowerMemoryStateForBuild(
			build.checked, memoryState, native.triple, opt, nil,
		)
		// A physical shape outside the leaf proof needs a new plan and
		// fresh digests. Never retry a failed verifier or reuse its state.
		if tryLeaf && err == lower.ErrLeafStackUnavailable {
			tryLeaf = false
			continue
		}
		if err != nil {
			return nil, err
		}
		break
	}
	if native.profile, err = prepareNativeProfile(
		build.world, loweringResult.Program, native.triple, opt,
	); err != nil {
		return nil, err
	}
	if entryledger.Enabled() {
		digests, _ := loweringResult.ModuleLoweringDigests(buildplan.SourceModules(build.world))
		entryledger.CaptureIR(outputPath, loweringResult.Program, digests)
	}
	if explicitSelection == nil {
		if selectedStats, selected, selectedErr := buildLiteralIslandLoopSelectedOutputV2(
			inputPath, publicationV10.nativePath(outputPath), native.triple,
			opt, build, memoryState, loweringResult,
			native.selection, linkedObjects,
		); selected {
			// Exact literal V2 uses authenticated source/object/provider output.
			return selectedStats, selectedErr
		}
	}
	if err := refuseLoopCurrentOwnerSelectedOutputV1(build.checked, memoryState); err != nil {
		return nil, err
	}

	plan, stats, err = planNativeModuleBuildWithCodegenSelection(
		build.world,
		build.checked,
		native.triple,
		opt,
		linkedObjects,
		memoryState,
		loweringResult,
		native.selection,
	)
	if err != nil {
		return nil, err
	}
	stats.CodegenCacheVariant = native.selection.CacheDiscriminator()
	if build.checked.SurfaceApp != nil {
		stats.SurfaceStateSlots = build.checked.SurfaceApp.StateSlots
		stats.SurfaceStateSchemaSHA256 = build.checked.SurfaceApp.StateSchemaSHA256
		stats.SurfaceActionCount = len(build.checked.SurfaceApp.Actions)
		stats.SurfaceActionSchemaSHA256 = build.checked.SurfaceApp.ActionSchemaSHA256
	}
	if profiler != nil {
		workerMax := len(plan.ToCompile)
		if workerMax == 0 {
			workerMax = len(plan.Modules)
		}
		decision := buildplan.EffectiveWorkerDecision(
			opt.Jobs,
			workerMax,
			runtime.NumCPU(),
			opt.MemoryBudgetBytes,
			0,
		)
		profiler.setWorkerDecision(decision.Count, decision.Reason)
	}
	loweringResult, err = compileNativeModulePlanWithCodegenSelection(
		build.world,
		build.checked,
		native,
		opt,
		plan,
		stats,
		profiler,
		memoryState,
		loweringResult,
		native.selection,
		privateProbeV9...,
	)
	if err != nil {
		return nil, err
	}
	if err := publicationV10.retainCache(build.world.Root, native.triple,
		opt, plan, stats, native.selection); err != nil {
		return nil, err
	}
	if build.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandClosedV2 &&
		build.explicitIslandStaticSourceSnapshot == nil {
		build.world = nil
	}

	objects, err = objectsFromModulePlan(plan)
	if err != nil {
		return nil, err
	}
	objects, err = appendNativeProfileRuntime(native, objects)
	if err != nil {
		return nil, err
	}
	objects, err = lower.AppendSendTypedOwnedRootBindingV2(build.checked, native.triple, opt,
		objects, native.codegen, func(object *Object) error {
			return attestCompilerGeneratedNativeObject(native, object)
		})
	if err != nil {
		return nil, err
	}
	var closedIslandReceipt *autoIslandClosedCheckedSourceReceiptV2
	var explicitIslandReceipt *explicitIslandStaticCheckedSourceReceiptV2
	if build.autoMemoryRuntimeRoute == autoMemoryRuntimeIslandClosedV2 {
		closedIslandReceipt, err = prepareAutoIslandClosedCheckedSourceReceiptV2(
			build.closedIslandSourceSnapshot,
			build,
			loweringResult,
			memoryState,
			plan,
			native.selection,
			opt,
			linkedObjects,
		)
		if err != nil {
			return nil, err
		}
		build.world = nil
	} else if build.explicitIslandStaticSourceSnapshot != nil {
		explicitIslandReceipt, err = prepareExplicitIslandStaticCheckedSourceReceiptV2(
			build.explicitIslandStaticSourceSnapshot,
			build,
			loweringResult,
			memoryState,
			plan,
			native.selection,
			opt,
			linkedObjects,
		)
		if err != nil {
			return nil, err
		}
		build.world = nil
	}
	reportRequested := explainReportsRequested(opt)
	if !reportRequested {
		// Native objects and any trust receipt now own what the linker needs.
		memoryState = nil
		loweringResult = nil
	}
	var artifactISARequirement string
	if err := linkNativeExecutableWithClosedIslandReceiptsV2(
		publicationV10.nativePath(outputPath),
		native,
		opt,
		build.checked,
		objects,
		linkedObjects,
		build.autoMemoryRuntimeRoute,
		closedIslandReceipt,
		explicitIslandReceipt,
		&artifactISARequirement,
	); err != nil {
		return nil, err
	}
	stats.NativeArtifactISARequirement = artifactISARequirement
	if explicitSelection != nil {
		manifestPath, err :=
			buildnative.WriteNativeArtifactCodegenManifestForFileWithISARequirement(
				publicationV10.nativePath(outputPath),
				native.triple,
				stats.CodegenCacheVariant,
				stats.NativeArtifactISARequirement,
			)
		if err != nil {
			return nil, err
		}
		stats.NativeArtifactCodegenManifestPath = memoryDefaultManifestPathV10(
			publicationV10, outputPath, manifestPath,
		)
	}
	if profiler != nil {
		if compilerProcessMemoryRelease != nil {
			compilerProcessMemoryRelease()
		}
		profiler.capture(
			"object_retention_link",
			withRetainedCompilerStateCounts(
				compilerPhaseProfileCounts{
					ModuleCount:         len(plan.Modules),
					ModulesToCompile:    len(plan.ToCompile),
					CacheHitCount:       len(stats.CacheHits),
					CompiledModuleCount: len(stats.CompiledModules),
					LoweredModuleCount:  len(stats.LoweredModules),
					ObjectCount:         len(objects),
					IRFunctionCount:     len(build.checked.Funcs),
				},
				nil,
				build.checked,
			),
		)
	}
	objects = nil
	linkedObjects = nil
	plan.ObjectsByModule = nil
	if err := emitUIArtifacts(publicationV10.nativePath(outputPath),
		native.triple, build.checked); err != nil {
		return nil, err
	}
	if reportRequested {
		if err := emitExplainReports(
			outputPath,
			native.triple,
			build.checked,
			opt,
			memoryState,
			loweringResult,
			publicationV10,
		); err != nil {
			return nil, err
		}
	}
	if profiler != nil {
		if compilerProcessMemoryRelease != nil {
			compilerProcessMemoryRelease()
		}
		counts := compilerPhaseProfileCounts{
			ModuleCount:         len(plan.Modules),
			ModulesToCompile:    len(plan.ToCompile),
			CacheHitCount:       len(stats.CacheHits),
			CompiledModuleCount: len(stats.CompiledModules),
			LoweredModuleCount:  len(stats.LoweredModules),
			ObjectCount:         0,
			SetObjectCount:      true,
			IRFunctionCount:     len(build.checked.Funcs),
		}
		profiler.capture(
			"report_generation",
			withRetainedCompilerStateCounts(counts, nil, build.checked),
		)
		build.checked = nil
		if compilerProcessMemoryRelease != nil {
			compilerProcessMemoryRelease()
		}
		profiler.capture(
			"final_cleanup",
			withRetainedCompilerStateCounts(counts, nil, nil),
		)
		profilePath := compilerPhaseProfilePath(outputPath, opt)
		writtenPath, err := profiler.write(publicationV10.profilePath(profilePath))
		if err != nil {
			return nil, err
		}
		profileWritten = true
		stats.CompilerPhaseProfilePath = publicationV10.publishedProfilePath(profilePath, writtenPath)
	}

	return stats, nil
}

// buildFileWithStatsOptAndBoundIntelSelection carries the exact sealed Intel
// host receipt through a full executable build. It validates the produced
// manifest and artifact against the same bound selection before it returns.
func buildFileWithStatsOptAndBoundIntelSelection(
	inputPath, outputPath, target string,
	opt BuildOptions,
	bound buildnative.BoundIntelCodegenSelection,
) (stats *BuildStats, err error) {
	op, err := beginCompilerOperation("compiler.build.intel")
	if err != nil {
		return nil, err
	}
	defer op.Finish(&err)
	return op.buildFileWithBoundIntelSelection(inputPath, outputPath, target, opt, bound)
}

func (op compilerOperation) buildFileWithBoundIntelSelection(
	inputPath, outputPath, target string,
	opt BuildOptions,
	bound buildnative.BoundIntelCodegenSelection,
) (*BuildStats, error) {
	if bound == nil {
		return nil, fmt.Errorf("compiler: missing bound Intel codegen selection")
	}
	selection, err := bound.Selection()
	if err != nil {
		return nil, err
	}
	stats, err := op.buildFile(
		inputPath,
		outputPath,
		target,
		opt,
		&selection,
	)
	if err != nil {
		return nil, err
	}
	if err := bound.ValidateArtifactVariant(stats.CodegenCacheVariant); err != nil {
		return nil, err
	}
	evidence, err := bound.HostEvidence()
	if err != nil {
		return nil, err
	}
	resolved, err := buildnative.LoadAndResolveIntelNativeArtifactForCapturedHost(
		outputPath,
		evidence,
	)
	if err != nil {
		return nil, err
	}
	reportedManifestPath, err := filepath.Abs(
		stats.NativeArtifactCodegenManifestPath,
	)
	if err != nil {
		return nil, fmt.Errorf("resolve reported native artifact manifest path: %w", err)
	}
	if resolved.ManifestPath() != reportedManifestPath {
		return nil, fmt.Errorf(
			"compiler: validated manifest path %q does not match BuildStats path %q",
			resolved.ManifestPath(),
			reportedManifestPath,
		)
	}
	receiptPath, err :=
		buildnative.WriteIntelArtifactCompatibilityReceiptForResolvedArtifact(
			outputPath,
			resolved,
		)
	if err != nil {
		return nil, err
	}
	compatibility, err :=
		buildnative.LoadAndValidateIntelArtifactCompatibilityForCapturedHost(
			outputPath,
			evidence,
		)
	if err != nil {
		return nil, err
	}
	if compatibility.ReceiptPath() != receiptPath {
		return nil, fmt.Errorf(
			"compiler: validated compatibility receipt path %q does not match written path %q",
			compatibility.ReceiptPath(),
			receiptPath,
		)
	}
	fingerprint, err := compatibility.HostSnapshotSHA256()
	if err != nil {
		return nil, err
	}
	manifest, err := compatibility.Manifest()
	if err != nil {
		return nil, err
	}
	receiptDigest, err := compatibility.ReceiptSHA256()
	if err != nil {
		return nil, err
	}
	stats.IntelArtifactCompatibilityReceiptPath = receiptPath
	stats.IntelArtifactCompatibilityReceiptSHA256 = receiptDigest
	stats.IntelHostCPUIDSnapshotSHA256 = fingerprint
	stats.NativeArtifactSHA256 = manifest.ArtifactSHA256
	if err := compatibility.ValidateBuildStats(stats); err != nil {
		return nil, err
	}
	return stats, nil
}

func resolveExecutableBuildTarget(
	inputPath, outputPath, target string,
	opt BuildOptions,
) (nativeBuildTarget, bool, *BuildStats, error) {
	tgt, err := ctarget.Parse(target)
	if err != nil {
		return nativeBuildTarget{}, false, nil, err
	}
	if err := opt.ValidateNativeLinkOptions(); err != nil {
		return nativeBuildTarget{}, false, nil, err
	}
	if tgt.Arch == ctarget.ArchARM64 {
		stats, err := buildARM64(inputPath, outputPath, tgt, opt)
		return nativeBuildTarget{}, true, stats, err
	}
	if tgt.OS == ctarget.OSFreestanding || opt.Freestanding {
		stats, err := buildFreestanding(inputPath, outputPath, tgt, opt)
		return nativeBuildTarget{}, true, stats, err
	}
	if opt.KernelReturnThunk {
		return nativeBuildTarget{}, false, nil, fmt.Errorf("kernel return thunks need freestanding")
	}
	if opt.Emit == EmitBinary || opt.CodeModel != "" || opt.NoSSE {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"--emit bin, --code-model and --no-sse require a freestanding build",
		)
	}
	if opt.UsesSystemLinker() && !ctarget.HasNativeCABI(tgt.Triple) {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"system linking is unavailable for %s", tgt.Triple,
		)
	}
	if tgt.Triple != "linux-x64" && (opt.LinkerScript != "" ||
		opt.UsesSystemLinker() && opt.Emit == EmitExe && opt.NoStdlib) {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"linker scripts and CRT-free executable startup require linux-x64",
		)
	}
	if err := validateRuntimeHeapTelemetryBuildOptions(tgt, opt); err != nil {
		return nativeBuildTarget{}, false, nil, err
	}
	if opt.MemoryRuntimeV2 && tgt.Triple != "linux-x64" {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"memory runtime v2 requires linux-x64, got %s",
			tgt.Triple,
		)
	}
	if opt.MemoryRuntimeV2 && opt.OwnedAllocDropLowering {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"memory runtime v2 conflicts with legacy OwnedAllocDropLowering",
		)
	}
	if opt.DebugInfo && !tgt.SupportsDebugInfo {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"target does not support debug info: %s",
			tgt.Triple,
		)
	}
	if opt.DebugInfo && (opt.InterfaceOnly || opt.Emit != EmitExe || opt.UsesSystemLinker()) {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"debug info requires a Linux x64 executable built with the internal linker",
		)
	}
	if opt.Optimization.Effective(opt.ReleaseOptimize) != OptimizeNone &&
		!tgt.SupportsReleaseOptimize {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"target does not support release optimization: %s",
			tgt.Triple,
		)
	}
	if tgt.Triple == "wasm32-wasi" {
		stats, err := buildWASM32WASIWithStatsOpt(inputPath, outputPath, tgt, opt)
		return nativeBuildTarget{}, true, stats, err
	}
	if tgt.Triple == "wasm32-web" {
		stats, err := buildWASM32WEBWithStatsOpt(inputPath, outputPath, tgt, opt)
		return nativeBuildTarget{}, true, stats, err
	}
	switch opt.Emit {
	case EmitExe:
		if ctarget.IsBuildOnlyTarget(tgt.Triple) && tgt.Triple != "linux-x32" &&
			tgt.Triple != "linux-x86" {
			reason := tgt.UnsupportedReason
			if reason == "" {
				reason = "executable support is not implemented yet"
			}
			return nativeBuildTarget{}, false, nil, fmt.Errorf(
				"target backend not implemented: %s (%s)",
				tgt.Triple,
				reason,
			)
		}
	case EmitObject, EmitLibrary, EmitNativeObject, EmitStaticLib, EmitSharedLib:
		stats, err := buildObjectFileWithStatsOpt(inputPath, outputPath, tgt, opt)
		return nativeBuildTarget{}, true, stats, err
	default:
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"unsupported emit mode: %d",
			opt.Emit,
		)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		return nativeBuildTarget{}, false, nil, fmt.Errorf(
			"unsupported target: %s",
			tgt.Triple,
		)
	}
	if tgt.Triple == "linux-x64" && !opt.NoPIE {
		backend.link = func(output string, objects []*Object, main string) error {
			return buildnative.LinkLinuxX64Userland(output, objects, main, true)
		}
	}
	native := nativeBuildTarget{
		target:  tgt,
		triple:  tgt.Triple,
		backend: backend,
	}
	if err := configureNativeBuildTargetCodegen(&native, opt); err != nil {
		return nativeBuildTarget{}, false, nil, err
	}
	return native, false, nil, nil
}

func configureNativeBuildTargetCodegen(
	native *nativeBuildTarget,
	opt BuildOptions,
) error {
	if native == nil {
		return fmt.Errorf("compiler: missing native build target")
	}
	if native.backend.codegen == nil {
		return fmt.Errorf("compiler: native target %q has no codegen backend", native.triple)
	}
	selection := native.selection
	var err error
	if selection.TargetTriple() == "" {
		selection, err = nativeCodegenSelectionForTarget(native.target, opt)
	} else {
		selection, err = selection.WithBuildOptions(opt)
	}
	if err != nil {
		return err
	}
	native.selection = selection
	native.codegen = native.backend.codegen(selection.Options())
	return nil
}

func nativeCodegenForTarget(
	tgt ctarget.Target,
	opt BuildOptions,
) (nativeCodegenFunc, error) {
	return buildnative.CodegenForTarget(tgt, opt)
}

func nativeExecutableBackendForTarget(
	tgt ctarget.Target,
) (nativeExecutableBackend, bool) {
	backend, ok := buildnative.ExecutableBackendForTarget(tgt)
	if !ok {
		return nativeExecutableBackend{}, false
	}
	return rootNativeExecutableBackend(backend), true
}

func nativeCodegenOptions(opt BuildOptions) x64.CodegenOptions {
	return buildnative.CodegenOptions(opt)
}

func nativeCodegenOptionsForTarget(
	tgt ctarget.Target,
	opt BuildOptions,
) x64.CodegenOptions {
	return buildnative.CodegenOptionsForTarget(tgt, opt)
}

func nativeCodegenSelectionForTarget(
	tgt ctarget.Target,
	opt BuildOptions,
) (buildnative.CodegenSelection, error) {
	return buildnative.CodegenSelectionForTarget(tgt, opt)
}

func validateRuntimeHeapTelemetryBuildOptions(
	tgt ctarget.Target,
	opt BuildOptions,
) error {
	return buildnative.ValidateRuntimeHeapTelemetryBuildOptions(tgt, opt)
}

func runtimeHeapTelemetryActorDomainsForBuild(
	native nativeBuildTarget,
	opt BuildOptions,
	checked *semantics.CheckedProgram,
) (bool, error) {
	if !opt.EmitRuntimeHeapTelemetry || native.triple != "linux-x64" ||
		opt.RuntimeObjectPath != "" {
		return false, nil
	}
	actorsUsed, _, actorSpawnCount, err := collectActorEntries(checked)
	if err != nil {
		return false, err
	}
	actorStateUsed := collectActorStateRuntimeUsage(checked)
	actorRuntimeUsed, _ := collectActorRuntimeUsagePosition(checked)
	actorSystemReceiveUsed, _ := collectActorSystemReceiveRuntimeUsagePosition(checked)
	if !actorsUsed && !actorRuntimeUsed && !actorSystemReceiveUsed && !actorStateUsed {
		return false, nil
	}
	typedTasksUsed, typedTaskMaxSlots := collectTypedTaskRuntimeUsage(checked)
	netRuntimeUsage := collectNetRuntimeUsageProfile(checked)
	distributedActorsUsed, _ := collectDistributedActorRuntimeUsagePosition(checked)
	mode, err := selectRuntimeModeForNativeTarget(
		native.triple,
		opt.Runtime,
		runtimeUsageProfile{
			actorSystemReceiveUsed: actorSystemReceiveUsed,
			actorStateUsed:         actorStateUsed,
			tasksUsed:              collectTaskRuntimeUsage(checked),
			taskGroupsUsed:         collectTaskGroupRuntimeUsage(checked),
			typedTasksUsed:         typedTasksUsed,
			typedTaskMaxSlots:      typedTaskMaxSlots,
			timeRuntimeUsed:        collectTimeRuntimeUsage(checked),
			filesystemUsed:         collectFilesystemRuntimeUsage(checked),
			netUsed:                netRuntimeUsage.used,
			netRuntimeSymbols:      netRuntimeUsage.requiredSymbols(),
			surfaceUsed:            collectSurfaceRuntimeUsage(checked),
			distributedActorsUsed:  distributedActorsUsed,
			actorSpawnCount:        actorSpawnCount,
		},
	)
	if err != nil {
		return false, err
	}
	return mode == RuntimeBuiltin, nil
}

func nativeExecutableBackends() map[ctarget.OS]nativeExecutableBackend {
	backends := buildnative.ExecutableBackends()
	out := make(map[ctarget.OS]nativeExecutableBackend, len(backends))
	for os, backend := range backends {
		out[os] = rootNativeExecutableBackend(backend)
	}
	return out
}

func nativeLinuxX32ExecutableBackend() nativeExecutableBackend {
	return rootNativeExecutableBackend(buildnative.LinuxX32ExecutableBackend())
}

func nativeLinuxX86ExecutableBackend() nativeExecutableBackend {
	return rootNativeExecutableBackend(buildnative.LinuxX86ExecutableBackend())
}

func rootNativeExecutableBackend(
	backend buildnative.ExecutableBackend,
) nativeExecutableBackend {
	return nativeExecutableBackend{
		name:         backend.Name,
		os:           backend.OS,
		format:       backend.Format,
		codegen:      backend.Codegen,
		link:         backend.Link,
		actorRuntime: backend.ActorRuntime,
	}
}

func buildNativeExecutableBackend(
	backend nativeExecutableBackend,
) buildnative.ExecutableBackend {
	return buildnative.ExecutableBackend{
		Name:         backend.name,
		OS:           backend.os,
		Format:       backend.format,
		Codegen:      backend.codegen,
		Link:         backend.link,
		ActorRuntime: backend.actorRuntime,
	}
}

func loadCheckedBuildWorld(
	inputPath string,
	opt BuildOptions,
	requireMain bool,
	target string,
) (checkedBuildWorld, error) {
	return loadCheckedBuildWorldProfiled(inputPath, opt, requireMain, target, nil)
}

func loadCheckedBuildWorldProfiled(
	inputPath string,
	opt BuildOptions,
	requireMain bool,
	target string,
	profiler *compilerPhaseProfiler,
) (checkedBuildWorld, error) {
	world, err := loadWorldForBuild(inputPath, opt)
	if err != nil {
		return checkedBuildWorld{}, err
	}
	if err := validateTargetExportedFFIAST(world, target); err != nil {
		return checkedBuildWorld{}, err
	}
	if profiler != nil {
		profiler.capture(
			"source_loading_parsing",
			withRetainedCompilerStateCounts(
				compilerPhaseProfileCounts{ModuleCount: len(world.ByModule)},
				world,
				nil,
			),
		)
	}
	checkOptions := semanticsCheckOptionsForTarget(requireMain, target)
	autoMemoryRuntimeRoute := autoMemoryRuntimeNone
	var collectionProduct *autoCollectionSourceProductV3
	if autoMemoryRuntimeV2WorldEligible(world, opt, requireMain, target) {
		autoMemoryRuntimeRoute = autoMemoryRuntimeOrdinary
	} else if collectionProduct = captureAutoCollectionSourceProductV3(
		world, opt, requireMain, target,
	); collectionProduct != nil {
		autoMemoryRuntimeRoute = autoMemoryRuntimeOrdinary
	} else if autoIslandClosedSourceProductEligibleV2(world, opt, requireMain, target) {
		autoMemoryRuntimeRoute = autoMemoryRuntimeIslandClosedV2
	}
	var closedIslandSourceSnapshot *autoIslandClosedSourceSnapshotV2
	var explicitIslandStaticSourceSnapshot *explicitIslandStaticSourceSnapshotV2
	if autoMemoryRuntimeRoute == autoMemoryRuntimeIslandClosedV2 {
		closedIslandSourceSnapshot, err = captureAutoIslandClosedSourceSnapshotV2(world, opt)
		if err != nil {
			return checkedBuildWorld{}, err
		}
	} else if target == "linux-x64" && requireMain &&
		explicitIslandStaticSourceEligibleV2(world, opt) {
		explicitIslandStaticSourceSnapshot, err = captureExplicitIslandStaticSourceSnapshotV2(world, opt)
		if err != nil {
			return checkedBuildWorld{}, err
		}
	}
	checkOptions.CanonicalAggregateReleaseV1 =
		(opt.MemoryRuntimeV2 || autoMemoryRuntimeRoute != autoMemoryRuntimeNone) && target == "linux-x64"
	// opt.MemoryRuntimeV2 is still the caller's explicit choice here: the
	// build sets it for an auto route only after this check. Only that choice
	// admits the conditional consume join release (decision D-02a).
	checkOptions.ExplicitMemoryRuntimeV2 = opt.MemoryRuntimeV2 && target == "linux-x64"
	checkOptions.StackfulAwait = runtimeabi.HasNativeActorAsync(target) && opt.Emit == EmitExe &&
		!opt.InterfaceOnly && !opt.Freestanding && opt.RuntimeObjectPath == "" &&
		(opt.Runtime == RuntimeAuto || opt.Runtime == RuntimeBuiltin)
	checkOptions.PlanCollectionFieldResultsV1 = checkOptions.ExplicitMemoryRuntimeV2 &&
		opt.Emit == EmitExe && !opt.InterfaceOnly
	checked, err := semantics.CheckWorldOpt(world, checkOptions)
	if err != nil {
		return checkedBuildWorld{}, err
	}
	if collectionProduct != nil {
		if err := validateAutoCollectionCheckedSourceProductV3(collectionProduct, checked); err != nil {
			return checkedBuildWorld{}, err
		}
	}
	if profiler != nil {
		profiler.capture(
			"semantic_analysis",
			withRetainedCompilerStateCounts(
				compilerPhaseProfileCounts{
					ModuleCount:     len(world.ByModule),
					IRFunctionCount: len(checked.Funcs),
				},
				world,
				checked,
			),
		)
	}
	return checkedBuildWorld{
		world: world, checked: checked,
		autoMemoryRuntimeRoute:             autoMemoryRuntimeRoute,
		closedIslandSourceSnapshot:         closedIslandSourceSnapshot,
		explicitIslandStaticSourceSnapshot: explicitIslandStaticSourceSnapshot,
	}, nil
}

// Auto admits only a closed source-module product whose complete call graph
// is visible before semantic checking. Unknown features keep the legacy path.
// The final object check independently rejects a mistaken classification.
func autoMemoryRuntimeV2WorldEligible(
	world *World,
	opt BuildOptions,
	requireMain bool,
	target string,
) bool {
	return autoMemoryRuntimeV2WorldEligibleWithCollectionV3(world, opt, requireMain, target, nil)
}

func autoMemoryRuntimeV2WorldEligibleWithCollectionV3(
	world *World,
	opt BuildOptions,
	requireMain bool,
	target string,
	collectionProduct *autoCollectionSourceProductV3,
) bool {
	if target != "linux-x64" || opt.Emit != EmitExe || !requireMain ||
		opt.InterfaceOnly || opt.MemoryRuntimePolicy != MemoryRuntimeAuto ||
		opt.MemoryRuntimeV2 || opt.OwnedAllocDropLowering ||
		opt.PhysicalOwnerTokenABI || opt.InheritedMemoryCallABIV3 ||
		opt.Runtime != RuntimeAuto || opt.RuntimeObjectPath != "" ||
		opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" ||
		opt.SurfaceHostRequired || opt.SurfaceInspectorEnabled ||
		opt.EmitRuntimeHeapTelemetry || len(opt.LinkObjectPaths) != 0 ||
		world == nil || len(world.Files) == 0 ||
		len(world.ByModule) != len(world.Files) {
		return false
	}
	if len(world.Files) > 1 &&
		(world.EntryModule == "" || world.Files[0] == nil ||
			world.Files[0].Module != world.EntryModule) {
		return false
	}
	declarations := make(map[string]bool)
	importsByModule := make(map[string]map[string]string, len(world.Files))
	seen := make(map[string]bool, len(world.Files))
	for _, file := range world.Files {
		if file == nil || seen[file.Module] ||
			world.ByModule[file.Module] != file ||
			world.InterfaceModules[file.Module] || file.InterfaceHash != "" ||
			len(file.Actors) != 0 || len(file.Capsules) != 0 ||
			len(file.States) != 0 || len(file.Views) != 0 ||
			len(file.Protocols) != 0 || len(file.Extensions) != 0 ||
			len(file.Impls) != 0 || len(file.Globals) != 0 ||
			len(file.Tests) != 0 || len(file.Funcs) == 0 {
			return false
		}
		seen[file.Module] = true
		if len(world.Files) > 1 && file.Module == "" {
			return false
		}
		for _, fn := range file.Funcs {
			if fn == nil {
				return false
			}
		}
		for _, declaration := range file.Structs {
			if declaration == nil || declaration.Repr == frontend.StructReprC {
				return false
			}
		}
		for _, declaration := range file.Enums {
			if declaration == nil {
				return false
			}
		}
		imports, err := semanticsworld.CollectImportAliases(file)
		if err != nil {
			return false
		}
		importsByModule[file.Module] = imports
		for _, imp := range file.Imports {
			if imp.Path == "" || world.ByModule[imp.Path] == nil ||
				world.InterfaceModules[imp.Path] {
				return false
			}
		}
		for _, fn := range file.Funcs {
			if fn == nil || fn.Name == "" || strings.Contains(fn.Name, ".") ||
				fn.Async || fn.Synthetic || fn.Closure ||
				fn.ExportName != "" || fn.SurfaceTextIntrinsic != "" ||
				fn.ExtensionOf != "" || len(fn.TypeParams) != 0 ||
				len(fn.TypeParamBounds) != 0 ||
				len(fn.SemanticClauses) != 0 {
				return false
			}
			if _, builtin := semantics.ResolveBuiltinAlias(fn.Name); builtin {
				return false
			}
			fullName := semanticsworld.QualifyName(file.Module, fn.Name)
			if strings.HasPrefix(fullName, "core.") ||
				strings.HasPrefix(fullName, "__method.") || declarations[fullName] {
				return false
			}
			for _, effect := range fn.Uses {
				if effect != "alloc" && effect != "mem" {
					return false
				}
			}
			declarations[fullName] = true
		}
	}
	for _, file := range world.Files {
		for _, fn := range file.Funcs {
			names := autoMemoryRuntimeV2CallNames{
				declarations:       declarations,
				bound:              make(map[string]bool),
				module:             file.Module,
				imports:            importsByModule[file.Module],
				collectionProduct:  collectionProduct,
				collectionFunction: fn,
			}
			for _, param := range fn.Params {
				names.bound[param.Name] = true
			}
			// The first walk collects bindings from every nested scope. The
			// second checks calls against the complete set.
			if !autoMemoryRuntimeV2StmtsEligible(fn.Body, names) ||
				!autoMemoryRuntimeV2StmtsEligible(fn.Body, names) {
				return false
			}
		}
	}
	return true
}

// AutoIslandStandalone is a separate, deliberately small source proof. It
// accepts one scoped Island in a closed, source-only main. The type checker
// still owns effect, region, and ownership diagnostics; this shape only
// selects that canonical lane before checking begins.
func autoIslandStandaloneWorldEligible(
	world *World,
	opt BuildOptions,
	requireMain bool,
	target string,
) bool {
	return opt.MemoryRuntimePolicy == MemoryRuntimeAuto &&
		!opt.MemoryRuntimeV2 &&
		islandStandaloneLiteralShapeEligibleV2(world, opt, requireMain, target)
}

// The exact one-Island literal shape is independent of how the caller chose
// V2. Auto and explicit routes apply separate policy and receipt checks.
func islandStandaloneLiteralShapeEligibleV2(
	world *World,
	opt BuildOptions,
	requireMain bool,
	target string,
) bool {
	if target != "linux-x64" || opt.Emit != EmitExe || !requireMain ||
		opt.InterfaceOnly || opt.OwnedAllocDropLowering ||
		opt.PhysicalOwnerTokenABI || opt.InheritedMemoryCallABIV3 ||
		opt.Runtime != RuntimeAuto || opt.RuntimeObjectPath != "" ||
		opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" ||
		opt.SurfaceHostRequired || opt.SurfaceInspectorEnabled ||
		opt.EmitRuntimeHeapTelemetry || len(opt.LinkObjectPaths) != 0 ||
		world == nil || len(world.Files) != 1 || len(world.ByModule) != 1 {
		return false
	}
	file := world.Files[0]
	if file == nil || world.ByModule[file.Module] != file ||
		len(world.InterfaceModules) != 0 || file.InterfaceHash != "" ||
		(world.EntryModule != "" && world.EntryModule != file.Module) ||
		len(file.Imports) != 0 || len(file.Actors) != 0 ||
		len(file.Capsules) != 0 || len(file.States) != 0 ||
		len(file.Views) != 0 || len(file.Protocols) != 0 ||
		len(file.Extensions) != 0 || len(file.Impls) != 0 ||
		len(file.Globals) != 0 || len(file.Tests) != 0 ||
		len(file.Structs) != 0 || len(file.Enums) != 0 ||
		len(file.Funcs) != 1 {
		return false
	}
	fn := file.Funcs[0]
	if fn == nil || fn.Name != "main" || fn.Async || fn.Synthetic ||
		fn.Closure || fn.ExportName != "" || fn.SurfaceTextIntrinsic != "" ||
		fn.ExtensionOf != "" || len(fn.TypeParams) != 0 ||
		len(fn.TypeParamBounds) != 0 || len(fn.SemanticClauses) != 0 ||
		len(fn.Params) != 0 || fn.HasThrows || fn.ReturnOwnership != "" ||
		fn.ReturnType.Kind != frontend.TypeRefNamed ||
		fn.ReturnType.Name != "Int" || len(fn.Uses) != 3 ||
		len(fn.Body) != 2 {
		return false
	}
	effects := make(map[string]bool, 3)
	for _, effect := range fn.Uses {
		if effects[effect] {
			return false
		}
		effects[effect] = true
	}
	if !effects["alloc"] || !effects["islands"] || !effects["mem"] {
		return false
	}
	island, ok := fn.Body[0].(*frontend.IslandStmt)
	if !ok || island.Name == "" || island.Name == "core" ||
		len(island.Body) != 2 {
		return false
	}
	capacity, ok := island.Size.(*frontend.NumberExpr)
	if !ok || capacity.Literal.MagnitudeU64 == 0 ||
		capacity.Literal.MagnitudeU64 > 1<<20 {
		return false
	}
	binding, ok := island.Body[0].(*frontend.LetStmt)
	if !ok || binding.Name == "" || binding.Name == "core" ||
		binding.Name == island.Name || binding.Type.Kind != frontend.TypeRefSlice ||
		binding.Type.Elem == nil ||
		binding.Type.Elem.Kind != frontend.TypeRefNamed {
		return false
	}
	makeCall, ok := binding.Value.(*frontend.CallExpr)
	if !ok || len(makeCall.TypeArgs) != 0 || len(makeCall.ArgLabels) != 0 ||
		len(makeCall.Args) != 2 {
		return false
	}
	var element string
	var elementBytes uint64
	switch makeCall.Name {
	case "core.island_make_u8":
		element, elementBytes = "u8", 1
	case "core.island_make_u16":
		element, elementBytes = "u16", 2
	case "core.island_make_i32":
		element, elementBytes = "i32", 4
	case "core.island_make_bool":
		element, elementBytes = "bool", 1
	default:
		return false
	}
	if binding.Type.Elem.Name != element {
		return false
	}
	owner, ok := makeCall.Args[0].(*frontend.IdentExpr)
	if !ok || owner.Name != island.Name {
		return false
	}
	length, ok := makeCall.Args[1].(*frontend.NumberExpr)
	if !ok || length.Literal.MagnitudeU64 == 0 ||
		length.Literal.MagnitudeU64 > capacity.Literal.MagnitudeU64/elementBytes {
		return false
	}
	drop, ok := island.Body[1].(*frontend.DropStmt)
	if !ok {
		return false
	}
	dropped, ok := drop.Value.(*frontend.IdentExpr)
	if !ok || dropped.Name != island.Name {
		return false
	}
	returned, ok := fn.Body[1].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	zero, ok := returned.Value.(*frontend.NumberExpr)
	return ok && zero.Literal.MagnitudeU64 == 0
}

type autoMemoryRuntimeV2CallNames struct {
	declarations       map[string]bool
	bound              map[string]bool
	module             string
	imports            map[string]string
	collectionProduct  *autoCollectionSourceProductV3
	collectionFunction *frontend.FuncDecl
}

func autoMemoryRuntimeV2StmtsEligible(
	stmts []frontend.Stmt,
	locals autoMemoryRuntimeV2CallNames,
) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.PrintStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
				return false
			}
		case *frontend.ReturnStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
				return false
			}
		case *frontend.ThrowStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
				return false
			}
		case *frontend.DeferStmt:
			if !autoMemoryRuntimeV2StmtsEligible(value.Body, locals) {
				return false
			}
		case *frontend.LetStmt:
			locals.bound[value.Name] = true
			if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
				return false
			}
		case *frontend.AssignStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Target, locals) ||
				!autoMemoryRuntimeV2ExprEligible(value.Value, locals) ||
				!autoMemoryRuntimeV2ExprEligible(value.CompoundValue, locals) {
				return false
			}
		case *frontend.IfStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Cond, locals) ||
				!autoMemoryRuntimeV2StmtsEligible(value.Then, locals) ||
				!autoMemoryRuntimeV2StmtsEligible(value.Else, locals) {
				return false
			}
		case *frontend.IfLetStmt:
			locals.bound[value.Name] = true
			if !autoMemoryRuntimeV2PatternBindings(value.Pattern, locals.bound) {
				return false
			}
			if !autoMemoryRuntimeV2ExprEligible(value.Pattern, locals) ||
				!autoMemoryRuntimeV2ExprEligible(value.Value, locals) ||
				!autoMemoryRuntimeV2StmtsEligible(value.Then, locals) ||
				!autoMemoryRuntimeV2StmtsEligible(value.Else, locals) {
				return false
			}
		case *frontend.WhileStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Cond, locals) ||
				!autoMemoryRuntimeV2StmtsEligible(value.Body, locals) {
				return false
			}
		case *frontend.ForRangeStmt:
			locals.bound[value.Name] = true
			if !autoMemoryRuntimeV2ExprEligible(value.Start, locals) ||
				!autoMemoryRuntimeV2ExprEligible(value.End, locals) ||
				!autoMemoryRuntimeV2ExprEligible(value.Iterable, locals) ||
				!autoMemoryRuntimeV2StmtsEligible(value.Body, locals) {
				return false
			}
		case *frontend.MatchStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
				return false
			}
			for _, arm := range value.Cases {
				if !autoMemoryRuntimeV2PatternBindings(arm.Pattern, locals.bound) {
					return false
				}
				if !autoMemoryRuntimeV2ExprEligible(arm.Pattern, locals) ||
					!autoMemoryRuntimeV2ExprEligible(arm.Guard, locals) ||
					!autoMemoryRuntimeV2StmtsEligible(arm.Body, locals) {
					return false
				}
			}
		case *frontend.FreeStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
				return false
			}
		case *frontend.DropStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
				return false
			}
		case *frontend.ExprStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Expr, locals) {
				return false
			}
		case *frontend.ExpectStmt:
			if !autoMemoryRuntimeV2ExprEligible(value.Cond, locals) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
		case *frontend.UnsafeStmt, *frontend.IslandStmt:
			return false
		default:
			return false
		}
	}
	return true
}

func autoMemoryRuntimeV2ExprEligible(expr frontend.Expr, locals autoMemoryRuntimeV2CallNames) bool {
	switch value := expr.(type) {
	case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.SomePatternExpr,
		*frontend.EnumCasePatternExpr, *frontend.IdentExpr,
		*frontend.StringLitExpr:
		return true
	case *frontend.BinaryExpr:
		return autoMemoryRuntimeV2ExprEligible(value.Left, locals) &&
			autoMemoryRuntimeV2ExprEligible(value.Right, locals)
	case *frontend.UnaryExpr:
		return autoMemoryRuntimeV2ExprEligible(value.X, locals)
	case *frontend.TryExpr:
		return autoMemoryRuntimeV2ExprEligible(value.X, locals)
	case *frontend.CallExpr:
		if len(value.TypeArgs) != 0 {
			if !autoCollectionNewCallEligibleV3(value, locals) {
				return false
			}
		} else if !autoMemoryRuntimeV2CallEligible(value, locals) {
			return false
		}
		for _, arg := range value.Args {
			if !autoMemoryRuntimeV2ExprEligible(arg, locals) {
				return false
			}
		}
		return true
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !autoMemoryRuntimeV2ExprEligible(field.Value, locals) {
				return false
			}
		}
		return true
	case *frontend.FieldAccessExpr:
		return autoMemoryRuntimeV2ExprEligible(value.Base, locals)
	case *frontend.IndexExpr:
		return autoMemoryRuntimeV2ExprEligible(value.Base, locals) &&
			autoMemoryRuntimeV2ExprEligible(value.Index, locals)
	case *frontend.MatchExpr:
		if !autoMemoryRuntimeV2ExprEligible(value.Value, locals) {
			return false
		}
		for _, arm := range value.Cases {
			if !autoMemoryRuntimeV2PatternBindings(arm.Pattern, locals.bound) {
				return false
			}
			if !autoMemoryRuntimeV2ExprEligible(arm.Pattern, locals) ||
				!autoMemoryRuntimeV2ExprEligible(arm.Guard, locals) ||
				!autoMemoryRuntimeV2ExprEligible(arm.Value, locals) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		if !autoMemoryRuntimeV2ExprEligible(value.Call, locals) {
			return false
		}
		for _, arm := range value.Cases {
			if !autoMemoryRuntimeV2PatternBindings(arm.Pattern, locals.bound) {
				return false
			}
			if !autoMemoryRuntimeV2ExprEligible(arm.Pattern, locals) ||
				!autoMemoryRuntimeV2ExprEligible(arm.Guard, locals) ||
				!autoMemoryRuntimeV2ExprEligible(arm.Value, locals) {
				return false
			}
		}
		return true
	default:
		// Await, closures, and new syntax need separate product proof.
		return false
	}
}

func autoMemoryRuntimeV2PatternBindings(pattern frontend.Expr, bound map[string]bool) bool {
	switch value := pattern.(type) {
	case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.StringLitExpr:
		return true
	case *frontend.IdentExpr:
		bound[value.Name] = true
		return true
	case *frontend.SomePatternExpr:
		bound[value.Name] = true
		return true
	case *frontend.EnumCasePatternExpr:
		for _, name := range value.Bindings {
			bound[name] = true
		}
		return true
	default:
		return false
	}
}

func autoMemoryRuntimeV2CallEligible(
	call *frontend.CallExpr,
	locals autoMemoryRuntimeV2CallNames,
) bool {
	root := call.Name
	if dot := strings.IndexByte(root, '.'); dot >= 0 {
		root = root[:dot]
	}
	if locals.bound[call.Name] || locals.bound[root] {
		return false
	}
	switch call.Name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool",
		"core.slice_copy_u8", "core.slice_copy_u16", "core.slice_copy_i32",
		"core.slice_copy_bool":
		return locals.imports["core"] == ""
	case "__method.copy":
		// A literal String has the built-in copy method. The source checker
		// must see this case so Auto cannot bypass canonical ownership errors.
		if len(call.Args) != 1 {
			return false
		}
		_, literal := call.Args[0].(*frontend.StringLitExpr)
		return literal && locals.imports["__method"] == ""
	}
	if _, builtin := semantics.ResolveBuiltinAlias(call.Name); builtin {
		return false
	}
	resolved, err := semanticsworld.ResolveKnownCallName(
		call.Name,
		func(name string) bool { return locals.declarations[name] },
		locals.module, locals.imports, call.At,
	)
	return err == nil && locals.declarations[resolved]
}

func semanticsCheckOptionsForTarget(
	requireMain bool,
	target string,
) semantics.CheckOptions {
	ilp32 := target == "linux-x86" || target == "linux-x32" || target == "i386-freestanding"
	return semantics.CheckOptions{
		RequireMain:              requireMain,
		EnableILP32NativeScalars: ilp32,
		TargetTriple:             target,
	}
}

func withRetainedCompilerStateCounts(
	counts compilerPhaseProfileCounts,
	world *World,
	checked *semantics.CheckedProgram,
) compilerPhaseProfileCounts {
	counts.SetSourceFileCount = true
	counts.SetCheckedFunctionCount = true
	counts.SetCheckedTypeCount = true
	if world != nil {
		counts.SourceFileCount = len(world.Files)
	}
	if checked != nil {
		counts.CheckedFunctionCount = len(checked.Funcs)
		counts.CheckedTypeCount = len(checked.Types)
	}
	return counts
}

func prepareLinkedObjects(
	world *World,
	checked *semantics.CheckedProgram,
	paths []string,
	target string,
) ([]linkedObject, error) {
	linkedObjects, err := readLinkObjects(paths, target)
	if err != nil {
		return nil, err
	}
	if err := validateInterfaceImplementationProviders(world, checked, linkedObjects); err != nil {
		return nil, err
	}
	return linkedObjects, nil
}

func buildMemoryStateForTarget(
	checked *semantics.CheckedProgram,
	target string,
	buildOptions ...BuildOptions,
) (*memorypipeline.State, error) {
	opt := BuildOptions{}
	if len(buildOptions) > 0 {
		opt = buildOptions[0]
	}
	planOptions := allocationPlanOptionsForBuild(target, opt)
	return memorypipeline.Build(checked, memorypipeline.Options{
		Target:    target,
		AllocPlan: planOptions,
	})
}

func allocationPlanOptionsForBuild(target string, opt BuildOptions) allocplan.Options {
	planOptions := allocationPlanOptionsForTarget(target)
	if opt.MemoryRuntimeV2 {
		planOptions.EnableStackLowering = false
		planOptions.EnableSmallHeapRuntime = false
		planOptions.EnableRegionPlanning = false
		planOptions.EnableRegionLowering = false
	}
	return planOptions
}

func lowerMemoryStateForBuild(
	checked *semantics.CheckedProgram,
	state *memorypipeline.State,
	target string,
	opt BuildOptions,
	prepared *lower.ProgramResult,
) (*lower.ProgramResult, error) {
	result, _, err := lowerMemoryStateForBuildWithSummaryCache(checked, state, target, opt, prepared, nil, nil)
	return result, err
}

// refuseLoopCurrentOwnerSelectedOutputV1 keeps the selected object path closed
// independently of the fresh IR and final-validation route. A private State
// latch still refuses when mutable public rows have been removed.
func refuseLoopCurrentOwnerSelectedOutputV1(
	checked *semantics.CheckedProgram,
	state *memorypipeline.State,
) error {
	if checked != nil {
		for _, fn := range checked.Funcs {
			if semantics.CheckedLoopCurrentOwnerRefusalShapeV1(fn, checked.Types) {
				return fmt.Errorf("compiler: loop current owner selected output remains unavailable")
			}
		}
	}
	if state != nil {
		if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err != nil {
			return fmt.Errorf("compiler: %w", err)
		}
		if state.Plan != nil && len(state.Plan.LoopCurrentOwnerPhysicalV1) != 0 {
			return fmt.Errorf("compiler: loop current owner selected output remains unavailable")
		}
	}
	return nil
}

func checkedLoopCurrentOwnerFacadeShapeV1(checked *semantics.CheckedProgram) bool {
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

func requireExplicitLoopCurrentOwnerPolicyV1(
	checked *semantics.CheckedProgram,
	requestedExplicitMemoryRuntimeV2 bool,
) error {
	if checkedLoopCurrentOwnerFacadeShapeV1(checked) &&
		!requestedExplicitMemoryRuntimeV2 {
		return fmt.Errorf("compiler: loop current owner requires explicit MemoryRuntimeV2 policy")
	}
	return nil
}

package driver

import (
	"fmt"
	"slices"
	"strings"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/driver/buildlink"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/link/linker/linkcore"
	"tetra_language/compiler/runtime/actorsrt"
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/buildruntime/scalarrt"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/runtime/runtimeobjecttrust"
	"tetra_language/compiler/sema/semantics"
	ctarget "tetra_language/compiler/target"
)

func attestCompilerGeneratedNativeObject(
	native nativeBuildTarget,
	obj *Object,
) error {
	if obj == nil {
		return fmt.Errorf("compiler: missing generated native object")
	}
	if err := native.selection.ValidateForTarget(native.target); err != nil {
		return err
	}
	if obj.Target != "" && obj.Target != native.triple {
		return fmt.Errorf(
			"compiler: generated native object target %q does not match selection target %q",
			obj.Target,
			native.triple,
		)
	}
	want := native.selection.CacheDiscriminator()
	if obj.CodegenCacheVariant != "" && obj.CodegenCacheVariant != want {
		return fmt.Errorf(
			"compiler: generated native object codegen variant %q does not match selection %q",
			obj.CodegenCacheVariant,
			want,
		)
	}
	if err := x64.ValidatePersistedEmittedISARequirement(
		obj.EmittedISARequirement,
		want,
	); err != nil {
		return fmt.Errorf("compiler: generated native object emitted ISA requirement: %w", err)
	}
	obj.CodegenCacheVariant = want
	return nil
}

func normalizeNativeBuildTargetForLink(
	native nativeBuildTarget,
	opt BuildOptions,
) (nativeBuildTarget, error) {
	triple := strings.TrimSpace(native.triple)
	if triple == "" {
		triple = native.target.Triple
	}
	if triple == "" {
		return nativeBuildTarget{}, fmt.Errorf("compiler: missing native target")
	}
	if native.target.Triple == "" {
		target, err := ctarget.Parse(triple)
		if err != nil {
			return nativeBuildTarget{}, err
		}
		native.target = target
	}
	if native.target.Triple != triple {
		return nativeBuildTarget{}, fmt.Errorf(
			"compiler: native target %q does not match triple %q",
			native.target.Triple,
			triple,
		)
	}
	native.triple = triple
	if native.selection.TargetTriple() == "" {
		selection, err := nativeCodegenSelectionForTarget(native.target, opt)
		if err != nil {
			return nativeBuildTarget{}, err
		}
		native.selection = selection
	}
	if err := native.selection.ValidateForTarget(native.target); err != nil {
		return nativeBuildTarget{}, err
	}
	return native, nil
}

func mainUsesInheritedMemoryCallABIV3(
	checked *semantics.CheckedProgram,
	mainName string,
	opt BuildOptions,
) bool {
	if !opt.InheritedMemoryCallABIV3 || checked == nil {
		return false
	}
	sig, ok := checked.FuncSigs[mainName]
	if !ok {
		return false
	}
	for _, effect := range sig.Effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

func linkNativeExecutable(
	outputPath string,
	native nativeBuildTarget,
	opt BuildOptions,
	checked *semantics.CheckedProgram,
	objects []*Object,
	linkedObjects []linkedObject,
	artifactISARequirements ...*string,
) error {
	return linkNativeExecutableWithAutoRoute(
		outputPath, native, opt, checked, objects, linkedObjects,
		autoMemoryRuntimeNone, artifactISARequirements...,
	)
}

func linkNativeExecutableWithAutoRoute(
	outputPath string,
	native nativeBuildTarget,
	opt BuildOptions,
	checked *semantics.CheckedProgram,
	objects []*Object,
	linkedObjects []linkedObject,
	autoRoute autoMemoryRuntimeRoute,
	artifactISARequirements ...*string,
) error {
	return linkNativeExecutableWithAutoRouteAndReceiptV2(
		outputPath, native, opt, checked, objects, linkedObjects,
		autoRoute, nil, artifactISARequirements...,
	)
}

func linkNativeExecutableWithAutoRouteAndReceiptV2(
	outputPath string,
	native nativeBuildTarget,
	opt BuildOptions,
	checked *semantics.CheckedProgram,
	objects []*Object,
	linkedObjects []linkedObject,
	autoRoute autoMemoryRuntimeRoute,
	closedReceipt *autoIslandClosedCheckedSourceReceiptV2,
	artifactISARequirements ...*string,
) error {
	return linkNativeExecutableWithClosedIslandReceiptsV2(
		outputPath, native, opt, checked, objects, linkedObjects,
		autoRoute, closedReceipt, nil, artifactISARequirements...,
	)
}

// The two receipt types retain separate policy identities. A positive
// explicit source classification must reach this function with its receipt;
// failure must not silently select the older V1 writer.
func linkNativeExecutableWithClosedIslandReceiptsV2(
	outputPath string,
	native nativeBuildTarget,
	opt BuildOptions,
	checked *semantics.CheckedProgram,
	objects []*Object,
	linkedObjects []linkedObject,
	autoRoute autoMemoryRuntimeRoute,
	closedReceipt *autoIslandClosedCheckedSourceReceiptV2,
	explicitReceipt *explicitIslandStaticCheckedSourceReceiptV2,
	artifactISARequirements ...*string,
) error {
	if autoRoute == autoMemoryRuntimeIslandClosedV2 && closedReceipt == nil {
		return fmt.Errorf("closed Auto Island source receipt is absent")
	}
	if autoRoute != autoMemoryRuntimeIslandClosedV2 && closedReceipt != nil {
		return fmt.Errorf("closed Auto Island source receipt has a foreign route")
	}
	if explicitReceipt != nil && (autoRoute != autoMemoryRuntimeNone || closedReceipt != nil) {
		return fmt.Errorf("explicit static Island source receipt has a foreign route")
	}
	if len(artifactISARequirements) > 1 {
		return fmt.Errorf("compiler: multiple artifact ISA requirement outputs")
	}
	var artifactISARequirement *string
	if len(artifactISARequirements) == 1 {
		artifactISARequirement = artifactISARequirements[0]
	}
	if opt.UsesSystemLinker() {
		if autoRoute != autoMemoryRuntimeNone || closedReceipt != nil || explicitReceipt != nil ||
			len(linkedObjects) != 0 {
			return fmt.Errorf("the system linker cannot consume authenticated runtime inputs")
		}
		if err := linkNativeCExecutable(outputPath, native, opt, checked, objects); err != nil {
			return err
		}
		if artifactISARequirement != nil {
			*artifactISARequirement = buildnative.NativeArtifactISARequirementOpaque
		}
		return nil
	}
	var err error
	native, err = normalizeNativeBuildTargetForLink(native, opt)
	if err != nil {
		return err
	}
	var closedOrigin *linkcore.ClosedIslandLinkOriginV1
	closedSourceCount := 0
	if autoRoute == autoMemoryRuntimeIslandClosedV2 {
		if native.triple != "linux-x64" || opt.MemoryRuntimePolicy != MemoryRuntimeAuto ||
			!opt.MemoryRuntimeV2 || len(linkedObjects) != 0 {
			return fmt.Errorf("closed Auto Island link has an unproved product")
		}
		sources, err := closedReceipt.sourcePrefixForLinkV2(objects, opt)
		if err != nil {
			return err
		}
		if err := validateAutoIslandClosedSourceObjectClosureV2(objects, opt.IslandsDebug); err != nil {
			return err
		}
		fresh, err := closedReceipt.snapshot.freshWorldV2()
		if err != nil {
			return err
		}
		if autoIslandStandaloneWorldEligible(
			fresh, closedReceipt.snapshot.preOptions, true, "linux-x64",
		) {
			if err := validateAutoIslandStandaloneObjectClosure(objects, opt.IslandsDebug); err != nil {
				return err
			}
		}
		closedOrigin = &linkcore.ClosedIslandLinkOriginV1{Sources: sources}
		closedSourceCount = len(objects)
	} else if explicitReceipt != nil {
		if native.triple != "linux-x64" || opt.MemoryRuntimePolicy != MemoryRuntimeV2 ||
			!opt.MemoryRuntimeV2 || len(linkedObjects) != 0 {
			return fmt.Errorf("explicit static Island link has an unproved product")
		}
		sources, err := explicitReceipt.sourcePrefixForLinkV2(objects, opt)
		if err != nil {
			return err
		}
		if err := validateAutoIslandClosedSourceObjectClosureV2(objects, opt.IslandsDebug); err != nil {
			return err
		}
		fresh, err := explicitReceipt.snapshot.freshWorldV2()
		if err != nil {
			return err
		}
		if islandStandaloneLiteralShapeEligibleV2(
			fresh, explicitReceipt.snapshot.preOptions, true, "linux-x64",
		) {
			if err := validateAutoIslandStandaloneObjectClosure(objects, opt.IslandsDebug); err != nil {
				return err
			}
		}
		closedOrigin = &linkcore.ClosedIslandLinkOriginV1{Sources: sources}
		closedSourceCount = len(objects)
	}
	annotateClosedIslandExplicitSelectionV2(closedOrigin, checked)
	actorsUsed, actorEntries, actorSpawnCount, err := collectActorEntries(checked)
	if err != nil {
		return err
	}
	actorStateUsed, actorStatePos := collectActorStateRuntimeUsagePosition(checked)
	actorRuntimeUsed, actorRuntimePos := collectActorRuntimeUsagePosition(checked)
	runtimeInputs := append(append([]*Object(nil), objects...), linkedObjectObjects(linkedObjects)...)
	stackfulAwait := objectsReferenceRuntimeSymbol(runtimeInputs, runtimeabi.ActorAwaitTurnSymbol)
	waitIO := objectsReferenceRuntimeSymbol(runtimeInputs, runtimeabi.ActorWaitFDSymbol)
	builtinScheduler := opt.Runtime == RuntimeAuto || opt.Runtime == RuntimeBuiltin
	scopedChannels := objectsReferenceRuntimeSymbol(objects, runtimeabi.ActorChannelOpenSymbol) ||
		objectsReferenceRuntimeSymbol(objects, runtimeabi.ActorChannelControlSymbol) ||
		objectsReferenceRuntimeSymbol(objects, runtimeabi.ActorChannelSlotSymbol)
	scopedThreads := scopedChannels ||
		objectsReferenceRuntimeSymbol(objects, runtimeabi.ActorThreadStartSymbol) ||
		objectsReferenceRuntimeSymbol(objects, runtimeabi.ActorThreadJoinSymbol)
	if scopedThreads && (native.triple != "linux-x64" || !opt.MemoryRuntimeV2 ||
		opt.RuntimeObjectPath != "" || opt.SurfaceHostRequired || closedOrigin != nil ||
		!builtinScheduler ||
		len(linkedObjects) != 0 || len(actorEntries) != 1 || stackfulAwait || waitIO ||
		objectsReferenceRuntimeSymbol(runtimeInputs, runtimeabi.ActorFutureStartSymbol) ||
		objectsReferenceRuntimeSymbol(runtimeInputs, runtimeabi.ActorCompactFutureStartSymbol)) {
		return fmt.Errorf("start_thread requires standalone Linux x64 Memory and dedicated workers")
	}
	scopedFutures := false
	for _, object := range runtimeInputs {
		for _, reloc := range object.Relocs {
			if runtimeabi.IsActorFutureSymbol(reloc.Name) {
				scopedFutures = true
				break
			}
		}
		if scopedFutures {
			break
		}
	}
	actorRuntimeUsed = actorRuntimeUsed || stackfulAwait || scopedFutures || waitIO
	actorSystemReceiveUsed, actorSystemReceivePos := collectActorSystemReceiveRuntimeUsagePosition(
		checked,
	)
	tasksUsed, tasksPos := collectTaskRuntimeUsagePosition(checked)
	taskGroupsUsed := collectTaskGroupRuntimeUsage(checked)
	typedTasksUsed, typedTaskMaxSlots := collectTypedTaskRuntimeUsage(checked)
	timeRuntimeUsed, timeRuntimePos := collectTimeRuntimeUsagePosition(checked)
	timeRuntimeUsed = timeRuntimeUsed || scopedFutures || waitIO
	filesystemRuntimeUsed, filesystemRuntimePos := collectFilesystemRuntimeUsagePosition(checked)
	netRuntimeUsage := collectNetRuntimeUsageProfile(checked)
	netRuntimeUsed := netRuntimeUsage.used
	surfaceRuntimeUsed, surfaceRuntimePos := collectSurfaceRuntimeUsagePosition(checked)
	surfaceV2RuntimeUsed, surfaceV2RuntimePos := collectSurfaceV2RuntimeUsagePosition(checked)
	surfaceHostV2RuntimeUsed, surfaceHostV2RuntimePos := collectSurfaceHostV2RuntimeUsagePosition(
		checked,
	)
	surfacePersistentKernelUsed, surfacePersistentKernelPos :=
		collectSurfacePersistentKernelUsagePosition(checked)
	surfaceTextRuntimeUsed := len(checked.SurfacePrivacyTemplatesV1) != 0
	if surfaceTextRuntimeUsed {
		surfacePersistentKernelUsed = true
	}
	surfaceV2TextRuntimeUsed, _ := collectSurfaceV2TextRuntimeUsagePosition(checked)
	surfaceV2AssetRuntimeUsed, _ := collectSurfaceV2AssetRuntimeUsagePosition(checked)
	surfaceV2VulkanRuntimeUsed, surfaceV2VulkanRuntimePos :=
		collectSurfaceV2VulkanRuntimeUsagePosition(
			checked,
		)
	distributedActorsUsed, distributedActorsPos := collectDistributedActorRuntimeUsagePosition(
		checked,
	)
	privacyRuntimeUsed := objectsReferencePrivacyBrokerV1(objects)
	runtimeCaps := nativeRuntimeCapabilitiesForTarget(native.triple)
	capabilities := buildruntime.CapabilitiesForTarget(native.triple)
	usage := buildruntime.RuntimeObjectPlanUsage{
		ActorsUsed:               actorsUsed,
		ActorRuntimeUsed:         actorRuntimeUsed,
		ActorSystemReceiveUsed:   actorSystemReceiveUsed,
		ActorStateUsed:           actorStateUsed,
		TasksUsed:                tasksUsed,
		TaskGroupsUsed:           taskGroupsUsed,
		TypedTasksUsed:           typedTasksUsed,
		TimeRuntimeUsed:          timeRuntimeUsed,
		FilesystemRuntimeUsed:    filesystemRuntimeUsed,
		NetRuntimeUsed:           netRuntimeUsed,
		NetRuntimeSupported:      targetSupportsNetRuntimeUsage(native.triple, netRuntimeUsage),
		SurfaceRuntimeUsed:       surfaceRuntimeUsed,
		SurfaceV2RuntimeUsed:     surfaceV2RuntimeUsed,
		SurfaceHostV2RuntimeUsed: surfaceHostV2RuntimeUsed,
		DistributedActorsUsed:    distributedActorsUsed,
		ExecutionKernelUsed: buildruntime.ObjectsReferenceExecutionKernelV1(objects) ||
			surfacePersistentKernelUsed,
	}
	standaloneSurfaceClock := false
	if native.triple == "linux-x64" && builtinScheduler && opt.RuntimeObjectPath == "" &&
		!opt.SurfaceHostRequired && closedOrigin == nil && !usage.ExecutionKernelUsed {
		// A module may import legacy Surface functions without calling them. Use the
		// emitted references so a clock-only caller never starts the legacy scheduler.
		clock, legacy := legacySurfaceReferences(runtimeInputs)
		usage.SurfaceRuntimeUsed = legacy
		withoutClock := buildruntime.DecideRuntimeObjectPlan(
			native.triple, false, capabilities, usage,
		)
		standaloneSurfaceClock = clock && !legacy && !withoutClock.CoreRuntimeUsed
		surfaceRuntimeUsed = legacy || clock && !standaloneSurfaceClock
		usage.SurfaceRuntimeUsed = surfaceRuntimeUsed
	}
	runtimeObjectPlan := buildruntime.DecideRuntimeObjectPlan(
		native.triple, opt.RuntimeObjectPath != "", capabilities, usage,
	)
	if scopedThreads && (runtimeObjectPlan.ExecutionKernel || distributedActorsUsed ||
		objectsReferenceIslandRuntimeV2(objects)) {
		return fmt.Errorf("start_thread has no admission for Kernel, Island, or distributed products")
	}
	timeOnlyRuntime := runtimeObjectPlan.TimeOnlyRuntime
	linuxMinimalRuntime := runtimeObjectPlan.LinuxMinimalRuntime
	var privacyProvider *Object
	if privacyRuntimeUsed && opt.RuntimeObjectPath == "" {
		return fmt.Errorf(
			("privacy broker runtime object is required for consent/token use; " +
				"the compiler does not mint or simulate privacy authority"),
		)
	}
	if netRuntimeUsed {
		if pos, unsupported := unsupportedNetRuntimeUsagePosition(
			native.triple,
			netRuntimeUsage,
		); unsupported {
			return targetRuntimeDiagnostic(pos, native.triple, "networking")
		}
	}
	if filesystemRuntimeUsed && !runtimeCaps.filesystem {
		return targetRuntimeDiagnostic(filesystemRuntimePos, native.triple, "filesystem")
	}
	if surfaceV2VulkanRuntimeUsed && native.triple != "linux-x64" {
		return targetRuntimeDiagnostic(
			surfaceV2VulkanRuntimePos,
			native.triple,
			"Surface v2 Vulkan",
		)
	}
	if surfaceRuntimeUsed && !runtimeCaps.surface {
		return targetRuntimeDiagnostic(surfaceRuntimePos, native.triple, "surface")
	}
	if surfaceV2RuntimeUsed && native.triple != "linux-x64" {
		return targetRuntimeDiagnostic(
			surfaceV2RuntimePos,
			native.triple,
			"Surface v2 trusted runtime",
		)
	}
	if surfaceHostV2RuntimeUsed && native.triple != "linux-x64" {
		return targetRuntimeDiagnostic(
			surfaceHostV2RuntimePos,
			native.triple,
			"Surface Host v2 trusted runtime",
		)
	}
	if surfacePersistentKernelUsed && native.triple != "linux-x64" {
		return targetRuntimeDiagnostic(
			surfacePersistentKernelPos,
			native.triple,
			"persistent Surface Execution Kernel",
		)
	}
	if surfaceTextRuntimeUsed && native.triple != runtimeabi.SurfaceTextSourceTargetV1 {
		return targetRuntimeDiagnostic(
			surfacePersistentKernelPos,
			native.triple,
			"Surface Text v1",
		)
	}
	if opt.SurfaceHostRequired {
		if native.triple != "linux-x64" {
			return fmt.Errorf(
				"surface host runtime requires linux-x64 target, got %s",
				native.triple,
			)
		}
		if strings.TrimSpace(opt.SurfaceHostDriver) != "wayland" {
			return fmt.Errorf(
				"surface host runtime requires backend wayland, got %q",
				opt.SurfaceHostDriver,
			)
		}
		if strings.TrimSpace(opt.SurfaceHostProtocol) != "tetra.surface.host-ipc.v1" {
			return fmt.Errorf(
				"surface host runtime requires protocol tetra.surface.host-ipc.v1, got %q",
				opt.SurfaceHostProtocol,
			)
		}
		if strings.TrimSpace(opt.SurfaceHostSocketPath) == "" {
			return fmt.Errorf("surface host runtime requires socket path")
		}
	}
	if distributedActorsUsed && !runtimeCaps.distributedActors {
		return targetRuntimeDiagnostic(distributedActorsPos, native.triple, "distributed actors")
	}
	if timeRuntimeUsed && !runtimeCaps.time && !timeOnlyRuntime {
		return targetRuntimeDiagnostic(timeRuntimePos, native.triple, "time")
	}
	if tasksUsed && !runtimeCaps.tasks {
		return targetRuntimeDiagnostic(tasksPos, native.triple, "task")
	}
	if actorRuntimeUsed && !runtimeCaps.actors {
		return targetRuntimeDiagnostic(actorRuntimePos, native.triple, "actors")
	}
	if actorSystemReceiveUsed && !runtimeCaps.actors {
		return targetRuntimeDiagnostic(
			actorSystemReceivePos,
			native.triple,
			"actor system-message receive",
		)
	}
	if actorStateUsed && !runtimeCaps.actorState {
		return targetRuntimeDiagnostic(actorStatePos, native.triple, "actors")
	}
	if runtimeCaps.actors && runtimeCaps.maxActorSpawns != unlimitedActorSpawns &&
		actorSpawnCount > runtimeCaps.maxActorSpawns {
		return targetRuntimeDiagnostic(
			actorRuntimePos,
			native.triple,
			fmt.Sprintf("actor fanout above %d", runtimeCaps.maxActorSpawns),
		)
	}
	if taskGroupsUsed && !runtimeCaps.taskGroups {
		return targetRuntimeDiagnostic(tasksPos, native.triple, "task group")
	}
	if typedTasksUsed && !runtimeCaps.typedTasks {
		return targetRuntimeDiagnostic(tasksPos, native.triple, "typed task")
	}
	if typedTasksUsed && runtimeCaps.maxTypedTaskSlots > 0 &&
		typedTaskMaxSlots > runtimeCaps.maxTypedTaskSlots {
		return targetRuntimeDiagnostic(tasksPos, native.triple, "staged typed task")
	}
	coreRuntimeUsed := runtimeObjectPlan.CoreRuntimeUsed
	surfaceKernelDirectMain := surfacePersistentKernelUsed &&
		!actorsUsed && !actorRuntimeUsed && !actorSystemReceiveUsed && !actorStateUsed &&
		!tasksUsed && !taskGroupsUsed && !typedTasksUsed && !timeRuntimeUsed &&
		!filesystemRuntimeUsed && !netRuntimeUsed && !distributedActorsUsed
	if coreRuntimeUsed && len(actorEntries) == 0 {
		actorEntries = []string{checked.MainName}
	}
	mainName := checked.MainName
	if opt.TrustedRuntimeBundleID != "" &&
		opt.TrustedRuntimeBundleID != buildnative.CompilerOwnedSurfaceV2CoreBundleID {
		return fmt.Errorf(
			"unknown compiler-owned trusted runtime bundle %q",
			opt.TrustedRuntimeBundleID,
		)
	}
	if opt.TrustedRuntimeBundleID != "" &&
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" {
		return fmt.Errorf(
			"compiler-owned and unsafe testing runtime bundle selectors are mutually exclusive",
		)
	}
	if (opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "") &&
		!runtimeObjectPlan.SurfaceV2Runtime {
		return fmt.Errorf("trusted runtime bundle requires Surface v2 runtime usage")
	}
	if opt.RuntimeObjectPath != "" && !coreRuntimeUsed && !privacyRuntimeUsed {
		return fmt.Errorf(
			("runtime object override requires runtime usage (no actor/task/" +
				"time/filesystem/networking/surface/distributed actor builtins found)"),
		)
	}
	if privacyRuntimeUsed && !coreRuntimeUsed {
		rt, err := ReadObject(opt.RuntimeObjectPath)
		if err != nil {
			return fmt.Errorf("read privacy broker runtime object: %w", err)
		}
		if rt.Target == "" {
			return fmt.Errorf(
				"privacy broker runtime object has no target: %s",
				opt.RuntimeObjectPath,
			)
		}
		if rt.Target != native.triple {
			return fmt.Errorf(
				"privacy broker runtime object target mismatch: got=%s want=%s",
				rt.Target,
				native.triple,
			)
		}
		if err := buildlink.RejectTrustedRuntimeOnlyRelocations(
			rt,
			opt.RuntimeObjectPath,
		); err != nil {
			return err
		}
		if err := buildruntime.ValidatePrivacyBrokerRuntimeObjectV1(rt); err != nil {
			return err
		}
		privacyProvider = rt
		rt.Module = "__privacyrt"
		objects = append(objects, rt)
	}
	if runtimeObjectPlan.SurfaceV2Runtime {
		if opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" {
			bundle, err := buildnative.LoadTrustedNativeBundle(
				opt.UnsafeTrustedRuntimeBundleManifestPathForTesting,
				native.triple,
			)
			if err != nil {
				return err
			}
			objects = append(objects, bundle.Objects...)
		} else {
			if err := buildnative.ValidateCompilerOwnedSurfaceV2Inputs(
				embeddedSurfaceV2TrustedNativeInputs,
				embeddedSurfaceV2LinuxX64,
			); err != nil {
				return err
			}
			rt, err := buildEmbeddedSurfaceV2RuntimeObject(native)
			if err != nil {
				return err
			}
			annotateRuntimeObjectSignatures(rt)
			if err := validateSurfaceV2RuntimeObjectForTarget(rt, native.triple); err != nil {
				return err
			}
			rt.Module = "__surface_v2rt"
			if err := attestCompilerGeneratedNativeObject(native, rt); err != nil {
				return err
			}
			objects = append(objects, rt)
		}
		// Text shaping/rasterization remains compiler-owned even when tests
		// replace the core handshake object. Unsafe manifests therefore cannot
		// expand the external relocation allowlist or substitute codec code.
		if surfaceV2TextRuntimeUsed {
			textRuntime, err := buildnative.BuildCompilerOwnedSurfaceV2TextObject()
			if err != nil {
				return err
			}
			if err := attestCompilerGeneratedNativeObject(native, textRuntime); err != nil {
				return err
			}
			requireNativeProviderLayout(&native, textRuntime)
			objects = append(objects, textRuntime)
		}
		if surfaceV2AssetRuntimeUsed {
			assetRuntime, err := buildnative.BuildCompilerOwnedSurfaceV2AssetsObject()
			if err != nil {
				return err
			}
			if err := attestCompilerGeneratedNativeObject(native, assetRuntime); err != nil {
				return err
			}
			requireNativeProviderLayout(&native, assetRuntime)
			objects = append(objects, assetRuntime)
		}
		if surfaceV2VulkanRuntimeUsed {
			vulkanRuntime, err := buildnative.BuildCompilerOwnedSurfaceV2VulkanObject()
			if err != nil {
				return err
			}
			if err := attestCompilerGeneratedNativeObject(native, vulkanRuntime); err != nil {
				return err
			}
			objects = append(objects, vulkanRuntime)
		}
	}
	if runtimeObjectPlan.SurfaceHostV2Runtime {
		loadHost := buildnative.BuildCompilerOwnedSurfaceHostV2LinuxObject
		// The execution kernel needs the static runtime's TLS and startup state.
		if !runtimeObjectPlan.ExecutionKernel &&
			buildruntime.ObjectsReferenceSurfaceWayland(objects) {
			loadHost = buildnative.BuildCompilerOwnedSurfaceWaylandObject
		}
		hostRuntime, err := loadHost()
		if err != nil {
			return err
		}
		annotateRuntimeObjectSignatures(hostRuntime)
		if err := buildruntime.ValidateSurfaceHostV2RuntimeObjectForTarget(hostRuntime, native.triple); err != nil {
			return err
		}
		if err := attestCompilerGeneratedNativeObject(native, hostRuntime); err != nil {
			return err
		}
		objects = append(objects, hostRuntime)
	}
	if standaloneSurfaceClock {
		clock, err := actorsrt.BuildLinuxX64SurfaceClock()
		if err != nil {
			return fmt.Errorf("build standalone Surface clock: %w", err)
		}
		if err := attestCompilerGeneratedNativeObject(native, clock); err != nil {
			return err
		}
		objects = append(objects, clock)
	}
	dynamicProduct := native.triple == "linux-x64" &&
		(objectsHaveLinuxDynamicImportsV1(objects) ||
			objectsHaveLinuxDynamicImportsV1(linkedObjectObjects(linkedObjects)))
	ordinaryDynamicProduct := dynamicProduct && !opt.MemoryRuntimeV2
	hostedMemoryProduct := dynamicProduct && opt.MemoryRuntimeV2
	nativeAsync := stackfulAwait || scopedFutures || waitIO
	darwinLegacyTasks := tasksUsed || taskGroupsUsed || typedTasksUsed || timeRuntimeUsed
	darwinScheduler := native.triple == "macos-x64" && coreRuntimeUsed &&
		(nativeAsync || !darwinLegacyTasks)
	if nativeAsync && (!builtinScheduler || !runtimeabi.HasNativeActorAsync(native.triple) ||
		opt.RuntimeObjectPath != "" || dynamicProduct) {
		return fmt.Errorf("async actors require the standalone Linux or macOS x64 builtin runtime")
	}
	if darwinScheduler && lower.CheckedSendTypedOwnedMailboxNeedV2(checked) {
		return fmt.Errorf("macOS x64 async actors do not support owned mailbox payloads")
	}
	if coreRuntimeUsed {
		runtimeObjectHandled := false
		if timeOnlyRuntime {
			rt, err := buildEmbeddedSelfHostTimeRuntimeObject(native)
			if err != nil {
				return err
			}
			annotateRuntimeObjectSignatures(rt)
			if err := validateTimeRuntimeObject(rt); err != nil {
				return err
			}
			rt.Target = native.triple
			rt.Module = "__selfhosttime"
			if err := attestCompilerGeneratedNativeObject(native, rt); err != nil {
				return err
			}
			objects = append(objects, rt)
			runtimeObjectHandled = true
		}
		if linuxMinimalRuntime {
			var rt *Object
			switch native.triple {
			case "linux-x86":
				if filesystemRuntimeUsed {
					rt = buildLinuxX86FilesystemRuntimeObject()
				} else {
					rt = buildLinuxX86BasicNetRuntimeObject()
				}
				if filesystemRuntimeUsed && netRuntimeUsed {
					if err := appendLinuxX86BasicNetRuntimeObject(rt); err != nil {
						return err
					}
				}
			case "linux-x32":
				if filesystemRuntimeUsed {
					rt = buildLinuxX32FilesystemRuntimeObject()
				} else {
					rt = buildLinuxX32BasicNetRuntimeObject()
				}
				if filesystemRuntimeUsed && netRuntimeUsed {
					if err := appendLinuxX32BasicNetRuntimeObject(rt); err != nil {
						return err
					}
				}
			}
			annotateRuntimeObjectSignatures(rt)
			if filesystemRuntimeUsed {
				if err := validateFilesystemRuntimeObject(rt); err != nil {
					return err
				}
			}
			if netRuntimeUsed {
				if runtimeCaps.networking {
					err = validateNetRuntimeObject(rt)
				} else {
					err = validateNetRuntimeObjectForUsage(rt, netRuntimeUsage)
				}
				if err != nil {
					return err
				}
			}
			rt.Target = native.triple
			if filesystemRuntimeUsed && netRuntimeUsed {
				if native.triple == "linux-x86" {
					rt.Module = "__linux_x86_minrt"
				} else {
					rt.Module = "__linux_x32_minrt"
				}
			}
			if err := attestCompilerGeneratedNativeObject(native, rt); err != nil {
				return err
			}
			objects = append(objects, rt)
			runtimeObjectHandled = true
		}
		if !runtimeObjectHandled {
			usage := runtimeUsageProfile{
				actorStateUsed:         actorStateUsed,
				actorSystemReceiveUsed: actorSystemReceiveUsed,
				tasksUsed:              tasksUsed,
				taskGroupsUsed:         taskGroupsUsed,
				typedTasksUsed:         typedTasksUsed,
				typedTaskMaxSlots:      typedTaskMaxSlots,
				timeRuntimeUsed:        timeRuntimeUsed,
				filesystemUsed:         filesystemRuntimeUsed,
				netUsed:                netRuntimeUsed,
				netRuntimeSymbols:      netRuntimeUsage.requiredSymbols(),
				surfaceUsed:            surfaceRuntimeUsed,
				distributedActorsUsed:  distributedActorsUsed,
				actorSpawnCount:        actorSpawnCount,
			}
			requestedRuntime := opt.Runtime
			if nativeAsync {
				requestedRuntime = RuntimeBuiltin
			}
			runtimeMode, err := selectRuntimeModeForNativeTarget(native.triple, requestedRuntime, usage)
			if err != nil {
				return err
			}
			if darwinScheduler {
				runtimeMode = RuntimeBuiltin
			}
			if native.triple == "linux-x32" && opt.RuntimeObjectPath == "" &&
				runtimeMode == RuntimeBuiltin {
				return fmt.Errorf(
					("builtin runtime is not supported on target linux-x32; use " +
						"runtime=selfhost for supported self-host runtime builds or remove " +
						"runtime builtins"),
				)
			}
			var rt, schedulerObject *Object
			if opt.RuntimeObjectPath != "" {
				rt, err = ReadObject(opt.RuntimeObjectPath)
				if err != nil {
					return fmt.Errorf("read runtime object: %w", err)
				}
				if rt.Target == "" {
					return fmt.Errorf("runtime object has no target: %s", opt.RuntimeObjectPath)
				}
				if rt.Target != native.triple {
					return fmt.Errorf(
						"runtime object target mismatch: got=%s want=%s",
						rt.Target,
						native.triple,
					)
				}
				if err := buildlink.RejectTrustedRuntimeOnlyRelocations(
					rt,
					opt.RuntimeObjectPath,
				); err != nil {
					return err
				}
			} else {
				switch runtimeMode {
				case RuntimeSelfHost:
					if native.triple == "linux-x64" && timeRuntimeUsed && !opt.DeterministicClock {
						return fmt.Errorf("self-host actors require --deterministic-clock for timers")
					}
					rt, err = buildEmbeddedSelfHostActorsRuntimeObject(native)
				case RuntimeBuiltin:
					if native.backend.actorRuntime == nil {
						return fmt.Errorf("actors runtime is not supported on target %s", native.triple)
					}
					if native.triple == "linux-x64" {
						workerMemory := opt.MemoryRuntimeV2 &&
							(scopedThreads || objectsReferenceMemoryRuntimeV2(objects))
						scheduler := actorsrt.LinuxSchedulerOptions{
							Integrated:     !ordinaryDynamicProduct,
							Monotonic:      (timeRuntimeUsed || distributedActorsUsed) && !opt.DeterministicClock,
							Deterministic:  opt.DeterministicClock,
							Owned:          lower.CheckedSendTypedOwnedMailboxNeedV2(checked),
							Mailbox:        opt.ActorMailboxBytes,
							MailboxDepth:   opt.ActorMailboxDepth,
							ActorLimit:     opt.ActorLimit,
							Workers:        opt.ActorWorkers,
							WorkerMemory:   workerMemory,
							WaitIO:         waitIO,
							StackfulAwait:  stackfulAwait,
							ScopedFutures:  scopedFutures,
							ScopedThreads:  scopedThreads,
							ScopedChannels: scopedChannels,
							FaultTrace:     opt.NativeFaultDiagnostics,
						}
						if opt.SurfaceHostRequired {
							scheduler.SurfaceHost.SocketPath = opt.SurfaceHostSocketPath
						}
						rt, err = actorsrt.BuildLinuxX64Scheduler(actorEntries, scheduler)
						if err == nil {
							schedulerObject, err = buildEmbeddedActorSchedulerObject(native, runtimeInputs)
						}
					} else if darwinScheduler {
						rt, err = actorsrt.BuildMacOSX64Scheduler(
							actorEntries, opt.DeterministicClock, waitIO, stackfulAwait, scopedFutures,
						)
						if err == nil {
							schedulerObject, err = buildEmbeddedActorSchedulerObject(native, runtimeInputs)
						}
					} else {
						rt, err = native.backend.actorRuntime(actorEntries)
					}
				}
				if err != nil {
					return err
				}
				annotateRuntimeObjectSignatures(rt)
				if native.triple == "linux-x86" && filesystemRuntimeUsed {
					if err := appendLinuxX86FilesystemRuntimeObject(rt); err != nil {
						return err
					}
				}
				if native.triple == "linux-x32" && filesystemRuntimeUsed {
					if err := appendLinuxX32FilesystemRuntimeObject(rt); err != nil {
						return err
					}
				}
				if native.triple == "linux-x86" && netRuntimeUsed {
					if err := appendLinuxX86BasicNetRuntimeObject(rt); err != nil {
						return err
					}
				}
				if native.triple == "linux-x32" && netRuntimeUsed {
					if err := appendLinuxX32BasicNetRuntimeObject(rt); err != nil {
						return err
					}
				}
			}
			if err := validateActorRuntimeObject(rt); err != nil {
				return err
			}
			if privacyRuntimeUsed {
				if err := buildruntime.ValidatePrivacyBrokerRuntimeObjectV1(rt); err != nil {
					return err
				}
				privacyProvider = rt
			}
			if actorSystemReceiveUsed {
				if err := validateActorSystemReceiveRuntimeObject(rt); err != nil {
					return err
				}
			}
			if opt.RuntimeHeapTelemetryActorDomains {
				if err := validateActorTelemetryRuntimeObject(rt); err != nil {
					return err
				}
			}
			if actorStateUsed {
				if err := validateActorStateRuntimeObject(rt); err != nil {
					return err
				}
			}
			if tasksUsed {
				if err := validateTaskRuntimeObject(rt); err != nil {
					return err
				}
			}
			if taskGroupsUsed {
				if err := validateTaskGroupRuntimeObject(rt); err != nil {
					return err
				}
			}
			if typedTasksUsed {
				if err := validateTypedTaskRuntimeObject(rt, typedTaskMaxSlots); err != nil {
					return err
				}
			}
			if timeRuntimeUsed {
				if err := validateTimeRuntimeObject(rt); err != nil {
					return err
				}
			}
			if filesystemRuntimeUsed {
				if err := validateFilesystemRuntimeObject(rt); err != nil {
					return err
				}
			}
			if netRuntimeUsed {
				if runtimeCaps.networking {
					if err := validateNetRuntimeObject(rt); err != nil {
						return err
					}
				} else if err := validateNetRuntimeObjectForUsage(rt, netRuntimeUsage); err != nil {
					return err
				}
			}
			if surfaceRuntimeUsed {
				if err := validateSurfaceRuntimeObject(rt); err != nil {
					return err
				}
			}
			if distributedActorsUsed {
				if err := validateDistributedActorRuntimeObject(rt); err != nil {
					return err
				}
			}

			glueObj, builtGlue, err := buildruntime.BuildActorGlueObject(
				rt,
				native.triple,
				actorEntries,
				checked,
				native.codegen,
			)
			if err != nil {
				return err
			}
			if builtGlue {
				if err := attestCompilerGeneratedNativeObject(native, glueObj); err != nil {
					return err
				}
				objects = append(objects, glueObj)
			}
			rt.Target = native.triple
			switch {
			case opt.RuntimeObjectPath != "":
				rt.Module = "__runtime"
			case runtimeMode == RuntimeBuiltin:
				rt.Module = "__actorsrt"
			default:
				rt.Module = "__selfhostrt"
			}
			if opt.RuntimeObjectPath == "" {
				if err := attestCompilerGeneratedNativeObject(native, rt); err != nil {
					return err
				}
			}
			if schedulerObject != nil {
				if err := attestCompilerGeneratedNativeObject(native, schedulerObject); err != nil {
					return err
				}
				objects = append(objects, schedulerObject)
			}
			objects = append(objects, rt)
			if !surfaceKernelDirectMain {
				mainName = "__tetra_entry"
			}
		}
	}

	if privacyProvider != nil && native.triple == "linux-x64" {
		for _, inputs := range [][]*Object{objects, linkedObjectObjects(linkedObjects)} {
			if err := buildruntime.RejectPrivatePrivacyGrantSymbols(inputs); err != nil {
				return err
			}
		}
		gate, err := buildnative.BuildCachedSelfHostRuntimeObject(
			native.selection, embeddedPrivacyTokenLinuxX64, "<embedded privacy token gate>",
		)
		if err != nil {
			return fmt.Errorf("build privacy token gate: %w", err)
		}
		if err := buildruntime.BindLinuxX64PrivacyTokenGate(privacyProvider, gate); err != nil {
			return err
		}
		if err := attestCompilerGeneratedNativeObject(native, gate); err != nil {
			return err
		}
		objects = append(objects, gate)
	}

	var programDispatchRegistry []byte
	if surfacePersistentKernelUsed {
		if surfaceTextRuntimeUsed {
			programDispatchRegistry, err = buildruntime.SurfaceTextProgramDispatchRegistryV1(
				checked.SurfacePrivacyTemplatesV1,
			)
			if err != nil {
				return err
			}
		} else {
			programDispatchRegistry = buildruntime.SurfaceProgramDispatchRegistryV1()
		}
		dispatchObject, err := buildruntime.BuildSurfaceDispatchObjectV1(
			native.triple,
			programDispatchRegistry,
		)
		if err != nil {
			return err
		}
		if err := attestCompilerGeneratedNativeObject(native, dispatchObject); err != nil {
			return err
		}
		objects = append(objects, dispatchObject)
	}

	// Darwin's standalone scheduler has no Linux Kernel/Memory binding.
	// Preserve every requirement derived from user and linked objects.
	generatedRequirements := compilerGeneratedObjectRequirementsV1(
		(actorsUsed || actorRuntimeUsed || tasksUsed || taskGroupsUsed || typedTasksUsed) &&
			!ordinaryDynamicProduct && !darwinScheduler,
		surfaceRuntimeUsed || surfaceV2RuntimeUsed || surfaceHostV2RuntimeUsed ||
			surfaceTextRuntimeUsed,
		(opt.MemoryRuntimeV2 && objectsReferenceMemoryRuntimeV2(objects)) ||
			surfacePersistentKernelUsed,
		runtimeObjectPlan.ExecutionKernel,
	)
	if err := finalizeCompilerGeneratedObjectsV9(
		objects,
		native.triple,
		generatedRequirements,
	); err != nil {
		return err
	}
	objects = buildnative.AppendLinkedObjects(objects, linkedObjectObjects(linkedObjects))
	if closedOrigin != nil {
		if err := validateClosedIslandOriginPrefixV2(objects, closedOrigin); err != nil {
			return err
		}
		switch {
		case closedReceipt != nil:
			if _, err := closedReceipt.sourcePrefixForLinkV2(objects, opt); err != nil {
				return err
			}
		case explicitReceipt != nil:
			if _, err := explicitReceipt.sourcePrefixForLinkV2(objects, opt); err != nil {
				return err
			}
		default:
			return fmt.Errorf("closed Island source receipt is absent")
		}
	}
	autoProofObjectCount := len(objects)
	if opt.MemoryRuntimePolicy == MemoryRuntimeAuto && opt.MemoryRuntimeV2 {
		if err := validateAutoMemoryRuntimeV2ObjectClosureForRoute(
			objects,
			autoRoute,
			opt.IslandsDebug,
		); err != nil {
			return err
		}
	}
	beforeProviderCount := len(objects)
	objects, err = scalarrt.SelectProvider(native.triple, objects)
	if err != nil {
		return err
	}
	if len(objects) < beforeProviderCount {
		return fmt.Errorf("scalar provider selection removed an input object")
	}
	if err := finalizeCompilerGeneratedObjectsV9(
		objects[beforeProviderCount:], native.triple, 0,
	); err != nil {
		return err
	}
	for _, object := range objects[beforeProviderCount:] {
		if err := attestCompilerGeneratedNativeObject(native, object); err != nil {
			return err
		}
	}
	if closedOrigin != nil {
		if err := validateClosedIslandOriginPrefixV2(
			objects[:beforeProviderCount],
			closedOrigin,
		); err != nil {
			return err
		}
		for _, object := range objects[beforeProviderCount:] {
			generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(object)
			if err != nil {
				return err
			}
			closedOrigin.Generated = append(closedOrigin.Generated, generated)
		}
	}
	mainUsesInheritedBinding := mainUsesInheritedMemoryCallABIV3(checked, mainName, opt)
	if dynamicProduct != (native.triple == "linux-x64" && objectsHaveLinuxDynamicImportsV1(objects)) {
		return fmt.Errorf("dynamic product classification changed after runtime selection")
	}
	kernelTrustProduct := objectsRequireKernelMemrtV1(objects)
	islandProduct := objectsRequireIslandBackingV1(objects)
	memoryRuntimeV2Linked := opt.MemoryRuntimeV2 &&
		(islandProduct || objectsReferenceMemoryRuntimeV2(objects) || mainUsesInheritedBinding)
	hostedIslandProduct := hostedMemoryProduct && islandProduct && !kernelTrustProduct
	runtimeTrustProduct := (kernelTrustProduct || islandProduct) &&
		!ordinaryDynamicProduct && !hostedIslandProduct
	if hostedMemoryProduct && (kernelTrustProduct || actorsUsed || actorRuntimeUsed ||
		scopedThreads || tasksUsed || taskGroupsUsed || typedTasksUsed) {
		return fmt.Errorf("dynamic ELF Memory requires a standalone main worker without Kernel")
	}
	if closedOrigin != nil && memoryRuntimeV2Linked && !runtimeTrustProduct {
		return fmt.Errorf("closed Auto Island lost its runtime-trust product")
	}
	if privacyProvider != nil && !coreRuntimeUsed && !dynamicProduct &&
		!runtimeTrustProduct && native.triple == "linux-x64" {
		entry, err := native.brokerEntry(objects, mainName, privacyProvider)
		if err != nil {
			return err
		}
		if entry != nil {
			objects = append(objects, entry)
			mainName = brokerEntryName
		}
	}
	if memoryRuntimeV2Linked && !runtimeTrustProduct {
		mainParamSlots, mainReturnSlots, err := objectSymbolSlotSignature(
			objects,
			mainName,
		)
		if err != nil {
			return err
		}
		if mainReturnSlots != 1 {
			return fmt.Errorf(
				"memory runtime v2 main %q returns %d slots, want 1",
				mainName,
				mainReturnSlots,
			)
		}
		if mainParamSlots != 0 && mainParamSlots != 2 {
			return fmt.Errorf(
				"memory runtime v2 main %q takes %d slots, want 0 or 2",
				mainName,
				mainParamSlots,
			)
		}
		// The linked main decides the pair, not the build option: a memory main
		// that already takes (domain, allocator authority) receives the exact
		// process binding, and a main that takes neither is called with neither.
		mainUsesInheritedBinding = mainParamSlots == 2
		entry, binding, err := buildruntime.BuildMemoryRuntimeV2EntryFuncsWithBinding(
			mainName,
			mainUsesInheritedBinding,
		)
		if err != nil {
			return err
		}
		for _, fn := range []ir.IRFunc{entry, binding} {
			if err := lower.VerifyFunc(fn); err != nil {
				return err
			}
		}
		entryObject, err := native.codegen([]ir.IRFunc{entry, binding}, nil)
		if err != nil {
			return err
		}
		entryObject.Target = native.triple
		entryObject.Module = "__memrt_entry"
		if err := attestCompilerGeneratedNativeObject(native, entryObject); err != nil {
			return err
		}
		objects = append(objects, entryObject)
		mainName = buildruntime.MemoryRuntimeV2EntrySymbol
	}

	beforeProviderCount = len(objects)
	// A previous-default dynamic main keeps loader TLS. A referenced Kernel still
	// needs the closed provider set for its Memory-attached helper workers.
	objects, err = buildruntime.SelectKernelMemrtBindingV1(
		native.triple,
		objects,
		programDispatchRegistry,
	)
	if err != nil {
		return err
	}
	if len(objects) < beforeProviderCount {
		return fmt.Errorf("Memory provider selection removed an input object")
	}
	if hostedMemoryProduct && memoryRuntimeV2Linked {
		objects, err = replaceHostedMemoryProvider(objects, beforeProviderCount, hostedIslandProduct)
		if err != nil {
			return err
		}
	}
	if err := finalizeCompilerGeneratedObjectsV9(
		objects[beforeProviderCount:], native.triple, 0,
	); err != nil {
		return err
	}
	for _, object := range objects[beforeProviderCount:] {
		if err := attestCompilerGeneratedNativeObject(native, object); err != nil {
			return err
		}
	}
	if closedOrigin != nil {
		if err := validateClosedIslandOriginPrefixV2(
			objects[:beforeProviderCount],
			closedOrigin,
		); err != nil {
			return err
		}
		if len(objects)-beforeProviderCount != 4 {
			return fmt.Errorf("closed Auto Island selector did not return its four exact providers")
		}
		profile, err := memrt.ValidateProviderObject(objects[len(objects)-1])
		if err != nil || profile != memrt.MemoryRuntimeProviderProfileV2Full {
			return fmt.Errorf("closed Auto Island selector lost the full Memory provider: %v", err)
		}
		for _, object := range objects[beforeProviderCount:] {
			generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(object)
			if err != nil {
				return err
			}
			closedOrigin.Generated = append(closedOrigin.Generated, generated)
		}
	}
	if opt.MemoryRuntimePolicy == MemoryRuntimeAuto && opt.MemoryRuntimeV2 &&
		autoRoute == autoMemoryRuntimeIslandStandalone {
		if err := validateAutoIslandStandaloneSelectedProduct(
			objects,
			autoProofObjectCount,
			opt.IslandsDebug,
		); err != nil {
			return err
		}
	}
	if closedOrigin != nil {
		if err := validateClosedIslandOriginPrefixV2(objects, closedOrigin); err != nil {
			return err
		}
		if err := validateAutoIslandClosedSelectedProductV2(
			objects, closedSourceCount, opt.IslandsDebug,
		); err != nil {
			return err
		}
	}
	if opt.NativeFaultDiagnostics && closedOrigin == nil {
		faults, err := buildEmbeddedFaultRuntime(native)
		if err != nil {
			return err
		}
		objects = append(objects, faults...)
	}
	requirement, err := buildnative.NativeArtifactISARequirementForExecutable(
		objects,
		native.triple,
		native.selection.CacheDiscriminator(),
	)
	if err != nil {
		return err
	}
	if closedOrigin != nil {
		if opt.DebugInfo {
			return fmt.Errorf("debug info is unavailable for the frozen closed Island ELF layout")
		}
		if err := buildnative.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
			outputPath, objects, mainName, *closedOrigin, native.selection,
		); err != nil {
			return err
		}
	} else if hostedIslandProduct {
		// This route verifies private relocations but makes no static RTM claim.
		if err := buildnative.LinkExecutable(outputPath, native.triple,
			buildNativeExecutableBackend(native.backend), objects, mainName); err != nil {
			return err
		}
	} else {
		if err := linkNativeProductV1(
			outputPath,
			native,
			objects,
			mainName,
			ordinaryDynamicProduct,
		); err != nil {
			return err
		}
	}
	if artifactISARequirement != nil {
		*artifactISARequirement = requirement
	}
	return nil
}

func replaceHostedMemoryProvider(objects []*Object, first int, island bool) ([]*Object, error) {
	bootstrap, backing, provider := -1, -1, -1
	for i, object := range objects[first:] {
		switch object.Module {
		case runtimeabi.MemoryRuntimeIslandBootstrapModuleV1:
			bootstrap = first + i
		case runtimeabi.MemoryRuntimeIslandBackingModuleV1:
			backing = first + i
		}
		profile, err := memrt.ValidateProviderObject(object)
		if err == nil && profile == memrt.MemoryRuntimeProviderProfileV2Full {
			provider = first + i
		}
	}
	if provider < 0 {
		return nil, fmt.Errorf("dynamic ELF Memory requires a compiler-generated full Memory provider")
	}
	build := memrt.BuildLinuxX64HostedObject
	if island {
		if bootstrap < 0 || backing < 0 {
			return nil, fmt.Errorf("hosted Island requires compiler-generated companions")
		}
		build = memrt.BuildLinuxX64HostedIslandObject
	}
	hosted, err := build()
	if err != nil {
		return nil, err
	}
	objects[provider] = hosted
	if island {
		objects[backing], err = memrt.BuildLinuxX64HostedIslandBackingObject()
		if err != nil {
			return nil, err
		}
		// The hosted provider binds its own arena. It never calls the static bootstrap.
		objects = slices.Delete(objects, bootstrap, bootstrap+1)
	}
	return objects, nil
}

func legacySurfaceReferences(objects []*Object) (clock, other bool) {
	symbols := runtimeabi.RequiredSurfaceSymbols()
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, reloc := range object.Relocs {
			if reloc.Name == runtimeabi.SurfaceNowMSSymbol {
				clock = true
			} else if slices.Contains(symbols, reloc.Name) {
				other = true
			}
		}
	}
	return clock, other
}

// Pinned compiler-owned providers can contain 32-bit absolute addresses.
// Such addresses cannot represent the Linux x64 PIE load address.
func requireNativeProviderLayout(native *nativeBuildTarget, provider *Object) {
	if native.triple != "linux-x64" {
		return
	}
	for _, reloc := range provider.Relocs {
		if reloc.Kind == tobj.RelocDataAbs32 || reloc.Kind == tobj.RelocFuncAddrAbs32 {
			native.backend.link = func(output string, objects []*Object, main string) error {
				return buildnative.LinkLinuxX64Userland(output, objects, main, false)
			}
			return
		}
	}
}

func linkNativeProductV1(
	outputPath string,
	native nativeBuildTarget,
	objects []*Object,
	mainName string,
	ordinaryDynamicProduct bool,
) error {
	profile := runtimeobjecttrust.ProfileStandalone
	islandProduct := objectsReferenceIslandRuntimeV2(objects) ||
		(objectsRequireIslandBackingV1(objects) && !objectsRequireKernelMemrtV1(objects))
	runtimeTrustRequired := islandProduct
	for _, object := range objects {
		if object == nil || object.RequirementProfile == nil ||
			!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
			continue
		}
		profile = runtimeobjecttrust.ProfileKernelCombined
		runtimeTrustRequired = true
	}
	if !runtimeTrustRequired {
		return buildnative.LinkExecutable(
			outputPath,
			native.triple,
			buildNativeExecutableBackend(native.backend),
			objects,
			mainName,
		)
	}
	if native.triple != "linux-x64" {
		return fmt.Errorf("runtime trust Memory product requires linux-x64, got %q", native.triple)
	}
	if objectsHaveLinuxDynamicImportsV1(objects) {
		if islandProduct || !ordinaryDynamicProduct {
			return fmt.Errorf("dynamic ELF runtime trust image is not permitted")
		}
		// A dynamic/FFI image is an ordinary Linux product. It cannot acquire
		// the static lifecycle-isolation claim merely because its typed object
		// closure also uses Kernel Memory contracts.
		return buildnative.LinkExecutable(
			outputPath,
			native.triple,
			buildNativeExecutableBackend(native.backend),
			objects,
			mainName,
		)
	}
	if profile == runtimeobjecttrust.ProfileKernelCombined {
		if err := buildruntime.ValidateKernelMemrtBindingV1(objects); err != nil {
			return err
		}
	}
	return buildnative.LinkLinuxX64RuntimeTrustV1(
		outputPath,
		objects,
		mainName,
		profile,
		native.selection.Options().DebugInfo,
	)
}

func objectsRequireIslandBackingV1(objects []*Object) bool {
	for _, object := range objects {
		if object != nil && object.RequirementProfile != nil &&
			object.RequirementProfile.HasRequirement(tobj.ObjectRequirementIslandBackingV1) {
			return true
		}
	}
	return false
}

func objectsReferenceIslandRuntimeV2(objects []*Object) bool {
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, symbol := range object.Symbols {
			if runtimeabi.IsIslandPrivateSymbolV2(symbol.Name) {
				return true
			}
		}
		for _, relocation := range object.Relocs {
			if runtimeabi.IsIslandPrivateSymbolV2(relocation.Name) {
				return true
			}
		}
	}
	return false
}

func objectsHaveLinuxDynamicImportsV1(objects []*Object) bool {
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, relocation := range object.Relocs {
			if relocation.Kind == tobj.RelocImportCallRel32 {
				return true
			}
		}
	}
	return false
}

func objectsRequireKernelMemrtV1(objects []*Object) bool {
	for _, object := range objects {
		if object != nil && object.RequirementProfile != nil &&
			object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
			return true
		}
	}
	return false
}

func compilerGeneratedObjectRequirementsV1(
	actorRuntime bool,
	surfaceRuntime bool,
	memoryRuntimeV2 bool,
	executionKernel bool,
) tobj.ObjectRequirementV1 {
	var requirements tobj.ObjectRequirementV1
	if actorRuntime {
		requirements |= tobj.ObjectRequirementActorRuntimeIntegratedV1
	}
	if surfaceRuntime {
		requirements |= tobj.ObjectRequirementOwnerSurfaceRenderV1 |
			tobj.ObjectRequirementOwnerSurfaceTextV1
	}
	if memoryRuntimeV2 && executionKernel {
		requirements |= tobj.ObjectRequirementKernelMemrtV1
	}
	if executionKernel {
		requirements |= tobj.ObjectRequirementRuntimeHandle1V1
	}
	return requirements
}

func finalizeCompilerGeneratedObjectsV9(
	objects []*Object,
	target string,
	requirements tobj.ObjectRequirementV1,
) error {
	for _, obj := range objects {
		if obj == nil {
			return fmt.Errorf("compiler-generated TOBJ v9 object is nil")
		}
		if obj.Target == "" {
			obj.Target = target
		}
		if obj.Target != target {
			return fmt.Errorf(
				"compiler-generated TOBJ v9 target mismatch: module %q has %q, want %q",
				obj.Module,
				obj.Target,
				target,
			)
		}
		if obj.Module == "" && obj.RequirementProfile == nil {
			return fmt.Errorf("compiler-generated TOBJ v9 object has empty module")
		}
		if obj.RequirementProfile == nil {
			profile, err := tobj.NewObjectRequirementProfileV1(target, requirements)
			if err != nil {
				return fmt.Errorf(
					"compiler-generated TOBJ v9 profile for module %q: %w",
					obj.Module,
					err,
				)
			}
			obj.RequirementProfile = &profile
		}
		if err := tobj.ValidateObjectRequirementProfileV1(*obj.RequirementProfile); err != nil {
			return fmt.Errorf(
				"compiler-generated TOBJ v9 profile for module %q: %w",
				obj.Module,
				err,
			)
		}
		for index := range obj.Symbols {
			if obj.Symbols[index].Section == 0 {
				obj.Symbols[index].Section = tobj.SymbolSectionCodeV1
			}
		}
	}
	return nil
}

func objectsReferenceMemoryRuntimeV2(objects []*Object) bool {
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, reloc := range object.Relocs {
			if _, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(reloc.Name); ok {
				return true
			}
		}
	}
	return false
}

func validateAutoMemoryRuntimeV2ObjectClosure(objects []*Object) error {
	if objectsHaveLinuxDynamicImportsV1(objects) ||
		objectsReferenceIslandRuntimeV2(objects) ||
		buildruntime.ObjectsReferenceExecutionKernelV1(objects) {
		return fmt.Errorf(
			"auto memory runtime v2 source classification disagrees with final object imports",
		)
	}
	for _, object := range objects {
		if object == nil {
			return fmt.Errorf("auto memory runtime v2 has a nil object")
		}
		if object.RequirementProfile != nil &&
			object.RequirementProfile.Requirements&^tobj.ObjectRequirementUsesMemoryV1 != 0 {
			return fmt.Errorf(
				"auto memory runtime v2 source classification disagrees with final object requirements",
			)
		}
	}
	return nil
}

func validateAutoMemoryRuntimeV2ObjectClosureForRoute(
	objects []*Object,
	route autoMemoryRuntimeRoute,
	islandsDebug bool,
) error {
	switch route {
	case autoMemoryRuntimeOrdinary:
		return validateAutoMemoryRuntimeV2ObjectClosure(objects)
	case autoMemoryRuntimeIslandStandalone:
		return validateAutoIslandStandaloneObjectClosure(objects, islandsDebug)
	case autoMemoryRuntimeIslandClosedV2:
		return validateAutoIslandClosedSourceObjectClosureV2(objects, islandsDebug)
	default:
		return fmt.Errorf("auto memory runtime v2 has no authenticated source route")
	}
}

const autoIslandStandaloneRequirements = tobj.ObjectRequirementUsesMemoryV1 |
	tobj.ObjectRequirementOwnerIslandV1 | tobj.ObjectRequirementIslandBackingV1

// This check runs on the final compiler-generated and linked source objects,
// before providers can add their own private entries. A source Island profile
// must agree with actual generated private CALL relocations in that object.
func autoIslandStandalonePrivateMemorySymbol(name string) bool {
	if runtimeabi.IsIslandPrivateSymbolV2(name) {
		return true
	}
	if _, ok := runtimeabi.MemoryRuntimeV1SymbolContractForName(name); ok {
		return true
	}
	if _, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(name); ok {
		return true
	}
	if _, ok := runtimeabi.MemoryRuntimeMaintenanceSymbolContractForNameV1(name); ok {
		return true
	}
	// A new name in a reserved runtime namespace is not an ordinary source
	// edge merely because this compiler does not yet know its contract.
	return strings.HasPrefix(name, "__tetra_memory_") ||
		strings.HasPrefix(name, "__tetra_island_") ||
		strings.HasPrefix(name, "__tetra_memrt_")
}

func validateAutoIslandStandaloneObjectClosure(objects []*Object, islandsDebug bool) error {
	if len(objects) == 0 || objectsHaveLinuxDynamicImportsV1(objects) ||
		buildruntime.ObjectsReferenceExecutionKernelV1(objects) {
		return fmt.Errorf("auto Island source classification disagrees with final object imports")
	}
	// The closed source shape emits one new, one make, and two drops. The
	// second drop is the scoped cleanup on the normal exit. All four
	// debug/optimization modes have this same private-call inventory.
	var newCalls, makeCalls, dropCalls int
	expectedNew := runtimeabi.MemoryRuntimeIslandNewV2Symbol
	if islandsDebug {
		expectedNew = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
	}
	for _, object := range objects {
		if object == nil || object.RequirementProfile == nil ||
			object.RequirementProfile.Target != "linux-x64" {
			return fmt.Errorf("auto Island source object lacks a linux-x64 requirement profile")
		}
		if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
			return fmt.Errorf("auto Island source object has an invalid requirement profile: %w", err)
		}
		bits := object.RequirementProfile.Requirements
		if bits&^autoIslandStandaloneRequirements != 0 {
			return fmt.Errorf("auto Island source object has a non-Standalone requirement")
		}
		islandProfile := bits&tobj.ObjectRequirementIslandBackingV1 != 0
		privateCalls := false
		for _, symbol := range object.Symbols {
			if autoIslandStandalonePrivateMemorySymbol(symbol.Name) {
				return fmt.Errorf("auto Island source object defines a private provider entry")
			}
		}
		for _, relocation := range object.Relocs {
			if !autoIslandStandalonePrivateMemorySymbol(relocation.Name) {
				continue
			}
			if !runtimeabi.IsIslandPrivateSymbolV2(relocation.Name) {
				return fmt.Errorf("auto Island source object references a non-inventory private Memory entry")
			}
			if relocation.Kind != tobj.RelocCallRel32 {
				return fmt.Errorf("auto Island source object has a non-CALL private relocation")
			}
			privateCalls = true
			switch relocation.Name {
			case runtimeabi.MemoryRuntimeIslandNewV2Symbol,
				runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol:
				if relocation.Name != expectedNew {
					return fmt.Errorf(
						"auto Island source object private new call disagrees with Island debug mode",
					)
				}
				newCalls++
			case runtimeabi.MemoryRuntimeIslandMakeV2Symbol:
				makeCalls++
			case runtimeabi.MemoryRuntimeIslandDropV2Symbol:
				dropCalls++
			default:
				return fmt.Errorf("auto Island source object calls an unproved private entry")
			}
		}
		if islandProfile != privateCalls {
			return fmt.Errorf("auto Island source object profile and private calls disagree")
		}
	}
	if newCalls != 1 || makeCalls != 1 || dropCalls != 2 {
		return fmt.Errorf("auto Island source object lacks the exact scoped new/make/drop call inventory")
	}
	return nil
}

// Provider selection cannot promote this route to KernelCombined or add an
// Actor/dynamic product. The runtime-trust linker remains the final authority
// for provider bytes, relocation targets, and the Standalone manifest.
func validateAutoIslandStandaloneSelectedProduct(
	objects []*Object,
	sourceCount int,
	islandsDebug bool,
) error {
	if sourceCount <= 0 || sourceCount > len(objects) {
		return fmt.Errorf("auto Island selected product lost its source object prefix")
	}
	if err := validateAutoIslandStandaloneObjectClosure(
		objects[:sourceCount],
		islandsDebug,
	); err != nil {
		return err
	}
	if objectsHaveLinuxDynamicImportsV1(objects) ||
		buildruntime.ObjectsReferenceExecutionKernelV1(objects) ||
		objectsRequireKernelMemrtV1(objects) ||
		!objectsRequireIslandBackingV1(objects) {
		return fmt.Errorf("auto Island selected product is not Standalone")
	}
	for _, object := range objects {
		if object == nil || object.RequirementProfile == nil ||
			object.RequirementProfile.Target != "linux-x64" ||
			object.RequirementProfile.Requirements&^autoIslandStandaloneRequirements != 0 {
			return fmt.Errorf("auto Island selected product has a foreign requirement")
		}
		if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
			return fmt.Errorf("auto Island selected product has an invalid requirement profile: %w", err)
		}
	}
	return nil
}

// This check is for the broader closed-source Island product. Its source
// receipt must independently prove the exact checked and emitted objects.
// Only calls emitted by the x64 Island and owned-heap code generators can
// appear in source objects. Runtime-internal private entries remain denied.
func validateAutoIslandClosedSourceObjectClosureV2(objects []*Object, islandsDebug bool) error {
	if len(objects) == 0 || objectsHaveLinuxDynamicImportsV1(objects) ||
		buildruntime.ObjectsReferenceExecutionKernelV1(objects) {
		return fmt.Errorf("closed Auto Island source has an unproved object product")
	}
	wantNew := runtimeabi.MemoryRuntimeIslandNewV2Symbol
	if islandsDebug {
		wantNew = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
	}
	newCalls := 0
	for _, object := range objects {
		if object == nil || object.Target != "linux-x64" || object.RequirementProfile == nil ||
			object.RequirementProfile.Target != "linux-x64" {
			return fmt.Errorf("closed Auto Island source lacks a linux-x64 profile")
		}
		if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
			return fmt.Errorf("closed Auto Island source has an invalid profile: %w", err)
		}
		bits := object.RequirementProfile.Requirements
		if bits&^autoIslandStandaloneRequirements != 0 {
			return fmt.Errorf("closed Auto Island source has a foreign requirement")
		}
		for _, symbol := range object.Symbols {
			if autoIslandStandalonePrivateMemorySymbol(symbol.Name) {
				return fmt.Errorf("closed Auto Island source defines a private provider entry")
			}
		}
		for _, relocation := range object.Relocs {
			if relocation.Kind == tobj.RelocImportCallRel32 ||
				relocation.Kind == tobj.RelocIATDisp32 {
				return fmt.Errorf("closed Auto Island source has a dynamic import")
			}
			if !autoIslandStandalonePrivateMemorySymbol(relocation.Name) {
				continue
			}
			if relocation.Kind != tobj.RelocCallRel32 || relocation.Addend != 0 {
				return fmt.Errorf("closed Auto Island source has a noncanonical private call")
			}
			switch relocation.Name {
			case runtimeabi.MemoryRuntimeIslandNewV2Symbol,
				runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol:
				if relocation.Name != wantNew ||
					bits&autoIslandStandaloneRequirements != autoIslandStandaloneRequirements {
					return fmt.Errorf("closed Auto Island new disagrees with debug mode or profile")
				}
				newCalls++
			case runtimeabi.MemoryRuntimeIslandMakeV2Symbol,
				runtimeabi.MemoryRuntimeIslandResetV2Symbol,
				runtimeabi.MemoryRuntimeIslandDropV2Symbol:
				if bits&autoIslandStandaloneRequirements != autoIslandStandaloneRequirements {
					return fmt.Errorf("closed Auto Island call lacks its Island profile")
				}
			case runtimeabi.MemoryRuntimeAllocateV2Symbol,
				runtimeabi.MemoryRuntimeDropBeginV2Symbol,
				runtimeabi.MemoryRuntimeDropFinishV2Symbol:
				if bits&tobj.ObjectRequirementUsesMemoryV1 == 0 {
					return fmt.Errorf("closed Auto Island heap call lacks its Memory profile")
				}
			default:
				return fmt.Errorf(
					"closed Auto Island source calls an unproved private entry %q",
					relocation.Name,
				)
			}
		}
	}
	if newCalls == 0 {
		return fmt.Errorf("closed Auto Island source has no native Island construction")
	}
	return nil
}

package compiler

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"tetra_language/compiler/internal/abisuite"
	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/backend/linux_x32"
	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/linux_x86"
	"tetra_language/compiler/internal/backend/macos_x64"
	"tetra_language/compiler/internal/backend/wasm32_wasi"
	"tetra_language/compiler/internal/backend/wasm32_web"
	"tetra_language/compiler/internal/backend/windows_x64"
	"tetra_language/compiler/internal/backend/x64"
	buildapi "tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildlink"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildplan"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/buildwasm"
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/faultabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/optlevel"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/version"
	"tetra_language/compiler/selfhostrt"
	ctarget "tetra_language/compiler/target"
	"time"
)

// ---- buildapi_aliases.go ----

type EmitMode = buildapi.EmitMode

const (
	EmitExe          = buildapi.EmitExe
	EmitObject       = buildapi.EmitObject
	EmitLibrary      = buildapi.EmitLibrary
	EmitNativeObject = buildapi.EmitNativeObject
	EmitBinary       = buildapi.EmitBinary
	EmitStaticLib    = buildapi.EmitStaticLib
	EmitSharedLib    = buildapi.EmitSharedLib
)

type RuntimeMode = buildapi.RuntimeMode

const (
	RuntimeAuto     = buildapi.RuntimeAuto
	RuntimeSelfHost = buildapi.RuntimeSelfHost
	RuntimeBuiltin  = buildapi.RuntimeBuiltin
)

type BuildOptions = buildapi.BuildOptions

type OptimizationLevel = optlevel.Level

const (
	OptimizeNone       = optlevel.O0
	OptimizeBasic      = optlevel.O1
	OptimizeRelease    = optlevel.O2
	OptimizeAggressive = optlevel.O3
	OptimizeSize       = optlevel.Os
)

type MemoryRuntimePolicy = buildapi.MemoryRuntimePolicy

const (
	MemoryRuntimeAuto   = buildapi.MemoryRuntimeAuto
	MemoryRuntimeLegacy = buildapi.MemoryRuntimeLegacy
	MemoryRuntimeV2     = buildapi.MemoryRuntimeV2
	MemoryRuntimeNone   = buildapi.MemoryRuntimeNone
)

type BuildStats = buildapi.BuildStats

// ---- compiler_actor_dispatch.go ----

func buildActorDispatchFunc(entries []string, checked *semantics.CheckedProgram) (IRFunc, error) {
	return buildruntime.BuildActorDispatchFunc(entries, checked)
}

func buildActorMainEntryIDFunc(mainName string) (IRFunc, error) {
	return buildruntime.BuildActorMainEntryIDFunc(mainName)
}

// ---- compiler_actor_usage.go ----

func collectActorEntries(checked *semantics.CheckedProgram) (bool, []string, int, error) {
	return buildruntime.CollectActorEntries(checked)
}

func collectActorStateRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectActorStateRuntimeUsage(checked)
}

func collectActorStateRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectActorStateRuntimeUsagePosition(checked)
}

func collectActorRuntimeUsagePosition(checked *semantics.CheckedProgram) (bool, frontend.Position) {
	return buildruntime.CollectActorRuntimeUsagePosition(checked)
}

func collectActorSystemReceiveRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectActorSystemReceiveRuntimeUsagePosition(checked)
}

func collectTaskRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectTaskRuntimeUsage(checked)
}

func collectTaskRuntimeUsagePosition(checked *semantics.CheckedProgram) (bool, frontend.Position) {
	return buildruntime.CollectTaskRuntimeUsagePosition(checked)
}

func collectTaskGroupRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectTaskGroupRuntimeUsage(checked)
}

func collectTypedTaskRuntimeUsage(checked *semantics.CheckedProgram) (bool, int) {
	return buildruntime.CollectTypedTaskRuntimeUsage(checked)
}

// ---- compiler_link_objects.go ----

func loadWorldForBuild(inputPath string, opt BuildOptions) (*World, error) {
	if opt.ProjectRoot == "" && len(opt.SourceRoots) == 0 && len(opt.DependencyRoots) == 0 {
		return module.LoadWorld(inputPath)
	}
	return module.LoadWorldOpt(inputPath, module.LoadOptions{
		Root:            opt.ProjectRoot,
		SourceRoots:     opt.SourceRoots,
		DependencyRoots: opt.DependencyRoots,
		PrimaryWins:     opt.PrimaryModuleOverrides,
	})
}

func rejectInterfaceModulesForCodegen(world *World) error {
	modules := sortedInterfaceModules(world)
	if len(modules) == 0 {
		return nil
	}
	return fmt.Errorf(
		("interface-only module '%s' cannot be linked; use --interface-" +
			"only or provide source/object implementation"),
		modules[0],
	)
}

func readLinkObjects(paths []string, target string) ([]linkedObject, error) {
	linked, err := buildlink.ReadLinkObjects(paths, target)
	if err != nil {
		return nil, err
	}
	return rootLinkedObjects(linked), nil
}

func validateLinkedObjectSymbols(current linkedObject, seen map[string]linkedObject) error {
	buildSeen := make(map[string]buildlink.LinkedObject, len(seen))
	for name, linked := range seen {
		buildSeen[name] = buildLinkedObject(linked)
	}
	if err := buildlink.ValidateLinkedObjectSymbols(
		buildLinkedObject(current),
		buildSeen,
	); err != nil {
		return err
	}
	for name, linked := range buildSeen {
		if _, exists := seen[name]; !exists {
			seen[name] = rootLinkedObject(linked)
		}
	}
	return nil
}

func validateInterfaceImplementationProviders(
	world *World,
	checked *semantics.CheckedProgram,
	linked []linkedObject,
) error {
	return buildlink.ValidateInterfaceImplementationProviders(
		world,
		checked,
		buildLinkedObjects(linked),
	)
}

func validateInterfaceImplementationSymbols(
	world *World,
	checked *semantics.CheckedProgram,
	module string,
	obj *Object,
	path string,
) error {
	return buildlink.ValidateInterfaceImplementationSymbols(world, checked, module, obj, path)
}

func unsupportedInterfaceModuleGenericSymbols(world *World, module string) []string {
	return buildlink.UnsupportedInterfaceModuleGenericSymbols(world, module)
}

func expectedInterfaceModuleSymbols(world *World, module string) []string {
	return buildlink.ExpectedInterfaceModuleSymbols(world, module)
}

func qualifyObjectSymbol(module, name string) string {
	return buildlink.QualifyObjectSymbol(module, name)
}

func interfaceOnlyBuildStats(world *World) *BuildStats {
	stats := &BuildStats{InterfaceModules: sortedInterfaceModules(world)}
	applyBuildSourceProvenance(stats, world)
	return stats
}

func applyBuildSourceProvenance(stats *BuildStats, world *World) {
	if stats == nil || world == nil {
		return
	}
	units := make([]buildapi.BuildSourceUnit, 0, len(world.Files))
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		module := file.Module
		if module == "" {
			module = "__entry"
		}
		digest := sha256.Sum256(file.Src)
		units = append(units, buildapi.BuildSourceUnit{
			Module: module,
			SHA256: fmt.Sprintf("%x", digest[:]),
		})
	}
	sort.Slice(units, func(i, j int) bool {
		if units[i].Module != units[j].Module {
			return units[i].Module < units[j].Module
		}
		return units[i].SHA256 < units[j].SHA256
	})
	raw, err := json.Marshal(units)
	if err != nil {
		panic("compiler: source provenance JSON marshal failed: " + err.Error())
	}
	closure := sha256.Sum256(raw)
	stats.CompilerVersion = version.CompilerVersion
	stats.SourceClosureSHA256 = fmt.Sprintf("%x", closure[:])
	stats.SourceUnits = units
}

func sortedInterfaceModules(world *World) []string {
	return buildlink.SortedInterfaceModules(world)
}

func buildLinkedObject(linked linkedObject) buildlink.LinkedObject {
	return buildlink.LinkedObject{
		Path:        linked.path,
		Object:      linked.obj,
		ContentHash: linked.contentHash,
	}
}

func rootLinkedObject(linked buildlink.LinkedObject) linkedObject {
	return linkedObject{
		path:        linked.Path,
		obj:         linked.Object,
		contentHash: linked.ContentHash,
	}
}

func buildLinkedObjects(linked []linkedObject) []buildlink.LinkedObject {
	if len(linked) == 0 {
		return nil
	}
	out := make([]buildlink.LinkedObject, 0, len(linked))
	for _, item := range linked {
		out = append(out, buildLinkedObject(item))
	}
	return out
}

func rootLinkedObjects(linked []buildlink.LinkedObject) []linkedObject {
	if len(linked) == 0 {
		return nil
	}
	out := make([]linkedObject, 0, len(linked))
	for _, item := range linked {
		out = append(out, rootLinkedObject(item))
	}
	return out
}

func linkedObjectObjects(linked []linkedObject) []*Object {
	if len(linked) == 0 {
		return nil
	}
	out := make([]*Object, 0, len(linked))
	for _, item := range linked {
		out = append(out, item.obj)
	}
	return out
}

func buildTagFromOptions(opt BuildOptions, linkedObjects []linkedObject) string {
	return buildplan.BuildTagFromOptions(opt, buildLinkedObjects(linkedObjects))
}

// ---- compiler_native_link.go ----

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
		objectsReferenceRuntimeSymbol(runtimeInputs, runtimeabi.ActorFutureStartSymbol)) {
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
	runtimeObjectPlan := buildruntime.DecideRuntimeObjectPlan(
		native.triple,
		opt.RuntimeObjectPath != "",
		buildruntime.CapabilitiesForTarget(native.triple),
		buildruntime.RuntimeObjectPlanUsage{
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
		},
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
		if !opt.MemoryRuntimeV2 && !runtimeObjectPlan.ExecutionKernel &&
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
	ordinaryDynamicProduct := native.triple == "linux-x64" && !opt.MemoryRuntimeV2 &&
		(objectsHaveLinuxDynamicImportsV1(objects) ||
			objectsHaveLinuxDynamicImportsV1(linkedObjectObjects(linkedObjects)))
	nativeAsync := stackfulAwait || scopedFutures || waitIO
	darwinLegacyTasks := tasksUsed || taskGroupsUsed || typedTasksUsed || timeRuntimeUsed
	darwinScheduler := native.triple == "macos-x64" && coreRuntimeUsed &&
		(nativeAsync || !darwinLegacyTasks)
	if nativeAsync && (!builtinScheduler || !runtimeabi.HasNativeActorAsync(native.triple) ||
		opt.RuntimeObjectPath != "" || ordinaryDynamicProduct) {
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
	memoryRuntimeV2Linked := opt.MemoryRuntimeV2 &&
		(objectsReferenceMemoryRuntimeV2(objects) || mainUsesInheritedBinding)
	if ordinaryDynamicProduct != (native.triple == "linux-x64" &&
		objectsHaveLinuxDynamicImportsV1(objects) && !opt.MemoryRuntimeV2) {
		return fmt.Errorf("ordinary dynamic product classification changed after runtime selection")
	}
	runtimeTrustProduct := (objectsRequireKernelMemrtV1(objects) ||
		objectsRequireIslandBackingV1(objects)) &&
		!ordinaryDynamicProduct
	if closedOrigin != nil && memoryRuntimeV2Linked && !runtimeTrustProduct {
		return fmt.Errorf("closed Auto Island lost its runtime-trust product")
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
	if native.selection.Options().DebugInfo {
		return fmt.Errorf("debug info is unavailable for the frozen memory runtime ELF layout")
	}
	return buildnative.LinkLinuxX64RuntimeTrustV1(
		outputPath,
		objects,
		mainName,
		profile,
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

func validateAutoIslandClosedSelectedProductV2(
	objects []*Object,
	sourceCount int,
	islandsDebug bool,
) error {
	if sourceCount <= 0 || sourceCount > len(objects) {
		return fmt.Errorf("closed Auto Island selected product lost its source prefix")
	}
	if err := validateAutoIslandClosedSourceObjectClosureV2(
		objects[:sourceCount],
		islandsDebug,
	); err != nil {
		return err
	}
	if objectsHaveLinuxDynamicImportsV1(objects) ||
		buildruntime.ObjectsReferenceExecutionKernelV1(objects) ||
		objectsRequireKernelMemrtV1(objects) ||
		!objectsRequireIslandBackingV1(objects) {
		return fmt.Errorf("closed Auto Island selected product is not Standalone")
	}
	for _, object := range objects {
		if object == nil || object.Target != "linux-x64" || object.RequirementProfile == nil ||
			object.RequirementProfile.Target != "linux-x64" ||
			object.RequirementProfile.Requirements&^autoIslandStandaloneRequirements != 0 {
			return fmt.Errorf("closed Auto Island selected product has a foreign requirement")
		}
		if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
			return fmt.Errorf("closed Auto Island selected product has an invalid profile: %w", err)
		}
	}
	return nil
}

func validateClosedIslandOriginPrefixV2(
	objects []*Object, origin *linkcore.ClosedIslandLinkOriginV1,
) error {
	if origin == nil || len(objects) != len(origin.Sources)+len(origin.Generated) {
		return fmt.Errorf("closed Auto Island object prefix has an unrecorded object")
	}
	for i, source := range origin.Sources {
		if objects[i] != source.ObjectV1() {
			return fmt.Errorf("closed Auto Island source object pointer changed")
		}
	}
	for i, generated := range origin.Generated {
		if objects[len(origin.Sources)+i] != generated.ObjectV1() {
			return fmt.Errorf("closed Auto Island generated object pointer changed")
		}
	}
	return nil
}

func objectSymbolSlotSignature(
	objects []*Object,
	name string,
) (int, int, error) {
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, symbol := range object.Symbols {
			if symbol.Name != name {
				continue
			}
			if !symbol.HasSignature {
				return 0, 0, fmt.Errorf(
					"memory runtime v2 main %q has no slot signature",
					name,
				)
			}
			return symbol.ParamSlots, symbol.ReturnSlots, nil
		}
	}
	return 0, 0, fmt.Errorf(
		"memory runtime v2 main %q is missing from linked objects",
		name,
	)
}

func objectsReferencePrivacyBrokerV1(objects []*Object) bool {
	required := make(map[string]struct{})
	for _, name := range runtimeabi.RequiredPrivacyBrokerSymbolsV1() {
		required[name] = struct{}{}
	}
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, reloc := range object.Relocs {
			if _, ok := required[reloc.Name]; ok {
				return true
			}
		}
	}
	return false
}

func objectsReferenceRuntimeSymbol(objects []*Object, name string) bool {
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, reloc := range object.Relocs {
			if reloc.Name == name {
				return true
			}
		}
	}
	return false
}

// ---- compiler_runtime_caps.go ----

type runtimeUsageProfile struct {
	actorSystemReceiveUsed bool
	actorStateUsed         bool
	tasksUsed              bool
	taskGroupsUsed         bool
	typedTasksUsed         bool
	typedTaskMaxSlots      int
	timeRuntimeUsed        bool
	filesystemUsed         bool
	netUsed                bool
	netRuntimeSymbols      []string
	surfaceUsed            bool
	distributedActorsUsed  bool
	actorSpawnCount        int
}

func (u runtimeUsageProfile) buildRuntimeUsage() buildruntime.UsageProfile {
	return buildruntime.UsageProfile{
		ActorSystemReceiveUsed: u.actorSystemReceiveUsed,
		ActorStateUsed:         u.actorStateUsed,
		TasksUsed:              u.tasksUsed,
		TaskGroupsUsed:         u.taskGroupsUsed,
		TypedTasksUsed:         u.typedTasksUsed,
		TypedTaskMaxSlots:      u.typedTaskMaxSlots,
		TimeRuntimeUsed:        u.timeRuntimeUsed,
		FilesystemUsed:         u.filesystemUsed,
		NetUsed:                u.netUsed,
		NetRuntimeSymbols:      u.netRuntimeSymbols,
		SurfaceUsed:            u.surfaceUsed,
		DistributedActorsUsed:  u.distributedActorsUsed,
		ActorSpawnCount:        u.actorSpawnCount,
	}
}

const unlimitedActorSpawns = buildruntime.UnlimitedActorSpawns

type nativeRuntimeCapabilities struct {
	actors                   bool
	actorState               bool
	tasks                    bool
	taskGroups               bool
	typedTasks               bool
	time                     bool
	timeOnlyWithoutScheduler bool
	filesystem               bool
	networking               bool
	surface                  bool
	distributedActors        bool
	maxActorSpawns           int
	maxTypedTaskSlots        int
	builtinRuntime           bool
	selfHostActorsRuntime    bool
	selfHostTimeRuntime      bool
}

func nativeRuntimeCapabilitiesForTarget(target string) nativeRuntimeCapabilities {
	caps := buildruntime.CapabilitiesForTarget(target)
	return nativeRuntimeCapabilities{
		actors:                   caps.Actors,
		actorState:               caps.ActorState,
		tasks:                    caps.Tasks,
		taskGroups:               caps.TaskGroups,
		typedTasks:               caps.TypedTasks,
		time:                     caps.Time,
		timeOnlyWithoutScheduler: caps.TimeOnlyWithoutScheduler,
		filesystem:               caps.Filesystem,
		networking:               caps.Networking,
		surface:                  caps.Surface,
		distributedActors:        caps.DistributedActors,
		maxActorSpawns:           caps.MaxActorSpawns,
		maxTypedTaskSlots:        caps.MaxTypedTaskSlots,
		builtinRuntime:           caps.BuiltinRuntime,
		selfHostActorsRuntime:    caps.SelfHostActorsRuntime,
		selfHostTimeRuntime:      caps.SelfHostTimeRuntime,
	}
}

func allocationPlanForIRFuncs(plan *allocplan.Plan, funcs []IRFunc) *allocplan.Plan {
	if plan == nil {
		return nil
	}
	names := map[string]bool{}
	for _, fn := range funcs {
		names[fn.Name] = true
	}
	out := &allocplan.Plan{Totals: plan.Totals}
	for _, fn := range plan.Functions {
		if names[fn.Name] {
			out.Functions = append(out.Functions, fn)
		}
	}
	return out
}

func selectRuntimeMode(requested RuntimeMode, usage runtimeUsageProfile) (RuntimeMode, error) {
	return buildruntime.SelectRuntimeMode(requested, usage.buildRuntimeUsage())
}

func runtimeModeForNativeTarget(
	target string,
	requested RuntimeMode,
	selected RuntimeMode,
	usage runtimeUsageProfile,
) (RuntimeMode, error) {
	return buildruntime.RuntimeModeForNativeTarget(
		target,
		requested,
		selected,
		usage.buildRuntimeUsage(),
	)
}

func selectRuntimeModeForNativeTarget(
	target string,
	requested RuntimeMode,
	usage runtimeUsageProfile,
) (RuntimeMode, error) {
	return buildruntime.SelectRuntimeModeForNativeTarget(
		target,
		requested,
		usage.buildRuntimeUsage(),
	)
}

func selfHostRuntimeSupportsNativeUsage(target string, usage runtimeUsageProfile) bool {
	return buildruntime.SelfHostRuntimeSupportsNativeUsage(target, usage.buildRuntimeUsage())
}

func requiredActorRuntimeSymbols() []string {
	return buildruntime.RequiredActorRuntimeSymbols()
}

func requiredActorStateRuntimeSymbols() []string {
	return buildruntime.RequiredActorStateRuntimeSymbols()
}

func requiredDistributedActorRuntimeSymbols() []string {
	return buildruntime.RequiredDistributedActorRuntimeSymbols()
}

func requiredTaskRuntimeSymbols() []string {
	return buildruntime.RequiredTaskRuntimeSymbols()
}

func requiredTaskGroupRuntimeSymbols() []string {
	return buildruntime.RequiredTaskGroupRuntimeSymbols()
}

func requiredTypedTaskRuntimeSymbols(maxSlots int) []string {
	return buildruntime.RequiredTypedTaskRuntimeSymbols(maxSlots)
}

func requiredTimeRuntimeSymbols() []string {
	return buildruntime.RequiredTimeRuntimeSymbols()
}

func requiredFilesystemRuntimeSymbols() []string {
	return buildruntime.RequiredFilesystemRuntimeSymbols()
}

func requiredNetRuntimeSymbols() []string {
	return buildruntime.RequiredNetRuntimeSymbols()
}

func targetSupportsNetRuntimeUsage(target string, usage netRuntimeUsageProfile) bool {
	return buildruntime.TargetSupportsNetRuntimeSymbols(target, usage.requiredSymbols())
}

func targetSupportsNetRuntimeSymbols(target string, symbols []string) bool {
	return buildruntime.TargetSupportsNetRuntimeSymbols(target, symbols)
}

func unsupportedNetRuntimeUsagePosition(
	target string,
	usage netRuntimeUsageProfile,
) (frontend.Position, bool) {
	supported := supportedNetRuntimeSymbolsForTarget(target)
	for _, symbol := range usage.requiredSymbols() {
		if _, ok := supported[symbol]; ok {
			continue
		}
		if pos, ok := usage.symbolPositions[symbol]; ok {
			return pos, true
		}
		return usage.firstPos, true
	}
	return frontend.Position{}, false
}

func supportedNetRuntimeSymbolsForTarget(target string) map[string]struct{} {
	return buildruntime.SupportedNetRuntimeSymbolsForTarget(target)
}

func requiredSurfaceRuntimeSymbols() []string {
	return buildruntime.RequiredSurfaceRuntimeSymbols()
}

type runtimeObjectSlotSignature struct {
	paramSlots  int
	returnSlots int
}

func runtimeObjectSignature(name string) (runtimeObjectSlotSignature, bool) {
	sig, ok := buildruntime.RuntimeObjectSignature(name)
	if !ok {
		return runtimeObjectSlotSignature{}, false
	}
	return runtimeObjectSlotSignature{
		paramSlots:  sig.ParamSlots,
		returnSlots: sig.ReturnSlots,
	}, true
}

func annotateRuntimeObjectSignatures(rt *Object) {
	buildruntime.AnnotateRuntimeObjectSignatures(rt)
}

func validateRuntimeObjectSymbols(rt *Object, missingObject string, required []string) error {
	return buildruntime.ValidateRuntimeObjectSymbols(rt, missingObject, required)
}

func validateActorRuntimeObject(rt *Object) error {
	return buildruntime.ValidateActorRuntimeObject(rt)
}

func validateActorSystemReceiveRuntimeObject(rt *Object) error {
	return buildruntime.ValidateActorSystemReceiveRuntimeObject(rt)
}

func validateActorTelemetryRuntimeObject(rt *Object) error {
	return buildruntime.ValidateActorTelemetryRuntimeObject(rt)
}

func validateActorStateRuntimeObject(rt *Object) error {
	return buildruntime.ValidateActorStateRuntimeObject(rt)
}

func validateDistributedActorRuntimeObject(rt *Object) error {
	return buildruntime.ValidateDistributedActorRuntimeObject(rt)
}

func validateTimeRuntimeObject(rt *Object) error {
	return buildruntime.ValidateTimeRuntimeObject(rt)
}

func validateFilesystemRuntimeObject(rt *Object) error {
	return buildruntime.ValidateFilesystemRuntimeObject(rt)
}

func validateNetRuntimeObject(rt *Object) error {
	return buildruntime.ValidateNetRuntimeObject(rt)
}

func validateNetRuntimeObjectForUsage(rt *Object, usage netRuntimeUsageProfile) error {
	return buildruntime.ValidateNetRuntimeObjectForSymbols(rt, usage.requiredSymbols())
}

func validateSurfaceRuntimeObject(rt *Object) error {
	return buildruntime.ValidateSurfaceRuntimeObject(rt)
}

func validateSurfaceV2RuntimeObjectForTarget(rt *Object, target string) error {
	return buildruntime.ValidateSurfaceV2RuntimeObjectForTarget(rt, target)
}

func validateTypedTaskRuntimeObject(rt *Object, maxSlots int) error {
	return buildruntime.ValidateTypedTaskRuntimeObject(rt, maxSlots)
}

func validateTaskRuntimeObject(rt *Object) error {
	return buildruntime.ValidateTaskRuntimeObject(rt)
}

func validateTaskGroupRuntimeObject(rt *Object) error {
	return buildruntime.ValidateTaskGroupRuntimeObject(rt)
}

// ---- compiler_runtime_usage.go ----

func validateNativeRuntimeBeforeCodegen(checked *semantics.CheckedProgram, target string) error {
	if checked == nil || target != "linux-x86" {
		return nil
	}
	typedTasksUsed, typedTaskMaxSlots := collectTypedTaskRuntimeUsage(checked)
	if !typedTasksUsed {
		return nil
	}
	_, tasksPos := collectTaskRuntimeUsagePosition(checked)
	caps := nativeRuntimeCapabilitiesForTarget(target)
	if caps.maxTypedTaskSlots > 0 && typedTaskMaxSlots > caps.maxTypedTaskSlots {
		return targetRuntimeDiagnostic(tasksPos, target, "staged typed task")
	}
	return nil
}

func collectDistributedActorRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectDistributedActorRuntimeUsagePosition(checked)
}

func collectTimeRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectTimeRuntimeUsage(checked)
}

func collectTimeRuntimeUsagePosition(checked *semantics.CheckedProgram) (bool, frontend.Position) {
	return buildruntime.CollectTimeRuntimeUsagePosition(checked)
}

func collectFilesystemRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectFilesystemRuntimeUsage(checked)
}

func collectFilesystemRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectFilesystemRuntimeUsagePosition(checked)
}

func collectNetRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectNetRuntimeUsage(checked)
}

func collectNetRuntimeUsagePosition(checked *semantics.CheckedProgram) (bool, frontend.Position) {
	return buildruntime.CollectNetRuntimeUsagePosition(checked)
}

type netRuntimeUsageProfile struct {
	used            bool
	firstPos        frontend.Position
	symbolPositions map[string]frontend.Position
}

func (u netRuntimeUsageProfile) requiredSymbols() []string {
	return u.buildRuntimeProfile().RequiredSymbols()
}

func (u netRuntimeUsageProfile) buildRuntimeProfile() buildruntime.NetRuntimeUsageProfile {
	return buildruntime.NetRuntimeUsageProfile{
		Used:            u.used,
		FirstPos:        u.firstPos,
		SymbolPositions: u.symbolPositions,
	}
}

func collectNetRuntimeUsageProfile(checked *semantics.CheckedProgram) netRuntimeUsageProfile {
	usage := buildruntime.CollectNetRuntimeUsageProfile(checked)
	return netRuntimeUsageProfile{
		used:            usage.Used,
		firstPos:        usage.FirstPos,
		symbolPositions: usage.SymbolPositions,
	}
}

func netRuntimeSymbolForBuiltin(name string) (string, bool) {
	return buildruntime.NetRuntimeSymbolForBuiltin(name)
}

func collectSurfaceRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectSurfaceRuntimeUsage(checked)
}

func collectSurfaceRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectSurfaceRuntimeUsagePosition(checked)
}

func collectSurfaceV2RuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectSurfaceV2RuntimeUsagePosition(checked)
}

func collectSurfaceV2TextRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectSurfaceV2TextRuntimeUsagePosition(checked)
}

func collectSurfaceV2AssetRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectSurfaceV2AssetRuntimeUsagePosition(checked)
}

func collectSurfaceV2VulkanRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectSurfaceV2VulkanRuntimeUsagePosition(checked)
}

func collectSurfaceHostV2RuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectSurfaceHostV2RuntimeUsagePosition(checked)
}

func collectSurfacePersistentKernelUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectSurfacePersistentKernelUsagePosition(checked)
}

// ---- compiler_wasm_ui.go ----

func buildObjectFileWithStatsOpt(
	inputPath, outputPath string,
	tgt ctarget.Target,
	opt BuildOptions,
) (*BuildStats, error) {
	requireMain := opt.Emit == EmitObject && !opt.InterfaceOnly
	codegenOptions := nativeCodegenOptionsForTarget(tgt, opt)

	world, err := loadWorldForBuild(inputPath, opt)
	if err != nil {
		return nil, err
	}
	if err := validateTargetExportedFFIAST(world, tgt.Triple); err != nil {
		return nil, err
	}
	checked, err := semantics.CheckWorldOpt(
		world,
		semanticsCheckOptionsForTarget(requireMain, tgt.Triple),
	)
	if err != nil {
		return nil, translateTargetExportedFFISemanticError(err, tgt.Triple)
	}
	if opt.InterfaceOnly {
		return interfaceOnlyBuildStats(world), nil
	}
	if err := rejectInterfaceModulesForCodegen(world); err != nil {
		return nil, err
	}
	if err := validateTargetExportedFFIABI(checked, tgt.Triple); err != nil {
		return nil, err
	}

	memoryState, err := buildMemoryStateForTarget(checked, tgt.Triple, opt)
	if err != nil {
		return nil, err
	}
	memoryPlanDigest, err := memoryState.ModulePlanDigest(world.EntryModule)
	if err != nil {
		return nil, err
	}
	loweringResult, err := lowerMemoryStateForBuild(checked, memoryState, tgt.Triple, opt, nil)
	if err != nil {
		return nil, err
	}
	if opt.Emit == EmitNativeObject || opt.Emit == EmitStaticLib || opt.Emit == EmitSharedLib {
		return emitNativeObjectWorld(outputPath, tgt, opt, world, checked, loweringResult)
	}
	funcs, err := loweringResult.ModuleFuncs(world.EntryModule)
	if err != nil {
		return nil, err
	}
	if err := validateTargetAtomicIR(funcs, tgt); err != nil {
		return nil, err
	}

	var obj *Object
	dataPrefix := checked.GlobalDataByModule[world.EntryModule]
	switch tgt.OS {
	case ctarget.OSLinux:
		switch tgt.Triple {
		case "linux-x86":
			obj, err = linux_x86.CodegenObjectLinuxX86WithOptionsAndDataPrefix(
				funcs,
				dataPrefix,
				codegenOptions,
			)
		case "linux-x64":
			obj, err = linux_x64.CodegenObjectLinuxX64WithOptionsAndDataPrefix(
				funcs,
				dataPrefix,
				codegenOptions,
			)
		case "linux-x32":
			obj, err = linux_x32.CodegenObjectLinuxX32WithOptionsAndDataPrefix(
				funcs,
				dataPrefix,
				codegenOptions,
			)
		default:
			return nil, fmt.Errorf(
				"target backend not implemented: %s (object codegen blocked)",
				tgt.Triple,
			)
		}
	case ctarget.OSWindows:
		obj, err = windows_x64.CodegenObjectWindowsX64WithOptionsAndDataPrefix(
			funcs,
			dataPrefix,
			codegenOptions,
		)
	case ctarget.OSMacOS:
		obj, err = macos_x64.CodegenObjectMacOSX64WithOptionsAndDataPrefix(
			funcs,
			dataPrefix,
			codegenOptions,
		)
	default:
		return nil, fmt.Errorf("unsupported target: %s", tgt.Triple)
	}
	if err != nil {
		return nil, err
	}

	obj.Target = tgt.Triple
	moduleName := world.EntryModule
	if moduleName == "" {
		moduleName = "__entry"
	}
	obj.Module = moduleName
	obj.CompilerVersion = version.CompilerVersion
	obj.MemoryPlanSchema = tobj.MemoryPlanSchemaV2
	obj.MemoryLoweringSchema = tobj.MemoryLoweringSchemaV2
	obj.MemoryPlanDigest = memoryPlanDigest
	obj.MemoryLoweringDigest, err = loweringResult.ModuleLoweringDigest(moduleName)
	if err != nil {
		return nil, err
	}
	file := world.ByModule[world.EntryModule]
	if file != nil {
		obj.SrcHash, err = sourceCacheHashV1(file)
		if err != nil {
			return nil, err
		}
		hash, err := interfaceFingerprintFromCheckedProgram(file, checked)
		if err != nil {
			return nil, err
		}
		obj.PublicAPIHash = hash
	}
	obj.WorldSigHash = cache.WorldSigHash(checked)

	if err := WriteObject(outputPath, obj); err != nil {
		return nil, err
	}
	stats := &BuildStats{
		CompiledModules: []string{moduleName},
		LoweredModules:  []string{moduleName},
	}
	applyBuildSourceProvenance(stats, world)
	return stats, nil
}

func buildWASM32WASIWithStatsOpt(
	inputPath, outputPath string,
	tgt ctarget.Target,
	opt BuildOptions,
) (*BuildStats, error) {
	if tgt.Triple != "wasm32-wasi" {
		return nil, fmt.Errorf("internal error: unexpected target for wasm backend: %s", tgt.Triple)
	}
	if opt.Emit != EmitExe {
		return nil, fmt.Errorf("wasm32-wasi supports only --emit=exe in this wave")
	}
	if opt.RuntimeObjectPath != "" {
		return nil, fmt.Errorf("wasm32-wasi does not support --runtime-object in this wave")
	}
	if opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" {
		return nil, fmt.Errorf("wasm32-wasi does not support trusted native runtime bundles")
	}
	if len(opt.LinkObjectPaths) > 0 {
		return nil, fmt.Errorf("wasm32-wasi does not support --link-object in this wave")
	}

	world, err := loadWorldForBuild(inputPath, opt)
	if err != nil {
		return nil, err
	}
	checked, err := semantics.CheckWorldOpt(
		world,
		semanticsCheckOptionsForTarget(!opt.InterfaceOnly, tgt.Triple),
	)
	if err != nil {
		return nil, err
	}
	if opt.InterfaceOnly {
		return interfaceOnlyBuildStats(world), nil
	}
	if err := rejectInterfaceModulesForCodegen(world); err != nil {
		return nil, err
	}

	modules := make([]string, 0, len(world.ByModule))
	for module := range world.ByModule {
		modules = append(modules, module)
	}
	sort.Strings(modules)

	var funcs []IRFunc
	var dataPrefix [][]byte
	globalOffset := 0
	stats := &BuildStats{
		CompiledModules: make([]string, 0, len(modules)),
		LoweredModules:  make([]string, 0, len(modules)),
	}
	applyBuildSourceProvenance(stats, world)
	if checked.SurfaceApp != nil {
		stats.SurfaceStateSlots = checked.SurfaceApp.StateSlots
		stats.SurfaceStateSchemaSHA256 = checked.SurfaceApp.StateSchemaSHA256
		stats.SurfaceActionCount = len(checked.SurfaceApp.Actions)
		stats.SurfaceActionSchemaSHA256 = checked.SurfaceApp.ActionSchemaSHA256
	}
	memoryState, err := buildMemoryStateForTarget(checked, tgt.Triple, opt)
	if err != nil {
		return nil, err
	}
	loweringResult, err := lowerMemoryStateForBuild(checked, memoryState, tgt.Triple, opt, nil)
	if err != nil {
		return nil, err
	}
	releaseReachable, err := releaseExecutableFunctionNames(loweringResult.Program, checked, opt)
	if err != nil {
		return nil, err
	}
	for _, module := range modules {
		moduleFuncs, err := loweringResult.ModuleFuncs(module)
		if err != nil {
			return nil, err
		}
		if releaseReachable != nil {
			moduleFuncs = filterReleaseReachableFunctions(moduleFuncs, releaseReachable)
		}
		stats.LoweredModules = append(stats.LoweredModules, module)
		stats.CompiledModules = append(stats.CompiledModules, module)
		funcs = append(funcs, relocateWASMGlobalSlots(moduleFuncs, globalOffset)...)
		moduleData := checked.GlobalDataByModule[module]
		dataPrefix = append(dataPrefix, moduleData...)
		globalOffset += len(moduleData)
	}
	if err := validateWASMIRPolicy(tgt.Triple, funcs); err != nil {
		return nil, err
	}
	if err := rejectUnsupportedWASMRuntimeBuiltins(funcs, tgt.Triple); err != nil {
		return nil, err
	}
	obj, err := wasm32_wasi.CodegenObjectWithDataPrefix(funcs, checked.MainName, dataPrefix)
	if err != nil {
		return nil, err
	}
	wasmBytes, err := wasm32_wasi.LinkObject(obj)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(outputPath, wasmBytes, 0o755); err != nil {
		return nil, err
	}
	if err := emitUIArtifacts(outputPath, tgt.Triple, checked); err != nil {
		return nil, err
	}
	if err := emitExplainReports(
		outputPath,
		tgt.Triple,
		checked,
		opt,
		memoryState,
		loweringResult,
	); err != nil {
		return nil, err
	}
	return stats, nil
}

func buildWASM32WEBWithStatsOpt(
	inputPath, outputPath string,
	tgt ctarget.Target,
	opt BuildOptions,
) (*BuildStats, error) {
	phaseStarted := time.Now()
	phaseDurations := make(map[string]int64, 8)
	finishPhase := func(name string) {
		now := time.Now()
		phaseDurations[name] = now.Sub(phaseStarted).Milliseconds()
		phaseStarted = now
	}
	if tgt.Triple != "wasm32-web" {
		return nil, fmt.Errorf("internal error: unexpected target for wasm backend: %s", tgt.Triple)
	}
	if opt.Emit != EmitExe {
		return nil, fmt.Errorf("wasm32-web supports only --emit=exe in this wave")
	}
	if opt.RuntimeObjectPath != "" {
		return nil, fmt.Errorf("wasm32-web does not support --runtime-object in this wave")
	}
	if opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" {
		return nil, fmt.Errorf("wasm32-web does not support unsafe native runtime bundles")
	}
	if opt.TrustedRuntimeBundleID != "" &&
		opt.TrustedRuntimeBundleID != buildnative.CompilerOwnedSurfaceV2CoreBundleID {
		return nil, fmt.Errorf(
			"unknown compiler-owned trusted runtime bundle %q",
			opt.TrustedRuntimeBundleID,
		)
	}
	if len(opt.LinkObjectPaths) > 0 {
		return nil, fmt.Errorf("wasm32-web does not support --link-object in this wave")
	}

	world, err := loadWorldForBuild(inputPath, opt)
	if err != nil {
		return nil, err
	}
	finishPhase("load")
	checked, err := semantics.CheckWorldOpt(
		world,
		semanticsCheckOptionsForTarget(!opt.InterfaceOnly, tgt.Triple),
	)
	if err != nil {
		return nil, err
	}
	finishPhase("semantics")
	surfaceV2TextRuntimeUsed, _ := collectSurfaceV2TextRuntimeUsagePosition(checked)
	surfaceV2AssetRuntimeUsed, _ := collectSurfaceV2AssetRuntimeUsagePosition(checked)
	surfaceV2SupportRuntimeUsed := surfaceV2TextRuntimeUsed || surfaceV2AssetRuntimeUsed
	if opt.InterfaceOnly {
		return interfaceOnlyBuildStats(world), nil
	}
	if err := rejectInterfaceModulesForCodegen(world); err != nil {
		return nil, err
	}

	modules := make([]string, 0, len(world.ByModule))
	for module := range world.ByModule {
		modules = append(modules, module)
	}
	sort.Strings(modules)

	var funcs []IRFunc
	var dataPrefix [][]byte
	globalOffset := 0
	stats := &BuildStats{
		CompiledModules:  make([]string, 0, len(modules)),
		LoweredModules:   make([]string, 0, len(modules)),
		PhaseDurationsMS: phaseDurations,
	}
	applyBuildSourceProvenance(stats, world)
	if checked.SurfaceApp != nil {
		stats.SurfaceStateSlots = checked.SurfaceApp.StateSlots
		stats.SurfaceStateSchemaSHA256 = checked.SurfaceApp.StateSchemaSHA256
		stats.SurfaceActionCount = len(checked.SurfaceApp.Actions)
		stats.SurfaceActionSchemaSHA256 = checked.SurfaceApp.ActionSchemaSHA256
	}
	memoryState, err := buildMemoryStateForTarget(checked, tgt.Triple, opt)
	if err != nil {
		return nil, err
	}
	finishPhase("memory")
	loweringResult, err := lowerMemoryStateForBuild(checked, memoryState, tgt.Triple, opt, nil)
	if err != nil {
		return nil, err
	}
	finishPhase("lower")
	releaseReachable, err := releaseExecutableFunctionNames(loweringResult.Program, checked, opt)
	if err != nil {
		return nil, err
	}
	for _, module := range modules {
		moduleFuncs, err := loweringResult.ModuleFuncs(module)
		if err != nil {
			return nil, err
		}
		if releaseReachable != nil {
			moduleFuncs = filterReleaseReachableFunctions(moduleFuncs, releaseReachable)
		}
		stats.LoweredModules = append(stats.LoweredModules, module)
		stats.CompiledModules = append(stats.CompiledModules, module)
		funcs = append(funcs, relocateWASMGlobalSlots(moduleFuncs, globalOffset)...)
		moduleData := checked.GlobalDataByModule[module]
		dataPrefix = append(dataPrefix, moduleData...)
		globalOffset += len(moduleData)
	}
	finishPhase("collect")
	if err := validateWASMIRPolicy(tgt.Triple, funcs); err != nil {
		return nil, err
	}
	if err := rejectUnsupportedWASMRuntimeBuiltins(funcs, tgt.Triple); err != nil {
		return nil, err
	}
	obj, err := wasm32_web.CodegenObjectWithDataPrefix(funcs, checked.MainName, dataPrefix)
	if err != nil {
		return nil, err
	}
	stats.WASMFunctionNames = wasm32_web.FunctionIndexNames(obj)
	finishPhase("codegen")
	wasmBytes, err := wasm32_web.LinkObject(obj)
	if err != nil {
		return nil, err
	}
	finishPhase("link")
	var textRuntime []byte
	if surfaceV2SupportRuntimeUsed {
		textRuntime, err = wasm32_web.VerifiedTextRuntimeModule()
		if err != nil {
			return nil, err
		}
	}

	loader := wasm32_web.LoaderModule(filepath.Base(outputPath))
	var surfacePage []byte
	if checked.SurfaceApp != nil {
		surfacePage = wasm32_web.SurfaceHTMLPage(
			filepath.Base(outputPath),
			filepath.Base(wasmWebLoaderPath(outputPath)),
		)
	}
	if err := emitUIArtifacts(outputPath, tgt.Triple, checked); err != nil {
		return nil, err
	}
	if err := emitExplainReports(
		outputPath,
		tgt.Triple,
		checked,
		opt,
		memoryState,
		loweringResult,
	); err != nil {
		return nil, err
	}
	if err := publishWASMWebArtifactSetWithRename(wasmWebArtifactSet{
		OutputPath:     outputPath,
		App:            wasmBytes,
		Loader:         loader,
		TextRuntime:    textRuntime,
		HasTextRuntime: surfaceV2SupportRuntimeUsed,
		SurfacePage:    surfacePage,
		HasSurfacePage: checked.SurfaceApp != nil,
		StateSlots:     stats.SurfaceStateSlots,
		StateSchema:    stats.SurfaceStateSchemaSHA256,
		ActionCount:    stats.SurfaceActionCount,
		ActionSchema:   stats.SurfaceActionSchemaSHA256,
	}, os.Rename); err != nil {
		return nil, err
	}
	finishPhase("publish")
	return stats, nil
}

func wasmWebLoaderPath(outputPath string) string {
	return buildwasm.WebLoaderPath(outputPath)
}

const wasmWebGenerationManifestSchema = "tetra.wasm-web-generation.v1"

type wasmWebArtifactSet struct {
	OutputPath     string
	App            []byte
	Loader         []byte
	TextRuntime    []byte
	HasTextRuntime bool
	SurfacePage    []byte
	HasSurfacePage bool
	StateSlots     int
	StateSchema    string
	ActionCount    int
	ActionSchema   string
}

type wasmWebGenerationArtifact struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

type wasmWebGenerationManifest struct {
	Schema       string                     `json:"schema"`
	Generation   string                     `json:"generation_sha256"`
	App          wasmWebGenerationArtifact  `json:"app"`
	Loader       wasmWebGenerationArtifact  `json:"loader"`
	TextRuntime  *wasmWebGenerationArtifact `json:"text_runtime,omitempty"`
	SurfacePage  *wasmWebGenerationArtifact `json:"surface_page,omitempty"`
	StateSlots   int                        `json:"surface_state_slots,omitempty"`
	StateSchema  string                     `json:"surface_state_schema_sha256,omitempty"`
	ActionCount  int                        `json:"surface_action_count,omitempty"`
	ActionSchema string                     `json:"surface_action_schema_sha256,omitempty"`
}

func wasmWebGenerationManifestPath(outputPath string) string {
	return uiArtifactBasePath(outputPath) + ".wasm-web-generation.json"
}

func wasmWebSurfacePagePath(outputPath string) string {
	return uiArtifactBasePath(outputPath) + ".surface.html"
}

func wasmWebArtifactDigest(raw []byte) string {
	digest := sha256.Sum256(raw)
	return fmt.Sprintf("%x", digest)
}

func wasmWebGenerationDigest(artifacts ...[]byte) string {
	digest := sha256.New()
	for _, artifact := range artifacts {
		artifactDigest := sha256.Sum256(artifact)
		_, _ = digest.Write(artifactDigest[:])
	}
	return fmt.Sprintf("%x", digest.Sum(nil))
}

func buildWASMWebGenerationManifest(set wasmWebArtifactSet) ([]byte, error) {
	manifest := wasmWebGenerationManifest{
		Schema: wasmWebGenerationManifestSchema,
		App: wasmWebGenerationArtifact{
			File: filepath.Base(
				set.OutputPath,
			), SHA256: wasmWebArtifactDigest(set.App), Bytes: len(set.App),
		},
		Loader: wasmWebGenerationArtifact{
			File: filepath.Base(
				wasmWebLoaderPath(set.OutputPath),
			), SHA256: wasmWebArtifactDigest(set.Loader), Bytes: len(set.Loader),
		},
		StateSlots:   set.StateSlots,
		StateSchema:  set.StateSchema,
		ActionCount:  set.ActionCount,
		ActionSchema: set.ActionSchema,
	}
	if set.HasTextRuntime {
		artifact := wasmWebGenerationArtifact{
			File:   filepath.Base(wasm32_web.TextRuntimeSidecarPath(set.OutputPath)),
			SHA256: wasmWebArtifactDigest(set.TextRuntime),
			Bytes:  len(set.TextRuntime),
		}
		manifest.TextRuntime = &artifact
		manifest.Generation = wasmWebGenerationDigest(set.App, set.Loader, set.TextRuntime)
	} else {
		manifest.Generation = wasmWebGenerationDigest(set.App, set.Loader)
	}
	if set.HasSurfacePage {
		artifact := wasmWebGenerationArtifact{
			File:   filepath.Base(wasmWebSurfacePagePath(set.OutputPath)),
			SHA256: wasmWebArtifactDigest(set.SurfacePage),
			Bytes:  len(set.SurfacePage),
		}
		manifest.SurfacePage = &artifact
		if set.HasTextRuntime {
			manifest.Generation = wasmWebGenerationDigest(
				set.App,
				set.Loader,
				set.TextRuntime,
				set.SurfacePage,
			)
		} else {
			manifest.Generation = wasmWebGenerationDigest(set.App, set.Loader, set.SurfacePage)
		}
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

type wasmWebPublishItem struct {
	path    string
	raw     []byte
	mode    os.FileMode
	present bool
	staged  string
	backup  string
	hadOld  bool
}

func publishWASMWebArtifactSetWithRename(
	set wasmWebArtifactSet,
	rename func(string, string) error,
) error {
	if strings.TrimSpace(set.OutputPath) == "" || len(set.App) == 0 || len(set.Loader) == 0 {
		return fmt.Errorf("wasm32-web artifact set is incomplete")
	}
	if set.HasTextRuntime && len(set.TextRuntime) == 0 {
		return fmt.Errorf("wasm32-web text runtime artifact is empty")
	}
	if set.HasSurfacePage && len(set.SurfacePage) == 0 {
		return fmt.Errorf("wasm32-web Surface page artifact is empty")
	}
	if rename == nil {
		return fmt.Errorf("wasm32-web artifact rename function is missing")
	}
	manifest, err := buildWASMWebGenerationManifest(set)
	if err != nil {
		return fmt.Errorf("build wasm32-web generation manifest: %w", err)
	}
	directory := filepath.Dir(set.OutputPath)
	staging, err := os.MkdirTemp(directory, ".tetra-web-generation-")
	if err != nil {
		return fmt.Errorf("create wasm32-web generation staging directory: %w", err)
	}
	defer os.RemoveAll(staging)
	items := []wasmWebPublishItem{
		{path: set.OutputPath, raw: set.App, mode: 0o755, present: true},
		{
			path:    wasm32_web.TextRuntimeSidecarPath(set.OutputPath),
			raw:     set.TextRuntime,
			mode:    0o644,
			present: set.HasTextRuntime,
		},
		{path: wasmWebLoaderPath(set.OutputPath), raw: set.Loader, mode: 0o644, present: true},
		{
			path:    wasmWebSurfacePagePath(set.OutputPath),
			raw:     set.SurfacePage,
			mode:    0o644,
			present: set.HasSurfacePage,
		},
		{
			path:    wasmWebGenerationManifestPath(set.OutputPath),
			raw:     manifest,
			mode:    0o644,
			present: true,
		},
	}
	for index := range items {
		items[index].staged = filepath.Join(staging, fmt.Sprintf("artifact-%d", index))
		items[index].backup = filepath.Join(staging, fmt.Sprintf(".backup-%d", index))
		if !items[index].present {
			continue
		}
		file, openErr := os.OpenFile(
			items[index].staged,
			os.O_WRONLY|os.O_CREATE|os.O_EXCL,
			items[index].mode,
		)
		if openErr != nil {
			return fmt.Errorf("stage wasm32-web artifact %s: %w", items[index].path, openErr)
		}
		_, writeErr := file.Write(items[index].raw)
		if writeErr == nil {
			writeErr = file.Sync()
		}
		closeErr := file.Close()
		if writeErr != nil {
			return fmt.Errorf("stage wasm32-web artifact %s: %w", items[index].path, writeErr)
		}
		if closeErr != nil {
			return fmt.Errorf(
				"close staged wasm32-web artifact %s: %w",
				items[index].path,
				closeErr,
			)
		}
	}

	processed := 0
	rollback := func() error {
		var rollbackErr error
		for index := processed - 1; index >= 0; index-- {
			item := &items[index]
			if removeErr := os.Remove(item.path); removeErr != nil && !os.IsNotExist(removeErr) &&
				rollbackErr == nil {
				rollbackErr = removeErr
			}
			if item.hadOld {
				if restoreErr := rename(item.backup, item.path); restoreErr != nil &&
					rollbackErr == nil {
					rollbackErr = restoreErr
				}
			}
		}
		return rollbackErr
	}

	for index := range items {
		item := &items[index]
		if _, statErr := os.Stat(item.path); statErr == nil {
			if err := rename(item.path, item.backup); err != nil {
				if rollbackErr := rollback(); rollbackErr != nil {
					return fmt.Errorf(
						"backup wasm32-web artifact %s: %v; rollback: %w",
						item.path,
						err,
						rollbackErr,
					)
				}
				return fmt.Errorf("backup wasm32-web artifact %s: %w", item.path, err)
			}
			item.hadOld = true
		} else if !os.IsNotExist(statErr) {
			if rollbackErr := rollback(); rollbackErr != nil {
				return fmt.Errorf("inspect wasm32-web artifact %s: %v; rollback: %w", item.path, statErr, rollbackErr)
			}
			return fmt.Errorf("inspect wasm32-web artifact %s: %w", item.path, statErr)
		}
		processed = index + 1
		if item.present {
			if err := rename(item.staged, item.path); err != nil {
				if rollbackErr := rollback(); rollbackErr != nil {
					return fmt.Errorf(
						"publish wasm32-web artifact %s: %v; rollback: %w",
						item.path,
						err,
						rollbackErr,
					)
				}
				return fmt.Errorf("publish wasm32-web artifact %s: %w", item.path, err)
			}
		}
	}
	if directoryHandle, err := os.Open(directory); err == nil {
		_ = directoryHandle.Sync()
		_ = directoryHandle.Close()
	}
	return nil
}

func relocateWASMGlobalSlots(funcs []IRFunc, offset int) []IRFunc {
	return buildwasm.RelocateGlobalSlots(funcs, offset)
}

func rejectUnsupportedWASMRuntimeBuiltins(funcs []IRFunc, target string) error {
	pos, runtimeName, unsupported := buildwasm.FirstUnsupportedRuntimeBuiltin(funcs, target)
	if !unsupported {
		return nil
	}
	return targetRuntimeDiagnostic(pos, target, runtimeName)
}

func wasmRuntimeNameForBuiltin(name string, target string) (string, bool) {
	return buildwasm.RuntimeNameForBuiltin(name, target)
}

func targetRuntimeDiagnostic(pos frontend.Position, target string, runtimeName string) error {
	hint := ("Build this source for a native x64 target or remove the runtime " +
		"builtin for this WASM target.")
	if !strings.HasPrefix(target, "wasm32-") {
		hint = fmt.Sprintf(
			"Build this source for linux-x64 or remove the %s runtime builtin for this target.",
			runtimeName,
		)
	}
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code:     DiagnosticCodeTargetRuntime,
		Message:  fmt.Sprintf("%s runtime not supported on %s", runtimeName, target),
		File:     pos.File,
		Line:     pos.Line,
		Column:   pos.Col,
		Severity: "error",
		Hint:     hint,
	}}
}

type wasmIRPolicy struct {
	builtin  string
	category string
}

func validateWASMIRPolicy(target string, funcs []IRFunc) error {
	pos, policy, blocked := buildwasm.FirstBlockedIRPolicy(target, funcs)
	if !blocked {
		return nil
	}
	return targetWASMPolicyDiagnostic(pos, target, rootWASMIRPolicy(policy))
}

func blockedWASMIRPolicy(kind ir.IRInstrKind) (wasmIRPolicy, bool) {
	policy, blocked := buildwasm.BlockedIRPolicy(kind)
	if !blocked {
		return wasmIRPolicy{}, false
	}
	return rootWASMIRPolicy(policy), true
}

func rootWASMIRPolicy(policy buildwasm.IRPolicy) wasmIRPolicy {
	return wasmIRPolicy{builtin: policy.Builtin, category: policy.Category}
}

func targetWASMPolicyDiagnostic(pos frontend.Position, target string, policy wasmIRPolicy) error {
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code: DiagnosticCodeTargetRuntime,
		Message: fmt.Sprintf(
			"%s target does not support %s (%s); unsupported on WASM targets by policy",
			target,
			policy.builtin,
			policy.category,
		),
		File:     pos.File,
		Line:     pos.Line,
		Column:   pos.Col,
		Severity: "error",
		Hint: ("Build this unsafe/capability memory path for a native x64 " +
			"target, or replace it with the supported WASM-safe slice/island surface."),
	}}
}

func emitUIArtifacts(outputPath string, target string, checked *semantics.CheckedProgram) error {
	return buildwasm.EmitUIArtifacts(outputPath, target, checked)
}

func uiArtifactBasePath(outputPath string) string {
	return buildwasm.UIArtifactBasePath(outputPath)
}

// ---- ffi_target.go ----

func validateTargetExportedFFIAST(world *World, target string) error {
	if world == nil || !targetRequiresExplicitPointerExportGate(target) {
		return nil
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		for _, fn := range file.Funcs {
			if err := validateTargetExportedFFIDeclAST(fn, file.Module, target); err != nil {
				return err
			}
		}
		for _, actor := range file.Actors {
			if actor == nil {
				continue
			}
			for _, method := range actor.Methods {
				if err := validateTargetExportedFFIDeclAST(method, file.Module, target); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateTargetExportedFFIDeclAST(fn *frontend.FuncDecl, module string, target string) error {
	if fn == nil || fn.ExportName == "" || isInternalRuntimeExportedSymbol(module, fn.ExportName) {
		return nil
	}
	for _, param := range fn.Params {
		typeName := targetExportedFFITypeRefName(param.Type)
		if targetExportedFFIRequiresPointerBoundaryGate(target, typeName) {
			return targetExportedFFIPointerParamDiagnostic(
				param.At,
				target,
				fn.Name,
				param.Name,
				typeName,
			)
		}
	}
	typeName := targetExportedFFITypeRefName(fn.ReturnType)
	if targetExportedFFIRequiresPointerBoundaryGate(target, typeName) {
		pos := fn.ReturnType.At
		if pos.Line == 0 || pos.Col == 0 {
			pos = fn.Pos
		}
		return targetExportedFFIPointerReturnDiagnostic(pos, target, fn.Name, typeName)
	}
	return nil
}

func targetExportedFFITypeRefName(ref frontend.TypeRef) string {
	switch ref.Kind {
	case frontend.TypeRefFunction:
		return "fnptr"
	case frontend.TypeRefNamed:
		return strings.TrimSpace(ref.Name)
	default:
		return strings.TrimSpace(ref.Name)
	}
}

func validateTargetExportedFFIABI(checked *semantics.CheckedProgram, target string) error {
	if checked == nil || ctarget.HasNativeCABI(target) ||
		!targetRequiresExplicitAggregateExportGate(target) {
		return nil
	}
	for _, fn := range checked.Funcs {
		decl := fn.Decl
		if decl == nil || decl.ExportName == "" ||
			isInternalRuntimeExportedSymbol(fn.Module, decl.ExportName) {
			continue
		}
		sig, ok := checked.FuncSigs[fn.Name]
		if !ok {
			continue
		}
		for i, typeName := range sig.ParamTypes {
			if targetExportedFFIRequiresPointerBoundaryGate(target, typeName) {
				pos := decl.Pos
				paramName := fmt.Sprintf("#%d", i+1)
				if i < len(decl.Params) {
					pos = decl.Params[i].At
					paramName = decl.Params[i].Name
				}
				return targetExportedFFIPointerParamDiagnostic(
					pos,
					target,
					decl.Name,
					paramName,
					typeName,
				)
			}
			if !targetExportedFFIRequiresAggregateABI(typeName, checked.Types) {
				continue
			}
			pos := decl.Pos
			paramName := fmt.Sprintf("#%d", i+1)
			if i < len(decl.Params) {
				pos = decl.Params[i].At
				paramName = decl.Params[i].Name
			}
			return targetExportedFFIAggregateParamDiagnostic(
				pos,
				target,
				decl.Name,
				paramName,
				typeName,
			)
		}
		if targetExportedFFIRequiresPointerBoundaryGate(target, sig.ReturnType) {
			pos := decl.ReturnType.At
			if pos.Line == 0 || pos.Col == 0 {
				pos = decl.Pos
			}
			return targetExportedFFIPointerReturnDiagnostic(pos, target, decl.Name, sig.ReturnType)
		}
		if targetExportedFFIRequiresAggregateABI(sig.ReturnType, checked.Types) {
			pos := decl.ReturnType.At
			if pos.Line == 0 || pos.Col == 0 {
				pos = decl.Pos
			}
			return targetExportedFFIAggregateReturnDiagnostic(
				pos,
				target,
				decl.Name,
				sig.ReturnType,
			)
		}
	}
	return nil
}

func targetRequiresExplicitAggregateExportGate(target string) bool {
	return abisuite.TargetRequiresExplicitAggregateExportGate(target)
}

func targetRequiresExplicitPointerExportGate(target string) bool {
	return abisuite.TargetRequiresExplicitPointerExportGate(target)
}

func targetExportedFFIRequiresX32PointerBoundaryGate(target, typeName string) bool {
	return abisuite.TargetExportedFFIRequiresX32PointerBoundaryGate(target, typeName)
}

func targetExportedFFIRequiresPointerBoundaryGate(target, typeName string) bool {
	return abisuite.TargetExportedFFIRequiresPointerBoundaryGate(target, typeName)
}

func translateTargetExportedFFISemanticError(err error, target string) error {
	if err == nil || !targetRequiresExplicitPointerExportGate(target) {
		return err
	}
	diag := DiagnosticFromError(err)
	if !strings.Contains(diag.Message, "cannot expose function-typed value 'fnptr'") {
		return err
	}
	fnName := quotedAfter(diag.Message, "exported function '")
	if fnName == "" {
		return err
	}
	pos := frontend.Position{File: diag.File, Line: diag.Line, Col: diag.Column}
	if strings.Contains(diag.Message, " in parameter '") {
		paramName := quotedAfter(diag.Message, " in parameter '")
		if paramName == "" {
			return err
		}
		return targetExportedFFIPointerParamDiagnostic(pos, target, fnName, paramName, "fnptr")
	}
	if strings.Contains(diag.Message, " in return type") {
		return targetExportedFFIPointerReturnDiagnostic(pos, target, fnName, "fnptr")
	}
	return err
}

func quotedAfter(s, prefix string) string {
	start := strings.Index(s, prefix)
	if start < 0 {
		return ""
	}
	rest := s[start+len(prefix):]
	end := strings.Index(rest, "'")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func targetExportedFFIRequiresAggregateABI(
	typeName string,
	types map[string]*semantics.TypeInfo,
) bool {
	return abisuite.TargetExportedFFIRequiresAggregateABI(typeName, types)
}

func isInternalRuntimeExportedSymbol(module, exportName string) bool {
	return strings.HasPrefix(exportName, "__tetra_") &&
		(module == "__rt" || strings.HasPrefix(module, "__rt."))
}

func targetExportedFFIAggregateParamDiagnostic(
	pos frontend.Position,
	target, fnName, paramName, typeName string,
) error {
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code: DiagnosticCodeTargetRuntime,
		Message: fmt.Sprintf(
			("exported function '%s' parameter '%s' type '%s' requires " +
				"aggregate C ABI; aggregate C ABI is not supported on %s"),
			fnName,
			paramName,
			typeName,
			target,
		),
		File:     pos.File,
		Line:     pos.Line,
		Column:   pos.Col,
		Severity: "error",
		Hint: ("Export a scalar FFI wrapper for this target, or keep the " +
			"aggregate behind a target-specific runtime object with a verified C ABI."),
	}}
}

func targetExportedFFIPointerParamDiagnostic(
	pos frontend.Position,
	target, fnName, paramName, typeName string,
) error {
	boundary := targetPointerCBoundaryName(target)
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code: DiagnosticCodeTargetRuntime,
		Message: fmt.Sprintf(
			("exported function '%s' parameter '%s' type '%s' requires the %s " +
				"pointer C ABI boundary; %s pointer C ABI boundary is not verified on %s"),
			fnName,
			paramName,
			typeName,
			boundary,
			boundary,
			target,
		),
		File:     pos.File,
		Line:     pos.Line,
		Column:   pos.Col,
		Severity: "error",
		Hint: fmt.Sprintf(
			("Export an i32 handle wrapper for %s, or keep the pointer " +
				"boundary inside a verified target-specific runtime object."),
			target,
		),
	}}
}

func targetExportedFFIPointerReturnDiagnostic(
	pos frontend.Position,
	target, fnName, typeName string,
) error {
	boundary := targetPointerCBoundaryName(target)
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code: DiagnosticCodeTargetRuntime,
		Message: fmt.Sprintf(
			("exported function '%s' return type '%s' requires the %s pointer " +
				"C ABI boundary; %s pointer C ABI boundary is not verified on %s"),
			fnName,
			typeName,
			boundary,
			boundary,
			target,
		),
		File:     pos.File,
		Line:     pos.Line,
		Column:   pos.Col,
		Severity: "error",
		Hint: fmt.Sprintf(
			("Export an i32 handle wrapper for %s, or keep the pointer " +
				"boundary inside a verified target-specific runtime object."),
			target,
		),
	}}
}

func targetPointerCBoundaryName(target string) string {
	switch target {
	case "linux-x86":
		return "i386"
	case "linux-x32":
		return "x32"
	default:
		return target
	}
}

func targetExportedFFIAggregateReturnDiagnostic(
	pos frontend.Position,
	target, fnName, typeName string,
) error {
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code: DiagnosticCodeTargetRuntime,
		Message: fmt.Sprintf(
			("exported function '%s' return type '%s' requires aggregate C " +
				"ABI; aggregate C ABI is not supported on %s"),
			fnName,
			typeName,
			target,
		),
		File:     pos.File,
		Line:     pos.Line,
		Column:   pos.Col,
		Severity: "error",
		Hint: ("Export a scalar FFI wrapper for this target, or keep the " +
			"aggregate behind a target-specific runtime object with a verified C ABI."),
	}}
}

// ---- linuxx32_filesystem_runtime.go ----

func buildLinuxX32FilesystemRuntimeObject() *Object {
	return buildruntime.BuildLinuxX32FilesystemRuntimeObject()
}

func appendLinuxX32FilesystemRuntimeObject(rt *Object) error {
	return buildruntime.AppendLinuxX32FilesystemRuntimeObject(rt)
}

// ---- linuxx32_net_runtime.go ----

func buildLinuxX32BasicNetRuntimeObject() *Object {
	return buildruntime.BuildLinuxX32BasicNetRuntimeObject()
}

func appendLinuxX32BasicNetRuntimeObject(rt *Object) error {
	return buildruntime.AppendLinuxX32BasicNetRuntimeObject(rt)
}

// ---- selfhostrt_build.go ----

func buildEmbeddedSelfHostActorsRuntimeObject(
	native nativeBuildTarget,
) (*Object, error) {
	src, filename, err := selfhostrt.CompatibilityActors(native.triple)
	if err != nil {
		return nil, err
	}
	return buildnative.BuildCachedSelfHostRuntimeObject(native.selection, src, filename)
}

func buildEmbeddedSelfHostTimeRuntimeObject(
	native nativeBuildTarget,
) (*Object, error) {
	src, filename, err := selfhostrt.CompatibilityTime(native.triple)
	if err != nil {
		return nil, err
	}
	return buildnative.BuildCachedSelfHostRuntimeObject(native.selection, src, filename)
}

func buildEmbeddedActorSchedulerObject(native nativeBuildTarget, input []*Object) (*Object, error) {
	source, filename, err := selfhostrt.Scheduler(native.triple)
	if err != nil {
		return nil, err
	}
	scheduler, err := buildnative.BuildCachedSelfHostRuntimeObject(
		native.selection, source, filename,
	)
	if err != nil {
		return nil, err
	}
	if err := actorsrt.BindActorScheduler(scheduler, input, native.triple); err != nil {
		return nil, err
	}
	return scheduler, nil
}

func buildEmbeddedSurfaceV2RuntimeObject(
	native nativeBuildTarget,
) (*Object, error) {
	if native.triple != "linux-x64" {
		return nil, fmt.Errorf("Surface v2 trusted runtime not available for target %s", native.triple)
	}
	return buildnative.BuildCachedSelfHostRuntimeObject(
		native.selection,
		embeddedSurfaceV2LinuxX64,
		"<embedded selfhostrt surface_v2_linux_x64>",
	)
}

func buildEmbeddedFaultRuntime(native nativeBuildTarget) ([]*Object, error) {
	source, filename, err := selfhostrt.FaultReporter()
	if err != nil {
		return nil, err
	}
	reporter, err := buildnative.BuildCachedSelfHostRuntimeObject(
		native.selection, source, filename,
	)
	if err != nil {
		return nil, err
	}
	for i := range reporter.Relocs {
		ref := &reporter.Relocs[i]
		if ref.Kind == tobj.RelocCCallRel32 &&
			(ref.Name == faultabi.Index || ref.Name == faultabi.Origin || ref.Name == faultabi.Syscall) {
			ref.Kind = tobj.RelocCallRel32
		}
	}
	bridge, err := faultabi.Build()
	if err != nil {
		return nil, err
	}
	objects := []*Object{reporter, bridge}
	if err := finalizeCompilerGeneratedObjectsV9(objects, native.triple, 0); err != nil {
		return nil, err
	}
	for _, obj := range objects {
		if err := attestCompilerGeneratedNativeObject(native, obj); err != nil {
			return nil, err
		}
	}
	return objects, nil
}

// ---- selfhostrt_embed.go ----

// Embedded self-host runtime sources.
//
// These are compiled into TOBJ objects on demand and linked when actors are used.

//go:embed selfhostrt/privacy_token_linux_x64.tetra
var embeddedPrivacyTokenLinuxX64 []byte

//go:embed selfhostrt/surface_v2_linux_x64.tetra
var embeddedSurfaceV2LinuxX64 []byte

//go:embed runtime/surface_v2/trusted-native-inputs.json
var embeddedSurfaceV2TrustedNativeInputs []byte

// ---- x86_filesystem_runtime.go ----

func buildLinuxX86FilesystemRuntimeObject() *Object {
	return buildruntime.BuildLinuxX86FilesystemRuntimeObject()
}

func appendLinuxX86FilesystemRuntimeObject(rt *Object) error {
	return buildruntime.AppendLinuxX86FilesystemRuntimeObject(rt)
}

// ---- x86_net_runtime.go ----

func buildLinuxX86BasicNetRuntimeObject() *Object {
	return buildruntime.BuildLinuxX86BasicNetRuntimeObject()
}

func appendLinuxX86BasicNetRuntimeObject(rt *Object) error {
	return buildruntime.AppendLinuxX86BasicNetRuntimeObject(rt)
}

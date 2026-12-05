package compiler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
	ctarget "tetra_language/compiler/target"
)

// A loopCurrentOwnerNativeSourceIRPermitV1 proves only the fresh checked
// source and committed IR. It does not authenticate an object, provider,
// linker input, or output file. Its fields never enter a serialized plan.
type loopCurrentOwnerNativeSourceIRPermitV1 struct {
	origin                *loopCurrentOwnerNativeSourceIROriginV1
	build                 checkedBuildWorld
	state                 *memorypipeline.State
	lowering              *lower.ProgramResult
	final                 *memorypipeline.LoopCurrentOwnerFinalCapabilityV1
	options               BuildOptions
	optionWire            []byte
	selection             buildnative.CodegenSelection
	selectionWire         []byte
	target                string
	modules               []string
	moduleFunctions       map[string][]string
	moduleLoweringDigests map[string]string
	evidence              lower.LoweringEvidence
	mainIndex             int
	mainName              string
	functionOrder         []string
}

// The origin is retained only by the factory. A copied permit, substituted
// checked world, or edited snapshot cannot inherit another transaction.
type loopCurrentOwnerNativeSourceIROriginV1 struct {
	permit                 *loopCurrentOwnerNativeSourceIRPermitV1
	build                  checkedBuildWorld
	state                  *memorypipeline.State
	lowering               *lower.ProgramResult
	final                  *memorypipeline.LoopCurrentOwnerFinalCapabilityV1
	snapshot               *closedIslandSourceSnapshotV2
	sources                any
	mapKeys                []loopCurrentOwnerNativeMapKeyV1
	files                  []autoIslandClosedSourceFileV2
	worldWire              []byte
	optionWire             []byte
	selectionWire          []byte
	selectionDiscriminator string
	options                BuildOptions
}

type loopCurrentOwnerNativeSourcesV1 struct {
	World   *World
	Checked *semantics.CheckedProgram
}

type loopCurrentOwnerNativeMapKeyV1 struct {
	live any
	copy any
}

type loopCurrentOwnerNativePointerV1 struct {
	typeOf  reflect.Type
	address uintptr
}

// CheckedProgram has pointer-keyed AST maps, which JSON cannot retain. Keep
// their exact keys and separately freeze each key's referent. All other typed
// fields are recursively copied, including fields omitted by JSON tags.
func cloneLoopCurrentOwnerNativeValueV1(
	in reflect.Value,
	seen map[loopCurrentOwnerNativePointerV1]reflect.Value,
	keys *[]loopCurrentOwnerNativeMapKeyV1,
) (reflect.Value, error) {
	if !in.IsValid() {
		return in, nil
	}
	out := reflect.New(in.Type()).Elem()
	switch in.Kind() {
	case reflect.Pointer:
		if in.IsNil() {
			return out, nil
		}
		key := loopCurrentOwnerNativePointerV1{in.Type(), in.Pointer()}
		if prior, ok := seen[key]; ok {
			return prior, nil
		}
		out.Set(reflect.New(in.Type().Elem()))
		seen[key] = out
		value, err := cloneLoopCurrentOwnerNativeValueV1(in.Elem(), seen, keys)
		if err != nil {
			return reflect.Value{}, err
		}
		out.Elem().Set(value)
	case reflect.Interface:
		if !in.IsNil() {
			value, err := cloneLoopCurrentOwnerNativeValueV1(in.Elem(), seen, keys)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Set(value)
		}
	case reflect.Struct:
		for index := 0; index < in.NumField(); index++ {
			if !out.Field(index).CanSet() || !in.Field(index).CanInterface() {
				return reflect.Value{}, fmt.Errorf("compiler: unsupported private source field %s", in.Type())
			}
			value, err := cloneLoopCurrentOwnerNativeValueV1(in.Field(index), seen, keys)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Field(index).Set(value)
		}
	case reflect.Slice, reflect.Array:
		if in.Kind() == reflect.Slice {
			if in.IsNil() {
				return out, nil
			}
			out.Set(reflect.MakeSlice(in.Type(), in.Len(), in.Len()))
		}
		for index := 0; index < in.Len(); index++ {
			value, err := cloneLoopCurrentOwnerNativeValueV1(in.Index(index), seen, keys)
			if err != nil {
				return reflect.Value{}, err
			}
			out.Index(index).Set(value)
		}
	case reflect.Map:
		if in.IsNil() {
			return out, nil
		}
		out.Set(reflect.MakeMapWithSize(in.Type(), in.Len()))
		for iterator := in.MapRange(); iterator.Next(); {
			key := iterator.Key()
			switch key.Kind() {
			case reflect.Pointer:
				copy, err := cloneLoopCurrentOwnerNativeValueV1(key, seen, keys)
				if err != nil {
					return reflect.Value{}, err
				}
				*keys = append(*keys, loopCurrentOwnerNativeMapKeyV1{key.Interface(), copy.Interface()})
			case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
				reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Bool:
			default:
				return reflect.Value{}, fmt.Errorf("compiler: unsupported source map key %s", key.Type())
			}
			value, err := cloneLoopCurrentOwnerNativeValueV1(iterator.Value(), seen, keys)
			if err != nil {
				return reflect.Value{}, err
			}
			out.SetMapIndex(key, value)
		}
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		out.Set(in)
	default:
		return reflect.Value{}, fmt.Errorf("compiler: unsupported source value %s", in.Type())
	}
	return out, nil
}

func validateLoopCurrentOwnerNativeOptionsV1(opt BuildOptions) error {
	if opt.MemoryRuntimePolicy != MemoryRuntimeV2 || !opt.MemoryRuntimeV2 ||
		opt.Runtime != RuntimeAuto || opt.Emit != EmitExe {
		return fmt.Errorf(
			"compiler: loop current owner native source/IR candidate requires explicit executable V2 " +
				"options",
		)
	}
	// Only source location, worker limits, and the two supported codegen modes
	// may accompany the explicit policy. A newly added option fails closed.
	remainder := opt
	remainder.MemoryRuntimePolicy = MemoryRuntimeAuto
	remainder.MemoryRuntimeV2 = false
	remainder.Runtime = RuntimeAuto
	remainder.Emit = EmitExe
	remainder.Jobs = 0
	remainder.MemoryBudgetBytes = 0
	remainder.IslandsDebug = false
	remainder.DebugInfo = false
	remainder.ReleaseOptimize = false
	remainder.ProjectRoot = ""
	remainder.SourceRoots = nil
	remainder.DependencyRoots = nil
	if !reflect.DeepEqual(remainder, BuildOptions{}) {
		return fmt.Errorf(
			"compiler: loop current owner native source/IR candidate has unsupported options",
		)
	}
	return nil
}

func cloneLoopCurrentOwnerNativeOptionsV1(in BuildOptions) BuildOptions {
	out := in
	out.LinkObjectPaths = slices.Clone(in.LinkObjectPaths)
	out.SourceRoots = slices.Clone(in.SourceRoots)
	out.DependencyRoots = slices.Clone(in.DependencyRoots)
	for index := range out.DependencyRoots {
		out.DependencyRoots[index].SourceRoots = slices.Clone(in.DependencyRoots[index].SourceRoots)
	}
	return out
}

func cloneLoopCurrentOwnerNativeEvidenceV1(in lower.LoweringEvidence) lower.LoweringEvidence {
	out := lower.LoweringEvidence{
		Allocations:                  slices.Clone(in.Allocations),
		GuardedConsumePhysicalV2:     slices.Clone(in.GuardedConsumePhysicalV2),
		GuardedConsumeViewPhysicalV3: slices.Clone(in.GuardedConsumeViewPhysicalV3),
		LoopCurrentOwnerPhysicalV1:   slices.Clone(in.LoopCurrentOwnerPhysicalV1),
	}
	for index := range out.Allocations {
		out.Allocations[index].SourceFactIDs = slices.Clone(in.Allocations[index].SourceFactIDs)
		out.Allocations[index].ProofIDs = slices.Clone(in.Allocations[index].ProofIDs)
	}
	for index, row := range in.GuardedConsumePhysicalV2 {
		out.GuardedConsumePhysicalV2[index] = allocplan.CloneGuardedConsumePhysicalV2(row)
	}
	for index, row := range in.GuardedConsumeViewPhysicalV3 {
		out.GuardedConsumeViewPhysicalV3[index] = allocplan.CloneGuardedConsumeViewPhysicalV3(row)
	}
	for index, row := range in.LoopCurrentOwnerPhysicalV1 {
		out.LoopCurrentOwnerPhysicalV1[index] = allocplan.CloneLoopCurrentOwnerPhysicalV1(row)
	}
	return out
}

// prepareLoopCurrentOwnerNativeSourceIRPermitV1 starts with original file
// bytes. It does not read or write a native object cache, emit a TOBJ, select
// a runtime provider, or authorize selected output.
func prepareLoopCurrentOwnerNativeSourceIRPermitV1(
	inputPath string, requested BuildOptions,
) (*loopCurrentOwnerNativeSourceIRPermitV1, error) {
	if inputPath == "" || requested.MemoryRuntimePolicy != MemoryRuntimeV2 ||
		requested.Runtime != RuntimeAuto || requested.Emit != EmitExe ||
		requested.InterfaceOnly {
		return nil, fmt.Errorf(
			"compiler: loop current owner native source/IR candidate requires an explicit executable " +
				"MemoryRuntimeV2 source",
		)
	}
	opt := cloneLoopCurrentOwnerNativeOptionsV1(requested)
	if err := resolveMemoryRuntimePolicyForBuild(&opt); err != nil {
		return nil, err
	}
	if err := validateLoopCurrentOwnerNativeOptionsV1(opt); err != nil {
		return nil, err
	}
	const target = "linux-x64"
	tgt, err := ctarget.Parse(target)
	if err != nil {
		return nil, err
	}
	selection, err := nativeCodegenSelectionForTarget(tgt, opt)
	if err != nil {
		return nil, err
	}
	if err := selection.ValidateForTarget(tgt); err != nil {
		return nil, err
	}
	build, err := loadCheckedBuildWorldProfiled(inputPath, opt, true, target, nil)
	if err != nil {
		return nil, err
	}
	if build.autoMemoryRuntimeRoute != autoMemoryRuntimeNone ||
		build.explicitIslandStaticSourceSnapshot == nil ||
		!checkedLoopCurrentOwnerFacadeShapeV1(build.checked) {
		return nil, fmt.Errorf("compiler: loop current owner original static source is absent")
	}
	origin := &loopCurrentOwnerNativeSourceIROriginV1{
		build: build, options: cloneLoopCurrentOwnerNativeOptionsV1(opt),
	}
	copy, err := cloneLoopCurrentOwnerNativeValueV1(
		reflect.ValueOf(loopCurrentOwnerNativeSourcesV1{build.world, build.checked}),
		make(map[loopCurrentOwnerNativePointerV1]reflect.Value), &origin.mapKeys,
	)
	if err != nil {
		return nil, err
	}
	origin.sources = copy.Interface()
	snapshot := build.explicitIslandStaticSourceSnapshot.closedIslandSourceSnapshotV2
	origin.snapshot = snapshot
	origin.worldWire = bytes.Clone(snapshot.worldWire)
	origin.optionWire = bytes.Clone(snapshot.optionWire)
	for _, file := range snapshot.files {
		file.src = bytes.Clone(file.src)
		origin.files = append(origin.files, file)
	}
	state, err := buildMemoryStateForTarget(build.checked, target, opt)
	if err != nil {
		return nil, err
	}
	result, _, err := lowerMemoryStateForBuildWithSummaryCache(
		build.checked, state, target, opt, nil, nil, nil,
	)
	if err != nil {
		return nil, err
	}
	if result == nil || result.Program == nil || state.Plan == nil ||
		state.PLIR == nil || state.Phase != memorypipeline.PhaseOptimized ||
		len(state.Plan.LoopCurrentOwnerPhisV1) != 1 ||
		len(state.Plan.LoopCurrentOwnerPhysicalV1) != 1 ||
		len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		return nil, fmt.Errorf("compiler: loop current owner committed source/IR candidate is incomplete")
	}
	final, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program)
	if err != nil {
		return nil, err
	}
	if final == nil {
		return nil, fmt.Errorf("compiler: loop current owner final capability is absent")
	}
	if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
		final, state.Plan, result.Program, result.Program,
	); err != nil {
		return nil, err
	}
	if _, err := validation.CheckBoundsProofsWithPLIR(result.Program, state.PLIR); err != nil {
		return nil, err
	}
	optionWire, err := json.Marshal(opt)
	if err != nil {
		return nil, err
	}
	selectionWire, err := json.Marshal(selection.Options())
	if err != nil {
		return nil, err
	}
	origin.selectionWire = bytes.Clone(selectionWire)
	origin.selectionDiscriminator = selection.CacheDiscriminator()
	modules := buildplan.SourceModules(build.world)
	if len(modules) == 0 {
		return nil, fmt.Errorf("compiler: loop current owner source modules are absent")
	}
	moduleFunctions := make(map[string][]string, len(modules))
	for _, moduleName := range modules {
		moduleFunctions[moduleName] = nil
		functions, err := result.ModuleFuncsReadOnly(moduleName)
		if err != nil {
			return nil, err
		}
		for _, fn := range functions {
			moduleFunctions[moduleName] = append(moduleFunctions[moduleName], fn.Name)
		}
	}
	digests, err := result.ModuleLoweringDigests(modules)
	if err != nil {
		return nil, err
	}
	permit := &loopCurrentOwnerNativeSourceIRPermitV1{
		origin: origin,
		build:  build, state: state, lowering: result, final: final,
		options: opt, optionWire: bytes.Clone(optionWire),
		selection: selection, selectionWire: bytes.Clone(selectionWire),
		target: target, modules: slices.Clone(modules),
		moduleFunctions: moduleFunctions, moduleLoweringDigests: digests,
		evidence:  cloneLoopCurrentOwnerNativeEvidenceV1(result.Evidence),
		mainIndex: result.Program.MainIndex, mainName: result.Program.MainName,
	}
	for _, fn := range result.Program.Funcs {
		permit.functionOrder = append(permit.functionOrder, fn.Name)
	}
	origin.permit, origin.state, origin.lowering, origin.final = permit, state, result, final
	if err := permit.verifySourceIRV1(); err != nil {
		return nil, err
	}
	return permit, nil
}

func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifySourceIRV1() error {
	if permit == nil || permit.origin == nil || permit.origin.permit != permit ||
		permit.build != permit.origin.build || permit.state != permit.origin.state ||
		permit.lowering != permit.origin.lowering || permit.final != permit.origin.final ||
		permit.target != "linux-x64" ||
		permit.build.world == nil || permit.build.checked == nil ||
		permit.build.explicitIslandStaticSourceSnapshot == nil ||
		permit.build.autoMemoryRuntimeRoute != autoMemoryRuntimeNone ||
		permit.state == nil || permit.state.Plan == nil || permit.state.PLIR == nil ||
		permit.lowering == nil || permit.lowering.Program == nil || permit.final == nil ||
		permit.options.MemoryRuntimePolicy != MemoryRuntimeV2 ||
		!permit.options.MemoryRuntimeV2 || permit.options.Runtime != RuntimeAuto ||
		permit.options.Emit != EmitExe || permit.options.InterfaceOnly ||
		len(permit.state.Plan.LoopCurrentOwnerPhisV1) != 1 ||
		len(permit.state.Plan.LoopCurrentOwnerPhysicalV1) != 1 ||
		len(permit.lowering.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		return fmt.Errorf("compiler: loop current owner native source/IR permit is incomplete")
	}
	if err := validateLoopCurrentOwnerNativeOptionsV1(permit.options); err != nil {
		return err
	}
	origin := permit.origin
	if !reflect.DeepEqual(permit.options, origin.options) ||
		!reflect.DeepEqual(loopCurrentOwnerNativeSourcesV1{
			permit.build.world, permit.build.checked,
		}, origin.sources) {
		return fmt.Errorf("compiler: loop current owner original checked source or options changed")
	}
	for _, key := range origin.mapKeys {
		if !reflect.DeepEqual(key.live, key.copy) {
			return fmt.Errorf("compiler: loop current owner checked source map key changed")
		}
	}
	snapshot := permit.build.explicitIslandStaticSourceSnapshot.closedIslandSourceSnapshotV2
	if snapshot == nil || snapshot != origin.snapshot || snapshot.world != permit.build.world ||
		snapshot.route != checkedSourceExplicitIslandStaticV2 ||
		!bytes.Equal(snapshot.worldWire, origin.worldWire) ||
		!bytes.Equal(snapshot.optionWire, origin.optionWire) ||
		!reflect.DeepEqual(snapshot.preOptions, origin.options) ||
		!reflect.DeepEqual(snapshot.files, origin.files) ||
		!reflect.DeepEqual(permit.lowering.Evidence, permit.evidence) {
		return fmt.Errorf("compiler: loop current owner original source or lowering evidence changed")
	}
	optionWire, err := json.Marshal(permit.options)
	if err != nil || !bytes.Equal(optionWire, permit.optionWire) ||
		!bytes.Equal(optionWire, snapshot.optionWire) {
		return fmt.Errorf("compiler: loop current owner native candidate options changed")
	}
	tgt, err := ctarget.Parse(permit.target)
	if err != nil {
		return err
	}
	if err := permit.selection.ValidateForTarget(tgt); err != nil {
		return err
	}
	selection, err := permit.selection.WithBuildOptions(permit.options)
	if err != nil {
		return err
	}
	selectionWire, err := json.Marshal(selection.Options())
	if err != nil || !bytes.Equal(selectionWire, permit.selectionWire) ||
		!bytes.Equal(permit.selectionWire, origin.selectionWire) ||
		selection.CacheDiscriminator() != permit.selection.CacheDiscriminator() {
		return fmt.Errorf("compiler: loop current owner native candidate codegen selection changed")
	}
	if err := permit.verifySelectionV1(permit.selection); err != nil {
		return err
	}
	if !checkedLoopCurrentOwnerFacadeShapeV1(permit.build.checked) ||
		permit.build.checked.MainName != permit.mainName ||
		permit.build.checked.MainIndex != permit.mainIndex ||
		permit.lowering.Program.MainName != permit.mainName ||
		permit.lowering.Program.MainIndex != permit.mainIndex ||
		permit.mainIndex < 0 || permit.mainIndex >= len(permit.lowering.Program.Funcs) ||
		permit.lowering.Program.Funcs[permit.mainIndex].Name != permit.mainName {
		return fmt.Errorf("compiler: loop current owner native candidate entry changed")
	}
	modules := buildplan.SourceModules(permit.build.world)
	if !slices.Equal(modules, permit.modules) || len(modules) != len(permit.moduleFunctions) ||
		len(permit.lowering.Program.Funcs) != len(permit.functionOrder) {
		return fmt.Errorf("compiler: loop current owner native candidate module order changed")
	}
	for index, fn := range permit.lowering.Program.Funcs {
		if fn.Name != permit.functionOrder[index] {
			return fmt.Errorf("compiler: loop current owner native candidate function order changed")
		}
	}
	for _, moduleName := range modules {
		functions, err := permit.lowering.ModuleFuncsReadOnly(moduleName)
		if err != nil {
			return err
		}
		var names []string
		for _, fn := range functions {
			names = append(names, fn.Name)
		}
		if !slices.Equal(names, permit.moduleFunctions[moduleName]) {
			return fmt.Errorf("compiler: loop current owner native candidate module functions changed")
		}
	}
	digests, err := permit.lowering.ModuleLoweringDigests(modules)
	if err != nil || !reflect.DeepEqual(digests, permit.moduleLoweringDigests) {
		return fmt.Errorf("compiler: loop current owner native candidate lowering digests changed")
	}
	if err := permit.final.VerifyFinalProgramsV1(
		permit.state.Plan, permit.lowering.Program, permit.lowering.Program,
	); err != nil {
		return err
	}
	if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
		permit.final, permit.state.Plan, permit.lowering.Program, permit.lowering.Program,
	); err != nil {
		return err
	}
	if _, err := validation.CheckBoundsProofsWithPLIR(
		permit.lowering.Program, permit.state.PLIR,
	); err != nil {
		return err
	}
	return permit.verifySourceReplayV1(snapshot)
}

func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifySourceReplayV1(
	snapshot *closedIslandSourceSnapshotV2,
) error {
	origin := permit.origin
	// Recheck the files and the retained AST before accepting the permit.
	// Loading and classification do not access the native object cache.
	live, err := loadWorldForBuild(permit.build.world.EntryPath, permit.options)
	if err != nil {
		return fmt.Errorf("compiler: loop current owner live source reload: %w", err)
	}
	liveWire, err := p68WorldMetadataWireV3(live)
	if err != nil || !bytes.Equal(liveWire, origin.worldWire) ||
		len(live.Files) != len(origin.files) ||
		!explicitIslandStaticSourceEligibleV2(live, permit.options) {
		return fmt.Errorf("compiler: loop current owner live source identity changed")
	}
	for index, file := range live.Files {
		retained := origin.files[index]
		if file.Module != retained.module || file.Path != retained.path ||
			file.InterfaceHash != retained.interfaceHash || !bytes.Equal(file.Src, retained.src) {
			return fmt.Errorf("compiler: loop current owner live source bytes changed")
		}
	}
	fresh, err := snapshot.freshWorldV2()
	if err != nil {
		return err
	}
	checkOptions := semanticsCheckOptionsForTarget(true, permit.target)
	checkOptions.CanonicalAggregateReleaseV1 = true
	checkOptions.ExplicitMemoryRuntimeV2 = permit.target == "linux-x64" &&
		origin.options.MemoryRuntimePolicy == MemoryRuntimeV2 && origin.options.MemoryRuntimeV2
	if _, err := semantics.CheckWorldOpt(fresh, checkOptions); err != nil {
		return fmt.Errorf("compiler: loop current owner original source replay: %w", err)
	}
	if len(fresh.Files) != len(permit.build.world.Files) {
		return fmt.Errorf("compiler: loop current owner source file count changed")
	}
	for index, file := range fresh.Files {
		if !frontend.SameParsedSyntax(permit.build.world.Files[index], file) {
			return fmt.Errorf("compiler: loop current owner original checked AST changed")
		}
	}
	return nil
}

func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifySelectionV1(
	selection buildnative.CodegenSelection,
) error {
	if permit == nil || permit.origin == nil || permit.origin.permit != permit ||
		selection.TargetTriple() != "linux-x64" ||
		selection.CacheDiscriminator() != permit.origin.selectionDiscriminator {
		return fmt.Errorf("compiler: loop current owner native codegen selection origin changed")
	}
	if err := selection.Validate(); err != nil {
		return err
	}
	wire, err := json.Marshal(selection.Options())
	if err != nil || !bytes.Equal(wire, permit.origin.selectionWire) {
		return fmt.Errorf("compiler: loop current owner native codegen selection options changed")
	}
	return nil
}

func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifyPlanningInputsV1(
	world *World, checked *semantics.CheckedProgram, target string,
	opt BuildOptions, linkedObjects []linkedObject,
	state *memorypipeline.State, lowering *lower.ProgramResult,
	reuse *incrementalNativePlanState, changedModules map[string]bool,
) error {
	if permit == nil || world != permit.build.world || checked != permit.build.checked ||
		target != permit.target || state != permit.state || lowering != permit.lowering ||
		len(linkedObjects) != 0 || reuse != nil || changedModules != nil ||
		!reflect.DeepEqual(opt, permit.options) {
		return fmt.Errorf("compiler: loop current owner native planning inputs changed")
	}
	return permit.verifySourceIRV1()
}

// Both cache call sites use this decision after their input-origin checks.
// A malformed nonnil permit returns an error, never an alternate cache mode.
func nativeObjectCacheAllowedForLoopCurrentOwnerV1(
	permit *loopCurrentOwnerNativeSourceIRPermitV1, opt BuildOptions,
) (bool, error) {
	if permit == nil {
		return !opt.EmitRuntimeHeapTelemetry && !opt.DebugInfo, nil
	}
	if !reflect.DeepEqual(opt, permit.options) {
		return false, fmt.Errorf("compiler: loop current owner native cache options changed")
	}
	if err := permit.verifySourceIRV1(); err != nil {
		return false, err
	}
	return false, nil
}

// This stage derives metadata and jobs only. Every source module is cold;
// neither cache contents nor a caller's prepared plan provide authority.
func planLoopCurrentOwnerNativeCandidateV1(
	permit *loopCurrentOwnerNativeSourceIRPermitV1,
) (moduleBuildPlan, *BuildStats, error) {
	if err := permit.verifySourceIRV1(); err != nil {
		return moduleBuildPlan{}, nil, err
	}
	return planNativeModuleBuildWithReuseCore(
		permit.build.world, permit.build.checked, permit.target, permit.options,
		nil, permit.state, permit.lowering, nil, nil, permit, permit.selection,
	)
}

func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifyCompilePlanV1(
	plan moduleBuildPlan,
) error {
	fresh, _, err := planLoopCurrentOwnerNativeCandidateV1(permit)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, fresh) {
		return fmt.Errorf("compiler: loop current owner native module plan changed")
	}
	return nil
}

// Compilation emits source objects in memory only. This entry has no linker,
// source-object receipt, runtime freshness proof, or output-file authority.
func compileLoopCurrentOwnerNativeCandidateV1(
	permit *loopCurrentOwnerNativeSourceIRPermitV1,
	plan moduleBuildPlan, stats *BuildStats,
) (*lower.ProgramResult, error) {
	if err := permit.verifySourceIRV1(); err != nil {
		return nil, err
	}
	target, err := ctarget.Parse(permit.target)
	if err != nil {
		return nil, err
	}
	backend, ok := nativeExecutableBackendForTarget(target)
	if !ok {
		return nil, fmt.Errorf("compiler: loop current owner native backend is absent")
	}
	native := nativeBuildTarget{
		target: target, triple: permit.target, backend: backend, selection: permit.selection,
	}
	return compileNativeModulePlanWithCodegenSelectionCore(
		permit.build.world, permit.build.checked, native, permit.options,
		plan, stats, nil, permit.state, permit.lowering, permit.selection, permit,
	)
}

package compiler

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/backend/islandv2"
	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64core"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildplan"
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/deps"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/version"
	ctarget "tetra_language/compiler/target"
)

// prepareCheckedSourceCoreV1 is a shared, unselected compiler-local source
// re-emission engine. It does not authenticate final placement or admission.
// Its only routes are the closed P68 and Island wrappers in
// compiler_checked_source_receipt_v1.go.
func prepareCheckedSourceCoreV1(
	route checkedSourceRouteV1,
	world *World,
	checked *semantics.CheckedProgram,
	lowering *lower.ProgramResult,
	memoryState *memorypipeline.State,
	plan moduleBuildPlan,
	selection buildnative.CodegenSelection,
	opt BuildOptions,
	linkedObjects []linkedObject,
) (*checkedSourceReceiptV1, error) {
	if world == nil || checked == nil || lowering == nil ||
		lowering.Program == nil || memoryState == nil {
		return nil, fmt.Errorf("P68 checked source state is incomplete")
	}
	if len(linkedObjects) != 0 || len(opt.LinkObjectPaths) != 0 {
		return nil, fmt.Errorf("P68 external source objects have no checked witness")
	}
	if plan.TargetTriple != "linux-x64" || selection.TargetTriple() != "linux-x64" ||
		opt.Emit != EmitExe || !opt.MemoryRuntimeV2 || opt.InterfaceOnly {
		return nil, fmt.Errorf("P68 checked source requires a Linux x64 V2 executable candidate")
	}
	switch route {
	case checkedSourceP68V1:
		// An explicit future Actor candidate must make this call. The V2
		// option by itself does not select or authorize P68.
	case checkedSourceAutoIslandV1:
		preSelection := opt
		preSelection.MemoryRuntimeV2 = false
		parsedWorld, err := checkedSourceParsedWorldV1(world)
		if err != nil || opt.MemoryRuntimePolicy != MemoryRuntimeAuto ||
			!autoIslandStandaloneWorldEligible(parsedWorld, preSelection, true, "linux-x64") {
			return nil, fmt.Errorf("AutoIsland checked source classifier rejected the product")
		}
	case checkedSourceAutoIslandClosedV2:
		preSelection := opt
		preSelection.MemoryRuntimeV2 = false
		parsedWorld, err := checkedSourceParsedWorldV1(world)
		if err != nil || opt.MemoryRuntimePolicy != MemoryRuntimeAuto ||
			!autoIslandClosedSourceProductEligibleV2(parsedWorld, preSelection, true, "linux-x64") {
			return nil, fmt.Errorf("closed AutoIsland checked source classifier rejected the product")
		}
	case checkedSourceExplicitIslandStaticV2:
		parsedWorld, err := checkedSourceParsedWorldV1(world)
		if err != nil || !explicitIslandStaticSourceEligibleV2(parsedWorld, opt) {
			return nil, fmt.Errorf("explicit static Island checked source classifier rejected the product")
		}
	default:
		return nil, fmt.Errorf("unknown checked source route")
	}
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		return nil, err
	}
	if err := selection.ValidateForTarget(tgt); err != nil {
		return nil, err
	}
	selected, err := selection.WithBuildOptions(opt)
	if err != nil || !reflect.DeepEqual(selected.Options(), selection.Options()) {
		return nil, fmt.Errorf("P68 codegen selection does not match build options: %v", err)
	}
	if plan.CodegenCacheVariant.Discriminator() != selection.CacheDiscriminator() {
		return nil, fmt.Errorf("P68 codegen cache variant changed")
	}
	modules := buildplan.SourceModules(world)
	if len(modules) == 0 || !reflect.DeepEqual(modules, plan.Modules) ||
		len(plan.ObjectsByModule)+len(plan.ObjectlessModules) != len(modules) ||
		len(plan.PublicAPIHashes) != len(modules) ||
		len(plan.MemoryPlanDigests) != len(modules) ||
		len(plan.MemoryLoweringDigests) != len(modules) ||
		len(plan.ObjectRequirementProfiles) != len(modules) {
		return nil, fmt.Errorf("P68 source module set changed")
	}
	buildTag := buildTagFromOptions(opt, nil)
	if targetSupportsStackAllocationLowering("linux-x64") && !opt.MemoryRuntimeV2 {
		buildTag = buildplan.WithStackAllocationBuildTag(buildTag)
	}
	if plan.BuildTag != buildTag {
		return nil, fmt.Errorf("P68 build option tag changed")
	}
	optionWire, err := json.Marshal(struct {
		Build    BuildOptions
		Codegen  any
		BuildTag string
		Target   string
		Variant  string
	}{opt, selection.Options(), buildTag, plan.TargetTriple,
		selection.CacheDiscriminator()})
	if err != nil {
		return nil, fmt.Errorf("P68 options: %w", err)
	}
	result := &checkedSourceReceiptV1{
		route:         route,
		optionsWire:   bytes.Clone(optionWire),
		sourceModules: make([]checkedSourceModuleIdentityV1, 0, len(modules)),
		modules:       make(map[string]checkedSourceModuleV1, len(modules)),
	}
	result.worldWire, err = p68WorldMetadataWireV3(world)
	if err != nil {
		return nil, err
	}
	sigMap := cache.BuildSigMap(checked)
	typeSigMap, err := cache.BuildTypeSigMap(checked.Types)
	if err != nil {
		return nil, err
	}
	calleesByModule := deps.CollectExternalCalleesByModule(checked)
	typesByModule := deps.CollectExternalTypesByModule(checked)
	planDigests, err := memoryState.ModulePlanDigests(modules)
	if err != nil {
		return nil, err
	}
	loweringDigests, err := lowering.ModuleLoweringDigests(modules)
	if err != nil {
		return nil, err
	}
	reachable, err := releaseExecutableFunctionNames(lowering.Program, checked, opt)
	if err != nil {
		return nil, err
	}
	if plan.ObjectCacheTag != releaseReachabilityCacheTag(buildTag, reachable) {
		return nil, fmt.Errorf("P68 object cache tag changed")
	}
	jobByModule := make(map[string]moduleBuildJob, len(plan.ToCompile))
	knownModules := make(map[string]bool, len(modules))
	for _, moduleName := range modules {
		knownModules[moduleName] = true
	}
	for _, job := range plan.ToCompile {
		if _, exists := jobByModule[job.Module]; exists || !knownModules[job.Module] {
			return nil, fmt.Errorf("P68 duplicate or foreign compile job %q", job.Module)
		}
		jobByModule[job.Module] = job
	}
	for _, moduleName := range modules {
		file := world.ByModule[moduleName]
		if file == nil {
			return nil, fmt.Errorf("P68 missing source module %q", moduleName)
		}
		srcHash, err := sourceCacheHashV1(file)
		if err != nil {
			return nil, err
		}
		var callees []string
		for name := range calleesByModule[moduleName] {
			callees = append(callees, name)
		}
		var typeDeps []string
		for name := range typesByModule[moduleName] {
			typeDeps = append(typeDeps, name)
		}
		callees = append(callees, moduleLocalFunctionSigDeps(moduleName, sigMap)...)
		typeDeps = append(typeDeps, moduleLocalTypeSigDeps(moduleName, typeSigMap)...)
		depHash, err := cache.DepSigHashFromDepsWithInterfaceHashes(
			callees, typeDeps, sigMap, typeSigMap, world.InterfaceHashes,
		)
		if err != nil {
			return nil, err
		}
		if job, ok := jobByModule[moduleName]; ok &&
			(job.SrcHash != srcHash || job.DepHash != depHash) {
			return nil, fmt.Errorf("P68 source or dependency job changed for %q", moduleName)
		}
		apiHash, err := interfaceFingerprintFromCheckedProgram(file, checked)
		if err != nil {
			return nil, err
		}
		if plan.PublicAPIHashes[moduleName] != apiHash ||
			plan.MemoryPlanDigests[moduleName] == "" ||
			plan.MemoryPlanDigests[moduleName] != planDigests[moduleName] ||
			plan.MemoryLoweringDigests[moduleName] == "" ||
			plan.MemoryLoweringDigests[moduleName] != loweringDigests[moduleName] {
			return nil, fmt.Errorf("P68 source metadata changed for %q", moduleName)
		}
		funcs, err := lowering.ModuleFuncsReadOnly(moduleName)
		if err != nil {
			return nil, err
		}
		profile, err := tobj.DeriveObjectRequirementsV1("linux-x64", funcs)
		if err != nil {
			return nil, err
		}
		if reachable != nil {
			funcs = filterReleaseReachableFunctions(funcs, reachable)
			retained, err := tobj.DeriveObjectRequirementsV1("linux-x64", funcs)
			if err != nil {
				return nil, err
			}
			profile, err = tobj.MergeObjectRequirementProfilesV1(profile, retained)
			if err != nil {
				return nil, err
			}
		}
		if !reflect.DeepEqual(profile, plan.ObjectRequirementProfiles[moduleName]) {
			return nil, fmt.Errorf("P68 object requirement profile changed for %q", moduleName)
		}
		profileWire, err := json.Marshal(profile)
		if err != nil {
			return nil, fmt.Errorf("checked source profile for %q: %w", moduleName, err)
		}
		identity := checkedSourceModuleIdentityV1{
			name: moduleName, compiled: false, sourceHash: srcHash,
			dependencyHash: depHash, apiHash: apiHash,
			planDigest:     planDigests[moduleName],
			loweringDigest: loweringDigests[moduleName],
			profileWire:    bytes.Clone(profileWire),
		}
		_, identity.compiled = jobByModule[moduleName]
		if err := validateTargetAtomicIR(funcs, tgt); err != nil {
			return nil, err
		}
		if len(funcs) == 0 {
			if !plan.ObjectlessModules[moduleName] || plan.ObjectsByModule[moduleName] != nil {
				return nil, fmt.Errorf("P68 objectless module changed for %q", moduleName)
			}
			identity.objectless = true
			result.sourceModules = append(result.sourceModules, identity)
			continue
		}
		if plan.ObjectlessModules[moduleName] {
			return nil, fmt.Errorf("P68 object module marked objectless: %q", moduleName)
		}
		retainedObject := plan.ObjectsByModule[moduleName]
		if retainedObject == nil || retainedObject.SrcHash != srcHash ||
			retainedObject.WorldSigHash != depHash {
			return nil, fmt.Errorf("P68 retained source identity changed for %q", moduleName)
		}
		prefix := checked.GlobalDataByModule[moduleName]
		canonical, err := linux_x64.CodegenObjectLinuxX64WithOptionsAndDataPrefix(
			funcs, prefix, selection.Options(),
		)
		if err != nil {
			return nil, err
		}
		witnessObject, emission, instruction, err := p68WitnessEmissionV3(
			funcs, prefix, selection,
		)
		if err != nil {
			return nil, err
		}
		metadata := buildplan.ModuleObjectMetadata{
			Target: "linux-x64", Module: moduleName,
			CompilerVersion:      version.CompilerVersion,
			PublicAPIHash:        apiHash,
			MemoryPlanSchema:     tobj.MemoryPlanSchemaV2,
			MemoryPlanDigest:     planDigests[moduleName],
			MemoryLoweringSchema: tobj.MemoryLoweringSchemaV2,
			MemoryLoweringDigest: loweringDigests[moduleName],
			CodegenCacheVariant:  selection.CacheDiscriminator(),
			RequirementProfile:   &profile,
			SrcHash:              srcHash, WorldSigHash: depHash,
		}
		if err := buildplan.ApplyModuleObjectMetadata(canonical, metadata); err != nil {
			return nil, err
		}
		if err := buildplan.ApplyModuleObjectMetadata(witnessObject, metadata); err != nil {
			return nil, err
		}
		canonicalWire, err := tobj.MarshalObject(canonical)
		if err != nil {
			return nil, err
		}
		witnessWire, err := tobj.MarshalObject(witnessObject)
		if err != nil {
			return nil, err
		}
		retainedWire, err := tobj.MarshalObject(retainedObject)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(canonicalWire, witnessWire) ||
			!bytes.Equal(canonicalWire, retainedWire) {
			return nil, fmt.Errorf("P68 retained object differs from checked source for %q", moduleName)
		}
		identity.object = retainedObject
		identity.wire = bytes.Clone(retainedWire)
		result.sourceModules = append(result.sourceModules, identity)
		result.modules[moduleName] = checkedSourceModuleV1{
			object: retainedObject, wire: bytes.Clone(retainedWire),
			wireHash: sha256.Sum256(retainedWire),
			emission: emission, instruction: instruction,
		}
	}
	if len(result.modules) == 0 {
		return nil, fmt.Errorf("P68 checked source has no retained Code objects")
	}
	return result, nil
}

func p68WorldMetadataWireV3(world *World) ([]byte, error) {
	if world == nil {
		return nil, fmt.Errorf("P68 source world is absent")
	}
	type sourceFile struct {
		Module string
		Path   string
		Hash   [32]byte
	}
	allFiles := make([]sourceFile, 0, len(world.Files))
	for _, file := range world.Files {
		hash, err := sourceCacheHashV1(file)
		if err != nil {
			return nil, err
		}
		allFiles = append(allFiles, sourceFile{file.Module, file.Path, hash})
	}
	moduleNames := make([]string, 0, len(world.ByModule))
	for name := range world.ByModule {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)
	byModule := make([]sourceFile, 0, len(moduleNames))
	for _, name := range moduleNames {
		file := world.ByModule[name]
		hash, err := sourceCacheHashV1(file)
		if err != nil {
			return nil, err
		}
		byModule = append(byModule, sourceFile{name, file.Path, hash})
	}
	wire, err := json.Marshal(struct {
		EntryPath        string
		EntryModule      string
		Root             string
		SourceRoots      []string
		DependencyRoots  any
		InterfaceModules map[string]bool
		InterfaceHashes  map[string]string
		Files            []sourceFile
		ByModule         []sourceFile
	}{world.EntryPath, world.EntryModule, world.Root, world.SourceRoots,
		world.DependencyRoots, world.InterfaceModules, world.InterfaceHashes,
		allFiles, byModule})
	if err != nil {
		return nil, fmt.Errorf("P68 source world metadata: %w", err)
	}
	return bytes.Clone(wire), nil
}

func p68WitnessEmissionV3(
	funcs []ir.IRFunc,
	prefix [][]byte,
	selection buildnative.CodegenSelection,
) (*tobj.Object, *x64obj.P68CodeWitnessV3, x64obj.P68InstructionInventoryV3, error) {
	var zero x64obj.P68InstructionInventoryV3
	if err := islandv2.ValidateCodegenTarget("linux-x64", funcs); err != nil {
		return nil, nil, zero, err
	}
	for _, fn := range funcs {
		if err := ir.RejectSynchronousAsyncFallbackV1("linux-x64", fn); err != nil {
			return nil, nil, zero, err
		}
	}
	codegenOpt := selection.Options()
	if !codegenOpt.DisableSmallHeap {
		codegenOpt.EnableSmallHeap = true
	}
	obj, witness, err := x64obj.BuildObjectWithDataPrefixAndCodeWitnessV3(
		funcs, prefix, x64core.NewEmitFunc(x64abi.LinuxSysV()), codegenOpt,
		x64obj.Options{CollectImports: false},
	)
	if err != nil {
		return nil, nil, zero, err
	}
	obj.Target = "linux-x64"
	profile, err := tobj.DeriveObjectRequirementsV1(obj.Target, funcs)
	if err != nil {
		return nil, nil, zero, err
	}
	obj.RequirementProfile = &profile
	if err := witness.MatchesEmittedObjectV3(obj); err != nil {
		return nil, nil, zero, err
	}
	instruction, err := witness.InspectInstructionSitesV3(obj)
	if err != nil {
		return nil, nil, zero, err
	}
	return obj, witness, instruction, nil
}

package driver

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"tetra_language/compiler/codegen/backend/wasm32_web"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/validation"
	"tetra_language/compiler/sema/semantics"
	ctarget "tetra_language/compiler/target"
)

// IncrementalBuildSession owns verified in-process build artifacts. It is
// intentionally explicit and bounded to one caller instead of introducing a
// process-global cache with invisible lifetime or cross-project aliasing.
type IncrementalBuildSession struct {
	mu            sync.Mutex
	entries       map[string]incrementalWebEntry
	nativeEntries map[string]incrementalNativeEntry
}

// Conversion to this type makes a changed session layout a compile-time error
// until its initial-state recording is reviewed.
type recordedIncrementalSessionShape struct {
	mu            sync.Mutex
	entries       map[string]incrementalWebEntry
	nativeEntries map[string]incrementalNativeEntry
}

type incrementalWebEntry struct {
	moduleHashes map[string][32]byte
	moduleNames  []string
	app          []byte
	textRuntime  []byte
	hasText      bool
	hasSurface   bool
	stateSlots   int
	stateSchema  string
	actionCount  int
	actionSchema string
	buildState   *incrementalWebBuildState
}

type incrementalNativeEntry struct {
	buildState *incrementalWebBuildState
}

var errIncrementalNeedsReleasingAllocator = errors.New("incremental build needs a releasing heap")

type incrementalInputs struct {
	world        *World
	key          string
	moduleHashes map[string][32]byte
	moduleNames  []string
}

type incrementalWebBuildState struct {
	lowering        *lower.ProgramResult
	memory          *memorypipeline.State
	checked         *semantics.CheckedProgram
	functionHashes  map[string][32]byte
	validationCache *validation.AllocationSummaryCache
	moduleHashes    map[string][32]byte
	publicHashes    map[string]string
	nativePlan      *incrementalNativePlanState
}

type incrementalNativePlanState struct {
	memoryPlanContext         string
	publicAPIHashes           map[string]string
	objectRequirementProfiles map[string]tobj.ObjectRequirementProfileV1
	memoryPlanDigests         map[string]string
	memoryLoweringDigests     map[string]string
}

func NewIncrementalBuildSession() *IncrementalBuildSession {
	if !entryledger.Enabled() {
		return &IncrementalBuildSession{
			entries:       make(map[string]incrementalWebEntry),
			nativeEntries: make(map[string]incrementalNativeEntry),
		}
	}
	record := entryledger.BeginNamedBuild("NewIncrementalBuildSession", "", "", "", BuildOptions{})
	session := &IncrementalBuildSession{
		entries:       make(map[string]incrementalWebEntry),
		nativeEntries: make(map[string]incrementalNativeEntry),
	}
	_ = (*recordedIncrementalSessionShape)(session)
	mutexReady := session.mu.TryLock()
	if mutexReady {
		session.mu.Unlock()
	}
	if !mutexReady ||
		session.entries == nil || session.nativeEntries == nil ||
		len(session.entries) != 0 || len(session.nativeEntries) != 0 {
		record.Refuse("initial incremental session state is not supported")
	} else {
		entryledger.RegisterIncrementalSession(session)
	}
	record.RecordValue("incremental_session", struct {
		Fields, Entries, NativeEntries int
		EntriesPresent, NativePresent  bool
	}{3, len(session.entries), len(session.nativeEntries),
		session.entries != nil, session.nativeEntries != nil})
	record.Finish(nil, nil)
	return session
}

func (s *IncrementalBuildSession) BuildFileWithStatsOpt(
	inputPath, outputPath, target string,
	opt BuildOptions,
) (stats *BuildStats, err error) {
	op, err := beginCompilerOperation("compiler.incremental")
	if err != nil {
		return nil, err
	}
	defer op.Finish(&err)
	return op.buildIncremental(s, inputPath, outputPath, target, opt)
}

func (op compilerOperation) buildIncremental(
	s *IncrementalBuildSession, inputPath, outputPath, target string,
	opt BuildOptions,
) (stats *BuildStats, buildErr error) {
	if err := opt.ResolveOptimization(); err != nil {
		return nil, err
	}
	if entryledger.Enabled() {
		release, fresh := entryledger.AcquireIncrementalSession(s)
		defer release()
		record := entryledger.BeginNamedBuild("IncrementalBuildSession.BuildFileWithStatsOpt",
			inputPath, outputPath, target, opt)
		if s == nil || !fresh {
			record.Refuse("incremental session is untracked or previously used")
		} else {
			s.mu.Lock()
			empty := s.entries != nil && s.nativeEntries != nil &&
				len(s.entries) == 0 && len(s.nativeEntries) == 0
			s.mu.Unlock()
			if !empty {
				record.Refuse("initial incremental session state changed")
			}
		}
		if target != "linux-x64" || !nativeIncrementalSessionOptionsSupported(opt) {
			record.Refuse("incremental build mode is not replayable")
		}
		defer func() { record.Finish(stats, buildErr) }()
	}
	if s == nil {
		return nil, fmt.Errorf("compiler: nil incremental build session")
	}
	if target == "linux-x64" && nativeIncrementalSessionOptionsSupported(opt) {
		s.mu.Lock()
		defer s.mu.Unlock()
		inputs, err := loadIncrementalInputs(inputPath, target, opt)
		if err != nil {
			return nil, fmt.Errorf("incremental identity: %w", err)
		}
		var previous *incrementalWebBuildState
		if cached, ok := s.nativeEntries[inputs.key]; ok {
			previous = cached.buildState
		}
		stats, buildState, err := buildLinuxX64IncrementalSession(
			inputPath,
			outputPath,
			opt,
			inputs.world,
			inputs.moduleHashes,
			previous,
		)
		if err != nil {
			if errors.Is(err, errIncrementalNeedsReleasingAllocator) {
				return op.buildFile(inputPath, outputPath, target, opt, nil)
			}
			return stats, err
		}
		if s.nativeEntries == nil {
			s.nativeEntries = make(map[string]incrementalNativeEntry)
		}
		s.nativeEntries[inputs.key] = incrementalNativeEntry{buildState: buildState}
		return stats, nil
	}
	if target != "wasm32-web" {
		return op.buildFile(inputPath, outputPath, target, opt, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	inputs, err := loadIncrementalInputs(inputPath, target, opt)
	if err != nil {
		return nil, fmt.Errorf("incremental identity: %w", err)
	}
	key, hashes, names := inputs.key, inputs.moduleHashes, inputs.moduleNames
	if cached, ok := s.entries[key]; ok && equalModuleHashes(cached.moduleHashes, hashes) {
		if err := publishIncrementalWebEntry(outputPath, cached); err != nil {
			return nil, err
		}
		return &BuildStats{
			CacheHits:                 append([]string(nil), cached.moduleNames...),
			PhaseDurationsMS:          map[string]int64{"memory": 0, "lower": 0},
			SurfaceStateSlots:         cached.stateSlots,
			SurfaceStateSchemaSHA256:  cached.stateSchema,
			SurfaceActionCount:        cached.actionCount,
			SurfaceActionSchemaSHA256: cached.actionSchema,
		}, nil
	}

	var previous *incrementalWebBuildState
	if cached, ok := s.entries[key]; ok {
		previous = cached.buildState
	}
	stats, buildState, err := buildWASM32WebIncrementalSession(inputPath, outputPath, opt, hashes, previous)
	if err != nil {
		return stats, err
	}
	entry, err := captureIncrementalWebEntry(outputPath, hashes, names, stats)
	if err != nil {
		return nil, err
	}
	entry.buildState = buildState
	s.entries[key] = entry
	return stats, nil
}

func nativeIncrementalSessionOptionsSupported(opt BuildOptions) bool {
	if opt.MemoryRuntimePolicy != MemoryRuntimeAuto && opt.MemoryRuntimePolicy != MemoryRuntimeLegacy {
		return false
	}
	return opt.Emit == EmitExe &&
		!opt.IslandsDebug &&
		!opt.DebugInfo &&
		opt.Optimization.Effective(opt.ReleaseOptimize) == OptimizeNone &&
		!opt.SurfaceInspectorEnabled &&
		!opt.Explain &&
		!opt.EmitPLIR &&
		!opt.EmitProof &&
		!opt.EmitAllocReport &&
		!opt.EmitBoundsReport &&
		!opt.EmitMemoryReport &&
		!opt.EmitRAMContractReport &&
		!opt.EmitCompilerPhaseReport &&
		!opt.EmitRuntimeHeapTelemetry &&
		!opt.OwnedAllocDropLowering &&
		!opt.PhysicalOwnerTokenABI &&
		!opt.MemoryRuntimeV2 &&
		!opt.FailIfHeap &&
		!opt.FailIfCopy &&
		!opt.FailIfUnbounded &&
		opt.RuntimeObjectPath == "" &&
		opt.TrustedRuntimeBundleID == "" &&
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting == "" &&
		!opt.SurfaceHostRequired &&
		opt.SurfaceHostDriver == "" &&
		opt.SurfaceHostProtocol == "" &&
		opt.SurfaceHostSocketPath == "" &&
		len(opt.LinkObjectPaths) == 0 &&
		!opt.InterfaceOnly
}

func buildLinuxX64IncrementalSession(
	inputPath string,
	outputPath string,
	opt BuildOptions,
	world *World,
	moduleHashes map[string][32]byte,
	previous *incrementalWebBuildState,
) (*BuildStats, *incrementalWebBuildState, error) {
	opt.NativeFaultDiagnostics = true
	native, handled, _, err := resolveExecutableBuildTarget(
		inputPath,
		outputPath,
		"linux-x64",
		opt,
	)
	if err != nil {
		return nil, nil, err
	}
	if handled {
		return nil, nil, fmt.Errorf(
			"linux-x64 incremental session resolved to a non-native build path",
		)
	}
	modules := make([]string, 0, len(world.ByModule))
	changed := make(map[string]bool, len(world.ByModule))
	for module := range world.ByModule {
		modules = append(modules, module)
		if previous == nil || previous.moduleHashes[module] != moduleHashes[module] {
			changed[module] = true
		}
	}
	if previous != nil {
		for module := range previous.moduleHashes {
			if _, exists := moduleHashes[module]; !exists {
				changed[module] = true
			}
		}
	}
	sort.Strings(modules)
	functionHashes, err := incrementalFunctionHashes(world, changed)
	if err != nil {
		return nil, nil, err
	}
	allFunctionHashes := mergeIncrementalFunctionHashes(
		previous,
		functionHashes,
		changed,
	)
	changedFunctions := incrementalChangedFunctions(previous, allFunctionHashes)
	checkOptions := semantics.CheckOptions{RequireMain: true}
	checkOptions.CanonicalAggregateReleaseV1 = opt.MemoryRuntimeV2
	usedIncrementalSemantics := previous != nil &&
		previous.checked != nil &&
		len(previous.functionHashes) > 0
	if usedIncrementalSemantics {
		checkOptions.CachedFunctions, checkOptions.CachedFuncSigs = incrementalFunctionCache(
			previous,
			allFunctionHashes,
			changed,
		)
	}
	checked, err := semantics.CheckWorldOpt(world, checkOptions)
	if err != nil {
		return nil, nil, fmt.Errorf("incremental semantics: %w", err)
	}
	publicHashes := make(map[string]string, len(world.ByModule))
	for module, file := range world.ByModule {
		if previous != nil && !changed[module] {
			if fingerprint, ok := previous.publicHashes[module]; ok {
				publicHashes[module] = fingerprint
				continue
			}
		}
		fingerprint, fingerprintErr := interfaceFingerprintFromCheckedProgram(
			file,
			checked,
		)
		if fingerprintErr != nil {
			return nil, nil, fmt.Errorf(
				"incremental interface fingerprint %s: %w",
				module,
				fingerprintErr,
			)
		}
		publicHashes[module] = fingerprint
	}
	interfaceChangedModules := make(map[string]bool)
	for _, module := range modules {
		if previous != nil && previous.publicHashes[module] != publicHashes[module] {
			interfaceChangedModules[module] = true
		}
	}
	if previous != nil && len(previous.publicHashes) != len(publicHashes) &&
		len(interfaceChangedModules) == 0 {
		for _, module := range modules {
			interfaceChangedModules[module] = true
		}
	}
	if len(interfaceChangedModules) != 0 && usedIncrementalSemantics {
		affectedModules := incrementalInterfaceAffectedModules(
			world,
			interfaceChangedModules,
		)
		recheckModules := make(map[string]bool, len(changed)+len(affectedModules))
		for module, value := range changed {
			recheckModules[module] = value
		}
		for module := range affectedModules {
			recheckModules[module] = true
			changed[module] = true
		}
		world, err = loadWorldForBuild(inputPath, opt)
		if err != nil {
			return nil, nil, err
		}
		cachedFunctions, cachedFuncSigs :=
			incrementalFunctionCacheExcludingModules(previous, recheckModules)
		checked, err = semantics.CheckWorldOpt(
			world,
			semantics.CheckOptions{
				RequireMain:                 true,
				CanonicalAggregateReleaseV1: opt.MemoryRuntimeV2,
				CachedFunctions:             cachedFunctions,
				CachedFuncSigs:              cachedFuncSigs,
			},
		)
		if err != nil {
			return nil, nil, fmt.Errorf(
				"affected semantics after interface change: %w",
				err,
			)
		}
		for module := range affectedModules {
			file := world.ByModule[module]
			if file == nil {
				continue
			}
			fingerprint, fingerprintErr := interfaceFingerprintFromCheckedProgram(
				file,
				checked,
			)
			if fingerprintErr != nil {
				return nil, nil, fingerprintErr
			}
			publicHashes[module] = fingerprint
		}
		for _, fn := range checked.Funcs {
			if affectedModules[fn.Module] {
				changedFunctions[fn.Name] = true
			}
		}
	}
	if err := validateTargetExportedFFIABI(checked, native.triple); err != nil {
		return nil, nil, err
	}
	if err := validateNativeRuntimeBeforeCodegen(checked, native.triple); err != nil {
		return nil, nil, err
	}
	for _, fn := range checked.Funcs {
		if _, sourceBacked := allFunctionHashes[fn.Name]; !sourceBacked && changed[fn.Module] {
			changedFunctions[fn.Name] = true
		}
	}
	var memoryState *memorypipeline.State
	if previous != nil {
		memoryState, err = memorypipeline.BuildIncremental(
			checked,
			memorypipeline.Options{
				Target: native.triple,
				AllocPlan: allocationPlanOptionsForBuild(
					native.triple,
					opt,
				),
			},
			previous.memory,
			changed,
		)
	} else {
		memoryState, err = buildMemoryStateForTarget(checked, native.triple, opt)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("incremental memory: %w", err)
	}
	if opt.MemoryRuntimePolicy == MemoryRuntimeAuto && incrementalPlanUsesHeap(memoryState.Plan) {
		return nil, nil, errIncrementalNeedsReleasingAllocator
	}
	var previousLowering *lower.ProgramResult
	if previous != nil {
		previousLowering = previous.lowering
	}
	prepared, err := lower.LowerPlannedProgramIncrementalFunctions(
		checked,
		memoryState.Plan,
		lowerOptionsForBuild(native.triple, opt),
		previousLowering,
		changed,
		changedFunctions,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("incremental lower prepare: %w", err)
	}
	markDynamicDispatchChanges(checked, prepared, previousLowering, changed, changedFunctions)
	var previousValidationCache *validation.AllocationSummaryCache
	if previous != nil {
		previousValidationCache = previous.validationCache
	}
	loweringResult, validationCache, err := lowerMemoryStateForBuildWithSummaryCache(
		checked,
		memoryState,
		native.triple,
		opt,
		prepared,
		previousValidationCache,
		changedFunctions,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("incremental lower validation: %w", err)
	}
	if opt.MemoryRuntimePolicy == MemoryRuntimeAuto && incrementalPlanUsesHeap(memoryState.Plan) {
		return nil, nil, errIncrementalNeedsReleasingAllocator
	}
	linkedObjects, err := prepareLinkedObjects(
		world,
		checked,
		nil,
		native.triple,
	)
	if err != nil {
		return nil, nil, err
	}
	memoryPlanContext, err := nativeMemoryPlanReuseContext(memoryState)
	if err != nil {
		return nil, nil, err
	}
	var planReuse *incrementalNativePlanState
	if previous != nil && previous.nativePlan != nil {
		planReuse = previous.nativePlan
		if planReuse.memoryPlanContext != memoryPlanContext {
			contextBoundReuse := *planReuse
			contextBoundReuse.memoryPlanDigests = nil
			planReuse = &contextBoundReuse
		}
	}
	plan, stats, err := planNativeModuleBuildWithReuse(
		world,
		checked,
		native.triple,
		opt,
		linkedObjects,
		memoryState,
		loweringResult,
		planReuse,
		changed,
	)
	if err != nil {
		return nil, nil, err
	}
	loweringResult, err = compileNativeModulePlan(
		world,
		checked,
		native,
		opt,
		plan,
		stats,
		nil,
		memoryState,
		loweringResult,
	)
	if err != nil {
		return nil, nil, err
	}
	objects, err := objectsFromModulePlan(plan)
	if err != nil {
		return nil, nil, err
	}
	if err := linkNativeExecutable(
		outputPath,
		native,
		opt,
		checked,
		objects,
		linkedObjects,
		nil,
	); err != nil {
		return nil, nil, err
	}
	if err := emitUIArtifacts(outputPath, native.triple, checked); err != nil {
		return nil, nil, err
	}
	if err := emitExplainReports(
		outputPath,
		native.triple,
		checked,
		opt,
		memoryState,
		loweringResult,
	); err != nil {
		return nil, nil, err
	}
	return stats, &incrementalWebBuildState{
		lowering:        loweringResult,
		memory:          memoryState,
		checked:         checked,
		functionHashes:  allFunctionHashes,
		validationCache: validationCache,
		moduleHashes:    cloneModuleHashes(moduleHashes),
		publicHashes:    publicHashes,
		nativePlan:      captureIncrementalNativePlan(plan, memoryPlanContext),
	}, nil
}

// The legacy ABI can be reused implicitly only if neither the allocation plan
// nor the verified lowering uses the heap.
func incrementalPlanUsesHeap(plan *allocplan.Plan) bool {
	for _, fn := range plan.Functions {
		for _, a := range fn.Allocations {
			for _, storage := range []allocplan.StorageClass{a.Storage, a.ActualLoweringStorage} {
				if storage == allocplan.StorageHeap || storage == allocplan.StorageLargeMmap {
					return true
				}
			}
		}
	}
	return false
}

func nativeMemoryPlanReuseContext(state *memorypipeline.State) (string, error) {
	if state == nil || state.PLIR == nil || state.Plan == nil {
		return "", fmt.Errorf("incremental native plan reuse: incomplete memory state")
	}
	payload := struct {
		Target                string `json:"target"`
		PLIRReleaseABI        string `json:"plir_release_abi"`
		PLIRReleasePoolDigest string `json:"plir_release_pool_digest"`
		PlanReleaseABI        string `json:"plan_release_abi"`
		PlanReleasePoolDigest string `json:"plan_release_pool_digest"`
	}{
		Target:                state.Target,
		PLIRReleaseABI:        state.PLIR.ReleaseABI,
		PLIRReleasePoolDigest: state.PLIR.ReleaseDescriptorPool.Digest,
		PlanReleaseABI:        state.Plan.ReleaseABI,
		PlanReleasePoolDigest: state.Plan.ReleaseDescriptorPool.Digest,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("sha256:%x", sum), nil
}

func captureIncrementalNativePlan(
	plan moduleBuildPlan,
	memoryPlanContext string,
) *incrementalNativePlanState {
	profiles := make(
		map[string]tobj.ObjectRequirementProfileV1,
		len(plan.ObjectRequirementProfiles),
	)
	for module, profile := range plan.ObjectRequirementProfiles {
		profiles[module] = tobj.CloneObjectRequirementProfileV1(profile)
	}
	return &incrementalNativePlanState{
		memoryPlanContext:         memoryPlanContext,
		publicAPIHashes:           cloneStringMap(plan.PublicAPIHashes),
		objectRequirementProfiles: profiles,
		memoryPlanDigests:         cloneStringMap(plan.MemoryPlanDigests),
		memoryLoweringDigests:     cloneStringMap(plan.MemoryLoweringDigests),
	}
}

func loadIncrementalInputs(inputPath, target string, opt BuildOptions) (incrementalInputs, error) {
	abs, err := filepath.Abs(inputPath)
	if err != nil {
		return incrementalInputs{}, err
	}
	world, err := loadWorldForBuild(abs, opt)
	if err != nil {
		return incrementalInputs{}, err
	}
	hashes := make(map[string][32]byte, len(world.ByModule))
	names := make([]string, 0, len(world.ByModule))
	for name, file := range world.ByModule {
		if file == nil {
			return incrementalInputs{}, fmt.Errorf("compiler: incremental module %q has no source", name)
		}
		hashes[name] = sha256.Sum256(file.Src)
		names = append(names, name)
	}
	sort.Strings(names)
	encodedOpt, err := json.Marshal(opt)
	if err != nil {
		return incrementalInputs{}, err
	}
	identity := sha256.Sum256(append(append([]byte(abs+"\x00"+target+"\x00"), encodedOpt...), byte(0)))
	return incrementalInputs{
		world: world, key: fmt.Sprintf("%x", identity), moduleHashes: hashes, moduleNames: names,
	}, nil
}

func equalModuleHashes(left, right map[string][32]byte) bool {
	if len(left) != len(right) {
		return false
	}
	for name, digest := range left {
		if right[name] != digest {
			return false
		}
	}
	return true
}

func captureIncrementalWebEntry(outputPath string, hashes map[string][32]byte, names []string, stats *BuildStats) (incrementalWebEntry, error) {
	app, err := os.ReadFile(outputPath)
	if err != nil {
		return incrementalWebEntry{}, err
	}
	textPath := wasm32_web.TextRuntimeSidecarPath(outputPath)
	textRuntime, textErr := os.ReadFile(textPath)
	hasText := textErr == nil
	if textErr != nil && !os.IsNotExist(textErr) {
		return incrementalWebEntry{}, textErr
	}
	_, pageErr := os.Stat(wasmWebSurfacePagePath(outputPath))
	hasSurface := pageErr == nil
	if pageErr != nil && !os.IsNotExist(pageErr) {
		return incrementalWebEntry{}, pageErr
	}
	return incrementalWebEntry{
		moduleHashes: cloneModuleHashes(hashes), moduleNames: append([]string(nil), names...),
		app: append([]byte(nil), app...), textRuntime: append([]byte(nil), textRuntime...),
		hasText: hasText, hasSurface: hasSurface,
		stateSlots: stats.SurfaceStateSlots, stateSchema: stats.SurfaceStateSchemaSHA256,
		actionCount: stats.SurfaceActionCount, actionSchema: stats.SurfaceActionSchemaSHA256,
	}, nil
}

func cloneModuleHashes(input map[string][32]byte) map[string][32]byte {
	out := make(map[string][32]byte, len(input))
	for name, digest := range input {
		out[name] = digest
	}
	return out
}

func publishIncrementalWebEntry(outputPath string, entry incrementalWebEntry) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	loader := wasm32_web.LoaderModule(filepath.Base(outputPath))
	var page []byte
	if entry.hasSurface {
		page = wasm32_web.SurfaceHTMLPage(filepath.Base(outputPath), filepath.Base(wasmWebLoaderPath(outputPath)))
	}
	return publishWASMWebArtifactSetWithRename(wasmWebArtifactSet{
		OutputPath: outputPath, App: entry.app, Loader: loader,
		TextRuntime: entry.textRuntime, HasTextRuntime: entry.hasText,
		SurfacePage: page, HasSurfacePage: entry.hasSurface,
		StateSlots: entry.stateSlots, StateSchema: entry.stateSchema,
		ActionCount: entry.actionCount, ActionSchema: entry.actionSchema,
	}, os.Rename)
}

func buildWASM32WebIncrementalSession(
	inputPath, outputPath string,
	opt BuildOptions,
	moduleHashes map[string][32]byte,
	previous *incrementalWebBuildState,
) (*BuildStats, *incrementalWebBuildState, error) {
	tgt, err := ctarget.Parse("wasm32-web")
	if err != nil {
		return nil, nil, err
	}
	if opt.Emit != EmitExe || opt.RuntimeObjectPath != "" || len(opt.LinkObjectPaths) != 0 ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" ||
		opt.TrustedRuntimeBundleID != "" && opt.TrustedRuntimeBundleID != buildnative.CompilerOwnedSurfaceV2CoreBundleID {
		return nil, nil, fmt.Errorf("wasm32-web incremental session received unsupported build options")
	}
	phaseStarted := time.Now()
	phases := make(map[string]int64, 8)
	finish := func(name string) {
		now := time.Now()
		phases[name] = now.Sub(phaseStarted).Milliseconds()
		phaseStarted = now
	}
	world, err := loadWorldForBuild(inputPath, opt)
	if err != nil {
		return nil, nil, err
	}
	finish("load")
	modules := make([]string, 0, len(world.ByModule))
	changed := make(map[string]bool, len(world.ByModule))
	for module := range world.ByModule {
		modules = append(modules, module)
		if previous == nil || previous.moduleHashes[module] != moduleHashes[module] {
			changed[module] = true
		}
	}
	sort.Strings(modules)
	functionHashes, err := incrementalFunctionHashes(world, changed)
	if err != nil {
		return nil, nil, err
	}
	allFunctionHashes := mergeIncrementalFunctionHashes(previous, functionHashes, changed)
	changedFunctions := incrementalChangedFunctions(previous, allFunctionHashes)
	checkOptions := semanticsCheckOptionsForTarget(!opt.InterfaceOnly, tgt.Triple)
	usedIncrementalSemantics := previous != nil && previous.checked != nil && len(previous.functionHashes) > 0
	if usedIncrementalSemantics {
		checkOptions.CachedFunctions, checkOptions.CachedFuncSigs = incrementalFunctionCache(previous, allFunctionHashes, changed)
	}
	checked, err := semantics.CheckWorldOpt(world, checkOptions)
	if err != nil {
		return nil, nil, fmt.Errorf("incremental semantics: %w", err)
	}
	if opt.InterfaceOnly {
		return nil, nil, fmt.Errorf("wasm32-web incremental executable session does not accept interface-only builds")
	}
	if err := rejectInterfaceModulesForCodegen(world); err != nil {
		return nil, nil, err
	}
	publicHashes := make(map[string]string, len(world.ByModule))
	for module, file := range world.ByModule {
		if previous != nil && !changed[module] {
			if fingerprint, ok := previous.publicHashes[module]; ok {
				publicHashes[module] = fingerprint
				continue
			}
		}
		fingerprint, fingerprintErr := interfaceFingerprintFromCheckedProgram(file, checked)
		if fingerprintErr != nil {
			return nil, nil, fmt.Errorf("incremental interface fingerprint %s: %w", module, fingerprintErr)
		}
		publicHashes[module] = fingerprint
	}
	interfaceChanged := previous == nil || len(previous.publicHashes) != len(publicHashes)
	for _, module := range modules {
		if previous != nil && previous.publicHashes[module] != publicHashes[module] {
			interfaceChanged = true
		}
	}
	if interfaceChanged && usedIncrementalSemantics {
		world, err = loadWorldForBuild(inputPath, opt)
		if err != nil {
			return nil, nil, err
		}
		checked, err = semantics.CheckWorldOpt(
			world,
			semanticsCheckOptionsForTarget(!opt.InterfaceOnly, tgt.Triple),
		)
		if err != nil {
			return nil, nil, fmt.Errorf("full semantics after interface change: %w", err)
		}
		for module, file := range world.ByModule {
			fingerprint, fingerprintErr := interfaceFingerprintFromCheckedProgram(file, checked)
			if fingerprintErr != nil {
				return nil, nil, fingerprintErr
			}
			publicHashes[module] = fingerprint
		}
	}
	finish("semantics")
	if interfaceChanged {
		for _, module := range modules {
			changed[module] = true
		}
	}
	stats := &BuildStats{PhaseDurationsMS: phases}
	if checked.SurfaceApp != nil {
		stats.SurfaceStateSlots = checked.SurfaceApp.StateSlots
		stats.SurfaceStateSchemaSHA256 = checked.SurfaceApp.StateSchemaSHA256
		stats.SurfaceActionCount = len(checked.SurfaceApp.Actions)
		stats.SurfaceActionSchemaSHA256 = checked.SurfaceApp.ActionSchemaSHA256
	}
	for _, fn := range checked.Funcs {
		if _, sourceBacked := allFunctionHashes[fn.Name]; !sourceBacked && changed[fn.Module] {
			changedFunctions[fn.Name] = true
		}
	}
	var memoryState *memorypipeline.State
	if previous != nil && !interfaceChanged {
		memoryState, err = memorypipeline.BuildIncremental(checked, memorypipeline.Options{
			Target: tgt.Triple, AllocPlan: allocationPlanOptionsForBuild(tgt.Triple, opt),
		}, previous.memory, changed)
	} else {
		memoryState, err = buildMemoryStateForTarget(checked, tgt.Triple, opt)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("incremental memory: %w", err)
	}
	finish("memory")
	var previousLowering *lower.ProgramResult
	if previous != nil && !interfaceChanged {
		previousLowering = previous.lowering
	}
	lowerPrepareStarted := time.Now()
	prepared, err := lower.LowerPlannedProgramIncrementalFunctions(
		checked, memoryState.Plan, lowerOptionsForBuild(tgt.Triple, opt), previousLowering, changed, changedFunctions,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("incremental lower prepare: %w", err)
	}
	markDynamicDispatchChanges(checked, prepared, previousLowering, changed, changedFunctions)
	for _, module := range modules {
		if changed[module] {
			stats.CompiledModules = append(stats.CompiledModules, module)
		} else {
			stats.CacheHits = append(stats.CacheHits, module)
		}
	}
	phases["lower_prepare"] = time.Since(lowerPrepareStarted).Milliseconds()
	lowerValidationStarted := time.Now()
	var previousValidationCache *validation.AllocationSummaryCache
	if previous != nil && !interfaceChanged {
		previousValidationCache = previous.validationCache
	}
	loweringResult, validationCache, err := lowerMemoryStateForBuildWithSummaryCache(checked, memoryState, tgt.Triple, opt, prepared, previousValidationCache, changedFunctions)
	if err != nil {
		return nil, nil, fmt.Errorf("incremental lower validation: %w", err)
	}
	phases["lower_validate"] = time.Since(lowerValidationStarted).Milliseconds()
	finish("lower")
	releaseReachable, err := releaseExecutableFunctionNames(loweringResult.Program, checked, opt)
	if err != nil {
		return nil, nil, err
	}
	var funcs []IRFunc
	var dataPrefix [][]byte
	globalOffset := 0
	for _, module := range modules {
		moduleFuncs, moduleErr := loweringResult.ModuleFuncs(module)
		if moduleErr != nil {
			return nil, nil, moduleErr
		}
		if releaseReachable != nil {
			moduleFuncs = filterReleaseReachableFunctions(moduleFuncs, releaseReachable)
		}
		stats.LoweredModules = append(stats.LoweredModules, module)
		funcs = append(funcs, relocateWASMGlobalSlots(moduleFuncs, globalOffset)...)
		moduleData := checked.GlobalDataByModule[module]
		dataPrefix = append(dataPrefix, moduleData...)
		globalOffset += len(moduleData)
	}
	finish("collect")
	if err := validateWASMIRPolicy(tgt.Triple, funcs); err != nil {
		return nil, nil, err
	}
	if err := rejectUnsupportedWASMRuntimeBuiltins(funcs, tgt.Triple); err != nil {
		return nil, nil, err
	}
	obj, err := wasm32_web.CodegenObjectWithDataPrefixDevSlots(funcs, checked.MainName, dataPrefix)
	if err != nil {
		return nil, nil, err
	}
	finish("codegen")
	wasmBytes, err := wasm32_web.LinkObject(obj)
	if err != nil {
		return nil, nil, err
	}
	finish("link")
	textUsed, _ := collectSurfaceV2TextRuntimeUsagePosition(checked)
	assetUsed, _ := collectSurfaceV2AssetRuntimeUsagePosition(checked)
	var textRuntime []byte
	if textUsed || assetUsed {
		textRuntime, err = wasm32_web.VerifiedTextRuntimeModule()
		if err != nil {
			return nil, nil, err
		}
	}
	loader := wasm32_web.LoaderModule(filepath.Base(outputPath))
	var page []byte
	if checked.SurfaceApp != nil {
		page = wasm32_web.SurfaceHTMLPage(filepath.Base(outputPath), filepath.Base(wasmWebLoaderPath(outputPath)))
	}
	if err := emitUIArtifacts(outputPath, tgt.Triple, checked); err != nil {
		return nil, nil, err
	}
	if err := emitExplainReports(outputPath, tgt.Triple, checked, opt, memoryState, loweringResult); err != nil {
		return nil, nil, err
	}
	if err := publishWASMWebArtifactSetWithRename(wasmWebArtifactSet{
		OutputPath: outputPath, App: wasmBytes, Loader: loader,
		TextRuntime: textRuntime, HasTextRuntime: textUsed || assetUsed,
		SurfacePage: page, HasSurfacePage: checked.SurfaceApp != nil,
		StateSlots: stats.SurfaceStateSlots, StateSchema: stats.SurfaceStateSchemaSHA256,
		ActionCount: stats.SurfaceActionCount, ActionSchema: stats.SurfaceActionSchemaSHA256,
	}, os.Rename); err != nil {
		return nil, nil, err
	}
	finish("publish")
	return stats, &incrementalWebBuildState{
		lowering: loweringResult, memory: memoryState,
		checked: checked, functionHashes: allFunctionHashes, validationCache: validationCache,
		moduleHashes: cloneModuleHashes(moduleHashes), publicHashes: publicHashes,
	}, nil
}

func incrementalFunctionHashes(world *World, changedModules map[string]bool) (map[string][32]byte, error) {
	out := make(map[string][32]byte)
	for _, file := range world.Files {
		if changedModules != nil && !changedModules[file.Module] {
			continue
		}
		for _, fn := range file.Funcs {
			if fn == nil || len(fn.TypeParams) > 0 {
				continue
			}
			raw, err := json.Marshal(fn)
			if err != nil {
				return nil, err
			}
			out[interfaceCheckedFuncName(file.Module, fn)] = sha256.Sum256(raw)
		}
	}
	return out, nil
}

func markDynamicDispatchChanges(
	checked *semantics.CheckedProgram, current, previous *lower.ProgramResult,
	changedModules, changedFunctions map[string]bool,
) {
	if previous == nil {
		return
	}
	for _, fn := range checked.Funcs {
		if current.DynamicDispatchChanged(previous, fn.Name) {
			changedModules[fn.Module] = true
			changedFunctions[fn.Name] = true
		}
	}
}

func incrementalFunctionCache(previous *incrementalWebBuildState, current map[string][32]byte, changedModules map[string]bool) (map[string]semantics.CheckedFunc, map[string]semantics.FuncSig) {
	funcs := make(map[string]semantics.CheckedFunc)
	sigs := make(map[string]semantics.FuncSig)
	if previous == nil || previous.checked == nil {
		return funcs, sigs
	}
	for _, fn := range previous.checked.Funcs {
		if changedModules[fn.Module] {
			digest, ok := current[fn.Name]
			if !ok || previous.functionHashes[fn.Name] != digest {
				continue
			}
		}
		sig, ok := previous.checked.FuncSigs[fn.Name]
		if !ok {
			continue
		}
		funcs[fn.Name], sigs[fn.Name] = fn, sig
	}
	return funcs, sigs
}

func incrementalFunctionCacheExcludingModules(
	previous *incrementalWebBuildState,
	excludedModules map[string]bool,
) (map[string]semantics.CheckedFunc, map[string]semantics.FuncSig) {
	funcs := make(map[string]semantics.CheckedFunc)
	sigs := make(map[string]semantics.FuncSig)
	if previous == nil || previous.checked == nil {
		return funcs, sigs
	}
	for _, fn := range previous.checked.Funcs {
		if excludedModules[fn.Module] {
			continue
		}
		sig, ok := previous.checked.FuncSigs[fn.Name]
		if !ok {
			continue
		}
		funcs[fn.Name] = fn
		sigs[fn.Name] = sig
	}
	return funcs, sigs
}

func incrementalInterfaceAffectedModules(
	world *World,
	interfaceChangedModules map[string]bool,
) map[string]bool {
	affected := make(map[string]bool, len(interfaceChangedModules))
	for module := range interfaceChangedModules {
		affected[module] = true
	}
	if world == nil {
		return affected
	}
	for changed := true; changed; {
		changed = false
		for module, file := range world.ByModule {
			if affected[module] || file == nil {
				continue
			}
			for _, imported := range file.Imports {
				if !affected[imported.Path] {
					continue
				}
				affected[module] = true
				changed = true
				break
			}
		}
	}
	return affected
}

func mergeIncrementalFunctionHashes(previous *incrementalWebBuildState, current map[string][32]byte, changedModules map[string]bool) map[string][32]byte {
	out := make(map[string][32]byte, len(current))
	if previous != nil {
		modulesByFunction := make(map[string]string)
		if previous.checked != nil {
			for _, fn := range previous.checked.Funcs {
				modulesByFunction[fn.Name] = fn.Module
			}
		}
		for name, digest := range previous.functionHashes {
			if !changedModules[modulesByFunction[name]] {
				out[name] = digest
			}
		}
	}
	for name, digest := range current {
		out[name] = digest
	}
	return out
}

func incrementalChangedFunctions(previous *incrementalWebBuildState, current map[string][32]byte) map[string]bool {
	out := make(map[string]bool, len(current))
	for name, digest := range current {
		if previous == nil || previous.functionHashes[name] != digest {
			out[name] = true
		}
	}
	return out
}

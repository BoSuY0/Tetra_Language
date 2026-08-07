package compiler

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"tetra_language/compiler/internal/backend/wasm32_web"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
	ctarget "tetra_language/compiler/target"
)

// IncrementalBuildSession owns verified in-process build artifacts. It is
// intentionally explicit and bounded to one caller instead of introducing a
// process-global cache with invisible lifetime or cross-project aliasing.
type IncrementalBuildSession struct {
	mu      sync.Mutex
	entries map[string]incrementalWebEntry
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

type incrementalWebBuildState struct {
	lowering        *lower.ProgramResult
	memory          *memorypipeline.State
	checked         *semantics.CheckedProgram
	functionHashes  map[string][32]byte
	validationCache *validation.AllocationSummaryCache
	moduleHashes    map[string][32]byte
	publicHashes    map[string]string
}

func NewIncrementalBuildSession() *IncrementalBuildSession {
	return &IncrementalBuildSession{entries: make(map[string]incrementalWebEntry)}
}

func (s *IncrementalBuildSession) BuildFileWithStatsOpt(
	inputPath, outputPath, target string,
	opt BuildOptions,
) (*BuildStats, error) {
	if s == nil {
		return nil, fmt.Errorf("compiler: nil incremental build session")
	}
	if target != "wasm32-web" {
		return BuildFileWithStatsOpt(inputPath, outputPath, target, opt)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	key, hashes, names, err := incrementalWebIdentity(inputPath, target, opt)
	if err != nil {
		return nil, fmt.Errorf("incremental identity: %w", err)
	}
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

func incrementalWebIdentity(inputPath, target string, opt BuildOptions) (string, map[string][32]byte, []string, error) {
	abs, err := filepath.Abs(inputPath)
	if err != nil {
		return "", nil, nil, err
	}
	world, err := loadWorldForBuild(abs, opt)
	if err != nil {
		return "", nil, nil, err
	}
	hashes := make(map[string][32]byte, len(world.ByModule))
	names := make([]string, 0, len(world.ByModule))
	for name, file := range world.ByModule {
		if file == nil {
			return "", nil, nil, fmt.Errorf("compiler: incremental module %q has no source", name)
		}
		hashes[name] = sha256.Sum256(file.Src)
		names = append(names, name)
	}
	sort.Strings(names)
	encodedOpt, err := json.Marshal(opt)
	if err != nil {
		return "", nil, nil, err
	}
	identity := sha256.Sum256(append(append([]byte(abs+"\x00"+target+"\x00"), encodedOpt...), byte(0)))
	return fmt.Sprintf("%x", identity), hashes, names, nil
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
	checkOptions := semantics.CheckOptions{RequireMain: !opt.InterfaceOnly}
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
		checked, err = semantics.CheckWorldOpt(world, semantics.CheckOptions{RequireMain: !opt.InterfaceOnly})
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
	for _, module := range modules {
		if changed[module] {
			stats.CompiledModules = append(stats.CompiledModules, module)
		} else {
			stats.CacheHits = append(stats.CacheHits, module)
		}
	}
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
	var releaseReachable map[string]bool
	if opt.ReleaseOptimize && opt.Emit == EmitExe {
		releaseReachable = releaseReachableFunctionNames(loweringResult.Program)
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

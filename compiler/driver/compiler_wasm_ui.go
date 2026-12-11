package driver

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"tetra_language/compiler/codegen/backend/linux_x32"
	"tetra_language/compiler/codegen/backend/linux_x64"
	"tetra_language/compiler/codegen/backend/linux_x86"
	"tetra_language/compiler/codegen/backend/macos_x64"
	"tetra_language/compiler/codegen/backend/wasm32_wasi"
	"tetra_language/compiler/codegen/backend/wasm32_web"
	"tetra_language/compiler/codegen/backend/windows_x64"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/driver/buildwasm"
	"tetra_language/compiler/driver/cache"
	"tetra_language/compiler/driver/version"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
	ctarget "tetra_language/compiler/target"
	"time"
)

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

func webSemanticsCheckOptions(requireMain bool) semantics.CheckOptions {
	options := semanticsCheckOptionsForTarget(requireMain, "wasm32-web")
	options.RenderCaps = wasm32_web.ShaderTargetCaps()
	return options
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
	checked, err := semantics.CheckWorldOpt(world, webSemanticsCheckOptions(!opt.InterfaceOnly))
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
	wasmBytes, err := wasm32_web.LinkObjectWithShaders(obj, checked.RenderIR)
	if err != nil {
		return nil, err
	}
	finishPhase("link")
	set, err := linkedWASMWebArtifacts(
		outputPath, obj, wasmBytes, checked.SurfaceApp != nil, surfaceV2SupportRuntimeUsed,
	)
	if err != nil {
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
	set.StateSlots = stats.SurfaceStateSlots
	set.StateSchema = stats.SurfaceStateSchemaSHA256
	set.ActionCount = stats.SurfaceActionCount
	set.ActionSchema = stats.SurfaceActionSchemaSHA256
	if err := publishWASMWebArtifactSetWithRename(set, os.Rename); err != nil {
		return nil, err
	}
	finishPhase("publish")
	return stats, nil
}

// PublishLinkedWASMWeb writes the standard browser artifacts for a linked module.
func PublishLinkedWASMWeb(output string, obj *wasm32_web.Object, app []byte) error {
	set, err := linkedWASMWebArtifacts(output, obj, app, false, wasm32_web.TextRuntimeRequired(obj))
	if err != nil {
		return err
	}
	return publishWASMWebArtifactSetWithRename(set, os.Rename)
}

func linkedWASMWebArtifacts(
	output string, obj *wasm32_web.Object, app []byte, surfaceApp, textRuntime bool,
) (wasmWebArtifactSet, error) {
	set := wasmWebArtifactSet{
		OutputPath: output, App: app, Loader: wasm32_web.LoaderModule(filepath.Base(output)),
		HasTextRuntime: textRuntime,
	}
	if textRuntime {
		var err error
		set.TextRuntime, err = wasm32_web.VerifiedTextRuntimeModule()
		if err != nil {
			return set, err
		}
	}
	usesBrowserHost := wasm32_web.HasSurfaceFrameLoop(obj) || wasm32_web.HasSurfaceDispatch(obj)
	if surfaceApp || usesBrowserHost {
		set.HasSurfacePage = true
		set.SurfacePage = wasm32_web.SurfaceHTMLPage(
			filepath.Base(output), filepath.Base(wasmWebLoaderPath(output)),
		)
		if usesBrowserHost {
			set.SurfacePagePath = surfaceLaunchPagePath(output, set.SurfacePage)
		}
	}
	return set, nil
}

func wasmWebLoaderPath(outputPath string) string {
	return buildwasm.WebLoaderPath(outputPath)
}

const wasmWebGenerationManifestSchema = "tetra.wasm-web-generation.v1"

type wasmWebArtifactSet struct {
	OutputPath      string
	App             []byte
	Loader          []byte
	TextRuntime     []byte
	HasTextRuntime  bool
	SurfacePage     []byte
	SurfacePagePath string
	HasSurfacePage  bool
	StateSlots      int
	StateSchema     string
	ActionCount     int
	ActionSchema    string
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

// Use index.html in a dedicated output folder without replacing a hand-written entry page.
func surfaceLaunchPagePath(outputPath string, page []byte) string {
	index := filepath.Join(filepath.Dir(outputPath), "index.html")
	if filepath.Clean(outputPath) != index {
		info, err := os.Lstat(index)
		if os.IsNotExist(err) {
			return index
		}
		if err == nil && info.Mode().IsRegular() && info.Size() == int64(len(page)) {
			if content, err := os.ReadFile(index); err == nil && bytes.Equal(content, page) {
				return index
			}
		}
	}
	return wasmWebSurfacePagePath(outputPath)
}

func (set wasmWebArtifactSet) pagePath() string {
	if set.SurfacePagePath != "" {
		return set.SurfacePagePath
	}
	return wasmWebSurfacePagePath(set.OutputPath)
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
			File:   filepath.Base(set.pagePath()),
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
			path:    set.pagePath(),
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

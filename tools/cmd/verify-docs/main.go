package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
)

type manifest struct {
	Targets []struct {
		Triple string `json:"triple"`
	} `json:"targets"`
	Builtins []struct {
		Name         string `json:"name"`
		UnsafePolicy string `json:"unsafe_policy"`
	} `json:"builtins"`
	RuntimeABI struct {
		ActorsSupportedTargets   []string `json:"actors_supported_targets"`
		ActorsRequiredSymbols    []string `json:"actors_required_symbols"`
		TimeRequiredSymbols      []string `json:"time_required_symbols"`
		SurfaceRequiredSymbols   []string `json:"surface_required_symbols"`
		ActorsProgramGlueSymbols []string `json:"actors_program_glue_symbols"`
	} `json:"runtime_abi"`
	Features []featureManifest `json:"features"`
}

type featureManifest struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Status    string   `json:"status"`
	Since     string   `json:"since,omitempty"`
	Scope     string   `json:"scope"`
	Stability string   `json:"stability"`
	Docs      []string `json:"docs"`
}

func main() {
	manifestPath := flag.String("manifest", "docs/generated/manifest.json", "path to generated manifest json")
	flag.Parse()

	data, err := os.ReadFile(*manifestPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	var errs []string
	checkContains := func(path string, required []string) {
		b, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", path, err))
			return
		}
		s := string(b)
		for _, r := range required {
			if !strings.Contains(s, r) {
				errs = append(errs, fmt.Sprintf("%s: missing %q", path, r))
			}
		}
	}

	// Specs must mention supported targets and runtime ABI surface.
	checkContains("docs/spec/actors.md", m.RuntimeABI.ActorsSupportedTargets)
	runtimeSymbols := append([]string(nil), m.RuntimeABI.ActorsRequiredSymbols...)
	runtimeSymbols = append(runtimeSymbols, m.RuntimeABI.TimeRequiredSymbols...)
	runtimeSymbols = append(runtimeSymbols, m.RuntimeABI.SurfaceRequiredSymbols...)
	runtimeSymbols = append(runtimeSymbols, m.RuntimeABI.ActorsProgramGlueSymbols...)
	checkContains("docs/spec/runtime_abi.md", runtimeSymbols)

	// Unsafe spec must list all builtins that require unsafe (always/conditional).
	var unsafeBuiltins []string
	for _, b := range m.Builtins {
		if b.UnsafePolicy == "always" || b.UnsafePolicy == "conditional" {
			unsafeBuiltins = append(unsafeBuiltins, b.Name)
		}
	}
	checkContains("docs/spec/unsafe.md", unsafeBuiltins)

	// CLI should advertise the same target triples (minimum parity).
	var triples []string
	for _, t := range m.Targets {
		if t.Triple != "" {
			triples = append(triples, t.Triple)
		}
	}
	checkContains(filepath.FromSlash("cli/cmd/tetra/main.go"), triples)

	stableModulePaths := currentStableModulePaths()
	experimentalModulePaths := currentExperimentalModulePaths()
	if err := verifyStdlibModulePaths(stableModulePaths, experimentalModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyStableModuleDocs(stableModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyDoctestBlocks([]string{"README.md", "docs/spec/flow_syntax_mvp.md", "docs/spec/ui_v1.md"}); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifySpecCodeBlocks(currentSpecMarkdownPaths()); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyRequiredDoctestBlocks(stableModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyStableModuleDoctestCoverage(stableModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyStableModuleExamples(stableModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyStableExamplesDoNotImportExperimental(stableModuleExamplePaths(stableModulePaths)); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyStableModuleEffectsMetadata(stableModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyExperimentalModuleMirrors(experimentalModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyStdlibGuide(filepath.FromSlash("docs/user/standard_library_guide.md"), stableModulePaths, experimentalModulePaths); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyEpic14ExampleIndex(filepath.FromSlash("docs/user/examples_index.md")); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyReleaseTruthDocs(currentReleaseTruthDocPaths()); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifySurfaceReleaseDocs(surfaceReleaseDocPaths()); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyFeatureRegistry(m.Features); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyWASMBackendPlan("docs/backend/wasm_backend_plan.md", ctarget.WASMTriples()); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyNetworkingRuntimeBoundaryDocs(defaultNetworkingRuntimeBoundaryDocPaths()); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyMemoryProductionContractDocs(defaultMemoryProductionContractDocPaths()); err != nil {
		errs = append(errs, err.Error())
	}
	if err := verifyMemoryIslandProductionDocs(defaultMemoryIslandProductionDocPaths()); err != nil {
		errs = append(errs, err.Error())
	}

	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "verify-docs:", e)
		}
		os.Exit(1)
	}
}

func verifyWASMBackendPlan(path string, plannedTargets []string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	text := string(raw)
	required := []string{
		"Status: current",
		"Phase 0: Target contract",
		"Phase 1: WASM IR emitter",
		"Phase 2: WASI runner",
		"Phase 3: Web runtime",
		"Phase 4: v1.0 release gate",
		"go run ./tools/cmd/validate-targets",
		"bash scripts/release/v1_0/gate.sh",
		"wasmtime",
		"browser automation",
	}
	for _, target := range plannedTargets {
		required = append(required, "`"+target+"`")
		required = append(required, "./tetra smoke --target "+target+" --run=false")
	}
	for _, want := range required {
		if !strings.Contains(text, want) {
			return fmt.Errorf("%s: missing %q", path, want)
		}
	}
	return nil
}

type memoryProductionContractDocPaths struct {
	RuntimeABI             string
	Ownership              string
	Unsafe                 string
	Capabilities           string
	Stdlib                 string
	StdlibGuide            string
	CoreMemory             string
	TargetCapabilityMatrix string
	MemoryCostModel        string
	MemoryFuzzOracle       string
	MemoryProductionFinal  string
	MemoryProductionMap    string
	MemoryProductionClaims string
}

type memoryIslandProductionDocPaths struct {
	CurrentSurface         string
	ReleaseScope           string
	ReleasePackageWorkflow string
	ClaimTiers             string
	FinalAudit             string
}

type memoryProductionContractRequirement struct {
	Name     string
	Path     string
	Required []string
}

func defaultMemoryProductionContractDocPaths() memoryProductionContractDocPaths {
	return memoryProductionContractDocPaths{
		RuntimeABI:             filepath.FromSlash("docs/spec/runtime_abi.md"),
		Ownership:              filepath.FromSlash("docs/spec/ownership_v1.md"),
		Unsafe:                 filepath.FromSlash("docs/spec/unsafe.md"),
		Capabilities:           filepath.FromSlash("docs/spec/capabilities.md"),
		Stdlib:                 filepath.FromSlash("docs/spec/stdlib.md"),
		StdlibGuide:            filepath.FromSlash("docs/user/standard_library_guide.md"),
		CoreMemory:             filepath.FromSlash("lib/core/memory.tetra"),
		TargetCapabilityMatrix: filepath.FromSlash("docs/audits/memory-target-capability-matrix.md"),
		MemoryCostModel:        filepath.FromSlash("docs/design/memory_cost_model.md"),
		MemoryFuzzOracle:       filepath.FromSlash("docs/audits/memory-fuzz-oracle-v1.md"),
		MemoryProductionFinal:  filepath.FromSlash("docs/audits/memory-production-core-v1-final.md"),
		MemoryProductionMap:    filepath.FromSlash("docs/audits/memory-production-core-v1-artifact-map.md"),
		MemoryProductionClaims: filepath.FromSlash("docs/audits/memory-production-core-v1-nonclaims.md"),
	}
}

func defaultMemoryIslandProductionDocPaths() memoryIslandProductionDocPaths {
	return memoryIslandProductionDocPaths{
		CurrentSurface:         filepath.FromSlash("docs/spec/current_supported_surface.md"),
		ReleaseScope:           filepath.FromSlash("docs/release/post_v0_4_linux_x64_memory_parallel_ui_scope.md"),
		ReleasePackageWorkflow: filepath.FromSlash(".github/workflows/release-packages.yml"),
		ClaimTiers:             filepath.FromSlash("docs/audits/memory-islands-production-claim-tiers.md"),
		FinalAudit:             filepath.FromSlash("docs/audits/tetra-memory-islands-production-final.md"),
	}
}

func memoryProductionContractRequirements(paths memoryProductionContractDocPaths) []memoryProductionContractRequirement {
	return []memoryProductionContractRequirement{
		{
			Name: "runtime ABI",
			Path: paths.RuntimeABI,
			Required: []string{
				"Linux-x64 Memory Production ABI",
				"`core.alloc_bytes(size: i32) -> ptr`",
				"`core.cap_mem() -> cap.mem`",
				"`core.ptr_add(ptr, offset: i32, mem: cap.mem) -> ptr`",
				"`core.load_u8(ptr, mem: cap.mem) -> u8`",
				"`core.store_u8(ptr, value: u8, mem: cap.mem) -> u8`",
				"invalid allocation sizes",
				"allocator failure semantics",
				"runtime bounds diagnostics",
				"negative `core.ptr_add` offsets",
				"allocation-base `core.ptr_add` upper bounds",
				"allocation-base `core.store_i32` width bounds",
				"allocation-base `core.store_ptr` width bounds",
				"negative `memcpy_u8` and `memset_u8` lengths",
				"no cross-target memory production claim",
			},
		},
		{
			Name: "ownership",
			Path: paths.Ownership,
			Required: []string{
				"Memory Production Extension",
				"heap, slices, structs, closures",
				"borrow escape",
				"actor/task transfer",
				"conservative rejection",
				"`TETRA2101`",
				"`TETRA2102`",
			},
		},
		{
			Name: "unsafe",
			Path: paths.Unsafe,
			Required: []string{
				"Memory Production Contract Boundary",
				"`cap.mem` authorizes the raw operation",
				"does not prove pointer validity or bounds",
				"runtime bounds diagnostics",
				"negative `core.ptr_add` offsets",
				"allocation-base `core.ptr_add` upper bounds",
				"allocation-base `core.store_i32` width bounds",
				"allocation-base `core.store_ptr` width bounds",
				"`memcpy_u8`",
				"`memset_u8`",
				"negative `memcpy_u8` and `memset_u8` lengths",
				"invalid allocation sizes",
			},
		},
		{
			Name: "capabilities",
			Path: paths.Capabilities,
			Required: []string{
				"Memory Production Boundary",
				"`cap.mem` is permission, not provenance",
				"raw memory access",
				"runtime bounds diagnostics",
				"pointer validity",
			},
		},
		{
			Name: "stdlib",
			Path: paths.Stdlib,
			Required: []string{
				"`lib.core.memory` Production Boundary",
				"`memcpy_u8`",
				"`memset_u8`",
				"does not allocate",
				"does not perform bounds checks",
				"Memory Production Core",
			},
		},
		{
			Name: "stdlib guide",
			Path: paths.StdlibGuide,
			Required: []string{
				"Writing Raw Memory Safely",
				"`cap.mem` is not ownership",
				"check sizes before calling",
				"Memory Production Core",
				"runtime bounds diagnostics",
				"negative `core.ptr_add` offsets",
				"allocation-base `core.ptr_add` upper bounds",
				"allocation-base `core.store_i32` width bounds",
				"allocation-base `core.store_ptr` width bounds",
				"negative `memcpy_u8` and `memset_u8` lengths",
			},
		},
		{
			Name: "core memory module",
			Path: paths.CoreMemory,
			Required: []string{
				"Memory Production Core boundary",
				"`cap.mem` authorizes raw byte access",
				"caller owns pointer validity and bounds",
				"func memset_u8",
				"func memcpy_u8",
			},
		},
		{
			Name: "target capability matrix",
			Path: paths.TargetCapabilityMatrix,
			Required: []string{
				"Target | Build | Lower | Run | Raw diagnostics | Region lowering | Alignment semantics | Claim level",
				"| linux-x64 | yes | yes | yes | yes | yes/partial | yes | production/host_runtime |",
				"| linux-x86 | yes | yes | no/host-dependent | partial | partial | partial | build_lower_only |",
				"| linux-x32 | yes | yes | no/host-dependent | partial | partial | special | build_lower_only |",
				"| macos-x64 | yes | yes | host-required | host-required | host-required | host-required | build_lower_only unless run |",
				"| windows-x64 | yes | yes | host-required | host-required | host-required | host-required | build_lower_only unless run |",
				"| wasm32-wasi | yes | yes | runner-smoke if available | safe-only | limited | wasm rules | artifact/runtime tiered |",
				"| wasm32-web | yes | yes | browser-smoke if available | safe-only | limited | wasm rules | artifact/runtime tiered |",
				"no cross-target memory production claim without target evidence",
			},
		},
		{
			Name: "memory cost model",
			Path: paths.MemoryCostModel,
			Required: []string{
				"Memory Cost Model",
				"zero_cost_proven",
				"dynamic_check_required",
				"instrumentation_only",
				"unsupported_rejected",
				"conservative_fallback",
				"normal build does not run heavy validators at runtime",
				"report generation is optional and artifact-only",
				"unsafe_unknown may be checked, trapped, or conservative, but never optimized as trusted",
				"`cost_class`",
				"`normal_build_check`",
			},
		},
		{
			Name: "memory fuzz oracle",
			Path: paths.MemoryFuzzOracle,
			Required: []string{
				"Memory Fuzz Oracle v1",
				"tetra.memory-fuzz.oracle.v1",
				"checker reject expected",
				"runtime trap expected",
				"compiled output equals interpreter/reference expected",
				"compiler crash is bug",
				"miscompile is bug",
				"unsafe_unknown optimized as safe is bug",
				"report validation failure is bug",
				"Tier 1 short CI smoke",
				"Tier 2 nightly fuzz",
				"Tier 3 release-blocking focused memory fuzz",
				"no safe metadata mutation",
				"no borrowed escape",
				"no unsafe_unknown -> safe_known",
				"no removed bounds check without proof id",
				"no stack/region storage if escape exists",
				"reports validate against MemoryFactGraph",
				"reports/memory-fuzz-short",
			},
		},
		{
			Name: "memory production final audit",
			Path: paths.MemoryProductionFinal,
			Required: []string{
				"Memory Production Core v1 Final Audit",
				"MPC-0",
				"MPC-16",
				"implemented",
				"implemented_narrow",
				"validated",
				"conservative",
				"rejected",
				"future",
				"explicit_non_goal",
				"MemoryFactGraph",
				"reports are projections",
				"docs/audits/memory-production-core-v1-artifact-map.md",
				"docs/audits/memory-production-core-v1-nonclaims.md",
			},
		},
		{
			Name: "memory production artifact map",
			Path: paths.MemoryProductionMap,
			Required: []string{
				"Memory Production Core v1 Artifact Map",
				"reports/memory-production-core-v1/test-all-quick",
				"summary.json",
				"summary.md",
				"scripts/ci/test-all.sh --quick --keep-going",
				"reports/memory-fuzz-short/mpc15/memory-fuzz-oracle.json",
				"reports/memory-production-core-v1/mpc8/memory-production-linux-x64.json",
				"reports/memory-production-core-v1/mpc9/memory-production-linux-x64.json",
			},
		},
		{
			Name: "memory production nonclaims",
			Path: paths.MemoryProductionClaims,
			Required: []string{
				"Memory Production Core v1 Nonclaims",
				"perfect memory in all possible programs",
				"full Rust-like borrow checker parity",
				"full FFI lifetime system",
				"safety for arbitrary unsafe external pointers",
				"full derived-pointer provenance for every raw address",
				"full production actor runtime",
				"full target runtime parity",
				"fastest language",
				"official benchmark result",
			},
		},
	}
}

func memoryIslandProductionRequirements(paths memoryIslandProductionDocPaths) []memoryProductionContractRequirement {
	return []memoryProductionContractRequirement{
		{
			Name: "current supported surface memory island claim tier",
			Path: paths.CurrentSurface,
			Required: []string{
				"Memory + IslandKernel evidence tier",
				"`validate-island-proof`",
				"`scripts/release/post_v0_4/memory-production-linux-x64-smoke.sh`",
				"Linux-x64 release evidence",
				"no cross-target memory production claim",
				"not a full formal proof",
				"not arbitrary unsafe external pointer safety",
			},
		},
		{
			Name: "post-v0.4 release scope memory island artifacts",
			Path: paths.ReleaseScope,
			Required: []string{
				"`memory-island-proof-gate.sh`",
				"`go run ./tools/cmd/validate-island-proof --report <dir>/island-proof/island-proof.json`",
				"`island-proof/island-proof.json`",
				"`island-proof/memory-report.json`",
				"`island-proof/island-sanitizer.json`",
				"`island-proof/proof-artifact.json`",
				"`memory-leak-soak/memory-leak-soak.json`",
				"`memory-runtime-latency/memory-runtime-latency.json`",
				"`memory-fuzz-tier1/memory-fuzz-oracle.json`",
				"`artifact-hashes.json`",
				"not a full formal proof",
			},
		},
		{
			Name: "release package notes memory island artifacts",
			Path: paths.ReleasePackageWorkflow,
			Required: []string{
				"memory-production-linux-x64.json",
				"island-proof/island-proof.json",
				"memory-leak-soak/memory-leak-soak.json",
				"memory-runtime-latency/memory-runtime-latency.json",
				"memory-fuzz-tier1/memory-fuzz-oracle.json",
				"artifact-hashes.json",
				"No full formal proof",
			},
		},
		{
			Name: "memory island claim tiers",
			Path: paths.ClaimTiers,
			Required: []string{
				"Memory + IslandKernel Production Claim Tiers",
				"tetra.memory.release-manifest.v1",
				"tetra.island.proof.v1",
				"tetra.memory.leak-soak.v1",
				"tetra.memory.runtime-latency.v1",
				"validate-island-proof evidence",
				"validator-backed release evidence",
				"model-only IslandKernel decisions",
				"Linux-x64",
				"not a full formal proof",
				"no target parity",
				"no arbitrary unsafe external pointer safety",
			},
		},
		{
			Name: "memory island final audit",
			Path: paths.FinalAudit,
			Required: []string{
				"Tetra Memory + IslandKernel Production Final Audit",
				"Status: achieved",
				"Live repo with .git: yes",
				"Git HEAD:",
				"`MEM-ISLAND-P14` excluded",
				"DOD-01",
				"DOD-02",
				"DOD-03",
				"DOD-04",
				"DOD-05",
				"DOD-06",
				"DOD-07",
				"DOD-08",
				"DOD-09",
				"DOD-10",
				"DOD-11",
				"DOD-12",
				"DOD-13",
				"DOD-14",
				"DOD-15",
				"DOD-16",
				"DOD-17",
				"DOD-18",
				"DOD-19",
				"DOD-20",
				"DOD-21",
				"DOD-22",
				"DOD-23",
				"reports/memory-islands-production/final-linux-x64/memory-production-linux-x64.json",
				"reports/memory-islands-production/final-linux-x64/memory-release-manifest.json",
				"reports/memory-islands-production/final-linux-x64/artifact-hashes.json",
				"reports/memory-islands-production/final-linux-x64/island-proof/island-proof.json",
				"reports/memory-islands-production/final-linux-x64/memory-leak-soak/memory-leak-soak.json",
				"reports/memory-islands-production/final-linux-x64/memory-runtime-latency/memory-runtime-latency.json",
				"reports/memory-islands-production/final-linux-x64/memory-fuzz-tier1/memory-fuzz-oracle.json",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final go test ./compiler/internal/islandkernel ./compiler/internal/memoryfacts ./compiler/internal/plir ./compiler/internal/validation ./compiler/internal/allocplan ./compiler/internal/lower -count=1",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final go test ./tools/cmd/validate-memory-report ./tools/cmd/validate-memory-correlation ./tools/cmd/validate-memory-production ./tools/cmd/validate-island-proof -count=1",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final go test ./compiler/... ./cli/... ./tools/... -count=1",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final bash scripts/ci/test.sh",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final bash scripts/release/post_v0_4/memory-production-linux-x64-smoke.sh --report-dir reports/memory-islands-production/final-linux-x64",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final bash scripts/dev/fuzz-nightly.sh --short --out-dir reports/memory-islands-production/fuzz-short",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json",
				"GOTELEMETRY=off GOCACHE=$(pwd)/.cache/go-build-memory-islands-final go run ./tools/cmd/validate-manifest --manifest docs/generated/manifest.json",
				"git diff --check",
				"graphify update .",
				"not a full formal proof",
				"no target parity",
				"no arbitrary unsafe external pointer safety",
				"no runtime-wide memory safety",
				"no official benchmark result",
			},
		},
	}
}

func verifyMemoryProductionContractDocs(paths memoryProductionContractDocPaths) error {
	var errs []string
	for _, requirement := range memoryProductionContractRequirements(paths) {
		raw, err := os.ReadFile(requirement.Path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", requirement.Path, err))
			continue
		}
		text := string(raw)
		for _, want := range requirement.Required {
			if !strings.Contains(text, want) {
				errs = append(errs, fmt.Sprintf("%s: missing %q for %s memory production contract", requirement.Path, want, requirement.Name))
			}
		}
		if requirement.Path != paths.MemoryProductionClaims {
			for _, claim := range forbiddenPublicPerformanceClaims(text) {
				errs = append(errs, fmt.Sprintf("%s: forbidden %s claim in %s memory production contract", requirement.Path, claim, requirement.Name))
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func verifyMemoryIslandProductionDocs(paths memoryIslandProductionDocPaths) error {
	var errs []string
	for _, requirement := range memoryIslandProductionRequirements(paths) {
		raw, err := os.ReadFile(requirement.Path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", requirement.Path, err))
			continue
		}
		text := string(raw)
		for _, want := range requirement.Required {
			if !strings.Contains(text, want) {
				errs = append(errs, fmt.Sprintf("%s: missing %q for %s memory island production docs", requirement.Path, want, requirement.Name))
			}
		}
		for _, claim := range forbiddenPublicPerformanceClaims(text) {
			errs = append(errs, fmt.Sprintf("%s: forbidden %s claim in %s memory island production docs", requirement.Path, claim, requirement.Name))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func forbiddenPublicPerformanceClaims(text string) []string {
	lower := strings.ToLower(text)
	var claims []string
	for _, phrase := range []string{
		"fastest language",
		"fastest-language",
		"official benchmark result",
		"official benchmark",
		"official techempower result",
		"official techempower",
		"target parity",
		"target-parity",
		"zero-cost performance",
		"zero cost performance",
		"memory 100%",
		"memory 100 percent",
		"perfect memory",
		"leak-free",
		"leak free",
		"islandkernel complete",
		"islandkernel is complete",
		"island kernel complete",
		"island kernel is complete",
		"full islandkernel",
		"full island kernel",
		"full formal proof",
		"cross-target memory production",
		"cross target memory production",
		"runtime-wide memory safety",
		"runtime wide memory safety",
		"arbitrary unsafe pointer safety",
		"arbitrary external pointer safety",
	} {
		searchFrom := 0
		for {
			index := strings.Index(lower[searchFrom:], phrase)
			if index < 0 {
				break
			}
			absolute := searchFrom + index
			if !explicitNonClaimContext(sentenceAround(lower, absolute, len(phrase), 640)) {
				claims = append(claims, phrase)
			}
			searchFrom = absolute + len(phrase)
		}
	}
	sort.Strings(claims)
	return compactStrings(claims)
}

func excerptAround(text string, index int, length int, radius int) string {
	start := index - radius
	if start < 0 {
		start = 0
	}
	end := index + length + radius
	if end > len(text) {
		end = len(text)
	}
	return text[start:end]
}

func sentenceAround(text string, index int, length int, maxSide int) string {
	start := index
	for start > 0 && !sentenceBoundary(text, start-1) {
		start--
		if index-start >= maxSide {
			break
		}
	}
	end := index + length
	for end < len(text) && !sentenceBoundary(text, end) {
		end++
		if end-(index+length) >= maxSide {
			break
		}
	}
	if end < len(text) && sentenceBoundary(text, end) {
		end++
	}
	return text[start:end]
}

func sentenceBoundary(text string, index int) bool {
	if index < 0 || index >= len(text) || !strings.ContainsRune(".!?", rune(text[index])) {
		return false
	}
	return strings.Count(text[:index], "`")%2 == 0
}

func explicitNonClaimContext(lower string) bool {
	normalized := strings.NewReplacer(`"`, "", "`", "", "'", "").Replace(lower)
	for _, marker := range []string{
		"does not claim",
		"do not claim",
		"does not prove",
		"do not prove",
		"does not promote",
		"do not promote",
		"must not use",
		"not an official",
		"not a fastest",
		"not fastest",
		"not target parity",
		"not arbitrary unsafe",
		"not arbitrary external",
		"not runtime-wide",
		"not runtime wide",
		"not a benchmark",
		"not a full",
		"not full",
		"not a runtime measurement",
		"not complete",
		"not leak-free",
		"not leak free",
		"not memory 100",
		"no official",
		"no fastest",
		"no target parity",
		"no cross-target",
		"no cross target",
		"no arbitrary unsafe",
		"no arbitrary external",
		"no runtime-wide",
		"no runtime wide",
		"no leak-free",
		"no leak free",
		"no memory 100",
		"no broad memory",
		"no full",
		"makes no",
		"model-only",
		"model only",
		"without an official",
		"without official",
		"forbid",
		"forbidden",
		"non-claim",
		"nonclaim",
	} {
		if strings.Contains(lower, marker) || strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func compactStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := values[:0]
	var previous string
	for _, value := range values {
		if value == previous {
			continue
		}
		out = append(out, value)
		previous = value
	}
	return out
}

type networkingRuntimeBoundaryDocPaths struct {
	CurrentSurface string
	Stdlib         string
	StdlibGuide    string
	CoreNet        string
	CoreNetworking string
}

type networkingRuntimeBoundaryRequirement struct {
	Name     string
	Path     string
	Required []string
}

func defaultNetworkingRuntimeBoundaryDocPaths() networkingRuntimeBoundaryDocPaths {
	return networkingRuntimeBoundaryDocPaths{
		CurrentSurface: filepath.FromSlash("docs/spec/current_supported_surface.md"),
		Stdlib:         filepath.FromSlash("docs/spec/stdlib.md"),
		StdlibGuide:    filepath.FromSlash("docs/user/standard_library_guide.md"),
		CoreNet:        filepath.FromSlash("lib/core/net.tetra"),
		CoreNetworking: filepath.FromSlash("lib/core/networking.tetra"),
	}
}

func networkingRuntimeBoundaryRequirements(paths networkingRuntimeBoundaryDocPaths) []networkingRuntimeBoundaryRequirement {
	return []networkingRuntimeBoundaryRequirement{
		{
			Name: "current supported surface",
			Path: paths.CurrentSurface,
			Required: []string{
				"TechEmpower-compatible web stack",
				"no production HTTP server, full HTTP header/body",
				"parser, full event-loop abstraction, io_uring path, per-core worker runtime",
				"`lib.core.net` now provides executable linux-x64 TCP socket",
				"open/bind/connect/listen/accept/read/recv/write/send/nonblocking/close helpers",
				"`SO_REUSEPORT` and `TCP_NODELAY` helpers",
				"plus epoll",
				"create/add-read/add-read-write/mod-read/mod-read-write/delete/wait-one",
				"wait-one-into readiness flag helpers",
				"`SOCK_NONBLOCK`/`SOCK_CLOEXEC`",
				"`EPOLLIN`/`EPOLLOUT`/`EPOLLERR`/`EPOLLHUP` predicates",
				"`lib.core.http` now provides",
				"executable HTTP/1.1 String and byte-buffer",
				"request-line routing, byte-buffer request-head framing",
				"response byte-buffer helpers",
				"`lib.core.json` provides executable JSON",
				"`lib.core.postgres`",
				"wire-frame byte-buffer helpers",
				"Parse/Bind/Describe/Execute/Sync",
				"RowDescription/DataRow/CommandComplete/ReadyForQuery",
				"`lib.core.net` event-loop/socket-option expansion",
			},
		},
		{
			Name: "core net module",
			Path: paths.CoreNet,
			Required: []string{
				"Stable core Linux TCP networking helpers",
				"Runtime boundary: real linux-x64 TCP socket client/server helpers",
				"socket/bind/connect/listen/accept4/read/recv/write/send/epoll/fcntl/setsockopt/close syscalls",
				"event-loop abstractions",
				"outside this current surface",
			},
		},
		{
			Name: "stdlib spec",
			Path: paths.Stdlib,
			Required: []string{
				"`lib.core.net`",
				"`lib.core.net` is a stable capability-bound Linux TCP socket client/server I/O slice",
				"open/bind/connect/listen/accept/read/recv/write/send/nonblocking/close",
				"`SO_REUSEPORT` and `TCP_NODELAY` helpers",
				"plus epoll",
				"create/add-read/add-read-write/mod-read/mod-read-write/delete/wait-one",
				"wait-one-into readiness flag helpers",
				"`SOCK_NONBLOCK`/`SOCK_CLOEXEC`",
				"`EPOLLIN`/`EPOLLOUT`/`EPOLLERR`/`EPOLLHUP` predicates",
				"Full event-loop abstractions",
				"`lib.core.networking` Runtime Boundary",
				"`lib.core.networking` remains endpoint policy only",
				"`lib.core.http`",
				"`lib.core.json`",
				"`lib.core.postgres`",
				"PostgreSQL wire-frame helper module",
				"`func write_simple_query(dst: inout []u8, query: String) -> Int`",
				"`func write_parse(dst: inout []u8, statement: String, query: String, param_type_oids: []i32) -> Int`",
				"`func write_bind_text_2(dst: inout []u8, portal: String, statement: String, value0: String, value1: String) -> Int`",
				"`func data_row_i32_at(payload: []u8, start: Int, column_index: Int) -> Int`",
				"`func command_complete_affected_rows(payload: []u8, start: Int, payload_len: Int) -> Int`",
				"HTTP/1.1 String and byte-buffer request-line routing, byte-buffer request-head framing, and response byte-buffer serialization helpers live in `lib.core.http`",
				"`func route_tech_empower_bytes(request: []u8, request_len: Int) -> Int`",
				"`func request_head_len_bytes(request: []u8, request_len: Int) -> Int`",
				"not an alias for sockets",
				"does not open sockets",
			},
		},
		{
			Name: "stdlib guide",
			Path: paths.StdlibGuide,
			Required: []string{
				"Linux TCP socket client/server I/O helpers",
				"`net.socket_tcp4(io_cap)`",
				"`net.connect_tcp4_loopback(fd, port, io_cap)`",
				"`net.read(fd, buffer, start, count, io_cap)`",
				"`net.recv(fd, buffer, start, count, io_cap)`",
				"`net.send(fd, buffer, start, count, io_cap)`",
				"`net.accept_nonblocking(fd, io_cap)`",
				"`net.set_reuseport(fd, io_cap)`",
				"`net.set_tcp_nodelay(fd, io_cap)`",
				"`net.epoll_ctl_add_read_write(epfd, fd, io_cap)`",
				"`net.epoll_ctl_mod_read(epfd, fd, io_cap)`",
				"`net.epoll_ctl_mod_read_write(epfd, fd, io_cap)`",
				"`net.epoll_ctl_delete(epfd, fd, io_cap)`",
				"`net.epoll_wait_one(epfd, timeout_ms, io_cap)`",
				"`net.epoll_wait_one_into(epfd, event, timeout_ms, io_cap)`",
				"`net.epoll_event_readable(flags)`",
				"`net.epoll_event_hung_up(flags)`",
				"`lib.core.net` is a stable linux-x64 TCP socket client/server I/O slice",
				"Networking Runtime Boundary",
				"`lib.core.networking` remains endpoint policy only",
				"`lib.core.net`",
				"`lib.core.http`",
				"`lib.core.json`",
				"`lib.core.postgres`",
				"PostgreSQL wire-frame byte-buffer helpers",
				"`lib.core.postgres` is a stable executable helper surface",
				"extended-query Parse/Bind/Describe/Execute/Sync",
				"RowDescription/DataRow/CommandComplete/ReadyForQuery",
				"HTTP String and byte-buffer request-line routing, request-head framing, and response byte-buffer helpers",
				"`http.route_tech_empower_bytes(buffer, length)`",
				"`http.request_head_len_bytes(buffer, length)`",
				"TechEmpower-compatible web stack",
			},
		},
		{
			Name: "core networking module",
			Path: paths.CoreNetworking,
			Required: []string{
				"Runtime boundary: endpoint policy only",
				"does not perform socket, TCP, DNS, HTTP request, PostgreSQL, or database I/O",
				"Real socket open/bind/connect/listen/accept/read/recv/write/send/nonblocking/close helpers",
				"SO_REUSEPORT/TCP_NODELAY helpers",
				"epoll add/mod/delete plus wait-one",
				"fd/readiness flag capture and predicates live in",
				"`lib.core.net`",
				"`lib.core.http`",
				"`lib.core.json`",
				"`lib.core.postgres`",
			},
		},
	}
}

func verifyNetworkingRuntimeBoundaryDocs(paths networkingRuntimeBoundaryDocPaths) error {
	var errs []string
	for _, requirement := range networkingRuntimeBoundaryRequirements(paths) {
		raw, err := os.ReadFile(requirement.Path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", requirement.Path, err))
			continue
		}
		text := string(raw)
		for _, want := range requirement.Required {
			if !strings.Contains(text, want) {
				errs = append(errs, fmt.Sprintf("%s: missing %q for %s networking runtime boundary", requirement.Path, want, requirement.Name))
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func verifyFeatureRegistry(features []featureManifest) error {
	if len(features) == 0 {
		return fmt.Errorf("feature registry is required in generated manifest")
	}
	allowedStatus := map[string]bool{
		"current":              true,
		"experimental":         true,
		"release_candidate":    true,
		"unsupported":          true,
		"legacy_compatibility": true,
		"planned":              true,
		"post-v1":              true,
	}
	requiredStatus := map[string]bool{
		"current": false,
		"planned": false,
		"post-v1": false,
	}
	requiredIDs := map[string]string{
		"cli.core":                                "current",
		"language.flow":                           "current",
		"language.generics-mvp":                   "current",
		"language.protocol-conformance-mvp":       "current",
		"language.callable-mvp":                   "current",
		"language.callable-level1":                "current",
		"targets.wasm-artifact-preflight":         "current",
		"stdlib.experimental-mirrors":             "current",
		"language.enum-payload-match":             "current",
		"language.protocol-bound-generics-static": "current",
		"language.ownership-markers-mvp":          "current",
		"language.resource-lifetime-mvp":          "current",
		"actors.task-transfer-safety":             "current",
		"language.lifetime-ssa":                   "current",
		"language.callable-level2":                "current",
		"ui.metadata-v1":                          "current",
		"wasm.runtime-execution":                  "current",
		"actors.distributed-runtime":              "current",
		"ui.native-runtime":                       "current",
		"language.full-v1-guarantees":             "planned",
		"eco.distributed-network":                 "post-v1",
		"language.full-first-class-callables":     "current",
	}
	seen := map[string]string{}
	featureByID := map[string]featureManifest{}
	var currentCount int
	for _, feature := range features {
		if feature.ID == "" {
			return fmt.Errorf("feature registry entry missing id")
		}
		if feature.Name == "" || feature.Scope == "" || feature.Stability == "" {
			return fmt.Errorf("feature %s missing name, scope, or stability", feature.ID)
		}
		if !allowedStatus[feature.Status] {
			return fmt.Errorf("feature %s has invalid status %q", feature.ID, feature.Status)
		}
		if seenStatus, ok := seen[feature.ID]; ok {
			return fmt.Errorf("feature %s is duplicated with statuses %s and %s", feature.ID, seenStatus, feature.Status)
		}
		seen[feature.ID] = feature.Status
		featureByID[feature.ID] = feature
		requiredStatus[feature.Status] = true
		if feature.Status == "current" {
			currentCount++
			if feature.Since == "" {
				return fmt.Errorf("current feature %s missing since", feature.ID)
			}
		}
		if len(feature.Docs) == 0 {
			return fmt.Errorf("feature %s must cite docs", feature.ID)
		}
		for _, doc := range feature.Docs {
			if doc == "" {
				return fmt.Errorf("feature %s has empty doc reference", feature.ID)
			}
			docPath := filepath.ToSlash(doc)
			if filepath.IsAbs(doc) || strings.Contains(docPath, "..") {
				return fmt.Errorf("feature %s has unsafe doc reference %q", feature.ID, doc)
			}
			if !strings.HasPrefix(docPath, "docs/") || !strings.HasSuffix(docPath, ".md") {
				return fmt.Errorf("feature %s doc reference %q must point at docs/*.md", feature.ID, doc)
			}
			if _, err := statFromRepoRoot(docPath); err != nil {
				return fmt.Errorf("feature %s doc reference %q is not readable: %v", feature.ID, doc, err)
			}
		}
	}
	if currentCount == 0 {
		return fmt.Errorf("feature registry must include current features")
	}
	for status, present := range requiredStatus {
		if !present {
			return fmt.Errorf("feature registry missing %s feature", status)
		}
	}
	for id, wantStatus := range requiredIDs {
		if gotStatus, ok := seen[id]; !ok {
			return fmt.Errorf("feature registry missing %s", id)
		} else if gotStatus != wantStatus {
			return fmt.Errorf("feature registry %s status = %s, want %s", id, gotStatus, wantStatus)
		}
	}
	if err := verifyFeatureTruthBoundaries(featureByID); err != nil {
		return err
	}
	return nil
}

func verifyFeatureTruthBoundaries(features map[string]featureManifest) error {
	checks := map[string][]string{
		"language.generics-mvp": {
			"statically monomorphized",
			"no runtime generic values or dynamic dispatch",
			"generic structs",
			"future/post-v1",
		},
		"language.protocol-conformance-mvp": {
			"checked statically",
			"generic requirement signature shape",
			"no witness tables",
			"dynamic dispatch remain post-v1",
		},
		"language.ownership-markers-mvp": {
			"conservative borrow/inout/consume marker checks",
			"use-after-consume",
			"borrow escape diagnostics",
			"not a full SSA lifetime solver",
		},
		"language.resource-lifetime-mvp": {
			"conservative resource finalization checks",
			"task handles",
			"island handles",
			"double-use",
			"ambiguous provenance",
			"not a full SSA lifetime solver",
		},
		"actors.task-transfer-safety": {
			"conservative actor/task ownership transfer checks",
			"worker entrypoints",
			"use-after-transfer diagnostics",
			"conservative local MVP",
			"distributed actors",
		},
		"language.lifetime-ssa": {
			"production SSA-like local lifetime join analysis",
			"ownership consume state",
			"resource finalization state",
			"maybe-consumed diagnostics",
			"richer interprocedural lifetime proofs",
		},
		"language.enum-payload-match": {
			"positional enum payload constructors",
			"match/catch/if-let",
			"exhaustive unguarded enum match/catch",
			"nested destructuring patterns",
			"guard expansion remain future/post-v1",
		},
		"language.protocol-bound-generics-static": {
			"validated statically during monomorphization",
			"same-module and cross-module impl conformance",
			"visibility diagnostics",
			"calling protocol requirements through generic bounds",
			"dynamic dispatch remain unsupported",
		},
		"ui.native-runtime": {
			"production Linux-x64 native UI runtime path",
			"native runtime widget instances",
			"click/activate events",
			"state and widget updates",
			"tetra.ui.native-runtime.v1 smoke evidence",
			"metadata-only",
			"web-only",
			"native-shell sidecar-only",
			"macOS/Windows",
		},
	}
	docChecks := map[string][]string{
		"language.generics-mvp":                   {"docs/spec/current_supported_surface.md", "docs/spec/flow_syntax_v1.md", "docs/spec/v1_scope.md"},
		"language.protocol-conformance-mvp":       {"docs/spec/current_supported_surface.md", "docs/spec/flow_syntax_v1.md", "docs/spec/v1_scope.md"},
		"language.ownership-markers-mvp":          {"docs/spec/current_supported_surface.md", "docs/spec/ownership_v1.md", "docs/spec/v1_scope.md"},
		"language.resource-lifetime-mvp":          {"docs/spec/current_supported_surface.md", "docs/spec/ownership_v1.md", "docs/spec/v1_scope.md"},
		"actors.task-transfer-safety":             {"docs/spec/current_supported_surface.md", "docs/spec/ownership_v1.md", "docs/spec/v1_scope.md"},
		"language.lifetime-ssa":                   {"docs/spec/current_supported_surface.md", "docs/spec/ownership_v1.md", "docs/spec/v1_scope.md"},
		"language.enum-payload-match":             {"docs/spec/current_supported_surface.md", "docs/spec/flow_syntax_v1.md", "docs/spec/v0_3_scope.md"},
		"language.protocol-bound-generics-static": {"docs/spec/current_supported_surface.md", "docs/spec/v0_3_scope.md", "docs/spec/flow_syntax_v1.md"},
		"ui.native-runtime":                       {"docs/spec/current_supported_surface.md", "docs/spec/ui_v1.md", "docs/user/wasm_ui_guide.md"},
	}
	for id, required := range checks {
		feature, ok := features[id]
		if !ok {
			return fmt.Errorf("feature registry missing %s", id)
		}
		haystack := feature.Scope + " " + feature.Stability
		for _, want := range required {
			if !strings.Contains(haystack, want) {
				return fmt.Errorf("feature registry %s missing truth-boundary phrase %q", id, want)
			}
		}
		for _, doc := range docChecks[id] {
			if !hasString(feature.Docs, doc) {
				return fmt.Errorf("feature registry %s missing doc reference %s", id, doc)
			}
		}
	}
	return nil
}

func hasString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func statFromRepoRoot(path string) (os.FileInfo, error) {
	if info, err := os.Stat(filepath.FromSlash(path)); err == nil {
		return info, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, filepath.FromSlash(path))
		if info, err := os.Stat(candidate); err == nil {
			return info, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return nil, os.ErrNotExist
}

func verifyReleaseTruthDocs(paths []string) error {
	type confusingPattern struct {
		label string
		re    *regexp.Regexp
	}
	patterns := []confusingPattern{
		{label: "current.*v0.3", re: regexp.MustCompile(`(?is)\bcurrent\b.{0,120}\bv0\.3\.0\b`)},
		{label: "current.*v0.6", re: regexp.MustCompile(`(?is)\bcurrent\b.{0,120}\bv0\.6\b`)},
		{label: "v0.1.2", re: regexp.MustCompile(`\bv0\.1\.2\b`)},
		{label: "ready for v1.0", re: regexp.MustCompile(`(?is)\bready\s+for\s+` + "`?" + `v1\.0`)},
	}

	var errs []string
	for _, path := range paths {
		if releaseTruthDocExcluded(path) {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		text := string(raw)
		for _, pattern := range patterns {
			if pattern.re.MatchString(text) {
				errs = append(errs, fmt.Sprintf("%s: misleading release language matched %q", path, pattern.label))
			}
		}
		for _, claim := range forbiddenPublicPerformanceClaims(text) {
			errs = append(errs, fmt.Sprintf("%s: forbidden %s claim in release truth docs", path, claim))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func releaseTruthDocExcluded(path string) bool {
	clean := filepath.ToSlash(path)
	base := strings.ToLower(filepath.Base(clean))
	if strings.Contains(base, "todo") {
		return true
	}
	return strings.HasPrefix(clean, "docs/plans/")
}

func verifyDoctestBlocks(paths []string) error {
	return verifyDoctestBlocksWithPolicy(paths, false)
}

func verifyRequiredDoctestBlocks(paths []string) error {
	return verifyDoctestBlocksWithPolicy(paths, true)
}

func verifyStableModuleDoctestCoverage(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		blocks, err := extractTetraDoctests(string(raw))
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		moduleRef := "lib.core." + name + "."
		covered := false
		for _, block := range blocks {
			if strings.Contains(block, moduleRef) {
				covered = true
				break
			}
		}
		if !covered {
			return fmt.Errorf("%s: doctest does not reference lib.core.%s", path, name)
		}
	}
	return nil
}

func verifyDoctestBlocksWithPolicy(paths []string, requireAtLeastOne bool) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		blocks, err := extractTetraDoctests(string(raw))
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		if requireAtLeastOne && len(blocks) == 0 {
			return fmt.Errorf("%s: missing tetra doctest block", path)
		}
		for i, block := range blocks {
			if _, err := compiler.ParseFile([]byte(block), fmt.Sprintf("%s#doctest%d", path, i+1)); err != nil {
				return fmt.Errorf("%s doctest %d: %v", path, i+1, err)
			}
		}
	}
	return nil
}

type specCodeBlock struct {
	lang      string
	info      string
	body      string
	startLine int
	check     bool
	skip      bool
}

func currentSpecMarkdownPaths() []string {
	paths, err := filepath.Glob(filepath.FromSlash("docs/spec/*.md"))
	if err != nil {
		return nil
	}
	sort.Strings(paths)
	return paths
}

func currentReleaseTruthDocPaths() []string {
	return []string{
		"README.md",
		filepath.FromSlash("docs/spec/current_supported_surface.md"),
		filepath.FromSlash("docs/spec/surface_v1.md"),
		filepath.FromSlash("docs/spec/v0_2_scope.md"),
		filepath.FromSlash("docs/spec/v1_feature_status.md"),
		filepath.FromSlash("docs/spec/v1_scope.md"),
		filepath.FromSlash("docs/user/async_actors_guide.md"),
		filepath.FromSlash("docs/user/eco_package_guide.md"),
		filepath.FromSlash("docs/user/examples_index.md"),
		filepath.FromSlash("docs/user/getting_started.md"),
		filepath.FromSlash("docs/user/language_tour.md"),
		filepath.FromSlash("docs/user/ownership_effects_guide.md"),
		filepath.FromSlash("docs/user/standard_library_guide.md"),
		filepath.FromSlash("docs/user/surface_guide.md"),
		filepath.FromSlash("docs/user/troubleshooting.md"),
		filepath.FromSlash("docs/user/wasm_ui_guide.md"),
	}
}

func surfaceReleaseDocPaths() []string {
	return []string{
		filepath.FromSlash("docs/spec/current_supported_surface.md"),
		filepath.FromSlash("docs/spec/surface_v1.md"),
		filepath.FromSlash("docs/release/surface_v1_release_contract.md"),
		filepath.FromSlash("docs/release/surface_v1_release_notes.md"),
		filepath.FromSlash("docs/release/surface_v1_release_audit.md"),
		filepath.FromSlash("docs/user/examples_index.md"),
		filepath.FromSlash("docs/user/surface_guide.md"),
	}
}

func verifySurfaceReleaseDocs(paths []string) error {
	var errs []string
	var combined strings.Builder
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		text := string(raw)
		combined.WriteString(text)
		combined.WriteByte('\n')
		for _, clause := range surfaceReleaseDocClauses(text) {
			lower := strings.ToLower(clause)
			if surfaceReleaseClauseSafe(lower) {
				continue
			}
			if containsAnySubstring(lower, []string{"macos surface", "macos/windows surface"}) &&
				containsAnySubstring(lower, []string{"current", "release-ready", "production-supported", "production supported"}) {
				errs = append(errs, fmt.Sprintf("%s: macOS Surface fake current claim: %q", path, strings.TrimSpace(clause)))
			}
			if containsAnySubstring(lower, []string{"windows surface", "macos/windows surface"}) &&
				containsAnySubstring(lower, []string{"current", "release-ready", "production-supported", "production supported"}) {
				errs = append(errs, fmt.Sprintf("%s: Windows Surface fake current claim: %q", path, strings.TrimSpace(clause)))
			}
			if strings.Contains(lower, "metadata-only") && strings.Contains(lower, "production accessibility") {
				errs = append(errs, fmt.Sprintf("%s: metadata-only accessibility fake production claim: %q", path, strings.TrimSpace(clause)))
			}
			if strings.Contains(lower, "dom ui") && strings.Contains(lower, "surface model") {
				errs = append(errs, fmt.Sprintf("%s: DOM UI fake Surface model claim: %q", path, strings.TrimSpace(clause)))
			}
			if containsAnySubstring(lower, []string{"user js", "user javascript"}) &&
				containsAnySubstring(lower, []string{"allowed", "may use", "can use"}) {
				errs = append(errs, fmt.Sprintf("%s: user JS fake allowance claim: %q", path, strings.TrimSpace(clause)))
			}
		}
	}
	combinedLower := strings.ToLower(combined.String())
	for _, required := range []string{"unsupported", "macos", "windows", "wasm32-wasi"} {
		if !strings.Contains(combinedLower, required) {
			errs = append(errs, fmt.Sprintf("Surface release docs missing unsupported targets evidence: %s", required))
		}
	}
	if !strings.Contains(combined.String(), "bash scripts/release/surface/release-gate.sh") {
		errs = append(errs, "Surface release docs missing release-gate.sh command link")
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func surfaceReleaseDocClauses(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return r == '.' || r == '\n' || r == ';'
	})
}

func surfaceReleaseClauseSafe(lower string) bool {
	return containsAnySubstring(lower, []string{
		" not ",
		"not ",
		"unsupported",
		"outside",
		"remain outside",
		"requires real",
		"require real",
		"no release evidence",
		"forbid",
		"forbids",
		"rejected",
		"invalid until",
	})
}

func containsAnySubstring(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func verifySpecCodeBlocks(paths []string) error {
	var errs []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		blocks, err := extractSpecCodeBlocks(string(raw))
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		for i, block := range blocks {
			if block.skip {
				continue
			}
			filename := fmt.Sprintf("%s#spec%d", path, i+1)
			if _, err := compiler.ParseFile([]byte(block.body), filename); err != nil {
				errs = append(errs, fmt.Sprintf("%s spec block %d parse: %v", path, i+1, err))
				continue
			}
			if !block.check {
				continue
			}
			prog, err := compiler.Parse([]byte(block.body))
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s spec block %d check setup: %v", path, i+1, err))
				continue
			}
			if _, err := compiler.Check(prog); err != nil {
				errs = append(errs, fmt.Sprintf("%s spec block %d check: %v", path, i+1, err))
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func extractSpecCodeBlocks(doc string) ([]specCodeBlock, error) {
	var blocks []specCodeBlock
	lines := strings.Split(doc, "\n")
	inBlock := false
	var current []string
	var block specCodeBlock
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inBlock {
			lang, info, ok := specCodeFenceInfo(trimmed)
			if !ok {
				continue
			}
			inBlock = true
			current = nil
			block = specCodeBlock{
				lang:      lang,
				info:      info,
				startLine: i + 1,
				check:     specCodeBlockHasTag(info, "check"),
				skip:      specCodeBlockSkipped(info),
			}
			continue
		}
		if trimmed == "```" {
			block.body = strings.Join(current, "\n") + "\n"
			blocks = append(blocks, block)
			inBlock = false
			current = nil
			block = specCodeBlock{}
			continue
		}
		current = append(current, line)
	}
	if inBlock {
		return nil, fmt.Errorf("unterminated %s spec block starting at line %d", block.lang, block.startLine)
	}
	return blocks, nil
}

func specCodeFenceInfo(trimmed string) (lang string, info string, ok bool) {
	if !strings.HasPrefix(trimmed, "```") {
		return "", "", false
	}
	info = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
	if info == "" {
		return "", "", false
	}
	fields := strings.Fields(info)
	if len(fields) == 0 {
		return "", "", false
	}
	lang = strings.ToLower(fields[0])
	if lang != "tetra" && lang != "t4" {
		return "", "", false
	}
	return lang, strings.ToLower(info), true
}

func specCodeBlockSkipped(info string) bool {
	for _, tag := range []string{"pseudocode", "negative", "unsupported", "skip", "noverify", "no-verify"} {
		if specCodeBlockHasTag(info, tag) {
			return true
		}
	}
	return false
}

func specCodeBlockHasTag(info string, tag string) bool {
	for _, field := range strings.Fields(strings.ToLower(info)) {
		if field == tag {
			return true
		}
	}
	return false
}

func extractTetraDoctests(doc string) ([]string, error) {
	var blocks []string
	lines := strings.Split(doc, "\n")
	inBlock := false
	commentBlock := false
	var current []string
	startLine := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		commentLine, hasCommentPrefix := stripLineCommentPrefix(line)
		commentTrimmed := strings.TrimSpace(commentLine)
		if !inBlock {
			switch {
			case trimmed == "```tetra doctest":
				inBlock = true
				commentBlock = false
				current = nil
				startLine = i + 1
			case hasCommentPrefix && commentTrimmed == "```tetra doctest":
				inBlock = true
				commentBlock = true
				current = nil
				startLine = i + 1
			}
			continue
		}
		if (!commentBlock && trimmed == "```") || (commentBlock && hasCommentPrefix && commentTrimmed == "```") {
			blocks = append(blocks, strings.Join(current, "\n")+"\n")
			inBlock = false
			commentBlock = false
			current = nil
			startLine = 0
			continue
		}
		if commentBlock {
			if !hasCommentPrefix {
				return nil, fmt.Errorf("non-comment line in tetra doctest block starting at line %d", startLine)
			}
			current = append(current, commentLine)
			continue
		}
		current = append(current, line)
	}
	if inBlock {
		return nil, fmt.Errorf("unterminated tetra doctest block starting at line %d", startLine)
	}
	return blocks, nil
}

func stripLineCommentPrefix(line string) (string, bool) {
	trimmedLeft := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(trimmedLeft, "//") {
		return "", false
	}
	afterPrefix := strings.TrimPrefix(trimmedLeft, "//")
	if strings.HasPrefix(afterPrefix, " ") {
		afterPrefix = strings.TrimPrefix(afterPrefix, " ")
	}
	return afterPrefix, true
}

func verifyStableModuleDocs(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		lines := strings.Split(string(raw), "\n")
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if !strings.HasPrefix(trimmed, "//") {
				return fmt.Errorf("%s: missing stable module docs comment", path)
			}
			break
		}
	}
	return nil
}

func verifyStableModuleExamples(paths []string) error {
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		example := stableModuleExamplePath(name)
		if example == "" {
			return fmt.Errorf("%s: no stable module example mapping for %q", path, name)
		}
		raw, err := os.ReadFile(example)
		if err != nil {
			return fmt.Errorf("%s: missing stable module example %q: %v", path, example, err)
		}
		moduleRef := "lib.core." + name
		if !strings.Contains(string(raw), moduleRef) {
			return fmt.Errorf("%s: stable module example %q does not reference %q", path, example, moduleRef)
		}
	}
	return nil
}

func stableModuleExamplePath(moduleName string) string {
	switch moduleName {
	case "capability":
		return filepath.FromSlash("examples/core_memory_smoke.tetra")
	default:
		return filepath.FromSlash(fmt.Sprintf("examples/core_%s_smoke.tetra", moduleName))
	}
}

func stableModuleExamplePaths(modulePaths []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, path := range modulePaths {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		example := stableModuleExamplePath(name)
		if example == "" {
			continue
		}
		if _, ok := seen[example]; ok {
			continue
		}
		seen[example] = struct{}{}
		out = append(out, example)
	}
	sort.Strings(out)
	return out
}

func verifyStdlibModulePaths(stablePaths []string, experimentalPaths []string) error {
	for _, path := range stablePaths {
		if err := verifyStdlibModulePath(path, "core", "lib.core.", true); err != nil {
			return err
		}
	}
	for _, path := range experimentalPaths {
		if err := verifyStdlibModulePath(path, "experimental", "lib.experimental.", false); err != nil {
			return err
		}
	}
	return nil
}

func verifyStdlibModulePath(path string, wantDir string, wantPrefix string, stable bool) error {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if !validStdlibLeafName(name) {
		return fmt.Errorf("%s: invalid stdlib module leaf name %q", path, name)
	}
	if stable && hasStableVersionSuffix(name) {
		return fmt.Errorf("%s: stable module name must not contain version suffix: %q", path, name)
	}
	if filepath.Base(filepath.Dir(path)) != wantDir {
		return fmt.Errorf("%s: expected path under lib/%s", path, wantDir)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	file, err := compiler.ParseFile(raw, path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	want := wantPrefix + name
	if file.Module != want {
		return fmt.Errorf("%s: expected module %s, got %s", path, want, file.Module)
	}
	return nil
}

func validStdlibLeafName(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

func hasStableVersionSuffix(name string) bool {
	for _, part := range strings.Split(name, "_") {
		if len(part) < 2 || part[0] != 'v' {
			continue
		}
		allDigits := true
		for _, r := range part[1:] {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return true
		}
	}
	return false
}

func verifyStableExamplesDoNotImportExperimental(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		file, err := compiler.ParseFile(raw, path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		for _, imp := range file.Imports {
			if imp.Path == "lib.experimental" || strings.HasPrefix(imp.Path, "lib.experimental.") {
				return fmt.Errorf("%s: stable example imports experimental module %q", path, imp.Path)
			}
		}
	}
	return nil
}

func verifyStableModuleEffectsMetadata(paths []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		lines := strings.Split(string(raw), "\n")
		var metadata string
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "module ") {
				break
			}
			if strings.HasPrefix(trimmed, "// Effects:") {
				metadata = strings.TrimSpace(strings.TrimPrefix(trimmed, "// Effects:"))
			}
		}
		if metadata == "" {
			return fmt.Errorf("%s: missing effects metadata", path)
		}
		metadataEffects, err := parseStableEffectsMetadata(path, metadata)
		if err != nil {
			return err
		}
		declaredEffects, err := stableModuleDeclaredEffects(path, raw)
		if err != nil {
			return err
		}
		if !sameEffectSet(metadataEffects, declaredEffects) {
			return fmt.Errorf("%s: effects metadata mismatch: got %s want %s", path, formatEffectSet(metadataEffects), formatEffectSet(declaredEffects))
		}
	}
	return nil
}

func verifyExperimentalModuleMirrors(paths []string) error {
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		text := string(raw)
		if !strings.Contains(text, "Experimental") || !strings.Contains(text, "no stability guarantees") {
			return fmt.Errorf("%s: missing experimental stability disclaimer", path)
		}
		stableModule := "lib.core." + name
		if !strings.Contains(text, "Promotion note:") || !strings.Contains(text, stableModule) {
			return fmt.Errorf("%s: missing promotion note for %s", path, stableModule)
		}
		file, err := compiler.ParseFile(raw, path)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		foundStableImport := false
		for _, imp := range file.Imports {
			if imp.Path == stableModule {
				foundStableImport = true
				break
			}
		}
		if !foundStableImport {
			return fmt.Errorf("%s: experimental mirror must import %s", path, stableModule)
		}
	}
	return nil
}

func verifyStdlibGuide(path string, stablePaths []string, experimentalPaths []string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	text := string(raw)
	stableRows := parseStdlibGuideStableRows(text)
	var errs []string
	for _, modulePath := range stablePaths {
		name := strings.TrimSuffix(filepath.Base(modulePath), filepath.Ext(modulePath))
		moduleImport := "import lib.core." + name + " as "
		row, ok := stableRows[moduleImport]
		if !ok {
			errs = append(errs, fmt.Sprintf("missing stable guide row for lib.core.%s", name))
			continue
		}
		expectedExample := stableModuleExamplePath(name)
		if !strings.Contains(row.example, expectedExample) {
			errs = append(errs, fmt.Sprintf("lib.core.%s example mismatch: got %q want %q", name, row.example, expectedExample))
		}
		moduleRaw, err := os.ReadFile(modulePath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", modulePath, err))
			continue
		}
		declaredEffects, err := stableModuleDeclaredEffects(modulePath, moduleRaw)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		guideEffects, err := parseGuideEffectSet(path, row.effects)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if !sameEffectSet(guideEffects, declaredEffects) {
			errs = append(errs, fmt.Sprintf("lib.core.%s effects mismatch: got %s want %s", name, formatEffectSet(guideEffects), formatEffectSet(declaredEffects)))
		}
	}
	if len(experimentalPaths) > 0 && !strings.Contains(text, "## Experimental Mirrors") {
		errs = append(errs, "missing experimental mirrors section")
	}
	for _, modulePath := range experimentalPaths {
		name := strings.TrimSuffix(filepath.Base(modulePath), filepath.Ext(modulePath))
		experimentalImport := "import lib.experimental." + name + " as "
		stableImport := "import lib.core." + name + " as "
		if !strings.Contains(text, experimentalImport) {
			errs = append(errs, fmt.Sprintf("missing experimental guide row for lib.experimental.%s", name))
		}
		if !strings.Contains(text, stableImport) {
			errs = append(errs, fmt.Sprintf("missing stable replacement for lib.experimental.%s", name))
		}
	}
	if len(experimentalPaths) > 0 && (!strings.Contains(text, "Experimental mirror") || !strings.Contains(text, "no stability guarantees")) {
		errs = append(errs, "experimental mirrors section must state Experimental mirror and no stability guarantees")
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s: %s", path, strings.Join(errs, "; "))
	}
	return nil
}

type stdlibGuideStableRow struct {
	example string
	effects string
}

func parseStdlibGuideStableRows(text string) map[string]stdlibGuideStableRow {
	rows := map[string]stdlibGuideStableRow{}
	inStableTable := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") && !strings.HasPrefix(trimmed, "## Stable Module Choices") {
			inStableTable = false
		}
		if trimmed == "| Need | Import | Example | Effects |" {
			inStableTable = true
			continue
		}
		if !inStableTable || !strings.HasPrefix(trimmed, "|") || strings.Contains(trimmed, "---") {
			continue
		}
		cells := splitMarkdownTableRow(trimmed)
		if len(cells) != 4 {
			continue
		}
		importCell := strings.ReplaceAll(cells[1], "`", "")
		importStart := strings.Index(importCell, "import lib.core.")
		if importStart == -1 {
			continue
		}
		importText := importCell[importStart:]
		asIndex := strings.Index(importText, " as ")
		if asIndex == -1 {
			continue
		}
		importKey := importText[:asIndex+4]
		rows[importKey] = stdlibGuideStableRow{
			example: cells[2],
			effects: cells[3],
		}
	}
	return rows
}

func splitMarkdownTableRow(row string) []string {
	trimmed := strings.Trim(row, "|")
	parts := strings.Split(trimmed, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func parseGuideEffectSet(path string, raw string) ([]string, error) {
	normalized := strings.TrimSpace(strings.ReplaceAll(raw, "`", ""))
	if strings.EqualFold(normalized, "none") {
		return nil, nil
	}
	effects := map[string]struct{}{}
	for _, part := range strings.Split(normalized, ",") {
		effect := strings.TrimSpace(part)
		if effect == "" {
			return nil, fmt.Errorf("%s: invalid guide effects %q", path, raw)
		}
		expanded, err := expandStableEffect(effect)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
		for _, name := range expanded {
			effects[name] = struct{}{}
		}
	}
	return sortedEffectNames(effects), nil
}

func parseStableEffectsMetadata(path string, metadata string) ([]string, error) {
	if strings.EqualFold(metadata, "none") {
		return nil, nil
	}
	effects := map[string]struct{}{}
	for _, rawEffect := range strings.Split(metadata, ",") {
		effect := strings.TrimSpace(rawEffect)
		if effect == "" {
			return nil, fmt.Errorf("%s: invalid effects metadata %q", path, metadata)
		}
		expanded, err := expandStableEffect(effect)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
		for _, name := range expanded {
			effects[name] = struct{}{}
		}
	}
	return sortedEffectNames(effects), nil
}

func stableModuleDeclaredEffects(path string, raw []byte) ([]string, error) {
	file, err := compiler.ParseFile(raw, path)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	effects := map[string]struct{}{}
	addUses := func(uses []string) error {
		for _, rawEffect := range uses {
			expanded, err := expandStableEffect(rawEffect)
			if err != nil {
				return err
			}
			for _, name := range expanded {
				effects[name] = struct{}{}
			}
		}
		return nil
	}
	for _, fn := range file.Funcs {
		if err := addUses(fn.Uses); err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
	}
	for _, proto := range file.Protocols {
		for _, req := range proto.Requirements {
			if err := addUses(req.Uses); err != nil {
				return nil, fmt.Errorf("%s: %v", path, err)
			}
		}
	}
	for _, ext := range file.Extensions {
		for _, method := range ext.Methods {
			if err := addUses(method.Uses); err != nil {
				return nil, fmt.Errorf("%s: %v", path, err)
			}
		}
	}
	return sortedEffectNames(effects), nil
}

func expandStableEffect(effect string) ([]string, error) {
	canonical := map[string]string{
		"actors":      "actors",
		"alloc":       "alloc",
		"budget":      "budget",
		"cap.io":      "io",
		"cap.mem":     "mem",
		"capability":  "capability",
		"capsule.io":  "capsule.io",
		"capsule.mem": "capsule.mem",
		"control":     "control",
		"io":          "io",
		"islands":     "islands",
		"link":        "link",
		"mem":         "mem",
		"mmio":        "mmio",
		"privacy":     "privacy",
		"runtime":     "runtime",
		"surface":     "surface",
	}
	if name, ok := canonical[effect]; ok {
		return []string{name}, nil
	}
	groups := map[string][]string{
		"effects.all":     {"actors", "alloc", "budget", "capability", "control", "io", "islands", "link", "mem", "mmio", "privacy", "runtime", "surface"},
		"effects.cap.io":  {"capability", "io", "mmio"},
		"effects.cap.mem": {"capability", "mem"},
		"effects.memory":  {"alloc", "islands", "mem"},
		"effects.policy":  {"budget", "privacy"},
		"effects.runtime": {"actors", "control", "link", "runtime"},
	}
	if members, ok := groups[effect]; ok {
		return members, nil
	}
	for _, r := range effect {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '.' {
			return nil, fmt.Errorf("invalid effect name %q in metadata", effect)
		}
	}
	return nil, fmt.Errorf("unknown stable effect %q in metadata", effect)
}

func sortedEffectNames(effects map[string]struct{}) []string {
	out := make([]string, 0, len(effects))
	for effect := range effects {
		out = append(out, effect)
	}
	sort.Strings(out)
	return out
}

func formatEffectSet(effects []string) string {
	if len(effects) == 0 {
		return "none"
	}
	return strings.Join(effects, ", ")
}

func sameEffectSet(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func currentStableModulePaths() []string {
	paths, err := filepath.Glob(filepath.FromSlash("lib/core/*.tetra"))
	if err != nil {
		return nil
	}
	sort.Strings(paths)
	return paths
}

func currentExperimentalModulePaths() []string {
	paths, err := filepath.Glob(filepath.FromSlash("lib/experimental/*.tetra"))
	if err != nil {
		return nil
	}
	sort.Strings(paths)
	return paths
}

func verifyEpic14ExampleIndex(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	text := string(raw)

	requiredExamples := []string{
		"examples/hello.tetra",
		"examples/flow_hello.tetra",
		"examples/bool_smoke.tetra",
		"examples/for_range_smoke.tetra",
		"examples/for_collection_smoke.tetra",
		"examples/loop_control_smoke.tetra",
		"examples/const_smoke.tetra",
		"examples/const_bool_smoke.tetra",
		"examples/local_const_smoke.tetra",
		"examples/compound_assignment_smoke.tetra",
		"examples/enum_match_smoke.tetra",
		"examples/enum_exhaustive_match_smoke.tetra",
		"examples/optional_smoke.tetra",
		"examples/optional_match_smoke.tetra",
		"examples/typed_errors_smoke.tetra",
		"examples/generic_smoke.tetra",
		"examples/generic_struct_smoke.tetra",
		"examples/protocol_impl_smoke.tetra",
		"examples/extension_smoke.tetra",
		"examples/ownership_smoke.tetra",
		"examples/async_smoke.tetra",
		"examples/task_smoke.tetra",
		"examples/actors_pingpong.tetra",
		"examples/islands_hello.tetra",
		"examples/islands_i32.tetra",
		"examples/islands_overflow.tetra",
		"examples/cap_mem_smoke.tetra",
		"examples/mmio_smoke.tetra",
		"examples/memset_smoke.tetra",
		"examples/ui_web_smoke.tetra",
		"examples/ui_native_shell_smoke.tetra",
		"examples/projects/hello_t4/src/main.t4",
		"examples/projects/dogfood_wasi/src/main.tetra",
		"examples/projects/dogfood_web_ui/src/main.tetra",
		"examples/projects/dogfood_cli/src/main.tetra",
		"examples/projects/dogfood_actor_task/src/main.tetra",
		"examples/projects/eco_dogfood/src/main.tetra",
	}

	requiredHeadings := []string{
		"### Basic language examples (`V020-0701..0705`)",
		"### Control-flow examples (`V020-0706..0710`)",
		"### Const and assignment examples (`V020-0711..0715`)",
		"### Enum/match examples (`V020-0716..0720`)",
		"### Optional/error examples (`V020-0721..0725`)",
		"### Generic/protocol/extension examples (`V020-0726..0730`)",
		"### Safety/runtime examples (`V020-0731..0735`)",
		"### Memory/capability examples (`V020-0736..0740`)",
		"### UI/WASM examples (`V020-0741..0745`)",
		"### Project dogfood examples (`V020-0746..0750`)",
	}

	var missing []string
	for _, example := range requiredExamples {
		if !strings.Contains(text, "`"+example+"`") {
			missing = append(missing, "example entry "+example)
		}
	}
	for _, heading := range requiredHeadings {
		if !strings.Contains(text, heading) {
			missing = append(missing, "heading "+heading)
		}
	}
	if !strings.Contains(text, "## Epic 14 Verification Commands") && !strings.Contains(text, "## Epic 15 Verification Commands") {
		missing = append(missing, "heading ## Epic 14 Verification Commands or ## Epic 15 Verification Commands")
	}
	if !strings.Contains(text, "## Troubleshooting Notes (Epic 14)") && !strings.Contains(text, "## Troubleshooting Notes (Epic 15)") {
		missing = append(missing, "heading ## Troubleshooting Notes (Epic 14) or ## Troubleshooting Notes (Epic 15)")
	}
	if !strings.Contains(strings.ToLower(text), "unsupported") {
		missing = append(missing, "troubleshooting keyword unsupported")
	}
	if !strings.Contains(strings.ToLower(text), "regression") {
		missing = append(missing, "troubleshooting keyword regression")
	}

	if len(missing) > 0 {
		return fmt.Errorf("%s: missing Epic 14 index coverage: %s", path, strings.Join(missing, ", "))
	}
	return nil
}

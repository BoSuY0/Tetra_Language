package verifydocs

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

const v1ScopeRegistrySchema = "https://tetra-lang.org/schemas/release/v1-scope.schema.json"

type v1ScopeAuthority struct {
	Status string `json:"status"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
}

type v1ScopeRow struct {
	Ordinal           int      `json:"ordinal"`
	RowID             string   `json:"row_id"`
	Area              string   `json:"area"`
	Requirement       string   `json:"requirement"`
	SourcePath        string   `json:"source_path"`
	SourceAnchor      string   `json:"source_anchor"`
	Owner             string   `json:"owner"`
	Gates             []string `json:"gates"`
	Artifacts         []string `json:"artifacts"`
	TargetTier        string   `json:"target_tier"`
	ResidualNonclaims []string `json:"residual_nonclaims"`
}

type v1ScopeRegistry struct {
	Schema        string           `json:"schema"`
	SchemaVersion int              `json:"schema_version"`
	DecisionID    string           `json:"decision_id"`
	Authority     v1ScopeAuthority `json:"authority"`
	RowCount      int              `json:"row_count"`
	Rows          []v1ScopeRow     `json:"rows"`
	Nonclaims     []string         `json:"nonclaims"`
}

var requiredV1ScopeRows = map[string]string{
	"actor-task-transfer":    "required_constrained",
	"actors-runtime":         "required_constrained",
	"async-functions":        "required_constrained",
	"callable-level0":        "required_constrained",
	"callable-level1":        "experimental",
	"callable-level2":        "planned",
	"capsule-metadata":       "required_constrained",
	"cli-commands":           "required",
	"core-type-contracts":    "required_constrained",
	"docs-manifest":          "required",
	"eco-local":              "required",
	"effects-capabilities":   "required",
	"flow-syntax":            "required",
	"formatter":              "required",
	"generic-functions":      "required_constrained",
	"json-reports":           "required",
	"lifetime-ssa":           "current",
	"lsp":                    "required",
	"native-actor-platform":  "required",
	"ownership-markers":      "required_constrained",
	"parser-diagnostics":     "required",
	"privacy-consent-budget": "required_constrained",
	"protocol-conformance":   "required_constrained",
	"resource-lifetime":      "required_constrained",
	"runtime-abi":            "required",
	"safety-checks":          "required",
	"task-runtime":           "required_constrained",
	"ui-metadata":            "required_constrained",
}

var requiredV1ScopeRowOrder = []string{
	"flow-syntax",
	"parser-diagnostics",
	"callable-level0",
	"callable-level1",
	"callable-level2",
	"capsule-metadata",
	"generic-functions",
	"protocol-conformance",
	"core-type-contracts",
	"ownership-markers",
	"resource-lifetime",
	"actor-task-transfer",
	"lifetime-ssa",
	"safety-checks",
	"effects-capabilities",
	"privacy-consent-budget",
	"async-functions",
	"task-runtime",
	"actors-runtime",
	"native-actor-platform",
	"runtime-abi",
	"ui-metadata",
	"cli-commands",
	"formatter",
	"docs-manifest",
	"json-reports",
	"lsp",
	"eco-local",
}

// ValidateV1ScopeRegistry verifies the machine-readable A0 scope without
// treating a person name or an "approved" string as decision authority.
func ValidateV1ScopeRegistry(root, registryPath string) error {
	registry, err := readV1ScopeRegistry(registryPath)
	if err != nil {
		return err
	}
	if registry.Schema != v1ScopeRegistrySchema {
		return fmt.Errorf("v1 scope schema is %q", registry.Schema)
	}
	if registry.SchemaVersion != 1 || registry.DecisionID != "A0" {
		return fmt.Errorf(
			"v1 scope identity is version=%d decision=%q",
			registry.SchemaVersion,
			registry.DecisionID,
		)
	}
	if registry.Authority.Status != "DECIDED" {
		return fmt.Errorf(
			"v1 scope authority status is %q, want DECIDED",
			registry.Authority.Status,
		)
	}
	if registry.Authority.Kind != "typed_decision" {
		return fmt.Errorf(
			"v1 scope authority kind is %q, want typed_decision",
			registry.Authority.Kind,
		)
	}
	if registry.Authority.Source != "docs/release/v1_0/v1_0_scope_decisions.md" {
		return fmt.Errorf("v1 scope authority source is not canonical")
	}
	if registry.RowCount != len(registry.Rows) {
		return fmt.Errorf(
			"v1 scope row_count is %d, want %d",
			registry.RowCount,
			len(registry.Rows),
		)
	}
	seen := make(map[string]struct{}, len(registry.Rows))
	for index, row := range registry.Rows {
		if row.Ordinal != index+1 {
			return fmt.Errorf(
				"v1 scope row %q ordinal is %d, want %d",
				row.RowID,
				row.Ordinal,
				index+1,
			)
		}
		if _, exists := seen[row.RowID]; exists {
			return fmt.Errorf("duplicate row_id %q", row.RowID)
		}
		if index >= len(requiredV1ScopeRowOrder) ||
			row.RowID != requiredV1ScopeRowOrder[index] {
			want := "<no row>"
			if index < len(requiredV1ScopeRowOrder) {
				want = requiredV1ScopeRowOrder[index]
			}
			return fmt.Errorf(
				"v1 scope ordinal %d row_id is %q, want %q",
				index+1,
				row.RowID,
				want,
			)
		}
		seen[row.RowID] = struct{}{}
		expected, exists := requiredV1ScopeRows[row.RowID]
		if !exists {
			return fmt.Errorf("unexpected v1 scope row %q", row.RowID)
		}
		if row.Requirement != expected {
			return fmt.Errorf(
				"v1 scope row %q requirement is %q, want %q",
				row.RowID,
				row.Requirement,
				expected,
			)
		}
		expectedArea := expectedV1ScopeArea(index)
		if row.Area != expectedArea {
			return fmt.Errorf(
				"v1 scope row %q area is %q, want %q",
				row.RowID,
				row.Area,
				expectedArea,
			)
		}
		if row.Owner == "" || row.SourceAnchor == "" {
			return fmt.Errorf("v1 scope row %q has empty typed fields", row.RowID)
		}
		if row.SourcePath != "docs/spec/flow/v1_scope.md" {
			return fmt.Errorf("v1 scope row %q uses noncanonical source path", row.RowID)
		}
		if len(row.Gates) == 0 || len(row.Artifacts) == 0 {
			return fmt.Errorf("v1 scope row %q lacks gate or artifact", row.RowID)
		}
		expectedTier := expectedV1TargetTier(row.RowID)
		if row.TargetTier != expectedTier {
			return fmt.Errorf(
				"v1 scope row %q target_tier is %q, want %q",
				row.RowID,
				row.TargetTier,
				expectedTier,
			)
		}
	}
	for rowID := range requiredV1ScopeRows {
		if _, exists := seen[rowID]; !exists {
			return fmt.Errorf("missing mandatory row %q", rowID)
		}
	}
	if len(registry.Nonclaims) == 0 {
		return fmt.Errorf("v1 scope registry has no residual nonclaims")
	}
	if root != "" {
		if err := verifyV1ScopeSources(root, registry); err != nil {
			return err
		}
	}
	return nil
}

func readV1ScopeRegistry(path string) (v1ScopeRegistry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return v1ScopeRegistry{}, err
	}
	var registry v1ScopeRegistry
	if err := strictjson.Decode(raw, &registry, strictjson.DefaultLimits()); err != nil {
		return v1ScopeRegistry{}, fmt.Errorf("decode v1 scope registry: %w", err)
	}
	return registry, nil
}

func expectedV1ScopeArea(index int) string {
	switch {
	case index < 16:
		return "language"
	case index < 22:
		return "runtime"
	default:
		return "tooling"
	}
}

func expectedV1TargetTier(rowID string) string {
	switch rowID {
	case "actor-task-transfer", "native-actor-platform":
		return "linux-x64-production"
	case "callable-level1", "callable-level2", "lifetime-ssa",
		"task-runtime", "actors-runtime", "ui-metadata", "eco-local":
		return "registry-scoped"
	default:
		return "all-v1-targets"
	}
}

func verifyV1ScopeSources(root string, registry v1ScopeRegistry) error {
	decisionPath := filepath.Join(root, filepath.FromSlash(registry.Authority.Source))
	decisionRaw, err := os.ReadFile(decisionPath)
	if err != nil {
		return fmt.Errorf("read A0 authority: %w", err)
	}
	decision := string(decisionRaw)
	if !strings.Contains(decision, "Status: DECIDED") ||
		!strings.Contains(decision, "Decision: A0") {
		return fmt.Errorf("A0 authority is not typed DECIDED")
	}
	if strings.Contains(strings.ToLower(decision), "status: approved") {
		return fmt.Errorf("A0 authority uses forbidden approved status")
	}
	scopePath := filepath.Join(root, filepath.FromSlash("docs/spec/flow/v1_scope.md"))
	scopeRaw, err := os.ReadFile(scopePath)
	if err != nil {
		return fmt.Errorf("read canonical v1 scope: %w", err)
	}
	scope := string(scopeRaw)
	for _, row := range registry.Rows {
		if !strings.Contains(scope, row.SourceAnchor) {
			return fmt.Errorf(
				"v1 scope row %q source anchor is missing",
				row.RowID,
			)
		}
	}
	return nil
}

type memoryProductionContractDocPaths struct {
	RuntimeABI                  string
	Ownership                   string
	Unsafe                      string
	Capabilities                string
	Stdlib                      string
	StdlibGuide                 string
	CoreMemory                  string
	TargetCapabilityMatrix      string
	MemoryCostModel             string
	MemoryFuzzOracle            string
	MemoryProductionFinal       string
	MemoryProductionMap         string
	MemoryProductionClaims      string
	MemoryLanguagePublicSurface *MemoryLanguagePublicSurfacePaths
}

// MemoryLanguagePublicSurfacePaths names only the current V1-022 contract,
// user guides, and core doctest. Historical audits and superseded specs are
// intentionally outside this no-compatibility surface.
type MemoryLanguagePublicSurfacePaths struct {
	Contract         string
	CallABISuccessor string
	PlatformGuide    string
	UserGuide        string
	CoreIO           string
}

type memoryProductionContractRequirement struct {
	Name     string
	Path     string
	Required []string
}

func defaultMemoryProductionContractDocPaths() memoryProductionContractDocPaths {
	return memoryProductionContractDocPaths{
		RuntimeABI:   filepath.FromSlash("docs/spec/runtime/runtime_abi.md"),
		Ownership:    filepath.FromSlash("docs/spec/runtime/ownership_v1.md"),
		Unsafe:       filepath.FromSlash("docs/spec/runtime/unsafe.md"),
		Capabilities: filepath.FromSlash("docs/spec/runtime/capabilities.md"),
		Stdlib:       filepath.FromSlash("docs/spec/standard_library/stdlib.md"),
		StdlibGuide: filepath.FromSlash(
			"docs/user/platform/standard_library_guide.md",
		),
		CoreMemory: filepath.FromSlash("lib/core/memory/memory.tetra"),
		TargetCapabilityMatrix: filepath.FromSlash(
			"docs/audits/memory/islands/memory-target-capability-matrix.md",
		),
		MemoryCostModel: filepath.FromSlash("docs/design/memory/memory_cost_model.md"),
		MemoryFuzzOracle: filepath.FromSlash(
			"docs/audits/memory/islands/memory-fuzz-oracle-v1.md",
		),
		MemoryProductionFinal: filepath.FromSlash(
			"docs/audits/memory/production/memory-production-core-v1-final.md",
		),
		MemoryProductionMap: filepath.FromSlash(
			"docs/audits/memory/production/memory-production-core-v1-artifact-map.md",
		),
		MemoryProductionClaims: filepath.FromSlash(
			"docs/audits/memory/production/memory-production-core-v1-nonclaims.md",
		),
		MemoryLanguagePublicSurface: &MemoryLanguagePublicSurfacePaths{
			Contract: filepath.FromSlash(
				"docs/architecture/memory_language_api_v1.md",
			),
			CallABISuccessor: filepath.FromSlash(
				"docs/architecture/memory_callabi_raw_bounds_successor_v1.md",
			),
			PlatformGuide: filepath.FromSlash(
				"docs/user/platform/standard_library_guide.md",
			),
			UserGuide: filepath.FromSlash(
				"docs/user/standard_library_guide.md",
			),
			CoreIO: filepath.FromSlash("lib/core/io/io.tetra"),
		},
	}
}

func memoryProductionContractRequirements(
	paths memoryProductionContractDocPaths,
) []memoryProductionContractRequirement {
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
				"`core.borrow_raw`",
				"`raw.Layout` validates positive byte and alignment values",
				"Provider-backed allocation, actual free, and recoverable owner-return execution remain closed until V1-023I",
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
				("Target | Build | Lower | Run | Raw diagnostics | Region " +
					"lowering | Alignment semantics | Claim level"),
				"| linux-x64 | yes | yes | yes | yes | yes/partial | yes | production/host_runtime |",
				("| linux-x86 | yes | yes | no/host-dependent | partial | partial " +
					"| partial | build_lower_only |"),
				("| linux-x32 | yes | yes | no/host-dependent | partial | partial " +
					"| special | build_lower_only |"),
				("| macos-x64 | yes | yes | host-required | host-required | host-" +
					"required | host-required | build_lower_only unless run |"),
				("| windows-x64 | yes | yes | host-required | host-required | " +
					"host-required | host-required | build_lower_only unless run |"),
				("| wasm32-wasi | yes | yes | runner-smoke if available | safe-" +
					"only | limited | wasm rules | artifact/runtime tiered |"),
				("| wasm32-web | yes | yes | browser-smoke if available | safe-" +
					"only | limited | wasm rules | artifact/runtime tiered |"),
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
				"docs/audits/memory/production/memory-production-core-v1-artifact-map.md",
				"docs/audits/memory/production/memory-production-core-v1-nonclaims.md",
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
				"production object memory",
				"production persistent memory",
				"fastest language",
				"official benchmark result",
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
			contains := containsDocEvidence(text, want)
			if requirement.Path == paths.TargetCapabilityMatrix {
				contains = containsMemoryTargetMatrixEvidence(text, want)
			}
			if !contains {
				errs = append(
					errs,
					fmt.Sprintf(
						"%s: missing %q for %s memory production contract",
						requirement.Path,
						want,
						requirement.Name,
					),
				)
			}
		}
		if requirement.Path != paths.MemoryProductionClaims {
			for _, claim := range forbiddenPublicPerformanceClaims(text) {
				errs = append(
					errs,
					fmt.Sprintf(
						"%s: forbidden %s claim in %s memory production contract",
						requirement.Path,
						claim,
						requirement.Name,
					),
				)
			}
			for _, claim := range forbiddenPersistentObjectMemoryClaims(text) {
				errs = append(
					errs,
					fmt.Sprintf(
						"%s: forbidden %s claim in %s memory production contract",
						requirement.Path,
						claim,
						requirement.Name,
					),
				)
			}
		}
	}
	if paths.MemoryLanguagePublicSurface != nil {
		if err := VerifyMemoryLanguagePublicSurfaceV1(
			*paths.MemoryLanguagePublicSurface,
		); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// VerifyMemoryLanguagePublicSurfaceV1 checks the exact current public Memory
// source contract and forbids the removed bare-pointer allocator in user-facing
// guides and core doctests. Runtime execution remains a V1-023I obligation.
func VerifyMemoryLanguagePublicSurfaceV1(
	paths MemoryLanguagePublicSurfacePaths,
) error {
	requirements := []struct {
		name     string
		path     string
		required []string
		forbid   []string
	}{
		{
			name: "Memory language contract",
			path: paths.Contract,
			required: []string{
				"pub opaque affine raw.Allocator",
				"pub opaque move_only raw.Allocation",
				"pub record raw.Layout",
				"pub enum raw.FreeResult",
				"core.memrt_allocator",
				"core.allocate_raw",
				"core.borrow_raw",
				"core.free_raw",
				"adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634",
				"ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867",
				"b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e",
			},
		},
		{
			name: "Memory CallABI raw-bounds successor",
			path: paths.CallABISuccessor,
			required: []string{
				"Status: `DECIDED`",
				"Predecessor hidden-call-ABI SHA-256",
				"raw_bounds_identity|source_parameter_index_plus_flattened_value_slot",
				"raw_bounds_order|canonical_parameter_then_value_slot_order_after_" +
					"memory_binding_before_source_values",
				"a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e1ba337877064",
				"no compatibility adapter",
			},
		},
		{
			name: "platform standard-library guide",
			path: paths.PlatformGuide,
			required: append(
				currentMemoryLanguageGuideRequirements(),
				"deterministic implicit CFG cleanup",
			),
			forbid: []string{"core.alloc_bytes", "core.__alloc_bytes_internal"},
		},
		{
			name: "standard-library guide",
			path: paths.UserGuide,
			required: append(
				currentMemoryLanguageGuideRequirements(),
				"deterministic implicit CFG cleanup",
			),
			forbid: []string{"core.alloc_bytes", "core.__alloc_bytes_internal"},
		},
		{
			name:     "core IO doctest",
			path:     paths.CoreIO,
			required: currentMemoryLanguageGuideRequirements(),
			forbid:   []string{"core.alloc_bytes", "core.__alloc_bytes_internal"},
		},
	}
	var errs []string
	for _, requirement := range requirements {
		raw, err := os.ReadFile(requirement.path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", requirement.path, err))
			continue
		}
		text := string(raw)
		for _, required := range requirement.required {
			if !strings.Contains(text, required) {
				errs = append(errs, fmt.Sprintf(
					"%s: missing %q for %s",
					requirement.path, required, requirement.name,
				))
			}
		}
		for _, forbidden := range requirement.forbid {
			if strings.Contains(text, forbidden) {
				errs = append(errs, fmt.Sprintf(
					"%s: removed public Memory surface %q remains in %s",
					requirement.path, forbidden, requirement.name,
				))
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func currentMemoryLanguageGuideRequirements() []string {
	return []string{
		"core.memrt_allocator",
		"core.allocate_raw",
		"core.borrow_raw",
		"raw.Layout(bytes: 4, alignment: 4)",
		"raw.Allocation",
	}
}

var docHTMLCommentPattern = regexp.MustCompile(`(?s)<!--.*?-->`)

func containsDocEvidence(text string, required string) bool {
	if strings.Contains(text, required) {
		return true
	}
	return strings.Contains(
		normalizeDocEvidence(text),
		normalizeDocEvidence(required),
	)
}

func normalizeDocEvidence(text string) string {
	text = docHTMLCommentPattern.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, `\|`, "|")
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"- ", "* ", "+ "} {
			line = strings.TrimPrefix(line, prefix)
		}
		lines = append(lines, line)
	}
	text = strings.Join(lines, " ")
	text = strings.NewReplacer("`", "", "**", "", "|", " ").Replace(text)
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}

func containsMemoryTargetMatrixEvidence(text string, required string) bool {
	if containsDocEvidence(text, required) {
		return true
	}
	trimmed := strings.TrimSpace(required)
	if strings.HasPrefix(trimmed, "Target | Build | Lower | Run |") {
		for _, field := range []string{
			"Target:",
			"Build:",
			"Lower:",
			"Run:",
			"Raw diagnostics:",
			"Region lowering:",
			"Alignment semantics:",
			"Claim level:",
		} {
			if !containsDocEvidence(text, field) {
				return false
			}
		}
		return true
	}
	cells := splitMarkdownTableRow(trimmed)
	if len(cells) != 8 {
		return false
	}
	labels := []string{
		"Target",
		"Build",
		"Lower",
		"Run",
		"Raw diagnostics",
		"Region lowering",
		"Alignment semantics",
		"Claim level",
	}
	parts := make([]string, 0, len(labels))
	for i, label := range labels {
		parts = append(parts, label+": "+cells[i])
	}
	return containsDocEvidence(text, strings.Join(parts, " "))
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
		"all-target memory parity",
		"all target memory parity",
		"zero-cost performance",
		"zero cost performance",
		"memory 100%",
		"memory 100 percent",
		"full formal proof",
		"formal proof of memory safety",
		"perfect memory",
		"leak-free",
		"leak free",
		"leak freedom",
		"no leaks",
		"no memory leaks",
		"islandkernel complete",
		"islandkernel is complete",
		"island kernel complete",
		"island kernel is complete",
		"full islandkernel",
		"full island kernel",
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
			if !explicitNonClaimContext(
				clauseAround(lower, absolute, len(phrase), 240),
			) {
				claims = append(claims, phrase)
			}
			searchFrom = absolute + len(phrase)
		}
	}
	sort.Strings(claims)
	return compactStrings(claims)
}

func forbiddenPersistentObjectMemoryClaims(text string) []string {
	lower := strings.ToLower(text)
	var claims []string
	for _, phrase := range []string{
		"object memory",
		"persistent memory",
		"persistent/object memory",
		"object/persistent memory",
		"production object memory",
		"object memory production",
		"production persistent memory",
		"persistent memory production",
		"todium",
		"memoryfield",
		"memoryruntime",
		"memoryeval",
		"false memory",
		"stale memory",
		"wal-backed object memory",
		"wal backed object memory",
		"fts-backed object memory",
		"fts backed object memory",
		"vacuum-backed object memory",
		"retention-backed object memory",
	} {
		searchFrom := 0
		for {
			index := strings.Index(lower[searchFrom:], phrase)
			if index < 0 {
				break
			}
			absolute := searchFrom + index
			clause := clauseAround(lower, absolute, len(phrase), 260)
			if !explicitNonClaimContext(clause) &&
				persistentObjectMemoryClaimContext(phrase, clause) {
				claims = append(claims, phrase)
			}
			searchFrom = absolute + len(phrase)
		}
	}
	sort.Strings(claims)
	return compactStrings(claims)
}

func persistentObjectMemoryClaimContext(phrase string, clause string) bool {
	switch phrase {
	case "object memory",
		"persistent memory",
		"persistent/object memory",
		"object/persistent memory":
		for _, qualifier := range []string{
			"production",
			"prod_ready",
			"release-ready",
			"release ready",
			"supported",
			"current",
			"ships",
			"backed by",
		} {
			if strings.Contains(clause, qualifier) {
				return true
			}
		}
		return false
	default:
		return true
	}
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
	if index < 0 || index >= len(text) ||
		!strings.ContainsRune(".!?", rune(text[index])) {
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
		"not a benchmark",
		"not a full",
		"not full",
		"not a runtime measurement",
		"not complete",
		"not leak-free",
		"not leak free",
		"not memory 100",
		"not a clean release-candidate",
		"not clean release-candidate",
		"no official",
		"no fastest",
		"no target parity",
		"no leak-free",
		"no leak free",
		"no memory 100",
		"no arbitrary unsafe",
		"no broad memory",
		"no full",
		"makes no",
		"model-only",
		"model only",
		"non-goal",
		"non goal",
		"out of scope",
		"not included",
		"does not include",
		"absent",
		"no production object memory",
		"no production persistent memory",
		"no production actor runtime",
		"no actor production gate passed",
		"no performance superiority",
		"no c++/rust parity",
		"no measured speed comparison",
		"no todium",
		"no memoryfield",
		"no prod_ready",
		"not prod_ready",
		"no prod_ready_proven",
		"not prod_ready_proven",
		"not_claimed",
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

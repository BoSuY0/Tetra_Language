package compiler_test

import (
	"strings"
	"testing"
	compiler "tetra_language/compiler"
)

func TestFeatureRegistryCLICoreCoversDocumentedPublicCommands(t *testing.T) {
	t.Parallel()
	var cliCore compiler.FeatureInfo
	for _, feature := range compiler.FeatureRegistry() {
		if feature.ID == "cli.core" {
			cliCore = feature
			break
		}
	}
	if cliCore.ID == "" {
		t.Fatal("feature registry missing cli.core")
	}

	scopeTokens := map[string]bool{}
	for _, token := range strings.FieldsFunc(cliCore.Scope, func(r rune) bool {
		return r == '/' || r == ',' || r == ' ' || r == ';'
	}) {
		scopeTokens[token] = true
	}
	for _, command := range []string{
		"check",
		"build",
		"run",
		"fmt",
		"test",
		"doc",
		"doctor",
		"targets",
		"features",
		"formats",
		"new",
		"interface",
		"project",
		"workspace",
		"smoke",
		"eco",
		"clean",
		"version",
		"lsp",
	} {
		if !scopeTokens[command] {
			t.Fatalf(
				"cli.core scope missing documented public command %q: %q",
				command,
				cliCore.Scope,
			)
		}
	}
}

func TestFeatureRegistryDeclaresSurfaceDirectionAndLegacyMetadataBoundary(
	t *testing.T,
) {
	t.Parallel()
	byID := map[string]compiler.FeatureInfo{}
	for _, feature := range compiler.FeatureRegistry() {
		byID[feature.ID] = feature
	}

	wantCurrentSurface := map[string][]string{
		"ui.surface-core": {
			"surface-v1-linux-web",
			"pure-Tetra UI",
			"Host ABI",
		},
		"ui.surface-headless":  {"release-test target", "deterministic"},
		"ui.surface-linux-x64": {"linux-x64-release-window-v1", "Wayland shm"},
		"ui.surface-web-wasm": {
			"wasm32-web-browser-canvas-release-v1",
			"browser canvas",
		},
		"ui.surface-component-model": {"component-tree-api", "release subset"},
		"ui.surface-toolkit-v1":      {"production-widgets-v1", "TextBox", "Checkbox"},
		"ui.surface-text-input-v1": {
			"production-text-input-v1",
			"clipboard",
			"composition",
		},
		"ui.surface-accessibility-v1": {"platform-bridge-v1", "supported targets"},
	}
	for id, wantPhrases := range wantCurrentSurface {
		feature, ok := byID[id]
		if !ok {
			t.Fatalf("feature registry missing %s", id)
		}
		if feature.Status != compiler.FeatureStatusCurrent {
			t.Fatalf(
				"feature %s status = %q, want current Surface v1 release scope",
				id,
				feature.Status,
			)
		}
		for _, want := range wantPhrases {
			if !strings.Contains(feature.Scope+" "+feature.Stability, want) {
				t.Fatalf(
					"feature %s missing %q in scope/stability: %#v",
					id,
					want,
					feature,
				)
			}
		}
		if len(feature.Docs) == 0 ||
			!hasFeatureDoc(feature.Docs, "docs/spec/surface/surface_v1.md") {
			t.Fatalf(
				"feature %s docs = %#v, want docs/spec/surface/surface_v1.md",
				id,
				feature.Docs,
			)
		}
	}

	blockSystem, ok := byID["ui.surface-block-system"]
	if !ok {
		t.Fatal("feature registry missing ui.surface-block-system")
	}
	if blockSystem.Status != compiler.FeatureStatusExperimental {
		t.Fatalf(
			"ui.surface-block-system status = %q, want experimental",
			blockSystem.Status,
		)
	}
	for _, want := range []string{
		"tetra.surface.block-system.gate.v1",
		"block_system.memory_budget",
		"reports/surface-block/p18-budget",
		"same-commit target evidence",
		"no production Block claim",
	} {
		if !strings.Contains(blockSystem.Scope+" "+blockSystem.Stability, want) {
			t.Fatalf(
				"ui.surface-block-system missing P19 truth-boundary phrase %q: %#v",
				want,
				blockSystem,
			)
		}
	}

	for _, id := range []string{
		"ui.surface-minimal-toolkit",
		"ui.surface-toolkit-reuse-v1",
		"ui.surface-accessibility-metadata-tree-v1",
	} {
		feature, ok := byID[id]
		if !ok {
			t.Fatalf("feature registry missing historical Surface feature %s", id)
		}
		if feature.Status == compiler.FeatureStatusCurrent {
			t.Fatalf(
				"historical Surface feature %s must not be current: %#v",
				id,
				feature,
			)
		}
		if !strings.Contains(feature.Scope+" "+feature.Stability, "absorbed by") &&
			!strings.Contains(feature.Scope+" "+feature.Stability, "internal layer") {
			t.Fatalf(
				"historical Surface feature %s missing absorbed/internal note: %#v",
				id,
				feature,
			)
		}
	}

	for _, id := range []string{
		"ui.surface-macos-x64",
		"ui.surface-windows-x64",
		"ui.surface-wasm32-wasi",
	} {
		feature, ok := byID[id]
		if !ok {
			t.Fatalf("feature registry missing unsupported Surface target %s", id)
		}
		if feature.Status != compiler.FeatureStatusUnsupported {
			t.Fatalf("feature %s status = %q, want unsupported", id, feature.Status)
		}
		if !strings.Contains(
			feature.Scope+" "+feature.Stability,
			"no production target evidence",
		) {
			t.Fatalf(
				"unsupported Surface target %s missing evidence boundary: %#v",
				id,
				feature,
			)
		}
	}

	metadata := byID["ui.metadata-v1"]
	for _, want := range []string{
		"legacy metadata compatibility",
		"not the new Tetra Surface runtime",
	} {
		if !strings.Contains(metadata.Scope+" "+metadata.Stability, want) {
			t.Fatalf("ui.metadata-v1 missing legacy boundary %q: %#v", want, metadata)
		}
	}
}

func TestVerifiedTrackCitesMasterPlanAuditDocs(t *testing.T) {
	t.Parallel()
	var verified compiler.FeatureInfo
	for _, feature := range compiler.FeatureRegistry() {
		if feature.ID == "compiler.verified-track" {
			verified = feature
			break
		}
	}
	if verified.ID == "" {
		t.Fatal("feature registry missing compiler.verified-track")
	}
	for _, want := range []string{
		"docs/audits/master-plan/master-plan-final-20260602.md",
		"docs/audits/master-plan/master-plan-final-20260602-artifact-map.md",
		"docs/audits/performance/truthful-performance-core-baseline.md",
		"docs/audits/compiler/safety/safe-borrow-returns-v1.md",
		"docs/audits/compiler/safety/noalias-mutable-borrow-v1.md",
		"docs/audits/compiler/safety/lifetime-module-boundaries-v1.md",
		"docs/audits/memory/ram-raw/implicit-region-lowering-readiness-v1.md",
		"docs/audits/memory/ram-raw/request-task-region-v1.md",
		"docs/audits/runtime/actors/thread-per-core-allocator-v1.md",
		"docs/audits/memory/ram-raw/raw-pointer-bounds-metadata-v1.md",
		"docs/audits/compiler/backend/backend-coverage-audit-v1.md",
		"docs/audits/compiler/backend/value-ssa-ir-v1.md",
		"docs/audits/compiler/backend/register-backend-coverage-expansion-v1.md",
		"docs/audits/compiler/backend/backend-differential-validation-v1.md",
		"docs/audits/compiler/optimizer/optimizer-pass-contract-v1.md",
		"docs/audits/compiler/optimizer/optimizer-core-coverage-v1.md",
		"docs/audits/compiler/optimizer/vectorization-v1.md",
		"docs/audits/compiler/optimizer/pgo-lto-target-cpu-v1.md",
		"docs/audits/runtime/actors/actor-runtime-production-boundary-v1.md",
		"docs/audits/runtime/actors/typed-actor-ownership-transfer-v1.md",
		"docs/audits/runtime/actors/per-core-scheduler-v1.md",
		"docs/audits/runtime/actors/async-io-reactor-v1.md",
		"docs/audits/runtime/services/region-aware-stdlib-v1.md",
		"docs/audits/compiler/language/stable-generic-collections-v1.md",
	} {
		if !hasFeatureDoc(verified.Docs, want) {
			t.Fatalf("compiler.verified-track docs = %#v, want %s", verified.Docs, want)
		}
	}
}

func hasFeatureDoc(docs []string, want string) bool {
	for _, doc := range docs {
		if doc == want {
			return true
		}
	}
	return false
}

func TestFeatureRegistryReturnsDefensiveCopy(t *testing.T) {
	t.Parallel()
	features := compiler.FeatureRegistry()
	features[0].ID = "mutated"
	features[0].Docs[0] = "mutated.md"
	fresh := compiler.FeatureRegistry()
	if fresh[0].ID == "mutated" || fresh[0].Docs[0] == "mutated.md" {
		t.Fatalf("FeatureRegistry did not return a defensive copy: %#v", fresh[0])
	}
}

func TestManifestBuiltinsExposeCanonicalSafetyEffectsAndPolicies(t *testing.T) {
	t.Parallel()
	manifest, err := compiler.GetManifest()
	if err != nil {
		t.Fatalf("GetManifest: %v", err)
	}

	allowedEffects := map[string]bool{
		"actors": true, "alloc": true, "budget": true, "capability": true,
		"control": true, "io": true, "islands": true, "link": true,
		"mem": true, "mmio": true, "privacy": true, "runtime": true, "surface": true,
		"tasks": true,
	}
	for _, builtin := range manifest.Builtins {
		for _, effect := range builtin.Effects {
			if !allowedEffects[effect] {
				t.Fatalf(
					"builtin %s exposes non-canonical effect %q in manifest",
					builtin.Name,
					effect,
				)
			}
		}
	}

	byName := map[string]compiler.BuiltinManifest{}
	for _, builtin := range manifest.Builtins {
		byName[builtin.Name] = builtin
	}
	for name, want := range map[string]struct {
		effects      string
		unsafePolicy string
	}{
		"core.cap_io":          {effects: "capability,io", unsafePolicy: "always"},
		"core.cap_mem":         {effects: "capability,mem", unsafePolicy: "always"},
		"core.consent_token":   {effects: "privacy", unsafePolicy: "never"},
		"core.secret_seal_i32": {effects: "privacy", unsafePolicy: "never"},
	} {
		got, ok := byName[name]
		if !ok {
			t.Fatalf("manifest missing builtin %s", name)
		}
		if strings.Join(got.Effects, ",") != want.effects ||
			got.UnsafePolicy != want.unsafePolicy {
			t.Fatalf(
				"manifest builtin %s = effects=%q unsafe_policy=%q, want effects=%q unsafe_policy=%q",
				name,
				strings.Join(got.Effects, ","),
				got.UnsafePolicy,
				want.effects,
				want.unsafePolicy,
			)
		}
	}

	island, ok := byName["core.island_make_i32"]
	if !ok {
		t.Fatalf("manifest missing builtin core.island_make_i32")
	}
	if island.UnsafePolicy != "conditional" ||
		!strings.Contains(island.UnsafeDetails, "requires unsafe") {
		t.Fatalf("manifest builtin core.island_make_i32 = %#v", island)
	}
}

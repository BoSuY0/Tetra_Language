package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateSurfaceMorphStableCandidateAcceptsContract(t *testing.T) {
	path := writeMorphStableCandidateFixture(t, validMorphStableCandidateFixture(t))
	if err := validateSurfaceMorphStableCandidate(path); err != nil {
		t.Fatalf("validateSurfaceMorphStableCandidate failed: %v", err)
	}
}

func TestValidateSurfaceMorphStableCandidateRejectsMissingStableSchema(t *testing.T) {
	fixture := validMorphStableCandidateFixture(t)
	delete(fixture["stable_schemas"].(map[string]any), "variant")
	path := writeMorphStableCandidateFixture(t, fixture)

	err := validateSurfaceMorphStableCandidate(path)
	if err == nil {
		t.Fatalf("expected missing variant stable schema to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "variant") {
		t.Fatalf("error = %v, want variant diagnostic", err)
	}
}

func TestValidateSurfaceMorphStableCandidateRejectsProductionWithoutTargetEvidence(
	t *testing.T,
) {
	fixture := validMorphStableCandidateFixture(t)
	fixture["production_claim"] = true
	fixture["required_target_evidence"] = []any{"headless"}
	path := writeMorphStableCandidateFixture(t, fixture)

	err := validateSurfaceMorphStableCandidate(path)
	if err == nil {
		t.Fatalf("expected production claim without target evidence to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "target evidence") {
		t.Fatalf("error = %v, want target evidence diagnostic", err)
	}
}

func TestValidateSurfaceMorphStableCandidateRejectsRecipeOutputButton(t *testing.T) {
	fixture := validMorphStableCandidateFixture(t)
	recipe := fixture["recipe_contract"].(map[string]any)
	recipe["allowed_outputs"] = []any{"Block", "Button"}
	path := writeMorphStableCandidateFixture(t, fixture)

	err := validateSurfaceMorphStableCandidate(path)
	if err == nil {
		t.Fatalf("expected recipe output Button to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "button") {
		t.Fatalf("error = %v, want Button diagnostic", err)
	}
}

func TestValidateSurfaceMorphStableCandidateRejectsEnabledBeforeP20(t *testing.T) {
	fixture := validMorphStableCandidateFixture(t)
	fixture["validator_enabled"] = true
	path := writeMorphStableCandidateFixture(t, fixture)

	err := validateSurfaceMorphStableCandidate(path)
	if err == nil {
		t.Fatalf("expected enabled stable promotion validator to fail before P20+")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "disabled") {
		t.Fatalf("error = %v, want disabled diagnostic", err)
	}
}

func TestValidateSurfaceMorphStableCandidateRejectsMissingRendererOwnedStableProofGate(
	t *testing.T,
) {
	fixture := validMorphStableCandidateFixture(t)
	fixture["promotion_gates"] = []any{
		"validate-surface-morph-report",
		"validate-surface-claims",
		"surface block-system gate",
		"visual regression gate",
		"target-host evidence",
	}
	path := writeMorphStableCandidateFixture(t, fixture)

	err := validateSurfaceMorphStableCandidate(path)
	if err == nil {
		t.Fatalf("expected missing renderer-owned stable proof gate to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "renderer-owned stable proof") {
		t.Fatalf("error = %v, want renderer-owned stable proof diagnostic", err)
	}
}

func validMorphStableCandidateFixture(t *testing.T) map[string]any {
	t.Helper()
	raw := []byte(("{\n  \"schema\": \"tetra.surface.morph.stable-candidate.v1\"," +
		"\n  \"status\": \"design-freeze\",\n  \"current_tier\": \"EXPE" +
		"RIMENTAL\",\n  \"target_tier\": \"PROD_STABLE_SCOPED\",\n  \"s" +
		"urface_scope\": \"surface-v1-linux-web\",\n  \"production_clai" +
		"m\": false,\n  \"validator_enabled\": false,\n  \"disabled_unt" +
		"il\": \"P20+\",\n  \"required_target_evidence\": [\"headless\"" +
		", \"linux-x64-real-window\", \"wasm32-web-browser-canvas\"],\n" +
		"  \"stable_schemas\": {\n    \"token_graph\": {\"schema\": \"t" +
		"etra.surface.morph.token-graph.v1\", \"required_fields\": [\"s" +
		"chema\", \"namespace\", \"version\", \"hash\", \"source_of_tru" +
		"th\", \"explicit_imports\", \"no_global_cascade\", \"fixed_ove" +
		"rride_order\", \"categories\", \"tokens\", \"density_dpi\", \"" +
		"diagnostics\"], \"backward_compatibility\": [\"versioned_schem" +
		"a\", \"additive_fields_only\"]},\n    \"material\": {\"schema" +
		"\": \"tetra.surface.morph.material.v1\", \"required_fields\": " +
		"[\"name\", \"paint_stack\", \"fill\", \"border\", \"radius\", " +
		"\"shadow\", \"overlay\"], \"backward_compatibility\": [\"versi" +
		"oned_schema\", \"additive_fields_only\"]},\n    \"affordance\"" +
		": {\"schema\": \"tetra.surface.morph.affordance.v1\", \"requir" +
		"ed_fields\": [\"name\", \"role\", \"focusable\", \"action\", " +
		"\"input\", \"projects_accessibility\"], \"backward_compatibili" +
		"ty\": [\"versioned_schema\", \"additive_fields_only\"]},\n    " +
		"\"recipe\": {\"schema\": \"tetra.surface.morph.recipe.v1\", \"" +
		"required_fields\": [\"name\", \"output\", \"slots\", \"inputs" +
		"\", \"expands_to_block_graph\"], \"backward_compatibility\": [" +
		"\"versioned_schema\", \"additive_fields_only\"]},\n    \"varia" +
		"nt\": {\"schema\": \"tetra.surface.morph.variant.v1\", \"requi" +
		"red_fields\": [\"name\", \"state_lenses\", \"materials\", \"mo" +
		"tion\"], \"backward_compatibility\": [\"versioned_schema\", \"" +
		"additive_fields_only\"]},\n    \"state_lens\": {\"schema\": \"" +
		"tetra.surface.morph.state-lens.v1\", \"required_fields\": [\"s" +
		"elector\", \"property\", \"deterministic\"], \"backward_compat" +
		"ibility\": [\"versioned_schema\", \"additive_fields_only\"]}," +
		"\n    \"motion_preset\": {\"schema\": \"tetra.surface.morph.mo" +
		"tion-preset.v1\", \"required_fields\": [\"name\", \"duration_m" +
		"s\", \"curve\", \"properties\", \"reduced_motion\", \"determin" +
		"istic_time\"], \"backward_compatibility\": [\"versioned_schema" +
		"\", \"additive_fields_only\"]},\n    \"accessibility_projectio" +
		"n\": {\"schema\": \"tetra.surface.morph.accessibility-projecti" +
		"on.v1\", \"required_fields\": [\"schema\", \"derived_from_bloc" +
		"k_graph\", \"safety_overrides_win\", \"snapshot_evidence\", \"" +
		"required_fields\", \"roles\"], \"backward_compatibility\": [\"" +
		"versioned_schema\", \"additive_fields_only\"]}\n  },\n  \"reci" +
		"pe_contract\": {\n    \"allowed_outputs\": [\"Block\"],\n    " +
		"\"forbidden_outputs\": [\"Button\", \"Card\", \"TextField\", " +
		"\"TextBox\", \"Sidebar\", \"Modal\"],\n    \"requires_expands_" +
		"to_block_graph\": true,\n    \"requires_no_hidden_app_state\":" +
		" true,\n    \"requires_no_platform_widgets\": true,\n    \"req" +
		"uires_no_core_primitive_promotion\": true\n  },\n  \"promotion" +
		"_gates\": [\"validate-surface-morph-report\", \"validate-surfa" +
		"ce-claims\", \"surface block-system gate\", \"visual regressio" +
		"n gate\", \"target-host evidence\", \"renderer-owned stable pr" +
		"oof\"],\n  \"nonclaims\": [\"not production Morph today\", \"n" +
		"o React runtime\", \"no Electron runtime\", \"no CSS cascade r" +
		"untime\", \"no platform-native widgets\"]\n}"))
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return out
}

func writeMorphStableCandidateFixture(t *testing.T, value map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "surface-morph-stable-candidate.json")
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

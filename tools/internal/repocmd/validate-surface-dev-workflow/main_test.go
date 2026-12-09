package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunValidatesSurfaceDevWorkflowReport(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-dev-workflow.json")
	if err := os.WriteFile(
		reportPath,
		[]byte(validSurfaceDevWorkflowReportJSON()),
		0o644,
	); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := run([]string{"--report", reportPath}); err != nil {
		t.Fatalf("run failed: %v", err)
	}
}

func TestRunRejectsHotReloadClaim(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-dev-workflow.json")
	raw := strings.Replace(
		validSurfaceDevWorkflowReportJSON(),
		`"hot_reload_claim":false`,
		`"hot_reload_claim":true`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := run([]string{"--report", reportPath})
	if err == nil {
		t.Fatalf("expected hot reload claim to fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "hot reload") {
		t.Fatalf("error = %v, want hot reload diagnostic", err)
	}
}

func validSurfaceDevWorkflowReportJSON() string {
	return ("{\"schema\":\"tetra.surface.dev-workflow.v1\",\"model\":\"surf" +
		"ace-dev-workflow-v1\",\"release_scope\":\"surface-v1-linux-web" +
		"\",\"command\":\"tetra surface dev\",\"source\":\"reports/surf" +
		"ace-electron-react-beauty-production/P19/dev-workflow/dev-fixt" +
		"ure/app/main.tetra\",\"target\":\"linux-x64\",\"mode\":\"fast-" +
		"rebuild\",\"reload_semantics\":\"fast-rebuild\",\"process_rest" +
		"art_required\":true,\"hot_reload_claim\":false,\"watch\":false" +
		",\"supported_targets\":[\"headless\",\"linux-x64\",\"wasm32-we" +
		"b\"],\"steps\":[{\"name\":\"initial build\",\"kind\":\"initial" +
		"\",\"changed_path\":\"\",\"output_path\":\"reports/surface-ele" +
		"ctron-react-beauty-production/P19/dev-workflow/dev-artifacts/i" +
		"nitial/app\",\"duration_ms\":25,\"compiled_modules\":[\"app.ma" +
		"in\",\"design.recipes\",\"design.tokens\"],\"cache_hits\":[]," +
		"\"pass\":true},{\"name\":\"warm rebuild\",\"kind\":\"warm-cach" +
		"e\",\"changed_path\":\"\",\"output_path\":\"reports/surface-el" +
		"ectron-react-beauty-production/P19/dev-workflow/dev-artifacts/" +
		"warm/app\",\"duration_ms\":3,\"compiled_modules\":[],\"cache_h" +
		"its\":[\"app.main\",\"design.recipes\",\"design.tokens\"],\"pa" +
		"ss\":true},{\"name\":\"token rebuild\",\"kind\":\"token-change" +
		"\",\"changed_path\":\"reports/surface-electron-react-beauty-pr" +
		"oduction/P19/dev-workflow/dev-fixture/design/tokens.tetra\",\"" +
		"output_path\":\"reports/surface-electron-react-beauty-producti" +
		"on/P19/dev-workflow/dev-artifacts/token/app\",\"duration_ms\":" +
		"8,\"compiled_modules\":[\"design.tokens\"],\"cache_hits\":[\"a" +
		"pp.main\",\"design.recipes\"],\"pass\":true},{\"name\":\"recip" +
		"e rebuild\",\"kind\":\"recipe-change\",\"changed_path\":\"repo" +
		"rts/surface-electron-react-beauty-production/P19/dev-workflow/" +
		"dev-fixture/design/recipes.tetra\",\"output_path\":\"reports/s" +
		"urface-electron-react-beauty-production/P19/dev-workflow/dev-a" +
		"rtifacts/recipe/app\",\"duration_ms\":7,\"compiled_modules\":[" +
		"\"design.recipes\"],\"cache_hits\":[\"app.main\",\"design.toke" +
		"ns\"],\"pass\":true},{\"name\":\"source rebuild\",\"kind\":\"s" +
		"ource-change\",\"changed_path\":\"reports/surface-electron-rea" +
		"ct-beauty-production/P19/dev-workflow/dev-fixture/app/main.tet" +
		"ra\",\"output_path\":\"reports/surface-electron-react-beauty-p" +
		"roduction/P19/dev-workflow/dev-artifacts/source/app\",\"durati" +
		"on_ms\":9,\"compiled_modules\":[\"app.main\"],\"cache_hits\":[" +
		"\"design.recipes\",\"design.tokens\"],\"pass\":true}],\"source" +
		"_diagnostics\":[{\"kind\":\"token\",\"path\":\"reports/surface" +
		"-electron-react-beauty-production/P19/dev-workflow/dev-fixture" +
		"/design/tokens.tetra\",\"line\":1,\"column\":1,\"code\":\"SURF" +
		"ACE_DEV_TOKEN_PATH\",\"message\":\"token file participates in " +
		"Surface fast rebuild\",\"severity\":\"info\",\"pass\":true},{" +
		"\"kind\":\"recipe\",\"path\":\"reports/surface-electron-react-" +
		"beauty-production/P19/dev-workflow/dev-fixture/design/recipes." +
		"tetra\",\"line\":1,\"column\":1,\"code\":\"SURFACE_DEV_RECIPE_" +
		"PATH\",\"message\":\"recipe file participates in Surface fast " +
		"rebuild\",\"severity\":\"info\",\"pass\":true},{\"kind\":\"sou" +
		"rce\",\"path\":\"reports/surface-electron-react-beauty-product" +
		"ion/P19/dev-workflow/dev-fixture/app/main.tetra\",\"line\":1," +
		"\"column\":1,\"code\":\"SURFACE_DEV_SOURCE_PATH\",\"message\":" +
		"\"source file participates in Surface fast rebuild\",\"severit" +
		"y\":\"info\",\"pass\":true}],\"negative_guards\":{\"no_hot_rel" +
		"oad_claim\":true,\"full_restart_documented_as_fast_rebuild\":t" +
		"rue,\"no_electron_dev_server\":true,\"no_react_fast_refresh\":" +
		"true,\"no_dom_hot_reload\":true},\"pass\":true}") + "\n"
}

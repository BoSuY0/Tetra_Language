package surfacerenderer

import (
	"strings"
	"testing"
)

func TestValidateReportAcceptsSoftwareOnlyDecisionGate(t *testing.T) {
	raw := []byte(validSurfaceRendererReport())
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}
}

func TestValidateReportRejectsGPUProductionWithoutBackendReports(t *testing.T) {
	raw := strings.Replace(validSurfaceRendererReport(),
		`"production_claim": false`,
		`"production_claim": true`,
		1)
	raw = strings.Replace(raw,
		`"status": "experimental"`,
		`"status": "production"`,
		1)
	raw = strings.Replace(raw,
		`"target_host_backend_reports": []`,
		`"target_host_backend_reports": []`,
		1)
	err := ValidateReport([]byte(raw))
	requireRendererIssue(t, err, "gpu")
	requireRendererIssue(t, err, "target-host")
}

func TestValidateReportRejectsMissingCompositorCapability(t *testing.T) {
	raw := strings.Replace(validSurfaceRendererReport(),
		`"texture_atlas"`,
		`"texture-cache"`,
		1)
	err := ValidateReport([]byte(raw))
	requireRendererIssue(t, err, "texture_atlas")
}

func TestValidateReportRejectsDocsGPUProductionOverclaim(t *testing.T) {
	raw := strings.Replace(validSurfaceRendererReport(),
		`"docs_gpu_production_rejected": true`,
		`"docs_gpu_production_rejected": false`,
		1)
	err := ValidateReport([]byte(raw))
	requireRendererIssue(t, err, "docs")
	requireRendererIssue(t, err, "gpu")
}

func requireRendererIssue(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected issue containing %q, got nil", want)
	}
	if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
		t.Fatalf("error = %v, want substring %q", err, want)
	}
}

func validSurfaceRendererReport() string {
	return ("{\n  \"schema\": \"tetra.surface.renderer-backend.v1\",\n  \"s" +
		"tatus\": \"pass\",\n  \"decision\": \"software-only-prod-go-gp" +
		"u-experimental\",\n  \"scope\": \"surface-prod-scoped-linux-we" +
		"b\",\n  \"producer\": \"tools/internal/repocmd/validate-surface-renderer-re" +
		"port\",\n  \"git_head\": \"0123456789abcdef0123456789abcdef012" +
		"34567\",\n  \"software_baseline\": {\n    \"backend\": \"softw" +
		"are-rgba\",\n    \"production_path\": true,\n    \"evidence_sc" +
		"hema\": \"tetra.surface.software-renderer.v1\",\n    \"release" +
		"_gate\": \"scripts/release/surface/release-gate.sh\",\n    \"r" +
		"eport\": \"reports/surface-release-v1-p06-rerun/block-system/h" +
		"eadless/surface-headless-block-system.json\"\n  },\n  \"gpu_co" +
		"mpositor\": {\n    \"status\": \"experimental\",\n    \"produc" +
		"tion_claim\": false,\n    \"required_capabilities\": [\n      " +
		"\"layer_compositing\",\n      \"transforms\",\n      \"clippin" +
		"g\",\n      \"texture_atlas\",\n      \"vsync_frame_timing\"\n" +
		"    ],\n    \"target_host_backend_reports\": [],\n    \"fallba" +
		"ck\": \"software-rgba\",\n    \"same_scene_equivalence\": fals" +
		"e\n  },\n  \"target_host_requirements\": [\n    \"linux target" +
		"-host GPU smoke\",\n    \"web compositor/canvas evidence\",\n " +
		"   \"Windows/macOS target-host GPU evidence if claimed\"\n  ]," +
		"\n  \"nonclaims\": [\n    \"GPU renderer production\",\n    \"" +
		"GPU compositor production\",\n    \"Windows/macOS GPU backend " +
		"parity\"\n  ],\n  \"negative_guards\": {\n    \"gpu_production" +
		"_without_backend_reports_rejected\": true,\n    \"docs_gpu_pro" +
		"duction_rejected\": true,\n    \"software_only_prod_stable_all" +
		"owed\": true\n  },\n  \"cases\": [\n    {\"name\":\"software-o" +
		"nly scoped production go decision\",\"kind\":\"positive\",\"ra" +
		"n\":true,\"pass\":true},\n    {\"name\":\"gpu production witho" +
		"ut target-host backend reports rejected\",\"kind\":\"negative" +
		"\",\"ran\":true,\"pass\":true},\n    {\"name\":\"docs gpu rend" +
		"erer production overclaim rejected\",\"kind\":\"negative\",\"r" +
		"an\":true,\"pass\":true}\n  ]\n}\n")
}

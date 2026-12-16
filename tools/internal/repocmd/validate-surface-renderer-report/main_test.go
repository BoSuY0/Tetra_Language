package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateSurfaceRendererReportAcceptsValidReportFile(t *testing.T) {
	path := writeRendererReportFixture(t, validSurfaceRendererReportJSON())
	if err := validateSurfaceRendererReport(path); err != nil {
		t.Fatalf("validateSurfaceRendererReport failed: %v", err)
	}
}

func TestValidateSurfaceRendererReportRejectsGPUProductionWithoutBackendReports(
	t *testing.T,
) {
	raw := strings.Replace(validSurfaceRendererReportJSON(),
		`"production_claim": false`,
		`"production_claim": true`,
		1)
	raw = strings.Replace(raw,
		`"status": "experimental"`,
		`"status": "production"`,
		1)
	path := writeRendererReportFixture(t, raw)

	err := validateSurfaceRendererReport(path)
	if err == nil {
		t.Fatalf(
			"expected GPU production claim without target-host backend reports to fail",
		)
	}
	for _, want := range []string{"gpu", "target-host"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("error = %v, want %q", err, want)
		}
	}
}

func writeRendererReportFixture(t *testing.T, raw string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "surface-renderer-backend.json")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func validSurfaceRendererReportJSON() string {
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

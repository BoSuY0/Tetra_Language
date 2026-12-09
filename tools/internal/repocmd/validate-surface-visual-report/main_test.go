package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/tools/validators/surface"
)

func TestRunValidatesSurfaceVisualReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "visual.json")
	if err := os.WriteFile(path, validVisualReportJSONForCLI(), 0o644); err != nil {
		t.Fatalf("write visual report: %v", err)
	}
	if err := run([]string{"--report", path}); err != nil {
		t.Fatalf("run validate-surface-visual-report: %v", err)
	}
}

func TestRunRejectsScreenshotOnlySurfaceVisualReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "visual.json")
	raw := screenshotOnlyVisualReportJSONForCLI(t)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write visual report: %v", err)
	}
	if err := run([]string{"--report", path}); err == nil {
		t.Fatalf("expected screenshot-only visual report to fail")
	}
}

func screenshotOnlyVisualReportJSONForCLI(t *testing.T) []byte {
	t.Helper()
	var report surface.VisualRegressionReport
	if err := json.Unmarshal(validVisualReportJSONForCLI(), &report); err != nil {
		t.Fatalf("decode valid visual report fixture: %v", err)
	}
	report.Apps[0].Targets[0].ScreenshotOnly = true
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatalf("marshal screenshot-only visual report: %v", err)
	}
	return raw
}

func validVisualReportJSONForCLI() []byte {
	return []byte(("{\n  \"schema\": \"tetra.surface.visua" +
		"l-regression.v1\",\n  \"status\": \"pa" +
		"ss\",\n  \"git_head\": \"c0258b63a6367" +
		"75b114d69d31cb7832fc3991b05\",\n  \"go" +
		"lden_set\": \"surface-visual-regressio" +
		"n-v1\",\n  \"golden_hash\": \"sha256:b" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" +
		"bbbbbbbbbbbbbbbbbbbbbbbbb\",\n  \"requ" +
		"ired_targets\": [\"headless\"],\n  \"r" +
		"equired_sources\": [\"examples/apps/surface" +
		"/block_core/surface_block_system.tetra" +
		"\"],\n  \"apps\": [{\n    \"name\": \"" +
		"surface-block-system\",\n    \"source" +
		"\": \"examples/apps/surface/block_core/surf" +
		"ace_block_system.tetra\",\n    \"refer" +
		"ence_app\": true,\n    \"targets\": [{" +
		"\n      \"target\": \"headless\",\n   " +
		"   \"runtime_report\": \"reports/surfa" +
		"ce-visual/headless/surface-headless-bl" +
		"ock-system.json\",\n      \"runtime_sc" +
		"hema\": \"") + surface.SchemaV1 + (("\",\n      \"git_head\": \"c0258b63a63" +
		"6775b114d69d31cb7832fc39") +
		"91b05\",\n      \"golden_git_head\": \"c0258b63a636775b114d69d" +
		"31cb7832fc3991b05\",\n      \"renderer\": \"software-rgba\",\n" +
		"      \"block_graph_evidence\": true,\n      \"token_theme_evi" +
		"dence\": true,\n      \"layout_evidence\": true,\n      \"acce" +
		"ssibility_evidence\": true,\n      \"performance_evidence\": t" +
		"rue,\n      \"frames\": [{\n        \"order\": 1,\n        \"l" +
		"abel\": \"initial\",\n        \"width\": 320,\n        \"heigh" +
		"t\": 200,\n        \"stride\": 1280,\n        \"checksum\": \"" +
		"sha256:1111111111111111111111111111111111111111111111111111111" +
		"111111111\",\n        \"golden_checksum\": \"sha256:1111111111" +
		"111111111111111111111111111111111111111111111111111111\",\n   " +
		"     \"artifact_path\": \"reports/surface-visual/headless/fram" +
		"es/initial.rgba\",\n        \"artifact_sha256\": \"sha256:1111" +
		"111111111111111111111111111111111111111111111111111111111111\"" +
		",\n        \"artifact_format\": \"rgba\",\n        \"golden_ar" +
		"tifact_path\": \"reports/surface/goldens/headless/initial.rgba" +
		"\",\n        \"golden_artifact_sha256\": \"sha256:111111111111" +
		"1111111111111111111111111111111111111111111111111111\",\n     " +
		"   \"tolerance_pixels\": 4,\n        \"tolerance_ratio_milli\"" +
		": 1,\n        \"tolerance_channel_delta\": 1,\n        \"pass" +
		"\": true\n      }]\n    }]\n  }],\n  \"negative_guards\": {\n " +
		"   \"screenshot_only_rejected\": true,\n    \"stale_golden_rej" +
		"ected\": true,\n    \"major_drift_rejected\": true,\n    \"mis" +
		"sing_block_graph_rejected\": true,\n    \"missing_layout_rejec" +
		"ted\": true,\n    \"missing_accessibility_rejected\": true,\n " +
		"   \"missing_performance_rejected\": true,\n    \"self_golden_" +
		"rejected\": true,\n    \"metadata_checksum_rejected\": true,\n" +
		"    \"fixture_frame_only_rejected\": true,\n    \"missing_png_" +
		"or_rgba_artifact_rejected\": true\n  }\n}"))
}

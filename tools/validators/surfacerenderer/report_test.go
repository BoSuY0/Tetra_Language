package surfacerenderer

import (
	"encoding/json"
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
	raw, err := json.MarshalIndent(validSurfaceRendererReportValue(), "", "  ")
	if err != nil {
		panic(err)
	}
	return string(raw) + "\n"
}

func validSurfaceRendererReportValue() Report {
	return Report{
		Schema:                 SchemaV1,
		Status:                 "pass",
		Decision:               rendererDecision,
		Scope:                  ScopeSurfaceProdScopedLinuxWeb,
		Producer:               rendererProducer,
		GitHead:                "0123456789abcdef0123456789abcdef01234567",
		SoftwareBaseline:       validRendererSoftwareBaseline(),
		GPUCompositor:          validRendererGPUCompositor(),
		TargetHostRequirements: validRendererTargetHostRequirements(),
		NonClaims:              validRendererNonClaims(),
		NegativeGuards: NegativeGuardsReport{
			GPUProdNoBackendReportsRejected: true,
			DocsGPUProductionRejected:       true,
			SoftwareOnlyProdStableAllowed:   true,
		},
		Cases: validRendererCases(),
	}
}

func validRendererSoftwareBaseline() SoftwareBaselineReport {
	return SoftwareBaselineReport{
		Backend:        "software-rgba",
		ProductionPath: true,
		EvidenceSchema: softwareRendererSchema,
		ReleaseGate:    "scripts/release/surface/release-gate.sh",
		Report: "reports/surface-release-v1-p06-rerun/block-system/headless/" +
			"surface-headless-block-system.json",
	}
}

func validRendererGPUCompositor() GPUCompositorReport {
	return GPUCompositorReport{
		Status:          "experimental",
		ProductionClaim: false,
		RequiredCapabilities: []string{
			"layer_compositing",
			"transforms",
			"clipping",
			"texture_atlas",
			"vsync_frame_timing",
		},
		TargetHostBackendReports: []TargetHostBackendReport{},
		Fallback:                 "software-rgba",
		SameSceneEquivalence:     false,
	}
}

func validRendererTargetHostRequirements() []string {
	return []string{
		"linux target-host GPU smoke",
		"web compositor/canvas evidence",
		"Windows/macOS target-host GPU evidence if claimed",
	}
}

func validRendererNonClaims() []string {
	return []string{
		"GPU renderer production",
		"GPU compositor production",
		"Windows/macOS GPU backend parity",
	}
}

func validRendererCases() []CaseReport {
	return []CaseReport{
		{Name: caseSoftwareOnlyProdGo, Kind: "positive", Ran: true, Pass: true},
		{Name: caseGPUProdWithoutBackend, Kind: "negative", Ran: true, Pass: true},
		{Name: caseDocsGPUProductionOverclaim, Kind: "negative", Ran: true, Pass: true},
	}
}

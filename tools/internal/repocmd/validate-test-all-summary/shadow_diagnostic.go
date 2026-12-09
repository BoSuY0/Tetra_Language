package command

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"

	"tetra_language/internal/strictjson"
)

type failureDiagnostic struct {
	Schema string `json:"schema"`
	shadowIdentity
	PlanSHA256   string              `json:"plan_sha256"`
	Failure      shadowFailure       `json:"first_required_failure"`
	Target       string              `json:"target,omitempty"`
	Cause        string              `json:"cause"`
	Summary      diagnosticEvidence  `json:"summary"`
	Log          diagnosticEvidence  `json:"log"`
	Smoke        *diagnosticEvidence `json:"smoke,omitempty"`
	Reproduction diagnosticEvidence  `json:"reproduction"`
}

type diagnosticEvidence struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Path   string `json:"path,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

func (a shadowAttempt) writeFailure(
	out io.Writer, failure shadowFailure, summaryPath, reportDir, format string,
) error {
	d := failureDiagnostic{
		Schema: "tetra.test-all.shadow-failure.v1", shadowIdentity: a.observation.shadowIdentity,
		PlanSHA256: a.observation.PlanSHA256, Failure: failure, Cause: "unknown",
		Summary: diagnosticEvidence{Status: "unavailable", Reason: "bound summary missing or invalid"},
		Log: diagnosticEvidence{
			Status: "unavailable", Reason: "no validated first-failure row to locate its log",
		},
		Reproduction: diagnosticEvidence{
			Status: "unavailable", Reason: "exact argv, input bytes and environment were not retained",
		},
	}
	if summary, err := a.readSummary(summaryPath, format); err == nil {
		index, first := a.firstFailure(summary)
		switch {
		case first == nil || *first != failure || summary.Status != "fail":
			d.Summary.Reason = "bound summary conflicts with the primary failure"
		case validateSummary(summary, func(testAllStep) error { return nil }, nil) != nil:
			d.Summary.Reason = "bound failure summary did not validate"
		default:
			name := filepath.Base(summaryPath)
			d.Summary = a.evidenceRef(name)
			log := summary.Steps[index].Log
			d.Log.Reason = "bound failure log missing or invalid"
			if checkShadowLogPath(reportDir, log) == nil &&
				a.readArtifact(log, filepath.Join(reportDir, log), io.Discard) == nil {
				d.Log = a.evidenceRef(log)
			}
		}
	}
	for _, smoke := range fullSmokeEvidence {
		step := "cross-target build smoke " + smoke.target
		if smoke.runtime {
			step = "host smoke " + smoke.target
		}
		if step != failure.Step && smoke.target+" smoke schema" != failure.Step {
			continue
		}
		d.Target = smoke.target
		ref := diagnosticEvidence{Status: "unavailable", Reason: "bound smoke report missing or invalid"}
		var raw bytes.Buffer
		if a.readArtifact(smoke.file, filepath.Join(reportDir, smoke.file), &raw) == nil &&
			diagnosticSmokeMatches(raw.Bytes(), smoke) {
			ref = a.evidenceRef(smoke.file)
		}
		d.Smoke = &ref
		break
	}
	switch failure.Step {
	case "wasi runner smoke":
		d.Target = "wasm32-wasi"
	case "web runtime browser smoke":
		d.Target = "wasm32-web"
	}
	return json.NewEncoder(out).Encode(d)
}

func (a shadowAttempt) evidenceRef(path string) diagnosticEvidence {
	return diagnosticEvidence{Status: "bound", Path: path, SHA256: a.observation.Artifacts[path]}
}

func diagnosticSmokeMatches(raw []byte, want smokeEvidence) bool {
	var report struct {
		Target string `json:"target"`
		Host   string `json:"host"`
		Cases  []struct {
			Ran *bool `json:"ran"`
		} `json:"cases"`
	}
	if strictjson.DecodeExtensible(raw, &report, strictjson.DefaultLimits()) != nil ||
		report.Target != want.target || (want.runtime && report.Host != want.target) ||
		len(report.Cases) == 0 {
		return false
	}
	for _, result := range report.Cases {
		if result.Ran == nil || (!want.runtime && *result.Ran) {
			return false
		}
	}
	return true
}

package command

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"tetra_language/internal/toon"
)

func validDoctorReportJSON() []byte {
	return []byte(("{\n  \"status\": \"pass\",\n  \"checks\": [\n    {\"name\":\"v" +
		"ersion\",\"status\":\"pass\",\"detail\":\"v0.6.0\"},\n    {\"n" +
		"ame\":\"supported targets\",\"status\":\"pass\",\"detail\":\"l" +
		"inux-x64, windows-x64, macos-x64, wasm32-wasi, wasm32-web\"}," +
		"\n    {\"name\":\"build-only targets\",\"status\":\"pass\"},\n" +
		"    {\"name\":\"planned targets\",\"status\":\"pass\"},\n    {" +
		"\"name\":\"repo root\",\"status\":\"pass\",\"detail\":\"/tmp/t" +
		"etra\"},\n    {\"name\":\"__rt/actors_sysv.tetra\",\"status\":" +
		"\"pass\",\"detail\":\"found\"},\n    {\"name\":\"__rt/actors_w" +
		"in64.tetra\",\"status\":\"pass\",\"detail\":\"found\"},\n    {" +
		"\"name\":\"runtime/selfhost/actors_sysv.tetra\",\"status\":" +
		"\"pass\",\"detail\":\"found\"},\n    {\"name\":\"runtime/selfhost/" +
		"actors_win64.tetra\",\"status\":\"pass\",\"detail\":\"f" +
		"ound\"},\n    {\"name\":\"examples/cli/flow/flow_hello.tetra\",\"s" +
		"tatus\":\"pass\",\"detail\":\"found\"},\n    {\"name\":\"docs/" +
		"generated/manifest.json\",\"status\":\"pass\",\"detail\":\"fou" +
		"nd\"},\n    {\"name\":\"docs manifest version\",\"status\":\"p" +
		"ass\",\"detail\":\"v0.6.0\"},\n    {\"name\":\"docs manifest s" +
		"urface\",\"status\":\"pass\",\"detail\":\"3 targets, 6 runtime" +
		" symbols\"},\n    {\"name\":\"smoke sources\",\"status\":\"pas" +
		"s\",\"detail\":\"40 sources\"},\n    {\"name\":\"runtime expor" +
		"ts\",\"status\":\"pass\",\"detail\":\"4 files, 6 symbols\"},\n" +
		"    {\"name\":\"target metadata\",\"status\":\"pass\",\"detail" +
		"\":\"5 targets, 0 build-only\"},\n    {\"name\":\"tooling comm" +
		"ands\",\"status\":\"pass\",\"detail\":\"fmt, test, doc, smoke," +
		" lsp, eco\"}\n  ]\n}"))
}

func TestValidateDoctorReportAcceptsExpectedShape(t *testing.T) {
	raw := validDoctorReportJSON()
	if err := validateDoctorReport(raw); err != nil {
		t.Fatalf("validate doctor: %v", err)
	}
}

func TestValidateDoctorReportRejectsStaleWin64Path(t *testing.T) {
	const required = "runtime/selfhost/actors_win64.tetra"
	raw := strings.Replace(string(validDoctorReportJSON()), required,
		"compiler/selfhostrt/actors_win64.tetra", 1)
	if err := validateDoctorReport([]byte(raw)); err == nil ||
		!strings.Contains(err.Error(), "missing required check "+required) {
		t.Fatalf("expected missing Win64 runtime source, got %v", err)
	}
}

func TestValidateDoctorReportRequiresBothNativeSchedulerAdapters(t *testing.T) {
	var report doctorReport
	if err := json.Unmarshal(validDoctorReportJSON(), &report); err != nil {
		t.Fatal(err)
	}
	report.Checks = slices.DeleteFunc(report.Checks, func(check doctorCheck) bool {
		return strings.HasPrefix(check.Name, "__rt/")
	})
	for _, name := range []string{
		"actor_scheduler.tetra", "actor_scheduler_linux_x64.tetra", "actor_scheduler_macos_x64.tetra",
	} {
		report.Checks = append(report.Checks, doctorCheck{
			Name: "runtime/selfhost/" + name, Status: "pass",
		})
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDoctorReport(raw); err != nil {
		t.Fatalf("validate canonical runtime sources: %v", err)
	}
	report.Checks = report.Checks[:len(report.Checks)-1]
	raw, err = json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDoctorReport(raw); err == nil ||
		!strings.Contains(err.Error(), "missing scheduler source checks") {
		t.Fatalf("accepted a missing macOS adapter probe: %v", err)
	}
}

func TestValidateDoctorReportAcceptsTOON(t *testing.T) {
	raw, err := toon.ConvertJSONToTOON(
		validDoctorReportJSON(),
		toon.DefaultEncoderOptions(),
	)
	if err != nil {
		t.Fatalf("json->toon: %v", err)
	}
	if err := validateDoctorReport(raw); err != nil {
		t.Fatalf("validate doctor TOON: %v\n%s", err, raw)
	}
}

func TestValidateDoctorReportRejectsFailingStatus(t *testing.T) {
	raw := []byte(`{"status":"fail","checks":[{"name":"version","status":"pass"}]}`)
	if err := validateDoctorReport(raw); err == nil {
		t.Fatalf("expected status failure")
	}
}

func TestValidateDoctorReportRejectsUnknownFields(t *testing.T) {
	raw := []byte(`{"status":"pass","checks":[],"extra":true}`)
	if err := validateDoctorReport(raw); err == nil ||
		!strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field failure, got %v", err)
	}
	raw = []byte(
		`{"status":"pass","checks":[{"name":"version","status":"pass","extra":true}]}`,
	)
	if err := validateDoctorReport(raw); err == nil ||
		!strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected nested unknown field failure, got %v", err)
	}
}

func TestValidateDoctorReportRejectsMissingRequiredCheck(t *testing.T) {
	raw := []byte(`{"status":"pass","checks":[{"name":"version","status":"pass"}]}`)
	if err := validateDoctorReport(raw); err == nil {
		t.Fatalf("expected missing check failure")
	}
}

func TestValidateDoctorReportRejectsFailingRequiredCheck(t *testing.T) {
	raw := []byte(`{
  "status": "pass",
  "checks": [
    {"name":"version","status":"pass"},
    {"name":"supported targets","status":"pass"},
    {"name":"build-only targets","status":"pass"},
    {"name":"planned targets","status":"pass"},
    {"name":"repo root","status":"pass"},
    {"name":"__rt/actors_sysv.tetra","status":"pass"},
    {"name":"__rt/actors_win64.tetra","status":"pass"},
    {"name":"runtime/selfhost/actors_sysv.tetra","status":"pass"},
    {"name":"runtime/selfhost/actors_win64.tetra","status":"pass"},
    {"name":"examples/cli/flow/flow_hello.tetra","status":"pass"},
    {"name":"docs/generated/manifest.json","status":"pass"},
    {"name":"docs manifest version","status":"pass"},
    {"name":"docs manifest surface","status":"pass"},
    {"name":"smoke sources","status":"pass"},
    {"name":"runtime exports","status":"pass"},
    {"name":"target metadata","status":"fail","detail":"duplicate target linux-x64"},
    {"name":"tooling commands","status":"pass"}
  ]
}`)
	if err := validateDoctorReport(raw); err == nil {
		t.Fatalf("expected failing check rejection")
	}
}

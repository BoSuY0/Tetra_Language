package answer

import (
	"bytes"
	"debug/buildinfo"
)

const TestAllAuditStep = "ownership production audit"
const TestAllAuditPath = "docs/release/production/ownership_production_audit.md"
const TestAllAuditTarget = "linux/amd64"
const TestAllAuditToolchain = "go1.26.5-X:nodwarf5"
const TestAllAuditExecutable = "validate-ownership-audit"
const TestAllAuditBindingSchema = "tetra.verify.test-all-repro-binding.v1"

type TestAllIdentity struct {
	CandidateSHA  string `json:"candidate_sha"`
	CandidateTree string `json:"candidate_tree"`
	AttemptID     string `json:"attempt_id"`
	PlanSHA256    string `json:"plan_sha256"`
	Mode          string `json:"mode"`
	Profile       string `json:"profile"`
}

type TestAllAuditBinding struct {
	Schema string `json:"schema"`
	TestAllIdentity
	Target           string   `json:"target"`
	Toolchain        string   `json:"toolchain"`
	ExecutableSHA256 string   `json:"executable_sha256"`
	InputSHA256      string   `json:"input_sha256"`
	DiagnosticSHA256 string   `json:"diagnostic_sha256"`
	OriginalSHA256   string   `json:"original_log_sha256"`
	Argv             []string `json:"argv"`
	Env              []string `json:"env"`
}

func TestAllAuditArgv() []string {
	return []string{"./" + TestAllAuditExecutable, "--audit", TestAllAuditPath,
		"--expected-status", "achieved"}
}

func TestAllAuditEnv() []string { return []string{"LANG=C", "TZ=UTC"} }

func TestAllAuditBinaryMatches(data []byte, version string) bool {
	info, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil || info.Path != "tetra_language/tools/internal/repocmd/validate-ownership-audit" ||
		info.GoVersion != version {
		return false
	}
	settings := make(map[string]string)
	for _, item := range info.Settings {
		settings[item.Key] = item.Value
	}
	return settings["CGO_ENABLED"] == "0" && settings["GOOS"] == "linux" &&
		settings["GOARCH"] == "amd64" && settings["GOAMD64"] == "v1"
}

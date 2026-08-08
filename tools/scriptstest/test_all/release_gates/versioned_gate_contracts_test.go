package release_gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	harness "tetra_language/tools/scriptstest/test_all/internal/testallharness"
)

func TestReleaseV06GateValidatesCrossTargetSmokeReports(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, report := range []string{"linux-smoke.json", "macos-smoke.json", "windows-smoke.json"} {
		want := `go run ./tools/cmd/smoke-report-to-checklist --validate-only ` +
			`--report "$tmp_dir/` + report + `"`
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing smoke report validation %q", want)
		}
	}
}

func TestReleaseV06GateValidatesHostSmokeReport(t *testing.T) {
	harness.AssertLegacyFileRemoved(
		t,
		"scripts/release_v0_6_gate.sh",
		"scripts/release/v0_6/gate.sh directly",
	)
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	run := `./tetra smoke --target linux-x64 --run=true --report "$tmp_dir/host-smoke.json"`
	if !strings.Contains(text, run) {
		t.Fatalf("release gate missing host smoke report command %q", run)
	}
	validate := `go run ./tools/cmd/smoke-report-to-checklist --validate-only ` +
		`--report "$tmp_dir/host-smoke.json"`
	if !strings.Contains(text, validate) {
		t.Fatalf("release gate missing host smoke report validation %q", validate)
	}
}

func TestReleaseV05GateValidatesJSONReports(t *testing.T) {
	root := harness.RepoRoot(t)
	harness.AssertLegacyFileRemoved(
		t,
		"scripts/release_v0_5_gate.sh",
		"scripts/release/v0_5/gate.sh directly",
	)
	raw, err := os.ReadFile(filepath.Join(root, "scripts", "release", "v0_5", "gate.sh"))
	if err != nil {
		t.Fatalf("read v0.5 release gate: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, `repo_root="$(cd "$script_dir/../../.." && pwd)"`) {
		t.Fatalf("v0.5 release gate should resolve the repo root from its versioned script path")
	}
	generatedManifest := `go run ./tools/cmd/validate-manifest --manifest "$tmp_dir/manifest.json"`
	if !strings.Contains(text, generatedManifest) {
		t.Fatalf("v0.5 release gate missing generated manifest validation %q", generatedManifest)
	}
	canonicalManifest := `go run ./tools/cmd/validate-manifest --manifest docs/generated/manifest.json`
	if !strings.Contains(text, canonicalManifest) {
		t.Fatalf("v0.5 release gate missing canonical manifest validation %q", canonicalManifest)
	}
	testReport := `go run ./tools/cmd/validate-test-report --report "$tmp_dir/tetra-test-report.json"`
	if !strings.Contains(text, testReport) {
		t.Fatalf("v0.5 release gate missing test report validation %q", testReport)
	}
	lspReport := `go run ./tools/cmd/validate-lsp-smoke --report "$tmp_dir/lsp.json"`
	if !strings.Contains(text, lspReport) {
		t.Fatalf("v0.5 release gate missing LSP smoke validation %q", lspReport)
	}
	apiDocs := `go run ./tools/cmd/validate-api-docs --docs "$tmp_dir/api-docs.md"`
	if !strings.Contains(text, apiDocs) {
		t.Fatalf("v0.5 release gate missing API docs validation %q", apiDocs)
	}
	ecoLock := `go run ./tools/cmd/validate-eco-lock --lock "$tmp_dir/tetra.lock.json"`
	if !strings.Contains(text, ecoLock) {
		t.Fatalf("v0.5 release gate missing Eco lock validation %q", ecoLock)
	}
	ecoVault := `go run ./tools/cmd/validate-eco-vault --store "$tmp_dir/vault"`
	if !strings.Contains(text, ecoVault) {
		t.Fatalf("v0.5 release gate missing Eco vault validation %q", ecoVault)
	}
	hostSmoke := `go run ./tools/cmd/smoke-report-to-checklist --validate-only ` +
		`--report "$tmp_dir/host-smoke.json"`
	if !strings.Contains(text, hostSmoke) {
		t.Fatalf("v0.5 release gate missing host smoke validation %q", hostSmoke)
	}
	for _, report := range []string{"linux-smoke.json", "macos-smoke.json", "windows-smoke.json"} {
		want := `go run ./tools/cmd/smoke-report-to-checklist --validate-only ` +
			`--report "$tmp_dir/` + report + `"`
		if !strings.Contains(text, want) {
			t.Fatalf("v0.5 release gate missing smoke report validation %q", want)
		}
	}
}

func TestReleaseV06GateValidatesTestRunnerJSONReport(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-test-report --report "$tmp_dir/tetra-test-report.json"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing test report validation %q", want)
	}
}

func TestReleaseV06GateValidatesDocsManifests(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`go run ./tools/cmd/validate-manifest --manifest "$tmp_dir/manifest.json"`,
		`go run ./tools/cmd/validate-manifest --manifest docs/generated/manifest.json`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing manifest validation %q", want)
		}
	}
}

func TestReleaseV06GateChecksShortAliasVersion(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`short_version="$(./t version)"`,
		`expected ./t version to match ./tetra version`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing short alias version check %q", want)
		}
	}
}

func TestReleaseV06GateValidatesLSPSmokeJSONReport(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-lsp-smoke --report "$tmp_dir/lsp-smoke.json"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing LSP smoke validation %q", want)
	}
}

func TestReleaseV06GateValidatesLSPStdioTranscript(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-lsp-stdio --transcript "$tmp_dir/lsp-stdio.out"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing LSP stdio validation %q", want)
	}
}

func TestReleaseV06GateValidatesGeneratedAPIDocs(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-api-docs --docs "$tmp_dir/api-docs.md"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing API docs validation %q", want)
	}
}

func TestReleaseV06GateFormatterCoversRuntimeSources(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `./tetra fmt --check examples lib __rt compiler/selfhostrt`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing runtime formatter coverage %q", want)
	}
}

func TestReleaseV06GateScansFlowOnlySources(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-flow-only examples lib __rt compiler/selfhostrt`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing Flow-only scan %q", want)
	}
}

func TestReleaseV06GateValidatesTargetsJSONReport(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`./tetra targets --format=json >"$tmp_dir/targets.json"`,
		`go run ./tools/cmd/validate-targets --report "$tmp_dir/targets.json"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing targets validation %q", want)
		}
	}
}

func TestReleaseV06GateValidatesDoctorJSONReport(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`./tetra doctor --format=json >"$tmp_dir/doctor.json"`,
		`go run ./tools/cmd/validate-doctor --report "$tmp_dir/doctor.json"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing doctor validation %q", want)
		}
	}
}

func TestReleaseV06GateRunsCheckAndDocCommands(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`./tetra check examples/flow/flow_hello.tetra`,
		`./tetra doc examples >"$tmp_dir/tetra-docs.md"`,
		`go run ./tools/cmd/validate-api-docs --docs "$tmp_dir/tetra-docs.md"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing CLI command coverage %q", want)
		}
	}
}

func TestReleaseV06GateValidatesJSONDiagnosticShape(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`check_json_diagnostic_case "invalid-diagnostic" "unknown function"`,
		`check_json_diagnostic_case "missing-effect-diagnostic" "uses effect 'io'"`,
		`check_json_diagnostic_case "tabs-diagnostic" "tabs are not supported"`,
		`check_json_diagnostic_case "planned-actor-diagnostic" "planned feature 'actor'"`,
		`--require-position`,
		`./tetra build --target wasm32-wasi -o "$wasm_out" examples/smoke/basic/hello.tetra`,
		`test "$(od -An -tx1 -N4 "$wasm_out" | tr -d ' \n')" = "0061736d"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing JSON diagnostic validation %q", want)
		}
	}
}

func TestReleaseV06GateValidatesSmokeListJSONReport(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`./tetra smoke --list --format=json >"$tmp_dir/smoke-list.json"`,
		`go run ./tools/cmd/validate-smoke-list --report "$tmp_dir/smoke-list.json"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release gate missing smoke list validation %q", want)
		}
	}
}

func TestReleaseV06GateValidatesEcoLock(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-eco-lock --lock "$tmp_dir/tetra.lock.json"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing Eco lock validation %q", want)
	}
}

func TestReleaseV06GateValidatesEcoUnpack(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-eco-unpack --dir "$tmp_dir/unpacked"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing Eco unpack validation %q", want)
	}
}

func TestReleaseV06GateValidatesEcoVault(t *testing.T) {
	raw, err := harness.ReadReleaseV06GateScript(t)
	if err != nil {
		t.Fatalf("read release gate: %v", err)
	}
	want := `go run ./tools/cmd/validate-eco-vault --store "$tmp_dir/vault"`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("release gate missing Eco vault validation %q", want)
	}
}

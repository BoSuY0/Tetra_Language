package runtime_smoke_schema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	fixture "tetra_language/tools/scriptstest/release_v030/static/internal/staticfixture"
)

func TestReleaseV030GateRejectsEmptyRuntimeSmokeCaseName(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := string(raw)
	extraCase := `,` + "\n" +
		`    {"name":"","src_path":"examples/empty_name.tetra",` +
		`"out_path":"/tmp/empty_name","expected_exit":0,` +
		`"actual_exit":0,"ran":true,"pass":true}`
	text = strings.Replace(text, "\n  ]", extraCase+"\n  ]", 1)
	text = strings.Replace(text, `"total": 8`, `"total": 9`, 1)
	text = strings.Replace(text, `"passed": 8`, `"passed": 9`, 1)
	invalidMacosReport := filepath.Join(root, "empty-case-name-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf("gate should reject runtime smoke evidence with an empty case name\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"runtime smoke evidence invalid: contains a case with empty name",
	) {
		t.Fatalf("gate did not report empty runtime smoke case name:\n%s", out)
	}
}

func TestReleaseV030GateRejectsNonStringRuntimeSmokeCaseName(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := string(raw)
	extraCase := `,` + "\n" +
		`    {"name":123,"src_path":"examples/non_string_name.tetra",` +
		`"out_path":"/tmp/non_string_name","expected_exit":0,` +
		`"actual_exit":0,"ran":true,"pass":true}`
	text = strings.Replace(text, "\n  ]", extraCase+"\n  ]", 1)
	text = strings.Replace(text, `"total": 8`, `"total": 9`, 1)
	text = strings.Replace(text, `"passed": 8`, `"passed": 9`, 1)
	invalidMacosReport := filepath.Join(root, "non-string-case-name-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf("gate should reject runtime smoke evidence with a non-string case name\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"runtime smoke evidence invalid: case name must be a string",
	) {
		t.Fatalf("gate did not report non-string runtime smoke case name:\n%s", out)
	}
}

func TestReleaseV030GateRejectsNonBooleanRuntimeSmokeCaseStatus(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := string(raw)
	extraCase := `,` + "\n" +
		`    {"name":"non_boolean_status",` +
		`"src_path":"examples/non_boolean_status.tetra",` +
		`"out_path":"/tmp/non_boolean_status","expected_exit":0,` +
		`"actual_exit":0,"ran":"true","pass":"true"}`
	text = strings.Replace(text, "\n  ]", extraCase+"\n  ]", 1)
	text = strings.Replace(text, `"total": 8`, `"total": 9`, 1)
	text = strings.Replace(text, `"passed": 8`, `"passed": 9`, 1)
	invalidMacosReport := filepath.Join(root, "non-boolean-case-status-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf(
			"gate should reject runtime smoke evidence with non-boolean case status fields\n%s",
			out,
		)
	}
	if !strings.Contains(
		string(out),
		"runtime smoke evidence invalid: case non_boolean_status pass must be a boolean",
	) {
		t.Fatalf("gate did not report non-boolean runtime smoke case status:\n%s", out)
	}
}

func TestReleaseV030GateRejectsNonIntegerRuntimeSmokeCaseExitFields(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := string(raw)
	extraCase := `,` + "\n" +
		`    {"name":"non_integer_exit",` +
		`"src_path":"examples/non_integer_exit.tetra",` +
		`"out_path":"/tmp/non_integer_exit","expected_exit":"0",` +
		`"actual_exit":"0","ran":true,"pass":true}`
	text = strings.Replace(text, "\n  ]", extraCase+"\n  ]", 1)
	text = strings.Replace(text, `"total": 8`, `"total": 9`, 1)
	text = strings.Replace(text, `"passed": 8`, `"passed": 9`, 1)
	invalidMacosReport := filepath.Join(root, "non-integer-case-exit-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf(
			"gate should reject runtime smoke evidence with non-integer case exit fields\n%s",
			out,
		)
	}
	if !strings.Contains(
		string(out),
		"runtime smoke evidence invalid: case non_integer_exit expected_exit must be an integer",
	) {
		t.Fatalf("gate did not report non-integer runtime smoke case exit field:\n%s", out)
	}
}

func TestReleaseV030GateRejectsNonIntegerRuntimeSmokeCounts(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := strings.Replace(string(raw), `"failed": 0`, `"failed": false`, 1)
	invalidMacosReport := filepath.Join(root, "non-integer-counts-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf(
			"gate should reject runtime smoke evidence with non-integer summary counts\n%s",
			out,
		)
	}
	if !strings.Contains(string(out), "runtime smoke evidence invalid: failed must be an integer") {
		t.Fatalf("gate did not report non-integer runtime smoke summary count:\n%s", out)
	}
}

func TestReleaseV030GateRejectsNonBooleanRuntimeSmokeIslandsDebug(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := strings.Replace(string(raw), `"islands_debug": false`, `"islands_debug": "false"`, 1)
	invalidMacosReport := filepath.Join(root, "non-boolean-islands-debug-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf(
			"gate should reject runtime smoke evidence with non-boolean islands_debug\n%s",
			out,
		)
	}
	if !strings.Contains(
		string(out),
		"runtime smoke evidence invalid: islands_debug must be a boolean",
	) {
		t.Fatalf("gate did not report non-boolean runtime smoke islands_debug:\n%s", out)
	}
}

func TestReleaseV030GateRejectsNonBooleanRuntimeSmokeBuildOnly(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := strings.Replace(
		string(raw),
		`"host": "macos-x64",`,
		`"host": "macos-x64",`+"\n  "+`"build_only": 0,`,
		1,
	)
	invalidMacosReport := filepath.Join(root, "non-boolean-build-only-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf("gate should reject runtime smoke evidence with non-boolean build_only\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"runtime smoke evidence invalid: build_only must be a boolean",
	) {
		t.Fatalf("gate did not report non-boolean runtime smoke build_only:\n%s", out)
	}
}

func TestReleaseV030GateRejectsNonStringRuntimeSmokeRunner(t *testing.T) {
	root := fixture.RunnableFakeRepo(t, unstableSeedRows())
	macosReport, windowsReport := fixture.WriteRuntimeSmokeReports(t, root)
	raw, err := os.ReadFile(macosReport)
	if err != nil {
		t.Fatalf("read macos smoke report: %v", err)
	}
	text := strings.Replace(
		string(raw),
		`"host": "macos-x64",`,
		`"host": "macos-x64",`+"\n  "+`"runner": 0,`,
		1,
	)
	invalidMacosReport := filepath.Join(root, "non-string-runner-macos-runtime-smoke.json")
	if err := os.WriteFile(invalidMacosReport, []byte(text), 0o644); err != nil {
		t.Fatalf("write invalid macos smoke report: %v", err)
	}

	reportDir := filepath.Join(root, "report")
	out, err := fixture.RunRunnableGateWithEnv(t, root, reportDir, []string{
		"TETRA_SECURITY_REVIEW_SIGNOFF=" + filepath.Join(root, "security-review.md"),
		"TETRA_MACOS_RUNTIME_SMOKE_REPORT=" + invalidMacosReport,
		"TETRA_WINDOWS_RUNTIME_SMOKE_REPORT=" + windowsReport,
	})
	if err == nil {
		t.Fatalf("gate should reject runtime smoke evidence with a non-string runner\n%s", out)
	}
	if !strings.Contains(string(out), "runtime smoke evidence invalid: runner must be a string") {
		t.Fatalf("gate did not report non-string runtime smoke runner:\n%s", out)
	}
}

func unstableSeedRows() []string {
	return []string{
		("| compiler | FuzzParser | testdata/fuzz/FuzzParser/bad | flaky " +
			"| release-a | go test ./compiler/... -run FuzzParser -count=1 |"),
	}
}

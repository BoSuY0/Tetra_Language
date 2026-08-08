package ci_workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIWorkflowIncludesSupplyChainVulnerabilityScan(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"supply-chain-vulnerability-scan-linux:",
		"github.event_name != 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 20",
		"actions/checkout@v4",
		"actions/setup-go@v5",
		"go-version: \"1.25.x\"",
		"name: Install govulncheck",
		"go install golang.org/x/vuln/cmd/govulncheck@v1.3.0",
		"name: govulncheck",
		"shell: bash",
		"govulncheck ./compiler/... ./cli/... ./tools/...",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing supply-chain vulnerability scan detail %q", want)
		}
	}
}

func TestCIWorkflowIncludesCurrentV040ReleaseReadinessJob(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"release-v0-4-0-readiness-linux:",
		"github.event_name == 'schedule' || github.event_name == 'workflow_dispatch'",
		"needs: test",
		"mkdir -p reports/ci-release-v0.4.0-readiness reports/v0.4.0",
		"./tetra features --format=json > reports/v0.4.0/features.json",
		"./tetra targets --format=json > reports/v0.4.0/targets.json",
		("./tetra smoke --target linux-x64 --run=true --report " +
			"reports/v0.4.0/linux-host-smoke.json"),
			"bash scripts/release/v0_4_0/distributed-actors-linux-x64-smoke.sh \\",
			"--report-dir reports/v0.4.0",
		("bash scripts/release/v0_4_0/native-ui-linux-x64-smoke.sh --report-dir " +
			"reports/v0.4.0"),
		"cp reports/v0.4.0/features.json reports/ci-release-v0.4.0-readiness/features.json",
		"cp reports/v0.4.0/targets.json reports/ci-release-v0.4.0-readiness/targets.json",
		"go run ./tools/cmd/validate-v0-4-readiness \\",
		"--expected-version v0.4.0 \\",
		"--features reports/v0.4.0/features.json \\",
		"--targets reports/v0.4.0/targets.json \\",
		"--manifest docs/generated/manifest.json \\",
		"--scope-decisions docs/release/v0_4/data/v0_4_0_scope_decisions.json",
		"go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json",
		"go run ./tools/cmd/validate-v0-4-completion-audit \\",
		"--audit docs/release/v0_4/v0_4_0_completion_audit.md \\",
		"--expected-status achieved",
		"name: tetra-v0.4.0-${{ github.sha }}-release-readiness-linux",
		"path: |",
		"reports/ci-release-v0.4.0-readiness",
		"reports/v0.4.0",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing current v0.4.0 release readiness detail %q", want)
		}
	}
	if strings.Contains(text, "v0.3.0") || strings.Contains(text, "v0_3_0") {
		t.Fatalf("ci workflow contains stale v0.3 release assumptions")
	}
}

func TestCIWorkflowValidatesTechEmpowerReportSchemas(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"techempower-report-schemas-linux:",
		"github.event_name != 'schedule'",
		"timeout-minutes: 20",
		"name: Validate TechEmpower report schemas",
		"go run ./tools/cmd/validate-techempower-report \\",
		"--report docs/benchmarks/techempower_local_smoke_skip_db_report.json \\",
		"--allow-skip-db",
		"--report docs/benchmarks/techempower_scram_single_query_local_report.json",
		"--report docs/benchmarks/techempower_scram_single_query_matrix_local_report.json",
		"--report docs/benchmarks/techempower_scram_endpoint_matrix_local_report.json",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing TechEmpower report schema detail %q", want)
		}
	}
}

func TestCIWorkflowArtifactNamesAreReleaseAware(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	names := workflowUploadArtifactNames(string(raw))
	want := []string{
		"tetra-v0.4.0-${{ github.sha }}-smoke-${{ runner.os }}",
		"tetra-v0.4.0-${{ github.sha }}-test-all-quick-linux",
		"tetra-v0.4.0-${{ github.sha }}-test-all-stabilization-linux",
		"tetra-repo-health-${{ github.sha }}",
		"tetra-v0.4.0-${{ github.sha }}-release-readiness-linux",
		"tetra-surface-product-slice-${{ github.sha }}-linux-x64",
		"tetra-surface-release-v1-${{ github.sha }}",
		"tetra-memory-islands-surface-${{ github.sha }}",
		"tetra-actor-runtime-foundation-${{ github.sha }}-linux-x64",
		"tetra-ram-contract-${{ github.sha }}-linux-x64",
		"tetra-memory-100-prod-stable-${{ github.sha }}-linux-x64",
		"tetra-full-platform-ui-runtime-${{ github.sha }}-${{ matrix.target }}",
		"tetra-full-platform-ui-runtime-${{ github.sha }}-gate",
		"tetra-v0.4.0-${{ github.sha }}-coverage-linux",
		"tetra-v0.4.0-${{ github.sha }}-fuzz-short-linux",
		"tetra-v0.4.0-${{ github.sha }}-fuzz-nightly-linux",
	}
	if len(names) != len(want) {
		t.Fatalf("ci workflow upload-artifact names = %v, want %v", names, want)
	}
	for _, wantName := range want {
		if !stringSliceContains(names, wantName) {
			t.Fatalf("ci workflow upload-artifact names = %v, missing %q", names, wantName)
		}
	}
	for _, name := range names {
		if !strings.Contains(name, "${{ github.sha }}") {
			t.Fatalf("ci workflow artifact name %q missing git SHA metadata", name)
		}
		if !strings.Contains(name, "v0.4.0") &&
			!strings.Contains(name, "surface-product-slice") &&
			!strings.Contains(name, "surface-release-v1") &&
			!strings.Contains(name, "memory-islands-surface") &&
			!strings.Contains(name, "actor-runtime-foundation") &&
			!strings.Contains(name, "ram-contract") &&
			!strings.Contains(name, "memory-100-prod-stable") &&
			!strings.Contains(name, "repo-health") &&
			!strings.Contains(name, "full-platform-ui-runtime") {
			t.Fatalf("ci workflow artifact name %q missing release-aware scope", name)
		}
	}
}

func TestCIWorkflowIncludesMinimalActionAndShellLinting(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"lint-workflows-and-shell-linux:",
		"bash -n",
		"go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.7",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing linting detail %q", want)
		}
	}
}

func TestCIWorkflowValidatesSmokeJSONReportsBeforeUpload(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := workflowJobSection(string(raw), "test:")
	if text == "" {
		t.Fatalf("ci workflow missing test job")
	}
	for _, report := range []string{
		`smoke_${target}.json`,
		`smoke_${target}_islands_debug.json`,
	} {
		run := `--report "` + report + `"`
		validate := `--validate-only`
		validateReport := `--report "` + report + `"`
		runIndex := strings.Index(text, run)
		if runIndex < 0 {
			t.Fatalf("ci workflow missing smoke report generation %q", run)
		}
		validateOffset := strings.Index(text[runIndex+len(run):], validateReport)
		if validateOffset < 0 {
			t.Fatalf("ci workflow missing smoke report validation %q", validateReport)
		}
		validateIndex := runIndex + len(run) + validateOffset
		validateOnlyIndex := strings.LastIndex(text[:validateIndex], validate)
		if validateOnlyIndex < runIndex {
			t.Fatalf("ci workflow validates %q without validate-only before report", report)
		}
		if validateIndex < runIndex {
			t.Fatalf("ci workflow validates %q before it is generated", report)
		}
	}
	uploadIndex := strings.Index(text, "uses: actions/upload-artifact@v4")
	if uploadIndex < 0 {
		t.Fatalf("ci workflow missing smoke report upload")
	}
	validateIndex := strings.LastIndex(
		text,
		"go run ./tools/cmd/smoke-report-to-checklist",
	)
	if validateIndex < 0 || uploadIndex < validateIndex {
		t.Fatalf("ci workflow must validate smoke JSON reports before upload")
	}
}

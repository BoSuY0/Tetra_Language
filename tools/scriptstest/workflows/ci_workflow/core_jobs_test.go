package ci_workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIWorkflowIncludesStabilizationAndRobustnessJobs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"workflow_dispatch:",
		"test-all-quick-linux:",
		"github.event_name != 'schedule'",
		"bash scripts/ci/test-all.sh --quick --keep-going --report-dir reports/ci-test-all-quick",
		"stabilization-linux:",
		"github.event_name == 'schedule' || github.event_name == 'workflow_dispatch'",
		"bash scripts/ci/with-headless-wayland.sh --socket wayland-test-all-stabilization-ci --",
			"bash scripts/ci/test-all.sh \\",
			"--stabilization \\",
			"--keep-going \\",
			"--report-dir reports/ci-test-all-stabilization",
		"test-all-stabilization-linux",
		"coverage-linux:",
		"go test ./compiler/... ./cli/... ./tools/... \\",
		"-covermode=atomic \\",
		"-coverprofile=coverage.out \\",
		"-count=1",
		"if: always()",
		"race-linux:",
		"go test -race ./compiler/... ./cli/... ./tools/... -count=1",
		"supply-chain-vulnerability-scan-linux:",
		"go install golang.org/x/vuln/cmd/govulncheck@v1.3.0",
		"govulncheck ./compiler/... ./cli/... ./tools/...",
		"fuzz-short-linux:",
		"bash scripts/dev/fuzz-nightly.sh --short --out-dir \"$RUNNER_TEMP/fuzz-short\"",
		"fuzz-nightly-linux:",
		"bash scripts/dev/fuzz-nightly.sh --fuzztime 5m --out-dir \"$RUNNER_TEMP/fuzz-nightly\"",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing %q", want)
		}
	}
	for _, blocked := range []string{
		"  push:",
		"  pull_request:",
		"  schedule:",
	} {
		if strings.Contains(text, blocked) {
			t.Fatalf(
				"ci workflow must not auto-trigger while Actions billing is locked; found %q",
				blocked,
			)
		}
	}
}

func TestCIWorkflowHasLeastPrivilegeConcurrencyAndTimeouts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"permissions:\n  contents: read",
		"concurrency:\n  group: ${{ github.workflow }}-${{ github.ref }}",
		"cancel-in-progress: true",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing %q", want)
		}
	}
	for _, job := range []string{
		"test:",
		"test-all-quick-linux:",
		"stabilization-linux:",
		"coverage-linux:",
		"race-linux:",
		"supply-chain-vulnerability-scan-linux:",
		"fuzz-short-linux:",
		"fuzz-nightly-linux:",
		"repo-health-ratchet-linux:",
		"release-v0-4-0-readiness-linux:",
		"surface-product-slice-linux:",
		"surface-release-readiness-linux:",
		"memory-islands-surface-release-readiness-linux:",
		"actor-runtime-foundation-linux:",
		"ram-contract-release-readiness-linux:",
		"memory-100-prod-stable-linux:",
		"techempower-report-schemas-linux:",
		"lint-workflows-and-shell-linux:",
	} {
		if !workflowJobHasField(text, job, "timeout-minutes:") {
			t.Fatalf("ci workflow job %s missing job-level timeout-minutes", job)
		}
	}
}

func TestCIWorkflowEnforcesRepositoryHealthRatchet(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	section := workflowJobSection(text, "repo-health-ratchet-linux:")
	if section == "" {
		t.Fatalf("ci workflow missing repo-health-ratchet-linux job")
	}
	for _, want := range []string{
		"github.event_name != 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 20",
		"actions/checkout@v4",
		"fetch-depth: 2",
		"actions/setup-go@v5",
		"go-version: \"1.25.x\"",
		"name: Line-length changed-content gate",
		`export GOCACHE="${PWD}/.cache/go-build-repo-health-ratchet-ci"`,
		`export GOTMPDIR="${PWD}/.cache/go-tmp-repo-health-ratchet-ci"`,
		"go run -buildvcs=false ./tools/cmd/validate/line-length \\",
		"--changed-from HEAD^ \\",
		"--max 100",
		"name: Line-length baseline update policy",
		`baseline_path="tools/cmd/validate/line-length/baseline.json"`,
		`git diff --quiet HEAD^ HEAD -- "$baseline_path"`,
		`git show "HEAD^:${baseline_path}" > "$previous_baseline"`,
		"--check-baseline-update \"$previous_baseline\" \\",
		"--baseline \"$baseline_path\"",
		"name: Repository health report",
		"mkdir -p reports/repo-health",
		"go run -buildvcs=false ./tools/cmd/validate/repo-health \\",
		"--json-output reports/repo-health/current.json \\",
		"--markdown-output reports/repo-health/current.md \\",
		"--test-counts-output reports/repo-health/test-counts.json",
		"name: Upload repository health report",
		"name: tetra-repo-health-${{ github.sha }}",
		"path: reports/repo-health",
	} {
		if !strings.Contains(section, want) {
			t.Fatalf("repo-health ratchet job missing %q:\n%s", want, section)
		}
	}
	for _, forbidden := range []string{
		"--write-baseline",
		"continue-on-error",
		"|| true",
		"set +e",
		"GOCACHE=/tmp",
		"GOTMPDIR=/tmp",
	} {
		if strings.Contains(section, forbidden) {
			t.Fatalf("repo-health ratchet job must not contain bypass marker %q", forbidden)
		}
	}
}

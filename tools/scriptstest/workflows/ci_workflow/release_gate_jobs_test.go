package ci_workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIWorkflowIncludesSurfaceReleaseReadinessJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadSurfaceReleaseContract(t, root)
	reportRoot := "reports/surface-product-v1"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"surface-release-readiness-linux:",
		"github.event_name == 'workflow_dispatch' || github.event_name == 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 90",
		"actions/checkout@v4",
		"actions/setup-go@v5",
		"go-version: \"1.25.x\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Surface Morph gate",
		"bash scripts/release/surface/morph-gate.sh \\",
		"--report-dir reports/surface-morph-gate",
		"name: Surface product gate",
		"bash scripts/release/surface/product-gate.sh --report-dir " + reportRoot,
		"name: Surface experimental regression gate",
			"bash scripts/release/surface/gate.sh \\",
			"--report-dir reports/surface-experimental-regression",
		"name: Safe view lifetime gate",
		"bash scripts/release/safe-view-lifetime/gate.sh \\",
		"--report-dir reports/safe-view-lifetime",
		"name: Surface API stability gate",
		"bash scripts/release/surface/api-stability-gate.sh \\",
		"--report-dir reports/surface-api-stability-v1",
		"name: Full tests",
		"go test ./compiler/... ./cli/... ./tools/... -count=1",
		"go test ./... ./compiler/... ./cli/... ./tools/... -count=1",
		"bash scripts/ci/test.sh",
		"name: Docs and manifest",
		"go run ./tools/cmd/gen-manifest -o docs/generated/manifest.json",
		"go run ./tools/cmd/validate-manifest --manifest docs/generated/manifest.json",
		"go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json",
		"git diff --exit-code -- docs/generated/manifest.json",
		"name: Surface final readiness",
		"mkdir -p reports/surface-ui-production-final",
		"go run ./tools/cmd/validate-surface-final-readiness --write",
		"--report-dir reports/surface-ui-production-final",
		"--product-report-dir reports/surface-product-v1",
		"--current-git-head \"${GITHUB_SHA}\"",
		"go run ./tools/cmd/validate-artifact-hashes \\",
		"--write \\",
		"--root reports/surface-ui-production-final \\",
		"--out reports/surface-ui-production-final/artifact-hashes.json",
		"--manifest reports/surface-ui-production-final/artifact-hashes.json",
		"go run ./tools/cmd/validate-surface-final-readiness \\",
		"--report-dir reports/surface-ui-production-final \\",
		"--expected-scope surface-v1-linux-web \\",
		"--require-clean \\",
		"--require-package",
		"name: Upload release reports",
		"if: always()",
		"uses: actions/upload-artifact@v4",
		"name: tetra-surface-release-v1-${{ github.sha }}",
		"path: |",
		"reports/surface-morph-gate",
		"reports/surface-experimental-regression",
		"reports/safe-view-lifetime",
		"reports/surface-api-stability-v1",
		"reports/surface-ui-production-final",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing Surface release readiness detail %q", want)
		}
	}
	jobSection := workflowJobSection(text, "surface-release-readiness-linux:")
	if jobSection == "" {
		t.Fatalf("ci workflow missing surface-release-readiness-linux job section")
	}
	assertWorkflowUploadsContractArtifacts(t, jobSection, reportRoot, contract)
	if strings.Contains(text, "continue-on-error: true") {
		t.Fatalf("Surface release readiness job must not continue after missing dependencies")
	}
}

func TestCIWorkflowIncludesSurfaceProductSliceJob(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"surface-product-slice-linux:",
		"github.event_name == 'workflow_dispatch' || github.event_name == 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 90",
		"actions/checkout@v4",
		"actions/setup-go@v5",
		"go-version: \"1.20.x\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Surface product-slice gate",
		"export GOTELEMETRY=off",
		`export GOCACHE="${PWD}/.cache/go-build-surface-product-slice-ci"`,
		`export GOTMPDIR="${PWD}/.cache/go-tmp-surface-product-slice-ci"`,
		"command -v weston",
		"sudo apt-get install -y weston",
		"wayland-surface-product-slice-ci",
		"bash scripts/release/surface/surface-product-slice-gate.sh \\",
		"--report-dir reports/surface-product-slice-ci",
		"name: Upload Surface product-slice reports",
		"if: always()",
		"uses: actions/upload-artifact@v4",
		"name: tetra-surface-product-slice-${{ github.sha }}-linux-x64",
		"path: reports/surface-product-slice-ci",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing Surface product-slice detail %q", want)
		}
	}
}

func TestCIWorkflowIncludesIntegratedMemoryIslandsSurfaceReadinessJob(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"memory-islands-surface-release-readiness-linux:",
		"github.event_name == 'workflow_dispatch' || github.event_name == 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 120",
		"actions/checkout@v4",
		"actions/setup-go@v5",
		"go-version: \"1.25.x\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Integrated Memory/Islands/Surface release gate",
			"bash scripts/release/post_v0_4/memory-islands-surface-production-gate.sh \\",
			"--report-dir reports/memory-islands-surface-production",
		"name: Upload integrated Memory/Islands/Surface release reports",
		"if: always()",
		"uses: actions/upload-artifact@v4",
		"name: tetra-memory-islands-surface-${{ github.sha }}",
		"path: reports/memory-islands-surface-production",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing integrated release readiness detail %q", want)
		}
	}
	if strings.Contains(text, "continue-on-error: true") {
		t.Fatalf("integrated Memory/Islands/Surface readiness job must not continue")
	}
}

func TestCIWorkflowIncludesMemory100ProdStableGateJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadMemory100Contract(t, root)
	reportRoot := "reports/memory-100/final"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"memory-100-prod-stable-linux:",
		"github.event_name == 'workflow_dispatch' || github.event_name == 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 150",
		"actions/checkout@v4",
		"actions/setup-go@v5",
		"go-version: \"1.25.x\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Memory100 prod-stable gate",
		"export GOTELEMETRY=off",
		`export GOCACHE="${PWD}/.cache/go-build-memory-100-prod-stable-ci"`,
		`export GOTMPDIR="${PWD}/.cache/go-tmp-memory-100-prod-stable-ci"`,
		`mkdir -p "$GOCACHE" "$GOTMPDIR"`,
			"bash scripts/release/post_v0_4/memory-100-prod-stable-gate.sh \\",
			"--report-dir reports/memory-100/final",
		"name: Upload Memory100 prod-stable reports",
		"if: always()",
		"uses: actions/upload-artifact@v4",
		"name: tetra-memory-100-prod-stable-${{ github.sha }}-linux-x64",
		"path: " + reportRoot,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing Memory100 prod-stable detail %q", want)
		}
	}
	section := workflowJobSection(text, "memory-100-prod-stable-linux:")
	assertOrderedFragments(
		t,
		section,
		"name: Memory100 prod-stable gate",
			"bash scripts/release/post_v0_4/memory-100-prod-stable-gate.sh \\",
			"--report-dir reports/memory-100/final",
		"name: Upload Memory100 prod-stable reports",
		"uses: actions/upload-artifact@v4",
	)
	for _, forbidden := range []string{
		"continue-on-error",
		"|| true",
		"set +e",
		"GOCACHE=/tmp",
		"GOTMPDIR=/tmp",
	} {
		if strings.Contains(section, forbidden) {
			t.Fatalf("Memory100 CI gate must not contain bypass marker %q", forbidden)
		}
	}
	assertWorkflowUploadsContractArtifacts(t, section, reportRoot, contract)
}

func TestCIWorkflowIncludesActorRuntimeFoundationGateJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadActorRuntimeFoundationContract(t, root)
	reportRoot := "reports/actor-runtime-foundation/final"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	section := workflowJobSection(text, "actor-runtime-foundation-linux:")
	if section == "" {
		t.Fatalf("ci workflow missing actor-runtime-foundation-linux job")
	}
	for _, want := range []string{
		"actor-runtime-foundation-linux:",
		"github.event_name == 'workflow_dispatch' || github.event_name == 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 120",
		"actions/checkout@v4",
		"fetch-depth: 2",
		"actions/setup-go@v5",
		"go-version: \"1.25.x\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: Actor runtime foundation gate",
		"bash scripts/release/post_v0_4/actor-runtime-foundation-linux-x64-gate.sh \\",
		"--report-dir " + reportRoot,
		"name: Upload actor runtime foundation reports",
		"if: always()",
		"uses: actions/upload-artifact@v4",
		"name: tetra-actor-runtime-foundation-${{ github.sha }}-linux-x64",
		"reports/actor-runtime-foundation/final/actor-runtime-foundation-manifest.json",
		"reports/actor-runtime-foundation/final/artifact-hashes.json",
		("reports/actor-runtime-foundation/final/distributed-actors-linux-" +
			"x64/distributed-actors-linux-x64.json"),
		"reports/actor-runtime-foundation/final/distributed-actors-linux-x64/artifact-hashes.json",
		("reports/actor-runtime-foundation/final/parallel-production-" +
			"linux-x64/parallel-production-linux-x64.json"),
		"reports/actor-runtime-foundation/final/parallel-production-linux-x64/artifact-hashes.json",
		"reports/actor-runtime-foundation/final/logs/*.log",
	} {
		if !strings.Contains(section, want) {
			t.Fatalf("ci workflow missing actor runtime foundation detail %q", want)
		}
	}
	assertOrderedFragments(
		t,
		section,
		"name: Actor runtime foundation gate",
		"bash scripts/release/post_v0_4/actor-runtime-foundation-linux-x64-gate.sh \\",
		"--report-dir reports/actor-runtime-foundation/final",
		"name: Upload actor runtime foundation reports",
		"uses: actions/upload-artifact@v4",
	)
	if strings.Contains(section, "continue-on-error") {
		t.Fatalf("actor runtime foundation CI gate must not use continue-on-error")
	}
	assertWorkflowUploadsContractArtifacts(t, section, reportRoot, contract)
}

func TestCIWorkflowIncludesRAMContractReleaseReadinessJob(t *testing.T) {
	root := repoRoot(t)
	contract := loadRAMContract(t, root)
	reportRoot := "reports/ram-contract-release"
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"ram-contract-release-readiness-linux:",
		"github.event_name == 'workflow_dispatch' || github.event_name == 'schedule'",
		"runs-on: ubuntu-latest",
		"timeout-minutes: 60",
		"actions/checkout@v4",
		"actions/setup-go@v5",
		"go-version: \"1.25.x\"",
		"name: Bootstrap",
		"bash scripts/dev/bootstrap.sh",
		"name: RAM contract release gate",
		"bash scripts/release/post_v0_4/ram-contract-linux-x64-smoke.sh \\",
		"--report-dir " + reportRoot,
		"name: Upload RAM contract release reports",
		"uses: actions/upload-artifact@v4",
		"name: tetra-ram-contract-${{ github.sha }}-linux-x64",
		"path: " + reportRoot,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing RAM contract release readiness detail %q", want)
		}
	}
	section := workflowJobSection(text, "ram-contract-release-readiness-linux:")
	assertWorkflowUploadsContractArtifacts(t, section, reportRoot, contract)
	if strings.Contains(section, "continue-on-error") {
		t.Fatalf("RAM contract CI gate must not use continue-on-error")
	}
}

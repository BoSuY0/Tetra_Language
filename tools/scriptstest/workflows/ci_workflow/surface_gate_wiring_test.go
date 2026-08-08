package ci_workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceReleaseReadinessWorkflowRunsNonOptionalSurfaceGates(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"surface-release-readiness-linux:",
		"bash scripts/release/surface/product-gate.sh --report-dir reports/surface-product-v1",
			"bash scripts/release/surface/gate.sh \\",
			"--report-dir reports/surface-experimental-regression",
		"bash scripts/release/safe-view-lifetime/gate.sh \\",
		"--report-dir reports/safe-view-lifetime",
		"bash scripts/release/surface/api-stability-gate.sh \\",
		"--report-dir reports/surface-api-stability-v1",
		"go run ./tools/cmd/validate-surface-final-readiness --write",
		"go run ./tools/cmd/validate-surface-final-readiness \\",
		"--report-dir reports/surface-ui-production-final \\",
		"--expected-scope surface-v1-linux-web \\",
		"--require-clean \\",
		"--require-package",
		"reports/surface-product-v1",
		"reports/surface-experimental-regression",
		"reports/safe-view-lifetime",
		"reports/surface-api-stability-v1",
		"reports/surface-ui-production-final",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("ci workflow missing non-optional Surface release detail %q", want)
		}
	}
}

func TestSurfaceProductGateWorkflowWiringHasNoBypass(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	section := workflowJobSection(text, "surface-release-readiness-linux:")
	assertOrderedFragments(t, section,
		"name: Surface Morph gate",
		"name: Surface product gate",
		"bash scripts/release/surface/product-gate.sh --report-dir reports/surface-product-v1",
		"name: Surface experimental regression gate",
		"name: Surface final readiness",
		"validate-surface-final-readiness --write",
		"--report-dir reports/surface-ui-production-final",
		"--require-clean \\",
		"--require-package",
		"name: Upload release reports",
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
			t.Fatalf("Surface product gate CI job must not contain bypass marker %q", forbidden)
		}
	}
}

func TestSurfaceProductSliceGateWorkflowWiringHasNoBypass(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci workflow: %v", err)
	}
	text := string(raw)
	section := workflowJobSection(text, "surface-product-slice-linux:")
	assertOrderedFragments(
		t,
		section,
		"name: Surface product-slice gate",
		`export GOCACHE="${PWD}/.cache/go-build-surface-product-slice-ci"`,
		`export GOTMPDIR="${PWD}/.cache/go-tmp-surface-product-slice-ci"`,
		"bash scripts/release/surface/surface-product-slice-gate.sh \\",
		"--report-dir reports/surface-product-slice-ci",
		"name: Upload Surface product-slice reports",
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
			t.Fatalf("Surface product-slice CI job must not contain bypass marker %q", forbidden)
		}
	}
}

func TestSurfaceReleaseGatesHaveNoContinueOnError(t *testing.T) {
	for _, rel := range []string{
		filepath.Join(".github", "workflows", "ci.yml"),
		filepath.Join(".github", "workflows", "release-packages.yml"),
	} {
		raw, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(raw)
		if strings.Contains(text, "continue-on-error: true") {
			t.Fatalf("%s must not use continue-on-error for release gates", rel)
		}
	}
}

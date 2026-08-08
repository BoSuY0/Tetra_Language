package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureGitHead = "0123456789abcdef0123456789abcdef01234567"
const otherFixtureGitHead = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestValidateSurfaceProdAuditAcceptsCleanProdStableScopedAudit(t *testing.T) {
	audit := validSurfaceProdAudit(prodStableScopedVerdict)
	if err := validateFixtureAudit(audit); err != nil {
		t.Fatalf("validateAuditMarkdown failed: %v\n%s", err, audit)
	}
}

func TestValidateSurfaceProdAuditAcceptsCurrentHeadSentinel(t *testing.T) {
	audit := validSurfaceProdAuditWith(prodStableScopedVerdict, func(audit *surfaceProdAudit) {
		audit.GitHead = currentHeadSentinel
		for i := range audit.Reports {
			audit.Reports[i].GitHead = currentHeadSentinel
		}
	})
	if err := validateFixtureAudit(audit); err != nil {
		t.Fatalf("validateAuditMarkdown failed: %v\n%s", err, audit)
	}
}

func TestValidateSurfaceProdAuditRejectsDirtyCheckoutPromoted(t *testing.T) {
	audit := validSurfaceProdAuditWith(prodStableScopedVerdict, func(audit *surfaceProdAudit) {
		audit.GitDirty = true
		audit.CleanCheckout = false
	})
	err := validateFixtureAudit(audit)
	requireAuditIssue(t, err, "dirty checkout")
}

func TestValidateSurfaceProdAuditRejectsReportFromDifferentGitHead(t *testing.T) {
	audit := validSurfaceProdAuditWith(prodStableScopedVerdict, func(audit *surfaceProdAudit) {
		audit.Reports[0].GitHead = otherFixtureGitHead
	})
	err := validateFixtureAudit(audit)
	requireAuditIssue(t, err, "same commit")
}

func TestValidateSurfaceProdAuditRejectsMissingUnsupportedTargetNonclaims(t *testing.T) {
	audit := validSurfaceProdAuditWith(prodStableScopedVerdict, func(audit *surfaceProdAudit) {
		audit.ClaimGovernance.UnsupportedTargetNonclaims = []string{"windows-x64"}
	})
	err := validateFixtureAudit(audit)
	requireAuditIssue(t, err, "macos-x64")
}

func TestValidateSurfaceProdAuditRejectsExpectedStatusMismatch(t *testing.T) {
	audit := validSurfaceProdAudit("NEAR_READY_WITH_BLOCKERS")
	err := validateAuditMarkdown([]byte(audit), prodStableScopedVerdict, fixtureGitHead)
	requireAuditIssue(t, err, "expected status")
}

func TestValidateSurfaceProdAuditCLIReadsMarkdownAudit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "surface_prod_release_audit.md")
	audit := validSurfaceProdAudit(prodStableScopedVerdict)
	if err := os.WriteFile(path, []byte(audit), 0o644); err != nil {
		t.Fatalf("write audit: %v", err)
	}
	if err := run(validateAuditOptions{
		AuditPath:      path,
		ExpectedStatus: prodStableScopedVerdict,
		CurrentGitHead: fixtureGitHead,
	}); err != nil {
		t.Fatalf("run failed: %v", err)
	}
}

func requireAuditIssue(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected issue containing %q, got nil", want)
	}
	if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
		t.Fatalf("error = %v, want substring %q", err, want)
	}
}

func validateFixtureAudit(audit string) error {
	return validateAuditMarkdown([]byte(audit), prodStableScopedVerdict, fixtureGitHead)
}

func validSurfaceProdAudit(verdict string) string {
	return validSurfaceProdAuditWith(verdict, nil)
}

func validSurfaceProdAuditWith(verdict string, mutate func(*surfaceProdAudit)) string {
	audit := validSurfaceProdAuditObject(verdict)
	if mutate != nil {
		mutate(&audit)
	}
	raw, err := json.MarshalIndent(audit, "", "  ")
	if err != nil {
		panic(err)
	}
	return "# Surface Production Release Audit\n\nStatus: " + verdict +
		"\n\n```json surface-prod-audit\n" + string(raw) + "\n```\n"
}

func validSurfaceProdAuditObject(verdict string) surfaceProdAudit {
	commandStatus := "pass"
	blockerValues := []string{}
	if verdict != prodStableScopedVerdict {
		blockerValues = []string{"working tree is not clean in the current implementation branch"}
		commandStatus = "blocked"
	}
	return surfaceProdAudit{
		Schema:             auditSchemaV1,
		Verdict:            verdict,
		Level:              auditLevelV1,
		Scope:              prodStableScopedScope,
		ReleaseScope:       "surface-v1-linux-web",
		GitHead:            fixtureGitHead,
		GitDirty:           false,
		CleanCheckout:      true,
		GeneratedAtUTC:     "2026-06-10T18:00:00Z",
		Blockers:           blockerValues,
		Commands:           auditCommandFixtures(commandStatus),
		Reports:            auditReportFixtures(),
		TargetHostEvidence: auditTargetFixtures(),
		ClaimGovernance:    auditClaimGovernanceFixture(),
	}
}

func auditCommandFixtures(status string) []auditCommand {
	return []auditCommand{
		{Name: "git-head", Command: "git rev-parse HEAD", Status: status},
		{Name: "git-status", Command: "git status --short", Status: status},
		{Name: "full-go-test", Command: fullGoTestCommand, Status: status},
		{Name: "ci-test", Command: "bash scripts/ci/test.sh", Status: status},
		{
			Name: "prod-gate",
			Command: "bash scripts/release/surface/prod-gate.sh --report-dir " +
				"reports/surface-prod/final/prod",
			Status: status,
		},
		{
			Name: "validate-manifest",
			Command: "go run -buildvcs=false ./tools/cmd/validate-manifest " +
				"--manifest docs/generated/manifest.json",
			Status: status,
		},
		{
			Name: "verify-docs",
			Command: "go run -buildvcs=false ./tools/cmd/verify-docs " +
				"--manifest docs/generated/manifest.json",
			Status: status,
		},
		{
			Name: "validate-prod-audit",
			Command: "go run -buildvcs=false ./tools/cmd/validate-surface-prod-audit " +
				"--audit " + defaultAuditPath + " --expected-status PROD_STABLE_SCOPED",
			Status: status,
		},
		{
			Name: "validate-artifact-hashes",
			Command: "go run -buildvcs=false ./tools/cmd/validate-artifact-hashes " +
				"--manifest " + artifactHashManifestPath,
			Status: status,
		},
		{Name: "diff-check", Command: "git diff --check", Status: status},
		{
			Name:    "manifest-clean",
			Command: "git diff --exit-code -- docs/generated/manifest.json",
			Status:  status,
		},
	}
}

func auditReportFixtures() []auditReport {
	return []auditReport{
		auditReportFixture(
			"surface-prod-gate",
			"reports/surface-prod/final/prod/surface-release-v1/surface-prod-gate-report.json",
			"tetra.surface.prod-gate-report.v1",
		),
		auditReportFixture(
			"block-system",
			"reports/surface-prod/final/block-system/surface-block-system-gate-summary.json",
			"tetra.surface.block-system.gate.v1",
		),
		auditReportFixture(
			"morph",
			"reports/surface-prod/final/morph/surface-morph-gate-summary.json",
			"tetra.surface.morph.gate.v1",
		),
		auditReportFixture(
			"surface-release",
			"reports/surface-prod/final/surface-v1/surface-release-summary.json",
			"tetra.surface.release.v1",
		),
		auditReportFixture(
			"visual",
			"reports/surface-prod/final/visual/surface-visual-report.json",
			"tetra.surface.visual-regression.v1",
		),
		auditReportFixture(
			"perf",
			"reports/surface-prod/final/perf/surface-perf-report.json",
			"tetra.surface.perf-report.v1",
		),
		auditReportFixture(
			"security",
			"reports/surface-prod/final/security/surface-security-report.json",
			"tetra.surface.security-report.v1",
		),
		auditReportFixture(
			"package",
			"reports/surface-prod/final/package/surface-package-report.json",
			"tetra.surface.package-report.v1",
		),
		auditReportFixture(
			"safe-view-lifetime",
			"reports/surface-prod/final/safe-view-lifetime/"+
				"safe-view-lifetime-summary.json",
			"tetra.safe-view-lifetime.gate.v1",
		),
		auditReportFixture(
			"api-stability",
			"reports/surface-prod/final/api-stability/surface-api-stability-summary.json",
			"tetra.surface.api-stability.v1",
		),
		auditReportFixture(
			"electron-comparison",
			"reports/surface-prod/final/prod/surface-electron-comparison/"+
				"surface-electron-comparison-report.json",
			"tetra.surface.electron-comparison-report.v1",
		),
		auditReportFixture(
			"artifact-hashes",
			artifactHashManifestPath,
			"tetra.release-artifact-hashes.v1alpha1",
		),
	}
}

func auditReportFixture(name string, path string, schema string) auditReport {
	return auditReport{
		Name:                 name,
		Path:                 path,
		Schema:               schema,
		GitHead:              fixtureGitHead,
		SameCommit:           true,
		Required:             true,
		ArtifactHashManifest: artifactHashManifestPath,
	}
}

func auditTargetFixtures() []auditTarget {
	return []auditTarget{
		auditTargetFixture("headless", "release-evidence", "headless deterministic", false, false),
		auditTargetFixture("linux-x64", "prod", "linux-x64 real-window", true, false),
		auditTargetFixture("wasm32-web", "prod", "wasm32-web browser-canvas", true, false),
		auditTargetFixture(
			"windows-x64",
			"beta",
			"unsupported target-host boundary",
			false,
			true,
		),
		auditTargetFixture(
			"macos-x64",
			"beta",
			"unsupported target-host boundary",
			false,
			true,
		),
		auditTargetFixture("wasm32-wasi", "unsupported", "unsupported UI target", false, true),
	}
}

func auditTargetFixture(
	target string,
	tier string,
	evidence string,
	production bool,
	nonclaim bool,
) auditTarget {
	return auditTarget{
		Target:              target,
		Tier:                tier,
		Evidence:            evidence,
		Production:          production,
		UnsupportedNonclaim: nonclaim,
	}
}

func auditClaimGovernanceFixture() auditClaimGovernance {
	return auditClaimGovernance{
		PublicClaimSource:   defaultAuditPath,
		ProdClaimValidator:  "tools/cmd/validate-surface-prod-claim",
		FinalAuditValidator: "tools/cmd/validate-surface-prod-audit",
		FakeClaimRejections: []string{
			"fake electron/react/css replacement rejected",
			"fake cross-platform support rejected",
			"fake gpu production claim rejected",
			"fake full accessibility parity rejected",
			"missing target-host evidence rejected",
		},
		UnsupportedTargetNonclaims: []string{
			"windows-x64",
			"macos-x64",
			"wasm32-wasi",
			"GPU production",
			"full accessibility parity",
			"broad Electron replacement",
		},
	}
}

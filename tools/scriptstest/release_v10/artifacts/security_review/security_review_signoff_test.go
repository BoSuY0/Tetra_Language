package security_review

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityReviewSignoffValidatorRejectsWrongReleaseDecision(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: /tmp/tetra-v1-rc-security
Decision: approved for v0.1.2 release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `
- ` + "`bash scripts/release/v1_0/wasi-smoke.sh --report <path>`: pass" + `
- ` + "`bash scripts/release/v1_0/web-smoke.sh --report <path>`: pass" + `

## Artifact Hashes

- release_gate_summary.json: sha256:1111111111111111111111111111111111111111111111111111111111111111

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	if err := os.WriteFile(signoff, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/security-review.sh", "--signoff", signoff)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("signoff with wrong release decision should fail\n%s", out)
	}
	if !strings.Contains(string(out), "Decision") {
		t.Fatalf("validator should name decision failure:\n%s", out)
	}
}

func TestSecurityReviewSignoffValidatorRejectsWrongCommit(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: 0000000000000000000000000000000000000000
Report directory: /tmp/tetra-v1-rc-security
Decision: approved for ` + version + ` release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `
- ` + "`bash scripts/release/v1_0/wasi-smoke.sh --report <path>`: pass" + `
- ` + "`bash scripts/release/v1_0/web-smoke.sh --report <path>`: pass" + `

## Artifact Hashes

- release_gate_summary.json: sha256:1111111111111111111111111111111111111111111111111111111111111111

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	if err := os.WriteFile(signoff, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/security-review.sh", "--signoff", signoff)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("signoff with wrong commit should fail\n%s", out)
	}
	if !strings.Contains(string(out), "Reviewed commit") {
		t.Fatalf("validator should name commit failure:\n%s", out)
	}
}

func TestV0_3_0_security_signoff_rejects_mismatched_canonical_artifact(t *testing.T) {
	dir := t.TempDir()
	reportDir := filepath.Join(dir, "report")
	artifactsDir := filepath.Join(reportDir, "artifacts")
	if err := os.MkdirAll(artifactsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	summaryPath := filepath.Join(reportDir, "summary.json")
	hashesPath := filepath.Join(reportDir, "artifact-hashes.json")
	releaseStatePath := filepath.Join(artifactsDir, "release-state.json")
	archivedSignoffPath := filepath.Join(artifactsDir, "security-review.md")
	signoffPath := filepath.Join(dir, "security-review.md")

	writeFile(summaryPath, `{"schema":"tetra.release-gate-summary.v1","status":"pass"}`+"\n")
	writeFile(
		hashesPath,
		`{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":[]}`+"\n",
	)
	writeFile(releaseStatePath, `{"schema":"tetra.release-state.v1","status":"pass"}`+"\n")

	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: ` + reportDir + `
Decision: approved for ` + version + ` release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `
- ` + "`bash scripts/release/v1_0/wasi-smoke.sh --report <path>`: pass" + `
- ` + "`bash scripts/release/v1_0/web-smoke.sh --report <path>`: pass" + `

## Artifact Hashes

- summary.json: sha256:0000000000000000000000000000000000000000000000000000000000000000
- artifact-hashes.json: ` + sha256ForTest(t, hashesPath) + `
- artifacts/release-state.json: ` + sha256ForTest(t, releaseStatePath) + `
- artifacts/security-review.md: sha256:2222222222222222222222222222222222222222222222222222222222222222

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	writeFile(signoffPath, raw)
	writeFile(archivedSignoffPath, raw)

	cmd := exec.Command(
		"bash",
		"scripts/release/v0_3_0/security-review.sh",
		"--signoff",
		signoffPath,
	)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("v0.3.0 signoff with mismatched canonical summary artifact should fail\n%s", out)
	}
	if !strings.Contains(string(out), "canonical gate artifact summary.json hash mismatch") {
		t.Fatalf("validator should name mismatched canonical summary artifact:\n%s", out)
	}
}

func TestV0_3_0_security_signoff_rejects_missing_required_canonical_artifact_listing(t *testing.T) {
	dir := t.TempDir()
	reportDir := filepath.Join(dir, "report")
	artifactsDir := filepath.Join(reportDir, "artifacts")
	if err := os.MkdirAll(artifactsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	summaryPath := filepath.Join(reportDir, "summary.json")
	hashesPath := filepath.Join(reportDir, "artifact-hashes.json")
	releaseStatePath := filepath.Join(artifactsDir, "release-state.json")
	archivedSignoffPath := filepath.Join(artifactsDir, "security-review.md")
	signoffPath := filepath.Join(dir, "security-review.md")

	writeFile(summaryPath, `{"schema":"tetra.release-gate-summary.v1","status":"pass"}`+"\n")
	writeFile(
		hashesPath,
		`{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":[]}`+"\n",
	)
	writeFile(releaseStatePath, `{"schema":"tetra.release-state.v1","status":"pass"}`+"\n")

	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: ` + reportDir + `
Decision: approved for ` + version + ` release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `
- ` + "`bash scripts/release/v1_0/wasi-smoke.sh --report <path>`: pass" + `
- ` + "`bash scripts/release/v1_0/web-smoke.sh --report <path>`: pass" + `

## Artifact Hashes

- summary.json: ` + sha256ForTest(t, summaryPath) + `
- artifact-hashes.json: ` + sha256ForTest(t, hashesPath) + `
- artifacts/security-review.md: sha256:2222222222222222222222222222222222222222222222222222222222222222

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	writeFile(signoffPath, raw)
	writeFile(archivedSignoffPath, raw)

	cmd := exec.Command(
		"bash",
		"scripts/release/v0_3_0/security-review.sh",
		"--signoff",
		signoffPath,
	)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("v0.3.0 signoff missing canonical release-state artifact should fail\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"missing required canonical gate artifact listing: release-state.json",
	) {
		t.Fatalf("validator should name missing canonical release-state artifact:\n%s", out)
	}
}

func TestV0_3_0_security_signoff_canonical_hash_lookup_ignores_bullets_outside_artifact_hashes(
	t *testing.T,
) {
	dir := t.TempDir()
	reportDir := filepath.Join(dir, "report")
	artifactsDir := filepath.Join(reportDir, "artifacts")
	if err := os.MkdirAll(artifactsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	summaryPath := filepath.Join(reportDir, "summary.json")
	hashesPath := filepath.Join(reportDir, "artifact-hashes.json")
	releaseStatePath := filepath.Join(artifactsDir, "release-state.json")
	archivedSignoffPath := filepath.Join(artifactsDir, "security-review.md")
	signoffPath := filepath.Join(dir, "security-review.md")

	writeFile(summaryPath, `{"schema":"tetra.release-gate-summary.v1","status":"pass"}`+"\n")
	writeFile(
		hashesPath,
		`{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":[]}`+"\n",
	)
	writeFile(releaseStatePath, `{"schema":"tetra.release-state.v1","status":"pass"}`+"\n")

	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: ` + reportDir + `
Decision: approved for ` + version + ` release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `
- ` + "`bash scripts/release/v1_0/wasi-smoke.sh --report <path>`: pass" + `
- ` + "`bash scripts/release/v1_0/web-smoke.sh --report <path>`: pass" + `

## Artifact Hashes

- artifact-hashes.json: ` + sha256ForTest(t, hashesPath) + `
- artifacts/release-state.json: ` + sha256ForTest(t, releaseStatePath) + `

## Archived Artifacts

- summary.json: ` + sha256ForTest(t, summaryPath) + `
- artifacts/security-review.md is copied from this signoff.

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	writeFile(signoffPath, raw)
	writeFile(archivedSignoffPath, raw)

	cmd := exec.Command(
		"bash",
		"scripts/release/v0_3_0/security-review.sh",
		"--signoff",
		signoffPath,
	)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf(
			"v0.3.0 signoff must ignore canonical summary hash outside Artifact Hashes\n%s",
			out,
		)
	}
	if !strings.Contains(
		string(out),
		"missing required canonical gate artifact hash: summary.json",
	) {
		t.Fatalf(
			"validator should require canonical summary hash in Artifact Hashes section:\n%s",
			out,
		)
	}
}

func TestV0_3_0_security_signoff_rejects_listed_artifact_hash_mismatch(t *testing.T) {
	dir := t.TempDir()
	reportDir := filepath.Join(dir, "report")
	artifactsDir := filepath.Join(reportDir, "artifacts")
	if err := os.MkdirAll(artifactsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	summaryPath := filepath.Join(reportDir, "summary.json")
	hashesPath := filepath.Join(reportDir, "artifact-hashes.json")
	releaseStatePath := filepath.Join(artifactsDir, "release-state.json")
	extraAuditPath := filepath.Join(artifactsDir, "extra-audit.txt")
	archivedSignoffPath := filepath.Join(artifactsDir, "security-review.md")
	signoffPath := filepath.Join(dir, "security-review.md")

	writeFile(summaryPath, `{"schema":"tetra.release-gate-summary.v1","status":"pass"}`+"\n")
	writeFile(
		hashesPath,
		`{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":[]}`+"\n",
	)
	writeFile(releaseStatePath, `{"schema":"tetra.release-state.v1","status":"pass"}`+"\n")
	writeFile(extraAuditPath, "independent security audit evidence\n")

	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: ` + reportDir + `
Decision: approved for ` + version + ` release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `
- ` + "`bash scripts/release/v1_0/wasi-smoke.sh --report <path>`: pass" + `
- ` + "`bash scripts/release/v1_0/web-smoke.sh --report <path>`: pass" + `

## Artifact Hashes

- summary.json: ` + sha256ForTest(t, summaryPath) + `
- artifact-hashes.json: ` + sha256ForTest(t, hashesPath) + `
- artifacts/release-state.json: ` + sha256ForTest(t, releaseStatePath) + `
- artifacts/extra-audit.txt: sha256:0000000000000000000000000000000000000000000000000000000000000000

## Archived Artifacts

- artifacts/security-review.md is copied from this signoff.

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	writeFile(signoffPath, raw)
	writeFile(archivedSignoffPath, raw)

	cmd := exec.Command(
		"bash",
		"scripts/release/v0_3_0/security-review.sh",
		"--signoff",
		signoffPath,
	)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("v0.3.0 signoff with mismatched listed artifact hash should fail\n%s", out)
	}
	if !strings.Contains(string(out), "listed artifact artifacts/extra-audit.txt hash mismatch") {
		t.Fatalf("validator should name mismatched listed artifact hash:\n%s", out)
	}
}

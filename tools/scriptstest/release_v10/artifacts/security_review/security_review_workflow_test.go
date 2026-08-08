package security_review

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseV10SecurityReviewWorkflowLivesInVersionedReleaseScript(t *testing.T) {
	root := repoRoot(t)
	versionedPath := filepath.Join(root, "scripts", "release", "v1_0", "security-review.sh")
	assertLegacyFileRemoved(
		t,
		"scripts/release_v1_0_security_review.sh",
		"scripts/release/v1_0/security-review.sh directly",
	)
	versionedRaw, err := os.ReadFile(versionedPath)
	if err != nil {
		t.Fatalf("read versioned security review script: %v", err)
	}
	versionedText := string(versionedRaw)
	for _, want := range []string{
		"Usage:",
		"bash scripts/release/v1_0/security-review.sh --signoff PATH",
		"current_release_version()",
		"Decision:",
		"Evidence Commands",
		"Residual Risks",
	} {
		if !strings.Contains(versionedText, want) {
			t.Fatalf("scripts/release/v1_0/security-review.sh missing %q", want)
		}
	}
	assertNoLegacyMention(
		t,
		versionedText,
		"scripts/release_v1_0_security_review.sh",
		"scripts/release/v1_0/security-review.sh",
	)
}

func TestReleaseV10SecurityReviewRejectsMissingPathArguments(t *testing.T) {
	root := releaseV10SecurityReviewPathFakeRepo(t)

	for _, tc := range []struct {
		flag string
		want string
	}{
		{flag: "--write-template", want: "security_review: --write-template requires a path"},
		{flag: "--signoff", want: "security_review: --signoff requires a path"},
	} {
		out, err := runReleaseV10SecurityReview(t, root, tc.flag)
		if err == nil {
			t.Fatalf("expected missing %s argument rejection\n%s", tc.flag, out)
		}
		if !strings.Contains(string(out), tc.want) {
			t.Fatalf(
				"missing %s argument output missing controlled error %q:\n%s",
				tc.flag,
				tc.want,
				out,
			)
		}
		assertOutputAvoidsRawPathUtilityErrors(t, out)
	}
}

func TestReleaseV10SecurityReviewRejectsDirectoryTemplatePath(t *testing.T) {
	root := releaseV10SecurityReviewPathFakeRepo(t)
	templatePath := filepath.Join(root, "template-dir")
	if err := os.MkdirAll(templatePath, 0o755); err != nil {
		t.Fatal(err)
	}

	out, err := runReleaseV10SecurityReview(t, root, "--write-template", templatePath)
	if err == nil {
		t.Fatalf("expected directory template path rejection\n%s", out)
	}
	if !strings.Contains(
		string(out),
		"security_review: refusing to use directory template path: "+templatePath,
	) {
		t.Fatalf("directory template output missing controlled error:\n%s", out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestReleaseV10SecurityReviewWritesDashPrefixedTemplatePath(t *testing.T) {
	root := releaseV10SecurityReviewPathFakeRepo(t)
	templateArg := "-security-template.md"

	out, err := runReleaseV10SecurityReview(t, root, "--write-template", templateArg)
	if err != nil {
		t.Fatalf("dash-prefixed template path should work: %v\n%s", err, out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
	if _, err := os.Stat(filepath.Join(root, templateArg)); err != nil {
		t.Fatalf("dash-prefixed template was not written: %v\n%s", err, out)
	}
}

func TestReleaseV10SecurityReviewAcceptsDashPrefixedSignoffPath(t *testing.T) {
	root := releaseV10SecurityReviewPathFakeRepo(t)
	signoffArg := "-security-review.md"
	signoffPath := filepath.Join(root, signoffArg)
	if err := os.WriteFile(
		signoffPath,
		[]byte(validReleaseV10SecuritySignoff("v1.0.0", "0123456789abcdef0123456789abcdef01234567")),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	out, err := runReleaseV10SecurityReview(t, root, "--signoff", signoffArg)
	if err != nil {
		t.Fatalf("dash-prefixed signoff path should validate: %v\n%s", err, out)
	}
	assertOutputAvoidsRawPathUtilityErrors(t, out)
}

func TestSecurityReviewSignoffValidatorAcceptsAuditableSignoff(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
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
- security-review.md: sha256:2222222222222222222222222222222222222222222222222222222222222222

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	if err := os.WriteFile(signoff, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/security-review.sh", "--signoff", signoff)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("security review signoff should validate: %v\n%s", err, out)
	}
}

func TestSecurityReviewSignoffValidatorAcceptsConcreteSmokeReportPaths(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: /tmp/tetra-v1-rc-security
Decision: approved for ` + version + ` release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `
- ` + "`bash scripts/release/v1_0/wasi-smoke.sh --report reports/v1_0/wasi-smoke.json`: pass" + `
- ` + "`bash scripts/release/v1_0/web-smoke.sh --report reports/v1_0/web-ui-smoke.json`: pass" + `

## Artifact Hashes

- release_gate_summary.json: sha256:1111111111111111111111111111111111111111111111111111111111111111
- security-review.md: sha256:2222222222222222222222222222222222222222222222222222222222222222

## Residual Risks

- None beyond the documented beta/post-v1 Eco trust surfaces.
`
	if err := os.WriteFile(signoff, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v1_0/security-review.sh", "--signoff", signoff)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf(
			"security review signoff with concrete smoke report paths should validate: %v\n%s",
			err,
			out,
		)
	}
}

func TestSecurityReviewSignoffValidatorRejectsTemplatePlaceholders(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	version := currentReleaseVersion(t)
	cmd := exec.Command(
		"bash",
		"scripts/release/v1_0/security-review.sh",
		"--write-template",
		signoff,
	)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("write template failed: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(signoff)
	if err != nil {
		t.Fatalf("read generated template: %v", err)
	}
	for _, want := range []string{
		"# " + version + " Security Review Signoff",
		"Decision: <approved for " + version + " release | blocked>",
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("generated template missing current release text %q:\n%s", want, raw)
		}
	}

	cmd = exec.Command("bash", "scripts/release/v1_0/security-review.sh", "--signoff", signoff)
	cmd.Dir = repoRoot(t)
	out, err = cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("placeholder signoff should fail validation\n%s", out)
	}
	if !strings.Contains(string(out), "placeholder") {
		t.Fatalf("validator should explain placeholder failure:\n%s", out)
	}
}

func TestReleaseV040SecurityReviewWritesV040Template(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	cmd := exec.Command(
		"bash",
		"scripts/release/v0_4_0/security-review.sh",
		"--write-template",
		signoff,
	)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("write v0.4.0 template failed: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(signoff)
	if err != nil {
		t.Fatalf("read generated template: %v", err)
	}
	for _, want := range []string{
		"# v0.4.0 Security Review Signoff",
		"Decision: <approved for v0.4.0 release | blocked>",
		"`go run ./tools/cmd/validate-v0-4-readiness",
		("`go run ./cli/cmd/tetra smoke --target linux-x64 --run=true --" +
			"report reports/v0.4.0/linux-host-smoke.json`"),
		"`bash scripts/release/v0_4_0/distributed-actors-linux-x64-smoke.sh --report-dir reports/v0.4.0`",
		"`bash scripts/release/v0_4_0/native-ui-linux-x64-smoke.sh --report-dir reports/v0.4.0`",
		"`git diff --check`",
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("generated v0.4.0 template missing %q:\n%s", want, raw)
		}
	}
}

func TestReleaseV040SecurityReviewValidatesScopedSignoff(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	head := currentGitHead(t)
	raw := `# v0.4.0 Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: /tmp/tetra-v0.4.0-gate
Decision: approved for v0.4.0 release

## Evidence Commands

- ` + ("`go run ./tools/cmd/validate-v0-4-readiness --features " +
		"<features.json> --targets <targets.json> --manifest docs/generated/" +
		"manifest.json --scope-decisions docs/release/v0_4/data/v0_4_0_scope_" +
		"decisions.json`: pass") + `
- ` + "`go test ./compiler/... ./cli/... ./tools/... -count=1`: pass" + `
- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + ("`go run ./cli/cmd/tetra smoke --target linux-x64 --run=true --" +
		"report reports/v0.4.0/linux-host-smoke.json`: pass") + `
- ` + ("`bash scripts/release/v0_4_0/distributed-actors-linux-x64-" +
		"smoke.sh --report-dir reports/v0.4.0`: pass") + `
- ` + ("`bash scripts/release/v0_4_0/native-ui-linux-x64-smoke.sh --" +
		"report-dir reports/v0.4.0`: pass") + `
- ` + "`git diff --check`: pass" + `

## Security Areas

- filesystem, networking, crypto, and capability effects for the scoped Linux surface: approved
- Linux-x64 runtime execution and native process boundaries: approved
- UI event dispatch and command execution: approved
- distributed actors, scheduling, cancellation, and failure modes: approved
- artifact hashes and release-state integrity: approved
- ` + "excluded EcoNet/WASI/Web/Windows/macOS boundaries are not part of " +
		"this v0.4.0 production signoff: approved" + `

## Artifact Hashes

- summary.json: sha256:1111111111111111111111111111111111111111111111111111111111111111

## Residual Risks

- None
`
	if err := os.WriteFile(signoff, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/release/v0_4_0/security-review.sh", "--signoff", signoff)
	cmd.Dir = repoRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("valid scoped v0.4.0 signoff should pass: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "v0.4.0 security review signoff valid") {
		t.Fatalf("v0.4.0 security review output missing success line:\n%s", out)
	}
}

func TestReleaseV040SecurityReviewWorkflowLivesInVersionedReleaseScript(t *testing.T) {
	root := repoRoot(t)
	assertLegacyFileRemoved(
		t,
		"scripts/release_v0_4_0_security_review.sh",
		"scripts/release/v0_4_0/security-review.sh directly",
	)
	raw, err := os.ReadFile(
		filepath.Join(root, "scripts", "release", "v0_4_0", "security-review.sh"),
	)
	if err != nil {
		t.Fatalf("read v0.4.0 security review script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`bash scripts/release/v0_4_0/security-review.sh --signoff PATH`,
		`bash scripts/release/v0_4_0/security-review.sh --write-template PATH`,
		`release_v0_4_0_security_review`,
		`v0.4.0 security review signoff valid`,
		`excluded EcoNet/WASI/Web/Windows/macOS boundaries`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("v0.4.0 security review script missing %q", want)
		}
	}
	assertNoLegacyMention(
		t,
		text,
		"scripts/release_v0_4_0_security_review.sh",
		"scripts/release/v0_4_0/security-review.sh",
	)
}

func TestSecurityReviewSignoffValidatorRequiresPrivacyAndWASMEvidence(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
Report directory: /tmp/tetra-v1-rc-security
Decision: approved for ` + version + ` release

## Evidence Commands

- ` + "`go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json`: pass" + `
- ` + "`go test ./compiler/... -run 'Unsafe|Capability|Effect|MMIO|Mem' -count=1`: pass" + `
- ` + "`go test ./cli/... ./tools/... -run 'Eco|Permission|Capsule|Trust' -count=1`: pass" + `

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
		t.Fatalf("signoff without privacy/WASM evidence should fail\n%s", out)
	}
	for _, want := range []string{
		"go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1",
	} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("validator should name missing evidence %q:\n%s", want, out)
		}
	}
}

func TestSecurityReviewSignoffValidatorRequiresArtifactHashes(t *testing.T) {
	dir := t.TempDir()
	signoff := filepath.Join(dir, "security-review.md")
	head := currentGitHead(t)
	version := currentReleaseVersion(t)
	raw := `# ` + version + ` Security Review Signoff

Reviewer: Release Reviewer <security@example.invalid>
Reviewed commit: ` + head + `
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

- release_gate_summary.json: sha256:not-a-real-hash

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
		t.Fatalf("signoff with invalid artifact hash should fail\n%s", out)
	}
	if !strings.Contains(string(out), "artifact hash") {
		t.Fatalf("validator should name artifact hash failure:\n%s", out)
	}
}

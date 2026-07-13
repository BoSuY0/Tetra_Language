package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateSurfaceProdAuditAcceptsCleanProdStableScopedAudit(t *testing.T) {
	audit := validSurfaceProdAudit("PROD_STABLE_SCOPED")
	if err := validateAuditMarkdown([]byte(audit), "PROD_STABLE_SCOPED", (("0123456789abcdef012345" +
		"6789abcdef012345") +
		"67")); err != nil {
		t.Fatalf("validateAuditMarkdown failed: %v\n%s", err, audit)
	}
}

func TestValidateSurfaceProdAuditAcceptsCurrentHeadSentinel(t *testing.T) {
	audit := strings.ReplaceAll(
		validSurfaceProdAudit("PROD_STABLE_SCOPED"),
		"0123456789abcdef0123456789abcdef01234567",
		"CURRENT_HEAD",
	)
	if err := validateAuditMarkdown([]byte(audit), "PROD_STABLE_SCOPED", (("0123456789abcdef012345" +
		"6789abcdef012345") +
		"67")); err != nil {
		t.Fatalf("validateAuditMarkdown failed: %v\n%s", err, audit)
	}
}

func TestValidateSurfaceProdAuditAcceptsCommandAndPathParts(t *testing.T) {
	audit := validSurfaceProdAudit(prodStableScopedVerdict)
	audit = strings.Replace(
		audit,
		`"command": "git rev-parse HEAD"`,
		`"command_parts": ["git", "rev-parse", "HEAD"]`,
		1,
	)
	audit = strings.Replace(
		audit,
		`"path": "reports/surface-prod/final/prod/surface-release-v1/`+
			`surface-prod-gate-report.json"`,
		`"path_parts": ["reports/surface-prod/final/prod/", `+
			`"surface-release-v1/", "surface-prod-gate-report.json"]`,
		1,
	)
	if err := validateAuditMarkdown(
		[]byte(audit),
		prodStableScopedVerdict,
		"0123456789abcdef0123456789abcdef01234567",
	); err != nil {
		t.Fatalf("validateAuditMarkdown with parts failed: %v", err)
	}
}

func TestValidateSurfaceProdAuditRejectsConflictingOrEmptyParts(t *testing.T) {
	command := `"command": "git rev-parse HEAD"`
	path := `"path": "reports/surface-prod/final/prod/surface-release-v1/` +
		`surface-prod-gate-report.json"`
	for _, tc := range []struct {
		name        string
		old         string
		replacement string
		want        string
	}{
		{
			name: "command both",
			old:  command,
			replacement: command +
				`, "command_parts": ["git", "rev-parse", "HEAD"]`,
			want: "exactly one of command or command_parts",
		},
		{
			name:        "command empty parts",
			old:         command,
			replacement: `"command_parts": []`,
			want:        "command_parts must not be empty",
		},
		{
			name: "path both",
			old:  path,
			replacement: path +
				`, "path_parts": ["reports/", "surface-prod-gate-report.json"]`,
			want: "exactly one of path or path_parts",
		},
		{
			name:        "path empty parts",
			old:         path,
			replacement: `"path_parts": []`,
			want:        "path_parts must not be empty",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			audit := strings.Replace(
				validSurfaceProdAudit(prodStableScopedVerdict),
				tc.old,
				tc.replacement,
				1,
			)
			err := validateAuditMarkdown(
				[]byte(audit),
				prodStableScopedVerdict,
				"0123456789abcdef0123456789abcdef01234567",
			)
			requireAuditIssue(t, err, tc.want)
		})
	}
}

func TestValidateSurfaceProdAuditRejectsDirtyCheckoutPromoted(t *testing.T) {
	audit := strings.Replace(
		validSurfaceProdAudit("PROD_STABLE_SCOPED"),
		`"git_dirty": false`,
		`"git_dirty": true`,
		1,
	)
	audit = strings.Replace(
		audit,
		`"clean_checkout": true`,
		`"clean_checkout": false`,
		1,
	)
	err := validateAuditMarkdown(
		[]byte(audit),
		"PROD_STABLE_SCOPED",
		"0123456789abcdef0123456789abcdef01234567",
	)
	requireAuditIssue(t, err, "dirty checkout")
}

func TestValidateSurfaceProdAuditRejectsReportFromDifferentGitHead(t *testing.T) {
	audit := strings.Replace(
		validSurfaceProdAudit("PROD_STABLE_SCOPED"),
		("\"git_head\": \"0123456789abcdef0123456789abcdef01234567\", \"" +
			"same_commit\": true, \"required\": true, \"artifact_hash_manif" +
			"est\": \"reports/surface-prod/final/artifact-hashes.json\""),
		("\"git_head\": \"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\", \"" +
			"same_commit\": true, \"required\": true, \"artifact_hash_manif" +
			"est\": \"reports/surface-prod/final/artifact-hashes.json\""),
		1,
	)
	err := validateAuditMarkdown(
		[]byte(audit),
		"PROD_STABLE_SCOPED",
		"0123456789abcdef0123456789abcdef01234567",
	)
	requireAuditIssue(t, err, "same commit")
}

func TestValidateSurfaceProdAuditRejectsMissingUnsupportedTargetNonclaims(
	t *testing.T,
) {
	audit := strings.Replace(
		validSurfaceProdAudit("PROD_STABLE_SCOPED"),
		("\"unsupported_target_nonclaims\": [\"windows-x64\", \"macos-x6" +
			"4\", \"wasm32-wasi\", \"GPU production\", \"full accessibility" +
			" parity\", \"broad Electron replacement\"]"),
		`"unsupported_target_nonclaims": ["windows-x64"]`,
		1,
	)
	err := validateAuditMarkdown(
		[]byte(audit),
		"PROD_STABLE_SCOPED",
		"0123456789abcdef0123456789abcdef01234567",
	)
	requireAuditIssue(t, err, "macos-x64")
}

func TestValidateSurfaceProdAuditRejectsExpectedStatusMismatch(t *testing.T) {
	audit := validSurfaceProdAudit("NEAR_READY_WITH_BLOCKERS")
	err := validateAuditMarkdown(
		[]byte(audit),
		"PROD_STABLE_SCOPED",
		"0123456789abcdef0123456789abcdef01234567",
	)
	requireAuditIssue(t, err, "expected status")
}

func TestValidateSurfaceProdAuditCLIReadsMarkdownAudit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "surface_prod_release_audit.md")
	if err := os.WriteFile(
		path,
		[]byte(
			validSurfaceProdAudit(
				"PROD_STABLE_SCOPED",
			),
		),
		0o644,
	); err !=
		nil {
		t.Fatalf("write audit: %v", err)
	}
	if err := run(validateAuditOptions{
		AuditPath:      path,
		ExpectedStatus: "PROD_STABLE_SCOPED",
		CurrentGitHead: "0123456789abcdef0123456789abcdef01234567",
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

func validSurfaceProdAudit(verdict string) string {
	blockers := `[]`
	commandStatus := `"pass"`
	if verdict != "PROD_STABLE_SCOPED" {
		blockers = `["working tree is not clean in the current implementation branch"]`
		commandStatus = `"blocked"`
	}
	return `# Surface Production Release Audit

Status: ` + verdict + `

` + "```json surface-prod-audit" + `
{
  "schema": "tetra.surface.prod-audit.v1",
  "verdict": "` + verdict + `",
  "level": "surface-prod-final-same-commit-audit-v1",
  "scope": "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
  "release_scope": "surface-v1-linux-web",
  "git_head": "0123456789abcdef0123456789abcdef01234567",
  "git_dirty": false,
  "clean_checkout": true,
  "generated_at_utc": "2026-06-10T18:00:00Z",
  "blockers": ` + blockers + (",\n  \"commands\": [\n" +
		"    {\"name\": \"git-h" +
		"ead\", \"command\": \"" +
		"git rev-parse HEAD\", " +
		"\"status\": ") + commandStatus + (("},\n    {\"name\": \"g" +
		"it-status\", \"c") +
		"ommand\": \"git status --short\", \"st" +
		"atus\": ") + commandStatus + (("},\n    {\"name\": \"full-go-test\", " +
		"\"command\": \"go test -b") +
		"uildvcs=false ./compiler/... ./cli/... ./tools/... -count=1\"," +
		" \"status\": ") + commandStatus + (("},\n    {\"name\": \"ci-test\", \"comm" +
		"and\": \"bash scripts/ci") +
		"/test.sh\", \"status\": ") + commandStatus + (("},\n    {\"name\": \"prod-gate\", \"co" +
		"mmand\": \"bash scripts/") +
		"release/surface/prod-gate.sh --report-dir reports/surface-prod" +
		"/final/prod\", \"status\": ") + commandStatus + (("},\n    {\"name\": \"validate-manifest" +
		"\", \"command\": \"go ru") +
		"n -buildvcs=false ./tools/cmd/validate-manifest --manifest doc" +
		("s/generated/manifest.json\", \"status" +
			"\": ")) + commandStatus + (("},\n    {\"name\": \"verify-docs\", \"" +
		"command\": \"go run -bui") +
		"ldvcs=false ./tools/cmd/verify-docs --manifest docs/generated/" +
		"manifest.json\", \"status\": ") + commandStatus + (("},\n    {\"name\": \"validate-prod-aud" +
		"it\", \"command\": \"go ") +
		"run -buildvcs=false ./tools/cmd/validate-surface-prod-audit --" +
		"audit docs/release/surface_prod_release_audit.md --expected-st" +
		("atus PROD_STABLE_SCOPED\", \"status\":" +
			" ")) + commandStatus + (("},\n    {\"name\": \"validate-artifact" +
		"-hashes\", \"command\": ") +
		"\"go run -buildvcs=false ./tools/cmd/validate-artifact-hashes " +
		"--manifest reports/surface-prod/final/artifact-hashes.json\", " +
		"\"status\": ") + commandStatus + (("},\n    {\"name\": \"diff-check\", \"c" +
		"ommand\": \"git diff --c") +
		"heck\", \"status\": ") + commandStatus + (("},\n    {\"name\": \"manifest-clean\"," +
		" \"command\": \"git diff") +
		(" --exit-code -- docs/generated/manifes" +
			"t.json\", \"status\": ")) + commandStatus + (("}\n  ],\n  \"reports\": [\n    {\"name" +
		"\": \"surface-prod-gate") +
		"\", \"path\": \"reports/surface-prod/final/prod/surface-releas" +
		"e-v1/surface-prod-gate-report.json\", \"schema\": \"tetra.surf" +
		"ace.prod-gate-report.v1\", \"git_head\": \"0123456789abcdef012" +
		"3456789abcdef01234567\", \"same_commit\": true, \"required\": " +
		"true, \"artifact_hash_manifest\": \"reports/surface-prod/final" +
		"/artifact-hashes.json\"},\n    {\"name\": \"block-system\", \"" +
		"path\": \"reports/surface-prod/final/block-system/surface-bloc" +
		"k-system-gate-summary.json\", \"schema\": \"tetra.surface.bloc" +
		"k-system.gate.v1\", \"git_head\": \"0123456789abcdef0123456789" +
		"abcdef01234567\", \"same_commit\": true, \"required\": true, " +
		"\"artifact_hash_manifest\": \"reports/surface-prod/final/artif" +
		"act-hashes.json\"},\n    {\"name\": \"morph\", \"path\": \"rep" +
		"orts/surface-prod/final/morph/surface-morph-gate-summary.json" +
		"\", \"schema\": \"tetra.surface.morph.gate.v1\", \"git_head\":" +
		" \"0123456789abcdef0123456789abcdef01234567\", \"same_commit\"" +
		": true, \"required\": true, \"artifact_hash_manifest\": \"repo" +
		"rts/surface-prod/final/artifact-hashes.json\"},\n    {\"name\"" +
		": \"surface-release\", \"path\": \"reports/surface-prod/final/" +
		"surface-v1/surface-release-summary.json\", \"schema\": \"tetra" +
		".surface.release.v1\", \"git_head\": \"0123456789abcdef0123456" +
		"789abcdef01234567\", \"same_commit\": true, \"required\": true" +
		", \"artifact_hash_manifest\": \"reports/surface-prod/final/art" +
		"ifact-hashes.json\"},\n    {\"name\": \"visual\", \"path\": \"" +
		"reports/surface-prod/final/visual/surface-visual-report.json\"" +
		", \"schema\": \"tetra.surface.visual-regression.v1\", \"git_he" +
		"ad\": \"0123456789abcdef0123456789abcdef01234567\", \"same_com" +
		"mit\": true, \"required\": true, \"artifact_hash_manifest\": " +
		"\"reports/surface-prod/final/artifact-hashes.json\"},\n    {\"" +
		"name\": \"perf\", \"path\": \"reports/surface-prod/final/perf/" +
		"surface-perf-report.json\", \"schema\": \"tetra.surface.perf-r" +
		"eport.v1\", \"git_head\": \"0123456789abcdef0123456789abcdef01" +
		"234567\", \"same_commit\": true, \"required\": true, \"artifac" +
		"t_hash_manifest\": \"reports/surface-prod/final/artifact-hashe" +
		"s.json\"},\n    {\"name\": \"security\", \"path\": \"reports/s" +
		"urface-prod/final/security/surface-security-report.json\", \"s" +
		"chema\": \"tetra.surface.security-report.v1\", \"git_head\": " +
		"\"0123456789abcdef0123456789abcdef01234567\", \"same_commit\":" +
		" true, \"required\": true, \"artifact_hash_manifest\": \"repor" +
		"ts/surface-prod/final/artifact-hashes.json\"},\n    {\"name\":" +
		" \"package\", \"path\": \"reports/surface-prod/final/package/s" +
		"urface-package-report.json\", \"schema\": \"tetra.surface.pack" +
		"age-report.v1\", \"git_head\": \"0123456789abcdef0123456789abc" +
		"def01234567\", \"same_commit\": true, \"required\": true, \"ar" +
		"tifact_hash_manifest\": \"reports/surface-prod/final/artifact-" +
		"hashes.json\"},\n    {\"name\": \"safe-view-lifetime\", \"path" +
		"\": \"reports/surface-prod/final/safe-view-lifetime/safe-view-" +
		"lifetime-summary.json\", \"schema\": \"tetra.safe-view-lifetim" +
		"e.gate.v1\", \"git_head\": \"0123456789abcdef0123456789abcdef0" +
		"1234567\", \"same_commit\": true, \"required\": true, \"artifa" +
		"ct_hash_manifest\": \"reports/surface-prod/final/artifact-hash" +
		"es.json\"},\n    {\"name\": \"api-stability\", \"path\": \"rep" +
		"orts/surface-prod/final/api-stability/surface-api-stability-su" +
		"mmary.json\", \"schema\": \"tetra.surface.api-stability.v1\", " +
		"\"git_head\": \"0123456789abcdef0123456789abcdef01234567\", \"" +
		"same_commit\": true, \"required\": true, \"artifact_hash_manif" +
		"est\": \"reports/surface-prod/final/artifact-hashes.json\"},\n" +
		"    {\"name\": \"electron-comparison\", \"path\": \"reports/su" +
		"rface-prod/final/prod/surface-electron-comparison/surface-elec" +
		"tron-comparison-report.json\", \"schema\": \"tetra.surface.ele" +
		"ctron-comparison-report.v1\", \"git_head\": \"0123456789abcdef" +
		"0123456789abcdef01234567\", \"same_commit\": true, \"required" +
		"\": true, \"artifact_hash_manifest\": \"reports/surface-prod/f" +
		"inal/artifact-hashes.json\"},\n    {\"name\": \"artifact-hashe" +
		"s\", \"path\": \"reports/surface-prod/final/artifact-hashes.js" +
		"on\", \"schema\": \"tetra.release-artifact-hashes.v1alpha1\", " +
		"\"git_head\": \"0123456789abcdef0123456789abcdef01234567\", \"" +
		"same_commit\": true, \"required\": true, \"artifact_hash_manif" +
		"est\": \"reports/surface-prod/final/artifact-hashes.json\"}\n " +
		" ],\n  \"target_host_evidence\": [\n    {\"target\": \"headles" +
		"s\", \"tier\": \"release-evidence\", \"evidence\": \"headless " +
		"deterministic\", \"production\": false, \"unsupported_nonclaim" +
		"\": false},\n    {\"target\": \"linux-x64\", \"tier\": \"prod" +
		"\", \"evidence\": \"linux-x64 real-window\", \"production\": t" +
		"rue, \"unsupported_nonclaim\": false},\n    {\"target\": \"was" +
		"m32-web\", \"tier\": \"prod\", \"evidence\": \"wasm32-web brow" +
		"ser-canvas\", \"production\": true, \"unsupported_nonclaim\": " +
		"false},\n    {\"target\": \"windows-x64\", \"tier\": \"beta\"," +
		" \"evidence\": \"unsupported target-host boundary\", \"product" +
		"ion\": false, \"unsupported_nonclaim\": true},\n    {\"target" +
		"\": \"macos-x64\", \"tier\": \"beta\", \"evidence\": \"unsuppo" +
		"rted target-host boundary\", \"production\": false, \"unsuppor" +
		"ted_nonclaim\": true},\n    {\"target\": \"wasm32-wasi\", \"ti" +
		"er\": \"unsupported\", \"evidence\": \"unsupported UI target\"" +
		", \"production\": false, \"unsupported_nonclaim\": true}\n  ]," +
		"\n  \"claim_governance\": {\n    \"public_claim_source\": \"do" +
		"cs/release/surface_prod_release_audit.md\",\n    \"prod_claim_" +
		"validator\": \"tools/cmd/validate-surface-prod-claim\",\n    " +
		"\"final_audit_validator\": \"tools/cmd/validate-surface-prod-a" +
		"udit\",\n    \"fake_claim_rejections\": [\"fake electron/react" +
		"/css replacement rejected\", \"fake cross-platform support rej" +
		"ected\", \"fake gpu production claim rejected\", \"fake full a" +
		"ccessibility parity rejected\", \"missing target-host evidence" +
		" rejected\"],\n    \"unsupported_target_nonclaims\": [\"window" +
		"s-x64\", \"macos-x64\", \"wasm32-wasi\", \"GPU production\", " +
		"\"full accessibility parity\", \"broad Electron replacement\"]" +
		"\n  }\n}\n") + "```" + `
`
}

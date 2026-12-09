package command

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestValidateRAMContractReleaseRejectsMissingReport(t *testing.T) {
	dir := t.TempDir()
	err := validateRAMContractRelease(dir, "")
	if err == nil || !strings.Contains(err.Error(), "ram-contract-report.json") {
		t.Fatalf("validateRAMContractRelease error = %v, want missing report", err)
	}
}

func TestValidateReleaseHashManifestRejectsMissingRAMArtifact(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artifact-hashes.json")
	raw := `{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":[]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateReleaseHashManifest(path)
	if err == nil || !strings.Contains(err.Error(), "missing hash entry") {
		t.Fatalf(
			"validateReleaseHashManifest error = %v, want missing artifact rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsForbiddenManifestClaim(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"Memory 100%"})
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "forbidden broad claim") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want forbidden broad claim rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsManifestCommandWithoutProducerOrValidatorPath(
	t *testing.T,
) {
	for _, command := range []string{
		"echo report ready",
		"echo go run ./tools/cmd/repo validate-ram-contract-report --report ram-contract-report.json",
		"true || go run ./tools/cmd/repo validate-ram-contract-report --report ram-contract-report.json",
	} {
		t.Run(command, func(t *testing.T) {
			dir := t.TempDir()
			writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
			replaceReleaseManifestCommands(t, dir, command)
			err := validateRAMContractRelease(
				dir,
				"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
			)
			if err == nil ||
				!strings.Contains(
					err.Error(),
					"machine-checkable producer or validator command",
				) {
				t.Fatalf(
					"validateRAMContractRelease error = %v, want weak manifest command rejection",
					err,
				)
			}
		})
	}
}

func replaceReleaseManifestCommands(t *testing.T, dir string, command string) {
	t.Helper()
	path := filepath.Join(dir, "ram-contract-release-manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	oldCommands := releaseManifestCommandsBlock(
		releaseManifestCommand(
			"validate-ram-contract-report",
			"go run ./tools/cmd/repo validate-ram-contract-report --report ram-contract-report.json",
		),
		releaseManifestCommand(
			"validate-ram-contract-fuzz-oracle",
			"go run ./tools/cmd/repo validate-ram-contract-fuzz-oracle "+
				"--report fuzz/ram-contract-fuzz-oracle.json",
		),
	)
	newCommands := releaseManifestCommandsBlock(
		releaseManifestCommand("claim-only", command),
	)
	text := strings.Replace(string(raw), oldCommands, newCommands, 1)
	if text == string(raw) {
		t.Fatalf("test fixture manifest command block was not replaced")
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
}

func TestValidateRAMContractReleaseRejectsMissingFuzzOracle(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	if err := os.Remove(filepath.Join(dir, "fuzz", "ram-contract-fuzz-oracle.json")); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil ||
		!strings.Contains(err.Error(), "fuzz/ram-contract-fuzz-oracle.json") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want missing fuzz oracle rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsMissingRequiredRAMArtifacts(t *testing.T) {
	for _, rel := range []string{
		"memory-grade-report.json",
		"proof-store-summary.json",
		"validation-pipeline-coverage.json",
		"heap-blockers.json",
		"copy-blockers.json",
	} {
		t.Run(rel, func(t *testing.T) {
			dir := t.TempDir()
			writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
				t.Fatal(err)
			}
			err := validateRAMContractRelease(
				dir,
				"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
			)
			if err == nil || !strings.Contains(err.Error(), rel) {
				t.Fatalf(
					"validateRAMContractRelease error = %v, want missing %s rejection",
					err,
					rel,
				)
			}
		})
	}
}

func TestValidateRAMContractReleaseRejectsMissingReleaseManifest(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	if err := os.Remove(filepath.Join(dir, "ram-contract-release-manifest.json")); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil ||
		!strings.Contains(err.Error(), "ram-contract-release-manifest.json") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want missing release manifest rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsManifestUnknownField(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "ram-contract-release-manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(
		strings.Replace(
			string(raw),
			`"status":"pass",`,
			`"status":"pass","unexpected":true,`,
			1,
		),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want release manifest unknown-field rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsManifestDuplicateArtifact(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "ram-contract-release-manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	artifact := releaseManifestArtifact(
		"heap-blockers.json",
		"heap_blockers",
		"tetra.ram-blockers.v1",
	)
	raw = []byte(strings.Replace(string(raw), artifact, artifact+`,`+artifact, 1))
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "duplicate artifact") ||
		!strings.Contains(err.Error(), "heap-blockers.json") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want duplicate manifest artifact rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsManifestUnsafeArtifactPath(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "ram-contract-release-manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(
		strings.Replace(
			string(raw),
			`"path":"heap-blockers.json"`,
			`"path":"../heap-blockers.json"`,
			1,
		),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "unsafe artifact path") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want unsafe manifest artifact path rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsManifestArtifactSchemaDrift(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "ram-contract-release-manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(
		strings.Replace(
			string(raw),
			releaseManifestArtifact(
				"heap-blockers.json",
				"heap_blockers",
				"tetra.ram-blockers.v1",
			),
			releaseManifestArtifact(
				"heap-blockers.json",
				"heap_blockers",
				"tetra.ram-blockers.v0",
			),
			1,
		),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "heap-blockers.json") ||
		!strings.Contains(err.Error(), "schema") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want manifest artifact schema drift rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsArtifactHashDrift(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	if err := os.WriteFile(
		filepath.Join(dir, "ram-contract-report.json"),
		[]byte(validReleaseRAMContractReport("e2c19b8ee276158f8eb2c54cf61e11bd84952893")+"\n "),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want hash mismatch rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsUnlistedArtifact(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	if err := os.WriteFile(filepath.Join(dir, "extra.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "unlisted artifact extra.json") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want unlisted artifact rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsGitHeadMismatchAcrossArtifacts(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "proof-store-summary.json")
	raw := strings.Replace(
		validReleaseProofStoreSummary("e2c19b8ee276158f8eb2c54cf61e11bd84952893"),
		"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "proof-store-summary.json") ||
		!strings.Contains(err.Error(), "git_head") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want proof-store git_head mismatch rejection",
			err,
		)
	}
}

func TestReleaseHashingSchemaSniffIsBounded(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, "large-report.json")
	largePrefix := strings.Repeat("x", maxReleaseJSONSchemaSniffBytes+1024)
	raw := `{"padding":"` + largePrefix + `","schema":"too-late"}`
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact, err := hashReleaseArtifact(root, "large-report.json")
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Schema != "" {
		t.Fatalf(
			"artifact schema = %q, want empty schema when field is beyond bounded sniff window",
			artifact.Schema,
		)
	}
}

func TestReleaseHashingKeepsEarlySchemaForLargeJSON(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, "schema-first-large.json")
	largePayload := strings.Repeat("x", maxReleaseJSONSchemaSniffBytes+1024)
	raw := `{"schema":"schema-first","payload":"` + largePayload + `"}`
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact, err := hashReleaseArtifact(root, "schema-first-large.json")
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Schema != "schema-first" {
		t.Fatalf(
			"artifact schema = %q, want early schema from bounded prefix",
			artifact.Schema,
		)
	}
	if artifact.Size != int64(len(raw)) {
		t.Fatalf("artifact size = %d, want %d", artifact.Size, len(raw))
	}
	sum := sha256.Sum256([]byte(raw))
	if artifact.SHA256 != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Fatalf(
			"artifact sha256 = %q, want streaming hash of whole artifact",
			artifact.SHA256,
		)
	}
}

func TestReleaseHashingDoesNotFallbackWhenSchemaMayBeLater(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, "schema-version-first-large.json")
	largePayload := strings.Repeat("x", maxReleaseJSONSchemaSniffBytes+1024)
	raw := `{"schema_version":"version-first","payload":"` + largePayload
	raw += `","schema":"schema-too-late"}`
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact, err := hashReleaseArtifact(root, "schema-version-first-large.json")
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Schema != "" {
		t.Fatalf(
			("artifact schema = %q, want empty schema_version fallback when " +
				"schema may be beyond bounded sniff window"),
			artifact.Schema,
		)
	}
}

func TestReleaseHashingPreservesSchemaPrecedence(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, "dual-schema.json")
	raw := `{"schema_version":"version-first","schema":"schema-wins"}`
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact, err := hashReleaseArtifact(root, "dual-schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Schema != "schema-wins" {
		t.Fatalf(
			"artifact schema = %q, want schema field to take precedence over schema_version",
			artifact.Schema,
		)
	}
}

func TestReleaseHashingFallsBackFromNullSchema(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, "null-schema.json")
	raw := `{"schema":null,"schema_version":"version-fallback"}`
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact, err := hashReleaseArtifact(root, "null-schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Schema != "version-fallback" {
		t.Fatalf(
			"artifact schema = %q, want schema_version fallback when schema is null",
			artifact.Schema,
		)
	}
}

func TestReleaseHashingRejectsNonStringSchemaFallback(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, "object-schema.json")
	raw := `{"schema_version":"version-fallback","schema":{"bad":true}}`
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact, err := hashReleaseArtifact(root, "object-schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Schema != "" {
		t.Fatalf(
			"artifact schema = %q, want empty schema for non-string schema field",
			artifact.Schema,
		)
	}
}

func TestReleaseHashingRejectsTrailingJunkAfterJSON(t *testing.T) {
	root := t.TempDir()
	reportPath := filepath.Join(root, "trailing-junk.json")
	raw := `{"schema":"looks-valid"}junk`
	if err := os.WriteFile(reportPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact, err := hashReleaseArtifact(root, "trailing-junk.json")
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Schema != "" {
		t.Fatalf(
			"artifact schema = %q, want empty schema for trailing junk after JSON object",
			artifact.Schema,
		)
	}
}

func TestReleaseJSONGitHeadScannerFindsLateGitHead(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "late-git-head.json")
	largePayload := strings.Repeat("x", maxReleaseJSONSchemaSniffBytes+1024)
	raw := `{"padding":"` + largePayload + `","git_head":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok, err := readReleaseJSONGitHead(path)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("readReleaseJSONGitHead = %q, %v; want late git_head", got, ok)
	}
}

func TestValidateJSONArtifactGitHeadsRejectsLateMismatch(t *testing.T) {
	root := t.TempDir()
	largePayload := strings.Repeat("x", maxReleaseJSONSchemaSniffBytes+1024)
	raw := `{"padding":"` + largePayload + `","git_head":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`
	if err := os.WriteFile(filepath.Join(root, "late-git-head.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateJSONArtifactGitHeads(
		root,
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	)
	if err == nil || !strings.Contains(err.Error(), "late-git-head.json") ||
		!strings.Contains(err.Error(), "git_head") {
		t.Fatalf(
			"validateJSONArtifactGitHeads error = %v, want late git_head mismatch",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsRAMReportProofMissingFromProofStore(
	t *testing.T,
) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	if err := os.WriteFile(
		filepath.Join(dir, "ram-contract-report.json"),
		[]byte(validReleaseTrustedRAMContractReport("e2c19b8ee276158f8eb2c54cf61e11bd84952893")),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "proof:ram:main:alloc0") ||
		!strings.Contains(err.Error(), "proof-store-summary.json") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want missing proof-store reference rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsRejectedProofReferencedByRAMRow(
	t *testing.T,
) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	if err := os.WriteFile(
		filepath.Join(dir, "ram-contract-report.json"),
		[]byte(validReleaseTrustedRAMContractReport("e2c19b8ee276158f8eb2c54cf61e11bd84952893")),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	rejectedProofStore := `{
  "schema_version":"tetra.proof-store-summary.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "proofs":[` + releaseProofRow("rejected") + `],
  "summary":{"proof_count":1,"proven":0,"conservative":0,"rejected":1,"unknown":0},
  "non_claims":["no full formal proof claim"]
}
`
	if err := os.WriteFile(
		filepath.Join(dir, "proof-store-summary.json"),
		[]byte(rejectedProofStore),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err := validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "rejected") ||
		!strings.Contains(err.Error(), "proof:ram:main:alloc0") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want rejected proof reference rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsPipelineCoverageWithoutBuildArtifactPath(
	t *testing.T,
) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "validation-pipeline-coverage.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(
		strings.Replace(string(raw), `"artifact_path":"ram-contract-fixture",`, "", 1),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "artifact_path") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want artifact_path rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsHeapBlockerRowNotInRAMReport(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "heap-blockers.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(
		strings.Replace(
			string(raw),
			`"rows":[`,
			`"rows":[`+releaseHeapBlockerRow(
				"site:missing",
				4,
				"fact:ram:site:missing",
			)+`,`,
			1,
		),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "site:missing") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want extra heap blocker row rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsDuplicateHeapBlockerSiteID(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "heap-blockers.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	row := releaseMainHeapBlockerRow()
	raw = []byte(
		strings.Replace(string(raw), `"rows":[`+row+`]`, `"rows":[`+row+`,`+row+`]`, 1),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "duplicate site_id") ||
		!strings.Contains(err.Error(), "site:main:heap") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want duplicate heap blocker site_id rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsRAMHeapRowMissingFromHeapBlockers(
	t *testing.T,
) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "heap-blockers.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(
		strings.Replace(
			string(raw),
			`"rows":[`+releaseMainHeapBlockerRow()+`]`,
			`"rows":[]`,
			1,
		),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "site:main:heap") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want missing heap blocker rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsCopyRowMissingFromCopyBlockers(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "ram-contract-report.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	text = strings.Replace(
		text,
		`"intent":"heap_fallback"`,
		`"intent":"copy_heap_unbounded"`,
		1,
	)
	text = strings.Replace(
		text,
		`"blockers":["unknown_size"],`,
		`"blockers":["unknown_size"],"copy_reason":"mutable_alias_boundary",`,
		1,
	)
	text = strings.Replace(text, `"copy_rows":0`, `"copy_rows":1`, 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "copy") ||
		!strings.Contains(err.Error(), "site:main:heap") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want missing copy blocker rejection",
			err,
		)
	}
}

func TestValidateRAMContractReleaseRejectsMemoryGradeReportMismatch(t *testing.T) {
	dir := t.TempDir()
	writeValidRAMContractReleaseBundle(t, dir, []string{"no Memory 100% claim"})
	path := filepath.Join(dir, "memory-grade-report.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(
		strings.Replace(string(raw), `"budget_bytes":8192`, `"budget_bytes":8193`, 1),
	)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	writeReleaseHashManifest(t, dir)
	err = validateRAMContractRelease(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "memory-grade-report.json") ||
		!strings.Contains(err.Error(), "RAM report") {
		t.Fatalf(
			"validateRAMContractRelease error = %v, want memory grade mismatch rejection",
			err,
		)
	}
}

func writeValidRAMContractReleaseBundle(
	t *testing.T,
	dir string,
	manifestNonClaims []string,
) {
	t.Helper()
	files := map[string]string{
		"ram-contract-report.json": validReleaseRAMContractReport(
			"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
		),
		"memory-grade-report.json": `{
  "schema_version":"tetra.memory-grade-report.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "artifact_grade":"M5",
  "functions":[],
  "summary":` + releaseRAMSummary("M5", 1, 0, 1, 8192) + `,
  "non_claims":["no Memory 100% claim"]
}
`,
		"proof-store-summary.json": validReleaseProofStoreSummary(
			"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
		),
		"validation-pipeline-coverage.json": `{
  "schema_version":"tetra.validation-pipeline-coverage.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "entries":[
    ` + releasePipelineValidatedEntry() + `,
    ` + releasePipelineExemptionEntry(
			"buildObjectFileWithStatsOpt",
			"not exercised by this linux-x64 RAM release fixture; object builds must "+
				"carry their own RAM coverage evidence",
		) + `,
    ` + releasePipelineExemptionEntry(
			"buildLibraryObjectWithStatsOpt",
			"not exercised by this linux-x64 RAM release fixture; library builds must "+
				"carry their own RAM coverage evidence",
		) + `,
    ` + releasePipelineExemptionEntry(
			"InterfaceOnly",
			"interface-only mode does not produce a RAM artifact in this release fixture",
		) + `,
    ` + releasePipelineExemptionEntry(
			"wasm32-wasi-build",
			"wasm32-wasi RAM coverage is target-specific and not claimed by this "+
				"linux-x64 release fixture",
		) + `,
    ` + releasePipelineExemptionEntry(
			"wasm32-web-build",
			"wasm32-web RAM coverage is target-specific and not claimed by this "+
				"linux-x64 release fixture",
		) + `,
    ` + releasePipelineExemptionEntry(
			"explain-report-path",
			"explain report path is not artifact-producing in this release fixture",
		) + `
  ],
  "non_claims":["pipeline coverage is not proof completeness"]
}
`,
		"heap-blockers.json": `{
  "schema_version":"tetra.ram-blockers.v1",
  "kind":"heap",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[` + releaseMainHeapBlockerRow() + `],
  "non_claims":["no Memory 100% claim"]
}
`,
		"copy-blockers.json": `{
  "schema_version":"tetra.ram-blockers.v1",
  "kind":"copy",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[],
  "non_claims":["no Memory 100% claim"]
}
`,
		filepath.Join("fuzz", "ram-contract-fuzz-oracle.json"): validReleaseFuzzOracle(
			"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
		),
	}
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatalf("mkdir for %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	writeReleaseManifest(t, dir, manifestNonClaims)
	writeReleaseHashManifest(t, dir)
}

func validReleaseRAMContractReport(gitHead string) string {
	return `{
  "schema_version":"tetra.ram-contract-report.v1",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[{
    "site_id":"site:main:heap",
    "value_id":"heap",
    "function":"main",
    "intent":"heap_fallback",
    "requested_bytes":8192,
    "bounded":false,
    "owner":"function:main",
    "lifetime":"function:main",
    "escape_status":"unknown",
    "placement":"heap_unbounded",
    "proof_ids":[],
    "blockers":["unknown_size"],
    "contract_grade":"M5",
    "validation_status":"conservative"
  }],
  "proofs":[],
  "summary":` + releaseRAMSummary("M5", 1, 0, 1, 8192) + `,
  "non_claims":["no Memory 100% claim","no full formal proof claim"]
}
`
}

func validReleaseProofStoreSummary(gitHead string) string {
	return `{
  "schema_version":"tetra.proof-store-summary.v1",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "proofs":[],
  "summary":` + releaseProofSummary(0, 0, 0, 0, 0) + `,
  "non_claims":["no full formal proof claim"]
}
`
}

func validReleaseTrustedRAMContractReport(gitHead string) string {
	return `{
  "schema_version":"tetra.ram-contract-report.v1",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[{
    "site_id":"site:main:alloc0",
    "value_id":"alloc0",
    "function":"main",
    "intent":"allocation",
    "requested_bytes":16,
    "bounded":true,
    "owner":"function:main",
    "lifetime":"function:main",
    "escape_status":"no_escape",
    "placement":"stack",
    "proof_ids":["proof:ram:main:alloc0"],
    "blockers":[],
    "contract_grade":"M1",
    "validation_status":"validated"
  }],
  "proofs":[` + releaseProofRow("proven") + `],
  "summary":` + releaseRAMSummary("M1", 0, 0, 0, 16) + `,
  "non_claims":["no Memory 100% claim","no full formal proof claim"]
}
`
}

func validReleaseFuzzOracle(gitHead string) string {
	return `{
  "schema_version":"tetra.ram-contract-fuzz-oracle.v1",
  "git_head":"` + gitHead + `",
  "generated_at":"2026-06-10T00:00:00Z",
  "observations":[
    ` + releaseFuzzObservation(
		"mutated_proof_id",
		"validate-ram-contract-report",
		"go run ./tools/cmd/repo validate-ram-contract-report "+
			"--report mutations/mutated_proof_id/ram-contract-report.json",
		"mutations/mutated_proof_id/ram-contract-report.json",
	) + `,
    ` + releaseFuzzObservation(
		"widened_grade",
		"validate-memory-grade-report",
		"go run ./tools/cmd/repo validate-memory-grade-report "+
			"--report mutations/widened_grade/memory-grade-report.json",
		"mutations/widened_grade/memory-grade-report.json",
	) + `,
    ` + releaseFuzzObservation(
		"missing_blocker",
		"validate-heap-blockers",
		"go run ./tools/cmd/repo validate-heap-blockers "+
			"--report mutations/missing_blocker/heap-blockers.json",
		"mutations/missing_blocker/heap-blockers.json",
	) + `,
    ` + releaseFuzzObservation(
		"budget_drift",
		"validate-ram-contract-report",
		"go run ./tools/cmd/repo validate-ram-contract-report "+
			"--report mutations/budget_drift/ram-contract-report.json",
		"mutations/budget_drift/ram-contract-report.json",
	) + `,
    ` + releaseFuzzObservation(
		"artifact_hash_drift",
		"validate-artifact-hashes",
		"go run ./tools/cmd/repo validate-artifact-hashes "+
			"--manifest mutations/artifact_hash_drift/artifact-hashes.json",
		"mutations/artifact_hash_drift/ram-contract-fuzz-summary.md",
	) + `,
    ` + releaseFuzzObservation(
		"forbidden_nonclaim_text",
		"validate-ram-contract-fuzz-oracle",
		"go run ./tools/cmd/repo validate-ram-contract-fuzz-oracle "+
			"--report mutations/forbidden_nonclaim_text/ram-contract-fuzz-oracle.json",
		"mutations/forbidden_nonclaim_text/ram-contract-fuzz-oracle.json",
	) + `
  ],
  "summary":{"mutations":6,"rejected":6},
  "non_claims":["not a full formal proof"]
}
`
}

func writeReleaseManifest(t *testing.T, dir string, manifestNonClaims []string) {
	t.Helper()
	commands := releaseManifestCommandsBlock(
		releaseManifestCommand(
			"validate-ram-contract-report",
			"go run ./tools/cmd/repo validate-ram-contract-report --report ram-contract-report.json",
		),
		releaseManifestCommand(
			"validate-ram-contract-fuzz-oracle",
			"go run ./tools/cmd/repo validate-ram-contract-fuzz-oracle "+
				"--report fuzz/ram-contract-fuzz-oracle.json",
		),
	)
	artifacts := strings.Join([]string{
		releaseManifestArtifact(
			"ram-contract-report.json",
			"ram_contract_report",
			"tetra.ram-contract-report.v1",
		),
		releaseManifestArtifact(
			"memory-grade-report.json",
			"memory_grade_report",
			"tetra.memory-grade-report.v1",
		),
		releaseManifestArtifact(
			"proof-store-summary.json",
			"proof_store_summary",
			"tetra.proof-store-summary.v1",
		),
		releaseManifestArtifact(
			"validation-pipeline-coverage.json",
			"validation_pipeline_coverage",
			"tetra.validation-pipeline-coverage.v1",
		),
		releaseManifestArtifact(
			"heap-blockers.json",
			"heap_blockers",
			"tetra.ram-blockers.v1",
		),
		releaseManifestArtifact(
			"copy-blockers.json",
			"copy_blockers",
			"tetra.ram-blockers.v1",
		),
		releaseManifestArtifact(
			"fuzz/ram-contract-fuzz-oracle.json",
			"ram_contract_fuzz_oracle",
			"tetra.ram-contract-fuzz-oracle.v1",
		),
		releaseManifestArtifact(
			"artifact-hashes.json",
			"artifact_hash_manifest",
			"tetra.release-artifact-hashes.v1alpha1",
		),
	}, ",\n    ")
	manifest := `{
  "schema":"tetra.ram-contract.release-manifest.v1",
  "status":"pass",
  "target":"linux-x64",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "hash_manifest":"artifact-hashes.json",
  ` + commands + `,
  "artifacts":[
    ` + artifacts + `
  ],
  "non_claims":[`
	for i, claim := range manifestNonClaims {
		if i > 0 {
			manifest += ","
		}
		manifest += `"` + claim + `"`
	}
	manifest += `]
}
`
	if err := os.WriteFile(
		filepath.Join(dir, "ram-contract-release-manifest.json"),
		[]byte(manifest),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
}

const ramBlockerSuggestedFix = "add no-escape, lifetime, or bounded allocation proof " +
	"before changing this heap fallback"

func releaseManifestCommandsBlock(commands ...string) string {
	return strings.Join([]string{
		`"commands":[`,
		"\n    ",
		strings.Join(commands, ",\n    "),
		"\n  ]",
	}, "")
}

func releaseManifestCommand(name string, command string) string {
	return strings.Join([]string{
		`{"name":"`,
		name,
		`","command":"`,
		command,
		`"}`,
	}, "")
}

func releaseManifestArtifact(path string, kind string, schema string) string {
	return strings.Join([]string{
		`{"path":"`,
		path,
		`","kind":"`,
		kind,
		`","schema":"`,
		schema,
		`"}`,
	}, "")
}

func releaseRAMSummary(
	grade string,
	heapRows int,
	copyRows int,
	unboundedRows int,
	budgetBytes int,
) string {
	return strings.Join([]string{
		`{"row_count":1,"artifact_grade":"`,
		grade,
		`","heap_rows":`,
		strconv.Itoa(heapRows),
		`,"copy_rows":`,
		strconv.Itoa(copyRows),
		`,"unbounded_rows":`,
		strconv.Itoa(unboundedRows),
		`,"budget_bytes":`,
		strconv.Itoa(budgetBytes),
		`}`,
	}, "")
}

func releaseProofSummary(
	proofCount int,
	proven int,
	conservative int,
	rejected int,
	unknown int,
) string {
	return strings.Join([]string{
		`{"proof_count":`,
		strconv.Itoa(proofCount),
		`,"proven":`,
		strconv.Itoa(proven),
		`,"conservative":`,
		strconv.Itoa(conservative),
		`,"rejected":`,
		strconv.Itoa(rejected),
		`,"unknown":`,
		strconv.Itoa(unknown),
		`}`,
	}, "")
}

func releaseProofRow(status string) string {
	return strings.Join([]string{
		`{"proof_id":"proof:ram:main:alloc0"`,
		`,"kind":"allocation_placement"`,
		`,"subject":"main/alloc0"`,
		`,"stable_hash":"sha256:test"`,
		`,"status":"`,
		status,
		`"}`,
	}, "")
}

func releaseMainHeapBlockerRow() string {
	return releaseHeapBlockerRow("site:main:heap", 3, "fact:ram:site:main:heap")
}

func releaseHeapBlockerRow(siteID string, line int, evidenceID string) string {
	return strings.Join([]string{
		`{"site_id":"`,
		siteID,
		`","function":"main"`,
		`,"intent":"heap_fallback"`,
		`,"placement":"heap_unbounded"`,
		`,"blockers":["unknown_size"]`,
		`,"contract_grade":"M5"`,
		`,"file":"fixtures/main.tetra"`,
		`,"line":`,
		strconv.Itoa(line),
		`,"symbol":"main"`,
		`,"source_location_status":"available"`,
		`,"severity":"P1"`,
		`,"reason":"unknown_size"`,
		`,"suggested_fix":"`,
		ramBlockerSuggestedFix,
		`","evidence_id":"`,
		evidenceID,
		`","safe_to_optimize":false}`,
	}, "")
}

func releasePipelineValidatedEntry() string {
	return strings.Join([]string{
		`{"entrypoint":"BuildFileWithStatsOpt"`,
		`,"artifact_path":"ram-contract-fixture"`,
		`,"status":"validated_by_pipeline"`,
		`,"validators":["ramcontract.ValidateReport"]}`,
	}, "")
}

func releasePipelineExemptionEntry(entrypoint string, exemption string) string {
	return strings.Join([]string{
		`{"entrypoint":"`,
		entrypoint,
		`","status":"formal_exemption_with_reason"`,
		`,"exemption":"`,
		exemption,
		`"}`,
	}, "")
}

func releaseFuzzObservation(
	mutation string,
	validator string,
	command string,
	mutatedFile string,
) string {
	return strings.Join([]string{
		`{"mutation":"`,
		mutation,
		`","rejected":true`,
		`,"validator":"`,
		validator,
		`","validator_command":"`,
		command,
		`","exit_code":1`,
		`,"output_excerpt":"rejected"`,
		`,"mutated_file":"`,
		mutatedFile,
		`","reason":"rejected"}`,
	}, "")
}

func writeReleaseHashManifest(t *testing.T, dir string) {
	t.Helper()
	paths := []string{
		"copy-blockers.json",
		"fuzz/ram-contract-fuzz-oracle.json",
		"heap-blockers.json",
		"memory-grade-report.json",
		"proof-store-summary.json",
		"ram-contract-release-manifest.json",
		"ram-contract-report.json",
		"validation-pipeline-coverage.json",
	}
	body := strings.Join([]string{
		"{\n",
		"  \"schema\":\"tetra.release-artifact-hashes.v1alpha1\",\n",
		"  \"root\":\".\",\n",
		"  \"artifacts\":[\n",
	}, "")
	for i, rel := range paths {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		sum := sha256.Sum256(raw)
		if i > 0 {
			body += ",\n"
		}
		body += `    {"path":"` + rel + `","sha256":"sha256:` + hex.EncodeToString(
			sum[:],
		) + `","size":` + stringInt(
			len(raw),
		) + `}`
	}
	body += "\n  ]\n}\n"
	if err := os.WriteFile(
		filepath.Join(dir, "artifact-hashes.json"),
		[]byte(body),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
}

func stringInt(n int) string {
	return strconv.Itoa(n)
}

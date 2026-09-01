package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/v1roadmapexec/controller"
)

func TestAuthorityDocumentLimitExceedsCanonicalDefault(t *testing.T) {
	raw := append([]byte(`{"padding":"`), bytes.Repeat([]byte{'a'}, 16*1024*1024)...)
	raw = append(raw, '"', '}')
	if len(raw) <= 16*1024*1024 {
		t.Fatalf("test document bytes = %d, want more than canonical default", len(raw))
	}
	if _, err := canonicalizeTaskDomainAuthorityDocument(raw); err != nil {
		t.Fatalf("canonicalize authority document above default limit: %v", err)
	}
}

func TestValidateProofCasesAcceptsActiveManifestSchema(t *testing.T) {
	raw := []byte(
		`{"schema":"tetra.v1.roadmap.proof-case-manifest.v24","task_case_manifests":[]}`,
	)
	err := validateProofCases(raw, domainContract{taskID: "V1-999"})
	if err == nil || strings.Contains(err.Error(), "registry identity") {
		t.Fatalf("active proof manifest schema error = %v", err)
	}
}

func TestLoadDomainContractAcceptsEveryCanonicalGenericTask(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/contracts/release/v1-roadmap-evidence-contracts.v16.json")
	if err != nil {
		t.Fatal(err)
	}
	var registry domainRegistry
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	specialized := map[string]bool{
		"V1-000A": true,
		"V1-000H": true,
		"V1-000B": true,
		"V1-000":  true,
	}
	count := 0
	for _, row := range registry.Contracts {
		if specialized[row.TaskID] {
			continue
		}
		if _, err := loadDomainContract(raw, row.TaskID); err != nil {
			t.Fatalf("%s: %v", row.TaskID, err)
		}
		count++
	}
	if count != 136 {
		t.Fatalf("canonical generic domain contracts = %d, want 136", count)
	}
}

func TestValidateTaskDomainRecomputesArtifactAndRawBindings(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	rawRoot := t.TempDir()
	contractPath, proofCasesPath, _ := writeDomainFixture(t, repo, rawRoot)
	out := filepath.Join(t.TempDir(), "domain-verdict.json")
	verdict, err := ValidateTaskDomain(context.Background(), Options{
		RepoRoot: repo, TaskID: "V1-999", ContractPath: contractPath,
		ProofCasesPath: proofCasesPath, RawRoot: rawRoot, Out: out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Schema != domainVerdictSchema || verdict.TaskID != "V1-999" || verdict.Verdict != "PASS" ||
		verdict.ValidatedArtifactCount != 2 {
		t.Fatalf("verdict = %+v", verdict)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(repo, "out", "result.txt"), []byte("tampered\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = ValidateTaskDomain(context.Background(), Options{
		RepoRoot: repo, TaskID: "V1-999", ContractPath: contractPath,
		ProofCasesPath: proofCasesPath, RawRoot: rawRoot,
		Out: filepath.Join(t.TempDir(), "tampered-verdict.json"),
	})
	if err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("tampered artifact error = %v", err)
	}
}

func TestValidateTaskDomainRejectsRepositoryOwnedVerdictOutput(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	rawRoot := t.TempDir()
	contractPath, proofCasesPath, _ := writeDomainFixture(t, repo, rawRoot)
	_, err := ValidateTaskDomain(context.Background(), Options{
		RepoRoot: repo, TaskID: "V1-999", ContractPath: contractPath,
		ProofCasesPath: proofCasesPath, RawRoot: rawRoot,
		Out: filepath.Join(repo, "scheduler-domain.json"),
	})
	if err == nil || !strings.Contains(err.Error(), "outside the repository") {
		t.Fatalf("repository-owned domain verdict error = %v", err)
	}
}

func writeDomainFixture(t *testing.T, repo, rawRoot string) (string, string, string) {
	t.Helper()
	outputPath := filepath.Join(repo, "out", "result.txt")
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outputPath, []byte("result\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	contract := map[string]any{
		"schema": "tetra.v1.roadmap.evidence-contracts.v16",
		"contracts": []any{map[string]any{
			"task_id": "V1-999", "evidence_artifact": "reports/task.json",
			"validator_dispatch": map[string]any{
				"artifact_contracts": []any{
					map[string]any{"locator": "out/result.txt", "content_contract_kind": "BYTES"},
					map[string]any{"locator": "reports/task.json", "content_contract_kind": "EVIDENCE_ENVELOPE"},
				},
				"pass_predicate": map[string]any{"required_claim_ids": []any{"TASK.V1-999.OUTPUT", "TASK.V1-999.DONE"}, "proof_contract_sha256": strings.Repeat("b", 64), "producer_verdict_visible": false},
			},
			"proof_contract_ref": map[string]any{
				"task_semantic_sha256": strings.Repeat("a", 64), "proof_contract_sha256": strings.Repeat("b", 64),
				"expanded_case_count": 1, "expanded_case_manifest_sha256": strings.Repeat("c", 64),
			},
		}},
	}
	contractRaw, err := json.Marshal(contract)
	if err != nil {
		t.Fatal(err)
	}
	contractPath := filepath.Join(repo, "contract.json")
	if err := os.WriteFile(contractPath, contractRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	proofCasesRaw := []byte(`{"schema":"tetra.v1.roadmap.proof-cases.v17","task_case_manifests":[{"task_id":"V1-999","task_semantic_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","expanded_case_count":1,"expanded_case_manifest_sha256":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","cases":[{"case_id":"V1-999.D001"}]}]}`)
	proofCasesPath := filepath.Join(repo, "proof-cases.json")
	if err := os.WriteFile(proofCasesPath, proofCasesRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	rawDigest, _, err := controller.DigestOutputPath(rawRoot, "directory")
	if err != nil {
		t.Fatal(err)
	}
	outputDigest, outputBytes, err := controller.DigestOutputPath(outputPath, "file")
	if err != nil {
		t.Fatal(err)
	}
	zero := strings.Repeat("0", 64)
	binding := []envelope.DigestBinding{{ID: "binding", SHA256: zero}}
	contractSHA := sha256.Sum256(contractRaw)
	document := envelope.Document{
		Schema: envelope.SchemaID, TaskID: "V1-999", RunID: "v1-999-run",
		SourceCommit: strings.Repeat("d", 40), SourceTreeSHA256: zero, SourceWorktreeClean: true,
		ScopedInputRootSHA256: zero, ProducerIdentity: "V1-999/producer", Argv: []string{"capture-task-evidence"},
		EnvironmentBindings: []envelope.DigestBinding{{ID: "raw-evidence-root", SHA256: rawDigest}},
		DecisionBindings:    []envelope.DigestBinding{{ID: "task-semantic-sha256", SHA256: strings.Repeat("a", 64)}},
		ABIBindings:         []envelope.DigestBinding{{ID: "proof-contract-sha256", SHA256: strings.Repeat("b", 64)}},
		SchemaBindings:      []envelope.DigestBinding{{ID: "evidence-contract-registry", SHA256: hex.EncodeToString(contractSHA[:])}},
		ToolchainBindings:   binding, ProfileBindings: binding,
		Outputs:              []envelope.OutputDigest{{Locator: "out/result.txt", Kind: "FILE", BytesU64: strconv.FormatUint(outputBytes, 10), SHA256: outputDigest}},
		ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: rawDigest,
		Verdict: "REJECTED_FAIL_CLOSED", Nonclaims: []string{"PRODUCER_VERDICT_IGNORED"}, EnvelopeRootSHA256: zero,
	}
	evidenceRaw, err := envelope.SealRoot(document)
	if err != nil {
		t.Fatal(err)
	}
	evidencePath := filepath.Join(repo, "reports", "task.json")
	if err := os.MkdirAll(filepath.Dir(evidencePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evidencePath, evidenceRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	return contractPath, proofCasesPath, evidencePath
}

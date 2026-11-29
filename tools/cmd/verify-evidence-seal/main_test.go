package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/controller"
)

func TestLoadSealContractAcceptsEveryCanonicalGenericVerifier(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/contracts/release/v1-roadmap-evidence-contracts.v105.json")
	if err != nil {
		t.Fatal(err)
	}
	var registry sealContractRegistry
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeSealContractRegistry(raw)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, row := range registry.Contracts {
		if row.SealVerifier.SourcePackage != "tools/cmd/verify-evidence-seal" {
			continue
		}
		if _, err := decoded.contract(row.TaskID); err != nil {
			t.Fatalf("%s: %v", row.TaskID, err)
		}
		count++
	}
	if count != 136 {
		t.Fatalf("canonical generic seal contracts = %d, want 136", count)
	}
}

func TestLoadSealContractRegistryInputs(t *testing.T) {
	contractPath, _, _ := writeSealFixture(t, t.TempDir())
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	const taskID = "V1-999"
	want, err := loadSealContract(raw, taskID)
	if err != nil || want.taskID != taskID || want.evidenceArtifact != "reports/task.json" {
		t.Fatalf("load valid contract: %+v, %v", want, err)
	}

	var wire struct {
		Schema    string            `json:"schema"`
		Contracts []json.RawMessage `json:"contracts"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	withRows := func(rows ...json.RawMessage) []byte {
		t.Helper()
		encoded, err := json.Marshal(map[string]any{
			"schema": wire.Schema, "contracts": rows, "future_field": true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	goodRow := wire.Contracts[0]
	for _, test := range []struct {
		name, taskID string
		raw          []byte
		wantError    string
	}{
		{"malformed JSON", taskID, []byte("{"), "evidence contract registry identity is invalid"},
		{"duplicate JSON field", taskID, []byte(
			"{\"schema\":\"tetra.v1.roadmap.evidence-contracts.v16\",\"future\":0,\"future\":1}"),
			"evidence contract registry identity is invalid"},
		{"unknown task", "V1-000", raw, "task evidence contract is absent or duplicated"},
		{"duplicate task before row validation", taskID,
			withRows(json.RawMessage("{\"task_id\":\"V1-999\"}"), goodRow),
			"task evidence contract is absent or duplicated"},
		{"invalid matching row", taskID, withRows(json.RawMessage("{\"task_id\":\"V1-999\"}")),
			"seal verifier contract is invalid"},
		{"unrelated row and extension", taskID,
			withRows(json.RawMessage("{\"task_id\":\"V1-000\"}"), goodRow), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := loadSealContract(test.raw, test.taskID)
			if test.wantError != "" {
				if err == nil || err.Error() != test.wantError {
					t.Fatalf("load error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("load contract = %+v, %v; want %+v", got, err, want)
			}
		})
	}

	decoded, err := decodeSealContractRegistry(raw)
	if err != nil {
		t.Fatal(err)
	}
	first, err := decoded.contract(taskID)
	if err != nil || !reflect.DeepEqual(first, want) {
		t.Fatalf("first result = %+v, %v; want %+v", first, err, want)
	}
	first.requiredClaimIDs[0] = "changed claim"
	first.artifacts[0].locator = "changed artifact"
	second, err := decoded.contract(taskID)
	if err != nil || !reflect.DeepEqual(second, want) {
		t.Fatalf("result after mutation = %+v, %v; want %+v", second, err, want)
	}
}

func TestVerifyRehashesEvidenceDomainVerdictAndArtifacts(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	contractPath, evidencePath, domainPath := writeSealFixture(t, repo)
	verdict, err := Verify(Options{
		RepoRoot: repo, TaskID: "V1-999", ContractPath: contractPath,
		EvidencePath: evidencePath, DomainVerdictPath: domainPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Schema != sealVerdictSchema || verdict.TaskID != "V1-999" || verdict.Verdict != "PASS" ||
		!verdict.ProducerVerdictIgnored {
		t.Fatalf("verdict = %+v", verdict)
	}

	if err := os.WriteFile(filepath.Join(repo, "out", "result.txt"), []byte("tampered\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(Options{
		RepoRoot: repo, TaskID: "V1-999", ContractPath: contractPath,
		EvidencePath: evidencePath, DomainVerdictPath: domainPath,
	}); err == nil || !strings.Contains(err.Error(), "artifact") {
		t.Fatalf("tampered artifact error = %v", err)
	}
}

func TestVerifyRejectsRepositoryOwnedDomainVerdict(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	contractPath, evidencePath, domainPath := writeSealFixture(t, repo)
	repositoryDomainPath := filepath.Join(repo, "scheduler-domain.json")
	raw, err := os.ReadFile(domainPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repositoryDomainPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(Options{
		RepoRoot: repo, TaskID: "V1-999", ContractPath: contractPath,
		EvidencePath: evidencePath, DomainVerdictPath: repositoryDomainPath,
	}); err == nil || !strings.Contains(err.Error(), "outside the repository") {
		t.Fatalf("repository-owned domain verdict error = %v", err)
	}
}

func writeSealFixture(t *testing.T, repo string) (string, string, string) {
	t.Helper()
	outputPath := filepath.Join(repo, "out", "result.txt")
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outputPath, []byte("result\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	requiredClaims := []string{"TASK.V1-999.OUTPUT", "TASK.V1-999.DONE"}
	contract := map[string]any{
		"schema": "tetra.v1.roadmap.evidence-contracts.v16",
		"contracts": []any{map[string]any{
			"task_id": "V1-999", "evidence_artifact": "reports/task.json",
			"envelope_schema": envelope.SchemaID,
			"seal_verifier": map[string]any{
				"source_package": "tools/cmd/verify-evidence-seal", "binary_name": "verify-evidence-seal",
				"command_id": "V1-999.seal_verifier.0", "process_identity": "V1-999/seal-verifier",
				"candidate_execution": false, "writes": "append-only-seal-verdict",
			},
			"validator_dispatch": map[string]any{
				"artifact_contracts": []any{
					map[string]any{"locator": "out/result.txt", "content_contract_kind": "BYTES"},
					map[string]any{"locator": "reports/task.json", "content_contract_kind": "EVIDENCE_ENVELOPE"},
				},
				"pass_predicate": map[string]any{
					"required_claim_ids": requiredClaims, "proof_contract_sha256": strings.Repeat("b", 64),
					"producer_verdict_visible": false,
				},
			},
			"proof_contract_ref": map[string]any{
				"task_semantic_sha256": strings.Repeat("a", 64), "proof_contract_sha256": strings.Repeat("b", 64),
			},
		}},
	}
	contractRaw, err := canonicalJSONTest(contract)
	if err != nil {
		t.Fatal(err)
	}
	contractPath := filepath.Join(repo, "contract.json")
	if err := os.WriteFile(contractPath, contractRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	outputDigest, outputBytes, err := controller.DigestOutputPath(outputPath, "file")
	if err != nil {
		t.Fatal(err)
	}
	zero := strings.Repeat("0", 64)
	binding := []envelope.DigestBinding{{ID: "binding", SHA256: zero}}
	contractSHA := sha256HexTest(contractRaw)
	document := envelope.Document{
		Schema: envelope.SchemaID, TaskID: "V1-999", RunID: "v1-999-run",
		SourceCommit: strings.Repeat("d", 40), SourceTreeSHA256: zero, SourceWorktreeClean: true,
		ScopedInputRootSHA256: zero, ProducerIdentity: "V1-999/producer", Argv: []string{"capture-task-evidence"},
		EnvironmentBindings: binding,
		DecisionBindings:    []envelope.DigestBinding{{ID: "task-semantic-sha256", SHA256: strings.Repeat("a", 64)}},
		ABIBindings:         []envelope.DigestBinding{{ID: "proof-contract-sha256", SHA256: strings.Repeat("b", 64)}},
		SchemaBindings:      []envelope.DigestBinding{{ID: "evidence-contract-registry", SHA256: contractSHA}},
		ToolchainBindings:   binding, ProfileBindings: binding,
		Outputs: []envelope.OutputDigest{{
			Locator: "out/result.txt", Kind: "FILE", BytesU64: strconv.FormatUint(outputBytes, 10), SHA256: outputDigest,
		}},
		ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: zero,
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
	domain := domainVerdictWire{
		Schema: domainVerdictSchema, TaskID: "V1-999", ContractSHA256: contractSHA,
		ProofCasesSHA256: zero, RawEvidenceRootSHA256: zero,
		EvidenceEnvelopeRootSHA256: mustEnvelopeRoot(t, evidenceRaw),
		ValidatedArtifactCount:     2,
		ArtifactObservations: []artifactObservationWire{
			{Locator: "out/result.txt", Kind: "BYTES", SHA256: outputDigest},
			{Locator: "reports/task.json", Kind: "EVIDENCE_ENVELOPE", SHA256: sha256HexTest(evidenceRaw)},
		},
		RequiredClaimIDs: requiredClaims, ProducerVerdictIgnored: true,
		Verdict: "PASS", VerdictRootSHA256: zero,
	}
	domain.VerdictRootSHA256 = domainRootTest(t, domain)
	domainRaw, err := canonicalJSONTest(domain)
	if err != nil {
		t.Fatal(err)
	}
	domainPath := filepath.Join(t.TempDir(), "domain.json")
	if err := os.WriteFile(domainPath, domainRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	return contractPath, evidencePath, domainPath
}

func mustEnvelopeRoot(t *testing.T, raw []byte) string {
	t.Helper()
	document, err := envelope.Validate(raw)
	if err != nil {
		t.Fatal(err)
	}
	return document.EnvelopeRootSHA256
}

func domainRootTest(t *testing.T, verdict domainVerdictWire) string {
	t.Helper()
	verdict.VerdictRootSHA256 = strings.Repeat("0", 64)
	raw, err := canonicalJSONTest(verdict)
	if err != nil {
		t.Fatal(err)
	}
	return sha256HexTest(append([]byte("tetra-domain-verdict-receipt-v1\x00"), raw...))
}

func canonicalJSONTest(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(raw)
}

func sha256HexTest(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

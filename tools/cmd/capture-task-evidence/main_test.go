package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/validationreceipt"
)

func TestLoadContractAcceptsEveryCanonicalGenericProducer(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/contracts/release/v1-roadmap-evidence-contracts.v105.json")
	if err != nil {
		t.Fatal(err)
	}
	registry, err := decodeEvidenceContractRegistry(raw)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, row := range registry.Contracts {
		if row.Producer.SourcePackage != "tools/cmd/capture-task-evidence" {
			continue
		}
		if _, err := registry.bind(row.TaskID); err != nil {
			t.Fatalf("%s: %v", row.TaskID, err)
		}
		count++
	}
	if count != 136 {
		t.Fatalf("canonical generic producer contracts = %d, want 136", count)
	}
}

func TestEvidenceContractRegistryPreservesBindingAndOwnership(t *testing.T) {
	repo := t.TempDir()
	writeSecondaryJSONCaptureFixture(t, repo, "reports/fixture-private.json", "V1-999.producer.0")
	source, err := os.ReadFile(filepath.Join(repo, "contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := decodeEvidenceContractRegistry(source)
	if err != nil {
		t.Fatal(err)
	}
	invalid := fixture.Contracts[0]
	invalid.TaskID = "V1-998" // The producer command no longer matches.
	duplicate := invalid
	duplicate.TaskID = "V1-996"
	fixture.Contracts = append(fixture.Contracts, invalid, duplicate, duplicate)
	raw, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := decodeEvidenceContractRegistry(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ taskID, wantErr string }{
		{"V1-999", ""},
		{"V1-998", "task evidence producer contract is invalid"},
		{"V1-997", "task evidence contract is absent or duplicated"},
		{"V1-996", "task evidence contract is absent or duplicated"},
		{"V1-999", ""},
	} {
		got, err := registry.bind(step.taskID)
		want, loadErr := loadContract(raw, step.taskID)
		if step.wantErr != "" {
			if err == nil || err.Error() != step.wantErr ||
				loadErr == nil || loadErr.Error() != step.wantErr {
				t.Fatalf("%s: bind error %v, load error %v, want %s",
					step.taskID, err, loadErr, step.wantErr)
			}
			continue
		}
		if err != nil || loadErr != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: bind result %+v (%v), load result %+v (%v)",
				step.taskID, got, err, want, loadErr)
		}
		if len(got.artifacts) == 0 || len(got.privateReceipts) == 0 {
			t.Fatal("fixture has no bound artifact or private receipt")
		}
		got.artifacts[0].locator = "changed"
		got.privateReceipts[0].locator = "changed"
	}
	malformed := append([]byte(`{"ignored":1,"ignored":2,`), raw[1:]...)
	if _, err := loadContract(malformed, "V1-997"); err == nil ||
		err.Error() != "evidence contract registry identity is invalid" {
		t.Fatalf("strict registry error = %v", err)
	}
}

func TestLoadContractClassifiesOnlyCanonicalPrivateRawReceipt(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/contracts/release/v1-roadmap-evidence-contracts.v108.json")
	if err != nil {
		t.Fatal(err)
	}
	privateContract, err := loadContract(raw, "V1-042")
	if err != nil {
		t.Fatal(err)
	}
	if len(privateContract.privateReceipts) != 1 ||
		privateContract.privateReceipts[0].locator !=
			"reports/v1_0/kernel/memrt-teardown-private.json" {
		t.Fatalf("V1-042 private receipts = %+v", privateContract.privateReceipts)
	}
	hashManifestContract, err := loadContract(raw, "V1-086")
	if err != nil {
		t.Fatal(err)
	}
	if len(hashManifestContract.privateReceipts) != 0 {
		t.Fatalf("V1-086 private receipts = %+v", hashManifestContract.privateReceipts)
	}
}

func TestCaptureBindsCleanSourceRawRootAndDeclaredOutputs(t *testing.T) {
	repo := t.TempDir()
	rawRoot := t.TempDir()
	writeCaptureFixture(t, repo)
	if err := os.WriteFile(filepath.Join(rawRoot, "command-result.json"), []byte(`{"exit":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initGitFixture(t, repo)
	out := filepath.Join(repo, "reports", "task.json")

	document, err := Capture(context.Background(), Options{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "V1-999",
		ContractPath: filepath.Join(repo, "contract.json"), RawRoot: rawRoot, Out: out,
		Argv: []string{"capture-task-evidence", "--task", "V1-999"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if document.TaskID != "V1-999" || !document.SourceWorktreeClean || document.Verdict != "PASS" ||
		len(document.Outputs) != 1 || document.Outputs[0].Locator != "out/result.txt" {
		t.Fatalf("document = %+v", document)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := envelope.Validate(raw); err != nil {
		t.Fatalf("persisted envelope: %v", err)
	}
}

func TestCaptureRejectsArtifactRetarget(t *testing.T) {
	repo := t.TempDir()
	rawRoot := t.TempDir()
	writeCaptureFixture(t, repo)
	initGitFixture(t, repo)
	_, err := Capture(context.Background(), Options{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "V1-999",
		ContractPath: filepath.Join(repo, "contract.json"), RawRoot: rawRoot,
		Out: filepath.Join(repo, "reports", "retargeted.json"),
	})
	if err == nil || !strings.Contains(err.Error(), "evidence artifact") {
		t.Fatalf("error = %v", err)
	}
}

func TestCaptureCreatesValidationOnlyReceiptBeforeEnvelope(t *testing.T) {
	repo := t.TempDir()
	rawRoot := t.TempDir()
	writeValidationOnlyCaptureFixture(t, repo)
	if err := os.WriteFile(filepath.Join(rawRoot, "command-result.json"), []byte(`{"exit":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initGitFixture(t, repo)
	out := filepath.Join(repo, "reports", "task.json")
	document, err := Capture(context.Background(), Options{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "V1-999",
		ContractPath: filepath.Join(repo, "contract.json"), RawRoot: rawRoot, Out: out,
		Argv: []string{"capture-task-evidence", "--task", "V1-999"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const locator = "reports/v1-999-validation-receipt.json"
	if len(document.Outputs) != 1 || document.Outputs[0].Locator != locator {
		t.Fatalf("outputs = %+v", document.Outputs)
	}
	receiptRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(locator)))
	if err != nil {
		t.Fatal(err)
	}
	contractRaw, err := os.ReadFile(filepath.Join(repo, "contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := validationreceipt.Validate(receiptRaw, validationreceipt.Binding{
		TaskID: "V1-999", EvidenceArtifact: "reports/task.json",
		SourceCommit: document.SourceCommit, SourceTreeSHA256: document.SourceTreeSHA256,
		RawEvidenceRootSHA256:  document.RawEvidenceRootSHA256,
		EvidenceContractSHA256: sha256Hex(contractRaw),
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureCreatesProducerOwnedPrivateRawEvidenceReceipt(t *testing.T) {
	repo := t.TempDir()
	rawRoot := t.TempDir()
	const locator = "reports/memrt-teardown-private.json"
	schemaID := writeSecondaryJSONCaptureFixture(
		t, repo, locator, "V1-999.producer.0",
	)
	if err := os.WriteFile(
		filepath.Join(rawRoot, "teardown.stdout"), []byte("terminal proof\n"), 0o400,
	); err != nil {
		t.Fatal(err)
	}
	initGitFixture(t, repo)
	out := filepath.Join(repo, "reports", "task.json")
	document, err := Capture(context.Background(), Options{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "V1-999",
		ContractPath: filepath.Join(repo, "contract.json"), RawRoot: rawRoot, Out: out,
		Argv: []string{"capture-task-evidence", "--task", "V1-999"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Outputs) != 1 || document.Outputs[0].Locator != locator {
		t.Fatalf("outputs = %+v", document.Outputs)
	}
	receiptPath := filepath.Join(repo, filepath.FromSlash(locator))
	receiptRaw, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	contractRaw, err := os.ReadFile(filepath.Join(repo, "contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := validationreceipt.ValidatePrivate(
		receiptRaw,
		validationreceipt.PrivateBinding{
			TaskID: "V1-999", EvidenceArtifact: "reports/task.json",
			ReceiptLocator: locator, SchemaID: schemaID,
			SourceCommit: document.SourceCommit, SourceTreeSHA256: document.SourceTreeSHA256,
			RawEvidenceRootSHA256:  document.RawEvidenceRootSHA256,
			EvidenceContractSHA256: sha256Hex(contractRaw),
		},
		rawRoot,
	)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.PromotionEligible || receipt.ExternalPublicationAuthorized ||
		len(receipt.RawFiles) != 1 || receipt.RawFiles[0].Path != "teardown.stdout" {
		t.Fatalf("receipt = %+v", receipt)
	}
	info, err := os.Lstat(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("receipt mode = %#o, want 0600", info.Mode().Perm())
	}
}

func TestCaptureDoesNotCreateImplementationOwnedPrivateJSON(t *testing.T) {
	testCaptureDoesNotCreateSecondaryJSON(
		t, "reports/memrt-teardown-private.json", "V1-999.implementation_producer.0",
	)
}

func TestCaptureDoesNotCreateLaterProducerPrivateJSON(t *testing.T) {
	testCaptureDoesNotCreateSecondaryJSON(
		t, "reports/memrt-teardown-private.json", "V1-999.producer.1",
	)
}

func TestCaptureDoesNotCreateProducerOwnedNonPrivateJSON(t *testing.T) {
	testCaptureDoesNotCreateSecondaryJSON(
		t, "reports/artifact-hashes.json", "V1-999.producer.0",
	)
}

func TestCaptureRemovesPrivateReceiptAfterLaterFailure(t *testing.T) {
	repo := t.TempDir()
	rawRoot := t.TempDir()
	const locator = "reports/memrt-teardown-private.json"
	writeSecondaryJSONCaptureFixture(t, repo, locator, "V1-999.producer.0")
	invalidEnvelope := []byte(`{"schema":"tetra.release.evidence-envelope.v1"}`)
	if err := os.WriteFile(
		filepath.Join(rawRoot, "invalid-predecessor.json"), invalidEnvelope, 0o400,
	); err != nil {
		t.Fatal(err)
	}
	initGitFixture(t, repo)
	_, err := Capture(context.Background(), Options{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "V1-999",
		ContractPath: filepath.Join(repo, "contract.json"), RawRoot: rawRoot,
		Out: filepath.Join(repo, "reports", "task.json"),
	})
	if err == nil || !strings.Contains(err.Error(), "predecessor evidence") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(repo, filepath.FromSlash(locator))); !os.IsNotExist(err) {
		t.Fatalf("private receipt remains after failure: %v", err)
	}
}

func testCaptureDoesNotCreateSecondaryJSON(
	t *testing.T, locator, orderedCommandID string,
) {
	t.Helper()
	repo := t.TempDir()
	rawRoot := t.TempDir()
	writeSecondaryJSONCaptureFixture(t, repo, locator, orderedCommandID)
	if err := os.WriteFile(
		filepath.Join(rawRoot, "command-result.json"), []byte(`{"exit":0}`), 0o400,
	); err != nil {
		t.Fatal(err)
	}
	initGitFixture(t, repo)
	_, err := Capture(context.Background(), Options{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: "V1-999",
		ContractPath: filepath.Join(repo, "contract.json"), RawRoot: rawRoot,
		Out: filepath.Join(repo, "reports", "task.json"),
	})
	if err == nil || !strings.Contains(err.Error(), locator) {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(repo, filepath.FromSlash(locator))); !os.IsNotExist(err) {
		t.Fatalf("secondary JSON was created: %v", err)
	}
}

func writeCaptureFixture(t *testing.T, repo string) {
	t.Helper()
	files := map[string]string{
		"contract.json": `{
			"schema":"tetra.v1.roadmap.evidence-contracts.v16",
			"contracts":[{
				"task_id":"V1-999",
				"evidence_class":"technical",
				"producer":{"source_package":"tools/cmd/capture-task-evidence","binary_name":"capture-task-evidence","command_id":"V1-999.producer.0","process_identity":"V1-999/producer","writes":"reports/task.json"},
				"evidence_artifact":"reports/task.json",
				"generated_outputs":["out/result.txt","reports/task.json"],
				"validator_dispatch":{"artifact_contracts":[
					{"locator":"out/result.txt","content_contract_kind":"BYTES",
					 "schema_id":null,"predicate_module_id":"DECLARED_BYTES_OUTPUT_V1"},
					{"locator":"reports/task.json","content_contract_kind":"EVIDENCE_ENVELOPE",
					 "schema_id":"tetra.release.evidence-envelope.v1",
					 "predicate_module_id":"DECLARED_EVIDENCE_ENVELOPE_V1"}
				]},
				"envelope_schema":"tetra.release.evidence-envelope.v1",
				"promotion_eligible":false,
				"proof_contract_ref":{"task_semantic_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","proof_contract_sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
			}]
		}`,
		"docs/contracts/release/evidence-envelope.v1.schema.json": `{"$schema":"https://json-schema.org/draft/2020-12/schema"}`,
		"out/result.txt": "result\n",
	}
	for name, contents := range files {
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func writeValidationOnlyCaptureFixture(t *testing.T, repo string) {
	t.Helper()
	schemaID, err := validationreceipt.ExpectedSchemaID(
		"V1-999", "reports/v1-999-validation-receipt.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	contract := `{
		"schema":"tetra.v1.roadmap.evidence-contracts.v16",
		"contracts":[{
			"task_id":"V1-999",
			"evidence_class":"technical",
			"producer":{"source_package":"tools/cmd/capture-task-evidence",
			 "binary_name":"capture-task-evidence","command_id":"V1-999.producer.0",
			 "process_identity":"V1-999/producer","writes":"reports/task.json"},
			"evidence_artifact":"reports/task.json",
			"generated_outputs":["reports/v1-999-validation-receipt.json","reports/task.json"],
			"validator_dispatch":{"artifact_contracts":[
				{"locator":"reports/v1-999-validation-receipt.json",
				 "content_contract_kind":"JSON","schema_id":` + strconv.Quote(schemaID) + `,
				 "predicate_module_id":"DECLARED_JSON_OUTPUT_V1"},
				{"locator":"reports/task.json","content_contract_kind":"EVIDENCE_ENVELOPE",
				 "schema_id":"tetra.release.evidence-envelope.v1",
				 "predicate_module_id":"DECLARED_EVIDENCE_ENVELOPE_V1"}
			]},
			"envelope_schema":"tetra.release.evidence-envelope.v1",
			"promotion_eligible":false,
			"proof_contract_ref":{
			 "task_semantic_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			 "proof_contract_sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
		}]
	}`
	files := map[string]string{
		"contract.json": contract,
		"docs/contracts/release/evidence-envelope.v1.schema.json": `{"$schema":"https://json-schema.org/draft/2020-12/schema"}`,
	}
	for name, contents := range files {
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func writeSecondaryJSONCaptureFixture(
	t *testing.T, repo, locator, orderedCommandID string,
) string {
	t.Helper()
	schemaID, err := validationreceipt.ExpectedSchemaID("V1-999", locator)
	if err != nil {
		t.Fatal(err)
	}
	contract := map[string]any{
		"schema": "tetra.v1.roadmap.evidence-contracts.v16",
		"contracts": []any{map[string]any{
			"task_id": "V1-999", "evidence_class": "technical",
			"producer": map[string]any{
				"source_package":   "tools/cmd/capture-task-evidence",
				"binary_name":      "capture-task-evidence",
				"command_id":       "V1-999.producer.0",
				"process_identity": "V1-999/producer",
				"writes":           "reports/task.json",
			},
			"evidence_artifact": "reports/task.json",
			"generated_outputs": []string{locator, "reports/task.json"},
			"validator_dispatch": map[string]any{
				"artifact_contracts": []any{
					map[string]any{
						"locator": locator, "content_contract_kind": "JSON",
						"schema_id":           schemaID,
						"predicate_module_id": "DECLARED_JSON_OUTPUT_V1",
					},
					map[string]any{
						"locator":               "reports/task.json",
						"content_contract_kind": "EVIDENCE_ENVELOPE",
						"schema_id":             "tetra.release.evidence-envelope.v1",
						"predicate_module_id":   "DECLARED_EVIDENCE_ENVELOPE_V1",
					},
				},
			},
			"task_specific_requirements": []any{map[string]any{
				"artifact_validators": []any{map[string]any{"locator": locator}},
				"ordered_command_ids": []string{orderedCommandID},
			}},
			"envelope_schema":    "tetra.release.evidence-envelope.v1",
			"promotion_eligible": false,
			"proof_contract_ref": map[string]any{
				"task_semantic_sha256":  strings.Repeat("a", 64),
				"proof_contract_sha256": strings.Repeat("b", 64),
			},
		}},
	}
	raw, err := json.Marshal(contract)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, bytes.TrimSpace(raw)) {
		t.Fatal("contract fixture is not canonical compact JSON")
	}
	const envelopeSchemaPath = "docs/contracts/release/evidence-envelope.v1.schema.json"
	const envelopeSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema"}`
	files := map[string][]byte{
		"contract.json":    raw,
		envelopeSchemaPath: []byte(envelopeSchema),
	}
	for name, contents := range files {
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return schemaID
}

func initGitFixture(t *testing.T, repo string) {
	t.Helper()
	for _, argv := range [][]string{
		{"init", "-q"}, {"config", "user.email", "test@tetra.invalid"}, {"config", "user.name", "Tetra Test"},
		{"add", "."}, {"commit", "-q", "-m", "fixture"},
	} {
		command := exec.Command("/usr/bin/git", argv...)
		command.Dir = repo
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", argv, err, output)
		}
	}
}

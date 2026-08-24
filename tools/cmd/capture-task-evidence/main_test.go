package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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
	var registry evidenceContractRegistry
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, row := range registry.Contracts {
		if row.Producer.SourcePackage != "tools/cmd/capture-task-evidence" {
			continue
		}
		if _, err := loadContract(raw, row.TaskID); err != nil {
			t.Fatalf("%s: %v", row.TaskID, err)
		}
		count++
	}
	if count != 136 {
		t.Fatalf("canonical generic producer contracts = %d, want 136", count)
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

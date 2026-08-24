package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func TestRunProductMutationCaseObservesOmittedOutputRejection(t *testing.T) {
	t.Parallel()
	fixture := writePMFixture(t, "TASK_DECLARED_OUTPUT_MISSING", "V1-999")
	before, err := os.ReadFile(filepath.Join(fixture.repo, "out/result.json"))
	if err != nil {
		t.Fatal(err)
	}

	result, err := RunProductMutationCase(context.Background(), fixture.options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Verdict != "EXPECTED_REJECTION_OBSERVED" ||
		result.ObservedDiagnosticCode != "TASK_DECLARED_OUTPUT_MISSING" ||
		result.ObservedExitCode != 23 || !result.CanonicalStateUnchanged ||
		!result.PrivateStageUnchanged || !result.CandidateDiscarded {
		t.Fatalf("result = %+v", result)
	}
	after, err := os.ReadFile(filepath.Join(fixture.repo, "out/result.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("canonical output changed during mutation")
	}
	if _, err := os.Stat(fixture.options.RawResult); err != nil {
		t.Fatalf("raw result: %v", err)
	}
}

func TestRunProductMutationCaseDoesNotEchoExpectedDiagnostic(t *testing.T) {
	t.Parallel()
	fixture := writePMFixture(t, "TASK_UNDECLARED_OUTPUT", "V1-999")
	if _, err := RunProductMutationCase(context.Background(), fixture.options); err == nil ||
		!strings.Contains(err.Error(), "observed rejection differs") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(fixture.options.RawResult); !os.IsNotExist(err) {
		t.Fatalf("mismatched result was published: %v", err)
	}
}

func TestRunProductMutationCaseRejectsCrossTaskCaseIdentity(t *testing.T) {
	t.Parallel()
	fixture := writePMFixture(t, "TASK_DECLARED_OUTPUT_MISSING", "V1-998")
	if _, err := RunProductMutationCase(context.Background(), fixture.options); err == nil ||
		!strings.Contains(err.Error(), "case identity") {
		t.Fatalf("error = %v", err)
	}
}

func TestProductMutationEvidenceArtifactIsRequired(t *testing.T) {
	t.Parallel()
	contract, artifact, _ := pmEvidenceArtifactFixture(t)
	if err := os.Remove(artifact); err != nil {
		t.Fatal(err)
	}
	if err := contract.validateEvidenceArtifact(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "absent") {
		t.Fatalf("error = %v", err)
	}
}

func TestProductMutationEvidenceArtifactRejectsStaleProofBinding(t *testing.T) {
	t.Parallel()
	contract, artifact, document := pmEvidenceArtifactFixture(t)
	document.ABIBindings[0].SHA256 = strings.Repeat("0", 64)
	raw, err := envelope.SealRoot(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifact, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := contract.validateEvidenceArtifact(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "authority binding is stale") {
		t.Fatalf("error = %v", err)
	}
}

func TestProductMutationEvidenceArtifactMaterializesValidatedOutput(t *testing.T) {
	t.Parallel()
	contract, artifact, _ := pmEvidenceArtifactFixture(t)
	if err := contract.validateEvidenceArtifact(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(contract.baselineOutputs) != 2 {
		t.Fatalf("baseline outputs = %d", len(contract.baselineOutputs))
	}
	candidate := t.TempDir()
	if err := os.MkdirAll(filepath.Join(candidate, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	resultRaw, err := os.ReadFile(filepath.Join(contract.options.RepoRoot, "out/result.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(candidate, "out/result.json"), resultRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := contract.materializeEvidenceOutputs(candidate); err != nil {
		t.Fatal(err)
	}
	materialized, err := os.ReadFile(filepath.Join(candidate, "out/evidence.json"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(materialized, want) {
		t.Fatal("materialized evidence differs from validated canonical artifact")
	}
}

func pmEvidenceArtifactFixture(t *testing.T) (*pmContract, string, envelope.Document) {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	resultRaw := []byte("{\"schema\":\"example.v1\",\"value\":1}\n")
	if err := os.WriteFile(filepath.Join(repo, "out/result.json"), resultRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("/out/evidence.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pmRunGit(t, repo, "init", "-q")
	pmRunGit(t, repo, "config", "user.name", "Tetra Test")
	pmRunGit(t, repo, "config", "user.email", "tetra-test@example.invalid")
	pmRunGit(t, repo, "add", ".gitignore", "out/result.json")
	pmRunGit(t, repo, "commit", "-q", "-m", "fixture")
	commit, sourceTree, err := InspectCleanGitSource(context.Background(), "/usr/bin/git", repo)
	if err != nil {
		t.Fatal(err)
	}
	digest, size, err := digestOutput(filepath.Join(repo, "out/result.json"), "file")
	if err != nil {
		t.Fatal(err)
	}
	proofSemantic := strings.Repeat("a", 64)
	proofDigest := strings.Repeat("b", 64)
	evidenceDigest := strings.Repeat("c", 64)
	document := envelope.Document{
		Schema: envelope.SchemaID, TaskID: "V1-999", RunID: "v1-999-evidence",
		SourceCommit: commit, SourceTreeSHA256: sourceTree, SourceWorktreeClean: true,
		ScopedInputRootSHA256: strings.Repeat("d", 64), ProducerIdentity: "V1-999/producer",
		Argv: []string{"capture-task-evidence", "--task", "V1-999"},
		EnvironmentBindings: []envelope.DigestBinding{
			{ID: "raw-evidence-root", SHA256: strings.Repeat("e", 64)},
		},
		DecisionBindings: []envelope.DigestBinding{
			{ID: "task-semantic-sha256", SHA256: proofSemantic},
		},
		ABIBindings: []envelope.DigestBinding{
			{ID: "proof-contract-sha256", SHA256: proofDigest},
		},
		SchemaBindings: []envelope.DigestBinding{
			{ID: "evidence-contract-registry", SHA256: evidenceDigest},
		},
		ToolchainBindings: []envelope.DigestBinding{
			{ID: "capture-task-evidence-executable", SHA256: strings.Repeat("f", 64)},
		},
		ProfileBindings: []envelope.DigestBinding{
			{ID: "evidence-class:technical", SHA256: strings.Repeat("1", 64)},
		},
		Outputs: []envelope.OutputDigest{{
			Locator: "out/result.json", Kind: "FILE", BytesU64: strconv.FormatUint(size, 10), SHA256: digest,
		}},
		ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: strings.Repeat("2", 64),
		Verdict: "PASS", Nonclaims: []string{"NO_RELEASE_OR_PROMOTION_AUTHORITY"},
		EnvelopeRootSHA256: strings.Repeat("0", 64),
	}
	raw, err := envelope.SealRoot(document)
	if err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(repo, "out/evidence.json")
	if err := os.WriteFile(artifact, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	contract := &pmContract{
		options: ProductMutationCaseOptions{RepoRoot: repo, TaskID: "V1-999"},
		proof: pmProofContract{
			TaskID: "V1-999", TaskSemanticSHA256: proofSemantic, ProofContractSHA256: proofDigest,
		},
		evidence: pmEvidenceContract{
			TaskID: "V1-999", EnvelopeSchema: envelope.SchemaID, EvidenceArtifact: "out/evidence.json",
		},
		evidenceSHA: evidenceDigest,
		outputs: []pmOutput{
			{
				Locator:           "out/evidence.json",
				Kind:              "file",
				AvailabilityPhase: "evidence",
				ProducerCommandID: "V1-999.producer.0",
			},
			{
				Locator:           "out/result.json",
				Kind:              "file",
				AvailabilityPhase: "implementation",
				ProducerCommandID: "V1-999.implementation_producer.0",
			},
		},
		stageOutputs: []pmOutput{{
			Locator: "out/result.json", Kind: "file", AvailabilityPhase: "implementation", ProducerCommandID: "V1-999.implementation_producer.0",
		}},
	}
	contract.evidence.Producer.CommandID = "V1-999.producer.0"
	contract.evidence.Producer.ProcessIdentity = "V1-999/producer"
	return contract, artifact, document
}

func pmRunGit(t *testing.T, repo string, argv ...string) {
	t.Helper()
	command := exec.Command("/usr/bin/git", argv...)
	command.Dir = repo
	command.Env = []string{
		"HOME=/nonexistent",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"LC_ALL=C",
		"TZ=UTC",
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(argv, " "), err, output)
	}
}

type pmFixture struct {
	repo    string
	options ProductMutationCaseOptions
}

func writePMFixture(t *testing.T, expectedDiagnostic, caseTask string) pmFixture {
	t.Helper()
	repo := t.TempDir()
	stage := filepath.Join(t.TempDir(), "private-stage")
	rawResult := filepath.Join(t.TempDir(), "mutation-result.json")
	if err := os.MkdirAll(filepath.Join(repo, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	outputRaw := []byte("{\"schema\":\"example.v1\",\"value\":1}\n")
	if err := os.WriteFile(filepath.Join(repo, "out/result.json"), outputRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stage, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "out/result.json"), outputRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	graphRaw := pmWriteCanonical(t, filepath.Join(repo, "graph.json"), map[string]any{
		"schema": "tetra.v1.roadmap.task-graph.v27",
		"tasks": []any{map[string]any{
			"id": "V1-999", "hard_predecessors": []any{"V1-998"},
			"unified_hard_predecessors": []any{"V1-998"},
			"authored_task_detail":      map[string]any{"forbidden": "no synthetic pass"},
		}},
	})

	selectorDigest := sha256.Sum256([]byte("out/result.json"))
	caseID := caseTask + ".U04-OUTPUT.000001." + hex.EncodeToString(selectorDigest[:])
	proofCase := map[string]any{
		"case_id": caseID, "task_id": "V1-999",
		"source_kind": "UNIVERSAL_FAMILY", "source_id": "U04-OUTPUT",
		"selector_kind": "OUTPUT_LOCATOR", "selector_id": "out/result.json",
		"selector_sha256":      hex.EncodeToString(selectorDigest[:]),
		"mutation_operator_id": "OMIT", "mutation_parameters": map[string]any{},
		"runner_binding_id": "IN-TASK:V1-999", "fault_point_id": "BEFORE_DOMAIN_VALIDATOR",
		"expected_exit_class": "DOMAIN_VALIDATION_REJECTED", "expected_exit_code": 23,
		"expected_diagnostic_code": expectedDiagnostic, "expected_verdict": "REJECTED_FAIL_CLOSED",
		"rollback_profile_id":         "PRIVATE_STAGE_DISCARD",
		"state_before_predicate_id":   "PRIVATE_STAGE_STATE_V1",
		"state_after_predicate_id":    "CANONICAL_STATE_UNCHANGED_V1",
		"evidence_output_locator_ids": []any{"out/result.json"},
		"invalidated_consumer_ids":    []any{"ALL_TRANSITIVE_EVIDENCE_AND_DAG_CONSUMERS", "V1-999"},
	}
	manifest := map[string]any{
		"task_id": "V1-999", "task_semantic_sha256": strings.Repeat("a", 64),
		"expanded_case_count": 1, "expanded_case_manifest_sha256": strings.Repeat("0", 64),
		"cases": []any{proofCase}, "execution_phase": "evidence",
	}
	manifest["expanded_case_manifest_sha256"] = pmTestCaseManifestDigest(t, manifest)
	proofCasesRaw := pmWriteCanonical(t, filepath.Join(repo, "proof-cases.json"), map[string]any{
		"schema":              "tetra.v1.roadmap.proof-case-manifest.v27",
		"task_case_manifests": []any{manifest},
	})
	proof := map[string]any{
		"schema": "tetra.v1.roadmap.task-proof-contract.v1", "task_id": "V1-999",
		"task_semantic_sha256": strings.Repeat("a", 64),
		"runner_binding": map[string]any{
			"mode": "IN_TASK", "runner_binding_id": "IN-TASK:V1-999",
			"runner_command_id": "V1-999.mutation_runner.0",
		},
		"done_claims": []any{}, "forbidden_rules": []any{},
		"universal_case_families": []any{map[string]any{
			"family_id": "U04-OUTPUT", "family_kind": "U04-OUTPUT",
			"selector_kind": "OUTPUT_LOCATOR", "selector_ids": []any{"out/result.json"},
			"operator_bindings": []any{map[string]any{
				"mutation_operator_id": "OMIT", "mutation_parameters": map[string]any{},
				"expected_exit_class": "DOMAIN_VALIDATION_REJECTED", "expected_exit_code": 23,
				"expected_diagnostic_code": expectedDiagnostic,
				"expected_verdict":         "REJECTED_FAIL_CLOSED", "fault_point_id": "BEFORE_DOMAIN_VALIDATOR",
				"rollback_profile_id": "PRIVATE_STAGE_DISCARD",
			}},
			"combination_rule":             "CARTESIAN_SELECTOR_X_OPERATOR_IN_DECLARED_ORDER",
			"case_id_rule":                 "V1-999.<family-id>.<index6>.<full-selector-sha256>",
			"expected_expanded_case_count": 1,
		}},
		"domain_failure_cases": []any{},
		"rollback_profile_bindings": []any{map[string]any{
			"profile_id": "PRIVATE_STAGE_DISCARD", "activation_predicate_id": "task_private_stage_exists=true",
			"applicable_fault_point_ids": []any{"BEFORE_DOMAIN_VALIDATOR"},
		}},
		"expanded_case_count":           1,
		"expanded_case_manifest_sha256": manifest["expanded_case_manifest_sha256"],
	}
	proof["proof_contract_sha256"] = pmTestTaskDigest(
		t, "tetra.v1.roadmap.task-proof-contract.v1\x00", "V1-999", proof,
	)
	proofRaw := pmWriteCanonical(t, filepath.Join(repo, "proof.json"), map[string]any{
		"schema": "tetra.v1.roadmap.proof-registry.v27", "proof_contracts": []any{proof},
	})
	proofRef := map[string]any{
		"task_id": "V1-999", "task_semantic_sha256": strings.Repeat("a", 64),
		"proof_contract_sha256": proof["proof_contract_sha256"], "expanded_case_count": 1,
		"expanded_case_manifest_sha256": manifest["expanded_case_manifest_sha256"],
	}
	mutationArgv := []any{
		"${TETRA_ROADMAP_EXEC}", "run-product-mutation-case",
		"--authority-manifest", "manifest.json",
		"--task-graph", "graph.json", "--task-io", "task-io.json",
		"--external-capabilities", "capabilities.json",
		"--proof-registry", "proof.json", "--evidence-contracts", "evidence.json",
		"--proof-cases", "proof-cases.json", "--task", "V1-999",
		"--case", "${TETRA_FAILURE_CASE_ID}", "--private-stage", "${TETRA_PRIVATE_STAGE}",
		"--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
		"--raw-result", "${TETRA_MUTATION_RESULT}",
	}
	taskIORaw := pmWriteCanonical(t, filepath.Join(repo, "task-io.json"), map[string]any{
		"schema": "tetra.v1.roadmap.task-io.v27",
		"tasks": []any{map[string]any{
			"task_id": "V1-999", "proof_contract_ref": proofRef,
			"paths": []any{
				map[string]any{
					"locator":            "input.json",
					"kind":               "file",
					"access":             "read",
					"availability_phase": "implementation",
				},
				map[string]any{
					"locator":            "out/result.json",
					"kind":               "file",
					"access":             "write",
					"producer":           "V1-999",
					"output_owner":       "V1-999",
					"availability_phase": "implementation",
				},
				map[string]any{
					"locator":            "manifest.json",
					"kind":               "file",
					"access":             "read",
					"producer":           "authority-baseline",
					"baseline_producer":  "authority-baseline",
					"availability_phase": "implementation",
				},
				map[string]any{
					"locator":            "capabilities.json",
					"kind":               "file",
					"access":             "read",
					"producer":           "authority-baseline",
					"baseline_producer":  "authority-baseline",
					"availability_phase": "implementation",
				},
				map[string]any{
					"locator":            "tools/cmd/v1-roadmap-exec",
					"kind":               "directory",
					"access":             "read",
					"producer":           "WK-EXE-02",
					"baseline_producer":  "WK-EXE-02",
					"availability_phase": "implementation",
				},
				map[string]any{
					"locator":            "tools/internal/v1roadmapexec/controller",
					"kind":               "directory",
					"access":             "read",
					"producer":           "WK-EXE-02",
					"baseline_producer":  "WK-EXE-02",
					"availability_phase": "implementation",
				},
			},
			"commands": []any{
				map[string]any{
					"id":              "V1-999.implementation_producer.0",
					"class":           "implementation_producer",
					"execution_phase": "implementation",
					"shell":           false,
				},
				map[string]any{
					"id":              "V1-999.mutation_runner.0",
					"class":           "mutation_runner",
					"execution_phase": "evidence",
					"shell":           false,
					"expected_exit":   []any{0},
					"argv":            mutationArgv,
					"environment_refs": []any{
						"TETRA_CAPABILITY_RECEIPT_ROOT",
						"TETRA_FAILURE_CASE_ID",
						"TETRA_MUTATION_RESULT",
						"TETRA_PRIVATE_STAGE",
						"TETRA_ROADMAP_EXEC",
					},
				},
			},
			"command_output_edges": []any{
				map[string]any{
					"locator":              "out/result.json",
					"producer_command_id":  "V1-999.implementation_producer.0",
					"publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
				},
			},
			"declared_output_locators": []any{"out/result.json"},
		}},
	})
	pmWriteCanonical(t, filepath.Join(repo, "input.json"), map[string]any{"value": "input"})
	evidenceRaw := pmWriteCanonical(t, filepath.Join(repo, "evidence.json"), map[string]any{
		"schema": "tetra.v1.roadmap.evidence-contracts.v26",
		"contracts": []any{map[string]any{
			"task_id": "V1-999", "proof_contract_ref": proofRef,
			"validator_dispatch": map[string]any{
				"pass_predicate": map[string]any{
					"proof_contract_sha256": proof["proof_contract_sha256"],
				},
			},
		}},
	})
	capabilitiesRaw := pmWriteCanonical(t, filepath.Join(repo, "capabilities.json"), map[string]any{
		"schema": "tetra.v1.external-capabilities.v26", "capabilities": []any{},
	})
	memberRows := []any{}
	for _, row := range []struct {
		path string
		raw  []byte
	}{
		{"graph.json", graphRaw}, {"task-io.json", taskIORaw},
		{"capabilities.json", capabilitiesRaw}, {"proof.json", proofRaw},
		{"evidence.json", evidenceRaw}, {"proof-cases.json", proofCasesRaw},
	} {
		memberRows = append(memberRows, map[string]any{
			"path": row.path, "bytes_u64": strconv.Itoa(len(row.raw)), "sha256": pmSHA(row.raw),
		})
	}
	pmWriteCanonical(t, filepath.Join(repo, "manifest.json"), map[string]any{
		"schema": "tetra.v1.authority-manifest.v30", "manifest_version": 27,
		"generation": "product-orchestration-v27", "active": true,
		"content_rows": memberRows, "content_row_count": len(memberRows),
	})

	receipt := ProductImplementationStageReceiptV1{
		Schema: ProductImplementationStageSchema, TaskID: "V1-999",
		GraphSHA256: pmSHA(
			graphRaw,
		), TaskIOSHA256: pmSHA(taskIORaw), ProofRegistrySHA256: pmSHA(proofRaw),
		ImplementationProducer: "V1-999.implementation_producer.0", Argv: []string{},
		Outputs: []EvidenceOutputDigestV1{{
			Locator: "out/result.json", Kind: "FILE",
			BytesU64: strconv.Itoa(len(outputRaw)), SHA256: pmSHA(outputRaw),
		}}, StageRootSHA256: strings.Repeat("0", 64),
	}
	root, err := productStageReceiptRoot(receipt)
	if err != nil {
		t.Fatal(err)
	}
	receipt.StageRootSHA256 = root
	pmWriteCanonical(t, filepath.Join(stage, ProductStageReceiptFilename), receipt)

	return pmFixture{
		repo: repo,
		options: ProductMutationCaseOptions{
			RepoRoot: repo, AuthorityManifestPath: "manifest.json",
			TaskGraphPath: "graph.json", TaskIOPath: "task-io.json",
			ExternalCapabilitiesPath: "capabilities.json",
			ProofRegistryPath:        "proof.json", EvidenceContractsPath: "evidence.json",
			ProofCasesPath: "proof-cases.json", TaskID: "V1-999", CaseID: caseID,
			PrivateStage: stage, CapabilityReceiptRoot: t.TempDir(), RawResult: rawResult,
		},
	}
}

func pmTestCaseManifestDigest(t *testing.T, manifest map[string]any) string {
	t.Helper()
	return pmTestTaskDigest(
		t,
		"tetra.v1.roadmap.task-proof-case-manifest.v1\x00",
		manifest["task_id"].(string),
		map[string]any{
			"task_id": manifest["task_id"], "task_semantic_sha256": manifest["task_semantic_sha256"], "cases": manifest["cases"],
		},
	)
}

func pmTestTaskDigest(t *testing.T, domain, taskID string, value map[string]any) string {
	t.Helper()
	projected := make(map[string]any, len(value))
	for key, item := range value {
		if key != "proof_contract_sha256" {
			projected[key] = item
		}
	}
	raw, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	task := []byte(taskID)
	preimage := append([]byte(domain), pmTestU32(uint32(len(task)))...)
	preimage = append(preimage, task...)
	preimage = append(preimage, pmTestU64(uint64(len(jcs)))...)
	preimage = append(preimage, jcs...)
	return pmSHA(preimage)
}

func pmWriteCanonical(t *testing.T, path string, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	jcs, err := canonical.CanonicalizeBounded(raw, 64*1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	jcs = append(jcs, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, jcs, 0o600); err != nil {
		t.Fatal(err)
	}
	return jcs
}

func pmSHA(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func pmTestU32(value uint32) []byte {
	result := make([]byte, 4)
	binary.BigEndian.PutUint32(result, value)
	return result
}

func pmTestU64(value uint64) []byte {
	result := make([]byte, 8)
	binary.BigEndian.PutUint64(result, value)
	return result
}

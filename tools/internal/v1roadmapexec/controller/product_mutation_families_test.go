package controller

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func TestProductMutationUniversalFamiliesUseObservedMutations(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		sourceID   string
		selector   string
		kind       string
		operator   string
		parameters string
		class      string
		code       int
		diagnostic string
	}{
		{
			"predecessor omission",
			"U01-PREDECESSOR",
			"V1-998",
			"PREDECESSOR_ID",
			"OMIT",
			`{}`,
			"PRECONDITION_REJECTED",
			21,
			"TASK_PREDECESSOR_INVALID",
		},
		{
			"input bit flip",
			"U02-INPUT",
			"input.json",
			"INPUT_LOCATOR",
			"BIT_FLIP",
			`{"bit_index":0}`,
			"PRECONDITION_REJECTED",
			21,
			"TASK_INPUT_DIGEST_MISMATCH",
		},
		{
			"command schema",
			"U03-COMMAND",
			"V1-999.tdd.0",
			"COMMAND_ID",
			"SCHEMA_FIELD_SUBSTITUTE",
			`{"replacement_kind":"TYPE_MISMATCH"}`,
			"PRODUCER_FAILED",
			22,
			"TASK_COMMAND_FAILED",
		},
		{
			"command timeout",
			"U03-COMMAND",
			"V1-999.tdd.0",
			"COMMAND_ID",
			"TIMEOUT",
			`{"deadline_ns_u64":"1"}`,
			"DEADLINE_EXPIRED",
			124,
			"TASK_COMMAND_DEADLINE",
		},
		{
			"command signal",
			"U03-COMMAND",
			"V1-999.tdd.0",
			"COMMAND_ID",
			"SIGNAL",
			`{"signal_number":9}`,
			"PRODUCER_FAILED",
			22,
			"TASK_COMMAND_FAILED",
		},
		{
			"command result digest",
			"U03-COMMAND",
			"V1-999.tdd.0",
			"COMMAND_ID",
			"DIGEST_SUBSTITUTE",
			`{"replacement_sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`,
			"SEAL_REJECTED",
			24,
			"RAW_COMMAND_RESULT_DIGEST_MISMATCH",
		},
		{
			"extra output",
			"U04-OUTPUT-EXTRA",
			"__undeclared_output__",
			"SYNTHETIC_OUTPUT",
			"EXTRA_OUTPUT",
			`{"relative_path":"__undeclared_proof_output__"}`,
			"DOMAIN_VALIDATION_REJECTED",
			23,
			"TASK_UNDECLARED_OUTPUT",
		},
		{
			"role alias",
			"U05-ROLE-INDEPENDENCE",
			"producer=V1-999.producer.0|domain-validator=V1-999.domain_validator.0",
			"ROLE_PAIR",
			"ROLE_ALIAS",
			`{"alias_mode":"SAME_PROCESS_IDENTITY"}`,
			"SEAL_REJECTED",
			24,
			"TASK_PROOF_ROLE_ALIAS",
		},
		{
			"semantic digest",
			"U06-SEMANTIC-INVALIDATION",
			"SEMANTIC:canonical_unified_graph_row",
			"INVALIDATION_AXIS",
			"DIGEST_SUBSTITUTE",
			`{"replacement_sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`,
			"INTEGRATION_REJECTED",
			25,
			"TASK_INVALIDATION_AXIS_DRIFT",
		},
		{
			"invalidation digest",
			"U06-SEMANTIC-INVALIDATION",
			"INVALIDATION:source",
			"INVALIDATION_AXIS",
			"DIGEST_SUBSTITUTE",
			`{"replacement_sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`,
			"INTEGRATION_REJECTED",
			25,
			"TASK_INVALIDATION_AXIS_DRIFT",
		},
		{
			"static policy",
			"U07-FORBIDDEN-STATIC-POLICY",
			"V1-999.R001",
			"FORBIDDEN_RULE_ID",
			"SCHEMA_FIELD_SUBSTITUTE",
			`{"replacement_kind":"TYPE_MISMATCH"}`,
			"DOMAIN_VALIDATION_REJECTED",
			23,
			"TASK_STATIC_POLICY_REJECTED",
		},
		{
			"before commit abort",
			"U08-BEFORE-LOCAL-COMMIT",
			"BEFORE_LOCAL_COMMIT:V1-999.tdd.0",
			"COMMIT_FAULT_POINT",
			"FAULT_POINT_ABORT",
			`{"abort_phase":"BEFORE_COMMIT"}`,
			"PRODUCER_FAILED",
			22,
			"TASK_COMMAND_FAILED",
		},
		{
			"after commit abort",
			"U08-AFTER-LOCAL-COMMIT",
			"AFTER_LOCAL_COMMIT:V1-999.tdd.0",
			"COMMIT_FAULT_POINT",
			"FAULT_POINT_ABORT",
			`{"abort_phase":"BEFORE_COMMIT"}`,
			"PRODUCER_FAILED",
			22,
			"TASK_COMMAND_FAILED",
		},
		{
			"rollback postcondition",
			"U08-ROLLBACK-POSTCONDITION",
			"PRIVATE_STAGE_DISCARD",
			"ROLLBACK_PROFILE_ID",
			"ROLLBACK_POSTCONDITION_CORRUPT",
			`{"corruption_kind":"FINAL_PREDICATE_FALSE"}`,
			"RECOVERY_FAILED_FATAL",
			26,
			"TASK_ROLLBACK_POSTCONDITION_FAILED",
		},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			contract, candidate, receipt := pmMutationUnitFixture(t)
			contract.selected = pmProofCase{
				SourceKind: "UNIVERSAL_FAMILY", SourceID: test.sourceID,
				SelectorKind: test.kind, SelectorID: test.selector,
				MutationOperatorID: test.operator,
				MutationParameters: json.RawMessage(test.parameters),
			}
			observed, err := contract.mutateAndObserve(context.Background(), candidate, receipt)
			if err != nil {
				t.Fatal(err)
			}
			if observed.ExitClass != test.class || observed.ExitCode != test.code ||
				observed.DiagnosticCode != test.diagnostic || observed.Verdict != "REJECTED_FAIL_CLOSED" {
				t.Fatalf("observation = %+v", observed)
			}
		})
	}
}

func TestProductMutationDomainFixtureUsesGraphBytes(t *testing.T) {
	t.Parallel()
	contract, candidate, receipt := pmMutationUnitFixture(t)
	row, err := pmFindRegistryObject(contract.graphRaw, "tasks", "id", "V1-999")
	if err != nil {
		t.Fatal(err)
	}
	digest, err := pmCanonicalDigest(row)
	if err != nil {
		t.Fatal(err)
	}
	contract.selected = pmProofCase{
		SourceKind: "DOMAIN_FAILURE_CASE", SourceID: "V1-999.D001",
		SelectorKind: "DOMAIN_CASE_ID", SelectorID: "V1-999.D001",
		MutationOperatorID: "SCHEMA_FIELD_SUBSTITUTE",
		MutationParameters: json.RawMessage(`{"replacement_kind":"TYPE_MISMATCH"}`),
	}
	contract.domainFixture = &pmFixtureBinding{
		Kind: "STATIC_GRAPH_FIXTURE", BaselineSHA256: digest,
		GraphAuthorityID: "v1-roadmap-task-graph.v1.json",
		JSONPointer:      "/forbidden_rule_observations/V1-999.R001",
		FaultPointID:     "BEFORE_DOMAIN_VALIDATOR",
	}
	observed, err := contract.mutateAndObserve(context.Background(), candidate, receipt)
	if err != nil {
		t.Fatal(err)
	}
	if observed.DiagnosticCode != "TASK_DOMAIN_RULE_REJECTED" || observed.ExitCode != 23 {
		t.Fatalf("observation = %+v", observed)
	}
}

func TestProductMutationExternalCapabilityRequiresAndMutatesRealReceipt(t *testing.T) {
	t.Parallel()
	operators := []struct {
		id         string
		parameters string
	}{
		{"OMIT", `{}`},
		{"EXPIRE", `{"age_seconds_u64":"1"}`},
		{"DESTINATION_SUBSTITUTE", `{"destination":"https://invalid.example"}`},
		{"REVOKE", `{"revocation_state":"REVOKED"}`},
		{
			"DIGEST_SUBSTITUTE",
			`{"replacement_sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`,
		},
		{"REPLAY", `{"generation_delta":1}`},
	}
	for _, operator := range operators {
		operator := operator
		t.Run(operator.id, func(t *testing.T) {
			t.Parallel()
			contract, candidate, receipt := pmMutationUnitFixture(t)
			pmWriteRealCapabilityReceipt(t, contract, false)
			contract.selected = pmProofCase{
				SourceKind: "UNIVERSAL_FAMILY", SourceID: "U09-EXTERNAL-CAPABILITY",
				SelectorKind: "CAPABILITY_ID", SelectorID: "CAP-TEST-V1",
				MutationOperatorID: operator.id, MutationParameters: json.RawMessage(operator.parameters),
			}
			observed, err := contract.mutateAndObserve(context.Background(), candidate, receipt)
			if err != nil {
				t.Fatal(err)
			}
			if observed.ExitClass != "PRECONDITION_REJECTED" || observed.ExitCode != 21 ||
				observed.DiagnosticCode != "TASK_CAPABILITY_INVALID" ||
				contract.capabilityReceiptSHA == "" || contract.capabilityReceiptSHA == strings.Repeat("0", 64) {
				t.Fatalf("observation=%+v receipt=%s", observed, contract.capabilityReceiptSHA)
			}
		})
	}
}

func TestProductMutationExternalCapabilityRejectsFixtureReceipt(t *testing.T) {
	t.Parallel()
	contract, candidate, receipt := pmMutationUnitFixture(t)
	pmWriteRealCapabilityReceipt(t, contract, true)
	contract.selected = pmProofCase{
		SourceKind: "UNIVERSAL_FAMILY", SourceID: "U09-EXTERNAL-CAPABILITY",
		SelectorKind: "CAPABILITY_ID", SelectorID: "CAP-TEST-V1",
		MutationOperatorID: "OMIT", MutationParameters: json.RawMessage(`{}`),
	}
	if _, err := contract.mutateAndObserve(context.Background(), candidate, receipt); err == nil ||
		!strings.Contains(err.Error(), "real capability receipt binding") {
		t.Fatalf("error = %v", err)
	}
}

func TestProductMutationInputRejectsSymlinkSnapshot(t *testing.T) {
	t.Parallel()
	contract, candidate, receipt := pmMutationUnitFixture(t)
	input := filepath.Join(contract.options.RepoRoot, "input.json")
	if err := os.Remove(input); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("out-of-band", input); err != nil {
		t.Fatal(err)
	}
	contract.selected = pmProofCase{
		SourceKind: "UNIVERSAL_FAMILY", SourceID: "U02-INPUT",
		SelectorKind: "INPUT_LOCATOR", SelectorID: "input.json",
		MutationOperatorID: "BIT_FLIP", MutationParameters: json.RawMessage(`{"bit_index":0}`),
	}
	if _, err := contract.mutateAndObserve(context.Background(), candidate, receipt); err == nil ||
		!strings.Contains(err.Error(), "snapshot selected input") {
		t.Fatalf("error = %v", err)
	}
}

func TestProductMutationAuthorityTransportRequiresExactTermination(t *testing.T) {
	t.Parallel()
	pretty := []byte("{\n  \"schema\": \"example.v1\"\n}\n")
	if err := validatePMAuthorityBytes(pretty); err != nil {
		t.Fatal(err)
	}
	if err := validatePMAuthorityBytes(pretty[:len(pretty)-1]); err == nil {
		t.Fatal("unterminated pretty authority was accepted")
	}
	compact := []byte(`{"schema":"example.v1"}`)
	if err := validatePMAuthorityBytes(compact); err != nil {
		t.Fatal(err)
	}
}

func pmWriteRealCapabilityReceipt(t *testing.T, contract *pmContract, fixture bool) {
	t.Helper()
	capability := pmCapability{
		CapabilityID: "CAP-TEST-V1", Consumers: []string{"V1-999"},
		CredentialNames: []string{}, AuthorizationClasses: []string{"external-network-read"},
		ReceiptSchema: "docs/contracts/release/external-capability-receipt.v1.schema.json",
	}
	contract.capabilities = map[string]pmCapability{capability.CapabilityID: capability}
	contract.graphTask.ExternalRequirements = []string{capability.CapabilityID}
	now := time.Now().UTC().Truncate(time.Second)
	receipt := pmCapabilityReceipt{
		Schema: "tetra.external-capability-receipt.v1", CapabilityID: capability.CapabilityID,
		LeaseID: "lease-real", AttemptID: "attempt-real", Profile: "profile-real",
		IssuedAt:  now.Add(-time.Minute).Format(time.RFC3339),
		ExpiresAt: now.Add(time.Hour).Format(time.RFC3339), SingleAttempt: true,
		CredentialNames: []string{}, AuthorizationClasses: []string{"external-network-read"},
		Fixture: fixture, Binding: map[string]any{"destination": "https://bound.example"},
	}
	root, err := pmCapabilityReceiptRoot(receipt)
	if err != nil {
		t.Fatal(err)
	}
	receipt.ReceiptSHA256 = root
	if err := pmWriteCanonicalFile(
		filepath.Join(contract.options.CapabilityReceiptRoot, capability.CapabilityID+".json"), receipt,
	); err != nil {
		t.Fatal(err)
	}
}

func pmMutationUnitFixture(
	t *testing.T,
) (*pmContract, string, ProductImplementationStageReceiptV1) {
	t.Helper()
	repo := t.TempDir()
	candidate := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "input.json"), []byte("input\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(candidate, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	output := []byte("{\"schema\":\"example.v1\",\"value\":1}\n")
	if err := os.WriteFile(filepath.Join(candidate, "out/result.json"), output, 0o600); err != nil {
		t.Fatal(err)
	}
	graph := map[string]any{
		"schema": "tetra.v1.roadmap.task-graph.v27",
		"tasks": []any{
			map[string]any{"id": "V1-998", "unified_hard_predecessors": []any{}},
			map[string]any{
				"id": "V1-999", "hard_predecessors": []any{"V1-998"},
				"unified_hard_predecessors": []any{"V1-998"},
				"authored_task_detail":      map[string]any{"forbidden": "no synthetic pass"},
			},
		},
	}
	taskIO := map[string]any{
		"schema": "tetra.v1.roadmap.task-io.v27",
		"tasks": []any{map[string]any{
			"task_id": "V1-999", "resource_profile": "bounded",
			"network_destination_set": "none", "rollback_profile": "reversible-task-worktree",
			"paths": []any{
				map[string]any{
					"locator":     "input.json",
					"kind":        "file",
					"access":      "read",
					"digest_rule": "sha256-exact-bytes",
				},
				map[string]any{
					"locator":            "out/result.json",
					"kind":               "file",
					"access":             "write",
					"producer":           "V1-999",
					"output_owner":       "V1-999",
					"availability_phase": "implementation",
				},
			},
			"commands": []any{map[string]any{
				"id": "V1-999.tdd.0", "class": "tdd", "argv": []any{"go", "test"},
				"environment_refs": []any{}, "shell": false, "expected_exit": []any{0},
				"execution_phase": "implementation",
			}},
		}},
	}
	evidence := map[string]any{
		"schema": "tetra.v1.roadmap.evidence-contracts.v26",
		"contracts": []any{map[string]any{
			"task_id": "V1-999", "invalidation_axes": []any{"source"},
		}},
	}
	graphRaw := pmUnitCanonical(t, graph)
	taskIORaw := pmUnitCanonical(t, taskIO)
	evidenceRaw := pmUnitCanonical(t, evidence)
	receipt := ProductImplementationStageReceiptV1{Outputs: []EvidenceOutputDigestV1{{
		Locator: "out/result.json", Kind: "FILE", BytesU64: "34", SHA256: pmSHA(output),
	}}}
	contract := &pmContract{
		options: ProductMutationCaseOptions{
			RepoRoot:              repo,
			TaskID:                "V1-999",
			CapabilityReceiptRoot: t.TempDir(),
		},
		graphRaw: graphRaw, taskIORaw: taskIORaw, evidenceRaw: evidenceRaw,
		graphTask: pmGraphTask{
			ID:                      "V1-999",
			HardPredecessors:        []string{"V1-998"},
			UnifiedHardPredecessors: []string{"V1-998"},
		},
		taskIO: pmTaskIO{TaskID: "V1-999", Paths: []pmPath{
			{Locator: "input.json", Kind: "file", Access: "read", DigestRule: "sha256-exact-bytes"},
			{
				Locator:           "out/result.json",
				Kind:              "file",
				Access:            "write",
				Producer:          "V1-999",
				OutputOwner:       "V1-999",
				AvailabilityPhase: "implementation",
			},
		}, Commands: []pmCommand{{ID: "V1-999.tdd.0", Class: "tdd", Argv: []string{"go", "test"}, ExecutionPhase: "implementation"}}},
		proof: pmProofContract{
			TaskID:         "V1-999",
			ForbiddenRules: []pmForbiddenRule{{RuleID: "V1-999.R001"}},
		},
		evidence: pmEvidenceContract{
			TaskID:           "V1-999",
			InvalidationAxes: []pmInvalidationAxis{{Axis: "source"}},
		},
		outputs:      []pmOutput{{Locator: "out/result.json", Kind: "file"}},
		capabilities: map[string]pmCapability{},
	}
	return contract, candidate, receipt
}

func pmUnitCanonical(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return append(jcs, '\n')
}

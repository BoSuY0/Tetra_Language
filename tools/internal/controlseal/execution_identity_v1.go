package controlseal

import (
	"bytes"
	"encoding/json"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

// ValidateLaunchReceiptExecutionIdentityV1 verifies the exact clean-source C8
// identity projection in L4. The complete L4 schema and binary transcript are
// validated by their dedicated replay path.
func ValidateLaunchReceiptExecutionIdentityV1(
	contract CaptureContractV8,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV8(contract),
		raw,
		"CSE3009",
		"L4",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateLaunchReceiptExecutionIdentityV9 verifies the unchanged clean-source
// execution identity in the active C9/L5 lineage.
func ValidateLaunchReceiptExecutionIdentityV9(
	contract CaptureContractV9,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV9(contract),
		raw,
		"CSE3009",
		"L5",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateLaunchReceiptExecutionIdentityV10 verifies the unchanged clean
// execution identity in the active C10/L6 lineage.
func ValidateLaunchReceiptExecutionIdentityV10(
	contract CaptureContractV10,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV10(contract),
		raw,
		"CSE3009",
		"L6",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateLaunchReceiptExecutionIdentityV11 verifies the unchanged clean
// execution identity in the active C11/L7 lineage.
func ValidateLaunchReceiptExecutionIdentityV11(
	contract CaptureContractV11,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV11(contract),
		raw,
		"CSE3009",
		"L7",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateLaunchReceiptExecutionIdentityV14 verifies the unchanged clean
// execution identity in the active C14/L10 lineage.
func ValidateLaunchReceiptExecutionIdentityV14(
	contract CaptureContractV14,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV14(contract),
		raw,
		"CSE3009",
		"L10",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateLaunchReceiptExecutionIdentityV15 verifies the unchanged clean
// execution identity in the active C15/L13 lineage.
func ValidateLaunchReceiptExecutionIdentityV15(
	contract CaptureContractV15,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV15(contract),
		raw,
		"CSE3009",
		"L13",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateRawEvidenceReceiptExecutionIdentityV1 verifies the C8 identity
// projection in Y2, including the exact capture-producer executable binding.
func ValidateRawEvidenceReceiptExecutionIdentityV1(
	contract CaptureContractV8,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV8(contract),
		raw,
		"CSE3009",
		"Y2",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_producer_binding_sha256", identity.CaptureProducerBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateRawEvidenceReceiptExecutionIdentityV10 verifies the unchanged Y2
// identity projection against the active C10 lineage.
func ValidateRawEvidenceReceiptExecutionIdentityV10(
	contract CaptureContractV10,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV10(contract),
		raw,
		"CSE3009",
		"Y2",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_producer_binding_sha256", identity.CaptureProducerBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateRawEvidenceReceiptExecutionIdentityV11 verifies the unchanged Y2
// execution identity against the active C11 lineage.
func ValidateRawEvidenceReceiptExecutionIdentityV11(
	contract CaptureContractV11,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV11(contract),
		raw,
		"CSE3009",
		"Y2",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_producer_binding_sha256", identity.CaptureProducerBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateRawEvidenceReceiptExecutionIdentityV14 verifies the unchanged Y2
// execution identity against the active C14 lineage.
func ValidateRawEvidenceReceiptExecutionIdentityV14(
	contract CaptureContractV14,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV14(contract),
		raw,
		"CSE3009",
		"Y2",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_producer_binding_sha256", identity.CaptureProducerBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateRawEvidenceReceiptExecutionIdentityV15 verifies the unchanged Y2
// execution identity against the active C15 lineage.
func ValidateRawEvidenceReceiptExecutionIdentityV15(
	contract CaptureContractV15,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV15(contract),
		raw,
		"CSE3009",
		"Y2",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"capture_producer_binding_sha256", identity.CaptureProducerBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateDomainVerdictExecutionIdentityV1 verifies the C8 identity projection
// in the independently written V3 verdict.
func ValidateDomainVerdictExecutionIdentityV1(
	contract CaptureContractV8,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV8(contract),
		raw,
		"CSE3010",
		"V3",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"validator_executable_binding_sha256", identity.ValidatorExecutableBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateDomainVerdictExecutionIdentityV10 verifies the unchanged V3
// identity projection against the active C10 lineage.
func ValidateDomainVerdictExecutionIdentityV10(
	contract CaptureContractV10,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV10(contract),
		raw,
		"CSE3010",
		"V3",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"validator_executable_binding_sha256", identity.ValidatorExecutableBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateDomainVerdictExecutionIdentityV11 verifies the unchanged V3
// execution identity against the active C11 lineage.
func ValidateDomainVerdictExecutionIdentityV11(
	contract CaptureContractV11,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV11(contract),
		raw,
		"CSE3010",
		"V3",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"validator_executable_binding_sha256", identity.ValidatorExecutableBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateDomainVerdictExecutionIdentityV14 verifies the unchanged V3
// execution identity against the active C14 lineage.
func ValidateDomainVerdictExecutionIdentityV14(
	contract CaptureContractV14,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV14(contract),
		raw,
		"CSE3010",
		"V3",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"validator_executable_binding_sha256", identity.ValidatorExecutableBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

// ValidateDomainVerdictExecutionIdentityV15 verifies the unchanged V3
// execution identity against the active C15 lineage.
func ValidateDomainVerdictExecutionIdentityV15(
	contract CaptureContractV15,
	raw []byte,
) error {
	identity := contract.ExecutionIdentityV1()
	return validateExecutionIdentityProjectionV1(
		trustedCaptureContractV15(contract),
		raw,
		"CSE3010",
		"V3",
		[]executionIdentityProjectionRowV1{
			{"attempt_binding_sha256", identity.AttemptBindingSHA256},
			{"execution_generation_id", identity.ExecutionGenerationID},
			{"head_commit", identity.HeadCommitSHA256},
			{"source_tree_sha256", identity.SourceTreeSHA256},
			{"validator_executable_binding_sha256", identity.ValidatorExecutableBindingSHA256},
			{"control_seal_capture_contract_sha256", contract.SHA256},
		},
	)
}

type executionIdentityProjectionRowV1 struct {
	name string
	want [32]byte
}

func validateExecutionIdentityProjectionV1(
	trustedContract bool,
	raw []byte,
	code string,
	label string,
	rows []executionIdentityProjectionRowV1,
) error {
	if !trustedContract {
		return failure(code, "%s identity contract is not trusted", label)
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, maxCaptureContractBytesV6)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return failure(code, "%s identity projection is not exact canonical JSON", label)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return failure(code, "decode %s identity projection: %v", label, err)
	}
	if !bytes.Equal(root["dirty"], []byte("false")) {
		return failure(code, "%s dirty identity is not literal false", label)
	}
	for _, row := range rows {
		var text string
		if len(root[row.name]) == 0 || json.Unmarshal(root[row.name], &text) != nil {
			return failure(code, "%s identity field %s is absent or not text", label, row.name)
		}
		got, err := decodeDigestV6(text)
		if err != nil || got != row.want {
			return failure(code, "%s identity field %s differs from its contract", label, row.name)
		}
	}
	return nil
}

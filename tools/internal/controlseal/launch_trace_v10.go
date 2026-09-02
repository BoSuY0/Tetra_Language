package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

var bootstrapCapabilityPacketOrderV10 = []string{
	"CANDIDATE_CAPTURE_READY",
	"CONTROLLER_CAPTURE_READY_ACCEPTED",
	"CANDIDATE_PREPARE_WITH_ORDINALS_0_2",
	"WORKER_PREPARE_WITH_ORDINALS_3_8",
	"CANDIDATE_PREPARE_ACK",
	"WORKER_PREPARE_ACK",
	"CANDIDATE_COMMIT",
	"WORKER_COMMIT",
}

type launchContextReplayAuthorityV10 struct {
	contractLabel        string
	launchLabel          string
	schema               string
	candidate            ControlSealPreTraceLaunchContextV1
	worker               ControlSealPreTraceLaunchContextV1
	captureReadyCallsite [32]byte
}

func launchContextReplayAuthorityV14(
	contract CaptureContractV14,
) (launchContextReplayAuthorityV10, error) {
	candidate, worker, err := preTraceLaunchContextsV14(contract)
	callsite, callsiteOK := contract.Digest("capture_ready_callsite_sha256")
	if err != nil || !callsiteOK || digestIsZero(callsite) {
		return launchContextReplayAuthorityV10{}, failure(
			"CSE3009",
			"C14 launch-context authority is invalid: %v",
			err,
		)
	}
	return launchContextReplayAuthorityV10{
		contractLabel:        "C14",
		launchLabel:          "L10",
		schema:               "tetra.v1.control-seal-evidence-launch-receipt.v10",
		candidate:            candidate,
		worker:               worker,
		captureReadyCallsite: callsite,
	}, nil
}

func launchContextReplayAuthorityV15(
	contract CaptureContractV15,
) (launchContextReplayAuthorityV10, error) {
	candidate, worker, err := preTraceLaunchContextsV15(contract)
	callsite, callsiteOK := contract.Digest("capture_ready_callsite_sha256")
	if err != nil || !callsiteOK || digestIsZero(callsite) {
		return launchContextReplayAuthorityV10{}, failure(
			"CSE3009",
			"C15 launch-context authority is invalid: %v",
			err,
		)
	}
	return launchContextReplayAuthorityV10{
		contractLabel:        "C15",
		launchLabel:          "L13",
		schema:               "tetra.v1.control-seal-evidence-launch-receipt.v13",
		candidate:            candidate,
		worker:               worker,
		captureReadyCallsite: callsite,
	}, nil
}

func validateLaunchContextFieldsV14(
	contract CaptureContractV14,
	launchRaw []byte,
) error {
	authority, err := launchContextReplayAuthorityV14(contract)
	if err != nil {
		return err
	}
	return validateLaunchContextFieldsV10(authority, launchRaw)
}

func validateLaunchContextFieldsV15(
	contract CaptureContractV15,
	launchRaw []byte,
) error {
	authority, err := launchContextReplayAuthorityV15(contract)
	if err != nil {
		return err
	}
	return validateLaunchContextFieldsV10(authority, launchRaw)
}

func validateLaunchContextFieldsV10(
	authority launchContextReplayAuthorityV10,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure(
			"CSE3009",
			"%s launch receipt is not exact canonical JSON",
			authority.launchLabel,
		)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure(
			"CSE3009",
			"decode %s launch receipt: %v",
			authority.launchLabel,
			err,
		)
	}
	if launchStringV4(root, "schema") != authority.schema {
		return failure(
			"CSE3009",
			"old or malformed %s launch receipt schema",
			authority.launchLabel,
		)
	}
	candidateRaw, err := launchHexV4(
		root,
		"candidate_launch_context_hex",
		ControlSealPreTraceLaunchContextBytesV1,
	)
	if err != nil {
		return err
	}
	workerRaw, err := launchHexV4(
		root,
		"worker_launch_context_hex",
		ControlSealPreTraceLaunchContextBytesV1,
	)
	if err != nil {
		return err
	}
	candidate, err := ParseControlSealPreTraceLaunchContextV1(candidateRaw, TraceRoleCandidate)
	if err != nil ||
		ValidateControlSealPreTraceLaunchContextV1(candidate, authority.candidate) != nil {
		return failure(
			"CSE3009",
			"%s candidate context differs from %s",
			authority.launchLabel,
			authority.contractLabel,
		)
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(workerRaw, TraceRoleWorker)
	if err != nil ||
		ValidateControlSealPreTraceLaunchContextV1(worker, authority.worker) != nil {
		return failure(
			"CSE3009",
			"%s worker context differs from %s",
			authority.launchLabel,
			authority.contractLabel,
		)
	}
	candidateDigest, _ := candidate.DigestV1()
	workerDigest, _ := worker.DigestV1()
	pairDigest, _ := ControlSealPreTraceLaunchContextPairDigestV1(candidate, worker)
	if !launchDigestEqualsV5(root, "candidate_launch_context_sha256", candidateDigest) ||
		!launchDigestEqualsV5(root, "worker_launch_context_sha256", workerDigest) ||
		!launchDigestEqualsV5(root, "launch_context_pair_sha256", pairDigest) {
		return failure("CSE3009", "L10 launch-context digest drifted")
	}
	if !launchJSONEqualsV5(root, "launch_context_exchange_order", launchContextExchangeOrderV5) ||
		!launchJSONEqualsV5(root, "launch_context_rights_counts", []uint32{0, 0}) ||
		!launchJSONEqualsV5(root, "launch_context_credentials_cmsg_counts", []uint32{1, 1}) ||
		!launchJSONEqualsV5(root, "launch_context_receive_flags", []string{
			"MSG_CMSG_CLOEXEC", "MSG_CMSG_CLOEXEC",
		}) || !bytes.Equal(root["launch_context_retry_count"], []byte("0")) {
		return failure("CSE3009", "L10 launch-context packet shape drifted")
	}
	candidateContextSentNS, err := launchSemanticU64V4(
		root,
		"candidate_launch_context_sent_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	workerContextSentNS, err := launchSemanticU64V4(
		root,
		"worker_launch_context_sent_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	candidateHelloReceivedNS, err := launchSemanticU64V4(
		root,
		"candidate_trace_hello_received_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	workerHelloReceivedNS, err := launchSemanticU64V4(
		root,
		"worker_trace_hello_received_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	firstTraceRequestNS, err := launchSemanticU64V4(
		root,
		"candidate_trace_request_sent_monotonic_ns_u64",
	)
	if err != nil || !(candidateContextSentNS < workerContextSentNS &&
		workerContextSentNS < candidateHelloReceivedNS &&
		candidateHelloReceivedNS < workerHelloReceivedNS &&
		workerHelloReceivedNS <= firstTraceRequestNS) {
		return failure("CSE3009", "L10 launch-context monotonic order drifted")
	}
	candidateHelloRaw, err := launchHexV4(
		root,
		"candidate_trace_hello_hex",
		ProtectedTraceHelloBytesV1,
	)
	if err != nil {
		return err
	}
	workerHelloRaw, err := launchHexV4(
		root,
		"worker_trace_hello_hex",
		ProtectedTraceHelloBytesV1,
	)
	if err != nil {
		return err
	}
	wantCandidateHello, _ := ProtectedTraceHelloFromLaunchContextV1(candidate)
	wantWorkerHello, _ := ProtectedTraceHelloFromLaunchContextV1(worker)
	candidateHelloDigest := sha256.Sum256(candidateHelloRaw)
	workerHelloDigest := sha256.Sum256(workerHelloRaw)
	if !bytes.Equal(candidateHelloRaw, wantCandidateHello[:]) ||
		!bytes.Equal(workerHelloRaw, wantWorkerHello[:]) ||
		!launchDigestEqualsV5(root, "candidate_trace_hello_sha256", candidateHelloDigest) ||
		!launchDigestEqualsV5(root, "worker_trace_hello_sha256", workerHelloDigest) {
		return failure("CSE3009", "L10 Hello bytes or digest drifted")
	}
	candidateCredential, err := launchCredentialV4(root, "candidate_trace_hello_credential")
	if err != nil {
		return err
	}
	workerCredential, err := launchCredentialV4(root, "worker_trace_hello_credential")
	if err != nil || candidateCredential.PID == workerCredential.PID {
		return failure("CSE3009", "L10 Hello credential drifted")
	}
	callsite, err := launchDigestV4(root, "capture_ready_callsite_sha256")
	if err != nil || callsite != authority.captureReadyCallsite ||
		candidate.CaptureReadyCallsiteSHA256 != callsite {
		return failure(
			"CSE3009",
			"%s CaptureReady callsite differs from %s context",
			authority.launchLabel,
			authority.contractLabel,
		)
	}
	candidateRequestRaw, err := launchHexV4(
		root,
		"trace_request_candidate_hex",
		TraceRequestBytesV1,
	)
	if err != nil {
		return err
	}
	workerRequestRaw, err := launchHexV4(
		root,
		"trace_request_worker_hex",
		TraceRequestBytesV1,
	)
	if err != nil {
		return err
	}
	var candidateRequest [TraceRequestBytesV1]byte
	var workerRequest [TraceRequestBytesV1]byte
	copy(candidateRequest[:], candidateRequestRaw)
	copy(workerRequest[:], workerRequestRaw)
	candidateFacts, candidateErr := parseTraceRequestV1(candidateRequest)
	workerFacts, workerErr := parseTraceRequestV1(workerRequest)
	if candidateErr != nil || workerErr != nil ||
		candidateFacts.TraceHelloSHA256 != candidateHelloDigest ||
		workerFacts.TraceHelloSHA256 != workerHelloDigest {
		return failure("CSE3009", "L10 Hello digest differs from signed trace requests")
	}
	return nil
}

type bootstrapResourceLaunchAuthorityV10 struct {
	trusted               bool
	complete              bool
	contractLabel         string
	launchLabel           string
	schema                string
	contractSHA256        [32]byte
	identity              ExecutionIdentityV1
	controllerIdentity    [32]byte
	candidateELFSHA256    [32]byte
	rtmLinkEvidenceSHA256 [32]byte
}

func bootstrapResourceLaunchAuthorityV14(
	contract CaptureContractV14,
) bootstrapResourceLaunchAuthorityV10 {
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	candidateELF, candidateOK := contract.Digest("candidate_elf_sha256")
	rtmLinkEvidence, rtmOK := contract.Digest("rtm_link_evidence_sha256")
	return bootstrapResourceLaunchAuthorityV10{
		trusted:               trustedCaptureContractV14(contract),
		complete:              controllerOK && candidateOK && rtmOK,
		contractLabel:         "C14",
		launchLabel:           "L10",
		schema:                "tetra.v1.control-seal-evidence-launch-receipt.v10",
		contractSHA256:        contract.SHA256,
		identity:              contract.ExecutionIdentityV1(),
		controllerIdentity:    controllerIdentity,
		candidateELFSHA256:    candidateELF,
		rtmLinkEvidenceSHA256: rtmLinkEvidence,
	}
}

func bootstrapResourceLaunchAuthorityV15(
	contract CaptureContractV15,
) bootstrapResourceLaunchAuthorityV10 {
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	candidateELF, candidateOK := contract.Digest("candidate_elf_sha256")
	rtmLinkEvidence, rtmOK := contract.Digest("rtm_link_evidence_sha256")
	return bootstrapResourceLaunchAuthorityV10{
		trusted:               trustedCaptureContractV15(contract),
		complete:              controllerOK && candidateOK && rtmOK,
		contractLabel:         "C15",
		launchLabel:           "L13",
		schema:                "tetra.v1.control-seal-evidence-launch-receipt.v13",
		contractSHA256:        contract.SHA256,
		identity:              contract.ExecutionIdentityV1(),
		controllerIdentity:    controllerIdentity,
		candidateELFSHA256:    candidateELF,
		rtmLinkEvidenceSHA256: rtmLinkEvidence,
	}
}

// BootstrapResourceLaunchFieldsV13 renders the exact C15 envelope and
// resource receipt only after their independent closure replays.
func BootstrapResourceLaunchFieldsV13(
	contract CaptureContractV15,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	receipt ControlSealBootstrapResourceReceiptV1,
) (map[string]any, error) {
	authority := bootstrapResourceLaunchAuthorityV15(contract)
	if err := validateBootstrapResourceAuthorityV10(authority, envelope, receipt); err != nil {
		return nil, err
	}
	envelopeWire, err := envelope.MarshalBinary()
	if err != nil {
		return nil, err
	}
	receiptWire, err := receipt.MarshalBinary()
	if err != nil {
		return nil, err
	}
	receiptSHA256, err := receipt.DigestV1()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"bootstrap_capability_envelope_hex": hex.EncodeToString(envelopeWire),
		"bootstrap_resource_receipt_hex":    hex.EncodeToString(receiptWire),
		"bootstrap_resource_receipt_sha256": hexDigestTextV4(receiptSHA256),
		"bootstrap_resource_replay_profile": bootstrapResourceReplayProfileV10(),
	}, nil
}

// ValidateBootstrapResourceLaunchFieldsV10 parses the receipt before the
// envelope, replays all C14 digests, and verifies every L10 equality field.
func ValidateBootstrapResourceLaunchFieldsV10(
	contract CaptureContractV14,
	launchRaw []byte,
) error {
	return validateBootstrapResourceLaunchFieldsV10(
		bootstrapResourceLaunchAuthorityV14(contract),
		launchRaw,
	)
}

// ValidateBootstrapResourceLaunchFieldsV13 parses the receipt before the
// envelope, replays all C15 digests, and verifies every L13 equality field.
func ValidateBootstrapResourceLaunchFieldsV13(
	contract CaptureContractV15,
	launchRaw []byte,
) error {
	return validateBootstrapResourceLaunchFieldsV10(
		bootstrapResourceLaunchAuthorityV15(contract),
		launchRaw,
	)
}

func validateBootstrapResourceLaunchFieldsV10(
	authority bootstrapResourceLaunchAuthorityV10,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure(
			"CSE3009",
			"%s bootstrap resource receipt is not exact canonical JSON",
			authority.launchLabel,
		)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure(
			"CSE3009",
			"decode %s bootstrap resource receipt: %v",
			authority.launchLabel,
			err,
		)
	}
	if launchStringV4(root, "schema") != authority.schema ||
		!authority.trusted || !authority.complete {
		return failure(
			"CSE3009",
			"old or malformed %s bootstrap resource authority",
			authority.launchLabel,
		)
	}
	receiptWire, err := launchHexV4(
		root,
		"bootstrap_resource_receipt_hex",
		ControlSealBootstrapResourceReceiptBytesV1,
	)
	if err != nil {
		return err
	}
	receipt, err := ParseControlSealBootstrapResourceReceiptV1(receiptWire)
	if err != nil {
		return failure("CSE3009", "parse L10 bootstrap resource receipt: %v", err)
	}
	envelopeWire, err := launchHexV4(
		root,
		"bootstrap_capability_envelope_hex",
		ControlSealBootstrapEnvelopeBytesV1,
	)
	if err != nil {
		return err
	}
	envelope, err := ParseControlSealBootstrapCapabilityEnvelopeV1(envelopeWire)
	if err != nil {
		return failure("CSE3009", "parse L10 bootstrap envelope: %v", err)
	}
	if err := validateBootstrapResourceAuthorityV10(authority, envelope, receipt); err != nil {
		return failure(
			"CSE3009",
			"replay %s bootstrap resource closure: %v",
			authority.launchLabel,
			err,
		)
	}
	receiptSHA256, err := receipt.DigestV1()
	if err != nil || !launchDigestEqualsV5(
		root,
		"bootstrap_resource_receipt_sha256",
		receiptSHA256,
	) {
		return failure("CSE3009", "L10 bootstrap resource receipt digest drifted")
	}
	profileRaw, err := json.Marshal(bootstrapResourceReplayProfileV10())
	if err != nil || !bytes.Equal(root["bootstrap_resource_replay_profile"], profileRaw) {
		return failure("CSE3009", "L10 bootstrap resource replay profile drifted")
	}
	if err := validateBootstrapResourceEqualityFieldsV10(
		root,
		authority,
		envelope,
		receipt,
	); err != nil {
		return err
	}
	return nil
}

func validateBootstrapResourceAuthorityV10(
	authority bootstrapResourceLaunchAuthorityV10,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	receipt ControlSealBootstrapResourceReceiptV1,
) error {
	if !authority.trusted || !authority.complete {
		return failure(
			"CSE3002",
			"%s bootstrap resource contract is not trusted",
			authority.contractLabel,
		)
	}
	identity := authority.identity
	if envelope.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		envelope.ExecutionGenerationID != identity.ExecutionGenerationID ||
		envelope.HeadCommitSHA256 != identity.HeadCommitSHA256 ||
		envelope.SourceTreeSHA256 != identity.SourceTreeSHA256 ||
		envelope.CaptureContractSHA256 != authority.contractSHA256 ||
		envelope.ControllerIdentitySHA256 != authority.controllerIdentity {
		return failure(
			"CSE3002",
			"bootstrap resource authority differs from %s",
			authority.contractLabel,
		)
	}
	if err := ValidateControlSealBootstrapResourceClosureV1(
		receipt,
		envelope,
		authority.candidateELFSHA256,
		authority.rtmLinkEvidenceSHA256,
	); err != nil {
		return err
	}
	return nil
}

func validateBootstrapResourceEqualityFieldsV10(
	root map[string]json.RawMessage,
	authority bootstrapResourceLaunchAuthorityV10,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	receipt ControlSealBootstrapResourceReceiptV1,
) error {
	identity := authority.identity
	digests := []struct {
		name string
		want [32]byte
	}{
		{"attempt_binding_sha256", identity.AttemptBindingSHA256},
		{"execution_generation_id", identity.ExecutionGenerationID},
		{"head_commit", identity.HeadCommitSHA256},
		{"source_tree_sha256", identity.SourceTreeSHA256},
		{"capture_contract_sha256", authority.contractSHA256},
		{"candidate_trace_receipt_sha256", envelope.CandidateTraceReceiptSHA256},
		{"worker_trace_receipt_sha256", envelope.WorkerTraceReceiptSHA256},
		{"trace_receipt_pair_sha256", envelope.TraceReceiptPairSHA256},
		{"capture_ready_sha256", envelope.CaptureReadySHA256},
		{"capture_ready_accepted_sha256", receipt.CaptureReadyAcceptedSHA256},
		{"bootstrap_capability_envelope_sha256", receipt.BootstrapEnvelopeSHA256},
		{"bootstrap_capability_descriptor_table_sha256", receipt.DescriptorTableSHA256},
		{"controller_identity_sha256", envelope.ControllerIdentitySHA256},
		{"capture_worker_identity_sha256", envelope.WorkerIdentitySHA256},
		{"candidate_identity_sha256", envelope.CandidateIdentitySHA256},
		{"proc_binding_sha256", receipt.ProcBindingSHA256},
		{"proc_transfer_channel_pair_sha256", receipt.ProcTransferChannelPairSHA256},
	}
	for _, row := range digests {
		if !launchDigestEqualsV5(root, row.name, row.want) {
			return failure("CSE3009", "L10 equality field %s drifted", row.name)
		}
	}
	acceptedSentNS, err := launchSemanticU64V4(
		root,
		"capture_ready_accepted_sent_monotonic_ns_u64",
	)
	if err != nil || acceptedSentNS != receipt.ReadyAcceptedSentMonotonicNS {
		return failure("CSE3009", "L10 ReadyAccepted time equality drifted")
	}
	deadlineNS, err := launchSemanticU64V4(root, "terminal_deadline_monotonic_ns_u64")
	if err != nil || deadlineNS != envelope.TerminalDeadlineMonotonicNS {
		return failure("CSE3009", "L10 terminal deadline equality drifted")
	}
	if !bytes.Equal(root["pre_envelope_sensitive_rights_count"], []byte("0")) ||
		launchStringV4(root, "capability_release_stage") != "AFTER_CAPTURE_READY_ACCEPTED" {
		return failure("CSE3009", "L10 post-Ready resource boundary drifted")
	}
	wantIdentities := make([]string, len(envelope.Rows))
	for index, row := range envelope.Rows {
		wantIdentities[index] = hex.EncodeToString(row.ObjectIdentitySHA256[:])
	}
	if !launchJSONEqualsV5(root, "bootstrap_capability_identity_sha256s", wantIdentities) {
		return failure("CSE3009", "L10 bootstrap object identity equality drifted")
	}
	return nil
}

func bootstrapResourceReplayProfileV10() map[string]any {
	return map[string]any{
		"name":                    "ControlSealBootstrapResourceReplayV1",
		"abi":                     1,
		"resource_receipt_source": "EXACT_1536_BYTES_FROM_HEX",
		"envelope_source":         "EXACT_2048_BYTES_FROM_HEX",
		"proc_binding_source":     "RECOMPUTED_FROM_RESOURCE_RECEIPT_AND_ROW1",
		"channel_pair_source":     "RECOMPUTED_FROM_RESOURCE_RECEIPT",
		"object_identity_source":  "RECOMPUTED_FROM_EXACT_ROW_AND_FIXED_EXTENSION",
		"static_content_source":   "C11_DESCRIPTOR_ONLY_STATIC_CLOSURE",
		"self_reported_extension": "FORBIDDEN",
		"replay_order": []string{
			"PARSE_RESOURCE_RECEIPT",
			"PARSE_BOOTSTRAP_ENVELOPE",
			"RECOMPUTE_PROC_BINDING",
			"RECOMPUTE_CHANNEL_PAIR",
			"RECOMPUTE_NINE_OBJECT_IDENTITIES",
			"RECOMPUTE_DESCRIPTOR_TABLE",
			"RECOMPUTE_ENVELOPE",
			"RECOMPUTE_RESOURCE_RECEIPT_DIGEST",
			"REPLAY_L7_EQUALITY_FIELDS",
		},
	}
}

type bootstrapReservationLaunchAuthorityV10 struct {
	trusted               bool
	complete              bool
	contractLabel         string
	launchLabel           string
	schema                string
	identity              ExecutionIdentityV1
	controllerIdentity    [32]byte
	candidatePolicySHA256 [32]byte
	validateRuntimeInputs func(RuntimeInputBytesV14) error
}

func bootstrapReservationLaunchAuthorityV14(
	contract CaptureContractV14,
) bootstrapReservationLaunchAuthorityV10 {
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	candidatePolicy, policyOK := contract.Digest("candidate_seccomp_profile_sha256")
	return bootstrapReservationLaunchAuthorityV10{
		trusted:               trustedCaptureContractV14(contract),
		complete:              controllerOK && policyOK,
		contractLabel:         "C14",
		launchLabel:           "L10",
		schema:                "tetra.v1.control-seal-evidence-launch-receipt.v10",
		identity:              contract.ExecutionIdentityV1(),
		controllerIdentity:    controllerIdentity,
		candidatePolicySHA256: candidatePolicy,
		validateRuntimeInputs: func(inputs RuntimeInputBytesV14) error {
			return validateRuntimeInputDigestsV14(contract, inputs)
		},
	}
}

func bootstrapReservationLaunchAuthorityV15(
	contract CaptureContractV15,
) bootstrapReservationLaunchAuthorityV10 {
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	candidatePolicy, policyOK := contract.Digest("candidate_seccomp_profile_sha256")
	return bootstrapReservationLaunchAuthorityV10{
		trusted:               trustedCaptureContractV15(contract),
		complete:              controllerOK && policyOK,
		contractLabel:         "C15",
		launchLabel:           "L13",
		schema:                "tetra.v1.control-seal-evidence-launch-receipt.v13",
		identity:              contract.ExecutionIdentityV1(),
		controllerIdentity:    controllerIdentity,
		candidatePolicySHA256: candidatePolicy,
		validateRuntimeInputs: func(inputs RuntimeInputBytesV14) error {
			return validateRuntimeInputDigestsV15(contract, inputs)
		},
	}
}

// ValidateBootstrapReservationLaunchFieldsV10 independently reconstructs the
// C14 reservation, exact controller readback, and post-COMMIT adoption.
func ValidateBootstrapReservationLaunchFieldsV10(
	contract CaptureContractV14,
	inputs RuntimeInputBytesV14,
	launchRaw []byte,
) error {
	return validateBootstrapReservationLaunchFieldsV10(
		bootstrapReservationLaunchAuthorityV14(contract),
		inputs,
		launchRaw,
	)
}

// ValidateBootstrapReservationLaunchFieldsV13 independently reconstructs the
// C15 reservation, exact controller readback, and post-COMMIT adoption.
func ValidateBootstrapReservationLaunchFieldsV13(
	contract CaptureContractV15,
	inputs RuntimeInputBytesV15,
	launchRaw []byte,
) error {
	return validateBootstrapReservationLaunchFieldsV10(
		bootstrapReservationLaunchAuthorityV15(contract),
		inputs,
		launchRaw,
	)
}

func validateBootstrapReservationLaunchFieldsV10(
	authority bootstrapReservationLaunchAuthorityV10,
	inputs RuntimeInputBytesV14,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure(
			"CSE3009",
			"%s bootstrap reservation receipt is not exact canonical JSON",
			authority.launchLabel,
		)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure(
			"CSE3009",
			"decode %s bootstrap reservation receipt: %v",
			authority.launchLabel,
			err,
		)
	}
	if launchStringV4(root, "schema") != authority.schema ||
		!authority.trusted || !authority.complete || authority.validateRuntimeInputs == nil {
		return failure(
			"CSE3009",
			"old or malformed %s/%s bootstrap reservation authority",
			authority.contractLabel,
			authority.launchLabel,
		)
	}
	if err := authority.validateRuntimeInputs(inputs); err != nil {
		return failure(
			"CSE3009",
			"replay %s runtime-input closure: %v",
			authority.contractLabel,
			err,
		)
	}
	closure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		return failure("CSE3009", "replay C14 static seccomp closure: %v", err)
	}
	profileRaw, err := json.Marshal(bootstrapReservationReplayProfileV10())
	if err != nil || !bytes.Equal(root["bootstrap_reservation_replay_profile"], profileRaw) {
		return failure("CSE3009", "L10 bootstrap reservation replay profile drifted")
	}
	if !launchJSONEqualsV5(
		root,
		"bootstrap_capability_packet_order",
		bootstrapCapabilityPacketOrderV10,
	) || launchStringV4(
		root,
		"bootstrap_capability_transaction_status",
	) != "READY_ACCEPTED_BOTH_PREPARED_BOTH_COMMITTED" ||
		!bytes.Equal(root["candidate_receipt_sealed_before_proc_open"], []byte("true")) ||
		!bytes.Equal(root["candidate_control_channel_closed_before_receipt_use"], []byte("true")) {
		return failure("CSE3009", "L10 bootstrap transaction boundary drifted")
	}

	readbackWire, err := launchHexV4(
		root,
		"candidate_receipt_seal_readback_hex",
		ControlSealReceiptSealReadbackBytesV2,
	)
	if err != nil {
		return err
	}
	readback, err := ParseControlSealReceiptSealReadbackV2(readbackWire)
	if err != nil {
		return failure("CSE3009", "parse L10 receipt seal readback: %v", err)
	}
	readbackSHA256, err := readback.DigestV2()
	if err != nil || !launchDigestEqualsV5(
		root,
		"candidate_receipt_seal_readback_sha256",
		readbackSHA256,
	) {
		return failure("CSE3009", "L10 receipt seal readback digest drifted")
	}
	if err := ValidateControlSealReceiptReadbackCallsitesV1(
		closure,
		inputs,
		readback,
	); err != nil {
		return failure("CSE3009", "replay L10 controller callsites: %v", err)
	}

	identity := authority.identity
	manifestSHA256 := sha256.Sum256(inputs.CallsiteManifest)
	if readback.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		readback.ExecutionGenerationID != identity.ExecutionGenerationID ||
		readback.ControllerIdentitySHA256 != authority.controllerIdentity ||
		readback.C7R2ProgramSHA256 != closure.FinalProgramSHA256["C7_R2"] ||
		readback.TerminalCallsiteManifestSHA256 != manifestSHA256 {
		return failure("CSE3009", "L10 receipt seal readback authority differs from C14")
	}
	procBindingReceivedNS, err := launchSemanticU64V4(
		root,
		"proc_binding_received_monotonic_ns_u64",
	)
	if err != nil || readback.ObservationCompletedNS >= procBindingReceivedNS {
		return failure("CSE3009", "L10 receipt readback did not precede candidate proc use")
	}

	candidateDigests, err := ControlSealCandidateSinkCallsiteDigestsV1(closure, inputs)
	if err != nil {
		return failure("CSE3009", "replay L10 candidate callsites: %v", err)
	}
	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          identity.AttemptBindingSHA256,
		ExecutionGenerationID:         identity.ExecutionGenerationID,
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               9,
		PrePrepareFcntlCallsiteSHA256: candidateDigests[0],
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil || readback.PrivateSinkReservationSHA256 != reservationSHA256 ||
		!launchDigestEqualsV5(
			root,
			"candidate_private_sink_reservation_sha256",
			reservationSHA256,
		) {
		return failure("CSE3009", "L10 candidate private sink reservation drifted")
	}
	adoption := CandidateReceiptSinkAdoptionV2{
		AttemptBindingSHA256:         identity.AttemptBindingSHA256,
		ExecutionGenerationID:        identity.ExecutionGenerationID,
		PrivateSinkReservationSHA256: reservationSHA256,
		BootstrapCommitSHA256:        readback.BootstrapCommitSHA256,
		SinkObjectIdentitySHA256:     readback.SinkObjectIdentitySHA256,
		ReceiptSealReadbackSHA256:    readbackSHA256,
		CandidateProgramSHA256:       closure.FinalProgramSHA256["C5_R2"],
		PreDup3FcntlCallsiteSHA256:   candidateDigests[1],
		Dup3CallsiteSHA256:           candidateDigests[2],
		CloseSourceCallsiteSHA256:    candidateDigests[3],
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	if err := ValidateControlSealCandidateSinkCallsitesV1(
		closure,
		inputs,
		reservation,
		adoption,
	); err != nil {
		return failure("CSE3009", "replay L10 candidate adoption callsites: %v", err)
	}
	adoptionSHA256, err := adoption.DigestV2()
	if err != nil || !launchDigestEqualsV5(
		root,
		"candidate_receipt_sink_adoption_sha256",
		adoptionSHA256,
	) {
		return failure("CSE3009", "L10 candidate receipt sink adoption drifted")
	}

	commit, commitErr := launchDigestV4(root, "bootstrap_capability_commit_sha256")
	policy, policyErr := launchDigestV4(root, "candidate_seccomp_profile_sha256")
	manifest, manifestErr := launchDigestV4(root, "terminal_callsite_manifest_sha256")
	if commitErr != nil || policyErr != nil || manifestErr != nil ||
		commit != readback.BootstrapCommitSHA256 ||
		policy != authority.candidatePolicySHA256 ||
		manifest != manifestSHA256 {
		return failure("CSE3009", "L10 candidate static or COMMIT equality drifted")
	}
	var identities []string
	if json.Unmarshal(root["bootstrap_capability_identity_sha256s"], &identities) != nil ||
		len(identities) != ControlSealDescriptorRowCountV1 {
		return failure("CSE3009", "L10 bootstrap capability identities are malformed")
	}
	for index, text := range identities {
		value, decodeErr := decodeDigestV6(text)
		if decodeErr != nil || digestIsZero(value) || hex.EncodeToString(value[:]) != text {
			return failure("CSE3009", "L10 bootstrap capability identity %d is invalid", index)
		}
		if index == 0 && value != readback.SinkObjectIdentitySHA256 {
			return failure("CSE3009", "L10 candidate sink identity differs from readback")
		}
	}
	return nil
}

func bootstrapReservationReplayProfileV10() map[string]any {
	return map[string]any{
		"name":                                         "ControlSealBootstrapReservationReplayV4",
		"abi":                                          4,
		"prepare_digest_field":                         "candidate_private_sink_reservation_sha256",
		"prepare_digest_profile":                       "CandidatePrivateSinkReservationV2",
		"prepare_boundary":                             "BEFORE_CANDIDATE_PREPARE_ACK",
		"prepare_observation":                          "PRE_PREPARE_FD199_EBADF_ONLY",
		"post_commit_digest_field":                     "candidate_receipt_sink_adoption_sha256",
		"post_commit_digest_profile":                   "CandidateReceiptSinkAdoptionV2",
		"post_commit_boundary":                         "AFTER_CONTROLLER_RO_RECEIPT_SEAL_READBACK_V2",
		"post_commit_proof_source":                     "EXACT_C5_R2_CONTROL_FLOW_PLUS_EXACT_C7_R2_RECEIPT_READBACK_V2",
		"receipt_readback_record_field":                "candidate_receipt_seal_readback_hex",
		"receipt_readback_digest_field":                "candidate_receipt_seal_readback_sha256",
		"receipt_readback_digest_profile":              "ControlSealReceiptSealReadbackV2",
		"receipt_readback_source":                      "EXACT_768_BYTES_FROM_HEX",
		"receipt_readback_callsite_binding_profile":    "ControlSealReceiptReadbackCallsiteBindingV1",
		"receipt_readback_callsite_source":             "EXACT_C14_RUNTIME_INPUT_CLOSURE",
		"candidate_sink_callsite_binding_profile":      "ControlSealCandidateSinkCallsiteBindingV1",
		"candidate_sink_callsite_source":               "EXACT_C14_RUNTIME_INPUT_CLOSURE",
		"candidate_sink_shared_fcntl_invocation_count": 2,
		"candidate_sink_callsite_replay_order": []string{
			"VALIDATE_EXACT_C14_RUNTIME_INPUT_CLOSURE",
			"RESOLVE_THREE_FIXED_CANDIDATE_MANIFEST_CALLSITE_ROWS",
			"RECOMPUTE_C5_R2_PROGRAM_AND_TERMINAL_MANIFEST_DIGESTS",
			"RECOMPUTE_FOUR_LOGICAL_CANDIDATE_CALLSITE_BINDING_V1_DIGESTS",
			"RECOMPUTE_CANDIDATE_PRIVATE_SINK_RESERVATION_V2",
			"COMPARE_PRE_PREPARE_RESERVATION_DIGEST",
			"REQUIRE_SECOND_SHARED_FCNTL_INVOCATION_AFTER_BOTH_COMMITS",
			"REQUIRE_SHARED_FCNTL_IMMEDIATELY_BEFORE_FIXED_DUP3",
		},
		"receipt_readback_boundary": "AFTER_BOTH_COMMIT_SENDS_BEFORE_FIRST_CANDIDATE_PROC_OPEN",
		"receipt_readback_replay_order": []string{
			"PARSE_EXACT_READBACK_V2",
			"VALIDATE_EXACT_C14_RUNTIME_INPUT_CLOSURE",
			"RESOLVE_FOUR_FIXED_CONTROLLER_MANIFEST_CALLSITE_ROWS",
			"RECOMPUTE_C7_R2_PROGRAM_AND_TERMINAL_MANIFEST_DIGESTS",
			"RECOMPUTE_FOUR_CALLSITE_BINDING_V1_DIGESTS",
			"COMPARE_FOUR_EXACT_READBACK_CALLSITE_FIELDS",
			"RECOMPUTE_ROW0_OBJECT_AND_MONITOR_STAT_EQUALITY",
			"PARSE_EXACT_RUNTIME_RECEIPT160",
			"RECOMPUTE_RUNTIME_RECEIPT_SHA256",
			"RECOMPUTE_READBACK_V2_SHA256",
			"RECOMPUTE_CANDIDATE_RECEIPT_SINK_ADOPTION_V2",
			"REPLAY_L10_EQUALITY_FIELDS",
		},
		"causal_order": []string{
			"PRE_PREPARE_FD199_EBADF",
			"CANDIDATE_PREPARE_ACK",
			"WORKER_PREPARE_ACK",
			"CANDIDATE_COMMIT",
			"WORKER_COMMIT",
			"PRE_DUP3_FD199_EBADF",
			"DUP3_198_TO_199_O_CLOEXEC",
			"CLOSE_198",
			"RUNTIME_RECEIPT_WRITE_AND_SEAL",
			"CONTROLLER_RO_RECEIPT_SEAL_READBACK_V2",
			"CANDIDATE_RECEIPT_SINK_ADOPTION_V2_DIGEST",
		},
		"prepare_digest_future_observation":        "FORBIDDEN",
		"self_reported_stat_digest":                "FORBIDDEN",
		"digest_only_readback":                     "FORBIDDEN",
		"digest_only_callsite_binding":             "FORBIDDEN",
		"producer_resolved_callsite_row":           "FORBIDDEN",
		"digest_only_candidate_callsite_binding":   "FORBIDDEN",
		"producer_resolved_candidate_callsite_row": "FORBIDDEN",
		"generic_candidate_callsite_binding":       "FORBIDDEN",
		"use_before_commit":                        "FORBIDDEN",
		"wire_change":                              "NONE",
	}
}

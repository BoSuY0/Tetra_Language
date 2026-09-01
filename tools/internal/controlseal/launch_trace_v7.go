package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

// TraceLaunchContextFieldsV7 renders the pre-trace packet fields from the
// successful C11 controller exchange.
func TraceLaunchContextFieldsV7(
	contract CaptureContractV11,
	result ProtectedTraceBootstrapResultV11,
) (map[string]any, error) {
	candidate, worker, err := validateLaunchContextResultV7(contract, result)
	if err != nil {
		return nil, err
	}
	candidateDigest, err := candidate.DigestV1()
	if err != nil {
		return nil, err
	}
	workerDigest, err := worker.DigestV1()
	if err != nil {
		return nil, err
	}
	pairDigest, err := ControlSealPreTraceLaunchContextPairDigestV1(candidate, worker)
	if err != nil {
		return nil, err
	}
	candidateHelloDigest := sha256.Sum256(result.CandidateHello[:])
	workerHelloDigest := sha256.Sum256(result.WorkerHello[:])
	candidateCredential := result.CandidateHelloObservation.Credentials[0]
	workerCredential := result.WorkerHelloObservation.Credentials[0]
	return map[string]any{
		"candidate_launch_context_hex":    hex.EncodeToString(result.CandidateLaunchContext[:]),
		"candidate_launch_context_sha256": hexDigestTextV4(candidateDigest),
		"worker_launch_context_hex":       hex.EncodeToString(result.WorkerLaunchContext[:]),
		"worker_launch_context_sha256":    hexDigestTextV4(workerDigest),
		"launch_context_pair_sha256":      hexDigestTextV4(pairDigest),
		"launch_context_exchange_order": append(
			[]string(nil),
			launchContextExchangeOrderV5...,
		),
		"launch_context_rights_counts":           []uint32{0, 0},
		"launch_context_credentials_cmsg_counts": []uint32{1, 1},
		"launch_context_receive_flags": []string{
			"MSG_CMSG_CLOEXEC",
			"MSG_CMSG_CLOEXEC",
		},
		"candidate_launch_context_sent_monotonic_ns_u64": strconv.FormatUint(
			result.CandidateLaunchContextSentNS,
			10,
		),
		"candidate_trace_hello_received_monotonic_ns_u64": strconv.FormatUint(
			result.CandidateHelloReceivedNS,
			10,
		),
		"worker_launch_context_sent_monotonic_ns_u64": strconv.FormatUint(
			result.WorkerLaunchContextSentNS,
			10,
		),
		"worker_trace_hello_received_monotonic_ns_u64": strconv.FormatUint(
			result.WorkerHelloReceivedNS,
			10,
		),
		"launch_context_retry_count":           0,
		"candidate_trace_hello_hex":            hex.EncodeToString(result.CandidateHello[:]),
		"candidate_trace_hello_sha256":         hexDigestTextV4(candidateHelloDigest),
		"worker_trace_hello_hex":               hex.EncodeToString(result.WorkerHello[:]),
		"worker_trace_hello_sha256":            hexDigestTextV4(workerHelloDigest),
		"candidate_trace_hello_credential_pid": candidateCredential.PID,
		"candidate_trace_hello_credential_uid": candidateCredential.UID,
		"candidate_trace_hello_credential_gid": candidateCredential.GID,
		"worker_trace_hello_credential_pid":    workerCredential.PID,
		"worker_trace_hello_credential_uid":    workerCredential.UID,
		"worker_trace_hello_credential_gid":    workerCredential.GID,
	}, nil
}

func validateLaunchContextResultV7(
	contract CaptureContractV11,
	result ProtectedTraceBootstrapResultV11,
) (ControlSealPreTraceLaunchContextV1, ControlSealPreTraceLaunchContextV1, error) {
	wantCandidate, wantWorker, err := preTraceLaunchContextsV11(contract)
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			err
	}
	candidate, err := ParseControlSealPreTraceLaunchContextV1(
		result.CandidateLaunchContext[:],
		TraceRoleCandidate,
	)
	if err != nil ||
		ValidateControlSealPreTraceLaunchContextV1(candidate, wantCandidate) != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L7 candidate launch context differs from C11")
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(
		result.WorkerLaunchContext[:],
		TraceRoleWorker,
	)
	if err != nil ||
		ValidateControlSealPreTraceLaunchContextV1(worker, wantWorker) != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L7 worker launch context differs from C11")
	}
	wantCandidateHello, err := ProtectedTraceHelloFromLaunchContextV1(candidate)
	if err != nil || result.CandidateHello != wantCandidateHello {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L7 candidate Hello differs from its context")
	}
	wantWorkerHello, err := ProtectedTraceHelloFromLaunchContextV1(worker)
	if err != nil || result.WorkerHello != wantWorkerHello {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L7 worker Hello differs from its context")
	}
	if !validLaunchHelloObservationV5(result.CandidateHelloObservation) ||
		!validLaunchHelloObservationV5(result.WorkerHelloObservation) ||
		result.CandidateHelloObservation.Credentials[0].PID ==
			result.WorkerHelloObservation.Credentials[0].PID {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L7 Hello credential observation is invalid")
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS &&
		result.WorkerHelloReceivedNS <= result.Transcript.Exchange.Candidate.RequestSentNS) {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L7 context and Hello time order drifted")
	}
	exchangeInput := TraceAuthorityExchangeInputV11{
		Contract:                     contract,
		AttemptBindingSHA256:         candidate.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    sha256.Sum256(result.CandidateHello[:]),
		WorkerTraceHelloSHA256:       sha256.Sum256(result.WorkerHello[:]),
		CandidatePIDFDIdentitySHA256: result.CandidateProcessIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    result.WorkerProcessIdentitySHA256,
	}
	if err := validateProtectedTraceBootstrapTranscriptV11(
		contract,
		exchangeInput,
		result.Transcript,
	); err != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure(
				"CSE3009",
				"L7 trace transcript differs from its context exchange: %v",
				err,
			)
	}
	return candidate, worker, nil
}

func validateLaunchContextFieldsV7(
	contract CaptureContractV11,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L7 launch receipt is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L7 launch receipt: %v", err)
	}
	if launchStringV4(root, "schema") != "tetra.v1.control-seal-evidence-launch-receipt.v7" {
		return failure("CSE3009", "old or malformed L7 launch receipt schema")
	}
	wantCandidate, wantWorker, err := preTraceLaunchContextsV11(contract)
	if err != nil {
		return failure("CSE3009", "C11 launch-context authority is invalid: %v", err)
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
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(candidate, wantCandidate) != nil {
		return failure("CSE3009", "L7 candidate context differs from C11")
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(workerRaw, TraceRoleWorker)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(worker, wantWorker) != nil {
		return failure("CSE3009", "L7 worker context differs from C11")
	}
	candidateDigest, _ := candidate.DigestV1()
	workerDigest, _ := worker.DigestV1()
	pairDigest, _ := ControlSealPreTraceLaunchContextPairDigestV1(candidate, worker)
	if !launchDigestEqualsV5(root, "candidate_launch_context_sha256", candidateDigest) ||
		!launchDigestEqualsV5(root, "worker_launch_context_sha256", workerDigest) ||
		!launchDigestEqualsV5(root, "launch_context_pair_sha256", pairDigest) {
		return failure("CSE3009", "L7 launch-context digest drifted")
	}
	if !launchJSONEqualsV5(root, "launch_context_exchange_order", launchContextExchangeOrderV5) ||
		!launchJSONEqualsV5(root, "launch_context_rights_counts", []uint32{0, 0}) ||
		!launchJSONEqualsV5(root, "launch_context_credentials_cmsg_counts", []uint32{1, 1}) ||
		!launchJSONEqualsV5(root, "launch_context_receive_flags", []string{
			"MSG_CMSG_CLOEXEC", "MSG_CMSG_CLOEXEC",
		}) || !bytes.Equal(root["launch_context_retry_count"], []byte("0")) {
		return failure("CSE3009", "L7 launch-context packet shape drifted")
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
		return failure("CSE3009", "L7 launch-context monotonic order drifted")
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
		return failure("CSE3009", "L7 Hello bytes or digest drifted")
	}
	candidateCredential, err := launchCredentialV4(root, "candidate_trace_hello_credential")
	if err != nil {
		return err
	}
	workerCredential, err := launchCredentialV4(root, "worker_trace_hello_credential")
	if err != nil || candidateCredential.PID == workerCredential.PID {
		return failure("CSE3009", "L7 Hello credential drifted")
	}
	callsite, err := launchDigestV4(root, "capture_ready_callsite_sha256")
	wantCallsite, ok := contract.Digest("capture_ready_callsite_sha256")
	if err != nil || !ok || callsite != wantCallsite ||
		candidate.CaptureReadyCallsiteSHA256 != callsite {
		return failure("CSE3009", "L7 CaptureReady callsite differs from C11 context")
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
		return failure("CSE3009", "L7 Hello digest differs from signed trace requests")
	}
	return nil
}

// BootstrapResourceLaunchFieldsV7 renders the exact C11 envelope and resource
// receipt only after their independent closure replays against the parsed C11
// descriptor-only contract.
func BootstrapResourceLaunchFieldsV7(
	contract CaptureContractV11,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	receipt ControlSealBootstrapResourceReceiptV1,
) (map[string]any, error) {
	if err := validateBootstrapResourceAuthorityV7(contract, envelope, receipt); err != nil {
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
		"bootstrap_resource_replay_profile": bootstrapResourceReplayProfileV7(),
	}, nil
}

// ValidateBootstrapResourceLaunchFieldsV7 parses the receipt before the
// envelope, replays all C11 digests, and then verifies every L7 equality field.
func ValidateBootstrapResourceLaunchFieldsV7(
	contract CaptureContractV11,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L7 bootstrap resource receipt is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L7 bootstrap resource receipt: %v", err)
	}
	if launchStringV4(root, "schema") != "tetra.v1.control-seal-evidence-launch-receipt.v7" ||
		!trustedCaptureContractV11(contract) {
		return failure("CSE3009", "old or malformed L7 bootstrap resource authority")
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
		return failure("CSE3009", "parse L7 bootstrap resource receipt: %v", err)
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
		return failure("CSE3009", "parse L7 bootstrap envelope: %v", err)
	}
	if err := validateBootstrapResourceAuthorityV7(contract, envelope, receipt); err != nil {
		return failure("CSE3009", "replay L7 bootstrap resource closure: %v", err)
	}
	receiptSHA256, err := receipt.DigestV1()
	if err != nil || !launchDigestEqualsV5(
		root,
		"bootstrap_resource_receipt_sha256",
		receiptSHA256,
	) {
		return failure("CSE3009", "L7 bootstrap resource receipt digest drifted")
	}
	profileRaw, err := json.Marshal(bootstrapResourceReplayProfileV7())
	if err != nil || !bytes.Equal(root["bootstrap_resource_replay_profile"], profileRaw) {
		return failure("CSE3009", "L7 bootstrap resource replay profile drifted")
	}
	if err := validateBootstrapResourceEqualityFieldsV7(
		root,
		contract,
		envelope,
		receipt,
	); err != nil {
		return err
	}
	return nil
}

func validateBootstrapResourceAuthorityV7(
	contract CaptureContractV11,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	receipt ControlSealBootstrapResourceReceiptV1,
) error {
	if !trustedCaptureContractV11(contract) {
		return failure("CSE3002", "C11 bootstrap resource contract is not trusted")
	}
	identity := contract.ExecutionIdentityV1()
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	candidateELF, candidateOK := contract.Digest("candidate_elf_sha256")
	rtmLinkEvidence, rtmOK := contract.Digest("rtm_link_evidence_sha256")
	if !controllerOK || !candidateOK || !rtmOK ||
		envelope.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		envelope.ExecutionGenerationID != identity.ExecutionGenerationID ||
		envelope.HeadCommitSHA256 != identity.HeadCommitSHA256 ||
		envelope.SourceTreeSHA256 != identity.SourceTreeSHA256 ||
		envelope.CaptureContractSHA256 != contract.SHA256 ||
		envelope.ControllerIdentitySHA256 != controllerIdentity {
		return failure("CSE3002", "bootstrap resource authority differs from C11")
	}
	if err := ValidateControlSealBootstrapResourceClosureV1(
		receipt,
		envelope,
		candidateELF,
		rtmLinkEvidence,
	); err != nil {
		return err
	}
	return nil
}

func validateBootstrapResourceEqualityFieldsV7(
	root map[string]json.RawMessage,
	contract CaptureContractV11,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	receipt ControlSealBootstrapResourceReceiptV1,
) error {
	identity := contract.ExecutionIdentityV1()
	digests := []struct {
		name string
		want [32]byte
	}{
		{"attempt_binding_sha256", identity.AttemptBindingSHA256},
		{"execution_generation_id", identity.ExecutionGenerationID},
		{"head_commit", identity.HeadCommitSHA256},
		{"source_tree_sha256", identity.SourceTreeSHA256},
		{"capture_contract_sha256", contract.SHA256},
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
			return failure("CSE3009", "L7 equality field %s drifted", row.name)
		}
	}
	acceptedSentNS, err := launchSemanticU64V4(
		root,
		"capture_ready_accepted_sent_monotonic_ns_u64",
	)
	if err != nil || acceptedSentNS != receipt.ReadyAcceptedSentMonotonicNS {
		return failure("CSE3009", "L7 ReadyAccepted time equality drifted")
	}
	deadlineNS, err := launchSemanticU64V4(root, "terminal_deadline_monotonic_ns_u64")
	if err != nil || deadlineNS != envelope.TerminalDeadlineMonotonicNS {
		return failure("CSE3009", "L7 terminal deadline equality drifted")
	}
	if !bytes.Equal(root["pre_envelope_sensitive_rights_count"], []byte("0")) ||
		launchStringV4(root, "capability_release_stage") != "AFTER_CAPTURE_READY_ACCEPTED" {
		return failure("CSE3009", "L7 post-Ready resource boundary drifted")
	}
	wantIdentities := make([]string, len(envelope.Rows))
	for index, row := range envelope.Rows {
		wantIdentities[index] = hex.EncodeToString(row.ObjectIdentitySHA256[:])
	}
	if !launchJSONEqualsV5(root, "bootstrap_capability_identity_sha256s", wantIdentities) {
		return failure("CSE3009", "L7 bootstrap object identity equality drifted")
	}
	return nil
}

func bootstrapResourceReplayProfileV7() map[string]any {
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

func validateBootstrapReservationLaunchShapeV7(
	contract CaptureContractV11,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L7 bootstrap reservation shape is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L7 bootstrap reservation shape: %v", err)
	}
	if launchStringV4(root, "schema") != "tetra.v1.control-seal-evidence-launch-receipt.v7" ||
		!trustedCaptureContractV11(contract) {
		return failure("CSE3009", "L7 bootstrap reservation authority is invalid")
	}
	profileRaw, err := json.Marshal(bootstrapReservationReplayProfileV6())
	if err != nil || !bytes.Equal(root["bootstrap_reservation_replay_profile"], profileRaw) {
		return failure("CSE3009", "L7 bootstrap reservation replay profile drifted")
	}
	reservation, reservationErr := launchDigestV4(
		root,
		"candidate_private_sink_reservation_sha256",
	)
	adoption, adoptionErr := launchDigestV4(
		root,
		"candidate_receipt_sink_adoption_sha256",
	)
	commit, commitErr := launchDigestV4(root, "bootstrap_capability_commit_sha256")
	readback, readbackErr := launchDigestV4(
		root,
		"candidate_receipt_seal_readback_sha256",
	)
	program, programErr := launchDigestV4(root, "candidate_seccomp_profile_sha256")
	wantProgram, programOK := contract.Digest("candidate_seccomp_profile_sha256")
	if reservationErr != nil || adoptionErr != nil || commitErr != nil ||
		readbackErr != nil || programErr != nil || !programOK ||
		digestIsZero(reservation) || digestIsZero(adoption) || reservation == adoption ||
		digestIsZero(commit) || digestIsZero(readback) || program != wantProgram {
		return failure("CSE3009", "L7 bootstrap reservation digest shape drifted")
	}
	var identities []string
	if json.Unmarshal(root["bootstrap_capability_identity_sha256s"], &identities) != nil ||
		len(identities) != ControlSealDescriptorRowCountV1 {
		return failure("CSE3009", "L7 bootstrap capability identity shape drifted")
	}
	for index, text := range identities {
		identity, decodeErr := decodeDigestV6(text)
		if decodeErr != nil || digestIsZero(identity) ||
			hex.EncodeToString(identity[:]) != text {
			return failure("CSE3009", "L7 bootstrap capability identity %d is invalid", index)
		}
	}
	return nil
}

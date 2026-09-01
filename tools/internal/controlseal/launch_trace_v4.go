package controlseal

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

var traceExchangeOrderV4 = []string{
	"CANDIDATE_REQUEST",
	"CANDIDATE_RESPONSE",
	"WORKER_REQUEST",
	"WORKER_RESPONSE",
}

var traceAttestedExchangeOrderV4 = []string{
	"CANDIDATE_REQUEST",
	"CANDIDATE_RESPONSE",
	"WORKER_REQUEST",
	"WORKER_RESPONSE",
	"EXCHANGE_FINALIZE_REQUEST",
	"AUTHORITY_ATTESTATION_RESPONSE",
}

// TraceAuthorityLaunchFieldsV4 renders the exact L4 trace-authority fields.
// The caller owns the remaining launch-receipt fields and canonical seal.
func TraceAuthorityLaunchFieldsV4(
	transcript TraceAuthorityTranscriptV1,
) (map[string]any, error) {
	digests, err := ValidateTraceAuthorityTranscriptV1(transcript)
	if err != nil {
		return nil, err
	}
	provider, err := validateTraceAttestationV1(
		transcript.Attestation,
		transcript.PublicKey,
		transcript.KeyID,
		transcript.Exchange,
		transcript.Finalize,
		digests,
		digests.FinalizeSHA256,
	)
	if err != nil {
		return nil, err
	}
	candidateRequestCredential := firstTraceCredential(
		transcript.Exchange.Candidate.RequestObservation,
	)
	candidateResponseCredential := firstTraceCredential(
		transcript.Exchange.Candidate.ResponseObservation,
	)
	workerRequestCredential := firstTraceCredential(
		transcript.Exchange.Worker.RequestObservation,
	)
	workerResponseCredential := firstTraceCredential(
		transcript.Exchange.Worker.ResponseObservation,
	)
	finalizeCredential := firstTraceCredential(transcript.FinalizeObservation)
	attestationCredential := firstTraceCredential(transcript.AttestationObservation)
	return map[string]any{
		"capture_contract_sha256": hexDigestTextV4(transcript.Exchange.ContractSHA256),
		"trace_authority_identity_sha256": hexDigestTextV4(
			transcript.Exchange.AuthorityIdentitySHA256,
		),
		"trace_authority_peer_pid": transcript.Exchange.Peer.PID,
		"trace_authority_peer_uid": transcript.Exchange.Peer.UID,
		"trace_authority_peer_gid": transcript.Exchange.Peer.GID,
		"trace_authority_socket_cookie_u64": strconv.FormatUint(
			transcript.Exchange.SocketCookie, 10,
		),
		"trace_request_count":        2,
		"trace_request_record_bytes": TraceRequestBytesV1,
		"trace_request_pair_bytes":   TraceRequestBytesV1 * 2,
		"trace_request_candidate_hex": hex.EncodeToString(
			transcript.Exchange.Candidate.Request[:],
		),
		"trace_request_candidate_sha256": hexDigestTextV4(
			digests.CandidateRequestSHA256,
		),
		"trace_request_worker_hex": hex.EncodeToString(
			transcript.Exchange.Worker.Request[:],
		),
		"trace_request_worker_sha256": hexDigestTextV4(
			digests.WorkerRequestSHA256,
		),
		"trace_request_pair_sha256": hexDigestTextV4(digests.RequestPairSHA256),
		"trace_exchange_order":      append([]string(nil), traceExchangeOrderV4...),
		"trace_exchange_rights_counts": []uint32{
			1, 0, 1, 0,
		},
		"trace_exchange_credentials_cmsg_counts": []uint32{
			1, 1, 1, 1,
		},
		"trace_exchange_receive_flags": []string{
			"MSG_CMSG_CLOEXEC",
			"MSG_CMSG_CLOEXEC",
			"MSG_CMSG_CLOEXEC",
			"MSG_CMSG_CLOEXEC",
		},
		"candidate_trace_request_credential_pid":  candidateRequestCredential.PID,
		"candidate_trace_request_credential_uid":  candidateRequestCredential.UID,
		"candidate_trace_request_credential_gid":  candidateRequestCredential.GID,
		"candidate_trace_response_credential_pid": candidateResponseCredential.PID,
		"candidate_trace_response_credential_uid": candidateResponseCredential.UID,
		"candidate_trace_response_credential_gid": candidateResponseCredential.GID,
		"worker_trace_request_credential_pid":     workerRequestCredential.PID,
		"worker_trace_request_credential_uid":     workerRequestCredential.UID,
		"worker_trace_request_credential_gid":     workerRequestCredential.GID,
		"worker_trace_response_credential_pid":    workerResponseCredential.PID,
		"worker_trace_response_credential_uid":    workerResponseCredential.UID,
		"worker_trace_response_credential_gid":    workerResponseCredential.GID,
		"candidate_trace_request_sent_monotonic_ns_u64": strconv.FormatUint(
			transcript.Exchange.Candidate.RequestSentNS, 10,
		),
		"candidate_trace_response_received_monotonic_ns_u64": strconv.FormatUint(
			transcript.Exchange.Candidate.ResponseReceivedNS, 10,
		),
		"worker_trace_request_sent_monotonic_ns_u64": strconv.FormatUint(
			transcript.Exchange.Worker.RequestSentNS, 10,
		),
		"worker_trace_response_received_monotonic_ns_u64": strconv.FormatUint(
			transcript.Exchange.Worker.ResponseReceivedNS, 10,
		),
		"trace_exchange_retry_count": 0,
		"trace_exchange_sha256":      hexDigestTextV4(digests.ExchangeSHA256),
		"trace_authority_public_key_ed25519_hex": hex.EncodeToString(
			transcript.PublicKey[:],
		),
		"trace_authority_key_id_sha256": hexDigestTextV4(transcript.KeyID),
		"trace_finalize_request_count":  1,
		"trace_finalize_request_bytes":  TraceFinalizeBytesV1,
		"trace_finalize_request_hex": hex.EncodeToString(
			transcript.Finalize[:],
		),
		"trace_finalize_request_sha256":         hexDigestTextV4(digests.FinalizeSHA256),
		"trace_finalize_request_credential_pid": finalizeCredential.PID,
		"trace_finalize_request_credential_uid": finalizeCredential.UID,
		"trace_finalize_request_credential_gid": finalizeCredential.GID,
		"trace_finalize_request_sent_monotonic_ns_u64": strconv.FormatUint(
			transcript.FinalizeSentNS, 10,
		),
		"trace_authority_attestation_count": 1,
		"trace_authority_attestation_bytes": TraceAttestationBytesV1,
		"trace_authority_attestation_hex": hex.EncodeToString(
			transcript.Attestation[:],
		),
		"trace_authority_attestation_sha256": hexDigestTextV4(
			digests.AttestationSHA256,
		),
		"trace_authority_signature_ed25519_hex": hex.EncodeToString(
			transcript.Attestation[448:512],
		),
		"trace_attestation_rights_count":            0,
		"trace_attestation_credentials_cmsg_count":  1,
		"trace_attestation_receive_flags":           "MSG_CMSG_CLOEXEC",
		"trace_attestation_response_credential_pid": attestationCredential.PID,
		"trace_attestation_response_credential_uid": attestationCredential.UID,
		"trace_attestation_response_credential_gid": attestationCredential.GID,
		"provider_candidate_request_received_monotonic_ns_u64": strconv.FormatUint(
			provider.CandidateRequestReceivedNS, 10,
		),
		"provider_candidate_response_sent_monotonic_ns_u64": strconv.FormatUint(
			provider.CandidateResponseSentNS, 10,
		),
		"provider_worker_request_received_monotonic_ns_u64": strconv.FormatUint(
			provider.WorkerRequestReceivedNS, 10,
		),
		"provider_worker_response_sent_monotonic_ns_u64": strconv.FormatUint(
			provider.WorkerResponseSentNS, 10,
		),
		"trace_attestation_received_monotonic_ns_u64": strconv.FormatUint(
			transcript.AttestationReceivedNS, 10,
		),
		"trace_attestation_retry_count": 0,
		"trace_attested_exchange_order": append(
			[]string(nil), traceAttestedExchangeOrderV4...,
		),
		"trace_attested_exchange_sha256": hexDigestTextV4(
			digests.AttestedExchangeSHA256,
		),
		"candidate_trace_receipt_sha256": hexDigestTextV4(
			digests.CandidateResponseSHA256,
		),
		"worker_trace_receipt_sha256": hexDigestTextV4(
			digests.WorkerResponseSHA256,
		),
		"trace_receipt_pair_sha256": hexDigestTextV4(digests.ResponsePairSHA256),
	}, nil
}

// ValidateLaunchReceiptTraceAuthorityV4 reconstructs the complete signed C6
// transcript from canonical L4 JSON plus the raw TRACE pair. It never uses fd4
// or a producer verdict.
func ValidateLaunchReceiptTraceAuthorityV4(
	contract CaptureContractV6,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	return validateLaunchReceiptTraceAuthorityV4(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V6,
		"C6",
		[32]byte{},
		"tetra.v1.control-seal-evidence-launch-receipt.v4",
		launchRaw,
		tracePair,
	)
}

// ValidateLaunchReceiptTraceAuthorityV8 replays the signed trace transcript
// and binds the L4 execution-identity projection to the exact parsed C8 bytes.
func ValidateLaunchReceiptTraceAuthorityV8(
	contract CaptureContractV8,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	if err := ValidateLaunchReceiptExecutionIdentityV1(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	return validateLaunchReceiptTraceAuthorityV4(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V8,
		"C8",
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
		"tetra.v1.control-seal-evidence-launch-receipt.v4",
		launchRaw,
		tracePair,
	)
}

// ValidateLaunchReceiptTraceAuthorityV9 replays the exact L5 pre-trace
// context, Hello, execution-identity, and signed trace-authority closure.
func ValidateLaunchReceiptTraceAuthorityV9(
	contract CaptureContractV9,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	if err := ValidateLaunchReceiptExecutionIdentityV9(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := validateLaunchContextFieldsV5(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	return validateLaunchReceiptTraceAuthorityV4(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V9,
		"C9",
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
		"tetra.v1.control-seal-evidence-launch-receipt.v5",
		launchRaw,
		tracePair,
	)
}

// ValidateLaunchReceiptTraceAuthorityV10 replays the exact L6 pre-trace
// context, execution identity, and signed trace-authority closure.
func ValidateLaunchReceiptTraceAuthorityV10(
	contract CaptureContractV10,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	if err := ValidateLaunchReceiptExecutionIdentityV10(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := validateLaunchContextFieldsV6(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := validateBootstrapReservationLaunchShapeV6(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	return validateLaunchReceiptTraceAuthorityV4(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V10,
		"C10",
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
		"tetra.v1.control-seal-evidence-launch-receipt.v6",
		launchRaw,
		tracePair,
	)
}

// ValidateLaunchReceiptTraceAuthorityV11 replays the retained context,
// reservation, signed trace, and new exact C11/L7 resource closure.
func ValidateLaunchReceiptTraceAuthorityV11(
	contract CaptureContractV11,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	if err := ValidateLaunchReceiptExecutionIdentityV11(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := validateLaunchContextFieldsV7(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := validateBootstrapReservationLaunchShapeV7(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := ValidateBootstrapResourceLaunchFieldsV7(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	return validateLaunchReceiptTraceAuthorityV4(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V11,
		"C11",
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
		"tetra.v1.control-seal-evidence-launch-receipt.v7",
		launchRaw,
		tracePair,
	)
}

// ValidateLaunchReceiptTraceAuthorityV14 independently replays the C14/L10
// execution identity, pre-trace contexts, static closure, bootstrap resources,
// candidate reservation and adoption, controller readback, and signed trace.
func ValidateLaunchReceiptTraceAuthorityV14(
	contract CaptureContractV14,
	inputs RuntimeInputBytesV14,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	if err := ValidateLaunchReceiptExecutionIdentityV14(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := validateLaunchContextFieldsV14(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := ValidateBootstrapResourceLaunchFieldsV10(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := ValidateBootstrapReservationLaunchFieldsV10(
		contract,
		inputs,
		launchRaw,
	); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	return validateLaunchReceiptTraceAuthorityV4(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V14,
		"C14",
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
		"tetra.v1.control-seal-evidence-launch-receipt.v10",
		launchRaw,
		tracePair,
	)
}

// ValidateLaunchReceiptTraceAuthorityV15 independently replays the active
// C15/L13 identity, contexts, resources, reservation, Ready observation, and
// signed trace-authority closure.
func ValidateLaunchReceiptTraceAuthorityV15(
	contract CaptureContractV15,
	inputs RuntimeInputBytesV15,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	if err := ValidateLaunchReceiptExecutionIdentityV15(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := validateLaunchContextFieldsV15(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := ValidateBootstrapResourceLaunchFieldsV13(contract, launchRaw); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := ValidateBootstrapReservationLaunchFieldsV13(
		contract,
		inputs,
		launchRaw,
	); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if err := ValidateCaptureReadyObservationLaunchFieldsV13(
		contract,
		launchRaw,
		tracePair,
	); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	return validateLaunchReceiptTraceAuthorityV4(
		contract.captureContractFieldsV6,
		captureContractConstantProjectionSHA256V15,
		"C15",
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
		"tetra.v1.control-seal-evidence-launch-receipt.v13",
		launchRaw,
		tracePair,
	)
}

func validateLaunchReceiptTraceAuthorityV4(
	contract captureContractFieldsV6,
	constantProjectionSHA256 [32]byte,
	contractLabel string,
	expectedAttemptBindingSHA256 [32]byte,
	expectedSchema string,
	launchRaw []byte,
	tracePair []byte,
) (TraceAuthorityTranscriptDigestsV1, error) {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "L4 launch receipt is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "decode L4 launch receipt: %v", err)
	}
	if launchStringV4(root, "schema") != expectedSchema {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "old or malformed launch receipt schema")
	}
	if contract.SHA256 == ([32]byte{}) ||
		contract.TraceAuthorityPublicKey == ([32]byte{}) ||
		contract.TraceAuthorityKeyID != TraceAuthorityKeyIDV1(contract.TraceAuthorityPublicKey) ||
		contract.constantProjectionSHA256 != constantProjectionSHA256 {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "%s contract is not a trusted parsed contract", contractLabel)
	}
	if len(tracePair) != TraceResponseBytesV1*2 {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "TRACE object does not contain two exact responses")
	}
	candidateRequestRaw, err := launchHexV4(root, "trace_request_candidate_hex", TraceRequestBytesV1)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	workerRequestRaw, err := launchHexV4(root, "trace_request_worker_hex", TraceRequestBytesV1)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	finalizeRaw, err := launchHexV4(root, "trace_finalize_request_hex", TraceFinalizeBytesV1)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	attestationRaw, err := launchHexV4(
		root, "trace_authority_attestation_hex", TraceAttestationBytesV1,
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	var candidateRequest [TraceRequestBytesV1]byte
	var workerRequest [TraceRequestBytesV1]byte
	var candidateResponse [TraceResponseBytesV1]byte
	var workerResponse [TraceResponseBytesV1]byte
	var finalize [TraceFinalizeBytesV1]byte
	var attestation [TraceAttestationBytesV1]byte
	copy(candidateRequest[:], candidateRequestRaw)
	copy(workerRequest[:], workerRequestRaw)
	copy(candidateResponse[:], tracePair[:TraceResponseBytesV1])
	copy(workerResponse[:], tracePair[TraceResponseBytesV1:])
	copy(finalize[:], finalizeRaw)
	copy(attestation[:], attestationRaw)
	if !digestIsZero(expectedAttemptBindingSHA256) {
		candidateFacts, candidateErr := parseTraceRequestV1(candidateRequest)
		workerFacts, workerErr := parseTraceRequestV1(workerRequest)
		if candidateErr != nil || workerErr != nil ||
			candidateFacts.AttemptBindingSHA256 != expectedAttemptBindingSHA256 ||
			workerFacts.AttemptBindingSHA256 != expectedAttemptBindingSHA256 {
			return TraceAuthorityTranscriptDigestsV1{},
				failure("CSE3009", "%s L4 signed trace attempt differs from contract", contractLabel)
		}
	}
	peer, err := launchCredentialV4(root, "trace_authority_peer")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	candidateRequestCredential, err := launchCredentialV4(root, "candidate_trace_request_credential")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	candidateResponseCredential, err := launchCredentialV4(root, "candidate_trace_response_credential")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	workerRequestCredential, err := launchCredentialV4(root, "worker_trace_request_credential")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	workerResponseCredential, err := launchCredentialV4(root, "worker_trace_response_credential")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	finalizeCredential, err := launchCredentialV4(root, "trace_finalize_request_credential")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	attestationCredential, err := launchCredentialV4(
		root, "trace_attestation_response_credential",
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	contractSHA256, err := launchDigestV4(root, "capture_contract_sha256")
	if err != nil || contractSHA256 != contract.SHA256 {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "L4 capture-contract digest mismatch")
	}
	identity, err := launchDigestV4(root, "trace_authority_identity_sha256")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	contractIdentity, ok := contract.digests["trace_authority_identity_sha256"]
	if !ok || identity != contractIdentity {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "L4 trace-authority identity differs from %s", contractLabel)
	}
	socketCookie, err := launchSemanticU64V4(root, "trace_authority_socket_cookie_u64")
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	candidateRequestSentNS, err := launchSemanticU64V4(
		root, "candidate_trace_request_sent_monotonic_ns_u64",
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	candidateResponseReceivedNS, err := launchSemanticU64V4(
		root, "candidate_trace_response_received_monotonic_ns_u64",
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	workerRequestSentNS, err := launchSemanticU64V4(
		root, "worker_trace_request_sent_monotonic_ns_u64",
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	workerResponseReceivedNS, err := launchSemanticU64V4(
		root, "worker_trace_response_received_monotonic_ns_u64",
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	finalizeSentNS, err := launchSemanticU64V4(
		root, "trace_finalize_request_sent_monotonic_ns_u64",
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	attestationReceivedNS, err := launchSemanticU64V4(
		root, "trace_attestation_received_monotonic_ns_u64",
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	transcript := TraceAuthorityTranscriptV1{
		Exchange: TraceExchangeV1{
			ContractSHA256:          contractSHA256,
			AuthorityIdentitySHA256: identity,
			Peer:                    peer,
			SocketCookie:            socketCookie,
			Candidate: TraceRoleExchangeV1{
				Request:  candidateRequest,
				Response: candidateResponse,
				RequestObservation: launchPacketObservationV4(
					TraceRequestBytesV1, 1, candidateRequestCredential,
				),
				ResponseObservation: launchPacketObservationV4(
					TraceResponseBytesV1, 0, candidateResponseCredential,
				),
				RequestSentNS:      candidateRequestSentNS,
				ResponseReceivedNS: candidateResponseReceivedNS,
			},
			Worker: TraceRoleExchangeV1{
				Request:  workerRequest,
				Response: workerResponse,
				RequestObservation: launchPacketObservationV4(
					TraceRequestBytesV1, 1, workerRequestCredential,
				),
				ResponseObservation: launchPacketObservationV4(
					TraceResponseBytesV1, 0, workerResponseCredential,
				),
				RequestSentNS:      workerRequestSentNS,
				ResponseReceivedNS: workerResponseReceivedNS,
			},
		},
		PublicKey: contract.TraceAuthorityPublicKey,
		KeyID:     contract.TraceAuthorityKeyID,
		Finalize:  finalize,
		FinalizeObservation: launchPacketObservationV4(
			TraceFinalizeBytesV1, 0, finalizeCredential,
		),
		FinalizeSentNS: finalizeSentNS,
		Attestation:    attestation,
		AttestationObservation: launchPacketObservationV4(
			TraceAttestationBytesV1, 0, attestationCredential,
		),
		AttestationReceivedNS: attestationReceivedNS,
	}
	digests, err := ValidateTraceAuthorityTranscriptV1(transcript)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "L4 signed trace-authority replay failed: %v", err)
	}
	expected, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3009", "render replayed L4 trace fields: %v", err)
	}
	for name, value := range expected {
		encoded, err := json.Marshal(value)
		if err != nil || !bytes.Equal(root[name], encoded) {
			return TraceAuthorityTranscriptDigestsV1{},
				failure("CSE3009", "L4 trace field %s differs from binary replay", name)
		}
	}
	return digests, nil
}

func launchPacketObservationV4(
	payload uint64,
	rights uint32,
	credential PeerIdentity,
) PacketObservation {
	return PacketObservation{
		PayloadBytes: payload,
		RightsCount:  rights,
		Credentials:  []PeerIdentity{credential},
		ReceiveFlags: MessageCmsgCloexec,
	}
}

func launchHexV4(
	root map[string]json.RawMessage,
	name string,
	wantBytes int,
) ([]byte, error) {
	text := launchStringV4(root, name)
	if len(text) != wantBytes*2 {
		return nil, failure("CSE3009", "L4 field %s has the wrong encoded length", name)
	}
	decoded, err := hex.DecodeString(text)
	if err != nil || hex.EncodeToString(decoded) != text {
		return nil, failure("CSE3009", "L4 field %s is not lowercase hexadecimal", name)
	}
	return decoded, nil
}

func launchDigestV4(
	root map[string]json.RawMessage,
	name string,
) ([32]byte, error) {
	value, err := decodeDigestV6(launchStringV4(root, name))
	if err != nil {
		return [32]byte{}, failure("CSE3009", "L4 digest %s is invalid", name)
	}
	return value, nil
}

func launchCredentialV4(
	root map[string]json.RawMessage,
	prefix string,
) (PeerIdentity, error) {
	pid, err := launchUint32V4(root, prefix+"_pid")
	if err != nil || pid == 0 {
		return PeerIdentity{}, failure("CSE3009", "L4 credential %s has an invalid pid", prefix)
	}
	uid, err := launchUint32V4(root, prefix+"_uid")
	if err != nil {
		return PeerIdentity{}, err
	}
	gid, err := launchUint32V4(root, prefix+"_gid")
	if err != nil {
		return PeerIdentity{}, err
	}
	return PeerIdentity{PID: pid, UID: uid, GID: gid}, nil
}

func launchUint32V4(
	root map[string]json.RawMessage,
	name string,
) (uint32, error) {
	var value uint32
	if len(root[name]) == 0 || json.Unmarshal(root[name], &value) != nil {
		return 0, failure("CSE3009", "L4 field %s is not an exact u32", name)
	}
	return value, nil
}

func launchSemanticU64V4(
	root map[string]json.RawMessage,
	name string,
) (uint64, error) {
	text := launchStringV4(root, name)
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil || value == 0 || strconv.FormatUint(value, 10) != text {
		return 0, failure("CSE3009", "L4 field %s is not a nonzero semantic u64", name)
	}
	return value, nil
}

func launchStringV4(root map[string]json.RawMessage, name string) string {
	var value string
	if len(root[name]) == 0 || json.Unmarshal(root[name], &value) != nil {
		return ""
	}
	return value
}

func hexDigestTextV4(value [32]byte) string {
	return hex.EncodeToString(value[:])
}

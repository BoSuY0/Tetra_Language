package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

// TraceLaunchContextFieldsV6 renders the unchanged pre-trace packet fields
// from the successful C10 controller exchange.
func TraceLaunchContextFieldsV6(
	contract CaptureContractV10,
	result ProtectedTraceBootstrapResultV10,
) (map[string]any, error) {
	candidate, worker, err := validateLaunchContextResultV6(contract, result)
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
			[]string(nil), launchContextExchangeOrderV5...,
		),
		"launch_context_rights_counts":           []uint32{0, 0},
		"launch_context_credentials_cmsg_counts": []uint32{1, 1},
		"launch_context_receive_flags": []string{
			"MSG_CMSG_CLOEXEC", "MSG_CMSG_CLOEXEC",
		},
		"candidate_launch_context_sent_monotonic_ns_u64": strconv.FormatUint(
			result.CandidateLaunchContextSentNS, 10,
		),
		"candidate_trace_hello_received_monotonic_ns_u64": strconv.FormatUint(
			result.CandidateHelloReceivedNS, 10,
		),
		"worker_launch_context_sent_monotonic_ns_u64": strconv.FormatUint(
			result.WorkerLaunchContextSentNS, 10,
		),
		"worker_trace_hello_received_monotonic_ns_u64": strconv.FormatUint(
			result.WorkerHelloReceivedNS, 10,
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

func validateLaunchContextResultV6(
	contract CaptureContractV10,
	result ProtectedTraceBootstrapResultV10,
) (ControlSealPreTraceLaunchContextV1, ControlSealPreTraceLaunchContextV1, error) {
	wantCandidate, wantWorker, err := preTraceLaunchContextsV10(contract)
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	candidate, err := ParseControlSealPreTraceLaunchContextV1(
		result.CandidateLaunchContext[:], TraceRoleCandidate,
	)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(candidate, wantCandidate) != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L6 candidate launch context differs from C10")
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(
		result.WorkerLaunchContext[:], TraceRoleWorker,
	)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(worker, wantWorker) != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L6 worker launch context differs from C10")
	}
	wantCandidateHello, err := ProtectedTraceHelloFromLaunchContextV1(candidate)
	if err != nil || result.CandidateHello != wantCandidateHello {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L6 candidate Hello differs from its context")
	}
	wantWorkerHello, err := ProtectedTraceHelloFromLaunchContextV1(worker)
	if err != nil || result.WorkerHello != wantWorkerHello {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L6 worker Hello differs from its context")
	}
	if !validLaunchHelloObservationV5(result.CandidateHelloObservation) ||
		!validLaunchHelloObservationV5(result.WorkerHelloObservation) ||
		result.CandidateHelloObservation.Credentials[0].PID ==
			result.WorkerHelloObservation.Credentials[0].PID {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L6 Hello credential observation is invalid")
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS &&
		result.WorkerHelloReceivedNS <= result.Transcript.Exchange.Candidate.RequestSentNS) {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L6 context and Hello time order drifted")
	}
	exchangeInput := TraceAuthorityExchangeInputV10{
		Contract:                     contract,
		AttemptBindingSHA256:         candidate.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    sha256.Sum256(result.CandidateHello[:]),
		WorkerTraceHelloSHA256:       sha256.Sum256(result.WorkerHello[:]),
		CandidatePIDFDIdentitySHA256: result.CandidateProcessIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    result.WorkerProcessIdentitySHA256,
	}
	if err := validateProtectedTraceBootstrapTranscriptV10(
		contract, exchangeInput, result.Transcript,
	); err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L6 trace transcript differs from its context exchange: %v", err)
	}
	return candidate, worker, nil
}

func validateLaunchContextFieldsV6(
	contract CaptureContractV10,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L6 launch receipt is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L6 launch receipt: %v", err)
	}
	if launchStringV4(root, "schema") != "tetra.v1.control-seal-evidence-launch-receipt.v6" {
		return failure("CSE3009", "old or malformed L6 launch receipt schema")
	}
	wantCandidate, wantWorker, err := preTraceLaunchContextsV10(contract)
	if err != nil {
		return failure("CSE3009", "C10 launch-context authority is invalid: %v", err)
	}
	candidateRaw, err := launchHexV4(
		root, "candidate_launch_context_hex", ControlSealPreTraceLaunchContextBytesV1,
	)
	if err != nil {
		return err
	}
	workerRaw, err := launchHexV4(
		root, "worker_launch_context_hex", ControlSealPreTraceLaunchContextBytesV1,
	)
	if err != nil {
		return err
	}
	candidate, err := ParseControlSealPreTraceLaunchContextV1(candidateRaw, TraceRoleCandidate)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(candidate, wantCandidate) != nil {
		return failure("CSE3009", "L6 candidate context differs from C10")
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(workerRaw, TraceRoleWorker)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(worker, wantWorker) != nil {
		return failure("CSE3009", "L6 worker context differs from C10")
	}
	candidateDigest, _ := candidate.DigestV1()
	workerDigest, _ := worker.DigestV1()
	pairDigest, _ := ControlSealPreTraceLaunchContextPairDigestV1(candidate, worker)
	if !launchDigestEqualsV5(root, "candidate_launch_context_sha256", candidateDigest) ||
		!launchDigestEqualsV5(root, "worker_launch_context_sha256", workerDigest) ||
		!launchDigestEqualsV5(root, "launch_context_pair_sha256", pairDigest) {
		return failure("CSE3009", "L6 launch-context digest drifted")
	}
	if !launchJSONEqualsV5(root, "launch_context_exchange_order", launchContextExchangeOrderV5) ||
		!launchJSONEqualsV5(root, "launch_context_rights_counts", []uint32{0, 0}) ||
		!launchJSONEqualsV5(root, "launch_context_credentials_cmsg_counts", []uint32{1, 1}) ||
		!launchJSONEqualsV5(root, "launch_context_receive_flags", []string{
			"MSG_CMSG_CLOEXEC", "MSG_CMSG_CLOEXEC",
		}) || !bytes.Equal(root["launch_context_retry_count"], []byte("0")) {
		return failure("CSE3009", "L6 launch-context packet shape drifted")
	}
	candidateContextSentNS, err := launchSemanticU64V4(
		root, "candidate_launch_context_sent_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	workerContextSentNS, err := launchSemanticU64V4(
		root, "worker_launch_context_sent_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	candidateHelloReceivedNS, err := launchSemanticU64V4(
		root, "candidate_trace_hello_received_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	workerHelloReceivedNS, err := launchSemanticU64V4(
		root, "worker_trace_hello_received_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	firstTraceRequestNS, err := launchSemanticU64V4(
		root, "candidate_trace_request_sent_monotonic_ns_u64",
	)
	if err != nil || !(candidateContextSentNS < workerContextSentNS &&
		workerContextSentNS < candidateHelloReceivedNS &&
		candidateHelloReceivedNS < workerHelloReceivedNS &&
		workerHelloReceivedNS <= firstTraceRequestNS) {
		return failure("CSE3009", "L6 launch-context monotonic order drifted")
	}
	candidateHelloRaw, err := launchHexV4(
		root, "candidate_trace_hello_hex", ProtectedTraceHelloBytesV1,
	)
	if err != nil {
		return err
	}
	workerHelloRaw, err := launchHexV4(
		root, "worker_trace_hello_hex", ProtectedTraceHelloBytesV1,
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
		return failure("CSE3009", "L6 Hello bytes or digest drifted")
	}
	candidateCredential, err := launchCredentialV4(root, "candidate_trace_hello_credential")
	if err != nil {
		return err
	}
	workerCredential, err := launchCredentialV4(root, "worker_trace_hello_credential")
	if err != nil || candidateCredential.PID == workerCredential.PID {
		return failure("CSE3009", "L6 Hello credential drifted")
	}
	callsite, err := launchDigestV4(root, "capture_ready_callsite_sha256")
	wantCallsite, ok := contract.Digest("capture_ready_callsite_sha256")
	if err != nil || !ok || callsite != wantCallsite ||
		candidate.CaptureReadyCallsiteSHA256 != callsite {
		return failure("CSE3009", "L6 CaptureReady callsite differs from C10 context")
	}
	candidateRequestRaw, err := launchHexV4(root, "trace_request_candidate_hex", TraceRequestBytesV1)
	if err != nil {
		return err
	}
	workerRequestRaw, err := launchHexV4(root, "trace_request_worker_hex", TraceRequestBytesV1)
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
		return failure("CSE3009", "L6 Hello digest differs from signed trace requests")
	}
	return nil
}

// BootstrapReservationLaunchFieldsV6 renders both causal reservation digests
// and the exact L6 replay profile from controller-observed records.
func BootstrapReservationLaunchFieldsV6(
	contract CaptureContractV10,
	reservation CandidatePrivateSinkReservationV2,
	adoption CandidateReceiptSinkAdoptionV1,
) (map[string]any, error) {
	reservationSHA256, adoptionSHA256, err := validateBootstrapReservationRecordsV6(
		contract, reservation, adoption,
	)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"candidate_private_sink_reservation_sha256": hexDigestTextV4(reservationSHA256),
		"candidate_receipt_sink_adoption_sha256":    hexDigestTextV4(adoptionSHA256),
		"bootstrap_reservation_replay_profile":      bootstrapReservationReplayProfileV6(),
	}, nil
}

// ValidateBootstrapReservationLaunchFieldsV6 independently recomputes both
// causal digests and binds their controller observations to the L6 receipt.
func ValidateBootstrapReservationLaunchFieldsV6(
	contract CaptureContractV10,
	launchRaw []byte,
	reservation CandidatePrivateSinkReservationV2,
	adoption CandidateReceiptSinkAdoptionV1,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L6 bootstrap reservation receipt is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L6 bootstrap reservation receipt: %v", err)
	}
	if launchStringV4(root, "schema") != "tetra.v1.control-seal-evidence-launch-receipt.v6" {
		return failure("CSE3009", "old or malformed L6 bootstrap reservation schema")
	}
	expected, err := BootstrapReservationLaunchFieldsV6(contract, reservation, adoption)
	if err != nil {
		return failure("CSE3009", "recompute L6 bootstrap reservation: %v", err)
	}
	for name, value := range expected {
		encoded, marshalErr := json.Marshal(value)
		if marshalErr != nil || !bytes.Equal(root[name], encoded) {
			return failure("CSE3009", "L6 bootstrap reservation field %s drifted", name)
		}
	}
	commit, err := launchDigestV4(root, "bootstrap_capability_commit_sha256")
	if err != nil || commit != adoption.BootstrapCommitSHA256 {
		return failure("CSE3009", "L6 bootstrap COMMIT differs from sink adoption")
	}
	readback, err := launchDigestV4(root, "candidate_receipt_seal_readback_sha256")
	if err != nil || readback != adoption.ReceiptSealReadbackSHA256 {
		return failure("CSE3009", "L6 receipt seal readback differs from sink adoption")
	}
	program, err := launchDigestV4(root, "candidate_seccomp_profile_sha256")
	if err != nil || program != adoption.CandidateProgramSHA256 {
		return failure("CSE3009", "L6 candidate program differs from sink adoption")
	}
	var identities []string
	if len(root["bootstrap_capability_identity_sha256s"]) == 0 ||
		json.Unmarshal(root["bootstrap_capability_identity_sha256s"], &identities) != nil ||
		len(identities) != 9 {
		return failure("CSE3009", "L6 bootstrap capability identities are malformed")
	}
	for index, text := range identities {
		identity, decodeErr := decodeDigestV6(text)
		if decodeErr != nil || digestIsZero(identity) ||
			hex.EncodeToString(identity[:]) != text {
			return failure("CSE3009", "L6 bootstrap capability identity %d is invalid", index)
		}
		if index == 0 && identity != adoption.SinkObjectIdentitySHA256 {
			return failure("CSE3009", "L6 candidate sink identity differs from adoption")
		}
	}
	return nil
}

func validateBootstrapReservationLaunchShapeV6(
	contract CaptureContractV10,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L6 bootstrap reservation shape is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L6 bootstrap reservation shape: %v", err)
	}
	if launchStringV4(root, "schema") != "tetra.v1.control-seal-evidence-launch-receipt.v6" ||
		!trustedCaptureContractV10(contract) {
		return failure("CSE3009", "L6 bootstrap reservation authority is invalid")
	}
	profileRaw, err := json.Marshal(bootstrapReservationReplayProfileV6())
	if err != nil || !bytes.Equal(root["bootstrap_reservation_replay_profile"], profileRaw) {
		return failure("CSE3009", "L6 bootstrap reservation replay profile drifted")
	}
	reservation, reservationErr := launchDigestV4(
		root, "candidate_private_sink_reservation_sha256",
	)
	adoption, adoptionErr := launchDigestV4(
		root, "candidate_receipt_sink_adoption_sha256",
	)
	commit, commitErr := launchDigestV4(root, "bootstrap_capability_commit_sha256")
	readback, readbackErr := launchDigestV4(
		root, "candidate_receipt_seal_readback_sha256",
	)
	program, programErr := launchDigestV4(root, "candidate_seccomp_profile_sha256")
	wantProgram, programOK := contract.Digest("candidate_seccomp_profile_sha256")
	if reservationErr != nil || adoptionErr != nil || commitErr != nil ||
		readbackErr != nil || programErr != nil || !programOK ||
		digestIsZero(reservation) || digestIsZero(adoption) || reservation == adoption ||
		digestIsZero(commit) || digestIsZero(readback) || program != wantProgram {
		return failure("CSE3009", "L6 bootstrap reservation digest shape drifted")
	}
	var identities []string
	if json.Unmarshal(root["bootstrap_capability_identity_sha256s"], &identities) != nil ||
		len(identities) != 9 {
		return failure("CSE3009", "L6 bootstrap capability identity shape drifted")
	}
	for index, text := range identities {
		identity, decodeErr := decodeDigestV6(text)
		if decodeErr != nil || digestIsZero(identity) ||
			hex.EncodeToString(identity[:]) != text {
			return failure("CSE3009", "L6 bootstrap capability identity %d is invalid", index)
		}
	}
	return nil
}

func validateBootstrapReservationRecordsV6(
	contract CaptureContractV10,
	reservation CandidatePrivateSinkReservationV2,
	adoption CandidateReceiptSinkAdoptionV1,
) ([32]byte, [32]byte, error) {
	if !trustedCaptureContractV10(contract) {
		return [32]byte{}, [32]byte{},
			failure("CSE3002", "C10 bootstrap reservation contract is not trusted")
	}
	identity := contract.ExecutionIdentityV1()
	if reservation.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		reservation.ExecutionGenerationID != identity.ExecutionGenerationID ||
		adoption.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		adoption.ExecutionGenerationID != identity.ExecutionGenerationID {
		return [32]byte{}, [32]byte{},
			failure("CSE3002", "bootstrap reservation execution identity drifted")
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	candidateProgram, ok := contract.Digest("candidate_seccomp_profile_sha256")
	if !ok || digestIsZero(candidateProgram) ||
		adoption.PrivateSinkReservationSHA256 != reservationSHA256 ||
		adoption.CandidateProgramSHA256 != candidateProgram {
		return [32]byte{}, [32]byte{},
			failure("CSE3002", "bootstrap reservation adoption authority drifted")
	}
	adoptionSHA256, err := adoption.DigestV1()
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	return reservationSHA256, adoptionSHA256, nil
}

func bootstrapReservationReplayProfileV6() map[string]any {
	return map[string]any{
		"name":                       "ControlSealBootstrapReservationReplayV1",
		"abi":                        1,
		"prepare_digest_field":       "candidate_private_sink_reservation_sha256",
		"prepare_digest_profile":     "CandidatePrivateSinkReservationV2",
		"prepare_boundary":           "BEFORE_CANDIDATE_PREPARE_ACK",
		"prepare_observation":        "PRE_PREPARE_FD199_EBADF_ONLY",
		"post_commit_digest_field":   "candidate_receipt_sink_adoption_sha256",
		"post_commit_digest_profile": "CandidateReceiptSinkAdoptionV1",
		"post_commit_boundary":       "AFTER_CONTROLLER_RO_RECEIPT_SEAL_READBACK",
		"post_commit_proof_source": "EXACT_C5_R2_CONTROL_FLOW_PLUS_" +
			"CONTROLLER_RO_RECEIPT_SEAL_READBACK",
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
			"CONTROLLER_RO_RECEIPT_SEAL_READBACK",
			"CANDIDATE_RECEIPT_SINK_ADOPTION_DIGEST",
		},
		"prepare_digest_future_observation": "FORBIDDEN",
		"use_before_commit":                 "FORBIDDEN",
		"wire_change":                       "NONE",
	}
}

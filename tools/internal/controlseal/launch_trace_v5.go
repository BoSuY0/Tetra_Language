package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

var launchContextExchangeOrderV5 = []string{
	"CANDIDATE_CONTEXT",
	"WORKER_CONTEXT",
	"CANDIDATE_HELLO",
	"WORKER_HELLO",
}

// TraceLaunchContextFieldsV5 renders the exact L5 fields from the successful
// C9 controller exchange. It does not infer any packet or credential.
func TraceLaunchContextFieldsV5(
	contract CaptureContractV9,
	result ProtectedTraceBootstrapResultV9,
) (map[string]any, error) {
	candidate, worker, err := validateLaunchContextResultV5(contract, result)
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

func validateLaunchContextResultV5(
	contract CaptureContractV9,
	result ProtectedTraceBootstrapResultV9,
) (ControlSealPreTraceLaunchContextV1, ControlSealPreTraceLaunchContextV1, error) {
	wantCandidate, wantWorker, err := preTraceLaunchContextsV1(contract)
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	candidate, err := ParseControlSealPreTraceLaunchContextV1(
		result.CandidateLaunchContext[:], TraceRoleCandidate,
	)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(candidate, wantCandidate) != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L5 candidate launch context differs from C9")
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(
		result.WorkerLaunchContext[:], TraceRoleWorker,
	)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(worker, wantWorker) != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L5 worker launch context differs from C9")
	}
	wantCandidateHello, err := ProtectedTraceHelloFromLaunchContextV1(candidate)
	if err != nil || result.CandidateHello != wantCandidateHello {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L5 candidate Hello differs from its context")
	}
	wantWorkerHello, err := ProtectedTraceHelloFromLaunchContextV1(worker)
	if err != nil || result.WorkerHello != wantWorkerHello {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L5 worker Hello differs from its context")
	}
	if !validLaunchHelloObservationV5(result.CandidateHelloObservation) ||
		!validLaunchHelloObservationV5(result.WorkerHelloObservation) ||
		result.CandidateHelloObservation.Credentials[0].PID ==
			result.WorkerHelloObservation.Credentials[0].PID {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L5 Hello credential observation is invalid")
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS &&
		result.WorkerHelloReceivedNS <= result.Transcript.Exchange.Candidate.RequestSentNS) {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L5 context and Hello time order drifted")
	}
	exchangeInput := TraceAuthorityExchangeInputV9{
		Contract:                     contract,
		AttemptBindingSHA256:         candidate.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    sha256.Sum256(result.CandidateHello[:]),
		WorkerTraceHelloSHA256:       sha256.Sum256(result.WorkerHello[:]),
		CandidatePIDFDIdentitySHA256: result.CandidateProcessIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    result.WorkerProcessIdentitySHA256,
	}
	if err := validateProtectedTraceBootstrapTranscriptV9(
		contract, exchangeInput, result.Transcript,
	); err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L5 trace transcript differs from its context exchange: %v", err)
	}
	return candidate, worker, nil
}

func validLaunchHelloObservationV5(observation PacketObservation) bool {
	return observation.PayloadBytes == ProtectedTraceHelloBytesV1 &&
		observation.RightsCount == 0 &&
		len(observation.Credentials) == 1 &&
		observation.Credentials[0].PID != 0 &&
		observation.ReceiveFlags == MessageCmsgCloexec &&
		observation.MessageFlags == 0
}

func validateLaunchContextFieldsV5(
	contract CaptureContractV9,
	launchRaw []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(launchRaw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L5 launch receipt is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L5 launch receipt: %v", err)
	}
	if launchStringV4(root, "schema") != "tetra.v1.control-seal-evidence-launch-receipt.v5" {
		return failure("CSE3009", "old or malformed L5 launch receipt schema")
	}
	wantCandidate, wantWorker, err := preTraceLaunchContextsV1(contract)
	if err != nil {
		return failure("CSE3009", "C9 launch-context authority is invalid: %v", err)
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
		return failure("CSE3009", "L5 candidate context differs from C9")
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(workerRaw, TraceRoleWorker)
	if err != nil || ValidateControlSealPreTraceLaunchContextV1(worker, wantWorker) != nil {
		return failure("CSE3009", "L5 worker context differs from C9")
	}
	candidateDigest, _ := candidate.DigestV1()
	workerDigest, _ := worker.DigestV1()
	pairDigest, _ := ControlSealPreTraceLaunchContextPairDigestV1(candidate, worker)
	if !launchDigestEqualsV5(root, "candidate_launch_context_sha256", candidateDigest) ||
		!launchDigestEqualsV5(root, "worker_launch_context_sha256", workerDigest) ||
		!launchDigestEqualsV5(root, "launch_context_pair_sha256", pairDigest) {
		return failure("CSE3009", "L5 launch-context digest drifted")
	}
	if !launchJSONEqualsV5(root, "launch_context_exchange_order", launchContextExchangeOrderV5) ||
		!launchJSONEqualsV5(root, "launch_context_rights_counts", []uint32{0, 0}) ||
		!launchJSONEqualsV5(root, "launch_context_credentials_cmsg_counts", []uint32{1, 1}) ||
		!launchJSONEqualsV5(root, "launch_context_receive_flags", []string{
			"MSG_CMSG_CLOEXEC", "MSG_CMSG_CLOEXEC",
		}) || !bytes.Equal(root["launch_context_retry_count"], []byte("0")) {
		return failure("CSE3009", "L5 launch-context packet shape drifted")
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
		return failure("CSE3009", "L5 launch-context monotonic order drifted")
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
		return failure("CSE3009", "L5 Hello bytes or digest drifted")
	}
	candidateCredential, err := launchCredentialV4(root, "candidate_trace_hello_credential")
	if err != nil {
		return err
	}
	workerCredential, err := launchCredentialV4(root, "worker_trace_hello_credential")
	if err != nil || candidateCredential.PID == workerCredential.PID {
		return failure("CSE3009", "L5 Hello credential drifted")
	}
	callsite, err := launchDigestV4(root, "capture_ready_callsite_sha256")
	wantCallsite, ok := contract.Digest("capture_ready_callsite_sha256")
	if err != nil || !ok || callsite != wantCallsite ||
		candidate.CaptureReadyCallsiteSHA256 != callsite {
		return failure("CSE3009", "L5 CaptureReady callsite differs from C9 context")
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
		return failure("CSE3009", "L5 Hello digest differs from signed trace requests")
	}
	return nil
}

func launchDigestEqualsV5(
	root map[string]json.RawMessage,
	name string,
	want [32]byte,
) bool {
	got, err := launchDigestV4(root, name)
	return err == nil && got == want
}

func launchJSONEqualsV5(
	root map[string]json.RawMessage,
	name string,
	want any,
) bool {
	encoded, err := json.Marshal(want)
	return err == nil && bytes.Equal(root[name], encoded)
}

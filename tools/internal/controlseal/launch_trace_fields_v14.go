package controlseal

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// TraceLaunchContextFieldsV10 renders the active C14 pre-trace exchange for
// the L10 launch receipt.
func TraceLaunchContextFieldsV10(
	contract CaptureContractV14,
	result ProtectedTraceBootstrapResultV14,
) (map[string]any, error) {
	candidate, worker, err := validateLaunchContextResultV14(contract, result)
	if err != nil {
		return nil, err
	}
	return traceLaunchContextFieldsV10(candidate, worker, result)
}

func traceLaunchContextFieldsV10(
	candidate ControlSealPreTraceLaunchContextV1,
	worker ControlSealPreTraceLaunchContextV1,
	result ProtectedTraceBootstrapResultV14,
) (map[string]any, error) {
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

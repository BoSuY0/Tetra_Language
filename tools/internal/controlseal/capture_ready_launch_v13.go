package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

// TraceLaunchContextFieldsV13 renders the unchanged C15 pre-trace exchange
// for the active L13 receipt and binds each Hello to its launched endpoint.
func TraceLaunchContextFieldsV13(
	contract CaptureContractV15,
	result ProtectedTraceBootstrapResultV15,
) (map[string]any, error) {
	candidate, worker, err := validateLaunchContextResultV15(contract, result)
	if err != nil {
		return nil, err
	}
	if result.Candidate.Process == nil || result.Candidate.Process.Pid <= 0 ||
		result.Worker.Process == nil || result.Worker.Process.Pid <= 0 ||
		result.CandidateHelloObservation.Credentials[0].PID !=
			uint32(result.Candidate.Process.Pid) ||
		result.WorkerHelloObservation.Credentials[0].PID !=
			uint32(result.Worker.Process.Pid) {
		return nil, failure(
			"CSE3009",
			"L13 Hello credentials differ from the launched endpoints",
		)
	}
	return traceLaunchContextFieldsV10(candidate, worker, result)
}

// CaptureReadyLaunchFieldsV13 copies the exact C15 Ready admission result into
// L13. It validates the complete projection before returning any fields.
func CaptureReadyLaunchFieldsV13(
	contract CaptureContractV15,
	bootstrap ProtectedTraceBootstrapResultV15,
	result CaptureReadyAdmissionResultV15,
) (map[string]any, error) {
	if len(result.ReadyObservation.Credentials) != 1 {
		return nil, failure("CSE3009", "L13 Ready credential observation is not singular")
	}
	accepted, err := ParseCaptureReadyAcceptedV1(result.AcceptedWire[:])
	if err != nil || accepted != result.Accepted {
		return nil, failure("CSE3009", "L13 ReadyAccepted wire differs from admission")
	}
	acceptedSHA256, err := accepted.DigestV1()
	if err != nil || acceptedSHA256 != result.AcceptedSHA256 {
		return nil, failure("CSE3009", "L13 ReadyAccepted digest differs from admission")
	}
	credential := result.ReadyObservation.Credentials[0]
	fields := map[string]any{
		"capture_ready_sha256":         hex.EncodeToString(result.ReadySHA256[:]),
		"capture_ready_hex":            hex.EncodeToString(result.ReadyWire[:]),
		"capture_ready_replay_profile": captureReadyReplayProfileV13(),
		"capture_ready_payload_bytes":  result.ReadyObservation.PayloadBytes,
		"capture_ready_rights_count":   result.ReadyObservation.RightsCount,
		"capture_ready_credentials_cmsg_count": uint32(
			len(result.ReadyObservation.Credentials),
		),
		"capture_ready_receive_flags":  "MSG_CMSG_CLOEXEC",
		"capture_ready_message_flags":  result.ReadyObservation.MessageFlags,
		"capture_ready_credential_pid": credential.PID,
		"capture_ready_credential_uid": credential.UID,
		"capture_ready_credential_gid": credential.GID,
		"capture_ready_candidate_pidfd_identity_sha256": hex.EncodeToString(
			result.CandidatePIDFDIdentitySHA256[:],
		),
		"capture_ready_candidate_starttime_ticks_u64": strconv.FormatUint(
			result.CandidateStarttimeTicks,
			10,
		),
		"capture_ready_candidate_trace_state_sha256": hex.EncodeToString(
			result.CandidateTraceStateSHA256[:],
		),
		"capture_ready_received_monotonic_ns_u64": strconv.FormatUint(
			result.ReadyReceivedMonotonicNS,
			10,
		),
		"capture_ready_callsite_sha256": hex.EncodeToString(
			result.Ready.CaptureReadyCallsiteSHA256[:],
		),
		"capture_ready_reauthentication_sha256": hex.EncodeToString(
			result.ControllerReauthenticationSHA256[:],
		),
		"capture_ready_accepted_sha256": hex.EncodeToString(
			result.AcceptedSHA256[:],
		),
		"capture_ready_accepted_sent_monotonic_ns_u64": strconv.FormatUint(
			result.AcceptedSentMonotonicNS,
			10,
		),
		"terminal_deadline_monotonic_ns_u64": strconv.FormatUint(
			result.Ready.TerminalDeadlineMonotonicNS,
			10,
		),
	}
	traceFields, err := TraceAuthorityLaunchFieldsV4(bootstrap.Transcript)
	if err != nil {
		return nil, err
	}
	contextFields, err := TraceLaunchContextFieldsV13(contract, bootstrap)
	if err != nil {
		return nil, err
	}
	validation := map[string]any{
		"schema": "tetra.v1.control-seal-evidence-launch-receipt.v13",
	}
	for _, source := range []map[string]any{traceFields, contextFields, fields} {
		for name, value := range source {
			if _, duplicate := validation[name]; duplicate {
				return nil, failure("CSE3009", "duplicate L13 launch field %s", name)
			}
			validation[name] = value
		}
	}
	encoded, err := json.Marshal(validation)
	if err != nil {
		return nil, failure("CSE3009", "encode L13 Ready projection: %v", err)
	}
	raw, err := canonical.CanonicalizeBounded(encoded, rawBundleJSONSlotV2)
	if err != nil {
		return nil, failure("CSE3009", "canonicalize L13 Ready projection: %v", err)
	}
	tracePair := append(
		append([]byte(nil), bootstrap.Transcript.Exchange.Candidate.Response[:]...),
		bootstrap.Transcript.Exchange.Worker.Response[:]...,
	)
	if err := ValidateCaptureReadyObservationLaunchFieldsV13(
		contract,
		raw,
		tracePair,
	); err != nil {
		return nil, err
	}
	return fields, nil
}

// ValidateCaptureReadyObservationLaunchFieldsV13 replays the exact Ready wire,
// kernel observation, credential roles, process state, and reauthentication.
func ValidateCaptureReadyObservationLaunchFieldsV13(
	contract CaptureContractV15,
	launchRaw []byte,
	tracePair []byte,
) error {
	canonicalRaw, err := canonical.CanonicalizeBounded(
		launchRaw,
		rawBundleJSONSlotV2,
	)
	if err != nil || !bytes.Equal(launchRaw, canonicalRaw) {
		return failure("CSE3009", "L13 Ready receipt is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(launchRaw, &root); err != nil {
		return failure("CSE3009", "decode L13 Ready receipt: %v", err)
	}
	if launchStringV4(root, "schema") !=
		"tetra.v1.control-seal-evidence-launch-receipt.v13" ||
		!trustedCaptureContractV15(contract) {
		return failure("CSE3009", "old or malformed C15/L13 Ready authority")
	}
	profileRaw, err := json.Marshal(captureReadyReplayProfileV13())
	if err != nil || !bytes.Equal(root["capture_ready_replay_profile"], profileRaw) {
		return failure("CSE3009", "L13 Ready replay profile drifted")
	}
	if !captureReadyObservationShapeV13(root) {
		return failure("CSE3009", "L13 Ready packet observation shape drifted")
	}

	readyWire, err := launchHexV4(
		root,
		"capture_ready_hex",
		ControlSealCaptureReadyBytesV1,
	)
	if err != nil {
		return err
	}
	ready, err := ParseCaptureReadyV1(readyWire)
	if err != nil {
		return failure("CSE3009", "parse exact L13 Ready wire: %v", err)
	}
	readySHA256, err := ready.DigestV1()
	if err != nil || !launchDigestEqualsV5(
		root,
		"capture_ready_sha256",
		readySHA256,
	) {
		return failure("CSE3009", "L13 Ready wire digest drifted")
	}
	if err := validateCaptureReadyStaticAuthorityV13(
		contract,
		ready,
		readySHA256,
		tracePair,
	); err != nil {
		return err
	}

	readyCredential, err := launchCredentialV4(root, "capture_ready_credential")
	if err != nil {
		return err
	}
	candidateHello, err := launchCredentialV4(
		root,
		"candidate_trace_hello_credential",
	)
	if err != nil || readyCredential != candidateHello {
		return failure(
			"CSE3009",
			"L13 Ready credential differs from the bootstrapped candidate Hello",
		)
	}
	candidateRequest, err := launchCredentialV4(
		root,
		"candidate_trace_request_credential",
	)
	if err != nil {
		return err
	}
	workerRequest, workerErr := launchCredentialV4(
		root,
		"worker_trace_request_credential",
	)
	finalizeRequest, finalizeErr := launchCredentialV4(
		root,
		"trace_finalize_request_credential",
	)
	if workerErr != nil || finalizeErr != nil ||
		candidateRequest != workerRequest ||
		candidateRequest != finalizeRequest ||
		candidateRequest.PID == readyCredential.PID {
		return failure(
			"CSE3009",
			"L13 candidate Ready and controller trace-request roles drifted",
		)
	}

	pidfdIdentity, err := launchDigestV4(
		root,
		"capture_ready_candidate_pidfd_identity_sha256",
	)
	if err != nil {
		return err
	}
	starttime, err := launchSemanticU64V4(
		root,
		"capture_ready_candidate_starttime_ticks_u64",
	)
	if err != nil {
		return err
	}
	traceState, err := launchDigestV4(
		root,
		"capture_ready_candidate_trace_state_sha256",
	)
	if err != nil {
		return err
	}
	candidateTrace := tracePair[:TraceResponseBytesV1]
	traceProcessIdentity := digestAt(candidateTrace, 160)
	traceStarttime := binary.LittleEndian.Uint64(candidateTrace[384:392])
	if pidfdIdentity != ready.CandidateIdentitySHA256 ||
		pidfdIdentity != traceProcessIdentity ||
		traceState != pidfdIdentity ||
		starttime != traceStarttime {
		return failure(
			"CSE3009",
			"L13 Ready pidfd, starttime, or trace state differs from TRACE",
		)
	}

	receivedNS, err := launchSemanticU64V4(
		root,
		"capture_ready_received_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	acceptedSentNS, err := launchSemanticU64V4(
		root,
		"capture_ready_accepted_sent_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	deadlineNS, err := launchSemanticU64V4(
		root,
		"terminal_deadline_monotonic_ns_u64",
	)
	if err != nil {
		return err
	}
	attestationReceivedNS, err := launchSemanticU64V4(
		root,
		"trace_attestation_received_monotonic_ns_u64",
	)
	if err != nil || deadlineNS != ready.TerminalDeadlineMonotonicNS ||
		!(attestationReceivedNS < receivedNS &&
			receivedNS < acceptedSentNS &&
			acceptedSentNS <= deadlineNS) ||
		deadlineNS-receivedNS > captureReadyDeadlineRemainingMaxNSV15 {
		return failure("CSE3009", "L13 Ready timing or deadline chain drifted")
	}

	controllerIdentity, ok := contract.Digest("controller_identity_sha256")
	if !ok {
		return failure("CSE3009", "C15 controller identity is absent")
	}
	reauthenticationSHA256, err := captureReadyReauthenticationDigestV1(
		ready.AttemptBindingSHA256,
		ready.ExecutionGenerationID,
		readySHA256,
		pidfdIdentity,
		starttime,
		traceState,
		controllerIdentity,
		receivedNS,
	)
	if err != nil || !launchDigestEqualsV5(
		root,
		"capture_ready_reauthentication_sha256",
		reauthenticationSHA256,
	) {
		return failure("CSE3009", "L13 Ready reauthentication replay drifted")
	}
	accepted := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             ready.AttemptBindingSHA256,
		CaptureReadySHA256:               readySHA256,
		ControllerReauthenticationSHA256: reauthenticationSHA256,
	}
	acceptedSHA256, err := accepted.DigestV1()
	if err != nil || !launchDigestEqualsV5(
		root,
		"capture_ready_accepted_sha256",
		acceptedSHA256,
	) {
		return failure("CSE3009", "L13 ReadyAccepted replay drifted")
	}
	return nil
}

func validateCaptureReadyStaticAuthorityV13(
	contract CaptureContractV15,
	ready CaptureReadyV1,
	readySHA256 [32]byte,
	tracePair []byte,
) error {
	if len(tracePair) != TraceResponseBytesV1*2 {
		return failure("CSE3009", "L13 TRACE object is not one exact pair")
	}
	if err := validateTracePairV1(tracePair); err != nil {
		return failure("CSE3009", "validate L13 TRACE pair: %v", err)
	}
	role, attempt, err := validateTraceReceiptV1(tracePair[:TraceResponseBytesV1])
	identity := contract.ExecutionIdentityV1()
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	receiptSinkPolicy, sinkOK := contract.Digest("receipt_sink_policy_sha256")
	captureReadyCallsite, callsiteOK := contract.Digest("capture_ready_callsite_sha256")
	candidateTraceSHA256 := sha256.Sum256(tracePair[:TraceResponseBytesV1])
	terminalStateSHA256, terminalErr := captureReadyTerminalStateDigestV1(ready)
	if err != nil || role != TraceRoleCandidate ||
		attempt != identity.AttemptBindingSHA256 ||
		!controllerOK || !sinkOK || !callsiteOK || terminalErr != nil ||
		ready.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		ready.ExecutionGenerationID != identity.ExecutionGenerationID ||
		ready.ControllerIdentitySHA256 != controllerIdentity ||
		ready.CandidateTraceReceiptSHA256 != candidateTraceSHA256 ||
		ready.CaptureContractSHA256 != contract.SHA256 ||
		ready.ReceiptSinkPolicySHA256 != receiptSinkPolicy ||
		ready.CaptureReadyCallsiteSHA256 != captureReadyCallsite ||
		ready.TerminalStateSHA256 != terminalStateSHA256 ||
		digestIsZero(readySHA256) {
		return failure("CSE3009", "L13 Ready differs from C15 or exact TRACE")
	}
	return nil
}

func captureReadyObservationShapeV13(root map[string]json.RawMessage) bool {
	return bytes.Equal(
		root["capture_ready_payload_bytes"],
		[]byte(strconv.Itoa(ControlSealCaptureReadyBytesV1)),
	) &&
		bytes.Equal(root["capture_ready_rights_count"], []byte("0")) &&
		bytes.Equal(root["capture_ready_credentials_cmsg_count"], []byte("1")) &&
		launchStringV4(root, "capture_ready_receive_flags") ==
			"MSG_CMSG_CLOEXEC" &&
		bytes.Equal(root["capture_ready_message_flags"], []byte("0"))
}

func captureReadyReplayProfileV13() map[string]any {
	return map[string]any{
		"name":                         "ControlSealCaptureReadyReplayV3",
		"abi":                          3,
		"authority_profile":            "ControlSealCaptureReadyAuthorityV1",
		"evidence_schema":              "L13",
		"ready_wire_source":            "EXACT_512_BYTES_FROM_CAPTURE_READY_HEX",
		"ready_wire_digest_field":      "capture_ready_sha256",
		"ready_accepted_digest_source": "EXACT_CAPTURE_READY_ACCEPTED_V1",
		"ready_observation_source":     "EXACT_L13_CAPTURE_READY_KERNEL_OBSERVATION_FIELDS",
		"kernel_observation_fields": []string{
			"capture_ready_payload_bytes",
			"capture_ready_rights_count",
			"capture_ready_credentials_cmsg_count",
			"capture_ready_receive_flags",
			"capture_ready_message_flags",
			"capture_ready_credential_pid",
			"capture_ready_credential_uid",
			"capture_ready_credential_gid",
			"capture_ready_candidate_pidfd_identity_sha256",
			"capture_ready_candidate_starttime_ticks_u64",
			"capture_ready_candidate_trace_state_sha256",
		},
		"credential_equality_chain": []string{
			"L13_CAPTURE_READY_SCM_CREDENTIALS",
			"C15_BOOTSTRAPPED_CANDIDATE_PID_UID_GID",
			"L13_CANDIDATE_TRACE_HELLO_SCM_CREDENTIALS",
		},
		"trace_request_credential_role":   "CONTROLLER_NOT_CANDIDATE",
		"trace_request_credential_replay": "EXACT_SIGNED_TRACE_TRANSCRIPT_CONTROLLER_CREDENTIAL",
		"reauthentication_digest_domain":  "tetra.control-seal.capture-ready-reauth.v1\x00",
		"reauthentication_digest_preimage": []string{
			"DOMAIN",
			"ATTEMPT_BINDING_SHA256",
			"EXECUTION_GENERATION_ID",
			"CAPTURE_READY_SHA256",
			"CANDIDATE_PIDFD_IDENTITY_SHA256",
			"CANDIDATE_STARTTIME_TICKS_U64LE",
			"CANDIDATE_TRACE_STATE_SHA256",
			"CONTROLLER_IDENTITY_SHA256",
			"CAPTURE_READY_RECEIVED_MONOTONIC_NS_U64LE",
		},
		"pidfd_identity_equality_chain": []string{
			"L13_CAPTURE_READY_CANDIDATE_PIDFD_IDENTITY",
			"C15_CANDIDATE_PROCESS_IDENTITY",
			"TRACE_CANDIDATE_RECEIPT_PROCESS_IDENTITY",
		},
		"starttime_equality_chain": []string{
			"L13_CAPTURE_READY_CANDIDATE_STARTTIME",
			"TRACE_CANDIDATE_RECEIPT_STARTTIME",
		},
		"trace_state_equality_chain": []string{
			"L13_CAPTURE_READY_CANDIDATE_TRACE_STATE",
			"C15_CANDIDATE_PROCESS_IDENTITY",
			"TRACE_CANDIDATE_RECEIPT_PROCESS_IDENTITY",
		},
		"candidate_terminal_claim_fields": []string{
			"control_page_sha256",
			"evidence_page_sha256",
			"plan_extent_sha256",
			"terminal_state_sha256",
			"memory_root_generation",
			"lifecycle_generation",
			"terminal_evidence_sequence",
			"terminal_deadline_monotonic_ns",
			"control_page_base",
			"evidence_page_base",
			"plan_extent_base",
		},
		"independent_capture_source": "EXACT_S3_STOPPED_WORKER_TWO_PASS_BYTES_AND_PROC_METADATA",
		"page_digest_equalities": map[string][]string{
			"control_page_sha256": {
				"control_page_pass1_sha256",
				"control_page_pass2_sha256",
			},
			"evidence_page_sha256": {
				"evidence_page_pass1_sha256",
				"evidence_page_pass2_sha256",
			},
			"plan_extent_sha256": {
				"plan_page_pass1_sha256",
				"plan_page_pass2_sha256",
			},
		},
		"mapping_authority":        "INDEPENDENT_PARSE_OF_EXACT_TWO_MAPS_SNAPSHOTS_AND_CAPTURED_EXTENTS",
		"terminal_state_authority": "INDEPENDENT_PARSE_OF_EXACT_S3_CAPTURED_CONTROL_EVIDENCE_AND_PLAN_BYTES",
		"deadline_equality_chain": []string{
			"CAPTURE_READY_V1",
			"L13_TERMINAL_DEADLINE",
			"BOOTSTRAP_ENVELOPE",
			"S3_TERMINAL_DEADLINE",
		},
		"ready_digest_equality_chain": []string{
			"CAPTURE_READY_V1",
			"CAPTURE_READY_ACCEPTED_V1",
			"L13",
			"S3",
			"X3",
			"Y2",
			"V3",
		},
		"replay_order": []string{
			"DECODE_EXACT_READY_HEX",
			"PARSE_FIXED_READY_WIRE",
			"RECOMPUTE_READY_SHA256",
			"REPLAY_EXACT_L13_KERNEL_PACKET_OBSERVATION",
			"RECOMPUTE_CONTROLLER_REAUTHENTICATION_FROM_L13_PREIMAGE",
			"COMPARE_L13_PIDFD_START_AND_TRACE_TO_EXACT_TRACE_RECEIPT",
			"REQUIRE_TWO_CAPTURE_PASSES_BYTE_IDENTICAL",
			"RECOMPUTE_THREE_EXTENT_DIGESTS_FOR_BOTH_PASSES",
			"COMPARE_READY_DIGEST_CLAIMS_TO_ALL_SIX_PASS_DIGESTS",
			"PARSE_TWO_MAPS_SNAPSHOTS_AND_COMPARE_BASES_AND_EXTENTS",
			"PARSE_CAPTURED_TERMINAL_STATE_FIELDS",
			"RECOMPUTE_TERMINAL_STATE_V1",
			"COMPARE_DEADLINE_EQUALITY_AND_TIME_BOUNDS",
			"COMPARE_READY_DIGEST_THROUGH_ACCEPTED_L13_S3_X3_Y2_V3",
			"ALLOW_TECHNICAL_PROMOTION_ONLY_AFTER_ALL_EQUALITIES",
		},
		"candidate_claim_as_preaccept_controller_authority": "FORBIDDEN",
		"digest_only_ready":                   "FORBIDDEN",
		"producer_rebuilt_ready":              "FORBIDDEN",
		"producer_verdict":                    "FORBIDDEN",
		"promotion_before_replay":             "FORBIDDEN",
		"promotion_before_observation_replay": "FORBIDDEN",
		"digest_only_observation":             "FORBIDDEN",
		"retry_or_fallback":                   "FORBIDDEN",
	}
}

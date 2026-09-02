//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"strconv"
	"testing"
)

func TestCSE3009CaptureReadyLaunchFieldsV13PreserveExactAdmissionObservation(
	t *testing.T,
) {
	endpoint := startCaptureReadyEndpointTestV10(t, false)
	expectation, ready := captureReadyExpectationFixtureV15(t, endpoint)
	writeCaptureReadyFixtureV10(t, endpoint, ready)
	result, err := receiveAndAcceptCaptureReadyV15(
		expectation,
		captureReadyDependenciesFixtureV15(endpoint, expectation),
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.CandidatePIDFDIdentitySHA256 !=
		expectation.Bootstrap.CandidateProcessIdentitySHA256 ||
		result.CandidateStarttimeTicks != expectation.CandidateStarttime ||
		result.CandidateTraceStateSHA256 != expectation.CandidateTraceStateSHA256 {
		t.Fatalf("L13 admission process observation drifted: %+v", result)
	}
	fields, err := CaptureReadyLaunchFieldsV13(
		expectation.Contract,
		expectation.Bootstrap,
		result,
	)
	if err != nil {
		t.Fatal(err)
	}
	credential := result.ReadyObservation.Credentials[0]
	if fields["capture_ready_payload_bytes"] != uint64(ControlSealCaptureReadyBytesV1) ||
		fields["capture_ready_rights_count"] != uint32(0) ||
		fields["capture_ready_credentials_cmsg_count"] != uint32(1) ||
		fields["capture_ready_receive_flags"] != "MSG_CMSG_CLOEXEC" ||
		fields["capture_ready_message_flags"] != uint32(0) ||
		fields["capture_ready_credential_pid"] != credential.PID ||
		fields["capture_ready_credential_uid"] != credential.UID ||
		fields["capture_ready_credential_gid"] != credential.GID ||
		fields["capture_ready_candidate_pidfd_identity_sha256"] !=
			hex.EncodeToString(result.CandidatePIDFDIdentitySHA256[:]) ||
		fields["capture_ready_candidate_starttime_ticks_u64"] !=
			strconv.FormatUint(result.CandidateStarttimeTicks, 10) ||
		fields["capture_ready_candidate_trace_state_sha256"] !=
			hex.EncodeToString(result.CandidateTraceStateSHA256[:]) {
		t.Fatalf("L13 launch fields did not preserve the admission observation: %#v", fields)
	}
	if err := endpoint.command.Wait(); err != nil {
		t.Fatalf("C15 candidate Ready endpoint: %v", err)
	}
}

func TestCSE3009CaptureReadyLaunchFieldsV13ReplayExactCredentialRoles(
	t *testing.T,
) {
	contract, launchFields, tracePair := captureReadyLaunchFixtureV13(t)
	raw := canonicalJSONV6(t, launchFields)
	if err := ValidateCaptureReadyObservationLaunchFieldsV13(
		contract,
		raw,
		tracePair,
	); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(map[string]any){
		"old schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v12"
		},
		"payload length": func(value map[string]any) {
			value["capture_ready_payload_bytes"] = float64(511)
		},
		"rights count": func(value map[string]any) {
			value["capture_ready_rights_count"] = float64(1)
		},
		"credential cmsg count": func(value map[string]any) {
			value["capture_ready_credentials_cmsg_count"] = float64(0)
		},
		"receive flags": func(value map[string]any) {
			value["capture_ready_receive_flags"] = "NONE"
		},
		"message flags": func(value map[string]any) {
			value["capture_ready_message_flags"] = float64(8)
		},
		"candidate credential": func(value map[string]any) {
			value["capture_ready_credential_pid"] =
				value["candidate_trace_request_credential_pid"]
		},
		"candidate hello credential": func(value map[string]any) {
			value["candidate_trace_hello_credential_pid"] = float64(1)
		},
		"controller request role": func(value map[string]any) {
			value["candidate_trace_request_credential_pid"] =
				value["capture_ready_credential_pid"]
		},
		"pidfd identity": func(value map[string]any) {
			value["capture_ready_candidate_pidfd_identity_sha256"] =
				hexDigestV6([]byte("substituted-l13-pidfd"))
		},
		"starttime": func(value map[string]any) {
			value["capture_ready_candidate_starttime_ticks_u64"] = "102"
		},
		"trace state": func(value map[string]any) {
			value["capture_ready_candidate_trace_state_sha256"] =
				hexDigestV6([]byte("substituted-l13-trace-state"))
		},
		"reauthentication": func(value map[string]any) {
			value["capture_ready_reauthentication_sha256"] =
				hexDigestV6([]byte("substituted-l13-reauthentication"))
		},
		"old credential chain": func(value map[string]any) {
			profile := value["capture_ready_replay_profile"].(map[string]any)
			chain := profile["credential_equality_chain"].([]any)
			profile["credential_equality_chain"] = append(
				chain,
				"L13_CANDIDATE_TRACE_REQUEST_SCM_CREDENTIALS",
			)
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, launchFields)
			mutate(mutated)
			if err := ValidateCaptureReadyObservationLaunchFieldsV13(
				contract,
				canonicalJSONV6(t, mutated),
				tracePair,
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func TestCSE3009LaunchContextV15ReplaysExactL13ContextAndHello(t *testing.T) {
	contract, fields, _ := captureReadyLaunchFixtureV13(t)
	raw := canonicalJSONV6(t, fields)
	if err := validateLaunchContextFieldsV15(contract, raw); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(map[string]any){
		"old schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v10"
		},
		"candidate Hello role": func(value map[string]any) {
			value["candidate_trace_hello_credential_pid"] =
				value["candidate_trace_request_credential_pid"]
		},
		"candidate Hello digest": func(value map[string]any) {
			value["candidate_trace_hello_sha256"] =
				hexDigestV6([]byte("substituted-v15-candidate-hello"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, fields)
			mutate(mutated)
			if err := validateLaunchContextFieldsV15(
				contract,
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func TestCSE3009LaunchReceiptTraceAuthorityV15RejectsPartialL13(t *testing.T) {
	contract, fields, tracePair := captureReadyLaunchFixtureV13(t)
	identity := contract.ExecutionIdentityV1()
	fields["attempt_binding_sha256"] = hex.EncodeToString(identity.AttemptBindingSHA256[:])
	fields["execution_generation_id"] = hex.EncodeToString(identity.ExecutionGenerationID[:])
	fields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	fields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	fields["capture_contract_sha256"] = hex.EncodeToString(contract.SHA256[:])
	fields["dirty"] = false
	if _, err := ValidateLaunchReceiptTraceAuthorityV15(
		contract,
		RuntimeInputBytesV15{},
		canonicalJSONV6(t, fields),
		tracePair,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("partial L13 failure = %v, want CSE3009", err)
	}
}

func captureReadyLaunchFixtureV13(
	t *testing.T,
) (CaptureContractV15, map[string]any, []byte) {
	t.Helper()
	endpoint := startCaptureReadyEndpointTestV10(t, false)
	expectation, ready := captureReadyExpectationFixtureV15(t, endpoint)
	bootstrap := expectation.Bootstrap
	candidateTrace := bootstrap.Transcript.Exchange.Candidate.Response
	workerTrace := bootstrap.Transcript.Exchange.Worker.Response
	tracePair := append(
		append([]byte(nil), candidateTrace[:]...),
		workerTrace[:]...,
	)
	starttime := binary.LittleEndian.Uint64(candidateTrace[384:392])
	receivedNS := bootstrap.Transcript.AttestationReceivedNS + 100
	readyWire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	readySHA256, err := ready.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	controllerIdentity, ok := expectation.Contract.Digest("controller_identity_sha256")
	if !ok {
		t.Fatal("C15 controller identity is absent")
	}
	reauthenticationSHA256, err := captureReadyReauthenticationDigestV1(
		ready.AttemptBindingSHA256,
		ready.ExecutionGenerationID,
		readySHA256,
		bootstrap.CandidateProcessIdentitySHA256,
		starttime,
		bootstrap.CandidateProcessIdentitySHA256,
		controllerIdentity,
		receivedNS,
	)
	if err != nil {
		t.Fatal(err)
	}
	accepted := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             ready.AttemptBindingSHA256,
		CaptureReadySHA256:               readySHA256,
		ControllerReauthenticationSHA256: reauthenticationSHA256,
	}
	acceptedWire, err := accepted.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	acceptedSHA256, err := accepted.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	credential := bootstrap.CandidateHelloObservation.Credentials[0]
	result := CaptureReadyAdmissionResultV15{
		CaptureReadyAdmissionResultV10: CaptureReadyAdmissionResultV10{
			Ready:                            ready,
			ReadySHA256:                      readySHA256,
			ReadyObservation:                 tracePacketObservation(512, 0, credential),
			ReadyReceivedMonotonicNS:         receivedNS,
			ControllerReauthenticationSHA256: reauthenticationSHA256,
			Accepted:                         accepted,
			AcceptedSHA256:                   acceptedSHA256,
			AcceptedSentMonotonicNS:          receivedNS + 10,
		},
		CandidatePIDFDIdentitySHA256: bootstrap.CandidateProcessIdentitySHA256,
		CandidateStarttimeTicks:      starttime,
		CandidateTraceStateSHA256:    bootstrap.CandidateProcessIdentitySHA256,
	}
	copy(result.ReadyWire[:], readyWire)
	copy(result.AcceptedWire[:], acceptedWire)

	traceFields, err := TraceAuthorityLaunchFieldsV4(bootstrap.Transcript)
	if err != nil {
		t.Fatal(err)
	}
	contextFields, err := TraceLaunchContextFieldsV13(expectation.Contract, bootstrap)
	if err != nil {
		t.Fatal(err)
	}
	readyFields, err := CaptureReadyLaunchFieldsV13(
		expectation.Contract,
		bootstrap,
		result,
	)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{
		"schema": "tetra.v1.control-seal-evidence-launch-receipt.v13",
	}
	for _, source := range []map[string]any{traceFields, contextFields, readyFields} {
		for key, value := range source {
			if _, exists := fields[key]; exists {
				t.Fatalf("duplicate L13 fixture field %s", key)
			}
			fields[key] = value
		}
	}
	if fields["candidate_trace_request_credential_pid"] ==
		fields["capture_ready_credential_pid"] {
		t.Fatal("fixture conflated controller request and candidate Ready credentials")
	}
	if sha256.Sum256(tracePair[:512]) != ready.CandidateTraceReceiptSHA256 {
		t.Fatal("fixture candidate TRACE digest drifted")
	}
	if credential.UID != uint32(os.Getuid()) || credential.GID != uint32(os.Getgid()) {
		t.Fatal("fixture candidate credential drifted")
	}
	return expectation.Contract, fields, tracePair
}

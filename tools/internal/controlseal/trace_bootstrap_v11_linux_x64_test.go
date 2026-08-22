//go:build linux && amd64

package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestCSE3001ProtectedTraceBootstrapV11UsesOnlyC11Authority(t *testing.T) {
	attempt := testDigest("protected-trace-bootstrap-v11-attempt")
	candidateIdentity := testDigest("protected-trace-v11-candidate-identity")
	workerIdentity := testDigest("protected-trace-v11-worker-identity")
	candidateELF := buildProtectedTraceEndpointFixtureV9(
		t,
		TraceRoleCandidate,
		traceResponseFixture(TraceRoleCandidate, attempt, candidateIdentity),
		"T4C11CAN",
	)
	workerELF := buildProtectedTraceEndpointFixtureV9(
		t,
		TraceRoleWorker,
		traceResponseFixture(TraceRoleWorker, attempt, workerIdentity),
		"T4C11WRK",
	)
	currentExecutable := []byte("capture-producer-controller-v11-executable")
	inputs := runtimeInputBytesV6Fixture()
	inputs.CandidateELF = candidateELF.raw
	inputs.WorkerELF = workerELF.raw
	inputs.ControllerELF = currentExecutable
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	contract := protectedTraceContractFixtureV11(
		t,
		inputs,
		currentExecutable,
		publicKey,
		attempt,
	)
	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	input := ProtectedTraceBootstrapInputV11{
		Closure: RuntimeInputClosureV11{
			Contract: contract,
			Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
		},
		AuthorityFD:         902,
		CandidateELFFD:      int(candidateELF.file.Fd()),
		WorkerELFFD:         int(workerELF.file.Fd()),
		DeadlineMonotonicNS: now + uint64((5 * time.Second).Nanoseconds()),
	}
	dependencies := protectedTraceBootstrapDependenciesV11{
		processIdentity: func(_ ProtectedEndpointV1, role uint32) ([32]byte, error) {
			switch role {
			case TraceRoleCandidate:
				return candidateIdentity, nil
			case TraceRoleWorker:
				return workerIdentity, nil
			default:
				return [32]byte{}, fmt.Errorf("unexpected role %d", role)
			}
		},
		exchange: func(exchangeInput TraceAuthorityExchangeInputV11) (
			TraceAuthorityTranscriptV1,
			error,
		) {
			candidateHello := traceHelloFixtureV1(TraceRoleCandidate, attempt)
			workerHello := traceHelloFixtureV1(TraceRoleWorker, attempt)
			if exchangeInput.Contract.SHA256 != contract.SHA256 ||
				exchangeInput.AttemptBindingSHA256 != attempt ||
				exchangeInput.CandidatePIDFDIdentitySHA256 != candidateIdentity ||
				exchangeInput.WorkerPIDFDIdentitySHA256 != workerIdentity ||
				exchangeInput.CandidateTraceHelloSHA256 != sha256.Sum256(candidateHello[:]) ||
				exchangeInput.WorkerTraceHelloSHA256 != sha256.Sum256(workerHello[:]) {
				return TraceAuthorityTranscriptV1{}, fmt.Errorf("C11 trace exchange input drifted")
			}
			return protectedTraceTranscriptFixtureV11(
				t,
				exchangeInput,
				publicKey,
				privateKey,
			), nil
		},
	}
	result, err := bootstrapProtectedTraceEndpointsV11(input, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	defer closeProtectedTraceBootstrapResultV11(&result)

	wantCandidate, wantWorker, err := preTraceLaunchContextsV11(contract)
	if err != nil {
		t.Fatal(err)
	}
	candidateContext, err := ParseControlSealPreTraceLaunchContextV1(
		result.CandidateLaunchContext[:],
		TraceRoleCandidate,
	)
	if err != nil {
		t.Fatal(err)
	}
	workerContext, err := ParseControlSealPreTraceLaunchContextV1(
		result.WorkerLaunchContext[:],
		TraceRoleWorker,
	)
	if err != nil {
		t.Fatal(err)
	}
	if candidateContext != wantCandidate || workerContext != wantWorker {
		t.Fatal("protected endpoints did not receive the exact C11 launch contexts")
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS &&
		result.WorkerHelloReceivedNS <= result.Transcript.Exchange.Candidate.RequestSentNS) {
		t.Fatal("C11 launch-context, Hello, and trace request order drifted")
	}
	fields, err := TraceAuthorityLaunchFieldsV4(result.Transcript)
	if err != nil {
		t.Fatal(err)
	}
	contextFields, err := TraceLaunchContextFieldsV7(contract, result)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range contextFields {
		fields[name] = value
	}
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v7"
	captureReadyCallsite, _ := contract.Digest("capture_ready_callsite_sha256")
	fields["capture_ready_callsite_sha256"] = hex.EncodeToString(
		captureReadyCallsite[:],
	)
	if err := validateLaunchContextFieldsV7(
		contract,
		canonicalJSONV6(t, fields),
	); err != nil {
		t.Fatal(err)
	}
	assertProtectedTraceEndpointMarkerV1(t, &result.Candidate, "T4C11CAN")
	assertProtectedTraceEndpointMarkerV1(t, &result.Worker, "T4C11WRK")

	mutated := result.Transcript
	mutated.Exchange.ContractSHA256 = testDigest("substituted-c10-contract")
	if err := validateProtectedTraceBootstrapTranscriptV11(
		contract,
		TraceAuthorityExchangeInputV11{
			Contract:                     contract,
			AttemptBindingSHA256:         attempt,
			CandidateTraceHelloSHA256:    sha256.Sum256(result.CandidateHello[:]),
			WorkerTraceHelloSHA256:       sha256.Sum256(result.WorkerHello[:]),
			CandidatePIDFDIdentitySHA256: candidateIdentity,
			WorkerPIDFDIdentitySHA256:    workerIdentity,
		},
		mutated,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("substituted transcript failure = %v, want CSE3001", err)
	}
}

func protectedTraceContractFixtureV11(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
	publicKey [ed25519.PublicKeySize]byte,
	attempt [32]byte,
) CaptureContractV11 {
	t.Helper()
	raw := captureContractV11RuntimeFixture(t, inputs, currentExecutable)
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	keyID := TraceAuthorityKeyIDV1(publicKey)
	peer := PeerIdentity{PID: 701, UID: 1000, GID: 1000}
	identity := TraceAuthorityEndpointIdentityV2(
		keyID,
		peer,
		0x1020_3040_5060_7080,
	)
	value["attempt_binding_sha256"] = hex.EncodeToString(attempt[:])
	value["trace_authority_public_key_ed25519_hex"] = hex.EncodeToString(publicKey[:])
	value["trace_authority_key_id_sha256"] = hex.EncodeToString(keyID[:])
	value["trace_authority_identity_sha256"] = hex.EncodeToString(identity[:])
	contract, err := ParseCaptureContractV11(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func protectedTraceTranscriptFixtureV11(
	t *testing.T,
	input TraceAuthorityExchangeInputV11,
	publicKey [ed25519.PublicKeySize]byte,
	privateKey ed25519.PrivateKey,
) TraceAuthorityTranscriptV1 {
	t.Helper()
	controller := PeerIdentity{
		PID: uint32(os.Getpid()),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}
	peer := PeerIdentity{PID: 701, UID: 1000, GID: 1000}
	cookie := uint64(0x1020_3040_5060_7080)
	identity, ok := input.Contract.Digest("trace_authority_identity_sha256")
	if !ok {
		t.Fatal("C11 trace authority identity absent")
	}
	candidateRequest, err := BuildTraceRequestV1(
		TraceRoleCandidate,
		0,
		input.AttemptBindingSHA256,
		input.CandidateTraceHelloSHA256,
		input.CandidatePIDFDIdentitySHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	workerRequest, err := BuildTraceRequestV1(
		TraceRoleWorker,
		1,
		input.AttemptBindingSHA256,
		input.WorkerTraceHelloSHA256,
		input.WorkerPIDFDIdentitySHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	base, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	exchange := TraceExchangeV1{
		ContractSHA256:          input.Contract.SHA256,
		AuthorityIdentitySHA256: identity,
		Peer:                    peer,
		SocketCookie:            cookie,
		Candidate: TraceRoleExchangeV1{
			Request:             candidateRequest,
			Response:            traceResponseFixture(TraceRoleCandidate, input.AttemptBindingSHA256, input.CandidatePIDFDIdentitySHA256),
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       base + 10,
			ResponseReceivedNS:  base + 20,
		},
		Worker: TraceRoleExchangeV1{
			Request:             workerRequest,
			Response:            traceResponseFixture(TraceRoleWorker, input.AttemptBindingSHA256, input.WorkerPIDFDIdentitySHA256),
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       base + 30,
			ResponseReceivedNS:  base + 40,
		},
	}
	finalize, _, err := BuildTraceFinalizeV1(exchange)
	if err != nil {
		t.Fatal(err)
	}
	provider := TraceAuthorityProviderObservationV1{
		CandidateRequestCredential:           controller,
		CandidateRequestCredentialsCmsgCount: 1,
		WorkerRequestCredential:              controller,
		WorkerRequestCredentialsCmsgCount:    1,
		CandidateRequestReceivedNS:           base + 11,
		CandidateResponseSentNS:              base + 19,
		WorkerRequestReceivedNS:              base + 31,
		WorkerResponseSentNS:                 base + 39,
	}
	attestation, _, err := BuildTraceAuthorityAttestationV1(
		exchange,
		finalize,
		TraceAuthorityKeyIDV1(publicKey),
		provider,
		privateKey,
	)
	if err != nil {
		t.Fatal(err)
	}
	return TraceAuthorityTranscriptV1{
		Exchange:               exchange,
		PublicKey:              publicKey,
		KeyID:                  TraceAuthorityKeyIDV1(publicKey),
		Finalize:               finalize,
		FinalizeObservation:    tracePacketObservation(TraceFinalizeBytesV1, 0, controller),
		FinalizeSentNS:         base + 50,
		Attestation:            attestation,
		AttestationObservation: tracePacketObservation(TraceAttestationBytesV1, 0, peer),
		AttestationReceivedNS:  base + 60,
	}
}

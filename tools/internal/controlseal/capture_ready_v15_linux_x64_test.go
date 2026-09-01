//go:build linux && amd64

package controlseal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strconv"
	"testing"
)

func TestCSE3001CaptureReadyV15AcceptsBoundedCandidateClaims(t *testing.T) {
	endpoint := startCaptureReadyEndpointTestV10(t, false)
	expectation, ready := captureReadyExpectationFixtureV15(t, endpoint)
	readyWire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	writeCaptureReadyFixtureV10(t, endpoint, ready)
	result, err := receiveAndAcceptCaptureReadyV15(
		expectation,
		captureReadyDependenciesFixtureV15(endpoint, expectation),
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Ready != ready || !bytes.Equal(result.ReadyWire[:], readyWire) ||
		result.ReadyObservation.RightsCount != 0 ||
		len(result.ReadyObservation.Credentials) != 1 ||
		result.ReadyObservation.Credentials[0].PID != uint32(endpoint.command.Process.Pid) ||
		result.Accepted.AttemptBindingSHA256 != ready.AttemptBindingSHA256 ||
		result.Accepted.CaptureReadySHA256 != result.ReadySHA256 ||
		result.Accepted.ControllerReauthenticationSHA256 !=
			result.ControllerReauthenticationSHA256 ||
		digestIsZero(result.ControllerReauthenticationSHA256) ||
		result.ReadyReceivedMonotonicNS == 0 ||
		result.ReadyReceivedMonotonicNS >= result.AcceptedSentMonotonicNS {
		t.Fatalf("C15 Ready admission drifted: %+v", result)
	}
	if err := endpoint.command.Wait(); err != nil {
		t.Fatalf("C15 candidate Ready endpoint: %v", err)
	}
}

func TestCSE3001CaptureReadyV15ExpectationCannotHoldCandidateClaims(t *testing.T) {
	typeOf := reflect.TypeOf(CaptureReadyExpectationV15{})
	for _, name := range []string{
		"ControlPageSHA256",
		"EvidencePageSHA256",
		"PlanExtentSHA256",
		"TerminalStateSHA256",
		"TerminalDeadlineMonotonicNS",
		"ControlPageBase",
		"EvidencePageBase",
		"PlanExtentBase",
	} {
		if _, present := typeOf.FieldByName(name); present {
			t.Fatalf("candidate claim %s is present in the C15 controller expectation", name)
		}
	}
}

func TestCSE3001CaptureReadyV15RejectsAuthorityAndTerminalDrift(t *testing.T) {
	tests := map[string]struct {
		sendRight         bool
		mutateExpectation func(*CaptureReadyExpectationV15)
		mutateReady       func(*CaptureReadyV1)
		mutateState       func(*captureReadyProcessStateV15)
	}{
		"callsite": {
			mutateReady: func(ready *CaptureReadyV1) {
				ready.CaptureReadyCallsiteSHA256 = testDigest("v15-substitute-callsite")
			},
		},
		"terminal state": {
			mutateReady: func(ready *CaptureReadyV1) {
				ready.TerminalStateSHA256 = testDigest("v15-substitute-terminal-state")
			},
		},
		"expired terminal deadline": {
			mutateReady: func(ready *CaptureReadyV1) {
				now, err := monotonicNowV1()
				if err != nil {
					t.Fatal(err)
				}
				ready.TerminalDeadlineMonotonicNS = now - 1
				ready.TerminalStateSHA256 = mustCaptureReadyTerminalStateDigestV15(t, *ready)
			},
		},
		"terminal deadline exceeds thirty seconds": {
			mutateReady: func(ready *CaptureReadyV1) {
				now, err := monotonicNowV1()
				if err != nil {
					t.Fatal(err)
				}
				ready.TerminalDeadlineMonotonicNS = now + 31_000_000_000
				ready.TerminalStateSHA256 = mustCaptureReadyTerminalStateDigestV15(t, *ready)
			},
		},
		"wrapped terminal deadline": {
			mutateReady: func(ready *CaptureReadyV1) {
				ready.TerminalDeadlineMonotonicNS = math.MaxUint64
				ready.TerminalStateSHA256 = mustCaptureReadyTerminalStateDigestV15(t, *ready)
			},
		},
		"pidfd identity": {
			mutateState: func(state *captureReadyProcessStateV15) {
				state.PIDFDIdentitySHA256 = testDigest("v15-substitute-pidfd-identity")
			},
		},
		"starttime": {
			mutateState: func(state *captureReadyProcessStateV15) {
				state.Starttime++
			},
		},
		"trace state": {
			mutateState: func(state *captureReadyProcessStateV15) {
				state.TraceStateSHA256 = testDigest("v15-substitute-trace-state")
			},
		},
		"candidate claim used as trace expectation": {
			mutateExpectation: func(expectation *CaptureReadyExpectationV15) {
				expectation.CandidateTraceStateSHA256 =
					testDigest("v15-candidate-controlled-trace-state")
			},
		},
		"unexpected right": {sendRight: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			endpoint := startCaptureReadyEndpointTestV10(t, test.sendRight)
			expectation, ready := captureReadyExpectationFixtureV15(t, endpoint)
			dependencies := captureReadyDependenciesFixtureV15(endpoint, expectation)
			if test.mutateExpectation != nil {
				test.mutateExpectation(&expectation)
			}
			if test.mutateReady != nil {
				test.mutateReady(&ready)
			}
			if test.mutateState != nil {
				original := dependencies.processState
				dependencies.processState = func(
					endpoint ProtectedEndpointV1,
					role uint32,
				) (captureReadyProcessStateV15, error) {
					state, err := original(endpoint, role)
					if err == nil {
						test.mutateState(&state)
					}
					return state, err
				}
			}
			writeCaptureReadyFixtureV10(t, endpoint, ready)
			_, err := receiveAndAcceptCaptureReadyV15(expectation, dependencies)
			if FailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
}

func TestCSE3001CaptureReadyV15RejectsZeroTerminalDeadline(t *testing.T) {
	ready := CaptureReadyV1{
		AttemptBindingSHA256:        testDigest("v15-zero-deadline-attempt"),
		ExecutionGenerationID:       testDigest("v15-zero-deadline-generation"),
		CandidateIdentitySHA256:     testDigest("v15-zero-deadline-candidate"),
		ControllerIdentitySHA256:    testDigest("v15-zero-deadline-controller"),
		CandidateTraceReceiptSHA256: testDigest("v15-zero-deadline-trace"),
		CaptureContractSHA256:       testDigest("v15-zero-deadline-contract"),
		ControlPageSHA256:           testDigest("v15-zero-deadline-control-page"),
		EvidencePageSHA256:          testDigest("v15-zero-deadline-evidence-page"),
		PlanExtentSHA256:            testDigest("v15-zero-deadline-plan"),
		TerminalStateSHA256:         testDigest("v15-zero-deadline-terminal"),
		ReceiptSinkPolicySHA256:     testDigest("v15-zero-deadline-sink"),
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    2,
		ControlPageBase:             0x10_0000,
		EvidencePageBase:            0x20_0000,
		PlanExtentBase:              0x30_0000,
		CaptureReadyCallsiteSHA256:  testDigest("v15-zero-deadline-callsite"),
	}
	if _, err := ready.MarshalBinary(); FailureCode(err) != "CSE3001" {
		t.Fatalf("zero deadline failure = %v, want CSE3001", err)
	}
}

func captureReadyExpectationFixtureV15(
	t *testing.T,
	endpoint *captureReadyEndpointFixtureV10,
) (CaptureReadyExpectationV15, CaptureReadyV1) {
	t.Helper()
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-ready-controller-v15")
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	attempt := testDigest("capture-ready-v15-attempt")
	contract := protectedTraceContractFixtureV15(
		t,
		inputs,
		currentExecutable,
		publicKey,
		attempt,
	)
	candidateContext, workerContext, err := preTraceLaunchContextsV15(contract)
	if err != nil {
		t.Fatal(err)
	}
	candidateContextWire, err := candidateContext.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	workerContextWire, err := workerContext.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	candidateHello, err := ProtectedTraceHelloFromLaunchContextV1(candidateContext)
	if err != nil {
		t.Fatal(err)
	}
	workerHello, err := ProtectedTraceHelloFromLaunchContextV1(workerContext)
	if err != nil {
		t.Fatal(err)
	}
	candidateIdentity := testDigest("capture-ready-v15-candidate-identity")
	workerIdentity := testDigest("capture-ready-v15-worker-identity")
	candidateStarttime := captureReadyProcessStarttimeV15(
		t,
		endpoint.command.Process.Pid,
	)
	workerStarttime := captureReadyProcessStarttimeV15(t, os.Getpid())
	transcript := protectedTraceTranscriptFixtureV15(
		t,
		TraceAuthorityExchangeInputV15{
			Contract:                     contract,
			AttemptBindingSHA256:         attempt,
			CandidateTraceHelloSHA256:    sha256.Sum256(candidateHello[:]),
			WorkerTraceHelloSHA256:       sha256.Sum256(workerHello[:]),
			CandidatePIDFDIdentitySHA256: candidateIdentity,
			WorkerPIDFDIdentitySHA256:    workerIdentity,
		},
		publicKey,
		privateKey,
		candidateStarttime,
		workerStarttime,
	)
	workerProcess, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	base := transcript.Exchange.Candidate.RequestSentNS
	bootstrap := ProtectedTraceBootstrapResultV15{
		Candidate: ProtectedEndpointV1{
			Process:   endpoint.command.Process,
			PIDFD:     endpoint.pidfd,
			ControlFD: endpoint.controllerFD,
		},
		Worker: ProtectedEndpointV1{
			Process:   workerProcess,
			PIDFD:     -1,
			ControlFD: -1,
		},
		CandidateHello:                 candidateHello,
		WorkerHello:                    workerHello,
		CandidateLaunchContextSentNS:   base - 40,
		WorkerLaunchContextSentNS:      base - 30,
		CandidateHelloReceivedNS:       base - 20,
		WorkerHelloReceivedNS:          base - 10,
		CandidateProcessIdentitySHA256: candidateIdentity,
		WorkerProcessIdentitySHA256:    workerIdentity,
		Transcript:                     transcript,
		CandidateHelloObservation:      launchHelloObservationV14(endpoint.command.Process.Pid),
		WorkerHelloObservation:         launchHelloObservationV14(os.Getpid()),
	}
	copy(bootstrap.CandidateLaunchContext[:], candidateContextWire)
	copy(bootstrap.WorkerLaunchContext[:], workerContextWire)
	deadline := bootstrapTransactionDeadlineV10(t)
	expectation := CaptureReadyExpectationV15{
		Contract:                     contract,
		Bootstrap:                    bootstrap,
		AdmissionDeadlineMonotonicNS: deadline,
		CandidateStarttime:           candidateStarttime,
		CandidateTraceStateSHA256:    candidateIdentity,
	}
	identity := contract.ExecutionIdentityV1()
	controllerIdentity, _ := contract.Digest("controller_identity_sha256")
	receiptSinkPolicy, _ := contract.Digest("receipt_sink_policy_sha256")
	captureReadyCallsite, _ := contract.Digest("capture_ready_callsite_sha256")
	ready := CaptureReadyV1{
		AttemptBindingSHA256:        identity.AttemptBindingSHA256,
		ExecutionGenerationID:       identity.ExecutionGenerationID,
		CandidateIdentitySHA256:     candidateIdentity,
		ControllerIdentitySHA256:    controllerIdentity,
		CandidateTraceReceiptSHA256: sha256.Sum256(transcript.Exchange.Candidate.Response[:]),
		CaptureContractSHA256:       contract.SHA256,
		ControlPageSHA256:           testDigest("capture-ready-v15-control-page-claim"),
		EvidencePageSHA256:          testDigest("capture-ready-v15-evidence-page-claim"),
		PlanExtentSHA256:            testDigest("capture-ready-v15-plan-claim"),
		ReceiptSinkPolicySHA256:     receiptSinkPolicy,
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    2,
		TerminalDeadlineMonotonicNS: deadline,
		ControlPageBase:             0x10_0000,
		EvidencePageBase:            0x20_0000,
		PlanExtentBase:              0x30_0000,
		CaptureReadyCallsiteSHA256:  captureReadyCallsite,
	}
	ready.TerminalStateSHA256 = mustCaptureReadyTerminalStateDigestV15(t, ready)
	return expectation, ready
}

func captureReadyDependenciesFixtureV15(
	endpoint *captureReadyEndpointFixtureV10,
	expectation CaptureReadyExpectationV15,
) captureReadyDependenciesV15 {
	return captureReadyDependenciesV15{
		processState: func(
			got ProtectedEndpointV1,
			role uint32,
		) (captureReadyProcessStateV15, error) {
			if got.Process == nil || got.Process.Pid != endpoint.command.Process.Pid ||
				got.PIDFD != endpoint.pidfd || got.ControlFD != endpoint.controllerFD ||
				role != TraceRoleCandidate {
				return captureReadyProcessStateV15{},
					failure("CSE3001", "C15 Ready test endpoint drifted")
			}
			if err := validateProtectedTraceEndpointV1(got); err != nil {
				return captureReadyProcessStateV15{}, err
			}
			return captureReadyProcessStateV15{
				PIDFDIdentitySHA256: expectation.Bootstrap.CandidateProcessIdentitySHA256,
				Starttime:           expectation.CandidateStarttime,
				TraceStateSHA256:    expectation.CandidateTraceStateSHA256,
			}, nil
		},
	}
}

func mustCaptureReadyTerminalStateDigestV15(
	t *testing.T,
	ready CaptureReadyV1,
) [32]byte {
	t.Helper()
	digest, err := captureReadyTerminalStateDigestV1(ready)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func protectedTraceContractFixtureV15(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
	publicKey [ed25519.PublicKeySize]byte,
	attempt [32]byte,
) CaptureContractV15 {
	t.Helper()
	raw := captureContractV15RuntimeFixture(t, inputs, currentExecutable)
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
	contract, err := ParseCaptureContractV15(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func protectedTraceTranscriptFixtureV15(
	t *testing.T,
	input TraceAuthorityExchangeInputV15,
	publicKey [ed25519.PublicKeySize]byte,
	privateKey ed25519.PrivateKey,
	candidateStarttime uint64,
	workerStarttime uint64,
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
		t.Fatal("C15 trace authority identity absent")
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
	candidateResponse := traceResponseFixture(
		TraceRoleCandidate,
		input.AttemptBindingSHA256,
		input.CandidatePIDFDIdentitySHA256,
	)
	workerResponse := traceResponseFixture(
		TraceRoleWorker,
		input.AttemptBindingSHA256,
		input.WorkerPIDFDIdentitySHA256,
	)
	setTraceResponseStarttimeV15(&candidateResponse, candidateStarttime)
	setTraceResponseStarttimeV15(&workerResponse, workerStarttime)
	exchange := TraceExchangeV1{
		ContractSHA256:          input.Contract.SHA256,
		AuthorityIdentitySHA256: identity,
		Peer:                    peer,
		SocketCookie:            cookie,
		Candidate: TraceRoleExchangeV1{
			Request:             candidateRequest,
			Response:            candidateResponse,
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       base + 10,
			ResponseReceivedNS:  base + 20,
		},
		Worker: TraceRoleExchangeV1{
			Request:             workerRequest,
			Response:            workerResponse,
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

func captureReadyProcessStarttimeV15(t *testing.T, pid int) uint64 {
	t.Helper()
	statRaw, err := readBoundedProcFileV1(
		"/proc/"+strconv.Itoa(pid)+"/stat",
		8<<10,
	)
	if err != nil {
		t.Fatal(err)
	}
	starttime, err := parseProtectedTraceStarttimeV1(statRaw)
	if err != nil {
		t.Fatal(err)
	}
	return starttime
}

func setTraceResponseStarttimeV15(
	response *[TraceResponseBytesV1]byte,
	starttime uint64,
) {
	binary.LittleEndian.PutUint64(response[384:392], starttime)
	for index := 352; index < 384; index++ {
		response[index] = 0
	}
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	_, _ = hasher.Write(response[:])
	copy(response[352:384], hasher.Sum(nil))
}

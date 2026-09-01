//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"os"
	"strconv"
	"testing"
)

func TestCSE3001CaptureReadyV11UsesC11BootstrapAuthority(t *testing.T) {
	endpoint := startCaptureReadyEndpointTestV10(t, false)
	expectation, ready := captureReadyExpectationFixtureV11(t, endpoint)
	writeCaptureReadyFixtureV10(t, endpoint, ready)
	result, err := receiveAndAcceptCaptureReadyV11(
		expectation,
		captureReadyDependenciesV11{
			processIdentity: captureReadyProcessIdentityFixtureV10(
				t,
				endpoint,
				expectation.Bootstrap.CandidateProcessIdentitySHA256,
			),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Ready != ready ||
		result.ReadyObservation.RightsCount != 0 ||
		len(result.ReadyObservation.Credentials) != 1 ||
		result.ReadyObservation.Credentials[0].PID != uint32(endpoint.command.Process.Pid) ||
		result.Accepted.AttemptBindingSHA256 != ready.AttemptBindingSHA256 ||
		result.Accepted.CaptureReadySHA256 != result.ReadySHA256 ||
		digestIsZero(result.ControllerReauthenticationSHA256) ||
		result.ReadyReceivedMonotonicNS >= result.AcceptedSentMonotonicNS {
		t.Fatalf("C11 Ready admission drifted: %+v", result)
	}
	if err := endpoint.command.Wait(); err != nil {
		t.Fatalf("C11 candidate Ready endpoint: %v", err)
	}
}

func captureReadyExpectationFixtureV11(
	t *testing.T,
	endpoint *captureReadyEndpointFixtureV10,
) (CaptureReadyExpectationV11, CaptureReadyV1) {
	t.Helper()
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-ready-controller-v11")
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	attempt := testDigest("capture-ready-v11-attempt")
	contract := protectedTraceContractFixtureV11(
		t,
		inputs,
		currentExecutable,
		publicKey,
		attempt,
	)
	candidateContext, workerContext, err := preTraceLaunchContextsV11(contract)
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
	candidateIdentity := testDigest("capture-ready-v11-candidate-identity")
	workerIdentity := testDigest("capture-ready-v11-worker-identity")
	transcript := protectedTraceTranscriptFixtureV11(
		t,
		TraceAuthorityExchangeInputV11{
			Contract:                     contract,
			AttemptBindingSHA256:         attempt,
			CandidateTraceHelloSHA256:    sha256.Sum256(candidateHello[:]),
			WorkerTraceHelloSHA256:       sha256.Sum256(workerHello[:]),
			CandidatePIDFDIdentitySHA256: candidateIdentity,
			WorkerPIDFDIdentitySHA256:    workerIdentity,
		},
		publicKey,
		privateKey,
	)
	workerProcess, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	base := transcript.Exchange.Candidate.RequestSentNS
	bootstrap := ProtectedTraceBootstrapResultV11{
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
		CandidateHelloObservation:      launchHelloObservationV11(endpoint.command.Process.Pid),
		WorkerHelloObservation:         launchHelloObservationV11(os.Getpid()),
	}
	copy(bootstrap.CandidateLaunchContext[:], candidateContextWire)
	copy(bootstrap.WorkerLaunchContext[:], workerContextWire)
	statRaw, err := readBoundedProcFileV1(
		"/proc/"+strconv.Itoa(endpoint.command.Process.Pid)+"/stat",
		8<<10,
	)
	if err != nil {
		t.Fatal(err)
	}
	starttime, err := parseProtectedTraceStarttimeV1(statRaw)
	if err != nil {
		t.Fatal(err)
	}
	deadline := bootstrapTransactionDeadlineV10(t)
	expectation := CaptureReadyExpectationV11{
		Contract:                    contract,
		Bootstrap:                   bootstrap,
		ControlPageSHA256:           testDigest("capture-ready-v11-control-page"),
		EvidencePageSHA256:          testDigest("capture-ready-v11-evidence-page"),
		PlanExtentSHA256:            testDigest("capture-ready-v11-plan-extent"),
		TerminalStateSHA256:         testDigest("capture-ready-v11-terminal-state"),
		TerminalDeadlineMonotonicNS: deadline,
		ControlPageBase:             0x10_0000,
		EvidencePageBase:            0x20_0000,
		PlanExtentBase:              0x30_0000,
		CandidateStarttime:          starttime,
		CandidateTraceStateSHA256:   testDigest("capture-ready-v11-trace-state"),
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
		ControlPageSHA256:           expectation.ControlPageSHA256,
		EvidencePageSHA256:          expectation.EvidencePageSHA256,
		PlanExtentSHA256:            expectation.PlanExtentSHA256,
		TerminalStateSHA256:         expectation.TerminalStateSHA256,
		ReceiptSinkPolicySHA256:     receiptSinkPolicy,
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    2,
		TerminalDeadlineMonotonicNS: deadline,
		ControlPageBase:             expectation.ControlPageBase,
		EvidencePageBase:            expectation.EvidencePageBase,
		PlanExtentBase:              expectation.PlanExtentBase,
		CaptureReadyCallsiteSHA256:  captureReadyCallsite,
	}
	return expectation, ready
}

func launchHelloObservationV11(pid int) PacketObservation {
	return PacketObservation{
		PayloadBytes: ProtectedTraceHelloBytesV1,
		RightsCount:  0,
		Credentials: []PeerIdentity{{
			PID: uint32(pid),
			UID: uint32(os.Getuid()),
			GID: uint32(os.Getgid()),
		}},
		ReceiveFlags: MessageCmsgCloexec,
	}
}

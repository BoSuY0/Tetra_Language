//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"os"
	"strconv"
)

type captureReadyDependenciesV15 struct {
	processState func(ProtectedEndpointV1, uint32) (captureReadyProcessStateV15, error)
}

// ReceiveAndAcceptCaptureReadyV15 authenticates one bounded candidate claim.
// Acceptance permits capture only; it does not prove the terminal pages.
func ReceiveAndAcceptCaptureReadyV15(
	expectation CaptureReadyExpectationV15,
) (CaptureReadyAdmissionResultV15, error) {
	return receiveAndAcceptCaptureReadyV15(
		expectation,
		captureReadyDependenciesV15{
			processState: protectedCaptureReadyProcessStateV15,
		},
	)
}

func receiveAndAcceptCaptureReadyV15(
	expectation CaptureReadyExpectationV15,
	dependencies captureReadyDependenciesV15,
) (CaptureReadyAdmissionResultV15, error) {
	var result CaptureReadyAdmissionResultV15
	contract := expectation.Contract
	bootstrap := expectation.Bootstrap
	if dependencies.processState == nil || !trustedCaptureContractV15(contract) ||
		bootstrap.Candidate.Process == nil || bootstrap.Candidate.ControlFD < 0 ||
		bootstrap.Candidate.PIDFD < 0 || expectation.CandidateStarttime == 0 ||
		expectation.AdmissionDeadlineMonotonicNS == 0 ||
		digestIsZero(expectation.CandidateTraceStateSHA256) ||
		expectation.CandidateTraceStateSHA256 !=
			bootstrap.CandidateProcessIdentitySHA256 {
		return result, failure("CSE3001", "C15 Ready expectation is incomplete")
	}
	if _, _, err := validateLaunchContextResultV15(contract, bootstrap); err != nil {
		return result, failure(
			"CSE3001",
			"C15 Ready bootstrap authority is invalid: %v",
			err,
		)
	}
	if bootstrap.Candidate.Process.Pid <= 0 || bootstrap.Worker.Process == nil ||
		bootstrap.Worker.Process.Pid <= 0 ||
		bootstrap.Candidate.Process.Pid == bootstrap.Worker.Process.Pid {
		return result, failure("CSE3001", "C15 Ready endpoint identities are invalid")
	}
	peer := PeerIdentity{
		PID: uint32(bootstrap.Candidate.Process.Pid),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}
	raw, observation, receivedNS, err := receiveTraceAuthorityPacketV1(
		bootstrap.Candidate.ControlFD,
		ControlSealCaptureReadyBytesV1,
		expectation.AdmissionDeadlineMonotonicNS,
	)
	if err != nil {
		return result, failure("CSE3001", "receive candidate Ready: %v", err)
	}
	if err := ValidateCredentialledPacket(
		observation,
		peer,
		ControlSealCaptureReadyBytesV1,
		0,
	); err != nil {
		return result, failure("CSE3001", "authenticate candidate Ready: %v", err)
	}
	ready, err := ParseCaptureReadyV1(raw)
	if err != nil {
		return result, err
	}
	readySHA256, err := ready.DigestV1()
	if err != nil {
		return result, err
	}
	identity := contract.ExecutionIdentityV1()
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	receiptSinkPolicy, sinkOK := contract.Digest("receipt_sink_policy_sha256")
	captureReadyCallsite, callsiteOK := contract.Digest("capture_ready_callsite_sha256")
	candidateTraceReceiptSHA256 := sha256.Sum256(
		bootstrap.Transcript.Exchange.Candidate.Response[:],
	)
	if !controllerOK || !sinkOK || !callsiteOK ||
		ready.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		ready.ExecutionGenerationID != identity.ExecutionGenerationID ||
		ready.CandidateIdentitySHA256 != bootstrap.CandidateProcessIdentitySHA256 ||
		ready.ControllerIdentitySHA256 != controllerIdentity ||
		ready.CandidateTraceReceiptSHA256 != candidateTraceReceiptSHA256 ||
		ready.CaptureContractSHA256 != contract.SHA256 ||
		ready.ReceiptSinkPolicySHA256 != receiptSinkPolicy ||
		ready.CaptureReadyCallsiteSHA256 != captureReadyCallsite {
		return result, failure(
			"CSE3001",
			"candidate Ready differs from C15 controller authority",
		)
	}
	currentState, err := dependencies.processState(
		bootstrap.Candidate,
		TraceRoleCandidate,
	)
	if err != nil ||
		currentState.PIDFDIdentitySHA256 != bootstrap.CandidateProcessIdentitySHA256 ||
		currentState.Starttime != expectation.CandidateStarttime ||
		currentState.TraceStateSHA256 != expectation.CandidateTraceStateSHA256 ||
		currentState.TraceStateSHA256 != currentState.PIDFDIdentitySHA256 {
		return result, failure(
			"CSE3001",
			"candidate Ready pidfd, starttime, or trace state drifted: %v",
			err,
		)
	}
	terminalStateSHA256, err := captureReadyTerminalStateDigestV1(ready)
	if err != nil || terminalStateSHA256 != ready.TerminalStateSHA256 {
		return result, failure(
			"CSE3001",
			"candidate Ready terminal-state preimage mismatch: %v",
			err,
		)
	}
	if ready.TerminalDeadlineMonotonicNS == 0 ||
		ready.TerminalDeadlineMonotonicNS <= receivedNS {
		return result, failure("CSE3001", "candidate Ready terminal deadline expired")
	}
	remaining := ready.TerminalDeadlineMonotonicNS - receivedNS
	if remaining > captureReadyDeadlineRemainingMaxNSV15 {
		return result, failure(
			"CSE3001",
			"candidate Ready terminal deadline exceeds C15 bound",
		)
	}
	reauthenticationSHA256, err := captureReadyReauthenticationDigestV1(
		identity.AttemptBindingSHA256,
		identity.ExecutionGenerationID,
		readySHA256,
		currentState.PIDFDIdentitySHA256,
		currentState.Starttime,
		currentState.TraceStateSHA256,
		controllerIdentity,
		receivedNS,
	)
	if err != nil {
		return result, err
	}
	accepted := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             identity.AttemptBindingSHA256,
		CaptureReadySHA256:               readySHA256,
		ControllerReauthenticationSHA256: reauthenticationSHA256,
	}
	acceptedWire, err := accepted.MarshalBinary()
	if err != nil {
		return result, err
	}
	acceptedSHA256, err := accepted.DigestV1()
	if err != nil {
		return result, err
	}
	acceptedSentNS, err := sendTraceAuthorityPacketV1(
		bootstrap.Candidate.ControlFD,
		acceptedWire,
		nil,
		ready.TerminalDeadlineMonotonicNS,
	)
	if err != nil {
		return result, failure("CSE3001", "send candidate ReadyAccepted: %v", err)
	}
	result.Ready = ready
	result.ReadySHA256 = readySHA256
	copy(result.ReadyWire[:], raw)
	result.ReadyObservation = observation
	result.ReadyReceivedMonotonicNS = receivedNS
	result.ControllerReauthenticationSHA256 = reauthenticationSHA256
	result.Accepted = accepted
	result.AcceptedSHA256 = acceptedSHA256
	copy(result.AcceptedWire[:], acceptedWire)
	result.AcceptedSentMonotonicNS = acceptedSentNS
	result.CandidatePIDFDIdentitySHA256 = currentState.PIDFDIdentitySHA256
	result.CandidateStarttimeTicks = currentState.Starttime
	result.CandidateTraceStateSHA256 = currentState.TraceStateSHA256
	return result, nil
}

func protectedCaptureReadyProcessStateV15(
	endpoint ProtectedEndpointV1,
	role uint32,
) (captureReadyProcessStateV15, error) {
	identity, err := protectedTraceEndpointProcessIdentityV1(endpoint, role)
	if err != nil {
		return captureReadyProcessStateV15{}, err
	}
	if endpoint.Process == nil || endpoint.Process.Pid <= 0 {
		return captureReadyProcessStateV15{},
			failure("CSE3001", "C15 Ready process identity is absent")
	}
	statRaw, err := readBoundedProcFileV1(
		"/proc/"+strconv.Itoa(endpoint.Process.Pid)+"/stat",
		8<<10,
	)
	if err != nil {
		return captureReadyProcessStateV15{}, err
	}
	starttime, err := parseProtectedTraceStarttimeV1(statRaw)
	if err != nil {
		return captureReadyProcessStateV15{}, err
	}
	if err := validateProtectedTraceEndpointV1(endpoint); err != nil {
		return captureReadyProcessStateV15{}, err
	}
	return captureReadyProcessStateV15{
		PIDFDIdentitySHA256: identity,
		Starttime:           starttime,
		// The process-identity digest is produced only after exact kernel trace
		// state validation and binds its trace-exec generation.
		TraceStateSHA256: identity,
	}, nil
}

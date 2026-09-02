//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"os"
)

type captureReadyDependenciesV14 struct {
	processIdentity func(ProtectedEndpointV1, uint32) ([32]byte, error)
}

// ReceiveAndAcceptCaptureReadyV14 validates one zero-rights candidate Ready
// against controller-held terminal facts before it sends one Accepted packet.
func ReceiveAndAcceptCaptureReadyV14(
	expectation CaptureReadyExpectationV14,
) (CaptureReadyAdmissionResultV14, error) {
	return receiveAndAcceptCaptureReadyV14(
		expectation,
		captureReadyDependenciesV14{
			processIdentity: protectedTraceEndpointProcessIdentityV1,
		},
	)
}

func receiveAndAcceptCaptureReadyV14(
	expectation CaptureReadyExpectationV14,
	dependencies captureReadyDependenciesV14,
) (CaptureReadyAdmissionResultV14, error) {
	var result CaptureReadyAdmissionResultV14
	contract := expectation.Contract
	bootstrap := expectation.Bootstrap
	if dependencies.processIdentity == nil || !trustedCaptureContractV14(contract) ||
		bootstrap.Candidate.Process == nil || bootstrap.Candidate.ControlFD < 0 ||
		bootstrap.Candidate.PIDFD < 0 || expectation.CandidateStarttime == 0 ||
		expectation.TerminalDeadlineMonotonicNS == 0 {
		return result, failure("CSE3001", "C14 Ready expectation is incomplete")
	}
	if err := requireControlSealDigestsV3(
		"CSE3001",
		expectation.ControlPageSHA256,
		expectation.EvidencePageSHA256,
		expectation.PlanExtentSHA256,
		expectation.TerminalStateSHA256,
		expectation.CandidateTraceStateSHA256,
	); err != nil {
		return result, err
	}
	if _, _, err := validateLaunchContextResultV14(contract, bootstrap); err != nil {
		return result, failure(
			"CSE3001",
			"C14 Ready bootstrap authority is invalid: %v",
			err,
		)
	}
	if bootstrap.Candidate.Process.Pid <= 0 || bootstrap.Worker.Process == nil ||
		bootstrap.Worker.Process.Pid <= 0 ||
		bootstrap.Candidate.Process.Pid == bootstrap.Worker.Process.Pid {
		return result, failure("CSE3001", "C14 Ready endpoint identities are invalid")
	}
	peer := PeerIdentity{
		PID: uint32(bootstrap.Candidate.Process.Pid),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}
	raw, observation, receivedNS, err := receiveTraceAuthorityPacketV1(
		bootstrap.Candidate.ControlFD,
		ControlSealCaptureReadyBytesV1,
		expectation.TerminalDeadlineMonotonicNS,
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
		ready.ControlPageSHA256 != expectation.ControlPageSHA256 ||
		ready.EvidencePageSHA256 != expectation.EvidencePageSHA256 ||
		ready.PlanExtentSHA256 != expectation.PlanExtentSHA256 ||
		ready.TerminalStateSHA256 != expectation.TerminalStateSHA256 ||
		ready.ReceiptSinkPolicySHA256 != receiptSinkPolicy ||
		ready.TerminalDeadlineMonotonicNS != expectation.TerminalDeadlineMonotonicNS ||
		ready.ControlPageBase != expectation.ControlPageBase ||
		ready.EvidencePageBase != expectation.EvidencePageBase ||
		ready.PlanExtentBase != expectation.PlanExtentBase ||
		ready.CaptureReadyCallsiteSHA256 != captureReadyCallsite {
		return result, failure("CSE3001", "candidate Ready differs from C14 authority")
	}
	currentIdentity, err := dependencies.processIdentity(
		bootstrap.Candidate,
		TraceRoleCandidate,
	)
	if err != nil || currentIdentity != bootstrap.CandidateProcessIdentitySHA256 {
		return result, failure(
			"CSE3001",
			"candidate Ready pidfd identity drifted: %v",
			err,
		)
	}
	reauthenticationSHA256, err := captureReadyReauthenticationDigestV1(
		identity.AttemptBindingSHA256,
		identity.ExecutionGenerationID,
		readySHA256,
		currentIdentity,
		expectation.CandidateStarttime,
		expectation.CandidateTraceStateSHA256,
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
		expectation.TerminalDeadlineMonotonicNS,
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
	return result, nil
}

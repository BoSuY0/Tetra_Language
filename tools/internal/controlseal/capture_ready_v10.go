package controlseal

import "encoding/binary"

// CaptureReadyExpectationV10 contains only controller-held facts that exist
// before the candidate Ready packet is accepted.
type CaptureReadyExpectationV10 struct {
	Contract  CaptureContractV10
	Bootstrap ProtectedTraceBootstrapResultV10

	ControlPageSHA256           [32]byte
	EvidencePageSHA256          [32]byte
	PlanExtentSHA256            [32]byte
	TerminalStateSHA256         [32]byte
	TerminalDeadlineMonotonicNS uint64
	ControlPageBase             uint64
	EvidencePageBase            uint64
	PlanExtentBase              uint64
	CandidateStarttime          uint64
	CandidateTraceStateSHA256   [32]byte
}

// CaptureReadyAdmissionResultV10 preserves the complete Ready/Accepted
// controller exchange and the independent reauthentication digest.
type CaptureReadyAdmissionResultV10 struct {
	Ready                            CaptureReadyV1
	ReadySHA256                      [32]byte
	ReadyWire                        [ControlSealCaptureReadyBytesV1]byte
	ReadyObservation                 PacketObservation
	ReadyReceivedMonotonicNS         uint64
	ControllerReauthenticationSHA256 [32]byte
	Accepted                         CaptureReadyAcceptedV1
	AcceptedSHA256                   [32]byte
	AcceptedWire                     [ControlSealReadyAcceptedBytesV1]byte
	AcceptedSentMonotonicNS          uint64
}

func captureReadyReauthenticationDigestV1(
	attempt [32]byte,
	generation [32]byte,
	readySHA256 [32]byte,
	candidatePIDFDIdentitySHA256 [32]byte,
	candidateStarttime uint64,
	traceStateSHA256 [32]byte,
	controllerIdentitySHA256 [32]byte,
	receivedMonotonicNS uint64,
) ([32]byte, error) {
	if candidateStarttime == 0 || receivedMonotonicNS == 0 {
		return [32]byte{}, failure("CSE3001", "Ready reauthentication time authority is zero")
	}
	if err := requireControlSealDigestsV3(
		"CSE3001",
		attempt,
		generation,
		readySHA256,
		candidatePIDFDIdentitySHA256,
		traceStateSHA256,
		controllerIdentitySHA256,
	); err != nil {
		return [32]byte{}, err
	}
	var starttimeRaw [8]byte
	var receivedRaw [8]byte
	binary.LittleEndian.PutUint64(starttimeRaw[:], candidateStarttime)
	binary.LittleEndian.PutUint64(receivedRaw[:], receivedMonotonicNS)
	return controlSealDigestV3(
		"tetra.control-seal.capture-ready-reauth.v1\x00",
		attempt[:],
		generation[:],
		readySHA256[:],
		candidatePIDFDIdentitySHA256[:],
		starttimeRaw[:],
		traceStateSHA256[:],
		controllerIdentitySHA256[:],
		receivedRaw[:],
	), nil
}

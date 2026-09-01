//go:build linux && amd64

package controlseal

// RunCandidateReceiptReadbackBarrierV1 sends one sealed-receipt signal and
// authenticates one controller response. It does not close fd3 or open proc.
func RunCandidateReceiptReadbackBarrierV1(
	input CandidateReceiptReadbackBarrierInputV1,
) (CandidateReceiptReadbackBarrierResultV1, error) {
	var result CandidateReceiptReadbackBarrierResultV1
	if err := validateCandidateReceiptReadbackBarrierInputV1(input); err != nil {
		return result, err
	}
	signalSend, err := SendCandidateReceiptSealedV1(input.ControlFD, input.Signal)
	if err != nil {
		return result, err
	}
	if signalSend.SentMonotonicNS < input.ReceiptSealedMonotonicNS {
		return result, failure("CSE3004", "candidate signal preceded receipt sealing")
	}
	accepted, err := ReceiveControllerReceiptReadbackAcceptedForSignalV1(
		input.ControlFD,
		input.ControllerPeer,
		input.Signal,
		signalSend.SHA256,
	)
	if err != nil {
		return result, err
	}
	if accepted.ReceivedMonotonicNS < signalSend.SentMonotonicNS {
		return result, failure("CSE3004", "controller acceptance preceded candidate signal")
	}
	result.SignalSend = signalSend
	result.AcceptedObservation = accepted
	return result, nil
}

func validateCandidateReceiptReadbackBarrierInputV1(
	input CandidateReceiptReadbackBarrierInputV1,
) error {
	if input.ControlFD < 0 || input.ControllerPeer.PID == 0 ||
		input.BothCommitsObservedMonotonicNS == 0 ||
		input.ReceiptSealedMonotonicNS <= input.BothCommitsObservedMonotonicNS {
		return failure("CSE3004", "candidate receipt barrier input is incomplete")
	}
	if _, err := input.Signal.MarshalBinary(); err != nil {
		return err
	}
	return nil
}

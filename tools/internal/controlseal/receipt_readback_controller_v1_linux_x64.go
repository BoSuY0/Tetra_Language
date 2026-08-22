//go:build linux && amd64

package controlseal

// RunControllerReceiptReadbackBarrierV1 receives and authenticates the one
// candidate signal, performs the one live C7 readback, and sends one response.
func RunControllerReceiptReadbackBarrierV1(
	input ControllerReceiptReadbackBarrierInputV1,
) (ControllerReceiptReadbackBarrierResultV1, error) {
	var result ControllerReceiptReadbackBarrierResultV1
	if err := validateControllerReceiptReadbackBarrierInputV1(input); err != nil {
		return result, err
	}

	signal, err := ReceiveCandidateReceiptSealedV1(
		input.CandidateControlFD,
		input.CandidatePeer,
		input.CandidateReceiptSealed,
	)
	if err != nil {
		return result, err
	}
	readbackInput := input.ReadbackInput
	readbackInput.CandidatePeer = input.CandidatePeer
	readbackInput.CandidateReceiptSealedObservation = signal
	readback, err := ObserveControlSealReceiptSealReadbackV2(readbackInput)
	if err != nil {
		return result, err
	}
	readbackWire, err := readback.MarshalBinary()
	if err != nil {
		return result, failure("CSE3004", "marshal controller receipt readback: %v", err)
	}
	readbackSHA256, err := readback.DigestV2()
	if err != nil {
		return result, failure("CSE3004", "digest controller receipt readback: %v", err)
	}
	accepted := ControllerReceiptReadbackAcceptedV1{
		AttemptBindingSHA256:         signal.Record.AttemptBindingSHA256,
		ExecutionGenerationID:        signal.Record.ExecutionGenerationID,
		CandidateReceiptSealedSHA256: signal.SHA256,
		ReceiptSealReadbackSHA256:    readbackSHA256,
	}
	acceptedSend, err := SendControllerReceiptReadbackAcceptedV1(
		input.CandidateControlFD,
		accepted,
	)
	if err != nil {
		return result, err
	}
	if acceptedSend.SentMonotonicNS < readback.ObservationCompletedNS {
		return result, failure("CSE3004", "controller acceptance preceded receipt readback")
	}

	result.CandidateReceiptSealedObservation = signal
	result.ReceiptSealReadback = readback
	copy(result.ReceiptSealReadbackWire[:], readbackWire)
	result.ReceiptSealReadbackSHA256 = readbackSHA256
	result.ReceiptReadbackAccepted = accepted
	result.ReceiptReadbackAcceptedSend = acceptedSend
	return result, nil
}

func validateControllerReceiptReadbackBarrierInputV1(
	input ControllerReceiptReadbackBarrierInputV1,
) error {
	if input.CandidateControlFD < 0 || input.CandidatePeer.PID == 0 {
		return failure("CSE3004", "controller receipt barrier input is incomplete")
	}
	if _, err := input.CandidateReceiptSealed.MarshalBinary(); err != nil {
		return err
	}
	readback := input.ReadbackInput
	if input.CandidateReceiptSealed.AttemptBindingSHA256 !=
		readback.AttemptBindingSHA256 ||
		input.CandidateReceiptSealed.ExecutionGenerationID !=
			readback.ExecutionGenerationID ||
		input.CandidateReceiptSealed.BootstrapCommitSHA256 !=
			readback.BootstrapCommitSHA256 {
		return failure("CSE3004", "candidate signal differs from readback authority")
	}
	return nil
}

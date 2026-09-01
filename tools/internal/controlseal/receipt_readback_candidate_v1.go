package controlseal

// CandidateReceiptReadbackBarrierInputV1 starts only after both COMMITs were
// observed and the candidate wrote, sealed, and reread its runtime receipt.
type CandidateReceiptReadbackBarrierInputV1 struct {
	ControlFD      int
	ControllerPeer PeerIdentity
	Signal         CandidateReceiptSealedV1

	BothCommitsObservedMonotonicNS uint64
	ReceiptSealedMonotonicNS       uint64
}

// CandidateReceiptReadbackBarrierResultV1 preserves both exact candidate-side
// packets. Its accepted readback digest completes the later sink adoption.
type CandidateReceiptReadbackBarrierResultV1 struct {
	SignalSend          CandidateReceiptSealedSendV1
	AcceptedObservation ControllerReceiptReadbackAcceptedObservationV1
}

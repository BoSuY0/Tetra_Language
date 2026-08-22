package controlseal

// ControllerReceiptReadbackBarrierInputV1 binds the one candidate signal to
// the controller's one authorized C7 receipt readback and response.
type ControllerReceiptReadbackBarrierInputV1 struct {
	CandidateControlFD     int
	CandidatePeer          PeerIdentity
	CandidateReceiptSealed CandidateReceiptSealedV1
	ReadbackInput          ControlSealReceiptSealReadbackInputV2
}

// ControllerReceiptReadbackBarrierResultV1 preserves the exact L14 source
// bytes and kernel observation for independent replay.
type ControllerReceiptReadbackBarrierResultV1 struct {
	CandidateReceiptSealedObservation CandidateReceiptSealedObservationV1
	ReceiptSealReadback               ControlSealReceiptSealReadbackV2
	ReceiptSealReadbackWire           [ControlSealReceiptSealReadbackBytesV2]byte
	ReceiptSealReadbackSHA256         [32]byte
	ReceiptReadbackAccepted           ControllerReceiptReadbackAcceptedV1
	ReceiptReadbackAcceptedSend       ControllerReceiptReadbackAcceptedSendV1
}

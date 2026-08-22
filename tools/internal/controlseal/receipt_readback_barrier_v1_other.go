//go:build !linux || !amd64

package controlseal

func SendCandidateReceiptSealedV1(
	fd int,
	record CandidateReceiptSealedV1,
) (CandidateReceiptSealedSendV1, error) {
	return CandidateReceiptSealedSendV1{},
		failure("CSE3004", "receipt barrier requires linux-x64")
}

func ReceiveCandidateReceiptSealedV1(
	fd int,
	peer PeerIdentity,
	want CandidateReceiptSealedV1,
) (CandidateReceiptSealedObservationV1, error) {
	return CandidateReceiptSealedObservationV1{},
		failure("CSE3004", "receipt barrier requires linux-x64")
}

func SendControllerReceiptReadbackAcceptedV1(
	fd int,
	record ControllerReceiptReadbackAcceptedV1,
) (ControllerReceiptReadbackAcceptedSendV1, error) {
	return ControllerReceiptReadbackAcceptedSendV1{},
		failure("CSE3004", "receipt barrier requires linux-x64")
}

func ReceiveControllerReceiptReadbackAcceptedV1(
	fd int,
	peer PeerIdentity,
	want ControllerReceiptReadbackAcceptedV1,
) (ControllerReceiptReadbackAcceptedObservationV1, error) {
	return ControllerReceiptReadbackAcceptedObservationV1{},
		failure("CSE3004", "receipt barrier requires linux-x64")
}

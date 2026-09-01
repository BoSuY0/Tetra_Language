//go:build linux && amd64

package controlseal

import "syscall"

// SendCandidateReceiptSealedV1 sends the one exact zero-rights candidate
// packet. It does not poll, peek, retry, or attach user credentials.
func SendCandidateReceiptSealedV1(
	fd int,
	record CandidateReceiptSealedV1,
) (CandidateReceiptSealedSendV1, error) {
	var result CandidateReceiptSealedSendV1
	wire, err := record.MarshalBinary()
	if err != nil {
		return result, err
	}
	digest, err := record.DigestV1()
	if err != nil {
		return result, err
	}
	sentNS, err := sendReceiptReadbackBarrierPacketV1(fd, wire)
	if err != nil {
		return result, err
	}
	copy(result.Wire[:], wire)
	result.SHA256 = digest
	result.SentMonotonicNS = sentNS
	return result, nil
}

// ReceiveCandidateReceiptSealedV1 performs one blocking seqpacket receive and
// authenticates every packet and record field against controller-held facts.
func ReceiveCandidateReceiptSealedV1(
	fd int,
	peer PeerIdentity,
	want CandidateReceiptSealedV1,
) (CandidateReceiptSealedObservationV1, error) {
	var result CandidateReceiptSealedObservationV1
	if _, err := want.MarshalBinary(); err != nil {
		return result, err
	}
	raw, observation, receivedNS, err := receiveReceiptReadbackBarrierPacketV1(
		fd,
		ControlSealCandidateReceiptSealedBytesV1,
	)
	if err != nil {
		return result, err
	}
	if err := ValidateCredentialledPacket(
		observation,
		peer,
		ControlSealCandidateReceiptSealedBytesV1,
		0,
	); err != nil {
		return result,
			failure("CSE3004", "authenticate candidate receipt-sealed packet: %v", err)
	}
	record, err := ParseCandidateReceiptSealedV1(raw)
	if err != nil {
		return result, err
	}
	if record != want {
		return result,
			failure("CSE3004", "candidate receipt-sealed authority differs")
	}
	digest, err := record.DigestV1()
	if err != nil {
		return result, err
	}
	result.Record = record
	copy(result.Wire[:], raw)
	result.SHA256 = digest
	result.Observation = observation
	result.ReceivedMonotonicNS = receivedNS
	return result, nil
}

// SendControllerReceiptReadbackAcceptedV1 sends the one exact zero-rights
// response after the controller's authorized readback succeeds.
func SendControllerReceiptReadbackAcceptedV1(
	fd int,
	record ControllerReceiptReadbackAcceptedV1,
) (ControllerReceiptReadbackAcceptedSendV1, error) {
	var result ControllerReceiptReadbackAcceptedSendV1
	wire, err := record.MarshalBinary()
	if err != nil {
		return result, err
	}
	digest, err := record.DigestV1()
	if err != nil {
		return result, err
	}
	sentNS, err := sendReceiptReadbackBarrierPacketV1(fd, wire)
	if err != nil {
		return result, err
	}
	copy(result.Wire[:], wire)
	result.SHA256 = digest
	result.SentMonotonicNS = sentNS
	return result, nil
}

// ReceiveControllerReceiptReadbackAcceptedV1 performs one blocking receive
// and authenticates the launch-bound controller and the exact response.
func ReceiveControllerReceiptReadbackAcceptedV1(
	fd int,
	peer PeerIdentity,
	want ControllerReceiptReadbackAcceptedV1,
) (ControllerReceiptReadbackAcceptedObservationV1, error) {
	if _, err := want.MarshalBinary(); err != nil {
		return ControllerReceiptReadbackAcceptedObservationV1{}, err
	}
	return receiveControllerReceiptReadbackAcceptedV1(
		fd,
		peer,
		func(record ControllerReceiptReadbackAcceptedV1) bool {
			return record == want
		},
	)
}

// ReceiveControllerReceiptReadbackAcceptedForSignalV1 authenticates the
// controller response against the exact signal already sent by the candidate.
// The controller-authenticated readback digest becomes candidate evidence.
func ReceiveControllerReceiptReadbackAcceptedForSignalV1(
	fd int,
	peer PeerIdentity,
	signal CandidateReceiptSealedV1,
	signalSHA256 [32]byte,
) (ControllerReceiptReadbackAcceptedObservationV1, error) {
	wantSignalSHA256, err := signal.DigestV1()
	if err != nil || signalSHA256 != wantSignalSHA256 {
		return ControllerReceiptReadbackAcceptedObservationV1{}, failure(
			"CSE3004",
			"candidate receipt signal digest differs before accepted receive",
		)
	}
	return receiveControllerReceiptReadbackAcceptedV1(
		fd,
		peer,
		func(record ControllerReceiptReadbackAcceptedV1) bool {
			return record.AttemptBindingSHA256 == signal.AttemptBindingSHA256 &&
				record.ExecutionGenerationID == signal.ExecutionGenerationID &&
				record.CandidateReceiptSealedSHA256 == signalSHA256
		},
	)
}

func receiveControllerReceiptReadbackAcceptedV1(
	fd int,
	peer PeerIdentity,
	accept func(ControllerReceiptReadbackAcceptedV1) bool,
) (ControllerReceiptReadbackAcceptedObservationV1, error) {
	var result ControllerReceiptReadbackAcceptedObservationV1
	if accept == nil {
		return result, failure("CSE3004", "controller acceptance authority is absent")
	}
	raw, observation, receivedNS, err := receiveReceiptReadbackBarrierPacketV1(
		fd,
		ControlSealControllerReceiptReadbackAcceptedBytesV1,
	)
	if err != nil {
		return result, err
	}
	if err := ValidateCredentialledPacket(
		observation,
		peer,
		ControlSealControllerReceiptReadbackAcceptedBytesV1,
		0,
	); err != nil {
		return result,
			failure("CSE3004", "authenticate controller readback-accepted packet: %v", err)
	}
	record, err := ParseControllerReceiptReadbackAcceptedV1(raw)
	if err != nil {
		return result, err
	}
	if !accept(record) {
		return result,
			failure("CSE3004", "controller readback-accepted authority differs")
	}
	digest, err := record.DigestV1()
	if err != nil {
		return result, err
	}
	result.Record = record
	copy(result.Wire[:], raw)
	result.SHA256 = digest
	result.Observation = observation
	result.ReceivedMonotonicNS = receivedNS
	return result, nil
}

func sendReceiptReadbackBarrierPacketV1(fd int, payload []byte) (uint64, error) {
	if fd < 0 || len(payload) != ControlSealCandidateReceiptSealedBytesV1 {
		return 0, failure("CSE3004", "receipt barrier send input is invalid")
	}
	sentNS, err := monotonicNowV1()
	if err != nil || sentNS == 0 {
		return 0, failure("CSE3004", "sample receipt barrier send time: %v", err)
	}
	written, err := syscall.SendmsgN(fd, payload, nil, nil, 0)
	if err != nil || written != len(payload) {
		return 0, failure(
			"CSE3004",
			"send exact receipt barrier packet: n=%d err=%v",
			written,
			err,
		)
	}
	return sentNS, nil
}

func receiveReceiptReadbackBarrierPacketV1(
	fd int,
	payloadBytes int,
) ([]byte, PacketObservation, uint64, error) {
	if fd < 0 || payloadBytes != ControlSealCandidateReceiptSealedBytesV1 {
		return nil, PacketObservation{}, 0,
			failure("CSE3004", "receipt barrier receive input is invalid")
	}
	payload := make([]byte, payloadBytes)
	ancillary := make(
		[]byte,
		syscall.CmsgSpace(16*4)+syscall.CmsgSpace(syscall.SizeofUcred),
	)
	n, oobn, flags, _, receiveErr := syscall.Recvmsg(
		fd,
		payload,
		ancillary,
		syscall.MSG_CMSG_CLOEXEC,
	)
	receivedNS, clockErr := monotonicNowV1()
	rights, credentials, parseErr := parseTraceAuthorityAncillaryV1(
		ancillary[:oobn],
	)
	for _, receivedFD := range rights {
		_ = syscall.Close(receivedFD)
	}
	observation := PacketObservation{
		PayloadBytes: uint64(n),
		RightsCount:  uint32(len(rights)),
		Credentials:  credentials,
		ReceiveFlags: MessageCmsgCloexec,
		MessageFlags: uint32(flags &^ syscall.MSG_CMSG_CLOEXEC),
	}
	if receiveErr != nil || clockErr != nil || n != payloadBytes ||
		receivedNS == 0 ||
		flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 ||
		parseErr != nil || len(rights) != 0 || len(credentials) != 1 {
		return nil, observation, 0, failure(
			"CSE3004",
			"receive exact receipt barrier packet: n=%d flags=%d recv=%v ancillary=%v",
			n,
			flags,
			receiveErr,
			parseErr,
		)
	}
	return payload, observation, receivedNS, nil
}

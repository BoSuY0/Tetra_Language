package controlseal

import (
	"bytes"
	"encoding/binary"
)

const (
	ControlSealCandidateReceiptSealedBytesV1            = 160
	ControlSealControllerReceiptReadbackAcceptedBytesV1 = 160
	controlSealReceiptReadbackBarrierFlagsV1            = 0x0f
	controlSealReceiptReadbackBarrierSequenceV1         = 1
)

type CandidateReceiptSealedSendV1 struct {
	Wire            [ControlSealCandidateReceiptSealedBytesV1]byte
	SHA256          [32]byte
	SentMonotonicNS uint64
}

type CandidateReceiptSealedObservationV1 struct {
	Record              CandidateReceiptSealedV1
	Wire                [ControlSealCandidateReceiptSealedBytesV1]byte
	SHA256              [32]byte
	Observation         PacketObservation
	ReceivedMonotonicNS uint64
}

type ControllerReceiptReadbackAcceptedSendV1 struct {
	Wire            [ControlSealControllerReceiptReadbackAcceptedBytesV1]byte
	SHA256          [32]byte
	SentMonotonicNS uint64
}

type ControllerReceiptReadbackAcceptedObservationV1 struct {
	Record              ControllerReceiptReadbackAcceptedV1
	Wire                [ControlSealControllerReceiptReadbackAcceptedBytesV1]byte
	SHA256              [32]byte
	Observation         PacketObservation
	ReceivedMonotonicNS uint64
}

// CandidateReceiptSealedV1 is the candidate's exact zero-rights signal after
// the runtime receipt has been written, sealed, and reread.
type CandidateReceiptSealedV1 struct {
	AttemptBindingSHA256  [32]byte
	ExecutionGenerationID [32]byte
	BootstrapCommitSHA256 [32]byte
	RuntimeReceiptSHA256  [32]byte
}

func (record CandidateReceiptSealedV1) validate() error {
	return requireControlSealDigestsV3(
		"CSE3004",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.BootstrapCommitSHA256,
		record.RuntimeReceiptSHA256,
	)
}

func (record CandidateReceiptSealedV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealCandidateReceiptSealedBytesV1)
	copy(wire[0:8], "T4CSRSL1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(
		wire[12:16],
		ControlSealCandidateReceiptSealedBytesV1,
	)
	binary.LittleEndian.PutUint32(
		wire[16:20],
		controlSealReceiptReadbackBarrierFlagsV1,
	)
	binary.LittleEndian.PutUint32(
		wire[20:24],
		controlSealReceiptReadbackBarrierSequenceV1,
	)
	putControlSealDigestV3(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 64, record.ExecutionGenerationID)
	putControlSealDigestV3(wire, 96, record.BootstrapCommitSHA256)
	putControlSealDigestV3(wire, 128, record.RuntimeReceiptSHA256)
	return wire, nil
}

func ParseCandidateReceiptSealedV1(
	wire []byte,
) (CandidateReceiptSealedV1, error) {
	if len(wire) != ControlSealCandidateReceiptSealedBytesV1 ||
		!bytes.Equal(wire[0:8], []byte("T4CSRSL1")) ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) !=
			ControlSealCandidateReceiptSealedBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) !=
			controlSealReceiptReadbackBarrierFlagsV1 ||
		binary.LittleEndian.Uint32(wire[20:24]) !=
			controlSealReceiptReadbackBarrierSequenceV1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 0 {
		return CandidateReceiptSealedV1{},
			failure("CSE3004", "candidate receipt-sealed fixed bytes drifted")
	}
	record := CandidateReceiptSealedV1{
		AttemptBindingSHA256:  controlSealDigestAtV3(wire, 32),
		ExecutionGenerationID: controlSealDigestAtV3(wire, 64),
		BootstrapCommitSHA256: controlSealDigestAtV3(wire, 96),
		RuntimeReceiptSHA256:  controlSealDigestAtV3(wire, 128),
	}
	if err := record.validate(); err != nil {
		return CandidateReceiptSealedV1{}, err
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		return CandidateReceiptSealedV1{},
			failure("CSE3004", "candidate receipt-sealed wire is not canonical")
	}
	return record, nil
}

func (record CandidateReceiptSealedV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3(
		"tetra.control-seal.candidate-receipt-sealed.v1\x00",
		wire,
	), nil
}

// ControllerReceiptReadbackAcceptedV1 is the controller's exact zero-rights
// acknowledgement after the one authorized C7 receipt readback succeeds.
type ControllerReceiptReadbackAcceptedV1 struct {
	AttemptBindingSHA256         [32]byte
	ExecutionGenerationID        [32]byte
	CandidateReceiptSealedSHA256 [32]byte
	ReceiptSealReadbackSHA256    [32]byte
}

func (record ControllerReceiptReadbackAcceptedV1) validate() error {
	return requireControlSealDigestsV3(
		"CSE3004",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.CandidateReceiptSealedSHA256,
		record.ReceiptSealReadbackSHA256,
	)
}

func (record ControllerReceiptReadbackAcceptedV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealControllerReceiptReadbackAcceptedBytesV1)
	copy(wire[0:8], "T4CSRBA1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(
		wire[12:16],
		ControlSealControllerReceiptReadbackAcceptedBytesV1,
	)
	binary.LittleEndian.PutUint32(
		wire[16:20],
		controlSealReceiptReadbackBarrierFlagsV1,
	)
	binary.LittleEndian.PutUint32(
		wire[20:24],
		controlSealReceiptReadbackBarrierSequenceV1,
	)
	putControlSealDigestV3(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 64, record.ExecutionGenerationID)
	putControlSealDigestV3(wire, 96, record.CandidateReceiptSealedSHA256)
	putControlSealDigestV3(wire, 128, record.ReceiptSealReadbackSHA256)
	return wire, nil
}

func ParseControllerReceiptReadbackAcceptedV1(
	wire []byte,
) (ControllerReceiptReadbackAcceptedV1, error) {
	if len(wire) != ControlSealControllerReceiptReadbackAcceptedBytesV1 ||
		!bytes.Equal(wire[0:8], []byte("T4CSRBA1")) ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) !=
			ControlSealControllerReceiptReadbackAcceptedBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) !=
			controlSealReceiptReadbackBarrierFlagsV1 ||
		binary.LittleEndian.Uint32(wire[20:24]) !=
			controlSealReceiptReadbackBarrierSequenceV1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 0 {
		return ControllerReceiptReadbackAcceptedV1{},
			failure("CSE3004", "controller readback-accepted fixed bytes drifted")
	}
	record := ControllerReceiptReadbackAcceptedV1{
		AttemptBindingSHA256:         controlSealDigestAtV3(wire, 32),
		ExecutionGenerationID:        controlSealDigestAtV3(wire, 64),
		CandidateReceiptSealedSHA256: controlSealDigestAtV3(wire, 96),
		ReceiptSealReadbackSHA256:    controlSealDigestAtV3(wire, 128),
	}
	if err := record.validate(); err != nil {
		return ControllerReceiptReadbackAcceptedV1{}, err
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		return ControllerReceiptReadbackAcceptedV1{},
			failure("CSE3004", "controller readback-accepted wire is not canonical")
	}
	return record, nil
}

func (record ControllerReceiptReadbackAcceptedV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3(
		"tetra.control-seal.controller-receipt-readback-accepted.v1\x00",
		wire,
	), nil
}

package runtimeabi

import "encoding/binary"

// CandidatePrivateSinkReservationV2 binds only the fd199 observation that
// exists before the candidate sends PREPARE_ACK.
type CandidatePrivateSinkReservationV2 struct {
	AttemptBindingSHA256          [32]byte
	ExecutionGenerationID         [32]byte
	PrivateSinkFD                 uint32
	PrePrepareEBADF               int32
	PrePrepareFcntlCallsiteSHA256 [32]byte
}

// DigestV2 returns the exact causal prepare-time reservation digest.
func (record CandidatePrivateSinkReservationV2) DigestV2() ([32]byte, error) {
	if record.PrivateSinkFD != 199 || record.PrePrepareEBADF != 9 {
		return [32]byte{}, newControlSealError(
			"CSE3002", "candidate private sink prepare observation drifted",
		)
	}
	if err := requireControlSealDigests(
		"CSE3002",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.PrePrepareFcntlCallsiteSHA256,
	); err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest(
		"tetra.control-seal.candidate-private-sink-reservation.v2\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		controlSealReservationU32(record.PrivateSinkFD),
		controlSealReservationI32(record.PrePrepareEBADF),
		record.PrePrepareFcntlCallsiteSHA256[:],
	), nil
}

// CandidateReceiptSinkAdoptionV1 binds the exact post-COMMIT sink move and
// the controller's later read-only receipt seal/readback.
type CandidateReceiptSinkAdoptionV1 struct {
	AttemptBindingSHA256         [32]byte
	ExecutionGenerationID        [32]byte
	PrivateSinkReservationSHA256 [32]byte
	BootstrapCommitSHA256        [32]byte
	SinkObjectIdentitySHA256     [32]byte
	ReceiptSealReadbackSHA256    [32]byte
	CandidateProgramSHA256       [32]byte
	PreDup3FcntlCallsiteSHA256   [32]byte
	Dup3CallsiteSHA256           [32]byte
	CloseSourceCallsiteSHA256    [32]byte
	SourceFD                     uint32
	TargetFD                     uint32
	ExpectedEBADF                int32
}

// DigestV1 returns the exact post-COMMIT adoption digest.
func (record CandidateReceiptSinkAdoptionV1) DigestV1() ([32]byte, error) {
	if record.SourceFD != 198 || record.TargetFD != 199 ||
		record.ExpectedEBADF != 9 {
		return [32]byte{}, newControlSealError(
			"CSE3002", "candidate receipt sink adoption descriptor proof drifted",
		)
	}
	if err := requireControlSealDigests(
		"CSE3002",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.PrivateSinkReservationSHA256,
		record.BootstrapCommitSHA256,
		record.SinkObjectIdentitySHA256,
		record.ReceiptSealReadbackSHA256,
		record.CandidateProgramSHA256,
		record.PreDup3FcntlCallsiteSHA256,
		record.Dup3CallsiteSHA256,
		record.CloseSourceCallsiteSHA256,
	); err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest(
		"tetra.control-seal.candidate-receipt-sink-adoption.v1\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		record.PrivateSinkReservationSHA256[:],
		record.BootstrapCommitSHA256[:],
		record.SinkObjectIdentitySHA256[:],
		record.ReceiptSealReadbackSHA256[:],
		record.CandidateProgramSHA256[:],
		record.PreDup3FcntlCallsiteSHA256[:],
		record.Dup3CallsiteSHA256[:],
		record.CloseSourceCallsiteSHA256[:],
		controlSealReservationU32(record.SourceFD),
		controlSealReservationU32(record.TargetFD),
		controlSealReservationI32(record.ExpectedEBADF),
	), nil
}

func controlSealReservationU32(value uint32) []byte {
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], value)
	return encoded[:]
}

func controlSealReservationI32(value int32) []byte {
	return controlSealReservationU32(uint32(value))
}

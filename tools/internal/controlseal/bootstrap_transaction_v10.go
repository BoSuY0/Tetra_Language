package controlseal

import "encoding/binary"

// BootstrapCapabilityTransactionInputV10 owns no descriptor. The caller must
// keep every descriptor live until this function returns and then apply the
// phase-specific close policy.
type BootstrapCapabilityTransactionInputV10 struct {
	Envelope ControlSealBootstrapCapabilityEnvelopeV1

	CandidateControlFD int
	WorkerControlFD    int
	CandidatePeer      PeerIdentity
	WorkerPeer         PeerIdentity
	CandidateRights    []int
	WorkerRights       []int

	CandidatePrivateSinkReservation CandidatePrivateSinkReservationV2
	CandidateFD3BindingSHA256       [32]byte
	WorkerFD3BindingSHA256          [32]byte
	DeadlineMonotonicNS             uint64
}

// BootstrapCapabilityTransactionResultV10 preserves the complete ordered
// PREPARE, ACK, and COMMIT controller transcript.
type BootstrapCapabilityTransactionResultV10 struct {
	EnvelopeSHA256        [32]byte
	CandidateSubsetSHA256 [32]byte
	WorkerSubsetSHA256    [32]byte
	CandidateAck          ControlSealBootstrapPrepareAckV1
	WorkerAck             ControlSealBootstrapPrepareAckV1
	CandidateAckSHA256    [32]byte
	WorkerAckSHA256       [32]byte
	PrepareAckPairSHA256  [32]byte
	Commit                ControlSealBootstrapCommitV1
	CommitSHA256          [32]byte

	CandidateEnvelopeSentNS uint64
	WorkerEnvelopeSentNS    uint64
	CandidateAckReceivedNS  uint64
	WorkerAckReceivedNS     uint64
	CandidateCommitSentNS   uint64
	WorkerCommitSentNS      uint64

	CandidateAckObservation PacketObservation
	WorkerAckObservation    PacketObservation
}

func validateBootstrapTransactionInputV10(
	input BootstrapCapabilityTransactionInputV10,
) ([32]byte, [32]byte, [32]byte, []byte, error) {
	if input.CandidateControlFD < 0 || input.WorkerControlFD < 0 ||
		input.CandidateControlFD == input.WorkerControlFD ||
		input.CandidatePeer.PID == 0 || input.WorkerPeer.PID == 0 ||
		input.CandidatePeer.PID == input.WorkerPeer.PID ||
		len(input.CandidateRights) != 3 || len(input.WorkerRights) != 6 ||
		input.DeadlineMonotonicNS == 0 ||
		digestIsZero(input.CandidateFD3BindingSHA256) ||
		digestIsZero(input.WorkerFD3BindingSHA256) {
		return [32]byte{}, [32]byte{}, [32]byte{}, nil,
			failure("CSE3002", "bootstrap transaction input is incomplete")
	}
	seen := map[int]struct{}{
		input.CandidateControlFD: {},
		input.WorkerControlFD:    {},
	}
	for _, fd := range append(
		append([]int(nil), input.CandidateRights...), input.WorkerRights...,
	) {
		if fd < 0 {
			return [32]byte{}, [32]byte{}, [32]byte{}, nil,
				failure("CSE3002", "bootstrap transaction right is invalid")
		}
		if _, duplicate := seen[fd]; duplicate {
			return [32]byte{}, [32]byte{}, [32]byte{}, nil,
				failure("CSE3002", "bootstrap transaction descriptor is aliased")
		}
		seen[fd] = struct{}{}
	}
	if input.CandidatePrivateSinkReservation.AttemptBindingSHA256 !=
		input.Envelope.AttemptBindingSHA256 ||
		input.CandidatePrivateSinkReservation.ExecutionGenerationID !=
			input.Envelope.ExecutionGenerationID {
		return [32]byte{}, [32]byte{}, [32]byte{}, nil,
			failure("CSE3002", "bootstrap reservation identity differs from envelope")
	}
	reservationSHA256, err := input.CandidatePrivateSinkReservation.DigestV2()
	if err != nil {
		return [32]byte{}, [32]byte{}, [32]byte{}, nil, err
	}
	envelopeWire, err := input.Envelope.MarshalBinary()
	if err != nil {
		return [32]byte{}, [32]byte{}, [32]byte{}, nil, err
	}
	envelopeSHA256, err := input.Envelope.DigestV1()
	if err != nil {
		return [32]byte{}, [32]byte{}, [32]byte{}, nil, err
	}
	var candidateExtension [64]byte
	copy(candidateExtension[:32], reservationSHA256[:])
	copy(candidateExtension[32:], input.CandidateFD3BindingSHA256[:])
	var workerExtension [64]byte
	copy(workerExtension[32:], input.WorkerFD3BindingSHA256[:])
	candidateSubset, err := controlSealAdoptedSubsetDigestV1(
		envelopeSHA256,
		ControlSealRecipientCandidateV1,
		input.Envelope.Rows,
		candidateExtension,
	)
	if err != nil {
		return [32]byte{}, [32]byte{}, [32]byte{}, nil, err
	}
	workerSubset, err := controlSealAdoptedSubsetDigestV1(
		envelopeSHA256,
		ControlSealRecipientWorkerV1,
		input.Envelope.Rows,
		workerExtension,
	)
	if err != nil {
		return [32]byte{}, [32]byte{}, [32]byte{}, nil, err
	}
	return envelopeSHA256, candidateSubset, workerSubset, envelopeWire, nil
}

func controlSealAdoptedSubsetDigestV1(
	envelopeSHA256 [32]byte,
	role uint32,
	rows [ControlSealDescriptorRowCountV1]ControlSealBootstrapDescriptorRowV1,
	extension [64]byte,
) ([32]byte, error) {
	if digestIsZero(envelopeSHA256) {
		return [32]byte{}, failure("CSE3002", "bootstrap subset envelope digest is zero")
	}
	first, count := uint32(0), uint32(3)
	if role == ControlSealRecipientWorkerV1 {
		first, count = 3, 6
	} else if role != ControlSealRecipientCandidateV1 {
		return [32]byte{}, failure("CSE3002", "bootstrap subset role is invalid")
	}
	if err := validateControlSealDescriptorRowsV3(rows); err != nil {
		return [32]byte{}, err
	}
	var roleRaw [4]byte
	var firstRaw [4]byte
	var countRaw [4]byte
	binary.LittleEndian.PutUint32(roleRaw[:], role)
	binary.LittleEndian.PutUint32(firstRaw[:], first)
	binary.LittleEndian.PutUint32(countRaw[:], count)
	parts := [][]byte{
		envelopeSHA256[:], roleRaw[:], firstRaw[:], countRaw[:],
	}
	for index := int(first); index < int(first+count); index++ {
		parts = append(parts, rows[index].marshalUnchecked())
	}
	parts = append(parts, extension[:])
	return controlSealDigestV3(
		"tetra.control-seal.bootstrap-adopted-subset.v1\x00", parts...,
	), nil
}

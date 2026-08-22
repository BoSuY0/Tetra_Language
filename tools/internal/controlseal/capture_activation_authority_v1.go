package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
)

const captureActivationTimeoutNSV1 = uint64(30_000_000_000)

// InitialWStoppedObservationV1 is the exact replayable first PIDFD stop
// observation. Fixed waitid constants are part of its digest, not caller input.
type InitialWStoppedObservationV1 struct {
	AttemptBindingSHA256         [32]byte
	ExecutionGenerationID        [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	CandidateStarttimeTicks      uint64
	CandidateTGID                uint32
	CandidateRealUID             uint32
	CandidateTaskCount           uint32
	StopObservedMonotonicNS      uint64
}

// DigestV1 binds the exact V84 initial WSTOPPED observation preimage.
func (observation InitialWStoppedObservationV1) DigestV1() ([32]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3005",
		observation.AttemptBindingSHA256,
		observation.ExecutionGenerationID,
		observation.CandidatePIDFDIdentitySHA256,
	); err != nil {
		return [32]byte{}, err
	}
	if observation.CandidateStarttimeTicks == 0 ||
		observation.CandidateTGID == 0 ||
		observation.CandidateTaskCount != 1 ||
		observation.StopObservedMonotonicNS == 0 {
		return [32]byte{}, failure(
			"CSE3005",
			"initial WSTOPPED identity, task count, or time is invalid",
		)
	}
	var scalars [44]byte
	binary.LittleEndian.PutUint64(
		scalars[0:8],
		observation.CandidateStarttimeTicks,
	)
	binary.LittleEndian.PutUint32(scalars[8:12], observation.CandidateTGID)
	binary.LittleEndian.PutUint32(scalars[12:16], observation.CandidateRealUID)
	binary.LittleEndian.PutUint32(scalars[16:20], 3)
	binary.LittleEndian.PutUint32(scalars[20:24], 5)
	binary.LittleEndian.PutUint32(scalars[24:28], 19)
	binary.LittleEndian.PutUint32(scalars[28:32], 0x01000002)
	binary.LittleEndian.PutUint32(scalars[32:36], observation.CandidateTaskCount)
	binary.LittleEndian.PutUint64(
		scalars[36:44],
		observation.StopObservedMonotonicNS,
	)
	return controlSealDigestV3(
		"tetra.control-seal.initial-wstopped-observation.v1\x00",
		observation.AttemptBindingSHA256[:],
		observation.ExecutionGenerationID[:],
		observation.CandidatePIDFDIdentitySHA256[:],
		scalars[:],
	), nil
}

// CaptureDeadlineV1 performs the one checked 30-second deadline addition.
func (observation InitialWStoppedObservationV1) CaptureDeadlineV1() (uint64, error) {
	if observation.StopObservedMonotonicNS == 0 ||
		observation.StopObservedMonotonicNS >
			^uint64(0)-captureActivationTimeoutNSV1 {
		return 0, failure("CSE3005", "capture deadline addition overflows")
	}
	return observation.StopObservedMonotonicNS + captureActivationTimeoutNSV1, nil
}

// ValidateInitialWStoppedObservationV1 independently replays both the digest
// and the exact checked-add deadline relationship.
func ValidateInitialWStoppedObservationV1(
	observation InitialWStoppedObservationV1,
	wantSHA256 [32]byte,
	captureDeadlineMonotonicNS uint64,
) error {
	if digestIsZero(wantSHA256) {
		return failure("CSE3005", "initial WSTOPPED digest is zero")
	}
	gotSHA256, err := observation.DigestV1()
	if err != nil {
		return err
	}
	deadline, err := observation.CaptureDeadlineV1()
	if err != nil {
		return err
	}
	if gotSHA256 != wantSHA256 || deadline != captureDeadlineMonotonicNS {
		return failure(
			"CSE3005",
			"initial WSTOPPED digest or capture deadline differs",
		)
	}
	return nil
}

// SnapshotContainerAuthorityBindingV1 binds every activation digest in wire
// order and the exact immutable snapshot-container layout without a cycle.
func SnapshotContainerAuthorityBindingV1(
	record CaptureWorkerStartV3,
) ([32]byte, error) {
	digests := [][32]byte{
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.CandidateIdentitySHA256,
		record.WorkerProcReadySHA256,
		record.ControllerIdentitySHA256,
		record.TraceReceiptPairSHA256,
		record.BootstrapEnvelopeSHA256,
		record.BootstrapCommitSHA256,
		record.ProcBindingSHA256,
		record.ProcTransferSHA256,
		record.ProcAdoptionAckSHA256,
		record.StopObservationSHA256,
		record.CaptureContractSHA256,
	}
	if err := requireControlSealDigestsV3("CSE3005", digests...); err != nil {
		return [32]byte{}, err
	}
	hash := sha256.New()
	_, _ = hash.Write(
		[]byte("tetra.control-seal.snapshot-container-authority-binding.v1\x00"),
	)
	for _, digest := range digests {
		_, _ = hash.Write(digest[:])
	}
	var header [32]byte
	copy(header[0:8], "T4CSSNP1")
	binary.LittleEndian.PutUint32(header[8:12], 1)
	binary.LittleEndian.PutUint32(header[12:16], snapshotHeaderBytesV1)
	binary.LittleEndian.PutUint64(header[16:24], SnapshotContainerBytesV1)
	binary.LittleEndian.PutUint32(header[24:28], snapshotRowCountV1)
	binary.LittleEndian.PutUint32(header[28:32], snapshotRowBytesV1)
	_, _ = hash.Write(header[:])
	for _, row := range snapshotLayoutV1 {
		var raw [40]byte
		binary.LittleEndian.PutUint32(raw[0:4], row.kind)
		binary.LittleEndian.PutUint64(raw[8:16], row.offset)
		binary.LittleEndian.PutUint64(raw[16:24], row.slot)
		binary.LittleEndian.PutUint64(raw[24:32], row.minimum)
		binary.LittleEndian.PutUint64(raw[32:40], row.maximum)
		_, _ = hash.Write(raw[:])
	}
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result, nil
}

// ValidateSnapshotContainerAuthorityBindingV1 independently recomputes the
// authority binding from the activation rather than trusting the producer.
func ValidateSnapshotContainerAuthorityBindingV1(
	record CaptureWorkerStartV3,
) error {
	if digestIsZero(record.SnapshotContainerAuthorityBindingSHA256) {
		return failure("CSE3005", "snapshot-container authority binding is zero")
	}
	want, err := SnapshotContainerAuthorityBindingV1(record)
	if err != nil {
		return err
	}
	if record.SnapshotContainerAuthorityBindingSHA256 != want {
		return failure(
			"CSE3005",
			"snapshot-container authority binding differs from activation",
		)
	}
	return nil
}

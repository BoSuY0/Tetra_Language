package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
)

const (
	ControlSealReceiptMonitorStatBytesV2    = 64
	ControlSealReceiptSealReadbackBytesV2   = 768
	controlSealReceiptReadbackFlagsV2       = 255
	controlSealReceiptMonitorRoleV2         = 1
	controlSealReceiptReadbackPreadResultV2 = 160
)

// ControlSealReceiptMonitorStatV2 is one exact controller read-only monitor
// observation before or after the full receipt read.
type ControlSealReceiptMonitorStatV2 struct {
	StDev       uint64
	StIno       uint64
	StMode      uint32
	StUID       uint32
	StGID       uint32
	StNlink     uint32
	StSize      uint64
	RawFGetFL   uint32
	RawFGetFD   uint32
	Seals       uint32
	FstatResult int32
	FstatErrno  int32
}

func (record ControlSealReceiptMonitorStatV2) validate() error {
	if record.StDev == 0 || record.StIno == 0 ||
		record.StMode&0o170000 != 0o100000 ||
		record.StSize != ControlSealMemrtReceiptBytesV1 ||
		record.RawFGetFL&3 != 0 ||
		record.RawFGetFL&0o2000 != 0 ||
		record.RawFGetFD != 1 ||
		record.Seals != ControlSealRequiredSealsV1 ||
		record.FstatResult != 0 || record.FstatErrno != 0 {
		return newControlSealError(
			"CSE3002",
			"controller receipt monitor stat observation drifted",
		)
	}
	return nil
}

func (record ControlSealReceiptMonitorStatV2) marshalUnchecked() []byte {
	wire := make([]byte, ControlSealReceiptMonitorStatBytesV2)
	binary.LittleEndian.PutUint64(wire[0:8], record.StDev)
	binary.LittleEndian.PutUint64(wire[8:16], record.StIno)
	binary.LittleEndian.PutUint32(wire[16:20], record.StMode)
	binary.LittleEndian.PutUint32(wire[20:24], record.StUID)
	binary.LittleEndian.PutUint32(wire[24:28], record.StGID)
	binary.LittleEndian.PutUint32(wire[28:32], record.StNlink)
	binary.LittleEndian.PutUint64(wire[32:40], record.StSize)
	binary.LittleEndian.PutUint32(wire[40:44], record.RawFGetFL)
	binary.LittleEndian.PutUint32(wire[44:48], record.RawFGetFD)
	binary.LittleEndian.PutUint32(wire[48:52], record.Seals)
	binary.LittleEndian.PutUint32(wire[52:56], uint32(record.FstatResult))
	binary.LittleEndian.PutUint32(wire[56:60], uint32(record.FstatErrno))
	return wire
}

func parseControlSealReceiptMonitorStatV2(
	wire []byte,
) (ControlSealReceiptMonitorStatV2, error) {
	if len(wire) != ControlSealReceiptMonitorStatBytesV2 ||
		binary.LittleEndian.Uint32(wire[60:64]) != 0 {
		return ControlSealReceiptMonitorStatV2{}, newControlSealError(
			"CSE3002",
			"controller receipt monitor stat encoding drifted",
		)
	}
	record := ControlSealReceiptMonitorStatV2{
		StDev:       binary.LittleEndian.Uint64(wire[0:8]),
		StIno:       binary.LittleEndian.Uint64(wire[8:16]),
		StMode:      binary.LittleEndian.Uint32(wire[16:20]),
		StUID:       binary.LittleEndian.Uint32(wire[20:24]),
		StGID:       binary.LittleEndian.Uint32(wire[24:28]),
		StNlink:     binary.LittleEndian.Uint32(wire[28:32]),
		StSize:      binary.LittleEndian.Uint64(wire[32:40]),
		RawFGetFL:   binary.LittleEndian.Uint32(wire[40:44]),
		RawFGetFD:   binary.LittleEndian.Uint32(wire[44:48]),
		Seals:       binary.LittleEndian.Uint32(wire[48:52]),
		FstatResult: int32(binary.LittleEndian.Uint32(wire[52:56])),
		FstatErrno:  int32(binary.LittleEndian.Uint32(wire[56:60])),
	}
	if err := record.validate(); err != nil {
		return ControlSealReceiptMonitorStatV2{}, err
	}
	return record, nil
}

// ControlSealReceiptSealReadbackV2 preserves the exact controller observation
// that replaces the incomplete V1 before/after stat digests.
type ControlSealReceiptSealReadbackV2 struct {
	AttemptBindingSHA256           [32]byte
	ExecutionGenerationID          [32]byte
	SinkObjectIdentitySHA256       [32]byte
	BootstrapCommitSHA256          [32]byte
	PrivateSinkReservationSHA256   [32]byte
	ControllerIdentitySHA256       [32]byte
	C7R2ProgramSHA256              [32]byte
	TerminalCallsiteManifestSHA256 [32]byte
	BeforeStat                     ControlSealReceiptMonitorStatV2
	RuntimeReceipt                 [ControlSealMemrtReceiptBytesV1]byte
	RuntimeReceiptSHA256           [32]byte
	AfterStat                      ControlSealReceiptMonitorStatV2
	Pread64CallsiteSHA256          [32]byte
	BeforeFstatCallsiteSHA256      [32]byte
	AfterFstatCallsiteSHA256       [32]byte
	SealReadbackCallsiteSHA256     [32]byte
	ObservationStartedNS           uint64
	ReceiptReadNS                  uint64
	ObservationCompletedNS         uint64
}

func (record ControlSealReceiptSealReadbackV2) validate() error {
	if err := requireControlSealDigests(
		"CSE3002",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.SinkObjectIdentitySHA256,
		record.BootstrapCommitSHA256,
		record.PrivateSinkReservationSHA256,
		record.ControllerIdentitySHA256,
		record.C7R2ProgramSHA256,
		record.TerminalCallsiteManifestSHA256,
		record.RuntimeReceiptSHA256,
		record.Pread64CallsiteSHA256,
		record.BeforeFstatCallsiteSHA256,
		record.AfterFstatCallsiteSHA256,
		record.SealReadbackCallsiteSHA256,
	); err != nil {
		return err
	}
	if err := record.BeforeStat.validate(); err != nil {
		return err
	}
	if err := record.AfterStat.validate(); err != nil {
		return err
	}
	if record.BeforeStat != record.AfterStat {
		return newControlSealError(
			"CSE3002",
			"controller receipt monitor changed across readback",
		)
	}
	if _, err := ParseMemrtControlSealReceiptV1(record.RuntimeReceipt[:]); err != nil {
		return newControlSealError(
			"CSE3002",
			"controller receipt readback is not a canonical runtime receipt",
		)
	}
	if sha256.Sum256(record.RuntimeReceipt[:]) != record.RuntimeReceiptSHA256 {
		return newControlSealError(
			"CSE3002",
			"controller runtime receipt digest drifted",
		)
	}
	if record.ObservationStartedNS == 0 ||
		record.ObservationStartedNS > record.ReceiptReadNS ||
		record.ReceiptReadNS > record.ObservationCompletedNS {
		return newControlSealError(
			"CSE3002",
			"controller receipt readback monotonic order drifted",
		)
	}
	return nil
}

func (record ControlSealReceiptSealReadbackV2) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealReceiptSealReadbackBytesV2)
	copy(wire[0:8], "T4CSRBR2")
	binary.LittleEndian.PutUint32(wire[8:12], 2)
	binary.LittleEndian.PutUint32(
		wire[12:16],
		ControlSealReceiptSealReadbackBytesV2,
	)
	binary.LittleEndian.PutUint32(wire[16:20], controlSealReceiptReadbackFlagsV2)
	binary.LittleEndian.PutUint32(wire[20:24], controlSealReceiptMonitorRoleV2)
	for _, field := range []struct {
		offset int
		value  [32]byte
	}{
		{24, record.AttemptBindingSHA256},
		{56, record.ExecutionGenerationID},
		{88, record.SinkObjectIdentitySHA256},
		{120, record.BootstrapCommitSHA256},
		{152, record.PrivateSinkReservationSHA256},
		{184, record.ControllerIdentitySHA256},
		{216, record.C7R2ProgramSHA256},
		{248, record.TerminalCallsiteManifestSHA256},
		{504, record.RuntimeReceiptSHA256},
		{600, record.Pread64CallsiteSHA256},
		{632, record.BeforeFstatCallsiteSHA256},
		{664, record.AfterFstatCallsiteSHA256},
		{696, record.SealReadbackCallsiteSHA256},
	} {
		copy(wire[field.offset:field.offset+32], field.value[:])
	}
	copy(wire[280:344], record.BeforeStat.marshalUnchecked())
	copy(wire[344:504], record.RuntimeReceipt[:])
	copy(wire[536:600], record.AfterStat.marshalUnchecked())
	binary.LittleEndian.PutUint64(wire[728:736], record.ObservationStartedNS)
	binary.LittleEndian.PutUint64(wire[736:744], record.ReceiptReadNS)
	binary.LittleEndian.PutUint64(wire[744:752], record.ObservationCompletedNS)
	binary.LittleEndian.PutUint32(
		wire[760:764],
		controlSealReceiptReadbackPreadResultV2,
	)
	return wire, nil
}

func ParseControlSealReceiptSealReadbackV2(
	wire []byte,
) (ControlSealReceiptSealReadbackV2, error) {
	if len(wire) != ControlSealReceiptSealReadbackBytesV2 ||
		!bytes.Equal(wire[0:8], []byte("T4CSRBR2")) ||
		binary.LittleEndian.Uint32(wire[8:12]) != 2 ||
		binary.LittleEndian.Uint32(wire[12:16]) !=
			ControlSealReceiptSealReadbackBytesV2 ||
		binary.LittleEndian.Uint32(wire[16:20]) !=
			controlSealReceiptReadbackFlagsV2 ||
		binary.LittleEndian.Uint32(wire[20:24]) !=
			controlSealReceiptMonitorRoleV2 ||
		binary.LittleEndian.Uint64(wire[752:760]) != 0 ||
		binary.LittleEndian.Uint32(wire[760:764]) !=
			controlSealReceiptReadbackPreadResultV2 ||
		binary.LittleEndian.Uint32(wire[764:768]) != 0 {
		return ControlSealReceiptSealReadbackV2{}, newControlSealError(
			"CSE3002",
			"controller receipt readback fixed bytes drifted",
		)
	}
	before, err := parseControlSealReceiptMonitorStatV2(wire[280:344])
	if err != nil {
		return ControlSealReceiptSealReadbackV2{}, err
	}
	after, err := parseControlSealReceiptMonitorStatV2(wire[536:600])
	if err != nil {
		return ControlSealReceiptSealReadbackV2{}, err
	}
	record := ControlSealReceiptSealReadbackV2{
		AttemptBindingSHA256:           controlSealDigestAt(wire, 24),
		ExecutionGenerationID:          controlSealDigestAt(wire, 56),
		SinkObjectIdentitySHA256:       controlSealDigestAt(wire, 88),
		BootstrapCommitSHA256:          controlSealDigestAt(wire, 120),
		PrivateSinkReservationSHA256:   controlSealDigestAt(wire, 152),
		ControllerIdentitySHA256:       controlSealDigestAt(wire, 184),
		C7R2ProgramSHA256:              controlSealDigestAt(wire, 216),
		TerminalCallsiteManifestSHA256: controlSealDigestAt(wire, 248),
		BeforeStat:                     before,
		RuntimeReceiptSHA256:           controlSealDigestAt(wire, 504),
		AfterStat:                      after,
		Pread64CallsiteSHA256:          controlSealDigestAt(wire, 600),
		BeforeFstatCallsiteSHA256:      controlSealDigestAt(wire, 632),
		AfterFstatCallsiteSHA256:       controlSealDigestAt(wire, 664),
		SealReadbackCallsiteSHA256:     controlSealDigestAt(wire, 696),
		ObservationStartedNS:           binary.LittleEndian.Uint64(wire[728:736]),
		ReceiptReadNS:                  binary.LittleEndian.Uint64(wire[736:744]),
		ObservationCompletedNS:         binary.LittleEndian.Uint64(wire[744:752]),
	}
	copy(record.RuntimeReceipt[:], wire[344:504])
	if err := record.validate(); err != nil {
		return ControlSealReceiptSealReadbackV2{}, err
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		return ControlSealReceiptSealReadbackV2{}, newControlSealError(
			"CSE3002",
			"controller receipt readback is not canonical",
		)
	}
	return record, nil
}

func (record ControlSealReceiptSealReadbackV2) DigestV2() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest(
		"tetra.control-seal.receipt-seal-readback.v2\x00",
		wire,
	), nil
}

// CandidateReceiptSinkAdoptionV2 binds the post-COMMIT candidate flow to the
// exact controller readback record digest.
type CandidateReceiptSinkAdoptionV2 struct {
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

func (record CandidateReceiptSinkAdoptionV2) DigestV2() ([32]byte, error) {
	if record.SourceFD != 198 || record.TargetFD != 199 ||
		record.ExpectedEBADF != 9 {
		return [32]byte{}, newControlSealError(
			"CSE3002",
			"candidate receipt sink adoption v2 descriptor proof drifted",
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
		"tetra.control-seal.candidate-receipt-sink-adoption.v2\x00",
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

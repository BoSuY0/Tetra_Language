package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
)

const (
	ControlSealPreTraceLaunchContextBytesV1 = 256
	ControlSealCaptureReadyBytesV1          = 512
	ControlSealReadyAcceptedBytesV1         = 128
	ControlSealBootstrapEnvelopeBytesV1     = 2048
	ControlSealDescriptorRowBytesV1         = 128
	ControlSealDescriptorRowCountV1         = 9
	ControlSealPrepareAckBytesV1            = 128
	ControlSealCommitBytesV1                = 128
	ControlSealCandidateControlCloseBytesV1 = 128
	ControlSealProcTransferBytesV1          = 512
	ControlSealSourceCloseBytesV1           = 256
	ControlSealAdoptionAckBytesV2           = 128
	ControlSealWorkerProcReadyBytesV1       = 256
	ControlSealWorkerProcReadyBytesV2       = 256
	ControlSealWorkerStartBytesV3           = 512

	ControlSealSnapshotContainerBytesV1 = 3_178_496
	ControlSealPlanExtentBytesV1        = 528_384
	ControlSealRequiredSealsV1          = uint32(0x0f)
	ControlSealNotApplicableU32         = uint32(math.MaxUint32)
	ControlSealNotApplicableU64         = uint64(math.MaxUint64)
)

// ControlSealPreTraceLaunchContextV1 is the exact C9 packet that gives one
// protected child its immutable pre-Hello authority through fd3.
type ControlSealPreTraceLaunchContextV1 struct {
	ImageRole                  uint32
	Sequence                   uint64
	AttemptBindingSHA256       [32]byte
	ExecutionGenerationID      [32]byte
	RoleELFSHA256              [32]byte
	ControllerIdentitySHA256   [32]byte
	CaptureContractSHA256      [32]byte
	ReceiptSinkPolicySHA256    [32]byte
	CaptureReadyCallsiteSHA256 [32]byte
}

func (record ControlSealPreTraceLaunchContextV1) validate() error {
	wantSequence := uint64(0)
	if record.ImageRole == TraceRoleWorker {
		wantSequence = 1
	} else if record.ImageRole != TraceRoleCandidate {
		return failure("CSE3001", "pre-trace launch context role is invalid")
	}
	if record.Sequence != wantSequence {
		return failure("CSE3001", "pre-trace launch context sequence drifted")
	}
	return requireControlSealDigestsV3(
		"CSE3001",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.RoleELFSHA256,
		record.ControllerIdentitySHA256,
		record.CaptureContractSHA256,
		record.ReceiptSinkPolicySHA256,
		record.CaptureReadyCallsiteSHA256,
	)
}

// MarshalBinary renders the exact 256-byte C9 launch-context packet.
func (record ControlSealPreTraceLaunchContextV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealPreTraceLaunchContextBytesV1)
	copy(wire[0:8], "T4CSLCX1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealPreTraceLaunchContextBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], record.ImageRole)
	binary.LittleEndian.PutUint32(wire[20:24], 0x0f)
	binary.LittleEndian.PutUint64(wire[24:32], record.Sequence)
	putControlSealDigestV3(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 64, record.ExecutionGenerationID)
	putControlSealDigestV3(wire, 96, record.RoleELFSHA256)
	putControlSealDigestV3(wire, 128, record.ControllerIdentitySHA256)
	putControlSealDigestV3(wire, 160, record.CaptureContractSHA256)
	putControlSealDigestV3(wire, 192, record.ReceiptSinkPolicySHA256)
	putControlSealDigestV3(wire, 224, record.CaptureReadyCallsiteSHA256)
	return wire, nil
}

// ParseControlSealPreTraceLaunchContextV1 accepts only the literal C9 ABI and
// the role-specific sequence. Authority equality is checked separately.
func ParseControlSealPreTraceLaunchContextV1(
	wire []byte,
	wantRole uint32,
) (ControlSealPreTraceLaunchContextV1, error) {
	if len(wire) != ControlSealPreTraceLaunchContextBytesV1 ||
		string(wire[0:8]) != "T4CSLCX1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealPreTraceLaunchContextBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != wantRole ||
		binary.LittleEndian.Uint32(wire[20:24]) != 0x0f {
		return ControlSealPreTraceLaunchContextV1{},
			failure("CSE3001", "pre-trace launch context fixed bytes drifted")
	}
	record := ControlSealPreTraceLaunchContextV1{
		ImageRole:                  binary.LittleEndian.Uint32(wire[16:20]),
		Sequence:                   binary.LittleEndian.Uint64(wire[24:32]),
		AttemptBindingSHA256:       controlSealDigestAtV3(wire, 32),
		ExecutionGenerationID:      controlSealDigestAtV3(wire, 64),
		RoleELFSHA256:              controlSealDigestAtV3(wire, 96),
		ControllerIdentitySHA256:   controlSealDigestAtV3(wire, 128),
		CaptureContractSHA256:      controlSealDigestAtV3(wire, 160),
		ReceiptSinkPolicySHA256:    controlSealDigestAtV3(wire, 192),
		CaptureReadyCallsiteSHA256: controlSealDigestAtV3(wire, 224),
	}
	if err := record.validate(); err != nil {
		return ControlSealPreTraceLaunchContextV1{}, err
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		return ControlSealPreTraceLaunchContextV1{},
			failure("CSE3001", "pre-trace launch context is not canonical")
	}
	return record, nil
}

// ValidateControlSealPreTraceLaunchContextV1 requires exact C9 authority
// equality after parsing the fixed packet.
func ValidateControlSealPreTraceLaunchContextV1(
	got, want ControlSealPreTraceLaunchContextV1,
) error {
	if err := got.validate(); err != nil {
		return err
	}
	if err := want.validate(); err != nil || got != want {
		return failure("CSE3001", "pre-trace launch context authority drifted")
	}
	return nil
}

func (record ControlSealPreTraceLaunchContextV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3(
		"tetra.control-seal.pre-trace-launch-context.v1\x00", wire,
	), nil
}

func ControlSealPreTraceLaunchContextPairDigestV1(
	candidate, worker ControlSealPreTraceLaunchContextV1,
) ([32]byte, error) {
	if candidate.ImageRole != TraceRoleCandidate ||
		worker.ImageRole != TraceRoleWorker {
		return [32]byte{}, failure("CSE3001", "pre-trace launch context pair order drifted")
	}
	candidateWire, err := candidate.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	workerWire, err := worker.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3(
		"tetra.control-seal.pre-trace-launch-context-pair.v1\x00",
		candidateWire,
		workerWire,
	), nil
}

// ControlSealFinalELFSetSHA256V2 binds the three role-labelled executable
// digests in candidate, worker, controller order. Repeated bytes stay present.
func ControlSealFinalELFSetSHA256V2(
	candidate, worker, controller [32]byte,
) ([32]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3001", candidate, worker, controller,
	); err != nil {
		return [32]byte{}, err
	}
	var roleCount [4]byte
	binary.LittleEndian.PutUint32(roleCount[:], 3)
	parts := [][]byte{roleCount[:]}
	for _, row := range []struct {
		role uint32
		sha  [32]byte
	}{
		{TraceRoleCandidate, candidate},
		{TraceRoleWorker, worker},
		{7, controller},
	} {
		var role [4]byte
		binary.LittleEndian.PutUint32(role[:], row.role)
		parts = append(parts, role[:], row.sha[:])
	}
	return controlSealDigestV3(
		"tetra.control-seal.final-elf-set.v2\x00", parts...,
	), nil
}

const (
	ControlSealRecipientCandidateV1 = uint32(1)
	ControlSealRecipientWorkerV1    = uint32(2)
)

const (
	ControlSealRoleReceiptSinkV1 = uint32(iota + 1)
	ControlSealRoleTargetProcDirectoryV1
	ControlSealRoleCandidateTransferV1
	ControlSealRoleReceiptReaderV1
	ControlSealRoleCandidateELFV1
	ControlSealRoleContractEvidenceV1
	ControlSealRoleSnapshotContainerV1
	ControlSealRoleSnapshotReceiptV1
	ControlSealRoleWorkerTransferV1
)

const (
	ControlSealAccessPrivateWriterV1 = uint32(iota + 1)
	ControlSealAccessPathOnlyV1
	ControlSealAccessDistinctReaderV1
	ControlSealAccessImmutableReaderV1
	ControlSealAccessExclusiveWriterV1
	ControlSealAccessSeqpacketSenderV1
	ControlSealAccessSeqpacketReceiverV1
)

func controlSealDigestV3(domain string, parts ...[]byte) [32]byte {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(domain))
	for _, part := range parts {
		_, _ = hasher.Write(part)
	}
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}

func requireControlSealDigestsV3(code string, values ...[32]byte) error {
	for _, value := range values {
		if digestIsZero(value) {
			return failure(code, "required digest is zero")
		}
	}
	return nil
}

func putControlSealDigestV3(wire []byte, offset int, value [32]byte) {
	copy(wire[offset:offset+32], value[:])
}

func controlSealDigestAtV3(wire []byte, offset int) (value [32]byte) {
	copy(value[:], wire[offset:offset+32])
	return value
}

func validControlSealExtentV3(base, extent uint64) bool {
	return base != 0 && base%4096 == 0 && extent != 0 && base <= math.MaxUint64-extent
}

func disjointControlSealExtentsV3(extents [][2]uint64) bool {
	for left := range extents {
		for right := left + 1; right < len(extents); right++ {
			leftEnd := extents[left][0] + extents[left][1]
			rightEnd := extents[right][0] + extents[right][1]
			if extents[left][0] < rightEnd && extents[right][0] < leftEnd {
				return false
			}
		}
	}
	return true
}

// CaptureReadyV1 is the independent controller view of the candidate's exact
// zero-rights terminal admission record.
type CaptureReadyV1 struct {
	AttemptBindingSHA256        [32]byte
	ExecutionGenerationID       [32]byte
	CandidateIdentitySHA256     [32]byte
	ControllerIdentitySHA256    [32]byte
	CandidateTraceReceiptSHA256 [32]byte
	CaptureContractSHA256       [32]byte
	ControlPageSHA256           [32]byte
	EvidencePageSHA256          [32]byte
	PlanExtentSHA256            [32]byte
	TerminalStateSHA256         [32]byte
	ReceiptSinkPolicySHA256     [32]byte
	MemoryRootGeneration        uint64
	LifecycleGeneration         uint64
	TerminalEvidenceSequence    uint64
	TerminalDeadlineMonotonicNS uint64
	ControlPageBase             uint64
	EvidencePageBase            uint64
	PlanExtentBase              uint64
	CaptureReadyCallsiteSHA256  [32]byte
}

func (record CaptureReadyV1) validate() error {
	if err := requireControlSealDigestsV3(
		"CSE3001", record.AttemptBindingSHA256, record.ExecutionGenerationID,
		record.CandidateIdentitySHA256, record.ControllerIdentitySHA256,
		record.CandidateTraceReceiptSHA256, record.CaptureContractSHA256,
		record.ControlPageSHA256, record.EvidencePageSHA256,
		record.PlanExtentSHA256, record.TerminalStateSHA256,
		record.ReceiptSinkPolicySHA256, record.CaptureReadyCallsiteSHA256,
	); err != nil {
		return err
	}
	if record.MemoryRootGeneration != 1 || record.LifecycleGeneration != 1 ||
		record.TerminalEvidenceSequence == 0 || record.TerminalEvidenceSequence&1 != 0 ||
		record.TerminalDeadlineMonotonicNS == 0 {
		return failure("CSE3001", "terminal generation, sequence, or deadline is invalid")
	}
	extents := [][2]uint64{
		{record.ControlPageBase, 4096},
		{record.EvidencePageBase, 4096},
		{record.PlanExtentBase, ControlSealPlanExtentBytesV1},
	}
	for _, extent := range extents {
		if !validControlSealExtentV3(extent[0], extent[1]) {
			return failure("CSE3001", "terminal extent is invalid")
		}
	}
	if !disjointControlSealExtentsV3(extents) {
		return failure("CSE3001", "terminal extents overlap")
	}
	return nil
}

func (record CaptureReadyV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealCaptureReadyBytesV1)
	copy(wire[:8], "T4CSRDY1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealCaptureReadyBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], 0x1f)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	binary.LittleEndian.PutUint64(wire[24:32], 1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{32, record.AttemptBindingSHA256}, {64, record.ExecutionGenerationID},
		{96, record.CandidateIdentitySHA256}, {128, record.ControllerIdentitySHA256},
		{160, record.CandidateTraceReceiptSHA256}, {192, record.CaptureContractSHA256},
		{224, record.ControlPageSHA256}, {256, record.EvidencePageSHA256},
		{288, record.PlanExtentSHA256}, {320, record.TerminalStateSHA256},
		{352, record.ReceiptSinkPolicySHA256}, {464, record.CaptureReadyCallsiteSHA256},
	} {
		putControlSealDigestV3(wire, item.offset, item.value)
	}
	for _, item := range []struct {
		offset int
		value  uint64
	}{
		{384, record.MemoryRootGeneration}, {392, record.LifecycleGeneration},
		{400, record.TerminalEvidenceSequence}, {408, record.TerminalDeadlineMonotonicNS},
		{416, record.ControlPageBase}, {424, record.EvidencePageBase},
		{432, record.PlanExtentBase}, {440, 4096}, {448, 4096},
		{456, ControlSealPlanExtentBytesV1},
	} {
		binary.LittleEndian.PutUint64(wire[item.offset:item.offset+8], item.value)
	}
	return wire, nil
}

func ParseCaptureReadyV1(wire []byte) (CaptureReadyV1, error) {
	if len(wire) != ControlSealCaptureReadyBytesV1 || string(wire[:8]) != "T4CSRDY1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealCaptureReadyBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x1f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 ||
		binary.LittleEndian.Uint64(wire[440:448]) != 4096 ||
		binary.LittleEndian.Uint64(wire[448:456]) != 4096 ||
		binary.LittleEndian.Uint64(wire[456:464]) != ControlSealPlanExtentBytesV1 ||
		!allZero(wire[496:512]) {
		return CaptureReadyV1{}, failure("CSE3001", "CaptureReadyV1 fixed bytes mismatch")
	}
	record := CaptureReadyV1{
		AttemptBindingSHA256:        controlSealDigestAtV3(wire, 32),
		ExecutionGenerationID:       controlSealDigestAtV3(wire, 64),
		CandidateIdentitySHA256:     controlSealDigestAtV3(wire, 96),
		ControllerIdentitySHA256:    controlSealDigestAtV3(wire, 128),
		CandidateTraceReceiptSHA256: controlSealDigestAtV3(wire, 160),
		CaptureContractSHA256:       controlSealDigestAtV3(wire, 192),
		ControlPageSHA256:           controlSealDigestAtV3(wire, 224),
		EvidencePageSHA256:          controlSealDigestAtV3(wire, 256),
		PlanExtentSHA256:            controlSealDigestAtV3(wire, 288),
		TerminalStateSHA256:         controlSealDigestAtV3(wire, 320),
		ReceiptSinkPolicySHA256:     controlSealDigestAtV3(wire, 352),
		MemoryRootGeneration:        binary.LittleEndian.Uint64(wire[384:392]),
		LifecycleGeneration:         binary.LittleEndian.Uint64(wire[392:400]),
		TerminalEvidenceSequence:    binary.LittleEndian.Uint64(wire[400:408]),
		TerminalDeadlineMonotonicNS: binary.LittleEndian.Uint64(wire[408:416]),
		ControlPageBase:             binary.LittleEndian.Uint64(wire[416:424]),
		EvidencePageBase:            binary.LittleEndian.Uint64(wire[424:432]),
		PlanExtentBase:              binary.LittleEndian.Uint64(wire[432:440]),
		CaptureReadyCallsiteSHA256:  controlSealDigestAtV3(wire, 464),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CaptureReadyV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CaptureReadyV1{}, failure("CSE3001", "CaptureReadyV1 is not canonical")
	}
	return record, nil
}

func (record CaptureReadyV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.capture-ready.v1\x00", wire), nil
}

type CaptureReadyAcceptedV1 struct {
	AttemptBindingSHA256             [32]byte
	CaptureReadySHA256               [32]byte
	ControllerReauthenticationSHA256 [32]byte
}

func (record CaptureReadyAcceptedV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3001", record.AttemptBindingSHA256,
		record.CaptureReadySHA256, record.ControllerReauthenticationSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealReadyAcceptedBytesV1)
	copy(wire[:8], "T4CSRAC1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealReadyAcceptedBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], 1)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	binary.LittleEndian.PutUint64(wire[24:32], 1)
	putControlSealDigestV3(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 64, record.CaptureReadySHA256)
	putControlSealDigestV3(wire, 96, record.ControllerReauthenticationSHA256)
	return wire, nil
}

func ParseCaptureReadyAcceptedV1(wire []byte) (CaptureReadyAcceptedV1, error) {
	if len(wire) != ControlSealReadyAcceptedBytesV1 || string(wire[:8]) != "T4CSRAC1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealReadyAcceptedBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 1 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 {
		return CaptureReadyAcceptedV1{}, failure(
			"CSE3001",
			"CaptureReadyAcceptedV1 fixed bytes mismatch",
		)
	}
	record := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             controlSealDigestAtV3(wire, 32),
		CaptureReadySHA256:               controlSealDigestAtV3(wire, 64),
		ControllerReauthenticationSHA256: controlSealDigestAtV3(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CaptureReadyAcceptedV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CaptureReadyAcceptedV1{}, failure(
			"CSE3001",
			"CaptureReadyAcceptedV1 is not canonical",
		)
	}
	return record, nil
}

func (record CaptureReadyAcceptedV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.capture-ready-accepted.v1\x00", wire), nil
}

type ControlSealBootstrapDescriptorRowV1 struct {
	Ordinal              uint32
	Recipient            uint32
	TargetFD             uint32
	Role                 uint32
	Access               uint32
	RawFGetFL            uint32
	RawFGetFD            uint32
	InitialSeals         uint32
	TerminalSeals        uint32
	StMode               uint32
	StUID                uint32
	StNlink              uint32
	StDev                uint64
	StIno                uint64
	InitialSize          uint64
	TerminalSizeMin      uint64
	TerminalSizeMax      uint64
	ObjectIdentitySHA256 [32]byte
	PolicyFlags          uint32
	StGID                uint32
}

func (row ControlSealBootstrapDescriptorRowV1) marshalUnchecked() []byte {
	wire := make([]byte, ControlSealDescriptorRowBytesV1)
	values32 := []uint32{
		row.Ordinal, row.Recipient, row.TargetFD, row.Role, row.Access,
		row.RawFGetFL, row.RawFGetFD, row.InitialSeals, row.TerminalSeals,
		row.StMode, row.StUID, row.StNlink,
	}
	for index, value := range values32 {
		binary.LittleEndian.PutUint32(wire[index*4:index*4+4], value)
	}
	binary.LittleEndian.PutUint64(wire[48:56], row.StDev)
	binary.LittleEndian.PutUint64(wire[56:64], row.StIno)
	binary.LittleEndian.PutUint64(wire[64:72], row.InitialSize)
	binary.LittleEndian.PutUint64(wire[72:80], row.TerminalSizeMin)
	binary.LittleEndian.PutUint64(wire[80:88], row.TerminalSizeMax)
	putControlSealDigestV3(wire, 88, row.ObjectIdentitySHA256)
	binary.LittleEndian.PutUint32(wire[120:124], row.PolicyFlags)
	binary.LittleEndian.PutUint32(wire[124:128], row.StGID)
	return wire
}

func parseControlSealDescriptorRowV3(wire []byte) ControlSealBootstrapDescriptorRowV1 {
	return ControlSealBootstrapDescriptorRowV1{
		Ordinal: binary.LittleEndian.Uint32(
			wire[0:4],
		), Recipient: binary.LittleEndian.Uint32(wire[4:8]),
		TargetFD: binary.LittleEndian.Uint32(
			wire[8:12],
		), Role: binary.LittleEndian.Uint32(wire[12:16]),
		Access: binary.LittleEndian.Uint32(
			wire[16:20],
		), RawFGetFL: binary.LittleEndian.Uint32(wire[20:24]),
		RawFGetFD: binary.LittleEndian.Uint32(
			wire[24:28],
		), InitialSeals: binary.LittleEndian.Uint32(wire[28:32]),
		TerminalSeals: binary.LittleEndian.Uint32(
			wire[32:36],
		), StMode: binary.LittleEndian.Uint32(wire[36:40]),
		StUID: binary.LittleEndian.Uint32(
			wire[40:44],
		), StNlink: binary.LittleEndian.Uint32(wire[44:48]),
		StDev: binary.LittleEndian.Uint64(
			wire[48:56],
		), StIno: binary.LittleEndian.Uint64(wire[56:64]),
		InitialSize: binary.LittleEndian.Uint64(
			wire[64:72],
		), TerminalSizeMin: binary.LittleEndian.Uint64(wire[72:80]),
		TerminalSizeMax: binary.LittleEndian.Uint64(
			wire[80:88],
		), ObjectIdentitySHA256: controlSealDigestAtV3(wire, 88),
		PolicyFlags: binary.LittleEndian.Uint32(
			wire[120:124],
		), StGID: binary.LittleEndian.Uint32(wire[124:128]),
	}
}

func CanonicalControlSealDescriptorRowsV1() [ControlSealDescriptorRowCountV1]ControlSealBootstrapDescriptorRowV1 {
	na32, na64 := ControlSealNotApplicableU32, ControlSealNotApplicableU64
	return [ControlSealDescriptorRowCountV1]ControlSealBootstrapDescriptorRowV1{
		{
			Ordinal:         0,
			Recipient:       1,
			TargetFD:        198,
			Role:            1,
			Access:          1,
			InitialSeals:    0,
			TerminalSeals:   15,
			InitialSize:     0,
			TerminalSizeMin: 160,
			TerminalSizeMax: 160,
			PolicyFlags:     285,
		},
		{
			Ordinal:         1,
			Recipient:       1,
			TargetFD:        197,
			Role:            2,
			Access:          2,
			InitialSeals:    na32,
			TerminalSeals:   na32,
			InitialSize:     na64,
			TerminalSizeMin: na64,
			TerminalSizeMax: na64,
			PolicyFlags:     16,
		},
		{
			Ordinal:         2,
			Recipient:       1,
			TargetFD:        196,
			Role:            3,
			Access:          6,
			InitialSeals:    na32,
			TerminalSeals:   na32,
			InitialSize:     na64,
			TerminalSizeMin: na64,
			TerminalSizeMax: na64,
			PolicyFlags:     240,
		},
		{
			Ordinal:         3,
			Recipient:       2,
			TargetFD:        192,
			Role:            4,
			Access:          3,
			InitialSeals:    0,
			TerminalSeals:   15,
			InitialSize:     0,
			TerminalSizeMin: 160,
			TerminalSizeMax: 160,
			PolicyFlags:     31,
		},
		{
			Ordinal:         4,
			Recipient:       2,
			TargetFD:        193,
			Role:            5,
			Access:          4,
			InitialSeals:    na32,
			TerminalSeals:   na32,
			InitialSize:     1,
			TerminalSizeMin: 1,
			TerminalSizeMax: 1,
			PolicyFlags:     20,
		},
		{
			Ordinal:         5,
			Recipient:       2,
			TargetFD:        194,
			Role:            6,
			Access:          4,
			InitialSeals:    na32,
			TerminalSeals:   na32,
			InitialSize:     1,
			TerminalSizeMin: 1,
			TerminalSizeMax: 1,
			PolicyFlags:     20,
		},
		{
			Ordinal:         6,
			Recipient:       2,
			TargetFD:        197,
			Role:            7,
			Access:          5,
			InitialSeals:    0,
			TerminalSeals:   15,
			InitialSize:     0,
			TerminalSizeMin: ControlSealSnapshotContainerBytesV1,
			TerminalSizeMax: ControlSealSnapshotContainerBytesV1,
			PolicyFlags:     284,
		},
		{
			Ordinal:         7,
			Recipient:       2,
			TargetFD:        198,
			Role:            8,
			Access:          5,
			InitialSeals:    0,
			TerminalSeals:   15,
			InitialSize:     0,
			TerminalSizeMin: 1,
			TerminalSizeMax: 65_536,
			PolicyFlags:     284,
		},
		{
			Ordinal:         8,
			Recipient:       2,
			TargetFD:        199,
			Role:            9,
			Access:          7,
			InitialSeals:    na32,
			TerminalSeals:   na32,
			InitialSize:     na64,
			TerminalSizeMin: na64,
			TerminalSizeMax: na64,
			PolicyFlags:     240,
		},
	}
}

func validateControlSealDescriptorRowsV3(
	rows [ControlSealDescriptorRowCountV1]ControlSealBootstrapDescriptorRowV1,
) error {
	want := CanonicalControlSealDescriptorRowsV1()
	targets := map[uint32]map[uint32]struct{}{}
	for index, row := range rows {
		static := want[index]
		if row.Ordinal != static.Ordinal || row.Recipient != static.Recipient ||
			row.TargetFD != static.TargetFD || row.Role != static.Role ||
			row.Access != static.Access || row.InitialSeals != static.InitialSeals ||
			row.TerminalSeals != static.TerminalSeals || row.PolicyFlags != static.PolicyFlags {
			return failure("CSE3002", "capability row %d static matrix mismatch", index)
		}
		if row.RawFGetFD&1 == 0 || digestIsZero(row.ObjectIdentitySHA256) ||
			row.TerminalSizeMin > row.TerminalSizeMax {
			return failure("CSE3002", "capability row %d identity mismatch", index)
		}
		if index == 4 || index == 5 {
			if row.InitialSize == 0 || row.TerminalSizeMin != row.InitialSize ||
				row.TerminalSizeMax != row.InitialSize {
				return failure("CSE3002", "immutable row %d size drift", index)
			}
		} else if row.InitialSize != static.InitialSize ||
			row.TerminalSizeMin != static.TerminalSizeMin ||
			row.TerminalSizeMax != static.TerminalSizeMax {
			return failure("CSE3002", "capability row %d size drift", index)
		}
		if targets[row.Recipient] == nil {
			targets[row.Recipient] = map[uint32]struct{}{}
		}
		if _, exists := targets[row.Recipient][row.TargetFD]; exists {
			return failure("CSE3002", "same-recipient target descriptor collision")
		}
		targets[row.Recipient][row.TargetFD] = struct{}{}
	}
	return nil
}

type ControlSealBootstrapCapabilityEnvelopeV1 struct {
	AttemptBindingSHA256        [32]byte
	ExecutionGenerationID       [32]byte
	CandidateTraceReceiptSHA256 [32]byte
	WorkerTraceReceiptSHA256    [32]byte
	TraceReceiptPairSHA256      [32]byte
	CandidateIdentitySHA256     [32]byte
	WorkerIdentitySHA256        [32]byte
	ControllerIdentitySHA256    [32]byte
	CaptureContractSHA256       [32]byte
	DescriptorTableSHA256       [32]byte
	SourceTreeSHA256            [32]byte
	HeadCommitSHA256            [32]byte
	TerminalDeadlineMonotonicNS uint64
	ControllerPID               uint32
	ControllerTID               uint32
	CaptureReadySHA256          [32]byte
	Rows                        [ControlSealDescriptorRowCountV1]ControlSealBootstrapDescriptorRowV1
}

func (record ControlSealBootstrapCapabilityEnvelopeV1) DescriptorTableDigestV1() [32]byte {
	preimage := make([]byte, 0, 68+ControlSealDescriptorRowCountV1*ControlSealDescriptorRowBytesV1)
	preimage = append(preimage, record.AttemptBindingSHA256[:]...)
	preimage = append(preimage, record.ExecutionGenerationID[:]...)
	var count [4]byte
	binary.LittleEndian.PutUint32(count[:], ControlSealDescriptorRowCountV1)
	preimage = append(preimage, count[:]...)
	for _, row := range record.Rows {
		preimage = append(preimage, row.marshalUnchecked()...)
	}
	return controlSealDigestV3("tetra.control-seal.bootstrap-descriptor-table.v1\x00", preimage)
}

func (record ControlSealBootstrapCapabilityEnvelopeV1) validate() error {
	if err := requireControlSealDigestsV3(
		"CSE3002", record.AttemptBindingSHA256, record.ExecutionGenerationID,
		record.CandidateTraceReceiptSHA256, record.WorkerTraceReceiptSHA256,
		record.TraceReceiptPairSHA256, record.CandidateIdentitySHA256,
		record.WorkerIdentitySHA256, record.ControllerIdentitySHA256,
		record.CaptureContractSHA256, record.DescriptorTableSHA256,
		record.SourceTreeSHA256, record.HeadCommitSHA256, record.CaptureReadySHA256,
	); err != nil {
		return err
	}
	if record.TerminalDeadlineMonotonicNS == 0 || record.ControllerPID == 0 ||
		record.ControllerTID == 0 {
		return failure("CSE3002", "bootstrap identity or deadline is zero")
	}
	if err := validateControlSealDescriptorRowsV3(record.Rows); err != nil {
		return err
	}
	if record.DescriptorTableSHA256 != record.DescriptorTableDigestV1() {
		return failure("CSE3002", "descriptor table digest mismatch")
	}
	return nil
}

func (record ControlSealBootstrapCapabilityEnvelopeV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealBootstrapEnvelopeBytesV1)
	copy(wire[:8], "T4CSBSP1")
	for offset, value := range map[int]uint32{
		8: 1, 12: 2048, 16: 512, 20: 128, 24: 9, 28: 0x1f,
		32: 3, 36: 6, 40: 0, 44: 3,
	} {
		binary.LittleEndian.PutUint32(wire[offset:offset+4], value)
	}
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{48, record.AttemptBindingSHA256}, {80, record.ExecutionGenerationID},
		{112, record.CandidateTraceReceiptSHA256}, {144, record.WorkerTraceReceiptSHA256},
		{176, record.TraceReceiptPairSHA256}, {208, record.CandidateIdentitySHA256},
		{240, record.WorkerIdentitySHA256}, {272, record.ControllerIdentitySHA256},
		{304, record.CaptureContractSHA256}, {336, record.DescriptorTableSHA256},
		{368, record.SourceTreeSHA256}, {400, record.HeadCommitSHA256},
		{472, record.CaptureReadySHA256},
	} {
		putControlSealDigestV3(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[432:440], record.TerminalDeadlineMonotonicNS)
	binary.LittleEndian.PutUint32(wire[440:444], record.ControllerPID)
	binary.LittleEndian.PutUint32(wire[444:448], record.ControllerTID)
	binary.LittleEndian.PutUint32(wire[448:452], 0)
	binary.LittleEndian.PutUint32(wire[452:456], 1)
	binary.LittleEndian.PutUint32(wire[456:460], 199)
	binary.LittleEndian.PutUint32(wire[460:464], 3)
	binary.LittleEndian.PutUint32(wire[464:468], 3)
	binary.LittleEndian.PutUint32(wire[468:472], 7)
	for index, row := range record.Rows {
		copy(wire[512+index*128:512+(index+1)*128], row.marshalUnchecked())
	}
	return wire, nil
}

func ParseControlSealBootstrapCapabilityEnvelopeV1(
	wire []byte,
) (ControlSealBootstrapCapabilityEnvelopeV1, error) {
	if len(wire) != ControlSealBootstrapEnvelopeBytesV1 || string(wire[:8]) != "T4CSBSP1" ||
		binary.LittleEndian.Uint32(
			wire[8:12],
		) != 1 || binary.LittleEndian.Uint32(wire[12:16]) != 2048 ||
		binary.LittleEndian.Uint32(
			wire[16:20],
		) != 512 || binary.LittleEndian.Uint32(wire[20:24]) != 128 ||
		binary.LittleEndian.Uint32(
			wire[24:28],
		) != 9 || binary.LittleEndian.Uint32(wire[28:32]) != 0x1f ||
		binary.LittleEndian.Uint32(
			wire[32:36],
		) != 3 || binary.LittleEndian.Uint32(wire[36:40]) != 6 ||
		binary.LittleEndian.Uint32(
			wire[40:44],
		) != 0 || binary.LittleEndian.Uint32(wire[44:48]) != 3 ||
		binary.LittleEndian.Uint32(
			wire[448:452],
		) != 0 || binary.LittleEndian.Uint32(wire[452:456]) != 1 ||
		binary.LittleEndian.Uint32(
			wire[456:460],
		) != 199 || binary.LittleEndian.Uint32(wire[460:464]) != 3 ||
		binary.LittleEndian.Uint32(
			wire[464:468],
		) != 3 || binary.LittleEndian.Uint32(wire[468:472]) != 7 ||
		!allZero(wire[504:512]) || !allZero(wire[1664:2048]) {
		return ControlSealBootstrapCapabilityEnvelopeV1{},
			failure("CSE3002", "bootstrap envelope fixed bytes mismatch")
	}
	record := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256: controlSealDigestAtV3(
			wire,
			48,
		), ExecutionGenerationID: controlSealDigestAtV3(wire, 80),
		CandidateTraceReceiptSHA256: controlSealDigestAtV3(
			wire,
			112,
		), WorkerTraceReceiptSHA256: controlSealDigestAtV3(wire, 144),
		TraceReceiptPairSHA256: controlSealDigestAtV3(
			wire,
			176,
		), CandidateIdentitySHA256: controlSealDigestAtV3(wire, 208),
		WorkerIdentitySHA256: controlSealDigestAtV3(
			wire,
			240,
		), ControllerIdentitySHA256: controlSealDigestAtV3(wire, 272),
		CaptureContractSHA256: controlSealDigestAtV3(
			wire,
			304,
		), DescriptorTableSHA256: controlSealDigestAtV3(wire, 336),
		SourceTreeSHA256: controlSealDigestAtV3(
			wire,
			368,
		), HeadCommitSHA256: controlSealDigestAtV3(wire, 400),
		TerminalDeadlineMonotonicNS: binary.LittleEndian.Uint64(wire[432:440]),
		ControllerPID: binary.LittleEndian.Uint32(
			wire[440:444],
		), ControllerTID: binary.LittleEndian.Uint32(wire[444:448]),
		CaptureReadySHA256: controlSealDigestAtV3(wire, 472),
	}
	for index := range record.Rows {
		record.Rows[index] = parseControlSealDescriptorRowV3(
			wire[512+index*128 : 512+(index+1)*128],
		)
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return ControlSealBootstrapCapabilityEnvelopeV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return ControlSealBootstrapCapabilityEnvelopeV1{},
			failure("CSE3002", "bootstrap envelope is not canonical")
	}
	return record, nil
}

func (record ControlSealBootstrapCapabilityEnvelopeV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.bootstrap-envelope.v1\x00", wire), nil
}

type ControlSealBootstrapPrepareAckV1 struct {
	EndpointRole         uint32
	AttemptBindingSHA256 [32]byte
	EnvelopeSHA256       [32]byte
	AdoptedSubsetSHA256  [32]byte
}

func (record ControlSealBootstrapPrepareAckV1) MarshalBinary() ([]byte, error) {
	if record.EndpointRole != 1 && record.EndpointRole != 2 {
		return nil, failure("CSE3002", "prepare ACK endpoint role mismatch")
	}
	if err := requireControlSealDigestsV3(
		"CSE3002", record.AttemptBindingSHA256,
		record.EnvelopeSHA256, record.AdoptedSubsetSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealPrepareAckBytesV1)
	copy(wire[:8], "T4CSACK1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealPrepareAckBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], record.EndpointRole)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	if record.EndpointRole == 1 {
		binary.LittleEndian.PutUint32(wire[24:28], 3)
		binary.LittleEndian.PutUint32(wire[28:32], 0)
	} else {
		binary.LittleEndian.PutUint32(wire[24:28], 6)
		binary.LittleEndian.PutUint32(wire[28:32], 3)
	}
	putControlSealDigestV3(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 64, record.EnvelopeSHA256)
	putControlSealDigestV3(wire, 96, record.AdoptedSubsetSHA256)
	return wire, nil
}

func ParseControlSealBootstrapPrepareAckV1(
	wire []byte,
) (ControlSealBootstrapPrepareAckV1, error) {
	if len(wire) != ControlSealPrepareAckBytesV1 || string(wire[:8]) != "T4CSACK1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealPrepareAckBytesV1 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 {
		return ControlSealBootstrapPrepareAckV1{},
			failure("CSE3002", "bootstrap PREPARE ACK fixed bytes mismatch")
	}
	record := ControlSealBootstrapPrepareAckV1{
		EndpointRole:         binary.LittleEndian.Uint32(wire[16:20]),
		AttemptBindingSHA256: controlSealDigestAtV3(wire, 32),
		EnvelopeSHA256:       controlSealDigestAtV3(wire, 64),
		AdoptedSubsetSHA256:  controlSealDigestAtV3(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return ControlSealBootstrapPrepareAckV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return ControlSealBootstrapPrepareAckV1{},
			failure("CSE3002", "bootstrap PREPARE ACK is not canonical")
	}
	return record, nil
}

func (record ControlSealBootstrapPrepareAckV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.bootstrap-prepare-ack.v1\x00", wire), nil
}

type ControlSealBootstrapCommitV1 struct {
	AttemptBindingSHA256 [32]byte
	EnvelopeSHA256       [32]byte
	PrepareAckPairSHA256 [32]byte
}

func (record ControlSealBootstrapCommitV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3002", record.AttemptBindingSHA256,
		record.EnvelopeSHA256, record.PrepareAckPairSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealCommitBytesV1)
	copy(wire[:8], "T4CSCMT1")
	for offset, value := range map[int]uint32{8: 1, 12: 128, 16: 1, 20: 3, 24: 3, 28: 6} {
		binary.LittleEndian.PutUint32(wire[offset:offset+4], value)
	}
	putControlSealDigestV3(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 64, record.EnvelopeSHA256)
	putControlSealDigestV3(wire, 96, record.PrepareAckPairSHA256)
	return wire, nil
}

func ParseControlSealBootstrapCommitV1(wire []byte) (ControlSealBootstrapCommitV1, error) {
	if len(wire) != ControlSealCommitBytesV1 || string(wire[:8]) != "T4CSCMT1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealCommitBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 1 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 3 ||
		binary.LittleEndian.Uint32(wire[24:28]) != 3 ||
		binary.LittleEndian.Uint32(wire[28:32]) != 6 {
		return ControlSealBootstrapCommitV1{}, failure(
			"CSE3002",
			"bootstrap COMMIT fixed bytes mismatch",
		)
	}
	record := ControlSealBootstrapCommitV1{
		AttemptBindingSHA256: controlSealDigestAtV3(wire, 32),
		EnvelopeSHA256:       controlSealDigestAtV3(wire, 64),
		PrepareAckPairSHA256: controlSealDigestAtV3(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return ControlSealBootstrapCommitV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return ControlSealBootstrapCommitV1{}, failure(
			"CSE3002",
			"bootstrap COMMIT is not canonical",
		)
	}
	return record, nil
}

func (record ControlSealBootstrapCommitV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.bootstrap-commit.v1\x00", wire), nil
}

type CandidateControlCloseProofV1 struct {
	AttemptBindingSHA256    [32]byte
	FD3ChannelBindingSHA256 [32]byte
	BootstrapCommitSHA256   [32]byte
}

func (record CandidateControlCloseProofV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3003", record.AttemptBindingSHA256,
		record.FD3ChannelBindingSHA256, record.BootstrapCommitSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealCandidateControlCloseBytesV1)
	copy(wire[:8], "T4CSCCL1")
	for offset, value := range map[int]uint32{8: 1, 12: 128, 16: 3, 20: 9} {
		binary.LittleEndian.PutUint32(wire[offset:offset+4], value)
	}
	binary.LittleEndian.PutUint64(wire[24:32], 1)
	putControlSealDigestV3(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 64, record.FD3ChannelBindingSHA256)
	putControlSealDigestV3(wire, 96, record.BootstrapCommitSHA256)
	return wire, nil
}

func ParseCandidateControlCloseProofV1(wire []byte) (CandidateControlCloseProofV1, error) {
	if len(wire) != ControlSealCandidateControlCloseBytesV1 || string(wire[:8]) != "T4CSCCL1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealCandidateControlCloseBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 3 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 9 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 {
		return CandidateControlCloseProofV1{}, failure(
			"CSE3003",
			"candidate control-close proof fixed bytes mismatch",
		)
	}
	record := CandidateControlCloseProofV1{
		AttemptBindingSHA256:    controlSealDigestAtV3(wire, 32),
		FD3ChannelBindingSHA256: controlSealDigestAtV3(wire, 64),
		BootstrapCommitSHA256:   controlSealDigestAtV3(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CandidateControlCloseProofV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CandidateControlCloseProofV1{}, failure(
			"CSE3003",
			"candidate control-close proof is not canonical",
		)
	}
	return record, nil
}

func (record CandidateControlCloseProofV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.candidate-control-close.v1\x00", wire), nil
}

type CaptureFdTransferV1 struct {
	AttemptBindingSHA256             [32]byte
	ExecutionGenerationID            [32]byte
	ProcBindingSHA256                [32]byte
	CandidateImageSHA256             [32]byte
	WorkerImageSHA256                [32]byte
	CandidateTGID                    uint32
	WorkerTGID                       uint32
	CandidateStarttime               uint64
	OrderedFDIdentitySHA256          [7][32]byte
	TransferSHA256                   [32]byte
	ChannelPairSHA256                [32]byte
	CandidateControlCloseProofSHA256 [32]byte
}

func (record CaptureFdTransferV1) marshalWithTransferDigest(digest [32]byte) []byte {
	wire := make([]byte, ControlSealProcTransferBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], ControlSealProcTransferBytesV1)
	binary.LittleEndian.PutUint32(wire[8:12], 7)
	binary.LittleEndian.PutUint32(wire[12:16], 7)
	putControlSealDigestV3(wire, 16, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 48, record.ExecutionGenerationID)
	putControlSealDigestV3(wire, 80, record.ProcBindingSHA256)
	putControlSealDigestV3(wire, 112, record.CandidateImageSHA256)
	putControlSealDigestV3(wire, 144, record.WorkerImageSHA256)
	binary.LittleEndian.PutUint32(wire[176:180], record.CandidateTGID)
	binary.LittleEndian.PutUint32(wire[180:184], record.WorkerTGID)
	binary.LittleEndian.PutUint64(wire[184:192], record.CandidateStarttime)
	for index, value := range record.OrderedFDIdentitySHA256 {
		putControlSealDigestV3(wire, 192+index*32, value)
	}
	putControlSealDigestV3(wire, 416, digest)
	putControlSealDigestV3(wire, 448, record.ChannelPairSHA256)
	putControlSealDigestV3(wire, 480, record.CandidateControlCloseProofSHA256)
	return wire
}

func (record CaptureFdTransferV1) ComputedTransferSHA256V1() [32]byte {
	return controlSealDigestV3(
		"tetra.control-seal.proc-fd-transfer.v1\x00",
		record.marshalWithTransferDigest([32]byte{}),
	)
}

func (record CaptureFdTransferV1) validate() error {
	digests := [][32]byte{
		record.AttemptBindingSHA256, record.ExecutionGenerationID,
		record.ProcBindingSHA256, record.CandidateImageSHA256,
		record.WorkerImageSHA256, record.TransferSHA256,
		record.ChannelPairSHA256, record.CandidateControlCloseProofSHA256,
	}
	for _, digest := range record.OrderedFDIdentitySHA256 {
		digests = append(digests, digest)
	}
	if err := requireControlSealDigestsV3("CSE3003", digests...); err != nil {
		return err
	}
	if record.CandidateTGID == 0 || record.WorkerTGID == 0 ||
		record.CandidateTGID == record.WorkerTGID || record.CandidateStarttime == 0 ||
		record.TransferSHA256 != record.ComputedTransferSHA256V1() {
		return failure("CSE3003", "proc transfer identity or self digest mismatch")
	}
	seen := map[[32]byte]struct{}{}
	for _, digest := range record.OrderedFDIdentitySHA256 {
		if _, duplicate := seen[digest]; duplicate {
			return failure("CSE3003", "delegated descriptor identity is duplicated")
		}
		seen[digest] = struct{}{}
	}
	return nil
}

func (record CaptureFdTransferV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	return record.marshalWithTransferDigest(record.TransferSHA256), nil
}

func ParseCaptureFdTransferV1(wire []byte) (CaptureFdTransferV1, error) {
	if len(wire) != ControlSealProcTransferBytesV1 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
		binary.LittleEndian.Uint32(wire[4:8]) != ControlSealProcTransferBytesV1 ||
		binary.LittleEndian.Uint32(wire[8:12]) != 7 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 7 {
		return CaptureFdTransferV1{}, failure("CSE3003", "proc transfer fixed bytes mismatch")
	}
	record := CaptureFdTransferV1{
		AttemptBindingSHA256: controlSealDigestAtV3(
			wire,
			16,
		), ExecutionGenerationID: controlSealDigestAtV3(wire, 48),
		ProcBindingSHA256: controlSealDigestAtV3(
			wire,
			80,
		), CandidateImageSHA256: controlSealDigestAtV3(wire, 112),
		WorkerImageSHA256: controlSealDigestAtV3(
			wire,
			144,
		), CandidateTGID: binary.LittleEndian.Uint32(wire[176:180]),
		WorkerTGID: binary.LittleEndian.Uint32(
			wire[180:184],
		), CandidateStarttime: binary.LittleEndian.Uint64(wire[184:192]),
		TransferSHA256: controlSealDigestAtV3(
			wire,
			416,
		), ChannelPairSHA256: controlSealDigestAtV3(wire, 448),
		CandidateControlCloseProofSHA256: controlSealDigestAtV3(wire, 480),
	}
	for index := range record.OrderedFDIdentitySHA256 {
		record.OrderedFDIdentitySHA256[index] = controlSealDigestAtV3(wire, 192+index*32)
	}
	if err := record.validate(); err != nil {
		return CaptureFdTransferV1{}, err
	}
	canonical, _ := record.MarshalBinary()
	if !bytes.Equal(wire, canonical) {
		return CaptureFdTransferV1{}, failure("CSE3003", "proc transfer is not canonical")
	}
	return record, nil
}

type CandidateProcSourceCloseV1 struct {
	AttemptBindingSHA256           [32]byte
	ExecutionGenerationID          [32]byte
	CandidateIdentitySHA256        [32]byte
	TransferSHA256                 [32]byte
	DelegatedTableSHA256           [32]byte
	OrderedSourceIdentitySetSHA256 [32]byte
	CloseCallsiteSHA256            [32]byte
}

func (record CandidateProcSourceCloseV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3003", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.CandidateIdentitySHA256,
		record.TransferSHA256, record.DelegatedTableSHA256,
		record.OrderedSourceIdentitySetSHA256, record.CloseCallsiteSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealSourceCloseBytesV1)
	copy(wire[:8], "T4CSCLS1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealSourceCloseBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], 7)
	binary.LittleEndian.PutUint32(wire[20:24], 0x7f)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{24, record.AttemptBindingSHA256}, {56, record.ExecutionGenerationID},
		{88, record.CandidateIdentitySHA256}, {120, record.TransferSHA256},
		{152, record.DelegatedTableSHA256}, {184, record.OrderedSourceIdentitySetSHA256},
		{216, record.CloseCallsiteSHA256},
	} {
		putControlSealDigestV3(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 1)
	return wire, nil
}

func ParseCandidateProcSourceCloseV1(wire []byte) (CandidateProcSourceCloseV1, error) {
	if len(wire) != ControlSealSourceCloseBytesV1 || string(wire[:8]) != "T4CSCLS1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealSourceCloseBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 7 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 0x7f ||
		binary.LittleEndian.Uint64(wire[248:256]) != 1 {
		return CandidateProcSourceCloseV1{}, failure(
			"CSE3006",
			"candidate proc-source close fixed bytes mismatch",
		)
	}
	record := CandidateProcSourceCloseV1{
		AttemptBindingSHA256: controlSealDigestAtV3(
			wire,
			24,
		), ExecutionGenerationID: controlSealDigestAtV3(wire, 56),
		CandidateIdentitySHA256: controlSealDigestAtV3(
			wire,
			88,
		), TransferSHA256: controlSealDigestAtV3(wire, 120),
		DelegatedTableSHA256: controlSealDigestAtV3(
			wire,
			152,
		), OrderedSourceIdentitySetSHA256: controlSealDigestAtV3(wire, 184),
		CloseCallsiteSHA256: controlSealDigestAtV3(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CandidateProcSourceCloseV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CandidateProcSourceCloseV1{}, failure(
			"CSE3006",
			"candidate proc-source close is not canonical",
		)
	}
	return record, nil
}

func (record CandidateProcSourceCloseV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.proc-source-close.v1\x00", wire), nil
}

type CaptureFdAdoptionAckV2 struct {
	AttemptBindingSHA256   [32]byte
	ProcExchangeRootSHA256 [32]byte
	WorkerFilterSHA256     [32]byte
}

func (record CaptureFdAdoptionAckV2) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3004", record.AttemptBindingSHA256,
		record.ProcExchangeRootSHA256, record.WorkerFilterSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealAdoptionAckBytesV2)
	binary.LittleEndian.PutUint32(wire[0:4], 2)
	binary.LittleEndian.PutUint32(wire[4:8], ControlSealAdoptionAckBytesV2)
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 7)
	putControlSealDigestV3(wire, 16, record.AttemptBindingSHA256)
	putControlSealDigestV3(wire, 48, record.ProcExchangeRootSHA256)
	putControlSealDigestV3(wire, 80, record.WorkerFilterSHA256)
	return wire, nil
}

func ParseCaptureFdAdoptionAckV2(wire []byte) (CaptureFdAdoptionAckV2, error) {
	if len(wire) != ControlSealAdoptionAckBytesV2 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 2 ||
		binary.LittleEndian.Uint32(wire[4:8]) != ControlSealAdoptionAckBytesV2 ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 7 || !allZero(wire[112:128]) {
		return CaptureFdAdoptionAckV2{}, failure(
			"CSE3004",
			"proc adoption ACK fixed bytes mismatch",
		)
	}
	record := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   controlSealDigestAtV3(wire, 16),
		ProcExchangeRootSHA256: controlSealDigestAtV3(wire, 48),
		WorkerFilterSHA256:     controlSealDigestAtV3(wire, 80),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CaptureFdAdoptionAckV2{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CaptureFdAdoptionAckV2{}, failure("CSE3004", "proc adoption ACK is not canonical")
	}
	return record, nil
}

func (record CaptureFdAdoptionAckV2) DigestV2() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.proc-adoption-ack.v2\x00", wire), nil
}

type WorkerProcReadyV1 struct {
	AttemptBindingSHA256    [32]byte
	ExecutionGenerationID   [32]byte
	WorkerIdentitySHA256    [32]byte
	ProcExchangeRootSHA256  [32]byte
	AdoptionAckV2SHA256     [32]byte
	WorkerFilterSHA256      [32]byte
	ChannelCloseProofSHA256 [32]byte
}

func (record WorkerProcReadyV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3004", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.WorkerIdentitySHA256,
		record.ProcExchangeRootSHA256, record.AdoptionAckV2SHA256,
		record.WorkerFilterSHA256, record.ChannelCloseProofSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealWorkerProcReadyBytesV1)
	copy(wire[:8], "T4CSWPR1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealWorkerProcReadyBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], 0x0f)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{24, record.AttemptBindingSHA256}, {56, record.ExecutionGenerationID},
		{88, record.WorkerIdentitySHA256}, {120, record.ProcExchangeRootSHA256},
		{152, record.AdoptionAckV2SHA256}, {184, record.WorkerFilterSHA256},
		{216, record.ChannelCloseProofSHA256},
	} {
		putControlSealDigestV3(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 0x7f)
	return wire, nil
}

func ParseWorkerProcReadyV1(wire []byte) (WorkerProcReadyV1, error) {
	if len(wire) != ControlSealWorkerProcReadyBytesV1 || string(wire[:8]) != "T4CSWPR1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealWorkerProcReadyBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[248:256]) != 0x7f {
		return WorkerProcReadyV1{}, failure("CSE3004", "WorkerProcReadyV1 fixed bytes mismatch")
	}
	record := WorkerProcReadyV1{
		AttemptBindingSHA256: controlSealDigestAtV3(
			wire,
			24,
		), ExecutionGenerationID: controlSealDigestAtV3(wire, 56),
		WorkerIdentitySHA256: controlSealDigestAtV3(
			wire,
			88,
		), ProcExchangeRootSHA256: controlSealDigestAtV3(wire, 120),
		AdoptionAckV2SHA256: controlSealDigestAtV3(
			wire,
			152,
		), WorkerFilterSHA256: controlSealDigestAtV3(wire, 184),
		ChannelCloseProofSHA256: controlSealDigestAtV3(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return WorkerProcReadyV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return WorkerProcReadyV1{}, failure("CSE3004", "WorkerProcReadyV1 is not canonical")
	}
	return record, nil
}

func (record WorkerProcReadyV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.worker-proc-ready.v1\x00", wire), nil
}

// WorkerProcReadyV2 is the exact C16 worker-to-controller readiness packet.
// It carries the digest of the direct candidate-to-worker transfer without
// exposing that direct packet to the controller.
type WorkerProcReadyV2 struct {
	AttemptBindingSHA256    [32]byte
	ExecutionGenerationID   [32]byte
	WorkerIdentitySHA256    [32]byte
	ProcExchangeRootSHA256  [32]byte
	AdoptionAckV2SHA256     [32]byte
	ProcTransferSHA256      [32]byte
	ChannelCloseProofSHA256 [32]byte
}

func (record WorkerProcReadyV2) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3004", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.WorkerIdentitySHA256,
		record.ProcExchangeRootSHA256, record.AdoptionAckV2SHA256,
		record.ProcTransferSHA256, record.ChannelCloseProofSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealWorkerProcReadyBytesV2)
	copy(wire[:8], "T4CSWPR2")
	binary.LittleEndian.PutUint32(wire[8:12], 2)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealWorkerProcReadyBytesV2)
	binary.LittleEndian.PutUint32(wire[16:20], 0x0f)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{24, record.AttemptBindingSHA256}, {56, record.ExecutionGenerationID},
		{88, record.WorkerIdentitySHA256}, {120, record.ProcExchangeRootSHA256},
		{152, record.AdoptionAckV2SHA256}, {184, record.ProcTransferSHA256},
		{216, record.ChannelCloseProofSHA256},
	} {
		putControlSealDigestV3(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 0x7f)
	return wire, nil
}

func ParseWorkerProcReadyV2(wire []byte) (WorkerProcReadyV2, error) {
	if len(wire) != ControlSealWorkerProcReadyBytesV2 ||
		string(wire[:8]) != "T4CSWPR2" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 2 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealWorkerProcReadyBytesV2 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[248:256]) != 0x7f {
		return WorkerProcReadyV2{}, failure("CSE3004", "WorkerProcReadyV2 fixed bytes mismatch")
	}
	record := WorkerProcReadyV2{
		AttemptBindingSHA256: controlSealDigestAtV3(
			wire,
			24,
		), ExecutionGenerationID: controlSealDigestAtV3(wire, 56),
		WorkerIdentitySHA256: controlSealDigestAtV3(
			wire,
			88,
		), ProcExchangeRootSHA256: controlSealDigestAtV3(wire, 120),
		AdoptionAckV2SHA256: controlSealDigestAtV3(
			wire,
			152,
		), ProcTransferSHA256: controlSealDigestAtV3(wire, 184),
		ChannelCloseProofSHA256: controlSealDigestAtV3(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return WorkerProcReadyV2{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return WorkerProcReadyV2{}, failure("CSE3004", "WorkerProcReadyV2 is not canonical")
	}
	return record, nil
}

func (record WorkerProcReadyV2) DigestV2() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.worker-proc-ready.v2\x00", wire), nil
}

type CaptureWorkerStartV3 struct {
	AttemptBindingSHA256                    [32]byte
	ExecutionGenerationID                   [32]byte
	CandidateIdentitySHA256                 [32]byte
	WorkerProcReadySHA256                   [32]byte
	ControllerIdentitySHA256                [32]byte
	TraceReceiptPairSHA256                  [32]byte
	BootstrapEnvelopeSHA256                 [32]byte
	BootstrapCommitSHA256                   [32]byte
	ProcBindingSHA256                       [32]byte
	ProcTransferSHA256                      [32]byte
	ProcAdoptionAckSHA256                   [32]byte
	StopObservationSHA256                   [32]byte
	CaptureContractSHA256                   [32]byte
	CaptureDeadlineMonotonicNS              uint64
	SnapshotContainerAuthorityBindingSHA256 [32]byte
}

func (record CaptureWorkerStartV3) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3005", record.AttemptBindingSHA256, record.ExecutionGenerationID,
		record.CandidateIdentitySHA256, record.WorkerProcReadySHA256,
		record.ControllerIdentitySHA256, record.TraceReceiptPairSHA256,
		record.BootstrapEnvelopeSHA256, record.BootstrapCommitSHA256,
		record.ProcBindingSHA256, record.ProcTransferSHA256,
		record.ProcAdoptionAckSHA256, record.StopObservationSHA256,
		record.CaptureContractSHA256, record.SnapshotContainerAuthorityBindingSHA256,
	); err != nil {
		return nil, err
	}
	if record.CaptureDeadlineMonotonicNS == 0 {
		return nil, failure("CSE3005", "capture deadline is zero")
	}
	wire := make([]byte, ControlSealWorkerStartBytesV3)
	copy(wire[:8], "T4CSACT3")
	for offset, value := range map[int]uint32{8: 3, 12: 512, 16: 0x0f, 20: 7, 24: 2, 28: 11} {
		binary.LittleEndian.PutUint32(wire[offset:offset+4], value)
	}
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{32, record.AttemptBindingSHA256}, {64, record.ExecutionGenerationID},
		{96, record.CandidateIdentitySHA256}, {128, record.WorkerProcReadySHA256},
		{160, record.ControllerIdentitySHA256}, {192, record.TraceReceiptPairSHA256},
		{224, record.BootstrapEnvelopeSHA256}, {256, record.BootstrapCommitSHA256},
		{288, record.ProcBindingSHA256}, {320, record.ProcTransferSHA256},
		{352, record.ProcAdoptionAckSHA256}, {384, record.StopObservationSHA256},
		{416, record.CaptureContractSHA256}, {464, record.SnapshotContainerAuthorityBindingSHA256},
	} {
		putControlSealDigestV3(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[448:456], record.CaptureDeadlineMonotonicNS)
	binary.LittleEndian.PutUint64(wire[456:464], 1)
	return wire, nil
}

func ParseCaptureWorkerStartV3(wire []byte) (CaptureWorkerStartV3, error) {
	if len(wire) != ControlSealWorkerStartBytesV3 || string(wire[:8]) != "T4CSACT3" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 3 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealWorkerStartBytesV3 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 7 ||
		binary.LittleEndian.Uint32(wire[24:28]) != 2 ||
		binary.LittleEndian.Uint32(wire[28:32]) != 11 ||
		binary.LittleEndian.Uint64(wire[456:464]) != 1 || !allZero(wire[496:512]) {
		return CaptureWorkerStartV3{}, failure("CSE3005", "worker activation fixed bytes mismatch")
	}
	record := CaptureWorkerStartV3{
		AttemptBindingSHA256: controlSealDigestAtV3(
			wire,
			32,
		), ExecutionGenerationID: controlSealDigestAtV3(wire, 64),
		CandidateIdentitySHA256: controlSealDigestAtV3(
			wire,
			96,
		), WorkerProcReadySHA256: controlSealDigestAtV3(wire, 128),
		ControllerIdentitySHA256: controlSealDigestAtV3(
			wire,
			160,
		), TraceReceiptPairSHA256: controlSealDigestAtV3(wire, 192),
		BootstrapEnvelopeSHA256: controlSealDigestAtV3(
			wire,
			224,
		), BootstrapCommitSHA256: controlSealDigestAtV3(wire, 256),
		ProcBindingSHA256: controlSealDigestAtV3(
			wire,
			288,
		), ProcTransferSHA256: controlSealDigestAtV3(wire, 320),
		ProcAdoptionAckSHA256: controlSealDigestAtV3(
			wire,
			352,
		), StopObservationSHA256: controlSealDigestAtV3(wire, 384),
		CaptureContractSHA256: controlSealDigestAtV3(
			wire,
			416,
		), CaptureDeadlineMonotonicNS: binary.LittleEndian.Uint64(wire[448:456]),
		SnapshotContainerAuthorityBindingSHA256: controlSealDigestAtV3(wire, 464),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CaptureWorkerStartV3{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CaptureWorkerStartV3{}, failure("CSE3005", "worker activation is not canonical")
	}
	return record, nil
}

func (record CaptureWorkerStartV3) DigestV3() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3("tetra.control-seal.capture-worker-start.v3\x00", wire), nil
}

func ControlSealPrepareAckPairDigestV1(candidate, worker [32]byte) ([32]byte, error) {
	if err := requireControlSealDigestsV3("CSE3002", candidate, worker); err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3(
		"tetra.control-seal.bootstrap-prepare-ack-pair.v1\x00",
		candidate[:], worker[:],
	), nil
}

func ControlSealProcExchangeRootV1(
	transfer, sourceClose, delegatedTable [32]byte,
) ([32]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3004", transfer, sourceClose, delegatedTable,
	); err != nil {
		return [32]byte{}, err
	}
	return controlSealDigestV3(
		"tetra.control-seal.proc-exchange-root.v1\x00",
		transfer[:], sourceClose[:], delegatedTable[:],
	), nil
}

func validateControlSealWireLinkV3(label string, got, want [32]byte) error {
	if digestIsZero(want) || got != want {
		return failure("CSE3001", "%s digest link mismatch", label)
	}
	return nil
}

func controlSealWireDescriptionV3(record any) string {
	return fmt.Sprintf("%T", record)
}

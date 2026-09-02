package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	ControlSealPreTraceLaunchContextBytesV1    = 256
	ControlSealCaptureReadyBytesV1             = 512
	ControlSealReadyAcceptedBytesV1            = 128
	ControlSealBootstrapEnvelopeBytesV1        = 2048
	ControlSealBootstrapResourceReceiptBytesV1 = 1536
	ControlSealBootstrapObjectExtensionBytesV1 = 80
	ControlSealBootstrapRawObjectCountV1       = 8
	ControlSealDescriptorRowBytesV1            = 128
	ControlSealDescriptorRowCountV1            = 9
	ControlSealPrepareAckBytesV1               = 128
	ControlSealCommitBytesV1                   = 128
	ControlSealCandidateControlCloseBytesV1    = 128
	ControlSealProcTransferBytesV1             = 512
	ControlSealSourceCloseBytesV1              = 256
	ControlSealAdoptionAckBytesV2              = 128
	ControlSealWorkerProcReadyBytesV1          = 256
	ControlSealWorkerProcReadyBytesV2          = 256
	ControlSealWorkerStartBytesV3              = 512
	ControlSealMemrtReceiptBytesV1             = 160

	ControlSealSnapshotContainerBytesV1 = 3_178_496
	ControlSealRawBundleBytesV2         = 3_510_272
	ControlSealPreadBytesPerPassV3      = 536_576
	ControlSealPreadBytesTotalV3        = 1_073_152

	ControlSealRequiredSealsV1  = uint32(0x0f)
	ControlSealNotApplicableU32 = uint32(math.MaxUint32)
	ControlSealNotApplicableU64 = uint64(math.MaxUint64)
)

const (
	ControlSealImageRoleCandidateV1  = uint32(5)
	ControlSealImageRoleWorkerV1     = uint32(6)
	ControlSealImageRoleControllerV1 = uint32(7)
)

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

const (
	ControlSealObjectClassMemfdV1 = uint32(iota + 1)
	ControlSealObjectClassImmutableFileV1
	ControlSealObjectClassBoundProcDirectoryV1
	ControlSealObjectClassUnixSeqpacketEndpointV1
)

// ControlSealError carries one stable CSE3 failure class. Details are for
// diagnostics only and never change the machine failure identity.
type ControlSealError struct {
	Code   string
	Detail string
}

func (err *ControlSealError) Error() string {
	if err == nil {
		return ""
	}
	return err.Code + ": " + err.Detail
}

func newControlSealError(code, detail string) error {
	return &ControlSealError{Code: code, Detail: detail}
}

// ControlSealFailureCode extracts a stable CSE3 code without parsing text.
func ControlSealFailureCode(err error) string {
	var typed *ControlSealError
	if errors.As(err, &typed) {
		return typed.Code
	}
	return ""
}

func controlSealDigest(domain string, parts ...[]byte) [32]byte {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(domain))
	for _, part := range parts {
		_, _ = hasher.Write(part)
	}
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}

func controlSealDigestIsZero(value [32]byte) bool { return value == ([32]byte{}) }

func requireControlSealDigests(code string, values ...[32]byte) error {
	for _, value := range values {
		if controlSealDigestIsZero(value) {
			return newControlSealError(code, "required digest is zero")
		}
	}
	return nil
}

func putControlSealDigest(wire []byte, offset int, value [32]byte) {
	copy(wire[offset:offset+32], value[:])
}

func controlSealDigestAt(wire []byte, offset int) (value [32]byte) {
	copy(value[:], wire[offset:offset+32])
	return value
}

func validateControlSealExtent(base, extent uint64) bool {
	return base != 0 && base%4096 == 0 && extent != 0 && base <= math.MaxUint64-extent
}

func controlSealExtentsDisjoint(extents [][2]uint64) bool {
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

// ControlSealPreTraceLaunchContextV1 is the literal C9 child authority record.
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
	if record.ImageRole == ControlSealImageRoleWorkerV1 {
		wantSequence = 1
	} else if record.ImageRole != ControlSealImageRoleCandidateV1 {
		return newControlSealError("CSE3001", "pre-trace launch context role is invalid")
	}
	if record.Sequence != wantSequence {
		return newControlSealError("CSE3001", "pre-trace launch context sequence drifted")
	}
	return requireControlSealDigests(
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
	putControlSealDigest(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 64, record.ExecutionGenerationID)
	putControlSealDigest(wire, 96, record.RoleELFSHA256)
	putControlSealDigest(wire, 128, record.ControllerIdentitySHA256)
	putControlSealDigest(wire, 160, record.CaptureContractSHA256)
	putControlSealDigest(wire, 192, record.ReceiptSinkPolicySHA256)
	putControlSealDigest(wire, 224, record.CaptureReadyCallsiteSHA256)
	return wire, nil
}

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
			newControlSealError("CSE3001", "pre-trace launch context fixed bytes drifted")
	}
	record := ControlSealPreTraceLaunchContextV1{
		ImageRole:                  binary.LittleEndian.Uint32(wire[16:20]),
		Sequence:                   binary.LittleEndian.Uint64(wire[24:32]),
		AttemptBindingSHA256:       controlSealDigestAt(wire, 32),
		ExecutionGenerationID:      controlSealDigestAt(wire, 64),
		RoleELFSHA256:              controlSealDigestAt(wire, 96),
		ControllerIdentitySHA256:   controlSealDigestAt(wire, 128),
		CaptureContractSHA256:      controlSealDigestAt(wire, 160),
		ReceiptSinkPolicySHA256:    controlSealDigestAt(wire, 192),
		CaptureReadyCallsiteSHA256: controlSealDigestAt(wire, 224),
	}
	if err := record.validate(); err != nil {
		return ControlSealPreTraceLaunchContextV1{}, err
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		return ControlSealPreTraceLaunchContextV1{},
			newControlSealError("CSE3001", "pre-trace launch context is not canonical")
	}
	return record, nil
}

func ValidateControlSealPreTraceLaunchContextV1(
	got, want ControlSealPreTraceLaunchContextV1,
) error {
	if err := got.validate(); err != nil {
		return err
	}
	if err := want.validate(); err != nil || got != want {
		return newControlSealError("CSE3001", "pre-trace launch context authority drifted")
	}
	return nil
}

func (record ControlSealPreTraceLaunchContextV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest(
		"tetra.control-seal.pre-trace-launch-context.v1\x00", wire,
	), nil
}

// CaptureReadyV1 is the exact zero-rights terminal admission record.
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
	if err := requireControlSealDigests(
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
		return newControlSealError("CSE3001", "terminal generation, sequence, or deadline is zero")
	}
	extents := [][2]uint64{
		{record.ControlPageBase, 4096},
		{record.EvidencePageBase, 4096},
		{record.PlanExtentBase, MemoryTeardownPlanPageExtentBytesV5},
	}
	for _, extent := range extents {
		if !validateControlSealExtent(extent[0], extent[1]) {
			return newControlSealError("CSE3001", "terminal extent is invalid")
		}
	}
	if !controlSealExtentsDisjoint(extents) {
		return newControlSealError("CSE3001", "terminal extents overlap")
	}
	return nil
}

func (record CaptureReadyV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealCaptureReadyBytesV1)
	copy(wire[0:8], "T4CSRDY1")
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
		putControlSealDigest(wire, item.offset, item.value)
	}
	for _, item := range []struct {
		offset int
		value  uint64
	}{
		{384, record.MemoryRootGeneration}, {392, record.LifecycleGeneration},
		{400, record.TerminalEvidenceSequence}, {408, record.TerminalDeadlineMonotonicNS},
		{416, record.ControlPageBase}, {424, record.EvidencePageBase},
		{432, record.PlanExtentBase}, {440, 4096}, {448, 4096},
		{456, MemoryTeardownPlanPageExtentBytesV5},
	} {
		binary.LittleEndian.PutUint64(wire[item.offset:item.offset+8], item.value)
	}
	return wire, nil
}

func ParseCaptureReadyV1(wire []byte) (CaptureReadyV1, error) {
	if len(wire) != ControlSealCaptureReadyBytesV1 || string(wire[0:8]) != "T4CSRDY1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealCaptureReadyBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x1f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 ||
		binary.LittleEndian.Uint64(wire[440:448]) != 4096 ||
		binary.LittleEndian.Uint64(wire[448:456]) != 4096 ||
		binary.LittleEndian.Uint64(wire[456:464]) != MemoryTeardownPlanPageExtentBytesV5 ||
		!allZeroV3(wire[496:512]) {
		return CaptureReadyV1{}, newControlSealError(
			"CSE3001",
			"CaptureReadyV1 fixed bytes mismatch",
		)
	}
	record := CaptureReadyV1{
		AttemptBindingSHA256:        controlSealDigestAt(wire, 32),
		ExecutionGenerationID:       controlSealDigestAt(wire, 64),
		CandidateIdentitySHA256:     controlSealDigestAt(wire, 96),
		ControllerIdentitySHA256:    controlSealDigestAt(wire, 128),
		CandidateTraceReceiptSHA256: controlSealDigestAt(wire, 160),
		CaptureContractSHA256:       controlSealDigestAt(wire, 192),
		ControlPageSHA256:           controlSealDigestAt(wire, 224),
		EvidencePageSHA256:          controlSealDigestAt(wire, 256),
		PlanExtentSHA256:            controlSealDigestAt(wire, 288),
		TerminalStateSHA256:         controlSealDigestAt(wire, 320),
		ReceiptSinkPolicySHA256:     controlSealDigestAt(wire, 352),
		MemoryRootGeneration:        binary.LittleEndian.Uint64(wire[384:392]),
		LifecycleGeneration:         binary.LittleEndian.Uint64(wire[392:400]),
		TerminalEvidenceSequence:    binary.LittleEndian.Uint64(wire[400:408]),
		TerminalDeadlineMonotonicNS: binary.LittleEndian.Uint64(wire[408:416]),
		ControlPageBase:             binary.LittleEndian.Uint64(wire[416:424]),
		EvidencePageBase:            binary.LittleEndian.Uint64(wire[424:432]),
		PlanExtentBase:              binary.LittleEndian.Uint64(wire[432:440]),
		CaptureReadyCallsiteSHA256:  controlSealDigestAt(wire, 464),
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		if err != nil {
			return CaptureReadyV1{}, err
		}
		return CaptureReadyV1{}, newControlSealError("CSE3001", "CaptureReadyV1 is not canonical")
	}
	return record, nil
}

func (record CaptureReadyV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.capture-ready.v1\x00", wire), nil
}

// CaptureReadyAcceptedV1 is the controller's exact no-rights acceptance.
type CaptureReadyAcceptedV1 struct {
	AttemptBindingSHA256             [32]byte
	CaptureReadySHA256               [32]byte
	ControllerReauthenticationSHA256 [32]byte
}

func (record CaptureReadyAcceptedV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests("CSE3001", record.AttemptBindingSHA256,
		record.CaptureReadySHA256, record.ControllerReauthenticationSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealReadyAcceptedBytesV1)
	copy(wire[0:8], "T4CSRAC1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealReadyAcceptedBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], 1)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	binary.LittleEndian.PutUint64(wire[24:32], 1)
	putControlSealDigest(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 64, record.CaptureReadySHA256)
	putControlSealDigest(wire, 96, record.ControllerReauthenticationSHA256)
	return wire, nil
}

func ParseCaptureReadyAcceptedV1(wire []byte) (CaptureReadyAcceptedV1, error) {
	if len(wire) != ControlSealReadyAcceptedBytesV1 ||
		string(wire[:8]) != "T4CSRAC1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealReadyAcceptedBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 1 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 {
		return CaptureReadyAcceptedV1{}, newControlSealError(
			"CSE3001", "CaptureReadyAcceptedV1 fixed bytes mismatch",
		)
	}
	record := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             controlSealDigestAt(wire, 32),
		CaptureReadySHA256:               controlSealDigestAt(wire, 64),
		ControllerReauthenticationSHA256: controlSealDigestAt(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CaptureReadyAcceptedV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CaptureReadyAcceptedV1{}, newControlSealError(
			"CSE3001", "CaptureReadyAcceptedV1 is not canonical",
		)
	}
	return record, nil
}

func (record CaptureReadyAcceptedV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.capture-ready-accepted.v1\x00", wire), nil
}

// ControlSealBootstrapDescriptorRowV1 is one exact 128-byte capability row.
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
	putControlSealDigest(wire, 88, row.ObjectIdentitySHA256)
	binary.LittleEndian.PutUint32(wire[120:124], row.PolicyFlags)
	binary.LittleEndian.PutUint32(wire[124:128], row.StGID)
	return wire
}

func parseControlSealDescriptorRowV1(wire []byte) ControlSealBootstrapDescriptorRowV1 {
	row := ControlSealBootstrapDescriptorRowV1{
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
		), ObjectIdentitySHA256: controlSealDigestAt(wire, 88),
		PolicyFlags: binary.LittleEndian.Uint32(
			wire[120:124],
		), StGID: binary.LittleEndian.Uint32(wire[124:128]),
	}
	return row
}

// CanonicalControlSealDescriptorRowsV1 returns the frozen ordinal, recipient,
// fd, role, access, size, seal, and policy matrix. Runtime identity fields are
// deliberately left for the controller to bind from kernel observations.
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

func validateControlSealDescriptorRowsV1(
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
			return newControlSealError(
				"CSE3002",
				fmt.Sprintf("capability row %d static matrix mismatch", index),
			)
		}
		if row.RawFGetFD&1 == 0 || controlSealDigestIsZero(row.ObjectIdentitySHA256) ||
			row.TerminalSizeMin > row.TerminalSizeMax {
			return newControlSealError(
				"CSE3002",
				fmt.Sprintf("capability row %d identity mismatch", index),
			)
		}
		if index == 4 || index == 5 {
			if row.InitialSize == 0 || row.TerminalSizeMin != row.InitialSize ||
				row.TerminalSizeMax != row.InitialSize {
				return newControlSealError(
					"CSE3002",
					fmt.Sprintf("immutable row %d size drift", index),
				)
			}
		} else if row.InitialSize != static.InitialSize || row.TerminalSizeMin != static.TerminalSizeMin ||
			row.TerminalSizeMax != static.TerminalSizeMax {
			return newControlSealError("CSE3002", fmt.Sprintf("capability row %d size drift", index))
		}
		if targets[row.Recipient] == nil {
			targets[row.Recipient] = map[uint32]struct{}{}
		}
		if _, exists := targets[row.Recipient][row.TargetFD]; exists {
			return newControlSealError("CSE3002", "same-recipient target descriptor collision")
		}
		targets[row.Recipient][row.TargetFD] = struct{}{}
	}
	return nil
}

// ControlSealBootstrapCapabilityEnvelopeV1 is the atomic nine-rights table.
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
	preimage := make(
		[]byte,
		0,
		32+32+4+ControlSealDescriptorRowCountV1*ControlSealDescriptorRowBytesV1,
	)
	preimage = append(preimage, record.AttemptBindingSHA256[:]...)
	preimage = append(preimage, record.ExecutionGenerationID[:]...)
	var count [4]byte
	binary.LittleEndian.PutUint32(count[:], ControlSealDescriptorRowCountV1)
	preimage = append(preimage, count[:]...)
	for _, row := range record.Rows {
		preimage = append(preimage, row.marshalUnchecked()...)
	}
	return controlSealDigest("tetra.control-seal.bootstrap-descriptor-table.v1\x00", preimage)
}

func (record ControlSealBootstrapCapabilityEnvelopeV1) validate() error {
	if err := requireControlSealDigests(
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
		return newControlSealError("CSE3002", "bootstrap identity or deadline is zero")
	}
	if err := validateControlSealDescriptorRowsV1(record.Rows); err != nil {
		return err
	}
	if record.DescriptorTableSHA256 != record.DescriptorTableDigestV1() {
		return newControlSealError("CSE3002", "descriptor table digest mismatch")
	}
	return nil
}

func (record ControlSealBootstrapCapabilityEnvelopeV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealBootstrapEnvelopeBytesV1)
	copy(wire[0:8], "T4CSBSP1")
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
		putControlSealDigest(wire, item.offset, item.value)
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
	if len(wire) != ControlSealBootstrapEnvelopeBytesV1 || string(wire[0:8]) != "T4CSBSP1" ||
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
		!allZeroV3(wire[504:512]) || !allZeroV3(wire[1664:2048]) {
		return ControlSealBootstrapCapabilityEnvelopeV1{}, newControlSealError(
			"CSE3002",
			"bootstrap envelope fixed bytes mismatch",
		)
	}
	record := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256: controlSealDigestAt(
			wire,
			48,
		), ExecutionGenerationID: controlSealDigestAt(wire, 80),
		CandidateTraceReceiptSHA256: controlSealDigestAt(
			wire,
			112,
		), WorkerTraceReceiptSHA256: controlSealDigestAt(wire, 144),
		TraceReceiptPairSHA256: controlSealDigestAt(
			wire,
			176,
		), CandidateIdentitySHA256: controlSealDigestAt(wire, 208),
		WorkerIdentitySHA256: controlSealDigestAt(
			wire,
			240,
		), ControllerIdentitySHA256: controlSealDigestAt(wire, 272),
		CaptureContractSHA256: controlSealDigestAt(
			wire,
			304,
		), DescriptorTableSHA256: controlSealDigestAt(wire, 336),
		SourceTreeSHA256: controlSealDigestAt(
			wire,
			368,
		), HeadCommitSHA256: controlSealDigestAt(wire, 400),
		TerminalDeadlineMonotonicNS: binary.LittleEndian.Uint64(wire[432:440]),
		ControllerPID: binary.LittleEndian.Uint32(
			wire[440:444],
		), ControllerTID: binary.LittleEndian.Uint32(wire[444:448]),
		CaptureReadySHA256: controlSealDigestAt(wire, 472),
	}
	for index := range record.Rows {
		record.Rows[index] = parseControlSealDescriptorRowV1(
			wire[512+index*128 : 512+(index+1)*128],
		)
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		if err != nil {
			return ControlSealBootstrapCapabilityEnvelopeV1{}, err
		}
		return ControlSealBootstrapCapabilityEnvelopeV1{}, newControlSealError(
			"CSE3002",
			"bootstrap envelope is not canonical",
		)
	}
	return record, nil
}

func (record ControlSealBootstrapCapabilityEnvelopeV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.bootstrap-envelope.v1\x00", wire), nil
}

// ControlSealBootstrapObjectExtensionV1 is the exact fixed 80-byte class
// input used to derive one bootstrap descriptor identity.
type ControlSealBootstrapObjectExtensionV1 struct {
	Ordinal         uint32
	Class           uint32
	ClassFlags      uint32
	ReservedZero    uint32
	PrimarySHA256   [32]byte
	SecondarySHA256 [32]byte
}

func (extension ControlSealBootstrapObjectExtensionV1) marshalUnchecked() []byte {
	wire := make([]byte, ControlSealBootstrapObjectExtensionBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], extension.Ordinal)
	binary.LittleEndian.PutUint32(wire[4:8], extension.Class)
	binary.LittleEndian.PutUint32(wire[8:12], extension.ClassFlags)
	binary.LittleEndian.PutUint32(wire[12:16], extension.ReservedZero)
	putControlSealDigest(wire, 16, extension.PrimarySHA256)
	putControlSealDigest(wire, 48, extension.SecondarySHA256)
	return wire
}

func parseControlSealBootstrapObjectExtensionV1(
	wire []byte,
) ControlSealBootstrapObjectExtensionV1 {
	return ControlSealBootstrapObjectExtensionV1{
		Ordinal:         binary.LittleEndian.Uint32(wire[0:4]),
		Class:           binary.LittleEndian.Uint32(wire[4:8]),
		ClassFlags:      binary.LittleEndian.Uint32(wire[8:12]),
		ReservedZero:    binary.LittleEndian.Uint32(wire[12:16]),
		PrimarySHA256:   controlSealDigestAt(wire, 16),
		SecondarySHA256: controlSealDigestAt(wire, 48),
	}
}

// CanonicalControlSealBootstrapObjectExtensionsV1 returns the only permitted
// C11 class input for each of the nine descriptor rows.
func CanonicalControlSealBootstrapObjectExtensionsV1(
	procBindingSHA256 [32]byte,
	channelPairSHA256 [32]byte,
	candidateELFSHA256 [32]byte,
	rtmLinkEvidenceSHA256 [32]byte,
	captureContractSHA256 [32]byte,
) [ControlSealDescriptorRowCountV1]ControlSealBootstrapObjectExtensionV1 {
	return [ControlSealDescriptorRowCountV1]ControlSealBootstrapObjectExtensionV1{
		{Ordinal: 0, Class: ControlSealObjectClassMemfdV1},
		{
			Ordinal:       1,
			Class:         ControlSealObjectClassBoundProcDirectoryV1,
			PrimarySHA256: procBindingSHA256,
		},
		{
			Ordinal:       2,
			Class:         ControlSealObjectClassUnixSeqpacketEndpointV1,
			PrimarySHA256: channelPairSHA256,
		},
		{Ordinal: 3, Class: ControlSealObjectClassMemfdV1},
		{
			Ordinal:       4,
			Class:         ControlSealObjectClassImmutableFileV1,
			PrimarySHA256: candidateELFSHA256,
		},
		{
			Ordinal:         5,
			Class:           ControlSealObjectClassImmutableFileV1,
			PrimarySHA256:   rtmLinkEvidenceSHA256,
			SecondarySHA256: captureContractSHA256,
		},
		{Ordinal: 6, Class: ControlSealObjectClassMemfdV1},
		{Ordinal: 7, Class: ControlSealObjectClassMemfdV1},
		{
			Ordinal:       8,
			Class:         ControlSealObjectClassUnixSeqpacketEndpointV1,
			PrimarySHA256: channelPairSHA256,
		},
	}
}

func validateControlSealBootstrapObjectExtensionV1(
	extension ControlSealBootstrapObjectExtensionV1,
) error {
	if extension.Ordinal >= ControlSealDescriptorRowCountV1 ||
		extension.Class < ControlSealObjectClassMemfdV1 ||
		extension.Class > ControlSealObjectClassUnixSeqpacketEndpointV1 ||
		extension.ClassFlags != 0 || extension.ReservedZero != 0 {
		return newControlSealError("CSE3002", "bootstrap object extension scalar mismatch")
	}
	return nil
}

// ControlSealBootstrapObjectIdentityDigestV1 derives one descriptor identity
// from the exact row with its identity slot cleared and its fixed C11 class
// extension.
func ControlSealBootstrapObjectIdentityDigestV1(
	attemptBindingSHA256 [32]byte,
	executionGenerationID [32]byte,
	row ControlSealBootstrapDescriptorRowV1,
	extension ControlSealBootstrapObjectExtensionV1,
) ([32]byte, error) {
	if err := requireControlSealDigests(
		"CSE3002", attemptBindingSHA256, executionGenerationID,
	); err != nil {
		return [32]byte{}, err
	}
	if err := validateControlSealBootstrapObjectExtensionV1(extension); err != nil {
		return [32]byte{}, err
	}
	if extension.Ordinal != row.Ordinal {
		return [32]byte{}, newControlSealError(
			"CSE3002", "bootstrap object extension ordinal differs from row",
		)
	}
	row.ObjectIdentitySHA256 = [32]byte{}
	rowWire := row.marshalUnchecked()
	var classRaw [4]byte
	var flagsRaw [4]byte
	binary.LittleEndian.PutUint32(classRaw[:], extension.Class)
	binary.LittleEndian.PutUint32(flagsRaw[:], extension.ClassFlags)
	return controlSealDigest(
		"tetra.control-seal.bootstrap-object-identity.v1\x00",
		attemptBindingSHA256[:],
		executionGenerationID[:],
		rowWire,
		classRaw[:],
		flagsRaw[:],
		extension.PrimarySHA256[:],
		extension.SecondarySHA256[:],
	), nil
}

// ControlSealBootstrapResourceReceiptV1 preserves every C11 input that an
// independent L7 validator needs to replay the exact bootstrap envelope.
type ControlSealBootstrapResourceReceiptV1 struct {
	AttemptBindingSHA256                [32]byte
	ExecutionGenerationID               [32]byte
	CaptureReadyAcceptedSHA256          [32]byte
	BootstrapEnvelopeSHA256             [32]byte
	DescriptorTableSHA256               [32]byte
	ProcBindingSHA256                   [32]byte
	ProcTransferChannelPairSHA256       [32]byte
	ControllerIdentitySHA256            [32]byte
	CandidateIdentitySHA256             [32]byte
	ReadyAcceptedSentMonotonicNS        uint64
	ResourceCreationStartedMonotonicNS  uint64
	EnvelopeFrozenMonotonicNS           uint64
	PreReadySensitiveObjectCount        uint32
	PreReadySensitiveRightCount         uint32
	ControllerPID                       uint32
	ControllerTID                       uint32
	CandidateTGID                       uint32
	ReservedZero                        uint32
	CandidateStarttime                  uint64
	ProcFSMagic                         uint64
	ProcMountNamespaceDev               uint64
	ProcMountNamespaceIno               uint64
	ProcDirectoryStDev                  uint64
	ProcDirectoryStIno                  uint64
	ProcDirectoryStMode                 uint32
	ProcDirectoryStUID                  uint32
	ProcDirectoryStGID                  uint32
	ProcDirectoryStNlink                uint32
	CandidateSocketCookie               uint64
	WorkerSocketCookie                  uint64
	CandidateSocketStDev                uint64
	CandidateSocketStIno                uint64
	WorkerSocketStDev                   uint64
	WorkerSocketStIno                   uint64
	SocketDomain                        uint32
	SocketType                          uint32
	SocketProtocol                      uint32
	CandidatePasscred                   uint32
	WorkerPasscred                      uint32
	ClassFlags                          uint32
	OrderedRawObjectCreationMonotonicNS [ControlSealBootstrapRawObjectCountV1]uint64
	ObjectExtensions                    [ControlSealDescriptorRowCountV1]ControlSealBootstrapObjectExtensionV1
}

func (record ControlSealBootstrapResourceReceiptV1) validateScalars() error {
	if err := requireControlSealDigests(
		"CSE3002",
		record.AttemptBindingSHA256,
		record.ExecutionGenerationID,
		record.CaptureReadyAcceptedSHA256,
		record.BootstrapEnvelopeSHA256,
		record.DescriptorTableSHA256,
		record.ProcBindingSHA256,
		record.ProcTransferChannelPairSHA256,
		record.ControllerIdentitySHA256,
		record.CandidateIdentitySHA256,
	); err != nil {
		return err
	}
	if record.ReadyAcceptedSentMonotonicNS == 0 ||
		record.ResourceCreationStartedMonotonicNS <= record.ReadyAcceptedSentMonotonicNS ||
		record.EnvelopeFrozenMonotonicNS == 0 ||
		record.PreReadySensitiveObjectCount != 0 ||
		record.PreReadySensitiveRightCount != 0 || record.ReservedZero != 0 ||
		record.ControllerPID == 0 || record.ControllerTID == 0 ||
		record.CandidateTGID == 0 || record.CandidateStarttime == 0 ||
		record.ProcFSMagic != 0x9fa0 || record.ProcMountNamespaceDev == 0 ||
		record.ProcMountNamespaceIno == 0 || record.ProcDirectoryStDev == 0 ||
		record.ProcDirectoryStIno == 0 ||
		record.ProcDirectoryStMode&0o170000 != 0o040000 ||
		record.ProcDirectoryStNlink == 0 ||
		record.CandidateSocketCookie == 0 || record.WorkerSocketCookie == 0 ||
		record.CandidateSocketCookie == record.WorkerSocketCookie ||
		record.CandidateSocketStDev == 0 || record.CandidateSocketStIno == 0 ||
		record.WorkerSocketStDev == 0 || record.WorkerSocketStIno == 0 ||
		record.SocketDomain != 1 || record.SocketType != 5 ||
		record.SocketProtocol != 0 || record.CandidatePasscred != 1 ||
		record.WorkerPasscred != 1 || record.ClassFlags != 0 {
		return newControlSealError("CSE3002", "bootstrap resource receipt scalar mismatch")
	}
	creation := record.OrderedRawObjectCreationMonotonicNS
	if creation[0] < record.ResourceCreationStartedMonotonicNS ||
		creation[2] != creation[3] || creation[len(creation)-1] > record.EnvelopeFrozenMonotonicNS {
		return newControlSealError("CSE3002", "bootstrap resource creation boundary mismatch")
	}
	for index := 1; index < len(creation); index++ {
		if creation[index] < creation[index-1] {
			return newControlSealError("CSE3002", "bootstrap resource creation order drifted")
		}
	}
	for index, extension := range record.ObjectExtensions {
		if extension.Ordinal != uint32(index) {
			return newControlSealError("CSE3002", "bootstrap object extension order drifted")
		}
		if err := validateControlSealBootstrapObjectExtensionV1(extension); err != nil {
			return err
		}
	}
	zero := [32]byte{}
	wantClasses := [...]uint32{1, 3, 4, 1, 2, 2, 1, 1, 4}
	for index, extension := range record.ObjectExtensions {
		if extension.Class != wantClasses[index] {
			return newControlSealError("CSE3002", "bootstrap object extension class drifted")
		}
		switch index {
		case 0, 3, 6, 7:
			if extension.PrimarySHA256 != zero || extension.SecondarySHA256 != zero {
				return newControlSealError("CSE3002", "memfd extension is not zero")
			}
		case 1:
			if extension.PrimarySHA256 != record.ProcBindingSHA256 ||
				extension.SecondarySHA256 != zero {
				return newControlSealError("CSE3002", "proc extension drifted")
			}
		case 2, 8:
			if extension.PrimarySHA256 != record.ProcTransferChannelPairSHA256 ||
				extension.SecondarySHA256 != zero {
				return newControlSealError("CSE3002", "channel extension drifted")
			}
		case 4:
			if controlSealDigestIsZero(extension.PrimarySHA256) ||
				extension.SecondarySHA256 != zero {
				return newControlSealError("CSE3002", "candidate ELF extension drifted")
			}
		case 5:
			if controlSealDigestIsZero(extension.PrimarySHA256) ||
				controlSealDigestIsZero(extension.SecondarySHA256) {
				return newControlSealError("CSE3002", "link-evidence extension drifted")
			}
		}
	}
	return nil
}

// BoundProcDirectoryDigestV1 recomputes the exact C11 row-1 binding.
func (record ControlSealBootstrapResourceReceiptV1) BoundProcDirectoryDigestV1(
	row ControlSealBootstrapDescriptorRowV1,
) ([32]byte, error) {
	if controlSealDigestIsZero(record.AttemptBindingSHA256) ||
		controlSealDigestIsZero(record.ExecutionGenerationID) ||
		controlSealDigestIsZero(record.CandidateIdentitySHA256) ||
		record.CandidateTGID == 0 || record.CandidateStarttime == 0 ||
		record.ProcFSMagic != 0x9fa0 || record.ProcMountNamespaceDev == 0 ||
		record.ProcMountNamespaceIno == 0 || row.Ordinal != 1 ||
		row.StDev != record.ProcDirectoryStDev || row.StIno != record.ProcDirectoryStIno ||
		row.StMode != record.ProcDirectoryStMode || row.StUID != record.ProcDirectoryStUID ||
		row.StGID != record.ProcDirectoryStGID || row.StNlink != record.ProcDirectoryStNlink {
		return [32]byte{}, newControlSealError("CSE3002", "bound proc-directory inputs drifted")
	}
	row.ObjectIdentitySHA256 = [32]byte{}
	var tgidRaw [4]byte
	var starttimeRaw [8]byte
	var procMagicRaw [8]byte
	var namespaceDevRaw [8]byte
	var namespaceInoRaw [8]byte
	binary.LittleEndian.PutUint32(tgidRaw[:], record.CandidateTGID)
	binary.LittleEndian.PutUint64(starttimeRaw[:], record.CandidateStarttime)
	binary.LittleEndian.PutUint64(procMagicRaw[:], record.ProcFSMagic)
	binary.LittleEndian.PutUint64(namespaceDevRaw[:], record.ProcMountNamespaceDev)
	binary.LittleEndian.PutUint64(namespaceInoRaw[:], record.ProcMountNamespaceIno)
	return controlSealDigest(
		"tetra.control-seal.bound-proc-directory.v1\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		record.CandidateIdentitySHA256[:],
		tgidRaw[:],
		starttimeRaw[:],
		procMagicRaw[:],
		namespaceDevRaw[:],
		namespaceInoRaw[:],
		row.marshalUnchecked(),
	), nil
}

// ProcTransferChannelPairDigestV1 recomputes the exact C11 direct socketpair
// binding from kernel-observed endpoint facts.
func (record ControlSealBootstrapResourceReceiptV1) ProcTransferChannelPairDigestV1() ([32]byte, error) {
	if controlSealDigestIsZero(record.AttemptBindingSHA256) ||
		controlSealDigestIsZero(record.ExecutionGenerationID) ||
		record.CandidateSocketCookie == 0 || record.WorkerSocketCookie == 0 ||
		record.CandidateSocketCookie == record.WorkerSocketCookie ||
		record.CandidateSocketStDev == 0 || record.CandidateSocketStIno == 0 ||
		record.WorkerSocketStDev == 0 || record.WorkerSocketStIno == 0 ||
		record.SocketDomain != 1 || record.SocketType != 5 || record.SocketProtocol != 0 ||
		record.CandidatePasscred != 1 || record.WorkerPasscred != 1 ||
		record.ControllerPID == 0 || record.ControllerTID == 0 {
		return [32]byte{}, newControlSealError("CSE3002", "proc channel-pair inputs drifted")
	}
	var scalars [72]byte
	binary.LittleEndian.PutUint64(scalars[0:8], record.CandidateSocketCookie)
	binary.LittleEndian.PutUint64(scalars[8:16], record.WorkerSocketCookie)
	binary.LittleEndian.PutUint64(scalars[16:24], record.CandidateSocketStDev)
	binary.LittleEndian.PutUint64(scalars[24:32], record.CandidateSocketStIno)
	binary.LittleEndian.PutUint64(scalars[32:40], record.WorkerSocketStDev)
	binary.LittleEndian.PutUint64(scalars[40:48], record.WorkerSocketStIno)
	binary.LittleEndian.PutUint32(scalars[48:52], record.SocketDomain)
	binary.LittleEndian.PutUint32(scalars[52:56], record.SocketType)
	binary.LittleEndian.PutUint32(scalars[56:60], record.SocketProtocol)
	binary.LittleEndian.PutUint32(scalars[60:64], record.CandidatePasscred)
	binary.LittleEndian.PutUint32(scalars[64:68], record.WorkerPasscred)
	binary.LittleEndian.PutUint32(scalars[68:72], record.ControllerPID)
	var tidRaw [4]byte
	binary.LittleEndian.PutUint32(tidRaw[:], record.ControllerTID)
	return controlSealDigest(
		"tetra.control-seal.proc-channel-pair.v1\x00",
		record.AttemptBindingSHA256[:],
		record.ExecutionGenerationID[:],
		scalars[:],
		tidRaw[:],
	), nil
}

func (record ControlSealBootstrapResourceReceiptV1) MarshalBinary() ([]byte, error) {
	if err := record.validateScalars(); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealBootstrapResourceReceiptBytesV1)
	copy(wire[0:8], "T4CSRES1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealBootstrapResourceReceiptBytesV1)
	binary.LittleEndian.PutUint32(wire[16:20], 63)
	binary.LittleEndian.PutUint32(wire[20:24], ControlSealDescriptorRowCountV1)
	binary.LittleEndian.PutUint32(wire[24:28], ControlSealBootstrapRawObjectCountV1)
	binary.LittleEndian.PutUint32(wire[28:32], ControlSealDescriptorRowCountV1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{32, record.AttemptBindingSHA256},
		{64, record.ExecutionGenerationID},
		{96, record.CaptureReadyAcceptedSHA256},
		{128, record.BootstrapEnvelopeSHA256},
		{160, record.DescriptorTableSHA256},
		{192, record.ProcBindingSHA256},
		{224, record.ProcTransferChannelPairSHA256},
		{256, record.ControllerIdentitySHA256},
		{288, record.CandidateIdentitySHA256},
	} {
		putControlSealDigest(wire, item.offset, item.value)
	}
	for _, item := range []struct {
		offset int
		value  uint64
	}{
		{320, record.ReadyAcceptedSentMonotonicNS},
		{328, record.ResourceCreationStartedMonotonicNS},
		{336, record.EnvelopeFrozenMonotonicNS},
		{368, record.CandidateStarttime},
		{376, record.ProcFSMagic},
		{384, record.ProcMountNamespaceDev},
		{392, record.ProcMountNamespaceIno},
		{400, record.ProcDirectoryStDev},
		{408, record.ProcDirectoryStIno},
		{432, record.CandidateSocketCookie},
		{440, record.WorkerSocketCookie},
		{448, record.CandidateSocketStDev},
		{456, record.CandidateSocketStIno},
		{464, record.WorkerSocketStDev},
		{472, record.WorkerSocketStIno},
	} {
		binary.LittleEndian.PutUint64(wire[item.offset:item.offset+8], item.value)
	}
	for _, item := range []struct {
		offset int
		value  uint32
	}{
		{344, record.PreReadySensitiveObjectCount},
		{348, record.PreReadySensitiveRightCount},
		{352, record.ControllerPID},
		{356, record.ControllerTID},
		{360, record.CandidateTGID},
		{364, record.ReservedZero},
		{416, record.ProcDirectoryStMode},
		{420, record.ProcDirectoryStUID},
		{424, record.ProcDirectoryStGID},
		{428, record.ProcDirectoryStNlink},
		{480, record.SocketDomain},
		{484, record.SocketType},
		{488, record.SocketProtocol},
		{492, record.CandidatePasscred},
		{496, record.WorkerPasscred},
		{500, record.ClassFlags},
	} {
		binary.LittleEndian.PutUint32(wire[item.offset:item.offset+4], item.value)
	}
	for index, value := range record.OrderedRawObjectCreationMonotonicNS {
		binary.LittleEndian.PutUint64(wire[504+index*8:512+index*8], value)
	}
	for index, extension := range record.ObjectExtensions {
		copy(
			wire[568+index*ControlSealBootstrapObjectExtensionBytesV1:568+(index+1)*ControlSealBootstrapObjectExtensionBytesV1],
			extension.marshalUnchecked(),
		)
	}
	return wire, nil
}

func ParseControlSealBootstrapResourceReceiptV1(
	wire []byte,
) (ControlSealBootstrapResourceReceiptV1, error) {
	if len(wire) != ControlSealBootstrapResourceReceiptBytesV1 ||
		string(wire[0:8]) != "T4CSRES1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealBootstrapResourceReceiptBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 63 ||
		binary.LittleEndian.Uint32(wire[20:24]) != ControlSealDescriptorRowCountV1 ||
		binary.LittleEndian.Uint32(wire[24:28]) != ControlSealBootstrapRawObjectCountV1 ||
		binary.LittleEndian.Uint32(wire[28:32]) != ControlSealDescriptorRowCountV1 ||
		!allZeroV3(wire[1288:1536]) {
		return ControlSealBootstrapResourceReceiptV1{}, newControlSealError(
			"CSE3002", "bootstrap resource receipt fixed bytes mismatch",
		)
	}
	record := ControlSealBootstrapResourceReceiptV1{
		AttemptBindingSHA256:               controlSealDigestAt(wire, 32),
		ExecutionGenerationID:              controlSealDigestAt(wire, 64),
		CaptureReadyAcceptedSHA256:         controlSealDigestAt(wire, 96),
		BootstrapEnvelopeSHA256:            controlSealDigestAt(wire, 128),
		DescriptorTableSHA256:              controlSealDigestAt(wire, 160),
		ProcBindingSHA256:                  controlSealDigestAt(wire, 192),
		ProcTransferChannelPairSHA256:      controlSealDigestAt(wire, 224),
		ControllerIdentitySHA256:           controlSealDigestAt(wire, 256),
		CandidateIdentitySHA256:            controlSealDigestAt(wire, 288),
		ReadyAcceptedSentMonotonicNS:       binary.LittleEndian.Uint64(wire[320:328]),
		ResourceCreationStartedMonotonicNS: binary.LittleEndian.Uint64(wire[328:336]),
		EnvelopeFrozenMonotonicNS:          binary.LittleEndian.Uint64(wire[336:344]),
		PreReadySensitiveObjectCount:       binary.LittleEndian.Uint32(wire[344:348]),
		PreReadySensitiveRightCount:        binary.LittleEndian.Uint32(wire[348:352]),
		ControllerPID:                      binary.LittleEndian.Uint32(wire[352:356]),
		ControllerTID:                      binary.LittleEndian.Uint32(wire[356:360]),
		CandidateTGID:                      binary.LittleEndian.Uint32(wire[360:364]),
		ReservedZero:                       binary.LittleEndian.Uint32(wire[364:368]),
		CandidateStarttime:                 binary.LittleEndian.Uint64(wire[368:376]),
		ProcFSMagic:                        binary.LittleEndian.Uint64(wire[376:384]),
		ProcMountNamespaceDev:              binary.LittleEndian.Uint64(wire[384:392]),
		ProcMountNamespaceIno:              binary.LittleEndian.Uint64(wire[392:400]),
		ProcDirectoryStDev:                 binary.LittleEndian.Uint64(wire[400:408]),
		ProcDirectoryStIno:                 binary.LittleEndian.Uint64(wire[408:416]),
		ProcDirectoryStMode:                binary.LittleEndian.Uint32(wire[416:420]),
		ProcDirectoryStUID:                 binary.LittleEndian.Uint32(wire[420:424]),
		ProcDirectoryStGID:                 binary.LittleEndian.Uint32(wire[424:428]),
		ProcDirectoryStNlink:               binary.LittleEndian.Uint32(wire[428:432]),
		CandidateSocketCookie:              binary.LittleEndian.Uint64(wire[432:440]),
		WorkerSocketCookie:                 binary.LittleEndian.Uint64(wire[440:448]),
		CandidateSocketStDev:               binary.LittleEndian.Uint64(wire[448:456]),
		CandidateSocketStIno:               binary.LittleEndian.Uint64(wire[456:464]),
		WorkerSocketStDev:                  binary.LittleEndian.Uint64(wire[464:472]),
		WorkerSocketStIno:                  binary.LittleEndian.Uint64(wire[472:480]),
		SocketDomain:                       binary.LittleEndian.Uint32(wire[480:484]),
		SocketType:                         binary.LittleEndian.Uint32(wire[484:488]),
		SocketProtocol:                     binary.LittleEndian.Uint32(wire[488:492]),
		CandidatePasscred:                  binary.LittleEndian.Uint32(wire[492:496]),
		WorkerPasscred:                     binary.LittleEndian.Uint32(wire[496:500]),
		ClassFlags:                         binary.LittleEndian.Uint32(wire[500:504]),
	}
	for index := range record.OrderedRawObjectCreationMonotonicNS {
		record.OrderedRawObjectCreationMonotonicNS[index] =
			binary.LittleEndian.Uint64(wire[504+index*8 : 512+index*8])
	}
	for index := range record.ObjectExtensions {
		record.ObjectExtensions[index] = parseControlSealBootstrapObjectExtensionV1(
			wire[568+index*ControlSealBootstrapObjectExtensionBytesV1 : 568+(index+1)*ControlSealBootstrapObjectExtensionBytesV1],
		)
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return ControlSealBootstrapResourceReceiptV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return ControlSealBootstrapResourceReceiptV1{}, newControlSealError(
			"CSE3002", "bootstrap resource receipt is not canonical",
		)
	}
	return record, nil
}

func (record ControlSealBootstrapResourceReceiptV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest(
		"tetra.control-seal.bootstrap-resource-receipt.v1\x00", wire,
	), nil
}

// ValidateControlSealBootstrapResourceClosureV1 independently replays the
// proc binding, channel pair, nine fixed extensions, all object identities,
// descriptor table, and unchanged 2,048-byte envelope.
func ValidateControlSealBootstrapResourceClosureV1(
	receipt ControlSealBootstrapResourceReceiptV1,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	candidateELFSHA256 [32]byte,
	rtmLinkEvidenceSHA256 [32]byte,
) error {
	if err := receipt.validateScalars(); err != nil {
		return err
	}
	if err := envelope.validate(); err != nil {
		return err
	}
	if receipt.AttemptBindingSHA256 != envelope.AttemptBindingSHA256 ||
		receipt.ExecutionGenerationID != envelope.ExecutionGenerationID ||
		receipt.ControllerIdentitySHA256 != envelope.ControllerIdentitySHA256 ||
		receipt.CandidateIdentitySHA256 != envelope.CandidateIdentitySHA256 ||
		receipt.DescriptorTableSHA256 != envelope.DescriptorTableSHA256 ||
		receipt.ControllerPID != envelope.ControllerPID ||
		receipt.ControllerTID != envelope.ControllerTID ||
		receipt.ProcDirectoryStDev != envelope.Rows[1].StDev ||
		receipt.ProcDirectoryStIno != envelope.Rows[1].StIno ||
		receipt.ProcDirectoryStMode != envelope.Rows[1].StMode ||
		receipt.ProcDirectoryStUID != envelope.Rows[1].StUID ||
		receipt.ProcDirectoryStGID != envelope.Rows[1].StGID ||
		receipt.ProcDirectoryStNlink != envelope.Rows[1].StNlink ||
		receipt.CandidateSocketStDev != envelope.Rows[2].StDev ||
		receipt.CandidateSocketStIno != envelope.Rows[2].StIno ||
		receipt.WorkerSocketStDev != envelope.Rows[8].StDev ||
		receipt.WorkerSocketStIno != envelope.Rows[8].StIno {
		return newControlSealError("CSE3002", "bootstrap resource receipt differs from envelope")
	}
	procBinding, err := receipt.BoundProcDirectoryDigestV1(envelope.Rows[1])
	if err != nil || procBinding != receipt.ProcBindingSHA256 {
		return newControlSealError("CSE3002", "bound proc-directory digest mismatch")
	}
	channelPair, err := receipt.ProcTransferChannelPairDigestV1()
	if err != nil || channelPair != receipt.ProcTransferChannelPairSHA256 {
		return newControlSealError("CSE3002", "proc channel-pair digest mismatch")
	}
	wantExtensions := CanonicalControlSealBootstrapObjectExtensionsV1(
		procBinding,
		channelPair,
		candidateELFSHA256,
		rtmLinkEvidenceSHA256,
		envelope.CaptureContractSHA256,
	)
	if receipt.ObjectExtensions != wantExtensions {
		return newControlSealError("CSE3002", "bootstrap object extension closure mismatch")
	}
	for index, row := range envelope.Rows {
		identity, identityErr := ControlSealBootstrapObjectIdentityDigestV1(
			envelope.AttemptBindingSHA256,
			envelope.ExecutionGenerationID,
			row,
			receipt.ObjectExtensions[index],
		)
		if identityErr != nil || identity != row.ObjectIdentitySHA256 {
			return newControlSealError(
				"CSE3002", fmt.Sprintf("bootstrap object identity %d mismatch", index),
			)
		}
	}
	if envelope.DescriptorTableDigestV1() != receipt.DescriptorTableSHA256 {
		return newControlSealError("CSE3002", "bootstrap descriptor table replay mismatch")
	}
	envelopeSHA256, err := envelope.DigestV1()
	if err != nil || envelopeSHA256 != receipt.BootstrapEnvelopeSHA256 {
		return newControlSealError("CSE3002", "bootstrap envelope replay mismatch")
	}
	return nil
}

type ControlSealBootstrapPrepareAckV1 struct {
	EndpointRole         uint32
	AttemptBindingSHA256 [32]byte
	EnvelopeSHA256       [32]byte
	AdoptedSubsetSHA256  [32]byte
}

func (record ControlSealBootstrapPrepareAckV1) MarshalBinary() ([]byte, error) {
	if record.EndpointRole != 1 && record.EndpointRole != 2 {
		return nil, newControlSealError("CSE3002", "prepare ACK endpoint role mismatch")
	}
	if err := requireControlSealDigests("CSE3002", record.AttemptBindingSHA256,
		record.EnvelopeSHA256, record.AdoptedSubsetSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealPrepareAckBytesV1)
	copy(wire[:8], "T4CSACK1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 128)
	binary.LittleEndian.PutUint32(wire[16:20], record.EndpointRole)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	if record.EndpointRole == 1 {
		binary.LittleEndian.PutUint32(wire[24:28], 3)
		binary.LittleEndian.PutUint32(wire[28:32], 0)
	} else {
		binary.LittleEndian.PutUint32(wire[24:28], 6)
		binary.LittleEndian.PutUint32(wire[28:32], 3)
	}
	putControlSealDigest(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 64, record.EnvelopeSHA256)
	putControlSealDigest(wire, 96, record.AdoptedSubsetSHA256)
	return wire, nil
}

func ParseControlSealBootstrapPrepareAckV1(
	wire []byte,
) (ControlSealBootstrapPrepareAckV1, error) {
	if len(wire) != ControlSealPrepareAckBytesV1 ||
		string(wire[:8]) != "T4CSACK1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealPrepareAckBytesV1 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 {
		return ControlSealBootstrapPrepareAckV1{}, newControlSealError(
			"CSE3002", "bootstrap PREPARE ACK fixed bytes mismatch",
		)
	}
	record := ControlSealBootstrapPrepareAckV1{
		EndpointRole:         binary.LittleEndian.Uint32(wire[16:20]),
		AttemptBindingSHA256: controlSealDigestAt(wire, 32),
		EnvelopeSHA256:       controlSealDigestAt(wire, 64),
		AdoptedSubsetSHA256:  controlSealDigestAt(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return ControlSealBootstrapPrepareAckV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return ControlSealBootstrapPrepareAckV1{}, newControlSealError(
			"CSE3002", "bootstrap PREPARE ACK is not canonical",
		)
	}
	return record, nil
}

func (record ControlSealBootstrapPrepareAckV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.bootstrap-prepare-ack.v1\x00", wire), nil
}

type ControlSealBootstrapCommitV1 struct {
	AttemptBindingSHA256 [32]byte
	EnvelopeSHA256       [32]byte
	PrepareAckPairSHA256 [32]byte
}

func (record ControlSealBootstrapCommitV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests("CSE3002", record.AttemptBindingSHA256,
		record.EnvelopeSHA256, record.PrepareAckPairSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealCommitBytesV1)
	copy(wire[:8], "T4CSCMT1")
	for offset, value := range map[int]uint32{8: 1, 12: 128, 16: 1, 20: 3, 24: 3, 28: 6} {
		binary.LittleEndian.PutUint32(wire[offset:offset+4], value)
	}
	putControlSealDigest(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 64, record.EnvelopeSHA256)
	putControlSealDigest(wire, 96, record.PrepareAckPairSHA256)
	return wire, nil
}

func ParseControlSealBootstrapCommitV1(
	wire []byte,
) (ControlSealBootstrapCommitV1, error) {
	if len(wire) != ControlSealCommitBytesV1 ||
		string(wire[:8]) != "T4CSCMT1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealCommitBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 1 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 3 ||
		binary.LittleEndian.Uint32(wire[24:28]) != 3 ||
		binary.LittleEndian.Uint32(wire[28:32]) != 6 {
		return ControlSealBootstrapCommitV1{}, newControlSealError(
			"CSE3002", "bootstrap COMMIT fixed bytes mismatch",
		)
	}
	record := ControlSealBootstrapCommitV1{
		AttemptBindingSHA256: controlSealDigestAt(wire, 32),
		EnvelopeSHA256:       controlSealDigestAt(wire, 64),
		PrepareAckPairSHA256: controlSealDigestAt(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return ControlSealBootstrapCommitV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return ControlSealBootstrapCommitV1{}, newControlSealError(
			"CSE3002", "bootstrap COMMIT is not canonical",
		)
	}
	return record, nil
}

func (record ControlSealBootstrapCommitV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.bootstrap-commit.v1\x00", wire), nil
}

type CandidateControlCloseProofV1 struct {
	AttemptBindingSHA256    [32]byte
	FD3ChannelBindingSHA256 [32]byte
	BootstrapCommitSHA256   [32]byte
}

func (record CandidateControlCloseProofV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests("CSE3003", record.AttemptBindingSHA256,
		record.FD3ChannelBindingSHA256, record.BootstrapCommitSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealCandidateControlCloseBytesV1)
	copy(wire[:8], "T4CSCCL1")
	for offset, value := range map[int]uint32{8: 1, 12: 128, 16: 3, 20: 9} {
		binary.LittleEndian.PutUint32(wire[offset:offset+4], value)
	}
	binary.LittleEndian.PutUint64(wire[24:32], 1)
	putControlSealDigest(wire, 32, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 64, record.FD3ChannelBindingSHA256)
	putControlSealDigest(wire, 96, record.BootstrapCommitSHA256)
	return wire, nil
}

func ParseCandidateControlCloseProofV1(
	wire []byte,
) (CandidateControlCloseProofV1, error) {
	if len(wire) != ControlSealCandidateControlCloseBytesV1 ||
		string(wire[:8]) != "T4CSCCL1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealCandidateControlCloseBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 3 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 9 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 {
		return CandidateControlCloseProofV1{}, newControlSealError(
			"CSE3003", "candidate control-close proof fixed bytes mismatch",
		)
	}
	record := CandidateControlCloseProofV1{
		AttemptBindingSHA256:    controlSealDigestAt(wire, 32),
		FD3ChannelBindingSHA256: controlSealDigestAt(wire, 64),
		BootstrapCommitSHA256:   controlSealDigestAt(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CandidateControlCloseProofV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CandidateControlCloseProofV1{}, newControlSealError(
			"CSE3003", "candidate control-close proof is not canonical",
		)
	}
	return record, nil
}

func (record CandidateControlCloseProofV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.candidate-control-close.v1\x00", wire), nil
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
	binary.LittleEndian.PutUint32(wire[4:8], 512)
	binary.LittleEndian.PutUint32(wire[8:12], 7)
	binary.LittleEndian.PutUint32(wire[12:16], 7)
	putControlSealDigest(wire, 16, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 48, record.ExecutionGenerationID)
	putControlSealDigest(wire, 80, record.ProcBindingSHA256)
	putControlSealDigest(wire, 112, record.CandidateImageSHA256)
	putControlSealDigest(wire, 144, record.WorkerImageSHA256)
	binary.LittleEndian.PutUint32(wire[176:180], record.CandidateTGID)
	binary.LittleEndian.PutUint32(wire[180:184], record.WorkerTGID)
	binary.LittleEndian.PutUint64(wire[184:192], record.CandidateStarttime)
	for index, value := range record.OrderedFDIdentitySHA256 {
		putControlSealDigest(wire, 192+index*32, value)
	}
	putControlSealDigest(wire, 416, digest)
	putControlSealDigest(wire, 448, record.ChannelPairSHA256)
	putControlSealDigest(wire, 480, record.CandidateControlCloseProofSHA256)
	return wire
}

func (record CaptureFdTransferV1) ComputedTransferSHA256V1() [32]byte {
	return controlSealDigest(
		"tetra.control-seal.proc-fd-transfer.v1\x00",
		record.marshalWithTransferDigest([32]byte{}),
	)
}

func (record CaptureFdTransferV1) validate() error {
	digests := [][32]byte{
		record.AttemptBindingSHA256, record.ExecutionGenerationID, record.ProcBindingSHA256,
		record.CandidateImageSHA256, record.WorkerImageSHA256, record.TransferSHA256,
		record.ChannelPairSHA256, record.CandidateControlCloseProofSHA256,
	}
	for _, digest := range record.OrderedFDIdentitySHA256 {
		digests = append(digests, digest)
	}
	if err := requireControlSealDigests("CSE3003", digests...); err != nil {
		return err
	}
	if record.CandidateTGID == 0 || record.WorkerTGID == 0 ||
		record.CandidateTGID == record.WorkerTGID || record.CandidateStarttime == 0 ||
		record.TransferSHA256 != record.ComputedTransferSHA256V1() {
		return newControlSealError("CSE3003", "proc transfer identity or self digest mismatch")
	}
	seen := map[[32]byte]struct{}{}
	for _, digest := range record.OrderedFDIdentitySHA256 {
		if _, duplicate := seen[digest]; duplicate {
			return newControlSealError("CSE3003", "delegated descriptor identity is duplicated")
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
	if len(wire) != 512 || binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
		binary.LittleEndian.Uint32(
			wire[4:8],
		) != 512 || binary.LittleEndian.Uint32(wire[8:12]) != 7 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 7 {
		return CaptureFdTransferV1{}, newControlSealError(
			"CSE3003",
			"proc transfer fixed bytes mismatch",
		)
	}
	record := CaptureFdTransferV1{
		AttemptBindingSHA256: controlSealDigestAt(
			wire,
			16,
		), ExecutionGenerationID: controlSealDigestAt(wire, 48),
		ProcBindingSHA256: controlSealDigestAt(
			wire,
			80,
		), CandidateImageSHA256: controlSealDigestAt(wire, 112),
		WorkerImageSHA256: controlSealDigestAt(
			wire,
			144,
		), CandidateTGID: binary.LittleEndian.Uint32(wire[176:180]),
		WorkerTGID: binary.LittleEndian.Uint32(
			wire[180:184],
		), CandidateStarttime: binary.LittleEndian.Uint64(wire[184:192]),
		TransferSHA256: controlSealDigestAt(
			wire,
			416,
		), ChannelPairSHA256: controlSealDigestAt(wire, 448),
		CandidateControlCloseProofSHA256: controlSealDigestAt(wire, 480),
	}
	for index := range record.OrderedFDIdentitySHA256 {
		record.OrderedFDIdentitySHA256[index] = controlSealDigestAt(wire, 192+index*32)
	}
	if err := record.validate(); err != nil {
		return CaptureFdTransferV1{}, err
	}
	canonical, _ := record.MarshalBinary()
	if !bytes.Equal(wire, canonical) {
		return CaptureFdTransferV1{}, newControlSealError(
			"CSE3003",
			"proc transfer is not canonical",
		)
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
	if err := requireControlSealDigests("CSE3003", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.CandidateIdentitySHA256, record.TransferSHA256,
		record.DelegatedTableSHA256, record.OrderedSourceIdentitySetSHA256,
		record.CloseCallsiteSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealSourceCloseBytesV1)
	copy(wire[:8], "T4CSCLS1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 256)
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
		putControlSealDigest(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 1)
	return wire, nil
}

func ParseCandidateProcSourceCloseV1(
	wire []byte,
) (CandidateProcSourceCloseV1, error) {
	if len(wire) != ControlSealSourceCloseBytesV1 ||
		string(wire[:8]) != "T4CSCLS1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealSourceCloseBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 7 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 0x7f ||
		binary.LittleEndian.Uint64(wire[248:256]) != 1 {
		return CandidateProcSourceCloseV1{}, newControlSealError(
			"CSE3006", "candidate proc-source close fixed bytes mismatch",
		)
	}
	record := CandidateProcSourceCloseV1{
		AttemptBindingSHA256:           controlSealDigestAt(wire, 24),
		ExecutionGenerationID:          controlSealDigestAt(wire, 56),
		CandidateIdentitySHA256:        controlSealDigestAt(wire, 88),
		TransferSHA256:                 controlSealDigestAt(wire, 120),
		DelegatedTableSHA256:           controlSealDigestAt(wire, 152),
		OrderedSourceIdentitySetSHA256: controlSealDigestAt(wire, 184),
		CloseCallsiteSHA256:            controlSealDigestAt(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CandidateProcSourceCloseV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CandidateProcSourceCloseV1{}, newControlSealError(
			"CSE3006", "candidate proc-source close is not canonical",
		)
	}
	return record, nil
}

func (record CandidateProcSourceCloseV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.proc-source-close.v1\x00", wire), nil
}

type CaptureFdAdoptionAckV2 struct {
	AttemptBindingSHA256   [32]byte
	ProcExchangeRootSHA256 [32]byte
	WorkerFilterSHA256     [32]byte
}

func (record CaptureFdAdoptionAckV2) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests("CSE3004", record.AttemptBindingSHA256,
		record.ProcExchangeRootSHA256, record.WorkerFilterSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealAdoptionAckBytesV2)
	binary.LittleEndian.PutUint32(wire[0:4], 2)
	binary.LittleEndian.PutUint32(wire[4:8], 128)
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 7)
	putControlSealDigest(wire, 16, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 48, record.ProcExchangeRootSHA256)
	putControlSealDigest(wire, 80, record.WorkerFilterSHA256)
	return wire, nil
}

func ParseCaptureFdAdoptionAckV2(wire []byte) (CaptureFdAdoptionAckV2, error) {
	if len(wire) != ControlSealAdoptionAckBytesV2 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 2 ||
		binary.LittleEndian.Uint32(wire[4:8]) != ControlSealAdoptionAckBytesV2 ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 7 ||
		!allZeroV3(wire[112:128]) {
		return CaptureFdAdoptionAckV2{}, newControlSealError(
			"CSE3004", "proc adoption ACK fixed bytes mismatch",
		)
	}
	record := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   controlSealDigestAt(wire, 16),
		ProcExchangeRootSHA256: controlSealDigestAt(wire, 48),
		WorkerFilterSHA256:     controlSealDigestAt(wire, 80),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CaptureFdAdoptionAckV2{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CaptureFdAdoptionAckV2{}, newControlSealError(
			"CSE3004", "proc adoption ACK is not canonical",
		)
	}
	return record, nil
}

func (record CaptureFdAdoptionAckV2) DigestV2() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.proc-adoption-ack.v2\x00", wire), nil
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
	if err := requireControlSealDigests("CSE3004", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.WorkerIdentitySHA256, record.ProcExchangeRootSHA256,
		record.AdoptionAckV2SHA256, record.WorkerFilterSHA256, record.ChannelCloseProofSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealWorkerProcReadyBytesV1)
	copy(wire[:8], "T4CSWPR1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 256)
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
		putControlSealDigest(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 0x7f)
	return wire, nil
}

func ParseWorkerProcReadyV1(wire []byte) (WorkerProcReadyV1, error) {
	if len(wire) != ControlSealWorkerProcReadyBytesV1 ||
		string(wire[:8]) != "T4CSWPR1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealWorkerProcReadyBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[248:256]) != 0x7f {
		return WorkerProcReadyV1{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV1 fixed bytes mismatch",
		)
	}
	record := WorkerProcReadyV1{
		AttemptBindingSHA256:    controlSealDigestAt(wire, 24),
		ExecutionGenerationID:   controlSealDigestAt(wire, 56),
		WorkerIdentitySHA256:    controlSealDigestAt(wire, 88),
		ProcExchangeRootSHA256:  controlSealDigestAt(wire, 120),
		AdoptionAckV2SHA256:     controlSealDigestAt(wire, 152),
		WorkerFilterSHA256:      controlSealDigestAt(wire, 184),
		ChannelCloseProofSHA256: controlSealDigestAt(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return WorkerProcReadyV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return WorkerProcReadyV1{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV1 is not canonical",
		)
	}
	return record, nil
}

func (record WorkerProcReadyV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.worker-proc-ready.v1\x00", wire), nil
}

// WorkerProcReadyV2 is the exact C16 worker-to-controller readiness packet.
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
	if err := requireControlSealDigests(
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
		putControlSealDigest(wire, item.offset, item.value)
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
		return WorkerProcReadyV2{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV2 fixed bytes mismatch",
		)
	}
	record := WorkerProcReadyV2{
		AttemptBindingSHA256:    controlSealDigestAt(wire, 24),
		ExecutionGenerationID:   controlSealDigestAt(wire, 56),
		WorkerIdentitySHA256:    controlSealDigestAt(wire, 88),
		ProcExchangeRootSHA256:  controlSealDigestAt(wire, 120),
		AdoptionAckV2SHA256:     controlSealDigestAt(wire, 152),
		ProcTransferSHA256:      controlSealDigestAt(wire, 184),
		ChannelCloseProofSHA256: controlSealDigestAt(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return WorkerProcReadyV2{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return WorkerProcReadyV2{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV2 is not canonical",
		)
	}
	return record, nil
}

func (record WorkerProcReadyV2) DigestV2() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.worker-proc-ready.v2\x00", wire), nil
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
	if err := requireControlSealDigests(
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
		return nil, newControlSealError("CSE3005", "capture deadline is zero")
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
		putControlSealDigest(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[448:456], record.CaptureDeadlineMonotonicNS)
	binary.LittleEndian.PutUint64(wire[456:464], 1)
	return wire, nil
}

func ParseCaptureWorkerStartV3(wire []byte) (CaptureWorkerStartV3, error) {
	if len(wire) != 512 || string(wire[:8]) != "T4CSACT3" ||
		binary.LittleEndian.Uint32(
			wire[8:12],
		) != 3 || binary.LittleEndian.Uint32(wire[12:16]) != 512 ||
		binary.LittleEndian.Uint32(
			wire[16:20],
		) != 0x0f || binary.LittleEndian.Uint32(wire[20:24]) != 7 ||
		binary.LittleEndian.Uint32(
			wire[24:28],
		) != 2 || binary.LittleEndian.Uint32(wire[28:32]) != 11 ||
		binary.LittleEndian.Uint64(wire[456:464]) != 1 || !allZeroV3(wire[496:512]) {
		return CaptureWorkerStartV3{}, newControlSealError(
			"CSE3005",
			"worker activation fixed bytes mismatch",
		)
	}
	record := CaptureWorkerStartV3{
		AttemptBindingSHA256: controlSealDigestAt(
			wire,
			32,
		), ExecutionGenerationID: controlSealDigestAt(wire, 64),
		CandidateIdentitySHA256: controlSealDigestAt(
			wire,
			96,
		), WorkerProcReadySHA256: controlSealDigestAt(wire, 128),
		ControllerIdentitySHA256: controlSealDigestAt(
			wire,
			160,
		), TraceReceiptPairSHA256: controlSealDigestAt(wire, 192),
		BootstrapEnvelopeSHA256: controlSealDigestAt(
			wire,
			224,
		), BootstrapCommitSHA256: controlSealDigestAt(wire, 256),
		ProcBindingSHA256: controlSealDigestAt(
			wire,
			288,
		), ProcTransferSHA256: controlSealDigestAt(wire, 320),
		ProcAdoptionAckSHA256: controlSealDigestAt(
			wire,
			352,
		), StopObservationSHA256: controlSealDigestAt(wire, 384),
		CaptureContractSHA256: controlSealDigestAt(
			wire,
			416,
		), CaptureDeadlineMonotonicNS: binary.LittleEndian.Uint64(wire[448:456]),
		SnapshotContainerAuthorityBindingSHA256: controlSealDigestAt(wire, 464),
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		if err != nil {
			return CaptureWorkerStartV3{}, err
		}
		return CaptureWorkerStartV3{}, newControlSealError(
			"CSE3005",
			"worker activation is not canonical",
		)
	}
	return record, nil
}

func (record CaptureWorkerStartV3) DigestV3() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.capture-worker-start.v3\x00", wire), nil
}

// MemrtControlSealReceiptV1 is the exact 160-byte runtime terminal receipt.
type MemrtControlSealReceiptV1 struct {
	LifecycleGeneration uint64
	RootGeneration      uint64
	TerminalControl     uint64
	ControlBase         uint64
	Sequence            uint64
	ControlSHA256       [32]byte
	EvidenceSHA256      [32]byte
	PlanExtentSHA256    [32]byte
}

func (record MemrtControlSealReceiptV1) MarshalBinary() ([]byte, error) {
	if record.LifecycleGeneration != 1 || record.RootGeneration != 1 ||
		record.TerminalControl != 0x0000_0000_0001_000c ||
		record.ControlBase == 0 || record.ControlBase%4096 != 0 ||
		record.Sequence == 0 || record.Sequence&1 != 0 {
		return nil, newControlSealError("CSE3001", "memrt terminal receipt scalar mismatch")
	}
	if err := requireControlSealDigests("CSE3001", record.ControlSHA256,
		record.EvidenceSHA256, record.PlanExtentSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealMemrtReceiptBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], 160)
	binary.LittleEndian.PutUint64(wire[8:16], record.LifecycleGeneration)
	binary.LittleEndian.PutUint64(wire[16:24], record.RootGeneration)
	binary.LittleEndian.PutUint64(wire[24:32], record.TerminalControl)
	binary.LittleEndian.PutUint64(wire[32:40], record.ControlBase)
	binary.LittleEndian.PutUint64(wire[40:48], 4096)
	binary.LittleEndian.PutUint32(wire[48:52], ControlSealRequiredSealsV1)
	binary.LittleEndian.PutUint64(wire[56:64], record.Sequence)
	putControlSealDigest(wire, 64, record.ControlSHA256)
	putControlSealDigest(wire, 96, record.EvidenceSHA256)
	putControlSealDigest(wire, 128, record.PlanExtentSHA256)
	return wire, nil
}

func ParseMemrtControlSealReceiptV1(wire []byte) (MemrtControlSealReceiptV1, error) {
	if len(wire) != 160 || binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
		binary.LittleEndian.Uint32(
			wire[4:8],
		) != 160 || binary.LittleEndian.Uint64(wire[40:48]) != 4096 ||
		binary.LittleEndian.Uint32(wire[48:52]) != ControlSealRequiredSealsV1 ||
		binary.LittleEndian.Uint32(wire[52:56]) != 0 {
		return MemrtControlSealReceiptV1{}, newControlSealError(
			"CSE3001",
			"memrt terminal receipt fixed bytes mismatch",
		)
	}
	record := MemrtControlSealReceiptV1{
		LifecycleGeneration: binary.LittleEndian.Uint64(wire[8:16]),
		RootGeneration:      binary.LittleEndian.Uint64(wire[16:24]),
		TerminalControl:     binary.LittleEndian.Uint64(wire[24:32]),
		ControlBase:         binary.LittleEndian.Uint64(wire[32:40]),
		Sequence:            binary.LittleEndian.Uint64(wire[56:64]),
		ControlSHA256: controlSealDigestAt(
			wire,
			64,
		), EvidenceSHA256: controlSealDigestAt(wire, 96),
		PlanExtentSHA256: controlSealDigestAt(wire, 128),
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		if err != nil {
			return MemrtControlSealReceiptV1{}, err
		}
		return MemrtControlSealReceiptV1{}, newControlSealError(
			"CSE3001",
			"memrt terminal receipt is not canonical",
		)
	}
	return record, nil
}

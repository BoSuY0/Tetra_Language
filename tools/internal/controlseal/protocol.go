package controlseal

import (
	"errors"
	"fmt"
)

const (
	MessagePeek        = uint32(0x00000002)
	MessageCtrunc      = uint32(0x00000008)
	MessageCmsgCloexec = uint32(0x40000000)
)

// Error carries one stable CSE3 failure class.
type Error struct {
	Code   string
	Detail string
}

func (err *Error) Error() string {
	if err == nil {
		return ""
	}
	return err.Code + ": " + err.Detail
}

func failure(code, format string, values ...any) error {
	return &Error{Code: code, Detail: fmt.Sprintf(format, values...)}
}

// FailureCode extracts a stable code without parsing diagnostic text.
func FailureCode(err error) string {
	var typed *Error
	if errors.As(err, &typed) {
		return typed.Code
	}
	return ""
}

type PeerIdentity struct {
	PID uint32
	UID uint32
	GID uint32
}

type PacketObservation struct {
	PayloadBytes uint64
	RightsCount  uint32
	Credentials  []PeerIdentity
	ReceiveFlags uint32
	MessageFlags uint32
}

// ValidateCredentialledPacket requires one consumed packet, one kernel
// credential, exact rights cardinality, and close-on-exec rights adoption.
func ValidateCredentialledPacket(
	observation PacketObservation,
	want PeerIdentity,
	payloadBytes uint64,
	rightsCount uint32,
) error {
	if want.PID == 0 ||
		observation.PayloadBytes != payloadBytes ||
		observation.RightsCount != rightsCount ||
		len(observation.Credentials) != 1 ||
		observation.Credentials[0] != want ||
		observation.ReceiveFlags != MessageCmsgCloexec ||
		observation.MessageFlags != 0 {
		return failure("CSE3003", "credentialled packet shape or kernel identity mismatch")
	}
	return nil
}

type CapabilityRowV3 struct {
	Ordinal   uint32
	Recipient uint32
	TargetFD  uint32
	Role      uint32
	Access    uint32
	Flags     uint32
}

// CanonicalCapabilityTableV3 is an independent copy of the frozen controller
// transaction matrix. The compiler and the evidence tool do not share a
// generated capability table.
func CanonicalCapabilityTableV3() []CapabilityRowV3 {
	return []CapabilityRowV3{
		{Ordinal: 0, Recipient: 1, TargetFD: 198, Role: 1, Access: 1, Flags: 285},
		{Ordinal: 1, Recipient: 1, TargetFD: 197, Role: 2, Access: 2, Flags: 16},
		{Ordinal: 2, Recipient: 1, TargetFD: 196, Role: 3, Access: 6, Flags: 240},
		{Ordinal: 3, Recipient: 2, TargetFD: 192, Role: 4, Access: 3, Flags: 31},
		{Ordinal: 4, Recipient: 2, TargetFD: 193, Role: 5, Access: 4, Flags: 20},
		{Ordinal: 5, Recipient: 2, TargetFD: 194, Role: 6, Access: 4, Flags: 20},
		{Ordinal: 6, Recipient: 2, TargetFD: 197, Role: 7, Access: 5, Flags: 284},
		{Ordinal: 7, Recipient: 2, TargetFD: 198, Role: 8, Access: 5, Flags: 284},
		{Ordinal: 8, Recipient: 2, TargetFD: 199, Role: 9, Access: 7, Flags: 240},
	}
}

func ValidateCapabilityTableV3(rows []CapabilityRowV3) error {
	want := CanonicalCapabilityTableV3()
	if len(rows) != len(want) {
		return failure("CSE3002", "capability count = %d, want %d", len(rows), len(want))
	}
	targets := make(map[uint32]map[uint32]struct{}, 2)
	for index, row := range rows {
		if row != want[index] {
			return failure("CSE3002", "capability row %d drifted", index)
		}
		if targets[row.Recipient] == nil {
			targets[row.Recipient] = make(map[uint32]struct{})
		}
		if _, duplicate := targets[row.Recipient][row.TargetFD]; duplicate {
			return failure("CSE3002", "same-recipient target fd %d is duplicated", row.TargetFD)
		}
		targets[row.Recipient][row.TargetFD] = struct{}{}
	}
	return nil
}

type PreadCallV3 struct {
	Pass            uint32
	Ordinal         uint32
	CallsiteID      string
	FD              uint32
	DestinationBase uint64
	Offset          uint64
	Length          uint64
	Arg4            uint64
	Arg5            uint64
}

func preadPassV3(
	pass uint32,
	controlBase uint64,
	evidenceBase uint64,
	planBase uint64,
	destinationBase uint64,
) []PreadCallV3 {
	if pass > 1 {
		return nil
	}
	rows := make([]PreadCallV3, 0, 11)
	destination := destinationBase + uint64(pass)*536_576
	appendRow := func(offset, length uint64) {
		ordinal := uint32(len(rows))
		rows = append(rows, PreadCallV3{
			Pass:            pass,
			Ordinal:         ordinal,
			CallsiteID:      fmt.Sprintf("C6_PREAD_%02d", pass*11+ordinal),
			FD:              201,
			DestinationBase: destination,
			Offset:          offset,
			Length:          length,
		})
		destination += length
	}
	appendRow(controlBase, 4096)
	appendRow(evidenceBase, 4096)
	for index := uint64(0); index < 8; index++ {
		appendRow(planBase+index*65_536, 65_536)
	}
	appendRow(planBase+524_288, 4096)
	return rows
}

// PreadPlanV3 independently materializes the two exact eleven-call passes.
func PreadPlanV3(
	controlBase uint64,
	evidenceBase uint64,
	planBase uint64,
	destinationBase uint64,
) ([]PreadCallV3, error) {
	for _, base := range []uint64{controlBase, evidenceBase, planBase, destinationBase} {
		if base == 0 || base%4096 != 0 {
			return nil, failure("CSE3005", "pread extent base %#x is not page aligned", base)
		}
	}
	extents := [][2]uint64{
		{controlBase, 4096},
		{evidenceBase, 4096},
		{planBase, 528_384},
	}
	for left := range extents {
		for right := left + 1; right < len(extents); right++ {
			if extents[left][0] < extents[right][0]+extents[right][1] &&
				extents[right][0] < extents[left][0]+extents[left][1] {
				return nil, failure("CSE3005", "pread source extents overlap")
			}
		}
	}
	rows := append(
		preadPassV3(0, controlBase, evidenceBase, planBase, destinationBase),
		preadPassV3(1, controlBase, evidenceBase, planBase, destinationBase)...,
	)
	return rows, nil
}

type PreadObservationV3 struct {
	CallsiteID        string
	FD                uint32
	Offset            uint64
	Requested         uint64
	Read              uint64
	Attempts          uint32
	OldMMRevokedBit33 bool
}

// ValidatePreadObservationsV3 rejects retries, short progress, fd or offset
// drift, and missing old-mm revocation before any evidence is promoted.
func ValidatePreadObservationsV3(plan []PreadCallV3, observations []PreadObservationV3) error {
	if len(plan) != 22 || len(observations) != len(plan) {
		return failure("CSE3005", "pread plan or observation count drifted")
	}
	var total uint64
	for index, call := range plan {
		observation := observations[index]
		if observation.CallsiteID != call.CallsiteID ||
			observation.FD != call.FD ||
			observation.Offset != call.Offset ||
			observation.Requested != call.Length ||
			observation.Read != call.Length ||
			observation.Attempts != 1 ||
			!observation.OldMMRevokedBit33 {
			return failure("CSE3005", "pread observation %d is not exact and nonretrying", index)
		}
		total += observation.Read
	}
	if total != 1_073_152 {
		return failure("CSE3005", "pread total = %d, want 1073152", total)
	}
	return nil
}

type VerdictSummaryV3 struct {
	Schema                        string
	ProtocolABI                   uint32
	Verdict                       string
	FailureCode                   string
	TechnicalPromotionEligible    bool
	ExternalPublicationAuthorized bool
}

func ValidateVerdictSummaryV3(verdict VerdictSummaryV3) error {
	if verdict.Schema != "tetra.v1.control-seal-domain-verdict.v3" ||
		verdict.ProtocolABI != 3 {
		return failure("CSE3009", "old, translated, or malformed verdict schema")
	}
	if verdict.Verdict != "PASS" ||
		verdict.FailureCode != "NONE" ||
		!verdict.TechnicalPromotionEligible {
		return failure("CSE3009", "PASS verdict fields are inconsistent")
	}
	if verdict.ExternalPublicationAuthorized {
		return failure("CSE3010", "technical verdict cannot authorize external publication")
	}
	return nil
}

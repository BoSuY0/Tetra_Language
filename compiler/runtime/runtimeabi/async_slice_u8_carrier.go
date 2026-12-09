package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
)

// The D4-P5 owned []u8 Task result carrier of
// task_owned_result_native_source_successor_v3.md ("Immutable native
// candidate", "Handoff, finalization, join and teardown") over the v2 owned
// transport. The contract is UNSELECTED_CONTRACT: these definitions select no
// runtime, admit no source, and lift neither ASYNCV2001 nor ASYNCV1001.
const (
	AsyncSliceU8CarrierSchemaV3    = "tetra.async-slice-u8-carrier.v3"
	AsyncSliceU8CarrierStatusV3    = "UNSELECTED_CONTRACT"
	AsyncSliceU8CarrierSelectionV3 = "NONE"
	AsyncSliceU8CarrierTypeV3      = "[]u8"

	AsyncSliceU8CarrierBytesV3         = TaskOwnedSliceV2Bytes
	AsyncSliceU8CarrierAlignV3         = 8
	AsyncSliceU8CarrierPointerOffsetV3 = 0
	AsyncSliceU8CarrierLengthOffsetV3  = 8
	AsyncSliceU8CarrierTokenOffsetV3   = 16
	AsyncSliceU8CarrierMaxBytesV3      = TaskResultTransferMaxBytesV1

	AsyncSliceU8TransferEntryBytesV3 = TaskResultTransportV2EntryBytes
	AsyncSliceU8TransferEntryCountV3 = 1
	AsyncSliceU8ReserveBytesV3       = 136
	AsyncSliceU8CandidateBytesV3     = 128
	AsyncSliceU8CandidateABIV3       = 3
	AsyncSliceU8MaxOwnerHandleV3     = 4096

	AsyncSliceU8EnvelopeHeaderBytesV3  = TaskResultTransportV2HeaderBytes
	AsyncSliceU8EnvelopeEntryOffsetV3  = 64
	AsyncSliceU8EnvelopeResultOffsetV3 = 112

	asyncSliceU8DigestPrefixV3 = "async-slice-u8-carrier:sha256:"
)

// Offsets of the 128-byte TaskSourceCandidateV3 at the start of the reserve.
const (
	AsyncSliceU8CandidateABIOffsetV3              = 0
	AsyncSliceU8CandidateBytesOffsetV3            = 4
	AsyncSliceU8CandidateOutcomeOffsetV3          = 8
	AsyncSliceU8CandidateReservedOffsetV3         = 12
	AsyncSliceU8CandidateOwnerOffsetV3            = 16
	AsyncSliceU8CandidateGenerationOffsetV3       = 24
	AsyncSliceU8CandidateResultDescriptorOffsetV3 = 32
	AsyncSliceU8CandidateTransferPlanOffsetV3     = 64
	AsyncSliceU8CandidatePointerOffsetV3          = 96
	AsyncSliceU8CandidateLengthOffsetV3           = 104
	AsyncSliceU8CandidateTokenOffsetV3            = 112
	AsyncSliceU8CandidateDetailOffsetV3           = 120
)

type AsyncSliceU8OutcomeV3 uint32

const (
	AsyncSliceU8OutcomeSuccessV3            AsyncSliceU8OutcomeV3 = 1
	AsyncSliceU8OutcomeSourceFailedV3       AsyncSliceU8OutcomeV3 = 2
	AsyncSliceU8OutcomeConstructionFailedV3 AsyncSliceU8OutcomeV3 = 3
	AsyncSliceU8OutcomeCancelledV3          AsyncSliceU8OutcomeV3 = 4
)

// AsyncSliceU8CarrierV3 is the 24-byte owned []u8 result: pointer, logical
// length and allocation token.
type AsyncSliceU8CarrierV3 struct {
	Pointer uint64 `json:"pointer"`
	Length  uint64 `json:"length"`
	Token   uint64 `json:"token"`
}

// AsyncSliceU8TransferEntryV3 is the one 48-byte transfer entry.
type AsyncSliceU8TransferEntryV3 struct {
	Token     uint64 `json:"token"`
	Pointer   uint64 `json:"pointer"`
	Domain    uint64 `json:"domain"`
	Authority uint64 `json:"authority"`
	Logical   uint64 `json:"logical"`
	Flags     uint64 `json:"flags"`
}

// AsyncSliceU8CandidateV3 is the immutable TaskSourceCandidateV3.
type AsyncSliceU8CandidateV3 struct {
	Outcome          AsyncSliceU8OutcomeV3 `json:"outcome"`
	OwnerHandle      uint64                `json:"owner_handle"`
	Generation       uint64                `json:"generation"`
	ResultDescriptor [32]byte              `json:"result_descriptor"`
	TransferPlan     [32]byte              `json:"transfer_plan"`
	Carrier          AsyncSliceU8CarrierV3 `json:"carrier"`
	Detail           uint64                `json:"detail"`
}

// AsyncSliceU8OutcomeRulesV3 binds the checked entry: a nonthrowing entry
// has no source_failed outcome, and a throwing one carries a no-payload
// error case index below ErrorCases.
type AsyncSliceU8OutcomeRulesV3 struct {
	Throwing   bool   `json:"throwing"`
	ErrorCases uint64 `json:"error_cases"`
}

// AsyncSliceU8EnvelopeV3 is the published v2 transport phase of the same
// 136 bytes: header, one entry, then the 24 result bytes.
type AsyncSliceU8EnvelopeV3 struct {
	Generation uint64                      `json:"generation"`
	Entry      AsyncSliceU8TransferEntryV3 `json:"entry"`
	Carrier    AsyncSliceU8CarrierV3       `json:"carrier"`
}

type AsyncSliceU8FieldV3 struct {
	Name   string `json:"name"`
	Offset uint32 `json:"offset"`
	Size   uint32 `json:"size"`
	Rule   string `json:"rule"`
}

type AsyncSliceU8CarrierLayoutV3 struct {
	Schema                 string                `json:"schema"`
	Status                 string                `json:"status"`
	Selection              string                `json:"selection"`
	TypeName               string                `json:"type_name"`
	CarrierBytes           uint32                `json:"carrier_bytes"`
	Align                  uint32                `json:"align"`
	EntryBytes             uint32                `json:"entry_bytes"`
	EntryCount             uint32                `json:"entry_count"`
	ReserveBytes           uint32                `json:"reserve_bytes"`
	CandidateBytes         uint32                `json:"candidate_bytes"`
	TailBytes              uint32                `json:"tail_bytes"`
	MaxLength              uint64                `json:"max_length"`
	CarrierFields          []AsyncSliceU8FieldV3 `json:"carrier_fields"`
	EntryFields            []AsyncSliceU8FieldV3 `json:"entry_fields"`
	CandidateFields        []AsyncSliceU8FieldV3 `json:"candidate_fields"`
	EnvelopeFields         []AsyncSliceU8FieldV3 `json:"envelope_fields"`
	ResultDescriptorDigest string                `json:"result_descriptor_digest"`
	TransferPlanDigest     string                `json:"transfer_plan_digest"`
	Digest                 string                `json:"digest"`
}

// NewAsyncSliceU8CarrierLayoutV3 returns the one canonical layout.
func NewAsyncSliceU8CarrierLayoutV3() (AsyncSliceU8CarrierLayoutV3, error) {
	abi, err := BuildTaskOwnedEntryABIV2(AsyncSliceU8CarrierTypeV3)
	if err != nil {
		return AsyncSliceU8CarrierLayoutV3{}, err
	}
	layout := AsyncSliceU8CarrierLayoutV3{
		Schema:         AsyncSliceU8CarrierSchemaV3,
		Status:         AsyncSliceU8CarrierStatusV3,
		Selection:      AsyncSliceU8CarrierSelectionV3,
		TypeName:       AsyncSliceU8CarrierTypeV3,
		CarrierBytes:   AsyncSliceU8CarrierBytesV3,
		Align:          AsyncSliceU8CarrierAlignV3,
		EntryBytes:     AsyncSliceU8TransferEntryBytesV3,
		EntryCount:     AsyncSliceU8TransferEntryCountV3,
		ReserveBytes:   AsyncSliceU8ReserveBytesV3,
		CandidateBytes: AsyncSliceU8CandidateBytesV3,
		TailBytes:      AsyncSliceU8ReserveBytesV3 - AsyncSliceU8CandidateBytesV3,
		MaxLength:      AsyncSliceU8CarrierMaxBytesV3,
		CarrierFields: []AsyncSliceU8FieldV3{
			{"pointer", 0, 8, "nonzero"},
			{"length", 8, 8, "logical_1_to_max"},
			{"token", 16, 8, "nonzero_allocation_token"},
		},
		EntryFields: []AsyncSliceU8FieldV3{
			{"token", 0, 8, "carrier_token"},
			{"pointer", 8, 8, "carrier_pointer"},
			{"domain", 16, 8, "nonzero"},
			{"authority", 24, 8, "nonzero"},
			{"logical", 32, 8, "carrier_length"},
			{"flags", 40, 8, "zero"},
		},
		CandidateFields: []AsyncSliceU8FieldV3{
			{"abi", 0, 4, "3"},
			{"candidate_bytes", 4, 4, "128"},
			{"outcome", 8, 4, "written_last"},
			{"reserved", 12, 4, "zero"},
			{"owner_handle", 16, 8, "actor_slot_plus_one"},
			{"generation", 24, 8, "nonzero"},
			{"result_descriptor", 32, 32, "exact_digest"},
			{"transfer_plan", 64, 32, "exact_digest"},
			{"pointer", 96, 8, "success_only"},
			{"length", 104, 8, "success_only"},
			{"token", 112, 8, "success_only"},
			{"detail", 120, 8, "zero_on_success"},
			{"tail", 128, 8, "zero"},
		},
		EnvelopeFields: []AsyncSliceU8FieldV3{
			{"state", 0, 4, "published"},
			{"count", 4, 4, "1"},
			{"next", 8, 4, "1"},
			{"reserved", 12, 4, "zero"},
			{"result_bytes", 16, 8, "24"},
			{"logical", 24, 8, "carrier_length"},
			{"generation", 32, 8, "nonzero"},
			{"span", 40, 8, "112"},
			{"header_tail", 48, 16, "zero"},
			{"entry", 64, 48, "transfer_entry"},
			{"result", 112, 24, "carrier"},
		},
		ResultDescriptorDigest: abi.ResultDescriptorDigest,
		TransferPlanDigest:     abi.TransferPlanDigest,
	}
	layout.Digest = asyncSliceU8LayoutDigestV3(layout)
	return layout, nil
}

// ValidateAsyncSliceU8CarrierLayoutV3 accepts only the exact canonical
// layout and its replayed digest.
func ValidateAsyncSliceU8CarrierLayoutV3(layout AsyncSliceU8CarrierLayoutV3) error {
	want, err := NewAsyncSliceU8CarrierLayoutV3()
	if err != nil {
		return err
	}
	if layout.Digest != asyncSliceU8LayoutDigestV3(layout) {
		return fmt.Errorf("async slice u8 carrier v3: layout digest does not replay")
	}
	if !reflect.DeepEqual(layout, want) {
		return fmt.Errorf("async slice u8 carrier v3: layout is not the canonical layout")
	}
	return nil
}

func asyncSliceU8LayoutDigestV3(layout AsyncSliceU8CarrierLayoutV3) string {
	var out bytes.Buffer
	fmt.Fprintf(&out, "schema=%s\nstatus=%s\nselection=%s\ntype=%s\n", layout.Schema,
		layout.Status, layout.Selection, layout.TypeName)
	fmt.Fprintf(&out, "carrier=%d\nalign=%d\nentry=%d\nentries=%d\n", layout.CarrierBytes,
		layout.Align, layout.EntryBytes, layout.EntryCount)
	fmt.Fprintf(&out, "reserve=%d\ncandidate=%d\ntail=%d\nmax=%d\n", layout.ReserveBytes,
		layout.CandidateBytes, layout.TailBytes, layout.MaxLength)
	for _, group := range []struct {
		name   string
		fields []AsyncSliceU8FieldV3
	}{
		{"carrier", layout.CarrierFields},
		{"entry", layout.EntryFields},
		{"candidate", layout.CandidateFields},
		{"envelope", layout.EnvelopeFields},
	} {
		for _, field := range group.fields {
			fmt.Fprintf(&out, "%s=%s,%d,%d,%s\n", group.name, field.Name, field.Offset,
				field.Size, field.Rule)
		}
	}
	fmt.Fprintf(&out, "result_descriptor=%s\ntransfer_plan=%s\n",
		layout.ResultDescriptorDigest, layout.TransferPlanDigest)
	out.WriteString("join=move_token_no_birth\nunobserved=release_once\nmoved=never_release\n")
	sum := sha256.Sum256(out.Bytes())
	return asyncSliceU8DigestPrefixV3 + hex.EncodeToString(sum[:])
}

// AsyncSliceU8DigestsV3 returns the exact result descriptor and transfer
// plan digests of the v2 owned []u8 entry as raw candidate bytes.
func AsyncSliceU8DigestsV3() ([32]byte, [32]byte, error) {
	var descriptor, plan [32]byte
	abi, err := BuildTaskOwnedEntryABIV2(AsyncSliceU8CarrierTypeV3)
	if err != nil {
		return descriptor, plan, err
	}
	if err := asyncSliceU8DecodeDigestV3(abi.ResultDescriptorDigest, &descriptor); err != nil {
		return descriptor, plan, err
	}
	if err := asyncSliceU8DecodeDigestV3(abi.TransferPlanDigest, &plan); err != nil {
		return descriptor, plan, err
	}
	return descriptor, plan, nil
}

func asyncSliceU8DecodeDigestV3(text string, out *[32]byte) error {
	raw, err := hex.DecodeString(strings.TrimPrefix(text, "sha256:"))
	if err != nil || len(raw) != 32 || !strings.HasPrefix(text, "sha256:") {
		return fmt.Errorf("async slice u8 carrier v3: digest %q is not sha256", text)
	}
	copy(out[:], raw)
	return nil
}

// ValidateAsyncSliceU8CarrierV3 refuses an empty, unbounded, pointerless or
// tokenless owned result.
func ValidateAsyncSliceU8CarrierV3(carrier AsyncSliceU8CarrierV3) error {
	switch {
	case carrier.Pointer == 0:
		return fmt.Errorf("async slice u8 carrier v3: pointer is zero")
	case carrier.Length == 0:
		return fmt.Errorf("async slice u8 carrier v3: empty allocation is refused")
	case carrier.Length > AsyncSliceU8CarrierMaxBytesV3:
		return fmt.Errorf("async slice u8 carrier v3: length exceeds 8388608 bytes")
	case carrier.Token == 0:
		return fmt.Errorf("async slice u8 carrier v3: allocation token is zero")
	case carrier.Pointer > ^uint64(0)-carrier.Length:
		return fmt.Errorf("async slice u8 carrier v3: pointer range overflows")
	}
	return nil
}

func EncodeAsyncSliceU8CarrierV3(carrier AsyncSliceU8CarrierV3) ([]byte, error) {
	if err := ValidateAsyncSliceU8CarrierV3(carrier); err != nil {
		return nil, err
	}
	out := make([]byte, AsyncSliceU8CarrierBytesV3)
	asyncSliceU8PutCarrierV3(out, carrier)
	return out, nil
}

func DecodeAsyncSliceU8CarrierV3(raw []byte) (AsyncSliceU8CarrierV3, error) {
	if len(raw) != AsyncSliceU8CarrierBytesV3 {
		return AsyncSliceU8CarrierV3{}, fmt.Errorf(
			"async slice u8 carrier v3: carrier is %d bytes, want 24", len(raw))
	}
	carrier := asyncSliceU8GetCarrierV3(raw)
	return carrier, ValidateAsyncSliceU8CarrierV3(carrier)
}

func asyncSliceU8PutCarrierV3(out []byte, carrier AsyncSliceU8CarrierV3) {
	binary.LittleEndian.PutUint64(out[AsyncSliceU8CarrierPointerOffsetV3:], carrier.Pointer)
	binary.LittleEndian.PutUint64(out[AsyncSliceU8CarrierLengthOffsetV3:], carrier.Length)
	binary.LittleEndian.PutUint64(out[AsyncSliceU8CarrierTokenOffsetV3:], carrier.Token)
}

func asyncSliceU8GetCarrierV3(raw []byte) AsyncSliceU8CarrierV3 {
	return AsyncSliceU8CarrierV3{
		Pointer: binary.LittleEndian.Uint64(raw[AsyncSliceU8CarrierPointerOffsetV3:]),
		Length:  binary.LittleEndian.Uint64(raw[AsyncSliceU8CarrierLengthOffsetV3:]),
		Token:   binary.LittleEndian.Uint64(raw[AsyncSliceU8CarrierTokenOffsetV3:]),
	}
}

// ValidateAsyncSliceU8TransferEntryV3 binds the one entry to the carrier.
func ValidateAsyncSliceU8TransferEntryV3(
	entry AsyncSliceU8TransferEntryV3,
	carrier AsyncSliceU8CarrierV3,
) error {
	if err := ValidateAsyncSliceU8CarrierV3(carrier); err != nil {
		return err
	}
	switch {
	case entry.Token != carrier.Token:
		return fmt.Errorf("async slice u8 carrier v3: entry token is not the carrier token")
	case entry.Pointer != carrier.Pointer:
		return fmt.Errorf("async slice u8 carrier v3: entry pointer is not the carrier pointer")
	case entry.Logical != carrier.Length:
		return fmt.Errorf("async slice u8 carrier v3: entry logical bytes differ from length")
	case entry.Domain == 0:
		return fmt.Errorf("async slice u8 carrier v3: entry domain is zero")
	case entry.Authority == 0:
		return fmt.Errorf("async slice u8 carrier v3: entry authority is zero")
	case entry.Flags != 0:
		return fmt.Errorf("async slice u8 carrier v3: interior or envelope flag is set")
	}
	return nil
}

// ValidateAsyncSliceU8CandidateV3 checks one complete candidate.
func ValidateAsyncSliceU8CandidateV3(
	candidate AsyncSliceU8CandidateV3,
	rules AsyncSliceU8OutcomeRulesV3,
) error {
	descriptor, plan, err := AsyncSliceU8DigestsV3()
	if err != nil {
		return err
	}
	if rules.Throwing != (rules.ErrorCases > 0) {
		return fmt.Errorf("async slice u8 carrier v3: throwing rule needs error cases")
	}
	switch {
	case candidate.OwnerHandle == 0 || candidate.OwnerHandle > AsyncSliceU8MaxOwnerHandleV3:
		return fmt.Errorf("async slice u8 carrier v3: owner handle is outside 1..4096")
	case candidate.Generation == 0:
		return fmt.Errorf("async slice u8 carrier v3: Task generation is zero")
	case candidate.ResultDescriptor != descriptor:
		return fmt.Errorf("async slice u8 carrier v3: result descriptor digest differs")
	case candidate.TransferPlan != plan:
		return fmt.Errorf("async slice u8 carrier v3: transfer plan digest differs")
	}
	zero := candidate.Carrier == AsyncSliceU8CarrierV3{}
	switch candidate.Outcome {
	case AsyncSliceU8OutcomeSuccessV3:
		if candidate.Detail != 0 {
			return fmt.Errorf("async slice u8 carrier v3: success detail is nonzero")
		}
		return ValidateAsyncSliceU8CarrierV3(candidate.Carrier)
	case AsyncSliceU8OutcomeSourceFailedV3:
		if !rules.Throwing {
			return fmt.Errorf("async slice u8 carrier v3: nonthrowing entry has no " +
				"source_failed outcome")
		}
		if candidate.Detail >= rules.ErrorCases {
			return fmt.Errorf("async slice u8 carrier v3: error case is outside the enum")
		}
	case AsyncSliceU8OutcomeConstructionFailedV3:
		// Only the bounded packed Memory statuses: resource exhaustion, budget
		// pressure, or a positive OS detail.
		if err := ValidateTaskSourceBuildFailureV3(candidate.Detail); err != nil {
			return fmt.Errorf("async slice u8 carrier v3: construction detail: %w", err)
		}
	case AsyncSliceU8OutcomeCancelledV3:
		// Only the closed cancellation cause, TaskCancelCauseV1 1..7.
		if candidate.Detail < uint64(TaskCancelRequestedV1) ||
			candidate.Detail > uint64(TaskCancelRuntimeShutdownV1) {
			return fmt.Errorf("async slice u8 carrier v3: cancel cause %d is not closed",
				candidate.Detail)
		}
	default:
		return fmt.Errorf("async slice u8 carrier v3: outcome %d is not closed",
			candidate.Outcome)
	}
	if !zero {
		return fmt.Errorf("async slice u8 carrier v3: nonsuccess outcome carries a result")
	}
	return nil
}

// EncodeAsyncSliceU8CandidateV3 writes the 136-byte reserve. The outcome word
// is written last and the final eight bytes stay zero.
func EncodeAsyncSliceU8CandidateV3(
	candidate AsyncSliceU8CandidateV3,
	rules AsyncSliceU8OutcomeRulesV3,
) ([]byte, error) {
	if err := ValidateAsyncSliceU8CandidateV3(candidate, rules); err != nil {
		return nil, err
	}
	out := make([]byte, AsyncSliceU8ReserveBytesV3)
	le := binary.LittleEndian
	le.PutUint32(out[AsyncSliceU8CandidateABIOffsetV3:], AsyncSliceU8CandidateABIV3)
	le.PutUint32(out[AsyncSliceU8CandidateBytesOffsetV3:], AsyncSliceU8CandidateBytesV3)
	le.PutUint64(out[AsyncSliceU8CandidateOwnerOffsetV3:], candidate.OwnerHandle)
	le.PutUint64(out[AsyncSliceU8CandidateGenerationOffsetV3:], candidate.Generation)
	copy(out[AsyncSliceU8CandidateResultDescriptorOffsetV3:], candidate.ResultDescriptor[:])
	copy(out[AsyncSliceU8CandidateTransferPlanOffsetV3:], candidate.TransferPlan[:])
	asyncSliceU8PutCarrierV3(out[AsyncSliceU8CandidatePointerOffsetV3:], candidate.Carrier)
	le.PutUint64(out[AsyncSliceU8CandidateDetailOffsetV3:], candidate.Detail)
	le.PutUint32(out[AsyncSliceU8CandidateOutcomeOffsetV3:], uint32(candidate.Outcome))
	return out, nil
}

func DecodeAsyncSliceU8CandidateV3(
	raw []byte,
	rules AsyncSliceU8OutcomeRulesV3,
) (AsyncSliceU8CandidateV3, error) {
	if len(raw) != AsyncSliceU8ReserveBytesV3 {
		return AsyncSliceU8CandidateV3{}, fmt.Errorf(
			"async slice u8 carrier v3: reserve is %d bytes, want 136", len(raw))
	}
	le := binary.LittleEndian
	switch {
	case le.Uint32(raw[AsyncSliceU8CandidateABIOffsetV3:]) != AsyncSliceU8CandidateABIV3:
		return AsyncSliceU8CandidateV3{}, fmt.Errorf("async slice u8 carrier v3: ABI is not 3")
	case le.Uint32(raw[AsyncSliceU8CandidateBytesOffsetV3:]) != AsyncSliceU8CandidateBytesV3:
		return AsyncSliceU8CandidateV3{}, fmt.Errorf(
			"async slice u8 carrier v3: candidate bytes are not 128")
	case le.Uint32(raw[AsyncSliceU8CandidateReservedOffsetV3:]) != 0:
		return AsyncSliceU8CandidateV3{}, fmt.Errorf(
			"async slice u8 carrier v3: candidate reserved word is nonzero")
	case !asyncSliceU8AllZeroV3(raw[AsyncSliceU8CandidateBytesV3:]):
		return AsyncSliceU8CandidateV3{}, fmt.Errorf(
			"async slice u8 carrier v3: reserve tail byte is nonzero")
	}
	candidate := AsyncSliceU8CandidateV3{
		Outcome:     AsyncSliceU8OutcomeV3(le.Uint32(raw[AsyncSliceU8CandidateOutcomeOffsetV3:])),
		OwnerHandle: le.Uint64(raw[AsyncSliceU8CandidateOwnerOffsetV3:]),
		Generation:  le.Uint64(raw[AsyncSliceU8CandidateGenerationOffsetV3:]),
		Carrier:     asyncSliceU8GetCarrierV3(raw[AsyncSliceU8CandidatePointerOffsetV3:]),
		Detail:      le.Uint64(raw[AsyncSliceU8CandidateDetailOffsetV3:]),
	}
	copy(candidate.ResultDescriptor[:], raw[AsyncSliceU8CandidateResultDescriptorOffsetV3:])
	copy(candidate.TransferPlan[:], raw[AsyncSliceU8CandidateTransferPlanOffsetV3:])
	if err := ValidateAsyncSliceU8CandidateV3(candidate, rules); err != nil {
		return AsyncSliceU8CandidateV3{}, err
	}
	return candidate, nil
}

func ValidateAsyncSliceU8EnvelopeV3(envelope AsyncSliceU8EnvelopeV3) error {
	if envelope.Generation == 0 {
		return fmt.Errorf("async slice u8 carrier v3: envelope generation is zero")
	}
	return ValidateAsyncSliceU8TransferEntryV3(envelope.Entry, envelope.Carrier)
}

// EncodeAsyncSliceU8EnvelopeV3 writes the published transport phase.
func EncodeAsyncSliceU8EnvelopeV3(envelope AsyncSliceU8EnvelopeV3) ([]byte, error) {
	if err := ValidateAsyncSliceU8EnvelopeV3(envelope); err != nil {
		return nil, err
	}
	out := make([]byte, AsyncSliceU8ReserveBytesV3)
	le := binary.LittleEndian
	le.PutUint32(out[TaskResultTransportV2StateOffset:], TaskResultTransportV2StatePublished)
	le.PutUint32(out[TaskResultTransportV2CountOffset:], AsyncSliceU8TransferEntryCountV3)
	le.PutUint32(out[TaskResultTransportV2NextOffset:], AsyncSliceU8TransferEntryCountV3)
	le.PutUint64(out[TaskResultTransportV2ResultOffset:], AsyncSliceU8CarrierBytesV3)
	le.PutUint64(out[TaskResultTransportV2LogicalOffset:], envelope.Carrier.Length)
	le.PutUint64(out[TaskResultTransportV2GenerationOffset:], envelope.Generation)
	le.PutUint64(out[TaskResultTransportV2SpanOffset:], AsyncSliceU8EnvelopeResultOffsetV3)
	entry := out[AsyncSliceU8EnvelopeEntryOffsetV3:]
	le.PutUint64(entry[TaskResultTransportV2EntryTokenOffset:], envelope.Entry.Token)
	le.PutUint64(entry[TaskResultTransportV2EntryPointerOffset:], envelope.Entry.Pointer)
	le.PutUint64(entry[TaskResultTransportV2EntryDomainOffset:], envelope.Entry.Domain)
	le.PutUint64(entry[TaskResultTransportV2EntryAuthorityOffset:], envelope.Entry.Authority)
	le.PutUint64(entry[TaskResultTransportV2EntryLogicalOffset:], envelope.Entry.Logical)
	le.PutUint64(entry[TaskResultTransportV2EntryFlagsOffset:], envelope.Entry.Flags)
	asyncSliceU8PutCarrierV3(out[AsyncSliceU8EnvelopeResultOffsetV3:], envelope.Carrier)
	return out, nil
}

func DecodeAsyncSliceU8EnvelopeV3(raw []byte) (AsyncSliceU8EnvelopeV3, error) {
	if len(raw) != AsyncSliceU8ReserveBytesV3 {
		return AsyncSliceU8EnvelopeV3{}, fmt.Errorf(
			"async slice u8 carrier v3: envelope is %d bytes, want 136", len(raw))
	}
	le := binary.LittleEndian
	header := []struct {
		got  uint64
		want uint64
		name string
	}{
		{uint64(le.Uint32(raw[TaskResultTransportV2StateOffset:])),
			TaskResultTransportV2StatePublished, "state"},
		{uint64(le.Uint32(raw[TaskResultTransportV2CountOffset:])), 1, "entry count"},
		{uint64(le.Uint32(raw[TaskResultTransportV2NextOffset:])), 1, "next entry"},
		{uint64(le.Uint32(raw[TaskResultTransportV2ReservedOffset:])), 0, "reserved word"},
		{le.Uint64(raw[TaskResultTransportV2ResultOffset:]), AsyncSliceU8CarrierBytesV3,
			"result bytes"},
		{le.Uint64(raw[TaskResultTransportV2SpanOffset:]), AsyncSliceU8EnvelopeResultOffsetV3,
			"result span"},
	}
	for _, field := range header {
		if field.got != field.want {
			return AsyncSliceU8EnvelopeV3{}, fmt.Errorf(
				"async slice u8 carrier v3: envelope %s is %d, want %d", field.name,
				field.got, field.want)
		}
	}
	if !asyncSliceU8AllZeroV3(raw[48:AsyncSliceU8EnvelopeHeaderBytesV3]) {
		return AsyncSliceU8EnvelopeV3{}, fmt.Errorf(
			"async slice u8 carrier v3: envelope header tail is nonzero")
	}
	entry := raw[AsyncSliceU8EnvelopeEntryOffsetV3:]
	envelope := AsyncSliceU8EnvelopeV3{
		Generation: le.Uint64(raw[TaskResultTransportV2GenerationOffset:]),
		Entry: AsyncSliceU8TransferEntryV3{
			Token:     le.Uint64(entry[TaskResultTransportV2EntryTokenOffset:]),
			Pointer:   le.Uint64(entry[TaskResultTransportV2EntryPointerOffset:]),
			Domain:    le.Uint64(entry[TaskResultTransportV2EntryDomainOffset:]),
			Authority: le.Uint64(entry[TaskResultTransportV2EntryAuthorityOffset:]),
			Logical:   le.Uint64(entry[TaskResultTransportV2EntryLogicalOffset:]),
			Flags:     le.Uint64(entry[TaskResultTransportV2EntryFlagsOffset:]),
		},
		Carrier: asyncSliceU8GetCarrierV3(raw[AsyncSliceU8EnvelopeResultOffsetV3:]),
	}
	if logical := le.Uint64(raw[TaskResultTransportV2LogicalOffset:]); logical !=
		envelope.Carrier.Length {
		return AsyncSliceU8EnvelopeV3{}, fmt.Errorf(
			"async slice u8 carrier v3: envelope logical bytes differ from length")
	}
	if err := ValidateAsyncSliceU8EnvelopeV3(envelope); err != nil {
		return AsyncSliceU8EnvelopeV3{}, err
	}
	return envelope, nil
}

func asyncSliceU8AllZeroV3(raw []byte) bool {
	for _, b := range raw {
		if b != 0 {
			return false
		}
	}
	return true
}

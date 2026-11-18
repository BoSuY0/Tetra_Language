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

// The D4-P4 scalar carriers of async_task_typed_carriers_successor_v4.md
// sections 2-4. The contract is UNSELECTED_CONTRACT: these definitions select
// no runtime, admit no source, and lift neither ASYNCV2001 nor ASYNCV1001.
const (
	AsyncScalarOutcomeSchemaV4    = "tetra.async-scalar-outcome.v4"
	AsyncScalarOutcomeStatusV4    = "UNSELECTED_CONTRACT"
	AsyncScalarOutcomeSelectionV4 = "NONE"

	AsyncScalarCarrierAlignV4 = 8
	AsyncScalarSlotBytesV4    = 8

	AsyncScalarCandidateABIV4         = 4
	AsyncScalarCandidateHeaderBytesV4 = 208
)

// Offsets of the 208-byte TaskTypedSourceCandidateV4 header (section 3).
const (
	AsyncScalarCandidateABIOffsetV4              = 0
	AsyncScalarCandidateHeaderBytesOffsetV4      = 4
	AsyncScalarCandidateOutcomeOffsetV4          = 8
	AsyncScalarCandidateReserved32OffsetV4       = 12
	AsyncScalarCandidateOwnerHandleOffsetV4      = 16
	AsyncScalarCandidateTaskGenerationOffsetV4   = 24
	AsyncScalarCandidateResultDescriptorOffsetV4 = 32
	AsyncScalarCandidateErrorDescriptorOffsetV4  = 64
	AsyncScalarCandidateTransferPlanOffsetV4     = 96
	AsyncScalarCandidateCarrierLayoutOffsetV4    = 128
	AsyncScalarCandidateCarrierOffsetOffsetV4    = 160
	AsyncScalarCandidateCarrierBytesOffsetV4     = 164
	AsyncScalarCandidateTransferRowOffsetV4      = 168
	AsyncScalarCandidateTransferCountOffsetV4    = 172
	AsyncScalarCandidateLeaseRowOffsetV4         = 176
	AsyncScalarCandidateLeaseCountOffsetV4       = 180
	AsyncScalarCandidateTotalBytesOffsetV4       = 184
	AsyncScalarCandidateDetailOffsetV4           = 192
	AsyncScalarCandidateReserved64OffsetV4       = 200
)

type AsyncScalarOutcomeV4 uint32

const (
	AsyncScalarOutcomeSuccessV4            AsyncScalarOutcomeV4 = 1
	AsyncScalarOutcomeSourceFailedV4       AsyncScalarOutcomeV4 = 2
	AsyncScalarOutcomeConstructionFailedV4 AsyncScalarOutcomeV4 = 3
	AsyncScalarOutcomeCancelledV4          AsyncScalarOutcomeV4 = 4
)

type AsyncScalarCarrierKindV4 string

const (
	AsyncScalarCarrierIntV4                AsyncScalarCarrierKindV4 = "int"
	AsyncScalarCarrierErrorEnumV4          AsyncScalarCarrierKindV4 = "error_enum"
	AsyncScalarCarrierOptionalIntV4        AsyncScalarCarrierKindV4 = "optional_int"
	AsyncScalarCarrierBoxIntV4             AsyncScalarCarrierKindV4 = "box_int"
	AsyncScalarCarrierBoxOptionalIntV4     AsyncScalarCarrierKindV4 = "box_optional_int"
	AsyncScalarCarrierGenericIntV4         AsyncScalarCarrierKindV4 = "generic_int"
	AsyncScalarCarrierGenericOptionalIntV4 AsyncScalarCarrierKindV4 = "generic_optional_int"
)

type AsyncScalarFieldRoleV4 string

const (
	// AsyncScalarFieldIntV4 is a signed i32 in the low 32 bits of its slot.
	AsyncScalarFieldIntV4 AsyncScalarFieldRoleV4 = "int_i32"
	// AsyncScalarFieldOrdinalV4 is an enum ordinal below the case count.
	AsyncScalarFieldOrdinalV4 AsyncScalarFieldRoleV4 = "ordinal_u32"
	// AsyncScalarFieldTagV4 is an optional tag, none=0 and some=1.
	AsyncScalarFieldTagV4 AsyncScalarFieldRoleV4 = "optional_tag"
)

// AsyncScalarCarrierFieldV4 is one 8-byte source slot. Guard names the tag
// whose zero value makes this slot inactive, and therefore zero.
type AsyncScalarCarrierFieldV4 struct {
	Path   string                 `json:"path"`
	Role   AsyncScalarFieldRoleV4 `json:"role"`
	Offset uint32                 `json:"offset"`
	Guard  string                 `json:"guard,omitempty"`
}

// AsyncScalarCarrierLayoutV4 is one exact set-6 carrier. It has no owned,
// view, or affine sidecar, so carrier_bytes = 8*S.
type AsyncScalarCarrierLayoutV4 struct {
	Schema       string                      `json:"schema"`
	Kind         AsyncScalarCarrierKindV4    `json:"kind"`
	TypeName     string                      `json:"type_name"`
	Size         uint32                      `json:"size"`
	Align        uint32                      `json:"align"`
	SourceSlots  uint32                      `json:"source_slots"`
	OwnedLeaves  uint32                      `json:"owned_leaves"`
	ViewLeaves   uint32                      `json:"view_leaves"`
	AffineLeaves uint32                      `json:"affine_leaves"`
	CaseCount    uint32                      `json:"case_count"`
	Fields       []AsyncScalarCarrierFieldV4 `json:"fields"`
	Digest       string                      `json:"digest"`
}

// AsyncScalarCarrierValueV4 is the decoded source value of one carrier.
type AsyncScalarCarrierValueV4 struct {
	Int     int32
	Some    bool
	Ordinal uint32
}

// AsyncScalarCandidateContractV4 fixes the result and checked-error carriers
// of one Task. Error is nil for a nonthrowing function.
type AsyncScalarCandidateContractV4 struct {
	Result           AsyncScalarCarrierLayoutV4
	Error            *AsyncScalarCarrierLayoutV4
	ResultDescriptor [32]byte
	ErrorDescriptor  [32]byte
}

// AsyncScalarCandidateV4 is the decoded content of one scalar candidate.
type AsyncScalarCandidateV4 struct {
	Outcome        AsyncScalarOutcomeV4
	OwnerHandle    uint64
	TaskGeneration uint64
	Detail         uint64
	Carrier        []byte
}

// NewAsyncScalarCarrierLayoutV4 builds the exact section-4 layout of kind for
// the monomorphized checked type typeName. caseCount is nonzero only for a
// no-payload error enum.
func NewAsyncScalarCarrierLayoutV4(
	kind AsyncScalarCarrierKindV4,
	typeName string,
	caseCount uint32,
) (AsyncScalarCarrierLayoutV4, error) {
	if typeName == "" || strings.ContainsAny(typeName, "\n\r,") {
		return AsyncScalarCarrierLayoutV4{}, fmt.Errorf(
			"async scalar carrier v4: invalid type name %q",
			typeName,
		)
	}
	if (kind == AsyncScalarCarrierErrorEnumV4) != (caseCount != 0) {
		return AsyncScalarCarrierLayoutV4{}, fmt.Errorf(
			"async scalar carrier v4: kind %q with case count %d",
			kind,
			caseCount,
		)
	}
	var fields []AsyncScalarCarrierFieldV4
	switch kind {
	case AsyncScalarCarrierIntV4, AsyncScalarCarrierGenericIntV4:
		fields = []AsyncScalarCarrierFieldV4{{Path: "$", Role: AsyncScalarFieldIntV4}}
	case AsyncScalarCarrierErrorEnumV4:
		fields = []AsyncScalarCarrierFieldV4{{Path: "$", Role: AsyncScalarFieldOrdinalV4}}
	case AsyncScalarCarrierBoxIntV4:
		fields = []AsyncScalarCarrierFieldV4{{Path: "$.value", Role: AsyncScalarFieldIntV4}}
	case AsyncScalarCarrierOptionalIntV4, AsyncScalarCarrierGenericOptionalIntV4:
		fields = asyncScalarOptionalFieldsV4("$")
	case AsyncScalarCarrierBoxOptionalIntV4:
		fields = asyncScalarOptionalFieldsV4("$.value")
	default:
		return AsyncScalarCarrierLayoutV4{}, fmt.Errorf(
			"async scalar carrier v4: unknown kind %q",
			kind,
		)
	}
	slots := uint32(len(fields))
	layout := AsyncScalarCarrierLayoutV4{
		Schema:      AsyncScalarOutcomeSchemaV4,
		Kind:        kind,
		TypeName:    typeName,
		Size:        slots * AsyncScalarSlotBytesV4,
		Align:       AsyncScalarCarrierAlignV4,
		SourceSlots: slots,
		CaseCount:   caseCount,
		Fields:      fields,
	}
	layout.Digest = asyncScalarLayoutDigestV4(layout)
	return layout, nil
}

func asyncScalarOptionalFieldsV4(root string) []AsyncScalarCarrierFieldV4 {
	tag := root + ".tag"
	return []AsyncScalarCarrierFieldV4{
		{Path: root + ".some", Role: AsyncScalarFieldIntV4, Guard: tag},
		{Path: tag, Role: AsyncScalarFieldTagV4, Offset: AsyncScalarSlotBytesV4},
	}
}

// ValidateAsyncScalarCarrierLayoutV4 rejects every layout that is not the
// exact rebuild of its kind, type, and case count.
func ValidateAsyncScalarCarrierLayoutV4(layout AsyncScalarCarrierLayoutV4) error {
	rebuilt, err := NewAsyncScalarCarrierLayoutV4(
		layout.Kind,
		layout.TypeName,
		layout.CaseCount,
	)
	if err != nil {
		return err
	}
	if layout.Digest != asyncScalarLayoutDigestV4(layout) {
		return fmt.Errorf("async scalar carrier v4: layout digest mismatch")
	}
	if !reflect.DeepEqual(layout, rebuilt) {
		return fmt.Errorf(
			"async scalar carrier v4: layout %q is not the exact %q carrier",
			layout.TypeName,
			layout.Kind,
		)
	}
	return nil
}

// DigestBytes returns the 32-byte carrier-layout identity of the candidate.
func (layout AsyncScalarCarrierLayoutV4) DigestBytes() [32]byte {
	var out [32]byte
	raw, err := hex.DecodeString(strings.TrimPrefix(layout.Digest, asyncScalarLayoutPrefixV4))
	if err == nil && len(raw) == len(out) {
		copy(out[:], raw)
	}
	return out
}

const asyncScalarLayoutPrefixV4 = "async-scalar-carrier:sha256:"

func asyncScalarLayoutDigestV4(layout AsyncScalarCarrierLayoutV4) string {
	var out bytes.Buffer
	fmt.Fprintf(&out, "schema=%s\nkind=%s\ntype=%s\n", layout.Schema, layout.Kind,
		layout.TypeName)
	fmt.Fprintf(&out, "size=%d\nalign=%d\nsource_slots=%d\n", layout.Size, layout.Align,
		layout.SourceSlots)
	fmt.Fprintf(&out, "owned=%d\nview=%d\naffine=%d\ncase_count=%d\n", layout.OwnedLeaves,
		layout.ViewLeaves, layout.AffineLeaves, layout.CaseCount)
	for _, field := range layout.Fields {
		fmt.Fprintf(&out, "field=%s,%s,%d,%s\n", field.Path, field.Role, field.Offset,
			field.Guard)
	}
	out.WriteString("release=none\nlease=none\naffine_drop=none\n")
	sum := sha256.Sum256(out.Bytes())
	return asyncScalarLayoutPrefixV4 + hex.EncodeToString(sum[:])
}

// EncodeAsyncScalarCarrierV4 writes value in the exact layout. A none payload
// and every inactive byte are zero.
func EncodeAsyncScalarCarrierV4(
	layout AsyncScalarCarrierLayoutV4,
	value AsyncScalarCarrierValueV4,
) ([]byte, error) {
	if err := ValidateAsyncScalarCarrierLayoutV4(layout); err != nil {
		return nil, err
	}
	optional := asyncScalarLayoutOptionalV4(layout)
	if !optional && value.Some {
		return nil, fmt.Errorf("async scalar carrier v4: %q has no optional tag", layout.Kind)
	}
	if optional && !value.Some && value.Int != 0 {
		return nil, fmt.Errorf("async scalar carrier v4: none carries a payload")
	}
	if layout.Kind != AsyncScalarCarrierErrorEnumV4 && value.Ordinal != 0 {
		return nil, fmt.Errorf("async scalar carrier v4: %q has no ordinal", layout.Kind)
	}
	raw := make([]byte, layout.Size)
	for _, field := range layout.Fields {
		var slot uint64
		switch field.Role {
		case AsyncScalarFieldIntV4:
			if field.Guard == "" || value.Some {
				slot = uint64(uint32(value.Int))
			}
		case AsyncScalarFieldOrdinalV4:
			slot = uint64(value.Ordinal)
		case AsyncScalarFieldTagV4:
			if value.Some {
				slot = 1
			}
		}
		binary.LittleEndian.PutUint64(raw[field.Offset:], slot)
	}
	if _, err := DecodeAsyncScalarCarrierV4(layout, raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// DecodeAsyncScalarCarrierV4 validates every byte of raw against layout.
func DecodeAsyncScalarCarrierV4(
	layout AsyncScalarCarrierLayoutV4,
	raw []byte,
) (AsyncScalarCarrierValueV4, error) {
	if err := ValidateAsyncScalarCarrierLayoutV4(layout); err != nil {
		return AsyncScalarCarrierValueV4{}, err
	}
	if uint32(len(raw)) != layout.Size {
		return AsyncScalarCarrierValueV4{}, fmt.Errorf(
			"async scalar carrier v4: %d bytes, want %d",
			len(raw),
			layout.Size,
		)
	}
	slots := map[string]uint64{}
	for _, field := range layout.Fields {
		slots[field.Path] = binary.LittleEndian.Uint64(raw[field.Offset:])
	}
	var value AsyncScalarCarrierValueV4
	for _, field := range layout.Fields {
		slot := slots[field.Path]
		switch field.Role {
		case AsyncScalarFieldIntV4, AsyncScalarFieldOrdinalV4:
			if slot>>32 != 0 {
				return AsyncScalarCarrierValueV4{}, fmt.Errorf(
					"async scalar carrier v4: %s has nonzero high bits",
					field.Path,
				)
			}
		case AsyncScalarFieldTagV4:
			if slot > 1 {
				return AsyncScalarCarrierValueV4{}, fmt.Errorf(
					"async scalar carrier v4: %s tag %d is not none=0 or some=1",
					field.Path,
					slot,
				)
			}
			value.Some = slot == 1
		}
		if field.Guard != "" && slots[field.Guard] == 0 && slot != 0 {
			return AsyncScalarCarrierValueV4{}, fmt.Errorf(
				"async scalar carrier v4: inactive %s is nonzero",
				field.Path,
			)
		}
		switch field.Role {
		case AsyncScalarFieldIntV4:
			value.Int = int32(uint32(slot))
		case AsyncScalarFieldOrdinalV4:
			if slot >= uint64(layout.CaseCount) {
				return AsyncScalarCarrierValueV4{}, fmt.Errorf(
					"async scalar carrier v4: ordinal %d outside %d cases",
					slot,
					layout.CaseCount,
				)
			}
			value.Ordinal = uint32(slot)
		}
	}
	return value, nil
}

func asyncScalarLayoutOptionalV4(layout AsyncScalarCarrierLayoutV4) bool {
	for _, field := range layout.Fields {
		if field.Role == AsyncScalarFieldTagV4 {
			return true
		}
	}
	return false
}

// AsyncScalarOutcomeCarrierPresenceV4 returns which carrier an outcome holds.
// Success has no error carrier, failure no success carrier, and construction
// failure and cancellation neither.
func AsyncScalarOutcomeCarrierPresenceV4(
	outcome AsyncScalarOutcomeV4,
) (result bool, failure bool, err error) {
	switch outcome {
	case AsyncScalarOutcomeSuccessV4:
		return true, false, nil
	case AsyncScalarOutcomeSourceFailedV4:
		return false, true, nil
	case AsyncScalarOutcomeConstructionFailedV4, AsyncScalarOutcomeCancelledV4:
		return false, false, nil
	default:
		return false, false, fmt.Errorf("async scalar outcome v4: unknown outcome %d", outcome)
	}
}

// AsyncScalarTransferPlanDigestV4 is the exact transfer plan of every scalar
// carrier: no transfer row, lease row, or affine claim.
func AsyncScalarTransferPlanDigestV4() [32]byte {
	return sha256.Sum256([]byte(
		"schema=tetra.async-scalar-transfer-plan.v4\ntransfer_rows=0\nlease_rows=0\n" +
			"affine_claims=0\nallocation_births=0\n",
	))
}

// AsyncScalarDescriptorDigestV4 is the result or checked-error descriptor
// identity of a scalar carrier. role is "result" or "error".
func AsyncScalarDescriptorDigestV4(role string, layout AsyncScalarCarrierLayoutV4) [32]byte {
	return sha256.Sum256([]byte(
		"schema=tetra.async-scalar-descriptor.v4\nrole=" + role + "\ntype=" +
			layout.TypeName + "\nlayout=" + layout.Digest + "\nrelease=none\n",
	))
}

// ValidateAsyncScalarCandidateContractV4 checks both carriers and the
// descriptor identities. A checked error is a no-payload error enum.
func ValidateAsyncScalarCandidateContractV4(contract AsyncScalarCandidateContractV4) error {
	if err := ValidateAsyncScalarCarrierLayoutV4(contract.Result); err != nil {
		return fmt.Errorf("async scalar candidate v4: result: %w", err)
	}
	if contract.Result.Kind == AsyncScalarCarrierErrorEnumV4 {
		return fmt.Errorf("async scalar candidate v4: result carrier is an error enum")
	}
	if contract.ResultDescriptor == ([32]byte{}) {
		return fmt.Errorf("async scalar candidate v4: zero result descriptor digest")
	}
	if contract.Error == nil {
		if contract.ErrorDescriptor != ([32]byte{}) {
			return fmt.Errorf("async scalar candidate v4: nonthrowing error descriptor")
		}
		return nil
	}
	if err := ValidateAsyncScalarCarrierLayoutV4(*contract.Error); err != nil {
		return fmt.Errorf("async scalar candidate v4: error: %w", err)
	}
	if contract.Error.Kind != AsyncScalarCarrierErrorEnumV4 {
		return fmt.Errorf("async scalar candidate v4: error carrier is not an error enum")
	}
	if contract.ErrorDescriptor == ([32]byte{}) {
		return fmt.Errorf("async scalar candidate v4: zero checked error descriptor digest")
	}
	return nil
}

// EncodeAsyncScalarCandidateV4 writes the 208-byte header and the active
// carrier. The outcome word is the commit word; Validate checks the result.
func EncodeAsyncScalarCandidateV4(
	contract AsyncScalarCandidateContractV4,
	candidate AsyncScalarCandidateV4,
) ([]byte, error) {
	if err := ValidateAsyncScalarCandidateContractV4(contract); err != nil {
		return nil, err
	}
	active, err := asyncScalarActiveLayoutV4(contract, candidate.Outcome)
	if err != nil {
		return nil, err
	}
	total := uint32(AsyncScalarCandidateHeaderBytesV4)
	if active != nil {
		total += active.Size
	}
	raw := make([]byte, total)
	le := binary.LittleEndian
	le.PutUint32(raw[AsyncScalarCandidateABIOffsetV4:], AsyncScalarCandidateABIV4)
	le.PutUint32(raw[AsyncScalarCandidateHeaderBytesOffsetV4:],
		AsyncScalarCandidateHeaderBytesV4)
	le.PutUint64(raw[AsyncScalarCandidateOwnerHandleOffsetV4:], candidate.OwnerHandle)
	le.PutUint64(raw[AsyncScalarCandidateTaskGenerationOffsetV4:], candidate.TaskGeneration)
	copy(raw[AsyncScalarCandidateResultDescriptorOffsetV4:], contract.ResultDescriptor[:])
	copy(raw[AsyncScalarCandidateErrorDescriptorOffsetV4:], contract.ErrorDescriptor[:])
	le.PutUint64(raw[AsyncScalarCandidateTotalBytesOffsetV4:], uint64(total))
	le.PutUint64(raw[AsyncScalarCandidateDetailOffsetV4:], candidate.Detail)
	if active != nil {
		plan := AsyncScalarTransferPlanDigestV4()
		layout := active.DigestBytes()
		copy(raw[AsyncScalarCandidateTransferPlanOffsetV4:], plan[:])
		copy(raw[AsyncScalarCandidateCarrierLayoutOffsetV4:], layout[:])
		le.PutUint32(raw[AsyncScalarCandidateCarrierOffsetOffsetV4:],
			AsyncScalarCandidateHeaderBytesV4)
		le.PutUint32(raw[AsyncScalarCandidateCarrierBytesOffsetV4:], active.Size)
		le.PutUint32(raw[AsyncScalarCandidateTransferRowOffsetV4:], total)
		le.PutUint32(raw[AsyncScalarCandidateLeaseRowOffsetV4:], total)
		if uint32(len(candidate.Carrier)) != active.Size {
			return nil, fmt.Errorf(
				"async scalar candidate v4: carrier has %d bytes, want %d",
				len(candidate.Carrier),
				active.Size,
			)
		}
		copy(raw[AsyncScalarCandidateHeaderBytesV4:], candidate.Carrier)
	} else if len(candidate.Carrier) != 0 {
		return nil, fmt.Errorf("async scalar candidate v4: outcome %d carries a carrier",
			candidate.Outcome)
	}
	le.PutUint32(raw[AsyncScalarCandidateOutcomeOffsetV4:], uint32(candidate.Outcome))
	if _, err := ValidateAsyncScalarCandidateV4(contract, raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func asyncScalarActiveLayoutV4(
	contract AsyncScalarCandidateContractV4,
	outcome AsyncScalarOutcomeV4,
) (*AsyncScalarCarrierLayoutV4, error) {
	result, failure, err := AsyncScalarOutcomeCarrierPresenceV4(outcome)
	if err != nil {
		return nil, err
	}
	switch {
	case result:
		layout := contract.Result
		return &layout, nil
	case failure:
		if contract.Error == nil {
			return nil, fmt.Errorf(
				"async scalar candidate v4: source_failed from a nonthrowing function",
			)
		}
		layout := *contract.Error
		return &layout, nil
	}
	return nil, nil
}

// ValidateAsyncScalarCandidateV4 checks every header word, reserved field,
// digest, span, and carrier byte of raw.
func ValidateAsyncScalarCandidateV4(
	contract AsyncScalarCandidateContractV4,
	raw []byte,
) (AsyncScalarCandidateV4, error) {
	fail := func(format string, args ...any) (AsyncScalarCandidateV4, error) {
		return AsyncScalarCandidateV4{}, fmt.Errorf(
			"async scalar candidate v4: "+format,
			args...,
		)
	}
	if err := ValidateAsyncScalarCandidateContractV4(contract); err != nil {
		return AsyncScalarCandidateV4{}, err
	}
	if len(raw) < AsyncScalarCandidateHeaderBytesV4 {
		return fail("%d bytes is shorter than the header", len(raw))
	}
	le := binary.LittleEndian
	u32 := func(offset int) uint32 { return le.Uint32(raw[offset:]) }
	u64 := func(offset int) uint64 { return le.Uint64(raw[offset:]) }
	digest := func(offset int) []byte { return raw[offset : offset+32] }
	if u32(AsyncScalarCandidateABIOffsetV4) != AsyncScalarCandidateABIV4 ||
		u32(AsyncScalarCandidateHeaderBytesOffsetV4) != AsyncScalarCandidateHeaderBytesV4 {
		return fail("ABI or header bytes mismatch")
	}
	if u32(AsyncScalarCandidateReserved32OffsetV4) != 0 ||
		u64(AsyncScalarCandidateReserved64OffsetV4) != 0 {
		return fail("reserved field is nonzero")
	}
	candidate := AsyncScalarCandidateV4{
		Outcome:        AsyncScalarOutcomeV4(u32(AsyncScalarCandidateOutcomeOffsetV4)),
		OwnerHandle:    u64(AsyncScalarCandidateOwnerHandleOffsetV4),
		TaskGeneration: u64(AsyncScalarCandidateTaskGenerationOffsetV4),
		Detail:         u64(AsyncScalarCandidateDetailOffsetV4),
	}
	if candidate.OwnerHandle == 0 || candidate.TaskGeneration == 0 {
		return fail("zero owner handle or Task generation")
	}
	if !bytes.Equal(digest(AsyncScalarCandidateResultDescriptorOffsetV4),
		contract.ResultDescriptor[:]) ||
		!bytes.Equal(digest(AsyncScalarCandidateErrorDescriptorOffsetV4),
			contract.ErrorDescriptor[:]) {
		return fail("descriptor digest mismatch")
	}
	active, err := asyncScalarActiveLayoutV4(contract, candidate.Outcome)
	if err != nil {
		return AsyncScalarCandidateV4{}, err
	}
	var zero [32]byte
	if active == nil {
		if !bytes.Equal(digest(AsyncScalarCandidateTransferPlanOffsetV4), zero[:]) ||
			!bytes.Equal(digest(AsyncScalarCandidateCarrierLayoutOffsetV4), zero[:]) {
			return fail("outcome %d has an active digest", candidate.Outcome)
		}
		for offset := AsyncScalarCandidateCarrierOffsetOffsetV4; offset <
			AsyncScalarCandidateTotalBytesOffsetV4; offset += 4 {
			if u32(offset) != 0 {
				return fail("outcome %d has a nonzero span word at %d", candidate.Outcome,
					offset)
			}
		}
		if u64(AsyncScalarCandidateTotalBytesOffsetV4) != AsyncScalarCandidateHeaderBytesV4 ||
			len(raw) != AsyncScalarCandidateHeaderBytesV4 {
			return fail("outcome %d total bytes mismatch", candidate.Outcome)
		}
		if candidate.Detail == 0 {
			return fail("outcome %d has a zero typed detail", candidate.Outcome)
		}
		return candidate, nil
	}
	plan := AsyncScalarTransferPlanDigestV4()
	layout := active.DigestBytes()
	if !bytes.Equal(digest(AsyncScalarCandidateTransferPlanOffsetV4), plan[:]) {
		return fail("transfer-plan digest mismatch")
	}
	if !bytes.Equal(digest(AsyncScalarCandidateCarrierLayoutOffsetV4), layout[:]) {
		return fail("active carrier-layout digest mismatch")
	}
	total := uint32(AsyncScalarCandidateHeaderBytesV4) + active.Size
	if u32(AsyncScalarCandidateCarrierOffsetOffsetV4) != AsyncScalarCandidateHeaderBytesV4 ||
		u32(AsyncScalarCandidateCarrierBytesOffsetV4) != active.Size ||
		u32(AsyncScalarCandidateTransferRowOffsetV4) != total ||
		u32(AsyncScalarCandidateTransferCountOffsetV4) != 0 ||
		u32(AsyncScalarCandidateLeaseRowOffsetV4) != total ||
		u32(AsyncScalarCandidateLeaseCountOffsetV4) != 0 {
		return fail("carrier, transfer, or lease span mismatch")
	}
	if u64(AsyncScalarCandidateTotalBytesOffsetV4) != uint64(total) ||
		uint32(len(raw)) != total {
		return fail("total bytes mismatch")
	}
	if candidate.Detail != 0 {
		return fail("outcome %d has a nonzero typed detail", candidate.Outcome)
	}
	candidate.Carrier = append([]byte(nil), raw[AsyncScalarCandidateHeaderBytesV4:]...)
	if _, err := DecodeAsyncScalarCarrierV4(*active, candidate.Carrier); err != nil {
		return AsyncScalarCandidateV4{}, err
	}
	return candidate, nil
}

// AsyncScalarCanonicalLayoutsV4 returns the five section-4 table rows, plus
// the no-payload error enum of the first row, over canonical type names.
func AsyncScalarCanonicalLayoutsV4() []AsyncScalarCarrierLayoutV4 {
	rows := []struct {
		kind      AsyncScalarCarrierKindV4
		typeName  string
		caseCount uint32
	}{
		{AsyncScalarCarrierIntV4, "Int", 0},
		{AsyncScalarCarrierErrorEnumV4, "NoPayloadError", 1},
		{AsyncScalarCarrierOptionalIntV4, "Int?", 0},
		{AsyncScalarCarrierBoxIntV4, "Box<Int>", 0},
		{AsyncScalarCarrierBoxOptionalIntV4, "Box<Int?>", 0},
		{AsyncScalarCarrierGenericOptionalIntV4, "ident<T=Int?>", 0},
		{AsyncScalarCarrierGenericIntV4, "wrap<T=Int>", 0},
	}
	layouts := make([]AsyncScalarCarrierLayoutV4, 0, len(rows))
	for _, row := range rows {
		layout, err := NewAsyncScalarCarrierLayoutV4(row.kind, row.typeName, row.caseCount)
		if err != nil {
			panic(err)
		}
		layouts = append(layouts, layout)
	}
	return layouts
}

// AsyncScalarOutcomeContractProjectionV4 is the canonical projection of this
// package: status, header, canonical layouts, and presence rules.
func AsyncScalarOutcomeContractProjectionV4() string {
	var out strings.Builder
	fmt.Fprintf(&out, "schema=%s\nstatus=%s\nselection=%s\n", AsyncScalarOutcomeSchemaV4,
		AsyncScalarOutcomeStatusV4, AsyncScalarOutcomeSelectionV4)
	out.WriteString("successor=async_task_typed_carriers_successor_v4.md#4\n")
	fmt.Fprintf(&out, "candidate_abi=%d\ncandidate_header_bytes=%d\n",
		AsyncScalarCandidateABIV4, AsyncScalarCandidateHeaderBytesV4)
	out.WriteString("candidate_commit=outcome_last\nsidecars=none\nbirths=none\n")
	out.WriteString("presence=success:result;source_failed:error;" +
		"construction_failed:none;cancelled:none\n")
	plan := AsyncScalarTransferPlanDigestV4()
	fmt.Fprintf(&out, "transfer_plan=%x\n", plan)
	for _, layout := range AsyncScalarCanonicalLayoutsV4() {
		fmt.Fprintf(&out, "layout=%s,%s,%d,%s\n", layout.Kind, layout.TypeName, layout.Size,
			layout.Digest)
	}
	return out.String()
}

// AsyncScalarOutcomeContractDigestV4 is the canonical digest of the projection.
func AsyncScalarOutcomeContractDigestV4() string {
	sum := sha256.Sum256([]byte(AsyncScalarOutcomeContractProjectionV4()))
	return "async-scalar-outcome:sha256:" + hex.EncodeToString(sum[:])
}

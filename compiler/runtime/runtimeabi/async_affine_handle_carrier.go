package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"reflect"
	"strings"
)

// The D4-P8 legacy affine handle carriers of
// async_task_typed_carriers_successor_v4.md sections 2 and 7. The contract is
// UNSELECTED_CONTRACT: these definitions select no runtime, admit no source,
// and lift neither ASYNCV2001 nor ASYNCV1001. task.i32, actor, and task.group
// keep their legacy source layouts. None of them is the full-generation,
// scope-subordinate Task, a TaskScope, or a typed Actor reference.
const (
	AsyncAffineHandleSchemaV4    = "tetra.async-affine-handle-carrier.v4"
	AsyncAffineHandleStatusV4    = "UNSELECTED_CONTRACT"
	AsyncAffineHandleSelectionV4 = "NONE"

	AsyncAffineCarrierAlignV4 = 8
	AsyncAffineSlotBytesV4    = 8
	AsyncAffineProofBytesV4   = 24
)

// AsyncAffineKindV4 is the AffineProofV4 kind of section 2.
type AsyncAffineKindV4 uint32

const (
	AsyncAffineKindLegacyTaskI32V4   AsyncAffineKindV4 = 1
	AsyncAffineKindActorV4           AsyncAffineKindV4 = 2
	AsyncAffineKindLegacyTaskGroupV4 AsyncAffineKindV4 = 3
)

// AsyncAffineKindsV4 lists the three closed affine kinds in kind order.
var AsyncAffineKindsV4 = []AsyncAffineKindV4{
	AsyncAffineKindLegacyTaskI32V4,
	AsyncAffineKindActorV4,
	AsyncAffineKindLegacyTaskGroupV4,
}

// AsyncAffineWrapperV4 is the source shape around the one affine leaf.
type AsyncAffineWrapperV4 string

const (
	AsyncAffineWrapperDirectV4   AsyncAffineWrapperV4 = "direct"
	AsyncAffineWrapperOptionalV4 AsyncAffineWrapperV4 = "optional"
	AsyncAffineWrapperBoxV4      AsyncAffineWrapperV4 = "box"
	AsyncAffineWrapperGenericV4  AsyncAffineWrapperV4 = "generic"
	AsyncAffineWrapperEnumV4     AsyncAffineWrapperV4 = "enum"
)

// AsyncAffineWrappersV4 lists the five section-7 wrappers in table order.
var AsyncAffineWrappersV4 = []AsyncAffineWrapperV4{
	AsyncAffineWrapperDirectV4,
	AsyncAffineWrapperOptionalV4,
	AsyncAffineWrapperBoxV4,
	AsyncAffineWrapperGenericV4,
	AsyncAffineWrapperEnumV4,
}

type AsyncAffineFieldRoleV4 string

const (
	AsyncAffineFieldTaskHandleV4      AsyncAffineFieldRoleV4 = "legacy_task_handle_u32"
	AsyncAffineFieldTaskErrorV4       AsyncAffineFieldRoleV4 = "legacy_task_error_i32"
	AsyncAffineFieldActorSlotRouteV4  AsyncAffineFieldRoleV4 = "actor_slot_route_u64"
	AsyncAffineFieldActorGenerationV4 AsyncAffineFieldRoleV4 = "actor_generation_u64"
	AsyncAffineFieldGroupHandleV4     AsyncAffineFieldRoleV4 = "legacy_group_handle_u32"
	AsyncAffineFieldOptionalTagV4     AsyncAffineFieldRoleV4 = "optional_tag"
	AsyncAffineFieldEnumOrdinalV4     AsyncAffineFieldRoleV4 = "enum_ordinal_u32"
	AsyncAffineFieldProofKindV4       AsyncAffineFieldRoleV4 = "affine_kind_u32"
	AsyncAffineFieldProofReservedV4   AsyncAffineFieldRoleV4 = "affine_reserved_u32"
	AsyncAffineFieldProofClaimV4      AsyncAffineFieldRoleV4 = "affine_claim_u64"
	AsyncAffineFieldProofGenerationV4 AsyncAffineFieldRoleV4 = "affine_claim_generation_u64"
)

// AsyncAffineDropOpV4 is one step of an exact legacy drop descriptor.
type AsyncAffineDropOpV4 string

const (
	// AsyncAffineDropConsumeActorRightV4 consumes the local affine actor right.
	// It never stops the actor.
	AsyncAffineDropConsumeActorRightV4 AsyncAffineDropOpV4 = "consume_actor_right"
	AsyncAffineDropCancelTaskV4        AsyncAffineDropOpV4 = "cancel_legacy_task"
	AsyncAffineDropDrainTaskV4         AsyncAffineDropOpV4 = "drain_legacy_task"
	AsyncAffineDropCancelGroupV4       AsyncAffineDropOpV4 = "cancel_legacy_group"
	AsyncAffineDropDrainGroupV4        AsyncAffineDropOpV4 = "drain_legacy_group"
	AsyncAffineDropCloseGroupV4        AsyncAffineDropOpV4 = "close_legacy_group"
)

// AsyncAffineLegacyDropV4 returns the exact legacy drop descriptor of kind:
// actor consumes its right without a stop, a task cancels and drains, and a
// group cancels, drains, and closes.
func AsyncAffineLegacyDropV4(kind AsyncAffineKindV4) ([]AsyncAffineDropOpV4, error) {
	switch kind {
	case AsyncAffineKindLegacyTaskI32V4:
		return []AsyncAffineDropOpV4{AsyncAffineDropCancelTaskV4, AsyncAffineDropDrainTaskV4}, nil
	case AsyncAffineKindActorV4:
		return []AsyncAffineDropOpV4{AsyncAffineDropConsumeActorRightV4}, nil
	case AsyncAffineKindLegacyTaskGroupV4:
		return []AsyncAffineDropOpV4{
			AsyncAffineDropCancelGroupV4,
			AsyncAffineDropDrainGroupV4,
			AsyncAffineDropCloseGroupV4,
		}, nil
	default:
		return nil, fmt.Errorf("async affine carrier v4: unknown affine kind %d", kind)
	}
}

// AsyncAffineKindNameV4 is the projection name of kind.
func AsyncAffineKindNameV4(kind AsyncAffineKindV4) string {
	switch kind {
	case AsyncAffineKindLegacyTaskI32V4:
		return "legacy_task_i32"
	case AsyncAffineKindActorV4:
		return "actor"
	case AsyncAffineKindLegacyTaskGroupV4:
		return "legacy_task_group"
	default:
		return ""
	}
}

// AsyncAffineKindForTypeV4 maps a legacy source type name to its kind.
func AsyncAffineKindForTypeV4(typeName string) (AsyncAffineKindV4, bool) {
	switch typeName {
	case "task.i32":
		return AsyncAffineKindLegacyTaskI32V4, true
	case "actor":
		return AsyncAffineKindActorV4, true
	case "task.group":
		return AsyncAffineKindLegacyTaskGroupV4, true
	default:
		return 0, false
	}
}

// AsyncAffineLegacySlotsV4 is the legacy source-slot count of kind.
func AsyncAffineLegacySlotsV4(kind AsyncAffineKindV4) uint32 {
	switch kind {
	case AsyncAffineKindLegacyTaskI32V4, AsyncAffineKindActorV4:
		return 2
	case AsyncAffineKindLegacyTaskGroupV4:
		return 1
	default:
		return 0
	}
}

// AsyncAffineCarrierFieldV4 is one 8-byte source slot or one 4- or 8-byte
// AffineProofV4 field. A field whose Guard field does not hold GuardValue is
// inactive, and every byte of it is zero.
type AsyncAffineCarrierFieldV4 struct {
	Path       string                 `json:"path"`
	Role       AsyncAffineFieldRoleV4 `json:"role"`
	Offset     uint32                 `json:"offset"`
	Width      uint32                 `json:"width"`
	Guard      string                 `json:"guard,omitempty"`
	GuardValue uint64                 `json:"guard_value,omitempty"`
}

// AsyncAffineCarrierLayoutV4 is one exact section-7 carrier. It has one
// affine leaf and no owned or view leaf: carrier_bytes = 8*S + 24*A.
type AsyncAffineCarrierLayoutV4 struct {
	Schema         string                      `json:"schema"`
	Kind           AsyncAffineKindV4           `json:"kind"`
	Wrapper        AsyncAffineWrapperV4        `json:"wrapper"`
	TypeName       string                      `json:"type_name"`
	FieldName      string                      `json:"field_name,omitempty"`
	CaseCount      uint32                      `json:"case_count,omitempty"`
	PayloadOrdinal uint32                      `json:"payload_ordinal,omitempty"`
	Size           uint32                      `json:"size"`
	Align          uint32                      `json:"align"`
	SourceSlots    uint32                      `json:"source_slots"`
	OwnedLeaves    uint32                      `json:"owned_leaves"`
	ViewLeaves     uint32                      `json:"view_leaves"`
	AffineLeaves   uint32                      `json:"affine_leaves"`
	LeafPath       string                      `json:"leaf_path"`
	ProofOffset    uint32                      `json:"proof_offset"`
	Fields         []AsyncAffineCarrierFieldV4 `json:"fields"`
	Drop           []AsyncAffineDropOpV4       `json:"drop"`
	Digest         string                      `json:"digest"`
}

// AsyncAffineHandleBitsV4 is the legacy source value of one affine leaf.
// Handle is the task or group handle; SpawnError is the task spawn error;
// SlotRoute and ActorGeneration are the actor words.
type AsyncAffineHandleBitsV4 struct {
	Handle          uint32
	SpawnError      int32
	SlotRoute       uint64
	ActorGeneration uint64
}

// AsyncAffineProofV4 is the decoded 24-byte affine claim sidecar.
type AsyncAffineProofV4 struct {
	Kind            AsyncAffineKindV4
	Claim           uint64
	ClaimGeneration uint64
}

// AsyncAffineCarrierValueV4 is the decoded value of one carrier. Present is
// the optional some tag or the enum payload case; a direct, Box, or generic
// carrier is always present. An absent leaf has zero handle and proof.
type AsyncAffineCarrierValueV4 struct {
	Present bool
	Ordinal uint32
	Handle  AsyncAffineHandleBitsV4
	Proof   AsyncAffineProofV4
}

// AsyncAffineLegacyRowV4 is the live legacy resource row that owns the right
// a present leaf names, with the one carrier claim installed on it.
type AsyncAffineLegacyRowV4 struct {
	Kind            AsyncAffineKindV4
	Live            bool
	Handle          AsyncAffineHandleBitsV4
	Claim           uint64
	ClaimGeneration uint64
}

// NewAsyncAffineCarrierLayoutV4 builds the exact layout of kind inside
// wrapper. fieldName is the Box or generic-struct field, or the enum payload
// case; it is empty for direct, optional, and a bare generic T. caseCount and
// payloadOrdinal are nonzero only where an enum needs them.
func NewAsyncAffineCarrierLayoutV4(
	kind AsyncAffineKindV4,
	wrapper AsyncAffineWrapperV4,
	typeName string,
	fieldName string,
	caseCount uint32,
	payloadOrdinal uint32,
) (AsyncAffineCarrierLayoutV4, error) {
	fail := func(format string, args ...any) (AsyncAffineCarrierLayoutV4, error) {
		return AsyncAffineCarrierLayoutV4{}, fmt.Errorf(
			"async affine carrier v4: "+format, args...)
	}
	drop, err := AsyncAffineLegacyDropV4(kind)
	if err != nil {
		return AsyncAffineCarrierLayoutV4{}, err
	}
	if typeName == "" || strings.ContainsAny(typeName, "\n\r,") {
		return fail("invalid type name %q", typeName)
	}
	if strings.ContainsAny(fieldName, "\n\r,.#$ ") {
		return fail("invalid field name %q", fieldName)
	}
	if wrapper != AsyncAffineWrapperEnumV4 && (caseCount != 0 || payloadOrdinal != 0) {
		return fail("%s carrier has an enum case count", wrapper)
	}
	payload := AsyncAffineLegacySlotsV4(kind)
	leaf, base, guard, guardValue := "$", uint32(0), "", uint64(0)
	var fields []AsyncAffineCarrierFieldV4
	switch wrapper {
	case AsyncAffineWrapperDirectV4:
		if fieldName != "" {
			return fail("direct carrier has a field name")
		}
	case AsyncAffineWrapperOptionalV4:
		if fieldName != "" {
			return fail("optional carrier has a field name")
		}
		leaf, guard, guardValue = "$.some", "$.tag", 1
	case AsyncAffineWrapperBoxV4:
		if fieldName == "" {
			return fail("Box carrier has no field name")
		}
		leaf = "$." + fieldName
	case AsyncAffineWrapperGenericV4:
		if fieldName != "" {
			leaf = "$." + fieldName
		}
	case AsyncAffineWrapperEnumV4:
		if fieldName == "" || caseCount == 0 || caseCount > math.MaxInt32 ||
			payloadOrdinal >= caseCount {
			return fail("enum carrier case %q ordinal %d of %d cases", fieldName,
				payloadOrdinal, caseCount)
		}
		leaf, base = "$."+fieldName, AsyncAffineSlotBytesV4
		guard, guardValue = "$.ordinal", uint64(payloadOrdinal)
		fields = append(fields, AsyncAffineCarrierFieldV4{
			Path: "$.ordinal", Role: AsyncAffineFieldEnumOrdinalV4, Width: 8,
		})
	default:
		return fail("unknown wrapper %q", wrapper)
	}
	field := func(suffix string, role AsyncAffineFieldRoleV4, offset uint32, width uint32) {
		fields = append(fields, AsyncAffineCarrierFieldV4{
			Path: leaf + suffix, Role: role, Offset: offset, Width: width,
			Guard: guard, GuardValue: guardValue,
		})
	}
	switch kind {
	case AsyncAffineKindLegacyTaskI32V4:
		field(".handle", AsyncAffineFieldTaskHandleV4, base, 8)
		field(".error", AsyncAffineFieldTaskErrorV4, base+8, 8)
	case AsyncAffineKindActorV4:
		field(".slot_route", AsyncAffineFieldActorSlotRouteV4, base, 8)
		field(".generation", AsyncAffineFieldActorGenerationV4, base+8, 8)
	case AsyncAffineKindLegacyTaskGroupV4:
		field(".handle", AsyncAffineFieldGroupHandleV4, base, 8)
	}
	slots := base/AsyncAffineSlotBytesV4 + payload
	if wrapper == AsyncAffineWrapperOptionalV4 {
		fields = append(fields, AsyncAffineCarrierFieldV4{
			Path: "$.tag", Role: AsyncAffineFieldOptionalTagV4,
			Offset: slots * AsyncAffineSlotBytesV4, Width: 8,
		})
		slots++
	}
	proof := slots * AsyncAffineSlotBytesV4
	field("#affine.kind", AsyncAffineFieldProofKindV4, proof, 4)
	field("#affine.reserved", AsyncAffineFieldProofReservedV4, proof+4, 4)
	field("#affine.claim", AsyncAffineFieldProofClaimV4, proof+8, 8)
	field("#affine.generation", AsyncAffineFieldProofGenerationV4, proof+16, 8)
	layout := AsyncAffineCarrierLayoutV4{
		Schema:         AsyncAffineHandleSchemaV4,
		Kind:           kind,
		Wrapper:        wrapper,
		TypeName:       typeName,
		FieldName:      fieldName,
		CaseCount:      caseCount,
		PayloadOrdinal: payloadOrdinal,
		Size:           proof + AsyncAffineProofBytesV4,
		Align:          AsyncAffineCarrierAlignV4,
		SourceSlots:    slots,
		AffineLeaves:   1,
		LeafPath:       leaf,
		ProofOffset:    proof,
		Fields:         fields,
		Drop:           drop,
	}
	layout.Digest = asyncAffineLayoutDigestV4(layout)
	return layout, nil
}

// ValidateAsyncAffineCarrierLayoutV4 rejects every layout that is not the
// exact rebuild of its kind, wrapper, type, field, and enum case facts.
func ValidateAsyncAffineCarrierLayoutV4(layout AsyncAffineCarrierLayoutV4) error {
	rebuilt, err := NewAsyncAffineCarrierLayoutV4(
		layout.Kind,
		layout.Wrapper,
		layout.TypeName,
		layout.FieldName,
		layout.CaseCount,
		layout.PayloadOrdinal,
	)
	if err != nil {
		return err
	}
	if layout.Digest != asyncAffineLayoutDigestV4(layout) {
		return fmt.Errorf("async affine carrier v4: layout digest mismatch")
	}
	if !reflect.DeepEqual(layout, rebuilt) {
		return fmt.Errorf(
			"async affine carrier v4: layout %q is not the exact %s %s carrier",
			layout.TypeName,
			layout.Wrapper,
			AsyncAffineKindNameV4(layout.Kind),
		)
	}
	expected := AsyncAffineSlotBytesV4*layout.SourceSlots +
		AsyncAffineProofBytesV4*layout.AffineLeaves
	if layout.Size != expected || layout.OwnedLeaves != 0 || layout.ViewLeaves != 0 {
		return fmt.Errorf("async affine carrier v4: size is not 8*S+24*A")
	}
	return nil
}

const asyncAffineLayoutPrefixV4 = "async-affine-carrier:sha256:"

func asyncAffineLayoutDigestV4(layout AsyncAffineCarrierLayoutV4) string {
	var out bytes.Buffer
	fmt.Fprintf(&out, "schema=%s\nkind=%d\nwrapper=%s\ntype=%s\nfield=%s\n", layout.Schema,
		layout.Kind, layout.Wrapper, layout.TypeName, layout.FieldName)
	fmt.Fprintf(&out, "cases=%d\npayload_ordinal=%d\nsize=%d\nalign=%d\nslots=%d\n",
		layout.CaseCount, layout.PayloadOrdinal, layout.Size, layout.Align,
		layout.SourceSlots)
	fmt.Fprintf(&out, "owned=%d\nview=%d\naffine=%d\nleaf=%s\nproof=%d\n",
		layout.OwnedLeaves, layout.ViewLeaves, layout.AffineLeaves, layout.LeafPath,
		layout.ProofOffset)
	for _, field := range layout.Fields {
		fmt.Fprintf(&out, "slot=%s,%s,%d,%d,%s,%d\n", field.Path, field.Role, field.Offset,
			field.Width, field.Guard, field.GuardValue)
	}
	for _, op := range layout.Drop {
		fmt.Fprintf(&out, "affine_drop=%s\n", op)
	}
	out.WriteString("release=none\nlease=none\nallocation_births=0\n")
	sum := sha256.Sum256(out.Bytes())
	return asyncAffineLayoutPrefixV4 + hex.EncodeToString(sum[:])
}

// DigestBytes returns the 32-byte carrier-layout identity.
func (layout AsyncAffineCarrierLayoutV4) DigestBytes() [32]byte {
	var out [32]byte
	raw, err := hex.DecodeString(strings.TrimPrefix(layout.Digest, asyncAffineLayoutPrefixV4))
	if err == nil && len(raw) == len(out) {
		copy(out[:], raw)
	}
	return out
}

// AsyncAffineDescriptorDigestV4 is the result descriptor identity of one
// carrier. It binds the type, layout, and exact legacy drop descriptor.
func AsyncAffineDescriptorDigestV4(layout AsyncAffineCarrierLayoutV4) [32]byte {
	var out strings.Builder
	out.WriteString("schema=tetra.async-affine-descriptor.v4\ntype=" + layout.TypeName +
		"\nlayout=" + layout.Digest + "\n")
	for _, op := range layout.Drop {
		out.WriteString("affine_drop=" + string(op) + "\n")
	}
	return sha256.Sum256([]byte(out.String()))
}

// EncodeAsyncAffineCarrierV4 writes value in the exact layout. An absent leaf
// and every inactive byte are zero.
func EncodeAsyncAffineCarrierV4(
	layout AsyncAffineCarrierLayoutV4,
	value AsyncAffineCarrierValueV4,
) ([]byte, error) {
	if err := ValidateAsyncAffineCarrierLayoutV4(layout); err != nil {
		return nil, err
	}
	switch layout.Wrapper {
	case AsyncAffineWrapperEnumV4:
		if value.Present != (value.Ordinal == layout.PayloadOrdinal) {
			return nil, fmt.Errorf("async affine carrier v4: enum presence disagrees "+
				"with ordinal %d", value.Ordinal)
		}
	case AsyncAffineWrapperOptionalV4:
		if value.Ordinal != 0 {
			return nil, fmt.Errorf("async affine carrier v4: optional has an ordinal")
		}
	default:
		if !value.Present || value.Ordinal != 0 {
			return nil, fmt.Errorf("async affine carrier v4: %s leaf is always present",
				layout.Wrapper)
		}
	}
	if !value.Present && (value.Handle != (AsyncAffineHandleBitsV4{}) ||
		value.Proof != (AsyncAffineProofV4{})) {
		return nil, fmt.Errorf("async affine carrier v4: absent leaf carries a value")
	}
	raw := make([]byte, layout.Size)
	for _, field := range layout.Fields {
		var word uint64
		switch field.Role {
		case AsyncAffineFieldTaskHandleV4, AsyncAffineFieldGroupHandleV4:
			word = uint64(value.Handle.Handle)
		case AsyncAffineFieldTaskErrorV4:
			word = uint64(uint32(value.Handle.SpawnError))
		case AsyncAffineFieldActorSlotRouteV4:
			word = value.Handle.SlotRoute
		case AsyncAffineFieldActorGenerationV4:
			word = value.Handle.ActorGeneration
		case AsyncAffineFieldOptionalTagV4:
			if value.Present {
				word = 1
			}
		case AsyncAffineFieldEnumOrdinalV4:
			word = uint64(value.Ordinal)
		case AsyncAffineFieldProofKindV4:
			word = uint64(value.Proof.Kind)
		case AsyncAffineFieldProofClaimV4:
			word = value.Proof.Claim
		case AsyncAffineFieldProofGenerationV4:
			word = value.Proof.ClaimGeneration
		}
		asyncAffinePutV4(raw[field.Offset:], field.Width, word)
	}
	decoded, err := DecodeAsyncAffineCarrierV4(layout, raw)
	if err != nil {
		return nil, err
	}
	if decoded != value {
		return nil, fmt.Errorf("async affine carrier v4: value carries bits outside the %s "+
			"%s layout", layout.Wrapper, AsyncAffineKindNameV4(layout.Kind))
	}
	return raw, nil
}

func asyncAffinePutV4(dst []byte, width uint32, word uint64) {
	if width == 4 {
		binary.LittleEndian.PutUint32(dst, uint32(word))
		return
	}
	binary.LittleEndian.PutUint64(dst, word)
}

func asyncAffineGetV4(src []byte, width uint32) uint64 {
	if width == 4 {
		return uint64(binary.LittleEndian.Uint32(src))
	}
	return binary.LittleEndian.Uint64(src)
}

// DecodeAsyncAffineCarrierV4 validates every byte of raw against layout. A
// present leaf must be a live legacy right with a complete claim of the
// layout's own kind.
func DecodeAsyncAffineCarrierV4(
	layout AsyncAffineCarrierLayoutV4,
	raw []byte,
) (AsyncAffineCarrierValueV4, error) {
	fail := func(format string, args ...any) (AsyncAffineCarrierValueV4, error) {
		return AsyncAffineCarrierValueV4{}, fmt.Errorf(
			"async affine carrier v4: "+format, args...)
	}
	if err := ValidateAsyncAffineCarrierLayoutV4(layout); err != nil {
		return AsyncAffineCarrierValueV4{}, err
	}
	if uint32(len(raw)) != layout.Size {
		return fail("%d bytes, want %d", len(raw), layout.Size)
	}
	words := map[string]uint64{}
	for _, field := range layout.Fields {
		words[field.Path] = asyncAffineGetV4(raw[field.Offset:], field.Width)
	}
	value := AsyncAffineCarrierValueV4{Present: true}
	for _, field := range layout.Fields {
		word := words[field.Path]
		switch field.Role {
		case AsyncAffineFieldOptionalTagV4:
			if word > 1 {
				return fail("%s tag %d is not none=0 or some=1", field.Path, word)
			}
			value.Present = word == 1
		case AsyncAffineFieldEnumOrdinalV4:
			if word >= uint64(layout.CaseCount) {
				return fail("ordinal %d outside %d cases", word, layout.CaseCount)
			}
			value.Ordinal = uint32(word)
			value.Present = value.Ordinal == layout.PayloadOrdinal
		}
	}
	for _, field := range layout.Fields {
		word := words[field.Path]
		if field.Guard != "" && words[field.Guard] != field.GuardValue {
			if word != 0 {
				return fail("inactive %s is nonzero", field.Path)
			}
			continue
		}
		switch field.Role {
		case AsyncAffineFieldTaskHandleV4, AsyncAffineFieldGroupHandleV4:
			if word>>32 != 0 || word == 0 {
				return fail("%s %#x is not a live one-based low-u32 handle", field.Path, word)
			}
			value.Handle.Handle = uint32(word)
		case AsyncAffineFieldTaskErrorV4:
			if word != 0 {
				return fail("live task.i32 %s has spawn error %#x", field.Path, word)
			}
		case AsyncAffineFieldActorSlotRouteV4:
			value.Handle.SlotRoute = word
		case AsyncAffineFieldActorGenerationV4:
			if word == 0 {
				return fail("%s actor generation is zero", field.Path)
			}
			value.Handle.ActorGeneration = word
		case AsyncAffineFieldProofKindV4:
			if AsyncAffineKindV4(word) != layout.Kind {
				return fail("%s kind %d substitutes %s", field.Path, word,
					AsyncAffineKindNameV4(layout.Kind))
			}
			value.Proof.Kind = layout.Kind
		case AsyncAffineFieldProofReservedV4:
			if word != 0 {
				return fail("%s is nonzero", field.Path)
			}
		case AsyncAffineFieldProofClaimV4:
			if word == 0 {
				return fail("%s is zero", field.Path)
			}
			value.Proof.Claim = word
		case AsyncAffineFieldProofGenerationV4:
			if word == 0 || word == math.MaxUint64 {
				return fail("%s %#x is zero or cannot advance without wrapping",
					field.Path, word)
			}
			value.Proof.ClaimGeneration = word
		}
	}
	return value, nil
}

// ValidateAsyncAffineLegacyRowV4 binds a decoded value to the legacy row
// that owns its right. A present leaf needs a live row of the same kind with
// the same source bits and the same installed claim; any difference is a
// stale legacy row or a kind substitution. An absent leaf names no row.
func ValidateAsyncAffineLegacyRowV4(
	layout AsyncAffineCarrierLayoutV4,
	value AsyncAffineCarrierValueV4,
	row *AsyncAffineLegacyRowV4,
) error {
	if err := ValidateAsyncAffineCarrierLayoutV4(layout); err != nil {
		return err
	}
	if !value.Present {
		if row != nil {
			return fmt.Errorf("async affine carrier v4: absent leaf names a legacy row")
		}
		return nil
	}
	switch {
	case row == nil:
		return fmt.Errorf("async affine carrier v4: present leaf has no legacy row")
	case row.Kind != layout.Kind || value.Proof.Kind != layout.Kind:
		return fmt.Errorf("async affine carrier v4: legacy row kind %d substitutes %s",
			row.Kind, AsyncAffineKindNameV4(layout.Kind))
	case !row.Live:
		return fmt.Errorf("async affine carrier v4: stale legacy row")
	case row.Handle != value.Handle:
		return fmt.Errorf("async affine carrier v4: legacy row source bits differ")
	case row.Claim != value.Proof.Claim || row.ClaimGeneration != value.Proof.ClaimGeneration:
		return fmt.Errorf("async affine carrier v4: claim is not the installed claim")
	}
	return nil
}

// AsyncAffineErrorLayoutV4 is the section-4 checked-error carrier of a P8
// Task: a no-payload error enum in one 8-byte slot, ordinal_u32 at offset 0
// and every other byte zero. It has no owned, view, or affine leaf. It is a
// P8-local copy, so this unselected package binds no other package's names.
type AsyncAffineErrorLayoutV4 struct {
	Schema        string `json:"schema"`
	TypeName      string `json:"type_name"`
	CaseCount     uint32 `json:"case_count"`
	Size          uint32 `json:"size"`
	Align         uint32 `json:"align"`
	SourceSlots   uint32 `json:"source_slots"`
	OwnedLeaves   uint32 `json:"owned_leaves"`
	ViewLeaves    uint32 `json:"view_leaves"`
	AffineLeaves  uint32 `json:"affine_leaves"`
	OrdinalPath   string `json:"ordinal_path"`
	OrdinalOffset uint32 `json:"ordinal_offset"`
	OrdinalWidth  uint32 `json:"ordinal_width"`
	Digest        string `json:"digest"`
}

// NewAsyncAffineErrorLayoutV4 builds the exact error-enum carrier of the
// checked enum typeName with caseCount cases.
func NewAsyncAffineErrorLayoutV4(
	typeName string,
	caseCount uint32,
) (AsyncAffineErrorLayoutV4, error) {
	if typeName == "" || strings.ContainsAny(typeName, "\n\r,") {
		return AsyncAffineErrorLayoutV4{}, fmt.Errorf(
			"async affine error v4: invalid type name %q", typeName)
	}
	if caseCount == 0 || caseCount == math.MaxUint32 {
		return AsyncAffineErrorLayoutV4{}, fmt.Errorf(
			"async affine error v4: %q has case count %d", typeName, caseCount)
	}
	layout := AsyncAffineErrorLayoutV4{
		Schema:       AsyncAffineHandleSchemaV4,
		TypeName:     typeName,
		CaseCount:    caseCount,
		Size:         AsyncAffineSlotBytesV4,
		Align:        AsyncAffineCarrierAlignV4,
		SourceSlots:  1,
		OrdinalPath:  "$",
		OrdinalWidth: 4,
	}
	layout.Digest = asyncAffineErrorLayoutDigestV4(layout)
	return layout, nil
}

// ValidateAsyncAffineErrorLayoutV4 rejects every error layout that is not the
// exact rebuild of its type and case count.
func ValidateAsyncAffineErrorLayoutV4(layout AsyncAffineErrorLayoutV4) error {
	rebuilt, err := NewAsyncAffineErrorLayoutV4(layout.TypeName, layout.CaseCount)
	if err != nil {
		return err
	}
	if layout.Digest != asyncAffineErrorLayoutDigestV4(layout) {
		return fmt.Errorf("async affine error v4: layout digest mismatch")
	}
	if layout != rebuilt {
		return fmt.Errorf("async affine error v4: layout %q is not the exact error enum",
			layout.TypeName)
	}
	return nil
}

const asyncAffineErrorLayoutPrefixV4 = "async-affine-error:sha256:"

func asyncAffineErrorLayoutDigestV4(layout AsyncAffineErrorLayoutV4) string {
	var out bytes.Buffer
	fmt.Fprintf(&out, "schema=%s\ntype=%s\ncases=%d\nsize=%d\nalign=%d\nslots=%d\n",
		layout.Schema, layout.TypeName, layout.CaseCount, layout.Size, layout.Align,
		layout.SourceSlots)
	fmt.Fprintf(&out, "owned=%d\nview=%d\naffine=%d\nordinal=%s,%d,%d\n",
		layout.OwnedLeaves, layout.ViewLeaves, layout.AffineLeaves, layout.OrdinalPath,
		layout.OrdinalOffset, layout.OrdinalWidth)
	out.WriteString("release=none\nlease=none\naffine_drop=none\nallocation_births=0\n")
	sum := sha256.Sum256(out.Bytes())
	return asyncAffineErrorLayoutPrefixV4 + hex.EncodeToString(sum[:])
}

// AsyncAffineCanonicalLayoutsV4 returns the fifteen section-7 rows: each
// kind in each wrapper, over canonical type names.
func AsyncAffineCanonicalLayoutsV4() []AsyncAffineCarrierLayoutV4 {
	names := map[AsyncAffineKindV4]string{
		AsyncAffineKindLegacyTaskI32V4:   "task.i32",
		AsyncAffineKindActorV4:           "actor",
		AsyncAffineKindLegacyTaskGroupV4: "task.group",
	}
	layouts := make([]AsyncAffineCarrierLayoutV4, 0, 15)
	for _, kind := range AsyncAffineKindsV4 {
		name := names[kind]
		rows := []struct {
			wrapper  AsyncAffineWrapperV4
			typeName string
			field    string
			cases    uint32
		}{
			{AsyncAffineWrapperDirectV4, name, "", 0},
			{AsyncAffineWrapperOptionalV4, name + "?", "", 0},
			{AsyncAffineWrapperBoxV4, "Box<" + name + ">", "value", 0},
			{AsyncAffineWrapperGenericV4, "wrap<T=" + name + ">", "", 0},
			{AsyncAffineWrapperEnumV4, "Slot<" + name + ">", "ready", 2},
		}
		for _, row := range rows {
			layout, err := NewAsyncAffineCarrierLayoutV4(kind, row.wrapper, row.typeName,
				row.field, row.cases, 0)
			if err != nil {
				panic(err)
			}
			layouts = append(layouts, layout)
		}
	}
	return layouts
}

// AsyncAffineHandleContractProjectionV4 is the canonical projection of this
// package: status, proof layout, drop descriptors, and canonical layouts.
func AsyncAffineHandleContractProjectionV4() string {
	var out strings.Builder
	fmt.Fprintf(&out, "schema=%s\nstatus=%s\nselection=%s\n", AsyncAffineHandleSchemaV4,
		AsyncAffineHandleStatusV4, AsyncAffineHandleSelectionV4)
	out.WriteString("successor=async_task_typed_carriers_successor_v4.md#7\n")
	out.WriteString("affine_proof=kind_u32@0,reserved_u32@4,claim_u64@8,generation_u64@16\n")
	out.WriteString("carrier_bytes=8*S+24*A\nallocation_births=0\n")
	out.WriteString("move=install_one_claim;committed_move_clears_source_claim_first\n")
	out.WriteString("fatal=duplicate_move,copied_claim,stale_legacy_row,kind_substitution," +
		"second_drop\n")
	for _, kind := range AsyncAffineKindsV4 {
		drop, _ := AsyncAffineLegacyDropV4(kind)
		ops := make([]string, len(drop))
		for i, op := range drop {
			ops[i] = string(op)
		}
		fmt.Fprintf(&out, "kind=%d,%s,slots=%d,drop=%s\n", kind, AsyncAffineKindNameV4(kind),
			AsyncAffineLegacySlotsV4(kind), strings.Join(ops, "+"))
	}
	for _, layout := range AsyncAffineCanonicalLayoutsV4() {
		fmt.Fprintf(&out, "layout=%s,%s,%d,%s\n", layout.Wrapper, layout.TypeName,
			layout.Size, layout.Digest)
	}
	return out.String()
}

// AsyncAffineHandleContractDigestV4 is the canonical digest of the projection.
func AsyncAffineHandleContractDigestV4() string {
	sum := sha256.Sum256([]byte(AsyncAffineHandleContractProjectionV4()))
	return "async-affine-handle:sha256:" + hex.EncodeToString(sum[:])
}

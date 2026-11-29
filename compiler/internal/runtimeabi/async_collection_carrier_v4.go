package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/bits"
	"reflect"
	"strings"
)

// The D4-P6 wider and wrapped collection carriers of
// async_task_typed_carriers_successor_v4.md sections 2 and 5. The contract is
// UNSELECTED_CONTRACT: these definitions select no runtime, admit no source,
// and lift neither ASYNCV2001 nor ASYNCV1001.
const (
	AsyncCollectionCarrierSchemaV4    = "tetra.async-collection-carrier.v4"
	AsyncCollectionCarrierStatusV4    = "UNSELECTED_CONTRACT"
	AsyncCollectionCarrierSelectionV4 = "NONE"

	AsyncCollectionCarrierAlignV4   = 8
	AsyncCollectionSlotBytesV4      = 8
	AsyncCollectionTokenBytesV4     = 8
	AsyncCollectionViewProofBytesV4 = 24
	AsyncCollectionAffineBytesV4    = 24
	AsyncCollectionLeaseRowBytesV4  = 64

	// AsyncCollectionMaxLengthV4 is INT32_MAX: a length has zero high bits.
	AsyncCollectionMaxLengthV4 = 0x7fffffff
	// AsyncCollectionMaxLogicalBytesV4 is the frozen Task result limit.
	AsyncCollectionMaxLogicalBytesV4 = TaskResultTransferMaxBytesV1

	AsyncCollectionViewStaticV4         = 1
	AsyncCollectionViewParentRetainedV4 = 2

	// Offsets of ViewProofV4 and of the 64-byte immutable lease row.
	AsyncCollectionViewKindOffsetV4       = 0
	AsyncCollectionViewReservedOffsetV4   = 4
	AsyncCollectionViewHandleOffsetV4     = 8
	AsyncCollectionViewGenerationOffsetV4 = 16

	AsyncCollectionLeaseKindOffsetV4             = 0
	AsyncCollectionLeaseReservedOffsetV4         = 4
	AsyncCollectionLeaseHandleOffsetV4           = 8
	AsyncCollectionLeaseGenerationOffsetV4       = 16
	AsyncCollectionLeaseParentHandleOffsetV4     = 24
	AsyncCollectionLeaseParentGenerationOffsetV4 = 32
	AsyncCollectionLeaseSourceTokenOffsetV4      = 40
	AsyncCollectionLeaseSourcePointerOffsetV4    = 48
	AsyncCollectionLeaseSourceLogicalOffsetV4    = 56
)

// Stable refusal codes of the P6 carrier layer.
const (
	AsyncCollectionCodeKindV4      = "ASYNCV4P6A001"
	AsyncCollectionCodeContractV4  = "ASYNCV4P6A002"
	AsyncCollectionCodeFieldV4     = "ASYNCV4P6A003"
	AsyncCollectionCodeSizeV4      = "ASYNCV4P6A004"
	AsyncCollectionCodeDigestV4    = "ASYNCV4P6A005"
	AsyncCollectionCodeSpanV4      = "ASYNCV4P6A006"
	AsyncCollectionCodeGuardV4     = "ASYNCV4P6A007"
	AsyncCollectionCodeInactiveV4  = "ASYNCV4P6A008"
	AsyncCollectionCodeLengthV4    = "ASYNCV4P6A009"
	AsyncCollectionCodePointerV4   = "ASYNCV4P6A010"
	AsyncCollectionCodeTokenV4     = "ASYNCV4P6A011"
	AsyncCollectionCodeViewProofV4 = "ASYNCV4P6A012"
	AsyncCollectionCodeReservedV4  = "ASYNCV4P6A013"
	AsyncCollectionCodeLeaseRowV4  = "ASYNCV4P6A014"
	AsyncCollectionCodeTransferV4  = "ASYNCV4P6A015"
)

// AsyncCollectionCarrierErrorV4 is one stable carrier refusal.
type AsyncCollectionCarrierErrorV4 struct {
	Code   string
	Detail string
}

func (err *AsyncCollectionCarrierErrorV4) Error() string {
	return err.Code + ": async collection carrier v4: " + err.Detail
}

func asyncCollectionErrV4(code, format string, args ...any) error {
	return &AsyncCollectionCarrierErrorV4{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// AsyncCollectionCarrierCodeV4 returns the stable code of err, or "".
func AsyncCollectionCarrierCodeV4(err error) string {
	if typed, ok := err.(*AsyncCollectionCarrierErrorV4); ok {
		return typed.Code
	}
	return ""
}

type AsyncCollectionCarrierKindV4 string

const (
	AsyncCollectionOwnedSliceU8V4      AsyncCollectionCarrierKindV4 = "owned_slice_u8"
	AsyncCollectionOwnedSliceI32V4     AsyncCollectionCarrierKindV4 = "owned_slice_i32"
	AsyncCollectionOwnedSliceU16V4     AsyncCollectionCarrierKindV4 = "owned_slice_u16"
	AsyncCollectionOptionalSliceI32V4  AsyncCollectionCarrierKindV4 = "optional_slice_i32"
	AsyncCollectionBoxSliceI32V4       AsyncCollectionCarrierKindV4 = "box_slice_i32"
	AsyncCollectionGenericSliceI32V4   AsyncCollectionCarrierKindV4 = "generic_slice_i32"
	AsyncCollectionSliceRouteV4        AsyncCollectionCarrierKindV4 = "slice_route"
	AsyncCollectionBorrowedSliceBoolV4 AsyncCollectionCarrierKindV4 = "borrowed_slice_bool"
)

// AsyncCollectionCarrierKindsV4 lists every P6 kind in contract order.
func AsyncCollectionCarrierKindsV4() []AsyncCollectionCarrierKindV4 {
	return []AsyncCollectionCarrierKindV4{
		AsyncCollectionOwnedSliceU8V4,
		AsyncCollectionOwnedSliceI32V4,
		AsyncCollectionOwnedSliceU16V4,
		AsyncCollectionOptionalSliceI32V4,
		AsyncCollectionBoxSliceI32V4,
		AsyncCollectionGenericSliceI32V4,
		AsyncCollectionSliceRouteV4,
		AsyncCollectionBorrowedSliceBoolV4,
	}
}

type AsyncCollectionFieldRoleV4 string

const (
	AsyncCollectionFieldPointerV4   AsyncCollectionFieldRoleV4 = "slice_pointer"
	AsyncCollectionFieldLengthV4    AsyncCollectionFieldRoleV4 = "slice_length"
	AsyncCollectionFieldTagV4       AsyncCollectionFieldRoleV4 = "optional_tag"
	AsyncCollectionFieldOrdinalV4   AsyncCollectionFieldRoleV4 = "enum_ordinal"
	AsyncCollectionFieldTokenV4     AsyncCollectionFieldRoleV4 = "allocation_token"
	AsyncCollectionFieldViewProofV4 AsyncCollectionFieldRoleV4 = "view_proof"
)

// AsyncCollectionCarrierFieldV4 is one source slot or sidecar. Guard names the
// discriminator path whose value must equal GuardValue for the field to be
// active; an inactive field is zero.
type AsyncCollectionCarrierFieldV4 struct {
	Path       string                     `json:"path"`
	Role       AsyncCollectionFieldRoleV4 `json:"role"`
	Offset     uint32                     `json:"offset"`
	Size       uint32                     `json:"size"`
	Guard      string                     `json:"guard,omitempty"`
	GuardValue uint32                     `json:"guard_value"`
}

// AsyncCollectionCarrierLayoutV4 is one exact section-5 carrier.
type AsyncCollectionCarrierLayoutV4 struct {
	Schema       string                          `json:"schema"`
	Status       string                          `json:"status"`
	Selection    string                          `json:"selection"`
	Kind         AsyncCollectionCarrierKindV4    `json:"kind"`
	TypeName     string                          `json:"type_name"`
	LeafName     string                          `json:"leaf_name,omitempty"`
	ElemType     string                          `json:"elem_type"`
	ElemBytes    uint32                          `json:"elem_bytes"`
	Ownership    string                          `json:"ownership"`
	Size         uint32                          `json:"size"`
	Align        uint32                          `json:"align"`
	SourceSlots  uint32                          `json:"source_slots"`
	OwnedLeaves  uint32                          `json:"owned_leaves"`
	ViewLeaves   uint32                          `json:"view_leaves"`
	AffineLeaves uint32                          `json:"affine_leaves"`
	CaseCount    uint32                          `json:"case_count"`
	Fields       []AsyncCollectionCarrierFieldV4 `json:"fields"`
	Digest       string                          `json:"digest"`
}

// AsyncCollectionViewProofV4 is the decoded 24-byte ViewProofV4.
type AsyncCollectionViewProofV4 struct {
	Kind            uint32 `json:"kind"`
	LeaseHandle     uint64 `json:"lease_handle"`
	LeaseGeneration uint64 `json:"lease_generation"`
}

// AsyncCollectionCarrierValueV4 is the decoded source value of one carrier.
// Active is false for a none optional or a payload-free route case.
type AsyncCollectionCarrierValueV4 struct {
	Active  bool                       `json:"active"`
	Ordinal uint32                     `json:"ordinal"`
	Pointer uint64                     `json:"pointer"`
	Length  uint64                     `json:"length"`
	Token   uint64                     `json:"token"`
	View    AsyncCollectionViewProofV4 `json:"view"`
}

// AsyncCollectionLeaseRowV4 is the decoded 64-byte immutable lease row.
type AsyncCollectionLeaseRowV4 struct {
	Kind                  uint32 `json:"kind"`
	LeaseHandle           uint64 `json:"lease_handle"`
	LeaseGeneration       uint64 `json:"lease_generation"`
	ParentOwnerHandle     uint64 `json:"parent_owner_handle"`
	ParentOwnerGeneration uint64 `json:"parent_owner_generation"`
	SourceToken           uint64 `json:"source_token"`
	SourcePointer         uint64 `json:"source_pointer"`
	SourceLogicalBytes    uint64 `json:"source_logical_bytes"`
}

// AsyncCollectionCarrierBytesV4 is the section-2 size formula.
func AsyncCollectionCarrierBytesV4(sourceSlots, owned, views, affine uint32) uint32 {
	return AsyncCollectionSlotBytesV4*sourceSlots + AsyncCollectionTokenBytesV4*owned +
		AsyncCollectionViewProofBytesV4*views + AsyncCollectionAffineBytesV4*affine
}

type asyncCollectionShapeV4 struct {
	typeName  string
	elemType  string
	elemBytes uint32
	borrowed  bool
	wrapped   bool
}

var asyncCollectionShapesV4 = map[AsyncCollectionCarrierKindV4]asyncCollectionShapeV4{
	AsyncCollectionOwnedSliceU8V4:      {"[]u8", "u8", 1, false, false},
	AsyncCollectionOwnedSliceI32V4:     {"[]i32", "i32", 4, false, false},
	AsyncCollectionOwnedSliceU16V4:     {"[]u16", "u16", 2, false, false},
	AsyncCollectionOptionalSliceI32V4:  {"[]i32?", "i32", 4, false, false},
	AsyncCollectionBoxSliceI32V4:       {"", "i32", 4, false, true},
	AsyncCollectionGenericSliceI32V4:   {"[]i32", "i32", 4, false, false},
	AsyncCollectionSliceRouteV4:        {"", "i32", 4, false, true},
	AsyncCollectionBorrowedSliceBoolV4: {"[]bool", "bool", 1, true, false},
}

func asyncCollectionIdentV4(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}

func asyncCollectionNominalV4(name string) bool {
	if name == "" || strings.HasPrefix(name, "[]") || strings.HasSuffix(name, "?") {
		return false
	}
	for _, part := range strings.Split(name, ".") {
		if !asyncCollectionIdentV4(part) {
			return false
		}
	}
	return true
}

// NewAsyncCollectionCarrierLayoutV4 builds the exact section-5 layout of kind
// for the monomorphized checked type typeName. leafName is the one struct
// field of a Box or one-field struct, or the payload case of SliceRoute (case
// ordinal 0 of exactly two cases); it is empty for every other kind.
func NewAsyncCollectionCarrierLayoutV4(
	kind AsyncCollectionCarrierKindV4,
	typeName string,
	leafName string,
) (AsyncCollectionCarrierLayoutV4, error) {
	shape, ok := asyncCollectionShapesV4[kind]
	if !ok {
		return AsyncCollectionCarrierLayoutV4{}, asyncCollectionErrV4(
			AsyncCollectionCodeKindV4, "kind %q is not a P6 carrier", kind)
	}
	if shape.wrapped {
		if !asyncCollectionNominalV4(typeName) || !asyncCollectionIdentV4(leafName) {
			return AsyncCollectionCarrierLayoutV4{}, asyncCollectionErrV4(
				AsyncCollectionCodeKindV4, "%s needs a nominal type and one leaf name", kind)
		}
	} else if typeName != shape.typeName || leafName != "" {
		return AsyncCollectionCarrierLayoutV4{}, asyncCollectionErrV4(
			AsyncCollectionCodeKindV4, "%s is exactly %s without a leaf name", kind, shape.typeName)
	}
	layout := AsyncCollectionCarrierLayoutV4{
		Schema:    AsyncCollectionCarrierSchemaV4,
		Status:    AsyncCollectionCarrierStatusV4,
		Selection: AsyncCollectionCarrierSelectionV4,
		Kind:      kind,
		TypeName:  typeName,
		LeafName:  leafName,
		ElemType:  shape.elemType,
		ElemBytes: shape.elemBytes,
		Ownership: "owned",
		Align:     AsyncCollectionCarrierAlignV4,
	}
	slice := func(root, guard string, value uint32, base uint32) []AsyncCollectionCarrierFieldV4 {
		return []AsyncCollectionCarrierFieldV4{
			{Path: root + ".ptr", Role: AsyncCollectionFieldPointerV4, Offset: base, Size: 8,
				Guard: guard, GuardValue: value},
			{Path: root + ".len", Role: AsyncCollectionFieldLengthV4, Offset: base + 8, Size: 8,
				Guard: guard, GuardValue: value},
		}
	}
	switch kind {
	case AsyncCollectionOwnedSliceU8V4, AsyncCollectionOwnedSliceI32V4,
		AsyncCollectionOwnedSliceU16V4, AsyncCollectionGenericSliceI32V4,
		AsyncCollectionBoxSliceI32V4:
		root := "value"
		if kind == AsyncCollectionBoxSliceI32V4 {
			root = "value." + leafName
		}
		layout.SourceSlots, layout.OwnedLeaves = 2, 1
		layout.Fields = append(slice(root, "", 0, 0), AsyncCollectionCarrierFieldV4{
			Path: root, Role: AsyncCollectionFieldTokenV4, Offset: 16, Size: 8})
	case AsyncCollectionOptionalSliceI32V4:
		layout.SourceSlots, layout.OwnedLeaves = 3, 1
		layout.Fields = append(slice("value.some", "value.tag", 1, 0),
			AsyncCollectionCarrierFieldV4{
				Path: "value.tag", Role: AsyncCollectionFieldTagV4, Offset: 16, Size: 8},
			AsyncCollectionCarrierFieldV4{Path: "value.some", Role: AsyncCollectionFieldTokenV4,
				Offset: 24, Size: 8, Guard: "value.tag", GuardValue: 1})
	case AsyncCollectionSliceRouteV4:
		root := "value." + leafName + ".0"
		layout.SourceSlots, layout.OwnedLeaves, layout.CaseCount = 3, 1, 2
		layout.Fields = append([]AsyncCollectionCarrierFieldV4{{
			Path: "value.ordinal", Role: AsyncCollectionFieldOrdinalV4, Offset: 0, Size: 8,
		}}, slice(root, "value.ordinal", 0, 8)...)
		layout.Fields = append(layout.Fields, AsyncCollectionCarrierFieldV4{
			Path: root, Role: AsyncCollectionFieldTokenV4, Offset: 24, Size: 8,
			Guard: "value.ordinal", GuardValue: 0})
	case AsyncCollectionBorrowedSliceBoolV4:
		layout.Ownership = "borrow"
		layout.SourceSlots, layout.ViewLeaves = 2, 1
		layout.Fields = append(slice("value", "", 0, 0), AsyncCollectionCarrierFieldV4{
			Path: "value", Role: AsyncCollectionFieldViewProofV4, Offset: 16,
			Size: AsyncCollectionViewProofBytesV4})
	}
	layout.Size = AsyncCollectionCarrierBytesV4(
		layout.SourceSlots, layout.OwnedLeaves, layout.ViewLeaves, layout.AffineLeaves)
	layout.Digest = asyncCollectionLayoutDigestV4(layout)
	return layout, nil
}

// ValidateAsyncCollectionCarrierLayoutV4 accepts only the exact rebuild of
// the layout, with its canonical digest.
func ValidateAsyncCollectionCarrierLayoutV4(layout AsyncCollectionCarrierLayoutV4) error {
	if layout.Schema != AsyncCollectionCarrierSchemaV4 ||
		layout.Status != AsyncCollectionCarrierStatusV4 ||
		layout.Selection != AsyncCollectionCarrierSelectionV4 {
		return asyncCollectionErrV4(AsyncCollectionCodeContractV4,
			"layout is not the unselected P6 contract")
	}
	want, err := NewAsyncCollectionCarrierLayoutV4(layout.Kind, layout.TypeName, layout.LeafName)
	if err != nil {
		return err
	}
	formula := AsyncCollectionCarrierBytesV4(
		layout.SourceSlots, layout.OwnedLeaves, layout.ViewLeaves, layout.AffineLeaves)
	if layout.Size != want.Size || layout.Align != want.Align || layout.Size != formula ||
		layout.SourceSlots != want.SourceSlots || layout.OwnedLeaves != want.OwnedLeaves ||
		layout.ViewLeaves != want.ViewLeaves || layout.AffineLeaves != want.AffineLeaves {
		return asyncCollectionErrV4(AsyncCollectionCodeSizeV4,
			"%s size, alignment or sidecar counts differ from 8*S+8*O+24*V+24*A", layout.Kind)
	}
	if !reflect.DeepEqual(layout.Fields, want.Fields) {
		return asyncCollectionErrV4(AsyncCollectionCodeFieldV4,
			"%s field offsets, sizes, roles or guards differ", layout.Kind)
	}
	got := layout
	got.Digest = want.Digest
	if !reflect.DeepEqual(got, want) {
		return asyncCollectionErrV4(AsyncCollectionCodeKindV4,
			"%s element, ownership or case identity differs", layout.Kind)
	}
	if layout.Digest != want.Digest {
		return asyncCollectionErrV4(AsyncCollectionCodeDigestV4, "%s digest differs", layout.Kind)
	}
	return nil
}

// DigestBytes returns the 32-byte carrier-layout identity.
func (layout AsyncCollectionCarrierLayoutV4) DigestBytes() [32]byte {
	var out [32]byte
	raw, err := hex.DecodeString(strings.TrimPrefix(layout.Digest,
		"async-collection-carrier:sha256:"))
	if err == nil && len(raw) == len(out) {
		copy(out[:], raw)
	}
	return out
}

func asyncCollectionLayoutDigestV4(layout AsyncCollectionCarrierLayoutV4) string {
	var b strings.Builder
	fmt.Fprintf(&b, "schema=%s\nstatus=%s\nselection=%s\nkind=%s\ntype=%s\nleaf=%s\n",
		layout.Schema, layout.Status, layout.Selection, layout.Kind, layout.TypeName,
		layout.LeafName)
	fmt.Fprintf(&b, "elem=%s:%d\nownership=%s\nsize=%d\nalign=%d\n",
		layout.ElemType, layout.ElemBytes, layout.Ownership, layout.Size, layout.Align)
	fmt.Fprintf(&b, "slots=%d\nowned=%d\nviews=%d\naffine=%d\ncases=%d\n",
		layout.SourceSlots, layout.OwnedLeaves, layout.ViewLeaves, layout.AffineLeaves,
		layout.CaseCount)
	for _, field := range layout.Fields {
		fmt.Fprintf(&b, "field=%s|%s|%d|%d|%s|%d\n", field.Path, field.Role, field.Offset,
			field.Size, field.Guard, field.GuardValue)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "async-collection-carrier:sha256:" + hex.EncodeToString(sum[:])
}

func asyncCollectionFieldV4(
	layout AsyncCollectionCarrierLayoutV4,
	role AsyncCollectionFieldRoleV4,
) (AsyncCollectionCarrierFieldV4, bool) {
	for _, field := range layout.Fields {
		if field.Role == role {
			return field, true
		}
	}
	return AsyncCollectionCarrierFieldV4{}, false
}

// AsyncCollectionLogicalBytesV4 is elemBytes*length with checked arithmetic.
func AsyncCollectionLogicalBytesV4(layout AsyncCollectionCarrierLayoutV4, length uint64) (
	uint64, error,
) {
	if length>>32 != 0 || length > AsyncCollectionMaxLengthV4 {
		return 0, asyncCollectionErrV4(AsyncCollectionCodeLengthV4,
			"length %d is outside 0..INT32_MAX", length)
	}
	hi, logical := bits.Mul64(length, uint64(layout.ElemBytes))
	if hi != 0 || logical > AsyncCollectionMaxLogicalBytesV4 {
		return 0, asyncCollectionErrV4(AsyncCollectionCodeLengthV4,
			"logical bytes exceed the %d-byte Task result limit", AsyncCollectionMaxLogicalBytesV4)
	}
	return logical, nil
}

// ValidateAsyncCollectionViewProofV4 checks one decoded ViewProofV4.
func ValidateAsyncCollectionViewProofV4(view AsyncCollectionViewProofV4) error {
	switch view.Kind {
	case AsyncCollectionViewStaticV4:
		if view.LeaseHandle != 0 || view.LeaseGeneration != 0 {
			return asyncCollectionErrV4(AsyncCollectionCodeViewProofV4,
				"a static view proof carries a lease")
		}
	case AsyncCollectionViewParentRetainedV4:
		if view.LeaseHandle == 0 || view.LeaseGeneration == 0 {
			return asyncCollectionErrV4(AsyncCollectionCodeViewProofV4,
				"a parent-retained view proof has a zero lease handle or generation")
		}
	default:
		return asyncCollectionErrV4(AsyncCollectionCodeViewProofV4,
			"view proof kind %d is not static=1 or parent-retained=2", view.Kind)
	}
	return nil
}

func (layout AsyncCollectionCarrierLayoutV4) guardActiveV4(value AsyncCollectionCarrierValueV4) (
	bool, error,
) {
	switch layout.Kind {
	case AsyncCollectionOptionalSliceI32V4:
		return value.Active, nil
	case AsyncCollectionSliceRouteV4:
		if value.Ordinal >= layout.CaseCount {
			return false, asyncCollectionErrV4(AsyncCollectionCodeGuardV4,
				"ordinal %d is not below %d", value.Ordinal, layout.CaseCount)
		}
		if value.Active != (value.Ordinal == 0) {
			return false, asyncCollectionErrV4(AsyncCollectionCodeGuardV4,
				"only the payload case is active")
		}
		return value.Active, nil
	default:
		if !value.Active || value.Ordinal != 0 {
			return false, asyncCollectionErrV4(AsyncCollectionCodeGuardV4,
				"%s has no inactive path", layout.Kind)
		}
		return true, nil
	}
}

// ValidateAsyncCollectionCarrierValueV4 checks one decoded value against the
// layout: guards, length, pointer, token, and view proof.
func ValidateAsyncCollectionCarrierValueV4(
	layout AsyncCollectionCarrierLayoutV4,
	value AsyncCollectionCarrierValueV4,
) error {
	if err := ValidateAsyncCollectionCarrierLayoutV4(layout); err != nil {
		return err
	}
	active, err := layout.guardActiveV4(value)
	if err != nil {
		return err
	}
	if !active {
		if value.Pointer != 0 || value.Length != 0 || value.Token != 0 ||
			value.View != (AsyncCollectionViewProofV4{}) {
			return asyncCollectionErrV4(AsyncCollectionCodeInactiveV4,
				"an inactive payload or sidecar is nonzero")
		}
		return nil
	}
	if _, err := AsyncCollectionLogicalBytesV4(layout, value.Length); err != nil {
		return err
	}
	if value.Pointer == 0 || value.Pointer%uint64(layout.ElemBytes) != 0 {
		return asyncCollectionErrV4(AsyncCollectionCodePointerV4,
			"pointer is zero or not aligned to %d bytes", layout.ElemBytes)
	}
	if layout.ViewLeaves == 0 {
		if value.Token == 0 {
			return asyncCollectionErrV4(AsyncCollectionCodeTokenV4,
				"an active owned slice has a zero allocation token")
		}
		if value.View != (AsyncCollectionViewProofV4{}) {
			return asyncCollectionErrV4(AsyncCollectionCodeViewProofV4,
				"an owned carrier has no view proof")
		}
		return nil
	}
	if value.Token != 0 {
		return asyncCollectionErrV4(AsyncCollectionCodeTokenV4,
			"a borrowed []bool has no allocation token")
	}
	if err := ValidateAsyncCollectionViewProofV4(value.View); err != nil {
		return err
	}
	if value.View.Kind != AsyncCollectionViewParentRetainedV4 {
		return asyncCollectionErrV4(AsyncCollectionCodeViewProofV4,
			"a borrowed []bool needs an exact parent lease")
	}
	return nil
}

// EncodeAsyncCollectionCarrierV4 writes the exact carrier bytes of value.
func EncodeAsyncCollectionCarrierV4(
	layout AsyncCollectionCarrierLayoutV4,
	value AsyncCollectionCarrierValueV4,
) ([]byte, error) {
	if err := ValidateAsyncCollectionCarrierValueV4(layout, value); err != nil {
		return nil, err
	}
	out := make([]byte, layout.Size)
	for _, field := range layout.Fields {
		raw := out[field.Offset : field.Offset+field.Size]
		switch field.Role {
		case AsyncCollectionFieldPointerV4:
			binary.LittleEndian.PutUint64(raw, value.Pointer)
		case AsyncCollectionFieldLengthV4:
			binary.LittleEndian.PutUint64(raw, value.Length)
		case AsyncCollectionFieldTokenV4:
			binary.LittleEndian.PutUint64(raw, value.Token)
		case AsyncCollectionFieldTagV4:
			if value.Active {
				binary.LittleEndian.PutUint64(raw, 1)
			}
		case AsyncCollectionFieldOrdinalV4:
			binary.LittleEndian.PutUint64(raw, uint64(value.Ordinal))
		case AsyncCollectionFieldViewProofV4:
			binary.LittleEndian.PutUint32(raw[AsyncCollectionViewKindOffsetV4:], value.View.Kind)
			binary.LittleEndian.PutUint64(raw[AsyncCollectionViewHandleOffsetV4:],
				value.View.LeaseHandle)
			binary.LittleEndian.PutUint64(raw[AsyncCollectionViewGenerationOffsetV4:],
				value.View.LeaseGeneration)
		}
	}
	return out, nil
}

// DecodeAsyncCollectionCarrierV4 reads and checks the exact carrier bytes.
func DecodeAsyncCollectionCarrierV4(
	layout AsyncCollectionCarrierLayoutV4,
	data []byte,
) (AsyncCollectionCarrierValueV4, error) {
	if err := ValidateAsyncCollectionCarrierLayoutV4(layout); err != nil {
		return AsyncCollectionCarrierValueV4{}, err
	}
	if len(data) != int(layout.Size) {
		return AsyncCollectionCarrierValueV4{}, asyncCollectionErrV4(AsyncCollectionCodeSpanV4,
			"carrier span is %d bytes, not %d", len(data), layout.Size)
	}
	value := AsyncCollectionCarrierValueV4{Active: true}
	if field, ok := asyncCollectionFieldV4(layout, AsyncCollectionFieldTagV4); ok {
		tag := binary.LittleEndian.Uint64(data[field.Offset:])
		if tag > 1 {
			return AsyncCollectionCarrierValueV4{}, asyncCollectionErrV4(
				AsyncCollectionCodeGuardV4, "optional tag %#x is not none=0 or some=1", tag)
		}
		value.Active = tag == 1
	}
	if field, ok := asyncCollectionFieldV4(layout, AsyncCollectionFieldOrdinalV4); ok {
		ordinal := binary.LittleEndian.Uint64(data[field.Offset:])
		if ordinal >= uint64(layout.CaseCount) {
			return AsyncCollectionCarrierValueV4{}, asyncCollectionErrV4(
				AsyncCollectionCodeGuardV4, "ordinal %#x is not below %d", ordinal,
				layout.CaseCount)
		}
		value.Ordinal = uint32(ordinal)
		value.Active = ordinal == 0
	}
	for _, field := range layout.Fields {
		raw := data[field.Offset : field.Offset+field.Size]
		if field.Guard != "" && !value.Active {
			for _, b := range raw {
				if b != 0 {
					return AsyncCollectionCarrierValueV4{}, asyncCollectionErrV4(
						AsyncCollectionCodeInactiveV4, "inactive field %s is nonzero", field.Path)
				}
			}
			continue
		}
		switch field.Role {
		case AsyncCollectionFieldPointerV4:
			value.Pointer = binary.LittleEndian.Uint64(raw)
		case AsyncCollectionFieldLengthV4:
			value.Length = binary.LittleEndian.Uint64(raw)
		case AsyncCollectionFieldTokenV4:
			value.Token = binary.LittleEndian.Uint64(raw)
		case AsyncCollectionFieldViewProofV4:
			if reserved := binary.LittleEndian.Uint32(
				raw[AsyncCollectionViewReservedOffsetV4:]); reserved != 0 {
				return AsyncCollectionCarrierValueV4{}, asyncCollectionErrV4(
					AsyncCollectionCodeReservedV4, "view proof reserved word is %#x", reserved)
			}
			value.View = AsyncCollectionViewProofV4{
				Kind: binary.LittleEndian.Uint32(raw[AsyncCollectionViewKindOffsetV4:]),
				LeaseHandle: binary.LittleEndian.Uint64(
					raw[AsyncCollectionViewHandleOffsetV4:]),
				LeaseGeneration: binary.LittleEndian.Uint64(
					raw[AsyncCollectionViewGenerationOffsetV4:]),
			}
		}
	}
	if err := ValidateAsyncCollectionCarrierValueV4(layout, value); err != nil {
		return AsyncCollectionCarrierValueV4{}, err
	}
	return value, nil
}

// AsyncCollectionTransferRowCountV4 is the number of active transfer rows:
// one for an active owned leaf, none for an inactive path or a borrow.
func AsyncCollectionTransferRowCountV4(
	layout AsyncCollectionCarrierLayoutV4,
	value AsyncCollectionCarrierValueV4,
) (uint32, error) {
	if err := ValidateAsyncCollectionCarrierValueV4(layout, value); err != nil {
		return 0, err
	}
	if layout.OwnedLeaves == 0 || !value.Active {
		return 0, nil
	}
	return 1, nil
}

// AsyncCollectionTransferRowV4 is the decoded frozen 48-byte transport V2
// entry. It has the field set of the set-7 transfer entry, so a set-7 row
// converts to it unchanged, without a production reference to set 7.
type AsyncCollectionTransferRowV4 struct {
	Token     uint64 `json:"token"`
	Pointer   uint64 `json:"pointer"`
	Domain    uint64 `json:"domain"`
	Authority uint64 `json:"authority"`
	Logical   uint64 `json:"logical"`
	Flags     uint64 `json:"flags"`
}

// EncodeAsyncCollectionTransferRowV4 writes the row at the frozen transport V2
// entry offsets.
func EncodeAsyncCollectionTransferRowV4(row AsyncCollectionTransferRowV4) []byte {
	out := make([]byte, TaskResultTransportV2EntryBytes)
	le := binary.LittleEndian
	le.PutUint64(out[TaskResultTransportV2EntryTokenOffset:], row.Token)
	le.PutUint64(out[TaskResultTransportV2EntryPointerOffset:], row.Pointer)
	le.PutUint64(out[TaskResultTransportV2EntryDomainOffset:], row.Domain)
	le.PutUint64(out[TaskResultTransportV2EntryAuthorityOffset:], row.Authority)
	le.PutUint64(out[TaskResultTransportV2EntryLogicalOffset:], row.Logical)
	le.PutUint64(out[TaskResultTransportV2EntryFlagsOffset:], row.Flags)
	return out
}

// DecodeAsyncCollectionTransferRowV4 reads one exact 48-byte transport V2
// entry.
func DecodeAsyncCollectionTransferRowV4(raw []byte) (AsyncCollectionTransferRowV4, error) {
	if len(raw) != TaskResultTransportV2EntryBytes {
		return AsyncCollectionTransferRowV4{}, asyncCollectionErrV4(
			AsyncCollectionCodeTransferV4, "transfer row is %d bytes, not %d", len(raw),
			TaskResultTransportV2EntryBytes)
	}
	le := binary.LittleEndian
	return AsyncCollectionTransferRowV4{
		Token:     le.Uint64(raw[TaskResultTransportV2EntryTokenOffset:]),
		Pointer:   le.Uint64(raw[TaskResultTransportV2EntryPointerOffset:]),
		Domain:    le.Uint64(raw[TaskResultTransportV2EntryDomainOffset:]),
		Authority: le.Uint64(raw[TaskResultTransportV2EntryAuthorityOffset:]),
		Logical:   le.Uint64(raw[TaskResultTransportV2EntryLogicalOffset:]),
		Flags:     le.Uint64(raw[TaskResultTransportV2EntryFlagsOffset:]),
	}, nil
}

// ValidateAsyncCollectionTransferRowV4 binds the one frozen 48-byte transfer
// row to the active owned leaf: the same token and the exact whole allocation.
// A zero-identity (forged) row or an interior or envelope flag is refused.
func ValidateAsyncCollectionTransferRowV4(
	layout AsyncCollectionCarrierLayoutV4,
	value AsyncCollectionCarrierValueV4,
	row AsyncCollectionTransferRowV4,
) error {
	count, err := AsyncCollectionTransferRowCountV4(layout, value)
	if err != nil {
		return err
	}
	if count != 1 {
		return asyncCollectionErrV4(AsyncCollectionCodeTransferV4,
			"an inactive or borrowed carrier has no transfer row")
	}
	logical, err := AsyncCollectionLogicalBytesV4(layout, value.Length)
	if err != nil {
		return err
	}
	switch {
	case row.Token != value.Token:
		return asyncCollectionErrV4(AsyncCollectionCodeTransferV4,
			"transfer row token is not the carrier token")
	case row.Pointer != value.Pointer:
		return asyncCollectionErrV4(AsyncCollectionCodeTransferV4,
			"transfer row pointer is not the whole allocation")
	case row.Logical != logical:
		return asyncCollectionErrV4(AsyncCollectionCodeTransferV4,
			"transfer row logical bytes are not %d", logical)
	case row.Domain == 0 || row.Authority == 0:
		return asyncCollectionErrV4(AsyncCollectionCodeTransferV4,
			"transfer row domain or authority is zero")
	case row.Flags != 0:
		return asyncCollectionErrV4(AsyncCollectionCodeTransferV4,
			"transfer row interior or envelope flag is set")
	}
	return nil
}

// EncodeAsyncCollectionLeaseRowV4 writes the exact 64-byte lease row.
func EncodeAsyncCollectionLeaseRowV4(row AsyncCollectionLeaseRowV4) []byte {
	out := make([]byte, AsyncCollectionLeaseRowBytesV4)
	binary.LittleEndian.PutUint32(out[AsyncCollectionLeaseKindOffsetV4:], row.Kind)
	binary.LittleEndian.PutUint64(out[AsyncCollectionLeaseHandleOffsetV4:], row.LeaseHandle)
	binary.LittleEndian.PutUint64(out[AsyncCollectionLeaseGenerationOffsetV4:],
		row.LeaseGeneration)
	binary.LittleEndian.PutUint64(out[AsyncCollectionLeaseParentHandleOffsetV4:],
		row.ParentOwnerHandle)
	binary.LittleEndian.PutUint64(out[AsyncCollectionLeaseParentGenerationOffsetV4:],
		row.ParentOwnerGeneration)
	binary.LittleEndian.PutUint64(out[AsyncCollectionLeaseSourceTokenOffsetV4:],
		row.SourceToken)
	binary.LittleEndian.PutUint64(out[AsyncCollectionLeaseSourcePointerOffsetV4:],
		row.SourcePointer)
	binary.LittleEndian.PutUint64(out[AsyncCollectionLeaseSourceLogicalOffsetV4:],
		row.SourceLogicalBytes)
	return out
}

// DecodeAsyncCollectionLeaseRowV4 reads the exact 64-byte lease row.
func DecodeAsyncCollectionLeaseRowV4(data []byte) (AsyncCollectionLeaseRowV4, error) {
	if len(data) != AsyncCollectionLeaseRowBytesV4 {
		return AsyncCollectionLeaseRowV4{}, asyncCollectionErrV4(AsyncCollectionCodeSpanV4,
			"lease row is %d bytes, not 64", len(data))
	}
	if reserved := binary.LittleEndian.Uint32(
		data[AsyncCollectionLeaseReservedOffsetV4:]); reserved != 0 {
		return AsyncCollectionLeaseRowV4{}, asyncCollectionErrV4(AsyncCollectionCodeReservedV4,
			"lease row reserved word is %#x", reserved)
	}
	u64 := func(offset int) uint64 { return binary.LittleEndian.Uint64(data[offset:]) }
	return AsyncCollectionLeaseRowV4{
		Kind:                  binary.LittleEndian.Uint32(data[AsyncCollectionLeaseKindOffsetV4:]),
		LeaseHandle:           u64(AsyncCollectionLeaseHandleOffsetV4),
		LeaseGeneration:       u64(AsyncCollectionLeaseGenerationOffsetV4),
		ParentOwnerHandle:     u64(AsyncCollectionLeaseParentHandleOffsetV4),
		ParentOwnerGeneration: u64(AsyncCollectionLeaseParentGenerationOffsetV4),
		SourceToken:           u64(AsyncCollectionLeaseSourceTokenOffsetV4),
		SourcePointer:         u64(AsyncCollectionLeaseSourcePointerOffsetV4),
		SourceLogicalBytes:    u64(AsyncCollectionLeaseSourceLogicalOffsetV4),
	}, nil
}

// ValidateAsyncCollectionLeaseRowV4 binds the one lease row of a borrowed
// []bool carrier: the same lease, nonzero parent identity, and a view range
// inside the parent allocation, with checked arithmetic.
func ValidateAsyncCollectionLeaseRowV4(
	layout AsyncCollectionCarrierLayoutV4,
	value AsyncCollectionCarrierValueV4,
	row AsyncCollectionLeaseRowV4,
) error {
	if err := ValidateAsyncCollectionCarrierValueV4(layout, value); err != nil {
		return err
	}
	if layout.ViewLeaves != 1 {
		return asyncCollectionErrV4(AsyncCollectionCodeLeaseRowV4,
			"an owned carrier has no lease row")
	}
	logical, err := AsyncCollectionLogicalBytesV4(layout, value.Length)
	if err != nil {
		return err
	}
	end, carry := bits.Add64(value.Pointer, logical, 0)
	sourceEnd, sourceCarry := bits.Add64(row.SourcePointer, row.SourceLogicalBytes, 0)
	switch {
	case row.Kind != value.View.Kind || row.Kind != AsyncCollectionViewParentRetainedV4:
		return asyncCollectionErrV4(AsyncCollectionCodeLeaseRowV4,
			"lease row kind differs from the view proof")
	case row.LeaseHandle != value.View.LeaseHandle ||
		row.LeaseGeneration != value.View.LeaseGeneration:
		return asyncCollectionErrV4(AsyncCollectionCodeLeaseRowV4,
			"lease row is not the carrier lease")
	case row.ParentOwnerHandle == 0 || row.ParentOwnerGeneration == 0 || row.SourceToken == 0 ||
		row.SourcePointer == 0:
		return asyncCollectionErrV4(AsyncCollectionCodeLeaseRowV4,
			"lease row parent identity is zero")
	case carry != 0 || sourceCarry != 0 || value.Pointer < row.SourcePointer ||
		end > sourceEnd:
		return asyncCollectionErrV4(AsyncCollectionCodeLeaseRowV4,
			"view range is outside the parent allocation")
	}
	return nil
}

// AsyncCollectionCanonicalLayoutsV4 returns the layouts of the set-8 and
// set-9 carrier shapes, in contract order.
func AsyncCollectionCanonicalLayoutsV4() []AsyncCollectionCarrierLayoutV4 {
	specs := []struct {
		kind     AsyncCollectionCarrierKindV4
		typeName string
		leaf     string
	}{
		{AsyncCollectionOwnedSliceU8V4, "[]u8", ""},
		{AsyncCollectionOwnedSliceI32V4, "[]i32", ""},
		{AsyncCollectionOwnedSliceU16V4, "[]u16", ""},
		{AsyncCollectionOptionalSliceI32V4, "[]i32?", ""},
		{AsyncCollectionBoxSliceI32V4, "lib.async_slice_lanes.I32SliceBox", "values"},
		{AsyncCollectionBoxSliceI32V4, "lib.async_slice_shapes.Box__T__5b__5d_i32", "value"},
		{AsyncCollectionGenericSliceI32V4, "[]i32", ""},
		{AsyncCollectionSliceRouteV4, "lib.async_slice_shapes.SliceRoute", "raw"},
		{AsyncCollectionBorrowedSliceBoolV4, "[]bool", ""},
	}
	out := make([]AsyncCollectionCarrierLayoutV4, 0, len(specs))
	for _, spec := range specs {
		layout, err := NewAsyncCollectionCarrierLayoutV4(spec.kind, spec.typeName, spec.leaf)
		if err != nil {
			panic(err)
		}
		out = append(out, layout)
	}
	return out
}

// AsyncCollectionCarrierContractProjectionV4 is the canonical text projection.
func AsyncCollectionCarrierContractProjectionV4() string {
	var b strings.Builder
	fmt.Fprintf(&b, "schema=%s\nstatus=%s\nselection=%s\nformula=8*S+8*O+24*V+24*A\n",
		AsyncCollectionCarrierSchemaV4, AsyncCollectionCarrierStatusV4,
		AsyncCollectionCarrierSelectionV4)
	fmt.Fprintf(&b, "view_proof=kind:0,reserved:4,handle:8,generation:16,bytes:24\n")
	fmt.Fprintf(&b, "lease_row=kind:0,reserved:4,handle:8,generation:16,parent:24,")
	fmt.Fprintf(&b, "parent_generation:32,token:40,pointer:48,logical:56,bytes:64\n")
	fmt.Fprintf(&b, "max_length=%d\nmax_logical=%d\n", AsyncCollectionMaxLengthV4,
		AsyncCollectionMaxLogicalBytesV4)
	for _, layout := range AsyncCollectionCanonicalLayoutsV4() {
		fmt.Fprintf(&b, "layout=%s|%s|%d|%s\n", layout.Kind, layout.TypeName, layout.Size,
			layout.Digest)
	}
	return b.String()
}

// AsyncCollectionCarrierContractDigestV4 digests the canonical projection.
func AsyncCollectionCarrierContractDigestV4() string {
	sum := sha256.Sum256([]byte(AsyncCollectionCarrierContractProjectionV4()))
	return "async-collection-contract:sha256:" + hex.EncodeToString(sum[:])
}

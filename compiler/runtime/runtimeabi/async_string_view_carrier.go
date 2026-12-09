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

// The D4-P7 String-view carriers of async_task_typed_carriers_successor_v4.md
// sections 2 and 6: the 40-byte direct, Box, and generic carriers, the 48-byte
// String? carrier, the 24-byte ViewProofV4, and the 64-byte immutable lease
// row. This package is an unselected contract. It admits no source, selects
// no runtime, and has no production caller.
const (
	AsyncStringViewCarrierSchemaV4    = "tetra.async-string-view-carrier.v4"
	AsyncStringViewCarrierStatusV4    = "UNSELECTED_CONTRACT"
	AsyncStringViewCarrierSelectionV4 = "NONE"

	AsyncStringViewProofBytesV4           = 24
	AsyncStringViewLeaseRowBytesV4        = 64
	AsyncStringViewCarrierBytesV4         = 40
	AsyncStringViewOptionalCarrierBytesV4 = 48
	AsyncStringViewCarrierAlignV4         = 8
	AsyncStringViewMaxLengthV4            = math.MaxInt32
)

// AsyncStringViewKindV4 is the ViewProofV4 and lease-row kind.
type AsyncStringViewKindV4 uint32

const (
	AsyncStringViewStaticV4         AsyncStringViewKindV4 = 1
	AsyncStringViewParentRetainedV4 AsyncStringViewKindV4 = 2
)

type AsyncStringViewCarrierKindV4 string

const (
	AsyncStringViewCarrierDirectV4     AsyncStringViewCarrierKindV4 = "string"
	AsyncStringViewCarrierBoxV4        AsyncStringViewCarrierKindV4 = "box_string"
	AsyncStringViewCarrierGenericV4    AsyncStringViewCarrierKindV4 = "generic_string"
	AsyncStringViewCarrierGenericBoxV4 AsyncStringViewCarrierKindV4 = "generic_box_string"
	AsyncStringViewCarrierOptionalV4   AsyncStringViewCarrierKindV4 = "optional_string"
)

type AsyncStringViewFieldRoleV4 string

const (
	AsyncStringViewFieldPointerV4 AsyncStringViewFieldRoleV4 = "pointer_u64"
	AsyncStringViewFieldLengthV4  AsyncStringViewFieldRoleV4 = "length_u64"
	AsyncStringViewFieldTagV4     AsyncStringViewFieldRoleV4 = "optional_tag"
	AsyncStringViewFieldProofV4   AsyncStringViewFieldRoleV4 = "view_proof24"
)

// AsyncStringViewLeaseOpsV4 are the lease operations every String-view
// carrier binds. A lease is a lifetime obligation, not an allocation owner.
var AsyncStringViewLeaseOpsV4 = []string{
	"static:no_lease",
	"parent_retained:producer_births_one_checked_lease",
	"transfer:moves_lease",
	"unwind:view_lease_then_retained_parent_then_frame",
}

// AsyncStringViewCarrierFieldV4 is one source slot or sidecar. Guard names the
// optional tag whose zero value makes this field inactive, and therefore zero.
type AsyncStringViewCarrierFieldV4 struct {
	Path   string                     `json:"path"`
	Role   AsyncStringViewFieldRoleV4 `json:"role"`
	Offset uint32                     `json:"offset"`
	Size   uint32                     `json:"size"`
	Guard  string                     `json:"guard,omitempty"`
}

// AsyncStringViewCarrierLayoutV4 is one exact set-10 or set-11 carrier. It has
// two or three source slots and one view leaf: carrier_bytes = 8*S + 24*V.
type AsyncStringViewCarrierLayoutV4 struct {
	Schema       string                          `json:"schema"`
	Kind         AsyncStringViewCarrierKindV4    `json:"kind"`
	TypeName     string                          `json:"type_name"`
	FieldName    string                          `json:"field_name,omitempty"`
	TypeDigest   string                          `json:"type_digest"`
	LeafPath     string                          `json:"leaf_path"`
	Size         uint32                          `json:"size"`
	Align        uint32                          `json:"align"`
	SourceSlots  uint32                          `json:"source_slots"`
	OwnedLeaves  uint32                          `json:"owned_leaves"`
	ViewLeaves   uint32                          `json:"view_leaves"`
	AffineLeaves uint32                          `json:"affine_leaves"`
	Fields       []AsyncStringViewCarrierFieldV4 `json:"fields"`
	Release      string                          `json:"release"`
	LeaseOps     []string                        `json:"lease_ops"`
	Digest       string                          `json:"digest"`
}

// AsyncStringViewProofV4 is the exact 24-byte ViewProofV4.
type AsyncStringViewProofV4 struct {
	Kind            AsyncStringViewKindV4
	Reserved        uint32
	LeaseHandle     uint64
	LeaseGeneration uint64
}

// AsyncStringViewValueV4 is the decoded source value of one carrier. Some is
// always true for a nonoptional carrier.
type AsyncStringViewValueV4 struct {
	Some    bool
	Pointer uint64
	Length  uint64
	Proof   AsyncStringViewProofV4
}

// AsyncStringViewLeaseRowV4 is the exact 64-byte immutable lease row.
type AsyncStringViewLeaseRowV4 struct {
	Kind                  AsyncStringViewKindV4
	Reserved              uint32
	LeaseHandle           uint64
	LeaseGeneration       uint64
	ParentOwnerHandle     uint64
	ParentOwnerGeneration uint64
	SourceAllocationToken uint64
	SourcePointer         uint64
	SourceLogicalBytes    uint64
}

// AsyncStringViewStaticMappingV4 is the exact immutable static mapping.
type AsyncStringViewStaticMappingV4 struct {
	Base  uint64
	Bytes uint64
}

// AsyncStringViewParentOwnerV4 is one initialized parent owner that a
// parent-retained lease row may name.
type AsyncStringViewParentOwnerV4 struct {
	Handle          uint64
	Generation      uint64
	AllocationToken uint64
	Pointer         uint64
	LogicalBytes    uint64
}

// AsyncStringViewEnvironmentV4 is the lifetime evidence a carrier is checked
// against. A caller local, raw pointer, nearby frame, or matching bytes is not
// part of it.
type AsyncStringViewEnvironmentV4 struct {
	Static  AsyncStringViewStaticMappingV4
	Parents []AsyncStringViewParentOwnerV4
}

// NewAsyncStringViewCarrierLayoutV4 builds the exact section-6 layout of kind
// for the monomorphized checked type typeName. fieldName is the one String
// field of a Box carrier and is empty for every other kind.
func NewAsyncStringViewCarrierLayoutV4(
	kind AsyncStringViewCarrierKindV4,
	typeName string,
	fieldName string,
) (AsyncStringViewCarrierLayoutV4, error) {
	if !asyncStringViewNameV4(typeName) {
		return AsyncStringViewCarrierLayoutV4{}, fmt.Errorf(
			"async string view carrier v4: type name %q is not canonical", typeName)
	}
	boxed := kind == AsyncStringViewCarrierBoxV4 || kind == AsyncStringViewCarrierGenericBoxV4
	if boxed != (fieldName != "") || (boxed && !asyncStringViewNameV4(fieldName)) {
		return AsyncStringViewCarrierLayoutV4{}, fmt.Errorf(
			"async string view carrier v4: kind %q field name %q mismatch", kind, fieldName)
	}
	layout := AsyncStringViewCarrierLayoutV4{
		Schema:     AsyncStringViewCarrierSchemaV4,
		Kind:       kind,
		TypeName:   typeName,
		FieldName:  fieldName,
		Align:      AsyncStringViewCarrierAlignV4,
		ViewLeaves: 1,
		Release:    "none",
		LeaseOps:   append([]string(nil), AsyncStringViewLeaseOpsV4...),
	}
	view := func(leaf, guard string, proofOffset uint32) []AsyncStringViewCarrierFieldV4 {
		return []AsyncStringViewCarrierFieldV4{
			{Path: leaf + ".ptr", Role: AsyncStringViewFieldPointerV4, Offset: 0, Size: 8,
				Guard: guard},
			{Path: leaf + ".len", Role: AsyncStringViewFieldLengthV4, Offset: 8, Size: 8,
				Guard: guard},
			{Path: leaf + ".view", Role: AsyncStringViewFieldProofV4, Offset: proofOffset,
				Size: AsyncStringViewProofBytesV4, Guard: guard},
		}
	}
	switch kind {
	case AsyncStringViewCarrierDirectV4, AsyncStringViewCarrierGenericV4,
		AsyncStringViewCarrierBoxV4, AsyncStringViewCarrierGenericBoxV4:
		layout.LeafPath = "$"
		if boxed {
			layout.LeafPath = "$." + fieldName
		}
		layout.SourceSlots = 2
		layout.Size = AsyncStringViewCarrierBytesV4
		layout.Fields = view(layout.LeafPath, "", 16)
	case AsyncStringViewCarrierOptionalV4:
		layout.LeafPath = "$?"
		layout.SourceSlots = 3
		layout.Size = AsyncStringViewOptionalCarrierBytesV4
		fields := view(layout.LeafPath, "$.tag", 24)
		layout.Fields = []AsyncStringViewCarrierFieldV4{
			fields[0],
			fields[1],
			{Path: "$.tag", Role: AsyncStringViewFieldTagV4, Offset: 16, Size: 8},
			fields[2],
		}
	default:
		return AsyncStringViewCarrierLayoutV4{}, fmt.Errorf(
			"async string view carrier v4: unknown carrier kind %q", kind)
	}
	if layout.Size != 8*layout.SourceSlots+24*layout.ViewLeaves {
		return AsyncStringViewCarrierLayoutV4{}, fmt.Errorf(
			"async string view carrier v4: carrier bytes do not follow 8*S+24*V")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("type=%s\nkind=%s\nfield=%s\n", typeName, kind,
		fieldName)))
	layout.TypeDigest = hex.EncodeToString(sum[:])
	layout.Digest = asyncStringViewLayoutDigestV4(layout)
	return layout, nil
}

// ValidateAsyncStringViewCarrierLayoutV4 rejects every layout that is not the
// exact rebuild of its kind, type, and field.
func ValidateAsyncStringViewCarrierLayoutV4(layout AsyncStringViewCarrierLayoutV4) error {
	rebuilt, err := NewAsyncStringViewCarrierLayoutV4(layout.Kind, layout.TypeName,
		layout.FieldName)
	if err != nil {
		return err
	}
	if layout.Digest != asyncStringViewLayoutDigestV4(layout) {
		return fmt.Errorf("async string view carrier v4: layout digest mismatch")
	}
	if !reflect.DeepEqual(layout, rebuilt) {
		return fmt.Errorf("async string view carrier v4: layout %q is not the exact %q carrier",
			layout.TypeName, layout.Kind)
	}
	return nil
}

// DigestBytes returns the 32-byte carrier-layout identity.
func (layout AsyncStringViewCarrierLayoutV4) DigestBytes() [32]byte {
	var out [32]byte
	raw, err := hex.DecodeString(strings.TrimPrefix(layout.Digest, asyncStringViewLayoutPrefixV4))
	if err == nil && len(raw) == len(out) {
		copy(out[:], raw)
	}
	return out
}

const asyncStringViewLayoutPrefixV4 = "async-string-view-carrier:sha256:"

func asyncStringViewLayoutDigestV4(layout AsyncStringViewCarrierLayoutV4) string {
	var out bytes.Buffer
	fmt.Fprintf(&out, "schema=%s\nkind=%s\ntype=%s\nfield=%s\ntype_digest=%s\n",
		layout.Schema, layout.Kind, layout.TypeName, layout.FieldName, layout.TypeDigest)
	fmt.Fprintf(&out, "leaf=%s\nsize=%d\nalign=%d\nsource_slots=%d\n", layout.LeafPath,
		layout.Size, layout.Align, layout.SourceSlots)
	fmt.Fprintf(&out, "owned=%d\nview=%d\naffine=%d\n", layout.OwnedLeaves, layout.ViewLeaves,
		layout.AffineLeaves)
	for _, field := range layout.Fields {
		fmt.Fprintf(&out, "field=%s,%s,%d,%d,%s\n", field.Path, field.Role, field.Offset,
			field.Size, field.Guard)
	}
	fmt.Fprintf(&out, "release=%s\n", layout.Release)
	for _, op := range layout.LeaseOps {
		fmt.Fprintf(&out, "lease=%s\n", op)
	}
	out.WriteString("affine_drop=none\n")
	sum := sha256.Sum256(out.Bytes())
	return asyncStringViewLayoutPrefixV4 + hex.EncodeToString(sum[:])
}

func asyncStringViewNameV4(name string) bool {
	return name != "" && !strings.ContainsAny(name, " \t\r\n,;")
}

func (layout AsyncStringViewCarrierLayoutV4) optional() bool {
	return layout.Kind == AsyncStringViewCarrierOptionalV4
}

func (layout AsyncStringViewCarrierLayoutV4) proofOffset() int {
	if layout.optional() {
		return 24
	}
	return 16
}

// ValidateAsyncStringViewProofV4 checks the reserved word and the identity
// rule: handle and generation are zero only, and always, for a static view.
func ValidateAsyncStringViewProofV4(proof AsyncStringViewProofV4) error {
	if proof.Reserved != 0 {
		return fmt.Errorf("async string view carrier v4: view proof reserved word is nonzero")
	}
	switch proof.Kind {
	case AsyncStringViewStaticV4:
		if proof.LeaseHandle != 0 || proof.LeaseGeneration != 0 {
			return fmt.Errorf("async string view carrier v4: static view names a lease")
		}
	case AsyncStringViewParentRetainedV4:
		if proof.LeaseHandle == 0 || proof.LeaseGeneration == 0 {
			return fmt.Errorf("async string view carrier v4: parent view has no checked lease")
		}
	default:
		return fmt.Errorf("async string view carrier v4: view kind %d is unknown", proof.Kind)
	}
	return nil
}

// EncodeAsyncStringViewProofV4 writes the exact 24-byte ViewProofV4.
func EncodeAsyncStringViewProofV4(proof AsyncStringViewProofV4) [AsyncStringViewProofBytesV4]byte {
	var out [AsyncStringViewProofBytesV4]byte
	binary.LittleEndian.PutUint32(out[0:], uint32(proof.Kind))
	binary.LittleEndian.PutUint32(out[4:], proof.Reserved)
	binary.LittleEndian.PutUint64(out[8:], proof.LeaseHandle)
	binary.LittleEndian.PutUint64(out[16:], proof.LeaseGeneration)
	return out
}

// DecodeAsyncStringViewProofV4 reads and validates one ViewProofV4.
func DecodeAsyncStringViewProofV4(raw []byte) (AsyncStringViewProofV4, error) {
	if len(raw) != AsyncStringViewProofBytesV4 {
		return AsyncStringViewProofV4{}, fmt.Errorf(
			"async string view carrier v4: view proof has %d bytes", len(raw))
	}
	proof := AsyncStringViewProofV4{
		Kind:            AsyncStringViewKindV4(binary.LittleEndian.Uint32(raw[0:])),
		Reserved:        binary.LittleEndian.Uint32(raw[4:]),
		LeaseHandle:     binary.LittleEndian.Uint64(raw[8:]),
		LeaseGeneration: binary.LittleEndian.Uint64(raw[16:]),
	}
	if err := ValidateAsyncStringViewProofV4(proof); err != nil {
		return AsyncStringViewProofV4{}, err
	}
	return proof, nil
}

// EncodeAsyncStringViewLeaseRowV4 writes the exact 64-byte lease row.
func EncodeAsyncStringViewLeaseRowV4(
	row AsyncStringViewLeaseRowV4,
) [AsyncStringViewLeaseRowBytesV4]byte {
	var out [AsyncStringViewLeaseRowBytesV4]byte
	binary.LittleEndian.PutUint32(out[0:], uint32(row.Kind))
	binary.LittleEndian.PutUint32(out[4:], row.Reserved)
	for index, word := range []uint64{
		row.LeaseHandle,
		row.LeaseGeneration,
		row.ParentOwnerHandle,
		row.ParentOwnerGeneration,
		row.SourceAllocationToken,
		row.SourcePointer,
		row.SourceLogicalBytes,
	} {
		binary.LittleEndian.PutUint64(out[8+8*index:], word)
	}
	return out
}

// DecodeAsyncStringViewLeaseRowV4 reads one lease row and checks its local
// identity rules. Matching it to a carrier and an owner is separate.
func DecodeAsyncStringViewLeaseRowV4(raw []byte) (AsyncStringViewLeaseRowV4, error) {
	if len(raw) != AsyncStringViewLeaseRowBytesV4 {
		return AsyncStringViewLeaseRowV4{}, fmt.Errorf(
			"async string view carrier v4: lease row has %d bytes", len(raw))
	}
	word := func(offset int) uint64 { return binary.LittleEndian.Uint64(raw[offset:]) }
	row := AsyncStringViewLeaseRowV4{
		Kind:                  AsyncStringViewKindV4(binary.LittleEndian.Uint32(raw[0:])),
		Reserved:              binary.LittleEndian.Uint32(raw[4:]),
		LeaseHandle:           word(8),
		LeaseGeneration:       word(16),
		ParentOwnerHandle:     word(24),
		ParentOwnerGeneration: word(32),
		SourceAllocationToken: word(40),
		SourcePointer:         word(48),
		SourceLogicalBytes:    word(56),
	}
	if row.Reserved != 0 {
		return AsyncStringViewLeaseRowV4{}, fmt.Errorf(
			"async string view carrier v4: lease row reserved word is nonzero")
	}
	identity := []uint64{row.LeaseHandle, row.LeaseGeneration, row.ParentOwnerHandle,
		row.ParentOwnerGeneration, row.SourceAllocationToken}
	switch row.Kind {
	case AsyncStringViewStaticV4:
		for _, value := range identity {
			if value != 0 {
				return AsyncStringViewLeaseRowV4{}, fmt.Errorf(
					"async string view carrier v4: static lease row has an identity field")
			}
		}
	case AsyncStringViewParentRetainedV4:
		for _, value := range identity {
			if value == 0 {
				return AsyncStringViewLeaseRowV4{}, fmt.Errorf(
					"async string view carrier v4: parent lease row has a zero identity field")
			}
		}
	default:
		return AsyncStringViewLeaseRowV4{}, fmt.Errorf(
			"async string view carrier v4: lease row kind %d is unknown", row.Kind)
	}
	return row, nil
}

// EncodeAsyncStringViewCarrierV4 writes value in the exact layout. A none
// payload and its proof sidecar are zero.
func EncodeAsyncStringViewCarrierV4(
	layout AsyncStringViewCarrierLayoutV4,
	value AsyncStringViewValueV4,
) ([]byte, error) {
	if err := ValidateAsyncStringViewCarrierLayoutV4(layout); err != nil {
		return nil, err
	}
	out := make([]byte, layout.Size)
	if !value.Some {
		if !layout.optional() {
			return nil, fmt.Errorf("async string view carrier v4: none in a nonoptional carrier")
		}
		if value != (AsyncStringViewValueV4{}) {
			return nil, fmt.Errorf("async string view carrier v4: none payload is not zero")
		}
		return out, nil
	}
	if value.Length > AsyncStringViewMaxLengthV4 {
		return nil, fmt.Errorf("async string view carrier v4: length %d is out of range",
			value.Length)
	}
	if err := ValidateAsyncStringViewProofV4(value.Proof); err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint64(out[0:], value.Pointer)
	binary.LittleEndian.PutUint64(out[8:], value.Length)
	if layout.optional() {
		binary.LittleEndian.PutUint64(out[16:], 1)
	}
	proof := EncodeAsyncStringViewProofV4(value.Proof)
	copy(out[layout.proofOffset():], proof[:])
	return out, nil
}

// DecodeAsyncStringViewCarrierV4 reads one carrier and checks its size, its
// length range and high bits, its tag, every inactive byte, and its proof.
func DecodeAsyncStringViewCarrierV4(
	layout AsyncStringViewCarrierLayoutV4,
	raw []byte,
) (AsyncStringViewValueV4, error) {
	if err := ValidateAsyncStringViewCarrierLayoutV4(layout); err != nil {
		return AsyncStringViewValueV4{}, err
	}
	if len(raw) != int(layout.Size) {
		return AsyncStringViewValueV4{}, fmt.Errorf(
			"async string view carrier v4: carrier has %d bytes, want %d", len(raw), layout.Size)
	}
	if layout.optional() {
		switch binary.LittleEndian.Uint64(raw[16:]) {
		case 0:
			for _, b := range raw {
				if b != 0 {
					return AsyncStringViewValueV4{}, fmt.Errorf(
						"async string view carrier v4: none carrier has a nonzero byte")
				}
			}
			return AsyncStringViewValueV4{}, nil
		case 1:
		default:
			return AsyncStringViewValueV4{}, fmt.Errorf(
				"async string view carrier v4: optional tag is not none or some")
		}
	}
	value := AsyncStringViewValueV4{
		Some:    true,
		Pointer: binary.LittleEndian.Uint64(raw[0:]),
		Length:  binary.LittleEndian.Uint64(raw[8:]),
	}
	if value.Length > AsyncStringViewMaxLengthV4 {
		return AsyncStringViewValueV4{}, fmt.Errorf(
			"async string view carrier v4: length %#x is out of range", value.Length)
	}
	if value.Length != 0 && value.Pointer == 0 {
		return AsyncStringViewValueV4{}, fmt.Errorf(
			"async string view carrier v4: nonempty view has a null pointer")
	}
	offset := layout.proofOffset()
	proof, err := DecodeAsyncStringViewProofV4(raw[offset : offset+AsyncStringViewProofBytesV4])
	if err != nil {
		return AsyncStringViewValueV4{}, err
	}
	value.Proof = proof
	return value, nil
}

// ValidateAsyncStringViewCarrierV4 checks one carrier against its active lease
// rows and lifetime environment. A none carrier has no row. Every active view
// has exactly one row of its proof kind: a static row is the view itself inside
// the static mapping; a parent row matches one initialized parent owner and
// the view lies inside it.
func ValidateAsyncStringViewCarrierV4(
	layout AsyncStringViewCarrierLayoutV4,
	carrier []byte,
	rows []byte,
	env AsyncStringViewEnvironmentV4,
) error {
	value, err := DecodeAsyncStringViewCarrierV4(layout, carrier)
	if err != nil {
		return err
	}
	if !value.Some {
		if len(rows) != 0 {
			return fmt.Errorf("async string view carrier v4: none carrier has a lease row")
		}
		return nil
	}
	if len(rows) != AsyncStringViewLeaseRowBytesV4*int(layout.ViewLeaves) {
		return fmt.Errorf("async string view carrier v4: %d lease-row bytes for %d view leaves",
			len(rows), layout.ViewLeaves)
	}
	row, err := DecodeAsyncStringViewLeaseRowV4(rows)
	if err != nil {
		return err
	}
	if row.Kind != value.Proof.Kind || row.LeaseHandle != value.Proof.LeaseHandle ||
		row.LeaseGeneration != value.Proof.LeaseGeneration {
		return fmt.Errorf("async string view carrier v4: lease row does not match ViewProofV4")
	}
	viewEnd, ok := asyncStringViewEndV4(value.Pointer, value.Length)
	if !ok {
		return fmt.Errorf("async string view carrier v4: view range overflows")
	}
	rowEnd, ok := asyncStringViewEndV4(row.SourcePointer, row.SourceLogicalBytes)
	if !ok {
		return fmt.Errorf("async string view carrier v4: lease row range overflows")
	}
	if row.Kind == AsyncStringViewStaticV4 {
		mapEnd, ok := asyncStringViewEndV4(env.Static.Base, env.Static.Bytes)
		if !ok || env.Static.Base == 0 || env.Static.Bytes == 0 {
			return fmt.Errorf("async string view carrier v4: static mapping is not exact")
		}
		if row.SourcePointer != value.Pointer || row.SourceLogicalBytes != value.Length {
			return fmt.Errorf("async string view carrier v4: static row is not the view range")
		}
		if row.SourcePointer < env.Static.Base || rowEnd > mapEnd {
			return fmt.Errorf("async string view carrier v4: static range is outside the mapping")
		}
		return nil
	}
	matches := 0
	for _, owner := range env.Parents {
		if owner.Handle != row.ParentOwnerHandle {
			continue
		}
		matches++
		if owner.Generation != row.ParentOwnerGeneration {
			return fmt.Errorf("async string view carrier v4: parent owner generation is stale")
		}
		if owner.AllocationToken != row.SourceAllocationToken ||
			owner.Pointer != row.SourcePointer || owner.LogicalBytes != row.SourceLogicalBytes {
			return fmt.Errorf("async string view carrier v4: lease row range or token does not " +
				"match the parent owner")
		}
	}
	if matches != 1 {
		return fmt.Errorf("async string view carrier v4: lease row names %d parent owners",
			matches)
	}
	if value.Pointer < row.SourcePointer || viewEnd > rowEnd {
		return fmt.Errorf("async string view carrier v4: view is outside its retained parent")
	}
	return nil
}

func asyncStringViewEndV4(pointer, length uint64) (uint64, bool) {
	end := pointer + length
	return end, end >= pointer
}

// AsyncStringViewCanonicalLayoutsV4 returns the section-6 carriers over
// canonical type names: direct, Box, generic, generic Box, and String?.
func AsyncStringViewCanonicalLayoutsV4() []AsyncStringViewCarrierLayoutV4 {
	rows := []struct {
		kind      AsyncStringViewCarrierKindV4
		typeName  string
		fieldName string
	}{
		{AsyncStringViewCarrierDirectV4, "String", ""},
		{AsyncStringViewCarrierBoxV4, "StringBox", "text"},
		{AsyncStringViewCarrierGenericV4, "id<T=String>", ""},
		{AsyncStringViewCarrierGenericBoxV4, "Box<T=String>", "value"},
		{AsyncStringViewCarrierOptionalV4, "String?", ""},
	}
	layouts := make([]AsyncStringViewCarrierLayoutV4, 0, len(rows))
	for _, row := range rows {
		layout, err := NewAsyncStringViewCarrierLayoutV4(row.kind, row.typeName, row.fieldName)
		if err != nil {
			panic(err)
		}
		layouts = append(layouts, layout)
	}
	return layouts
}

// AsyncStringViewCarrierContractProjectionV4 is the canonical projection of
// this package: status, the section-10 String-view lines, lease rules, and the
// canonical layouts.
func AsyncStringViewCarrierContractProjectionV4() string {
	var out strings.Builder
	fmt.Fprintf(&out, "schema=%s\nstatus=%s\n", AsyncStringViewCarrierSchemaV4,
		AsyncStringViewCarrierStatusV4)
	out.WriteString("successor=async_task_typed_carriers_successor_v4.md#6\n")
	out.WriteString("string_view=pointer_u64,length_u64,view_proof24\n")
	out.WriteString("view_kinds=static1,parent_retained2\n")
	fmt.Fprintf(&out, "view_proof_bytes=%d\nlease_row_bytes=%d\nlength_range=0..%d\n",
		AsyncStringViewProofBytesV4, AsyncStringViewLeaseRowBytesV4, AsyncStringViewMaxLengthV4)
	out.WriteString("ownership=none\nbirths=parent_retained_lease_only\n")
	for _, op := range AsyncStringViewLeaseOpsV4 {
		fmt.Fprintf(&out, "lease=%s\n", op)
	}
	for _, layout := range AsyncStringViewCanonicalLayoutsV4() {
		fmt.Fprintf(&out, "layout=%s,%s,%d,%s\n", layout.Kind, layout.TypeName, layout.Size,
			layout.Digest)
	}
	out.WriteString("selection=none\n")
	return out.String()
}

// AsyncStringViewCarrierContractDigestV4 is the canonical digest of the
// projection.
func AsyncStringViewCarrierContractDigestV4() string {
	sum := sha256.Sum256([]byte(AsyncStringViewCarrierContractProjectionV4()))
	return "async-string-view-carrier:sha256:" + hex.EncodeToString(sum[:])
}

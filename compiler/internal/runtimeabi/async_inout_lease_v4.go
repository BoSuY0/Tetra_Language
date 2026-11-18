package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
)

// This file owns the unselected D4-P10 inout suspension records of
// docs/architecture/async_inout_suspension_successor_v4.md. No compiler path,
// provider, runtime object, or corpus root selects these layouts.

const (
	AsyncInoutLeaseSchemaV4    = "tetra.async-inout-suspension-successor.v4"
	AsyncInoutLeaseStatusV4    = "UNSELECTED_CONTRACT"
	AsyncInoutLeaseSelectionV4 = "NONE"

	AsyncInoutParentLeaseSizeV4      = 224
	AsyncInoutFrameSlotHeaderSizeV4  = 128
	AsyncInoutLeaseAlignV4           = 8
	AsyncInoutLeaseDigestBytesV4     = 32
	AsyncInoutScalarValueBytesV4     = 8
	AsyncInoutScalarSlotBytesV4      = 136
	AsyncInoutOwnerTokenLaneBytesV4  = 8
	AsyncInoutFrameSlotPayloadAtV4   = 128
	AsyncInoutScalarValueAlignmentV4 = 8

	AsyncInoutLeaseStateOffsetV4        = 0
	AsyncInoutLeaseFlagsOffsetV4        = 4
	AsyncInoutLeaseHandleOffsetV4       = 8
	AsyncInoutLeaseGenerationOffsetV4   = 16
	AsyncInoutLeaseParentFrameOffsetV4  = 24
	AsyncInoutLeaseParentGenOffsetV4    = 32
	AsyncInoutLeaseChildFrameOffsetV4   = 40
	AsyncInoutLeaseChildGenOffsetV4     = 48
	AsyncInoutLeaseSlotAddressOffsetV4  = 56
	AsyncInoutLeaseSlotBytesOffsetV4    = 64
	AsyncInoutLeaseSlotGenOffsetV4      = 72
	AsyncInoutLeaseCommitSeqOffsetV4    = 80
	AsyncInoutLeaseReservedOffsetV4     = 88
	AsyncInoutLeaseSourceDigestOffsetV4 = 96
	AsyncInoutLeaseValueDigestOffsetV4  = 128
	AsyncInoutLeaseTokenDigestOffsetV4  = 160
	AsyncInoutLeaseTaskDigestOffsetV4   = 192

	AsyncInoutSlotHandleOffsetV4        = 0
	AsyncInoutSlotGenerationOffsetV4    = 8
	AsyncInoutSlotValueBytesOffsetV4    = 16
	AsyncInoutSlotTokenCountOffsetV4    = 20
	AsyncInoutSlotAlignmentOffsetV4     = 22
	AsyncInoutSlotFlagsOffsetV4         = 23
	AsyncInoutSlotPayloadOffsetV4       = 24
	AsyncInoutSlotTokenOffsetV4         = 28
	AsyncInoutSlotSourceDigestOffsetV4  = 32
	AsyncInoutSlotValueDigestOffsetV4   = 64
	AsyncInoutSlotCleanupDigestOffsetV4 = 96

	AsyncInoutLeaseFlagScalarV4         = uint32(1)
	AsyncInoutLeaseFlagOwnerTokensV4    = uint32(2)
	AsyncInoutLeaseFlagPointerLeavesV4  = uint32(4)
	AsyncInoutLeaseFlagMaskV4           = uint32(7)
	AsyncInoutSlotFlagInitializedV4     = uint8(1)
	AsyncInoutSlotFlagDirtyV4           = uint8(2)
	AsyncInoutSlotFlagOwnerTokensV4     = uint8(4)
	AsyncInoutSlotFlagMaskV4            = uint8(7)
	AsyncInoutLeaseStateEmptyV4         = uint32(0)
	AsyncInoutLeaseStatePreparedV4      = uint32(1)
	AsyncInoutLeaseStateActiveV4        = uint32(2)
	AsyncInoutLeaseStateCommittingV4    = uint32(3)
	AsyncInoutLeaseStateCommittedV4     = uint32(4)
	AsyncInoutLeaseStateAbortingV4      = uint32(5)
	AsyncInoutLeaseStateAbortedV4       = uint32(6)
	AsyncInoutLeaseStateClosingV4       = uint32(7)
	AsyncInoutLeaseStateClosedV4        = uint32(8)
	AsyncInoutParentLeaseLayoutTextV4   = "AsyncInoutParentLeaseV4_size224_align8"
	AsyncInoutFrameSlotLayoutTextV4     = "AsyncInoutFrameSlotV4_header128_align8"
	AsyncInoutScalarShadowLayoutTextV4  = "8_bytes_low_i32_high32_zero_total136"
	AsyncInoutScalarCarrierLayoutTextV4 = "canonical_Int_slot_8_bytes_source_failed_carrier"
)

// AsyncInoutLeaseProjectionV4 is the exact projection block of the contract,
// including its final LF.
const AsyncInoutLeaseProjectionV4 = "schema=tetra.async-inout-suspension-successor.v4\n" +
	"status=CONTRACT_ONLY\n" +
	"target=linux-x64-memory-runtime-v2\n" +
	"predecessor=async_native_admission_lifetime_successor_v3\n" +
	"pointer_predecessor=async_pointer_borrow_successor_v4\n" +
	"typed_carrier_peer=async_task_typed_carriers_successor_v4\n" +
	"source=direct_nonaliased_inout_Int_parent_slot\n" +
	"exclusion=CALLER_ACCESS_FORBIDDEN_WHILE_LEASE_ACTIVE\n" +
	"parent_lease=AsyncInoutParentLeaseV4_size224_align8\n" +
	"frame_slot=AsyncInoutFrameSlotV4_header128_align8\n" +
	"shadow_Int=8_bytes_low_i32_high32_zero_total136\n" +
	"owner_token_count=0\n" +
	"success=ONE_VALIDATED_WRITEBACK_THEN_COMMITTED\n" +
	"failure=UNCHANGED_PARENT_SLOT_THEN_ABORTED\n" +
	"cancellation=ONE_CLAIM_COMMIT_OR_ABORT_NEVER_BOTH\n" +
	"parent_release=ONLY_AFTER_LEASE_CLOSED\n" +
	"pointer_leaves=REQUIRE_EXACT_POINTER_SUCCESSOR_LEASE\n" +
	"typed_outcome=REPRESENTATION_ONLY_NO_INOUT_AUTHORITY\n" +
	"corpus_unlock=18\n" +
	"corpus_unchanged=19,20,21,22\n" +
	"native_evidence=REAL_PROVIDER_1000_2000_BALANCED_FLAT_RSS\n" +
	"selection=NONE\n"

// AsyncInoutLeaseProjectionDigestV4 returns the sha256 digest of the exact
// projection bytes.
func AsyncInoutLeaseProjectionDigestV4() string {
	return asyncInoutLeaseDigestV4([]byte(AsyncInoutLeaseProjectionV4))
}

// AsyncInoutLeaseDigestTextV4 returns the canonical sha256 text digest used by
// the P10 certificate and plan.
func AsyncInoutLeaseDigestTextV4(parts ...string) string {
	return asyncInoutLeaseDigestV4([]byte(strings.Join(parts, "\n")))
}

// AsyncInoutScalarValueLayoutDigestV4 is the value_layout_digest text of the
// admitted inout Int.
func AsyncInoutScalarValueLayoutDigestV4() string {
	return AsyncInoutLeaseDigestTextV4("value_layout", "Int", "bytes=8", "align=8",
		"low_i32_high32_zero")
}

// AsyncInoutNoOwnerTokensDigestV4 is the owner_token_layout_digest text of a
// value with zero owner tokens.
func AsyncInoutNoOwnerTokensDigestV4() string {
	return AsyncInoutLeaseDigestTextV4("owner_token_layout", "owner_token_count=0")
}

// AsyncInoutScalarCarrierDigestV4 is the exact typed-carrier input of P10: the
// canonical 8-byte Int slot of the typed-carrier successor, with no sidecar.
func AsyncInoutScalarCarrierDigestV4() string {
	return AsyncInoutLeaseDigestTextV4("typed_carrier", AsyncInoutScalarCarrierLayoutTextV4,
		"sidecar=none", "inout_authority=none")
}

// AsyncInoutDigestBytesV4 converts a "sha256:" text digest into record bytes.
func AsyncInoutDigestBytesV4(text string) ([AsyncInoutLeaseDigestBytesV4]byte, error) {
	var out [AsyncInoutLeaseDigestBytesV4]byte
	raw, err := hex.DecodeString(strings.TrimPrefix(text, "sha256:"))
	if err != nil || !strings.HasPrefix(text, "sha256:") || len(raw) != len(out) {
		return out, asyncInoutLeaseErrorV4("digest text is not one sha256 digest")
	}
	copy(out[:], raw)
	return out, nil
}

// AsyncInoutParentLeaseV4 is the 224-byte private runtime lease. It alone holds
// the parent slot address.
type AsyncInoutParentLeaseV4 struct {
	State                  uint32
	Flags                  uint32
	LeaseHandle            uint64
	LeaseGeneration        uint64
	ParentFrameHandle      uint64
	ParentFrameGeneration  uint64
	ChildFrameHandle       uint64
	ChildFrameGeneration   uint64
	ParentSlotAddress      uint64
	ParentSlotBytes        uint64
	ParentSlotGeneration   uint64
	CommitSequence         uint64
	ReservedZero           uint64
	SourceSlotDigest       [AsyncInoutLeaseDigestBytesV4]byte
	ValueLayoutDigest      [AsyncInoutLeaseDigestBytesV4]byte
	OwnerTokenLayoutDigest [AsyncInoutLeaseDigestBytesV4]byte
	TaskIdentityDigest     [AsyncInoutLeaseDigestBytesV4]byte
}

// AsyncInoutFrameSlotV4 is the child-frame shadow: a 128-byte header, the
// value bytes, zero padding, and the owner-token tail. It holds no parent
// address, cap.mem, Memory pair, raw allocator, or pointer authority.
type AsyncInoutFrameSlotV4 struct {
	LeaseHandle       uint64
	LeaseGeneration   uint64
	ValueBytes        uint32
	OwnerTokenCount   uint16
	ValueAlignment    uint8
	Flags             uint8
	PayloadOffset     uint32
	TokenOffset       uint32
	SourceSlotDigest  [AsyncInoutLeaseDigestBytesV4]byte
	ValueLayoutDigest [AsyncInoutLeaseDigestBytesV4]byte
	CleanupPlanDigest [AsyncInoutLeaseDigestBytesV4]byte
	Value             []byte
	OwnerTokens       []uint64
}

// AsyncInoutLeaseLayoutFieldV4 is one record field.
type AsyncInoutLeaseLayoutFieldV4 struct {
	Name   string
	Offset int
	Size   int
}

// AsyncInoutParentLeaseFieldsV4 returns the exact 224-byte lease table.
func AsyncInoutParentLeaseFieldsV4() []AsyncInoutLeaseLayoutFieldV4 {
	return []AsyncInoutLeaseLayoutFieldV4{
		{"state", AsyncInoutLeaseStateOffsetV4, 4},
		{"flags", AsyncInoutLeaseFlagsOffsetV4, 4},
		{"lease_handle", AsyncInoutLeaseHandleOffsetV4, 8},
		{"lease_generation", AsyncInoutLeaseGenerationOffsetV4, 8},
		{"parent_frame_handle", AsyncInoutLeaseParentFrameOffsetV4, 8},
		{"parent_frame_generation", AsyncInoutLeaseParentGenOffsetV4, 8},
		{"child_frame_handle", AsyncInoutLeaseChildFrameOffsetV4, 8},
		{"child_frame_generation", AsyncInoutLeaseChildGenOffsetV4, 8},
		{"parent_slot_address", AsyncInoutLeaseSlotAddressOffsetV4, 8},
		{"parent_slot_bytes", AsyncInoutLeaseSlotBytesOffsetV4, 8},
		{"parent_slot_generation", AsyncInoutLeaseSlotGenOffsetV4, 8},
		{"commit_sequence", AsyncInoutLeaseCommitSeqOffsetV4, 8},
		{"reserved_zero", AsyncInoutLeaseReservedOffsetV4, 8},
		{"source_slot_digest", AsyncInoutLeaseSourceDigestOffsetV4, 32},
		{"value_layout_digest", AsyncInoutLeaseValueDigestOffsetV4, 32},
		{"owner_token_layout_digest", AsyncInoutLeaseTokenDigestOffsetV4, 32},
		{"task_identity_digest", AsyncInoutLeaseTaskDigestOffsetV4, 32},
	}
}

// AsyncInoutFrameSlotHeaderFieldsV4 returns the exact 128-byte header table.
func AsyncInoutFrameSlotHeaderFieldsV4() []AsyncInoutLeaseLayoutFieldV4 {
	return []AsyncInoutLeaseLayoutFieldV4{
		{"lease_handle", AsyncInoutSlotHandleOffsetV4, 8},
		{"lease_generation", AsyncInoutSlotGenerationOffsetV4, 8},
		{"value_bytes", AsyncInoutSlotValueBytesOffsetV4, 4},
		{"owner_token_count", AsyncInoutSlotTokenCountOffsetV4, 2},
		{"value_alignment", AsyncInoutSlotAlignmentOffsetV4, 1},
		{"flags", AsyncInoutSlotFlagsOffsetV4, 1},
		{"payload_offset", AsyncInoutSlotPayloadOffsetV4, 4},
		{"token_offset", AsyncInoutSlotTokenOffsetV4, 4},
		{"source_slot_digest", AsyncInoutSlotSourceDigestOffsetV4, 32},
		{"value_layout_digest", AsyncInoutSlotValueDigestOffsetV4, 32},
		{"cleanup_plan_digest", AsyncInoutSlotCleanupDigestOffsetV4, 32},
	}
}

// AsyncInoutFrameSlotTokenOffsetV4 returns align8(128 + value_bytes) and
// refuses u32 overflow.
func AsyncInoutFrameSlotTokenOffsetV4(valueBytes uint32) (uint32, error) {
	end := uint64(AsyncInoutFrameSlotPayloadAtV4) + uint64(valueBytes)
	aligned := (end + 7) &^ 7
	if aligned > math.MaxUint32 {
		return 0, asyncInoutLeaseErrorV4("frame slot token_offset overflows u32")
	}
	return uint32(aligned), nil
}

// AsyncInoutFrameSlotTotalBytesV4 returns token_offset + 8*owner_token_count
// and refuses overflow.
func AsyncInoutFrameSlotTotalBytesV4(valueBytes uint32, tokens uint16) (int, error) {
	offset, err := AsyncInoutFrameSlotTokenOffsetV4(valueBytes)
	if err != nil {
		return 0, err
	}
	total := uint64(offset) + uint64(tokens)*AsyncInoutOwnerTokenLaneBytesV4
	if total > math.MaxUint32 {
		return 0, asyncInoutLeaseErrorV4("frame slot total bytes overflow u32")
	}
	return int(total), nil
}

// AsyncInoutScalarShadowV4 encodes one signed Int as the admitted shadow: the
// low 32 bits hold the value and the high 32 bits are zero.
func AsyncInoutScalarShadowV4(value int32) []byte {
	raw := make([]byte, AsyncInoutScalarValueBytesV4)
	binary.LittleEndian.PutUint32(raw, uint32(value))
	return raw
}

// AsyncInoutScalarValueV4 decodes the admitted shadow and refuses a nonzero
// high half.
func AsyncInoutScalarValueV4(raw []byte) (int32, error) {
	if len(raw) != AsyncInoutScalarValueBytesV4 {
		return 0, asyncInoutLeaseErrorV4(
			fmt.Sprintf("scalar shadow is %d bytes, want 8", len(raw)))
	}
	if binary.LittleEndian.Uint32(raw[4:]) != 0 {
		return 0, asyncInoutLeaseErrorV4("scalar shadow high 32 bits are nonzero")
	}
	return int32(binary.LittleEndian.Uint32(raw)), nil
}

// ValidateAsyncInoutParentLeaseV4 checks one lease record in its own state.
func ValidateAsyncInoutParentLeaseV4(lease AsyncInoutParentLeaseV4) error {
	if lease.State > AsyncInoutLeaseStateClosedV4 {
		return asyncInoutLeaseErrorV4(fmt.Sprintf("lease state %d is unknown", lease.State))
	}
	if lease.State == AsyncInoutLeaseStateEmptyV4 {
		if lease != (AsyncInoutParentLeaseV4{}) {
			return asyncInoutLeaseErrorV4("EMPTY lease has a nonzero field")
		}
		return nil
	}
	zero := [AsyncInoutLeaseDigestBytesV4]byte{}
	switch {
	case lease.Flags != AsyncInoutLeaseFlagScalarV4:
		return asyncInoutLeaseErrorV4(
			fmt.Sprintf("lease flags %#x are not exactly SCALAR", lease.Flags))
	case lease.LeaseHandle == 0:
		return asyncInoutLeaseErrorV4("lease_handle is zero")
	case lease.LeaseGeneration == 0 || lease.LeaseGeneration == math.MaxUint64:
		return asyncInoutLeaseErrorV4("lease_generation is zero or wrapping")
	case lease.ParentFrameHandle == 0 || lease.ParentFrameGeneration == 0 ||
		lease.ParentFrameGeneration == math.MaxUint64:
		return asyncInoutLeaseErrorV4("parent frame identity is zero or wrapping")
	case lease.ChildFrameHandle == 0 || lease.ChildFrameGeneration == 0 ||
		lease.ChildFrameGeneration == math.MaxUint64:
		return asyncInoutLeaseErrorV4("child frame identity is zero or wrapping")
	case lease.ChildFrameHandle == lease.ParentFrameHandle:
		return asyncInoutLeaseErrorV4("child frame aliases the parent frame")
	case lease.ParentSlotAddress == 0 ||
		lease.ParentSlotAddress%AsyncInoutScalarValueAlignmentV4 != 0:
		return asyncInoutLeaseErrorV4("parent_slot_address is zero or unaligned")
	case lease.ParentSlotBytes != AsyncInoutScalarValueBytesV4:
		return asyncInoutLeaseErrorV4("parent_slot_bytes is not the 8-byte Int slot")
	case lease.ParentSlotAddress > math.MaxUint64-lease.ParentSlotBytes:
		return asyncInoutLeaseErrorV4("parent slot range overflows")
	case lease.ParentSlotGeneration == 0 || lease.ParentSlotGeneration == math.MaxUint64:
		return asyncInoutLeaseErrorV4("parent_slot_generation is zero or wrapping")
	case lease.ReservedZero != 0:
		return asyncInoutLeaseErrorV4("reserved_zero is nonzero")
	case lease.SourceSlotDigest == zero || lease.TaskIdentityDigest == zero:
		return asyncInoutLeaseErrorV4("source slot or Task identity digest is zero")
	}
	if err := asyncInoutDigestEqualsV4("value_layout_digest", lease.ValueLayoutDigest,
		AsyncInoutScalarValueLayoutDigestV4()); err != nil {
		return err
	}
	if err := asyncInoutDigestEqualsV4("owner_token_layout_digest",
		lease.OwnerTokenLayoutDigest, AsyncInoutNoOwnerTokensDigestV4()); err != nil {
		return err
	}
	claimed := lease.State >= AsyncInoutLeaseStateCommittingV4
	switch {
	case claimed && (lease.CommitSequence == 0 || lease.CommitSequence == math.MaxUint64):
		return asyncInoutLeaseErrorV4("claimed lease commit_sequence is zero or wrapping")
	case !claimed && lease.CommitSequence != 0:
		return asyncInoutLeaseErrorV4("unclaimed lease carries a commit_sequence")
	}
	return nil
}

// EncodeAsyncInoutParentLeaseV4 validates and encodes the exact 224 bytes.
func EncodeAsyncInoutParentLeaseV4(lease AsyncInoutParentLeaseV4) ([]byte, error) {
	if err := ValidateAsyncInoutParentLeaseV4(lease); err != nil {
		return nil, err
	}
	raw := make([]byte, AsyncInoutParentLeaseSizeV4)
	binary.LittleEndian.PutUint32(raw[AsyncInoutLeaseStateOffsetV4:], lease.State)
	binary.LittleEndian.PutUint32(raw[AsyncInoutLeaseFlagsOffsetV4:], lease.Flags)
	for index, word := range asyncInoutLeaseWordsV4Ptr(&lease) {
		binary.LittleEndian.PutUint64(raw[AsyncInoutLeaseHandleOffsetV4+index*8:], *word)
	}
	copy(raw[AsyncInoutLeaseSourceDigestOffsetV4:], lease.SourceSlotDigest[:])
	copy(raw[AsyncInoutLeaseValueDigestOffsetV4:], lease.ValueLayoutDigest[:])
	copy(raw[AsyncInoutLeaseTokenDigestOffsetV4:], lease.OwnerTokenLayoutDigest[:])
	copy(raw[AsyncInoutLeaseTaskDigestOffsetV4:], lease.TaskIdentityDigest[:])
	return raw, nil
}

// DecodeAsyncInoutParentLeaseV4 refuses padded, truncated, or invalid bytes.
func DecodeAsyncInoutParentLeaseV4(raw []byte) (AsyncInoutParentLeaseV4, error) {
	if len(raw) != AsyncInoutParentLeaseSizeV4 {
		return AsyncInoutParentLeaseV4{}, asyncInoutLeaseErrorV4(
			fmt.Sprintf("parent lease is %d bytes, want 224", len(raw)))
	}
	lease := AsyncInoutParentLeaseV4{
		State: binary.LittleEndian.Uint32(raw[AsyncInoutLeaseStateOffsetV4:]),
		Flags: binary.LittleEndian.Uint32(raw[AsyncInoutLeaseFlagsOffsetV4:]),
	}
	for index, word := range asyncInoutLeaseWordsV4Ptr(&lease) {
		*word = binary.LittleEndian.Uint64(raw[AsyncInoutLeaseHandleOffsetV4+index*8:])
	}
	copy(lease.SourceSlotDigest[:], raw[AsyncInoutLeaseSourceDigestOffsetV4:])
	copy(lease.ValueLayoutDigest[:], raw[AsyncInoutLeaseValueDigestOffsetV4:])
	copy(lease.OwnerTokenLayoutDigest[:], raw[AsyncInoutLeaseTokenDigestOffsetV4:])
	copy(lease.TaskIdentityDigest[:], raw[AsyncInoutLeaseTaskDigestOffsetV4:])
	if err := ValidateAsyncInoutParentLeaseV4(lease); err != nil {
		return AsyncInoutParentLeaseV4{}, err
	}
	return lease, nil
}

func asyncInoutLeaseWordsV4Ptr(lease *AsyncInoutParentLeaseV4) []*uint64 {
	return []*uint64{
		&lease.LeaseHandle, &lease.LeaseGeneration, &lease.ParentFrameHandle,
		&lease.ParentFrameGeneration, &lease.ChildFrameHandle, &lease.ChildFrameGeneration,
		&lease.ParentSlotAddress, &lease.ParentSlotBytes, &lease.ParentSlotGeneration,
		&lease.CommitSequence, &lease.ReservedZero,
	}
}

// ValidateAsyncInoutFrameSlotV4 checks one initialized shadow slot.
func ValidateAsyncInoutFrameSlotV4(slot AsyncInoutFrameSlotV4) error {
	zero := [AsyncInoutLeaseDigestBytesV4]byte{}
	switch {
	case slot.LeaseHandle == 0:
		return asyncInoutLeaseErrorV4("frame slot lease_handle is zero")
	case slot.LeaseGeneration == 0 || slot.LeaseGeneration == math.MaxUint64:
		return asyncInoutLeaseErrorV4("frame slot lease_generation is zero or wrapping")
	case slot.ValueBytes != AsyncInoutScalarValueBytesV4:
		return asyncInoutLeaseErrorV4("frame slot value_bytes is not the 8-byte Int")
	case slot.OwnerTokenCount != 0 || len(slot.OwnerTokens) != 0:
		return asyncInoutLeaseErrorV4("frame slot owner tokens are not admitted")
	case slot.ValueAlignment != AsyncInoutScalarValueAlignmentV4:
		return asyncInoutLeaseErrorV4("frame slot value_alignment is not 8")
	case slot.Flags&^AsyncInoutSlotFlagMaskV4 != 0:
		return asyncInoutLeaseErrorV4("frame slot flags carry an unknown bit")
	case slot.Flags&AsyncInoutSlotFlagOwnerTokensV4 != 0:
		return asyncInoutLeaseErrorV4("frame slot HAS_OWNER_TOKENS is not admitted")
	case slot.Flags&AsyncInoutSlotFlagInitializedV4 == 0:
		return asyncInoutLeaseErrorV4("frame slot is not INITIALIZED")
	case slot.PayloadOffset != AsyncInoutFrameSlotPayloadAtV4:
		return asyncInoutLeaseErrorV4("frame slot payload_offset is not 128")
	case slot.SourceSlotDigest == zero || slot.CleanupPlanDigest == zero:
		return asyncInoutLeaseErrorV4("frame slot source or cleanup digest is zero")
	}
	offset, err := AsyncInoutFrameSlotTokenOffsetV4(slot.ValueBytes)
	if err != nil {
		return err
	}
	if slot.TokenOffset != offset {
		return asyncInoutLeaseErrorV4(fmt.Sprintf("frame slot token_offset %d, want %d",
			slot.TokenOffset, offset))
	}
	if err := asyncInoutDigestEqualsV4("frame slot value_layout_digest",
		slot.ValueLayoutDigest, AsyncInoutScalarValueLayoutDigestV4()); err != nil {
		return err
	}
	_, err = AsyncInoutScalarValueV4(slot.Value)
	return err
}

// EncodeAsyncInoutFrameSlotV4 validates and encodes the exact slot bytes.
func EncodeAsyncInoutFrameSlotV4(slot AsyncInoutFrameSlotV4) ([]byte, error) {
	if err := ValidateAsyncInoutFrameSlotV4(slot); err != nil {
		return nil, err
	}
	total, err := AsyncInoutFrameSlotTotalBytesV4(slot.ValueBytes, slot.OwnerTokenCount)
	if err != nil {
		return nil, err
	}
	raw := make([]byte, total)
	binary.LittleEndian.PutUint64(raw[AsyncInoutSlotHandleOffsetV4:], slot.LeaseHandle)
	binary.LittleEndian.PutUint64(raw[AsyncInoutSlotGenerationOffsetV4:], slot.LeaseGeneration)
	binary.LittleEndian.PutUint32(raw[AsyncInoutSlotValueBytesOffsetV4:], slot.ValueBytes)
	binary.LittleEndian.PutUint16(raw[AsyncInoutSlotTokenCountOffsetV4:], slot.OwnerTokenCount)
	raw[AsyncInoutSlotAlignmentOffsetV4] = slot.ValueAlignment
	raw[AsyncInoutSlotFlagsOffsetV4] = slot.Flags
	binary.LittleEndian.PutUint32(raw[AsyncInoutSlotPayloadOffsetV4:], slot.PayloadOffset)
	binary.LittleEndian.PutUint32(raw[AsyncInoutSlotTokenOffsetV4:], slot.TokenOffset)
	copy(raw[AsyncInoutSlotSourceDigestOffsetV4:], slot.SourceSlotDigest[:])
	copy(raw[AsyncInoutSlotValueDigestOffsetV4:], slot.ValueLayoutDigest[:])
	copy(raw[AsyncInoutSlotCleanupDigestOffsetV4:], slot.CleanupPlanDigest[:])
	copy(raw[AsyncInoutFrameSlotPayloadAtV4:], slot.Value)
	return raw, nil
}

// DecodeAsyncInoutFrameSlotV4 refuses truncated, padded, or invalid bytes and
// nonzero padding.
func DecodeAsyncInoutFrameSlotV4(raw []byte) (AsyncInoutFrameSlotV4, error) {
	if len(raw) < AsyncInoutFrameSlotHeaderSizeV4 {
		return AsyncInoutFrameSlotV4{}, asyncInoutLeaseErrorV4(
			fmt.Sprintf("frame slot is %d bytes, shorter than the header", len(raw)))
	}
	slot := AsyncInoutFrameSlotV4{
		LeaseHandle:     binary.LittleEndian.Uint64(raw[AsyncInoutSlotHandleOffsetV4:]),
		LeaseGeneration: binary.LittleEndian.Uint64(raw[AsyncInoutSlotGenerationOffsetV4:]),
		ValueBytes:      binary.LittleEndian.Uint32(raw[AsyncInoutSlotValueBytesOffsetV4:]),
		OwnerTokenCount: binary.LittleEndian.Uint16(raw[AsyncInoutSlotTokenCountOffsetV4:]),
		ValueAlignment:  raw[AsyncInoutSlotAlignmentOffsetV4],
		Flags:           raw[AsyncInoutSlotFlagsOffsetV4],
		PayloadOffset:   binary.LittleEndian.Uint32(raw[AsyncInoutSlotPayloadOffsetV4:]),
		TokenOffset:     binary.LittleEndian.Uint32(raw[AsyncInoutSlotTokenOffsetV4:]),
	}
	copy(slot.SourceSlotDigest[:], raw[AsyncInoutSlotSourceDigestOffsetV4:])
	copy(slot.ValueLayoutDigest[:], raw[AsyncInoutSlotValueDigestOffsetV4:])
	copy(slot.CleanupPlanDigest[:], raw[AsyncInoutSlotCleanupDigestOffsetV4:])
	total, err := AsyncInoutFrameSlotTotalBytesV4(slot.ValueBytes, slot.OwnerTokenCount)
	if err != nil {
		return AsyncInoutFrameSlotV4{}, err
	}
	if len(raw) != total {
		return AsyncInoutFrameSlotV4{}, asyncInoutLeaseErrorV4(
			fmt.Sprintf("frame slot is %d bytes, want %d", len(raw), total))
	}
	// token_offset must be exactly align8(128 + value_bytes) before any token
	// read: total was computed from that offset, so the token lanes then end
	// at len(raw).
	offset, err := AsyncInoutFrameSlotTokenOffsetV4(slot.ValueBytes)
	if err != nil {
		return AsyncInoutFrameSlotV4{}, err
	}
	if slot.TokenOffset != offset {
		return AsyncInoutFrameSlotV4{}, asyncInoutLeaseErrorV4(fmt.Sprintf(
			"frame slot token_offset %d, want %d", slot.TokenOffset, offset))
	}
	end := AsyncInoutFrameSlotPayloadAtV4 + int(slot.ValueBytes)
	for _, value := range raw[end:slot.TokenOffset] {
		if value != 0 {
			return AsyncInoutFrameSlotV4{}, asyncInoutLeaseErrorV4(
				"frame slot value padding is nonzero")
		}
	}
	slot.Value = append([]byte(nil), raw[AsyncInoutFrameSlotPayloadAtV4:end]...)
	for index := 0; index < int(slot.OwnerTokenCount); index++ {
		at := int(slot.TokenOffset) + index*AsyncInoutOwnerTokenLaneBytesV4
		slot.OwnerTokens = append(slot.OwnerTokens, binary.LittleEndian.Uint64(raw[at:]))
	}
	if err := ValidateAsyncInoutFrameSlotV4(slot); err != nil {
		return AsyncInoutFrameSlotV4{}, err
	}
	return slot, nil
}

// ValidateAsyncInoutLeaseSlotPairV4 binds one live shadow to its lease.
func ValidateAsyncInoutLeaseSlotPairV4(
	lease AsyncInoutParentLeaseV4,
	slot AsyncInoutFrameSlotV4,
) error {
	if err := ValidateAsyncInoutParentLeaseV4(lease); err != nil {
		return err
	}
	if err := ValidateAsyncInoutFrameSlotV4(slot); err != nil {
		return err
	}
	switch {
	case lease.State != AsyncInoutLeaseStateActiveV4 &&
		lease.State != AsyncInoutLeaseStateCommittingV4 &&
		lease.State != AsyncInoutLeaseStateAbortingV4:
		return asyncInoutLeaseErrorV4(
			fmt.Sprintf("lease state %d has no live shadow", lease.State))
	case slot.LeaseHandle != lease.LeaseHandle || slot.LeaseGeneration != lease.LeaseGeneration:
		return asyncInoutLeaseErrorV4("frame slot lease identity differs")
	case slot.SourceSlotDigest != lease.SourceSlotDigest:
		return asyncInoutLeaseErrorV4("frame slot source_slot_digest differs (sibling slot)")
	case slot.ValueLayoutDigest != lease.ValueLayoutDigest:
		return asyncInoutLeaseErrorV4("frame slot value_layout_digest differs")
	case uint64(slot.ValueBytes) != lease.ParentSlotBytes:
		return asyncInoutLeaseErrorV4("frame slot value_bytes differ from the parent slot")
	}
	return nil
}

// ValidateAsyncInoutLeaseResumeV4 refuses any observed lease that is not the
// exact committed record: a stale generation, changed slot address, or changed
// digest refuses before user code.
func ValidateAsyncInoutLeaseResumeV4(expected, observed AsyncInoutParentLeaseV4) error {
	if err := ValidateAsyncInoutParentLeaseV4(observed); err != nil {
		return err
	}
	switch {
	case observed.LeaseHandle != expected.LeaseHandle ||
		observed.LeaseGeneration != expected.LeaseGeneration:
		return asyncInoutLeaseErrorV4("stale lease generation")
	case observed.ParentFrameHandle != expected.ParentFrameHandle ||
		observed.ParentFrameGeneration != expected.ParentFrameGeneration:
		return asyncInoutLeaseErrorV4("stale parent frame generation")
	case observed.ChildFrameHandle != expected.ChildFrameHandle ||
		observed.ChildFrameGeneration != expected.ChildFrameGeneration:
		return asyncInoutLeaseErrorV4("stale child frame generation")
	case observed.ParentSlotAddress != expected.ParentSlotAddress ||
		observed.ParentSlotGeneration != expected.ParentSlotGeneration:
		return asyncInoutLeaseErrorV4("changed parent slot address or stale slot generation")
	case observed.TaskIdentityDigest != expected.TaskIdentityDigest:
		return asyncInoutLeaseErrorV4("stale Task identity")
	case observed != expected:
		return asyncInoutLeaseErrorV4("resumed lease differs from the committed record")
	}
	return nil
}

// ValidateAsyncInoutLeaseTransitionV4 admits only the nine contract edges.
func ValidateAsyncInoutLeaseTransitionV4(from uint32, to uint32) error {
	if !asyncInoutLeaseEdgesV4()[[2]uint32{from, to}] {
		return asyncInoutLeaseErrorV4(fmt.Sprintf("state edge %d->%d is forbidden", from, to))
	}
	return nil
}

// AsyncInoutLeaseEdgesV4 returns the exact legal state edges.
func AsyncInoutLeaseEdgesV4() [][2]uint32 {
	return [][2]uint32{
		{AsyncInoutLeaseStateEmptyV4, AsyncInoutLeaseStatePreparedV4},
		{AsyncInoutLeaseStatePreparedV4, AsyncInoutLeaseStateActiveV4},
		{AsyncInoutLeaseStateActiveV4, AsyncInoutLeaseStateCommittingV4},
		{AsyncInoutLeaseStateCommittingV4, AsyncInoutLeaseStateCommittedV4},
		{AsyncInoutLeaseStateCommittedV4, AsyncInoutLeaseStateClosingV4},
		{AsyncInoutLeaseStateActiveV4, AsyncInoutLeaseStateAbortingV4},
		{AsyncInoutLeaseStateAbortingV4, AsyncInoutLeaseStateAbortedV4},
		{AsyncInoutLeaseStateAbortedV4, AsyncInoutLeaseStateClosingV4},
		{AsyncInoutLeaseStateClosingV4, AsyncInoutLeaseStateClosedV4},
	}
}

func asyncInoutLeaseEdgesV4() map[[2]uint32]bool {
	edges := map[[2]uint32]bool{}
	for _, edge := range AsyncInoutLeaseEdgesV4() {
		edges[edge] = true
	}
	return edges
}

// AsyncInoutLeaseRegistryV4 is the unit model of lease-generation and
// commit-sequence retirement. It is supporting evidence only.
type AsyncInoutLeaseRegistryV4 struct {
	lastGeneration map[uint64]uint64
	lastSequence   uint64
}

// NewAsyncInoutLeaseRegistryV4 starts a registry whose last assigned
// commit_sequence is lastSequence.
func NewAsyncInoutLeaseRegistryV4(lastSequence uint64) *AsyncInoutLeaseRegistryV4 {
	return &AsyncInoutLeaseRegistryV4{lastGeneration: map[uint64]uint64{},
		lastSequence: lastSequence}
}

// AsyncInoutLeaseTransactionV4 is the unit model of one exactly-once inout
// transaction over a parent Int slot image.
type AsyncInoutLeaseTransactionV4 struct {
	registry   *AsyncInoutLeaseRegistryV4
	Lease      AsyncInoutParentLeaseV4
	Slot       AsyncInoutFrameSlotV4
	Parent     []byte
	Writebacks int
	Released   bool
	cleanup    [AsyncInoutLeaseDigestBytesV4]byte
}

// Prepare validates a PREPARED lease and a parent Int image. It changes no
// parent state and refuses any reused lease generation.
func (r *AsyncInoutLeaseRegistryV4) Prepare(
	lease AsyncInoutParentLeaseV4,
	parent []byte,
	cleanup [AsyncInoutLeaseDigestBytesV4]byte,
) (*AsyncInoutLeaseTransactionV4, error) {
	if lease.State != AsyncInoutLeaseStatePreparedV4 {
		return nil, asyncInoutLeaseErrorV4("prepare needs a PREPARED lease")
	}
	if err := ValidateAsyncInoutParentLeaseV4(lease); err != nil {
		return nil, err
	}
	if _, err := AsyncInoutScalarValueV4(parent); err != nil {
		return nil, err
	}
	if cleanup == ([AsyncInoutLeaseDigestBytesV4]byte{}) {
		return nil, asyncInoutLeaseErrorV4("prepare cleanup plan digest is zero")
	}
	if last, ok := r.lastGeneration[lease.LeaseHandle]; ok && lease.LeaseGeneration <= last {
		return nil, asyncInoutLeaseErrorV4("lease generation reuse")
	}
	r.lastGeneration[lease.LeaseHandle] = lease.LeaseGeneration
	return &AsyncInoutLeaseTransactionV4{registry: r, Lease: lease,
		Parent: append([]byte(nil), parent...), cleanup: cleanup}, nil
}

func (t *AsyncInoutLeaseTransactionV4) step(to uint32) error {
	if err := ValidateAsyncInoutLeaseTransitionV4(t.Lease.State, to); err != nil {
		return err
	}
	next := t.Lease
	next.State = to
	if err := ValidateAsyncInoutParentLeaseV4(next); err != nil {
		return err
	}
	t.Lease = next
	return nil
}

func (t *AsyncInoutLeaseTransactionV4) claim(to uint32) error {
	if t.Lease.State != AsyncInoutLeaseStateActiveV4 {
		return asyncInoutLeaseErrorV4(
			fmt.Sprintf("terminal claim from state %d refuses", t.Lease.State))
	}
	if t.registry.lastSequence >= math.MaxUint64-1 {
		return asyncInoutLeaseErrorV4("commit_sequence is exhausted; retire the slot")
	}
	if err := ValidateAsyncInoutLeaseTransitionV4(t.Lease.State, to); err != nil {
		return err
	}
	t.registry.lastSequence++
	next := t.Lease
	next.State, next.CommitSequence = to, t.registry.lastSequence
	if err := ValidateAsyncInoutParentLeaseV4(next); err != nil {
		return err
	}
	t.Lease = next
	return nil
}

// Commit copies the parent scalar into the shadow, publishes ACTIVE, and
// removes caller access.
func (t *AsyncInoutLeaseTransactionV4) Commit() error {
	if t.Lease.State != AsyncInoutLeaseStatePreparedV4 {
		return asyncInoutLeaseErrorV4("commit needs a PREPARED lease")
	}
	slot := AsyncInoutFrameSlotV4{
		LeaseHandle: t.Lease.LeaseHandle, LeaseGeneration: t.Lease.LeaseGeneration,
		ValueBytes: AsyncInoutScalarValueBytesV4, ValueAlignment: AsyncInoutScalarValueAlignmentV4,
		Flags: AsyncInoutSlotFlagInitializedV4, PayloadOffset: AsyncInoutFrameSlotPayloadAtV4,
		TokenOffset: AsyncInoutScalarSlotBytesV4, SourceSlotDigest: t.Lease.SourceSlotDigest,
		ValueLayoutDigest: t.Lease.ValueLayoutDigest, CleanupPlanDigest: t.cleanup,
		Value: append([]byte(nil), t.Parent...),
	}
	if err := t.step(AsyncInoutLeaseStateActiveV4); err != nil {
		return err
	}
	t.Slot = slot
	return ValidateAsyncInoutLeaseSlotPairV4(t.Lease, t.Slot)
}

// WriteShadow is one child assignment. It never reaches the parent slot.
func (t *AsyncInoutLeaseTransactionV4) WriteShadow(value int32) error {
	if t.Lease.State != AsyncInoutLeaseStateActiveV4 {
		return asyncInoutLeaseErrorV4("shadow write outside ACTIVE")
	}
	t.Slot.Value = AsyncInoutScalarShadowV4(value)
	t.Slot.Flags |= AsyncInoutSlotFlagDirtyV4
	return ValidateAsyncInoutLeaseSlotPairV4(t.Lease, t.Slot)
}

// ReadShadow is one child read of the shadow.
func (t *AsyncInoutLeaseTransactionV4) ReadShadow() (int32, error) {
	if t.Lease.State != AsyncInoutLeaseStateActiveV4 {
		return 0, asyncInoutLeaseErrorV4("shadow read outside ACTIVE")
	}
	return AsyncInoutScalarValueV4(t.Slot.Value)
}

// Succeed claims COMMITTING, validates, performs one aligned store, publishes
// COMMITTED, and clears the shadow.
func (t *AsyncInoutLeaseTransactionV4) Succeed() error {
	if err := t.claim(AsyncInoutLeaseStateCommittingV4); err != nil {
		return err
	}
	if err := ValidateAsyncInoutLeaseSlotPairV4(t.Lease, t.Slot); err != nil {
		return err
	}
	if t.Writebacks != 0 {
		return asyncInoutLeaseErrorV4("writeback is never retried")
	}
	t.Parent = append([]byte(nil), t.Slot.Value...)
	t.Writebacks++
	if err := t.step(AsyncInoutLeaseStateCommittedV4); err != nil {
		return err
	}
	t.Slot = AsyncInoutFrameSlotV4{}
	return nil
}

// Abort claims ABORTING, cleans the shadow, and publishes ABORTED with the
// parent slot unchanged.
func (t *AsyncInoutLeaseTransactionV4) Abort() error {
	if err := t.claim(AsyncInoutLeaseStateAbortingV4); err != nil {
		return err
	}
	t.Slot = AsyncInoutFrameSlotV4{}
	return t.step(AsyncInoutLeaseStateAbortedV4)
}

// Close publishes CLOSING then CLOSED with the claimed sequence.
func (t *AsyncInoutLeaseTransactionV4) Close() error {
	if t.Lease.State != AsyncInoutLeaseStateCommittedV4 &&
		t.Lease.State != AsyncInoutLeaseStateAbortedV4 {
		return asyncInoutLeaseErrorV4(fmt.Sprintf("close from state %d refuses", t.Lease.State))
	}
	if err := t.step(AsyncInoutLeaseStateClosingV4); err != nil {
		return err
	}
	return t.step(AsyncInoutLeaseStateClosedV4)
}

// ReleaseParent releases the parent frame only after the lease is CLOSED.
func (t *AsyncInoutLeaseTransactionV4) ReleaseParent() error {
	if t.Lease.State != AsyncInoutLeaseStateClosedV4 {
		return asyncInoutLeaseErrorV4("parent release before the lease is CLOSED")
	}
	if t.Released {
		return asyncInoutLeaseErrorV4("parent released twice")
	}
	t.Released = true
	return nil
}

func asyncInoutDigestEqualsV4(name string, got [AsyncInoutLeaseDigestBytesV4]byte,
	want string) error {
	expected, err := AsyncInoutDigestBytesV4(want)
	if err != nil {
		return err
	}
	if got != expected {
		return asyncInoutLeaseErrorV4(name + " differs from the admitted layout")
	}
	return nil
}

func asyncInoutLeaseDigestV4(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func asyncInoutLeaseErrorV4(reason string) error {
	return fmt.Errorf("async inout lease v4: %s", reason)
}

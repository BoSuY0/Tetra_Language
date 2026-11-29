package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
)

// This file owns the unselected D4-P9 raw-pointer suspension lease records of
// docs/architecture/async_pointer_borrow_successor_v4.md. No compiler path,
// provider, runtime object, or corpus root selects these layouts.

const (
	AsyncPointerLeaseSchemaV4    = "tetra.async-pointer-borrow-successor.v4"
	AsyncPointerLeaseStatusV4    = "UNSELECTED_CONTRACT"
	AsyncPointerLeaseSelectionV4 = "NONE"

	AsyncPointerFrameLeafSizeV4    = 96
	AsyncPointerParentLeaseSizeV4  = 192
	AsyncPointerLeaseAlignV4       = 8
	AsyncPointerLeaseDigestBytesV4 = 32

	AsyncPointerFrameLeafHandleOffsetV4     = 0
	AsyncPointerFrameLeafGenerationOffsetV4 = 8
	AsyncPointerFrameLeafPointerOffsetV4    = 16
	AsyncPointerFrameLeafBaseOffsetV4       = 24
	AsyncPointerFrameLeafUsableOffsetV4     = 32
	AsyncPointerFrameLeafTokenOffsetV4      = 40
	AsyncPointerFrameLeafStartOffsetV4      = 48
	AsyncPointerFrameLeafLimitOffsetV4      = 56
	AsyncPointerFrameLeafDigestOffsetV4     = 64

	AsyncPointerParentLeaseStateOffsetV4        = 0
	AsyncPointerParentLeaseFlagsOffsetV4        = 4
	AsyncPointerParentLeaseHandleOffsetV4       = 8
	AsyncPointerParentLeaseGenerationOffsetV4   = 16
	AsyncPointerParentLeaseParentFrameOffsetV4  = 24
	AsyncPointerParentLeaseParentGenOffsetV4    = 32
	AsyncPointerParentLeaseChildFrameOffsetV4   = 40
	AsyncPointerParentLeaseChildGenOffsetV4     = 48
	AsyncPointerParentLeaseBaseOffsetV4         = 56
	AsyncPointerParentLeaseUsableOffsetV4       = 64
	AsyncPointerParentLeaseTokenOffsetV4        = 72
	AsyncPointerParentLeaseClaimOffsetV4        = 80
	AsyncPointerParentLeaseReservedOffsetV4     = 88
	AsyncPointerParentLeaseSourceDigestOffsetV4 = 96
	AsyncPointerParentLeaseTaskDigestOffsetV4   = 128
	AsyncPointerParentLeaseContinuationOffsetV4 = 160
)

// Parent lease states. The only edges are EMPTY->PREPARED->ACTIVE->CLOSING->
// CLOSED and ACTIVE->TRANSFERRED->CLOSING->CLOSED.
const (
	AsyncPointerLeaseStateEmptyV4       uint32 = 0
	AsyncPointerLeaseStatePreparedV4    uint32 = 1
	AsyncPointerLeaseStateActiveV4      uint32 = 2
	AsyncPointerLeaseStateTransferredV4 uint32 = 3
	AsyncPointerLeaseStateClosingV4     uint32 = 4
	AsyncPointerLeaseStateClosedV4      uint32 = 5
)

// Parent lease access flags. Every other bit refuses.
const (
	AsyncPointerLeaseFlagReadV4           uint32 = 1
	AsyncPointerLeaseFlagWriteV4          uint32 = 2
	AsyncPointerLeaseFlagResultTransferV4 uint32 = 4
	AsyncPointerLeaseFlagMaskV4                  = AsyncPointerLeaseFlagReadV4 |
		AsyncPointerLeaseFlagWriteV4 | AsyncPointerLeaseFlagResultTransferV4
)

// Typed pointer carrier kinds and their exact P9 shape.
const (
	AsyncPointerCarrierDirectV4   = "direct_ptr"
	AsyncPointerCarrierGenericV4  = "generic_ptr"
	AsyncPointerCarrierOptionalV4 = "optional_ptr"
	AsyncPointerCarrierRouteV4    = "route_ptr"

	AsyncPointerCarrierSlotBytesV4    = 8
	AsyncPointerCarrierOwnedBytesV4   = 8
	AsyncPointerCarrierViewBytesV4    = 24
	AsyncPointerCarrierAffineBytesV4  = 24
	AsyncPointerCarrierPointerBytesV4 = 96
)

// AsyncPointerLeaseProjectionV4 is the exact projection block of the contract,
// including its final LF.
const AsyncPointerLeaseProjectionV4 = "schema=tetra.async-pointer-borrow-successor.v4\n" +
	"status=CONTRACT_ONLY\n" +
	"target=linux-x64-memory-runtime-v2\n" +
	"predecessor=async_native_admission_lifetime_successor_v3\n" +
	"typed_carrier_peer=async_task_typed_carriers_successor_v4\n" +
	"source=verified_raw_Allocation_borrow_or_checked_derivation\n" +
	"bounds=allocation_base_plus_usable_bytes_plus_checked_offset_and_width\n" +
	"provenance=source_parameter_plus_flattened_slot_plus_allocation_token\n" +
	"generation=allocation_token_plus_nonwrapping_parent_lease_generation\n" +
	"frame_leaf=AsyncPointerFrameLeafV4_size96_align8\n" +
	"parent_lease=AsyncPointerParentLeaseV4_size192_align8\n" +
	"typed_pointer_carrier=8*S+8*O+24*V+24*A+96*P\n" +
	"typed_view_lease_substitution=FORBIDDEN\n" +
	"parent_owner=retained_until_terminal_lease_close\n" +
	"cap_mem_frame_storage=FORBIDDEN\n" +
	"memory_pair_frame_storage=FORBIDDEN\n" +
	"resume_pair=REACQUIRE_EXACT_TASK_PAIR_BEFORE_USER_CODE\n" +
	"success=TRANSFER_SAME_LEASE_WITH_LIVE_POINTER_LEAF\n" +
	"failure=NO_SUCCESS_POINTER_AND_CLOSE_AFTER_READER_EXCLUSION\n" +
	"cancellation=ONE_CLAIM_AND_CLOSE_BEFORE_PARENT_RELEASE\n" +
	"stale=REFUSE_BEFORE_USER_CODE\n" +
	"escape=COMPILE_REFUSAL\n" +
	"native_mutation_or_early_release=FATAL_WITH_EVIDENCE\n" +
	"corpus_unlock=19,20,21,22\n" +
	"corpus_prerequisite_only=18\n" +
	"native_evidence=REAL_PROVIDER_1000_2000_BALANCED_FLAT_RSS\n" +
	"selection=NONE\n"

// AsyncPointerLeaseProjectionDigestV4 returns the sha256 digest of the exact
// projection bytes.
func AsyncPointerLeaseProjectionDigestV4() string {
	return asyncPointerLeaseDigestV4([]byte(AsyncPointerLeaseProjectionV4))
}

// AsyncPointerFrameLeafV4 is the 96-byte frame sidecar. It holds no Memory
// domain, allocator authority, cap.mem, or allocation owner.
type AsyncPointerFrameLeafV4 struct {
	LeaseHandle          uint64
	LeaseGeneration      uint64
	PointerValue         uint64
	AllocationBase       uint64
	UsableBytes          uint64
	AllocationToken      uint64
	OffsetBytes          uint64
	LimitOffsetExclusive uint64
	SourceLeafDigest     [AsyncPointerLeaseDigestBytesV4]byte
}

// AsyncPointerParentLeaseV4 is the 192-byte private parent lease record.
type AsyncPointerParentLeaseV4 struct {
	State                    uint32
	AccessFlags              uint32
	LeaseHandle              uint64
	LeaseGeneration          uint64
	ParentFrameHandle        uint64
	ParentFrameGeneration    uint64
	ChildFrameHandle         uint64
	ChildFrameGeneration     uint64
	AllocationBase           uint64
	UsableBytes              uint64
	AllocationToken          uint64
	ClaimSequence            uint64
	ReservedZero             uint64
	SourceLeafDigest         [AsyncPointerLeaseDigestBytesV4]byte
	TaskIdentityDigest       [AsyncPointerLeaseDigestBytesV4]byte
	ContinuationLayoutDigest [AsyncPointerLeaseDigestBytesV4]byte
}

// AsyncPointerLeaseLayoutFieldV4 names one field of an exact layout.
type AsyncPointerLeaseLayoutFieldV4 struct {
	Name   string
	Offset int
	Size   int
}

// AsyncPointerFrameLeafFieldsV4 returns the exact 96-byte leaf field table.
func AsyncPointerFrameLeafFieldsV4() []AsyncPointerLeaseLayoutFieldV4 {
	return []AsyncPointerLeaseLayoutFieldV4{
		{"lease_handle", AsyncPointerFrameLeafHandleOffsetV4, 8},
		{"lease_generation", AsyncPointerFrameLeafGenerationOffsetV4, 8},
		{"pointer_value", AsyncPointerFrameLeafPointerOffsetV4, 8},
		{"allocation_base", AsyncPointerFrameLeafBaseOffsetV4, 8},
		{"usable_bytes", AsyncPointerFrameLeafUsableOffsetV4, 8},
		{"allocation_token", AsyncPointerFrameLeafTokenOffsetV4, 8},
		{"offset_bytes", AsyncPointerFrameLeafStartOffsetV4, 8},
		{"limit_offset_exclusive", AsyncPointerFrameLeafLimitOffsetV4, 8},
		{"source_leaf_digest", AsyncPointerFrameLeafDigestOffsetV4, 32},
	}
}

// AsyncPointerParentLeaseFieldsV4 returns the exact 192-byte lease field table.
func AsyncPointerParentLeaseFieldsV4() []AsyncPointerLeaseLayoutFieldV4 {
	return []AsyncPointerLeaseLayoutFieldV4{
		{"state", AsyncPointerParentLeaseStateOffsetV4, 4},
		{"access_flags", AsyncPointerParentLeaseFlagsOffsetV4, 4},
		{"lease_handle", AsyncPointerParentLeaseHandleOffsetV4, 8},
		{"lease_generation", AsyncPointerParentLeaseGenerationOffsetV4, 8},
		{"parent_frame_handle", AsyncPointerParentLeaseParentFrameOffsetV4, 8},
		{"parent_frame_generation", AsyncPointerParentLeaseParentGenOffsetV4, 8},
		{"child_frame_handle", AsyncPointerParentLeaseChildFrameOffsetV4, 8},
		{"child_frame_generation", AsyncPointerParentLeaseChildGenOffsetV4, 8},
		{"allocation_base", AsyncPointerParentLeaseBaseOffsetV4, 8},
		{"usable_bytes", AsyncPointerParentLeaseUsableOffsetV4, 8},
		{"allocation_token", AsyncPointerParentLeaseTokenOffsetV4, 8},
		{"claim_sequence", AsyncPointerParentLeaseClaimOffsetV4, 8},
		{"reserved_zero", AsyncPointerParentLeaseReservedOffsetV4, 8},
		{"source_leaf_digest", AsyncPointerParentLeaseSourceDigestOffsetV4, 32},
		{"task_identity_digest", AsyncPointerParentLeaseTaskDigestOffsetV4, 32},
		{"continuation_layout_digest", AsyncPointerParentLeaseContinuationOffsetV4, 32},
	}
}

// ValidateAsyncPointerFrameLeafV4 checks one live leaf in isolation.
func ValidateAsyncPointerFrameLeafV4(leaf AsyncPointerFrameLeafV4) error {
	switch {
	case leaf.LeaseHandle == 0:
		return asyncPointerLeaseErrorV4("frame leaf lease_handle is zero")
	case leaf.LeaseGeneration == 0 || leaf.LeaseGeneration == math.MaxUint64:
		return asyncPointerLeaseErrorV4("frame leaf lease_generation is zero or wrapping")
	case leaf.AllocationBase == 0 || leaf.UsableBytes == 0 || leaf.AllocationToken == 0:
		return asyncPointerLeaseErrorV4("frame leaf allocation identity is incomplete")
	case leaf.UsableBytes > math.MaxUint64-leaf.AllocationBase:
		return asyncPointerLeaseErrorV4("frame leaf allocation range overflows")
	case leaf.OffsetBytes >= leaf.LimitOffsetExclusive:
		return asyncPointerLeaseErrorV4("frame leaf offset is not below its exclusive limit")
	case leaf.LimitOffsetExclusive > leaf.UsableBytes:
		return asyncPointerLeaseErrorV4("frame leaf limit exceeds usable_bytes")
	case leaf.PointerValue != leaf.AllocationBase+leaf.OffsetBytes:
		return asyncPointerLeaseErrorV4("frame leaf pointer_value is not base plus offset")
	case leaf.SourceLeafDigest == [AsyncPointerLeaseDigestBytesV4]byte{}:
		return asyncPointerLeaseErrorV4("frame leaf source_leaf_digest is zero")
	}
	return nil
}

// EncodeAsyncPointerFrameLeafV4 validates and encodes the exact 96 bytes.
func EncodeAsyncPointerFrameLeafV4(leaf AsyncPointerFrameLeafV4) ([]byte, error) {
	if err := ValidateAsyncPointerFrameLeafV4(leaf); err != nil {
		return nil, err
	}
	raw := make([]byte, AsyncPointerFrameLeafSizeV4)
	words := []uint64{
		leaf.LeaseHandle, leaf.LeaseGeneration, leaf.PointerValue, leaf.AllocationBase,
		leaf.UsableBytes, leaf.AllocationToken, leaf.OffsetBytes, leaf.LimitOffsetExclusive,
	}
	for index, word := range words {
		binary.LittleEndian.PutUint64(raw[index*8:], word)
	}
	copy(raw[AsyncPointerFrameLeafDigestOffsetV4:], leaf.SourceLeafDigest[:])
	return raw, nil
}

// DecodeAsyncPointerFrameLeafV4 refuses padded, truncated, or invalid bytes.
func DecodeAsyncPointerFrameLeafV4(raw []byte) (AsyncPointerFrameLeafV4, error) {
	if len(raw) != AsyncPointerFrameLeafSizeV4 {
		return AsyncPointerFrameLeafV4{}, asyncPointerLeaseErrorV4(
			fmt.Sprintf("frame leaf is %d bytes, want 96", len(raw)),
		)
	}
	word := func(offset int) uint64 { return binary.LittleEndian.Uint64(raw[offset:]) }
	leaf := AsyncPointerFrameLeafV4{
		LeaseHandle:          word(AsyncPointerFrameLeafHandleOffsetV4),
		LeaseGeneration:      word(AsyncPointerFrameLeafGenerationOffsetV4),
		PointerValue:         word(AsyncPointerFrameLeafPointerOffsetV4),
		AllocationBase:       word(AsyncPointerFrameLeafBaseOffsetV4),
		UsableBytes:          word(AsyncPointerFrameLeafUsableOffsetV4),
		AllocationToken:      word(AsyncPointerFrameLeafTokenOffsetV4),
		OffsetBytes:          word(AsyncPointerFrameLeafStartOffsetV4),
		LimitOffsetExclusive: word(AsyncPointerFrameLeafLimitOffsetV4),
	}
	copy(leaf.SourceLeafDigest[:], raw[AsyncPointerFrameLeafDigestOffsetV4:])
	if err := ValidateAsyncPointerFrameLeafV4(leaf); err != nil {
		return AsyncPointerFrameLeafV4{}, err
	}
	return leaf, nil
}

// ValidateAsyncPointerParentLeaseV4 checks one lease record in isolation.
func ValidateAsyncPointerParentLeaseV4(lease AsyncPointerParentLeaseV4) error {
	if lease.State > AsyncPointerLeaseStateClosedV4 {
		return asyncPointerLeaseErrorV4(
			fmt.Sprintf("parent lease state %d is unknown", lease.State))
	}
	if lease.State == AsyncPointerLeaseStateEmptyV4 {
		if lease != (AsyncPointerParentLeaseV4{}) {
			return asyncPointerLeaseErrorV4("EMPTY parent lease has a nonzero field")
		}
		return nil
	}
	zero := [AsyncPointerLeaseDigestBytesV4]byte{}
	switch {
	case lease.AccessFlags == 0 || lease.AccessFlags&^AsyncPointerLeaseFlagMaskV4 != 0:
		return asyncPointerLeaseErrorV4("parent lease access_flags are empty or unknown")
	case lease.LeaseHandle == 0:
		return asyncPointerLeaseErrorV4("parent lease lease_handle is zero")
	case lease.LeaseGeneration == 0 || lease.LeaseGeneration == math.MaxUint64:
		return asyncPointerLeaseErrorV4("parent lease lease_generation is zero or wrapping")
	case lease.ParentFrameHandle == 0 || lease.ParentFrameGeneration == 0:
		return asyncPointerLeaseErrorV4("parent lease parent frame identity is zero")
	case lease.ChildFrameHandle == 0 || lease.ChildFrameGeneration == 0:
		return asyncPointerLeaseErrorV4("parent lease child frame identity is zero")
	case lease.ChildFrameHandle == lease.ParentFrameHandle:
		return asyncPointerLeaseErrorV4("parent lease child frame aliases the parent frame")
	case lease.AllocationBase == 0 || lease.UsableBytes == 0 || lease.AllocationToken == 0:
		return asyncPointerLeaseErrorV4("parent lease allocation identity is incomplete")
	case lease.UsableBytes > math.MaxUint64-lease.AllocationBase:
		return asyncPointerLeaseErrorV4("parent lease allocation range overflows")
	case lease.ReservedZero != 0:
		return asyncPointerLeaseErrorV4("parent lease reserved_zero is nonzero")
	case lease.SourceLeafDigest == zero || lease.TaskIdentityDigest == zero ||
		lease.ContinuationLayoutDigest == zero:
		return asyncPointerLeaseErrorV4("parent lease digest is zero")
	}
	claimed := lease.State == AsyncPointerLeaseStateTransferredV4 ||
		lease.State == AsyncPointerLeaseStateClosingV4 ||
		lease.State == AsyncPointerLeaseStateClosedV4
	if claimed != (lease.ClaimSequence != 0) {
		return asyncPointerLeaseErrorV4("parent lease claim_sequence does not match its state")
	}
	if lease.State == AsyncPointerLeaseStateTransferredV4 &&
		lease.AccessFlags&AsyncPointerLeaseFlagResultTransferV4 == 0 {
		return asyncPointerLeaseErrorV4("TRANSFERRED parent lease lacks RESULT_TRANSFER")
	}
	return nil
}

// EncodeAsyncPointerParentLeaseV4 validates and encodes the exact 192 bytes.
func EncodeAsyncPointerParentLeaseV4(lease AsyncPointerParentLeaseV4) ([]byte, error) {
	if err := ValidateAsyncPointerParentLeaseV4(lease); err != nil {
		return nil, err
	}
	raw := make([]byte, AsyncPointerParentLeaseSizeV4)
	binary.LittleEndian.PutUint32(raw[AsyncPointerParentLeaseStateOffsetV4:], lease.State)
	binary.LittleEndian.PutUint32(raw[AsyncPointerParentLeaseFlagsOffsetV4:], lease.AccessFlags)
	words := []uint64{
		lease.LeaseHandle, lease.LeaseGeneration, lease.ParentFrameHandle,
		lease.ParentFrameGeneration, lease.ChildFrameHandle, lease.ChildFrameGeneration,
		lease.AllocationBase, lease.UsableBytes, lease.AllocationToken, lease.ClaimSequence,
		lease.ReservedZero,
	}
	for index, word := range words {
		binary.LittleEndian.PutUint64(raw[AsyncPointerParentLeaseHandleOffsetV4+index*8:], word)
	}
	copy(raw[AsyncPointerParentLeaseSourceDigestOffsetV4:], lease.SourceLeafDigest[:])
	copy(raw[AsyncPointerParentLeaseTaskDigestOffsetV4:], lease.TaskIdentityDigest[:])
	copy(raw[AsyncPointerParentLeaseContinuationOffsetV4:], lease.ContinuationLayoutDigest[:])
	return raw, nil
}

// DecodeAsyncPointerParentLeaseV4 refuses padded, truncated, or invalid bytes.
func DecodeAsyncPointerParentLeaseV4(raw []byte) (AsyncPointerParentLeaseV4, error) {
	if len(raw) != AsyncPointerParentLeaseSizeV4 {
		return AsyncPointerParentLeaseV4{}, asyncPointerLeaseErrorV4(
			fmt.Sprintf("parent lease is %d bytes, want 192", len(raw)),
		)
	}
	word := func(offset int) uint64 { return binary.LittleEndian.Uint64(raw[offset:]) }
	lease := AsyncPointerParentLeaseV4{
		State: binary.LittleEndian.Uint32(
			raw[AsyncPointerParentLeaseStateOffsetV4:]),
		AccessFlags: binary.LittleEndian.Uint32(
			raw[AsyncPointerParentLeaseFlagsOffsetV4:]),
		LeaseHandle:           word(AsyncPointerParentLeaseHandleOffsetV4),
		LeaseGeneration:       word(AsyncPointerParentLeaseGenerationOffsetV4),
		ParentFrameHandle:     word(AsyncPointerParentLeaseParentFrameOffsetV4),
		ParentFrameGeneration: word(AsyncPointerParentLeaseParentGenOffsetV4),
		ChildFrameHandle:      word(AsyncPointerParentLeaseChildFrameOffsetV4),
		ChildFrameGeneration:  word(AsyncPointerParentLeaseChildGenOffsetV4),
		AllocationBase:        word(AsyncPointerParentLeaseBaseOffsetV4),
		UsableBytes:           word(AsyncPointerParentLeaseUsableOffsetV4),
		AllocationToken:       word(AsyncPointerParentLeaseTokenOffsetV4),
		ClaimSequence:         word(AsyncPointerParentLeaseClaimOffsetV4),
		ReservedZero:          word(AsyncPointerParentLeaseReservedOffsetV4),
	}
	copy(lease.SourceLeafDigest[:], raw[AsyncPointerParentLeaseSourceDigestOffsetV4:])
	copy(lease.TaskIdentityDigest[:], raw[AsyncPointerParentLeaseTaskDigestOffsetV4:])
	copy(lease.ContinuationLayoutDigest[:], raw[AsyncPointerParentLeaseContinuationOffsetV4:])
	if err := ValidateAsyncPointerParentLeaseV4(lease); err != nil {
		return AsyncPointerParentLeaseV4{}, err
	}
	return lease, nil
}

// ValidateAsyncPointerLeasePairV4 binds an installed leaf to its parent lease.
// Only ACTIVE and TRANSFERRED leases carry a live leaf.
func ValidateAsyncPointerLeasePairV4(
	leaf AsyncPointerFrameLeafV4,
	lease AsyncPointerParentLeaseV4,
) error {
	if err := ValidateAsyncPointerFrameLeafV4(leaf); err != nil {
		return err
	}
	if err := ValidateAsyncPointerParentLeaseV4(lease); err != nil {
		return err
	}
	switch {
	case lease.State != AsyncPointerLeaseStateActiveV4 &&
		lease.State != AsyncPointerLeaseStateTransferredV4:
		return asyncPointerLeaseErrorV4("parent lease state carries no live leaf")
	case leaf.LeaseHandle != lease.LeaseHandle:
		return asyncPointerLeaseErrorV4("leaf and lease handles differ")
	case leaf.LeaseGeneration != lease.LeaseGeneration:
		return asyncPointerLeaseErrorV4("leaf and lease generations are mixed")
	case leaf.AllocationBase != lease.AllocationBase ||
		leaf.UsableBytes != lease.UsableBytes ||
		leaf.AllocationToken != lease.AllocationToken:
		return asyncPointerLeaseErrorV4("leaf and lease allocation identities differ")
	case leaf.SourceLeafDigest != lease.SourceLeafDigest:
		return asyncPointerLeaseErrorV4("leaf and lease source digests differ")
	}
	return nil
}

// AsyncPointerLeaseCommitV4 is the leaf and ACTIVE lease published by commit.
type AsyncPointerLeaseCommitV4 struct {
	Leaf  AsyncPointerFrameLeafV4
	Lease AsyncPointerParentLeaseV4
}

// ValidateAsyncPointerLeaseResumeV4 runs before resumed user code. A stale or
// mutated token, generation, Task, frame, bounds tuple, digest, or claim
// sequence refuses.
func ValidateAsyncPointerLeaseResumeV4(
	committed AsyncPointerLeaseCommitV4,
	leafRaw []byte,
	leaseRaw []byte,
) error {
	if committed.Lease.State != AsyncPointerLeaseStateActiveV4 {
		return asyncPointerLeaseErrorV4("committed parent lease is not ACTIVE")
	}
	if err := ValidateAsyncPointerLeasePairV4(committed.Leaf, committed.Lease); err != nil {
		return err
	}
	leaf, err := DecodeAsyncPointerFrameLeafV4(leafRaw)
	if err != nil {
		return err
	}
	lease, err := DecodeAsyncPointerParentLeaseV4(leaseRaw)
	if err != nil {
		return err
	}
	if lease.State != AsyncPointerLeaseStateActiveV4 {
		return asyncPointerLeaseErrorV4("resumed parent lease is not ACTIVE")
	}
	if err := ValidateAsyncPointerLeasePairV4(leaf, lease); err != nil {
		return err
	}
	if leaf != committed.Leaf {
		return asyncPointerLeaseErrorV4("resumed frame leaf differs from the committed leaf")
	}
	if lease != committed.Lease {
		return asyncPointerLeaseErrorV4("resumed parent lease differs from the committed lease")
	}
	return nil
}

// ValidateAsyncPointerLeafAgainstCommitV4 refuses a carrier leaf that is not
// the exact committed leaf of the ACTIVE lease.
func ValidateAsyncPointerLeafAgainstCommitV4(
	committed AsyncPointerLeaseCommitV4,
	leaf AsyncPointerFrameLeafV4,
) error {
	if err := ValidateAsyncPointerLeasePairV4(leaf, committed.Lease); err != nil {
		return err
	}
	if leaf != committed.Leaf {
		return asyncPointerLeaseErrorV4("carrier leaf differs from the committed leaf")
	}
	return nil
}

// ValidateAsyncPointerLeaseAccessV4 applies the exact access rule
// 0 <= offset <= access_start and access_start + width <= limit <= usable_bytes.
func ValidateAsyncPointerLeaseAccessV4(
	leaf AsyncPointerFrameLeafV4,
	accessStart uint64,
	width uint64,
) error {
	if err := ValidateAsyncPointerFrameLeafV4(leaf); err != nil {
		return err
	}
	switch {
	case width == 0:
		return asyncPointerLeaseErrorV4("access width is zero")
	case accessStart < leaf.OffsetBytes:
		return asyncPointerLeaseErrorV4("access starts below the leaf offset")
	case accessStart > math.MaxUint64-width:
		return asyncPointerLeaseErrorV4("access start plus width overflows")
	case accessStart+width > leaf.LimitOffsetExclusive:
		return asyncPointerLeaseErrorV4("access ends past the exclusive limit")
	}
	return nil
}

// ValidateAsyncPointerLeaseTransitionV4 accepts only the contract state edges.
func ValidateAsyncPointerLeaseTransitionV4(from uint32, to uint32) error {
	allowed := map[[2]uint32]bool{
		{AsyncPointerLeaseStateEmptyV4, AsyncPointerLeaseStatePreparedV4}:      true,
		{AsyncPointerLeaseStatePreparedV4, AsyncPointerLeaseStateActiveV4}:     true,
		{AsyncPointerLeaseStateActiveV4, AsyncPointerLeaseStateClosingV4}:      true,
		{AsyncPointerLeaseStateActiveV4, AsyncPointerLeaseStateTransferredV4}:  true,
		{AsyncPointerLeaseStateTransferredV4, AsyncPointerLeaseStateClosingV4}: true,
		{AsyncPointerLeaseStateClosingV4, AsyncPointerLeaseStateClosedV4}:      true,
	}
	if !allowed[[2]uint32{from, to}] {
		return asyncPointerLeaseErrorV4(fmt.Sprintf("state edge %d->%d is forbidden", from, to))
	}
	return nil
}

// AsyncPointerCarrierLayoutV4 is one typed pointer carrier layout.
type AsyncPointerCarrierLayoutV4 struct {
	Kind           string `json:"kind"`
	SourceSlots    int    `json:"source_slots"`
	OwnedSidecars  int    `json:"owned_sidecars"`
	ViewSidecars   int    `json:"view_sidecars"`
	AffineSidecars int    `json:"affine_sidecars"`
	PointerLeaves  int    `json:"pointer_leaves"`
	PointerSlot    int    `json:"pointer_slot"`
	TagSlot        int    `json:"tag_slot"`
	ActiveTag      uint64 `json:"active_tag"`
	SidecarOffset  int    `json:"sidecar_offset"`
	Size           int    `json:"size"`
	Align          int    `json:"align"`
	Digest         string `json:"digest"`
}

// AsyncPointerCarrierBytesV4 computes 8*S + 8*O + 24*V + 24*A + 96*P.
func AsyncPointerCarrierBytesV4(slots, owned, views, affine, pointers int) (int, error) {
	if slots <= 0 || owned < 0 || views < 0 || affine < 0 || pointers <= 0 {
		return 0, asyncPointerLeaseErrorV4("pointer carrier counts are out of range")
	}
	const limit = 1 << 20
	if slots > limit || owned > limit || views > limit || affine > limit || pointers > limit {
		return 0, asyncPointerLeaseErrorV4("pointer carrier counts overflow")
	}
	return AsyncPointerCarrierSlotBytesV4*slots + AsyncPointerCarrierOwnedBytesV4*owned +
		AsyncPointerCarrierViewBytesV4*views + AsyncPointerCarrierAffineBytesV4*affine +
		AsyncPointerCarrierPointerBytesV4*pointers, nil
}

// AsyncPointerCarrierLayoutForV4 returns the exact layout for sets 19-22.
// Direct and generic ptr carry one slot; ptr? has payload@0 and tag@8; a
// one-case PtrRoute has ordinal@0 and payload@8.
func AsyncPointerCarrierLayoutForV4(kind string) (AsyncPointerCarrierLayoutV4, error) {
	layout := AsyncPointerCarrierLayoutV4{Kind: kind, PointerLeaves: 1, TagSlot: -1}
	switch kind {
	case AsyncPointerCarrierDirectV4, AsyncPointerCarrierGenericV4:
		layout.SourceSlots = 1
	case AsyncPointerCarrierOptionalV4:
		layout.SourceSlots, layout.PointerSlot, layout.TagSlot, layout.ActiveTag = 2, 0, 1, 1
	case AsyncPointerCarrierRouteV4:
		layout.SourceSlots, layout.PointerSlot, layout.TagSlot, layout.ActiveTag = 2, 1, 0, 0
	default:
		return AsyncPointerCarrierLayoutV4{}, asyncPointerLeaseErrorV4(
			fmt.Sprintf("pointer carrier kind %q is unsupported", kind),
		)
	}
	size, err := AsyncPointerCarrierBytesV4(layout.SourceSlots, 0, 0, 0, 1)
	if err != nil {
		return AsyncPointerCarrierLayoutV4{}, err
	}
	layout.Size = size
	layout.Align = AsyncPointerLeaseAlignV4
	layout.SidecarOffset = AsyncPointerCarrierSlotBytesV4 * layout.SourceSlots
	layout.Digest = asyncPointerCarrierDigestV4(layout)
	return layout, nil
}

// ValidateAsyncPointerCarrierLayoutV4 refuses every layout that differs from
// the exact derived layout of its kind.
func ValidateAsyncPointerCarrierLayoutV4(layout AsyncPointerCarrierLayoutV4) error {
	want, err := AsyncPointerCarrierLayoutForV4(layout.Kind)
	if err != nil {
		return err
	}
	if layout != want {
		return asyncPointerLeaseErrorV4("pointer carrier layout differs from the exact layout")
	}
	return nil
}

// EncodeAsyncPointerCarrierV4 encodes source slots and the pointer sidecar.
// A nil leaf encodes the inactive path, whose sidecar is all zero.
func EncodeAsyncPointerCarrierV4(
	layout AsyncPointerCarrierLayoutV4,
	slots []uint64,
	leaf *AsyncPointerFrameLeafV4,
) ([]byte, error) {
	if err := ValidateAsyncPointerCarrierLayoutV4(layout); err != nil {
		return nil, err
	}
	if len(slots) != layout.SourceSlots {
		return nil, asyncPointerLeaseErrorV4("pointer carrier slot count differs")
	}
	if err := asyncPointerCarrierCheckV4(layout, slots, leaf); err != nil {
		return nil, err
	}
	raw := make([]byte, layout.Size)
	for index, slot := range slots {
		binary.LittleEndian.PutUint64(raw[index*8:], slot)
	}
	if leaf != nil {
		encoded, err := EncodeAsyncPointerFrameLeafV4(*leaf)
		if err != nil {
			return nil, err
		}
		copy(raw[layout.SidecarOffset:], encoded)
	}
	return raw, nil
}

// DecodeAsyncPointerCarrierV4 decodes and checks one carrier. It returns a
// nil leaf for an inactive path.
func DecodeAsyncPointerCarrierV4(
	layout AsyncPointerCarrierLayoutV4,
	raw []byte,
) ([]uint64, *AsyncPointerFrameLeafV4, error) {
	if err := ValidateAsyncPointerCarrierLayoutV4(layout); err != nil {
		return nil, nil, err
	}
	if len(raw) != layout.Size {
		return nil, nil, asyncPointerLeaseErrorV4("pointer carrier byte length differs")
	}
	slots := make([]uint64, layout.SourceSlots)
	for index := range slots {
		slots[index] = binary.LittleEndian.Uint64(raw[index*8:])
	}
	sidecar := raw[layout.SidecarOffset : layout.SidecarOffset+AsyncPointerFrameLeafSizeV4]
	var leaf *AsyncPointerFrameLeafV4
	if !asyncPointerAllZeroV4(sidecar) {
		decoded, err := DecodeAsyncPointerFrameLeafV4(sidecar)
		if err != nil {
			return nil, nil, err
		}
		leaf = &decoded
	}
	if err := asyncPointerCarrierCheckV4(layout, slots, leaf); err != nil {
		return nil, nil, err
	}
	return slots, leaf, nil
}

func asyncPointerCarrierCheckV4(
	layout AsyncPointerCarrierLayoutV4,
	slots []uint64,
	leaf *AsyncPointerFrameLeafV4,
) error {
	active := true
	if layout.TagSlot >= 0 {
		tag := slots[layout.TagSlot]
		inactiveTag := uint64(0)
		if layout.ActiveTag == 0 {
			inactiveTag = 1
		}
		if tag != layout.ActiveTag && tag != inactiveTag {
			return asyncPointerLeaseErrorV4("pointer carrier tag is unknown")
		}
		active = tag == layout.ActiveTag
	}
	if !active {
		if leaf != nil {
			return asyncPointerLeaseErrorV4("inactive pointer carrier has a nonzero sidecar")
		}
		if slots[layout.PointerSlot] != 0 {
			return asyncPointerLeaseErrorV4("inactive pointer carrier has a pointer payload")
		}
		return nil
	}
	if leaf == nil {
		return asyncPointerLeaseErrorV4("active pointer carrier has no live leaf")
	}
	if leaf.PointerValue != slots[layout.PointerSlot] {
		return asyncPointerLeaseErrorV4("sidecar pointer_value differs from the source slot")
	}
	return nil
}

func asyncPointerCarrierDigestV4(layout AsyncPointerCarrierLayoutV4) string {
	layout.Digest = ""
	text := fmt.Sprintf(
		"%s|kind=%s|S=%d|O=%d|V=%d|A=%d|P=%d|ptr=%d|tag=%d|active=%d|sidecar=%d|size=%d|align=%d",
		AsyncPointerLeaseSchemaV4, layout.Kind, layout.SourceSlots, layout.OwnedSidecars,
		layout.ViewSidecars, layout.AffineSidecars, layout.PointerLeaves, layout.PointerSlot,
		layout.TagSlot, layout.ActiveTag, layout.SidecarOffset, layout.Size, layout.Align,
	)
	return asyncPointerLeaseDigestV4([]byte(text))
}

// AsyncPointerLeaseDigestTextV4 returns the canonical sha256 text digest used
// by the P9 certificate and plan.
func AsyncPointerLeaseDigestTextV4(parts ...string) string {
	return asyncPointerLeaseDigestV4([]byte(strings.Join(parts, "\n")))
}

func asyncPointerLeaseDigestV4(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func asyncPointerAllZeroV4(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func asyncPointerLeaseErrorV4(reason string) error {
	return fmt.Errorf("async pointer lease v4: %s", reason)
}

package actorsrt

import (
	"errors"
	"math"
	"math/bits"
	"sync/atomic"
	"unsafe"
)

type ActorTerminalResultStateV1 uint8

const (
	ActorTerminalResultEmptyV1 ActorTerminalResultStateV1 = iota
	ActorTerminalResultBuildingV1
	ActorTerminalResultReadyV1
)

type ActorTerminalWaitStateV1 uint8

const (
	ActorTerminalWaitIdleV1 ActorTerminalWaitStateV1 = iota
	ActorTerminalWaitArmingV1
	ActorTerminalWaitParkedV1
	ActorTerminalWaitNotifiedV1
	ActorTerminalWaitTimedOutV1
	ActorTerminalWaitCanceledV1
	ActorTerminalWaitSnapshottingV1
	ActorTerminalWaitClearingV1
)

type ActorSidecarTeardownStateV1 uint8

const (
	ActorSidecarTeardownEmptyV1 ActorSidecarTeardownStateV1 = iota
	ActorSidecarTeardownPreparedV1
	ActorSidecarTeardownSyscallInflightV1
	ActorSidecarTeardownUnmappedV1
	ActorSidecarTeardownReceiptFinalizedV1
	ActorSidecarTeardownChargeReleasedV1
)

const (
	ActorTerminalPromotionBinaryPayloadMaxV1 = 275_580_992
	ActorTerminalPromotionManifestMaxV1      = 1_048_576
	actorTerminalTaskJoinBytesV1             = 128
	actorTerminalTaskJoinAlignV1             = 64
	actorTerminalCleanupAttemptsV1           = 3
	actorTerminalSidecarGenerationV1         = 1
)

var (
	errActorTerminalCompletionV1 = errors.New("Actor terminal completion word is invalid")
	errActorTerminalIdentityV1   = errors.New("Actor terminal cleanup identity is invalid")
	errActorTerminalLeaseV1      = errors.New("Actor terminal cleanup lease is invalid")
	errActorTerminalRaceV1       = errors.New("Actor terminal cleanup observed an incompatible race")
	errActorTerminalAttemptsV1   = errors.New("Actor terminal cleanup exceeded three attempts")
	errActorTerminalSidecarV1    = errors.New("Actor sidecar teardown state is invalid")
	errActorTerminalResourceV1   = errors.New("Actor terminal resource arithmetic is invalid")
	errActorTerminalEvidenceV1   = errors.New("Actor terminal evidence boundary is invalid")
)

// ActorTerminalTaskJoinV1 is an independent model of the exact TaskJoin
// component. JoinGeneration at offset zero is never cleared or reused.
type ActorTerminalTaskJoinV1 struct {
	JoinGeneration       atomic.Uint64
	TaskSlotPtr          uint64
	TaskGeneration       uint64
	CompletionEpoch      uint64
	DeadlineNS           uint64
	OwnerActorSlotPtr    uint64
	OwnerActorGeneration uint64
	OwnerWorkerHandle    uint64
	ResultPtr            uint64
	ResultBytes          uint64
	ReservedZero         [48]byte
}

type ActorTerminalTaskJoinIdentityV1 struct {
	JoinGeneration       uint64
	TaskSlotPtr          uint64
	TaskGeneration       uint64
	CompletionEpoch      uint64
	DeadlineNS           uint64
	OwnerActorSlotPtr    uint64
	OwnerActorGeneration uint64
	OwnerWorkerHandle    uint64
	ResultPtr            uint64
	ResultBytes          uint64
	TargetValue          uint64
}

type ActorTerminalTaskJoinLeaseV1 struct {
	join        *ActorTerminalTaskJoinV1
	completion  *atomic.Uint64
	target      *uint64
	identity    ActorTerminalTaskJoinIdentityV1
	currentWord uint64
	claimed     bool
	finished    bool
}

type actorTerminalCASBoundaryHookV1 func(attempt uint32, completion *atomic.Uint64)

var (
	_ [actorTerminalTaskJoinBytesV1 - int(unsafe.Sizeof(ActorTerminalTaskJoinV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalTaskJoinV1{})) - actorTerminalTaskJoinBytesV1]byte
	_ [8 - int(unsafe.Offsetof(ActorTerminalTaskJoinV1{}.TaskSlotPtr))]byte
	_ [int(unsafe.Offsetof(ActorTerminalTaskJoinV1{}.TaskSlotPtr)) - 8]byte
)

func EncodeActorTerminalCompletionWordV1(
	result ActorTerminalResultStateV1,
	wait ActorTerminalWaitStateV1,
	epoch uint64,
) (uint64, error) {
	if result > ActorTerminalResultReadyV1 || wait > ActorTerminalWaitClearingV1 ||
		epoch == 0 || epoch > math.MaxUint64>>8 {
		return 0, errActorTerminalCompletionV1
	}
	return epoch<<8 | uint64(wait)<<3 | uint64(result), nil
}

func DecodeActorTerminalCompletionWordV1(
	word uint64,
) (ActorTerminalResultStateV1, ActorTerminalWaitStateV1, uint64, bool) {
	if word&0xc0 != 0 {
		return 0, 0, 0, false
	}
	result := ActorTerminalResultStateV1(word & 0x7)
	wait := ActorTerminalWaitStateV1((word >> 3) & 0x7)
	epoch := word >> 8
	if result > ActorTerminalResultReadyV1 || wait > ActorTerminalWaitClearingV1 || epoch == 0 {
		return 0, 0, 0, false
	}
	return result, wait, epoch, true
}

func ActorTerminalTaskJoinPayloadZeroV1(join *ActorTerminalTaskJoinV1) bool {
	if join == nil || join.TaskSlotPtr != 0 || join.TaskGeneration != 0 ||
		join.CompletionEpoch != 0 || join.DeadlineNS != 0 ||
		join.OwnerActorSlotPtr != 0 || join.OwnerActorGeneration != 0 ||
		join.OwnerWorkerHandle != 0 || join.ResultPtr != 0 || join.ResultBytes != 0 {
		return false
	}
	for _, value := range join.ReservedZero {
		if value != 0 {
			return false
		}
	}
	return true
}

func ClaimActorTerminalTaskJoinV1(
	join *ActorTerminalTaskJoinV1,
	completion *atomic.Uint64,
	target *uint64,
	identity ActorTerminalTaskJoinIdentityV1,
) (ActorTerminalTaskJoinLeaseV1, error) {
	if !actorTerminalTaskJoinIdentityMatchesV1(join, target, identity) || completion == nil {
		return ActorTerminalTaskJoinLeaseV1{}, errActorTerminalIdentityV1
	}
	expected := completion.Load()
	result, wait, epoch, ok := DecodeActorTerminalCompletionWordV1(expected)
	if !ok || epoch != identity.CompletionEpoch || !actorTerminalCleanupSourceWaitV1(wait) {
		return ActorTerminalTaskJoinLeaseV1{}, errActorTerminalIdentityV1
	}
	clearing, err := EncodeActorTerminalCompletionWordV1(
		result,
		ActorTerminalWaitClearingV1,
		epoch,
	)
	if err != nil || !completion.CompareAndSwap(expected, clearing) {
		return ActorTerminalTaskJoinLeaseV1{}, errActorTerminalLeaseV1
	}
	return ActorTerminalTaskJoinLeaseV1{
		join:        join,
		completion:  completion,
		target:      target,
		identity:    identity,
		currentWord: clearing,
		claimed:     true,
	}, nil
}

func FinishActorTerminalTaskJoinV1(
	join *ActorTerminalTaskJoinV1,
	completion *atomic.Uint64,
	target *uint64,
	lease *ActorTerminalTaskJoinLeaseV1,
) error {
	return finishActorTerminalTaskJoinWithHookV1(
		join,
		completion,
		target,
		lease,
		nil,
	)
}

func finishActorTerminalTaskJoinWithHookV1(
	join *ActorTerminalTaskJoinV1,
	completion *atomic.Uint64,
	target *uint64,
	lease *ActorTerminalTaskJoinLeaseV1,
	hook actorTerminalCASBoundaryHookV1,
) error {
	if lease == nil || !lease.claimed || lease.finished || completion == nil ||
		join != lease.join || completion != lease.completion || target != lease.target ||
		!actorTerminalTaskJoinIdentityMatchesV1(join, target, lease.identity) ||
		completion.Load() != lease.currentWord {
		return errActorTerminalLeaseV1
	}
	currentResult, wait, epoch, ok := DecodeActorTerminalCompletionWordV1(lease.currentWord)
	if !ok || wait != ActorTerminalWaitClearingV1 || epoch != lease.identity.CompletionEpoch {
		return errActorTerminalLeaseV1
	}

	*target = 0
	actorTerminalClearTaskJoinPayloadV1(join)
	current := lease.currentWord
	for attempt := uint32(1); attempt <= actorTerminalCleanupAttemptsV1; attempt++ {
		if hook != nil {
			hook(attempt, completion)
		}
		idle, err := EncodeActorTerminalCompletionWordV1(
			currentResult,
			ActorTerminalWaitIdleV1,
			epoch,
		)
		if err != nil {
			return err
		}
		if completion.CompareAndSwap(current, idle) {
			lease.finished = true
			return nil
		}
		observed := completion.Load()
		nextResult, nextWait, nextEpoch, valid := DecodeActorTerminalCompletionWordV1(observed)
		if !valid || nextWait != ActorTerminalWaitClearingV1 || nextEpoch != epoch ||
			!actorTerminalCompatibleResultAdvanceV1(currentResult, nextResult) {
			return errActorTerminalRaceV1
		}
		current = observed
		currentResult = nextResult
	}
	return errActorTerminalAttemptsV1
}

func actorTerminalTaskJoinIdentityMatchesV1(
	join *ActorTerminalTaskJoinV1,
	target *uint64,
	identity ActorTerminalTaskJoinIdentityV1,
) bool {
	if join == nil || target == nil || identity.JoinGeneration == 0 ||
		identity.TaskSlotPtr == 0 ||
		identity.TaskGeneration == 0 || identity.CompletionEpoch == 0 ||
		identity.OwnerActorSlotPtr == 0 || identity.OwnerActorGeneration == 0 ||
		identity.OwnerWorkerHandle == 0 || identity.TargetValue == 0 ||
		(identity.ResultBytes != 0 && identity.ResultPtr == 0) {
		return false
	}
	if join.JoinGeneration.Load() != identity.JoinGeneration ||
		join.TaskSlotPtr != identity.TaskSlotPtr ||
		join.TaskGeneration != identity.TaskGeneration ||
		join.CompletionEpoch != identity.CompletionEpoch ||
		join.DeadlineNS != identity.DeadlineNS ||
		join.OwnerActorSlotPtr != identity.OwnerActorSlotPtr ||
		join.OwnerActorGeneration != identity.OwnerActorGeneration ||
		join.OwnerWorkerHandle != identity.OwnerWorkerHandle ||
		join.ResultPtr != identity.ResultPtr || join.ResultBytes != identity.ResultBytes ||
		*target != identity.TargetValue {
		return false
	}
	for _, value := range join.ReservedZero {
		if value != 0 {
			return false
		}
	}
	return true
}

func actorTerminalCleanupSourceWaitV1(wait ActorTerminalWaitStateV1) bool {
	return wait == ActorTerminalWaitArmingV1 || wait == ActorTerminalWaitNotifiedV1 ||
		wait == ActorTerminalWaitTimedOutV1 || wait == ActorTerminalWaitCanceledV1
}

func actorTerminalCompatibleResultAdvanceV1(
	from ActorTerminalResultStateV1,
	to ActorTerminalResultStateV1,
) bool {
	return from == ActorTerminalResultEmptyV1 && to == ActorTerminalResultBuildingV1 ||
		from == ActorTerminalResultBuildingV1 && to == ActorTerminalResultReadyV1
}

func actorTerminalClearTaskJoinPayloadV1(join *ActorTerminalTaskJoinV1) {
	join.TaskSlotPtr = 0
	join.TaskGeneration = 0
	join.CompletionEpoch = 0
	join.DeadlineNS = 0
	join.OwnerActorSlotPtr = 0
	join.OwnerActorGeneration = 0
	join.OwnerWorkerHandle = 0
	join.ResultPtr = 0
	join.ResultBytes = 0
	join.ReservedZero = [48]byte{}
}

func PrepareActorSidecarTeardownV1(
	control *ActorSidecarTeardownControlV1,
	physicalID uint64,
	base uint64,
	mappingGeneration uint64,
	layoutDigest [32]byte,
) error {
	if control == nil || physicalID != 1 || base == 0 || base&0xfff != 0 ||
		mappingGeneration == 0 || actorTerminalDigestZeroV1(layoutDigest) ||
		control.Control.Load() != 0 || control.SidecarBase != 0 || control.SidecarExtent != 0 ||
		control.MappingGeneration != 0 || !actorTerminalDigestZeroV1(control.LayoutDigest) {
		return errActorTerminalSidecarV1
	}
	control.SidecarBase = base
	control.SidecarExtent = ActorTerminalSidecarExtentV1
	control.MappingGeneration = mappingGeneration
	control.LayoutDigest = layoutDigest
	if !control.Control.CompareAndSwap(
		0,
		actorTerminalSidecarControlWordV1(
			ActorSidecarTeardownPreparedV1,
			actorTerminalSidecarGenerationV1,
		),
	) {
		return errActorTerminalSidecarV1
	}
	return nil
}

func UnmapActorSidecarV1(
	control *ActorSidecarTeardownControlV1,
	physicalID uint64,
	rawUnmap func(base, extent uint64) error,
) error {
	if !actorTerminalSidecarTupleValidV1(control, physicalID) || rawUnmap == nil {
		return errActorTerminalSidecarV1
	}
	prepared := actorTerminalSidecarControlWordV1(
		ActorSidecarTeardownPreparedV1,
		actorTerminalSidecarGenerationV1,
	)
	inflight := actorTerminalSidecarControlWordV1(
		ActorSidecarTeardownSyscallInflightV1,
		actorTerminalSidecarGenerationV1,
	)
	if !control.Control.CompareAndSwap(prepared, inflight) {
		return errActorTerminalSidecarV1
	}
	if err := rawUnmap(control.SidecarBase, control.SidecarExtent); err != nil {
		return err
	}
	unmapped := actorTerminalSidecarControlWordV1(
		ActorSidecarTeardownUnmappedV1,
		actorTerminalSidecarGenerationV1,
	)
	if !control.Control.CompareAndSwap(inflight, unmapped) {
		return errActorTerminalSidecarV1
	}
	return nil
}

func FinalizeActorSidecarReceiptV1(
	control *ActorSidecarTeardownControlV1,
	physicalID uint64,
	receiptValid bool,
) error {
	if !receiptValid || !actorTerminalSidecarTupleValidV1(control, physicalID) {
		return errActorTerminalSidecarV1
	}
	unmapped := actorTerminalSidecarControlWordV1(
		ActorSidecarTeardownUnmappedV1,
		actorTerminalSidecarGenerationV1,
	)
	finalized := actorTerminalSidecarControlWordV1(
		ActorSidecarTeardownReceiptFinalizedV1,
		actorTerminalSidecarGenerationV1,
	)
	if !control.Control.CompareAndSwap(unmapped, finalized) {
		return errActorTerminalSidecarV1
	}
	return nil
}

func ReleaseActorSidecarChargeV1(
	control *ActorSidecarTeardownControlV1,
	physicalID uint64,
) error {
	if !actorTerminalSidecarTupleValidV1(control, physicalID) {
		return errActorTerminalSidecarV1
	}
	finalized := actorTerminalSidecarControlWordV1(
		ActorSidecarTeardownReceiptFinalizedV1,
		actorTerminalSidecarGenerationV1,
	)
	released := actorTerminalSidecarControlWordV1(
		ActorSidecarTeardownChargeReleasedV1,
		actorTerminalSidecarGenerationV1,
	)
	if !control.Control.CompareAndSwap(finalized, released) {
		return errActorTerminalSidecarV1
	}
	return nil
}

func ActorTerminalSidecarReadableV1(control *ActorSidecarTeardownControlV1) bool {
	if control == nil {
		return false
	}
	state, generation, ok := actorTerminalDecodeSidecarControlV1(control.Control.Load())
	return ok && generation == actorTerminalSidecarGenerationV1 &&
		state == ActorSidecarTeardownPreparedV1
}

func ActorTerminalSidecarGroupPublishableV1(control *ActorSidecarTeardownControlV1) bool {
	if control == nil {
		return false
	}
	state, generation, ok := actorTerminalDecodeSidecarControlV1(control.Control.Load())
	return ok && generation == actorTerminalSidecarGenerationV1 &&
		state == ActorSidecarTeardownChargeReleasedV1
}

func actorTerminalSidecarTupleValidV1(
	control *ActorSidecarTeardownControlV1,
	physicalID uint64,
) bool {
	return control != nil && physicalID == 1 && control.SidecarBase != 0 &&
		control.SidecarBase&0xfff == 0 && control.SidecarExtent == ActorTerminalSidecarExtentV1 &&
		control.MappingGeneration != 0 && !actorTerminalDigestZeroV1(control.LayoutDigest)
}

func actorTerminalSidecarControlWordV1(
	state ActorSidecarTeardownStateV1,
	generation uint64,
) uint64 {
	return generation<<8 | uint64(state)
}

func actorTerminalDecodeSidecarControlV1(
	word uint64,
) (ActorSidecarTeardownStateV1, uint64, bool) {
	state := ActorSidecarTeardownStateV1(word & 0xff)
	generation := word >> 8
	if state > ActorSidecarTeardownChargeReleasedV1 ||
		(state == ActorSidecarTeardownEmptyV1 && generation != 0) ||
		(state != ActorSidecarTeardownEmptyV1 && generation != actorTerminalSidecarGenerationV1) {
		return 0, 0, false
	}
	return state, generation, true
}

func actorTerminalDigestZeroV1(digest [32]byte) bool {
	for _, value := range digest {
		if value != 0 {
			return false
		}
	}
	return true
}

type ActorTerminalResourceProfileV1 struct {
	RawFrozenBytes        uint64
	SupplementalBytes     uint64
	CensusBytes           uint64
	InventoryEntries      uint64
	UnmapReceipts         uint64
	GroupReceipts         uint64
	RuntimeReceipts       uint64
	ProofBytes            uint64
	RawReceiptBytes       uint64
	FixedRecordBytes      uint64
	BinaryPayloadMax      uint64
	ManifestMax           uint64
	CommittedParentBytes  uint64
	ReservedParentBytes   uint64
	ActorRuntimeRootBytes uint64
	StateTaskChargeBytes  uint64
	RetainedMappingCount  uint64
}

func CanonicalActorTerminalResourceProfileV1() ActorTerminalResourceProfileV1 {
	return ActorTerminalResourceProfileV1{
		RawFrozenBytes:        136_634_368,
		SupplementalBytes:     1_388_800,
		CensusBytes:           137_550_592,
		InventoryEntries:      37,
		UnmapReceipts:         6,
		GroupReceipts:         6,
		RuntimeReceipts:       5,
		ProofBytes:            192,
		RawReceiptBytes:       128,
		FixedRecordBytes:      7_232,
		BinaryPayloadMax:      ActorTerminalPromotionBinaryPayloadMaxV1,
		ManifestMax:           ActorTerminalPromotionManifestMaxV1,
		CommittedParentBytes:  3_670_016,
		ReservedParentBytes:   3_670_016,
		ActorRuntimeRootBytes: 2_621_440,
		StateTaskChargeBytes:  1_048_576,
		RetainedMappingCount:  1,
	}
}

func ValidateActorTerminalResourceProfileV1(profile ActorTerminalResourceProfileV1) error {
	if profile.RawFrozenBytes != 136_634_368 || profile.SupplementalBytes != 1_388_800 ||
		profile.CensusBytes != 137_550_592 || profile.InventoryEntries != 37 ||
		profile.UnmapReceipts != 6 || profile.GroupReceipts != 6 ||
		profile.RuntimeReceipts != 5 || profile.ProofBytes != 192 ||
		profile.RawReceiptBytes != 128 {
		return errActorTerminalResourceV1
	}
	fixed, ok := actorTerminalFixedRecordBytesV1(profile)
	if !ok || fixed != profile.FixedRecordBytes {
		return errActorTerminalResourceV1
	}
	total, ok := actorTerminalCheckedSum4V1(
		profile.RawFrozenBytes,
		profile.SupplementalBytes,
		profile.CensusBytes,
		profile.FixedRecordBytes,
	)
	if !ok || total != profile.BinaryPayloadMax ||
		profile.BinaryPayloadMax != ActorTerminalPromotionBinaryPayloadMaxV1 ||
		profile.ManifestMax != ActorTerminalPromotionManifestMaxV1 {
		return errActorTerminalResourceV1
	}
	governorTotal, carry := bits.Add64(
		profile.ActorRuntimeRootBytes,
		profile.StateTaskChargeBytes,
		0,
	)
	if carry != 0 || governorTotal != profile.CommittedParentBytes ||
		profile.ReservedParentBytes != profile.CommittedParentBytes ||
		profile.CommittedParentBytes != 3_670_016 ||
		profile.ActorRuntimeRootBytes != 2_621_440 ||
		profile.StateTaskChargeBytes != 1_048_576 || profile.RetainedMappingCount != 1 {
		return errActorTerminalResourceV1
	}
	return nil
}

func ValidateActorTerminalPayloadBytesV1(payloadBytes uint64) error {
	if payloadBytes > ActorTerminalPromotionBinaryPayloadMaxV1 {
		return errActorTerminalResourceV1
	}
	return nil
}

func ValidateActorTerminalDevelopmentEvidenceV1(
	actualHandleMask uint32,
	syntheticBoundaryMask uint32,
	promotionVerdict bool,
) error {
	if actualHandleMask != 0x15 || syntheticBoundaryMask != 0x1f || promotionVerdict {
		return errActorTerminalEvidenceV1
	}
	return nil
}

func actorTerminalFixedRecordBytesV1(
	profile ActorTerminalResourceProfileV1,
) (uint64, bool) {
	counts := [4]uint64{
		profile.InventoryEntries,
		profile.UnmapReceipts,
		profile.GroupReceipts,
		profile.RuntimeReceipts,
	}
	total := uint64(0)
	for _, count := range counts {
		high, low := bits.Mul64(count, 128)
		if high != 0 {
			return 0, false
		}
		var carry uint64
		total, carry = bits.Add64(total, low, 0)
		if carry != 0 {
			return 0, false
		}
	}
	var carry uint64
	total, carry = bits.Add64(total, profile.ProofBytes, 0)
	if carry != 0 {
		return 0, false
	}
	total, carry = bits.Add64(total, profile.RawReceiptBytes, 0)
	return total, carry == 0
}

func actorTerminalCheckedSum4V1(first, second, third, fourth uint64) (uint64, bool) {
	total := uint64(0)
	for _, value := range [4]uint64{first, second, third, fourth} {
		var carry uint64
		total, carry = bits.Add64(total, value, 0)
		if carry != 0 {
			return 0, false
		}
	}
	return total, true
}

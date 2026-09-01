package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"sync"
	"unsafe"
)

const (
	TaskScopeMaxOwnerOrdinalV1     = TaskScopeOwnerCountV1 - 1
	TaskScopeMaxDepthV1            = 32
	TaskScopeMaxDirectRecordsV1    = 4095
	TaskScopeMaxAdmissionCountV1   = 4127
	TaskScopeEventQuantumV1        = 64
	taskScopeGenerationMaxV1       = uint64(1<<56) - 1
	taskScopeOwnerEpochMaxV1       = uint64(1<<48) - 1
	taskScopeRegistryEpochMaxV1    = uint64(1<<48) - 1
	taskScopeAdmissionClosedV1     = uint64(1) << 63
	taskScopeTreeCreditClosedV1    = uint32(1) << 31
	taskScopeMappingOwnerOffsetV1  = 4096
	taskScopeMappingScopeOffsetV1  = 1052928
	taskScopeMappingMemberOffsetV1 = 43006208
	taskScopeMappingIndexOffsetV1  = 43792640
	structuredScopeZeroTailBytesV1 = 1216
)

var (
	ErrStructuredScopeInvalidV1           = errors.New("structured scope identity is invalid")
	ErrStructuredScopeStaleV1             = errors.New("structured scope identity is stale")
	ErrStructuredScopeClosedV1            = errors.New("structured scope admission is closed")
	ErrStructuredScopeResourceExhaustedV1 = errors.New(
		"structured scope bounded resource is exhausted",
	)
	ErrStructuredScopeNotReadyV1 = errors.New("structured scope is not ready")
	ErrStructuredScopeCorruptV1  = errors.New("structured scope authority is corrupt")
)

// StructuredScopeMappingImageV1 is the complete generated fixed mapping.
type StructuredScopeMappingImageV1 struct {
	Registry    ActorScopeRegistryV1
	Owners      [TaskScopeOwnerCountV1]ActorScopeOwnerV1
	Scopes      [TaskScopeRowCountV1]TaskScopeRowV1
	Memberships [TaskScopeMembershipV1CountV1]TaskScopeMembershipV1
	Indexes     [TaskScopeOwnerCountV1]TaskCompletionIndexV1
	ZeroTail    [structuredScopeZeroTailBytesV1]byte
}

var (
	_ [TaskScopeStructuredMappingBytesV1 -
		int(unsafe.Sizeof(StructuredScopeMappingImageV1{}))]byte
	_ [int(unsafe.Sizeof(StructuredScopeMappingImageV1{})) -
		TaskScopeStructuredMappingBytesV1]byte
)

type StructuredConcurrencyConfigV1 struct {
	MappingBase           uint64
	RuntimeRootGeneration uint64
	RuntimeDomainHandle   uint64
	AllocatorAuthority    uint64
	KernelBindingBase     uint64
	DeadlineServiceBase   uint64
	ActorRuntimeDigest    [32]byte
	KernelLayoutDigest    [32]byte
	MemoryProviderDigest  [32]byte
	TransferPlanDigest    [32]byte
}

type TaskScopeOpenRequestV1 struct {
	OwnerOrdinal    uint32
	OwnerGeneration uint64
	Parent          ScopeRefV1
	DeadlineNS      uint64
	TraceID         [16]byte
}

type TaskScopeAdmissionReceiptV1 struct {
	Token           uint64
	Scope           ScopeRefV1
	OwnerGeneration uint64
}

type TaskScopeSnapshotV1 struct {
	Ref                    ScopeRefV1
	State                  TaskScopeStateV1
	Cause                  uint8
	Depth                  uint32
	AdmissionCount         uint16
	AdmissionClosed        bool
	MemberTaskCount        uint32
	LiveTaskCount          uint32
	DirectScopeCount       uint32
	TreeCreditCount        uint32
	ResultReservationCount uint32
	CompletionEpoch        uint64
}

type scopeReceiptRecordV1 struct {
	receipt  TaskScopeAdmissionReceiptV1
	assigned bool
}

type scopeRuntimeMetadataV1 struct {
	parentReceipt TaskScopeAdmissionReceiptV1
	rootReceipt   TaskScopeAdmissionReceiptV1
	hasParent     bool
	hasRoot       bool
	ownerRoot     bool
}

type taskMembershipRuntimeV1 struct {
	ownerOrdinal uint32
	actorSlot    *ActorSlotV1
	parent       TaskScopeAdmissionReceiptV1
	root         TaskScopeAdmissionReceiptV1
	hasRoot      bool
	linked       bool
	taskBitRole  uint8
}

type StructuredConcurrencyRuntimeV1 struct {
	mu sync.Mutex

	mapping     *StructuredScopeMappingImageV1
	registry    *ActorScopeRegistryV1
	owners      []ActorScopeOwnerV1
	scopeRows   []*[TaskScopeRowsPerOwnerV1]TaskScopeRowV1
	memberships []TaskScopeMembershipV1
	indexes     []*TaskCompletionIndexV1
	scopeMeta   map[uint32]scopeRuntimeMetadataV1
	receipts    map[uint64]scopeReceiptRecordV1
	nextReceipt uint64
	taskMeta    []taskMembershipRuntimeV1
	results     []structuredTaskResultRuntimeV1
}

func NewStructuredConcurrencyRuntimeV1(
	config StructuredConcurrencyConfigV1,
) (*StructuredConcurrencyRuntimeV1, error) {
	if err := validateStructuredConcurrencyConfigV1(config); err != nil {
		return nil, err
	}
	sourceDigest, err := decodeStructuredScopeDigestV1(TaskScopeSourceAPISHA256V1)
	if err != nil {
		return nil, err
	}
	physicalDigest, err := decodeStructuredScopeDigestV1(
		TaskScopePhysicalContractSHA256V1,
	)
	if err != nil {
		return nil, err
	}
	mapping := new(StructuredScopeMappingImageV1)
	runtime := &StructuredConcurrencyRuntimeV1{
		mapping:     mapping,
		registry:    &mapping.Registry,
		owners:      mapping.Owners[:],
		scopeRows:   make([]*[TaskScopeRowsPerOwnerV1]TaskScopeRowV1, TaskScopeOwnerCountV1),
		memberships: mapping.Memberships[:],
		indexes:     make([]*TaskCompletionIndexV1, TaskScopeOwnerCountV1),
		scopeMeta:   make(map[uint32]scopeRuntimeMetadataV1),
		receipts:    make(map[uint64]scopeReceiptRecordV1),
		nextReceipt: 1,
		taskMeta:    make([]taskMembershipRuntimeV1, TaskScopeMembershipV1CountV1),
		results:     make([]structuredTaskResultRuntimeV1, TaskScopeMembershipV1CountV1),
	}
	runtime.registry.RuntimeRootGeneration = config.RuntimeRootGeneration
	runtime.registry.OwnerRowsBase = config.MappingBase + taskScopeMappingOwnerOffsetV1
	runtime.registry.ScopeRowsBase = config.MappingBase + taskScopeMappingScopeOffsetV1
	runtime.registry.MembershipRowsBase = config.MappingBase + taskScopeMappingMemberOffsetV1
	runtime.registry.CompletionIndexBase = config.MappingBase + taskScopeMappingIndexOffsetV1
	runtime.registry.MappingBytes = TaskScopeStructuredMappingBytesV1
	runtime.registry.RuntimeDomainHandle = config.RuntimeDomainHandle
	runtime.registry.AllocatorAuthority = config.AllocatorAuthority
	runtime.registry.KernelBindingBase = config.KernelBindingBase
	runtime.registry.KernelBindingBytes = KernelScopeOperationBindingMappingBytesV1
	runtime.registry.DeadlineServiceBase = config.DeadlineServiceBase
	runtime.registry.DeadlineServiceBytes = KernelDeadlineServiceBytesV1
	runtime.registry.OwnerCount = TaskScopeOwnerCountV1
	runtime.registry.ScopesPerOwner = TaskScopeRowsPerOwnerV1
	runtime.registry.ScopeRowCount = TaskScopeRowCountV1
	runtime.registry.OwnerRowBytes = ActorScopeOwnerV1BytesV1
	runtime.registry.ScopeRowBytes = TaskScopeRowV1BytesV1
	runtime.registry.MembershipCount = TaskScopeMembershipV1CountV1
	runtime.registry.MembershipRowBytes = TaskScopeMembershipV1BytesV1
	runtime.registry.CompletionRowBytes = TaskCompletionIndexV1BytesV1
	runtime.registry.MappingAlignment = ActorScopeRegistryV1AlignV1
	runtime.registry.SourceAPIDigest = sourceDigest
	runtime.registry.PhysicalLayoutDigest = physicalDigest
	runtime.registry.ActorRuntimeBaseDigest = config.ActorRuntimeDigest
	runtime.registry.KernelLayoutDigest = config.KernelLayoutDigest
	runtime.registry.MemoryProviderDigest = config.MemoryProviderDigest
	runtime.registry.TransferPlanSchemaDigest = config.TransferPlanDigest
	control, _ := encodeTaskScopeRegistryControlV1(
		ActorScopeRegistryActiveV1,
		config.RuntimeRootGeneration,
	)
	runtime.registry.Control.Store(control)
	return runtime, nil
}

func validateStructuredConcurrencyConfigV1(config StructuredConcurrencyConfigV1) error {
	if config.MappingBase == 0 ||
		config.MappingBase%ActorScopeRegistryV1AlignV1 != 0 ||
		config.MappingBase > math.MaxUint64-TaskScopeStructuredMappingBytesV1 ||
		config.RuntimeRootGeneration == 0 ||
		config.RuntimeRootGeneration > taskScopeRegistryEpochMaxV1 ||
		config.RuntimeDomainHandle == 0 || config.AllocatorAuthority == 0 ||
		config.KernelBindingBase == 0 || config.KernelBindingBase%64 != 0 ||
		config.DeadlineServiceBase == 0 || config.DeadlineServiceBase%4096 != 0 ||
		config.KernelBindingBase >
			math.MaxUint64-KernelScopeOperationBindingMappingBytesV1 ||
		config.DeadlineServiceBase > math.MaxUint64-KernelDeadlineServiceBytesV1 ||
		structuredMappingsOverlapV1(config) ||
		config.ActorRuntimeDigest == ([32]byte{}) ||
		config.KernelLayoutDigest == ([32]byte{}) ||
		config.MemoryProviderDigest == ([32]byte{}) ||
		config.TransferPlanDigest == ([32]byte{}) {
		return fmt.Errorf("%w: runtime configuration", ErrStructuredScopeInvalidV1)
	}
	return nil
}

func structuredMappingsOverlapV1(config StructuredConcurrencyConfigV1) bool {
	type extent struct {
		base  uint64
		bytes uint64
	}
	extents := []extent{
		{config.MappingBase, TaskScopeStructuredMappingBytesV1},
		{config.KernelBindingBase, KernelScopeOperationBindingMappingBytesV1},
		{config.DeadlineServiceBase, KernelDeadlineServiceBytesV1},
	}
	for left := 0; left < len(extents); left++ {
		for right := left + 1; right < len(extents); right++ {
			leftEnd := extents[left].base + extents[left].bytes
			rightEnd := extents[right].base + extents[right].bytes
			if extents[left].base < rightEnd && extents[right].base < leftEnd {
				return true
			}
		}
	}
	return false
}

func decodeStructuredScopeDigestV1(value string) ([32]byte, error) {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != sha256.Size {
		return [32]byte{}, fmt.Errorf("%w: static digest", ErrStructuredScopeCorruptV1)
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest, nil
}

func encodeTaskScopeRegistryControlV1(
	state ActorScopeRegistryStateV1,
	generation uint64,
) (uint64, error) {
	if state > ActorScopeRegistryRetiredV1 || generation == 0 ||
		generation > taskScopeRegistryEpochMaxV1 {
		return 0, ErrStructuredScopeInvalidV1
	}
	return generation<<16 | uint64(state), nil
}

func decodeTaskScopeRegistryControlV1(
	word uint64,
) (ActorScopeRegistryStateV1, uint64, bool) {
	state := ActorScopeRegistryStateV1(word & 0xff)
	generation := word >> 16
	return state, generation, word&0xff00 == 0 &&
		state <= ActorScopeRegistryRetiredV1 && generation != 0
}

func encodeTaskScopeOwnerControlV1(
	state ActorScopeOwnerStateV1,
	epoch uint64,
) (uint64, error) {
	if state > ActorScopeOwnerRetiredV1 || epoch > taskScopeOwnerEpochMaxV1 ||
		state != ActorScopeOwnerEmptyV1 && epoch == 0 {
		return 0, ErrStructuredScopeInvalidV1
	}
	return epoch<<16 | uint64(state), nil
}

func decodeTaskScopeOwnerControlV1(
	word uint64,
) (ActorScopeOwnerStateV1, uint64, bool) {
	state := ActorScopeOwnerStateV1(word & 0xff)
	epoch := word >> 16
	validEpoch := epoch != 0 || state == ActorScopeOwnerEmptyV1
	return state, epoch, word&0xff00 == 0 &&
		state <= ActorScopeOwnerRetiredV1 && validEpoch
}

func EncodeTaskScopeControlV1(
	state TaskScopeStateV1,
	cause uint8,
	epoch uint64,
) (uint64, error) {
	if state > TaskScopeRetiredV1 || cause > 15 || epoch > taskScopeGenerationMaxV1 ||
		state != TaskScopeFreeV1 && epoch == 0 {
		return 0, ErrStructuredScopeInvalidV1
	}
	return epoch<<8 | uint64(cause)<<4 | uint64(state), nil
}

func DecodeTaskScopeControlV1(word uint64) (TaskScopeStateV1, uint8, uint64, bool) {
	state := TaskScopeStateV1(word & 0x0f)
	cause := uint8(word>>4) & 0x0f
	epoch := word >> 8
	validEpoch := epoch != 0 || state == TaskScopeFreeV1
	return state, cause, epoch, state <= TaskScopeRetiredV1 && validEpoch
}

func EncodeTaskScopeAdmissionV1(count uint16, closed bool) uint64 {
	word := uint64(count)
	if closed {
		word |= taskScopeAdmissionClosedV1
	}
	return word
}

func DecodeTaskScopeAdmissionV1(word uint64) (uint16, bool, bool) {
	return uint16(word), word&taskScopeAdmissionClosedV1 != 0,
		word&^(taskScopeAdmissionClosedV1|math.MaxUint16) == 0
}

func EncodeTaskScopeTreeCreditV1(count uint32, closed bool) (uint32, error) {
	if count >= taskScopeTreeCreditClosedV1 {
		return 0, ErrStructuredScopeInvalidV1
	}
	if closed {
		count |= taskScopeTreeCreditClosedV1
	}
	return count, nil
}

func DecodeTaskScopeTreeCreditV1(word uint32) (uint32, bool) {
	return word &^ taskScopeTreeCreditClosedV1, word&taskScopeTreeCreditClosedV1 != 0
}

func (runtime *StructuredConcurrencyRuntimeV1) BindOwnerV1(
	ordinal uint32,
	ownerGeneration uint64,
	kind ActorScopeOwnerKindV1,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if ordinal >= TaskScopeOwnerCountV1 || ownerGeneration == 0 ||
		kind < ActorScopeOwnerActorV1 || kind > ActorScopeOwnerCoordinatorV1 ||
		(ordinal == TaskScopeMaxOwnerOrdinalV1) !=
			(kind == ActorScopeOwnerCoordinatorV1) {
		return fmt.Errorf("%w: owner bind", ErrStructuredScopeInvalidV1)
	}
	if err := runtime.validateRegistryLockedV1(); err != nil {
		return err
	}
	owner := &runtime.owners[ordinal]
	state, epoch, ok := decodeTaskScopeOwnerControlV1(owner.Control.Load())
	if !ok || state != ActorScopeOwnerEmptyV1 {
		return fmt.Errorf("%w: owner row is not EMPTY", ErrStructuredScopeStaleV1)
	}
	rows := runtime.scopeRows[ordinal]
	if rows == nil {
		start := ordinal * TaskScopeRowsPerOwnerV1
		rows = (*[TaskScopeRowsPerOwnerV1]TaskScopeRowV1)(
			unsafe.Pointer(&runtime.mapping.Scopes[start]),
		)
		runtime.scopeRows[ordinal] = rows
	} else if err := validateReusableScopeRowsV1(
		rows,
		owner.RetiredScopeBitmap.Load(),
	); err != nil {
		return err
	}
	index := &runtime.mapping.Indexes[ordinal]
	if index.OwnerGeneration != 0 || !completionIndexZeroV1(index) {
		return ErrStructuredScopeCorruptV1
	}
	if epoch == taskScopeOwnerEpochMaxV1 {
		retired, _ := encodeTaskScopeOwnerControlV1(ActorScopeOwnerRetiredV1, epoch)
		owner.Control.Store(retired)
		return ErrStructuredScopeResourceExhaustedV1
	}
	nextEpoch := epoch + 1
	binding, _ := encodeTaskScopeOwnerControlV1(ActorScopeOwnerBindingV1, nextEpoch)
	owner.Control.Store(binding)
	owner.OwnerIdentity = uint64(ordinal) + 1
	owner.OwnerGeneration = ownerGeneration
	owner.OwnerKind = uint32(kind)
	owner.OwnerContractDigest = runtime.ownerContractDigestLockedV1(
		owner.OwnerIdentity,
		ownerGeneration,
		nextEpoch,
		kind,
	)
	if kind == ActorScopeOwnerCoordinatorV1 {
		owner.CoordinatorWaitWord.Store(1 << 4)
	}
	index.OwnerGeneration = ownerGeneration
	runtime.indexes[ordinal] = index
	active, _ := encodeTaskScopeOwnerControlV1(ActorScopeOwnerActiveV1, nextEpoch)
	owner.Control.Store(active)
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) UnbindOwnerV1(
	ordinal uint32,
	ownerGeneration uint64,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	owner, _, err := runtime.authOwnerLockedV1(ordinal, ownerGeneration)
	if err != nil {
		return err
	}
	index := runtime.indexes[ordinal]
	if owner.LiveScopeBitmap.Load() != 0 || owner.LiveScopeCount != 0 ||
		owner.LinkedTaskCount != 0 || owner.PendingTaskEventCount.Load() != 0 ||
		owner.WakeReasonBits.Load() != 0 || index == nil ||
		!completionIndexZeroV1(index) {
		return fmt.Errorf("%w: owner obligations remain", ErrStructuredScopeNotReadyV1)
	}
	_, epoch, _ := decodeTaskScopeOwnerControlV1(owner.Control.Load())
	quiescing, _ := encodeTaskScopeOwnerControlV1(ActorScopeOwnerQuiescingV1, epoch)
	owner.Control.Store(quiescing)
	closed, _ := encodeTaskScopeOwnerControlV1(ActorScopeOwnerClosedV1, epoch)
	owner.Control.Store(closed)
	if ActorScopeOwnerKindV1(owner.OwnerKind) == ActorScopeOwnerCoordinatorV1 {
		return nil
	}
	index.OwnerGeneration = 0
	index.ReadyEpoch.Store(0)
	for word := range index.ReadyBits {
		index.ReadyBits[word].Store(0)
	}
	index.ReservedZero = [48]byte{}
	retiredBitmap := owner.RetiredScopeBitmap.Load()
	*owner = ActorScopeOwnerV1{}
	owner.RetiredScopeBitmap.Store(retiredBitmap)
	empty, _ := encodeTaskScopeOwnerControlV1(ActorScopeOwnerEmptyV1, epoch)
	owner.Control.Store(empty)
	runtime.indexes[ordinal] = nil
	return nil
}

func validateReusableScopeRowsV1(
	rows *[TaskScopeRowsPerOwnerV1]TaskScopeRowV1,
	retiredBitmap uint64,
) error {
	for local := uint32(0); local < TaskScopeRowsPerOwnerV1; local++ {
		state, _, _, valid := DecodeTaskScopeControlV1(rows[local].Control.Load())
		retired := retiredBitmap&(uint64(1)<<local) != 0
		if !valid || retired != (state == TaskScopeRetiredV1) ||
			!retired && state != TaskScopeFreeV1 {
			return ErrStructuredScopeCorruptV1
		}
	}
	return nil
}

func completionIndexZeroV1(index *TaskCompletionIndexV1) bool {
	if index == nil {
		return false
	}
	for word := range index.ReadyBits {
		if index.ReadyBits[word].Load() != 0 {
			return false
		}
	}
	for _, value := range index.ReservedZero {
		if value != 0 {
			return false
		}
	}
	return true
}

func (runtime *StructuredConcurrencyRuntimeV1) OpenScopeV1(
	request TaskScopeOpenRequestV1,
) (ScopeRefV1, error) {
	if runtime == nil {
		return ScopeRefV1{}, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	owner, rows, err := runtime.authOwnerLockedV1(
		request.OwnerOrdinal,
		request.OwnerGeneration,
	)
	if err != nil {
		return ScopeRefV1{}, err
	}
	if owner.LiveScopeCount >= TaskScopeRowsPerOwnerV1 || rows == nil {
		return ScopeRefV1{}, ErrStructuredScopeResourceExhaustedV1
	}
	var parent *TaskScopeRowV1
	var parentRef ScopeRefV1
	var root *TaskScopeRowV1
	var rootRef ScopeRefV1
	depth := uint32(1)
	if !scopeRefNullV1(request.Parent) {
		parentRef = request.Parent
		parent, _, _, err = runtime.authScopeLockedV1(
			parentRef,
			request.OwnerGeneration,
			TaskScopeOpenV1,
		)
		if err != nil {
			return ScopeRefV1{}, err
		}
		parentOwner, _, _ := decodeScopeRefV1(parentRef)
		if parentOwner != request.OwnerOrdinal || parent.Depth >= TaskScopeMaxDepthV1 ||
			parent.MemberTaskCount+parent.DirectScopeCount >= TaskScopeMaxDirectRecordsV1 {
			return ScopeRefV1{}, ErrStructuredScopeResourceExhaustedV1
		}
		depth = parent.Depth + 1
		rootRef = parent.TreeRootRef
		root, _, _, err = runtime.authScopeLockedV1(
			rootRef,
			request.OwnerGeneration,
			TaskScopeOpenV1,
		)
		if err != nil {
			return ScopeRefV1{}, err
		}
		rootCredits, rootClosed := DecodeTaskScopeTreeCreditV1(
			root.TreeCreditWord.Load(),
		)
		if rootClosed || rootCredits >= TaskScopeMaxDirectRecordsV1 {
			return ScopeRefV1{}, ErrStructuredScopeResourceExhaustedV1
		}
	}
	local, generation, err := runtime.reserveScopeRowLockedV1(owner, rows)
	if err != nil {
		return ScopeRefV1{}, err
	}
	ordinal := request.OwnerOrdinal*TaskScopeRowsPerOwnerV1 + local
	ref := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: ordinal + 1,
		Generation:               generation,
	}
	var parentReceipt TaskScopeAdmissionReceiptV1
	var rootReceipt TaskScopeAdmissionReceiptV1
	if parent != nil {
		parentReceipt, err = runtime.acquireAdmissionLockedV1(
			parentRef,
			request.OwnerGeneration,
			true,
		)
		if err != nil {
			runtime.releaseScopeReservationLockedV1(owner, rows, local, generation)
			return ScopeRefV1{}, err
		}
		if rootRef != parentRef {
			rootReceipt, err = runtime.acquireAdmissionLockedV1(
				rootRef,
				request.OwnerGeneration,
				true,
			)
			if err != nil {
				_ = runtime.releaseAdmissionLockedV1(parentReceipt, true)
				runtime.releaseScopeReservationLockedV1(owner, rows, local, generation)
				return ScopeRefV1{}, err
			}
		}
	}
	row := &rows[local]
	opening, _ := EncodeTaskScopeControlV1(TaskScopeOpeningV1, 0, generation)
	row.Control.Store(opening)
	row.ScopeGeneration = generation
	row.Depth = depth
	row.SelfRef = ref
	row.ParentRef = parentRef
	row.TreeRootRef = rootRef
	row.DeadlineNS = request.DeadlineNS
	row.TraceID = request.TraceID
	if parent == nil {
		row.ImmutableFlags = 1
		row.TreeRootRef = ref
		runtime.appendOwnerRootLockedV1(owner, rows, local, row)
	} else {
		runtime.appendChildLockedV1(parent, row)
		parent.DirectScopeCount++
		rootCredits, _ := DecodeTaskScopeTreeCreditV1(root.TreeCreditWord.Load())
		root.TreeCreditWord.Store(rootCredits + 1)
		runtime.scopeMeta[ordinal] = scopeRuntimeMetadataV1{
			parentReceipt: parentReceipt,
			rootReceipt:   rootReceipt,
			hasParent:     true,
			hasRoot:       rootRef != parentRef,
		}
	}
	owner.LiveScopeCount++
	owner.IssueSequence++
	open, _ := EncodeTaskScopeControlV1(TaskScopeOpenV1, 0, generation)
	row.Control.Store(open)
	return ref, nil
}

func (runtime *StructuredConcurrencyRuntimeV1) OpenTaskOwnedRootV1(
	ownerOrdinal uint32,
	ownerGeneration uint64,
	deadlineNS uint64,
	traceID [16]byte,
) (ScopeRefV1, error) {
	if runtime == nil || ownerOrdinal >= TaskScopeMembershipV1CountV1 {
		return ScopeRefV1{}, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	owner, rows, err := runtime.authOwnerLockedV1(ownerOrdinal, ownerGeneration)
	if err != nil {
		return ScopeRefV1{}, err
	}
	if ActorScopeOwnerKindV1(owner.OwnerKind) != ActorScopeOwnerTaskV1 ||
		owner.LiveScopeCount >= TaskScopeRowsPerOwnerV1 {
		return ScopeRefV1{}, ErrStructuredScopeInvalidV1
	}
	membership, _, _, _, _, err := runtime.authMembershipLockedV1(
		ownerOrdinal,
		ownerGeneration,
		TaskScopeMembershipLiveV1,
	)
	if err != nil {
		return ScopeRefV1{}, err
	}
	if membership.StructuredDepth >= TaskScopeMaxDepthV1 {
		return ScopeRefV1{}, ErrStructuredScopeResourceExhaustedV1
	}
	foreignOwnerGeneration := runtime.taskMeta[ownerOrdinal].parent.OwnerGeneration
	parentRef := membership.ParentScopeRef
	parent, _, _, err := runtime.authScopeLockedV1(
		parentRef,
		foreignOwnerGeneration,
		TaskScopeOpenV1,
	)
	if err != nil {
		return ScopeRefV1{}, err
	}
	rootRef := membership.TreeRootRef
	root, _, _, err := runtime.authScopeLockedV1(
		rootRef,
		foreignOwnerGeneration,
		TaskScopeOpenV1,
	)
	if err != nil {
		return ScopeRefV1{}, err
	}
	rootCredits, rootClosed := DecodeTaskScopeTreeCreditV1(root.TreeCreditWord.Load())
	if rootClosed || rootCredits >= TaskScopeMaxDirectRecordsV1 {
		return ScopeRefV1{}, ErrStructuredScopeResourceExhaustedV1
	}
	local, generation, err := runtime.reserveScopeRowLockedV1(owner, rows)
	if err != nil {
		return ScopeRefV1{}, err
	}
	ordinal := ownerOrdinal*TaskScopeRowsPerOwnerV1 + local
	ref := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: ordinal + 1,
		Generation:               generation,
	}
	parentReceipt, err := runtime.acquireAdmissionLockedV1(
		parentRef,
		foreignOwnerGeneration,
		true,
	)
	if err != nil {
		runtime.releaseScopeReservationLockedV1(owner, rows, local, generation)
		return ScopeRefV1{}, err
	}
	var rootReceipt TaskScopeAdmissionReceiptV1
	hasRootReceipt := rootRef != parentRef
	if hasRootReceipt {
		rootReceipt, err = runtime.acquireAdmissionLockedV1(
			rootRef,
			foreignOwnerGeneration,
			true,
		)
		if err != nil {
			_ = runtime.releaseAdmissionLockedV1(parentReceipt, true)
			runtime.releaseScopeReservationLockedV1(owner, rows, local, generation)
			return ScopeRefV1{}, err
		}
	}
	row := &rows[local]
	opening, _ := EncodeTaskScopeControlV1(TaskScopeOpeningV1, 0, generation)
	row.Control.Store(opening)
	row.ScopeGeneration = generation
	row.Depth = membership.StructuredDepth + 1
	row.ImmutableFlags = 1
	row.SelfRef = ref
	row.ParentRef = parent.SelfRef
	row.TreeRootRef = root.SelfRef
	row.DeadlineNS = deadlineNS
	row.TraceID = traceID
	runtime.appendOwnerRootLockedV1(owner, rows, local, row)
	root.TreeCreditWord.Store(rootCredits + 1)
	runtime.scopeMeta[ordinal] = scopeRuntimeMetadataV1{
		parentReceipt: parentReceipt,
		rootReceipt:   rootReceipt,
		hasParent:     true,
		hasRoot:       hasRootReceipt,
		ownerRoot:     true,
	}
	owner.LiveScopeCount++
	owner.IssueSequence++
	open, _ := EncodeTaskScopeControlV1(TaskScopeOpenV1, 0, generation)
	row.Control.Store(open)
	return ref, nil
}

func (runtime *StructuredConcurrencyRuntimeV1) reserveScopeRowLockedV1(
	owner *ActorScopeOwnerV1,
	rows *[TaskScopeRowsPerOwnerV1]TaskScopeRowV1,
) (uint32, uint64, error) {
	start := uint32(owner.IssueSequence % TaskScopeRowsPerOwnerV1)
	live := owner.LiveScopeBitmap.Load()
	retired := owner.RetiredScopeBitmap.Load()
	for offset := uint32(0); offset < TaskScopeRowsPerOwnerV1; offset++ {
		local := (start + offset) % TaskScopeRowsPerOwnerV1
		bit := uint64(1) << local
		if live&bit != 0 || retired&bit != 0 {
			continue
		}
		row := &rows[local]
		state, _, epoch, ok := DecodeTaskScopeControlV1(row.Control.Load())
		if !ok || state != TaskScopeFreeV1 || row.ScopeGeneration != epoch {
			return 0, 0, ErrStructuredScopeCorruptV1
		}
		if epoch == taskScopeGenerationMaxV1 {
			retiredWord, _ := EncodeTaskScopeControlV1(TaskScopeRetiredV1, 0, epoch)
			row.Control.Store(retiredWord)
			owner.RetiredScopeBitmap.Store(retired | bit)
			retired |= bit
			continue
		}
		generation := epoch + 1
		owner.LiveScopeBitmap.Store(live | bit)
		return local, generation, nil
	}
	return 0, 0, ErrStructuredScopeResourceExhaustedV1
}

func (runtime *StructuredConcurrencyRuntimeV1) releaseScopeReservationLockedV1(
	owner *ActorScopeOwnerV1,
	rows *[TaskScopeRowsPerOwnerV1]TaskScopeRowV1,
	local uint32,
	generation uint64,
) {
	bit := uint64(1) << local
	owner.LiveScopeBitmap.Store(owner.LiveScopeBitmap.Load() &^ bit)
	row := &rows[local]
	*row = TaskScopeRowV1{}
	row.ScopeGeneration = generation - 1
	free, _ := EncodeTaskScopeControlV1(TaskScopeFreeV1, 0, generation-1)
	row.Control.Store(free)
}

func (runtime *StructuredConcurrencyRuntimeV1) AcquireScopeAdmissionV1(
	ref ScopeRefV1,
	ownerGeneration uint64,
) (TaskScopeAdmissionReceiptV1, error) {
	if runtime == nil {
		return TaskScopeAdmissionReceiptV1{}, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	return runtime.acquireAdmissionLockedV1(ref, ownerGeneration, false)
}

func (runtime *StructuredConcurrencyRuntimeV1) acquireAdmissionLockedV1(
	ref ScopeRefV1,
	ownerGeneration uint64,
	assigned bool,
) (TaskScopeAdmissionReceiptV1, error) {
	row, _, _, err := runtime.authScopeLockedV1(ref, ownerGeneration, TaskScopeOpenV1)
	if err != nil {
		return TaskScopeAdmissionReceiptV1{}, err
	}
	count, closed, valid := DecodeTaskScopeAdmissionV1(row.Admission.Load())
	if !valid {
		return TaskScopeAdmissionReceiptV1{}, ErrStructuredScopeCorruptV1
	}
	if closed {
		return TaskScopeAdmissionReceiptV1{}, ErrStructuredScopeClosedV1
	}
	if count >= TaskScopeMaxAdmissionCountV1 || runtime.nextReceipt == math.MaxUint64 {
		return TaskScopeAdmissionReceiptV1{}, ErrStructuredScopeResourceExhaustedV1
	}
	receipt := TaskScopeAdmissionReceiptV1{
		Token:           runtime.nextReceipt,
		Scope:           ref,
		OwnerGeneration: ownerGeneration,
	}
	runtime.nextReceipt++
	row.Admission.Store(EncodeTaskScopeAdmissionV1(count+1, false))
	runtime.receipts[receipt.Token] = scopeReceiptRecordV1{
		receipt:  receipt,
		assigned: assigned,
	}
	return receipt, nil
}

func (runtime *StructuredConcurrencyRuntimeV1) ReleaseScopeAdmissionV1(
	receipt TaskScopeAdmissionReceiptV1,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	return runtime.releaseAdmissionLockedV1(receipt, false)
}

func (runtime *StructuredConcurrencyRuntimeV1) releaseAdmissionLockedV1(
	receipt TaskScopeAdmissionReceiptV1,
	assigned bool,
) error {
	record, ok := runtime.receipts[receipt.Token]
	if !ok || record.receipt != receipt || record.assigned != assigned {
		return fmt.Errorf("%w: admission receipt", ErrStructuredScopeStaleV1)
	}
	row, _, _, err := runtime.authScopeLockedV1(
		receipt.Scope,
		receipt.OwnerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return err
	}
	count, closed, valid := DecodeTaskScopeAdmissionV1(row.Admission.Load())
	if !valid || count == 0 {
		return ErrStructuredScopeCorruptV1
	}
	row.Admission.Store(EncodeTaskScopeAdmissionV1(count-1, closed))
	delete(runtime.receipts, receipt.Token)
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) BeginScopeCloseV1(
	ref ScopeRefV1,
	ownerGeneration uint64,
	cause uint8,
) error {
	if runtime == nil || cause > 15 {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row, _, _, err := runtime.authScopeLockedV1(
		ref,
		ownerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
	)
	if err != nil {
		return err
	}
	state, oldCause, epoch, _ := DecodeTaskScopeControlV1(row.Control.Load())
	if oldCause != 0 && cause != 0 && oldCause != cause {
		cause = oldCause
	} else if cause == 0 {
		cause = oldCause
	}
	count, _, valid := DecodeTaskScopeAdmissionV1(row.Admission.Load())
	credits, _ := DecodeTaskScopeTreeCreditV1(row.TreeCreditWord.Load())
	completionEpoch := row.CompletionEpoch.Load()
	if !valid {
		return ErrStructuredScopeCorruptV1
	}
	if cause != 0 && state == TaskScopeOpenV1 && completionEpoch == math.MaxUint64 {
		return ErrStructuredScopeResourceExhaustedV1
	}
	if cause != 0 && state == TaskScopeOpenV1 {
		canceling, _ := EncodeTaskScopeControlV1(TaskScopeCancelingV1, cause, epoch)
		row.Control.Store(canceling)
		row.CompletionEpoch.Store(completionEpoch + 1)
	}
	row.Admission.Store(EncodeTaskScopeAdmissionV1(count, true))
	closedCredit, _ := EncodeTaskScopeTreeCreditV1(credits, true)
	row.TreeCreditWord.Store(closedCredit)
	draining, _ := EncodeTaskScopeControlV1(TaskScopeDrainingV1, cause, epoch)
	row.Control.Store(draining)
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) RecycleScopeV1(
	ref ScopeRefV1,
	ownerGeneration uint64,
) error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row, owner, local, err := runtime.authScopeLockedV1(
		ref,
		ownerGeneration,
		TaskScopeDrainingV1,
	)
	if err != nil {
		return err
	}
	count, admissionClosed, admissionValid := DecodeTaskScopeAdmissionV1(
		row.Admission.Load(),
	)
	credits, treeClosed := DecodeTaskScopeTreeCreditV1(row.TreeCreditWord.Load())
	if !admissionValid || !admissionClosed || !treeClosed {
		return ErrStructuredScopeCorruptV1
	}
	if count != 0 || credits != 0 || row.MemberTaskCount != 0 ||
		row.LiveTaskCount != 0 || row.DirectScopeCount != 0 ||
		row.ResultReservationCount != 0 || row.InflightScopeIOCount != 0 ||
		row.ChildHeadRef != (ScopeRefV1{}) || row.ChildTailRef != (ScopeRefV1{}) ||
		row.TaskHeadSlotPlusOne != 0 || row.TaskTailSlotPlusOne != 0 {
		return ErrStructuredScopeNotReadyV1
	}
	ordinal := ref.OwnerMajorOrdinalPlusOne - 1
	metadata := runtime.scopeMeta[ordinal]
	if err := runtime.validateScopeReceiptMetadataLockedV1(metadata); err != nil {
		return err
	}
	rows := runtime.scopeRows[owner]
	var parent *TaskScopeRowV1
	var root *TaskScopeRowV1
	var rootCredits uint32
	var rootClosed bool
	if !scopeRefNullV1(row.ParentRef) {
		parentOwnerGeneration := ownerGeneration
		if metadata.ownerRoot {
			parentOwnerGeneration = metadata.parentReceipt.OwnerGeneration
		} else {
			parent, _, _, err = runtime.authScopeLockedV1(
				row.ParentRef,
				parentOwnerGeneration,
				TaskScopeOpenV1,
				TaskScopeCancelingV1,
				TaskScopeDrainingV1,
			)
			if err != nil || parent.DirectScopeCount == 0 {
				return ErrStructuredScopeCorruptV1
			}
		}
		root, _, _, err = runtime.authScopeLockedV1(
			row.TreeRootRef,
			parentOwnerGeneration,
			TaskScopeOpenV1,
			TaskScopeCancelingV1,
			TaskScopeDrainingV1,
		)
		if err != nil {
			return ErrStructuredScopeCorruptV1
		}
		rootCredits, rootClosed = DecodeTaskScopeTreeCreditV1(
			root.TreeCreditWord.Load(),
		)
		if rootCredits == 0 {
			return ErrStructuredScopeCorruptV1
		}
	}
	_, cause, epoch, _ := DecodeTaskScopeControlV1(row.Control.Load())
	closed, _ := EncodeTaskScopeControlV1(TaskScopeClosedV1, cause, epoch)
	row.Control.Store(closed)
	recycling, _ := EncodeTaskScopeControlV1(TaskScopeRecyclingV1, cause, epoch)
	row.Control.Store(recycling)
	if scopeRefNullV1(row.ParentRef) || metadata.ownerRoot {
		runtime.unlinkOwnerRootLockedV1(&runtime.owners[owner], rows, local, row)
	}
	if !scopeRefNullV1(row.ParentRef) {
		if !metadata.ownerRoot {
			runtime.unlinkChildLockedV1(parent, row)
			parent.DirectScopeCount--
		}
		rootWord, _ := EncodeTaskScopeTreeCreditV1(rootCredits-1, rootClosed)
		root.TreeCreditWord.Store(rootWord)
		if metadata.hasRoot {
			if err := runtime.releaseAdmissionLockedV1(
				metadata.rootReceipt,
				true,
			); err != nil {
				return err
			}
		}
		if err := runtime.releaseAdmissionLockedV1(metadata.parentReceipt, true); err != nil {
			return err
		}
	}
	ownerRow := &runtime.owners[owner]
	bit := uint64(1) << local
	if ownerRow.LiveScopeBitmap.Load()&bit == 0 || ownerRow.LiveScopeCount == 0 {
		return ErrStructuredScopeCorruptV1
	}
	ownerRow.LiveScopeBitmap.Store(ownerRow.LiveScopeBitmap.Load() &^ bit)
	ownerRow.LiveScopeCount--
	generation := row.ScopeGeneration
	*row = TaskScopeRowV1{}
	row.ScopeGeneration = generation
	free, _ := EncodeTaskScopeControlV1(TaskScopeFreeV1, 0, generation)
	row.Control.Store(free)
	delete(runtime.scopeMeta, ordinal)
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) ScopeSnapshotV1(
	ref ScopeRefV1,
	ownerGeneration uint64,
) (TaskScopeSnapshotV1, error) {
	if runtime == nil {
		return TaskScopeSnapshotV1{}, ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row, _, _, err := runtime.authScopeLockedV1(
		ref,
		ownerGeneration,
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
		TaskScopeClosedV1,
	)
	if err != nil {
		return TaskScopeSnapshotV1{}, err
	}
	state, cause, _, _ := DecodeTaskScopeControlV1(row.Control.Load())
	admission, closed, valid := DecodeTaskScopeAdmissionV1(row.Admission.Load())
	if !valid {
		return TaskScopeSnapshotV1{}, ErrStructuredScopeCorruptV1
	}
	credits, _ := DecodeTaskScopeTreeCreditV1(row.TreeCreditWord.Load())
	return TaskScopeSnapshotV1{
		Ref:                    ref,
		State:                  state,
		Cause:                  cause,
		Depth:                  row.Depth,
		AdmissionCount:         admission,
		AdmissionClosed:        closed,
		MemberTaskCount:        row.MemberTaskCount,
		LiveTaskCount:          row.LiveTaskCount,
		DirectScopeCount:       row.DirectScopeCount,
		TreeCreditCount:        credits,
		ResultReservationCount: row.ResultReservationCount,
		CompletionEpoch:        row.CompletionEpoch.Load(),
	}, nil
}

func (runtime *StructuredConcurrencyRuntimeV1) ValidateStructuredRuntimeV1() error {
	if runtime == nil {
		return ErrStructuredScopeInvalidV1
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if err := runtime.validateRegistryLockedV1(); err != nil {
		return err
	}
	receiptCounts := make(map[uint32]uint16, len(runtime.receipts))
	for _, record := range runtime.receipts {
		if record.receipt.Token == 0 {
			return ErrStructuredScopeCorruptV1
		}
		if _, _, ok := decodeScopeRefV1(record.receipt.Scope); !ok {
			return ErrStructuredScopeCorruptV1
		}
		ordinal := record.receipt.Scope.OwnerMajorOrdinalPlusOne - 1
		if receiptCounts[ordinal] == math.MaxUint16 {
			return ErrStructuredScopeCorruptV1
		}
		receiptCounts[ordinal]++
	}
	for ordinal := uint32(0); ordinal < TaskScopeOwnerCountV1; ordinal++ {
		owner := &runtime.owners[ordinal]
		state, _, valid := decodeTaskScopeOwnerControlV1(owner.Control.Load())
		if !valid {
			return ErrStructuredScopeCorruptV1
		}
		if state != ActorScopeOwnerActiveV1 {
			continue
		}
		if _, _, err := runtime.authOwnerLockedV1(
			ordinal,
			owner.OwnerGeneration,
		); err != nil {
			return err
		}
		live := owner.LiveScopeBitmap.Load()
		retired := owner.RetiredScopeBitmap.Load()
		if live>>TaskScopeRowsPerOwnerV1 != 0 ||
			retired>>TaskScopeRowsPerOwnerV1 != 0 || live&retired != 0 ||
			uint32(bits.OnesCount64(live)) != owner.LiveScopeCount {
			return ErrStructuredScopeCorruptV1
		}
		rows := runtime.scopeRows[ordinal]
		if rows == nil {
			return ErrStructuredScopeCorruptV1
		}
		for local := uint32(0); local < TaskScopeRowsPerOwnerV1; local++ {
			bit := uint64(1) << local
			row := &rows[local]
			rowState, _, _, rowValid := DecodeTaskScopeControlV1(row.Control.Load())
			if !rowValid {
				return ErrStructuredScopeCorruptV1
			}
			if live&bit == 0 {
				if rowState != TaskScopeFreeV1 && rowState != TaskScopeRetiredV1 {
					return ErrStructuredScopeCorruptV1
				}
				continue
			}
			if rowState == TaskScopeFreeV1 || rowState == TaskScopeRetiredV1 ||
				row.SelfRef.OwnerMajorOrdinalPlusOne !=
					ordinal*TaskScopeRowsPerOwnerV1+local+1 {
				return ErrStructuredScopeCorruptV1
			}
			count, _, admissionValid := DecodeTaskScopeAdmissionV1(
				row.Admission.Load(),
			)
			if !admissionValid || count != receiptCounts[row.SelfRef.OwnerMajorOrdinalPlusOne-1] {
				return ErrStructuredScopeCorruptV1
			}
		}
		if err := runtime.validateCompletionConservationLockedV1(ordinal); err != nil {
			return err
		}
	}
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) validateRegistryLockedV1() error {
	state, generation, ok := decodeTaskScopeRegistryControlV1(runtime.registry.Control.Load())
	if !ok || state != ActorScopeRegistryActiveV1 ||
		generation != runtime.registry.RuntimeRootGeneration ||
		runtime.registry.MappingBytes != TaskScopeStructuredMappingBytesV1 ||
		runtime.registry.OwnerCount != TaskScopeOwnerCountV1 ||
		runtime.registry.ScopesPerOwner != TaskScopeRowsPerOwnerV1 ||
		runtime.registry.ScopeRowCount != TaskScopeRowCountV1 ||
		runtime.registry.SourceAPIDigest == ([32]byte{}) ||
		runtime.registry.PhysicalLayoutDigest == ([32]byte{}) {
		return ErrStructuredScopeCorruptV1
	}
	return nil
}

func (runtime *StructuredConcurrencyRuntimeV1) authOwnerLockedV1(
	ordinal uint32,
	ownerGeneration uint64,
) (*ActorScopeOwnerV1, *[TaskScopeRowsPerOwnerV1]TaskScopeRowV1, error) {
	if err := runtime.validateRegistryLockedV1(); err != nil {
		return nil, nil, err
	}
	if ordinal >= TaskScopeOwnerCountV1 || ownerGeneration == 0 {
		return nil, nil, ErrStructuredScopeInvalidV1
	}
	owner := &runtime.owners[ordinal]
	state, epoch, ok := decodeTaskScopeOwnerControlV1(owner.Control.Load())
	if !ok || state != ActorScopeOwnerActiveV1 || owner.OwnerIdentity != uint64(ordinal)+1 ||
		owner.OwnerGeneration != ownerGeneration || owner.OwnerKind == 0 ||
		owner.OwnerContractDigest != runtime.ownerContractDigestLockedV1(
			owner.OwnerIdentity,
			ownerGeneration,
			epoch,
			ActorScopeOwnerKindV1(owner.OwnerKind),
		) {
		return nil, nil, ErrStructuredScopeStaleV1
	}
	return owner, runtime.scopeRows[ordinal], nil
}

func (runtime *StructuredConcurrencyRuntimeV1) authScopeLockedV1(
	ref ScopeRefV1,
	ownerGeneration uint64,
	allowed ...TaskScopeStateV1,
) (*TaskScopeRowV1, uint32, uint32, error) {
	ownerOrdinal, local, ok := decodeScopeRefV1(ref)
	if !ok {
		return nil, 0, 0, ErrStructuredScopeInvalidV1
	}
	_, rows, err := runtime.authOwnerLockedV1(ownerOrdinal, ownerGeneration)
	if err != nil || rows == nil {
		return nil, 0, 0, ErrStructuredScopeStaleV1
	}
	row := &rows[local]
	state, _, epoch, valid := DecodeTaskScopeControlV1(row.Control.Load())
	if !valid || row.ScopeGeneration != ref.Generation || epoch != ref.Generation ||
		row.SelfRef != ref {
		return nil, 0, 0, ErrStructuredScopeStaleV1
	}
	for _, want := range allowed {
		if state == want {
			return row, ownerOrdinal, local, nil
		}
	}
	return nil, 0, 0, ErrStructuredScopeStaleV1
}

func decodeScopeRefV1(ref ScopeRefV1) (uint32, uint32, bool) {
	if ref.ReservedZero != 0 || ref.OwnerMajorOrdinalPlusOne == 0 ||
		ref.OwnerMajorOrdinalPlusOne > TaskScopeRowCountV1 || ref.Generation == 0 ||
		ref.Generation > taskScopeGenerationMaxV1 {
		return 0, 0, false
	}
	ordinal := ref.OwnerMajorOrdinalPlusOne - 1
	return ordinal >> 5, ordinal & 31, true
}

func scopeRefNullV1(ref ScopeRefV1) bool {
	return ref == (ScopeRefV1{})
}

func (runtime *StructuredConcurrencyRuntimeV1) ownerContractDigestLockedV1(
	ownerIdentity uint64,
	ownerGeneration uint64,
	epoch uint64,
	kind ActorScopeOwnerKindV1,
) [32]byte {
	hash := sha256.New()
	_, _ = hash.Write([]byte("tetra.actor.scope-owner-contract.v1\x00"))
	var scalar [8]byte
	for _, value := range []uint64{
		runtime.registry.RuntimeRootGeneration,
		ownerIdentity,
		ownerGeneration,
		epoch,
	} {
		binary.LittleEndian.PutUint64(scalar[:], value)
		_, _ = hash.Write(scalar[:])
	}
	var kindWord [8]byte
	binary.LittleEndian.PutUint32(kindWord[:4], uint32(kind))
	_, _ = hash.Write(kindWord[:])
	for _, digest := range [][32]byte{
		runtime.registry.SourceAPIDigest,
		runtime.registry.PhysicalLayoutDigest,
		runtime.registry.ActorRuntimeBaseDigest,
		runtime.registry.KernelLayoutDigest,
		runtime.registry.MemoryProviderDigest,
		runtime.registry.TransferPlanSchemaDigest,
	} {
		_, _ = hash.Write(digest[:])
	}
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result
}

func (runtime *StructuredConcurrencyRuntimeV1) appendOwnerRootLockedV1(
	owner *ActorScopeOwnerV1,
	rows *[TaskScopeRowsPerOwnerV1]TaskScopeRowV1,
	local uint32,
	row *TaskScopeRowV1,
) {
	localPlusOne := local + 1
	if owner.RootTailLocalPlusOne == 0 {
		owner.RootHeadLocalPlusOne = localPlusOne
		owner.RootTailLocalPlusOne = localPlusOne
		return
	}
	tail := &rows[owner.RootTailLocalPlusOne-1]
	tail.NextSiblingRef = row.SelfRef
	row.PrevSiblingRef = tail.SelfRef
	owner.RootTailLocalPlusOne = localPlusOne
}

func (runtime *StructuredConcurrencyRuntimeV1) unlinkOwnerRootLockedV1(
	owner *ActorScopeOwnerV1,
	rows *[TaskScopeRowsPerOwnerV1]TaskScopeRowV1,
	local uint32,
	row *TaskScopeRowV1,
) {
	if !scopeRefNullV1(row.PrevSiblingRef) {
		_, previousLocal, _ := decodeScopeRefV1(row.PrevSiblingRef)
		rows[previousLocal].NextSiblingRef = row.NextSiblingRef
	} else {
		owner.RootHeadLocalPlusOne = localPlusOneV1(row.NextSiblingRef)
	}
	if !scopeRefNullV1(row.NextSiblingRef) {
		_, nextLocal, _ := decodeScopeRefV1(row.NextSiblingRef)
		rows[nextLocal].PrevSiblingRef = row.PrevSiblingRef
	} else {
		owner.RootTailLocalPlusOne = localPlusOneV1(row.PrevSiblingRef)
	}
	_ = local
}

func (runtime *StructuredConcurrencyRuntimeV1) appendChildLockedV1(
	parent *TaskScopeRowV1,
	row *TaskScopeRowV1,
) {
	if scopeRefNullV1(parent.ChildTailRef) {
		parent.ChildHeadRef = row.SelfRef
		parent.ChildTailRef = row.SelfRef
		return
	}
	_, _, tailLocal, _ := runtime.authScopeLockedV1(
		parent.ChildTailRef,
		runtime.ownerGenerationForRefLockedV1(parent.ChildTailRef),
		TaskScopeOpenV1,
		TaskScopeCancelingV1,
		TaskScopeDrainingV1,
	)
	owner, _, _ := decodeScopeRefV1(parent.ChildTailRef)
	tail := &runtime.scopeRows[owner][tailLocal]
	tail.NextSiblingRef = row.SelfRef
	row.PrevSiblingRef = tail.SelfRef
	parent.ChildTailRef = row.SelfRef
}

func (runtime *StructuredConcurrencyRuntimeV1) unlinkChildLockedV1(
	parent *TaskScopeRowV1,
	row *TaskScopeRowV1,
) {
	owner, _, _ := decodeScopeRefV1(row.SelfRef)
	rows := runtime.scopeRows[owner]
	if !scopeRefNullV1(row.PrevSiblingRef) {
		_, previousLocal, _ := decodeScopeRefV1(row.PrevSiblingRef)
		rows[previousLocal].NextSiblingRef = row.NextSiblingRef
	} else {
		parent.ChildHeadRef = row.NextSiblingRef
	}
	if !scopeRefNullV1(row.NextSiblingRef) {
		_, nextLocal, _ := decodeScopeRefV1(row.NextSiblingRef)
		rows[nextLocal].PrevSiblingRef = row.PrevSiblingRef
	} else {
		parent.ChildTailRef = row.PrevSiblingRef
	}
}

func (runtime *StructuredConcurrencyRuntimeV1) ownerGenerationForRefLockedV1(
	ref ScopeRefV1,
) uint64 {
	owner, _, ok := decodeScopeRefV1(ref)
	if !ok {
		return 0
	}
	return runtime.owners[owner].OwnerGeneration
}

func localPlusOneV1(ref ScopeRefV1) uint32 {
	if scopeRefNullV1(ref) {
		return 0
	}
	_, local, ok := decodeScopeRefV1(ref)
	if !ok {
		return 0
	}
	return local + 1
}

func (runtime *StructuredConcurrencyRuntimeV1) validateScopeReceiptMetadataLockedV1(
	metadata scopeRuntimeMetadataV1,
) error {
	if !metadata.hasParent {
		return nil
	}
	parent, ok := runtime.receipts[metadata.parentReceipt.Token]
	if !ok || parent.receipt != metadata.parentReceipt || !parent.assigned {
		return ErrStructuredScopeCorruptV1
	}
	if metadata.hasRoot {
		root, rootOK := runtime.receipts[metadata.rootReceipt.Token]
		if !rootOK || root.receipt != metadata.rootReceipt || !root.assigned {
			return ErrStructuredScopeCorruptV1
		}
	}
	return nil
}

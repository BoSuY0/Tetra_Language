package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorRelationLinkLimitV1            = 32
	ActorRelationOwnedMonitorLimitV1    = 128
	ActorRelationIncomingMonitorLimitV1 = 512
	ActorRelationNodeWatchLimitV1       = 32
	ActorRelationSystemCreditLimitV1    = 512
	relationCreatorLimitV1              = uint64(1<<30 - 1)
	relationProgressLimitV1             = 65_536
)

var (
	ErrActorRelationConfigV1   = errors.New("Actor relation v1 configuration is invalid")
	ErrActorRelationCorruptV1  = errors.New("Actor relation v1 authority is corrupt")
	ErrActorRelationProgressV1 = errors.New("Actor relation v1 bounded progress expired")
)

type LinkStatusV1 uint8

const (
	LinkStatusLinkedV1 LinkStatusV1 = iota
	LinkStatusAlreadyLinkedV1
	LinkStatusTargetExitedV1
	LinkStatusRemoteTargetV1
	LinkStatusResourceExhaustedV1
	LinkStatusInvalidV1
	LinkStatusStaleV1
)

type UnlinkStatusV1 uint8

const (
	UnlinkStatusUnlinkedV1 UnlinkStatusV1 = iota
	UnlinkStatusNotLinkedV1
	UnlinkStatusTerminalWonV1
	UnlinkStatusRemoteTargetV1
	UnlinkStatusInvalidV1
	UnlinkStatusStaleV1
)

type MonitorStatusV1 uint8

const (
	MonitorStatusMonitoringV1 MonitorStatusV1 = iota
	MonitorStatusTargetExitedV1
	MonitorStatusRemoteTargetV1
	MonitorStatusResourceExhaustedV1
	MonitorStatusInvalidV1
	MonitorStatusStaleV1
)

type DemonitorStatusV1 uint8

const (
	DemonitorStatusRemovedV1 DemonitorStatusV1 = iota
	DemonitorStatusNotFoundV1
	DemonitorStatusTerminalWonV1
	DemonitorStatusSuppressedV1
	DemonitorStatusInvalidV1
	DemonitorStatusStaleV1
)

type NodeWatchStatusV1 uint8

const (
	NodeWatchStatusWatchingV1 NodeWatchStatusV1 = iota
	NodeWatchStatusAlreadyDownV1
	NodeWatchStatusResourceExhaustedV1
	NodeWatchStatusInvalidV1
	NodeWatchStatusStaleV1
	NodeWatchStatusShutdownV1
)

type NodeUnwatchStatusV1 uint8

const (
	NodeUnwatchStatusRemovedV1 NodeUnwatchStatusV1 = iota
	NodeUnwatchStatusTerminalWonV1
	NodeUnwatchStatusSuppressedV1
	NodeUnwatchStatusInvalidV1
	NodeUnwatchStatusStaleV1
	NodeUnwatchStatusShutdownV1
)

type RelationRuntimeConfigV1 struct {
	LinkPairs     uint32
	Monitors      uint32
	NodeWatches   uint32
	SystemCredits uint32
	LinkClaims    uint32
	RouteHeads    uint32
}

type relationSystemCellV1 struct {
	sequence atomic.Uint64
	credit   atomic.Uint64
}

type relationSystemRingV1 struct {
	enqueue    atomic.Uint64
	dequeue    atomic.Uint64
	cells      []relationSystemCellV1
	consumerMu sync.Mutex
}

type RelationActorV1 struct {
	Ref                runtimeabi.ActorRefV1
	Root               runtimeabi.ActorRelationsRootV1
	terminalReasonKind atomic.Uint32
	terminalReasonCode atomic.Int32
	links              [ActorRelationLinkLimitV1]atomic.Uint64
	monitors           [ActorRelationOwnedMonitorLimitV1]atomic.Uint64
	incoming           [ActorRelationIncomingMonitorLimitV1]atomic.Uint64
	watches            [ActorRelationNodeWatchLimitV1]atomic.Uint64
	ring               relationSystemRingV1
}

type RelationRuntimeV1 struct {
	pairs               []runtimeabi.LinkPairV1
	monitors            []runtimeabi.MonitorRecordV1
	nodeWatches         []runtimeabi.NodeWatchRecordV1
	credits             []runtimeabi.SystemCreditMetaV1
	events              []runtimeabi.SystemEventV1
	creditOwners        []atomic.Pointer[RelationActorV1]
	claims              []runtimeabi.LinkClaimV1
	routeHeads          []atomic.Uint64
	actors              []atomic.Pointer[RelationActorV1]
	sequence            atomic.Uint64
	relationCreditLimit uint32
	remoteLeaseSink     RemoteLeaseCleanupSinkV1
	remoteMonitorSink   RemoteMonitorControlSinkV1
}

type LinkResultV1 struct {
	Status LinkStatusV1
	Handle runtimeabi.RelationHandleV1
}

type MonitorResultV1 struct {
	Status MonitorStatusV1
	Handle runtimeabi.RelationHandleV1
}

type NodeWatchResultV1 struct {
	Status NodeWatchStatusV1
	Handle runtimeabi.RelationHandleV1
}

func NewRelationActorV1(
	ref runtimeabi.ActorRefV1,
	creationEpoch uint64,
	queueGeneration uint64,
) (*RelationActorV1, error) {
	return NewRelationActorIncarnationV1(ref, creationEpoch, queueGeneration, 1)
}

func NewRelationActorIncarnationV1(
	ref runtimeabi.ActorRefV1,
	creationEpoch uint64,
	queueGeneration uint64,
	admissionEpoch uint32,
) (*RelationActorV1, error) {
	if ref.RouteIndex != 0 || ref.ActorSlot == 0 ||
		ref.ActorSlot > runtimeabi.ActorStaticABIActorSlotCountV1 ||
		ref.Generation == 0 || creationEpoch == 0 || queueGeneration == 0 ||
		admissionEpoch == 0 {
		return nil, ErrActorRelationConfigV1
	}
	actor := &RelationActorV1{Ref: ref}
	actor.Root.ActorGeneration = ref.Generation
	actor.Root.SystemQueueGeneration = queueGeneration
	actor.Root.CreationEpoch = creationEpoch
	actor.Root.AdmissionWord.Store(uint64(admissionEpoch) << 32)
	actor.Root.RelationWaitEpoch.Store(1)
	actor.ring.cells = make([]relationSystemCellV1, ActorRelationSystemCreditLimitV1)
	for index := range actor.ring.cells {
		actor.ring.cells[index].sequence.Store(uint64(index))
	}
	return actor, nil
}

func NewRelationRuntimeV1() (*RelationRuntimeV1, error) {
	return NewRelationRuntimeForTestV1(DefaultRelationRuntimeConfigV1())
}

func DefaultRelationRuntimeConfigV1() RelationRuntimeConfigV1 {
	return RelationRuntimeConfigV1{
		LinkPairs:     runtimeabi.LinkPairCountV1,
		Monitors:      runtimeabi.MonitorRecordCountV1,
		NodeWatches:   runtimeabi.NodeWatchRecordCountV1,
		SystemCredits: runtimeabi.SystemEventCountV1,
		LinkClaims:    runtimeabi.LinkClaimCountV1,
		RouteHeads:    runtimeabi.ActorStaticABIMaxRemoteRoutesV1 + 1,
	}
}

func NewRelationRuntimeForTestV1(config RelationRuntimeConfigV1) (*RelationRuntimeV1, error) {
	if config.LinkPairs == 0 || config.LinkPairs > runtimeabi.LinkPairCountV1 ||
		config.Monitors == 0 || config.Monitors > runtimeabi.MonitorRecordCountV1 ||
		config.NodeWatches == 0 || config.NodeWatches > runtimeabi.NodeWatchRecordCountV1 ||
		config.SystemCredits == 0 || config.SystemCredits > runtimeabi.SystemEventCountV1 ||
		config.LinkClaims == 0 || config.LinkClaims > runtimeabi.LinkClaimCountV1 ||
		config.LinkClaims&(config.LinkClaims-1) != 0 || config.RouteHeads < 2 ||
		config.RouteHeads > runtimeabi.ActorStaticABIMaxRemoteRoutesV1+1 {
		return nil, ErrActorRelationConfigV1
	}
	result := &RelationRuntimeV1{
		pairs:        make([]runtimeabi.LinkPairV1, config.LinkPairs),
		monitors:     make([]runtimeabi.MonitorRecordV1, config.Monitors),
		nodeWatches:  make([]runtimeabi.NodeWatchRecordV1, config.NodeWatches),
		credits:      make([]runtimeabi.SystemCreditMetaV1, config.SystemCredits),
		events:       make([]runtimeabi.SystemEventV1, config.SystemCredits),
		creditOwners: make([]atomic.Pointer[RelationActorV1], config.SystemCredits),
		claims:       make([]runtimeabi.LinkClaimV1, config.LinkClaims),
		routeHeads:   make([]atomic.Uint64, config.RouteHeads),
		actors: make([]atomic.Pointer[RelationActorV1],
			runtimeabi.ActorStaticABIActorSlotCountV1+1),
		relationCreditLimit: config.SystemCredits,
	}
	if result.relationCreditLimit > 229_376 {
		result.relationCreditLimit = 229_376
	}
	for index := range result.pairs {
		control, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateFreeV1,
			runtimeabi.RelationKindLinkPairV1,
			1,
		)
		result.pairs[index].Control.Store(control)
	}
	for index := range result.monitors {
		control, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateFreeV1,
			runtimeabi.RelationKindMonitorV1,
			1,
		)
		result.monitors[index].Control.Store(control)
	}
	for index := range result.nodeWatches {
		control, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateFreeV1,
			runtimeabi.RelationKindNodeWatchV1,
			1,
		)
		result.nodeWatches[index].Control.Store(control)
	}
	for index := range result.credits {
		result.credits[index].Control.Store(uint64(1) << 32)
	}
	for index := range result.claims {
		result.claims[index].Control.Store(uint64(1) << 32)
	}
	return result, nil
}

// ReplaceRelationActorV1 publishes a new ActorSlot incarnation only after the
// old incarnation is CLOSED and all relation-owned resources are gone.
func (runtimeState *RelationRuntimeV1) ReplaceRelationActorV1(
	oldActor *RelationActorV1,
	newActor *RelationActorV1,
) error {
	if runtimeState == nil || oldActor == nil || newActor == nil ||
		oldActor.Ref.ActorSlot == 0 || oldActor.Ref.ActorSlot != newActor.Ref.ActorSlot ||
		oldActor.Ref.RouteIndex != 0 || newActor.Ref.RouteIndex != 0 ||
		oldActor.Ref.Generation == ^uint64(0) ||
		newActor.Ref.Generation <= oldActor.Ref.Generation ||
		newActor.Root.CreationEpoch <= oldActor.Root.CreationEpoch ||
		!relationActorClosedAndEmptyV1(oldActor) {
		return ErrActorRelationConfigV1
	}
	oldAdmission := oldActor.Root.AdmissionWord.Load()
	newAdmission := newActor.Root.AdmissionWord.Load()
	if newActor.Root.ActorGeneration != newActor.Ref.Generation ||
		newAdmission&0x3 != 0 || (newAdmission>>2)&relationCreatorLimitV1 != 0 ||
		uint32(oldAdmission>>32) == ^uint32(0) ||
		uint32(newAdmission>>32) != uint32(oldAdmission>>32)+1 {
		return ErrActorRelationConfigV1
	}
	entry := &runtimeState.actors[oldActor.Ref.ActorSlot]
	if !entry.CompareAndSwap(oldActor, newActor) {
		return ErrActorRelationCorruptV1
	}
	return nil
}

func (actor *RelationActorV1) SetTrapExitV1(enabled bool) bool {
	if actor == nil {
		return false
	}
	var next uint64
	if enabled {
		next = 1
	}
	return actor.Root.TrapExitWord.Swap(next) == 1
}

func (runtimeState *RelationRuntimeV1) LinkV1(
	left *RelationActorV1,
	right *RelationActorV1,
) (LinkResultV1, error) {
	if runtimeState == nil || left == nil || right == nil || left == right || left.Ref == right.Ref {
		return LinkResultV1{Status: LinkStatusInvalidV1}, nil
	}
	if left.Ref.RouteIndex != 0 || right.Ref.RouteIndex != 0 {
		return LinkResultV1{Status: LinkStatusRemoteTargetV1}, nil
	}
	if !runtimeState.registerActorV1(left) || !runtimeState.registerActorV1(right) {
		return LinkResultV1{}, ErrActorRelationCorruptV1
	}
	first, second := orderRelationActorsV1(left, right)
	if status := acquireRelationAdmissionV1(first); status != LinkStatusLinkedV1 {
		return LinkResultV1{Status: status}, nil
	}
	defer releaseRelationAdmissionV1(first)
	if status := acquireRelationAdmissionV1(second); status != LinkStatusLinkedV1 {
		return LinkResultV1{Status: status}, nil
	}
	defer releaseRelationAdmissionV1(second)

	pairIndex, pair, generation, ok := runtimeState.reservePairV1()
	if !ok {
		return LinkResultV1{Status: LinkStatusResourceExhaustedV1}, nil
	}
	handle, _ := runtimeabi.EncodeRelationHandleV1(
		pairIndex,
		runtimeabi.RelationKindLinkPairV1,
		generation,
	)
	claimIndex, claimGeneration, existing, claimStatus, err :=
		runtimeState.claimLinkKeyV1(left.Ref, right.Ref, handle)
	if err != nil {
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{}, err
	}
	if claimStatus == LinkStatusAlreadyLinkedV1 {
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{Status: claimStatus, Handle: existing}, nil
	}
	if claimStatus == LinkStatusResourceExhaustedV1 {
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{Status: claimStatus}, nil
	}
	rollbackClaim := true
	defer func() {
		if rollbackClaim {
			runtimeState.tombstoneClaimV1(claimIndex, claimGeneration, handle)
		}
	}()

	leftCount := reserveRelationCountV1(
		&left.Root,
		relationLinkCountShiftV1,
		6,
		ActorRelationLinkLimitV1,
	)
	rightCount := leftCount && reserveRelationCountV1(
		&right.Root,
		relationLinkCountShiftV1,
		6,
		ActorRelationLinkLimitV1,
	)
	if !rightCount {
		if leftCount {
			releaseRelationCountV1(&left.Root, relationLinkCountShiftV1, 6)
		}
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{Status: LinkStatusResourceExhaustedV1}, nil
	}
	leftCredit, ok := runtimeState.reserveCreditV1(left)
	if !ok {
		releaseRelationCountV1(&left.Root, relationLinkCountShiftV1, 6)
		releaseRelationCountV1(&right.Root, relationLinkCountShiftV1, 6)
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{Status: LinkStatusResourceExhaustedV1}, nil
	}
	rightCredit, ok := runtimeState.reserveCreditV1(right)
	if !ok {
		runtimeState.cancelCreditV1(leftCredit)
		releaseRelationCountV1(&left.Root, relationLinkCountShiftV1, 6)
		releaseRelationCountV1(&right.Root, relationLinkCountShiftV1, 6)
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{Status: LinkStatusResourceExhaustedV1}, nil
	}
	leftSlot, ok := insertRelationIndexV1(left.links[:], handle)
	if !ok {
		runtimeState.cancelCreditV1(rightCredit)
		runtimeState.cancelCreditV1(leftCredit)
		releaseRelationCountV1(&left.Root, relationLinkCountShiftV1, 6)
		releaseRelationCountV1(&right.Root, relationLinkCountShiftV1, 6)
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{}, ErrActorRelationCorruptV1
	}
	rightSlot, ok := insertRelationIndexV1(right.links[:], handle)
	if !ok {
		removeRelationIndexV1(left.links[:], leftSlot, handle)
		runtimeState.cancelCreditV1(rightCredit)
		runtimeState.cancelCreditV1(leftCredit)
		releaseRelationCountV1(&left.Root, relationLinkCountShiftV1, 6)
		releaseRelationCountV1(&right.Root, relationLinkCountShiftV1, 6)
		runtimeState.rollbackReservedPairV1(pair, generation)
		return LinkResultV1{}, ErrActorRelationCorruptV1
	}
	pair.PairSequence = runtimeState.nextSequenceV1()
	pair.LeftRef = left.Ref
	pair.RightRef = right.Ref
	pair.LeftCreationEpoch = left.Root.CreationEpoch
	pair.RightCreationEpoch = right.Root.CreationEpoch
	pair.LeftCredit = leftCredit
	pair.RightCredit = rightCredit
	pair.ClaimBucket = claimIndex
	pair.ClaimGeneration = claimGeneration
	pair.LeftIndexSlot = leftSlot
	pair.RightIndexSlot = rightSlot
	from, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateReservingV1,
		runtimeabi.RelationKindLinkPairV1,
		generation,
	)
	to, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindLinkPairV1,
		generation,
	)
	if !pair.Control.CompareAndSwap(from, to) {
		return LinkResultV1{}, ErrActorRelationCorruptV1
	}
	if !runtimeState.publishClaimV1(claimIndex, claimGeneration) {
		return LinkResultV1{}, ErrActorRelationCorruptV1
	}
	rollbackClaim = false
	return LinkResultV1{Status: LinkStatusLinkedV1, Handle: handle}, nil
}

func (runtimeState *RelationRuntimeV1) UnlinkV1(
	left *RelationActorV1,
	right *RelationActorV1,
) (UnlinkStatusV1, error) {
	if runtimeState == nil || left == nil || right == nil || left == right || left.Ref == right.Ref {
		return UnlinkStatusInvalidV1, nil
	}
	if left.Ref.RouteIndex != 0 || right.Ref.RouteIndex != 0 {
		return UnlinkStatusRemoteTargetV1, nil
	}
	claimIndex, claimGeneration, handle, found, err :=
		runtimeState.findLinkClaimV1(left.Ref, right.Ref)
	if err != nil {
		return 0, err
	}
	if !found {
		return UnlinkStatusNotLinkedV1, nil
	}
	pair, generation, ok := runtimeState.pairForHandleV1(handle)
	if !ok {
		return UnlinkStatusStaleV1, nil
	}
	active, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindLinkPairV1,
		generation,
	)
	canceling, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateCancelingV1,
		runtimeabi.RelationKindLinkPairV1,
		generation,
	)
	if !pair.Control.CompareAndSwap(active, canceling) {
		state, _, _, valid := runtimeabi.DecodeRelationControlV1(pair.Control.Load())
		if !valid {
			return 0, ErrActorRelationCorruptV1
		}
		if state >= runtimeabi.RelationStateTerminalClaimedV1 &&
			state <= runtimeabi.RelationStateTerminalReadyV1 {
			return UnlinkStatusTerminalWonV1, nil
		}
		return UnlinkStatusNotLinkedV1, nil
	}
	if err := runtimeState.detachPairV1(pair, handle, left, right); err != nil {
		return 0, err
	}
	runtimeState.cancelCreditV1(pair.LeftCredit)
	runtimeState.cancelCreditV1(pair.RightCredit)
	runtimeState.tombstoneClaimV1(claimIndex, claimGeneration, handle)
	if err := closeRelationRecordV1(
		&pair.Control,
		runtimeabi.RelationKindLinkPairV1,
		generation,
		runtimeabi.RelationStateCancelingV1,
	); err != nil {
		return 0, err
	}
	scrubLinkPairV1(pair)
	initializeClosedPairControlV1(pair, generation)
	return UnlinkStatusUnlinkedV1, nil
}

func (runtimeState *RelationRuntimeV1) MonitorV1(
	owner *RelationActorV1,
	subject *RelationActorV1,
) (MonitorResultV1, error) {
	if runtimeState == nil || owner == nil || subject == nil ||
		owner == subject || owner.Ref == subject.Ref {
		return MonitorResultV1{Status: MonitorStatusInvalidV1}, nil
	}
	if owner.Ref.RouteIndex != 0 || subject.Ref.RouteIndex != 0 {
		return MonitorResultV1{Status: MonitorStatusRemoteTargetV1}, nil
	}
	if !runtimeState.registerActorV1(owner) || !runtimeState.registerActorV1(subject) {
		return MonitorResultV1{}, ErrActorRelationCorruptV1
	}
	first, second := orderRelationActorsV1(owner, subject)
	if status := acquireRelationAdmissionV1(first); status != LinkStatusLinkedV1 {
		if first == subject {
			return runtimeState.monitorClosedSubjectV1(owner, subject, status)
		}
		return MonitorResultV1{Status: monitorStatusFromAdmissionV1(status)}, nil
	}
	defer releaseRelationAdmissionV1(first)
	if status := acquireRelationAdmissionV1(second); status != LinkStatusLinkedV1 {
		if second == subject {
			return runtimeState.monitorClosedSubjectV1(owner, subject, status)
		}
		return MonitorResultV1{Status: monitorStatusFromAdmissionV1(status)}, nil
	}
	defer releaseRelationAdmissionV1(second)
	return runtimeState.monitorActiveSubjectV1(owner, subject)
}

func (runtimeState *RelationRuntimeV1) monitorActiveSubjectV1(
	owner *RelationActorV1,
	subject *RelationActorV1,
) (MonitorResultV1, error) {
	index, record, generation, ok := runtimeState.reserveMonitorV1()
	if !ok {
		return MonitorResultV1{Status: MonitorStatusResourceExhaustedV1}, nil
	}
	handle, _ := runtimeabi.EncodeRelationHandleV1(
		index,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	ownerCount := reserveRelationCountV1(
		&owner.Root,
		relationOwnedMonitorCountShiftV1,
		8,
		ActorRelationOwnedMonitorLimitV1,
	)
	subjectCount := ownerCount && reserveRelationCountV1(
		&subject.Root,
		relationIncomingMonitorCountShiftV1,
		10,
		ActorRelationIncomingMonitorLimitV1,
	)
	if !subjectCount {
		if ownerCount {
			releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		}
		runtimeState.rollbackReservedMonitorV1(record, generation)
		return MonitorResultV1{Status: MonitorStatusResourceExhaustedV1}, nil
	}
	credit, ok := runtimeState.reserveCreditV1(owner)
	if !ok {
		releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
		runtimeState.rollbackReservedMonitorV1(record, generation)
		return MonitorResultV1{Status: MonitorStatusResourceExhaustedV1}, nil
	}
	ownerSlot, ownerOK := insertRelationIndexV1(owner.monitors[:], handle)
	subjectSlot, subjectOK := insertRelationIndexV1(subject.incoming[:], handle)
	if !ownerOK || !subjectOK {
		if ownerOK {
			removeRelationIndexV1(owner.monitors[:], ownerSlot, handle)
		}
		if subjectOK {
			removeRelationIndexV1(subject.incoming[:], subjectSlot, handle)
		}
		runtimeState.cancelCreditV1(credit)
		releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
		runtimeState.rollbackReservedMonitorV1(record, generation)
		return MonitorResultV1{}, ErrActorRelationCorruptV1
	}
	fillMonitorRecordV1(
		record,
		runtimeState.nextSequenceV1(),
		owner,
		subject,
		credit,
		ownerSlot,
		subjectSlot,
	)
	if err := publishReservedMonitorV1(record, generation); err != nil {
		return MonitorResultV1{}, err
	}
	return MonitorResultV1{Status: MonitorStatusMonitoringV1, Handle: handle}, nil
}

func (runtimeState *RelationRuntimeV1) monitorClosedSubjectV1(
	owner *RelationActorV1,
	subject *RelationActorV1,
	status LinkStatusV1,
) (MonitorResultV1, error) {
	if status == LinkStatusStaleV1 {
		return MonitorResultV1{Status: MonitorStatusStaleV1}, nil
	}
	if status != LinkStatusTargetExitedV1 || owner.Root.ActorGeneration != owner.Ref.Generation {
		return MonitorResultV1{Status: monitorStatusFromAdmissionV1(status)}, nil
	}
	if ownerStatus := acquireRelationAdmissionV1(owner); ownerStatus != LinkStatusLinkedV1 {
		return MonitorResultV1{Status: monitorStatusFromAdmissionV1(ownerStatus)}, nil
	}
	defer releaseRelationAdmissionV1(owner)
	index, record, generation, ok := runtimeState.reserveMonitorV1()
	if !ok || !reserveRelationCountV1(
		&owner.Root,
		relationOwnedMonitorCountShiftV1,
		8,
		ActorRelationOwnedMonitorLimitV1,
	) {
		if ok {
			runtimeState.rollbackReservedMonitorV1(record, generation)
		}
		return MonitorResultV1{Status: MonitorStatusResourceExhaustedV1}, nil
	}
	handle, _ := runtimeabi.EncodeRelationHandleV1(
		index,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	credit, ok := runtimeState.reserveCreditV1(owner)
	if !ok {
		releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		runtimeState.rollbackReservedMonitorV1(record, generation)
		return MonitorResultV1{Status: MonitorStatusResourceExhaustedV1}, nil
	}
	ownerSlot, ok := insertRelationIndexV1(owner.monitors[:], handle)
	if !ok {
		return MonitorResultV1{}, ErrActorRelationCorruptV1
	}
	fillMonitorRecordV1(
		record,
		runtimeState.nextSequenceV1(),
		owner,
		subject,
		credit,
		ownerSlot,
		runtimeabi.RelationIndexNoneV1,
	)
	if err := publishReservedMonitorV1(record, generation); err != nil {
		return MonitorResultV1{}, err
	}
	reason := runtimeabi.ExitReasonKindV1(subject.terminalReasonKind.Load())
	code := subject.terminalReasonCode.Load()
	if !validExitReasonForRelationV1(reason, code) {
		return MonitorResultV1{}, ErrActorRelationCorruptV1
	}
	if err := runtimeState.terminalizeMonitorV1(
		record,
		handle,
		subject,
		reason,
		code,
	); err != nil {
		return MonitorResultV1{}, err
	}
	return MonitorResultV1{Status: MonitorStatusTargetExitedV1, Handle: handle}, nil
}

func (runtimeState *RelationRuntimeV1) DemonitorV1(
	owner *RelationActorV1,
	handle runtimeabi.RelationHandleV1,
	flush bool,
) (DemonitorStatusV1, error) {
	if runtimeState == nil || owner == nil {
		return DemonitorStatusInvalidV1, nil
	}
	index, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	if !ok || kind != runtimeabi.RelationKindMonitorV1 {
		return DemonitorStatusInvalidV1, nil
	}
	if index >= uint32(len(runtimeState.monitors)) {
		return DemonitorStatusStaleV1, nil
	}
	record := &runtimeState.monitors[index]
	for attempt := 0; attempt < relationProgressLimitV1; attempt++ {
		word := record.Control.Load()
		state, actualKind, actualGeneration, valid := runtimeabi.DecodeRelationControlV1(word)
		if !valid || actualKind != kind {
			return 0, ErrActorRelationCorruptV1
		}
		if actualGeneration != generation {
			return DemonitorStatusStaleV1, nil
		}
		switch state {
		case runtimeabi.RelationStateReservingV1:
			if record.OwnerRef == owner.Ref && record.SubjectRef.RouteIndex != 0 &&
				record.RemoteMonitorToken == [32]byte{} && runtimeState.remoteMonitorSink != nil {
				return runtimeState.remoteMonitorSink.CancelRemoteMonitorReservingV1(
					owner,
					handle,
					record,
				)
			}
			return DemonitorStatusStaleV1, nil
		case runtimeabi.RelationStateActiveV1:
			if !containsRelationIndexV1(owner.monitors[:], handle) {
				return DemonitorStatusNotFoundV1, nil
			}
			canceling, _ := runtimeabi.EncodeRelationControlV1(
				runtimeabi.RelationStateCancelingV1,
				runtimeabi.RelationKindMonitorV1,
				generation,
			)
			if !record.Control.CompareAndSwap(word, canceling) {
				continue
			}
			if record.OwnerRef != owner.Ref {
				return 0, ErrActorRelationCorruptV1
			}
			if err := runtimeState.cancelMonitorRecordV1(record, handle, owner); err != nil {
				return 0, err
			}
			return DemonitorStatusRemovedV1, nil
		case runtimeabi.RelationStateTerminalClaimedV1:
			creditOwner := runtimeState.creditOwnerV1(
				loadSystemCreditHandleV1(&record.ReservedCredit),
			)
			if creditOwner != owner {
				return DemonitorStatusStaleV1, nil
			}
			runtime.Gosched()
			continue
		case runtimeabi.RelationStateTerminalReadyV1:
			creditOwner := runtimeState.creditOwnerV1(
				loadSystemCreditHandleV1(&record.ReservedCredit),
			)
			if creditOwner != owner {
				return DemonitorStatusStaleV1, nil
			}
			if !flush {
				return DemonitorStatusTerminalWonV1, nil
			}
			if runtimeState.suppressCreditV1(
				loadSystemCreditHandleV1(&record.ReservedCredit),
			) {
				return DemonitorStatusSuppressedV1, nil
			}
			return DemonitorStatusTerminalWonV1, nil
		case runtimeabi.RelationStateCancelingV1:
			return DemonitorStatusNotFoundV1, nil
		default:
			return DemonitorStatusStaleV1, nil
		}
	}
	return 0, ErrActorRelationProgressV1
}

// WatchNodeV1 installs one completion-owner node watch. The caller supplies
// the mirror's immutable state: downReason is zero for LIVE/DRAINING and 1..8
// for an already terminal identity.
func (runtimeState *RelationRuntimeV1) WatchNodeV1(
	owner *RelationActorV1,
	identity runtimeabi.NodeIdentityV1,
	downReason uint32,
) (NodeWatchResultV1, error) {
	if runtimeState == nil || owner == nil ||
		!runtimeState.validNodeIdentityV1(identity) || downReason > 8 {
		return NodeWatchResultV1{Status: NodeWatchStatusInvalidV1}, nil
	}
	if !runtimeState.registerActorV1(owner) {
		return NodeWatchResultV1{}, ErrActorRelationCorruptV1
	}
	if acquireRelationAdmissionV1(owner) != LinkStatusLinkedV1 {
		return NodeWatchResultV1{Status: NodeWatchStatusShutdownV1}, nil
	}
	defer releaseRelationAdmissionV1(owner)
	index, record, generation, ok := runtimeState.reserveNodeWatchV1()
	if !ok {
		return NodeWatchResultV1{Status: NodeWatchStatusResourceExhaustedV1}, nil
	}
	handle, _ := runtimeabi.EncodeRelationHandleV1(
		index,
		runtimeabi.RelationKindNodeWatchV1,
		generation,
	)
	if !reserveRelationCountV1(
		&owner.Root,
		relationNodeWatchCountShiftV1,
		6,
		ActorRelationNodeWatchLimitV1,
	) {
		runtimeState.rollbackReservedNodeWatchV1(record, generation)
		return NodeWatchResultV1{Status: NodeWatchStatusResourceExhaustedV1}, nil
	}
	credit, ok := runtimeState.reserveCreditV1(owner)
	if !ok {
		releaseRelationCountV1(&owner.Root, relationNodeWatchCountShiftV1, 6)
		runtimeState.rollbackReservedNodeWatchV1(record, generation)
		return NodeWatchResultV1{Status: NodeWatchStatusResourceExhaustedV1}, nil
	}
	ownerSlot, ok := insertRelationIndexV1(owner.watches[:], handle)
	if !ok {
		runtimeState.cancelCreditV1(credit)
		releaseRelationCountV1(&owner.Root, relationNodeWatchCountShiftV1, 6)
		runtimeState.rollbackReservedNodeWatchV1(record, generation)
		return NodeWatchResultV1{}, ErrActorRelationCorruptV1
	}
	record.RelationSequence = runtimeState.nextSequenceV1()
	record.OwnerRef = owner.Ref
	record.NodeIdentity = identity
	record.OwnerCreationEpoch = owner.Root.CreationEpoch
	storeSystemCreditHandleV1(&record.ReservedCredit, credit)
	record.OwnerIndexSlot = ownerSlot
	if downReason == 0 {
		head := runtimeabi.RelationHandleV1(
			runtimeState.routeHeads[identity.RouteIndex].Load(),
		)
		record.RouteNext = head
		if head != 0 {
			next, _, valid := runtimeState.nodeWatchForHandleV1(head)
			if !valid || next.NodeIdentity != identity || next.RoutePrev != 0 {
				return NodeWatchResultV1{}, ErrActorRelationCorruptV1
			}
			next.RoutePrev = handle
		}
	}
	if err := publishReservedNodeWatchV1(record, generation); err != nil {
		return NodeWatchResultV1{}, err
	}
	if downReason == 0 {
		runtimeState.routeHeads[identity.RouteIndex].Store(uint64(handle))
		return NodeWatchResultV1{Status: NodeWatchStatusWatchingV1, Handle: handle}, nil
	}
	if err := runtimeState.terminalizeDetachedNodeWatchV1(
		record,
		handle,
		owner,
		downReason,
		runtimeState.nextSequenceV1(),
	); err != nil {
		return NodeWatchResultV1{}, err
	}
	return NodeWatchResultV1{Status: NodeWatchStatusAlreadyDownV1, Handle: handle}, nil
}

func (runtimeState *RelationRuntimeV1) UnwatchNodeV1(
	owner *RelationActorV1,
	handle runtimeabi.RelationHandleV1,
	flush bool,
) (NodeUnwatchStatusV1, error) {
	if runtimeState == nil || owner == nil {
		return NodeUnwatchStatusInvalidV1, nil
	}
	index, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	if !ok || kind != runtimeabi.RelationKindNodeWatchV1 {
		return NodeUnwatchStatusInvalidV1, nil
	}
	if index >= uint32(len(runtimeState.nodeWatches)) {
		return NodeUnwatchStatusStaleV1, nil
	}
	record := &runtimeState.nodeWatches[index]
	for attempt := 0; attempt < relationProgressLimitV1; attempt++ {
		word := record.Control.Load()
		state, actualKind, actualGeneration, valid := runtimeabi.DecodeRelationControlV1(word)
		if !valid || actualKind != kind {
			return 0, ErrActorRelationCorruptV1
		}
		if actualGeneration != generation {
			return NodeUnwatchStatusStaleV1, nil
		}
		if record.OwnerRef != owner.Ref {
			return NodeUnwatchStatusInvalidV1, nil
		}
		switch state {
		case runtimeabi.RelationStateActiveV1:
			canceling, _ := runtimeabi.EncodeRelationControlV1(
				runtimeabi.RelationStateCancelingV1,
				runtimeabi.RelationKindNodeWatchV1,
				generation,
			)
			if !record.Control.CompareAndSwap(word, canceling) {
				continue
			}
			if err := runtimeState.unlinkNodeWatchRouteV1(record, handle); err != nil {
				return 0, err
			}
			if !removeRelationIndexV1(owner.watches[:], record.OwnerIndexSlot, handle) {
				return 0, ErrActorRelationCorruptV1
			}
			releaseRelationCountV1(&owner.Root, relationNodeWatchCountShiftV1, 6)
			runtimeState.cancelCreditV1(loadSystemCreditHandleV1(&record.ReservedCredit))
			if err := closeRelationRecordV1(
				&record.Control,
				runtimeabi.RelationKindNodeWatchV1,
				generation,
				runtimeabi.RelationStateCancelingV1,
			); err != nil {
				return 0, err
			}
			scrubNodeWatchRecordV1(record)
			initializeClosedNodeWatchControlV1(record, generation)
			return NodeUnwatchStatusRemovedV1, nil
		case runtimeabi.RelationStateTerminalClaimedV1:
			runtime.Gosched()
			continue
		case runtimeabi.RelationStateTerminalReadyV1:
			if flush && runtimeState.suppressCreditV1(
				loadSystemCreditHandleV1(&record.ReservedCredit),
			) {
				return NodeUnwatchStatusSuppressedV1, nil
			}
			return NodeUnwatchStatusTerminalWonV1, nil
		case runtimeabi.RelationStateCancelingV1:
			return NodeUnwatchStatusRemovedV1, nil
		default:
			return NodeUnwatchStatusStaleV1, nil
		}
	}
	return 0, ErrActorRelationProgressV1
}

// PublishNodeDownV1 is the single application completion-owner fanout step.
func (runtimeState *RelationRuntimeV1) PublishNodeDownV1(
	identity runtimeabi.NodeIdentityV1,
	reason uint32,
) error {
	if runtimeState == nil || !runtimeState.validNodeIdentityV1(identity) ||
		reason == 0 || reason > 8 {
		return ErrActorRelationConfigV1
	}
	handle := runtimeabi.RelationHandleV1(
		runtimeState.routeHeads[identity.RouteIndex].Swap(0),
	)
	var previous runtimeabi.RelationHandleV1
	for visited := 0; handle != 0; visited++ {
		if visited >= len(runtimeState.nodeWatches) {
			return ErrActorRelationCorruptV1
		}
		record, _, ok := runtimeState.nodeWatchForHandleV1(handle)
		if !ok || record.NodeIdentity != identity || record.RoutePrev != previous {
			return ErrActorRelationCorruptV1
		}
		next := record.RouteNext
		record.RoutePrev = 0
		record.RouteNext = 0
		owner := runtimeState.creditOwnerV1(
			loadSystemCreditHandleV1(&record.ReservedCredit),
		)
		if owner == nil {
			return ErrActorRelationCorruptV1
		}
		if err := runtimeState.terminalizeDetachedNodeWatchV1(
			record,
			handle,
			owner,
			reason,
			runtimeState.nextSequenceV1(),
		); err != nil {
			return err
		}
		previous = handle
		handle = next
	}
	return nil
}

func (runtimeState *RelationRuntimeV1) ExitActorV1(
	actor *RelationActorV1,
	reason runtimeabi.ExitReasonKindV1,
	code int32,
) error {
	if runtimeState == nil || actor == nil || !validExitReasonForRelationV1(reason, code) {
		return ErrActorRelationConfigV1
	}
	if !runtimeState.registerActorV1(actor) {
		return ErrActorRelationCorruptV1
	}
	actor.terminalReasonCode.Store(code)
	actor.terminalReasonKind.Store(uint32(reason))
	if err := closeRelationAdmissionV1(actor); err != nil {
		return err
	}
	if actor.Root.RemoteLeaseRoot.Load() != 0 {
		if runtimeState.remoteLeaseSink == nil {
			return ErrActorRelationCorruptV1
		}
		if err := runtimeState.remoteLeaseSink.CloseRemoteLeaseRootV1(actor); err != nil {
			return err
		}
	}
	for index := range actor.links {
		handle := runtimeabi.RelationHandleV1(actor.links[index].Load())
		if handle == 0 {
			continue
		}
		pair, generation, ok := runtimeState.pairForHandleV1(handle)
		if !ok {
			return ErrActorRelationCorruptV1
		}
		active, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateActiveV1,
			runtimeabi.RelationKindLinkPairV1,
			generation,
		)
		claimed, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateTerminalClaimedV1,
			runtimeabi.RelationKindLinkPairV1,
			generation,
		)
		if !pair.Control.CompareAndSwap(active, claimed) {
			if err := waitRelationIndexRemovalV1(&actor.links[index], handle); err != nil {
				return err
			}
			continue
		}
		peer, peerCredit, subjectCredit, err := runtimeState.pairPeerV1(pair, actor)
		if err != nil {
			return err
		}
		if err := runtimeState.detachPairV1(pair, handle, actor, peer); err != nil {
			return err
		}
		runtimeState.cancelCreditV1(subjectCredit)
		pair.TerminalSubject = actor.Ref
		pair.TerminalReasonKind = uint32(reason)
		pair.TerminalReasonCode = code
		eventKind := runtimeabi.SystemEventInternalTerminalIntentV1
		flags := runtimeabi.SystemEventFlagInternalV1
		if peer.Root.TrapExitWord.Load() == 1 {
			eventKind = runtimeabi.SystemEventExitV1
			flags = runtimeabi.SystemEventFlagTrappedV1
		}
		event := runtimeabi.SystemEventV1{
			CreditHandle: peerCredit,
			Kind:         uint32(eventKind), Flags: flags,
			RelationHandle: handle, SubjectRef: actor.Ref,
			ReasonKind: uint32(reason), ReasonCode: code,
		}
		if err := runtimeState.publishTerminalEventV1(
			pair.Control.Load(), &pair.Control, event,
		); err != nil {
			return err
		}
	}
	for index := range actor.incoming {
		handle := runtimeabi.RelationHandleV1(actor.incoming[index].Load())
		if handle == 0 {
			continue
		}
		record, _, ok := runtimeState.monitorForHandleV1(handle)
		if !ok {
			return ErrActorRelationCorruptV1
		}
		if err := runtimeState.terminalizeMonitorV1(
			record,
			handle,
			actor,
			reason,
			code,
		); err != nil {
			return err
		}
		if err := waitRelationIndexRemovalV1(&actor.incoming[index], handle); err != nil {
			return err
		}
	}
	for index := range actor.monitors {
		handle := runtimeabi.RelationHandleV1(actor.monitors[index].Load())
		if handle == 0 {
			continue
		}
		status, err := runtimeState.DemonitorV1(actor, handle, true)
		if err != nil {
			return err
		}
		if status != DemonitorStatusRemovedV1 && status != DemonitorStatusSuppressedV1 &&
			status != DemonitorStatusStaleV1 {
			return ErrActorRelationCorruptV1
		}
	}
	for index := range actor.watches {
		handle := runtimeabi.RelationHandleV1(actor.watches[index].Load())
		if handle == 0 {
			continue
		}
		status, err := runtimeState.UnwatchNodeV1(actor, handle, true)
		if err != nil {
			return err
		}
		if status != NodeUnwatchStatusRemovedV1 &&
			status != NodeUnwatchStatusSuppressedV1 &&
			status != NodeUnwatchStatusStaleV1 {
			return ErrActorRelationCorruptV1
		}
	}
	for {
		_, present, err := runtimeState.ReceiveSystemEventV1(actor)
		if err != nil {
			return err
		}
		if !present && actor.Root.SystemCreditWord.Load() == 0 {
			break
		}
	}
	return finishRelationActorCloseV1(actor)
}

func (runtimeState *RelationRuntimeV1) ReceiveSystemEventV1(
	actor *RelationActorV1,
) (runtimeabi.SystemEventV1, bool, error) {
	if runtimeState == nil || actor == nil {
		return runtimeabi.SystemEventV1{}, false, ErrActorRelationConfigV1
	}
	actor.ring.consumerMu.Lock()
	defer actor.ring.consumerMu.Unlock()
	for {
		position := actor.ring.dequeue.Load()
		cell := &actor.ring.cells[position&(ActorRelationSystemCreditLimitV1-1)]
		if cell.sequence.Load() != position+1 {
			return runtimeabi.SystemEventV1{}, false, nil
		}
		handle := runtimeabi.SystemCreditHandleV1(cell.credit.Swap(0))
		cell.sequence.Store(position + ActorRelationSystemCreditLimitV1)
		actor.ring.dequeue.Store(position + 1)
		creditIndex, generation, ok := runtimeabi.DecodeSystemCreditHandleV1(handle)
		if !ok || creditIndex >= uint32(len(runtimeState.credits)) {
			return runtimeabi.SystemEventV1{}, false, ErrActorRelationCorruptV1
		}
		credit := &runtimeState.credits[creditIndex]
		queued := encodeSystemCreditControlV1(runtimeabi.SystemCreditStateQueuedV1, generation)
		suppressed := encodeSystemCreditControlV1(
			runtimeabi.SystemCreditStateSuppressedV1,
			generation,
		)
		consuming := encodeSystemCreditControlV1(
			runtimeabi.SystemCreditStateConsumingV1,
			generation,
		)
		wasSuppressed := false
		if !credit.Control.CompareAndSwap(queued, consuming) {
			if !credit.Control.CompareAndSwap(suppressed, consuming) {
				return runtimeabi.SystemEventV1{}, false, ErrActorRelationCorruptV1
			}
			wasSuppressed = true
		}
		event := runtimeState.events[creditIndex]
		if err := runtimeabi.ValidateSystemEventV1(event); err != nil {
			return runtimeabi.SystemEventV1{}, false, err
		}
		if err := runtimeState.closeTerminalRelationV1(event.RelationHandle); err != nil {
			return runtimeabi.SystemEventV1{}, false, err
		}
		if event.Kind == uint32(runtimeabi.SystemEventDownV1) &&
			event.Flags&runtimeabi.SystemEventFlagRemoteV1 != 0 &&
			runtimeState.remoteMonitorSink != nil {
			if err := runtimeState.remoteMonitorSink.RemoteMonitorEventConsumedV1(
				event.RelationHandle,
			); err != nil {
				return runtimeabi.SystemEventV1{}, false, err
			}
		}
		if !releaseSystemQueuedCountV1(&actor.Root) {
			return runtimeabi.SystemEventV1{}, false, ErrActorRelationCorruptV1
		}
		runtimeState.releaseCreditV1(creditIndex, generation)
		if wasSuppressed || event.Kind == uint32(runtimeabi.SystemEventInternalTerminalIntentV1) {
			continue
		}
		return event, true, nil
	}
}

const (
	relationLinkCountShiftV1            = 0
	relationOwnedMonitorCountShiftV1    = 6
	relationIncomingMonitorCountShiftV1 = 14
	relationNodeWatchCountShiftV1       = 24
)

func orderRelationActorsV1(left, right *RelationActorV1) (*RelationActorV1, *RelationActorV1) {
	if actorRefLessV1(left.Ref, right.Ref) {
		return left, right
	}
	return right, left
}

func actorRefLessV1(left, right runtimeabi.ActorRefV1) bool {
	if left.RouteIndex != right.RouteIndex {
		return left.RouteIndex < right.RouteIndex
	}
	if left.ActorSlot != right.ActorSlot {
		return left.ActorSlot < right.ActorSlot
	}
	return left.Generation < right.Generation
}

func acquireRelationAdmissionV1(actor *RelationActorV1) LinkStatusV1 {
	if actor.Root.ActorGeneration != actor.Ref.Generation {
		return LinkStatusStaleV1
	}
	for {
		word := actor.Root.AdmissionWord.Load()
		state := word & 0x3
		creators := (word >> 2) & relationCreatorLimitV1
		if state != 0 {
			return LinkStatusTargetExitedV1
		}
		if creators == relationCreatorLimitV1 {
			return LinkStatusResourceExhaustedV1
		}
		if actor.Root.AdmissionWord.CompareAndSwap(word, word+4) {
			if actor.Root.ActorGeneration != actor.Ref.Generation {
				releaseRelationAdmissionV1(actor)
				return LinkStatusStaleV1
			}
			return LinkStatusLinkedV1
		}
	}
}

func releaseRelationAdmissionV1(actor *RelationActorV1) {
	for {
		word := actor.Root.AdmissionWord.Load()
		if (word>>2)&relationCreatorLimitV1 == 0 {
			panic(ErrActorRelationCorruptV1)
		}
		if actor.Root.AdmissionWord.CompareAndSwap(word, word-4) {
			if word&0x3 == 1 && (word>>2)&relationCreatorLimitV1 == 1 {
				actor.Root.RelationWaitEpoch.Add(1)
			}
			return
		}
	}
}

func closeRelationAdmissionV1(actor *RelationActorV1) error {
	for {
		word := actor.Root.AdmissionWord.Load()
		switch word & 0x3 {
		case 0:
			if actor.Root.AdmissionWord.CompareAndSwap(word, word|1) {
				continue
			}
		case 1:
			if (word>>2)&relationCreatorLimitV1 == 0 {
				return nil
			}
			runtime.Gosched()
		case 2:
			return nil
		default:
			return ErrActorRelationCorruptV1
		}
	}
}

func finishRelationActorCloseV1(actor *RelationActorV1) error {
	if actor.Root.RelationCountWord.Load() != 0 ||
		actor.Root.SystemCreditWord.Load() != 0 ||
		actor.Root.RemoteLeaseRoot.Load() != 0 {
		return ErrActorRelationCorruptV1
	}
	for index := range actor.links {
		if actor.links[index].Load() != 0 {
			return ErrActorRelationCorruptV1
		}
	}
	for index := range actor.monitors {
		if actor.monitors[index].Load() != 0 {
			return ErrActorRelationCorruptV1
		}
	}
	for index := range actor.incoming {
		if actor.incoming[index].Load() != 0 {
			return ErrActorRelationCorruptV1
		}
	}
	for index := range actor.watches {
		if actor.watches[index].Load() != 0 {
			return ErrActorRelationCorruptV1
		}
	}
	word := actor.Root.AdmissionWord.Load()
	if word&0x3 != 1 || (word>>2)&relationCreatorLimitV1 != 0 {
		return ErrActorRelationCorruptV1
	}
	if !actor.Root.AdmissionWord.CompareAndSwap(word, word&^uint64(0x3)|2) {
		return ErrActorRelationCorruptV1
	}
	return nil
}

func relationActorClosedAndEmptyV1(actor *RelationActorV1) bool {
	if actor == nil || actor.Root.AdmissionWord.Load()&0x3 != 2 ||
		actor.Root.RelationCountWord.Load() != 0 ||
		actor.Root.SystemCreditWord.Load() != 0 ||
		actor.Root.RemoteLeaseRoot.Load() != 0 {
		return false
	}
	for index := range actor.links {
		if actor.links[index].Load() != 0 {
			return false
		}
	}
	for index := range actor.monitors {
		if actor.monitors[index].Load() != 0 {
			return false
		}
	}
	for index := range actor.incoming {
		if actor.incoming[index].Load() != 0 {
			return false
		}
	}
	for index := range actor.watches {
		if actor.watches[index].Load() != 0 {
			return false
		}
	}
	return true
}

func reserveRelationCountV1(
	root *runtimeabi.ActorRelationsRootV1,
	shift uint,
	width uint,
	limit uint64,
) bool {
	mask := (uint64(1)<<width - 1) << shift
	for {
		word := root.RelationCountWord.Load()
		count := (word & mask) >> shift
		if count >= limit {
			return false
		}
		if root.RelationCountWord.CompareAndSwap(word, word+uint64(1)<<shift) {
			return true
		}
	}
}

func releaseRelationCountV1(root *runtimeabi.ActorRelationsRootV1, shift, width uint) {
	mask := (uint64(1)<<width - 1) << shift
	for {
		word := root.RelationCountWord.Load()
		if word&mask == 0 {
			panic(ErrActorRelationCorruptV1)
		}
		if root.RelationCountWord.CompareAndSwap(word, word-uint64(1)<<shift) {
			return
		}
	}
}

func insertRelationIndexV1(page []atomic.Uint64, handle runtimeabi.RelationHandleV1) (
	uint32,
	bool,
) {
	for index := range page {
		if page[index].CompareAndSwap(0, uint64(handle)) {
			return uint32(index), true
		}
	}
	return 0, false
}

func containsRelationIndexV1(
	page []atomic.Uint64,
	handle runtimeabi.RelationHandleV1,
) bool {
	for index := range page {
		if page[index].Load() == uint64(handle) {
			return true
		}
	}
	return false
}

func removeRelationIndexV1(
	page []atomic.Uint64,
	index uint32,
	handle runtimeabi.RelationHandleV1,
) bool {
	return index < uint32(len(page)) && page[index].CompareAndSwap(uint64(handle), 0)
}

func waitRelationIndexRemovalV1(
	slot *atomic.Uint64,
	handle runtimeabi.RelationHandleV1,
) error {
	for attempt := 0; attempt < relationProgressLimitV1; attempt++ {
		if slot.Load() != uint64(handle) {
			return nil
		}
		runtime.Gosched()
	}
	return ErrActorRelationProgressV1
}

func (runtimeState *RelationRuntimeV1) nextSequenceV1() uint64 {
	next := runtimeState.sequence.Add(1)
	if next == 0 {
		panic(ErrActorRelationCorruptV1)
	}
	return next
}

func (runtimeState *RelationRuntimeV1) reservePairV1() (
	uint32,
	*runtimeabi.LinkPairV1,
	uint32,
	bool,
) {
	for index := range runtimeState.pairs {
		record := &runtimeState.pairs[index]
		word := record.Control.Load()
		state, kind, generation, ok := runtimeabi.DecodeRelationControlV1(word)
		if !ok || kind != runtimeabi.RelationKindLinkPairV1 {
			continue
		}
		if state != runtimeabi.RelationStateFreeV1 {
			continue
		}
		to, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateReservingV1,
			kind,
			generation,
		)
		if record.Control.CompareAndSwap(word, to) {
			return uint32(index), record, generation, true
		}
	}
	return 0, nil, 0, false
}

func (runtimeState *RelationRuntimeV1) reserveMonitorV1() (
	uint32,
	*runtimeabi.MonitorRecordV1,
	uint32,
	bool,
) {
	for index := range runtimeState.monitors {
		record := &runtimeState.monitors[index]
		word := record.Control.Load()
		state, kind, generation, ok := runtimeabi.DecodeRelationControlV1(word)
		if !ok || kind != runtimeabi.RelationKindMonitorV1 ||
			state != runtimeabi.RelationStateFreeV1 {
			continue
		}
		to, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateReservingV1,
			kind,
			generation,
		)
		if record.Control.CompareAndSwap(word, to) {
			return uint32(index), record, generation, true
		}
	}
	return 0, nil, 0, false
}

func (runtimeState *RelationRuntimeV1) reserveNodeWatchV1() (
	uint32,
	*runtimeabi.NodeWatchRecordV1,
	uint32,
	bool,
) {
	for index := range runtimeState.nodeWatches {
		record := &runtimeState.nodeWatches[index]
		word := record.Control.Load()
		state, kind, generation, ok := runtimeabi.DecodeRelationControlV1(word)
		if !ok || kind != runtimeabi.RelationKindNodeWatchV1 ||
			state != runtimeabi.RelationStateFreeV1 {
			continue
		}
		to, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateReservingV1,
			kind,
			generation,
		)
		if record.Control.CompareAndSwap(word, to) {
			return uint32(index), record, generation, true
		}
	}
	return 0, nil, 0, false
}

func (runtimeState *RelationRuntimeV1) rollbackReservedPairV1(
	record *runtimeabi.LinkPairV1,
	generation uint32,
) {
	if err := closeRelationRecordV1(
		&record.Control,
		runtimeabi.RelationKindLinkPairV1,
		generation,
		runtimeabi.RelationStateReservingV1,
	); err != nil {
		panic(err)
	}
	scrubLinkPairV1(record)
	initializeClosedPairControlV1(record, generation)
}

func (runtimeState *RelationRuntimeV1) rollbackReservedMonitorV1(
	record *runtimeabi.MonitorRecordV1,
	generation uint32,
) {
	if err := closeRelationRecordV1(
		&record.Control,
		runtimeabi.RelationKindMonitorV1,
		generation,
		runtimeabi.RelationStateReservingV1,
	); err != nil {
		panic(err)
	}
	scrubMonitorRecordV1(record)
	initializeClosedMonitorControlV1(record, generation)
}

func (runtimeState *RelationRuntimeV1) rollbackReservedNodeWatchV1(
	record *runtimeabi.NodeWatchRecordV1,
	generation uint32,
) {
	if err := closeRelationRecordV1(
		&record.Control,
		runtimeabi.RelationKindNodeWatchV1,
		generation,
		runtimeabi.RelationStateReservingV1,
	); err != nil {
		panic(err)
	}
	scrubNodeWatchRecordV1(record)
	initializeClosedNodeWatchControlV1(record, generation)
}

func initializeClosedPairControlV1(record *runtimeabi.LinkPairV1, old uint32) {
	initializeFreeControlV1(&record.Control, runtimeabi.RelationKindLinkPairV1, old)
}

func initializeClosedMonitorControlV1(record *runtimeabi.MonitorRecordV1, old uint32) {
	initializeFreeControlV1(&record.Control, runtimeabi.RelationKindMonitorV1, old)
}

func initializeClosedNodeWatchControlV1(record *runtimeabi.NodeWatchRecordV1, old uint32) {
	initializeFreeControlV1(&record.Control, runtimeabi.RelationKindNodeWatchV1, old)
}

func initializeFreeControlV1(
	control *atomic.Uint64,
	kind runtimeabi.RelationKindV1,
	old uint32,
) {
	if old == ^uint32(0) {
		word, _ := runtimeabi.EncodeRelationControlV1(
			runtimeabi.RelationStateRetiredV1,
			kind,
			old,
		)
		control.Store(word)
		return
	}
	word, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateFreeV1,
		kind,
		old+1,
	)
	control.Store(word)
}

func closeRelationRecordV1(
	control *atomic.Uint64,
	kind runtimeabi.RelationKindV1,
	generation uint32,
	fromState runtimeabi.RelationStateV1,
) error {
	from, _ := runtimeabi.EncodeRelationControlV1(fromState, kind, generation)
	closed, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateClosedV1,
		kind,
		generation,
	)
	if !control.CompareAndSwap(from, closed) {
		return ErrActorRelationCorruptV1
	}
	return nil
}

func canonicalLinkRefsV1(
	left runtimeabi.ActorRefV1,
	right runtimeabi.ActorRefV1,
) (runtimeabi.ActorRefV1, runtimeabi.ActorRefV1) {
	if actorRefLessV1(left, right) {
		return left, right
	}
	return right, left
}

func linkClaimStartV1(
	left runtimeabi.ActorRefV1,
	right runtimeabi.ActorRefV1,
	mask uint32,
) uint32 {
	left, right = canonicalLinkRefsV1(left, right)
	var preimage [1 + 25 + 16 + 16]byte
	copy(preimage[:], []byte("tetra.actor.link-pair.v1\x00"))
	offset := len("tetra.actor.link-pair.v1\x00")
	putActorRefV1(preimage[offset:offset+16], left)
	putActorRefV1(preimage[offset+16:offset+32], right)
	digest := sha256.Sum256(preimage[:offset+32])
	return uint32(binary.BigEndian.Uint64(digest[:8])) & mask
}

func putActorRefV1(target []byte, ref runtimeabi.ActorRefV1) {
	binary.LittleEndian.PutUint32(target[0:4], ref.ActorSlot)
	binary.LittleEndian.PutUint32(target[4:8], ref.RouteIndex)
	binary.LittleEndian.PutUint64(target[8:16], ref.Generation)
}

func (runtimeState *RelationRuntimeV1) claimLinkKeyV1(
	left runtimeabi.ActorRefV1,
	right runtimeabi.ActorRefV1,
	handle runtimeabi.RelationHandleV1,
) (uint32, uint32, runtimeabi.RelationHandleV1, LinkStatusV1, error) {
	left, right = canonicalLinkRefsV1(left, right)
	start := linkClaimStartV1(left, right, uint32(len(runtimeState.claims)-1))
	for attempt := 0; attempt < relationProgressLimitV1; attempt++ {
		candidate := ^uint32(0)
		candidateWord := uint64(0)
		retry := false
		for probe := uint32(0); probe < uint32(len(runtimeState.claims)); probe++ {
			index := (start + probe) & uint32(len(runtimeState.claims)-1)
			claim := &runtimeState.claims[index]
			word := claim.Control.Load()
			state := uint8(word & 0xf)
			generation := uint32(word >> 32)
			if generation == 0 || word&0x00000000fffffff0 != 0 || state > 4 {
				return 0, 0, 0, 0, ErrActorRelationCorruptV1
			}
			switch state {
			case 0:
				if candidate == ^uint32(0) {
					candidate = index
					candidateWord = word
				}
				probe = uint32(len(runtimeState.claims))
			case 3:
				if generation != ^uint32(0) && candidate == ^uint32(0) {
					candidate = index
					candidateWord = word
				}
			case 1:
				retry = true
				runtime.Gosched()
				probe = uint32(len(runtimeState.claims))
			case 2:
				if claim.LeftRef == left && claim.RightRef == right {
					return index, generation, claim.PairHandle,
						LinkStatusAlreadyLinkedV1, nil
				}
			}
		}
		if retry {
			continue
		}
		if candidate == ^uint32(0) {
			return 0, 0, 0, LinkStatusResourceExhaustedV1, nil
		}
		claim := &runtimeState.claims[candidate]
		generation := uint32(candidateWord >> 32)
		if candidateWord&0xf == 3 {
			generation++
		}
		claiming := uint64(generation)<<32 | 1
		if !claim.Control.CompareAndSwap(candidateWord, claiming) {
			runtime.Gosched()
			continue
		}
		claim.LeftRef = left
		claim.RightRef = right
		claim.PairHandle = handle
		claim.ClaimSequence = runtimeState.nextSequenceV1()
		return candidate, generation, 0, LinkStatusLinkedV1, nil
	}
	return 0, 0, 0, 0, ErrActorRelationProgressV1
}

func (runtimeState *RelationRuntimeV1) publishClaimV1(index, generation uint32) bool {
	if index >= uint32(len(runtimeState.claims)) {
		return false
	}
	return runtimeState.claims[index].Control.CompareAndSwap(
		uint64(generation)<<32|1,
		uint64(generation)<<32|2,
	)
}

func (runtimeState *RelationRuntimeV1) tombstoneClaimV1(
	index uint32,
	generation uint32,
	handle runtimeabi.RelationHandleV1,
) {
	if index >= uint32(len(runtimeState.claims)) {
		panic(ErrActorRelationCorruptV1)
	}
	claim := &runtimeState.claims[index]
	if claim.PairHandle != handle {
		panic(ErrActorRelationCorruptV1)
	}
	for _, state := range []uint64{2, 1} {
		if claim.Control.CompareAndSwap(
			uint64(generation)<<32|state,
			uint64(generation)<<32|3,
		) {
			return
		}
	}
	panic(ErrActorRelationCorruptV1)
}

func (runtimeState *RelationRuntimeV1) findLinkClaimV1(
	left runtimeabi.ActorRefV1,
	right runtimeabi.ActorRefV1,
) (uint32, uint32, runtimeabi.RelationHandleV1, bool, error) {
	left, right = canonicalLinkRefsV1(left, right)
	start := linkClaimStartV1(left, right, uint32(len(runtimeState.claims)-1))
	for probe := uint32(0); probe < uint32(len(runtimeState.claims)); probe++ {
		index := (start + probe) & uint32(len(runtimeState.claims)-1)
		claim := &runtimeState.claims[index]
		word := claim.Control.Load()
		state := uint8(word & 0xf)
		if state == 0 {
			return 0, 0, 0, false, nil
		}
		if state == 2 && claim.LeftRef == left && claim.RightRef == right {
			return index, uint32(word >> 32), claim.PairHandle, true, nil
		}
	}
	return 0, 0, 0, false, nil
}

func (runtimeState *RelationRuntimeV1) pairForHandleV1(
	handle runtimeabi.RelationHandleV1,
) (*runtimeabi.LinkPairV1, uint32, bool) {
	index, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	if !ok || kind != runtimeabi.RelationKindLinkPairV1 || index >= uint32(len(runtimeState.pairs)) {
		return nil, 0, false
	}
	record := &runtimeState.pairs[index]
	_, actualKind, actualGeneration, valid := runtimeabi.DecodeRelationControlV1(record.Control.Load())
	return record, generation, valid && actualKind == kind && actualGeneration == generation
}

func (runtimeState *RelationRuntimeV1) monitorForHandleV1(
	handle runtimeabi.RelationHandleV1,
) (*runtimeabi.MonitorRecordV1, uint32, bool) {
	index, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	if !ok || kind != runtimeabi.RelationKindMonitorV1 || index >= uint32(len(runtimeState.monitors)) {
		return nil, 0, false
	}
	record := &runtimeState.monitors[index]
	_, actualKind, actualGeneration, valid := runtimeabi.DecodeRelationControlV1(record.Control.Load())
	return record, generation, valid && actualKind == kind && actualGeneration == generation
}

func (runtimeState *RelationRuntimeV1) nodeWatchForHandleV1(
	handle runtimeabi.RelationHandleV1,
) (*runtimeabi.NodeWatchRecordV1, uint32, bool) {
	index, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	if !ok || kind != runtimeabi.RelationKindNodeWatchV1 ||
		index >= uint32(len(runtimeState.nodeWatches)) {
		return nil, 0, false
	}
	record := &runtimeState.nodeWatches[index]
	_, actualKind, actualGeneration, valid := runtimeabi.DecodeRelationControlV1(
		record.Control.Load(),
	)
	return record, generation,
		valid && actualKind == kind && actualGeneration == generation
}

func (runtimeState *RelationRuntimeV1) validNodeIdentityV1(
	identity runtimeabi.NodeIdentityV1,
) bool {
	return identity.RouteIndex > 0 &&
		identity.RouteIndex < uint32(len(runtimeState.routeHeads)) &&
		identity.NodeID != 0 && identity.RouteGeneration != 0 &&
		identity.ReservedZero == 0 && identity.NodeEpoch != 0
}

func (runtimeState *RelationRuntimeV1) reserveCreditV1(
	owner *RelationActorV1,
) (runtimeabi.SystemCreditHandleV1, bool) {
	if !reserveSystemCreditCountV1(&owner.Root) {
		return 0, false
	}
	for index := range runtimeState.credits[:runtimeState.relationCreditLimit] {
		credit := &runtimeState.credits[index]
		word := credit.Control.Load()
		state := runtimeabi.SystemCreditStateV1(word & 0xf)
		generation := uint32(word >> 32)
		if state != runtimeabi.SystemCreditStateFreeV1 || generation == 0 ||
			word&0x00000000fffffff0 != 0 {
			continue
		}
		claiming := encodeSystemCreditControlV1(runtimeabi.SystemCreditStateClaimingV1, generation)
		if !credit.Control.CompareAndSwap(word, claiming) {
			continue
		}
		handle, _ := runtimeabi.EncodeSystemCreditHandleV1(uint32(index), generation)
		credit.DestinationRef = owner.Ref
		credit.SystemQueueGeneration = owner.Root.SystemQueueGeneration
		runtimeState.creditOwners[index].Store(owner)
		credit.Control.Store(encodeSystemCreditControlV1(
			runtimeabi.SystemCreditStateReservedV1,
			generation,
		))
		return handle, true
	}
	releaseSystemReservedCountV1(&owner.Root)
	return 0, false
}

func encodeSystemCreditControlV1(state runtimeabi.SystemCreditStateV1, generation uint32) uint64 {
	return uint64(generation)<<32 | uint64(state)
}

func loadSystemCreditHandleV1(
	handle *runtimeabi.SystemCreditHandleV1,
) runtimeabi.SystemCreditHandleV1 {
	return runtimeabi.SystemCreditHandleV1(
		atomic.LoadUint64((*uint64)(unsafe.Pointer(handle))),
	)
}

func storeSystemCreditHandleV1(
	handle *runtimeabi.SystemCreditHandleV1,
	value runtimeabi.SystemCreditHandleV1,
) {
	atomic.StoreUint64((*uint64)(unsafe.Pointer(handle)), uint64(value))
}

func reserveSystemCreditCountV1(root *runtimeabi.ActorRelationsRootV1) bool {
	for {
		word := root.SystemCreditWord.Load()
		reserved := word & 0x3ff
		queued := (word >> 10) & 0x3ff
		if word>>20 != 0 || reserved+queued >= ActorRelationSystemCreditLimitV1 {
			return false
		}
		if root.SystemCreditWord.CompareAndSwap(word, word+1) {
			return true
		}
	}
}

func releaseSystemReservedCountV1(root *runtimeabi.ActorRelationsRootV1) bool {
	for {
		word := root.SystemCreditWord.Load()
		if word&0x3ff == 0 {
			return false
		}
		if root.SystemCreditWord.CompareAndSwap(word, word-1) {
			return true
		}
	}
}

func reservedToQueuedSystemCountV1(root *runtimeabi.ActorRelationsRootV1) bool {
	for {
		word := root.SystemCreditWord.Load()
		if word&0x3ff == 0 || (word>>10)&0x3ff >= ActorRelationSystemCreditLimitV1 {
			return false
		}
		next := word - 1 + 1<<10
		if root.SystemCreditWord.CompareAndSwap(word, next) {
			return true
		}
	}
}

func releaseSystemQueuedCountV1(root *runtimeabi.ActorRelationsRootV1) bool {
	for {
		word := root.SystemCreditWord.Load()
		if (word>>10)&0x3ff == 0 {
			return false
		}
		if root.SystemCreditWord.CompareAndSwap(word, word-1<<10) {
			return true
		}
	}
}

func (runtimeState *RelationRuntimeV1) cancelCreditV1(handle runtimeabi.SystemCreditHandleV1) {
	index, generation, ok := runtimeabi.DecodeSystemCreditHandleV1(handle)
	if !ok || index >= uint32(len(runtimeState.credits)) {
		panic(ErrActorRelationCorruptV1)
	}
	credit := &runtimeState.credits[index]
	reserved := encodeSystemCreditControlV1(runtimeabi.SystemCreditStateReservedV1, generation)
	consuming := encodeSystemCreditControlV1(runtimeabi.SystemCreditStateConsumingV1, generation)
	if !credit.Control.CompareAndSwap(reserved, consuming) {
		return
	}
	owner := runtimeState.creditOwners[index].Load()
	if owner == nil || !releaseSystemReservedCountV1(&owner.Root) {
		panic(ErrActorRelationCorruptV1)
	}
	runtimeState.releaseCreditV1(index, generation)
}

func (runtimeState *RelationRuntimeV1) releaseCreditV1(index, generation uint32) {
	credit := &runtimeState.credits[index]
	credit.DestinationRef = runtimeabi.ActorRefV1{}
	credit.SystemQueueGeneration = 0
	runtimeState.events[index] = runtimeabi.SystemEventV1{}
	runtimeState.creditOwners[index].Store(nil)
	if generation == ^uint32(0) {
		credit.Control.Store(encodeSystemCreditControlV1(
			runtimeabi.SystemCreditStateRetiredV1,
			generation,
		))
		return
	}
	credit.Control.Store(encodeSystemCreditControlV1(
		runtimeabi.SystemCreditStateFreeV1,
		generation+1,
	))
}

func (runtimeState *RelationRuntimeV1) suppressCreditV1(
	handle runtimeabi.SystemCreditHandleV1,
) bool {
	index, generation, ok := runtimeabi.DecodeSystemCreditHandleV1(handle)
	if !ok || index >= uint32(len(runtimeState.credits)) {
		return false
	}
	credit := &runtimeState.credits[index]
	queued := encodeSystemCreditControlV1(runtimeabi.SystemCreditStateQueuedV1, generation)
	suppressed := encodeSystemCreditControlV1(runtimeabi.SystemCreditStateSuppressedV1, generation)
	return credit.Control.CompareAndSwap(queued, suppressed)
}

func (runtimeState *RelationRuntimeV1) creditOwnerV1(
	handle runtimeabi.SystemCreditHandleV1,
) *RelationActorV1 {
	index, _, ok := runtimeabi.DecodeSystemCreditHandleV1(handle)
	if !ok || index >= uint32(len(runtimeState.creditOwners)) {
		return nil
	}
	return runtimeState.creditOwners[index].Load()
}

func (runtimeState *RelationRuntimeV1) publishTerminalEventV1(
	claimed uint64,
	relationControl *atomic.Uint64,
	event runtimeabi.SystemEventV1,
) error {
	creditIndex, generation, ok := runtimeabi.DecodeSystemCreditHandleV1(event.CreditHandle)
	if !ok || creditIndex >= uint32(len(runtimeState.credits)) {
		return ErrActorRelationCorruptV1
	}
	if err := runtimeabi.ValidateSystemEventV1(event); err != nil {
		return err
	}
	credit := &runtimeState.credits[creditIndex]
	reserved := encodeSystemCreditControlV1(runtimeabi.SystemCreditStateReservedV1, generation)
	publishing := encodeSystemCreditControlV1(runtimeabi.SystemCreditStatePublishingV1, generation)
	if !credit.Control.CompareAndSwap(reserved, publishing) {
		return ErrActorRelationCorruptV1
	}
	owner := runtimeState.creditOwners[creditIndex].Load()
	if owner == nil || owner.Ref != credit.DestinationRef ||
		owner.Root.SystemQueueGeneration != credit.SystemQueueGeneration {
		return ErrActorRelationCorruptV1
	}
	position, cell, err := reserveSystemRingPositionV1(&owner.ring)
	if err != nil {
		return err
	}
	runtimeState.events[creditIndex] = event
	state, kind, relationGeneration, ok := runtimeabi.DecodeRelationControlV1(claimed)
	if !ok || state != runtimeabi.RelationStateTerminalClaimedV1 {
		return ErrActorRelationCorruptV1
	}
	ready, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateTerminalReadyV1,
		kind,
		relationGeneration,
	)
	if !relationControl.CompareAndSwap(claimed, ready) ||
		!reservedToQueuedSystemCountV1(&owner.Root) {
		return ErrActorRelationCorruptV1
	}
	credit.Control.Store(encodeSystemCreditControlV1(
		runtimeabi.SystemCreditStateQueuedV1,
		generation,
	))
	cell.credit.Store(uint64(event.CreditHandle))
	cell.sequence.Store(position + 1)
	return nil
}

func reserveSystemRingPositionV1(ring *relationSystemRingV1) (
	uint64,
	*relationSystemCellV1,
	error,
) {
	for attempt := 0; attempt < relationProgressLimitV1; attempt++ {
		position := ring.enqueue.Load()
		cell := &ring.cells[position&(ActorRelationSystemCreditLimitV1-1)]
		sequence := cell.sequence.Load()
		if sequence < position {
			runtime.Gosched()
			continue
		}
		if sequence > position {
			return 0, nil, ErrActorRelationCorruptV1
		}
		if ring.enqueue.CompareAndSwap(position, position+1) {
			return position, cell, nil
		}
	}
	return 0, nil, ErrActorRelationProgressV1
}

func fillMonitorRecordV1(
	record *runtimeabi.MonitorRecordV1,
	sequence uint64,
	owner *RelationActorV1,
	subject *RelationActorV1,
	credit runtimeabi.SystemCreditHandleV1,
	ownerSlot uint32,
	subjectSlot uint32,
) {
	record.RelationSequence = sequence
	record.OwnerRef = owner.Ref
	record.SubjectRef = subject.Ref
	record.OwnerCreationEpoch = owner.Root.CreationEpoch
	record.SubjectCreationEpoch = subject.Root.CreationEpoch
	storeSystemCreditHandleV1(&record.ReservedCredit, credit)
	record.OwnerIndexSlot = ownerSlot
	record.SubjectIndexSlot = subjectSlot
}

func publishReservedMonitorV1(record *runtimeabi.MonitorRecordV1, generation uint32) error {
	from, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateReservingV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	to, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	if !record.Control.CompareAndSwap(from, to) {
		return ErrActorRelationCorruptV1
	}
	return nil
}

func publishReservedNodeWatchV1(
	record *runtimeabi.NodeWatchRecordV1,
	generation uint32,
) error {
	from, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateReservingV1,
		runtimeabi.RelationKindNodeWatchV1,
		generation,
	)
	to, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindNodeWatchV1,
		generation,
	)
	if !record.Control.CompareAndSwap(from, to) {
		return ErrActorRelationCorruptV1
	}
	return nil
}

func (runtimeState *RelationRuntimeV1) terminalizeMonitorV1(
	record *runtimeabi.MonitorRecordV1,
	handle runtimeabi.RelationHandleV1,
	subject *RelationActorV1,
	reason runtimeabi.ExitReasonKindV1,
	code int32,
) error {
	_, generation, ok := runtimeState.monitorForHandleV1(handle)
	if !ok {
		return ErrActorRelationCorruptV1
	}
	active, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	claimed, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateTerminalClaimedV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	if !record.Control.CompareAndSwap(active, claimed) {
		return nil
	}
	if record.OwnerRef.RouteIndex != 0 && record.SubjectRef.RouteIndex == 0 &&
		record.RemoteMonitorToken != [32]byte{} {
		if runtimeState.remoteMonitorSink == nil {
			return ErrActorRelationCorruptV1
		}
		return runtimeState.remoteMonitorSink.TerminalizeClaimedRemoteMonitorSubjectV1(
			record,
			handle,
			subject,
			reason,
			code,
		)
	}
	credit := loadSystemCreditHandleV1(&record.ReservedCredit)
	owner := runtimeState.creditOwnerV1(credit)
	if owner == nil || record.OwnerRef != owner.Ref {
		return ErrActorRelationCorruptV1
	}
	if !removeRelationIndexV1(owner.monitors[:], record.OwnerIndexSlot, handle) {
		return ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
	if record.SubjectIndexSlot != runtimeabi.RelationIndexNoneV1 {
		if !removeRelationIndexV1(subject.incoming[:], record.SubjectIndexSlot, handle) {
			return ErrActorRelationCorruptV1
		}
		releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
	}
	record.TerminalReasonKind = uint32(reason)
	record.TerminalReasonCode = code
	event := runtimeabi.SystemEventV1{
		CreditHandle:   credit,
		Kind:           uint32(runtimeabi.SystemEventDownV1),
		RelationHandle: handle,
		SubjectRef:     subject.Ref,
		ReasonKind:     uint32(reason),
		ReasonCode:     code,
	}
	return runtimeState.publishTerminalEventV1(claimed, &record.Control, event)
}

func (runtimeState *RelationRuntimeV1) terminalizeDetachedNodeWatchV1(
	record *runtimeabi.NodeWatchRecordV1,
	handle runtimeabi.RelationHandleV1,
	owner *RelationActorV1,
	reason uint32,
	stateSequence uint64,
) error {
	_, generation, ok := runtimeState.nodeWatchForHandleV1(handle)
	if !ok || reason == 0 || reason > 8 || stateSequence == 0 {
		return ErrActorRelationCorruptV1
	}
	active, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindNodeWatchV1,
		generation,
	)
	claimed, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateTerminalClaimedV1,
		runtimeabi.RelationKindNodeWatchV1,
		generation,
	)
	if !record.Control.CompareAndSwap(active, claimed) {
		return nil
	}
	if !removeRelationIndexV1(owner.watches[:], record.OwnerIndexSlot, handle) {
		return ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&owner.Root, relationNodeWatchCountShiftV1, 6)
	record.TerminalReasonKind = uint32(runtimeabi.ExitReasonNodeDownV1)
	record.TerminalReasonCode = int32(reason)
	record.TerminalOutageGeneration = stateSequence
	record.RouteStateSequence = stateSequence
	event := runtimeabi.SystemEventV1{
		CreditHandle:   loadSystemCreditHandleV1(&record.ReservedCredit),
		Kind:           uint32(runtimeabi.SystemEventNodeDownV1),
		Flags:          runtimeabi.SystemEventFlagRemoteV1,
		RelationHandle: handle,
		NodeID:         record.NodeIdentity.NodeID,
		ReasonKind:     uint32(runtimeabi.ExitReasonNodeDownV1),
		NodeEpoch:      record.NodeIdentity.NodeEpoch,
		ReasonCode:     int32(reason),
	}
	return runtimeState.publishTerminalEventV1(claimed, &record.Control, event)
}

func (runtimeState *RelationRuntimeV1) unlinkNodeWatchRouteV1(
	record *runtimeabi.NodeWatchRecordV1,
	handle runtimeabi.RelationHandleV1,
) error {
	identity := record.NodeIdentity
	if !runtimeState.validNodeIdentityV1(identity) {
		return ErrActorRelationCorruptV1
	}
	previous := record.RoutePrev
	next := record.RouteNext
	if previous == 0 {
		if !runtimeState.routeHeads[identity.RouteIndex].CompareAndSwap(
			uint64(handle),
			uint64(next),
		) {
			return ErrActorRelationCorruptV1
		}
	} else {
		previousRecord, _, ok := runtimeState.nodeWatchForHandleV1(previous)
		if !ok || previousRecord.NodeIdentity != identity ||
			previousRecord.RouteNext != handle {
			return ErrActorRelationCorruptV1
		}
		previousRecord.RouteNext = next
	}
	if next != 0 {
		nextRecord, _, ok := runtimeState.nodeWatchForHandleV1(next)
		if !ok || nextRecord.NodeIdentity != identity || nextRecord.RoutePrev != handle {
			return ErrActorRelationCorruptV1
		}
		nextRecord.RoutePrev = previous
	}
	record.RoutePrev = 0
	record.RouteNext = 0
	return nil
}

func (runtimeState *RelationRuntimeV1) cancelMonitorRecordV1(
	record *runtimeabi.MonitorRecordV1,
	handle runtimeabi.RelationHandleV1,
	owner *RelationActorV1,
) error {
	_, generation, ok := runtimeState.monitorForHandleV1(handle)
	if !ok {
		return ErrActorRelationCorruptV1
	}
	if record.OwnerRef.RouteIndex == 0 && record.SubjectRef.RouteIndex != 0 &&
		record.RemoteMonitorToken != [32]byte{} {
		if runtimeState.remoteMonitorSink == nil {
			return ErrActorRelationCorruptV1
		}
		if err := runtimeState.remoteMonitorSink.QueueRemoteMonitorCancelV1(
			handle,
			record,
		); err != nil {
			return err
		}
	}
	if !removeRelationIndexV1(owner.monitors[:], record.OwnerIndexSlot, handle) {
		return ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
	if record.SubjectIndexSlot != runtimeabi.RelationIndexNoneV1 {
		subject := runtimeState.findActorForMonitorSubjectV1(record)
		if subject == nil ||
			!removeRelationIndexV1(subject.incoming[:], record.SubjectIndexSlot, handle) {
			return ErrActorRelationCorruptV1
		}
		releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
	}
	runtimeState.cancelCreditV1(loadSystemCreditHandleV1(&record.ReservedCredit))
	if err := closeRelationRecordV1(
		&record.Control,
		runtimeabi.RelationKindMonitorV1,
		generation,
		runtimeabi.RelationStateCancelingV1,
	); err != nil {
		return err
	}
	scrubMonitorRecordV1(record)
	initializeClosedMonitorControlV1(record, generation)
	return nil
}

func (runtimeState *RelationRuntimeV1) findActorForMonitorSubjectV1(
	record *runtimeabi.MonitorRecordV1,
) *RelationActorV1 {
	return runtimeState.actorForRefV1(record.SubjectRef)
}

func (runtimeState *RelationRuntimeV1) detachPairV1(
	pair *runtimeabi.LinkPairV1,
	handle runtimeabi.RelationHandleV1,
	left *RelationActorV1,
	right *RelationActorV1,
) error {
	if pair.LeftRef == right.Ref && pair.RightRef == left.Ref {
		left, right = right, left
	}
	if pair.LeftRef != left.Ref || pair.RightRef != right.Ref ||
		!removeRelationIndexV1(left.links[:], pair.LeftIndexSlot, handle) ||
		!removeRelationIndexV1(right.links[:], pair.RightIndexSlot, handle) {
		return ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&left.Root, relationLinkCountShiftV1, 6)
	releaseRelationCountV1(&right.Root, relationLinkCountShiftV1, 6)
	return nil
}

func (runtimeState *RelationRuntimeV1) pairPeerV1(
	pair *runtimeabi.LinkPairV1,
	actor *RelationActorV1,
) (*RelationActorV1, runtimeabi.SystemCreditHandleV1, runtimeabi.SystemCreditHandleV1, error) {
	if pair.LeftRef == actor.Ref {
		peer := runtimeState.actorForRefV1(pair.RightRef)
		if peer != nil {
			return peer, pair.RightCredit, pair.LeftCredit, nil
		}
	}
	if pair.RightRef == actor.Ref {
		peer := runtimeState.actorForRefV1(pair.LeftRef)
		if peer != nil {
			return peer, pair.LeftCredit, pair.RightCredit, nil
		}
	}
	return nil, 0, 0, ErrActorRelationCorruptV1
}

func (runtimeState *RelationRuntimeV1) registerActorV1(actor *RelationActorV1) bool {
	if runtimeState == nil || actor == nil || actor.Ref.ActorSlot == 0 ||
		actor.Ref.ActorSlot >= uint32(len(runtimeState.actors)) {
		return false
	}
	entry := &runtimeState.actors[actor.Ref.ActorSlot]
	for {
		current := entry.Load()
		if current == actor {
			return current.Ref == actor.Ref
		}
		if current != nil {
			return false
		}
		if entry.CompareAndSwap(nil, actor) {
			return true
		}
	}
}

func (runtimeState *RelationRuntimeV1) actorForRefV1(
	ref runtimeabi.ActorRefV1,
) *RelationActorV1 {
	if runtimeState == nil || ref.ActorSlot == 0 ||
		ref.ActorSlot >= uint32(len(runtimeState.actors)) {
		return nil
	}
	actor := runtimeState.actors[ref.ActorSlot].Load()
	if actor == nil || actor.Ref != ref {
		return nil
	}
	return actor
}

func monitorStatusFromAdmissionV1(status LinkStatusV1) MonitorStatusV1 {
	switch status {
	case LinkStatusTargetExitedV1:
		return MonitorStatusTargetExitedV1
	case LinkStatusRemoteTargetV1:
		return MonitorStatusRemoteTargetV1
	case LinkStatusResourceExhaustedV1:
		return MonitorStatusResourceExhaustedV1
	case LinkStatusStaleV1:
		return MonitorStatusStaleV1
	default:
		return MonitorStatusInvalidV1
	}
}

func (runtimeState *RelationRuntimeV1) closeTerminalRelationV1(
	handle runtimeabi.RelationHandleV1,
) error {
	_, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	if !ok {
		return ErrActorRelationCorruptV1
	}
	switch kind {
	case runtimeabi.RelationKindLinkPairV1:
		pair, _, valid := runtimeState.pairForHandleV1(handle)
		if !valid {
			return ErrActorRelationCorruptV1
		}
		runtimeState.tombstoneClaimV1(
			pair.ClaimBucket,
			pair.ClaimGeneration,
			handle,
		)
		if err := closeRelationRecordV1(
			&pair.Control,
			runtimeabi.RelationKindLinkPairV1,
			generation,
			runtimeabi.RelationStateTerminalReadyV1,
		); err != nil {
			return err
		}
		scrubLinkPairV1(pair)
		initializeClosedPairControlV1(pair, generation)
	case runtimeabi.RelationKindMonitorV1:
		record, _, valid := runtimeState.monitorForHandleV1(handle)
		if !valid {
			return ErrActorRelationCorruptV1
		}
		if err := closeRelationRecordV1(
			&record.Control,
			runtimeabi.RelationKindMonitorV1,
			generation,
			runtimeabi.RelationStateTerminalReadyV1,
		); err != nil {
			return err
		}
		scrubMonitorRecordV1(record)
		initializeClosedMonitorControlV1(record, generation)
	case runtimeabi.RelationKindNodeWatchV1:
		record, _, valid := runtimeState.nodeWatchForHandleV1(handle)
		if !valid {
			return ErrActorRelationCorruptV1
		}
		if err := closeRelationRecordV1(
			&record.Control,
			runtimeabi.RelationKindNodeWatchV1,
			generation,
			runtimeabi.RelationStateTerminalReadyV1,
		); err != nil {
			return err
		}
		scrubNodeWatchRecordV1(record)
		initializeClosedNodeWatchControlV1(record, generation)
	default:
		return ErrActorRelationCorruptV1
	}
	return nil
}

func validExitReasonForRelationV1(reason runtimeabi.ExitReasonKindV1, code int32) bool {
	switch reason {
	case runtimeabi.ExitReasonNormalV1,
		runtimeabi.ExitReasonCanceledV1,
		runtimeabi.ExitReasonKilledV1:
		return code == 0
	case runtimeabi.ExitReasonShutdownV1,
		runtimeabi.ExitReasonErrorV1,
		runtimeabi.ExitReasonNodeDownV1,
		runtimeabi.ExitReasonProtocolErrorV1,
		runtimeabi.ExitReasonRuntimeErrorV1:
		return true
	default:
		return false
	}
}

func scrubLinkPairV1(record *runtimeabi.LinkPairV1) {
	record.PairSequence = 0
	record.LeftRef = runtimeabi.ActorRefV1{}
	record.RightRef = runtimeabi.ActorRefV1{}
	record.LeftCreationEpoch = 0
	record.RightCreationEpoch = 0
	record.LeftCredit = 0
	record.RightCredit = 0
	record.TerminalSubject = runtimeabi.ActorRefV1{}
	record.TerminalReasonKind = 0
	record.TerminalReasonCode = 0
	record.ClaimBucket = 0
	record.ClaimGeneration = 0
	record.LeftIndexSlot = 0
	record.RightIndexSlot = 0
	record.ReservedZero = [8]byte{}
}

func scrubMonitorRecordV1(record *runtimeabi.MonitorRecordV1) {
	record.RelationSequence = 0
	record.OwnerRef = runtimeabi.ActorRefV1{}
	record.SubjectRef = runtimeabi.ActorRefV1{}
	record.OwnerCreationEpoch = 0
	record.SubjectCreationEpoch = 0
	storeSystemCreditHandleV1(&record.ReservedCredit, 0)
	record.TerminalReasonKind = 0
	record.TerminalReasonCode = 0
	record.OwnerIndexSlot = 0
	record.SubjectIndexSlot = 0
	record.RemoteMonitorToken = [32]byte{}
	record.ReservedZero = [8]byte{}
}

func scrubNodeWatchRecordV1(record *runtimeabi.NodeWatchRecordV1) {
	record.RelationSequence = 0
	record.OwnerRef = runtimeabi.ActorRefV1{}
	record.NodeIdentity = runtimeabi.NodeIdentityV1{}
	record.OwnerCreationEpoch = 0
	storeSystemCreditHandleV1(&record.ReservedCredit, 0)
	record.TerminalReasonKind = 0
	record.TerminalReasonCode = 0
	record.OwnerIndexSlot = 0
	record.ReservedZeroU32 = 0
	record.RoutePrev = 0
	record.RouteNext = 0
	record.TerminalOutageGeneration = 0
	record.RouteStateSequence = 0
	record.ReservedZero = [8]byte{}
}

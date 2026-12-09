package actorsrt

import (
	"runtime"
	"sync/atomic"
	"tetra_language/compiler/runtime/runtimeabi"
	"unsafe"
)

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

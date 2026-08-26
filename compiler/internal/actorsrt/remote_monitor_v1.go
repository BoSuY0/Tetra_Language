package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	RemoteMonitorProxyLimitV1   = uint32(32_768)
	RemoteMonitorOwnerLimitV1   = uint32(128)
	RemoteMonitorSubjectLimitV1 = uint32(512)
	RemoteMonitorPeerLimitV1    = uint32(8_192)
)

var (
	ErrRemoteMonitorConfigV1   = errors.New("remote monitor v1 configuration is invalid")
	ErrRemoteMonitorResourceV1 = errors.New("remote monitor v1 resource limit")
	ErrRemoteMonitorIdentityV1 = errors.New("remote monitor v1 identity is invalid")
	ErrRemoteMonitorStateV1    = errors.New("remote monitor v1 state is invalid")
	ErrRemoteMonitorOrderV1    = errors.New("remote monitor v1 ordered control gap")
	ErrRemoteMonitorStaleV1    = errors.New("remote monitor v1 handle is stale")
)

type RemoteMonitorDirectionV1 uint8

const (
	RemoteMonitorDirectionNoneV1 RemoteMonitorDirectionV1 = iota
	RemoteMonitorDirectionOwnerV1
	RemoteMonitorDirectionSubjectV1
)

type RemoteMonitorLifecycleStateV1 uint8

const (
	RemoteMonitorLifecycleFreeV1 RemoteMonitorLifecycleStateV1 = iota
	RemoteMonitorLifecycleReservingV1
	RemoteMonitorLifecycleActiveV1
	RemoteMonitorLifecycleCancelingV1
	RemoteMonitorLifecycleDownPendingV1
	RemoteMonitorLifecycleTerminalV1
	RemoteMonitorLifecycleTombstoneV1
)

type RemoteMonitorControlKindV1 uint8

const (
	RemoteMonitorControlNoneV1 RemoteMonitorControlKindV1 = iota
	RemoteMonitorControlCreateV1
	RemoteMonitorControlCancelV1
	RemoteMonitorControlQueryV1
	RemoteMonitorControlDownV1
	RemoteMonitorControlRenewV1
)

type RemoteMonitorCommandV1 struct {
	ClusterDigest      [16]byte
	MonitorID          [16]byte
	OwnerNode          runtimeabi.NodeIdentityV1
	OwnerRef           runtimeabi.ActorRefV1
	OwnerCreationEpoch uint64
	SubjectNode        runtimeabi.NodeIdentityV1
	SubjectRef         runtimeabi.ActorRefV1
}

type RemoteMonitorReceiptV1 struct {
	MonitorID            [16]byte
	OwnerRef             runtimeabi.ActorRefV1
	OwnerCreationEpoch   uint64
	SubjectRef           runtimeabi.ActorRefV1
	SubjectCreationEpoch uint64
	Token                [32]byte
	TerminalReasonKind   runtimeabi.ExitReasonKindV1
	TerminalReasonCode   int32
	StateSequence        uint64
}

type RemoteMonitorProxyProofV1 struct {
	ObjectHandle uint64
	Generation   uint32
	ReservedZero uint32
}

type RemoteMonitorControlObligationV1 struct {
	Kind       RemoteMonitorControlKindV1
	Direction  RemoteMonitorDirectionV1
	Generation uint32
	MonitorID  [16]byte
	Token      [32]byte
	OwnerRef   runtimeabi.ActorRefV1
	SubjectRef runtimeabi.ActorRefV1
	ReasonKind runtimeabi.ExitReasonKindV1
	ReasonCode int32
	Sequence   uint64
}

type RemoteMonitorRuntimeConfigV1 struct {
	SourceNodeEpoch    uint64
	MonitorSlots       uint32
	OutboundProxyBytes uint64
}

func DefaultRemoteMonitorRuntimeConfigV1(sourceNodeEpoch uint64) RemoteMonitorRuntimeConfigV1 {
	return RemoteMonitorRuntimeConfigV1{
		SourceNodeEpoch:    sourceNodeEpoch,
		MonitorSlots:       runtimeabi.MonitorRecordCountV1,
		OutboundProxyBytes: uint64(RemoteMonitorProxyLimitV1) * 256,
	}
}

type remoteMonitorMetaV1 struct {
	direction            RemoteMonitorDirectionV1
	state                RemoteMonitorLifecycleStateV1
	generation           uint32
	monitorID            [16]byte
	owner                *RelationActorV1
	subject              *RelationActorV1
	remoteNode           runtimeabi.NodeIdentityV1
	ownerCreationEpoch   uint64
	subjectCreationEpoch uint64
	proxyHandle          uint64
	horizonNS            uint64
	leaseDeadlineNS      uint64
	nextRenewNS          uint64
	resolutionLive       bool
}

type RemoteMonitorRuntimeV1 struct {
	relations       *RelationRuntimeV1
	config          RemoteMonitorRuntimeConfigV1
	meta            []remoteMonitorMetaV1
	controls        []RemoteMonitorControlObligationV1
	monitorCounter  uint64
	sequence        uint64
	outboundBytes   uint64
	admissionClosed bool
}

type RemoteMonitorControlSinkV1 interface {
	CancelRemoteMonitorReservingV1(
		owner *RelationActorV1,
		handle runtimeabi.RelationHandleV1,
		record *runtimeabi.MonitorRecordV1,
	) (DemonitorStatusV1, error)
	QueueRemoteMonitorCancelV1(
		handle runtimeabi.RelationHandleV1,
		record *runtimeabi.MonitorRecordV1,
	) error
	TerminalizeRemoteMonitorSubjectV1(
		record *runtimeabi.MonitorRecordV1,
		handle runtimeabi.RelationHandleV1,
		subject *RelationActorV1,
		reason runtimeabi.ExitReasonKindV1,
		code int32,
	) error
	RemoteMonitorEventConsumedV1(handle runtimeabi.RelationHandleV1) error
}

func NewRemoteMonitorRuntimeV1(
	relations *RelationRuntimeV1,
	config RemoteMonitorRuntimeConfigV1,
) (*RemoteMonitorRuntimeV1, error) {
	if relations == nil || config.SourceNodeEpoch == 0 || config.MonitorSlots == 0 ||
		config.MonitorSlots > uint32(len(relations.monitors)) ||
		config.OutboundProxyBytes < 256 ||
		config.OutboundProxyBytes > uint64(RemoteMonitorProxyLimitV1)*256 ||
		relations.remoteMonitorSink != nil {
		return nil, ErrRemoteMonitorConfigV1
	}
	runtimeState := &RemoteMonitorRuntimeV1{
		relations: relations,
		config:    config,
		meta:      make([]remoteMonitorMetaV1, len(relations.monitors)),
		controls:  make([]RemoteMonitorControlObligationV1, len(relations.monitors)),
	}
	relations.remoteMonitorSink = runtimeState
	return runtimeState, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) BeginRemoteMonitorV1(
	owner *RelationActorV1,
	targetNode runtimeabi.NodeIdentityV1,
	target runtimeabi.ActorRefV1,
	nowNS uint64,
) (RemoteResolutionHandleV1, error) {
	if runtimeState == nil || owner == nil || runtimeState.admissionClosed ||
		owner.Ref.RouteIndex != 0 || owner.Root.CreationEpoch == 0 ||
		target.RouteIndex == 0 || target.RouteIndex != targetNode.RouteIndex ||
		target.ActorSlot == 0 || target.Generation == 0 ||
		!validRemoteNodeIdentityV1(targetNode) {
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorIdentityV1
	}
	if runtimeState.outboundBytes > runtimeState.config.OutboundProxyBytes-256 {
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorResourceV1
	}
	if !runtimeState.relations.registerActorV1(owner) ||
		acquireRelationAdmissionV1(owner) != LinkStatusLinkedV1 {
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorStateV1
	}
	defer releaseRelationAdmissionV1(owner)
	index, record, generation, ok := runtimeState.relations.reserveMonitorV1()
	if !ok || index >= runtimeState.config.MonitorSlots {
		if ok {
			runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		}
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorResourceV1
	}
	if !reserveRelationCountV1(
		&owner.Root,
		relationOwnedMonitorCountShiftV1,
		8,
		uint64(RemoteMonitorOwnerLimitV1),
	) {
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorResourceV1
	}
	credit, ok := runtimeState.relations.reserveCreditV1(owner)
	if !ok {
		releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorResourceV1
	}
	handle, _ := runtimeabi.EncodeRelationHandleV1(
		index,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	ownerSlot, ok := insertRelationIndexV1(owner.monitors[:], handle)
	if !ok {
		runtimeState.relations.cancelCreditV1(credit)
		releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorResourceV1
	}
	if runtimeState.monitorCounter == ^uint64(0) {
		runtimeState.admissionClosed = true
		removeRelationIndexV1(owner.monitors[:], ownerSlot, handle)
		runtimeState.relations.cancelCreditV1(credit)
		releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorResourceV1
	}
	runtimeState.monitorCounter++
	var monitorID [16]byte
	binary.BigEndian.PutUint64(monitorID[0:8], runtimeState.config.SourceNodeEpoch)
	binary.BigEndian.PutUint64(monitorID[8:16], runtimeState.monitorCounter)
	horizon, valid := checkedAddRemoteTimeV1(nowNS, RemoteLifecycleResolutionHorizonNSV1)
	if !valid {
		removeRelationIndexV1(owner.monitors[:], ownerSlot, handle)
		runtimeState.relations.cancelCreditV1(credit)
		releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return RemoteResolutionHandleV1{}, ErrRemoteMonitorStateV1
	}
	record.RelationSequence = runtimeState.relations.nextSequenceV1()
	record.OwnerRef = owner.Ref
	record.SubjectRef = target
	record.OwnerCreationEpoch = owner.Root.CreationEpoch
	record.SubjectCreationEpoch = 0
	record.ReservedCredit = credit
	record.OwnerIndexSlot = ownerSlot
	record.SubjectIndexSlot = runtimeabi.RelationIndexNoneV1
	runtimeState.meta[index] = remoteMonitorMetaV1{
		direction:          RemoteMonitorDirectionOwnerV1,
		state:              RemoteMonitorLifecycleReservingV1,
		generation:         generation,
		monitorID:          monitorID,
		owner:              owner,
		remoteNode:         targetNode,
		ownerCreationEpoch: owner.Root.CreationEpoch,
		horizonNS:          horizon,
		resolutionLive:     true,
	}
	runtimeState.controls[index] = RemoteMonitorControlObligationV1{
		Kind:       RemoteMonitorControlCreateV1,
		Direction:  RemoteMonitorDirectionOwnerV1,
		Generation: generation,
		MonitorID:  monitorID,
		OwnerRef:   owner.Ref,
		SubjectRef: target,
		Sequence:   runtimeState.nextSequenceV1(),
	}
	runtimeState.outboundBytes += 256
	return RemoteResolutionHandleV1{
		ObjectHandle: uint64(handle),
		Kind:         RemoteResolutionMonitorCreateV1,
	}, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) ApplyRemoteMonitorAckV1(
	resolution *RemoteResolutionHandleV1,
	receipt RemoteMonitorReceiptV1,
	nowNS uint64,
) (runtimeabi.RelationHandleV1, MonitorStatusV1, error) {
	if resolution == nil {
		return 0, MonitorStatusInvalidV1, ErrRemoteMonitorStaleV1
	}
	index, record, meta, handle, err := runtimeState.ownerMonitorForResolutionV1(*resolution)
	if err != nil {
		return 0, MonitorStatusInvalidV1, err
	}
	if meta.state != RemoteMonitorLifecycleReservingV1 ||
		receipt.MonitorID != meta.monitorID || receipt.OwnerRef != record.OwnerRef ||
		receipt.OwnerCreationEpoch != record.OwnerCreationEpoch ||
		receipt.SubjectRef != record.SubjectRef || receipt.SubjectCreationEpoch == 0 ||
		zeroDigestV1(receipt.Token) || receipt.StateSequence == 0 {
		return 0, MonitorStatusInvalidV1, ErrRemoteMonitorIdentityV1
	}
	leaseDeadline, ok := checkedAddRemoteTimeV1(nowNS, RemoteLifecycleLeaseExpiryNSV1)
	if !ok {
		return 0, MonitorStatusInvalidV1, ErrRemoteMonitorStateV1
	}
	record.SubjectCreationEpoch = receipt.SubjectCreationEpoch
	record.RemoteMonitorToken = receipt.Token
	if err := publishReservedMonitorV1(record, meta.generation); err != nil {
		return 0, MonitorStatusInvalidV1, err
	}
	meta.state = RemoteMonitorLifecycleActiveV1
	meta.subjectCreationEpoch = receipt.SubjectCreationEpoch
	meta.leaseDeadlineNS = leaseDeadline
	meta.nextRenewNS, _ = checkedAddRemoteTimeV1(nowNS, RemoteLifecycleRenewPeriodNSV1)
	meta.resolutionLive = false
	runtimeState.controls[index] = RemoteMonitorControlObligationV1{}
	*resolution = RemoteResolutionHandleV1{}
	if receipt.TerminalReasonKind != 0 || receipt.TerminalReasonCode != 0 {
		if !validExitReasonForRelationV1(receipt.TerminalReasonKind, receipt.TerminalReasonCode) {
			return 0, MonitorStatusInvalidV1, ErrRemoteMonitorIdentityV1
		}
		if err := runtimeState.terminalizeRemoteOwnerV1(
			record,
			handle,
			receipt.TerminalReasonKind,
			receipt.TerminalReasonCode,
		); err != nil {
			return 0, MonitorStatusInvalidV1, err
		}
		return handle, MonitorStatusTargetExitedV1, nil
	}
	return handle, MonitorStatusMonitoringV1, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) ApplyRemoteMonitorDownV1(
	handle runtimeabi.RelationHandleV1,
	receipt RemoteMonitorReceiptV1,
) error {
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok {
		return ErrRemoteMonitorStaleV1
	}
	meta := &runtimeState.meta[index]
	record := &runtimeState.relations.monitors[index]
	if meta.generation != generation || meta.direction != RemoteMonitorDirectionOwnerV1 {
		return ErrRemoteMonitorStaleV1
	}
	if meta.state == RemoteMonitorLifecycleReservingV1 {
		return ErrRemoteMonitorOrderV1
	}
	if meta.state != RemoteMonitorLifecycleActiveV1 || receipt.MonitorID != meta.monitorID ||
		receipt.Token != record.RemoteMonitorToken || receipt.OwnerRef != record.OwnerRef ||
		receipt.SubjectRef != record.SubjectRef ||
		receipt.OwnerCreationEpoch != record.OwnerCreationEpoch ||
		receipt.SubjectCreationEpoch != record.SubjectCreationEpoch ||
		!validExitReasonForRelationV1(receipt.TerminalReasonKind, receipt.TerminalReasonCode) {
		return ErrRemoteMonitorIdentityV1
	}
	return runtimeState.terminalizeRemoteOwnerV1(
		record,
		handle,
		receipt.TerminalReasonKind,
		receipt.TerminalReasonCode,
	)
}

func (runtimeState *RemoteMonitorRuntimeV1) BeginRemoteDemonitorV1(
	owner *RelationActorV1,
	handle runtimeabi.RelationHandleV1,
	flush bool,
) (RemoteResolutionHandleV1, DemonitorStatusV1, error) {
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok || runtimeState.meta[index].generation != generation ||
		runtimeState.meta[index].direction != RemoteMonitorDirectionOwnerV1 {
		return RemoteResolutionHandleV1{}, DemonitorStatusStaleV1, nil
	}
	status, err := runtimeState.relations.DemonitorV1(owner, handle, flush)
	if err != nil {
		return RemoteResolutionHandleV1{}, 0, err
	}
	if status == DemonitorStatusRemovedV1 {
		meta := &runtimeState.meta[index]
		meta.state = RemoteMonitorLifecycleCancelingV1
		meta.resolutionLive = true
		return RemoteResolutionHandleV1{
			ObjectHandle: uint64(handle),
			Kind:         RemoteResolutionMonitorCancelV1,
		}, status, nil
	}
	return RemoteResolutionHandleV1{}, status, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) ApplyRemoteMonitorCancelAckV1(
	resolution *RemoteResolutionHandleV1,
	receipt RemoteMonitorReceiptV1,
) error {
	if resolution == nil || resolution.Kind != RemoteResolutionMonitorCancelV1 ||
		resolution.ReservedZero != 0 {
		return ErrRemoteMonitorStaleV1
	}
	index, generation, ok := decodeMonitorHandleV1(
		runtimeabi.RelationHandleV1(resolution.ObjectHandle),
		uint32(len(runtimeState.meta)),
	)
	if !ok {
		return ErrRemoteMonitorStaleV1
	}
	meta := &runtimeState.meta[index]
	control := runtimeState.controls[index]
	if meta.generation != generation || meta.state != RemoteMonitorLifecycleCancelingV1 ||
		control.Kind != RemoteMonitorControlCancelV1 || receipt.MonitorID != meta.monitorID ||
		receipt.Token != control.Token || receipt.OwnerRef != control.OwnerRef ||
		receipt.SubjectRef != control.SubjectRef {
		return ErrRemoteMonitorIdentityV1
	}
	runtimeState.recycleRemoteMonitorMetaV1(index)
	*resolution = RemoteResolutionHandleV1{}
	return nil
}

func (runtimeState *RemoteMonitorRuntimeV1) ResolveRemoteMonitorCreateV1(
	resolution *RemoteResolutionHandleV1,
	nowNS uint64,
) (RemoteSpawnResolveStatusV1, RemoteResolutionHandleV1, error) {
	if resolution == nil {
		return 0, RemoteResolutionHandleV1{}, ErrRemoteMonitorStaleV1
	}
	index, _, meta, _, err := runtimeState.ownerMonitorForResolutionV1(*resolution)
	if err != nil {
		return 0, RemoteResolutionHandleV1{}, err
	}
	old := *resolution
	*resolution = RemoteResolutionHandleV1{}
	if nowNS < meta.horizonNS {
		runtimeState.controls[index].Kind = RemoteMonitorControlQueryV1
		runtimeState.controls[index].Sequence = runtimeState.nextSequenceV1()
		return RemoteSpawnResolvePendingV1, old, nil
	}
	_, err = runtimeState.CancelRemoteMonitorReservingV1(
		meta.owner,
		runtimeabi.RelationHandleV1(old.ObjectHandle),
		&runtimeState.relations.monitors[index],
	)
	if err != nil {
		return 0, RemoteResolutionHandleV1{}, err
	}
	return RemoteSpawnResolveRevokedIndeterminateV1, RemoteResolutionHandleV1{}, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) ReserveRemoteMonitorSubjectV1(
	subject *RelationActorV1,
	command RemoteMonitorCommandV1,
	proxy RemoteMonitorProxyProofV1,
	nowNS uint64,
) (runtimeabi.RelationHandleV1, RemoteMonitorReceiptV1, error) {
	if runtimeState == nil || subject == nil || proxy.ObjectHandle == 0 ||
		proxy.Generation == 0 || proxy.ReservedZero != 0 ||
		command.OwnerRef.RouteIndex == 0 || command.SubjectRef != subject.Ref ||
		subject.Ref.RouteIndex != 0 || command.OwnerCreationEpoch == 0 ||
		command.OwnerNode.RouteIndex != command.OwnerRef.RouteIndex ||
		!validRemoteNodeIdentityV1(command.OwnerNode) || command.MonitorID == [16]byte{} {
		return 0, RemoteMonitorReceiptV1{}, ErrRemoteMonitorIdentityV1
	}
	if !runtimeState.relations.registerActorV1(subject) ||
		acquireRelationAdmissionV1(subject) != LinkStatusLinkedV1 {
		return 0, RemoteMonitorReceiptV1{}, ErrRemoteMonitorStateV1
	}
	defer releaseRelationAdmissionV1(subject)
	index, record, generation, ok := runtimeState.relations.reserveMonitorV1()
	if !ok || index >= runtimeState.config.MonitorSlots {
		if ok {
			runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		}
		return 0, RemoteMonitorReceiptV1{}, ErrRemoteMonitorResourceV1
	}
	if !reserveRelationCountV1(
		&subject.Root,
		relationIncomingMonitorCountShiftV1,
		10,
		uint64(RemoteMonitorSubjectLimitV1),
	) {
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return 0, RemoteMonitorReceiptV1{}, ErrRemoteMonitorResourceV1
	}
	handle, _ := runtimeabi.EncodeRelationHandleV1(
		index,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	subjectSlot, ok := insertRelationIndexV1(subject.incoming[:], handle)
	if !ok {
		releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return 0, RemoteMonitorReceiptV1{}, ErrRemoteMonitorResourceV1
	}
	token := RemoteMonitorTokenV1(command, subject.Root.CreationEpoch)
	if zeroDigestV1(token) {
		removeRelationIndexV1(subject.incoming[:], subjectSlot, handle)
		releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return 0, RemoteMonitorReceiptV1{}, ErrRemoteMonitorStateV1
	}
	leaseDeadline, valid := checkedAddRemoteTimeV1(nowNS, RemoteLifecycleLeaseExpiryNSV1)
	if !valid {
		removeRelationIndexV1(subject.incoming[:], subjectSlot, handle)
		releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
		runtimeState.relations.rollbackReservedMonitorV1(record, generation)
		return 0, RemoteMonitorReceiptV1{}, ErrRemoteMonitorStateV1
	}
	record.RelationSequence = runtimeState.relations.nextSequenceV1()
	record.OwnerRef = command.OwnerRef
	record.SubjectRef = subject.Ref
	record.OwnerCreationEpoch = command.OwnerCreationEpoch
	record.SubjectCreationEpoch = subject.Root.CreationEpoch
	record.OwnerIndexSlot = runtimeabi.RelationIndexNoneV1
	record.SubjectIndexSlot = subjectSlot
	record.RemoteMonitorToken = token
	if err := publishReservedMonitorV1(record, generation); err != nil {
		return 0, RemoteMonitorReceiptV1{}, err
	}
	runtimeState.meta[index] = remoteMonitorMetaV1{
		direction:            RemoteMonitorDirectionSubjectV1,
		state:                RemoteMonitorLifecycleActiveV1,
		generation:           generation,
		monitorID:            command.MonitorID,
		subject:              subject,
		remoteNode:           command.OwnerNode,
		ownerCreationEpoch:   command.OwnerCreationEpoch,
		subjectCreationEpoch: subject.Root.CreationEpoch,
		proxyHandle:          proxy.ObjectHandle,
		leaseDeadlineNS:      leaseDeadline,
		nextRenewNS:          leaseDeadline,
	}
	receipt := RemoteMonitorReceiptV1{
		MonitorID:            command.MonitorID,
		OwnerRef:             command.OwnerRef,
		OwnerCreationEpoch:   command.OwnerCreationEpoch,
		SubjectRef:           subject.Ref,
		SubjectCreationEpoch: subject.Root.CreationEpoch,
		Token:                token,
		StateSequence:        runtimeState.nextSequenceV1(),
	}
	return handle, receipt, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) CloseRemoteMonitorNodeV1(
	identity runtimeabi.NodeIdentityV1,
	reason uint32,
) error {
	if runtimeState == nil || !validRemoteNodeIdentityV1(identity) || reason == 0 || reason > 8 {
		return ErrRemoteMonitorIdentityV1
	}
	for index := range runtimeState.meta {
		meta := &runtimeState.meta[index]
		if meta.direction == RemoteMonitorDirectionNoneV1 || meta.remoteNode != identity {
			continue
		}
		handle, _ := runtimeabi.EncodeRelationHandleV1(
			uint32(index),
			runtimeabi.RelationKindMonitorV1,
			meta.generation,
		)
		record := &runtimeState.relations.monitors[index]
		switch meta.direction {
		case RemoteMonitorDirectionOwnerV1:
			switch meta.state {
			case RemoteMonitorLifecycleActiveV1:
				if err := runtimeState.terminalizeRemoteOwnerV1(
					record,
					handle,
					runtimeabi.ExitReasonNodeDownV1,
					int32(reason),
				); err != nil {
					return err
				}
			case RemoteMonitorLifecycleReservingV1:
				_, err := runtimeState.CancelRemoteMonitorReservingV1(
					meta.owner, handle, record,
				)
				if err != nil {
					return err
				}
			}
		case RemoteMonitorDirectionSubjectV1:
			if meta.state != RemoteMonitorLifecycleActiveV1 {
				continue
			}
			if err := runtimeState.expireRemoteSubjectV1(
				uint32(index), handle, record,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (runtimeState *RemoteMonitorRuntimeV1) RenewRemoteMonitorsV1(
	nowNS uint64,
) (RenewalPlanV1, error) {
	if runtimeState == nil {
		return RenewalPlanV1{}, ErrRemoteMonitorConfigV1
	}
	var nodes [RemoteLifecycleRenewNodeLimitV1]runtimeabi.NodeIdentityV1
	var rows [RemoteLifecycleRenewNodeLimitV1]uint32
	nodeCount := uint32(0)
	for index := range runtimeState.meta {
		meta := &runtimeState.meta[index]
		if meta.direction != RemoteMonitorDirectionOwnerV1 ||
			meta.state != RemoteMonitorLifecycleActiveV1 || nowNS < meta.nextRenewNS {
			continue
		}
		nodeIndex := nodeCount
		for candidate := uint32(0); candidate < nodeCount; candidate++ {
			if nodes[candidate] == meta.remoteNode {
				nodeIndex = candidate
				break
			}
		}
		if nodeIndex == nodeCount {
			if nodeCount == RemoteLifecycleRenewNodeLimitV1 {
				return RenewalPlanV1{}, ErrRemoteMonitorResourceV1
			}
			nodes[nodeCount] = meta.remoteNode
			nodeCount++
		}
		rows[nodeIndex]++
	}
	plan, err := PlanRemoteLifecycleRenewalsV1(rows[:nodeCount])
	if err != nil {
		return RenewalPlanV1{}, err
	}
	for index := range runtimeState.meta {
		meta := &runtimeState.meta[index]
		if meta.direction != RemoteMonitorDirectionOwnerV1 ||
			meta.state != RemoteMonitorLifecycleActiveV1 || nowNS < meta.nextRenewNS {
			continue
		}
		record := &runtimeState.relations.monitors[index]
		runtimeState.controls[index] = RemoteMonitorControlObligationV1{
			Kind:       RemoteMonitorControlRenewV1,
			Direction:  RemoteMonitorDirectionOwnerV1,
			Generation: meta.generation,
			MonitorID:  meta.monitorID,
			Token:      record.RemoteMonitorToken,
			OwnerRef:   record.OwnerRef,
			SubjectRef: record.SubjectRef,
			Sequence:   runtimeState.nextSequenceV1(),
		}
		meta.nextRenewNS, _ = checkedAddRemoteTimeV1(
			nowNS, RemoteLifecycleRenewPeriodNSV1,
		)
	}
	return plan, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) ExpireRemoteMonitorSubjectsV1(
	nowNS uint64,
) error {
	if runtimeState == nil {
		return ErrRemoteMonitorConfigV1
	}
	for index := range runtimeState.meta {
		meta := &runtimeState.meta[index]
		if meta.direction != RemoteMonitorDirectionSubjectV1 ||
			meta.state != RemoteMonitorLifecycleActiveV1 || nowNS < meta.leaseDeadlineNS {
			continue
		}
		handle, err := runtimeabi.EncodeRelationHandleV1(
			uint32(index), runtimeabi.RelationKindMonitorV1, meta.generation,
		)
		if err != nil {
			return ErrRemoteMonitorStateV1
		}
		if err := runtimeState.expireRemoteSubjectV1(
			uint32(index), handle, &runtimeState.relations.monitors[index],
		); err != nil {
			return err
		}
	}
	return nil
}

func (runtimeState *RemoteMonitorRuntimeV1) CancelRemoteMonitorReservingV1(
	owner *RelationActorV1,
	handle runtimeabi.RelationHandleV1,
	record *runtimeabi.MonitorRecordV1,
) (DemonitorStatusV1, error) {
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok || owner == nil || record != &runtimeState.relations.monitors[index] {
		return DemonitorStatusStaleV1, nil
	}
	meta := &runtimeState.meta[index]
	if meta.generation != generation || meta.direction != RemoteMonitorDirectionOwnerV1 ||
		meta.state != RemoteMonitorLifecycleReservingV1 || record.OwnerRef != owner.Ref ||
		record.SubjectRef.RouteIndex == 0 || record.RemoteMonitorToken != [32]byte{} {
		return 0, ErrRemoteMonitorStateV1
	}
	reserving, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateReservingV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	canceling, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateCancelingV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	if !record.Control.CompareAndSwap(reserving, canceling) {
		return DemonitorStatusStaleV1, nil
	}
	runtimeState.controls[index] = RemoteMonitorControlObligationV1{
		Kind:       RemoteMonitorControlCancelV1,
		Direction:  RemoteMonitorDirectionOwnerV1,
		Generation: generation,
		MonitorID:  meta.monitorID,
		OwnerRef:   record.OwnerRef,
		SubjectRef: record.SubjectRef,
		Sequence:   runtimeState.nextSequenceV1(),
	}
	if !removeRelationIndexV1(owner.monitors[:], record.OwnerIndexSlot, handle) {
		return 0, ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
	runtimeState.relations.cancelCreditV1(loadSystemCreditHandleV1(&record.ReservedCredit))
	if err := closeRelationRecordV1(
		&record.Control,
		runtimeabi.RelationKindMonitorV1,
		generation,
		runtimeabi.RelationStateCancelingV1,
	); err != nil {
		return 0, err
	}
	scrubMonitorRecordV1(record)
	initializeClosedMonitorControlV1(record, generation)
	meta.state = RemoteMonitorLifecycleCancelingV1
	meta.resolutionLive = false
	return DemonitorStatusRemovedV1, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) AcknowledgeRemoteMonitorControlV1(
	control RemoteMonitorControlObligationV1,
) error {
	if runtimeState == nil || control.Kind == RemoteMonitorControlNoneV1 {
		return ErrRemoteMonitorIdentityV1
	}
	for index := range runtimeState.controls {
		if runtimeState.controls[index] != control {
			continue
		}
		meta := &runtimeState.meta[index]
		if meta.generation != control.Generation ||
			meta.state != RemoteMonitorLifecycleCancelingV1 &&
				meta.state != RemoteMonitorLifecycleDownPendingV1 {
			return ErrRemoteMonitorStaleV1
		}
		runtimeState.recycleRemoteMonitorMetaV1(uint32(index))
		return nil
	}
	return ErrRemoteMonitorStaleV1
}

func (runtimeState *RemoteMonitorRuntimeV1) QueueRemoteMonitorCancelV1(
	handle runtimeabi.RelationHandleV1,
	record *runtimeabi.MonitorRecordV1,
) error {
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok || record != &runtimeState.relations.monitors[index] {
		return ErrRemoteMonitorStaleV1
	}
	meta := &runtimeState.meta[index]
	if meta.generation != generation || meta.direction != RemoteMonitorDirectionOwnerV1 ||
		meta.state != RemoteMonitorLifecycleActiveV1 || zeroDigestV1(record.RemoteMonitorToken) {
		return ErrRemoteMonitorStateV1
	}
	runtimeState.controls[index] = RemoteMonitorControlObligationV1{
		Kind:       RemoteMonitorControlCancelV1,
		Direction:  RemoteMonitorDirectionOwnerV1,
		Generation: generation,
		MonitorID:  meta.monitorID,
		Token:      record.RemoteMonitorToken,
		OwnerRef:   record.OwnerRef,
		SubjectRef: record.SubjectRef,
		Sequence:   runtimeState.nextSequenceV1(),
	}
	meta.state = RemoteMonitorLifecycleCancelingV1
	return nil
}

func (runtimeState *RemoteMonitorRuntimeV1) RemoteMonitorEventConsumedV1(
	handle runtimeabi.RelationHandleV1,
) error {
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok {
		return nil
	}
	meta := &runtimeState.meta[index]
	if meta.direction == RemoteMonitorDirectionNoneV1 {
		return nil
	}
	if meta.generation != generation || meta.direction != RemoteMonitorDirectionOwnerV1 ||
		meta.state != RemoteMonitorLifecycleTerminalV1 {
		return ErrRemoteMonitorStaleV1
	}
	runtimeState.recycleRemoteMonitorMetaV1(index)
	return nil
}

func (runtimeState *RemoteMonitorRuntimeV1) TerminalizeRemoteMonitorSubjectV1(
	record *runtimeabi.MonitorRecordV1,
	handle runtimeabi.RelationHandleV1,
	subject *RelationActorV1,
	reason runtimeabi.ExitReasonKindV1,
	code int32,
) error {
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok || record != &runtimeState.relations.monitors[index] || subject == nil {
		return ErrRemoteMonitorStaleV1
	}
	meta := &runtimeState.meta[index]
	if meta.generation != generation || meta.direction != RemoteMonitorDirectionSubjectV1 ||
		meta.state != RemoteMonitorLifecycleActiveV1 || meta.subject != subject ||
		zeroDigestV1(record.RemoteMonitorToken) {
		return ErrRemoteMonitorStateV1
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
	if !removeRelationIndexV1(subject.incoming[:], record.SubjectIndexSlot, handle) {
		return ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&subject.Root, relationIncomingMonitorCountShiftV1, 10)
	runtimeState.controls[index] = RemoteMonitorControlObligationV1{
		Kind:       RemoteMonitorControlDownV1,
		Direction:  RemoteMonitorDirectionSubjectV1,
		Generation: generation,
		MonitorID:  meta.monitorID,
		Token:      record.RemoteMonitorToken,
		OwnerRef:   record.OwnerRef,
		SubjectRef: record.SubjectRef,
		ReasonKind: reason,
		ReasonCode: code,
		Sequence:   runtimeState.nextSequenceV1(),
	}
	record.TerminalReasonKind = uint32(reason)
	record.TerminalReasonCode = code
	if err := closeRelationRecordV1(
		&record.Control,
		runtimeabi.RelationKindMonitorV1,
		generation,
		runtimeabi.RelationStateTerminalClaimedV1,
	); err != nil {
		return err
	}
	scrubMonitorRecordV1(record)
	initializeClosedMonitorControlV1(record, generation)
	meta.state = RemoteMonitorLifecycleDownPendingV1
	meta.subject = nil
	return nil
}

func (runtimeState *RemoteMonitorRuntimeV1) terminalizeRemoteOwnerV1(
	record *runtimeabi.MonitorRecordV1,
	handle runtimeabi.RelationHandleV1,
	reason runtimeabi.ExitReasonKindV1,
	code int32,
) error {
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok {
		return ErrRemoteMonitorStaleV1
	}
	meta := &runtimeState.meta[index]
	if meta.direction != RemoteMonitorDirectionOwnerV1 ||
		meta.state != RemoteMonitorLifecycleActiveV1 ||
		zeroDigestV1(record.RemoteMonitorToken) {
		return ErrRemoteMonitorStateV1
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
	credit := loadSystemCreditHandleV1(&record.ReservedCredit)
	owner := runtimeState.relations.creditOwnerV1(credit)
	if owner == nil || owner != meta.owner || record.OwnerRef != owner.Ref ||
		!removeRelationIndexV1(owner.monitors[:], record.OwnerIndexSlot, handle) {
		return ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&owner.Root, relationOwnedMonitorCountShiftV1, 8)
	record.TerminalReasonKind = uint32(reason)
	record.TerminalReasonCode = code
	event := runtimeabi.SystemEventV1{
		CreditHandle:   credit,
		Kind:           uint32(runtimeabi.SystemEventDownV1),
		Flags:          runtimeabi.SystemEventFlagRemoteV1,
		RelationHandle: handle,
		SubjectRef:     record.SubjectRef,
		NodeID:         meta.remoteNode.NodeID,
		ReasonKind:     uint32(reason),
		NodeEpoch:      meta.remoteNode.NodeEpoch,
		ReasonCode:     code,
	}
	meta.state = RemoteMonitorLifecycleTerminalV1
	return runtimeState.relations.publishTerminalEventV1(claimed, &record.Control, event)
}

func (runtimeState *RemoteMonitorRuntimeV1) expireRemoteSubjectV1(
	index uint32,
	handle runtimeabi.RelationHandleV1,
	record *runtimeabi.MonitorRecordV1,
) error {
	meta := &runtimeState.meta[index]
	if meta.subject == nil ||
		!removeRelationIndexV1(meta.subject.incoming[:], record.SubjectIndexSlot, handle) {
		return ErrActorRelationCorruptV1
	}
	releaseRelationCountV1(&meta.subject.Root, relationIncomingMonitorCountShiftV1, 10)
	_, _, generation, _ := runtimeabi.DecodeRelationHandleV1(handle)
	active, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	canceling, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateCancelingV1,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	if !record.Control.CompareAndSwap(active, canceling) {
		return ErrRemoteMonitorStateV1
	}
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
	runtimeState.recycleRemoteMonitorMetaV1(index)
	return nil
}

func (runtimeState *RemoteMonitorRuntimeV1) ownerMonitorForResolutionV1(
	resolution RemoteResolutionHandleV1,
) (uint32, *runtimeabi.MonitorRecordV1, *remoteMonitorMetaV1, runtimeabi.RelationHandleV1, error) {
	if runtimeState == nil || resolution.Kind != RemoteResolutionMonitorCreateV1 ||
		resolution.ReservedZero != 0 {
		return 0, nil, nil, 0, ErrRemoteMonitorStaleV1
	}
	handle := runtimeabi.RelationHandleV1(resolution.ObjectHandle)
	index, generation, ok := decodeMonitorHandleV1(handle, uint32(len(runtimeState.meta)))
	if !ok {
		return 0, nil, nil, 0, ErrRemoteMonitorStaleV1
	}
	meta := &runtimeState.meta[index]
	if meta.generation != generation || meta.direction != RemoteMonitorDirectionOwnerV1 ||
		!meta.resolutionLive {
		return 0, nil, nil, 0, ErrRemoteMonitorStaleV1
	}
	return index, &runtimeState.relations.monitors[index], meta, handle, nil
}

func (runtimeState *RemoteMonitorRuntimeV1) recycleRemoteMonitorMetaV1(index uint32) {
	meta := &runtimeState.meta[index]
	if runtimeState.outboundBytes >= 256 && meta.direction == RemoteMonitorDirectionOwnerV1 {
		runtimeState.outboundBytes -= 256
	}
	runtimeState.controls[index] = RemoteMonitorControlObligationV1{}
	runtimeState.meta[index] = remoteMonitorMetaV1{}
}

func (runtimeState *RemoteMonitorRuntimeV1) nextSequenceV1() uint64 {
	if runtimeState.sequence == ^uint64(0) {
		runtimeState.admissionClosed = true
		return 0
	}
	runtimeState.sequence++
	return runtimeState.sequence
}

func decodeMonitorHandleV1(
	handle runtimeabi.RelationHandleV1,
	limit uint32,
) (uint32, uint32, bool) {
	index, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	return index, generation, ok && kind == runtimeabi.RelationKindMonitorV1 && index < limit
}

func validRemoteNodeIdentityV1(identity runtimeabi.NodeIdentityV1) bool {
	return identity.RouteIndex != 0 &&
		identity.RouteIndex <= runtimeabi.ActorStaticABIMaxRemoteRoutesV1 &&
		identity.NodeID != 0 && identity.RouteGeneration != 0 && identity.NodeEpoch != 0 &&
		identity.ReservedZero == 0
}

func RemoteMonitorTokenV1(command RemoteMonitorCommandV1, subjectCreationEpoch uint64) [32]byte {
	digest := sha256.New()
	digest.Write([]byte("tetra.actor.remote-monitor-token.v1\x00"))
	digest.Write(command.ClusterDigest[:])
	digest.Write(command.MonitorID[:])
	writeU32BEV1(digest, command.OwnerNode.NodeID)
	writeU64BEV1(digest, command.OwnerNode.NodeEpoch)
	writeU32BEV1(digest, command.OwnerRef.ActorSlot)
	writeU64BEV1(digest, command.OwnerRef.Generation)
	writeU64BEV1(digest, command.OwnerCreationEpoch)
	writeU32BEV1(digest, command.SubjectNode.NodeID)
	writeU64BEV1(digest, command.SubjectNode.NodeEpoch)
	writeU32BEV1(digest, command.SubjectRef.ActorSlot)
	writeU64BEV1(digest, command.SubjectRef.Generation)
	writeU64BEV1(digest, subjectCreationEpoch)
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result
}

type byteWriterV1 interface {
	Write([]byte) (int, error)
}

func writeU32BEV1(writer byteWriterV1, value uint32) {
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], value)
	_, _ = writer.Write(raw[:])
}

func writeU64BEV1(writer byteWriterV1, value uint64) {
	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], value)
	_, _ = writer.Write(raw[:])
}

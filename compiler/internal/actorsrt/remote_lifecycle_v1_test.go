package actorsrt

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestRemoteSpawnAuthorityConsumesExecutableClosureV1(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	authority, err := LoadRemoteAuthorityV1(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := authority.ValidateV1(); err != nil {
		t.Fatal(err)
	}
	if authority.String() != ActorLanguageSourceAPISHA256V1+"/"+
		ActorLanguagePhysicalABISHA256V1+"/"+ActorRelationsPhysicalABISHA256V1+"/"+
		ActorWirePhysicalABISHA256V1+"/"+ActorDistributionPhysicalABISHA256V1 {
		t.Fatal("five-digest authority binding changed")
	}
}

func TestRemoteSpawnRegistryRejectsCollisionsAndBindsOuterDigestV1(t *testing.T) {
	authority := remoteAuthorityFixtureV1()
	program := digestFixtureV1(20)
	profile := digestFixtureV1(21)
	row := remoteEntryRowFixtureV1(RemoteEntryMinimumV1, program, profile)
	registry, err := NewRemoteActorEntryRegistryV1(
		authority, program, profile, []RemoteActorEntryRowV1{row},
	)
	if err != nil {
		t.Fatal(err)
	}
	if zeroDigestV1(registry.RegistryDigestV1()) {
		t.Fatal("outer registry digest is zero")
	}
	entry, err := registry.EntryV1(RemoteEntryMinimumV1)
	if err != nil || entry.entryID != RemoteEntryMinimumV1 || entry.reservedZero != 0 {
		t.Fatalf("entry lookup = %#v, %v", entry, err)
	}
	duplicate := row
	if _, err := NewRemoteActorEntryRegistryV1(
		authority,
		program,
		profile,
		[]RemoteActorEntryRowV1{row, duplicate},
	); !errors.Is(err, ErrRemoteEntryRegistryV1) {
		t.Fatalf("duplicate registry error = %v", err)
	}
}

func TestRemoteSpawnPublishesLeaseRootBeforeIDAndClaimsOnceV1(t *testing.T) {
	relations, owner := remoteRelationOwnerFixtureV1(t, 1)
	registry, entry := remoteRegistryFixtureV1(t)
	runtimeState, err := NewRemoteSpawnRuntimeV1(
		relations,
		remoteAuthorityFixtureV1(),
		registry,
		remoteSpawnConfigFixtureV1(2),
	)
	if err != nil {
		t.Fatal(err)
	}
	target := remoteNodeFixtureV1(1)
	original := []byte("state-v1")
	state := RemoteStateOwnerV1{Bytes: append([]byte(nil), original...)}
	handle, err := runtimeState.BeginRemoteSpawnV1(owner, target, entry, &state, 100)
	if err != nil {
		t.Fatal(err)
	}
	if state.Bytes != nil {
		t.Fatal("compiler-visible source still owns quarantined bytes")
	}
	rootHandle := owner.Root.RemoteLeaseRoot.Load()
	if rootHandle == 0 {
		t.Fatal("lease root was not published")
	}
	index := handleIndexV1(handle.ObjectHandle)
	meta := &runtimeState.meta[index]
	if runtimeState.pages[meta.rootIndex].Handles[meta.rootPageSlot].Load() != handle.ObjectHandle {
		t.Fatal("pending supervisor was not inserted in source root")
	}
	if runtimeState.supervisors[index].SpawnID == [16]byte{} {
		t.Fatal("spawn ID was not allocated after insertion")
	}
	if !bytes.Equal(runtimeState.meta[index].quarantined, original) ||
		!bytes.Equal(runtimeState.meta[index].encoded, original) {
		t.Fatal("quarantine and deterministic encoded owner differ")
	}
	if err := runtimeState.MarkRemoteSpawnPrepareHandoffV1(handle, 101); err != nil {
		t.Fatal(err)
	}
	child := runtimeabi.ActorRefV1{ActorSlot: 9, RouteIndex: target.RouteIndex, Generation: 4}
	receipt := RemoteSpawnPreparedReceiptV1{
		SpawnID:             runtimeState.supervisors[index].SpawnID,
		EntryContractDigest: runtimeState.supervisors[index].EntryContractDigest,
		EncodedStateDigest:  runtimeState.supervisors[index].EncodedStateDigest,
		LeaseToken:          digestFixtureV1(31),
		ChildRef:            child,
		ChildCreationEpoch:  7,
	}
	if err := runtimeState.ApplyRemoteSpawnPreparedV1(handle, receipt); err != nil {
		t.Fatal(err)
	}
	if err := runtimeState.MarkRemoteSpawnClaimHandoffV1(handle); err != nil {
		t.Fatal(err)
	}
	beforeLeaseSequence := runtimeState.supervisors[index].LeaseSequence
	_, err = runtimeState.ApplyRemoteSpawnAckV1(&handle, 0, 102)
	if !errors.Is(err, ErrRemoteSpawnStateV1) {
		t.Fatalf("zero publication sequence error = %v", err)
	}
	if runtimeState.supervisors[index].LeaseSequence != beforeLeaseSequence {
		t.Fatal("zero-sequence ACK mutated supervisor")
	}
	actualChild, err := runtimeState.ApplyRemoteSpawnAckV1(&handle, 41, 102)
	if err != nil || actualChild != child {
		t.Fatalf("ACK = %#v, %v", actualChild, err)
	}
	if handle != (RemoteResolutionHandleV1{}) || runtimeState.meta[index].quarantined != nil ||
		runtimeState.meta[index].encoded != nil || runtimeState.usage.pending != 0 ||
		runtimeState.usage.quarantineBytes != 0 || runtimeState.usage.encodedBytes != 0 {
		t.Fatal("ACK did not commit and release source ownership exactly once")
	}
	if err := relations.ExitActorV1(owner, runtimeabi.ExitReasonNormalV1, 0); err != nil {
		t.Fatal(err)
	}
	if owner.Root.RemoteLeaseRoot.Load() != 0 ||
		runtimeState.meta[index].state != RemoteSpawnSourceTombstoneV1 ||
		runtimeState.controls[index].Kind != RemoteSpawnControlRevokeV1 {
		t.Fatal("source cleanup did not durably revoke and detach")
	}
}

func TestRemoteSpawnDefiniteNonCommitReturnsOwnerButHorizonNeverDoesV1(t *testing.T) {
	newPending := func(t *testing.T) (*RemoteSpawnRuntimeV1, RemoteResolutionHandleV1, []byte) {
		t.Helper()
		relations, owner := remoteRelationOwnerFixtureV1(t, 2)
		registry, entry := remoteRegistryFixtureV1(t)
		runtimeState, err := NewRemoteSpawnRuntimeV1(
			relations,
			remoteAuthorityFixtureV1(),
			registry,
			remoteSpawnConfigFixtureV1(1),
		)
		if err != nil {
			t.Fatal(err)
		}
		original := []byte("return-me")
		state := RemoteStateOwnerV1{Bytes: append([]byte(nil), original...)}
		handle, err := runtimeState.BeginRemoteSpawnV1(owner, remoteNodeFixtureV1(1), entry, &state, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := runtimeState.MarkRemoteSpawnPrepareHandoffV1(handle, 1); err != nil {
			t.Fatal(err)
		}
		return runtimeState, handle, original
	}

	runtimeState, handle, original := newPending(t)
	index := handleIndexV1(handle.ObjectHandle)
	proof := RemoteSpawnNonCommitProofV1{
		SpawnID:             runtimeState.supervisors[index].SpawnID,
		EntryContractDigest: runtimeState.supervisors[index].EntryContractDigest,
		EncodedStateDigest:  runtimeState.supervisors[index].EncodedStateDigest,
		RetainedUntilNS:     RemoteLifecycleResolutionHorizonNSV1,
	}
	returned, err := runtimeState.ApplyRemoteSpawnNotCommittedV1(&handle, proof, 2)
	if err != nil || !bytes.Equal(returned.Bytes, original) {
		t.Fatalf("definite noncommit = %q, %v", returned.Bytes, err)
	}

	runtimeState, handle, _ = newPending(t)
	status, pending, err := runtimeState.ResolveRemoteSpawnV1(
		&handle, RemoteLifecycleResolutionHorizonNSV1,
	)
	if err != nil || status != RemoteSpawnResolveRevokedIndeterminateV1 ||
		pending != (RemoteResolutionHandleV1{}) || handle != (RemoteResolutionHandleV1{}) {
		t.Fatalf("horizon = %v %#v %#v %v", status, pending, handle, err)
	}
}

func TestRemoteSpawnCapPlusOneConservesEveryParentV1(t *testing.T) {
	relations, owner := remoteRelationOwnerFixtureV1(t, 3)
	registry, entry := remoteRegistryFixtureV1(t)
	config := remoteSpawnConfigFixtureV1(1)
	runtimeState, err := NewRemoteSpawnRuntimeV1(
		relations,
		remoteAuthorityFixtureV1(),
		registry,
		config,
	)
	if err != nil {
		t.Fatal(err)
	}
	first := RemoteStateOwnerV1{Bytes: []byte("a")}
	_, err = runtimeState.BeginRemoteSpawnV1(
		owner, remoteNodeFixtureV1(1), entry, &first, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	before := runtimeState.usage
	second := RemoteStateOwnerV1{Bytes: []byte("b")}
	_, err = runtimeState.BeginRemoteSpawnV1(
		owner, remoteNodeFixtureV1(1), entry, &second, 0,
	)
	if !errors.Is(err, ErrRemoteSpawnResourceV1) {
		t.Fatalf("cap+one error = %v", err)
	}
	if !bytes.Equal(second.Bytes, []byte("b")) || runtimeState.usage.global != before.global ||
		runtimeState.usage.pending != before.pending ||
		runtimeState.usage.quarantineBytes != before.quarantineBytes ||
		runtimeState.usage.encodedBytes != before.encodedBytes {
		t.Fatal("cap+one consumed ownership or parent credit")
	}
}

func TestRemoteMonitorAckActivatesBeforeOrderedDownAndUsesSystemCreditV1(t *testing.T) {
	relations, owner := remoteRelationOwnerFixtureV1(t, 4)
	monitorRuntime, err := NewRemoteMonitorRuntimeV1(relations, RemoteMonitorRuntimeConfigV1{
		SourceNodeEpoch:    70,
		MonitorSlots:       8,
		OutboundProxyBytes: 2 * 256,
	})
	if err != nil {
		t.Fatal(err)
	}
	node := remoteNodeFixtureV1(2)
	target := runtimeabi.ActorRefV1{ActorSlot: 20, RouteIndex: node.RouteIndex, Generation: 21}
	resolution, err := monitorRuntime.BeginRemoteMonitorV1(owner, node, target, 0)
	if err != nil {
		t.Fatal(err)
	}
	handle := runtimeabi.RelationHandleV1(resolution.ObjectHandle)
	index, _, _ := decodeMonitorHandleV1(handle, uint32(len(monitorRuntime.meta)))
	record := &relations.monitors[index]
	if record.RemoteMonitorToken != [32]byte{} {
		t.Fatal("RESERVING monitor has a token")
	}
	down := RemoteMonitorReceiptV1{
		MonitorID:            monitorRuntime.meta[index].monitorID,
		OwnerRef:             owner.Ref,
		OwnerCreationEpoch:   owner.Root.CreationEpoch,
		SubjectRef:           target,
		SubjectCreationEpoch: 99,
		Token:                digestFixtureV1(41),
		TerminalReasonKind:   runtimeabi.ExitReasonNodeDownV1,
		TerminalReasonCode:   5,
		StateSequence:        2,
	}
	err = monitorRuntime.ApplyRemoteMonitorDownV1(handle, down)
	if !errors.Is(err, ErrRemoteMonitorOrderV1) {
		t.Fatalf("DOWN-before-ACK error = %v", err)
	}
	ack := down
	ack.TerminalReasonKind = 0
	ack.TerminalReasonCode = 0
	ack.StateSequence = 1
	monitorHandle, status, err := monitorRuntime.ApplyRemoteMonitorAckV1(&resolution, ack, 1)
	if err != nil || status != MonitorStatusMonitoringV1 || monitorHandle != handle {
		t.Fatalf("ACK = %v %#x %v", status, monitorHandle, err)
	}
	if resolution != (RemoteResolutionHandleV1{}) || record.RemoteMonitorToken == [32]byte{} {
		t.Fatal("ACK did not publish a token-bearing ACTIVE owner half")
	}
	plan, err := monitorRuntime.RenewRemoteMonitorsV1(1 + RemoteLifecycleRenewPeriodNSV1)
	if err != nil || plan.RowCount != 1 || plan.FrameCount != 1 ||
		monitorRuntime.controls[index].Kind != RemoteMonitorControlRenewV1 {
		t.Fatalf("monitor renewal = %#v, %v", plan, err)
	}
	if err := monitorRuntime.ApplyRemoteMonitorDownV1(handle, down); err != nil {
		t.Fatal(err)
	}
	event, present, err := relations.ReceiveSystemEventV1(owner)
	if err != nil || !present {
		t.Fatalf("receive remote DOWN = %#v %v %v", event, present, err)
	}
	if event.Kind != uint32(runtimeabi.SystemEventDownV1) ||
		event.Flags != runtimeabi.SystemEventFlagRemoteV1 || event.SubjectRef != target ||
		event.ReasonKind != uint32(runtimeabi.ExitReasonNodeDownV1) || event.ReasonCode != 5 {
		t.Fatalf("remote DOWN event = %#v", event)
	}
}

func TestRemoteMonitorDestinationProxyProofPrecedesSubjectHalfAndExitQueuesDownV1(t *testing.T) {
	relations, subject := remoteRelationOwnerFixtureV1(t, 5)
	monitorRuntime, err := NewRemoteMonitorRuntimeV1(relations, RemoteMonitorRuntimeConfigV1{
		SourceNodeEpoch:    80,
		MonitorSlots:       8,
		OutboundProxyBytes: 256,
	})
	if err != nil {
		t.Fatal(err)
	}
	ownerNode := remoteNodeFixtureV1(3)
	ownerRef := runtimeabi.ActorRefV1{ActorSlot: 22, RouteIndex: ownerNode.RouteIndex, Generation: 23}
	command := RemoteMonitorCommandV1{
		ClusterDigest:      [16]byte{1},
		MonitorID:          [16]byte{2},
		OwnerNode:          ownerNode,
		OwnerRef:           ownerRef,
		OwnerCreationEpoch: 24,
		SubjectNode:        runtimeabi.NodeIdentityV1{NodeID: 7, NodeEpoch: 8},
		SubjectRef:         subject.Ref,
	}
	if _, _, err := monitorRuntime.ReserveRemoteMonitorSubjectV1(
		subject,
		command,
		RemoteMonitorProxyProofV1{},
		0,
	); !errors.Is(err, ErrRemoteMonitorIdentityV1) {
		t.Fatalf("missing proxy proof error = %v", err)
	}
	handle, ack, err := monitorRuntime.ReserveRemoteMonitorSubjectV1(
		subject,
		command,
		RemoteMonitorProxyProofV1{ObjectHandle: 40, Generation: 1},
		0,
	)
	if err != nil || zeroDigestV1(ack.Token) || ack.StateSequence == 0 {
		t.Fatalf("subject attachment ACK = %#v, %v", ack, err)
	}
	index, _, _ := decodeMonitorHandleV1(handle, uint32(len(monitorRuntime.meta)))
	if monitorRuntime.meta[index].state != RemoteMonitorLifecycleActiveV1 {
		t.Fatal("subject half is not ACTIVE before ACK")
	}
	if err := relations.ExitActorV1(subject, runtimeabi.ExitReasonErrorV1, 44); err != nil {
		t.Fatal(err)
	}
	control := monitorRuntime.controls[index]
	if control.Kind != RemoteMonitorControlDownV1 || control.Token != ack.Token ||
		control.ReasonKind != runtimeabi.ExitReasonErrorV1 || control.ReasonCode != 44 {
		t.Fatalf("broker DOWN obligation = %#v", control)
	}
}

func TestRemoteMonitorNodeLossClosesActiveAndZeroTokenDifferentlyV1(t *testing.T) {
	relations, owner := remoteRelationOwnerFixtureV1(t, 6)
	monitorRuntime, err := NewRemoteMonitorRuntimeV1(relations, RemoteMonitorRuntimeConfigV1{
		SourceNodeEpoch:    90,
		MonitorSlots:       8,
		OutboundProxyBytes: 2 * 256,
	})
	if err != nil {
		t.Fatal(err)
	}
	node := remoteNodeFixtureV1(4)
	target := runtimeabi.ActorRefV1{ActorSlot: 30, RouteIndex: node.RouteIndex, Generation: 31}
	activeResolution, err := monitorRuntime.BeginRemoteMonitorV1(owner, node, target, 0)
	if err != nil {
		t.Fatal(err)
	}
	activeIndex, _, _ := decodeMonitorHandleV1(
		runtimeabi.RelationHandleV1(activeResolution.ObjectHandle),
		uint32(len(monitorRuntime.meta)),
	)
	ack := RemoteMonitorReceiptV1{
		MonitorID:            monitorRuntime.meta[activeIndex].monitorID,
		OwnerRef:             owner.Ref,
		OwnerCreationEpoch:   owner.Root.CreationEpoch,
		SubjectRef:           target,
		SubjectCreationEpoch: 32,
		Token:                digestFixtureV1(51),
		StateSequence:        1,
	}
	if _, _, err := monitorRuntime.ApplyRemoteMonitorAckV1(&activeResolution, ack, 1); err != nil {
		t.Fatal(err)
	}
	reserving, err := monitorRuntime.BeginRemoteMonitorV1(owner, node, target, 2)
	if err != nil {
		t.Fatal(err)
	}
	reservingIndex, _, _ := decodeMonitorHandleV1(
		runtimeabi.RelationHandleV1(reserving.ObjectHandle),
		uint32(len(monitorRuntime.meta)),
	)
	if err := monitorRuntime.CloseRemoteMonitorNodeV1(node, 6); err != nil {
		t.Fatal(err)
	}
	if monitorRuntime.meta[activeIndex].state != RemoteMonitorLifecycleTerminalV1 {
		t.Fatal("ACTIVE owner did not publish NODE_DOWN")
	}
	if monitorRuntime.meta[reservingIndex].state != RemoteMonitorLifecycleCancelingV1 ||
		monitorRuntime.controls[reservingIndex].Token != [32]byte{} {
		t.Fatal("zero-token RESERVING owner did not close indeterminately")
	}
	event, present, err := relations.ReceiveSystemEventV1(owner)
	if err != nil || !present || event.ReasonKind != uint32(runtimeabi.ExitReasonNodeDownV1) ||
		event.ReasonCode != 6 {
		t.Fatalf("node-loss event = %#v %v %v", event, present, err)
	}
}

func TestRemoteMonitorTwoProcessRuntimeV1(t *testing.T) {
	requestPath := os.Getenv("TETRA_REMOTE_LIFECYCLE_REQUEST_FIFO")
	if requestPath == "" {
		t.Skip("two-process smoke owns the FIFO environment")
	}
	responsePath := os.Getenv("TETRA_REMOTE_LIFECYCLE_RESPONSE_FIFO")
	request, err := os.OpenFile(requestPath, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer request.Close()
	response, err := os.OpenFile(responsePath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Close()
	reader := bufio.NewReader(response)
	steps := []struct {
		command string
		receipt string
	}{
		{"SPAWN_PREPARE\n", "SPAWN_PREPARED 0\n"},
		{"SPAWN_CLAIM\n", "SPAWN_ACK 1\n"},
		{"MONITOR_CREATE\n", "MONITOR_ACK ACTIVE\n"},
		{"MONITOR_CANCEL\n", "MONITOR_CANCEL_ACK\n"},
		{"CLOSE\n", "ZERO_LIVE_RESOURCES\n"},
	}
	for _, step := range steps {
		if _, err := request.WriteString(step.command); err != nil {
			t.Fatal(err)
		}
		actual, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if actual != step.receipt {
			t.Fatalf("receipt = %q, want %q", actual, step.receipt)
		}
	}
}

func remoteAuthorityFixtureV1() RemoteAuthorityV1 {
	return RemoteAuthorityV1{
		SourceAPISHA256:             ActorLanguageSourceAPISHA256V1,
		ActorPhysicalSHA256:         ActorLanguagePhysicalABISHA256V1,
		RelationsPhysicalSHA256:     ActorRelationsPhysicalABISHA256V1,
		WirePhysicalSHA256:          ActorWirePhysicalABISHA256V1,
		DistributionPhysicalSHA256:  ActorDistributionPhysicalABISHA256V1,
		ExecutableClosureGeneration: digestFixtureV1(1),
	}
}

func remoteRegistryFixtureV1(t *testing.T) (*RemoteActorEntryRegistryV1, RemoteActorEntryV1) {
	t.Helper()
	program := digestFixtureV1(2)
	profile := digestFixtureV1(3)
	row := remoteEntryRowFixtureV1(RemoteEntryMinimumV1, program, profile)
	registry, err := NewRemoteActorEntryRegistryV1(
		remoteAuthorityFixtureV1(),
		program,
		profile,
		[]RemoteActorEntryRowV1{row},
	)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := registry.EntryV1(row.EntryID)
	if err != nil {
		t.Fatal(err)
	}
	return registry, entry
}

func remoteEntryRowFixtureV1(
	entryID uint32,
	program [32]byte,
	profile [32]byte,
) RemoteActorEntryRowV1 {
	row := RemoteActorEntryRowV1{
		EntryID:                        entryID,
		RemoteSpawnSafe:                true,
		EntryLogicalDigest:             digestFixtureV1(4),
		StateSchemaDigest:              digestFixtureV1(5),
		StateSerializerDigest:          digestFixtureV1(6),
		MessageSchemaDigest:            digestFixtureV1(7),
		RuntimeConfigDigest:            digestFixtureV1(8),
		CapabilityDigest:               digestFixtureV1(9),
		ExecutableDigest:               digestFixtureV1(10),
		ActorTaskProgramRegistryDigest: program,
		SemanticProfileDigest:          profile,
		MaxEncodedBytes:                RemoteSpawnStateByteLimitV1,
		MaxDecodedOwnedBytes:           RemoteSpawnStateByteLimitV1,
	}
	row.EntryContractDigest = remoteEntryContractDigestV1(row)
	return row
}

func remoteRelationOwnerFixtureV1(
	t *testing.T,
	slot uint32,
) (*RelationRuntimeV1, *RelationActorV1) {
	t.Helper()
	relations, err := NewRelationRuntimeForTestV1(RelationRuntimeConfigV1{
		LinkPairs:     8,
		Monitors:      8,
		NodeWatches:   8,
		SystemCredits: 8,
		LinkClaims:    8,
		RouteHeads:    16,
	})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := NewRelationActorV1(
		runtimeabi.ActorRefV1{ActorSlot: slot, Generation: 1},
		100+uint64(slot),
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	return relations, owner
}

func remoteSpawnConfigFixtureV1(capacity uint32) RemoteSpawnRuntimeConfigV1 {
	return RemoteSpawnRuntimeConfigV1{
		SourceNodeEpoch:     50,
		RootSlots:           8,
		SupervisorSlots:     capacity,
		PeerRoutes:          8,
		GlobalSupervisors:   capacity,
		PerOwnerSupervisors: capacity,
		PerPeerSupervisors:  capacity,
		PendingGlobal:       capacity,
		PendingPerOwner:     capacity,
		PendingPerPeer:      capacity,
		QuarantineBytes:     1024,
		EncodedBytes:        1024,
	}
}

func remoteNodeFixtureV1(route uint32) runtimeabi.NodeIdentityV1 {
	return runtimeabi.NodeIdentityV1{
		RouteIndex:      route,
		NodeID:          10 + route,
		RouteGeneration: 1,
		NodeEpoch:       20 + uint64(route),
	}
}

func digestFixtureV1(value byte) [32]byte {
	return [32]byte{value, value + 1}
}

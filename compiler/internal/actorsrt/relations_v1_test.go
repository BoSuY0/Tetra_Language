package actorsrt

import (
	"sync"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorRelationPhysicalLayoutsAndDigestV1(t *testing.T) {
	if runtimeabi.ActorRelationsPhysicalABISHA256V1 !=
		"2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4" {
		t.Fatalf("relation ABI digest = %s", runtimeabi.ActorRelationsPhysicalABISHA256V1)
	}
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"ActorRelationsRootV1", unsafe.Sizeof(runtimeabi.ActorRelationsRootV1{}), 128},
		{"LinkPairV1", unsafe.Sizeof(runtimeabi.LinkPairV1{}), 128},
		{"MonitorRecordV1", unsafe.Sizeof(runtimeabi.MonitorRecordV1{}), 128},
		{"NodeWatchRecordV1", unsafe.Sizeof(runtimeabi.NodeWatchRecordV1{}), 128},
		{"SystemCreditMetaV1", unsafe.Sizeof(runtimeabi.SystemCreditMetaV1{}), 32},
		{"SystemEventV1", unsafe.Sizeof(runtimeabi.SystemEventV1{}), 64},
		{"LinkClaimV1", unsafe.Sizeof(runtimeabi.LinkClaimV1{}), 64},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Fatalf("%s size = %d, want %d", check.name, check.got, check.want)
		}
	}
	config := DefaultRelationRuntimeConfigV1()
	if config.LinkPairs != 32_768 || config.Monitors != 131_072 ||
		config.NodeWatches != 32_768 || config.SystemCredits != 262_144 ||
		config.LinkClaims != 65_536 || config.RouteHeads != 131_072 {
		t.Fatalf("default relation table capacities = %#v", config)
	}
	actor := newRelationActorForTestV1(t, 1, 1)
	if len(actor.links) != 32 || len(actor.monitors) != 128 ||
		len(actor.incoming) != 512 || len(actor.watches) != 32 ||
		len(actor.ring.cells) != 512 {
		t.Fatal("Actor relation pages or private system ring have stale capacities")
	}
}

func TestActorRelationHandleKindGenerationAndTransitionV1(t *testing.T) {
	handle, err := runtimeabi.EncodeRelationHandleV1(
		31,
		runtimeabi.RelationKindLinkPairV1,
		7,
	)
	if err != nil {
		t.Fatal(err)
	}
	slot, kind, generation, ok := runtimeabi.DecodeRelationHandleV1(handle)
	if !ok || slot != 31 || kind != runtimeabi.RelationKindLinkPairV1 || generation != 7 {
		t.Fatalf("decoded handle = %d %d %d %t", slot, kind, generation, ok)
	}
	for _, malformed := range []runtimeabi.RelationHandleV1{
		0,
		handle | 1<<20,
		runtimeabi.RelationHandleV1(uint64(7)<<32 | uint64(3)<<18 | 32_769),
	} {
		if _, _, _, valid := runtimeabi.DecodeRelationHandleV1(malformed); valid {
			t.Fatalf("accepted malformed relation handle %#x", malformed)
		}
	}
	free, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateFreeV1,
		runtimeabi.RelationKindMonitorV1,
		7,
	)
	reserving, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateReservingV1,
		runtimeabi.RelationKindMonitorV1,
		7,
	)
	active, _ := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateActiveV1,
		runtimeabi.RelationKindMonitorV1,
		7,
	)
	if !runtimeabi.ValidRelationTransitionV1(free, reserving) ||
		!runtimeabi.ValidRelationTransitionV1(reserving, active) ||
		runtimeabi.ValidRelationTransitionV1(active, free) {
		t.Fatal("relation transition matrix accepted a skipped lifecycle edge")
	}
}

func TestActorRelationLinkIsUniqueAndUnlinkRecyclesGenerationV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	left := newRelationActorForTestV1(t, 1, 10)
	right := newRelationActorForTestV1(t, 2, 20)
	first, err := runtimeState.LinkV1(left, right)
	if err != nil || first.Status != LinkStatusLinkedV1 || first.Handle == 0 {
		t.Fatalf("first link = %#v, %v", first, err)
	}
	duplicate, err := runtimeState.LinkV1(right, left)
	if err != nil || duplicate.Status != LinkStatusAlreadyLinkedV1 ||
		duplicate.Handle != first.Handle {
		t.Fatalf("duplicate link = %#v, %v", duplicate, err)
	}
	status, err := runtimeState.UnlinkV1(left, right)
	if err != nil || status != UnlinkStatusUnlinkedV1 {
		t.Fatalf("unlink = %d, %v", status, err)
	}
	if left.Root.RelationCountWord.Load() != 0 || right.Root.RelationCountWord.Load() != 0 ||
		left.Root.SystemCreditWord.Load() != 0 || right.Root.SystemCreditWord.Load() != 0 {
		t.Fatal("unlink leaked relation count or reserved credit")
	}
	if _, _, generation, ok := runtimeabi.DecodeRelationHandleV1(first.Handle); !ok ||
		generation != 1 {
		t.Fatal("first link handle generation is not one")
	}
	next, err := runtimeState.LinkV1(left, right)
	if err != nil || next.Status != LinkStatusLinkedV1 {
		t.Fatalf("relink = %#v, %v", next, err)
	}
	if next.Handle == first.Handle {
		t.Fatal("relink reused a stale relation generation")
	}
}

func TestActorRelationWrappedGenerationRetiresWithoutReuseV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 1, 1, 4, 2)
	left := newRelationActorForTestV1(t, 1, 10)
	right := newRelationActorForTestV1(t, 2, 20)
	free, err := runtimeabi.EncodeRelationControlV1(
		runtimeabi.RelationStateFreeV1,
		runtimeabi.RelationKindLinkPairV1,
		^uint32(0),
	)
	if err != nil {
		t.Fatal(err)
	}
	runtimeState.pairs[0].Control.Store(free)
	linked, err := runtimeState.LinkV1(left, right)
	if err != nil || linked.Status != LinkStatusLinkedV1 {
		t.Fatalf("max-generation link = %#v, %v", linked, err)
	}
	status, err := runtimeState.UnlinkV1(left, right)
	if err != nil || status != UnlinkStatusUnlinkedV1 {
		t.Fatalf("max-generation unlink = %d, %v", status, err)
	}
	state, _, generation, ok := runtimeabi.DecodeRelationControlV1(
		runtimeState.pairs[0].Control.Load(),
	)
	if !ok || state != runtimeabi.RelationStateRetiredV1 || generation != ^uint32(0) {
		t.Fatalf("retired pair control = %d %d %t", state, generation, ok)
	}
	next, err := runtimeState.LinkV1(left, right)
	if err != nil || next.Status != LinkStatusResourceExhaustedV1 {
		t.Fatalf("retired pair reuse = %#v, %v", next, err)
	}
	creditRuntime := newRelationRuntimeForTestV1(t, 1, 1, 1, 2)
	owner := newRelationActorForTestV1(t, 3, 30)
	subject := newRelationActorForTestV1(t, 4, 40)
	creditRuntime.credits[0].Control.Store(uint64(^uint32(0)) << 32)
	monitor, err := creditRuntime.MonitorV1(owner, subject)
	if err != nil || monitor.Status != MonitorStatusMonitoringV1 {
		t.Fatalf("max-generation credit monitor = %#v, %v", monitor, err)
	}
	if status, err := creditRuntime.DemonitorV1(owner, monitor.Handle, false); err != nil ||
		status != DemonitorStatusRemovedV1 {
		t.Fatalf("max-generation credit demonitor = %d, %v", status, err)
	}
	creditWord := creditRuntime.credits[0].Control.Load()
	if runtimeabi.SystemCreditStateV1(creditWord&0xf) !=
		runtimeabi.SystemCreditStateRetiredV1 || uint32(creditWord>>32) != ^uint32(0) {
		t.Fatalf("retired credit control = %#x", creditWord)
	}
	monitor, err = creditRuntime.MonitorV1(owner, subject)
	if err != nil || monitor.Status != MonitorStatusResourceExhaustedV1 {
		t.Fatalf("retired credit reuse = %#v, %v", monitor, err)
	}
}

func TestActorRelationConcurrentSamePairHasOneLinkV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 32, 8, 96, 64)
	left := newRelationActorForTestV1(t, 1, 10)
	right := newRelationActorForTestV1(t, 2, 20)
	const workers = 24
	results := make(chan LinkResultV1, workers)
	errors := make(chan error, workers)
	var group sync.WaitGroup
	for index := 0; index < workers; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := runtimeState.LinkV1(left, right)
			results <- result
			errors <- err
		}()
	}
	group.Wait()
	close(results)
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	linked := 0
	var handle runtimeabi.RelationHandleV1
	for result := range results {
		switch result.Status {
		case LinkStatusLinkedV1:
			linked++
			handle = result.Handle
		case LinkStatusAlreadyLinkedV1:
			if handle != 0 && result.Handle != handle {
				t.Fatalf("duplicate handle = %#x, want %#x", result.Handle, handle)
			}
		default:
			t.Fatalf("concurrent link status = %d", result.Status)
		}
	}
	if linked != 1 || left.Root.RelationCountWord.Load()&0x3f != 1 ||
		right.Root.RelationCountWord.Load()&0x3f != 1 {
		t.Fatalf("link winners=%d left_count=%d right_count=%d", linked,
			left.Root.RelationCountWord.Load()&0x3f,
			right.Root.RelationCountWord.Load()&0x3f)
	}
}

func TestActorRelationTrapExitPublishesOneUnforgeableExitV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	subject := newRelationActorForTestV1(t, 1, 10)
	peer := newRelationActorForTestV1(t, 2, 20)
	peer.SetTrapExitV1(true)
	link, err := runtimeState.LinkV1(subject, peer)
	if err != nil || link.Status != LinkStatusLinkedV1 {
		t.Fatalf("link = %#v, %v", link, err)
	}
	if err := runtimeState.ExitActorV1(subject, runtimeabi.ExitReasonErrorV1, 17); err != nil {
		t.Fatal(err)
	}
	event, ok, err := runtimeState.ReceiveSystemEventV1(peer)
	if err != nil || !ok {
		t.Fatalf("receive = %#v, %t, %v", event, ok, err)
	}
	if event.Kind != uint32(runtimeabi.SystemEventExitV1) ||
		event.Flags != runtimeabi.SystemEventFlagTrappedV1 ||
		event.RelationHandle != link.Handle || event.SubjectRef != subject.Ref ||
		event.ReasonKind != uint32(runtimeabi.ExitReasonErrorV1) || event.ReasonCode != 17 {
		t.Fatalf("EXIT event = %#v", event)
	}
	if _, ok, err := runtimeState.ReceiveSystemEventV1(peer); err != nil || ok {
		t.Fatalf("duplicate EXIT = %t, %v", ok, err)
	}
	if peer.Root.SystemCreditWord.Load() != 0 {
		t.Fatal("EXIT consumption leaked queued credit")
	}
}

func TestActorRelationInternalExitIntentNeverCrossesSourceBoundaryV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	subject := newRelationActorForTestV1(t, 1, 10)
	peer := newRelationActorForTestV1(t, 2, 20)
	if _, err := runtimeState.LinkV1(subject, peer); err != nil {
		t.Fatal(err)
	}
	if err := runtimeState.ExitActorV1(subject, runtimeabi.ExitReasonErrorV1, 3); err != nil {
		t.Fatal(err)
	}
	if event, ok, err := runtimeState.ReceiveSystemEventV1(peer); err != nil || ok {
		t.Fatalf("internal intent escaped: %#v, %t, %v", event, ok, err)
	}
	if peer.Root.SystemCreditWord.Load() != 0 {
		t.Fatal("internal intent consumption leaked queued credit")
	}
}

func TestActorRelationMonitorDownFlushSuppressesExactEventV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	owner := newRelationActorForTestV1(t, 1, 10)
	subject := newRelationActorForTestV1(t, 2, 20)
	monitor, err := runtimeState.MonitorV1(owner, subject)
	if err != nil || monitor.Status != MonitorStatusMonitoringV1 || monitor.Handle == 0 {
		t.Fatalf("monitor = %#v, %v", monitor, err)
	}
	if err := runtimeState.ExitActorV1(subject, runtimeabi.ExitReasonShutdownV1, 9); err != nil {
		t.Fatal(err)
	}
	status, err := runtimeState.DemonitorV1(owner, monitor.Handle, true)
	if err != nil || status != DemonitorStatusSuppressedV1 {
		t.Fatalf("flush demonitor = %d, %v", status, err)
	}
	if event, ok, err := runtimeState.ReceiveSystemEventV1(owner); err != nil || ok {
		t.Fatalf("suppressed DOWN escaped: %#v, %t, %v", event, ok, err)
	}
	if owner.Root.RelationCountWord.Load() != 0 || subject.Root.RelationCountWord.Load() != 0 ||
		owner.Root.SystemCreditWord.Load() != 0 {
		t.Fatal("suppressed monitor leaked indexes, counts, or credit")
	}
}

func TestActorRelationConcurrentDemonitorExitHasOneControlWinnerV1(t *testing.T) {
	for iteration := 0; iteration < 64; iteration++ {
		runtimeState := newRelationRuntimeForTestV1(t, 4, 4, 16, 8)
		owner := newRelationActorForTestV1(t, 1, uint64(iteration+10))
		subject := newRelationActorForTestV1(t, 2, uint64(iteration+100))
		monitor, err := runtimeState.MonitorV1(owner, subject)
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		exitResult := make(chan error, 1)
		demonitorResult := make(chan struct {
			status DemonitorStatusV1
			err    error
		}, 1)
		go func() {
			<-start
			exitResult <- runtimeState.ExitActorV1(
				subject,
				runtimeabi.ExitReasonShutdownV1,
				1,
			)
		}()
		go func() {
			<-start
			status, demonitorErr := runtimeState.DemonitorV1(owner, monitor.Handle, true)
			demonitorResult <- struct {
				status DemonitorStatusV1
				err    error
			}{status: status, err: demonitorErr}
		}()
		close(start)
		if err := <-exitResult; err != nil {
			t.Fatal(err)
		}
		demonitor := <-demonitorResult
		if demonitor.err != nil {
			t.Fatal(demonitor.err)
		}
		if demonitor.status != DemonitorStatusRemovedV1 &&
			demonitor.status != DemonitorStatusSuppressedV1 &&
			demonitor.status != DemonitorStatusTerminalWonV1 &&
			demonitor.status != DemonitorStatusStaleV1 {
			t.Fatalf("demonitor/exit race status = %d", demonitor.status)
		}
		if _, _, err := runtimeState.ReceiveSystemEventV1(owner); err != nil {
			t.Fatal(err)
		}
		if owner.Root.RelationCountWord.Load() != 0 ||
			subject.Root.RelationCountWord.Load() != 0 ||
			owner.Root.SystemCreditWord.Load() != 0 {
			t.Fatal("demonitor/exit race leaked relation state")
		}
	}
}

func TestActorRelationUnlinkAndExitHaveOneControlWinnerV1(t *testing.T) {
	for iteration := 0; iteration < 64; iteration++ {
		runtimeState := newRelationRuntimeForTestV1(t, 4, 4, 16, 8)
		subject := newRelationActorForTestV1(t, 1, uint64(iteration+10))
		peer := newRelationActorForTestV1(t, 2, uint64(iteration+100))
		if _, err := runtimeState.LinkV1(subject, peer); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		exitError := make(chan error, 1)
		unlinkResult := make(chan struct {
			status UnlinkStatusV1
			err    error
		}, 1)
		go func() {
			<-start
			exitError <- runtimeState.ExitActorV1(
				subject,
				runtimeabi.ExitReasonErrorV1,
				1,
			)
		}()
		go func() {
			<-start
			status, err := runtimeState.UnlinkV1(subject, peer)
			unlinkResult <- struct {
				status UnlinkStatusV1
				err    error
			}{status: status, err: err}
		}()
		close(start)
		if err := <-exitError; err != nil {
			t.Fatal(err)
		}
		unlink := <-unlinkResult
		if unlink.err != nil {
			t.Fatal(unlink.err)
		}
		if unlink.status != UnlinkStatusUnlinkedV1 &&
			unlink.status != UnlinkStatusTerminalWonV1 &&
			unlink.status != UnlinkStatusNotLinkedV1 {
			t.Fatalf("unlink race status = %d", unlink.status)
		}
		if _, _, err := runtimeState.ReceiveSystemEventV1(peer); err != nil {
			t.Fatal(err)
		}
		if subject.Root.RelationCountWord.Load() != 0 ||
			peer.Root.RelationCountWord.Load() != 0 ||
			subject.Root.SystemCreditWord.Load() != 0 ||
			peer.Root.SystemCreditWord.Load() != 0 {
			t.Fatal("unlink/exit race leaked relation state")
		}
	}
}

func TestActorRelationConcurrentLinkUnlinkClaimReuseV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 16, 8, 64, 32)
	left := newRelationActorForTestV1(t, 1, 10)
	right := newRelationActorForTestV1(t, 2, 20)
	for iteration := 0; iteration < 128; iteration++ {
		current, err := runtimeState.LinkV1(left, right)
		if err != nil {
			t.Fatal(err)
		}
		if current.Status != LinkStatusLinkedV1 &&
			current.Status != LinkStatusAlreadyLinkedV1 {
			t.Fatalf("setup link = %#v", current)
		}
		start := make(chan struct{})
		unlinkResult := make(chan error, 1)
		linkResult := make(chan error, 1)
		go func() {
			<-start
			_, unlinkErr := runtimeState.UnlinkV1(left, right)
			unlinkResult <- unlinkErr
		}()
		go func() {
			<-start
			_, linkErr := runtimeState.LinkV1(right, left)
			linkResult <- linkErr
		}()
		close(start)
		if err := <-unlinkResult; err != nil {
			t.Fatal(err)
		}
		if err := <-linkResult; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := runtimeState.UnlinkV1(left, right); err != nil {
		t.Fatal(err)
	}
}

func TestActorRelationDemonitorActiveRemovesBothIndexesV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	owner := newRelationActorForTestV1(t, 1, 10)
	subject := newRelationActorForTestV1(t, 2, 20)
	monitor, err := runtimeState.MonitorV1(owner, subject)
	if err != nil {
		t.Fatal(err)
	}
	status, err := runtimeState.DemonitorV1(owner, monitor.Handle, false)
	if err != nil || status != DemonitorStatusRemovedV1 {
		t.Fatalf("demonitor = %d, %v", status, err)
	}
	if owner.Root.RelationCountWord.Load() != 0 || subject.Root.RelationCountWord.Load() != 0 ||
		owner.Root.SystemCreditWord.Load() != 0 {
		t.Fatal("active demonitor leaked relation state")
	}
	if status, err := runtimeState.DemonitorV1(owner, monitor.Handle, false); err != nil ||
		status != DemonitorStatusStaleV1 {
		t.Fatalf("stale demonitor = %d, %v", status, err)
	}
}

func TestActorRelationCreditExhaustionRollsBackBeforePublicationV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 2, 2, 1, 4)
	left := newRelationActorForTestV1(t, 1, 10)
	right := newRelationActorForTestV1(t, 2, 20)
	result, err := runtimeState.LinkV1(left, right)
	if err != nil || result.Status != LinkStatusResourceExhaustedV1 {
		t.Fatalf("credit exhaustion = %#v, %v", result, err)
	}
	if left.Root.RelationCountWord.Load() != 0 || right.Root.RelationCountWord.Load() != 0 ||
		left.Root.SystemCreditWord.Load() != 0 || right.Root.SystemCreditWord.Load() != 0 {
		t.Fatal("credit exhaustion published partial relation state")
	}
}

func TestActorRelationNodeWatchPublishesOneGenerationCheckedDownV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	first := newRelationActorForTestV1(t, 1, 10)
	second := newRelationActorForTestV1(t, 2, 20)
	identity := runtimeabi.NodeIdentityV1{
		RouteIndex: 1, NodeID: 77, RouteGeneration: 3, NodeEpoch: 9,
	}
	firstWatch, err := runtimeState.WatchNodeV1(first, identity, 0)
	if err != nil || firstWatch.Status != NodeWatchStatusWatchingV1 {
		t.Fatalf("first watch = %#v, %v", firstWatch, err)
	}
	secondWatch, err := runtimeState.WatchNodeV1(second, identity, 0)
	if err != nil || secondWatch.Status != NodeWatchStatusWatchingV1 {
		t.Fatalf("second watch = %#v, %v", secondWatch, err)
	}
	if firstWatch.Handle == secondWatch.Handle {
		t.Fatal("distinct node watches reused one handle")
	}
	if err := runtimeState.PublishNodeDownV1(identity, 6); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []*RelationActorV1{first, second} {
		event, ok, err := runtimeState.ReceiveSystemEventV1(owner)
		if err != nil || !ok {
			t.Fatalf("node down receive = %#v, %t, %v", event, ok, err)
		}
		if event.Kind != uint32(runtimeabi.SystemEventNodeDownV1) ||
			event.NodeID != identity.NodeID || event.NodeEpoch != identity.NodeEpoch ||
			event.ReasonKind != uint32(runtimeabi.ExitReasonNodeDownV1) ||
			event.ReasonCode != 6 {
			t.Fatalf("NODE_DOWN event = %#v", event)
		}
		if owner.Root.RelationCountWord.Load() != 0 ||
			owner.Root.SystemCreditWord.Load() != 0 {
			t.Fatal("NODE_DOWN leaked relation count or system credit")
		}
	}
}

func TestActorRelationNodeWatchUnwatchAndImmediateDownArbitrateV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	owner := newRelationActorForTestV1(t, 1, 10)
	identity := runtimeabi.NodeIdentityV1{
		RouteIndex: 1, NodeID: 91, RouteGeneration: 4, NodeEpoch: 11,
	}
	active, err := runtimeState.WatchNodeV1(owner, identity, 0)
	if err != nil {
		t.Fatal(err)
	}
	status, err := runtimeState.UnwatchNodeV1(owner, active.Handle, true)
	if err != nil || status != NodeUnwatchStatusRemovedV1 {
		t.Fatalf("unwatch = %d, %v", status, err)
	}
	immediate, err := runtimeState.WatchNodeV1(owner, identity, 2)
	if err != nil || immediate.Status != NodeWatchStatusAlreadyDownV1 {
		t.Fatalf("immediate down = %#v, %v", immediate, err)
	}
	status, err = runtimeState.UnwatchNodeV1(owner, immediate.Handle, true)
	if err != nil || status != NodeUnwatchStatusSuppressedV1 {
		t.Fatalf("flush immediate down = %d, %v", status, err)
	}
	if event, ok, err := runtimeState.ReceiveSystemEventV1(owner); err != nil || ok {
		t.Fatalf("suppressed NODE_DOWN escaped: %#v, %t, %v", event, ok, err)
	}
	if owner.Root.RelationCountWord.Load() != 0 || owner.Root.SystemCreditWord.Load() != 0 {
		t.Fatal("node watch arbitration leaked relation state")
	}
}

func TestActorRelationClosedActorReplacementRequiresNextAdmissionEpochV1(t *testing.T) {
	runtimeState := newRelationRuntimeForTestV1(t, 8, 8, 32, 16)
	oldActor := newRelationActorForTestV1(t, 1, 10)
	peer := newRelationActorForTestV1(t, 2, 20)
	peer.SetTrapExitV1(true)
	if _, err := runtimeState.LinkV1(oldActor, peer); err != nil {
		t.Fatal(err)
	}
	if err := runtimeState.ExitActorV1(
		oldActor,
		runtimeabi.ExitReasonErrorV1,
		4,
	); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := runtimeState.ReceiveSystemEventV1(peer); err != nil || !ok {
		t.Fatalf("peer terminal receive = %t, %v", ok, err)
	}
	staleEpoch, err := NewRelationActorIncarnationV1(
		runtimeabi.ActorRefV1{ActorSlot: 1, Generation: 11},
		11,
		11,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtimeState.ReplaceRelationActorV1(
		oldActor, staleEpoch,
	); err != ErrActorRelationConfigV1 {
		t.Fatalf("stale admission replacement error = %v", err)
	}
	next, err := NewRelationActorIncarnationV1(
		runtimeabi.ActorRefV1{ActorSlot: 1, Generation: 11},
		11,
		11,
		2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtimeState.ReplaceRelationActorV1(oldActor, next); err != nil {
		t.Fatal(err)
	}
	linked, err := runtimeState.LinkV1(next, peer)
	if err != nil || linked.Status != LinkStatusLinkedV1 {
		t.Fatalf("replacement link = %#v, %v", linked, err)
	}
}

func newRelationRuntimeForTestV1(
	t *testing.T,
	pairs uint32,
	monitors uint32,
	credits uint32,
	claims uint32,
) *RelationRuntimeV1 {
	t.Helper()
	runtimeState, err := NewRelationRuntimeForTestV1(RelationRuntimeConfigV1{
		LinkPairs: pairs, Monitors: monitors, NodeWatches: monitors,
		SystemCredits: credits, LinkClaims: claims, RouteHeads: 8,
	})
	if err != nil {
		t.Fatal(err)
	}
	return runtimeState
}

func newRelationActorForTestV1(t *testing.T, slot uint32, generation uint64) *RelationActorV1 {
	t.Helper()
	actor, err := NewRelationActorV1(
		runtimeabi.ActorRefV1{ActorSlot: slot, Generation: generation},
		generation,
		generation,
	)
	if err != nil {
		t.Fatal(err)
	}
	return actor
}

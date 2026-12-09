package actorsrt

import (
	"encoding/binary"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func TestMailboxV2LayoutsAndReservationAuthorityAreExact(t *testing.T) {
	if unsafe.Sizeof(MailboxRingLayoutV2{}) != MailboxRingBytesV2 ||
		unsafe.Offsetof(MailboxRingLayoutV2{}.EnqueuePosition) != 0 ||
		unsafe.Offsetof(MailboxRingLayoutV2{}.DequeuePosition) != 8 ||
		unsafe.Offsetof(MailboxRingLayoutV2{}.ReservationWord) != 16 ||
		unsafe.Offsetof(MailboxRingLayoutV2{}.Capacity) != 32 ||
		unsafe.Offsetof(MailboxRingLayoutV2{}.Cells) != 40 ||
		unsafe.Offsetof(MailboxRingLayoutV2{}.Generation) != 48 {
		t.Fatal("MailboxV2 ring layout changed")
	}
	if unsafe.Sizeof(mailboxCellV2{}) != MailboxCellBytesV2 ||
		unsafe.Offsetof(mailboxCellV2{}.Sequence) != 0 ||
		unsafe.Offsetof(mailboxCellV2{}.Node) != 8 {
		t.Fatal("MailboxV2 cell layout changed")
	}
	if unsafe.Sizeof(MailboxMessageNodeLayoutV2{}) != MailboxMessageNodeBytesV2 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.ABIVersion) != 0 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.StructBytes) != 4 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.TypeDigest) != 8 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.PayloadBytes) != 40 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.PayloadUnits16) != 44 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.Flags) != 48 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.SenderRefSlot0) != 56 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.SenderGeneration) != 64 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.DestinationGeneration) != 72 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.OwnershipDescriptorDigest) != 80 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.PayloadPointer) != 112 ||
		unsafe.Offsetof(MailboxMessageNodeLayoutV2{}.AllocationBytes) != 120 {
		t.Fatal("MailboxV2 message node layout changed")
	}
	mailbox, _, _, _ := mailboxFixtureV2(t, MailboxUserV2, nil)
	if err := mailbox.validateInternalV2(); err != nil {
		t.Fatal(err)
	}
	if mailbox.header.Capacity != UserMailboxCapacityV2 ||
		mailbox.header.Mask != UserMailboxCapacityV2-1 ||
		mailbox.header.Cells == 0 || mailbox.header.Generation != 1 {
		t.Fatalf("MailboxV2 header = %#v", mailbox.header)
	}
	for index := range mailbox.cells {
		if mailbox.cells[index].Sequence.Load() != uint64(index) ||
			mailbox.cells[index].Node.Load() != nil {
			t.Fatalf("MailboxV2 cell %d is not bootstrapped", index)
		}
	}
}

func TestMailboxV2ActorSendResultReturnsTheExactOwnerBeforeCommit(t *testing.T) {
	mailbox, target, copyDescriptor, moveDescriptor := mailboxFixtureV2(t, MailboxUserV2, nil)
	for index := uint32(0); index < UserMailboxCapacityV2; index++ {
		payload := []byte{byte(index), byte(index >> 8)}
		if status := mailbox.SendCopyV2(target, copyDescriptor, payload); status != SendStatusSentV1 {
			t.Fatalf("fill send %d status = %d", index, status)
		}
	}
	owner := NewMailboxPayloadOwnerV2([]byte("affine-owner"))
	result := mailbox.SendMoveV2(target, moveDescriptor, owner)
	if result.Status != SendStatusMailboxFullV1 || result.Returned != owner || owner.ConsumedV2() {
		t.Fatalf("full result = %#v; consumed=%v", result, owner.ConsumedV2())
	}
	if got, ok := owner.BytesV2(); !ok || string(got) != "affine-owner" {
		t.Fatalf("returned owner bytes = %q, %v", got, ok)
	}
	message, ok := mailbox.ReceiveV2()
	if !ok {
		t.Fatal("MailboxV2 did not release one physical cell")
	}
	DropMailboxMessageV2(&message)
	result = mailbox.SendMoveV2(target, moveDescriptor, owner)
	if !result.SentV2() || !owner.ConsumedV2() {
		t.Fatalf("move result = %#v; consumed=%v", result, owner.ConsumedV2())
	}
	for {
		message, ok = mailbox.ReceiveV2()
		if !ok {
			break
		}
		if string(message.Payload) == "affine-owner" {
			if message.Layout.Flags&MailboxMessageMoveV2 == 0 ||
				message.Layout.Flags&MailboxMessageCopyV2 != 0 {
				t.Fatalf("move flags = %#x", message.Layout.Flags)
			}
			if message.Layout.ABIVersion != MailboxMessageNodeABIV2 ||
				message.Layout.StructBytes != MailboxMessageNodeBytesV2 ||
				message.Layout.PayloadUnits16 != 1 || message.Layout.PayloadPointer == 0 ||
				message.Layout.SenderRefSlot0 != moveDescriptor.SenderRefSlot0 ||
				message.Layout.SenderGeneration != moveDescriptor.SenderGeneration ||
				message.Layout.DestinationGeneration != target.Generation ||
				message.Layout.OwnershipDescriptorDigest !=
					moveDescriptor.OwnershipDescriptorDigest {
				t.Fatalf("move node layout = %#v", message.Layout)
			}
		}
		DropMailboxMessageV2(&message)
	}
	stats := mailbox.StatsV2()
	if stats.MessageCount != 0 || stats.ReservedPayloadBytes != 0 || stats.ProducerCount != 0 ||
		stats.EnqueuePosition != stats.DequeuePosition {
		t.Fatalf("MailboxV2 did not conserve credits: %#v", stats)
	}
}

func TestMailboxV2PositionExhaustionRejectsBeforeOwnerCommit(t *testing.T) {
	mailbox, target, _, moveDescriptor := mailboxFixtureV2(t, MailboxUserV2, nil)
	exhausted := uint64(math.MaxUint64) - uint64(mailbox.header.Capacity) + 1
	mailbox.header.EnqueuePosition.Store(exhausted)
	mailbox.header.DequeuePosition.Store(exhausted)
	owner := NewMailboxPayloadOwnerV2([]byte("not-consumed"))
	result := mailbox.SendMoveV2(target, moveDescriptor, owner)
	if result.Status != SendStatusTargetExitedV1 || result.Returned != owner || owner.ConsumedV2() {
		t.Fatalf("position exhaustion result = %#v", result)
	}
	if got, ok := owner.BytesV2(); !ok || string(got) != "not-consumed" {
		t.Fatalf("position exhaustion changed owner = %q, %v", got, ok)
	}
	stats := mailbox.StatsV2()
	if !stats.Closed || !stats.PositionExhausted || stats.MessageCount != 0 ||
		stats.ReservedPayloadBytes != 0 || stats.ProducerCount != 0 {
		t.Fatalf("position exhaustion state = %#v", stats)
	}
}

func TestMailboxV2RejectsIdentityDescriptorAndLimitSubstitutionBeforeCommit(t *testing.T) {
	mailbox, target, copyDescriptor, moveDescriptor := mailboxFixtureV2(
		t,
		MailboxUserV2,
		nil,
	)
	tests := []struct {
		name       string
		target     MailboxTargetV2
		descriptor MailboxDescriptorV2
		status     SendStatusV1
	}{
		{
			name: "stale generation",
			target: func() MailboxTargetV2 {
				value := target
				value.Generation++
				return value
			}(),
			descriptor: copyDescriptor,
			status:     SendStatusStaleV1,
		},
		{
			name: "memory domain",
			target: func() MailboxTargetV2 {
				value := target
				value.MemoryDomainHandle++
				return value
			}(),
			descriptor: copyDescriptor,
			status:     SendStatusInvalidV1,
		},
		{
			name: "allocator authority",
			target: func() MailboxTargetV2 {
				value := target
				value.AllocatorAuthority++
				return value
			}(),
			descriptor: copyDescriptor,
			status:     SendStatusInvalidV1,
		},
		{
			name:   "registry digest",
			target: target,
			descriptor: func() MailboxDescriptorV2 {
				value := copyDescriptor
				value.RegistryDigest[0] ^= 0xff
				return value
			}(),
			status: SendStatusProtocolMismatchV1,
		},
		{
			name:   "type digest",
			target: target,
			descriptor: func() MailboxDescriptorV2 {
				value := copyDescriptor
				value.TypeDigest = [32]byte{}
				return value
			}(),
			status: SendStatusProtocolMismatchV1,
		},
		{
			name:   "ownership descriptor",
			target: target,
			descriptor: func() MailboxDescriptorV2 {
				value := copyDescriptor
				value.OwnershipDescriptorDigest = [32]byte{}
				return value
			}(),
			status: SendStatusProtocolMismatchV1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			before := mailbox.StatsV2()
			if status := mailbox.SendCopyV2(
				test.target,
				test.descriptor,
				[]byte("rejected"),
			); status != test.status {
				t.Fatalf("status = %d, want %d", status, test.status)
			}
			after := mailbox.StatsV2()
			if after != before {
				t.Fatalf("precommit rejection changed mailbox: before=%#v after=%#v", before, after)
			}
		})
	}

	tooLarge := NewMailboxPayloadOwnerV2(make([]byte, MailboxMessageBytesMaxV2+1))
	result := mailbox.SendMoveV2(target, moveDescriptor, tooLarge)
	if result.Status != SendStatusMessageTooLargeV1 || result.Returned != tooLarge ||
		tooLarge.ConsumedV2() {
		t.Fatalf("oversize owner result = %#v", result)
	}

	remoteMove := moveDescriptor
	remoteMove.Remote = true
	remoteOwner := NewMailboxPayloadOwnerV2([]byte("remote-move"))
	result = mailbox.SendMoveV2(target, remoteMove, remoteOwner)
	if result.Status != SendStatusProtocolMismatchV1 || result.Returned != remoteOwner ||
		remoteOwner.ConsumedV2() {
		t.Fatalf("remote MOVE result = %#v", result)
	}

	committed := NewMailboxPayloadOwnerV2([]byte("one-owner"))
	if result = mailbox.SendMoveV2(target, moveDescriptor, committed); !result.SentV2() {
		t.Fatalf("first owner send = %#v", result)
	}
	result = mailbox.SendMoveV2(target, moveDescriptor, committed)
	if result.Status != SendStatusInvalidV1 || result.Returned != nil || !committed.ConsumedV2() {
		t.Fatalf("duplicate owner result = %#v", result)
	}
	message, received := mailbox.ReceiveV2()
	if !received || string(message.Payload) != "one-owner" {
		t.Fatalf("committed owner message = %#v, received=%v", message, received)
	}
	DropMailboxMessageV2(&message)
}

func TestMailboxV2ByteCapacityAndCopyPublicationAreBounded(t *testing.T) {
	_, target, copyDescriptor, _ := mailboxFixtureV2(t, MailboxUserV2, nil)
	mailbox, err := NewMailboxV2(MailboxConfigV2{
		Kind:           MailboxUserV2,
		Target:         target,
		RegistryDigest: copyDescriptor.RegistryDigest,
		ByteCapacity:   16,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("sixteen-byte-msg")
	if len(payload) != 16 {
		t.Fatalf("fixture payload bytes = %d", len(payload))
	}
	if status := mailbox.SendCopyV2(
		target,
		copyDescriptor,
		payload,
	); status != SendStatusSentV1 {
		t.Fatalf("exact byte-cap status = %d", status)
	}
	payload[0] = 'X'
	if status := mailbox.SendCopyV2(
		target,
		copyDescriptor,
		make([]byte, 17),
	); status != SendStatusMailboxFullV1 {
		t.Fatalf("byte-cap plus one status = %d", status)
	}
	message, received := mailbox.ReceiveV2()
	if !received || string(message.Payload) != "sixteen-byte-msg" {
		t.Fatalf("published COPY changed after source mutation: %q, %v", message.Payload, received)
	}
	DropMailboxMessageV2(&message)
	systemMailbox, err := NewMailboxV2(MailboxConfigV2{
		Kind:           MailboxSystemV2,
		Target:         target,
		RegistryDigest: copyDescriptor.RegistryDigest,
		ByteCapacity:   16,
	})
	if err != nil {
		t.Fatal(err)
	}
	if status := systemMailbox.SendCopyV2(
		target,
		copyDescriptor,
		make([]byte, 17),
	); status != SendStatusMailboxFullV1 {
		t.Fatalf("system byte-cap plus one status = %d", status)
	}
}

func TestMailboxV2SystemCapacityPlusOneReturnsBackpressure(t *testing.T) {
	mailbox, target, descriptor, _ := mailboxFixtureV2(t, MailboxSystemV2, nil)
	for index := uint32(0); index < SystemMailboxCapacityV2; index++ {
		if status := mailbox.SendCopyV2(
			target,
			descriptor,
			nil,
		); status != SendStatusSentV1 {
			t.Fatalf("system fill %d status = %d", index, status)
		}
	}
	if status := mailbox.SendCopyV2(
		target,
		descriptor,
		nil,
	); status != SendStatusMailboxFullV1 {
		t.Fatalf("system capacity plus one status = %d", status)
	}
	mailbox.CloseV2()
	if err := mailbox.DrainClosedV2(nil); err != nil {
		t.Fatal(err)
	}
}

func TestMailboxV2WaiterKindsDoNotSplitWakeAuthority(t *testing.T) {
	var wakes atomic.Uint32
	wake := func() { wakes.Add(1) }
	mailbox, target, copyDescriptor, _ := mailboxFixtureV2(t, MailboxUserV2, wake)
	arming, err := target.Slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{})
	if err != nil {
		t.Fatal(err)
	}
	if status := mailbox.SendCopyV2(
		target,
		copyDescriptor,
		[]byte("wake"),
	); status != SendStatusSentV1 {
		t.Fatalf("mailbox wake send status = %d", status)
	}
	state, kind, generation, ok := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
	if !ok || state != ActorWaitNotifiedV1 || kind != ActorWaitMailboxV1 ||
		generation != arming>>4 || wakes.Load() != 1 {
		t.Fatalf("mailbox waiter = %#x, wakes=%d", target.Slot.WaiterWord.Load(), wakes.Load())
	}
	if err := target.Slot.ClearActorWaitV1(
		target.Slot.WaiterWord.Load(),
		ActorWaitTargetV1{},
	); err != nil {
		t.Fatal(err)
	}
	message, _ := mailbox.ReceiveV2()
	DropMailboxMessageV2(&message)

	_, _, idleGeneration, _ := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
	scopeTarget := ActorWaitTargetV1{
		TargetPlusOne:    7,
		TargetKind:       uint32(ActorWaitTaskScopeV1),
		TargetGeneration: 13,
		WaiterGeneration: idleGeneration + 1,
		ObservedEpoch:    19,
	}
	scopeWord, err := target.Slot.ArmActorWaitV1(ActorWaitTaskScopeV1, scopeTarget)
	if err != nil {
		t.Fatal(err)
	}
	if status := mailbox.SendCopyV2(
		target,
		copyDescriptor,
		[]byte("scope-safe"),
	); status != SendStatusSentV1 {
		t.Fatalf("scope user send status = %d", status)
	}
	if target.Slot.WaiterWord.Load() != scopeWord || target.Slot.WaitTarget != scopeTarget ||
		wakes.Load() != 1 {
		t.Fatalf("ordinary user mail changed TASK_SCOPE waiter or ticket")
	}
	message, _ = mailbox.ReceiveV2()
	DropMailboxMessageV2(&message)
	parked, err := target.Slot.ParkActorWaitV1(scopeWord, scopeTarget)
	if err != nil {
		t.Fatal(err)
	}
	if status := mailbox.SendCopyV2(
		target,
		copyDescriptor,
		[]byte("parked-scope-safe"),
	); status != SendStatusSentV1 {
		t.Fatalf("parked scope user send status = %d", status)
	}
	if target.Slot.WaiterWord.Load() != parked || target.Slot.WaitTarget != scopeTarget ||
		wakes.Load() != 1 {
		t.Fatalf("ordinary user mail changed PARKED/TASK_SCOPE waiter or ticket")
	}
	message, _ = mailbox.ReceiveV2()
	DropMailboxMessageV2(&message)
}

func TestMailboxV2PreArmPublicationLatchesOnePendingRetry(t *testing.T) {
	mailbox, target, descriptor, _ := mailboxFixtureV2(t, MailboxUserV2, nil)
	idle := target.Slot.WaiterWord.Load()
	if status := mailbox.SendCopyV2(
		target,
		descriptor,
		[]byte("pre-arm"),
	); status != SendStatusSentV1 {
		t.Fatalf("pre-arm send status = %d", status)
	}
	if target.Slot.WaiterWord.Load() != idle ||
		target.Slot.LifecycleWord.Load()&actorLifecyclePendingMaskV1 == 0 {
		t.Fatalf(
			("pre-arm publication did not preserve IDLE waiter and latch PENDING: " +
				"waiter=%#x lifecycle=%#x"),
			target.Slot.WaiterWord.Load(),
			target.Slot.LifecycleWord.Load(),
		)
	}
	message, received := mailbox.ReceiveV2()
	if !received {
		t.Fatal("pre-arm publication did not publish its user cell")
	}
	DropMailboxMessageV2(&message)
}

func TestMailboxV2ScopeArmRaceNeverSubstitutesTheWaiter(t *testing.T) {
	for iteration := 0; iteration < 200; iteration++ {
		var wakes atomic.Uint32
		mailbox, target, descriptor, _ := mailboxFixtureV2(
			t,
			MailboxUserV2,
			func() { wakes.Add(1) },
		)
		_, _, generation, _ := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
		scopeTarget := ActorWaitTargetV1{
			TargetPlusOne:    41,
			TargetKind:       uint32(ActorWaitTaskScopeV1),
			TargetGeneration: 43,
			WaiterGeneration: generation + 1,
			ObservedEpoch:    47,
		}
		start := make(chan struct{})
		armResult := make(chan error, 1)
		sendResult := make(chan SendStatusV1, 1)
		go func() {
			<-start
			_, err := target.Slot.ArmActorWaitV1(ActorWaitTaskScopeV1, scopeTarget)
			armResult <- err
		}()
		go func() {
			<-start
			sendResult <- mailbox.SendCopyV2(target, descriptor, []byte{byte(iteration)})
		}()
		close(start)
		if err := <-armResult; err != nil {
			t.Fatalf("iteration %d arm: %v", iteration, err)
		}
		if status := <-sendResult; status != SendStatusSentV1 {
			t.Fatalf("iteration %d send status = %d", iteration, status)
		}
		state, kind, _, ok := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
		if !ok || state != ActorWaitArmingV1 || kind != ActorWaitTaskScopeV1 ||
			target.Slot.WaitTarget != scopeTarget || wakes.Load() != 0 {
			t.Fatalf(
				"iteration %d substituted scope waiter: word=%#x target=%#v wakes=%d",
				iteration,
				target.Slot.WaiterWord.Load(),
				target.Slot.WaitTarget,
				wakes.Load(),
			)
		}
		message, received := mailbox.ReceiveV2()
		if !received {
			t.Fatalf("iteration %d missing published message", iteration)
		}
		DropMailboxMessageV2(&message)
	}
}

func TestMailboxV2SystemNonterminalDoesNotWakeTaskScope(t *testing.T) {
	var wakes atomic.Uint32
	mailbox, target, descriptor, _ := mailboxFixtureV2(
		t,
		MailboxSystemV2,
		func() { wakes.Add(1) },
	)
	_, _, generation, _ := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
	scopeTarget := ActorWaitTargetV1{
		TargetPlusOne:    2,
		TargetKind:       uint32(ActorWaitTaskScopeV1),
		TargetGeneration: 3,
		WaiterGeneration: generation + 1,
		ObservedEpoch:    4,
	}
	word, err := target.Slot.ArmActorWaitV1(ActorWaitTaskScopeV1, scopeTarget)
	if err != nil {
		t.Fatal(err)
	}
	if status := mailbox.SendCopyV2(
		target,
		descriptor,
		[]byte("nonterminal"),
	); status != SendStatusSentV1 {
		t.Fatalf("system send status = %d", status)
	}
	if target.Slot.WaiterWord.Load() != word || wakes.Load() != 0 {
		t.Fatalf("nonterminal system work woke TASK_SCOPE")
	}
	message, _ := mailbox.ReceiveV2()
	DropMailboxMessageV2(&message)
}

func TestMailboxV2SystemTerminalWakesOnlyAfterExactCauseAuthorization(t *testing.T) {
	var wakes atomic.Uint32
	var authorized atomic.Uint32
	var exactTarget ActorWaitTargetV1
	mailbox, target, descriptor, _ := mailboxFixtureV2(
		t,
		MailboxSystemV2,
		func() { wakes.Add(1) },
		func(candidate ActorWaitTargetV1) bool {
			if candidate != exactTarget {
				return false
			}
			authorized.Add(1)
			return true
		},
	)
	_, _, generation, _ := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
	exactTarget = ActorWaitTargetV1{
		TargetPlusOne:    11,
		TargetKind:       uint32(ActorWaitTaskScopeV1),
		TargetGeneration: 23,
		WaiterGeneration: generation + 1,
		ObservedEpoch:    29,
	}
	if _, err := target.Slot.ArmActorWaitV1(ActorWaitTaskScopeV1, exactTarget); err != nil {
		t.Fatal(err)
	}
	descriptor.Terminal = true
	if status := mailbox.SendCopyV2(target, descriptor, nil); status != SendStatusSentV1 {
		t.Fatalf("terminal system send status = %d", status)
	}
	state, kind, _, ok := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
	if !ok || state != ActorWaitNotifiedV1 || kind != ActorWaitTaskScopeV1 ||
		authorized.Load() != 1 || wakes.Load() != 1 {
		t.Fatalf(
			"terminal waiter = %#x, authorized=%d, wakes=%d",
			target.Slot.WaiterWord.Load(),
			authorized.Load(),
			wakes.Load(),
		)
	}
	message, received := mailbox.ReceiveV2()
	if !received || message.Layout.PayloadPointer != 0 ||
		message.Layout.PayloadBytes != 0 || message.Layout.PayloadUnits16 != 0 ||
		message.Layout.Flags != MailboxMessageCopyV2|MailboxMessageSystemV2 {
		t.Fatalf("terminal system node = %#v, received=%v", message.Layout, received)
	}
	DropMailboxMessageV2(&message)
}

func TestMailboxV2StressConservesCreditsAndOwners(t *testing.T) {
	mailbox, target, _, moveDescriptor := mailboxFixtureV2(t, MailboxUserV2, nil)
	const producers = 16
	const perProducer = 64
	const total = producers * perProducer
	var sent sync.WaitGroup
	sent.Add(producers)
	for producer := 0; producer < producers; producer++ {
		go func(producer int) {
			defer sent.Done()
			for sequence := 0; sequence < perProducer; sequence++ {
				payload := make([]byte, 8)
				binary.LittleEndian.PutUint32(payload[0:4], uint32(producer))
				binary.LittleEndian.PutUint32(payload[4:8], uint32(sequence))
				owner := NewMailboxPayloadOwnerV2(payload)
				for {
					result := mailbox.SendMoveV2(target, moveDescriptor, owner)
					if result.SentV2() {
						break
					}
					if result.Status != SendStatusMailboxFullV1 || result.Returned != owner {
						t.Errorf("producer result = %#v", result)
						return
					}
					runtime.Gosched()
				}
			}
		}(producer)
	}
	seen := make(map[uint64]bool, total)
	deadline := time.Now().Add(15 * time.Second)
	for len(seen) < total && time.Now().Before(deadline) {
		message, ok := mailbox.ReceiveV2()
		if !ok {
			runtime.Gosched()
			continue
		}
		if len(message.Payload) != 8 {
			t.Fatalf("payload bytes = %d", len(message.Payload))
		}
		key := uint64(binary.LittleEndian.Uint32(message.Payload[0:4]))<<32 |
			uint64(binary.LittleEndian.Uint32(message.Payload[4:8]))
		if seen[key] {
			t.Fatalf("duplicate mailbox owner %#x", key)
		}
		seen[key] = true
		DropMailboxMessageV2(&message)
	}
	sent.Wait()
	if len(seen) != total {
		t.Fatalf("received %d/%d MailboxV2 messages", len(seen), total)
	}
	stats := mailbox.StatsV2()
	if stats.MessageCount != 0 || stats.ReservedPayloadBytes != 0 || stats.ProducerCount != 0 ||
		stats.EnqueuePosition != total || stats.DequeuePosition != total {
		t.Fatalf("stress credits = %#v", stats)
	}
}

func TestMailboxV2CellReuseDoesNotCreateABA(t *testing.T) {
	mailbox, target, descriptor, _ := mailboxFixtureV2(t, MailboxUserV2, nil)
	total := int(UserMailboxCapacityV2) * 3
	for sequence := 0; sequence < total; sequence++ {
		payload := make([]byte, 8)
		binary.LittleEndian.PutUint64(payload, uint64(sequence))
		if status := mailbox.SendCopyV2(target, descriptor, payload); status != SendStatusSentV1 {
			t.Fatalf("sequence %d send status = %d", sequence, status)
		}
		message, received := mailbox.ReceiveV2()
		if !received || len(message.Payload) != 8 ||
			binary.LittleEndian.Uint64(message.Payload) != uint64(sequence) {
			t.Fatalf("sequence %d received stale cell %#v", sequence, message)
		}
		DropMailboxMessageV2(&message)
	}
	stats := mailbox.StatsV2()
	if stats.EnqueuePosition != uint64(total) || stats.DequeuePosition != uint64(total) ||
		stats.MessageCount != 0 || stats.ReservedPayloadBytes != 0 {
		t.Fatalf("ABA cycle stats = %#v", stats)
	}
}

func TestMailboxV2LostWakeupArmingAndPublication(t *testing.T) {
	for iteration := 0; iteration < 500; iteration++ {
		var wakes atomic.Uint32
		mailbox, target, descriptor, _ := mailboxFixtureV2(
			t,
			MailboxUserV2,
			func() { wakes.Add(1) },
		)
		if _, err := target.Slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{}); err != nil {
			t.Fatal(err)
		}
		done := make(chan SendStatusV1, 1)
		go func() {
			done <- mailbox.SendCopyV2(target, descriptor, []byte{byte(iteration)})
		}()
		if status := <-done; status != SendStatusSentV1 {
			t.Fatalf("iteration %d status = %d", iteration, status)
		}
		state, kind, _, ok := DecodeActorWaiterWordV1(target.Slot.WaiterWord.Load())
		if !ok || state != ActorWaitNotifiedV1 || kind != ActorWaitMailboxV1 ||
			wakes.Load() != 1 {
			t.Fatalf(
				"iteration %d lost wake: word=%#x wakes=%d",
				iteration,
				target.Slot.WaiterWord.Load(),
				wakes.Load(),
			)
		}
		message, ok := mailbox.ReceiveV2()
		if !ok {
			t.Fatalf("iteration %d missing published message", iteration)
		}
		DropMailboxMessageV2(&message)
	}
}

func mailboxFixtureV2(
	t *testing.T,
	kind MailboxKindV2,
	wake func(),
	authorize ...func(ActorWaitTargetV1) bool,
) (*MailboxV2, MailboxTargetV2, MailboxDescriptorV2, MailboxDescriptorV2) {
	t.Helper()
	slot := &ActorSlotV1{
		Generation:         7,
		MemoryDomainHandle: 0x1001,
		AllocatorAuthority: 0x2002,
	}
	lifecycle, err := EncodeActorLifecycleWordV1(ActorLifecycleRunningV1, 1<<9, 1)
	if err != nil {
		t.Fatal(err)
	}
	slot.LifecycleWord.Store(lifecycle)
	idle, err := EncodeActorWaiterWordV1(ActorWaitIdleV1, ActorWaitNoneV1, 1)
	if err != nil {
		t.Fatal(err)
	}
	slot.WaiterWord.Store(idle)
	target := MailboxTargetV2{
		Slot:               slot,
		Generation:         slot.Generation,
		MemoryDomainHandle: slot.MemoryDomainHandle,
		AllocatorAuthority: slot.AllocatorAuthority,
	}
	registry := [32]byte{1, 2, 3, 4}
	var authorizeTerminalCause func(ActorWaitTargetV1) bool
	if len(authorize) > 0 {
		authorizeTerminalCause = authorize[0]
	}
	mailbox, err := NewMailboxV2(MailboxConfigV2{
		Kind:                   kind,
		Target:                 target,
		RegistryDigest:         registry,
		Wake:                   wake,
		AuthorizeTerminalCause: authorizeTerminalCause,
	})
	if err != nil {
		t.Fatal(err)
	}
	copyDescriptor := MailboxDescriptorV2{
		RegistryDigest:            registry,
		TypeDigest:                [32]byte{5, 6, 7, 8},
		OwnershipDescriptorDigest: [32]byte{9, 10, 11, 12},
		SenderRefSlot0:            0x100000001,
		SenderGeneration:          17,
		TransferMode:              MailboxTransferCopyV2,
	}
	moveDescriptor := copyDescriptor
	moveDescriptor.TransferMode = MailboxTransferMoveV2
	return mailbox, target, copyDescriptor, moveDescriptor
}

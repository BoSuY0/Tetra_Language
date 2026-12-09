package parallelrt

import (
	"reflect"
	"testing"
)

func TestActorCoreShutdownReclaimsMailboxBytes(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "actor0", Capacity: 2, MessageBytes: 16})
	if _, err := box.Send(
		Message{
			Name: "one",
			Payloads: []Payload{
				{
					Kind: PayloadScalar,
				},
			},
		},
	); err !=
		nil {
		t.Fatalf("Send: %v", err)
	}
	report := ShutdownActorResources(
		"actor0",
		box,
		nil,
		ActorShutdownPolicyDrainPending,
	)
	if report.Mailbox.MessagesDrained != 1 || report.Mailbox.BytesReclaimed != 16 {
		t.Fatalf("shutdown mailbox report = %+v", report.Mailbox)
	}
	if box.MemoryDomainReport().Mailbox.QueuedBytes != 0 {
		t.Fatalf("mailbox not reclaimed: %+v", box.MemoryDomainReport().Mailbox)
	}
}

func TestActorCoreShutdownNoDoubleCleanup(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "actor0", Capacity: 1, MessageBytes: 16})
	if _, err := box.Send(
		Message{
			Name: "one",
			Payloads: []Payload{
				{
					Kind: PayloadScalar,
				},
			},
		},
	); err !=
		nil {
		t.Fatalf("Send: %v", err)
	}
	first := ShutdownActorResources("actor0", box, nil, ActorShutdownPolicyDrainPending)
	second := ShutdownActorResources(
		"actor0",
		box,
		nil,
		ActorShutdownPolicyDrainPending,
	)
	if first.Mailbox.BytesReclaimed != 16 {
		t.Fatalf("first shutdown = %+v", first)
	}
	if second.Mailbox.BytesReclaimed != 0 || second.Mailbox.MessagesDrained != 0 {
		t.Fatalf("second shutdown double-cleaned = %+v", second)
	}
}

func TestActorCoreShutdownUndeliveredPayloadPolicy(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "actor0", Capacity: 1, MessageBytes: 16})
	if _, err := box.Send(
		Message{
			Name: "undelivered",
			Payloads: []Payload{
				{
					Kind: PayloadScalar,
				},
			},
		},
	); err !=
		nil {
		t.Fatalf("Send: %v", err)
	}
	report := ShutdownActorResources(
		"actor0",
		box,
		nil,
		ActorShutdownPolicyDrainPending,
	)
	if report.Policy != ActorShutdownPolicyDrainPending ||
		report.Mailbox.Reason != string(ActorShutdownPolicyDrainPending) {
		t.Fatalf("shutdown policy = %+v mailbox=%+v", report.Policy, report.Mailbox)
	}
}

func TestActorCoreShutdownTransferredPayloadReceiverOwns(t *testing.T) {
	model, err := NewSchedulerModel(Config{Cores: 2, MailboxCapacity: 1})
	if err != nil {
		t.Fatalf("NewSchedulerModel: %v", err)
	}
	model.RegisterRegion(Region{Name: "frame", Owner: "actor1", SizeBytes: 64})
	sender := ShutdownActorResources(
		"actor0",
		nil,
		model,
		ActorShutdownPolicyDrainPending,
	)
	if sender.Regions.BytesReclaimed != 0 || model.RegionOwner("frame") != "actor1" {
		t.Fatalf(
			"sender shutdown reclaimed receiver region: %+v owner=%q",
			sender,
			model.RegionOwner("frame"),
		)
	}
	receiver := ShutdownActorResources(
		"actor1",
		nil,
		model,
		ActorShutdownPolicyDrainPending,
	)
	if receiver.Regions.BytesReclaimed != 64 || model.RegionOwner("frame") != "" {
		t.Fatalf(
			"receiver shutdown did not reclaim region: %+v owner=%q",
			receiver,
			model.RegionOwner("frame"),
		)
	}
}

func TestActorCoreShutdownDeterministicOrder(t *testing.T) {
	left := actorCoreShutdownScenario(t)
	right := actorCoreShutdownScenario(t)
	if !reflect.DeepEqual(left.Actions, right.Actions) {
		t.Fatalf("actions differ:\nleft=%+v\nright=%+v", left.Actions, right.Actions)
	}
	want := []ActorShutdownCleanupAction{
		{
			Kind:      "mailbox_drain",
			OwnerPath: "actor0.mailbox",
			Source:    "shutdown",
			Order:     0,
		},
		{
			Kind:      "owned_region_drain",
			OwnerPath: "actor0.regions",
			Source:    "shutdown",
			Order:     1,
		},
	}
	if !reflect.DeepEqual(left.Actions, want) {
		t.Fatalf("actions = %+v, want %+v", left.Actions, want)
	}
}

func actorCoreShutdownScenario(t *testing.T) ActorShutdownReport {
	t.Helper()
	box := NewTypedMailbox(MailboxConfig{Name: "actor0", Capacity: 1, MessageBytes: 16})
	if _, err := box.Send(
		Message{
			Name: "one",
			Payloads: []Payload{
				{
					Kind: PayloadScalar,
				},
			},
		},
	); err !=
		nil {
		t.Fatalf("Send: %v", err)
	}
	model, err := NewSchedulerModel(Config{Cores: 1, MailboxCapacity: 1})
	if err != nil {
		t.Fatalf("NewSchedulerModel: %v", err)
	}
	model.RegisterRegion(Region{Name: "frame", Owner: "actor0", SizeBytes: 64})
	return ShutdownActorResources("actor0", box, model, ActorShutdownPolicyDrainPending)
}

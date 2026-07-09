package parallelrt

import (
	"errors"
	"reflect"
	"testing"
)

func TestActorCoreMailboxDomainSendReceiveAccounting(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{
		Name:         "worker",
		Capacity:     2,
		ByteCapacity: 64,
		MessageBytes: 16,
		Backpressure: BackpressurePolicy{Mode: "blocking_recv_yield"},
	})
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
		t.Fatalf("Send one: %v", err)
	}
	report := box.MemoryDomainReport()
	if report.Mailbox.QueuedMessages != 1 || report.Mailbox.QueuedBytes != 16 ||
		report.Domain.CurrentBytes != 16 {
		t.Fatalf("after send report = %+v / %+v", report.Mailbox, report.Domain)
	}
	if _, ok := box.Receive(); !ok {
		t.Fatalf("Receive returned empty")
	}
	report = box.MemoryDomainReport()
	if report.Mailbox.QueuedMessages != 0 || report.Mailbox.QueuedBytes != 0 ||
		report.Mailbox.ReclaimedBytes != 16 || report.Domain.CurrentBytes != 0 {
		t.Fatalf("after receive report = %+v / %+v", report.Mailbox, report.Domain)
	}
}

func TestActorCoreMailboxDomainPeakBytes(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 3, MessageBytes: 24})
	for i := 0; i < 3; i++ {
		if _, err := box.Send(
			Message{
				Name: "msg",
				Payloads: []Payload{
					{
						Kind: PayloadScalar,
					},
				},
			},
		); err !=
			nil {
			t.Fatalf("Send %d: %v", i, err)
		}
	}
	if _, ok := box.Receive(); !ok {
		t.Fatalf("Receive returned empty")
	}
	report := box.MemoryDomainReport()
	if report.Mailbox.QueuedBytes != 48 || report.Mailbox.PeakQueuedBytes != 72 {
		t.Fatalf("mailbox bytes = %+v, want current 48 peak 72", report.Mailbox)
	}
}

func TestActorCoreMailboxRejectedSendNoMutation(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 1, MessageBytes: 16})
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
		t.Fatalf("Send one: %v", err)
	}
	before := box.MemoryDomainReport()
	if _, err := box.Send(
		Message{
			Name: "two",
			Payloads: []Payload{
				{
					Kind: PayloadScalar,
				},
			},
		},
	); !errors.Is(

		err,

		ErrMailboxFull,
	) {
		t.Fatalf("Send two error = %v, want ErrMailboxFull", err)
	}
	after := box.MemoryDomainReport()
	if after.Mailbox.QueuedMessages != before.Mailbox.QueuedMessages ||
		after.Mailbox.QueuedBytes != before.Mailbox.QueuedBytes ||
		after.Domain.CurrentBytes != before.Domain.CurrentBytes {
		t.Fatalf(
			"rejected send mutated live accounting: before=%+v after=%+v",
			before.Mailbox,
			after.Mailbox,
		)
	}
	if after.Mailbox.BackpressureCount != 1 || after.Mailbox.AllocationFailures != 1 {
		t.Fatalf(
			"backpressure/failures = %+v, want one rejected send counted",
			after.Mailbox,
		)
	}
}

func TestActorCoreMailboxCloseReclaimsBytes(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 2, MessageBytes: 32})
	for i := 0; i < 2; i++ {
		if _, err := box.Send(
			Message{
				Name: "owned",
				Payloads: []Payload{
					{
						Kind:      PayloadOwnedRegion,
						SizeBytes: 32,
					},
				},
			},
		); err !=
			nil {
			t.Fatalf("Send %d: %v", i, err)
		}
	}
	drain := box.Drain("shutdown")
	if drain.MessagesDrained != 2 || drain.BytesReclaimed != 128 ||
		drain.OwnedRegionBytesReclaimed != 64 {
		t.Fatalf("drain = %+v", drain)
	}
	report := box.MemoryDomainReport()
	if report.Mailbox.QueuedBytes != 0 || report.Mailbox.ReclaimedBytes != 128 ||
		report.Domain.ReleasedBytes != 128 {
		t.Fatalf("report after drain = %+v / %+v", report.Mailbox, report.Domain)
	}
}

func TestActorCoreMailboxNoLeakAfterShutdown(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 2, MessageBytes: 32})
	if _, err := box.Send(
		Message{
			Name: "owned",
			Payloads: []Payload{
				{
					Kind:      PayloadOwnedRegion,
					SizeBytes: 32,
				},
			},
		},
	); err !=
		nil {
		t.Fatalf("Send: %v", err)
	}
	box.Drain("shutdown")
	report := box.MemoryDomainReport()
	if report.Mailbox.QueuedMessages != 0 || report.Mailbox.QueuedBytes != 0 ||
		report.MessagePool.LiveBytes != 0 || report.Domain.CurrentBytes != 0 {
		t.Fatalf("leak after shutdown report = %+v", report)
	}
}

func TestActorCoreMailboxAccountingDeterministic(t *testing.T) {
	left := actorCoreMailboxAccountingScenario(t)
	right := actorCoreMailboxAccountingScenario(t)
	if !reflect.DeepEqual(left, right) {
		t.Fatalf("reports differ:\nleft=%+v\nright=%+v", left, right)
	}
}

func actorCoreMailboxAccountingScenario(t *testing.T) ActorMemoryDomainReport {
	t.Helper()
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 2, MessageBytes: 16})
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
		t.Fatalf("Send one: %v", err)
	}
	if _, err := box.Send(
		Message{
			Name: "two",
			Payloads: []Payload{
				{
					Kind: PayloadScalar,
				},
			},
		},
	); err !=
		nil {
		t.Fatalf("Send two: %v", err)
	}
	if _, err := box.Send(
		Message{
			Name: "three",
			Payloads: []Payload{
				{
					Kind: PayloadScalar,
				},
			},
		},
	); !errors.Is(

		err,

		ErrMailboxFull,
	) {
		t.Fatalf("Send three error = %v, want ErrMailboxFull", err)
	}
	box.Receive()
	return box.MemoryDomainReport()
}

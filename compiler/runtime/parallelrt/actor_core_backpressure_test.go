package parallelrt

import (
	"errors"
	"reflect"
	"testing"
)

func TestActorCoreMailboxCapacityExact(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 2, MessageBytes: 8})
	if box.Capacity() != 2 {
		t.Fatalf("capacity = %d, want 2", box.Capacity())
	}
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
}

func TestActorCoreMailboxFullBackpressure(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{
		Name:         "worker",
		Capacity:     1,
		MessageBytes: 8,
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
	report := box.MemoryDomainReport()
	if report.Backpressure.Status != "message_limit_reached" ||
		report.Mailbox.BackpressureMode != "blocking_recv_yield" {
		t.Fatalf("backpressure report = %+v / %+v", report.Backpressure, report.Mailbox)
	}
}

func TestActorCoreMailboxNoOverwriteOnOverflow(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 1, MessageBytes: 8})
	first := Message{
		Name:     "first",
		Payloads: []Payload{{Name: "value", Kind: PayloadScalar}},
	}
	if _, err := box.Send(first); err != nil {
		t.Fatalf("Send first: %v", err)
	}
	if _, err := box.Send(
		Message{
			Name: "overflow",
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
		t.Fatalf("overflow error = %v, want ErrMailboxFull", err)
	}
	got, ok := box.Receive()
	if !ok {
		t.Fatalf("Receive returned empty")
	}
	if got.Name != first.Name || !reflect.DeepEqual(got.Payloads, first.Payloads) {
		t.Fatalf("received = %+v, want original %+v", got, first)
	}
}

func TestActorCoreMailboxBackpressureCounter(t *testing.T) {
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 1, MessageBytes: 8})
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
	for i := 0; i < 3; i++ {
		if _, err := box.Send(
			Message{
				Name: "overflow",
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
			t.Fatalf("overflow %d error = %v, want ErrMailboxFull", i, err)
		}
	}
	report := box.MemoryDomainReport()
	if report.Mailbox.BackpressureCount != 3 || report.Mailbox.AllocationFailures != 3 {
		t.Fatalf("mailbox counters = %+v, want 3 backpressure/failures", report.Mailbox)
	}
}

func TestActorCoreMailboxCapacityDeterministic(t *testing.T) {
	left := actorCoreBackpressureScenario(t)
	right := actorCoreBackpressureScenario(t)
	if !reflect.DeepEqual(left, right) {
		t.Fatalf("reports differ:\nleft=%+v\nright=%+v", left, right)
	}
}

func actorCoreBackpressureScenario(t *testing.T) ActorMemoryDomainReport {
	t.Helper()
	box := NewTypedMailbox(MailboxConfig{Name: "worker", Capacity: 1, MessageBytes: 8})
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
	); !errors.Is(

		err,

		ErrMailboxFull,
	) {
		t.Fatalf("Send two error = %v, want ErrMailboxFull", err)
	}
	return box.MemoryDomainReport()
}

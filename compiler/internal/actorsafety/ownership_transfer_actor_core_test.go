package actorsafety

import (
	"errors"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorCoreTransferOwnedRegionMove(t *testing.T) {
	decision, err := PlanOwnershipTransfer(OwnershipTransferRequest{
		Value: Value{
			Name: "region",
			Type: "island",
			Kind: ValueOwnedRegion,
		},
		Mode:                   SendMove,
		SourceDomainID:         "domain:actor:sender",
		DestinationDomainID:    "domain:actor:receiver",
		Bytes:                  64,
		Site:                   "actor.tetra:11",
		RequireMessageContract: true,
		MessageContract:        mustActorResourceMessageContract(t),
	})
	if err != nil {
		t.Fatalf("PlanOwnershipTransfer owned region: %v", err)
	}
	if !decision.SourceConsumed || decision.Event.Kind != runtimeabi.DomainEventMove ||
		decision.Event.DestinationID != "domain:actor:receiver" {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestActorCoreTransferSenderUseAfterMoveReject(t *testing.T) {
	checker := NewChecker(
		[]Value{{Name: "region", Type: "island", Kind: ValueOwnedRegion}},
	)
	err := checker.Check([]Event{
		{Kind: EventSend, Value: "region", Mode: SendMove, Site: "actor.tetra:11"},
		{Kind: EventUse, Value: "region", Site: "actor.tetra:12"},
	})
	if err == nil ||
		!strings.Contains(err.Error(), "cannot use moved region after send") {
		t.Fatalf("use-after-move error = %v", err)
	}
}

func TestActorCoreTransferReceiverOwnsMovedPayload(t *testing.T) {
	decision, err := PlanOwnershipTransfer(OwnershipTransferRequest{
		Value: Value{
			Name: "frame",
			Type: "island",
			Kind: ValueOwnedRegion,
		},
		Mode:                   SendMove,
		SourceDomainID:         "domain:actor:sender",
		DestinationDomainID:    "domain:actor:receiver",
		Bytes:                  128,
		Site:                   "actor.tetra:15",
		RequireMessageContract: true,
		MessageContract:        mustActorResourceMessageContract(t),
	})
	if err != nil {
		t.Fatalf("PlanOwnershipTransfer receiver owns: %v", err)
	}
	if decision.Event.DestinationID != "domain:actor:receiver" ||
		decision.Event.Bytes != 128 ||
		decision.Event.ReasonCode != "domain.move.owned" {
		t.Fatalf("move event = %+v", decision.Event)
	}
}

func TestActorCoreTransferBorrowedPayloadReject(t *testing.T) {
	_, err := PlanOwnershipTransfer(OwnershipTransferRequest{
		Value:                  Value{Name: "view", Type: "[]u8", Kind: ValueBorrowed},
		Mode:                   SendBorrowed,
		SourceDomainID:         "domain:actor:sender",
		DestinationDomainID:    "domain:actor:receiver",
		Bytes:                  16,
		Site:                   "actor.tetra:20",
		RequireMessageContract: true,
		MessageContract:        nil,
	})
	if !errors.Is(err, ErrActorMessageBorrowedRequiresCopy) {
		t.Fatalf(
			"borrowed payload error = %v, want %v",
			err,
			ErrActorMessageBorrowedRequiresCopy,
		)
	}
}

func TestActorCoreTransferExplicitCopyFallback(t *testing.T) {
	decision, err := PlanOwnershipTransfer(OwnershipTransferRequest{
		Value:                  Value{Name: "view", Type: "[]u8", Kind: ValueBorrowed},
		Mode:                   SendCopy,
		SourceDomainID:         "domain:actor:sender",
		DestinationDomainID:    "domain:actor:receiver",
		Bytes:                  16,
		Site:                   "actor.tetra:21",
		RequireMessageContract: true,
		MessageContract:        mustActorBorrowedCopyMessageContract(t),
	})
	if err != nil {
		t.Fatalf("PlanOwnershipTransfer explicit copy: %v", err)
	}
	if decision.SourceConsumed || decision.BytesCopied != 16 ||
		decision.Event.Kind != runtimeabi.DomainEventCopy {
		t.Fatalf("copy decision = %+v", decision)
	}
}

func TestActorCoreTransferCallableUnsafeCaptureReject(t *testing.T) {
	_, err := PlanOwnershipTransfer(OwnershipTransferRequest{
		Value: Value{
			Name:                  "callback",
			Type:                  "fn()",
			Kind:                  ValueCallable,
			UnsafeCallableCapture: true,
		},
		Mode:                   SendCopy,
		SourceDomainID:         "domain:actor:sender",
		DestinationDomainID:    "domain:actor:receiver",
		Bytes:                  8,
		Site:                   "actor.tetra:25",
		RequireMessageContract: true,
		MessageContract:        mustActorCallableMessageContract(t),
	})
	if !errors.Is(err, ErrActorMessageCallableUnsafeCapture) {
		t.Fatalf(
			"unsafe callable capture error = %v, want %v",
			err,
			ErrActorMessageCallableUnsafeCapture,
		)
	}
}

func TestActorCoreTransferIslandResourceRejectWithoutContract(t *testing.T) {
	_, err := PlanOwnershipTransfer(OwnershipTransferRequest{
		Value: Value{
			Name: "region",
			Type: "island",
			Kind: ValueOwnedRegion,
		},
		Mode:                   SendMove,
		SourceDomainID:         "domain:actor:sender",
		DestinationDomainID:    "domain:actor:receiver",
		Bytes:                  64,
		Site:                   "actor.tetra:30",
		RequireMessageContract: true,
	})
	if !errors.Is(err, ErrActorMessageResourceRequiresMove) {
		t.Fatalf(
			"missing resource contract error = %v, want %v",
			err,
			ErrActorMessageResourceRequiresMove,
		)
	}
}

func TestActorCoreTransferNoDistributedZeroCopyClaim(t *testing.T) {
	report := TypedActorOwnershipTransferCoverage()
	if report.DistributedZeroCopyClaimed {
		t.Fatalf("distributed zero-copy must remain a non-claim")
	}
	if err := ValidateTypedActorOwnershipTransferCoverage(report); err != nil {
		t.Fatalf("ValidateTypedActorOwnershipTransferCoverage: %v", err)
	}
}

func mustActorResourceMessageContract(t *testing.T) *ActorMessageContractV1 {
	t.Helper()
	contract, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:      "WorkerMsg.resource",
		PayloadShape:     "island",
		OwnershipMode:    "owned",
		TransferKind:     "move",
		ContainsResource: true,
		OwnershipTransferDigest: ("sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456" +
			"789abcdef"),
		ResourceTransferContract: "owned_region_move",
	})
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 resource: %v", err)
	}
	return &contract
}

func mustActorBorrowedCopyMessageContract(t *testing.T) *ActorMessageContractV1 {
	t.Helper()
	contract, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:    "WorkerMsg.view",
		PayloadShape:   "slice:u8",
		OwnershipMode:  "owned_copy",
		TransferKind:   "copy",
		CopyKind:       "explicit_copy",
		ContainsBorrow: true,
	})
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 borrowed copy: %v", err)
	}
	return &contract
}

func mustActorCallableMessageContract(t *testing.T) *ActorMessageContractV1 {
	t.Helper()
	contract, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:            "WorkerMsg.callback",
		PayloadShape:           "callable",
		OwnershipMode:          "owned",
		TransferKind:           "copy",
		CopyKind:               "slot_copy",
		ContainsCallable:       true,
		CallableContractDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 callable: %v", err)
	}
	return &contract
}

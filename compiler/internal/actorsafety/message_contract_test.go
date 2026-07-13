package actorsafety

import (
	"errors"
	"strings"
	"testing"
)

func TestActorCoreMessageOwnedScalarAllowed(t *testing.T) {
	contract, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:   "WorkerMsg.scalar",
		PayloadShape:  "scalar:i32",
		OwnershipMode: "owned",
		TransferKind:  "copy",
		CopyKind:      "slot_copy",
	})
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 scalar: %v", err)
	}
	if contract.Schema != ActorMessageContractSchemaV1 ||
		contract.MessageType != "WorkerMsg.scalar" ||
		contract.PayloadShape != "scalar:i32" {
		t.Fatalf("contract = %+v", contract)
	}
	if contract.ContainsBorrow || contract.ContainsPointer ||
		contract.ContainsResource ||
		contract.ContainsCallable {
		t.Fatalf("scalar flags unexpectedly unsafe: %+v", contract)
	}
	if !strings.HasPrefix(contract.ContractDigest, "sha256:") {
		t.Fatalf("digest = %q", contract.ContractDigest)
	}
	if err := ValidateActorMessageContractV1(contract); err != nil {
		t.Fatalf("ValidateActorMessageContractV1 scalar: %v", err)
	}
}

func TestActorCoreMessageOwnedAggregateAllowed(t *testing.T) {
	contract, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:   "WorkerMsg.box",
		PayloadShape:  "aggregate:Box",
		OwnershipMode: "owned",
		TransferKind:  "copy",
		CopyKind:      "slot_copy",
	})
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 aggregate: %v", err)
	}
	if contract.PayloadShape != "aggregate:Box" {
		t.Fatalf("payload shape = %q", contract.PayloadShape)
	}
}

func TestActorCoreMessageBorrowedViewRequiresCopy(t *testing.T) {
	_, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:    "WorkerMsg.view",
		PayloadShape:   "slice:u8",
		OwnershipMode:  "borrowed",
		TransferKind:   "borrowed",
		ContainsBorrow: true,
	})
	if !errors.Is(err, ErrActorMessageBorrowedRequiresCopy) {
		t.Fatalf(
			"borrowed view error = %v, want %v",
			err,
			ErrActorMessageBorrowedRequiresCopy,
		)
	}
	contract, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:    "WorkerMsg.view",
		PayloadShape:   "slice:u8",
		OwnershipMode:  "owned_copy",
		TransferKind:   "copy",
		CopyKind:       "explicit_copy",
		ContainsBorrow: true,
	})
	if err != nil {
		t.Fatalf("explicit copied borrowed view should pass: %v", err)
	}
	if contract.CopyKind != "explicit_copy" {
		t.Fatalf("copy kind = %q", contract.CopyKind)
	}
}

func TestActorCoreMessageRawPointerRejected(t *testing.T) {
	_, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:     "WorkerMsg.ptr",
		PayloadShape:    "ptr",
		OwnershipMode:   "owned",
		TransferKind:    "unsafe_contract",
		ContainsPointer: true,
	})
	if !errors.Is(err, ErrActorMessagePointerUnsupported) {
		t.Fatalf(
			"raw pointer error = %v, want %v",
			err,
			ErrActorMessagePointerUnsupported,
		)
	}
}

func TestActorCoreMessageResourceMoveRequiresContract(t *testing.T) {
	_, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:      "WorkerMsg.resource",
		PayloadShape:     "island",
		OwnershipMode:    "owned",
		TransferKind:     "copy",
		CopyKind:         "slot_copy",
		ContainsResource: true,
	})
	if !errors.Is(err, ErrActorMessageResourceRequiresMove) {
		t.Fatalf(
			"resource copy error = %v, want %v",
			err,
			ErrActorMessageResourceRequiresMove,
		)
	}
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
		t.Fatalf("resource move with contract should pass: %v", err)
	}
	if !contract.ContainsResource || contract.TransferKind != "move" {
		t.Fatalf("resource contract = %+v", contract)
	}
}

func TestActorCoreMessageCallablePayloadUsesT12Contract(t *testing.T) {
	_, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:      "WorkerMsg.callback",
		PayloadShape:     "callable",
		OwnershipMode:    "owned",
		TransferKind:     "copy",
		CopyKind:         "slot_copy",
		ContainsCallable: true,
	})
	if !errors.Is(err, ErrActorMessageCallableRequiresContract) {
		t.Fatalf(
			"callable missing contract error = %v, want %v",
			err,
			ErrActorMessageCallableRequiresContract,
		)
	}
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
		t.Fatalf("callable with T12 digest should pass: %v", err)
	}
	if contract.CallableContractDigest == "" {
		t.Fatalf("missing callable digest in contract: %+v", contract)
	}
}

func TestActorCoreMessageTypedActorHandlePayloadAllowed(t *testing.T) {
	handle := mustActorHandleContract(t)
	contract, err := NewActorMessageContractV1(ActorMessageContractSpec{
		MessageType:               "WorkerMsg.handle",
		PayloadShape:              "actor_handle",
		OwnershipMode:             "owned",
		TransferKind:              "copy",
		CopyKind:                  "slot_copy",
		ActorHandleContractDigest: handle.Digest,
	})
	if err != nil {
		t.Fatalf("typed actor handle payload should pass: %v", err)
	}
	if contract.ActorHandleContractDigest != handle.Digest {
		t.Fatalf(
			"handle digest = %q, want %q",
			contract.ActorHandleContractDigest,
			handle.Digest,
		)
	}
}

func TestActorCoreMessageContractDigestDeterministic(t *testing.T) {
	spec := ActorMessageContractSpec{
		MessageType:   "WorkerMsg.scalar",
		PayloadShape:  "scalar:i32",
		OwnershipMode: "owned",
		TransferKind:  "copy",
		CopyKind:      "slot_copy",
	}
	left, err := NewActorMessageContractV1(spec)
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 left: %v", err)
	}
	right, err := NewActorMessageContractV1(spec)
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 right: %v", err)
	}
	if left.ContractDigest != right.ContractDigest {
		t.Fatalf(
			"digest mismatch for identical specs: %q != %q",
			left.ContractDigest,
			right.ContractDigest,
		)
	}
	changed := spec
	changed.PayloadShape = "aggregate:Box"
	other, err := NewActorMessageContractV1(changed)
	if err != nil {
		t.Fatalf("NewActorMessageContractV1 changed: %v", err)
	}
	if other.ContractDigest == left.ContractDigest {
		t.Fatalf(
			"digest did not change when payload shape changed: %q",
			other.ContractDigest,
		)
	}
}

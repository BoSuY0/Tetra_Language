package actorsafety

import (
	"errors"
	"strings"
	"testing"

	"tetra_language/compiler/actorwire"
)

func TestActorCoreHandleTypedLocal(t *testing.T) {
	contract, err := NewActorHandleContractV1(
		"actor",
		"WorkerMsg",
		"domain:actor:worker",
	)
	if err != nil {
		t.Fatalf("NewActorHandleContractV1: %v", err)
	}
	if contract.Schema != ActorHandleContractSchemaV1 {
		t.Fatalf("schema = %q", contract.Schema)
	}
	if contract.ActorType != "actor" || contract.MessageType != "WorkerMsg" {
		t.Fatalf("contract type pair = %q/%q", contract.ActorType, contract.MessageType)
	}
	if !contract.LocalOnly || !contract.Generation || !contract.Sendable {
		t.Fatalf(
			"contract flags = local:%v generation:%v sendable:%v",
			contract.LocalOnly,
			contract.Generation,
			contract.Sendable,
		)
	}
	if contract.Domain != "domain:actor:worker" {
		t.Fatalf("domain = %q", contract.Domain)
	}
	if !strings.HasPrefix(contract.Digest, "sha256:") {
		t.Fatalf("digest = %q, want sha256 prefix", contract.Digest)
	}
	if err := ValidateActorHandleContractV1(contract); err != nil {
		t.Fatalf("ValidateActorHandleContractV1: %v", err)
	}
}

func TestActorCoreHandleRejectsRawForgedRef(t *testing.T) {
	contract := mustActorHandleContract(t)
	err := ValidateActorHandleRawRef(contract, uint64(42), 1)
	if !errors.Is(err, ErrActorHandleForgedRawRef) {
		t.Fatalf(
			"ValidateActorHandleRawRef forged error = %v, want %v",
			err,
			ErrActorHandleForgedRawRef,
		)
	}
}

func TestActorCoreHandleDigestDeterministic(t *testing.T) {
	left := mustActorHandleContract(t)
	right := mustActorHandleContract(t)
	if left.Digest != right.Digest {
		t.Fatalf(
			"digest mismatch for identical contracts: %q != %q",
			left.Digest,
			right.Digest,
		)
	}
	changed, err := NewActorHandleContractV1("actor", "OtherMsg", "domain:actor:worker")
	if err != nil {
		t.Fatalf("NewActorHandleContractV1 changed: %v", err)
	}
	if changed.Digest == left.Digest {
		t.Fatalf("digest did not change when message type changed: %q", changed.Digest)
	}
}

func TestActorCoreHandleGenerationPreserved(t *testing.T) {
	contract := mustActorHandleContract(t)
	ref, err := actorwire.NewLocalActorRef(7, 9)
	if err != nil {
		t.Fatalf("NewLocalActorRef: %v", err)
	}
	if err := ValidateActorHandleRawRef(contract, ref.Raw(), 9); err != nil {
		t.Fatalf("ValidateActorHandleRawRef current generation: %v", err)
	}
	err = ValidateActorHandleRawRef(contract, ref.Raw(), 10)
	if !errors.Is(err, actorwire.ErrStaleActorGeneration) {
		t.Fatalf(
			"ValidateActorHandleRawRef stale error = %v, want %v",
			err,
			actorwire.ErrStaleActorGeneration,
		)
	}
}

func TestActorCoreHandleRemoteUnsupported(t *testing.T) {
	contract := mustActorHandleContract(t)
	ref, err := actorwire.NewRemoteActorRef(2, 3, 7, 9)
	if err != nil {
		t.Fatalf("NewRemoteActorRef: %v", err)
	}
	err = ValidateActorHandleRawRef(contract, ref.Raw(), 9)
	if !errors.Is(err, ErrActorHandleRemoteUnsupported) {
		t.Fatalf(
			"ValidateActorHandleRawRef remote error = %v, want %v",
			err,
			ErrActorHandleRemoteUnsupported,
		)
	}
}

func mustActorHandleContract(t *testing.T) ActorHandleContractV1 {
	t.Helper()
	contract, err := NewActorHandleContractV1(
		"actor",
		"WorkerMsg",
		"domain:actor:worker",
	)
	if err != nil {
		t.Fatalf("NewActorHandleContractV1: %v", err)
	}
	return contract
}

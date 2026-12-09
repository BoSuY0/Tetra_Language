package memoryfacts

import (
	"reflect"
	"testing"
)

func TestSnapshotResolvesExactReleaseBindingEvidence(t *testing.T) {
	graph := NewGraph("program")
	ordinal := uint32(0)
	word := uint32(1)
	bit := uint8(2)
	facts := []Fact{
		{
			ID:                   "release:binding",
			FunctionID:           "main",
			ValueID:              "value",
			SourceStage:          StagePLIR,
			ProvenanceClass:      ProvenanceSafeOwned,
			UnsafeClass:          UnsafeSafe,
			AliasState:           AliasUnique,
			Claim:                ClaimReleaseBinding,
			ReleaseBindingID:     "binding:value",
			ReleaseBindingDigest: "release-binding:sha256:digest",
			ReleaseDescriptorID:  "release:sha256:descriptor",
			ReleaseValueID:       "value",
			ReleaseBirthID:       "let:value",
			ReleaseAction:        "release_allocation",
			ReleaseGuardIDs:      []string{"guard.init"},
			EarlyReleaseSafe:     true,
		},
		{
			ID:                       "release:token",
			FunctionID:               "main",
			ValueID:                  "token",
			SourceStage:              StagePLIR,
			ProvenanceClass:          ProvenanceSafeOwned,
			UnsafeClass:              UnsafeSafe,
			AliasState:               AliasUnique,
			Claim:                    ClaimReleaseTokenBinding,
			ReleaseBindingID:         "binding:value",
			ReleaseBindingDigest:     "release-binding:sha256:digest",
			ReleaseDescriptorID:      "release:sha256:descriptor",
			ReleaseValueID:           "value",
			ReleaseBirthID:           "let:value",
			ReleaseAction:            "release_allocation",
			ReleaseLeafPath:          "",
			ReleaseTokenValueID:      "token",
			ReleaseTokenOrdinal:      &ordinal,
			ReleaseAllocationKind:    "alloc_intent",
			ReleaseAllocationValueID: "allocation",
			EarlyReleaseSafe:         true,
		},
		{
			ID:                          "release:drop-flag",
			FunctionID:                  "main",
			ValueID:                     "drop.state",
			SourceStage:                 StagePLIR,
			ProvenanceClass:             ProvenanceSafeOwned,
			UnsafeClass:                 UnsafeSafe,
			AliasState:                  AliasUnique,
			Claim:                       ClaimReleaseDropFlagBinding,
			ReleaseBindingID:            "binding:value",
			ReleaseBindingDigest:        "release-binding:sha256:digest",
			ReleaseDescriptorID:         "release:sha256:descriptor",
			ReleaseValueID:              "value",
			ReleaseBirthID:              "let:value",
			ReleaseAction:               "release_allocation",
			ReleaseLeafPath:             "",
			ReleaseDropFlagID:           "value.initialized",
			ReleaseDropFlagMode:         "bitset",
			ReleaseDropFlagStateValueID: "drop.state",
			ReleaseDropFlagWordIndex:    &word,
			ReleaseDropFlagBitIndex:     &bit,
			EarlyReleaseSafe:            true,
		},
	}
	for _, fact := range facts {
		id, err := graph.AddFact(fact)
		if err != nil {
			t.Fatalf("AddFact(%s): %v", fact.ID, err)
		}
		if err := graph.MarkValidated(id, "release_snapshot_test_v1"); err != nil {
			t.Fatalf("MarkValidated(%s): %v", fact.ID, err)
		}
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	key := ReleaseBindingKey{FunctionID: "main", BindingID: "binding:value"}
	if got := snapshot.FactsForReleaseBinding(key); len(got) != 3 {
		t.Fatalf("FactsForReleaseBinding = %#v", got)
	}
	evidence, err := snapshot.ResolveRelease(key)
	if err != nil {
		t.Fatalf("ResolveRelease: %v", err)
	}
	if evidence.ValueID != "value" || evidence.BirthID != "let:value" ||
		evidence.DescriptorID != "release:sha256:descriptor" ||
		evidence.Action != "release_allocation" || !evidence.EarlyReleaseSafe ||
		!reflect.DeepEqual(evidence.GuardIDs, []string{"guard.init"}) {
		t.Fatalf("release evidence = %#v", evidence)
	}
	if len(evidence.Tokens) != 1 || evidence.Tokens[0].Ordinal != 0 ||
		evidence.Tokens[0].AllocationValueID != "allocation" {
		t.Fatalf("release tokens = %#v", evidence.Tokens)
	}
	if len(evidence.DropFlags) != 1 || evidence.DropFlags[0].WordIndex != 1 ||
		evidence.DropFlags[0].BitIndex != 2 {
		t.Fatalf("release drop flags = %#v", evidence.DropFlags)
	}

	returned := snapshot.FactsForReleaseBinding(key)
	returned[0].ReleaseGuardIDs[0] = "mutated"
	resolvedAgain, err := snapshot.ResolveRelease(key)
	if err != nil || resolvedAgain.GuardIDs[0] != "guard.init" {
		t.Fatalf("snapshot release facts mutated: %#v, err=%v", resolvedAgain, err)
	}
}

func TestResolveReleaseRejectsConflictingDescriptorEvidence(t *testing.T) {
	graph := NewGraph("program")
	for index, descriptor := range []string{"release:a", "release:b"} {
		_, err := graph.AddFact(Fact{
			ID:                   FactID("binding:" + descriptor),
			FunctionID:           "main",
			SourceStage:          StagePLIR,
			ProvenanceClass:      ProvenanceSafeOwned,
			UnsafeClass:          UnsafeSafe,
			Claim:                ClaimReleaseBinding,
			ReleaseBindingID:     "binding:value",
			ReleaseDescriptorID:  descriptor,
			ReleaseValueID:       "value",
			ReleaseBirthID:       "let:value",
			ReleaseAction:        "release_allocation",
			ReleaseBindingDigest: "digest",
		})
		if err != nil {
			t.Fatalf("AddFact(%d): %v", index, err)
		}
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	_, err = snapshot.ResolveRelease(
		ReleaseBindingKey{FunctionID: "main", BindingID: "binding:value"},
	)
	if err == nil {
		t.Fatal("ResolveRelease accepted conflicting descriptors")
	}
}

func TestResolveReleaseRejectsInvalidatedOrDuplicateAuthoritativeFacts(t *testing.T) {
	base := Fact{
		ID:                   "binding:authoritative",
		FunctionID:           "main",
		SourceStage:          StagePLIR,
		ProvenanceClass:      ProvenanceSafeOwned,
		UnsafeClass:          UnsafeSafe,
		Claim:                ClaimReleaseBinding,
		ReleaseBindingID:     "binding:value",
		ReleaseBindingDigest: "digest",
		ReleaseDescriptorID:  "release:descriptor",
		ReleaseValueID:       "value",
		ReleaseBirthID:       "let:value",
		ReleaseAction:        "release_allocation",
	}
	key := ReleaseBindingKey{FunctionID: "main", BindingID: "binding:value"}
	t.Run("invalidated", func(t *testing.T) {
		graph := NewGraph("program")
		id, err := graph.AddFact(base)
		if err != nil {
			t.Fatalf("AddFact: %v", err)
		}
		if err := graph.MarkValidated(id, "release_snapshot_test_v1"); err != nil {
			t.Fatalf("MarkValidated: %v", err)
		}
		if err := graph.InvalidateFact(base.ID, "stale binding"); err != nil {
			t.Fatalf("InvalidateFact: %v", err)
		}
		snapshot, err := graph.Snapshot()
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		_, err = snapshot.ResolveRelease(key)
		if err == nil {
			t.Fatal("ResolveRelease accepted invalidated binding")
		}
	})
	t.Run("duplicate authoritative", func(t *testing.T) {
		graph := NewGraph("program")
		id, err := graph.AddFact(base)
		if err != nil {
			t.Fatalf("AddFact: %v", err)
		}
		if err := graph.MarkValidated(id, "release_snapshot_test_v1"); err != nil {
			t.Fatalf("MarkValidated: %v", err)
		}
		duplicate := base
		duplicate.ID = "binding:duplicate"
		duplicateID, err := graph.AddFact(duplicate)
		if err != nil {
			t.Fatalf("AddFact(duplicate): %v", err)
		}
		if err := graph.MarkValidated(
			duplicateID,
			"release_snapshot_test_v1",
		); err != nil {
			t.Fatalf("MarkValidated(duplicate): %v", err)
		}
		snapshot, err := graph.Snapshot()
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		_, err = snapshot.ResolveRelease(key)
		if err == nil {
			t.Fatal("ResolveRelease accepted duplicate authoritative bindings")
		}
	})
}

func TestResolveReleaseUsesBindingGuardsNotActionUnion(t *testing.T) {
	graph := NewGraph("program")
	binding := validReleaseFactForTest(ClaimReleaseBinding)
	binding.ReleaseGuardIDs = []string{"binding.guard"}
	bindingID, err := graph.AddFact(binding)
	if err != nil {
		t.Fatalf("AddFact(binding): %v", err)
	}
	if err := graph.MarkValidated(bindingID, "release_snapshot_test_v1"); err != nil {
		t.Fatalf("MarkValidated(binding): %v", err)
	}
	action := binding
	action.ID = "release:action"
	action.Claim = ClaimReleaseUse
	action.ReleaseUseRole = "drop"
	action.ReleaseGuardIDs = []string{"action.guard"}
	actionID, err := graph.AddFact(action)
	if err != nil {
		t.Fatalf("AddFact(action): %v", err)
	}
	if err := graph.MarkValidated(actionID, "release_snapshot_test_v1"); err != nil {
		t.Fatalf("MarkValidated(action): %v", err)
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	evidence, err := snapshot.ResolveRelease(
		ReleaseBindingKey{FunctionID: "main", BindingID: "binding:value"},
	)
	if err != nil {
		t.Fatalf("ResolveRelease: %v", err)
	}
	if !reflect.DeepEqual(evidence.GuardIDs, []string{"binding.guard"}) {
		t.Fatalf("binding guards = %v", evidence.GuardIDs)
	}
}

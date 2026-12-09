package actorsrt

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"
)

func TestStateTaskLedgerContractMatchesRepositoryV1(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "contracts", "actors",
		"actor-task-owned-region-layout.v1.json",
	)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, ActorTaskOwnedRegionLayoutJSONV1()) {
		t.Fatal("ActorTaskOwnedRegion layout contract is stale")
	}
}

func TestActorTaskOwnedRegionLayoutControlAndVariantV1(t *testing.T) {
	if unsafe.Sizeof(ActorTaskOwnedRegionV1{}) != ActorTaskOwnedRegionBytesV1 ||
		ActorTaskOwnedRegionAlignV1 != 64 || unsafe.Offsetof(ActorTaskOwnedRegionV1{}.Control) != 0 ||
		unsafe.Offsetof(ActorTaskOwnedRegionV1{}.Payload) != 8 {
		t.Fatal("ActorTaskOwnedRegionV1 layout changed")
	}
	control, err := EncodeActorTaskOwnedControlV1(ActorTaskOwnedEmptyV1, 0)
	if err != nil {
		t.Fatal(err)
	}
	state, epoch, ok := DecodeActorTaskOwnedControlV1(control)
	if !ok || state != ActorTaskOwnedEmptyV1 || epoch != 0 {
		t.Fatalf("empty control = %d/%d/%v", state, epoch, ok)
	}
	var region ActorTaskOwnedRegionV1
	region.Control.Store(control)
	if err := region.ReserveActorOwnedRegionV1(9); err != nil {
		t.Fatal(err)
	}
	state, epoch, ok = DecodeActorTaskOwnedControlV1(region.Control.Load())
	if !ok || state != ActorTaskOwnedActorReservedV1 || epoch != 1 ||
		region.OwnerGenerationV1() != 9 {
		t.Fatalf("Actor reserve = %d/%d/%v generation=%d", state, epoch, ok, region.OwnerGenerationV1())
	}
	before := region.Control.Load()
	if err := region.ReserveTaskOwnedRegionV1(9); err == nil || region.Control.Load() != before {
		t.Fatal("Task variant substitution mutated an Actor region")
	}
	if err := region.RollbackReservedOwnedRegionV1(ActorSlotKindActorV1); err != nil {
		t.Fatal(err)
	}
	if !ActorTaskOwnedPayloadZeroV1(&region) {
		t.Fatal("owned-region rollback did not scrub bytes 8..255")
	}
}

func TestActorTaskOwnedRegionGenericTransitionCannotPublishDirtyEmptyV1(t *testing.T) {
	var region ActorTaskOwnedRegionV1
	if err := region.ReserveActorOwnedRegionV1(9); err != nil {
		t.Fatal(err)
	}
	before := region.Control.Load()
	if err := region.CompareAndSwapOwnedStateV1(
		ActorTaskOwnedActorReservedV1,
		ActorTaskOwnedEmptyV1,
		1,
	); err == nil || region.Control.Load() != before || region.OwnerGenerationV1() != 9 {
		t.Fatal("generic owned-state transition published EMPTY without scrubbing payload")
	}
}

func TestStateTaskLedgerExactFixedReservationAndNoBorrowV1(t *testing.T) {
	ledger, err := NewStateTaskLedgerV1()
	if err != nil {
		t.Fatal(err)
	}
	snapshot := ledger.SnapshotV1()
	if !snapshot.FixedSealed || snapshot.ClassCapBytes != 536_870_912 ||
		snapshot.FixedBytes != 114_311_168 ||
		snapshot.DynamicCapBytes != 422_559_744 || snapshot.DynamicUsedBytes != 0 {
		t.Fatalf("STATE_TASK ledger = %#v", snapshot)
	}
	if snapshot.RelationBytes != 67_108_864 || snapshot.CompositeBytes != 1_048_576 ||
		snapshot.StructuredBytes != 46_153_728 {
		t.Fatalf("STATE_TASK fixed subledgers = %#v", snapshot)
	}
	if err := ledger.ReserveDynamicV1(
		StateTaskDynamicActorStateV1,
		snapshot.DynamicCapBytes,
	); err != nil {
		t.Fatal(err)
	}
	if err := ledger.ReserveDynamicV1(StateTaskDynamicTaskPayloadV1, 1); err == nil {
		t.Fatal("STATE_TASK dynamic subledger borrowed beyond its exact cap")
	}
	if err := ledger.ReleaseDynamicV1(
		StateTaskDynamicActorStateV1,
		snapshot.DynamicCapBytes,
	); err != nil {
		t.Fatal(err)
	}
}

func TestStateTaskLedgerFixedReservationRollsBackInReverseV1(t *testing.T) {
	tests := []struct {
		name         string
		failBefore   StateTaskFixedClassV1
		wantRollback []StateTaskFixedClassV1
	}{
		{name: "relation", failBefore: StateTaskFixedRelationV1},
		{name: "composite", failBefore: StateTaskFixedCompositeV1,
			wantRollback: []StateTaskFixedClassV1{StateTaskFixedRelationV1}},
		{name: "structured", failBefore: StateTaskFixedStructuredV1,
			wantRollback: []StateTaskFixedClassV1{
				StateTaskFixedCompositeV1,
				StateTaskFixedRelationV1,
			}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var rollback []StateTaskFixedClassV1
			ledger, err := newStateTaskLedgerV1(stateTaskLedgerBuildConfigV1{
				failBefore: test.failBefore,
				onRollback: func(class StateTaskFixedClassV1) {
					rollback = append(rollback, class)
				},
			})
			if err == nil || ledger == nil {
				t.Fatal("fixed subledger fault did not fail construction")
			}
			if !slices.Equal(rollback, test.wantRollback) {
				t.Fatalf("rollback order = %v, want %v", rollback, test.wantRollback)
			}
			snapshot := ledger.SnapshotV1()
			if snapshot.FixedSealed || snapshot.RelationBytes != 0 ||
				snapshot.CompositeBytes != 0 || snapshot.StructuredBytes != 0 ||
				snapshot.FixedBytes != 0 || snapshot.DynamicUsedBytes != 0 {
				t.Fatalf("failed fixed ledger retained a reservation: %#v", snapshot)
			}
		})
	}
}

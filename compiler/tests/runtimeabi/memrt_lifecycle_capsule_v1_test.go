package runtimeabi_test

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestLifecycleCapsuleExactStateWriterSequence(t *testing.T) {
	capsule, err := runtimeabi.NewKernelMemrtLifecycleCapsuleV1(
		runtimeabi.KernelMemrtLifecycleStandaloneV1,
		101,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		name   string
		run    func() error
		state  runtimeabi.KernelMemrtLifecycleStateV1
		writer runtimeabi.KernelMemrtLifecycleWriterV1
	}{
		{
			"claim",
			capsule.BeginStandaloneInitV1,
			runtimeabi.KernelMemrtLifecycleClaimingV1,
			runtimeabi.KernelMemrtLifecycleCoordinatorWriterV1,
		},
		{
			"handoff",
			capsule.HandoffInitToMemrtV1,
			runtimeabi.KernelMemrtLifecycleMemrtInitializingV1,
			runtimeabi.KernelMemrtLifecycleMemrtWriterV1,
		},
		{
			"active",
			capsule.CompleteInitV1,
			runtimeabi.KernelMemrtLifecycleActiveV1,
			runtimeabi.KernelMemrtLifecycleNoWriterV1,
		},
		{
			"quiesce",
			capsule.BeginQuiesceV1,
			runtimeabi.KernelMemrtLifecycleQuiescingV1,
			runtimeabi.KernelMemrtLifecycleCoordinatorWriterV1,
		},
		{
			"freeze",
			capsule.BeginFreezeV1,
			runtimeabi.KernelMemrtLifecycleFreezingV1,
			runtimeabi.KernelMemrtLifecycleCoordinatorWriterV1,
		},
		{
			"frozen",
			capsule.PublishFrozenV1,
			runtimeabi.KernelMemrtLifecycleFrozenV1,
			runtimeabi.KernelMemrtLifecycleCoordinatorWriterV1,
		},
		{
			"memrt teardown",
			capsule.BeginMemrtTeardownV1,
			runtimeabi.KernelMemrtLifecycleMemrtTeardownV1,
			runtimeabi.KernelMemrtLifecycleMemrtWriterV1,
		},
		{
			"root commit",
			capsule.PublishRootCommitV1,
			runtimeabi.KernelMemrtLifecycleRootCommitV1,
			runtimeabi.KernelMemrtLifecycleMemrtWriterV1,
		},
		{
			"root gone",
			capsule.PublishRootGoneV1,
			runtimeabi.KernelMemrtLifecycleRootGoneV1,
			runtimeabi.KernelMemrtLifecycleCoordinatorWriterV1,
		},
		{
			"external teardown",
			capsule.BeginExternalTeardownV1,
			runtimeabi.KernelMemrtLifecycleExternalTeardownV1,
			runtimeabi.KernelMemrtLifecycleCoordinatorWriterV1,
		},
		{
			"evidence",
			capsule.BeginEvidenceV1,
			runtimeabi.KernelMemrtLifecycleEvidenceV1,
			runtimeabi.KernelMemrtLifecycleEvidenceWriterV1,
		},
		{
			"sealed",
			capsule.SealV1,
			runtimeabi.KernelMemrtLifecycleSealedV1,
			runtimeabi.KernelMemrtLifecycleNoWriterV1,
		},
	}
	for _, step := range steps {
		if err := step.run(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		snapshot := capsule.SnapshotV1()
		if snapshot.State != step.state || snapshot.Writer != step.writer ||
			snapshot.Generation != 1 {
			t.Fatalf("%s snapshot = %#v", step.name, snapshot)
		}
	}
	if err := capsule.BeginQuiesceV1(); err == nil {
		t.Fatal("SEALED lifecycle returned to QUIESCING")
	}
}

func TestInitAbortedLifecycleCapsuleIsTerminalAndOrdered(t *testing.T) {
	capsule, err := runtimeabi.NewKernelMemrtLifecycleCapsuleV1(
		runtimeabi.KernelMemrtLifecycleStandaloneV1,
		202,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capsule.BeginStandaloneInitV1(); err != nil {
		t.Fatal(err)
	}
	if err := capsule.HandoffInitToMemrtV1(); err != nil {
		t.Fatal(err)
	}
	if err := capsule.ReturnInitFailureV1(runtimeabi.MemoryRuntimeV2StatusOSError); err != nil {
		t.Fatal(err)
	}
	mid := capsule.SnapshotV1()
	if mid.State != runtimeabi.KernelMemrtLifecycleClaimingV1 ||
		mid.Writer != runtimeabi.KernelMemrtLifecycleCoordinatorWriterV1 ||
		mid.LastStatus != runtimeabi.MemoryRuntimeV2StatusOSError {
		t.Fatalf("failure handback snapshot = %#v", mid)
	}
	if err := capsule.PublishInitAbortedV1(runtimeabi.MemoryRuntimeV2StatusOSError); err != nil {
		t.Fatal(err)
	}
	final := capsule.SnapshotV1()
	if final.State != runtimeabi.KernelMemrtLifecycleInitAbortedV1 ||
		final.Writer != runtimeabi.KernelMemrtLifecycleNoWriterV1 ||
		final.Generation != 1 || final.RootGeneration != 1 {
		t.Fatalf("INIT_ABORTED snapshot = %#v", final)
	}
	if err := capsule.BeginStandaloneInitV1(); err == nil {
		t.Fatal("INIT_ABORTED lifecycle allowed retry")
	}
	if err := capsule.CompleteInitV1(); err == nil {
		t.Fatal("INIT_ABORTED lifecycle became ACTIVE")
	}
}

func TestLifecycleCapsuleControlRejectsIllegalTuples(t *testing.T) {
	firstState := runtimeabi.KernelMemrtLifecycleUnclaimedV1
	lastState := runtimeabi.KernelMemrtLifecycleInitAbortedV1
	firstWriter := runtimeabi.KernelMemrtLifecycleNoWriterV1
	lastWriter := runtimeabi.KernelMemrtLifecycleEvidenceWriterV1
	for state := firstState; state <= lastState; state++ {
		for writer := firstWriter; writer <= lastWriter; writer++ {
			generation := uint64(1)
			if state == runtimeabi.KernelMemrtLifecycleUnclaimedV1 {
				generation = 0
			}
			word, ok := runtimeabi.EncodeKernelMemrtLifecycleControlV1(state, writer, generation)
			if ok != runtimeabi.ValidKernelMemrtLifecycleTupleV1(state, writer, generation) {
				t.Fatalf("tuple (%d,%d,%d) encode validity = %v", state, writer, generation, ok)
			}
			if ok {
				gotState, gotWriter, gotGeneration, decoded := runtimeabi.DecodeKernelMemrtLifecycleControlV1(
					word,
				)
				if !decoded || gotState != state || gotWriter != writer ||
					gotGeneration != generation {
					t.Fatalf(
						"tuple round trip = (%d,%d,%d,%v)",
						gotState,
						gotWriter,
						gotGeneration,
						decoded,
					)
				}
			}
		}
	}
}

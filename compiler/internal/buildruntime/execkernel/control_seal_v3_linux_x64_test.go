package execkernel_test

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

func TestBootstrapCapabilityPlanV3IsExactAndCollisionFree(t *testing.T) {
	rows := execkernel.BootstrapCapabilityPlanV3()
	if len(rows) != 9 {
		t.Fatalf("rows = %d, want 9", len(rows))
	}
	if err := execkernel.ValidateBootstrapCapabilityPlanV3(rows); err != nil {
		t.Fatal(err)
	}
	wantTargets := []uint32{198, 197, 196, 192, 193, 194, 197, 198, 199}
	for index, row := range rows {
		if row.Ordinal != uint32(index) || row.TargetFD != wantTargets[index] {
			t.Fatalf("row %d = %#v", index, row)
		}
	}
	mutated := append([]execkernel.BootstrapCapabilityPlanRowV3(nil), rows...)
	mutated[1].TargetFD = 198
	if err := execkernel.ValidateBootstrapCapabilityPlanV3(mutated); err == nil {
		t.Fatal("same-recipient target collision passed")
	}
}

func TestProcTransferStateV3RejectsEarlyAckAndActivation(t *testing.T) {
	machine := execkernel.NewControlSealLifecycleV3()
	validOrder := []execkernel.ControlSealEventV3{
		execkernel.ControlSealEventProtectedExecV3,
		execkernel.ControlSealEventTraceReceiptsVerifiedV3,
		execkernel.ControlSealEventCaptureReadyAcceptedV3,
		execkernel.ControlSealEventBootstrapResourcesMaterializedV3,
		execkernel.ControlSealEventCapabilitiesPreparedV3,
		execkernel.ControlSealEventCapabilitiesCommittedV3,
		execkernel.ControlSealEventCandidateControlClosedV3,
		execkernel.ControlSealEventReceiptSealedV3,
		execkernel.ControlSealEventProcTransferSentV3,
		execkernel.ControlSealEventCandidateSourcesClosedV3,
		execkernel.ControlSealEventProcAdoptionAckedV3,
		execkernel.ControlSealEventDirectChannelClosedV3,
		execkernel.ControlSealEventWorkerProcReadyV3,
		execkernel.ControlSealEventCandidateStoppedV3,
		execkernel.ControlSealEventWorkerActivatedV3,
	}
	if err := machine.Apply(execkernel.ControlSealEventProcAdoptionAckedV3); err == nil {
		t.Fatal("early ACK passed")
	}
	for _, event := range validOrder[:3] {
		if err := machine.Apply(event); err != nil {
			t.Fatalf("event %s: %v", event, err)
		}
	}
	if err := machine.Apply(execkernel.ControlSealEventCapabilitiesPreparedV3); err == nil {
		t.Fatal("PREPARE before post-Ready resource materialization passed")
	}
	for _, event := range validOrder[3:] {
		if err := machine.Apply(event); err != nil {
			t.Fatalf("event %s: %v", event, err)
		}
	}
	if err := machine.Apply(execkernel.ControlSealEventWorkerActivatedV3); err == nil {
		t.Fatal("second activation passed")
	}
}

func TestRawBundleV2PreadPlanIsExactAndUnique(t *testing.T) {
	plan, err := execkernel.ControlSealPreadPlanV3(
		0x1000_0000, 0x1000_2000, 0x2000_0000, 0x4000_0000,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 22 {
		t.Fatalf("pread rows = %d", len(plan))
	}
	var total uint64
	seen := map[string]bool{}
	for _, row := range plan {
		total += row.Length
		if seen[row.CallsiteID] {
			t.Fatalf("duplicate callsite %q", row.CallsiteID)
		}
		seen[row.CallsiteID] = true
	}
	if total != 1_073_152 ||
		!reflect.DeepEqual(
			plan[:11],
			execkernel.ControlSealPreadPassV3(
				0,
				0x1000_0000,
				0x1000_2000,
				0x2000_0000,
				0x4000_0000,
			),
		) {
		t.Fatalf("pread plan total/pass drifted: %d", total)
	}
	mutated := append([]execkernel.ControlSealPreadCallV3(nil), plan...)
	mutated[21].Length++
	if err := execkernel.ValidateControlSealPreadPlanV3(mutated); err == nil {
		t.Fatal("pread byte drift passed")
	}
}

func TestControlSealV3RollbackOrderIsReverseAndPhaseBound(t *testing.T) {
	want := []int{206, 205, 204, 203, 202, 201, 200, 3, 199, 198, 197, 194, 193, 192, 196}
	got := execkernel.ControlSealRollbackFDOrderV3(execkernel.ControlSealEventWorkerActivatedV3)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback = %v, want %v", got, want)
	}
}

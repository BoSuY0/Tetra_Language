package model

import "testing"

func TestTaskScopeV1Exhaustive(t *testing.T) {
	report, err := ExploreTaskScopeV1()
	if err != nil {
		t.Fatal(err)
	}
	if !report.FixedPoint || report.StateCount < 100 || report.TransitionCount < 200 ||
		report.TerminalCount == 0 {
		t.Fatalf("incomplete fixed point = %+v", report)
	}
	if report.MaxPendingEvents != 1 || report.MaxResultClaims != 1 ||
		report.MaxInflightIO != 1 {
		t.Fatalf("authority conservation = %+v", report)
	}
	for _, witness := range requiredWitnessesV1() {
		if !report.Witnesses[witness] {
			t.Fatalf("missing witness %q", witness)
		}
	}
	if StructuredMappingBytesV1 != 46153728 || BindingMappingBytesV1 != 2113536 ||
		DeadlineServiceBytesV1 != 548864 || OwnerCountV1 != 4097 ||
		ScopeRowsV1 != 131104 {
		t.Fatal("selected structured topology changed")
	}
}

func TestTaskScopeV1RejectsBrokenConservation(t *testing.T) {
	state := InitialStateV1()
	state.PendingEvents = 1
	if err := ValidateStateV1(state); err == nil {
		t.Fatal("orphan pending event was accepted")
	}
	state = InitialStateV1()
	state.ResultClaims = 2
	if err := ValidateStateV1(state); err == nil {
		t.Fatal("double result claim was accepted")
	}
	state = InitialStateV1()
	state.DeadlineCandidate = true
	if err := ValidateStateV1(state); err == nil {
		t.Fatal("duplicate deadline candidate was accepted")
	}
}

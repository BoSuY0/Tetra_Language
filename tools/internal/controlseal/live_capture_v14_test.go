package controlseal

import "testing"

func TestCSE3001LiveCaptureV14RejectsIncompleteActiveAuthority(t *testing.T) {
	if _, err := ExchangeTraceAuthorityV14(TraceAuthorityExchangeInputV14{}); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("trace authority failure = %v, want CSE3001", err)
	}
	if _, err := BootstrapProtectedTraceEndpointsV14(ProtectedTraceBootstrapInputV14{}); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("trace bootstrap failure = %v, want CSE3001", err)
	}
	if _, err := ReceiveAndAcceptCaptureReadyV14(CaptureReadyExpectationV14{}); FailureCode(
		err,
	) != "CSE3001" {
		t.Fatalf("capture Ready failure = %v, want CSE3001", err)
	}
	if _, err := MaterializeBootstrapResourcesV14(BootstrapResourceMaterializationInputV14{}); FailureCode(
		err,
	) != "CSE3002" {
		t.Fatalf("resource materialization failure = %v, want CSE3002", err)
	}
	if _, err := RunBootstrapCapabilityTransactionV14(BootstrapCapabilityTransactionInputV14{}); FailureCode(
		err,
	) != "CSE3002" {
		t.Fatalf("bootstrap transaction failure = %v, want CSE3002", err)
	}
}

func TestCSE3001LiveCaptureV15RejectsIncompleteActiveAuthority(t *testing.T) {
	if _, err := MaterializeBootstrapResourcesV15(
		BootstrapResourceMaterializationInputV15{},
	); FailureCode(err) != "CSE3002" {
		t.Fatalf("C15 resource materialization failure = %v, want CSE3002", err)
	}
	if _, err := RunBootstrapCapabilityTransactionV15(
		BootstrapCapabilityTransactionInputV15{},
	); FailureCode(err) != "CSE3002" {
		t.Fatalf("C15 bootstrap transaction failure = %v, want CSE3002", err)
	}
}

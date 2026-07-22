package freeze

import (
	"strings"
	"testing"
)

func TestGenerationCommitmentVector(t *testing.T) {
	t.Parallel()
	got, err := GenerationCommitment(strings.Repeat("11", 32), strings.Repeat("22", 32), strings.Repeat("33", 32), strings.Repeat("44", 32))
	if err != nil {
		t.Fatal(err)
	}
	if want := "05ea6fdb284fddaaa65244a90405de03c7d44861f475000c55e5d1a8cf1221c2"; got != want {
		t.Fatalf("commitment = %s, want %s", got, want)
	}
}

func TestFreezeReleaseAcquireLifecycle(t *testing.T) {
	t.Parallel()
	freeze := FreezeReceiptV2{
		Schema:                        FreezeReceiptV2Schema,
		BoundaryState:                 FreezePrepared,
		ExecutionGenerationU64:        "1",
		SourceDigestLedgerSHA256:      strings.Repeat("11", 32),
		ToolCapsuleSHA256:             strings.Repeat("22", 32),
		VerificationReportSHA256:      strings.Repeat("33", 32),
		EngineVectorRootSHA256:        strings.Repeat("44", 32),
		BootstrapGenerationCommitment: "05ea6fdb284fddaaa65244a90405de03c7d44861f475000c55e5d1a8cf1221c2",
		ReleaseSequenceU64:            "0",
		AcquireSequenceU64:            "0",
		ProductDispatchEnabled:        false,
	}
	if err := ValidateFreezeReceipt(freeze); err != nil {
		t.Fatalf("ValidateFreezeReceipt: %v", err)
	}

	ready, err := ReleaseTrustReady(freeze, strings.Repeat("55", 32), strings.Repeat("66", 32))
	if err != nil {
		t.Fatalf("ReleaseTrustReady: %v", err)
	}
	if ready.BoundaryState != TrustReady || !ready.ProductDispatchEnabled || ready.ReleaseSequenceU64 != "1" || ready.AcquireSequenceU64 != "2" {
		t.Fatalf("unexpected ready receipt: %#v", ready)
	}
	if err := ValidateAcquire(freeze, ready); err != nil {
		t.Fatalf("ValidateAcquire: %v", err)
	}

	mutated := ready
	mutated.BootstrapTrustBundleSHA256 = strings.Repeat("77", 32)
	if err := ValidateAcquire(freeze, mutated); err == nil {
		t.Fatal("mutated trust bundle was accepted")
	}
}

func TestFreezeLifecycleRejectsV1CyclePlaceholderAndReplay(t *testing.T) {
	t.Parallel()
	valid := FreezeReceiptV2{
		Schema:                        FreezeReceiptV2Schema,
		BoundaryState:                 FreezePrepared,
		ExecutionGenerationU64:        "1",
		SourceDigestLedgerSHA256:      strings.Repeat("11", 32),
		ToolCapsuleSHA256:             strings.Repeat("22", 32),
		VerificationReportSHA256:      strings.Repeat("33", 32),
		EngineVectorRootSHA256:        strings.Repeat("44", 32),
		BootstrapGenerationCommitment: "05ea6fdb284fddaaa65244a90405de03c7d44861f475000c55e5d1a8cf1221c2",
		ReleaseSequenceU64:            "0",
		AcquireSequenceU64:            "0",
		ProductDispatchEnabled:        false,
	}
	cases := map[string]FreezeReceiptV2{}
	v1 := valid
	v1.Schema = "tetra.v1.roadmap-bootstrap-freeze-receipt.v1"
	cases["historical cyclic schema"] = v1
	zero := valid
	zero.BootstrapGenerationCommitment = strings.Repeat("0", 64)
	cases["placeholder commitment"] = zero
	released := valid
	released.ReleaseSequenceU64 = "1"
	cases["pre-released receipt"] = released
	enabled := valid
	enabled.ProductDispatchEnabled = true
	cases["early product dispatch"] = enabled
	for name, receipt := range cases {
		if err := ValidateFreezeReceipt(receipt); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

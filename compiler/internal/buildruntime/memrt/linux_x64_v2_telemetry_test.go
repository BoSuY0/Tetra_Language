package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64TelemetryCandidateAddsExactSnapshotSymbol(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	if len(candidate.Symbols) == 0 {
		t.Fatal("telemetry candidate has no symbols")
	}
	advertised := providerSymbolsForTest(candidate)
	last := advertised[len(advertised)-1]
	contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
		runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol,
	)
	if !ok {
		t.Fatal("telemetry contract is absent")
	}
	if last.Name != contract.Name || !last.HasSignature ||
		last.ParamSlots != contract.ParamSlots ||
		last.ReturnSlots != contract.ReturnSlots ||
		!last.HasContractDigest || last.ContractDigest != contract.Digest {
		t.Fatalf("telemetry symbol = %+v, want exact contract %+v", last, contract)
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("telemetry-only candidate validation = %v, want MEMRT1003", err)
	}
}

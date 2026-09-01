package callabi_test

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestMemoryRuntimeV2CallSignaturesAreExact(t *testing.T) {
	want := []struct {
		name    string
		params  int
		returns int
	}{
		{runtimeabi.MemoryRuntimeInitV2Symbol, 1, 1},
		{runtimeabi.MemoryRuntimeShutdownV2Symbol, 0, 1},
		{runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, 5, 2},
		{runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1},
		{runtimeabi.MemoryRuntimeAllocateV2Symbol, 5, 1},
		{runtimeabi.MemoryRuntimeDropBeginV2Symbol, 4, 1},
		{runtimeabi.MemoryRuntimeDropFinishV2Symbol, 4, 1},
		{runtimeabi.MemoryRuntimeDomainOpenV2Symbol, 8, 1},
		{runtimeabi.MemoryRuntimeDomainMoveV2Symbol, 7, 1},
		{runtimeabi.MemoryRuntimeDomainCloseV2Symbol, 5, 1},
		{runtimeabi.MemoryRuntimeTrimV2Symbol, 0, 1},
		{runtimeabi.MemoryRuntimeTelemetrySnapshotV2Symbol, 3, 2},
	}
	for _, expected := range want {
		signature, ok := runtimeabi.SignatureForSymbol(expected.name)
		if !ok || signature.ParamSlots != expected.params ||
			signature.ReturnSlots != expected.returns {
			t.Fatalf("SignatureForSymbol(%q) = %+v,%v, want %d/%d",
				expected.name, signature, ok, expected.params, expected.returns)
		}
		if err := runtimeabi.ValidateMemoryRuntimeV2CallSignature(
			expected.name,
			signature,
		); err != nil {
			t.Fatalf("ValidateMemoryRuntimeV2CallSignature(%q): %v", expected.name, err)
		}
	}
}

func TestStaleMemrtSixSlotDomainMoveRejectsBeforeSelection(t *testing.T) {
	stale := runtimeabi.Signature{ParamSlots: 6, ReturnSlots: 1}
	if err := runtimeabi.ValidateMemoryRuntimeV2CallSignature(
		runtimeabi.MemoryRuntimeDomainMoveV2Symbol,
		stale,
	); err == nil {
		t.Fatal("stale entries24 domain-move signature accepted")
	}
}

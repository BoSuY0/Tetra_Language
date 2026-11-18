package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

// The String payload is admitted only by the slot proof's local predicate;
// the shared owned-allocation slice predicate stays closed to String.
func TestOptionalRootSlotV16StringPayloadStaysLocal(t *testing.T) {
	if plirOwnedAllocationSliceType("str") {
		t.Fatal("plirOwnedAllocationSliceType admits String")
	}
	if !optionalRootSingleLeafPayloadV16("str") || !optionalRootSingleLeafPayloadV16("[]u8") {
		t.Fatal("slot proof refuses a single-leaf payload")
	}
	if optionalRootSingleLeafPayloadV16("Tri") {
		t.Fatal("slot proof treats an enum payload as a single leaf")
	}
}

// Payload tokens join under "value" without escaping "/", keep their order
// and keep their allocation authority.
func TestOptionalRootSlotV16PayloadTokens(t *testing.T) {
	if got := optionalRootSlotLeafPathV16(""); got != "value" {
		t.Fatalf("slice leaf path = %q", got)
	}
	if got := optionalRootSlotLeafPathV16("boxed.0/data"); got != "value/boxed.0/data" {
		t.Fatalf("enum leaf path = %q", got)
	}
	alloc := func(id string) releasecontract.ReleaseAllocationRefV1 {
		return releasecontract.ReleaseAllocationRefV1{
			Kind: releasecontract.ReleaseAllocationIntent, AllocationValueID: id,
		}
	}
	source := releasecontract.ReleaseBindingV1{Tokens: []releasecontract.ReleaseTokenBindingV1{
		{LeafPath: "bytes.0", TokenOrdinal: 0, Allocation: alloc("a")},
		{LeafPath: "boxed.0/data", TokenOrdinal: 1, Allocation: alloc("b")},
	}}
	target := []releasecontract.ReleaseTokenBindingV1{
		{LeafPath: "value/bytes.0", TokenOrdinal: 0},
		{LeafPath: "value/boxed.0/data", TokenOrdinal: 1},
	}
	if !optionalRootCopyPayloadTokensV16(source, target) {
		t.Fatal("exact payload tokens refused")
	}
	if target[1].Allocation != alloc("b") {
		t.Fatalf("slot token allocation = %#v", target[1].Allocation)
	}
	swapped := []releasecontract.ReleaseTokenBindingV1{target[1], target[0]}
	if optionalRootPayloadTokensV16(source, swapped) {
		t.Fatal("reordered payload tokens accepted")
	}
	if optionalRootPayloadTokensV16(source, target[:1]) {
		t.Fatal("missing payload token accepted")
	}
	stale := append([]releasecontract.ReleaseTokenBindingV1(nil), target...)
	stale[0].Allocation = alloc("other")
	if optionalRootPayloadTokensV16(source, stale) {
		t.Fatal("payload token with another allocation accepted")
	}
}

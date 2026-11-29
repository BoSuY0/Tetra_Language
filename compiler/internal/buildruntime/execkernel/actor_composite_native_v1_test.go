package execkernel

import (
	"bytes"
	"testing"
)

func TestKernelActorCompositeNativeV1ClosedConstructor(t *testing.T) {
	first, err := BuildKernelActorCompositeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildKernelActorCompositeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Code, second.Code) {
		t.Fatal("composite constructor is not deterministic")
	}
	if err := ValidateKernelActorCompositeCodeV1(second); err != nil {
		t.Fatal(err)
	}
	offsets := []uint32{
		first.JoinInitOffset, first.JoinArmOffset, first.JoinClaimOffset,
		first.JoinFinishOffset, first.OwnedReserveOffset, first.OwnedRollbackOffset,
		first.OwnedStateOffset,
	}
	for index, offset := range offsets {
		if offset%16 != 0 || int(offset) >= len(first.Code) ||
			(index > 0 && offset <= offsets[index-1]) {
			t.Fatalf("entry %d offset %#x is not an ordered aligned entry", index, offset)
		}
	}
	if first.JoinInitOffset != 0 || len(first.Code)%16 != 0 {
		t.Fatalf("composite Code geometry: init %#x len %d", first.JoinInitOffset,
			len(first.Code))
	}
	mutated := first
	mutated.Code = append([]byte(nil), first.Code...)
	mutated.Code[len(mutated.Code)/2] ^= 0x01
	if err := ValidateKernelActorCompositeCodeV1(mutated); err == nil {
		t.Fatal("mutated composite Code validated")
	}
	moved := first
	moved.OwnedStateOffset += 16
	if err := ValidateKernelActorCompositeCodeV1(moved); err == nil {
		t.Fatal("moved composite entry validated")
	}
	// Every native transition mask equals the closed table of the Go model
	// predicate, written here independently as edges.
	edges := map[[2]int]bool{
		{1, 2}: true, {1, 0}: true, {2, 3}: true, {2, 12}: true, {3, 4}: true,
		{3, 12}: true, {4, 5}: true, {4, 12}: true, {5, 11}: true, {10, 11}: true,
		{6, 7}: true, {6, 0}: true, {7, 8}: true, {7, 12}: true, {8, 9}: true,
		{9, 10}: true, {9, 11}: true, {11, 13}: true, {12, 13}: true, {13, 14}: true,
		{14, 0}: true,
	}
	count := 0
	for from := 0; from < 16; from++ {
		for to := 0; to < 16; to++ {
			got := compositeOwnedTransitionsV1[from]&(1<<to) != 0
			if got != edges[[2]int{from, to}] {
				t.Fatalf("owned transition %d -> %d = %v", from, to, got)
			}
			if got {
				count++
			}
		}
	}
	if count != len(edges) {
		t.Fatalf("owned transition edges %d, want %d", count, len(edges))
	}
}

package memrt

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorChildExternalCandidateV1StaysUnselected(t *testing.T) {
	if object, err := BuildLinuxX64ActorChildExternalObjectV1(); err == nil || object != nil {
		t.Fatal("unproved Actor child service became selectable")
	}
	first, err := buildLinuxX64ActorChildExternalUnverifiedV1()
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildLinuxX64ActorChildExternalUnverifiedV1()
	if err != nil {
		t.Fatal(err)
	}
	left, err := tobj.MarshalObject(first)
	if err != nil {
		t.Fatal(err)
	}
	right, err := tobj.MarshalObject(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(left, right) || len(first.Data) != runtimeabi.MemoryActorChildLedgerBytesV1 ||
		len(first.Symbols) != 7 || len(first.Code) == 0 {
		t.Fatal("private candidate bytes, ledger or entry count changed")
	}
	var rootLoads, ownDataLoads, authoritySites, hashCalls int
	for _, reloc := range first.Relocs {
		switch {
		case reloc.Kind == tobj.RelocDataDisp32 &&
			reloc.Name == runtimeabi.MemoryActorChildRootSlotV1Symbol:
			rootLoads++
		case reloc.Kind == tobj.RelocDataDisp32 && reloc.Name == "" && reloc.Addend == 0:
			ownDataLoads++
		case reloc.Kind == tobj.RelocBSSDisp32 && reloc.Name == "" && reloc.Addend == 0:
			authoritySites++
		case reloc.Kind == tobj.RelocCallRel32 && reloc.Name == linuxX64MemorySha256Symbol:
			hashCalls++
		default:
			t.Fatalf("unexpected private relocation: %+v", reloc)
		}
	}
	if rootLoads != 7 || ownDataLoads != 7 || authoritySites < 14 || hashCalls != 2 {
		t.Fatalf("private source edges: root=%d ledger=%d authority=%d hash=%d",
			rootLoads, ownDataLoads, authoritySites, hashCalls)
	}
}

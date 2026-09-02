package actorsrt

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestSupervisorRuntimeOwnerRejectsStaleUnionAndNoncanonicalRowsV1(t *testing.T) {
	profile := actorRuntimeObjectUnionForTestV1(t)
	bad := tobj.CloneObjectRequirementProfileV1(profile)
	for index := range bad.Rows {
		if bad.Rows[index].Kind == tobj.ObjectContractSupervisorFactoryV1 {
			bad.Rows[index].Digest[0] ^= 1
		}
	}
	mapping, err := NewCanonicalRuntimeOwnerMappingV1()
	if err != nil {
		t.Fatal(err)
	}
	before := append([]byte(nil), mapping...)
	if _, err := OpenSupervisorRuntimeOwnerV1(SupervisorRuntimeOwnerConfigV1{
		ObjectContractUnion: bad, RuntimeOwnerMapping: mapping, MappingGeneration: 1,
	}); err == nil {
		t.Fatal("accepted a substituted supervisor-factory object row")
	}
	if string(mapping) != string(before) {
		t.Fatal("stale union mutated Runtime owner mapping")
	}

	for ordinal := uint32(0); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		mapping, err = NewCanonicalRuntimeOwnerMappingV1()
		if err != nil {
			t.Fatal(err)
		}
		binary.LittleEndian.PutUint64(mapping[ordinal*64+8:ordinal*64+16], 1)
		if _, err := OpenSupervisorRuntimeOwnerV1(SupervisorRuntimeOwnerConfigV1{
			ObjectContractUnion: profile, RuntimeOwnerMapping: mapping, MappingGeneration: 1,
		}); err == nil {
			t.Fatalf("accepted prefilled Runtime owner row %d", ordinal)
		}
	}
}

func TestSupervisorRuntimeOwnerActivatesExactHandleFivePairV1(t *testing.T) {
	mapping, err := NewCanonicalRuntimeOwnerMappingV1()
	if err != nil {
		t.Fatal(err)
	}
	owner, err := OpenSupervisorRuntimeOwnerV1(SupervisorRuntimeOwnerConfigV1{
		ObjectContractUnion: actorRuntimeObjectUnionForTestV1(t),
		RuntimeOwnerMapping: mapping,
		MappingGeneration:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := owner.SnapshotV1()
	if snapshot.State != runtimeabi.RuntimeDomainOwnerActiveV1 ||
		snapshot.Ordinal != SupervisorRuntimeOwnerOrdinalV1 || snapshot.Generation != 1 ||
		snapshot.DomainHandle == 0 || snapshot.AllocatorAuthority == 0 ||
		snapshot.SubsystemContractDigest != SupervisorRuntimeOwnerContractDigestV1 ||
		snapshot.BudgetBytes != runtimeabi.MemoryRuntimeSupervisorFactoryBudgetBytesV2 ||
		snapshot.OwnerHandle != SupervisorRuntimeOwnerHandleV1 || !snapshot.PairActive {
		t.Fatalf("supervisor Runtime owner snapshot = %#v", snapshot)
	}
	for ordinal := uint32(0); ordinal < SupervisorRuntimeOwnerOrdinalV1; ordinal++ {
		start := ordinal * runtimeabi.RuntimeDomainOwnerSlotBytesV1
		if err := runtimeabi.ValidateRuntimeDomainOwnerFreeRowV1(
			mapping[start:start+runtimeabi.RuntimeDomainOwnerSlotBytesV1], ordinal,
		); err != nil {
			t.Fatalf("unrelated Runtime owner row %d changed: %v", ordinal, err)
		}
	}
}

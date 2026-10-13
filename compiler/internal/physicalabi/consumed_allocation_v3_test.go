package physicalabi

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

func TestConsumedAllocationV3CarriesMemoryWithoutSourceEffect(t *testing.T) {
	descriptor, err := releasederive.DeriveReleaseDescriptorV1(releasederive.OwnershipTree{
		Kind: releasederive.NodeOwnedAllocation, ShapeKey: "[]u8.v1", EarlyReleaseSafe: true,
	})
	if err != nil || descriptor.Root == nil {
		t.Fatalf("allocation descriptor: %v", err)
	}
	sig := semantics.FuncSig{
		ParamTypes: []string{"[]u8"}, ParamOwnership: []string{"consume"}, ParamSlots: 2,
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{descriptor.Root},
		ReturnType:              "Int", ReturnSlots: 1,
	}
	types := map[string]*semantics.TypeInfo{"[]u8": {SlotCount: 2}, "Int": {SlotCount: 1}}
	for _, enabled := range []bool{false, true} {
		abi, err := DeriveLinuxX64FunctionV3WithOwnerTokenMode(
			"dispose", sig, types, descriptor.Pool.Descriptors, enabled,
		)
		if err != nil {
			t.Fatal(err)
		}
		if !enabled {
			if abi != nil {
				t.Fatal("legacy owner-token mode acquired an implicit Memory ABI")
			}
			continue
		}
		if abi == nil || !abi.RequiresMemDomain || abi.MemoryDomainSlot != 0 ||
			abi.AllocatorAuthoritySlot != 1 || abi.SourceValueBaseSlot != 2 ||
			abi.PhysicalParamSlots != 5 || len(abi.ParamTokenSlots) != 1 {
			t.Fatalf("consumed allocation lacks its authenticated Memory pair: %#v", abi)
		}
	}
}

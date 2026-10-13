package memrt

import (
	"bytes"
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestIslandBootstrapObjectV1ExactShape(t *testing.T) {
	object, err := BuildLinuxX64IslandBootstrapObject()
	if err != nil {
		t.Fatal(err)
	}
	if len(object.Symbols) != 1 || len(object.Relocs) != 3 ||
		len(object.Data) != 0 || len(object.RData) != 0 || object.BSSBytes != 0 ||
		object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
		t.Fatal("standalone bootstrap is not a private Island-only binder")
	}
	contract := runtimeabi.MemoryRuntimeIslandOwnerBindContractV1()
	symbol := object.Symbols[0]
	if symbol.Name != contract.Name || symbol.ParamSlots != 2 || symbol.ReturnSlots != 1 ||
		symbol.ContractDigest != contract.Digest || symbol.CallABIDigest != contract.PhysicalDigest {
		t.Fatal("standalone bootstrap entry ABI changed")
	}
	for i, name := range []string{
		tobj.ObjectContractKindSymbolV1(tobj.ObjectContractIslandOwnerLayoutV1),
		tobj.ObjectContractKindSymbolV1(tobj.ObjectContractIslandLayoutV1),
		runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1,
	} {
		if object.Relocs[i].Name != name {
			t.Fatalf("bootstrap relocation %d: %q", i, object.Relocs[i].Name)
		}
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildLinuxX64IslandBootstrapObject()
	if err != nil {
		t.Fatal(err)
	}
	secondWire, err := tobj.MarshalObject(second)
	if err != nil || !bytes.Equal(wire, secondWire) {
		t.Fatal("bootstrap construction is not deterministic")
	}
	t.Logf("bootstrap executable SHA256: %x", sha256.Sum256(wire))
}

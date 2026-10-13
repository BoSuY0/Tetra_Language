package memrt

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestLinuxX64ActorMaintenanceObjectHasSealedOwnerClosure(t *testing.T) {
	for _, surface := range []bool{false, true} {
		t.Run(fmt.Sprintf("surface-%v", surface), func(t *testing.T) {
			object, err := BuildLinuxX64ActorMaintenanceObject(surface)
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateMaintenanceObject(object); err != nil {
				t.Fatal(err)
			}
			for _, kind := range []tobj.ObjectContractKindV1{
				tobj.ObjectContractActorTaskCompositeLayoutV1,
				tobj.ObjectContractActorRuntimeIntegratedV1,
			} {
				if !object.RequirementProfile.HasRow(kind) {
					t.Fatalf("missing sealed contract %v", kind)
				}
				count := 0
				for _, relocation := range object.Relocs {
					if relocation.Name == tobj.ObjectContractKindSymbolV1(kind) {
						count++
					}
				}
				if count != 1 {
					t.Fatalf("contract %v relocation count = %d", kind, count)
				}
			}
			wire, err := tobj.MarshalObject(object)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("actor maintenance surface=%v sha256=%x", surface, sha256.Sum256(wire))
			bad := *object
			bad.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
			for i := range bad.Relocs {
				if bad.Relocs[i].Name == tobj.ObjectContractKindSymbolV1(
					tobj.ObjectContractActorTaskCompositeLayoutV1,
				) {
					bad.Relocs[i].Name = tobj.ObjectContractKindSymbolV1(
						tobj.ObjectContractActorRuntimeIntegratedV1,
					)
					break
				}
			}
			if err := ValidateMaintenanceObject(&bad); err == nil {
				t.Fatal("accepted integrated digest as composite layout authority")
			}
		})
	}
}

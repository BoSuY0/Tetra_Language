package memrt

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestLinuxX64SurfaceMaintenanceObjectHasSealedOwnerClosure(t *testing.T) {
	base, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	surface, err := BuildLinuxX64SurfaceMaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64SurfaceMaintenanceObject: %v", err)
	}
	if err := ValidateMaintenanceObject(surface); err != nil {
		t.Fatalf("ValidateMaintenanceObject(surface): %v", err)
	}
	if base.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceRenderV1) {
		t.Fatal("base maintenance provider unexpectedly requires Surface owners")
	}
	if !surface.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceRenderV1) ||
		!surface.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceTextV1) {
		t.Fatal("Surface maintenance provider lacks its paired Surface owner closure")
	}
	surfaceRow := tobj.ObjectContractKindSymbolV1(tobj.ObjectContractSurfaceOwnerLayoutV1)
	baseSurfaceRelocations := 0
	for _, relocation := range base.Relocs {
		if relocation.Name == surfaceRow {
			baseSurfaceRelocations++
		}
	}
	if baseSurfaceRelocations != 0 {
		t.Fatalf("base Surface owner relocations = %d, want 0", baseSurfaceRelocations)
	}
	surfaceRelocations := 0
	for _, relocation := range surface.Relocs {
		if relocation.Name == surfaceRow {
			surfaceRelocations++
		}
	}
	if surfaceRelocations != 2 {
		t.Fatalf("Surface owner relocations = %d, want 2", surfaceRelocations)
	}
	wire, err := tobj.MarshalObject(surface)
	if err != nil {
		t.Fatalf("marshal Surface maintenance object: %v", err)
	}
	got := fmt.Sprintf("%x", sha256.Sum256(wire))
	const want = "2a17413f3eff0850467ba271d2eb51e4de2c0a8c2f799b0b1677fa7d8686d821"
	if got != want {
		t.Fatalf("Surface maintenance object sha256 = %s, want %s", got, want)
	}
}

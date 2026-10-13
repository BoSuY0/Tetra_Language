package execkernel

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
)

func TestMemrtMaintenanceSelectsExactActorOwnerClosure(t *testing.T) {
	for _, actors := range []bool{false, true} {
		for _, surface := range []bool{false, true} {
			t.Run(fmt.Sprintf("actors-%v-surface-%v", actors, surface), func(t *testing.T) {
				requirements := tobj.ObjectRequirementKernelMemrtV1
				if actors {
					requirements |= tobj.ObjectRequirementOwnerActorTaskV1
				}
				profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", requirements)
				if err != nil {
					t.Fatal(err)
				}
				program := &tobj.Object{Target: "linux-x64", RequirementProfile: &profile}
				selected, err := selectMemrtMaintenanceProviderV1([]*tobj.Object{program}, surface)
				if err != nil || len(selected) != 2 {
					t.Fatalf("selection: objects=%d, error=%v", len(selected), err)
				}
				provider := selected[1]
				if err := memrt.ValidateMaintenanceObject(provider); err != nil {
					t.Fatal(err)
				}
				p := provider.RequirementProfile
				if p.HasRequirement(tobj.ObjectRequirementOwnerActorTaskV1) != actors ||
					p.HasRequirement(tobj.ObjectRequirementOwnerSurfaceRenderV1) != surface {
					t.Fatal("selected provider has the wrong owner closure")
				}
				again, err := selectMemrtMaintenanceProviderV1(selected, surface)
				if err != nil || len(again) != 2 || again[1] != provider {
					t.Fatalf("existing provider was not retained: %v", err)
				}
				var other *tobj.Object
				if actors && surface {
					other, err = memrt.BuildLinuxX64SurfaceMaintenanceObject()
				} else if actors {
					other, err = memrt.BuildLinuxX64MaintenanceObject()
				} else {
					other, err = memrt.BuildLinuxX64ActorMaintenanceObject(surface)
				}
				if err != nil {
					t.Fatal(err)
				}
				_, err = selectMemrtMaintenanceProviderV1([]*tobj.Object{program, other}, surface)
				if err == nil {
					t.Fatal("accepted a substituted Actor owner closure")
				}
			})
		}
	}
}

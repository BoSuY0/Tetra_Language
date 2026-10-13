package linkcore

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
)

func TestMemoryRuntimeMaintenanceProviderIdentitiesAreCurrent(t *testing.T) {
	for _, actors := range []bool{false, true} {
		for _, surface := range []bool{false, true} {
			t.Run(fmt.Sprintf("actors-%v-surface-%v", actors, surface), func(t *testing.T) {
				var provider *tobj.Object
				var err error
				if actors {
					provider, err = memrt.BuildLinuxX64ActorMaintenanceObject(surface)
				} else if surface {
					provider, err = memrt.BuildLinuxX64SurfaceMaintenanceObject()
				} else {
					provider, err = memrt.BuildLinuxX64MaintenanceObject()
				}
				if err != nil {
					t.Fatal(err)
				}
				if !isExactMemoryRuntimeMaintenanceProviderV1(provider) {
					wire, err := tobj.MarshalObject(provider)
					if err != nil {
						t.Fatal(err)
					}
					t.Fatalf("maintenance identity is stale; wire SHA-256: %x", sha256.Sum256(wire))
				}
				provider.Code[0] ^= 1
				if isExactMemoryRuntimeMaintenanceProviderV1(provider) {
					t.Fatal("modified maintenance provider retained private-root authority")
				}
				provider.Code[0] ^= 1
				provider.Relocs[0].Addend++
				if isExactMemoryRuntimeMaintenanceProviderV1(provider) {
					t.Fatal("modified maintenance relocation retained private-root authority")
				}
			})
		}
	}
}

func TestMemoryRuntimeV2FullProviderIdentityIsCurrent(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(provider)
	if err != nil {
		t.Fatal(err)
	}
	if !isExactMemoryRuntimeV2FullProviderV1(provider) {
		t.Fatalf("full Memory provider identity is stale; current wire SHA-256: %x",
			sha256.Sum256(wire))
	}
	if len(provider.Code) == 0 {
		t.Fatal("full Memory provider has no executable code")
	}
	provider.Code[0] ^= 1
	if isExactMemoryRuntimeV2FullProviderV1(provider) {
		t.Fatal("modified Memory provider retained private-root authority")
	}
}

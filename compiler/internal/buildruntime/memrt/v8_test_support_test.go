package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func prepareMemoryRuntimeObjectsV8ForTest(t *testing.T, objects ...*tobj.Object) {
	t.Helper()
	for _, object := range objects {
		if object == nil {
			t.Fatal("nil TOBJ v8 test object")
		}
		if object.Target == "" {
			object.Target = "linux-x64"
		}
		if object.RequirementProfile == nil {
			var requirements tobj.ObjectRequirementV1
			for _, relocation := range object.Relocs {
				if strings.HasPrefix(
					relocation.Name,
					runtimeabi.MemoryRuntimeV1SymbolPrefix,
				) {
					requirements |= tobj.ObjectRequirementKernelMemrtV1
				}
			}
			profile, err := tobj.NewObjectRequirementProfileV1(
				object.Target,
				requirements,
			)
			if err != nil {
				t.Fatalf("TOBJ v8 test profile: %v", err)
			}
			object.RequirementProfile = &profile
		}
		for index := range object.Symbols {
			if object.Symbols[index].Section == 0 {
				object.Symbols[index].Section = tobj.SymbolSectionCodeV1
			}
		}
	}
}

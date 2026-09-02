package linker

import (
	"testing"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
)

func linkELFV8ForTest(
	t *testing.T,
	link func([]*tobj.Object, string) (*elf.Image, error),
	objects []*tobj.Object,
	mainName string,
) (*elf.Image, error) {
	t.Helper()
	prepareLinkerObjectsV8ForTest(t, objects)
	return link(objects, mainName)
}

func prepareLinkerObjectsV8ForTest(t *testing.T, objects []*tobj.Object) {
	t.Helper()
	for _, obj := range objects {
		if obj == nil {
			continue
		}
		if obj.RequirementProfile == nil {
			profile, err := tobj.NewObjectRequirementProfileV1(obj.Target, 0)
			if err != nil {
				t.Fatalf("prepare TOBJ v8 requirement profile: %v", err)
			}
			obj.RequirementProfile = &profile
		}
		for index := range obj.Symbols {
			if obj.Symbols[index].Section == 0 {
				obj.Symbols[index].Section = tobj.SymbolSectionCodeV1
			}
		}
	}
}

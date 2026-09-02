package compiler_test

import (
	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/format/tobj"
)

func writeLoweringObjectV8ForTest(path string, object *compiler.Object) error {
	if object == nil {
		return compiler.WriteObject(path, object)
	}
	if object.RequirementProfile == nil {
		profile, err := tobj.NewObjectRequirementProfileV1(object.Target, 0)
		if err != nil {
			return err
		}
		object.RequirementProfile = &profile
	}
	for index := range object.Symbols {
		if object.Symbols[index].Section == 0 {
			object.Symbols[index].Section = tobj.SymbolSectionCodeV1
		}
	}
	return compiler.WriteObject(path, object)
}

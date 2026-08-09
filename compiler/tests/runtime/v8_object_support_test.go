package compiler_test

import (
	"strings"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func writeRuntimeObjectV8ForTest(path string, object *compiler.Object) error {
	if object == nil {
		return compiler.WriteObject(path, object)
	}
	if object.RequirementProfile == nil {
		var requirements tobj.ObjectRequirementV1
		for _, relocation := range object.Relocs {
			if strings.HasPrefix(relocation.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
				requirements |= tobj.ObjectRequirementKernelMemrtV1
			}
		}
		profile, err := tobj.NewObjectRequirementProfileV1(object.Target, requirements)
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

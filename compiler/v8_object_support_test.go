package compiler

import (
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func writeCompilerTestObjectV8(path string, object *Object) error {
	if object == nil {
		return WriteObject(path, object)
	}
	if object.RequirementProfile == nil {
		var requirements tobj.ObjectRequirementV1
		actorRuntimeNames := make(map[string]struct{})
		for _, name := range append(
			append(
				append(
					append([]string{}, requiredActorRuntimeSymbols()...),
					requiredActorStateRuntimeSymbols()...,
				),
				requiredTaskRuntimeSymbols()...,
			),
			requiredTaskGroupRuntimeSymbols()...,
		) {
			actorRuntimeNames[name] = struct{}{}
		}
		surfaceRuntimeNames := make(map[string]struct{})
		for _, name := range requiredSurfaceRuntimeSymbols() {
			surfaceRuntimeNames[name] = struct{}{}
		}
		for _, symbol := range object.Symbols {
			if _, ok := actorRuntimeNames[symbol.Name]; ok {
				requirements |= tobj.ObjectRequirementActorRuntimeIntegratedV1
			}
			if _, ok := surfaceRuntimeNames[symbol.Name]; ok {
				requirements |= tobj.ObjectRequirementOwnerSurfaceRenderV1 |
					tobj.ObjectRequirementOwnerSurfaceTextV1
			}
		}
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
			return err
		}
		object.RequirementProfile = &profile
	}
	for index := range object.Symbols {
		if object.Symbols[index].Section == 0 {
			object.Symbols[index].Section = tobj.SymbolSectionCodeV1
		}
	}
	return WriteObject(path, object)
}

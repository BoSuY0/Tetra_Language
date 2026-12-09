package driver

import (
	"fmt"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/link/linker/linkcore"
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/runtime/runtimeabi"
)

func validateAutoIslandClosedSelectedProductV2(
	objects []*Object,
	sourceCount int,
	islandsDebug bool,
) error {
	if sourceCount <= 0 || sourceCount > len(objects) {
		return fmt.Errorf("closed Auto Island selected product lost its source prefix")
	}
	if err := validateAutoIslandClosedSourceObjectClosureV2(
		objects[:sourceCount],
		islandsDebug,
	); err != nil {
		return err
	}
	if objectsHaveLinuxDynamicImportsV1(objects) ||
		buildruntime.ObjectsReferenceExecutionKernelV1(objects) ||
		objectsRequireKernelMemrtV1(objects) ||
		!objectsRequireIslandBackingV1(objects) {
		return fmt.Errorf("closed Auto Island selected product is not Standalone")
	}
	for _, object := range objects {
		if object == nil || object.Target != "linux-x64" || object.RequirementProfile == nil ||
			object.RequirementProfile.Target != "linux-x64" ||
			object.RequirementProfile.Requirements&^autoIslandStandaloneRequirements != 0 {
			return fmt.Errorf("closed Auto Island selected product has a foreign requirement")
		}
		if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
			return fmt.Errorf("closed Auto Island selected product has an invalid profile: %w", err)
		}
	}
	return nil
}

func validateClosedIslandOriginPrefixV2(
	objects []*Object, origin *linkcore.ClosedIslandLinkOriginV1,
) error {
	if origin == nil || len(objects) != len(origin.Sources)+len(origin.Generated) {
		return fmt.Errorf("closed Auto Island object prefix has an unrecorded object")
	}
	for i, source := range origin.Sources {
		if objects[i] != source.ObjectV1() {
			return fmt.Errorf("closed Auto Island source object pointer changed")
		}
	}
	for i, generated := range origin.Generated {
		if objects[len(origin.Sources)+i] != generated.ObjectV1() {
			return fmt.Errorf("closed Auto Island generated object pointer changed")
		}
	}
	return nil
}

func objectSymbolSlotSignature(
	objects []*Object,
	name string,
) (int, int, error) {
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, symbol := range object.Symbols {
			if symbol.Name != name {
				continue
			}
			if !symbol.HasSignature {
				return 0, 0, fmt.Errorf(
					"memory runtime v2 main %q has no slot signature",
					name,
				)
			}
			return symbol.ParamSlots, symbol.ReturnSlots, nil
		}
	}
	return 0, 0, fmt.Errorf(
		"memory runtime v2 main %q is missing from linked objects",
		name,
	)
}

func objectsReferencePrivacyBrokerV1(objects []*Object) bool {
	required := make(map[string]struct{})
	for _, name := range runtimeabi.RequiredPrivacyBrokerSymbolsV1() {
		required[name] = struct{}{}
	}
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, reloc := range object.Relocs {
			if _, ok := required[reloc.Name]; ok {
				return true
			}
		}
	}
	return false
}

func objectsReferenceRuntimeSymbol(objects []*Object, name string) bool {
	for _, object := range objects {
		if object == nil {
			continue
		}
		for _, reloc := range object.Relocs {
			if reloc.Name == name {
				return true
			}
		}
	}
	return false
}

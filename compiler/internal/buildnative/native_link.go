package buildnative

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
)

func AppendLinkedObjects(objects []*tobj.Object, linked []*tobj.Object) []*tobj.Object {
	for _, obj := range linked {
		objects = append(objects, obj)
	}
	return objects
}

// NativeArtifactISARequirementForObjects returns the exact highest durable ISA
// requirement only when every linked object supplies one. An empty object
// attestation makes the final artifact opaque instead of manufacturing proof.
func NativeArtifactISARequirementForObjects(
	objects []*tobj.Object,
) (string, error) {
	return nativeArtifactISARequirementForObjectsAndLink(
		objects,
		x64.EmittedISARequirementPortable,
	)
}

// NativeArtifactISARequirementForExecutable includes machine code that the
// native linker and executable writer add outside the durable object set.
func NativeArtifactISARequirementForExecutable(
	objects []*tobj.Object,
	targetTriple string,
	codegenCacheVariant string,
) (string, error) {
	linkRequirement, err := linker.NativeLinkISARequirementForTarget(targetTriple)
	if err != nil {
		return "", err
	}
	if linkRequirement.TargetTriple() != targetTriple {
		return "", fmt.Errorf(
			"native link ISA requirement target %q does not match executable target %q",
			linkRequirement.TargetTriple(),
			targetTriple,
		)
	}
	requirement, err := linkRequirement.Requirement()
	if err != nil {
		return "", err
	}
	if err := validateNativeLinkISARequirementForVariant(
		requirement,
		codegenCacheVariant,
	); err != nil {
		return "", err
	}
	return nativeArtifactISARequirementForObjectsAndLink(objects, requirement)
}

func validateNativeLinkISARequirementForVariant(
	requirement x64.EmittedISARequirement,
	codegenCacheVariant string,
) error {
	if err := x64.ValidatePersistedEmittedISARequirement(
		requirement.String(),
		codegenCacheVariant,
	); err != nil {
		return fmt.Errorf("native link ISA requirement: %w", err)
	}
	return nil
}

func nativeArtifactISARequirementForObjectsAndLink(
	objects []*tobj.Object,
	linkRequirement x64.EmittedISARequirement,
) (string, error) {
	if len(objects) == 0 {
		return "", fmt.Errorf("native artifact ISA requirement: no objects")
	}
	if _, err := linkRequirement.IntelISATier(); err != nil {
		return "", fmt.Errorf("native link ISA requirement: %w", err)
	}
	highest := linkRequirement
	opaque := false
	for _, obj := range objects {
		if obj == nil {
			return "", fmt.Errorf("native artifact ISA requirement: nil object")
		}
		if err := tobj.ValidateEmittedISARequirementAttestation(
			obj.EmittedISARequirement,
		); err != nil {
			return "", fmt.Errorf("module %q: %w", obj.Module, err)
		}
		if err := x64.ValidatePersistedEmittedISARequirement(
			obj.EmittedISARequirement,
			obj.CodegenCacheVariant,
		); err != nil {
			return "", fmt.Errorf("module %q: %w", obj.Module, err)
		}
		if obj.EmittedISARequirement == "" {
			opaque = true
			continue
		}
		requirement, err := x64.ParseEmittedISARequirement(
			obj.EmittedISARequirement,
		)
		if err != nil {
			return "", fmt.Errorf("module %q: %w", obj.Module, err)
		}
		covers, err := requirement.Covers(highest)
		if err != nil {
			return "", fmt.Errorf("module %q: %w", obj.Module, err)
		}
		if covers {
			highest = requirement
		}
	}
	if opaque {
		return NativeArtifactISARequirementOpaque, nil
	}
	return highest.String(), nil
}

func LinkExecutable(
	outputPath string,
	target string,
	backend ExecutableBackend,
	objects []*tobj.Object,
	mainName string,
) error {
	if backend.Link == nil {
		return fmt.Errorf("target backend has no linker: %s", target)
	}
	return backend.Link(outputPath, objects, mainName)
}

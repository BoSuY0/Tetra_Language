package semantics

import (
	"fmt"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

func populateSemanticReleaseContracts(checked *CheckedProgram) error {
	if checked == nil {
		return fmt.Errorf("semantics: nil checked program release contract")
	}
	if checked.ReleaseABI != "" &&
		checked.ReleaseABI != releasecontract.ReleaseABIV1 {
		return fmt.Errorf(
			"semantics: release ABI %q, want %q",
			checked.ReleaseABI,
			releasecontract.ReleaseABIV1,
		)
	}
	checked.ReleaseABI = releasecontract.ReleaseABIV1
	if !checkedProgramNeedsIslandRelease(checked) {
		return nil
	}
	derived, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeOwnedIsland,
			ShapeKey:         "core.Island.v1",
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		return fmt.Errorf("semantics: derive island release descriptor: %w", err)
	}
	if derived.Root == nil ||
		derived.Root.Kind != releasecontract.DescriptorRefConcrete {
		return fmt.Errorf("semantics: island release descriptor has no concrete root")
	}
	for name, sig := range checked.FuncSigs {
		paramRoots := make(
			[]*releasecontract.ReleaseDescriptorRefV1,
			len(sig.ParamTypes),
		)
		for index, typeName := range sig.ParamTypes {
			if typeName != "island" ||
				!releaseParamOwnsCleanup(releaseOwnershipAt(sig.ParamOwnership, index)) {
				continue
			}
			paramRoots[index] = cloneSemanticReleaseRef(derived.Root)
		}
		sig.ParamReleaseDescriptors = paramRoots
		if sig.ReturnType == "island" && sig.ReturnOwnership != "borrow" {
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
		} else {
			sig.ReturnReleaseDescriptor = nil
		}
		if sig.ThrowsType == "island" {
			sig.ThrowReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
		} else {
			sig.ThrowReleaseDescriptor = nil
		}
		checked.FuncSigs[name] = sig
	}
	return mergeSemanticReleaseDescriptors(
		checked,
		derived.Pool.Descriptors,
	)
}

func mergeSemanticInterfaceReleaseContracts(
	checked *CheckedProgram,
	sets map[string]semanticInterfaceContractSet,
) error {
	modules := make([]string, 0, len(sets))
	for moduleName := range sets {
		modules = append(modules, moduleName)
	}
	sort.Strings(modules)
	for _, moduleName := range modules {
		set := sets[moduleName]
		if set.releaseABI == "" && len(set.releaseDescriptors) == 0 {
			continue
		}
		if set.releaseABI != releasecontract.ReleaseABIV1 {
			return fmt.Errorf(
				"interface module %s release ABI %q, want %q",
				moduleName,
				set.releaseABI,
				releasecontract.ReleaseABIV1,
			)
		}
		if checked.ReleaseABI != "" && checked.ReleaseABI != set.releaseABI {
			return fmt.Errorf(
				"interface module %s release ABI conflicts with %q",
				moduleName,
				checked.ReleaseABI,
			)
		}
		checked.ReleaseABI = set.releaseABI
		if err := mergeSemanticReleaseDescriptors(
			checked,
			set.releaseDescriptors,
		); err != nil {
			return fmt.Errorf("interface module %s: %w", moduleName, err)
		}
	}
	return nil
}

func mergeSemanticReleaseDescriptors(
	checked *CheckedProgram,
	descriptors []releasecontract.ReleaseDescriptorV1,
) error {
	if checked == nil {
		return fmt.Errorf("semantics: nil checked program release pool")
	}
	byID := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(checked.ReleaseDescriptors)+len(descriptors),
	)
	for _, descriptor := range checked.ReleaseDescriptors {
		byID[descriptor.ID] = descriptor
	}
	for _, descriptor := range descriptors {
		if existing, ok := byID[descriptor.ID]; ok &&
			!reflect.DeepEqual(existing, descriptor) {
			return fmt.Errorf(
				"release descriptor %q conflicts across modules",
				descriptor.ID,
			)
		}
		byID[descriptor.ID] = descriptor
	}
	merged := make([]releasecontract.ReleaseDescriptorV1, 0, len(byID))
	for _, descriptor := range byID {
		merged = append(merged, descriptor)
	}
	sort.Slice(merged, func(i, j int) bool {
		return merged[i].ID < merged[j].ID
	})
	checked.ReleaseDescriptors = merged
	return nil
}

func checkedProgramNeedsIslandRelease(checked *CheckedProgram) bool {
	for _, fn := range checked.Funcs {
		if fn.Decl == nil {
			continue
		}
		paramOwnership := make(map[string]string, len(fn.Decl.Params))
		for _, param := range fn.Decl.Params {
			paramOwnership[param.Name] = param.Ownership
			if param.Type.Name == "island" &&
				releaseParamOwnsCleanup(param.Ownership) {
				return true
			}
		}
		if fn.ReturnType == "island" || fn.ThrowsType == "island" {
			return true
		}
		for name, local := range fn.Locals {
			if local.TypeName != "island" {
				continue
			}
			if _, parameter := paramOwnership[name]; !parameter {
				return true
			}
		}
	}
	return false
}

func releaseParamOwnsCleanup(ownership string) bool {
	return ownership == "consume" || ownership == "inout"
}

func releaseOwnershipAt(values []string, index int) string {
	if index < 0 || index >= len(values) {
		return ""
	}
	return values[index]
}

func cloneSemanticReleaseRef(
	ref *releasecontract.ReleaseDescriptorRefV1,
) *releasecontract.ReleaseDescriptorRefV1 {
	if ref == nil {
		return nil
	}
	out := *ref
	if ref.TypeParamIndex != nil {
		index := *ref.TypeParamIndex
		out.TypeParamIndex = &index
	}
	return &out
}

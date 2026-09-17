package semantics

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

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
	var islandRoot *releasecontract.ReleaseDescriptorRefV1
	derivedDescriptors := make([]releasecontract.ReleaseDescriptorV1, 0, 4)
	if checkedProgramNeedsIslandRelease(checked) {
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
		islandRoot = cloneSemanticReleaseRef(derived.Root)
		derivedDescriptors = append(derivedDescriptors, derived.Pool.Descriptors...)
	}

	sliceRoots := make(map[string]*releasecontract.ReleaseDescriptorRefV1)
	for _, typeName := range checkedProgramOwnedAllocationSliceTypes(checked) {
		derived, err := deriveSemanticOwnedAllocationSliceDescriptor(typeName)
		if err != nil {
			return fmt.Errorf(
				"semantics: derive %s release descriptor: %w",
				typeName,
				err,
			)
		}
		if derived.Root == nil ||
			derived.Root.Kind != releasecontract.DescriptorRefConcrete {
			return fmt.Errorf("semantics: %s release descriptor has no concrete root", typeName)
		}
		sliceRoots[typeName] = cloneSemanticReleaseRef(derived.Root)
		derivedDescriptors = append(derivedDescriptors, derived.Pool.Descriptors...)
	}
	for name, sig := range checked.FuncSigs {
		paramRoots := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		for index, typeName := range sig.ParamTypes {
			ownership := releaseOwnershipAt(sig.ParamOwnership, index)
			switch {
			case typeName == "island" && islandRoot != nil &&
				releaseParamOwnsCleanup(ownership):
				paramRoots[index] = cloneSemanticReleaseRef(islandRoot)
			case ownedAllocationSliceType(typeName) && ownership == "consume":
				if paramRoots[index] != nil {
					break
				}
				if !sig.ReleaseContractLocal {
					return fmt.Errorf(
						("interface function %q consume parameter %d for %s is missing " +
							"authenticated release descriptor; regenerate .t4i"),
						name,
						index,
						typeName,
					)
				}
				if sliceRoots[typeName] == nil {
					return fmt.Errorf(
						"semantics: local %s consume parameter has no derived descriptor",
						typeName,
					)
				}
				paramRoots[index] = cloneSemanticReleaseRef(sliceRoots[typeName])
			case ownership == "borrow":
				paramRoots[index] = nil
			}
		}
		sig.ParamReleaseDescriptors = paramRoots
		if ownedAllocationSliceType(sig.ThrowsType) {
			return fmt.Errorf(
				("function %q owned slice throws are unsupported until authenticated " +
					"throw release ABI is available"),
				name,
			)
		}
		switch {
		case sig.ReturnType == "island" && sig.ReturnOwnership != "borrow" &&
			islandRoot != nil:
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(islandRoot)
		case ownedAllocationSliceType(sig.ReturnType) &&
			sig.ReturnOwnership != "borrow" &&
			sliceRoots[sig.ReturnType] != nil &&
			ownedAllocationSliceBuiltin(name):
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(sliceRoots[sig.ReturnType])
		case sig.ReturnOwnership == "borrow":
			sig.ReturnReleaseDescriptor = nil
		}
		if ownedAllocationSliceType(sig.ReturnType) &&
			semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
			!sig.ReleaseContractLocal && !strings.HasPrefix(name, "core.") {
			if sig.ReturnReleaseDescriptor == nil {
				return fmt.Errorf(
					("interface function %q owned return for %s is missing " +
						"authenticated release descriptor; regenerate .t4i"),
					name,
					sig.ReturnType,
				)
			}
			derived, err := deriveSemanticOwnedAllocationSliceDescriptor(
				sig.ReturnType,
			)
			if err != nil {
				return fmt.Errorf(
					"validate interface owned return for %s: %w",
					name,
					err,
				)
			}
			if sig.ReturnReleaseDescriptor.Kind !=
				releasecontract.DescriptorRefConcrete ||
				derived.Root == nil ||
				sig.ReturnReleaseDescriptor.DescriptorID != derived.Root.DescriptorID {
				return fmt.Errorf(
					("interface function %q owned return for %s has a noncanonical " +
						"release descriptor; regenerate .t4i"),
					name,
					sig.ReturnType,
				)
			}
		}
		if sig.ThrowsType == "island" && islandRoot != nil {
			sig.ThrowReleaseDescriptor = cloneSemanticReleaseRef(islandRoot)
		} else {
			sig.ThrowReleaseDescriptor = nil
		}
		checked.FuncSigs[name] = sig
	}
	if err := populateActorResultReleaseContractsV1(checked); err != nil {
		return err
	}
	if err := populateInoutAllocationReleaseV1(checked); err != nil {
		return err
	}
	if err := populateMemoryRawReleaseContractsV1(checked); err != nil {
		return err
	}
	return mergeSemanticReleaseDescriptors(checked, derivedDescriptors)
}

func deriveSemanticOwnedAllocationSliceDescriptor(
	typeName string,
) (releasederive.ResultV1, error) {
	if !ownedAllocationSliceType(typeName) {
		return releasederive.ResultV1{}, fmt.Errorf(
			"unsupported owned allocation slice type %q",
			typeName,
		)
	}
	return releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeOwnedAllocation,
			ShapeKey:         "core.OwnedAllocationSlice." + typeName + ".v1",
			EarlyReleaseSafe: true,
		},
	)
}

func checkedProgramOwnedAllocationSliceTypes(checked *CheckedProgram) []string {
	seen := make(map[string]struct{})
	visited := make(map[string]bool)
	var includeType func(string)
	includeType = func(typeName string) {
		if visited[typeName] {
			return
		}
		visited[typeName] = true
		if ownedAllocationSliceType(typeName) {
			seen[typeName] = struct{}{}
			return
		}
		if info := checked.Types[typeName]; info != nil && info.Kind == TypeStruct {
			for _, field := range info.Fields {
				includeType(field.TypeName)
			}
		}
	}
	for _, sig := range checked.FuncSigs {
		if !sig.ReleaseContractLocal {
			continue
		}
		for index, typeName := range sig.ParamTypes {
			if releaseOwnershipAt(sig.ParamOwnership, index) == "consume" &&
				ownedAllocationSliceType(typeName) {
				seen[typeName] = struct{}{}
			}
		}
		if ownedAllocationSliceType(sig.ReturnType) &&
			semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" {
			seen[sig.ReturnType] = struct{}{}
		}
	}
	for _, fn := range checked.Funcs {
		if fn.Decl != nil {
			for _, param := range fn.Decl.Params {
				if param.Ownership == "consume" &&
					ownedAllocationSliceType(param.Type.Name) {
					seen[param.Type.Name] = struct{}{}
				}
			}
		}
		if ownedAllocationSliceType(fn.ReturnType) &&
			(fn.Decl == nil || fn.Decl.ReturnOwnership != "borrow") {
			seen[fn.ReturnType] = struct{}{}
		}
		for _, local := range fn.Locals {
			// Inline constructor allocations have no separate slice local.
			// Their leaf types still need authenticated producer descriptors.
			includeType(local.TypeName)
		}
	}
	out := make([]string, 0, len(seen))
	for typeName := range seen {
		out = append(out, typeName)
	}
	sort.Strings(out)
	return out
}

func cloneSemanticReleaseRefs(
	refs []*releasecontract.ReleaseDescriptorRefV1,
	length int,
) []*releasecontract.ReleaseDescriptorRefV1 {
	out := make([]*releasecontract.ReleaseDescriptorRefV1, length)
	for index := 0; index < length && index < len(refs); index++ {
		out[index] = cloneSemanticReleaseRef(refs[index])
	}
	return out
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

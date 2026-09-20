package semantics

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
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
	actorStateRoots, actorStateDescriptors, err :=
		deriveSemanticActorStateReleaseDescriptorsV2(checked)
	if err != nil {
		return err
	}
	derivedDescriptors = append(derivedDescriptors, actorStateDescriptors...)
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
	rawRoots := make(map[string]*releasecontract.ReleaseDescriptorRefV1)
	if checkedProgramNeedsMemoryRawRelease(checked) {
		var err error
		rawRoots, derivedDescriptors, err = deriveSemanticMemoryRawDescriptors(
			derivedDescriptors,
		)
		if err != nil {
			return fmt.Errorf("semantics: derive raw Memory release descriptors: %w", err)
		}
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
			case isMemoryRawReleaseType(typeName) &&
				releaseParamOwnsCleanup(ownership) && rawRoots[typeName] != nil:
				paramRoots[index] = cloneSemanticReleaseRef(rawRoots[typeName])
			case ownership == "borrow":
				paramRoots[index] = nil
			}
		}
		sig.ParamReleaseDescriptors = paramRoots
		switch {
		case sig.ReturnType == "island" && sig.ReturnOwnership != "borrow" &&
			islandRoot != nil:
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(islandRoot)
		case ownedAllocationSliceType(sig.ReturnType) &&
			sig.ReturnOwnership != "borrow" &&
			sliceRoots[sig.ReturnType] != nil &&
			(ownedAllocationSliceBuiltin(name) ||
				(sig.ReleaseContractLocal && !sig.Generic && sig.ThrowsType != "")):
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(sliceRoots[sig.ReturnType])
		case isMemoryRawReleaseType(sig.ReturnType) &&
			sig.ReturnOwnership != "borrow" && rawRoots[sig.ReturnType] != nil:
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(rawRoots[sig.ReturnType])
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
		} else if ownedAllocationSliceType(sig.ThrowsType) &&
			sliceRoots[sig.ThrowsType] != nil {
			sig.ThrowReleaseDescriptor = cloneSemanticReleaseRef(sliceRoots[sig.ThrowsType])
		} else {
			sig.ThrowReleaseDescriptor = nil
		}
		if ownedAllocationSliceType(sig.ThrowsType) &&
			!sig.ReleaseContractLocal && !strings.HasPrefix(name, "core.") {
			if sig.ThrowReleaseDescriptor == nil {
				return fmt.Errorf(
					("interface function %q owned throw for %s is missing " +
						"authenticated release descriptor; regenerate .t4i"),
					name,
					sig.ThrowsType,
				)
			}
			derived, err := deriveSemanticOwnedAllocationSliceDescriptor(sig.ThrowsType)
			if err != nil {
				return fmt.Errorf("validate interface owned throw for %s: %w", sig.ThrowsType, err)
			}
			if sig.ThrowReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete ||
				derived.Root == nil ||
				sig.ThrowReleaseDescriptor.DescriptorID != derived.Root.DescriptorID {
				return fmt.Errorf(
					("interface function %q owned throw for %s has a noncanonical " +
						"release descriptor; regenerate .t4i"),
					name,
					sig.ThrowsType,
				)
			}
		}
		checked.FuncSigs[name] = sig
	}
	if err := mergeSemanticReleaseDescriptors(checked, derivedDescriptors); err != nil {
		return err
	}
	return bindSemanticActorStateContractsV2(checked, actorStateRoots)
}

func deriveSemanticActorStateReleaseDescriptorsV2(
	checked *CheckedProgram,
) (map[string]string, []releasecontract.ReleaseDescriptorV1, error) {
	roots := make(map[string]string)
	var descriptors []releasecontract.ReleaseDescriptorV1
	if checked == nil {
		return nil, nil, fmt.Errorf("semantics: nil Actor state release program")
	}
	for _, fn := range checked.Funcs {
		state := fn.ActorStateDescriptor
		if state == nil {
			continue
		}
		if _, exists := roots[state.Actor]; exists {
			continue
		}
		derived, err := releasederive.DeriveReleaseDescriptorV1(
			releasederive.OwnershipTree{
				Kind:            releasederive.NodeOwnedRuntime,
				ShapeKey:        "actor.state." + state.Digest,
				RuntimeActionID: "actor.state.direct-drop.v1",
			},
		)
		if err != nil {
			return nil, nil, fmt.Errorf(
				"semantics: derive Actor state release descriptor for %s: %w",
				state.Actor,
				err,
			)
		}
		if derived.Root == nil ||
			derived.Root.Kind != releasecontract.DescriptorRefConcrete ||
			derived.Root.DescriptorID == "" {
			return nil, nil, fmt.Errorf(
				"semantics: Actor state %s has no concrete release root",
				state.Actor,
			)
		}
		roots[state.Actor] = derived.Root.DescriptorID
		descriptors = append(descriptors, derived.Pool.Descriptors...)
	}
	return roots, descriptors, nil
}

func bindSemanticActorStateContractsV2(
	checked *CheckedProgram,
	roots map[string]string,
) error {
	if checked == nil {
		return fmt.Errorf("semantics: nil Actor state contract program")
	}
	if len(roots) == 0 {
		return nil
	}
	basePool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		checked.ReleaseDescriptors,
	)
	if err != nil {
		return fmt.Errorf("semantics: finalize Actor state release pool: %w", err)
	}
	rootSet := make(map[string]semanticsmodel.ActorSendableRootV1)
	for _, fn := range checked.Funcs {
		if fn.ActorStateDescriptor == nil {
			continue
		}
		for _, field := range fn.ActorStateDescriptor.Fields {
			key := field.TypeName + "\x00" + field.Name
			rootSet[key] = semanticsmodel.ActorSendableRootV1{
				Path: "$." + field.Name, TypeName: field.TypeName,
			}
		}
	}
	registryRoots := make([]semanticsmodel.ActorSendableRootV1, 0, len(rootSet))
	for _, root := range rootSet {
		registryRoots = append(registryRoots, root)
	}
	sort.Slice(registryRoots, func(i, j int) bool {
		if registryRoots[i].TypeName != registryRoots[j].TypeName {
			return registryRoots[i].TypeName < registryRoots[j].TypeName
		}
		return registryRoots[i].Path < registryRoots[j].Path
	})
	provisionalRegistry, err := semanticsmodel.BuildActorSendableRegistryV1(
		checked.Types,
		registryRoots,
		basePool.Digest,
		nil,
	)
	if err != nil {
		return err
	}
	releaseRoots, sendableDescriptors, err :=
		deriveSemanticActorSendableReleaseDescriptorsV1(provisionalRegistry)
	if err != nil {
		return err
	}
	if err := mergeSemanticReleaseDescriptors(checked, sendableDescriptors); err != nil {
		return err
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		checked.ReleaseDescriptors,
	)
	if err != nil {
		return fmt.Errorf("semantics: finalize Actor Sendable release pool: %w", err)
	}
	registry, err := semanticsmodel.BuildActorSendableRegistryV1(
		checked.Types,
		registryRoots,
		pool.Digest,
		releaseRoots,
	)
	if err != nil {
		return err
	}
	if err := semanticsmodel.ValidateActorSendableRegistryWithPoolV1(
		registry,
		pool,
	); err != nil {
		return fmt.Errorf("semantics: validate Actor Sendable release binding: %w", err)
	}
	checked.ActorSendableRegistry = registry
	boundByActor := make(map[string]*ActorStateDescriptorV1, len(roots))
	for index := range checked.Funcs {
		state := checked.Funcs[index].ActorStateDescriptor
		if state == nil {
			continue
		}
		bound := boundByActor[state.Actor]
		if bound == nil {
			value, err := semanticsmodel.BindActorStateDescriptorV1(
				*state,
				roots[state.Actor],
				pool.Digest,
				registry.Digest,
			)
			if err != nil {
				return fmt.Errorf(
					"semantics: bind Actor state descriptor for %s: %w",
					state.Actor,
					err,
				)
			}
			bound = &value
			boundByActor[state.Actor] = bound
		}
		checked.Funcs[index].ActorStateDescriptor =
			semanticsmodel.CloneActorStateDescriptorV1(bound)
		sig := checked.FuncSigs[checked.Funcs[index].Name]
		sig.ActorStateDescriptor = semanticsmodel.CloneActorStateDescriptorV1(bound)
		checked.FuncSigs[checked.Funcs[index].Name] = sig
	}
	return nil
}

func deriveSemanticActorSendableReleaseDescriptorsV1(
	registry semanticsmodel.ActorSendableRegistryV1,
) (map[string]string, []releasecontract.ReleaseDescriptorV1, error) {
	roots := make(map[string]string)
	descriptors := make([]releasecontract.ReleaseDescriptorV1, 0)
	for _, row := range registry.Types {
		if row.LocalTransfer != semanticsmodel.ActorSendableTransferMoveV1 {
			continue
		}
		derived, err := releasederive.DeriveReleaseDescriptorV1(
			releasederive.OwnershipTree{
				Kind:             releasederive.NodeOwnedRuntime,
				ShapeKey:         "actor.sendable." + row.TypeDigest,
				EarlyReleaseSafe: true,
				RuntimeActionID:  semanticsmodel.ActorSendableDirectDropActionV1,
			},
		)
		if err != nil {
			return nil, nil, fmt.Errorf(
				"semantics: derive Actor Sendable release descriptor for %s: %w",
				row.TypeName,
				err,
			)
		}
		if derived.Root == nil ||
			derived.Root.Kind != releasecontract.DescriptorRefConcrete ||
			derived.Root.DescriptorID == "" {
			return nil, nil, fmt.Errorf(
				"semantics: Actor Sendable type %s has no concrete release root",
				row.TypeName,
			)
		}
		roots[row.TypeName] = derived.Root.DescriptorID
		descriptors = append(descriptors, derived.Pool.Descriptors...)
	}
	return roots, descriptors, nil
}

func deriveSemanticMemoryRawDescriptors(
	descriptors []releasecontract.ReleaseDescriptorV1,
) (map[string]*releasecontract.ReleaseDescriptorRefV1, []releasecontract.ReleaseDescriptorV1, error) {
	roots := make(map[string]*releasecontract.ReleaseDescriptorRefV1, 3)
	derive := func(typeName string, tree releasederive.OwnershipTree) error {
		result, err := releasederive.DeriveReleaseDescriptorV1(tree)
		if err != nil {
			return err
		}
		if result.Root == nil || result.Root.Kind != releasecontract.DescriptorRefConcrete {
			return fmt.Errorf("%s has no concrete root", typeName)
		}
		roots[typeName] = cloneSemanticReleaseRef(result.Root)
		descriptors = append(descriptors, result.Pool.Descriptors...)
		return nil
	}
	allocatorTree := releasederive.OwnershipTree{
		Kind:             releasederive.NodeOwnedRuntime,
		ShapeKey:         "raw.Allocator.v1",
		RuntimeActionID:  "raw.Allocator.zeroize.v1",
		EarlyReleaseSafe: true,
	}
	if err := derive(rawAllocatorTypeName, allocatorTree); err != nil {
		return nil, nil, err
	}
	allocationTree := releasederive.OwnershipTree{
		Kind:             releasederive.NodeOwnedRuntime,
		ShapeKey:         "MemoryRawAllocationV1",
		RuntimeActionID:  "raw.Allocation.drop.v1",
		EarlyReleaseSafe: true,
	}
	if err := derive(rawAllocationTypeName, allocationTree); err != nil {
		return nil, nil, err
	}
	rejectedOrdinal := int32(1)
	if err := derive(rawFreeResultTypeName, releasederive.OwnershipTree{
		Kind:             releasederive.NodeEnum,
		ShapeKey:         "raw.FreeResult.v1",
		EarlyReleaseSafe: true,
		Children: []releasederive.OwnershipChild{
			{Path: "freed", Tree: releasederive.OwnershipTree{Kind: releasederive.NodeNoCleanup}},
			{
				Path: "$case1.payload0",
				Tree: allocationTree,
				Guards: []releasecontract.ReleaseGuardV1{{
					ID:              "raw.FreeResult.rejected",
					Kind:            releasecontract.ReleaseGuardEnumTagEq,
					ValuePath:       "tag",
					ExpectedOrdinal: &rejectedOrdinal,
				}},
			},
			{Path: "$case1.payload1", Tree: releasederive.OwnershipTree{Kind: releasederive.NodeNoCleanup}},
		},
	}); err != nil {
		return nil, nil, err
	}
	return roots, descriptors, nil
}

func checkedProgramNeedsMemoryRawRelease(checked *CheckedProgram) bool {
	if checked == nil {
		return false
	}
	for _, fn := range checked.Funcs {
		if fn.Decl != nil {
			for _, param := range fn.Decl.Params {
				if isMemoryRawReleaseType(param.Type.Name) {
					return true
				}
			}
		}
		if isMemoryRawReleaseType(fn.ReturnType) ||
			isMemoryRawReleaseType(fn.ThrowsType) {
			return true
		}
		for _, local := range fn.Locals {
			if isMemoryRawReleaseType(local.TypeName) {
				return true
			}
		}
	}
	return false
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
		if ownedAllocationSliceType(sig.ThrowsType) {
			seen[sig.ThrowsType] = struct{}{}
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
		if ownedAllocationSliceType(fn.ThrowsType) {
			seen[fn.ThrowsType] = struct{}{}
		}
		for _, local := range fn.Locals {
			if ownedAllocationSliceType(local.TypeName) {
				seen[local.TypeName] = struct{}{}
			}
		}
		// A value shape that carries an owned allocation slice inside it owns
		// that allocation just as a bare local would. Harvesting only the flat
		// locals left an aggregate whose only owned slice lives in a field
		// without a derived root, so the allocation builtin that fills the
		// field kept a nil return descriptor and the release plan had nothing
		// to bind. The reachable leaf types complete the harvest.
		collectOwnedAllocationSliceFieldTypes(fn.ReturnType, checked.Types, seen)
		collectOwnedAllocationSliceFieldTypes(fn.ThrowsType, checked.Types, seen)
		if fn.Decl != nil {
			for _, param := range fn.Decl.Params {
				collectOwnedAllocationSliceFieldTypes(
					param.Type.Name,
					checked.Types,
					seen,
				)
			}
		}
		for _, local := range fn.Locals {
			collectOwnedAllocationSliceFieldTypes(
				local.TypeName,
				checked.Types,
				seen,
			)
		}
	}
	out := make([]string, 0, len(seen))
	for typeName := range seen {
		out = append(out, typeName)
	}
	sort.Strings(out)
	return out
}

// collectOwnedAllocationSliceFieldTypes records every owned allocation slice
// type reachable through the fields, elements or payloads of typeName. The type
// itself is not recorded: the callers above already decide whether a flat owned
// slice in that position needs a root, and this walk is only about the ones a
// composite value carries.
func collectOwnedAllocationSliceFieldTypes(
	typeName string,
	types map[string]*TypeInfo,
	seen map[string]struct{},
) {
	if typeName == "" || ownedAllocationSliceType(typeName) ||
		!typeContainsOwnedAllocationSlice(typeName, types, nil) {
		return
	}
	collectOwnedAllocationSliceLeafTypes(typeName, types, map[string]bool{}, seen)
}

func collectOwnedAllocationSliceLeafTypes(
	typeName string,
	types map[string]*TypeInfo,
	visited map[string]bool,
	seen map[string]struct{},
) {
	if typeName == "" {
		return
	}
	if ownedAllocationSliceType(typeName) {
		seen[typeName] = struct{}{}
		return
	}
	if visited[typeName] {
		return
	}
	visited[typeName] = true
	info := types[typeName]
	if info == nil {
		return
	}
	switch info.Kind {
	case TypeArray, TypeOptional:
		collectOwnedAllocationSliceLeafTypes(info.ElemType, types, visited, seen)
	case TypeStruct:
		for _, field := range info.Fields {
			collectOwnedAllocationSliceLeafTypes(
				field.TypeName,
				types,
				visited,
				seen,
			)
		}
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payloadType := range enumCase.PayloadTypes {
				collectOwnedAllocationSliceLeafTypes(
					payloadType,
					types,
					visited,
					seen,
				)
			}
		}
	}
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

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
	canonicalProgram := checkedProgramUsesCanonicalReleaseV1(checked)
	aggregateRoots, aggregateDescriptors, err := deriveSemanticAggregateDescriptorsV1(
		checked.Types, canonicalProgram,
	)
	if err != nil {
		return err
	}
	derivedDescriptors = append(derivedDescriptors, aggregateDescriptors...)
	if err := bindSendTypedOwnedDescriptorsV2(checked, aggregateRoots); err != nil {
		return err
	}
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
	ownedTypes := checkedProgramOwnedAllocationSliceTypes(checked)
	if canonicalProgram && checkedProgramUsesStringV1(checked) {
		ownedTypes = append(ownedTypes, "str")
	}
	for _, typeName := range ownedTypes {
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
	canonicalAggregates := map[string]bool{}
	checkedWritebacks := map[string]map[int]bool{}
	for _, fn := range checked.Funcs {
		canonicalAggregates[fn.Name] = fn.CanonicalAggregateReleaseV1
		if len(fn.InoutOwnedSlicesV2) != 0 {
			checkedWritebacks[fn.Name] = fn.InoutOwnedSlicesV2
		}
	}
	for name, sig := range checked.FuncSigs {
		paramRoots := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		for index, typeName := range sig.ParamTypes {
			ownership := releaseOwnershipAt(sig.ParamOwnership, index)
			if stringAggregateUnownedParameterV7(typeName, ownership, checked.Types) {
				paramRoots[index] = nil
				continue
			}
			_, unguarded := OwnedAllocationLeavesV1(typeName, checked.Types)
			// Default Island parameters retain their caller's ownership. Only
			// an explicit consume may acquire a struct's Island leaves.
			unguarded = unguarded && !typeContainsIslandReleaseV2(typeName, checked.Types, nil)
			field, managedCarrier := FieldInfo{}, false
			if checkedWritebacks[name][index] {
				field, managedCarrier = ManagedBackingInoutField(sig, index, checked.Types)
			}
			switch {
			case GlobalOwnedInoutReleaseV10(checked, name, index) && sliceRoots[typeName] != nil:
				paramRoots[index] = cloneSemanticReleaseRef(sliceRoots[typeName])
			case InoutBareOwnedSliceReleaseV2(checked, name, index) && sliceRoots[typeName] != nil:
				paramRoots[index] = cloneSemanticReleaseRef(sliceRoots[typeName])
			case managedCarrier:
				derived, err := deriveBackingCarrierRelease(typeName, field)
				if err != nil {
					return fmt.Errorf("semantics: derive %s carrier writeback: %w", typeName, err)
				}
				paramRoots[index] = cloneSemanticReleaseRef(derived.Root)
				derivedDescriptors = append(derivedDescriptors, derived.Pool.Descriptors...)
			case canonicalAggregates[name] && unguarded && aggregateRoots[typeName] != nil &&
				InoutOwnedReleaseWritebackV1(sig, index):
				paramRoots[index] = cloneSemanticReleaseRef(aggregateRoots[typeName])
			case sig.ReleaseContractLocal && !sig.Async && !sig.Generic && unguarded &&
				(ownership == "" || ownership == "owned") && aggregateRoots[typeName] != nil:
				paramRoots[index] = cloneSemanticReleaseRef(aggregateRoots[typeName])
			case sig.ReleaseContractLocal && !sig.Async && !sig.Generic &&
				(ownership == "" || ownership == "owned") &&
				typeName != "str" && sliceRoots[typeName] != nil:
				paramRoots[index] = cloneSemanticReleaseRef(sliceRoots[typeName])
			case sig.ReleaseContractLocal && ownership != "borrow" &&
				aggregateRoots[sig.ReturnType] != nil &&
				aggregateParamCarriesReturnAuthorityV1(sig, index):
				// A String param only ever owns through an explicit consume.
				if typeName != "str" && sliceRoots[typeName] != nil {
					paramRoots[index] = cloneSemanticReleaseRef(sliceRoots[typeName])
				} else if aggregateRoots[typeName] != nil {
					paramRoots[index] = cloneSemanticReleaseRef(aggregateRoots[typeName])
				}
			case aggregateRoots[typeName] != nil && ownership == "consume" &&
				sig.ReleaseContractLocal:
				paramRoots[index] = cloneSemanticReleaseRef(aggregateRoots[typeName])
			case typeName == "island" && islandRoot != nil &&
				releaseParamOwnsCleanup(ownership):
				paramRoots[index] = cloneSemanticReleaseRef(islandRoot)
			case ownedAllocationValueTypeV1(typeName, canonicalProgram) && ownership == "consume":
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
		bindGuardedHeapSumForwardContractV12(checked, name, &sig)
		switch {
		case aggregateRoots[sig.ReturnType] != nil && sig.ReleaseContractLocal && !sig.Async &&
			keepStringAggregateReturnDescriptorV7(sig, checked.Types) &&
			sig.ReturnOwnership != "borrow":
			// A checked constructor already proved the exact backing it returns.
			// The generic aggregate root does not encode that backing claim.
			if _, backing := ManagedBackingConstructorField(sig, checked.Types); !backing {
				sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(aggregateRoots[sig.ReturnType])
			}
		case sig.ReturnType == "island" && sig.ReturnOwnership != "borrow" &&
			islandRoot != nil:
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(islandRoot)
		case ownedAllocationValueTypeV1(sig.ReturnType, canonicalProgram) &&
			sig.ReturnType != "str" &&
			sig.ReturnOwnership != "borrow" &&
			sliceRoots[sig.ReturnType] != nil &&
			(ownedAllocationSliceBuiltin(name) ||
				(sig.ReleaseContractLocal && !sig.Generic)):
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(sliceRoots[sig.ReturnType])
		case sig.ReturnType == "str" && canonicalOwnedStringBirthV1(name) &&
			sliceRoots["str"] != nil:
			// Only the copy builtin mints a String owner. A local function
			// keeps the descriptor its return authority proved, if any.
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(sliceRoots["str"])
		case isMemoryRawReleaseType(sig.ReturnType) &&
			sig.ReturnOwnership != "borrow" && rawRoots[sig.ReturnType] != nil:
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(rawRoots[sig.ReturnType])
		case sig.ReturnOwnership == "borrow":
			sig.ReturnReleaseDescriptor = nil
		}
		if ownedAllocationValueTypeV1(sig.ReturnType, canonicalProgram) &&
			sig.ReturnType != "str" &&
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
		if aggregateRoots[sig.ThrowsType] != nil && sig.ReleaseContractLocal {
			sig.ThrowReleaseDescriptor = cloneSemanticReleaseRef(aggregateRoots[sig.ThrowsType])
		} else if sig.ThrowsType == "island" && islandRoot != nil {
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
	refineGuardedHeapSumForwardCallersV12(checked)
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
	if !ownedAllocationValueTypeV1(typeName, true) {
		return releasederive.ResultV1{}, fmt.Errorf(
			"unsupported owned allocation slice type %q",
			typeName,
		)
	}
	return releasederive.DeriveReleaseDescriptorV1(semanticOwnedAllocationReleaseTreeV1(typeName))
}

func semanticOwnedAllocationReleaseTreeV1(typeName string) releasederive.OwnershipTree {
	return releasederive.OwnershipTree{
		Kind:             releasederive.NodeOwnedAllocation,
		ShapeKey:         "core.OwnedAllocationSlice." + typeName + ".v1",
		EarlyReleaseSafe: true,
	}
}

// OwnedAllocationDescriptorIDV1 returns the stable descriptor identity for a
// canonical owned allocation value. PLIR uses it for typed collection births
// and element takes that do not have a source-level function signature.
func OwnedAllocationDescriptorIDV1(typeName string) (string, error) {
	derived, err := deriveSemanticOwnedAllocationSliceDescriptor(typeName)
	if err != nil {
		return "", err
	}
	if derived.Root == nil ||
		derived.Root.Kind != releasecontract.DescriptorRefConcrete {
		return "", fmt.Errorf("owned allocation type %q has no concrete root", typeName)
	}
	return derived.Root.DescriptorID, nil
}

func checkedProgramUsesCanonicalReleaseV1(checked *CheckedProgram) bool {
	for _, fn := range checked.Funcs {
		if fn.CanonicalAggregateReleaseV1 {
			return true
		}
	}
	return false
}

// A String owner needs a root only where a String can be born or handed over.
func checkedProgramUsesStringV1(checked *CheckedProgram) bool {
	if checkedProgramStringLeavesV7(checked) {
		return true
	}
	for _, fn := range checked.Funcs {
		if fn.ReturnType == "str" {
			return true
		}
		if fn.Decl != nil {
			for _, param := range fn.Decl.Params {
				if param.Type.Name == "str" {
					return true
				}
			}
		}
		for _, local := range fn.Locals {
			if local.TypeName == "str" {
				return true
			}
		}
	}
	return false
}

func checkedProgramOwnedAllocationSliceTypes(checked *CheckedProgram) []string {
	seen := make(map[string]struct{})
	canonical := checkedProgramUsesCanonicalReleaseV1(checked)
	isOwned := func(typeName string) bool {
		return typeName != "str" && ownedAllocationValueTypeV1(typeName, canonical)
	}
	for _, sig := range checked.FuncSigs {
		if !sig.ReleaseContractLocal {
			continue
		}
		for index, typeName := range sig.ParamTypes {
			if releaseOwnershipAt(sig.ParamOwnership, index) == "consume" &&
				isOwned(typeName) {
				seen[typeName] = struct{}{}
			}
		}
		if isOwned(sig.ReturnType) &&
			semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" {
			seen[sig.ReturnType] = struct{}{}
		}
		if isOwned(sig.ThrowsType) {
			seen[sig.ThrowsType] = struct{}{}
		}
	}
	for _, fn := range checked.Funcs {
		if fn.Decl != nil {
			for _, param := range fn.Decl.Params {
				if param.Ownership == "consume" &&
					isOwned(param.Type.Name) {
					seen[param.Type.Name] = struct{}{}
				}
			}
		}
		if isOwned(fn.ReturnType) &&
			(fn.Decl == nil || fn.Decl.ReturnOwnership != "borrow") {
			seen[fn.ReturnType] = struct{}{}
		}
		if isOwned(fn.ThrowsType) {
			seen[fn.ThrowsType] = struct{}{}
		}
		for _, local := range fn.Locals {
			if isOwned(local.TypeName) {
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
		// Only an explicit V2 build admits a collection created straight into
		// a struct field (aggregate_collection_birth_v1.go), so only its
		// functions add these descriptors; the default lane's pool is unchanged.
		if canonical && fn.ExplicitMemoryRuntimeV2 {
			collectStructFieldCollectionTypesV1(fn.ReturnType, checked.Types, seen)
			collectStructFieldCollectionTypesV1(fn.ThrowsType, checked.Types, seen)
			if fn.Decl != nil {
				for _, param := range fn.Decl.Params {
					collectStructFieldCollectionTypesV1(
						param.Type.Name,
						checked.Types,
						seen,
					)
				}
			}
			for _, local := range fn.Locals {
				collectStructFieldCollectionTypesV1(
					local.TypeName,
					checked.Types,
					seen,
				)
			}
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

// collectStructFieldCollectionTypesV1 records every checked canonical
// collection type that typeName reaches through struct fields, nested structs
// included, together with the owned leaf types of its elements. Such a
// collection can be born straight into a field by core.collection_new without
// any local, parameter or return of its own type, so the harvest above never
// saw it and its birth referenced a descriptor the program did not carry. The
// walk does not look through enum payloads, optionals or fixed arrays: only a
// struct field is a place the lowering anchors a collection birth on.
func collectStructFieldCollectionTypesV1(
	typeName string,
	types map[string]*TypeInfo,
	seen map[string]struct{},
) {
	var walk func(string, map[string]bool)
	walk = func(name string, visiting map[string]bool) {
		info := types[name]
		if info == nil || info.Kind != TypeStruct || visiting[name] {
			return
		}
		visiting[name] = true
		defer delete(visiting, name)
		for _, field := range info.Fields {
			if fieldCollectionDescriptorTypeV1(field.TypeName, types) {
				seen[field.TypeName] = struct{}{}
				for _, leaf := range types[field.TypeName].CollectionElement.OwnedLeaves {
					if ownedAllocationValueTypeV1(leaf.TypeName, true) &&
						leaf.TypeName != "str" {
						seen[leaf.TypeName] = struct{}{}
					}
				}
				continue
			}
			walk(field.TypeName, visiting)
		}
	}
	walk(typeName, map[string]bool{})
}

// fieldCollectionDescriptorTypeV1 reports whether typeName is a checked
// canonical collection whose elements carry owned leaves, the only kind
// core.collection_new can produce.
func fieldCollectionDescriptorTypeV1(typeName string, types map[string]*TypeInfo) bool {
	if !ownedCollectionTypeV1(typeName, types) {
		return false
	}
	info := types[typeName]
	return info.CollectionElement != nil && len(info.CollectionElement.OwnedLeaves) != 0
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
			// A birth inside an aggregate still needs the bare Island descriptor.
			// Discovery here does not derive an aggregate transfer descriptor.
			if local.TypeName != "island" &&
				(!fn.CanonicalAggregateReleaseV1 ||
					!typeContainsIslandReleaseV2(local.TypeName, checked.Types, nil)) {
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

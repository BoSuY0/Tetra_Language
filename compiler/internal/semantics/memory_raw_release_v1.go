package semantics

import (
	"fmt"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

// Raw owners carry their complete authority inside the opaque value. Their
// descriptors must not mint the separate allocation-token lanes used by slices.
// These action identities describe trusted compiler cleanup, not source calls.
const (
	MemoryRawAllocatorCleanupV1  = "core.raw.Allocator.zeroize.v1"
	MemoryRawAllocationCleanupV1 = "core.raw.Allocation.drop.v1"
	MemoryRawFreeResultCleanupV1 = "core.raw.FreeResult.drop.v1"
)

func deriveMemoryRawReleaseV1(typeName string) (releasederive.ResultV1, error) {
	action, slots := "", 0
	switch typeName {
	case memoryRawAllocatorType:
		action, slots = MemoryRawAllocatorCleanupV1, 2
	case memoryRawAllocationType:
		action, slots = MemoryRawAllocationCleanupV1, 5
	case memoryRawFreeResultType:
		action, slots = MemoryRawFreeResultCleanupV1, 7
	default:
		return releasederive.ResultV1{}, fmt.Errorf("unsupported raw cleanup type %q", typeName)
	}
	return releasederive.DeriveReleaseDescriptorV1(releasederive.OwnershipTree{
		Kind:            releasederive.NodeOwnedRuntime,
		ShapeKey:        fmt.Sprintf("tetra.raw-owner.logical-layout.v1:%s:%d", typeName, slots),
		RuntimeActionID: action, EarlyReleaseSafe: true,
	})
}

// MemoryRawReleaseDescriptorMatchesV1 authenticates a compiler-owned cleanup
// against its complete derived shape, rather than trusting an action string.
func MemoryRawReleaseDescriptorMatchesV1(
	typeName string, descriptor releasecontract.ReleaseDescriptorV1,
) bool {
	derived, err := deriveMemoryRawReleaseV1(typeName)
	return err == nil && len(derived.Pool.Descriptors) == 1 &&
		reflect.DeepEqual(descriptor, derived.Pool.Descriptors[0])
}

// MemoryRawReleaseReferenceMatchesV1 authenticates the complete concrete root
// for an opaque raw owner. It does not prove the owner's source lifetime.
func MemoryRawReleaseReferenceMatchesV1(
	typeName string, ref *releasecontract.ReleaseDescriptorRefV1,
) bool {
	derived, err := deriveMemoryRawReleaseV1(typeName)
	return err == nil && ref != nil && reflect.DeepEqual(ref, derived.Root)
}

// MemoryRawTypeMatchesV1 checks all fields of a compiler-owned prelude type.
func MemoryRawTypeMatchesV1(name string, info *TypeInfo) bool {
	expected := make(map[string]*TypeInfo)
	addMemoryRawPreludeTypes(expected)
	return info != nil && expected[name] != nil && reflect.DeepEqual(info, expected[name])
}

func populateMemoryRawReleaseContractsV1(checked *CheckedProgram) error {
	needed := make(map[string]bool)
	visited := make(map[string]bool)
	var include func(string)
	include = func(name string) {
		if name == "" || visited[name] {
			return
		}
		visited[name] = true
		switch name {
		case memoryRawFreeResultType:
			needed[name] = true
			include(memoryRawAllocationType)
			return
		case memoryRawAllocatorType, memoryRawAllocationType:
			needed[name] = true
			return
		}
		if info := checked.Types[name]; info != nil {
			include(info.ElemType)
			for _, field := range info.Fields {
				include(field.TypeName)
			}
			for _, variant := range info.EnumCases {
				for _, payload := range variant.PayloadTypes {
					include(payload)
				}
			}
		}
	}
	// Prelude signatures exist in every program. Only source-reachable value
	// types require these descriptors; ordinary programs keep the same pool.
	for _, fn := range checked.Funcs {
		include(fn.ReturnType)
		include(fn.ThrowsType)
		for _, local := range fn.Locals {
			include(local.TypeName)
		}
	}
	if len(needed) == 0 {
		return nil
	}
	expectedTypes := make(map[string]*TypeInfo)
	addMemoryRawPreludeTypes(expectedTypes)
	for name, expected := range expectedTypes {
		if !reflect.DeepEqual(checked.Types[name], expected) {
			return fmt.Errorf("semantics: raw cleanup requires the frozen prelude type %q", name)
		}
	}
	names := make([]string, 0, len(needed))
	for name := range needed {
		names = append(names, name)
	}
	sort.Strings(names)
	roots := make(map[string]*releasecontract.ReleaseDescriptorRefV1, len(names))
	var descriptors []releasecontract.ReleaseDescriptorV1
	for _, name := range names {
		derived, err := deriveMemoryRawReleaseV1(name)
		if err != nil {
			return err
		}
		roots[name] = derived.Root
		descriptors = append(descriptors, derived.Pool.Descriptors...)
	}
	for name, sig := range checked.FuncSigs {
		params := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		for index, typeName := range sig.ParamTypes {
			if root := roots[typeName]; root != nil &&
				releaseOwnershipAt(sig.ParamOwnership, index) == "consume" {
				if params[index] != nil && !reflect.DeepEqual(params[index], root) {
					return fmt.Errorf("semantics: raw consumer %q has a noncanonical cleanup root", name)
				}
				params[index] = cloneSemanticReleaseRef(root)
			}
		}
		sig.ParamReleaseDescriptors = params
		if root := roots[sig.ReturnType]; root != nil && sig.ReturnOwnership != "borrow" {
			if sig.ReturnReleaseDescriptor != nil && !reflect.DeepEqual(sig.ReturnReleaseDescriptor, root) {
				return fmt.Errorf("semantics: raw producer %q has a noncanonical cleanup root", name)
			}
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(root)
		}
		checked.FuncSigs[name] = sig
	}
	return mergeSemanticReleaseDescriptors(checked, descriptors)
}

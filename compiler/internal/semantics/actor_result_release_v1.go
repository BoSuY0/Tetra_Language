package semantics

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

// A canonical descriptor is a contract, not evidence that an arbitrary value
// owns its payload. Call/return checking must prove that contract separately.
func actorResultReleaseV1(
	name string, types map[string]*TypeInfo,
) (releasederive.ResultV1, bool, error) {
	info := types[name]
	if info == nil || info.ActorResultName == "" {
		return releasederive.ResultV1{}, false, nil
	}
	return aggregateAllocationReleaseV1(name, types)
}

// Actor payload/state parameters use the same checked allocation trees as
// result payloads. A descriptor defines cleanup responsibility; caller proof
// still determines whether a particular argument actually owns those leaves.
func aggregateAllocationReleaseV1(
	name string, types map[string]*TypeInfo,
) (releasederive.ResultV1, bool, error) {
	info := types[name]
	if info == nil || ownedAllocationSliceType(name) ||
		len(allocationLeafPaths(name, types, "", map[string]bool{})) == 0 {
		return releasederive.ResultV1{}, false, nil
	}
	// Surface buffers have turn-scoped presenter ownership. Their slice fields
	// must not be reclassified as independently owned heap allocations.
	if _, surfaceOwned := surfaceActorTaskBoundaryValueType(name, types); surfaceOwned {
		return releasederive.ResultV1{}, false, nil
	}
	tree, supported := allocationReleaseTreeV1(name, types, map[string]bool{})
	if !supported {
		return releasederive.ResultV1{}, false, nil
	}
	derived, err := releasederive.DeriveReleaseDescriptorV1(tree)
	return derived, true, err
}

func allocationReleaseTreeV1(
	name string, types map[string]*TypeInfo, visiting map[string]bool,
) (releasederive.OwnershipTree, bool) {
	noCleanup := releasederive.OwnershipTree{Kind: releasederive.NodeNoCleanup}
	if ownedAllocationSliceType(name) {
		return releasederive.OwnershipTree{
			Kind:     releasederive.NodeOwnedAllocation,
			ShapeKey: "core.OwnedAllocationSlice." + name + ".v1", EarlyReleaseSafe: true,
		}, true
	}
	info := types[name]
	if info == nil || visiting[name] || info.RuntimeOwned {
		return noCleanup, false
	}
	if info.Kind == TypeI32 || info.Kind == TypeI64 ||
		info.Kind == TypeU8 || info.Kind == TypeBool {
		return noCleanup, true
	}
	visiting[name] = true
	defer delete(visiting, name)
	tree := releasederive.OwnershipTree{EarlyReleaseSafe: true}
	add := func(path, childType string, guards []releasecontract.ReleaseGuardV1) bool {
		child, ok := allocationReleaseTreeV1(childType, types, visiting)
		if !ok {
			return false
		}
		tree.Children = append(tree.Children, releasederive.OwnershipChild{
			Path: path, Tree: child, Guards: guards,
		})
		return true
	}
	switch info.Kind {
	case TypeStruct:
		tree.Kind = releasederive.NodeStruct
		for _, field := range info.Fields {
			var guards []releasecontract.ReleaseGuardV1
			if ownedAllocationSliceType(field.TypeName) {
				// Each independently droppable field needs its own initialized
				// bit so a later parent cleanup can skip the consumed leaf.
				guards = []releasecontract.ReleaseGuardV1{{
					ID: "leaf.initialized", Kind: releasecontract.ReleaseGuardDropFlagSet,
					FlagID: "initialized",
				}}
			}
			if !add(field.Name, field.TypeName, guards) {
				return noCleanup, false
			}
		}
	case TypeEnum:
		tree.Kind = releasederive.NodeEnum
		for _, row := range info.EnumCases {
			variant := releasederive.OwnershipTree{
				Kind: releasederive.NodeStruct, EarlyReleaseSafe: true,
			}
			for i, payload := range row.PayloadTypes {
				child, ok := allocationReleaseTreeV1(payload, types, visiting)
				if !ok {
					return noCleanup, false
				}
				variant.Children = append(variant.Children, releasederive.OwnershipChild{
					Path: fmt.Sprintf("payload%d", i), Tree: child,
				})
			}
			variant.ShapeKey = allocationShapeKeyV1([]any{
				name, row.Name, row.Ordinal, row.PayloadTypes, row.PayloadSlots, variant.Children,
			})
			ordinal := row.Ordinal
			tree.Children = append(tree.Children, releasederive.OwnershipChild{
				Path: fmt.Sprintf("$case%d", ordinal), Tree: variant,
				Guards: []releasecontract.ReleaseGuardV1{{
					ID:   fmt.Sprintf("variant.%d", ordinal),
					Kind: releasecontract.ReleaseGuardEnumTagEq, ValuePath: "tag",
					ExpectedOrdinal: &ordinal,
				}},
			})
		}
	case TypeOptional:
		tree.Kind = releasederive.NodeOptional
		if !add("$elem", info.ElemType, []releasecontract.ReleaseGuardV1{{
			ID: "optional.present", Kind: releasecontract.ReleaseGuardOptionalPresent,
			ValuePath: "tag",
		}}) {
			return noCleanup, false
		}
	case TypeArray:
		if info.ArrayLen <= 0 || uint64(info.ArrayLen) > uint64(^uint32(0)) {
			return noCleanup, false
		}
		tree.Kind = releasederive.NodeArray
		tree.ArrayLength = uint32(info.ArrayLen)
		if !add("$elem", info.ElemType, nil) {
			return noCleanup, false
		}
	default:
		// Strings, islands and other runtime owners need their exact contracts.
		return noCleanup, false
	}
	fields := make([][]any, 0, len(info.Fields))
	for _, field := range info.Fields {
		fields = append(fields, []any{field.Name, field.TypeName, field.Offset, field.SlotCount})
	}
	tree.ShapeKey = allocationShapeKeyV1([]any{
		name, info.Kind, info.SlotCount, info.ElemType, info.ArrayLen, fields, tree.Children,
	})
	return tree, true
}

func allocationShapeKeyV1(layout any) string {
	// The preimage contains only checked layout data, with declaration order and
	// nested shapes. Source positions, source paths and map iteration are excluded.
	raw, err := json.Marshal(layout)
	if err != nil {
		panic(err) // All callers supply the fixed JSON-compatible layout projection above.
	}
	return fmt.Sprintf("tetra.checked-allocation-layout.v1:%x", sha256.Sum256(raw))
}

func actorResultHasReleaseContractV1(sig FuncSig, types map[string]*TypeInfo) bool {
	if sig.ReturnReleaseDescriptor == nil || sig.ReturnOwnership == "borrow" {
		return false
	}
	derived, supported, err := actorResultReleaseV1(sig.ReturnType, types)
	return err == nil && supported && reflect.DeepEqual(derived.Root, sig.ReturnReleaseDescriptor)
}

func actorResultAllocationReturnProvenV1(
	expr frontend.Expr, name string, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) bool {
	owned := ownedAllocationTreeFromExpr(expr, name, funcs, types, module, imports, state)
	if !actorAllocationLeavesUniqueV1(owned, state) {
		return false
	}
	required := allocationLeafPaths(name, types, "", map[string]bool{})
	// Inactive variants have no live payload to release.
	activePrefix := ""
	if ordinal, known := actorResultConstructorOrdinalV1(expr, name, types, module, imports); known {
		activePrefix = fmt.Sprintf("$case%d.", ordinal)
	}
	for _, leaf := range required {
		if activePrefix != "" && !strings.HasPrefix(leaf, activePrefix) {
			continue
		}
		if _, ok := owned[leaf]; !ok {
			return false
		}
	}
	return true
}

// Two simultaneously live cleanup leaves cannot release the same allocation.
// Different cases of the same enum are mutually exclusive guarded obligations.
func actorAllocationLeavesUniqueV1(owned map[string]string, state *regionState) bool {
	paths := make([]string, 0, len(owned))
	for path, source := range owned {
		if source != "" {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	sources := make([]string, len(paths))
	for i, path := range paths {
		source := owned[path]
		seen := map[string]bool{}
		for state != nil && !seen[source] {
			seen[source] = true
			next, exists := state.ownershipAliasSource(source)
			if !exists || next == "" {
				break
			}
			source = next
		}
		sources[i] = source
		for j := 0; j < i; j++ {
			if allocationLeavesCanCoexistV1(path, paths[j]) &&
				ownershipAccessPathsAlias(source, sources[j]) {
				return false
			}
		}
	}
	return true
}

func allocationLeavesCanCoexistV1(left, right string) bool {
	a, b := strings.Split(left, "."), strings.Split(right, ".")
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return !strings.HasPrefix(a[i], "$case") || !strings.HasPrefix(b[i], "$case")
		}
	}
	return true
}

func actorResultConstructorOrdinalV1(
	expr frontend.Expr, name string, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (int32, bool) {
	if call, ok := expr.(*frontend.CallExpr); ok {
		enumType, row, found, err := resolveEnumCaseConstructorCall(call, types, module, imports)
		if err == nil && found && enumType == name {
			return row.Ordinal, true
		}
	} else if enumType, row, found, err := resolveEnumCaseExpr(
		expr, nil, nil, types, module, imports,
	); err == nil && found && enumType == name {
		return row.Ordinal, true
	}
	return 0, false
}

func seedActorResultReleaseContractsV1(
	funcs map[string]FuncSig, contexts map[string]semanticInterproceduralFunction,
	types map[string]*TypeInfo,
) error {
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		context := contexts[name]
		sig := funcs[name]
		if context.interfaceModule || context.fn == nil || len(context.fn.Body) == 0 ||
			!sig.ReleaseContractLocal || sig.ReturnOwnership == "borrow" {
			continue
		}
		derived, supported, err := actorResultReleaseV1(sig.ReturnType, types)
		if err != nil {
			return err
		}
		if supported {
			sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
			funcs[name] = sig
		}
	}
	return nil
}

func populateActorResultReleaseContractsV1(checked *CheckedProgram) error {
	var pool []releasecontract.ReleaseDescriptorV1
	names := make([]string, 0, len(checked.FuncSigs))
	for name := range checked.FuncSigs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sig := checked.FuncSigs[name]
		paramPool, err := populateActorConsumeReleaseV1(&sig, checked.Types)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		checked.FuncSigs[name] = sig
		pool = append(pool, paramPool...)
		if sig.ReturnReleaseDescriptor == nil {
			continue
		}
		derived, supported, err := actorResultReleaseV1(sig.ReturnType, checked.Types)
		if err != nil {
			return err
		}
		if !supported {
			continue
		}
		if !reflect.DeepEqual(derived.Root, sig.ReturnReleaseDescriptor) {
			return fmt.Errorf("ACTV1013: %s has a noncanonical actor result release contract", name)
		}
		pool = append(pool, derived.Pool.Descriptors...)
	}
	return mergeSemanticReleaseDescriptors(checked, pool)
}

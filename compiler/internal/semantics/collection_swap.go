package semantics

import (
	"fmt"
	"math"

	"tetra_language/compiler/internal/frontend"
)

const (
	collectionSwapBuiltin          = "core.collection_swap"
	collectionTransferBuiltin      = "core.collection_transfer"
	collectionRelocateBuiltin      = "core.__collection_relocate_internal"
	collectionSlotLiveBuiltin      = "core.__collection_slot_live_internal"
	collectionDropPrefixBuiltin    = "core.__collection_drop_prefix_internal"
	collectionDropSpanBuiltin      = "core.__collection_drop_span_internal"
	CollectionCapacityLimitBuiltin = "core.collection_capacity_limit"
)

func packedSliceWidth(element string) uint32 {
	switch element {
	case "i32", "bool":
		return 4
	case "u8":
		return 1
	case "u16":
		return 2
	default:
		return 0
	}
}

// CollectionRecordWidth returns the size of one record, including its owner
// tokens. A plain scalar slice has no per-element release state.
func CollectionRecordWidth(name string, types map[string]*TypeInfo) (width uint32, managed bool) {
	elem, ok := sliceElemName(name)
	if !ok {
		return 0, false
	}
	if width := packedSliceWidth(elem); width != 0 {
		return width, false
	}
	info := types[name]
	if info == nil {
		return 0, false
	}
	layout := info.CollectionElement
	if layout == nil || len(layout.OwnedLeaves) == 0 || layout.NestedV7 != nil ||
		layout.OptionalV4 != nil || layout.EnumV7 != nil {
		return 0, false
	}
	for _, leaf := range layout.OwnedLeaves {
		if leaf.IslandV12 {
			return 0, false
		}
	}
	return layout.Stride, true
}

// CollectionCapacityLimit is the largest count in the signed byte-count ABI.
func CollectionCapacityLimit(name string, types map[string]*TypeInfo) (int32, bool) {
	width, _ := CollectionRecordWidth(name, types)
	if width == 0 || width > math.MaxInt32 {
		return 0, false
	}
	return math.MaxInt32 / int32(width), true
}

func checkCollectionCapacityLimit(
	call *frontend.CallExpr, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState,
) error {
	at := frontend.FormatPos(call.At)
	if len(call.TypeArgs) != 1 || len(call.Args) != 0 || len(call.ArgLabels) != 0 {
		return fmt.Errorf("%s: collection_capacity_limit expects only an element type", at)
	}
	elem, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil {
		return err
	}
	name := "[]" + elem
	if packedSliceWidth(elem) == 0 {
		if state == nil || !state.explicitMemoryRuntimeV2 {
			return fmt.Errorf("%s: slice element type '%s' is not supported", at, elem)
		}
		if types[name] == nil {
			if _, err := ensureCanonicalCollectionTypeInfoV1(name, types); err != nil {
				return err
			}
		}
	}
	if _, supported := CollectionCapacityLimit(name, types); !supported {
		return fmt.Errorf("%s: collection_capacity_limit has no flat backing for '%s'", at, elem)
	}
	call.TypeArgs[0].Name = elem
	call.ResolvedType = "i32"
	return nil
}

func collectionMoveSignature(
	call *frontend.CallExpr,
	builtin string,
	sig FuncSig,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) (FuncSig, error) {
	var empty FuncSig
	name, err := inferExprTypeForDecl(call.Args[0], locals, globals, funcs, types, module, imports)
	if err != nil {
		return empty, err
	}
	width, managed := CollectionRecordWidth(name, types)
	if width == 0 {
		return empty, fmt.Errorf(
			"%s: %s has no supported element layout for '%s'",
			frontend.FormatPos(call.At), builtin, name,
		)
	}
	if builtin == collectionTransferBuiltin && !managed {
		return empty, ownershipDiagnosticf(
			call.At, "collection_transfer requires heap-owned collection elements",
		)
	}
	sparse := builtin == collectionRelocateBuiltin || builtin == collectionSlotLiveBuiltin
	if sparse && (!managed || !stateCanonicalReleaseV1(state) || !state.explicitMemoryRuntimeV2 ||
		!OwnedSliceBranchArmArgsPlainV2(call)) {
		return empty, ownershipDiagnosticf(call.At,
			"%s requires a flat owned backing and plain operands under memory runtime v2", builtin)
	}
	if managed && !stateCanonicalReleaseV1(state) {
		return empty, ownershipDiagnosticf(
			call.At, "owned %s requires memory runtime v2", builtin,
		)
	}
	drop := builtin == collectionDropPrefixBuiltin || builtin == collectionDropSpanBuiltin
	if managed && drop {
		if !state.explicitMemoryRuntimeV2 || !OwnedSliceBranchArmArgsPlainV2(call) {
			part := "prefix"
			if builtin == collectionDropSpanBuiltin {
				part = "span"
			}
			return empty, ownershipDiagnosticf(
				call.At, "dropping a collection %s requires memory runtime v2 and plain operands", part,
			)
		}
	}
	if managed && (drop || builtin == collectionRelocateBuiltin) {
		arg := call.Args[0]
		root, owner, proved := managedBackingArgumentPath(
			arg, name, FieldInfo{}, false, locals, types, state,
		)
		if err := requireDisjointSliceOwnerV2(arg, root, owner, proved, true,
			locals, types, state); err != nil {
			return empty, err
		}
	}
	sig.ParamTypes = append([]string(nil), sig.ParamTypes...)
	sig.ParamTypes[0] = name
	if builtin == collectionTransferBuiltin {
		sig.ParamTypes[2] = name
	}
	return sig, nil
}

package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

const (
	collectionSwapBuiltin     = "core.collection_swap"
	collectionTransferBuiltin = "core.collection_transfer"
)

// CollectionRecordWidth returns the size of one record, including its owner
// tokens. A plain scalar slice has no per-element release state.
func CollectionRecordWidth(name string, types map[string]*TypeInfo) (width uint32, managed bool) {
	elem, ok := sliceElemName(name)
	if !ok {
		return 0, false
	}
	switch elem {
	case "i32", "bool":
		return 4, false
	case "u8":
		return 1, false
	case "u16":
		return 2, false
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
	name, err := inferExprTypeForDecl(call.Args[0], locals, globals, funcs, types, module, imports)
	if err != nil {
		return FuncSig{}, err
	}
	width, managed := CollectionRecordWidth(name, types)
	if width == 0 {
		return FuncSig{}, fmt.Errorf(
			"%s: %s has no supported element layout for '%s'",
			frontend.FormatPos(call.At), builtin, name,
		)
	}
	if builtin == collectionTransferBuiltin && !managed {
		return FuncSig{}, ownershipDiagnosticf(
			call.At, "collection_transfer requires heap-owned collection elements",
		)
	}
	if managed && !stateCanonicalReleaseV1(state) {
		return FuncSig{}, ownershipDiagnosticf(
			call.At, "owned %s requires memory runtime v2", builtin,
		)
	}
	sig.ParamTypes = append([]string(nil), sig.ParamTypes...)
	sig.ParamTypes[0] = name
	if builtin == collectionTransferBuiltin {
		sig.ParamTypes[2] = name
	}
	return sig, nil
}

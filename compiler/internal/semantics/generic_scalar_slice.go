package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

const managedSlicePrefixBuiltin = "core.slice_prefix"

// Rewrite operations for the four scalar types with native slice constructors.
// Ordinary constructor, view and cast rules still check the rewritten call.
func rewriteGenericScalarSlice(
	call *frontend.CallExpr, module string, imports map[string]string,
) error {
	collection := collectionNewBuiltinV1(call.Name)
	switch call.Name {
	case "core.slice_new", managedSlicePrefixBuiltin, "core.slice_pack", "core.slice_unpack":
	default:
		if !collection || len(call.TypeArgs) != 1 {
			return nil
		}
	}
	if len(call.TypeArgs) != 1 {
		return fmt.Errorf("%s: %s expects one explicit element type",
			frontend.FormatPos(call.At), call.Name)
	}
	elem, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil {
		return err
	}
	switch elem {
	case "i32", "u8", "u16", "bool":
	default:
		if collection || call.Name == managedSlicePrefixBuiltin {
			return nil // The managed collection checker handles other layouts.
		}
		return fmt.Errorf("%s: %s supports only i32, u8, u16, and bool elements, got %s",
			frontend.FormatPos(call.At), call.Name, elem)
	}
	if collection {
		if len(call.Args) != 1 || len(call.ArgLabels) != 0 {
			return fmt.Errorf("%s: collection_new expects one unlabeled length argument",
				frontend.FormatPos(call.At))
		}
		// Packed collections use the same ABI as scalar slices in every mode.
		call.Name = "core.make_" + elem
		call.TypeArgs = nil
		return nil
	}
	switch call.Name {
	case "core.slice_new":
		call.Name = "core.make_" + elem
	case managedSlicePrefixBuiltin:
		call.Name = "core.slice_prefix_" + elem
	case "core.slice_pack", "core.slice_unpack":
		if len(call.Args) != 1 || len(call.ArgLabels) != 0 {
			return fmt.Errorf("%s: %s expects one unlabeled argument",
				frontend.FormatPos(call.At), call.Name)
		}
		pack := call.Name == "core.slice_pack"
		if elem == "bool" {
			call.Name = "core.i32_to_bool"
			if pack {
				call.Name = "core.bool_to_i32"
			}
		} else {
			if pack {
				elem = "i32"
			}
			call.Name = frontend.CastCall
			call.TypeArgs[0] = frontend.TypeRef{At: call.At, Kind: frontend.TypeRefNamed, Name: elem}
			return nil
		}
	}
	call.TypeArgs = nil
	return nil
}

func managedSlicePrefixType(
	call *frontend.CallExpr, module string, imports map[string]string,
) (string, error) {
	if len(call.TypeArgs) != 1 || len(call.Args) != 2 || len(call.ArgLabels) != 0 {
		return "", fmt.Errorf("%s: slice_prefix expects an element type, a slice and a count",
			frontend.FormatPos(call.At))
	}
	elem, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil {
		return "", err
	}
	call.TypeArgs[0].Name = elem
	return "[]" + elem, nil
}

func managedSlicePrefixSignature(
	call *frontend.CallExpr, sig FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState,
) (FuncSig, error) {
	name, err := managedSlicePrefixType(call, module, imports)
	if err != nil {
		return FuncSig{}, err
	}
	_, managed := CollectionRecordWidth(name, types)
	if !managed || state == nil || !state.explicitMemoryRuntimeV2 {
		return FuncSig{}, ownershipDiagnosticf(call.At,
			"slice_prefix requires a flat managed collection under the explicit memory runtime v2")
	}
	sig.ParamTypes = []string{name, "i32"}
	sig.ReturnType = name
	sig.ReturnOwnership = "borrow"
	call.ResolvedType = name
	return sig, nil
}

// A field read can have no direct region entry. A prefix still borrows from
// the field's parameter or from the local that owns its backing.
func managedPrefixFieldRegion(source frontend.Expr, state *regionState) int {
	path, named := resourcePathForExpr(source)
	if !named {
		return regionNone
	}
	if region, borrowed := state.borrowedParamRegionForPath(path); borrowed {
		return region
	}
	if state.aggregateCollectionBirthPathsV1[path] {
		return state.bindExplicitBorrow(path)
	}
	return regionNone
}

package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

const collectionDispatchBuiltin = "core.collection_dispatch"

// Select a local generic helper before checking its storage-specific body.
// The remaining arguments go through the ordinary generic call checks.
func rewriteCollectionDispatch(
	call *frontend.CallExpr, env map[string]string, module string,
	imports map[string]string, generics map[string]genericDef,
) error {
	if call.Name != collectionDispatchBuiltin {
		return nil
	}
	at := frontend.FormatPos(call.At)
	if len(call.TypeArgs) != 1 || len(call.Args) < 2 || len(call.ArgLabels) != 0 {
		return fmt.Errorf(
			"%s: collection_dispatch expects one element type and two local generic helpers", at,
		)
	}
	elem, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil {
		return err
	}
	var names [2]string
	for i := range names {
		helper, direct := call.Args[i].(*frontend.IdentExpr)
		if !direct || env[helper.Name] != "" {
			return fmt.Errorf("%s: collection_dispatch helper must name a local function", at)
		}
		names[i] = qualifyName(module, helper.Name)
		target, found := generics[names[i]]
		if !found || len(target.decl.TypeParams) != 1 ||
			len(target.decl.Params) != len(call.Args)-2 {
			return fmt.Errorf(
				"%s: collection_dispatch helper '%s' must accept the element type and arguments",
				at, helper.Name,
			)
		}
	}
	index := 1
	if packedSliceWidth(elem) != 0 {
		index = 0
	}
	call.Name = names[index]
	call.Args = call.Args[2:]
	return nil
}

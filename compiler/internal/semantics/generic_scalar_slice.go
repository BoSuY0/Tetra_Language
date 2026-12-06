package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

// Rewrite operations for the four scalar types with native slice constructors.
// Ordinary constructor, view and cast rules still check the rewritten call.
func rewriteGenericScalarSlice(
	call *frontend.CallExpr, module string, imports map[string]string,
) error {
	switch call.Name {
	case "core.slice_new", "core.slice_prefix", "core.slice_pack", "core.slice_unpack":
	default:
		return nil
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
		return fmt.Errorf("%s: %s supports only i32, u8, u16, and bool elements, got %s",
			frontend.FormatPos(call.At), call.Name, elem)
	}
	switch call.Name {
	case "core.slice_new":
		call.Name = "core.make_" + elem
	case "core.slice_prefix":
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

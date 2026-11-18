package semantics

import "tetra_language/compiler/internal/frontend"

// The private roots are disjoint by construction. A borrowed source parameter
// or local pointer needs a separate proof before a replacement can retire the
// storage it may still reference. Retain that refusal in the checker.
func checkGlobalWritebackAliasesV10(fn *frontend.FuncDecl, sig FuncSig,
	locals map[string]LocalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) error {
	frame := state.globalOwnedFrameV10
	if !state.explicitMemoryRuntimeV2 || frame == nil {
		return nil
	}
	active := false
	for index := range frame.writebacks {
		active = active || globalOwnedRootWrittenV12(fn.Body, fn.Params[index].Name,
			sig.ParamTypes[index], types) ||
			InoutOwnedReleaseWritebackV1(sig, index)
	}
	if fn.Name == "main" {
		_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			if assign, ok := node.(*frontend.AssignStmt); ok {
				name := exprNameForInoutV2(assign.Target)
				active = active || frame.roots[name] && locals[name].TypeName == "str" &&
					globalFreshProducerV10(assign.Value, "str", funcs, types, module, imports, false)
			}
			return node, nil
		})
		if err != nil {
			return err
		}
	}
	if !active {
		return nil
	}
	for name, info := range locals {
		if frame.roots[name] {
			continue
		}
		if info.TypeName == "str" || typeMayContainRegion(info.TypeName, types) ||
			typeMayContainPtr(info.TypeName, types) || globalTypeNeedsReleaseV7(info.TypeName, types) {
			return globalRootErrorV7(fn.Pos,
				"replacement frame has no disjoint-owner proof for local or parameter '%s'", name)
		}
	}
	return nil
}

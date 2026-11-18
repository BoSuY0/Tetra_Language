package semantics

import "tetra_language/compiler/internal/frontend"

// Admit a straight-line bare-slice replacement only when every RHS is a
// checked fresh non-throwing producer. Throwing writeback needs a transaction.
func checkInoutOwnedSliceReassignV2(fn *frontend.FuncDecl, sig FuncSig,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, explicit bool,
) (map[int]bool, error) {
	if !explicit {
		return nil, nil
	}
	var facts map[int]bool
	for index, param := range fn.Params {
		if param.Ownership != "inout" || index >= len(sig.ParamTypes) ||
			!ownedAllocationSliceType(sig.ParamTypes[index]) ||
			!inoutSliceWrittenV2(fn.Body, param.Name) {
			continue
		}
		refuse := func(reason string) (map[int]bool, error) {
			return nil, ownershipDiagnosticf(param.At,
				"owned slice inout reassignment to '%s' %s", param.Name, reason)
		}
		if sig.ThrowsType != "" {
			return refuse("requires success-only value/token writeback; " +
				"throwing transaction proof is unavailable")
		}
		if sig.ParamTypes[index] != "[]u8" || sig.Async || sig.Generic ||
			!sig.ReleaseContractLocal || sig.ReturnOwnership == "borrow" ||
			semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) ||
			typeMayContainRegion(sig.ReturnType, types) || typeMayContainPtr(sig.ReturnType, types) {
			return refuse("requires a synchronous local []u8 scalar-result frame")
		}
		for other, ownership := range sig.ParamOwnership {
			if ownership == "consume" || other != index && ownership == "inout" {
				return refuse("requires one inout owner and no consumed parameters")
			}
			if other != index && (typeMayContainRegion(sig.ParamTypes[other], types) ||
				typeMayContainPtr(sig.ParamTypes[other], types) ||
				semanticTypeNeedsReleaseLifecycleV1(sig.ParamTypes[other], types)) {
				return refuse("requires scalar sibling parameters without borrowed owner aliases")
			}
		}
		if len(fn.Body) < 2 {
			return refuse("requires a straight-line fresh replacement followed by return")
		}
		for position, stmt := range fn.Body {
			if position == len(fn.Body)-1 {
				ret, terminal := stmt.(*frontend.ReturnStmt)
				if !terminal || !OwnedSliceBranchPlainReadV2(ret.Value) {
					return refuse("requires a read-only scalar return after replacement")
				}
				continue
			}
			assign, assignment := stmt.(*frontend.AssignStmt)
			if !assignment {
				return refuse("requires a straight-line fresh replacement followed by return")
			}
			target, direct := assign.Target.(*frontend.IdentExpr)
			if !direct || target.Name != param.Name || assign.CompoundValue != nil ||
				!borrowArgProducerV2(assign.Value, "[]u8", funcs, types, module, imports) {
				return refuse("requires a checked direct fresh slice producer for every replacement")
			}
		}
		if facts == nil {
			facts = map[int]bool{}
		}
		facts[index] = true
	}
	return facts, nil
}

func inoutSliceWrittenV2(body []frontend.Stmt, name string) bool {
	for _, stmt := range body {
		switch value := stmt.(type) {
		case *frontend.AssignStmt:
			if target, direct := value.Target.(*frontend.IdentExpr); direct && target.Name == name {
				return true
			}
		case *frontend.IfStmt:
			if inoutSliceWrittenV2(value.Then, name) || inoutSliceWrittenV2(value.Else, name) {
				return true
			}
		case *frontend.IfLetStmt:
			if inoutSliceWrittenV2(value.Then, name) || inoutSliceWrittenV2(value.Else, name) {
				return true
			}
		case *frontend.WhileStmt:
			if inoutSliceWrittenV2(value.Body, name) {
				return true
			}
		case *frontend.ForRangeStmt:
			if inoutSliceWrittenV2(value.Body, name) {
				return true
			}
		case *frontend.MatchStmt:
			for _, arm := range value.Cases {
				if inoutSliceWrittenV2(arm.Body, name) {
					return true
				}
			}
		case *frontend.UnsafeStmt:
			if inoutSliceWrittenV2(value.Body, name) {
				return true
			}
		}
	}
	return false
}

func InoutBareOwnedSliceReleaseV2(program *CheckedProgram, name string, index int) bool {
	for i := range program.Funcs {
		fn := &program.Funcs[i]
		if fn.Name == name {
			return fn.ExplicitMemoryRuntimeV2 && fn.InoutOwnedSlicesV2[index] &&
				InoutOwnedReleaseWritebackV1(program.FuncSigs[name], index)
		}
	}
	return false
}

func rejectBareOwnedSliceInoutArgumentV2(arg frontend.Expr, index int, sig FuncSig,
	locals map[string]LocalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 ||
		semanticStringAt(sig.ParamTypes, index) != "[]u8" ||
		!InoutOwnedReleaseWritebackV1(sig, index) {
		return nil
	}
	ident, direct := arg.(*frontend.IdentExpr)
	local, found := locals[exprNameForInoutV2(arg)]
	if !direct || !found || local.ActorField ||
		!ownedAllocationSliceExprHasAuthority(ident, funcs, module, imports, state) {
		return ownershipDiagnosticf(arg.Pos(),
			"owned slice inout writeback requires a named local owner; "+
				"borrowed and global storage remain unsupported")
	}
	for name, info := range locals {
		if name == ident.Name {
			continue
		}
		if ownedAllocationSliceType(info.TypeName) && state.ownedAllocationSlices[name] {
			continue
		}
		if typeMayContainRegion(info.TypeName, types) || typeMayContainPtr(info.TypeName, types) ||
			typeContainsOwnedAllocationSlice(info.TypeName, types, nil) {
			return ownershipDiagnosticf(arg.Pos(),
				("owned slice inout writeback requires a caller frame without borrowed or " +
					"unproven memory aliases; local '%s' has no disjoint-owner proof"), name)
		}
	}
	return nil
}

func exprNameForInoutV2(expr frontend.Expr) string {
	if ident, direct := expr.(*frontend.IdentExpr); direct {
		return ident.Name
	}
	return ""
}

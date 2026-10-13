package semantics

import "tetra_language/compiler/internal/frontend"

// A pure packer can return a header that borrows a caller's slice. An optional
// over that header is a carrier, not the allocation's owner. Reinjecting its
// freshly bound header changes neither the allocation nor its lifetime.
// Prove a closed source sequence followed by a read-only integer return. This
// keeps the outer owner live through the view's last read. Unknown calls,
// writes, and control flow discard the proof. Owned constructors and consume
// packers never qualify.
func borrowedCarrierReinjectionsV5(
	stmts []frontend.Stmt, locals map[string]LocalInfo, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) map[*frontend.AssignStmt]bool {
	out := map[*frontend.AssignStmt]bool{}
	owners, headers, carriers := map[string]bool{}, map[string]string{}, map[string]string{}
	reset := func() {
		owners, headers, carriers = map[string]bool{}, map[string]string{}, map[string]string{}
	}
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			local := locals[s.Name]
			call, called := s.Value.(*frontend.CallExpr)
			if called && len(call.Args) == 1 {
				result, builtin := canonicalOwnedAllocationSliceBuiltinReturnType(call.Name)
				if _, constant := constI32(call.Args[0]); constant && builtin &&
					result == local.TypeName {
					owners[s.Name] = true
					continue
				}
			}
			if called {
				name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
				sig, found := funcs[name]
				info := types[local.TypeName]
				leaves, supported := OwnedAllocationLeavesV1(local.TypeName, types)
				if err == nil && found && sig.ReleaseContractLocal && !sig.Generic && !sig.Async &&
					sig.ThrowsType == "" && len(sig.Effects) == 0 && !sig.TouchesMutableGlobals &&
					info != nil && info.Kind == TypeStruct && supported && len(leaves) == 1 &&
					ownedAllocationSliceType(leaves[0].TypeName) && len(call.Args) == 1 &&
					len(sig.ParamTypes) == 1 && sig.ReturnType == local.TypeName {
					source, exact := OwnedAllocationReturnSourceV1(sig, leaves[0], types)
					arg, named := call.Args[0].(*frontend.IdentExpr)
					ownership := semanticStringAt(sig.ParamOwnership, 0)
					if exact && source.ParamIndex == 0 && source.ParamPath == "" && named &&
						owners[arg.Name] && sig.ParamTypes[0] == leaves[0].TypeName &&
						ownership != "consume" && ownership != "inout" {
						headers[s.Name] = arg.Name
						continue
					}
				}
			}
			id, named := s.Value.(*frontend.IdentExpr)
			info := types[local.TypeName]
			if named && info != nil && info.Kind == TypeOptional &&
				info.ElemType == locals[id.Name].TypeName && headers[id.Name] != "" {
				carriers[s.Name] = headers[id.Name]
				continue
			}
			reset()
		case *frontend.AssignStmt:
			index, element := s.Target.(*frontend.IndexExpr)
			if element {
				base, direct := index.Base.(*frontend.IdentExpr)
				_, literal := constI32(s.Value)
				_, offset := constI32(index.Index)
				if direct && owners[base.Name] && literal && offset && s.CompoundValue == nil {
					continue // An element write changes no allocation authority.
				}
			}
			reset()
		case *frontend.IfLetStmt:
			root, named := s.Value.(*frontend.IdentExpr)
			if named && s.Pattern == nil && carriers[root.Name] != "" &&
				owners[carriers[root.Name]] && len(s.Then) == 2 {
				write, assigned := s.Then[0].(*frontend.AssignStmt)
				exit, returns := s.Then[1].(*frontend.ReturnStmt)
				if assigned && write.CompoundValue == nil && returns &&
					borrowedCarrierReadOnlyExprV5(exit.Value) {
					target, direct := write.Target.(*frontend.IdentExpr)
					value, binder := write.Value.(*frontend.IdentExpr)
					result, err := inferExprTypeForDecl(exit.Value,
						locals, nil, funcs, types, module, imports)
					if direct && binder && target.Name == root.Name && value.Name == s.Name &&
						locals[s.Name].TypeName == types[locals[root.Name].TypeName].ElemType &&
						err == nil && result == "i32" {
						out[write] = true
					}
				}
			}
			reset()
		default:
			reset()
		}
	}
	return out
}

func borrowedCarrierReadOnlyExprV5(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.IdentExpr:
		return true
	case *frontend.FieldAccessExpr:
		return borrowedCarrierReadOnlyExprV5(e.Base)
	case *frontend.IndexExpr:
		return borrowedCarrierReadOnlyExprV5(e.Base) && borrowedCarrierReadOnlyExprV5(e.Index)
	case *frontend.UnaryExpr:
		return borrowedCarrierReadOnlyExprV5(e.X)
	case *frontend.BinaryExpr:
		return borrowedCarrierReadOnlyExprV5(e.Left) && borrowedCarrierReadOnlyExprV5(e.Right)
	}
	return false
}

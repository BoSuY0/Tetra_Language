package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// This successor admits local construction and whole-value put. Observations
// and takes stay refused until their sum claims have a source transport proof.
func validateCollectionEnumSourcesV7(f *collectionOwnershipFlowV1, fn *frontend.FuncDecl) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	roots := map[string]bool{}
	for name, local := range f.locals {
		info := f.types[local.TypeName]
		if info != nil && info.CollectionElement != nil && info.CollectionElement.EnumV7 != nil {
			roots[name] = true
		}
	}
	if len(roots) == 0 {
		return nil
	}
	sources := map[string]frontend.Expr{}
	consumed := map[string]bool{}
	var expr func(frontend.Expr, bool) error
	expr = func(raw frontend.Expr, length bool) error {
		if raw == nil {
			return nil
		}
		switch e := raw.(type) {
		case *frontend.IdentExpr:
			if consumed[e.Name] {
				return ownershipDiagnosticf(e.At, "enum collection source '%s' is used after consume", e.Name)
			}
			if roots[e.Name] && !length {
				return ownershipDiagnosticf(e.At, "enum collection owner supports only local put and len")
			}
		case *frontend.FieldAccessExpr:
			return expr(e.Base, e.Field == "len")
		case *frontend.IndexExpr:
			if base, direct := e.Base.(*frontend.IdentExpr); direct && roots[base.Name] {
				return ownershipDiagnosticf(e.At,
					"enum collection read or take requires a guarded source claim")
			}
			if err := expr(e.Base, false); err != nil {
				return err
			}
			return expr(e.Index, false)
		case *frontend.CallExpr:
			for _, arg := range e.Args {
				if err := expr(arg, false); err != nil {
					return err
				}
			}
		case *frontend.BinaryExpr:
			if err := expr(e.Left, false); err != nil {
				return err
			}
			return expr(e.Right, false)
		case *frontend.UnaryExpr:
			return expr(e.X, false)
		case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.NoneLitExpr:
		default:
			return ownershipDiagnosticf(raw.Pos(),
				"enum collection release is not proved in this expression position")
		}
		return nil
	}
	var walk func([]frontend.Stmt) error
	walk = func(body []frontend.Stmt) error {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				call, direct := stmt.Value.(*frontend.CallExpr)
				if roots[stmt.Name] && (!direct || !collectionNewBuiltinV1(call.Name)) {
					return ownershipDiagnosticf(stmt.At,
						"enum collection owner requires a local collection_new birth")
				}
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
				if info := f.types[f.locals[stmt.Name].TypeName]; info != nil &&
					info.CollectionValue != nil && info.CollectionValue.EnumV7 != nil {
					if !collectionEnumConstructorV7(stmt.Value, info) {
						return ownershipDiagnosticf(stmt.At,
							"enum collection put source requires a direct case birth")
					}
					if err := f.collectionEnumPayloadBirthV7(stmt.Value); err != nil {
						return err
					}
					sources[stmt.Name] = stmt.Value
				}
				delete(consumed, stmt.Name)
			case *frontend.AssignStmt:
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				if indexed {
					base, local := index.Base.(*frontend.IdentExpr)
					if local && roots[base.Name] {
						source, named := stmt.Value.(*frontend.IdentExpr)
						if !named || sources[source.Name] == nil {
							return ownershipDiagnosticf(stmt.At, "enum collection put requires a named case local")
						}
						if _, stable := f.collectionSlotKeyV1(base.Name, index.Index); !stable {
							return ownershipDiagnosticf(stmt.At, "enum collection put requires a stable local index")
						}
						if err := expr(stmt.Value, false); err != nil {
							return err
						}
						if err := expr(index.Index, false); err != nil {
							return err
						}
						consumed[source.Name] = true
						continue
					}
				}
				if err := expr(stmt.Target, false); err != nil {
					return err
				}
				if target, local := stmt.Target.(*frontend.IdentExpr); local && sources[target.Name] != nil {
					return ownershipDiagnosticf(stmt.At,
						"enum collection put source replacement requires a generation proof")
				}
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
			case *frontend.ReturnStmt:
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
			case *frontend.ThrowStmt:
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
			case *frontend.WhileStmt:
				return ownershipDiagnosticf(stmt.At,
					"enum collection loop requires a proved guarded claim lifetime join")
			case *frontend.IfStmt:
				return ownershipDiagnosticf(stmt.At,
					"enum collection branch requires a proved guarded claim lifetime join")
			default:
				return ownershipDiagnosticf(raw.Pos(),
					"enum collection release is not proved in this statement position")
			}
		}
		return nil
	}
	return walk(fn.Body)
}

func (f *collectionOwnershipFlowV1) collectionEnumPayloadBirthV7(expr frontend.Expr) error {
	constructor, filled := expr.(*frontend.CallExpr)
	if !filled {
		return nil
	}
	for _, arg := range constructor.Args {
		name, _ := inferExprTypeForDecl(arg, f.locals, f.globals,
			f.funcs, f.types, f.module, f.imports)
		if !typeContainsOwnedAllocationSlice(name, f.types, nil) {
			continue
		}
		call, direct := arg.(*frontend.CallExpr)
		if direct {
			sig := f.funcs[call.Name]
			if sig.ReleaseContractLocal && !sig.Async && sig.ThrowsType == "" &&
				sig.ReturnOwnership != "borrow" && len(sig.ParamTypes) == 0 && len(call.Args) == 0 &&
				ownedAllocationSliceType(sig.ReturnType) {
				continue
			}
		}
		return ownershipDiagnosticf(arg.Pos(), "enum collection payload birth requires a checked "+
			"zero-parameter owned producer; direct owner moves need a guarded allocation lifetime rebind")
	}
	return nil
}

func collectionEnumConstructorV7(expr frontend.Expr, info *TypeInfo) bool {
	switch value := expr.(type) {
	case *frontend.CallExpr:
		at := strings.LastIndex(value.Name, ".")
		if at < 0 || value.Name[:at] != info.Name {
			return false
		}
		variant, found := info.CaseMap[value.Name[at+1:]]
		return found && len(value.Args) == len(variant.PayloadTypes)
	case *frontend.FieldAccessExpr:
		base, direct := value.Base.(*frontend.IdentExpr)
		variant, found := info.CaseMap[value.Field]
		return direct && base.Name == info.Name && found && len(variant.PayloadTypes) == 0
	}
	return false
}

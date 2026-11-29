package semantics

import "tetra_language/compiler/internal/frontend"

// A catch arm has the throwing call's result type as its expected type. This
// supplies the missing optional type for `none` before hidden locals are laid
// out. Other arm expressions keep the ordinary declaration inference rules.
func inferCatchArmTypeV12(
	expr frontend.Expr,
	expected string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, error) {
	if _, none := expr.(*frontend.NoneLitExpr); none {
		if info := types[expected]; info != nil && info.Kind == TypeOptional {
			return expected, nil
		}
	}
	return inferExprTypeForDecl(
		expr, locals, globals, funcs, types, module, imports,
	)
}

// A legacy fallback cannot own the conditional heap result that a caught call
// returns. Keep the newly inferred source refused unless selected V2 reaches a
// branch-transport proof. This prevents type inference from creating a leaking
// previous-default admission.
func unprovedLegacyOptionalOwnerCatchV12(
	expr *frontend.CatchExpr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if expr == nil || len(expr.Cases) == 0 ||
		!CatchExpressionIsClosedV1(expr, types, module, imports) {
		return false
	}
	result := types[expr.ResultType]
	if result == nil || result.Kind != TypeOptional || result.SlotCount != 3 ||
		!throwingHeapSumLeafV12(result.ElemType, types) {
		return false
	}
	call, direct := expr.Call.(*frontend.CallExpr)
	if !direct || call == nil || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || sig.Async || sig.Generic || sig.ThrowsType == "" ||
		sig.ReturnType != expr.ResultType ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
		return false
	}
	errorType := types[sig.ThrowsType]
	if errorType == nil || errorType.Kind != TypeEnum || errorType.RuntimeOwned ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, types) {
		return false
	}
	for _, variant := range errorType.EnumCases {
		if len(variant.PayloadTypes) != 0 {
			return false
		}
	}
	for index, typeName := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if semanticTypeNeedsReleaseLifecycleV1(typeName, types) ||
			ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	for _, arm := range expr.Cases {
		if arm.Guard != nil {
			return false
		}
		if _, none := arm.Value.(*frontend.NoneLitExpr); !none {
			return false
		}
	}
	return true
}

func rejectUnprovedLegacyOptionalOwnerCatchesV12(
	program *CheckedProgram,
) error {
	if program == nil {
		return nil
	}
	refusal := func(fn CheckedFunc, expr *frontend.CatchExpr) error {
		if !unprovedLegacyOptionalOwnerCatchV12(
			expr, program.FuncSigs, program.Types, fn.Module, fn.Imports,
		) {
			return nil
		}
		return ownershipDiagnosticf(expr.At,
			"throwing optional catch V12: owner transport requires selected V2 proof")
	}
	var scanExpr func(CheckedFunc, frontend.Expr) error
	var scan func(CheckedFunc, []frontend.Stmt) error
	scanExpr = func(fn CheckedFunc, expr frontend.Expr) error {
		if expr == nil {
			return nil
		}
		scanMany := func(values ...frontend.Expr) error {
			for _, value := range values {
				if err := scanExpr(fn, value); err != nil {
					return err
				}
			}
			return nil
		}
		switch value := expr.(type) {
		case *frontend.BinaryExpr:
			return scanMany(value.Left, value.Right)
		case *frontend.UnaryExpr:
			return scanExpr(fn, value.X)
		case *frontend.TryExpr:
			return scanExpr(fn, value.X)
		case *frontend.AwaitExpr:
			return scanExpr(fn, value.X)
		case *frontend.CallExpr:
			return scanMany(value.Args...)
		case *frontend.ClosureExpr:
			if value.Decl != nil {
				return scan(fn, value.Decl.Body)
			}
		case *frontend.StructLitExpr:
			for _, field := range value.Fields {
				if err := scanExpr(fn, field.Value); err != nil {
					return err
				}
			}
		case *frontend.FieldAccessExpr:
			return scanExpr(fn, value.Base)
		case *frontend.IndexExpr:
			return scanMany(value.Base, value.Index)
		case *frontend.MatchExpr:
			if err := scanExpr(fn, value.Value); err != nil {
				return err
			}
			for _, arm := range value.Cases {
				if err := scanMany(arm.Pattern, arm.Guard, arm.Value); err != nil {
					return err
				}
			}
		case *frontend.CatchExpr:
			if err := refusal(fn, value); err != nil {
				return err
			}
			if err := scanExpr(fn, value.Call); err != nil {
				return err
			}
			for _, arm := range value.Cases {
				if err := scanMany(arm.Pattern, arm.Guard, arm.Value); err != nil {
					return err
				}
			}
		}
		return nil
	}
	scan = func(fn CheckedFunc, body []frontend.Stmt) error {
		for _, stmt := range body {
			switch value := stmt.(type) {
			case *frontend.PrintStmt:
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
			case *frontend.ReturnStmt:
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
			case *frontend.ThrowStmt:
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
			case *frontend.DeferStmt:
				if err := scan(fn, value.Body); err != nil {
					return err
				}
			case *frontend.LetStmt:
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
			case *frontend.AssignStmt:
				for _, expr := range []frontend.Expr{
					value.Target, value.Value, value.CompoundValue,
				} {
					if err := scanExpr(fn, expr); err != nil {
						return err
					}
				}
			case *frontend.IfStmt:
				if err := scanExpr(fn, value.Cond); err != nil {
					return err
				}
				if err := scan(fn, value.Then); err != nil {
					return err
				}
				if err := scan(fn, value.Else); err != nil {
					return err
				}
			case *frontend.IfLetStmt:
				if err := scanExpr(fn, value.Pattern); err != nil {
					return err
				}
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
				if err := scan(fn, value.Then); err != nil {
					return err
				}
				if err := scan(fn, value.Else); err != nil {
					return err
				}
			case *frontend.MatchStmt:
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
				for _, arm := range value.Cases {
					if err := scanExpr(fn, arm.Pattern); err != nil {
						return err
					}
					if err := scanExpr(fn, arm.Guard); err != nil {
						return err
					}
					if err := scan(fn, arm.Body); err != nil {
						return err
					}
				}
			case *frontend.WhileStmt:
				if err := scanExpr(fn, value.Cond); err != nil {
					return err
				}
				if err := scan(fn, value.Body); err != nil {
					return err
				}
			case *frontend.ForRangeStmt:
				for _, expr := range []frontend.Expr{
					value.Start, value.End, value.Iterable,
				} {
					if err := scanExpr(fn, expr); err != nil {
						return err
					}
				}
				if err := scan(fn, value.Body); err != nil {
					return err
				}
			case *frontend.UnsafeStmt:
				if err := scan(fn, value.Body); err != nil {
					return err
				}
			case *frontend.IslandStmt:
				if err := scanExpr(fn, value.Size); err != nil {
					return err
				}
				if err := scan(fn, value.Body); err != nil {
					return err
				}
			case *frontend.FreeStmt:
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
			case *frontend.DropStmt:
				if err := scanExpr(fn, value.Value); err != nil {
					return err
				}
			case *frontend.ExprStmt:
				if err := scanExpr(fn, value.Expr); err != nil {
					return err
				}
			case *frontend.ExpectStmt:
				if err := scanExpr(fn, value.Cond); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, fn := range program.Funcs {
		if fn.ExplicitMemoryRuntimeV2 || fn.Decl == nil {
			continue
		}
		if err := scan(fn, fn.Decl.Body); err != nil {
			return err
		}
	}
	return nil
}

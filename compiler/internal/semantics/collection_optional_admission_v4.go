package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// Local collection types are resolved before expression checking. Seed only
// the explicit V2 successor, so legacy optional-slice names stay unchanged.
func prepareCollectionOptionalLocalTypesV4(
	fn *frontend.FuncDecl, types map[string]*TypeInfo,
	module string, imports map[string]string, opt CheckOptions, scopes *scopeInfo,
) error {
	if fn == nil || !opt.CanonicalAggregateReleaseV1 || !opt.ExplicitMemoryRuntimeV2 {
		return nil
	}
	if shape, nominal := NominalOptionalCollectionSourceV4(fn, types, module, imports); nominal {
		if err := seedNominalOptionalCollectionV4(shape, types); err != nil {
			return err
		}
		scopes.nominalOptionalRootV4 = shape.Root
	}
	if err := seedOptionalFieldCollectionsFromBodyV20(fn, types, module, imports); err != nil {
		return err
	}
	seed := func(ref frontend.TypeRef, collection bool) error {
		name, err := resolveTypeName(&ref, module, imports)
		if err != nil {
			return err
		}
		if collection {
			var slice bool
			name, slice = sliceElemName(name)
			if !slice {
				return nil
			}
		}
		if _, optional := optionalElemName(name); !optional {
			return nil
		}
		info, err := ensureTypeInfo(name, types)
		if err != nil {
			return err
		}
		if !admitCollectionOptionalElementV4(info, types, true) {
			return nil
		}
		_, err = ensureCanonicalCollectionTypeInfoV1(groupedCollectionTypeNameV4("[]", name), types)
		return err
	}
	var expr func(frontend.Expr) error
	expr = func(raw frontend.Expr) error {
		switch e := raw.(type) {
		case *frontend.CallExpr:
			if collectionNewBuiltinV1(e.Name) && len(e.TypeArgs) == 1 {
				if err := seed(e.TypeArgs[0], false); err != nil {
					return err
				}
			}
			for _, arg := range e.Args {
				if err := expr(arg); err != nil {
					return err
				}
			}
		case *frontend.StructLitExpr:
			for _, field := range e.Fields {
				if err := expr(field.Value); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var walk func([]frontend.Stmt) error
	walk = func(body []frontend.Stmt) error {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				if frontend.HasGroupedCollectionElementV4(stmt.Type) {
					if err := seed(stmt.Type, true); err != nil {
						return err
					}
				}
				if err := expr(stmt.Value); err != nil {
					return err
				}
			case *frontend.AssignStmt:
				if err := expr(stmt.Value); err != nil {
					return err
				}
			case *frontend.WhileStmt:
				if err := walk(stmt.Body); err != nil {
					return err
				}
			case *frontend.IfStmt:
				if err := walk(stmt.Then); err != nil {
					return err
				}
				if err := walk(stmt.Else); err != nil {
					return err
				}
			case *frontend.IfLetStmt:
				if err := walk(stmt.Then); err != nil {
					return err
				}
				if err := walk(stmt.Else); err != nil {
					return err
				}
			case *frontend.MatchStmt:
				for _, arm := range stmt.Cases {
					if err := walk(arm.Body); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := walk(fn.Body); err != nil {
		return err
	}
	if err := prepareCollectionNestedLocalTypesV7(fn, types, module, imports, opt); err != nil {
		return err
	}
	if err := prepareHeapEnumFrameLayoutsV10c(fn, types, module, imports); err != nil {
		return err
	}
	prepareInlineEnumElementPutsV10(fn, types, module, imports)
	prepareInlineCollectionCallPutsV15(fn, types, module, imports)
	return prepareCollectionEnumViewNamesV8(fn, types, module, imports)
}

const collectionOptionalPutSourceDiagnosticV4 = "optional collection put requires " +
	"a guarded optional local born from none, a direct heap slice call or a collection take"

func validateCollectionOptionalPutBirthsV4(
	f *collectionOwnershipFlowV1, fn *frontend.FuncDecl,
	nominal NominalOptionalCollectionV4,
) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	declarations := map[string]*frontend.LetStmt{}
	guardedIndex := func(index *frontend.IndexExpr) bool {
		if index == nil {
			return false
		}
		name, err := inferExprTypeForDecl(index.Base,
			f.locals, f.globals, f.funcs, f.types, f.module, f.imports)
		info := f.types[name]
		return err == nil && info != nil && info.CollectionElement != nil &&
			info.CollectionElement.OptionalV4 != nil
	}
	var walk func([]frontend.Stmt) error
	walk = func(body []frontend.Stmt) error {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				declarations[stmt.Name] = stmt
				info := f.types[f.locals[stmt.Name].TypeName]
				if info != nil && info.CollectionElement != nil &&
					info.CollectionElement.OptionalV4 != nil {
					call, direct := stmt.Value.(*frontend.CallExpr)
					if !direct || !collectionNewBuiltinV1(call.Name) {
						return ownershipDiagnosticf(
							stmt.At, "optional collection owner requires a direct local collection_new birth",
						)
					}
				}
			case *frontend.AssignStmt:
				if index, taken := stmt.Value.(*frontend.IndexExpr); taken && guardedIndex(index) {
					return ownershipDiagnosticf(
						stmt.At, "optional collection take requires a new local",
					)
				}
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				if !indexed || !guardedIndex(index) {
					continue
				}
				source, named := stmt.Value.(*frontend.IdentExpr)
				if !named || declarations[source.Name] == nil {
					return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
				}
				birth := declarations[source.Name].Value
				switch value := birth.(type) {
				case *frontend.NoneLitExpr:
				case *frontend.StructLitExpr:
					if !nominal.IsPresentBirth(declarations[source.Name]) {
						return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
					}
				case *frontend.IndexExpr:
					if !guardedIndex(value) {
						return ownershipDiagnosticf(
							stmt.At, collectionOptionalPutSourceDiagnosticV4,
						)
					}
				case *frontend.CallExpr:
					sig, resolved := f.funcs[value.Name]
					optional := f.types[f.locals[source.Name].TypeName]
					if optional != nil && collectionOptionalStringCopyBirthV4(value, optional.ElemType) {
						continue
					}
					if !resolved || optional == nil || sig.ReturnType != optional.ElemType ||
						sig.ReturnOwnership == "borrow" || sig.ThrowsType != "" {
						return ownershipDiagnosticf(
							stmt.At, collectionOptionalPutSourceDiagnosticV4,
						)
					}
				default:
					return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
				}
			case *frontend.WhileStmt:
				if err := walk(stmt.Body); err != nil {
					return err
				}
			case *frontend.IfStmt:
				if err := walk(stmt.Then); err != nil {
					return err
				}
				if err := walk(stmt.Else); err != nil {
					return err
				}
			case *frontend.IfLetStmt:
				if err := walk(stmt.Then); err != nil {
					return err
				}
				if err := walk(stmt.Else); err != nil {
					return err
				}
			case *frontend.MatchStmt:
				for _, arm := range stmt.Cases {
					if err := walk(arm.Body); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	return walk(fn.Body)
}

// collectionOptionalStringCopyBirthV4 admits `let a: String? = s.copy()` as
// the birth of a String optional slot source: the copy is a fresh owned
// allocation, exactly like a direct heap slice call.
func collectionOptionalStringCopyBirthV4(call *frontend.CallExpr, elemType string) bool {
	if elemType != "str" || len(call.Args) != 1 {
		return false
	}
	return call.Name == "core.string_copy" || call.Name == "__method.copy"
}

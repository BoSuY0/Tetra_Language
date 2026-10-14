package lower

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func collectionEnumLeafForSourcePathV10(
	leaves []canonicalReleaseLeaf, path string,
) (canonicalReleaseLeaf, bool) {
	var result canonicalReleaseLeaf
	found := false
	for _, leaf := range leaves {
		if strings.ReplaceAll(leaf.path, "/", ".") == path {
			if found {
				return canonicalReleaseLeaf{}, false
			}
			result, found = leaf, true
		}
	}
	return result, found
}

// Descriptor paths use slash-separated child segments. Source paths use
// fields and case/index pairs. Neither spelling changes the physical token.
func (l *lowerer) collectionEnumReturnTokenV10(expr frontend.Expr, path string) (int, bool) {
	f := l.canonicalRelease
	info := l.types[l.returnType]
	if f == nil || !f.collectionOptionalExplicitV4() || info == nil ||
		info.CollectionValue == nil || info.CollectionValue.EnumV7 == nil {
		return 0, false
	}
	if _, err := semantics.CollectionEnumReleaseDescriptorV7(info.CollectionValue,
		f.types, f.descriptors); err != nil {
		return 0, false
	}
	var token func(frontend.Expr, string, string) (int, bool)
	token = func(value frontend.Expr, name, remaining string) (int, bool) {
		if remaining == "" {
			return l.islandSliceOwnerTokenForExpr(value)
		}
		if root, named := islandLocalPath(value); named {
			leafType := collectionLeafTypeV8(name, remaining, f.types)
			leafID, err := semantics.OwnedAllocationDescriptorIDV1(leafType)
			if err != nil {
				return 0, false
			}
			for _, binding := range f.bindings {
				if !binding.composite && binding.localName == root+"."+remaining &&
					binding.tokenValueID != "" && binding.binding.TypeName == leafType &&
					binding.binding.DescriptorID == leafID {
					local, found := f.tokenLocals[binding.tokenValueID]
					if found {
						return local, true
					}
				}
				if binding.composite && binding.localName == root && binding.binding.TypeName == name {
					leaf, found := collectionEnumLeafForSourcePathV10(binding.leaves, remaining)
					if found && leaf.tokenLocal >= 0 && leaf.descriptorID == leafID {
						return leaf.tokenLocal, true
					}
				}
			}
			if optional := l.types[name]; optional != nil && optional.Kind == semantics.TypeOptional {
				head, rest, separated := strings.Cut(remaining, ".")
				if head == "value" && separated {
					if source := f.collectionImmutableInjectionV10(root); source != nil {
						actual, err := l.inferExprType(source)
						if err == nil && actual == optional.ElemType {
							return token(source, actual, rest)
						}
					}
				}
			}
			return l.islandSliceOwnerTokenForExpr(
				&frontend.IdentExpr{Name: root + "." + remaining, At: value.Pos()},
			)
		}
		current := l.types[name]
		if current == nil {
			return 0, false
		}
		head, rest, separated := strings.Cut(remaining, ".")
		switch current.Kind {
		case semantics.TypeEnum:
			call, direct := value.(*frontend.CallExpr)
			if !direct || !separated {
				return 0, false
			}
			actual, variant, found := l.resolveEnumCaseConstructor(call)
			indexText, nested, _ := strings.Cut(rest, ".")
			index, err := strconv.Atoi(indexText)
			if !found || actual != name || variant.Name != head || err != nil ||
				index < 0 || index >= len(call.Args) || index >= len(variant.PayloadTypes) {
				return 0, false
			}
			return token(call.Args[index], variant.PayloadTypes[index], nested)
		case semantics.TypeOptional:
			if head == "value" && separated {
				actual, err := l.inferExprType(value)
				if err == nil && actual == current.ElemType {
					return token(value, current.ElemType, rest)
				}
			}
		case semantics.TypeStruct:
			literal, direct := value.(*frontend.StructLitExpr)
			field, found := current.FieldMap[head]
			if direct && found {
				for _, source := range literal.Fields {
					if source.Name == head {
						return token(source.Value, field.TypeName, rest)
					}
				}
			}
		}
		return 0, false
	}
	return token(expr, l.returnType, strings.ReplaceAll(path, "/", "."))
}

func (l *lowerer) collectionEnumInactiveReturnV10(
	expr frontend.Expr, name, path string,
) bool {
	f := l.canonicalRelease
	info := l.types[name]
	if f == nil || !f.collectionOptionalExplicitV4() || info == nil ||
		info.CollectionValue == nil || info.CollectionValue.EnumV7 == nil {
		return false
	}
	if _, err := semantics.CollectionEnumReleaseDescriptorV7(info.CollectionValue,
		f.types, f.descriptors); err != nil {
		return false
	}
	var inactive func(frontend.Expr, string, string, int) bool
	inactive = func(value frontend.Expr, name, remaining string, depth int) bool {
		current := l.types[name]
		if current == nil || remaining == "" || depth > 8 {
			return false
		}
		if root, named := islandLocalPath(value); named {
			if source := f.collectionImmutableInjectionV10(root); source != nil {
				return inactive(source, name, remaining, depth+1)
			}
		}
		head, rest, separated := strings.Cut(remaining, ".")
		switch current.Kind {
		case semantics.TypeOptional:
			if _, absent := value.(*frontend.NoneLitExpr); absent {
				return true
			}
			if head == "value" && separated {
				actual, err := l.inferExprType(value)
				if err == nil && actual == current.ElemType {
					return inactive(value, current.ElemType, rest, depth+1)
				}
			}
		case semantics.TypeEnum:
			if field, empty := value.(*frontend.FieldAccessExpr); empty {
				variant, found := current.CaseMap[field.Field]
				return found && field.EnumType == name && len(variant.PayloadTypes) == 0 &&
					variant.Ordinal == field.EnumOrdinal && variant.Name != head
			}
			call, direct := value.(*frontend.CallExpr)
			if !direct || !separated {
				return false
			}
			actual, variant, found := l.resolveEnumCaseConstructor(call)
			if !found || actual != name {
				return false
			}
			if variant.Name != head {
				return true
			}
			indexText, nested, _ := strings.Cut(rest, ".")
			index, err := strconv.Atoi(indexText)
			return err == nil && index >= 0 && index < len(call.Args) &&
				index < len(variant.PayloadTypes) &&
				inactive(call.Args[index], variant.PayloadTypes[index], nested, depth+1)
		}
		return false
	}
	return inactive(expr, name, strings.ReplaceAll(path, "/", "."), 0)
}

func (f *canonicalReleaseFunction) collectionImmutableInjectionV10(name string) frontend.Expr {
	var source frontend.Expr
	valid := true
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				if stmt.Name == name {
					valid = valid && source == nil && !stmt.Mutable
					source = stmt.Value
				}
			case *frontend.AssignStmt:
				if root, named := islandLocalPath(stmt.Target); named &&
					(root == name || strings.HasPrefix(root, name+".")) {
					valid = false
				}
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.MatchStmt:
				for _, arm := range stmt.Cases {
					walk(arm.Body)
				}
			}
		}
	}
	walk(f.sourceBody)
	if !valid {
		return nil
	}
	return source
}

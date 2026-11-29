package semantics

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// AliasedAggregateReturnLeafKindV12 describes how one physical result leaf
// refers to its group's allocation authority.
type AliasedAggregateReturnLeafKindV12 uint8

const (
	AliasedAggregateReturnDirectOwnerV12 AliasedAggregateReturnLeafKindV12 = iota + 1
	AliasedAggregateReturnEmptyViewV12
	AliasedAggregateReturnNonemptyViewV12
	AliasedAggregateReturnSharedImmutableV12
)

// AliasedAggregateReturnLeafV12 authenticates one unguarded owned result leaf.
type AliasedAggregateReturnLeafV12 struct {
	Path     string
	TypeName string
	Source   ResourceProvenance
	Kind     AliasedAggregateReturnLeafKindV12
}

// AliasedAggregateReturnGroupV12 names one allocation and all result leaves
// that carry its physical token. OwnerPath is the only owning leaf.
type AliasedAggregateReturnGroupV12 struct {
	Source    ResourceProvenance
	TypeName  string
	OwnerPath string
	LeafPaths []string
}

// AliasedAggregateReturnProofV12 is a checked, source-backed proof for a
// nonthrowing aggregate return. It grants no authority outside the exact
// return expression passed to ProveAliasedAggregateReturnV12.
type AliasedAggregateReturnProofV12 struct {
	FunctionName string
	ReturnType   string
	Leaves       []AliasedAggregateReturnLeafV12
	Groups       []AliasedAggregateReturnGroupV12
}

type aliasedAggregateReturnLocalV12 struct {
	stmt  *frontend.LetStmt
	info  LocalInfo
	index int
}

type aliasedAggregateReturnScopeV12 struct {
	body        []frontend.Stmt
	locals      map[string]aliasedAggregateReturnLocalV12
	returnIndex int
}

// ProveAliasedAggregateReturnV12 admits only duplicate result provenances
// formed by one direct owner leaf, proved direct aliases, and literal prefix
// views of that same parameter leaf. Other aliased shapes keep a refusal.
func ProveAliasedAggregateReturnV12(
	checked CheckedFunc,
	sig FuncSig,
	expr frontend.Expr,
	types map[string]*TypeInfo,
) (AliasedAggregateReturnProofV12, bool, error) {
	proof := AliasedAggregateReturnProofV12{}
	if !checked.ExplicitMemoryRuntimeV2 || !checked.CanonicalAggregateReleaseV1 ||
		checked.Decl == nil || checked.Async ||
		checked.ThrowsType != "" || sig.Async || sig.ThrowsType != "" ||
		checked.ReturnType == "" || checked.ReturnType != sig.ReturnType {
		return proof, false, nil
	}
	leaves, supported := OwnedAllocationLeavesV1(checked.ReturnType, types)
	if !supported || len(leaves) < 2 {
		return proof, false, nil
	}
	type sourcedLeaf struct {
		leaf   OwnedAllocationLeafV1
		source ResourceProvenance
	}
	sourced := make([]sourcedLeaf, 0, len(leaves))
	counts := make(map[string]int)
	for _, leaf := range leaves {
		source, exact := OwnedAllocationReturnSourceV1(sig, leaf, types)
		if !exact {
			return proof, false, nil
		}
		key := aliasedAggregateReturnSourceKeyV12(source)
		counts[key]++
		sourced = append(sourced, sourcedLeaf{leaf: leaf, source: source})
	}
	hasAliases := false
	for _, count := range counts {
		hasAliases = hasAliases || count > 1
	}
	if !hasAliases {
		return proof, false, nil
	}
	root, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		return proof, true, fmt.Errorf(
			"aliased aggregate return V12: return must be a direct struct literal",
		)
	}
	scope, found := aliasedAggregateReturnLocalsV12(checked, expr)
	if !found {
		return proof, true, fmt.Errorf(
			"aliased aggregate return V12: return is not a direct checked body exit",
		)
	}
	proof.FunctionName = checked.Name
	proof.ReturnType = checked.ReturnType
	groups := make(map[string]*AliasedAggregateReturnGroupV12)
	for _, item := range sourced {
		leaf := item.leaf
		key := aliasedAggregateReturnSourceKeyV12(item.source)
		entry := AliasedAggregateReturnLeafV12{
			Path: leaf.Path, TypeName: leaf.TypeName, Source: item.source,
		}
		if counts[key] > 1 {
			if err := aliasedAggregateReturnSourceV12(sig, item.source, leaf, types); err != nil {
				return proof, true, err
			}
			leafExpr, err := aliasedAggregateReturnLeafExprV12(
				root,
				checked.ReturnType,
				strings.Split(leaf.Path, "."),
				leaf.Path,
				scope,
				types,
				scope.returnIndex,
				map[string]bool{},
			)
			if err != nil {
				return proof, true, err
			}
			kind, err := aliasedAggregateReturnLeafKindV12(
				leafExpr, item.source, leaf.Path, checked.Decl.Params,
			)
			if err != nil {
				return proof, true, err
			}
			entry.Kind = kind
			group := groups[key]
			if group == nil {
				group = &AliasedAggregateReturnGroupV12{
					Source: item.source, TypeName: leaf.TypeName,
				}
				groups[key] = group
			}
			if group.TypeName != leaf.TypeName {
				return proof, true, fmt.Errorf(
					"aliased aggregate return V12: source has incompatible leaf types",
				)
			}
			group.LeafPaths = append(group.LeafPaths, leaf.Path)
			if kind == AliasedAggregateReturnDirectOwnerV12 {
				if group.OwnerPath != "" {
					kind = AliasedAggregateReturnSharedImmutableV12
					entry.Kind = kind
				} else {
					group.OwnerPath = leaf.Path
				}
			}
		}
		proof.Leaves = append(proof.Leaves, entry)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		group := groups[key]
		if group.OwnerPath == "" {
			return proof, true, fmt.Errorf(
				"aliased aggregate return V12: source parameter %q has no direct owner leaf",
				checked.Decl.Params[group.Source.ParamIndex].Name,
			)
		}
		proof.Groups = append(proof.Groups, *group)
	}
	return proof, true, nil
}

func aliasedAggregateReturnSourceKeyV12(source ResourceProvenance) string {
	return fmt.Sprintf("%d:%s", source.ParamIndex, strings.ReplaceAll(source.ParamPath, "/", "."))
}

func aliasedAggregateReturnSourceV12(
	sig FuncSig,
	source ResourceProvenance,
	leaf OwnedAllocationLeafV1,
	types map[string]*TypeInfo,
) error {
	if source.ParamIndex < 0 || source.ParamIndex >= len(sig.ParamTypes) ||
		source.ParamIndex >= len(sig.ParamOwnership) {
		return fmt.Errorf("aliased aggregate return V12: source parameter is missing")
	}
	if sig.ParamOwnership[source.ParamIndex] != "" {
		return fmt.Errorf(
			"aliased aggregate return V12: source parameter %d must use default ownership",
			source.ParamIndex,
		)
	}
	paramLeaves, supported := OwnedAllocationLeavesV1(sig.ParamTypes[source.ParamIndex], types)
	if !supported {
		return fmt.Errorf("aliased aggregate return V12: source parameter layout is unsupported")
	}
	wantPath := strings.ReplaceAll(source.ParamPath, "/", ".")
	for _, candidate := range paramLeaves {
		if candidate.Path == wantPath && candidate.TypeName == leaf.TypeName {
			return nil
		}
	}
	return fmt.Errorf(
		"aliased aggregate return V12: source parameter leaf does not match result leaf %q",
		leaf.Path,
	)
}

func aliasedAggregateReturnLocalsV12(
	checked CheckedFunc,
	expr frontend.Expr,
) (aliasedAggregateReturnScopeV12, bool) {
	scope := aliasedAggregateReturnScopeV12{
		body: checked.Decl.Body, locals: make(map[string]aliasedAggregateReturnLocalV12),
		returnIndex: -1,
	}
	for index, stmt := range checked.Decl.Body {
		if result, ok := stmt.(*frontend.ReturnStmt); ok && result.Value == expr {
			scope.returnIndex = index
			return scope, true
		}
		let, ok := stmt.(*frontend.LetStmt)
		if !ok {
			continue
		}
		info, found := checked.Locals[let.Name]
		if !found {
			continue
		}
		scope.locals[let.Name] = aliasedAggregateReturnLocalV12{
			stmt: let, info: info, index: index,
		}
	}
	return aliasedAggregateReturnScopeV12{}, false
}

func aliasedAggregateReturnLeafExprV12(
	expr frontend.Expr,
	typeName string,
	path []string,
	leafPath string,
	scope aliasedAggregateReturnScopeV12,
	types map[string]*TypeInfo,
	cutoff int,
	active map[string]bool,
) (frontend.Expr, error) {
	if ident, ok := expr.(*frontend.IdentExpr); ok {
		if local, found := scope.locals[ident.Name]; found {
			key := fmt.Sprintf("%s@%d", ident.Name, cutoff)
			if local.index >= cutoff || active[key] || local.info.TypeName != typeName {
				return nil, fmt.Errorf(
					"aliased aggregate return V12: alias leaf %q has an unauthenticated carrier",
					leafPath,
				)
			}
			value := local.stmt.Value
			valueCutoff := local.index
			if local.stmt.Mutable || local.info.Mutable {
				var err error
				value, valueCutoff, err = scope.aliasedAggregateReturnMutableValueV12(
					ident.Name, local, cutoff, leafPath,
				)
				if err != nil {
					return nil, err
				}
			}
			active[key] = true
			defer delete(active, key)
			return aliasedAggregateReturnLeafExprV12(
				value, typeName, path, leafPath, scope, types, valueCutoff, active,
			)
		}
	}
	if len(path) == 0 || len(path) == 1 && path[0] == "" {
		return expr, nil
	}
	literal, ok := expr.(*frontend.StructLitExpr)
	info := types[typeName]
	if !ok || info == nil || info.Kind != TypeStruct {
		return nil, fmt.Errorf(
			"aliased aggregate return V12: alias leaf %q is not in an immutable struct literal",
			leafPath,
		)
	}
	fieldInfo, found := info.FieldMap[path[0]]
	if !found {
		return nil, fmt.Errorf(
			"aliased aggregate return V12: alias leaf %q has no checked field",
			leafPath,
		)
	}
	var value frontend.Expr
	for _, field := range literal.Fields {
		if field.Name != path[0] {
			continue
		}
		if value != nil {
			return nil, fmt.Errorf(
				"aliased aggregate return V12: alias leaf %q has duplicate field initializers",
				leafPath,
			)
		}
		value = field.Value
	}
	if value == nil {
		return nil, fmt.Errorf(
			"aliased aggregate return V12: alias leaf %q has no field initializer",
			leafPath,
		)
	}
	return aliasedAggregateReturnLeafExprV12(
		value, fieldInfo.TypeName, path[1:], leafPath, scope, types, cutoff, active,
	)
}

func (scope aliasedAggregateReturnScopeV12) aliasedAggregateReturnMutableValueV12(
	name string,
	local aliasedAggregateReturnLocalV12,
	cutoff int,
	leafPath string,
) (frontend.Expr, int, error) {
	value := local.stmt.Value
	valueIndex := local.index
	for index := local.index + 1; index < scope.returnIndex; index++ {
		stmt := scope.body[index]
		mutated, direct, replacement := aliasedAggregateReturnMutationV12(stmt, name)
		if !mutated {
			continue
		}
		if index >= cutoff {
			return nil, 0, fmt.Errorf(
				"aliased aggregate return V12: mutable carrier %q changes after alias leaf %q is created",
				name,
				leafPath,
			)
		}
		if !direct {
			return nil, 0, fmt.Errorf(
				"aliased aggregate return V12: mutable carrier %q has an unproved "+
					"mutation before alias leaf %q",
				name,
				leafPath,
			)
		}
		value = replacement
		valueIndex = index
	}
	if value == nil {
		return nil, 0, fmt.Errorf(
			"aliased aggregate return V12: mutable carrier %q has no proved value",
			name,
		)
	}
	return value, valueIndex, nil
}

func aliasedAggregateReturnMutationV12(
	stmt frontend.Stmt,
	name string,
) (bool, bool, frontend.Expr) {
	switch value := stmt.(type) {
	case *frontend.AssignStmt:
		if aliasedAggregateReturnMutationRootV12(value.Target) != name {
			return false, false, nil
		}
		target, direct := value.Target.(*frontend.IdentExpr)
		direct = direct && target.Name == name && value.Op == 0 &&
			value.CompoundValue == nil && value.Value != nil
		return true, direct, value.Value
	case *frontend.DeferStmt:
		return aliasedAggregateReturnNestedMutationV12(value.Body, name), false, nil
	case *frontend.IfStmt:
		mutated := aliasedAggregateReturnNestedMutationV12(value.Then, name) ||
			aliasedAggregateReturnNestedMutationV12(value.Else, name)
		return mutated, false, nil
	case *frontend.IfLetStmt:
		mutated := aliasedAggregateReturnNestedMutationV12(value.Then, name) ||
			aliasedAggregateReturnNestedMutationV12(value.Else, name)
		return mutated, false, nil
	case *frontend.WhileStmt:
		return aliasedAggregateReturnNestedMutationV12(value.Body, name), false, nil
	case *frontend.ForRangeStmt:
		return aliasedAggregateReturnNestedMutationV12(value.Body, name), false, nil
	case *frontend.MatchStmt:
		for _, item := range value.Cases {
			if aliasedAggregateReturnNestedMutationV12(item.Body, name) {
				return true, false, nil
			}
		}
	case *frontend.UnsafeStmt:
		return aliasedAggregateReturnNestedMutationV12(value.Body, name), false, nil
	case *frontend.IslandStmt:
		return aliasedAggregateReturnNestedMutationV12(value.Body, name), false, nil
	}
	return false, false, nil
}

func aliasedAggregateReturnNestedMutationV12(
	stmts []frontend.Stmt,
	name string,
) bool {
	for _, stmt := range stmts {
		if mutated, _, _ := aliasedAggregateReturnMutationV12(stmt, name); mutated {
			return true
		}
	}
	return false
}

func aliasedAggregateReturnMutationRootV12(expr frontend.Expr) string {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return value.Name
	case *frontend.FieldAccessExpr:
		return aliasedAggregateReturnMutationRootV12(value.Base)
	case *frontend.IndexExpr:
		return aliasedAggregateReturnMutationRootV12(value.Base)
	default:
		return ""
	}
}

func aliasedAggregateReturnLeafKindV12(
	expr frontend.Expr,
	source ResourceProvenance,
	leafPath string,
	params []frontend.ParamDecl,
) (AliasedAggregateReturnLeafKindV12, error) {
	if aliasedAggregateReturnParamExprV12(expr, source, params) {
		return AliasedAggregateReturnDirectOwnerV12, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) != 2 ||
		!aliasedAggregateReturnPrefixBuiltinV12(call.Name) ||
		!aliasedAggregateReturnParamExprV12(call.Args[0], source, params) {
		return 0, fmt.Errorf(
			"aliased aggregate return V12: alias leaf %q must be a direct owner or literal prefix view",
			leafPath,
		)
	}
	length, ok := call.Args[1].(*frontend.NumberExpr)
	if !ok {
		return 0, fmt.Errorf(
			"aliased aggregate return V12: alias leaf %q must use a literal prefix length",
			leafPath,
		)
	}
	if length.Literal.MagnitudeU64 != 0 {
		return AliasedAggregateReturnNonemptyViewV12, nil
	}
	return AliasedAggregateReturnEmptyViewV12, nil
}

func aliasedAggregateReturnPrefixBuiltinV12(name string) bool {
	if resolved, ok := ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	switch name {
	case "core.slice_prefix_u8", "core.slice_prefix_u16",
		"core.slice_prefix_i32", "core.slice_prefix_bool":
		return true
	default:
		return false
	}
}

func aliasedAggregateReturnParamExprV12(
	expr frontend.Expr,
	source ResourceProvenance,
	params []frontend.ParamDecl,
) bool {
	if source.ParamIndex < 0 || source.ParamIndex >= len(params) {
		return false
	}
	root, path, ok := aliasedAggregateReturnPathV12(expr)
	return ok && root == params[source.ParamIndex].Name &&
		path == strings.ReplaceAll(source.ParamPath, "/", ".")
}

func aliasedAggregateReturnPathV12(expr frontend.Expr) (string, string, bool) {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return value.Name, "", value.Name != ""
	case *frontend.FieldAccessExpr:
		root, path, ok := aliasedAggregateReturnPathV12(value.Base)
		if !ok || value.Field == "" {
			return "", "", false
		}
		if path != "" {
			path += "."
		}
		return root, path + value.Field, true
	default:
		return "", "", false
	}
}

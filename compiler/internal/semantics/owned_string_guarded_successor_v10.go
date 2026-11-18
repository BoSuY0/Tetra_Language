package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A called guarded root owns a composite token/flag generation. A direct
// constructor owns separate leaf storage. Only the latter uses the existing
// exact String leaf move proof; a root writeback needs a different proof.
func ownedStringLeafStorageBirthV10(
	expr frontend.Expr, name string, types map[string]*TypeInfo, known map[string]bool,
) bool {
	if path, direct := resourcePathForExpr(expr); direct {
		root, _, _ := strings.Cut(path, ".")
		return known[root]
	}
	info := types[name]
	if info == nil {
		return false
	}
	if name == "str" {
		if tried, direct := expr.(*frontend.TryExpr); direct {
			expr = tried.X
		}
		call, direct := expr.(*frontend.CallExpr)
		return direct && call.Name != "core.string_borrow" && call.Name != "String.borrow"
	}
	if info.Kind == TypeOptional {
		if _, empty := expr.(*frontend.NoneLitExpr); empty {
			return true
		}
		return ownedStringLeafStorageBirthV10(expr, info.ElemType, types, known)
	}
	if literal, direct := expr.(*frontend.StructLitExpr); direct && info.Kind == TypeStruct {
		for _, field := range literal.Fields {
			declared, found := info.FieldMap[field.Name]
			if !found || !ownedStringLeafStorageBirthV10(field.Value, declared.TypeName, types, known) {
				return false
			}
		}
		return true
	}
	if call, direct := expr.(*frontend.CallExpr); direct && info.Kind == TypeEnum {
		variant, found := enumCaseForConstructorV1(call, info)
		if !found || len(call.Args) != len(variant.PayloadTypes) {
			return false
		}
		for i, payload := range variant.PayloadTypes {
			if !ownedStringLeafStorageBirthV10(call.Args[i], payload, types, known) {
				return false
			}
		}
		return true
	}
	return !semanticTypeNeedsReleaseLifecycleV1(name, types) &&
		!typeMayContainRegion(name, types) && !typeMayContainPtr(name, types)
}

func ownedStringStoragePathTypeV10(rootType, path string, types map[string]*TypeInfo) string {
	_, rest, _ := strings.Cut(path, ".")
	name := rootType
	for rest != "" {
		part, tail, _ := strings.Cut(rest, ".")
		info := types[name]
		if info == nil {
			return ""
		}
		name, rest = info.FieldMap[part].TypeName, tail
	}
	return name
}

// The guarded successor construction supports only String authority and plain
// scalar storage. The ordinary checker still proves every actual leaf owner.
// Guarded descriptor, discriminant and token verification remain mandatory.
func OwnedStringGuardedSuccessorTypeV10(name string, types map[string]*TypeInfo) bool {
	leaves, supported := ownedStringGuardedLeavesV7(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if leaf.TypeName != "str" {
			return false
		}
	}
	return ownedStringGuardedStorageV10(name, types, map[string]bool{})
}

// This extends a local materialization boundary only. Guarded parameter and
// result ABIs still take their existing signature proofs.
func (s *releaseDataflowBoundaryV1) ownedStringGuardedLocalFrameV10(
	name string, expr frontend.Expr,
) bool {
	info := s.types[name]
	if !s.explicitDeferredReleaseV2 || info == nil || info.Kind != TypeStruct ||
		!OwnedStringGuardedSuccessorTypeV10(name, s.types) {
		return false
	}
	if source, named := expr.(*frontend.IdentExpr); named {
		return s.owners[source.Name] && s.localTypes[source.Name] == name
	}
	_, constructed := expr.(*frontend.StructLitExpr)
	return constructed
}

func checkOwnedStringGuardedDropV10(
	stmt *frontend.DropStmt, name string, types map[string]*TypeInfo, state *regionState,
) (bool, error) {
	info := types[name]
	if state == nil || !state.explicitMemoryRuntimeV2 || info == nil || info.Kind != TypeStruct ||
		!OwnedStringGuardedSuccessorTypeV10(name, types) {
		return false, nil
	}
	if _, unguarded := OwnedReleaseLeavesV2(name, types); unguarded {
		return false, nil
	}
	path, named := resourcePathForExpr(stmt.Value)
	if !named || strings.Contains(path, ".") {
		return true, ownershipDiagnosticf(stmt.At,
			"guarded String drop requires a whole named frame value")
	}
	if _, _, param := state.resourceParamOwnershipForPath(path); param {
		return true, ownershipDiagnosticf(stmt.At,
			"guarded String parameter drop requires its parameter release ABI")
	}
	if err := state.checkNotConsumed(path, stmt.At); err != nil {
		return true, err
	}
	if err := state.checkNoConsumedDescendants(path, stmt.At); err != nil {
		return true, err
	}
	leaves, _ := OwnedReleaseGuardedLeavesV2(name, types)
	owners := make([]string, 0, len(leaves))
	for _, leaf := range leaves {
		field := path + "." + leaf.Path
		if state.ownedAllocationSlices[field] {
			owners = append(owners, field)
			delete(state.ownedAllocationSlices, field)
		}
	}
	state.recordAggregateDropOwners(stmt, owners)
	state.markConsumed(path, stmt.At)
	return true, state.checkPendingDeferCaptures(stmt.At)
}

func checkOwnedStringOptionalFieldRHSV10(
	target, targetType, valueType string, expr frontend.Expr, funcs map[string]FuncSig,
	module string, imports map[string]string, state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || targetType != "str?" ||
		!strings.Contains(target, ".") {
		return nil
	}
	root, _, _ := strings.Cut(target, ".")
	if _, _, param := state.resourceParamOwnershipForPath(root); param {
		return nil // The predecessor parameter and closure writeback proofs still apply.
	}
	staged := false
	if value, named := expr.(*frontend.IdentExpr); named {
		staged = strings.HasPrefix(value.Name, "$string_birth_v8_")
	}
	if !staged && !state.ownedAllocationSlices[target+".value"] {
		return nil
	}
	if _, empty := expr.(*frontend.NoneLitExpr); empty {
		return nil
	}
	if valueType != "str" {
		return ownershipDiagnosticf(expr.Pos(),
			"optional String field replacement requires a bare owned String or none; "+
				"optional roots need flag writeback proof")
	}
	if !ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state) {
		return ownershipDiagnosticf(expr.Pos(),
			"optional String field replacement requires owned String authority; "+
				"a borrowed replacement needs live-flag storage proof")
	}
	return nil
}

func ownedStringStatementReadsV10(stmt frontend.Stmt) []frontend.Expr {
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		return []frontend.Expr{s.Value}
	case *frontend.AssignStmt:
		return []frontend.Expr{s.Value}
	case *frontend.ReturnStmt:
		return []frontend.Expr{s.Value}
	case *frontend.ExprStmt:
		return []frontend.Expr{s.Expr}
	case *frontend.DropStmt:
		return []frontend.Expr{s.Value}
	case *frontend.IfStmt:
		return []frontend.Expr{s.Cond}
	case *frontend.IfLetStmt:
		return []frontend.Expr{s.Value}
	case *frontend.MatchStmt:
		return []frontend.Expr{s.Value}
	case *frontend.WhileStmt:
		return []frontend.Expr{s.Cond}
	}
	return nil
}

func rejectEmptyGuardedStringReadV10(expr frontend.Expr, empty map[string]bool) error {
	// The walk refuses only a read of a name in empty.
	if len(empty) == 0 {
		return nil
	}
	_, err := rewriteGlobalNodesV7(expr, func(node any) (any, error) {
		if id, named := node.(*frontend.IdentExpr); named && empty[id.Name] {
			return nil, ownershipDiagnosticf(id.At,
				"guarded String aggregate read after none requires a multi-slot "+
					"empty-generation alias proof; use none as the final frame operation")
		}
		return node, nil
	})
	return err
}

func ownedStringGuardedStorageV10(
	name string, types map[string]*TypeInfo, active map[string]bool,
) bool {
	if ownedStringLeafV7(name, types) {
		return true
	}
	info := types[name]
	if info == nil || info.RuntimeOwned || active[name] {
		return false
	}
	active[name] = true
	defer delete(active, name)
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			if field.FunctionTypeValue ||
				!ownedStringGuardedStorageV10(field.TypeName, types, active) {
				return false
			}
		}
		return true
	case TypeOptional:
		return ownedStringGuardedStorageV10(info.ElemType, types, active)
	case TypeEnum:
		for _, variant := range info.EnumCases {
			for _, payload := range variant.PayloadTypes {
				if !ownedStringGuardedStorageV10(payload, types, active) {
					return false
				}
			}
		}
		return true
	default:
		return !semanticTypeNeedsReleaseLifecycleV1(name, types) &&
			!typeMayContainRegion(name, types) && !typeMayContainPtr(name, types)
	}
}

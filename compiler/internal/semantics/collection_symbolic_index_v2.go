package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const collectionSymbolicAliasDiagnosticV2 = "collection element access may alias " +
	"a taken symbolic index"
const collectionStableIndexDiagnosticV2 = "collection element take requires a stable index"

// symbolicCollectionSlotV2 names one immutable local index, or a parameter.
// A parameter's writes and calls are checked again while its hole is open.
// A symbolic key never proves disjointness from another key.
func (f *collectionOwnershipFlowV1) symbolicCollectionSlotV2(
	root string,
	index frontend.Expr,
) (string, bool) {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return "", false
	}
	id, ok := index.(*frontend.IdentExpr)
	if !ok {
		return "", false
	}
	// Scoped pattern binders can reuse one name and physical local. That
	// name does not prove one index value across two independent scopes.
	if len(f.state.localScopeSets[id.Name]) > 1 {
		return "", false
	}
	local, found := f.locals[id.Name]
	_, parameter := f.params[id.Name]
	if !parameter && (!found || local.Mutable) {
		return "", false
	}
	return root + "[$" + id.Name + "]", true
}

// collectionSymbolicIndexNameV2 returns the index name of a symbolic key,
// without the constant offset of a `b + k` key.
func collectionSymbolicIndexNameV2(key string) string {
	name, _, _ := collectionSymbolicKeyPartsV18(key)
	return name
}

func (f *collectionOwnershipFlowV1) rejectSymbolicSlotConflictV2(
	root, key string, holes collectionHoleSetV1, pos frontend.Position,
) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	for other, hole := range holes {
		if hole.path == root && other != key &&
			!collectionSymbolicKeysDisjointV18(key, other) &&
			(collectionSymbolicIndexNameV2(key) != "" || collectionSymbolicIndexNameV2(other) != "") {
			return ownershipDiagnosticf(pos, collectionSymbolicAliasDiagnosticV2)
		}
	}
	return nil
}

// rejectSymbolicHoleMutationV2 keeps the index and collection header fixed
// from take through restore. Calls that name the index are refused because
// they can mutate an inout parameter or invoke an unproved callable.
func (f *collectionOwnershipFlowV1) rejectSymbolicHoleMutationV2(
	stmt frontend.Stmt, holes collectionHoleSetV1,
) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	for key, hole := range holes {
		name := collectionSymbolicIndexNameV2(key)
		if name == "" {
			continue
		}
		if assign, ok := stmt.(*frontend.AssignStmt); ok {
			if _, slot := assign.Target.(*frontend.IndexExpr); !slot {
				path, named := resourcePathForExpr(assign.Target)
				if named && (path == name || path == hole.path || strings.HasPrefix(hole.path, path+".")) {
					return ownershipDiagnosticf(assign.At, collectionStableIndexDiagnosticV2)
				}
			}
		}
		for _, expr := range collectionStmtReadsV1(stmt) {
			if collectionExprHasCallV1(expr) &&
				f.collectionObservingCallV1(expr, map[string]bool{name: true}) != nil {
				return ownershipDiagnosticf(expr.Pos(), collectionStableIndexDiagnosticV2)
			}
		}
	}
	return nil
}

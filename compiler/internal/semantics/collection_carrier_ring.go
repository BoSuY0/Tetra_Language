package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A ring keeps its head and length in distinct scalar fields. Index the
// backing with that head and the logical offset, modulo the backing length.
func managedRingPosition(
	expr frontend.Expr, backing, root, length, offset string, carrier *TypeInfo,
) bool {
	numerator, ok := managedRingRemainder(expr, backing)
	if !ok {
		return false
	}
	sum, adds := numerator.(*frontend.BinaryExpr)
	if !adds || sum.Op != frontend.TokenPlus || !managedRingPathIs(sum.Right, offset) {
		return false
	}
	head, _ := aggregateCollectionBirthPathV1(sum.Left)
	return head != length && managedRingScalarField(head, root, carrier)
}

func managedRingRemainder(expr frontend.Expr, backing string) (frontend.Expr, bool) {
	mod, ok := expr.(*frontend.BinaryExpr)
	if !ok || mod.Op != frontend.TokenPercent || !managedRingPathIs(mod.Right, backing+".len") {
		return nil, false
	}
	return mod.Left, true
}

func managedRingScalarField(path, root string, carrier *TypeInfo) bool {
	member, direct := strings.CutPrefix(path, root+".")
	return direct && carrier.FieldMap[member].TypeName == "i32"
}

func managedRingPathIs(expr frontend.Expr, path string) bool {
	actual, known := aggregateCollectionBirthPathV1(expr)
	return known && actual == path
}

// Match only moving the head one slot modulo the backing length.
func managedRingHeadStep(
	step *frontend.AssignStmt, backing, head, from string, backwards bool,
) bool {
	if step.CompoundValue != nil || !managedRingPathIs(step.Target, head) {
		return false
	}
	numerator, ok := managedRingRemainder(step.Value, backing)
	if !ok {
		return false
	}
	edge, computed := numerator.(*frontend.BinaryExpr)
	if !computed {
		return false
	}
	one, literal := edge.Right.(*frontend.NumberExpr)
	if !literal || !one.IsUnsuffixedMagnitude(1) {
		return false
	}
	if !backwards {
		return edge.Op == frontend.TokenPlus && managedRingPathIs(edge.Left, from)
	}
	sum, adds := edge.Left.(*frontend.BinaryExpr)
	return edge.Op == frontend.TokenMinus && adds && sum.Op == frontend.TokenPlus &&
		managedRingPathIs(sum.Left, from) && managedRingPathIs(sum.Right, backing+".len")
}

func managedRingTake(
	position frontend.Stmt, index *frontend.IndexExpr, step *frontend.AssignStmt,
	backing, root, length, last string, carrier *TypeInfo,
) bool {
	local, bound := position.(*frontend.LetStmt)
	if !bound || local.Mutable || !collectionFieldIdentV1(index.Index, local.Name) {
		return false
	}
	if step == nil {
		// Taking the tail does not change the head.
		return managedRingPosition(local.Value, backing, root, length, last, carrier)
	}
	head, _ := aggregateCollectionBirthPathV1(local.Value)
	return head != length && managedRingScalarField(head, root, carrier) &&
		managedRingHeadStep(step, backing, head, local.Name, false)
}

// Clearing the ring runs two bounds-checked drops on the same backing. Only
// scalar work may precede them, and neither drop yields a backing alias.
func managedBackingDropRingFrame(
	body []frontend.Stmt, root string, field FieldInfo, carrier *TypeInfo,
	locals map[string]LocalInfo, scalarRead func(frontend.Expr) bool,
) bool {
	start := len(body) - 5
	if start < 0 || !managedBackingScalarPrelude(body[:start], locals, scalarRead, nil) {
		return false
	}
	steps := body[start:]
	first, resetHead := steps[2].(*frontend.AssignStmt)
	used, resetLength := steps[3].(*frontend.AssignStmt)
	ret, returned := steps[4].(*frontend.ReturnStmt)
	if !resetHead || !resetLength || !returned || !OwnedSliceBranchPlainReadV2(ret.Value) {
		return false
	}
	length, _ := aggregateCollectionBirthPathV1(used.Target)
	head, _ := aggregateCollectionBirthPathV1(first.Target)
	if length == head || !managedRingScalarField(length, root, carrier) ||
		!managedRingScalarField(head, root, carrier) ||
		!managedRingResets(first) || !managedRingResets(used) {
		return false
	}
	backing := joinResourcePath(root, field.Name)
	_, prefixOK := managedRingDrop(steps[0], collectionDropPrefixBuiltin, backing, 2)
	span, spanOK := managedRingDrop(steps[1], collectionDropSpanBuiltin, backing, 3)
	return prefixOK && spanOK && managedRingPathIs(span.Args[1], head)
}

func managedRingResets(stmt *frontend.AssignStmt) bool {
	zero, literal := stmt.Value.(*frontend.NumberExpr)
	return stmt.CompoundValue == nil && literal && zero.IsUnsuffixedMagnitude(0)
}

func managedRingDrop(
	stmt frontend.Stmt, builtin, backing string, count int,
) (*frontend.CallExpr, bool) {
	expr, callStmt := stmt.(*frontend.ExprStmt)
	if !callStmt {
		return nil, false
	}
	call, direct := expr.Expr.(*frontend.CallExpr)
	if !direct || call.Name != builtin || len(call.Args) != count ||
		len(call.TypeArgs) != 0 || len(call.ArgLabels) != 0 ||
		!managedRingPathIs(call.Args[0], backing) || !OwnedSliceBranchArmArgsPlainV2(call) {
		return nil, false
	}
	return call, true
}

package lower

import (
	"tetra_language/compiler/frontend/syntax"
	lowerrangeproof "tetra_language/compiler/ir/lower/rangeproof"
	corerangeproof "tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/sema/semantics"
)

func mergeIslandSliceOwnerMetadata(
	left map[string]string,
	right map[string]string,
) map[string]string {
	keys := map[string]bool{}
	for key := range left {
		keys[key] = true
	}
	for key := range right {
		keys[key] = true
	}
	out := make(map[string]string, len(keys))
	for key := range keys {
		leftValue, leftOK := left[key]
		rightValue, rightOK := right[key]
		if leftOK && rightOK && leftValue != "" && leftValue == rightValue {
			out[key] = leftValue
			continue
		}
		out[key] = ambiguousIslandSliceOwner
	}
	return out
}

func cloneLowerBoolMap(in map[string]bool) map[string]bool {
	return lowerrangeproof.CloneBoolMap(in)
}

func cloneLowerInt64Map(in map[string]int64) map[string]int64 {
	return lowerrangeproof.CloneInt64Map(in)
}

func cloneLowerStringMap(in map[string]string) map[string]string {
	return lowerrangeproof.CloneStringMap(in)
}

func (l *lowerer) whileRangeCondition(cond frontend.Expr) (string, string, bool) {
	indexName, baseName, _, ok := l.rangeFromCondition(cond)
	return indexName, baseName, ok
}

func (l *lowerer) rangeFromCondition(
	cond frontend.Expr,
) (string, string, corerangeproof.Range, bool) {
	bin, ok := cond.(*frontend.BinaryExpr)
	if !ok || bin == nil {
		return "", "", corerangeproof.Range{}, false
	}
	left, ok := bin.Left.(*frontend.IdentExpr)
	if !ok || left == nil {
		return "", "", corerangeproof.Range{}, false
	}
	switch bin.Op {
	case frontend.TokenLess, frontend.TokenBangEq:
		base := l.lenBoundBaseName(bin.Right)
		if base == "" {
			return "", "", corerangeproof.Range{}, false
		}
		return left.Name, base, corerangeproof.LessThanLen(left.Name, base), true
	case frontend.TokenLessEq:
		base := lenMinusOneBaseName(bin.Right)
		if base == "" {
			return "", "", corerangeproof.Range{}, false
		}
		return left.Name, base, corerangeproof.LessEqualLenMinusOne(
			left.Name,
			base,
		), true
	default:
		return "", "", corerangeproof.Range{}, false
	}
}

func staticRangeFromCondition(
	cond frontend.Expr,
) (string, string, corerangeproof.Range, bool) {
	return lowerrangeproof.StaticRangeFromCondition(cond)
}

func staticRangeCondition(cond frontend.Expr) (string, string, bool) {
	return lowerrangeproof.StaticRangeCondition(cond)
}

func whileRangeCondition(cond frontend.Expr) (string, string, bool) {
	return lowerrangeproof.WhileRangeCondition(cond)
}

func staticWhileRangeCondition(cond frontend.Expr) (string, string, bool) {
	return lowerrangeproof.StaticWhileRangeCondition(cond)
}

func branchRangeCondition(cond frontend.Expr) (string, string, bool) {
	return lowerrangeproof.BranchRangeCondition(cond)
}

func (l *lowerer) lenBoundBaseName(expr frontend.Expr) string {
	if base := lenFieldBaseName(expr); base != "" {
		return base
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || id == nil {
		return ""
	}
	return l.lenBoundLocals[id.Name]
}

func branchRangeConditionParts(
	lower frontend.Expr,
	upper frontend.Expr,
) (string, string, bool) {
	return lowerrangeproof.BranchRangeConditionParts(lower, upper)
}

func moduloDivisorName(expr frontend.Expr) (frontend.Expr, string, bool) {
	return lowerrangeproof.ModuloDivisorName(expr)
}

func (l *lowerer) moduloConstDivisor(expr frontend.Expr) (frontend.Expr, int64, bool) {
	bin, ok := expr.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenPercent {
		return nil, 0, false
	}
	switch divisor := bin.Right.(type) {
	case *frontend.NumberExpr:
		value, exact := divisor.Int64Value()
		if !exact {
			return nil, 0, false
		}
		return bin.Left, value, true
	case *frontend.IdentExpr:
		if divisor == nil || divisor.Name == "" {
			return nil, 0, false
		}
		value, ok := l.proofConstIntValue(divisor)
		if !ok {
			return nil, 0, false
		}
		return bin.Left, value, true
	default:
		return nil, 0, false
	}
}

func moduloConstProofIndexName(expr frontend.Expr) string {
	return "modulo_const"
}

func nonNegativeGuardIndex(expr frontend.Expr) (string, bool) {
	return lowerrangeproof.NonNegativeGuardIndex(expr)
}

func isZeroNumber(expr frontend.Expr) bool {
	return lowerrangeproof.IsZeroNumber(expr)
}

func lenFieldBaseName(expr frontend.Expr) string {
	return lowerrangeproof.LenFieldBaseName(expr)
}

func lenMinusOneBaseName(expr frontend.Expr) string {
	return lowerrangeproof.LenMinusOneBaseName(expr)
}

func (l *lowerer) whileBodyHasUnitIncrement(
	stmts []frontend.Stmt,
	indexName string,
) bool {
	for _, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		target, ok := assign.Target.(*frontend.IdentExpr)
		if !ok || target.Name != indexName {
			continue
		}
		if l.isUnitIncrementExpr(assign.Value, indexName) {
			return true
		}
	}
	return false
}

func (l *lowerer) whileBodyOnlyMutatesIndexByUnitIncrement(
	stmts []frontend.Stmt,
	indexName string,
) bool {
	found := false
	for _, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		target, ok := assign.Target.(*frontend.IdentExpr)
		if !ok || target.Name != indexName {
			continue
		}
		if !l.isUnitIncrementExpr(assign.Value, indexName) {
			return false
		}
		found = true
	}
	return found
}

func (l *lowerer) isUnitIncrementExpr(expr frontend.Expr, indexName string) bool {
	bin, ok := expr.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenPlus {
		return false
	}
	if left, ok := bin.Left.(*frontend.IdentExpr); ok && left.Name == indexName {
		return l.isUnitStepExpr(bin.Right)
	}
	if right, ok := bin.Right.(*frontend.IdentExpr); ok && right.Name == indexName {
		return l.isUnitStepExpr(bin.Left)
	}
	return false
}

func (l *lowerer) isUnitStepExpr(expr frontend.Expr) bool {
	if num, ok := expr.(*frontend.NumberExpr); ok && num != nil {
		return num.IsUnsuffixedMagnitude(1)
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || id == nil {
		return false
	}
	info, ok := l.locals[id.Name]
	if !ok || info.Mutable {
		return false
	}
	value, ok := l.constIntLocals[id.Name]
	return ok && value == 1
}

func (l *lowerer) proofConstIntValue(expr frontend.Expr) (int64, bool) {
	if value, ok := evalConstInt64ForAllocation(expr); ok {
		return value, true
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || id == nil {
		return 0, false
	}
	info, ok := l.locals[id.Name]
	if !ok || info.Mutable {
		return 0, false
	}
	value, ok := l.constIntLocals[id.Name]
	return value, ok
}

func isZeroLiteral(expr frontend.Expr) bool {
	return lowerrangeproof.IsZeroLiteral(expr)
}

func (l *lowerer) collectionIterableProofAllowed(expr frontend.Expr) bool {
	if expr == nil {
		return false
	}
	return !l.exprHasExternalSliceProvenance(expr) && !l.exprIsInvalidSliceView(expr)
}

func isRawSliceConstructor(expr frontend.Expr) bool {
	return lowerrangeproof.IsRawSliceConstructor(expr)
}

func rawSliceElementShift(name string) int32 {
	return lowerrangeproof.RawSliceElementShift(name)
}

func (l *lowerer) exprHasExternalSliceProvenance(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		return l.externalSliceLocals[e.Name]
	case *frontend.CallExpr:
		name := e.Name
		if target, ok := semantics.ResolveBuiltinAlias(name); ok {
			name = target
		}
		if isRawSliceConstructor(&frontend.CallExpr{Name: name}) {
			return true
		}
		if isSliceCopyBuiltinName(name) {
			return false
		}
		if isBorrowOrViewBuiltinName(name) {
			return len(e.Args) == 0 || l.exprHasExternalSliceProvenance(e.Args[0])
		}
	}
	return false
}

func (l *lowerer) exprIsInvalidSliceView(expr frontend.Expr) bool {
	if staticInvalidCollectionIterable(expr) {
		return true
	}
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		return l.invalidSliceLocals[e.Name]
	case *frontend.CallExpr:
		name := e.Name
		if target, ok := semantics.ResolveBuiltinAlias(name); ok {
			name = target
		}
		if isSliceCopyBuiltinName(name) {
			return false
		}
		if isBorrowOrViewBuiltinName(name) {
			return len(e.Args) > 0 && l.exprIsInvalidSliceView(e.Args[0])
		}
	}
	return false
}

func isSliceCopyBuiltinName(name string) bool {
	return lowerrangeproof.IsSliceCopyBuiltinName(name)
}

func isBorrowOrViewBuiltinName(name string) bool {
	return lowerrangeproof.IsBorrowOrViewBuiltinName(name)
}

func simpleExprPath(expr frontend.Expr) string {
	return lowerrangeproof.SimpleExprPath(expr)
}

func whileBoundsProofID(
	indexName string,
	baseName string,
	pos frontend.Position,
) string {
	return lowerrangeproof.WhileBoundsProofID(indexName, baseName, pos)
}

func ifBoundsProofID(indexName string, baseName string, pos frontend.Position) string {
	return lowerrangeproof.IfBoundsProofID(indexName, baseName, pos)
}

func moduloBoundsProofID(
	indexName string,
	baseName string,
	pos frontend.Position,
) string {
	return lowerrangeproof.ModuloBoundsProofID(indexName, baseName, pos)
}

func rangeBoundsProofID(
	kind string,
	indexName string,
	baseName string,
	pos frontend.Position,
) string {
	return lowerrangeproof.RangeBoundsProofID(kind, indexName, baseName, pos)
}

func allocationLiteralZeroBoundsProofID(baseName string, pos frontend.Position) string {
	return rangeBoundsProofID("allocation-zero", "literal0", baseName, pos)
}

func copyLoopBoundsProofID(name string, pos frontend.Position) string {
	return lowerrangeproof.CopyLoopBoundsProofID(name, pos)
}

func forCollectionBoundsProofID(stmt *frontend.ForRangeStmt) string {
	return lowerrangeproof.ForCollectionBoundsProofID(stmt)
}

func isViewCollectionIterable(expr frontend.Expr) bool {
	return lowerrangeproof.IsViewCollectionIterable(expr)
}

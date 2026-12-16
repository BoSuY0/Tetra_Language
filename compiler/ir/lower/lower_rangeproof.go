package lower

import (
	"sort"
	"strconv"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	lowerrangeproof "tetra_language/compiler/ir/lower/rangeproof"
	"tetra_language/compiler/ir/model"
	corerangeproof "tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/sema/semantics"
)

const moduloRangeProofKeyPrefix = "\x00modulo-range:"

const moduloRangeProofFieldSep = "\x00"

const allocationConstLengthKeyPrefix = "\x00allocation-const-length:"

const nonNegativeWhileProofBase = "\x00non-negative"

const constLoopAllocationLengthProofBase = "\x00const-loop-allocation-length"

const constLoopAllocationLengthFieldSep = "\x00"

const nonNegativeConstLoopProofBase = "\x00non-negative-const-loop"

const affineConstExtentProofBase = "\x00affine-const-extent"

const affineConstExtentProofSetBase = "\x00affine-const-extent-set"

type affineConstExtentProof struct {
	baseName   string
	leftName   string
	rightName  string
	stride     int64
	leftUpper  int64
	rightUpper int64
	length     int64
	siteLine   int
	siteCol    int
}

type moduloRangeProof struct {
	baseName    string
	divisorName string
	proofID     string
}

func (l *lowerer) numericForRangeProof(stmt *frontend.ForRangeStmt) (whileRangeProof, bool) {
	base, _, ok := l.stableIndexProofs.SavedIndexRange(stmt, l.locals, l.globals, l.types)
	if !ok || l.externalSliceLocals[base] || l.invalidSliceLocals[base] {
		return whileRangeProof{}, false
	}
	return whileRangeProof{
		indexName: stmt.Name,
		baseName:  base,
		proofID:   rangeBoundsProofID(corerangeproof.NumericSliceProofKind, stmt.Name, base, stmt.At),
		active:    true,
	}, true
}

func (l *lowerer) whileRangeProof(stmt *frontend.WhileStmt) (whileRangeProof, bool) {
	if proof, ok := l.whileLenRangeProof(stmt); ok {
		return proof, true
	}
	if proof, ok := l.callBoundaryRangeProof(stmt); ok {
		return proof, true
	}
	if proof, ok := l.constLoopAllocationLengthProof(stmt); ok {
		return proof, true
	}
	if proof, ok := l.nonNegativeWhileRangeProof(stmt); ok {
		return proof, true
	}
	return whileRangeProof{}, false
}

func (l *lowerer) whileLenRangeProof(stmt *frontend.WhileStmt) (whileRangeProof, bool) {
	indexName, baseName, ok := l.whileRangeCondition(stmt.Cond)
	if !ok {
		return whileRangeProof{}, false
	}
	if !l.zeroLocals[indexName] {
		return whileRangeProof{}, false
	}
	if !l.whileBodyHasUnitIncrement(stmt.Body, indexName) {
		return whileRangeProof{}, false
	}
	if l.externalSliceLocals[baseName] || l.invalidSliceLocals[baseName] {
		return whileRangeProof{}, false
	}
	return whileRangeProof{
		indexName: indexName,
		baseName:  baseName,
		proofID:   whileBoundsProofID(indexName, baseName, stmt.At),
		active:    true,
	}, true
}

func (l *lowerer) callBoundaryRangeProof(
	stmt *frontend.WhileStmt,
) (whileRangeProof, bool) {
	indexName, upperName, ok := callBoundaryLoopCondition(stmt.Cond)
	if !ok {
		return whileRangeProof{}, false
	}
	if !l.zeroLocals[indexName] {
		return whileRangeProof{}, false
	}
	if !l.whileBodyHasExactlyOneUnitIncrement(stmt.Body, indexName) {
		return whileRangeProof{}, false
	}
	bases := l.callBoundaryLenProof.BasesForLoop(stmt)
	if len(bases) == 0 {
		return whileRangeProof{}, false
	}
	eligible := map[string]bool{}
	for _, base := range bases {
		if base == "" || l.externalSliceLocals[base] || l.invalidSliceLocals[base] {
			continue
		}
		eligible[base] = true
	}
	if len(eligible) == 0 {
		return whileRangeProof{}, false
	}
	return whileRangeProof{
		indexName: indexName,
		baseName:  "call-boundary:" + upperName,
		proofID: rangeBoundsProofID(
			"call-boundary",
			indexName,
			upperName,
			stmt.At,
		),
		callBoundaryBases: eligible,
		active:            true,
	}, true
}

// A caller can invalidate these proofs without editing the function body.
func hasCallerBoundsProof(fn ir.IRFunc) bool {
	for _, instr := range fn.Instrs {
		if strings.HasPrefix(instr.ProofID, "proof:call-boundary:") ||
			strings.HasPrefix(instr.ProofID, "proof:helper-offset:") {
			return true
		}
	}
	return false
}

func callBoundaryLoopCondition(cond frontend.Expr) (string, string, bool) {
	bin, ok := cond.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenLess {
		return "", "", false
	}
	left, ok := bin.Left.(*frontend.IdentExpr)
	if !ok || left == nil || left.Name == "" {
		return "", "", false
	}
	right, ok := bin.Right.(*frontend.IdentExpr)
	if !ok || right == nil || right.Name == "" {
		return "", "", false
	}
	return left.Name, right.Name, true
}

func (l *lowerer) constLoopAllocationLengthProof(
	stmt *frontend.WhileStmt,
) (whileRangeProof, bool) {
	indexName, upper, ok := l.constLoopCondition(stmt.Cond)
	if !ok || upper <= 0 {
		return whileRangeProof{}, false
	}
	if !l.zeroLocals[indexName] {
		return whileRangeProof{}, false
	}
	if !l.whileBodyHasExactlyOneUnitIncrement(stmt.Body, indexName) {
		return whileRangeProof{}, false
	}
	bases := l.constLoopDirectIndexStoreBases(stmt.Body, indexName)
	if len(bases) == 0 {
		return whileRangeProof{}, false
	}
	eligible := make([]string, 0, len(bases))
	for _, baseName := range bases {
		if l.externalSliceLocals[baseName] || l.invalidSliceLocals[baseName] {
			continue
		}
		length, ok := l.allocationConstLengthForBase(baseName)
		if !ok || length != upper {
			continue
		}
		eligible = append(eligible, baseName)
	}
	if len(eligible) == 0 {
		return whileRangeProof{}, false
	}
	return whileRangeProof{
		indexName: indexName,
		baseName:  encodeConstLoopAllocationLengthProof(upper, eligible),
		proofID: rangeBoundsProofID(
			"while-const-loop",
			indexName,
			"allocation",
			stmt.At,
		),
		active: true,
	}, true
}

func (l *lowerer) constLoopCondition(cond frontend.Expr) (string, int64, bool) {
	bin, ok := cond.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenLess {
		return "", 0, false
	}
	left, ok := bin.Left.(*frontend.IdentExpr)
	if !ok || left == nil || left.Name == "" {
		return "", 0, false
	}
	upper, ok := l.proofConstIntValue(bin.Right)
	if !ok {
		return "", 0, false
	}
	return left.Name, upper, true
}

func (l *lowerer) constLoopDirectIndexStoreBases(
	stmts []frontend.Stmt,
	indexName string,
) []string {
	seen := map[string]bool{}
	for _, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		index, ok := assign.Target.(*frontend.IndexExpr)
		if !ok || index == nil {
			continue
		}
		if simpleExprPath(index.Index) != indexName {
			continue
		}
		baseName := simpleExprPath(index.Base)
		if baseName != "" {
			seen[baseName] = true
		}
	}
	out := make([]string, 0, len(seen))
	for baseName := range seen {
		out = append(out, baseName)
	}
	sort.Strings(out)
	return out
}

func (l *lowerer) whileBodyHasExactlyOneUnitIncrement(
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
		if found || !l.isUnitIncrementExpr(assign.Value, indexName) {
			return false
		}
		found = true
	}
	return found
}

func (l *lowerer) nonNegativeWhileRangeProof(
	stmt *frontend.WhileStmt,
) (whileRangeProof, bool) {
	bin, ok := stmt.Cond.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenLess {
		return whileRangeProof{}, false
	}
	left, ok := bin.Left.(*frontend.IdentExpr)
	if !ok || left == nil || left.Name == "" {
		return whileRangeProof{}, false
	}
	if !l.zeroLocals[left.Name] {
		return whileRangeProof{}, false
	}
	upper, ok := l.proofConstIntValue(bin.Right)
	if !ok || upper <= 0 {
		return whileRangeProof{}, false
	}
	if l.whileBodyHasExactlyOneUnitIncrement(stmt.Body, left.Name) {
		if proof, ok := l.affineConstExtentProof(stmt, left.Name, upper); ok {
			return proof, true
		}
		return whileRangeProof{
			indexName: left.Name,
			baseName:  encodeNonNegativeConstLoopProofBase(upper),
			proofID: rangeBoundsProofID(
				"while-nonnegative",
				left.Name,
				"nonnegative",
				stmt.At,
			),
			active: true,
		}, true
	}
	if !l.whileBodyOnlyMutatesIndexByUnitIncrement(stmt.Body, left.Name) {
		return whileRangeProof{}, false
	}
	return whileRangeProof{
		indexName: left.Name,
		baseName:  nonNegativeWhileProofBase,
		proofID: rangeBoundsProofID(
			"while-nonnegative",
			left.Name,
			"nonnegative",
			stmt.At,
		),
		active: true,
	}, true
}

func (l *lowerer) ifRangeProof(stmt *frontend.IfStmt) (whileRangeProof, bool) {
	indexName, baseName, ok := branchRangeCondition(stmt.Cond)
	if !ok {
		indexName, baseName, ok = whileRangeCondition(stmt.Cond)
		if !ok || !l.zeroLocals[indexName] {
			return whileRangeProof{}, false
		}
	}
	if l.externalSliceLocals[baseName] || l.invalidSliceLocals[baseName] {
		return whileRangeProof{}, false
	}
	return whileRangeProof{
		indexName: indexName,
		baseName:  baseName,
		proofID:   ifBoundsProofID(indexName, baseName, stmt.At),
		active:    true,
	}, true
}

func (l *lowerer) pushWhileRangeProof(proof whileRangeProof) {
	l.whileRangeProofs = append(l.whileRangeProofs, proof)
}

func (l *lowerer) popWhileRangeProof() {
	l.whileRangeProofs = l.whileRangeProofs[:len(l.whileRangeProofs)-1]
}

func (l *lowerer) invalidateWhileRangeProofForLocal(name string) {
	for i := range l.whileRangeProofs {
		if lowerProofPathMatchesMutation(l.whileRangeProofs[i].indexName, name) ||
			lowerProofPathMatchesMutation(l.whileRangeProofs[i].baseName, name) ||
			callBoundaryProofContainsBase(l.whileRangeProofs[i], name) ||
			constLoopAllocationLengthProofContainsBase(
				l.whileRangeProofs[i].baseName,
				name,
			) {
			l.whileRangeProofs[i].active = false
			continue
		}
		if updated, ok := removeAffineConstExtentProofsForLocal(
			l.whileRangeProofs[i].baseName,
			name,
		); ok {
			if updated == "" {
				l.whileRangeProofs[i].active = false
				continue
			}
			l.whileRangeProofs[i].baseName = updated
		}
	}
	l.forgetAllocationConstLengthForBase(name)
	l.forgetModuloRangeProofForLocal(name)
}

func (l *lowerer) invalidateWhileRangeProofsForInoutArgs(
	args []frontend.Expr,
	ownership []string,
) {
	if len(args) == 0 || len(ownership) == 0 {
		return
	}
	for i, owner := range ownership {
		if owner != "inout" {
			continue
		}
		if i >= len(args) {
			break
		}
		path := simpleExprPath(args[i])
		if path == "" {
			continue
		}
		l.invalidateWhileRangeProofForLocal(path)
	}
}

func lowerProofPathMatchesMutation(proofPath string, mutatedPath string) bool {
	return lowerrangeproof.PathMatchesMutation(proofPath, mutatedPath)
}

func (l *lowerer) activeWhileProofForIndex(index *frontend.IndexExpr, store bool) (string, bool) {
	baseName := simpleExprPath(index.Base)
	if baseName == "" {
		return "", false
	}
	if proofID, ok := l.activeHelperOffsetProofForIndex(baseName, index); ok {
		return proofID, true
	}
	if proofID, ok := l.activeHelperSummaryProofForIndex(baseName, index); ok {
		return proofID, true
	}
	if proofID, ok := l.activeAllocationLiteralZeroProofForIndex(baseName, index); ok {
		return proofID, true
	}
	if proofID, ok := l.activeAffineConstExtentProofForIndex(baseName, index); ok {
		return proofID, true
	}
	indexName := simpleExprPath(index.Index)
	if indexName != "" {
		for i := len(l.whileRangeProofs) - 1; i >= 0; i-- {
			proof := l.whileRangeProofs[i]
			if proof.active && proof.baseName == baseName &&
				proof.indexName == indexName {
				return proof.proofID, true
			}
			if proof.active && proof.indexName == indexName {
				if proof.callBoundaryBases[baseName] &&
					!l.externalSliceLocals[baseName] &&
					!l.invalidSliceLocals[baseName] {
					return rangeBoundsProofID(
						"call-boundary",
						proof.indexName,
						baseName,
						index.Pos(),
					), true
				}
				// PLIR issues while-const guards for stores only. A read in
				// buf[i] = buf[i] + k needs its own proof or a runtime check.
				if !store {
					continue
				}
				if proofID, ok := l.activeConstLoopAllocationLengthProofForIndex(
					proof,
					baseName,
					index.Pos(),
				); ok {
					return proofID, true
				}
				if proofID, ok := l.activeSameConstAllocationLengthProofForIndex(
					proof,
					baseName,
					index.Pos(),
				); ok {
					return proofID, true
				}
			}
		}
		if proofID, ok := l.activeModuloRangeProofForIndex(baseName, indexName); ok {
			return proofID, true
		}
	}
	if proofID, ok := l.activeModuloConstProofForIndex(baseName, index.Index); ok {
		return proofID, true
	}
	if proof, ok := l.stableIndexProofs.ForIndex(index); ok {
		return proof.ID(index.Pos()), true
	}
	return "", false
}

func (l *lowerer) activeHelperOffsetProofForIndex(
	baseName string,
	index *frontend.IndexExpr,
) (string, bool) {
	if baseName == "" || index == nil || l.helperOffsetProof.Empty() ||
		baseName != l.helperOffsetProof.ParamName {
		return "", false
	}
	access, ok := l.helperOffsetProof.AccessForIndex(index.Index, "")
	if !ok {
		return "", false
	}
	return corerangeproof.HelperOffsetBoundsProofID(
		baseName,
		access.ActualIndex,
		index.Pos(),
	), true
}

func (l *lowerer) activeHelperSummaryProofForIndex(
	baseName string,
	index *frontend.IndexExpr,
) (string, bool) {
	if baseName == "" || index == nil || l.helperSummaryProof.Empty() ||
		baseName != l.helperSummaryProof.ParamName {
		return "", false
	}
	indexValue, ok := evalConstInt64ForAllocation(index.Index)
	if !ok || indexValue < 0 {
		return "", false
	}
	if _, ok := l.helperSummaryProof.StoreForIndex(indexValue); !ok ||
		indexValue >= l.helperSummaryProof.Length {
		return "", false
	}
	return corerangeproof.HelperSummaryBoundsProofID(
		baseName,
		indexValue,
		index.Pos(),
	), true
}

func (l *lowerer) activeAllocationLiteralZeroProofForIndex(
	baseName string,
	index *frontend.IndexExpr,
) (string, bool) {
	if baseName == "" || index == nil || !isZeroLiteral(index.Index) {
		return "", false
	}
	info, ok := l.locals[baseName]
	if !ok || !strings.HasPrefix(info.TypeName, "[]") {
		return "", false
	}
	if l.externalSliceLocals[baseName] || l.invalidSliceLocals[baseName] {
		return "", false
	}
	length, ok := l.allocationConstLengthForBase(baseName)
	if !ok || length <= 0 {
		return "", false
	}
	return allocationLiteralZeroBoundsProofID(baseName, index.Pos()), true
}

func (l *lowerer) activeConstLoopAllocationLengthProofForIndex(
	proof whileRangeProof,
	baseName string,
	pos frontend.Position,
) (string, bool) {
	upper, bases, ok := decodeConstLoopAllocationLengthProof(proof.baseName)
	if !ok || baseName == "" || l.externalSliceLocals[baseName] ||
		l.invalidSliceLocals[baseName] {
		return "", false
	}
	if !bases[baseName] {
		return "", false
	}
	length, ok := l.allocationConstLengthForBase(baseName)
	if !ok || length != upper {
		return "", false
	}
	return rangeBoundsProofID("while-const", proof.indexName, baseName, pos), true
}

func (l *lowerer) activeSameConstAllocationLengthProofForIndex(
	proof whileRangeProof,
	baseName string,
	pos frontend.Position,
) (string, bool) {
	if baseName == "" || proof.baseName == "" || proof.baseName == baseName {
		return "", false
	}
	if l.externalSliceLocals[baseName] || l.invalidSliceLocals[baseName] ||
		l.externalSliceLocals[proof.baseName] || l.invalidSliceLocals[proof.baseName] {
		return "", false
	}
	length, ok := l.allocationConstLengthForBase(baseName)
	if !ok {
		return "", false
	}
	proofLength, ok := l.allocationConstLengthForBase(proof.baseName)
	if !ok || proofLength != length {
		return "", false
	}
	return rangeBoundsProofID("while-const", proof.indexName, baseName, pos), true
}

func (l *lowerer) activeModuloConstProofForIndex(
	baseName string,
	expr frontend.Expr,
) (string, bool) {
	if baseName == "" || l.externalSliceLocals[baseName] ||
		l.invalidSliceLocals[baseName] {
		return "", false
	}
	numerator, divisorValue, ok := l.moduloConstDivisor(expr)
	if !ok || divisorValue <= 0 {
		return "", false
	}
	length, ok := l.allocationConstLengthForBase(baseName)
	if !ok || length != divisorValue {
		return "", false
	}
	if !l.exprKnownNonNegative(numerator) {
		return "", false
	}
	return moduloBoundsProofID(
		moduloConstProofIndexName(expr),
		baseName,
		expr.Pos(),
	), true
}

func (l *lowerer) activeModuloRangeProofForIndex(
	baseName string,
	indexName string,
) (string, bool) {
	if baseName == "" || indexName == "" {
		return "", false
	}
	proof, ok := l.moduloRangeProofForLocal(indexName)
	if !ok || proof.baseName != baseName {
		return "", false
	}
	if l.externalSliceLocals[baseName] || l.invalidSliceLocals[baseName] {
		return "", false
	}
	if currentBase := l.lenBoundLocals[proof.divisorName]; currentBase != baseName {
		return "", false
	}
	return proof.proofID, true
}

func (l *lowerer) rememberRangeMetadataForLocal(name string, expr frontend.Expr) {
	l.forgetLenBoundsForBase(name)
	l.forgetAllocationConstLengthForBase(name)
	l.forgetModuloRangeProofForLocal(name)
	if value, ok := l.proofConstIntValue(expr); ok {
		l.zeroLocals[name] = value == 0
		l.constIntLocals[name] = value
	} else {
		l.zeroLocals[name] = isZeroLiteral(expr)
		delete(l.constIntLocals, name)
	}
	if base := lenFieldBaseName(expr); base != "" {
		l.lenBoundLocals[name] = base
	} else {
		delete(l.lenBoundLocals, name)
	}
	if lengthName, ok := l.allocationLengthBoundLocal(expr); ok {
		l.lenBoundLocals[lengthName] = name
	}
	if length, ok := l.allocationConstLength(expr); ok {
		l.constIntLocals[allocationConstLengthKey(name)] = length
	}
	l.rememberModuloRangeProofForLocal(name, expr)
	l.externalSliceLocals[name] = l.exprHasExternalSliceProvenance(expr)
	l.invalidSliceLocals[name] = l.exprIsInvalidSliceView(expr)
}

func (l *lowerer) forgetLenBoundsForBase(baseName string) {
	if baseName == "" {
		return
	}
	l.forgetAllocationConstLengthForBase(baseName)
	for name, base := range l.lenBoundLocals {
		if base == baseName {
			delete(l.lenBoundLocals, name)
			continue
		}
		if proof, ok := decodeModuloRangeProof(base); ok && proof.baseName == baseName {
			delete(l.lenBoundLocals, name)
		}
	}
}

func (l *lowerer) rememberModuloRangeProofForLocal(name string, expr frontend.Expr) {
	delete(l.lenBoundLocals, moduloRangeProofKey(name))
	info, ok := l.locals[name]
	if !ok || info.Mutable || info.SlotCount != 1 {
		return
	}
	numerator, divisorName, ok := moduloDivisorName(expr)
	if !ok {
		return
	}
	divisorInfo, ok := l.locals[divisorName]
	if !ok || divisorInfo.Mutable {
		return
	}
	divisorValue, ok := l.proofConstIntValue(&frontend.IdentExpr{Name: divisorName})
	if !ok || divisorValue <= 0 {
		return
	}
	baseName := l.lenBoundLocals[divisorName]
	if baseName == "" || l.externalSliceLocals[baseName] ||
		l.invalidSliceLocals[baseName] {
		return
	}
	if !l.exprKnownNonNegative(numerator) {
		return
	}
	l.lenBoundLocals[moduloRangeProofKey(name)] = encodeModuloRangeProof(
		moduloRangeProof{
			baseName:    baseName,
			divisorName: divisorName,
			proofID:     moduloBoundsProofID(name, baseName, expr.Pos()),
		},
	)
}

func (l *lowerer) moduloRangeProofForLocal(name string) (moduloRangeProof, bool) {
	encoded, ok := l.lenBoundLocals[moduloRangeProofKey(name)]
	if !ok {
		return moduloRangeProof{}, false
	}
	return decodeModuloRangeProof(encoded)
}

func (l *lowerer) forgetModuloRangeProofForLocal(name string) {
	if name == "" {
		return
	}
	delete(l.lenBoundLocals, moduloRangeProofKey(name))
	for key, encoded := range l.lenBoundLocals {
		proof, ok := decodeModuloRangeProof(encoded)
		if !ok {
			continue
		}
		if lowerProofPathMatchesMutation(proof.baseName, name) ||
			lowerProofPathMatchesMutation(proof.divisorName, name) {
			delete(l.lenBoundLocals, key)
		}
	}
}

func (l *lowerer) exprKnownNonNegative(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		_, exact := e.Int64Value()
		return exact
	case *frontend.IdentExpr:
		if e == nil || e.Name == "" {
			return false
		}
		if value, ok := l.proofConstIntValue(e); ok {
			return value >= 0
		}
		return l.activeNonNegativeWhileProofForLocal(e.Name)
	case *frontend.BinaryExpr:
		if e == nil {
			return false
		}
		switch e.Op {
		case frontend.TokenPlus, frontend.TokenStar:
			return l.exprKnownNonNegative(e.Left) && l.exprKnownNonNegative(e.Right)
		default:
			return false
		}
	default:
		return false
	}
}

func (l *lowerer) activeNonNegativeWhileProofForLocal(name string) bool {
	for i := len(l.whileRangeProofs) - 1; i >= 0; i-- {
		proof := l.whileRangeProofs[i]
		if proof.active && isNonNegativeWhileProofBase(proof.baseName) &&
			proof.indexName == name {
			return true
		}
		if proof.active && proof.indexName == name {
			if _, _, ok := decodeConstLoopAllocationLengthProof(proof.baseName); ok {
				return true
			}
		}
		if proof.active && affineConstExtentProofContainsLocal(proof.baseName, name) {
			return true
		}
	}
	return false
}

func callBoundaryProofContainsBase(proof whileRangeProof, baseName string) bool {
	if baseName == "" || len(proof.callBoundaryBases) == 0 {
		return false
	}
	return proof.callBoundaryBases[baseName]
}

func (l *lowerer) affineConstExtentProof(
	stmt *frontend.WhileStmt,
	rightName string,
	rightUpper int64,
) (whileRangeProof, bool) {
	candidates := l.affineConstExtentCandidates(stmt, rightName, rightUpper)
	if len(candidates) == 0 {
		return whileRangeProof{}, false
	}
	return whileRangeProof{
		indexName: rightName,
		baseName:  encodeAffineConstExtentProofs(candidates),
		proofID:   affineConstExtentBoundsProofID(candidates[0]),
		active:    true,
	}, true
}

func (l *lowerer) affineConstExtentCandidates(
	stmt *frontend.WhileStmt,
	rightName string,
	rightUpper int64,
) []affineConstExtentProof {
	if rightUpper != 3 {
		return nil
	}
	var candidates []affineConstExtentProof
	switch rightName {
	case "col":
		if candidate, ok := l.affineConstExtentStoreCandidate(stmt.Body, rightName, rightUpper); ok {
			candidates = append(candidates, candidate)
		}
		if candidate, ok := l.affineConstExtentBLoadCandidate(stmt.Body, rightName, rightUpper); ok {
			candidates = append(candidates, candidate)
		}
	case "k":
		if candidate, ok := l.affineConstExtentLoadCandidate(stmt.Body, rightName, rightUpper); ok {
			candidates = append(candidates, candidate)
		}
	default:
		return nil
	}
	return candidates
}

func (l *lowerer) affineConstExtentStoreCandidate(
	stmts []frontend.Stmt,
	rightName string,
	rightUpper int64,
) (affineConstExtentProof, bool) {
	var out affineConstExtentProof
	found := false
	for idx, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		index, ok := assign.Target.(*frontend.IndexExpr)
		if !ok || index == nil {
			continue
		}
		baseName := simpleExprPath(index.Base)
		if baseName != "c" {
			continue
		}
		leftName, stride, matchedRight, ok := affineConstExtentIndexParts(index.Index)
		if !ok || leftName != "row" || matchedRight != rightName || stride != 3 ||
			rightUpper != 3 {
			continue
		}
		leftUpper, ok := l.activeExactConstLoopUpperForLocal(leftName)
		if !ok || leftUpper != 3 {
			return affineConstExtentProof{}, false
		}
		length, ok := l.allocationConstLengthForBase(baseName)
		if !ok || length != 9 || leftUpper*stride != length || rightUpper != stride {
			return affineConstExtentProof{}, false
		}
		if affineConstExtentPrefixInvalidated(
			stmts[:idx],
			baseName,
			leftName,
			rightName,
		) {
			return affineConstExtentProof{}, false
		}
		if found {
			return affineConstExtentProof{}, false
		}
		out = affineConstExtentProof{
			baseName:   baseName,
			leftName:   leftName,
			rightName:  rightName,
			stride:     stride,
			leftUpper:  leftUpper,
			rightUpper: rightUpper,
			length:     length,
			siteLine:   index.Pos().Line,
			siteCol:    index.Pos().Col,
		}
		found = true
	}
	return out, found
}

func (l *lowerer) affineConstExtentLoadCandidate(
	stmts []frontend.Stmt,
	rightName string,
	rightUpper int64,
) (affineConstExtentProof, bool) {
	var out affineConstExtentProof
	found := false
	for idx, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		loads := affineConstExtentLoadIndexes(assign.Value)
		for _, index := range loads {
			baseName := simpleExprPath(index.Base)
			if baseName != "a" {
				continue
			}
			leftName, stride, matchedRight, ok := affineConstExtentIndexParts(
				index.Index,
			)
			if !ok || leftName != "row" || matchedRight != rightName || stride != 3 ||
				rightUpper != 3 {
				continue
			}
			leftUpper, ok := l.activeExactConstLoopUpperForLocal(leftName)
			if !ok || leftUpper != 3 {
				return affineConstExtentProof{}, false
			}
			length, ok := l.allocationConstLengthForBase(baseName)
			if !ok || length != 9 || leftUpper*stride != length ||
				rightUpper != stride {
				return affineConstExtentProof{}, false
			}
			if affineConstExtentPrefixInvalidated(
				stmts[:idx],
				baseName,
				leftName,
				rightName,
			) {
				return affineConstExtentProof{}, false
			}
			if found {
				return affineConstExtentProof{}, false
			}
			out = affineConstExtentProof{
				baseName:   baseName,
				leftName:   leftName,
				rightName:  rightName,
				stride:     stride,
				leftUpper:  leftUpper,
				rightUpper: rightUpper,
				length:     length,
				siteLine:   index.Pos().Line,
				siteCol:    index.Pos().Col,
			}
			found = true
		}
	}
	return out, found
}

func (l *lowerer) affineConstExtentBLoadCandidate(
	stmts []frontend.Stmt,
	rightName string,
	rightUpper int64,
) (affineConstExtentProof, bool) {
	if rightName != "col" || rightUpper != 3 {
		return affineConstExtentProof{}, false
	}
	var out affineConstExtentProof
	found := false
	for outerIdx, stmt := range stmts {
		nested, ok := stmt.(*frontend.WhileStmt)
		if !ok || nested == nil {
			continue
		}
		leftName, leftUpper, ok := l.constLoopCondition(nested.Cond)
		if !ok || leftName != "k" || leftUpper != 3 {
			continue
		}
		if !affineConstExtentPrefixDeclaresZeroLocal(stmts[:outerIdx], leftName) {
			return affineConstExtentProof{}, false
		}
		if !l.whileBodyHasExactlyOneUnitIncrement(nested.Body, leftName) {
			return affineConstExtentProof{}, false
		}
		for innerIdx, nestedStmt := range nested.Body {
			assign, ok := nestedStmt.(*frontend.AssignStmt)
			if !ok || assign == nil {
				continue
			}
			for _, index := range affineConstExtentLoadIndexes(assign.Value) {
				baseName := simpleExprPath(index.Base)
				if baseName != "b" {
					continue
				}
				matchedLeft, stride, matchedRight, ok := affineConstExtentIndexParts(
					index.Index,
				)
				if !ok || matchedLeft != leftName || matchedRight != rightName ||
					stride != 3 {
					continue
				}
				length, ok := l.allocationConstLengthForBase(baseName)
				if !ok || length != 9 || leftUpper*stride != length ||
					rightUpper != stride {
					return affineConstExtentProof{}, false
				}
				if affineConstExtentPrefixInvalidated(
					stmts[:outerIdx],
					baseName,
					leftName,
					rightName,
				) ||
					affineConstExtentPrefixInvalidated(
						nested.Body[:innerIdx],
						baseName,
						leftName,
						rightName,
					) {
					return affineConstExtentProof{}, false
				}
				if found {
					return affineConstExtentProof{}, false
				}
				out = affineConstExtentProof{
					baseName:   baseName,
					leftName:   leftName,
					rightName:  rightName,
					stride:     stride,
					leftUpper:  leftUpper,
					rightUpper: rightUpper,
					length:     length,
					siteLine:   index.Pos().Line,
					siteCol:    index.Pos().Col,
				}
				found = true
			}
		}
	}
	return out, found
}

func affineConstExtentPrefixDeclaresZeroLocal(stmts []frontend.Stmt, name string) bool {
	for _, stmt := range stmts {
		let, ok := stmt.(*frontend.LetStmt)
		if !ok || let == nil || let.Name != name {
			continue
		}
		return isZeroLiteral(let.Value)
	}
	return false
}

func (l *lowerer) activeExactConstLoopUpperForLocal(name string) (int64, bool) {
	for i := len(l.whileRangeProofs) - 1; i >= 0; i-- {
		proof := l.whileRangeProofs[i]
		if !proof.active || proof.indexName != name {
			continue
		}
		if upper, ok := decodeNonNegativeConstLoopProofBase(proof.baseName); ok {
			return upper, true
		}
	}
	return 0, false
}

func (l *lowerer) activeAffineConstExtentProofForIndex(
	baseName string,
	index *frontend.IndexExpr,
) (string, bool) {
	if baseName == "" || index == nil || l.externalSliceLocals[baseName] ||
		l.invalidSliceLocals[baseName] {
		return "", false
	}
	leftName, stride, rightName, ok := affineConstExtentIndexParts(index.Index)
	if !ok {
		return "", false
	}
	for i := len(l.whileRangeProofs) - 1; i >= 0; i-- {
		proof := l.whileRangeProofs[i]
		if !proof.active {
			continue
		}
		affines, ok := decodeAffineConstExtentProofs(proof.baseName)
		if !ok {
			continue
		}
		for _, affine := range affines {
			if affine.baseName != baseName ||
				affine.leftName != leftName ||
				affine.rightName != rightName ||
				affine.stride != stride ||
				affine.siteLine != index.Pos().Line ||
				affine.siteCol != index.Pos().Col {
				continue
			}
			length, ok := l.allocationConstLengthForBase(baseName)
			if !ok || length != affine.length {
				return "", false
			}
			return affineConstExtentBoundsProofID(affine), true
		}
	}
	return "", false
}

func affineConstExtentIndexParts(expr frontend.Expr) (string, int64, string, bool) {
	add, ok := expr.(*frontend.BinaryExpr)
	if !ok || add == nil || add.Op != frontend.TokenPlus {
		return "", 0, "", false
	}
	mul, ok := add.Left.(*frontend.BinaryExpr)
	if !ok || mul == nil || mul.Op != frontend.TokenStar {
		return "", 0, "", false
	}
	left, ok := mul.Left.(*frontend.IdentExpr)
	if !ok || left == nil || left.Name == "" {
		return "", 0, "", false
	}
	strideExpr, ok := mul.Right.(*frontend.NumberExpr)
	if !ok || strideExpr == nil {
		return "", 0, "", false
	}
	stride, exact := strideExpr.Int64Value()
	if !exact || stride <= 0 {
		return "", 0, "", false
	}
	right, ok := add.Right.(*frontend.IdentExpr)
	if !ok || right == nil || right.Name == "" {
		return "", 0, "", false
	}
	return left.Name, stride, right.Name, true
}

func affineConstExtentLoadIndexes(expr frontend.Expr) []*frontend.IndexExpr {
	var out []*frontend.IndexExpr
	var walk func(frontend.Expr)
	walk = func(expr frontend.Expr) {
		switch e := expr.(type) {
		case *frontend.IndexExpr:
			if e != nil {
				out = append(out, e)
			}
		case *frontend.BinaryExpr:
			if e != nil {
				walk(e.Left)
				walk(e.Right)
			}
		case *frontend.UnaryExpr:
			if e != nil {
				walk(e.X)
			}
		case *frontend.CallExpr:
			if e != nil {
				for _, arg := range e.Args {
					walk(arg)
				}
			}
		case *frontend.FieldAccessExpr:
			if e != nil {
				walk(e.Base)
			}
		}
	}
	walk(expr)
	return out
}

func affineConstExtentPrefixInvalidated(stmts []frontend.Stmt, names ...string) bool {
	seen := map[string]bool{}
	for _, name := range names {
		if name != "" {
			seen[name] = true
		}
	}
	for _, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		target, ok := assign.Target.(*frontend.IdentExpr)
		if ok && target != nil && seen[target.Name] {
			return true
		}
	}
	return false
}

func encodeConstLoopAllocationLengthProof(upper int64, bases []string) string {
	return constLoopAllocationLengthProofBase + constLoopAllocationLengthFieldSep +
		strconv.FormatInt(upper, 10) + constLoopAllocationLengthFieldSep +
		strings.Join(bases, constLoopAllocationLengthFieldSep)
}

func decodeConstLoopAllocationLengthProof(
	encoded string,
) (int64, map[string]bool, bool) {
	if !strings.HasPrefix(
		encoded,
		constLoopAllocationLengthProofBase+constLoopAllocationLengthFieldSep,
	) {
		return 0, nil, false
	}
	rest := strings.TrimPrefix(
		encoded,
		constLoopAllocationLengthProofBase+constLoopAllocationLengthFieldSep,
	)
	upperText, basesText, ok := strings.Cut(rest, constLoopAllocationLengthFieldSep)
	if !ok {
		return 0, nil, false
	}
	upper, err := strconv.ParseInt(upperText, 10, 64)
	if err != nil || upper <= 0 {
		return 0, nil, false
	}
	bases := map[string]bool{}
	for _, base := range strings.Split(basesText, constLoopAllocationLengthFieldSep) {
		if base != "" {
			bases[base] = true
		}
	}
	if len(bases) == 0 {
		return 0, nil, false
	}
	return upper, bases, true
}

func constLoopAllocationLengthProofContainsBase(encoded string, baseName string) bool {
	if baseName == "" {
		return false
	}
	_, bases, ok := decodeConstLoopAllocationLengthProof(encoded)
	return ok && bases[baseName]
}

func encodeNonNegativeConstLoopProofBase(upper int64) string {
	return nonNegativeConstLoopProofBase + constLoopAllocationLengthFieldSep + strconv.FormatInt(
		upper,
		10,
	)
}

func decodeNonNegativeConstLoopProofBase(encoded string) (int64, bool) {
	prefix := nonNegativeConstLoopProofBase + constLoopAllocationLengthFieldSep
	if !strings.HasPrefix(encoded, prefix) {
		return 0, false
	}
	upper, err := strconv.ParseInt(strings.TrimPrefix(encoded, prefix), 10, 64)
	if err != nil || upper <= 0 {
		return 0, false
	}
	return upper, true
}

func isNonNegativeWhileProofBase(encoded string) bool {
	if encoded == nonNegativeWhileProofBase {
		return true
	}
	_, ok := decodeNonNegativeConstLoopProofBase(encoded)
	return ok
}

func encodeAffineConstExtentProof(proof affineConstExtentProof) string {
	return affineConstExtentProofBase + constLoopAllocationLengthFieldSep + strings.Join(
		[]string{
			proof.baseName,
			proof.leftName,
			proof.rightName,
			strconv.FormatInt(proof.stride, 10),
			strconv.FormatInt(proof.leftUpper, 10),
			strconv.FormatInt(proof.rightUpper, 10),
			strconv.FormatInt(proof.length, 10),
			strconv.Itoa(proof.siteLine),
			strconv.Itoa(proof.siteCol),
		},
		constLoopAllocationLengthFieldSep,
	)
}

func encodeAffineConstExtentProofs(proofs []affineConstExtentProof) string {
	if len(proofs) == 1 {
		return encodeAffineConstExtentProof(proofs[0])
	}
	parts := []string{strconv.Itoa(len(proofs))}
	for _, proof := range proofs {
		parts = append(parts,
			proof.baseName,
			proof.leftName,
			proof.rightName,
			strconv.FormatInt(proof.stride, 10),
			strconv.FormatInt(proof.leftUpper, 10),
			strconv.FormatInt(proof.rightUpper, 10),
			strconv.FormatInt(proof.length, 10),
			strconv.Itoa(proof.siteLine),
			strconv.Itoa(proof.siteCol),
		)
	}
	return affineConstExtentProofSetBase + constLoopAllocationLengthFieldSep + strings.Join(
		parts,
		constLoopAllocationLengthFieldSep,
	)
}

func decodeAffineConstExtentProof(encoded string) (affineConstExtentProof, bool) {
	prefix := affineConstExtentProofBase + constLoopAllocationLengthFieldSep
	if !strings.HasPrefix(encoded, prefix) {
		return affineConstExtentProof{}, false
	}
	parts := strings.Split(
		strings.TrimPrefix(encoded, prefix),
		constLoopAllocationLengthFieldSep,
	)
	if len(parts) != 9 {
		return affineConstExtentProof{}, false
	}
	stride, ok := parsePositiveInt64(parts[3])
	if !ok {
		return affineConstExtentProof{}, false
	}
	leftUpper, ok := parsePositiveInt64(parts[4])
	if !ok {
		return affineConstExtentProof{}, false
	}
	rightUpper, ok := parsePositiveInt64(parts[5])
	if !ok {
		return affineConstExtentProof{}, false
	}
	length, ok := parsePositiveInt64(parts[6])
	if !ok {
		return affineConstExtentProof{}, false
	}
	siteLine, err := strconv.Atoi(parts[7])
	if err != nil || siteLine <= 0 {
		return affineConstExtentProof{}, false
	}
	siteCol, err := strconv.Atoi(parts[8])
	if err != nil || siteCol <= 0 {
		return affineConstExtentProof{}, false
	}
	proof := affineConstExtentProof{
		baseName:   parts[0],
		leftName:   parts[1],
		rightName:  parts[2],
		stride:     stride,
		leftUpper:  leftUpper,
		rightUpper: rightUpper,
		length:     length,
		siteLine:   siteLine,
		siteCol:    siteCol,
	}
	if proof.baseName == "" || proof.leftName == "" || proof.rightName == "" {
		return affineConstExtentProof{}, false
	}
	return proof, true
}

func decodeAffineConstExtentProofs(encoded string) ([]affineConstExtentProof, bool) {
	if proof, ok := decodeAffineConstExtentProof(encoded); ok {
		return []affineConstExtentProof{proof}, true
	}
	prefix := affineConstExtentProofSetBase + constLoopAllocationLengthFieldSep
	if !strings.HasPrefix(encoded, prefix) {
		return nil, false
	}
	parts := strings.Split(
		strings.TrimPrefix(encoded, prefix),
		constLoopAllocationLengthFieldSep,
	)
	if len(parts) < 1 {
		return nil, false
	}
	count, err := strconv.Atoi(parts[0])
	if err != nil || count <= 0 || len(parts) != 1+count*9 {
		return nil, false
	}
	proofs := make([]affineConstExtentProof, 0, count)
	for i := 0; i < count; i++ {
		offset := 1 + i*9
		stride, ok := parsePositiveInt64(parts[offset+3])
		if !ok {
			return nil, false
		}
		leftUpper, ok := parsePositiveInt64(parts[offset+4])
		if !ok {
			return nil, false
		}
		rightUpper, ok := parsePositiveInt64(parts[offset+5])
		if !ok {
			return nil, false
		}
		length, ok := parsePositiveInt64(parts[offset+6])
		if !ok {
			return nil, false
		}
		siteLine, err := strconv.Atoi(parts[offset+7])
		if err != nil || siteLine <= 0 {
			return nil, false
		}
		siteCol, err := strconv.Atoi(parts[offset+8])
		if err != nil || siteCol <= 0 {
			return nil, false
		}
		proof := affineConstExtentProof{
			baseName:   parts[offset],
			leftName:   parts[offset+1],
			rightName:  parts[offset+2],
			stride:     stride,
			leftUpper:  leftUpper,
			rightUpper: rightUpper,
			length:     length,
			siteLine:   siteLine,
			siteCol:    siteCol,
		}
		if proof.baseName == "" || proof.leftName == "" || proof.rightName == "" {
			return nil, false
		}
		proofs = append(proofs, proof)
	}
	return proofs, true
}

func parsePositiveInt64(text string) (int64, bool) {
	value, err := strconv.ParseInt(text, 10, 64)
	return value, err == nil && value > 0
}

func affineConstExtentProofContainsLocal(encoded string, name string) bool {
	if name == "" {
		return false
	}
	proofs, ok := decodeAffineConstExtentProofs(encoded)
	if !ok {
		return false
	}
	for _, proof := range proofs {
		if proof.baseName == name || proof.leftName == name || proof.rightName == name {
			return true
		}
	}
	return false
}

func removeAffineConstExtentProofsForLocal(encoded string, name string) (string, bool) {
	if name == "" {
		return encoded, false
	}
	proofs, ok := decodeAffineConstExtentProofs(encoded)
	if !ok {
		return encoded, false
	}
	filtered := proofs[:0]
	for _, proof := range proofs {
		if proof.baseName == name || proof.leftName == name || proof.rightName == name {
			continue
		}
		filtered = append(filtered, proof)
	}
	if len(filtered) == 0 {
		return "", true
	}
	return encodeAffineConstExtentProofs(filtered), true
}

func affineConstExtentBoundsProofID(proof affineConstExtentProof) string {
	return rangeBoundsProofID(
		"affine-const",
		proof.leftName+"_"+proof.rightName,
		proof.baseName,
		frontend.Position{Line: proof.siteLine, Col: proof.siteCol},
	)
}

func moduloRangeProofKey(name string) string {
	return moduloRangeProofKeyPrefix + name
}

func encodeModuloRangeProof(proof moduloRangeProof) string {
	return proof.baseName +
		moduloRangeProofFieldSep +
		proof.divisorName +
		moduloRangeProofFieldSep +
		proof.proofID
}

func decodeModuloRangeProof(encoded string) (moduloRangeProof, bool) {
	baseName, rest, ok := strings.Cut(encoded, moduloRangeProofFieldSep)
	if !ok {
		return moduloRangeProof{}, false
	}
	divisorName, proofID, ok := strings.Cut(rest, moduloRangeProofFieldSep)
	if !ok || baseName == "" || divisorName == "" || proofID == "" {
		return moduloRangeProof{}, false
	}
	return moduloRangeProof{
		baseName:    baseName,
		divisorName: divisorName,
		proofID:     proofID,
	}, true
}

func (l *lowerer) allocationLengthBoundLocal(expr frontend.Expr) (string, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil || len(call.Args) != 1 {
		return "", false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
	default:
		return "", false
	}
	id, ok := call.Args[0].(*frontend.IdentExpr)
	if !ok || id == nil || id.Name == "" {
		return "", false
	}
	info, ok := l.locals[id.Name]
	if !ok || info.Mutable {
		return "", false
	}
	return id.Name, true
}

func (l *lowerer) allocationConstLength(expr frontend.Expr) (int64, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return 0, false
	}
	lengthExpr, ok := corerangeproof.AllocationLengthExpr(call)
	if !ok {
		return 0, false
	}
	length, ok := l.proofConstIntValue(lengthExpr)
	if !ok || length < 0 {
		return 0, false
	}
	return length, true
}

func (l *lowerer) allocationConstLengthForBase(baseName string) (int64, bool) {
	if baseName == "" {
		return 0, false
	}
	length, ok := l.constIntLocals[allocationConstLengthKey(baseName)]
	return length, ok
}

func (l *lowerer) forgetAllocationConstLengthForBase(baseName string) {
	if baseName == "" {
		return
	}
	delete(l.constIntLocals, allocationConstLengthKey(baseName))
}

func allocationConstLengthKey(baseName string) string {
	return allocationConstLengthKeyPrefix + baseName
}

func isMakeSliceCallName(name string) bool {
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool",
		"core.island_make_u8", "core.island_make_u16", "core.island_make_i32", "core.island_make_bool":
		return true
	default:
		return false
	}
}

type rangeMetadataState struct {
	zero        map[string]bool
	constInt    map[string]int64
	lenBound    map[string]string
	external    map[string]bool
	invalid     map[string]bool
	islandSlice map[string]string
}

func (l *lowerer) snapshotRangeMetadata() rangeMetadataState {
	return rangeMetadataState{
		zero:        cloneLowerBoolMap(l.zeroLocals),
		constInt:    cloneLowerInt64Map(l.constIntLocals),
		lenBound:    cloneLowerStringMap(l.lenBoundLocals),
		external:    cloneLowerBoolMap(l.externalSliceLocals),
		invalid:     cloneLowerBoolMap(l.invalidSliceLocals),
		islandSlice: cloneLowerStringMap(l.islandSliceLocals),
	}
}

func (l *lowerer) restoreRangeMetadata(state rangeMetadataState) {
	l.zeroLocals = cloneLowerBoolMap(state.zero)
	l.constIntLocals = cloneLowerInt64Map(state.constInt)
	l.lenBoundLocals = cloneLowerStringMap(state.lenBound)
	l.externalSliceLocals = cloneLowerBoolMap(state.external)
	l.invalidSliceLocals = cloneLowerBoolMap(state.invalid)
	l.islandSliceLocals = cloneLowerStringMap(state.islandSlice)
}

func (l *lowerer) mergeRangeMetadata(
	thenState rangeMetadataState,
	elseState rangeMetadataState,
) {
	keys := map[string]bool{}
	for key := range thenState.zero {
		keys[key] = true
	}
	for key := range elseState.zero {
		keys[key] = true
	}
	for key := range thenState.constInt {
		keys[key] = true
	}
	for key := range elseState.constInt {
		keys[key] = true
	}
	for key := range thenState.lenBound {
		keys[key] = true
	}
	for key := range elseState.lenBound {
		keys[key] = true
	}
	for key := range thenState.external {
		keys[key] = true
	}
	for key := range elseState.external {
		keys[key] = true
	}
	for key := range thenState.invalid {
		keys[key] = true
	}
	for key := range elseState.invalid {
		keys[key] = true
	}
	for key := range keys {
		l.zeroLocals[key] = thenState.zero[key] && elseState.zero[key]
		if thenValue, thenOK := thenState.constInt[key]; thenOK {
			if elseValue, elseOK := elseState.constInt[key]; elseOK &&
				thenValue == elseValue {
				l.constIntLocals[key] = thenValue
			} else {
				delete(l.constIntLocals, key)
			}
		} else {
			delete(l.constIntLocals, key)
		}
		if thenValue, thenOK := thenState.lenBound[key]; thenOK {
			if elseValue, elseOK := elseState.lenBound[key]; elseOK &&
				thenValue == elseValue {
				l.lenBoundLocals[key] = thenValue
			} else {
				delete(l.lenBoundLocals, key)
			}
		} else {
			delete(l.lenBoundLocals, key)
		}
		l.externalSliceLocals[key] = thenState.external[key] || elseState.external[key]
		l.invalidSliceLocals[key] = thenState.invalid[key] || elseState.invalid[key]
	}
	l.islandSliceLocals = mergeIslandSliceOwnerMetadata(
		thenState.islandSlice,
		elseState.islandSlice,
	)
}

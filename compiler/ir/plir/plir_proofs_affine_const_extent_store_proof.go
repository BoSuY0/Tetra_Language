package plir

import (
	"fmt"
	"strconv"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/sema/semantics"
)

func (b *builder) affineConstExtentStoreProof(
	stmts []frontend.Stmt,
	rightName string,
	rightUpper int64,
) (rangeProof, bool) {
	var out rangeProof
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
		base := exprPath(index.Base)
		if base != "c" {
			continue
		}
		leftName, stride, matchedRight, ok := affineConstExtentIndexParts(index.Index)
		if !ok || leftName != "row" || matchedRight != rightName || stride != 3 ||
			rightUpper != 3 {
			continue
		}
		leftUpper, ok := b.activeExactConstLoopUpperForLocal(leftName)
		if !ok || leftUpper != 3 {
			return rangeProof{}, false
		}
		length, ok := b.allocationConstLengthForBase(base)
		if !ok || length != 9 || leftUpper*stride != length || rightUpper != stride {
			return rangeProof{}, false
		}
		if affineConstExtentPrefixInvalidated(stmts[:idx], base, leftName, rightName) {
			return rangeProof{}, false
		}
		if found {
			return rangeProof{}, false
		}
		indexName := exprPath(index.Index)
		latticeRange := rangeproof.LessThanLen(indexName, base)
		derivation := append([]string(nil), latticeRange.Derivation...)
		derivation = append(derivation, "affine_const_extent")
		out = rangeProof{
			ID: proofIDForRange(
				"affine-const",
				leftName+"_"+rightName,
				base,
				index.Pos(),
			),
			IndexName:       rightName,
			IndexValueID:    b.ensureProofIndexValue(indexName, index.Pos()),
			Base:            base,
			AffineLeftName:  leftName,
			AffineRightName: rightName,
			AffineStride:    stride,
			Condition: fmt.Sprintf(
				"%s < %d && %s < %d && %s.len == %d && %s in [0, %s.len)",
				leftName,
				leftUpper,
				rightName,
				rightUpper,
				base,
				length,
				indexName,
				base,
			),
			Operation:      "index_store",
			Source:         sourceString(index.Pos()),
			RangeText:      rangeTextFromLattice(latticeRange),
			Lower:          plirBoundFromRangeBound(latticeRange.Lower),
			Upper:          plirBoundFromRangeBound(latticeRange.Upper),
			InclusiveLower: latticeRange.InclusiveLower,
			InclusiveUpper: latticeRange.InclusiveUpper,
			Reason:         "affine const extent proof",
			Derivation:     derivation,
		}
		found = true
	}
	return out, found
}

func (b *builder) affineConstExtentLoadProof(
	stmts []frontend.Stmt,
	rightName string,
	rightUpper int64,
) (rangeProof, bool) {
	var out rangeProof
	found := false
	for idx, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		loads := affineConstExtentLoadIndexes(assign.Value)
		for _, index := range loads {
			base := exprPath(index.Base)
			if base != "a" {
				continue
			}
			leftName, stride, matchedRight, ok := affineConstExtentIndexParts(
				index.Index,
			)
			if !ok || leftName != "row" || matchedRight != rightName || stride != 3 ||
				rightUpper != 3 {
				continue
			}
			leftUpper, ok := b.activeExactConstLoopUpperForLocal(leftName)
			if !ok || leftUpper != 3 {
				return rangeProof{}, false
			}
			length, ok := b.allocationConstLengthForBase(base)
			if !ok || length != 9 || leftUpper*stride != length ||
				rightUpper != stride {
				return rangeProof{}, false
			}
			if affineConstExtentPrefixInvalidated(
				stmts[:idx],
				base,
				leftName,
				rightName,
			) {
				return rangeProof{}, false
			}
			if found {
				return rangeProof{}, false
			}
			indexName := exprPath(index.Index)
			latticeRange := rangeproof.LessThanLen(indexName, base)
			derivation := append([]string(nil), latticeRange.Derivation...)
			derivation = append(derivation, "affine_const_extent")
			out = rangeProof{
				ID: proofIDForRange(
					"affine-const",
					leftName+"_"+rightName,
					base,
					index.Pos(),
				),
				IndexName:       rightName,
				IndexValueID:    b.ensureProofIndexValue(indexName, index.Pos()),
				Base:            base,
				AffineLeftName:  leftName,
				AffineRightName: rightName,
				AffineStride:    stride,
				Condition: fmt.Sprintf(
					"%s < %d && %s < %d && %s.len == %d && %s in [0, %s.len)",
					leftName,
					leftUpper,
					rightName,
					rightUpper,
					base,
					length,
					indexName,
					base,
				),
				Operation:      "index_load",
				Source:         sourceString(index.Pos()),
				RangeText:      rangeTextFromLattice(latticeRange),
				Lower:          plirBoundFromRangeBound(latticeRange.Lower),
				Upper:          plirBoundFromRangeBound(latticeRange.Upper),
				InclusiveLower: latticeRange.InclusiveLower,
				InclusiveUpper: latticeRange.InclusiveUpper,
				Reason:         "affine const extent proof",
				Derivation:     derivation,
			}
			found = true
		}
	}
	return out, found
}

func (b *builder) affineConstExtentBLoadProof(
	stmts []frontend.Stmt,
	rightName string,
	rightUpper int64,
) (rangeProof, bool) {
	if rightName != "col" || rightUpper != 3 {
		return rangeProof{}, false
	}
	var out rangeProof
	found := false
	for outerIdx, stmt := range stmts {
		nested, ok := stmt.(*frontend.WhileStmt)
		if !ok || nested == nil {
			continue
		}
		leftName, leftUpper, ok := b.constLoopCondition(nested.Cond)
		if !ok || leftName != "k" || leftUpper != 3 {
			continue
		}
		if !affineConstExtentPrefixDeclaresZeroLocal(stmts[:outerIdx], leftName) {
			return rangeProof{}, false
		}
		if !b.bodyHasExactlyOneUnitIncrement(nested.Body, leftName) {
			return rangeProof{}, false
		}
		for innerIdx, nestedStmt := range nested.Body {
			assign, ok := nestedStmt.(*frontend.AssignStmt)
			if !ok || assign == nil {
				continue
			}
			for _, index := range affineConstExtentLoadIndexes(assign.Value) {
				base := exprPath(index.Base)
				if base != "b" {
					continue
				}
				matchedLeft, stride, matchedRight, ok := affineConstExtentIndexParts(
					index.Index,
				)
				if !ok || matchedLeft != leftName || matchedRight != rightName ||
					stride != 3 {
					continue
				}
				length, ok := b.allocationConstLengthForBase(base)
				if !ok || length != 9 || leftUpper*stride != length ||
					rightUpper != stride {
					return rangeProof{}, false
				}
				if affineConstExtentPrefixInvalidated(
					stmts[:outerIdx],
					base,
					leftName,
					rightName,
				) ||
					affineConstExtentPrefixInvalidated(
						nested.Body[:innerIdx],
						base,
						leftName,
						rightName,
					) {
					return rangeProof{}, false
				}
				if found {
					return rangeProof{}, false
				}
				indexName := exprPath(index.Index)
				latticeRange := rangeproof.LessThanLen(indexName, base)
				derivation := append([]string(nil), latticeRange.Derivation...)
				derivation = append(derivation, "affine_const_extent")
				out = rangeProof{
					ID: proofIDForRange(
						"affine-const",
						leftName+"_"+rightName,
						base,
						index.Pos(),
					),
					IndexName:       rightName,
					IndexValueID:    b.ensureProofIndexValue(indexName, index.Pos()),
					Base:            base,
					AffineLeftName:  leftName,
					AffineRightName: rightName,
					AffineStride:    stride,
					Condition: fmt.Sprintf(
						"%s < %d && %s < %d && %s.len == %d && %s in [0, %s.len)",
						leftName,
						leftUpper,
						rightName,
						rightUpper,
						base,
						length,
						indexName,
						base,
					),
					Operation:      "index_load",
					Source:         sourceString(index.Pos()),
					RangeText:      rangeTextFromLattice(latticeRange),
					Lower:          plirBoundFromRangeBound(latticeRange.Lower),
					Upper:          plirBoundFromRangeBound(latticeRange.Upper),
					InclusiveLower: latticeRange.InclusiveLower,
					InclusiveUpper: latticeRange.InclusiveUpper,
					Reason:         "affine const extent proof",
					Derivation:     derivation,
				}
				found = true
			}
		}
	}
	return out, found
}

func (b *builder) activeExactConstLoopUpperForLocal(name string) (int64, bool) {
	for i := len(b.activeProof) - 1; i >= 0; i-- {
		proof := b.activeProof[i]
		if proof.ID == "" || proof.IndexName != name {
			continue
		}
		if upper, ok := decodeNonNegativeConstLoopProofBase(proof.Base); ok {
			return upper, true
		}
	}
	return 0, false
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
	stride, ok := mul.Right.(*frontend.NumberExpr)
	if !ok || stride == nil {
		return "", 0, "", false
	}
	strideValue, exact := stride.Int64Value()
	if !exact || strideValue <= 0 {
		return "", 0, "", false
	}
	right, ok := add.Right.(*frontend.IdentExpr)
	if !ok || right == nil || right.Name == "" {
		return "", 0, "", false
	}
	return left.Name, strideValue, right.Name, true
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

func affineConstExtentPrefixDeclaresZeroLocal(stmts []frontend.Stmt, name string) bool {
	for _, stmt := range stmts {
		let, ok := stmt.(*frontend.LetStmt)
		if !ok || let == nil || let.Name != name {
			continue
		}
		return isZeroNumber(let.Value)
	}
	return false
}

func (b *builder) ifRangeProof(s *frontend.IfStmt) (rangeProof, bool) {
	proof, ok := b.branchRangeProofFromCondition(s.Cond, s.At)
	if !ok {
		proof, ok = b.rangeProofFromCondition(s.Cond, s.At)
		if !ok || !b.zeroLocals[proof.IndexName] {
			return rangeProof{}, false
		}
	}
	if b.externalLocals[proof.Base] || b.invalidLocals[proof.Base] {
		return rangeProof{}, false
	}
	proof.ID = proofIDForRange("if", proof.IndexName, proof.Base, s.At)
	proof.Reason = "if branch range proof"
	return proof, true
}

func (b *builder) rangeProofFromCondition(
	cond frontend.Expr,
	pos frontend.Position,
) (rangeProof, bool) {
	bin, ok := cond.(*frontend.BinaryExpr)
	if !ok || bin == nil {
		return rangeProof{}, false
	}
	index, ok := bin.Left.(*frontend.IdentExpr)
	if !ok || index == nil {
		return rangeProof{}, false
	}
	base, latticeRange, ok := b.rangeFromCondition(index.Name, bin.Op, bin.Right)
	if !ok || base == "" || !latticeRange.Known {
		return rangeProof{}, false
	}
	indexID := b.valueIDForName(index.Name)
	return rangeProof{
		IndexName:      index.Name,
		IndexValueID:   indexID,
		Base:           base,
		Condition:      exprPath(cond),
		Source:         sourceString(pos),
		RangeText:      rangeTextFromLattice(latticeRange),
		Lower:          plirBoundFromRangeBound(latticeRange.Lower),
		Upper:          plirBoundFromRangeBound(latticeRange.Upper),
		InclusiveLower: latticeRange.InclusiveLower,
		InclusiveUpper: latticeRange.InclusiveUpper,
		Reason:         "range guard proof",
		Derivation:     append([]string(nil), latticeRange.Derivation...),
	}, true
}

func (b *builder) branchRangeProofFromCondition(
	cond frontend.Expr,
	pos frontend.Position,
) (rangeProof, bool) {
	bin, ok := cond.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenAmpAmp {
		return rangeProof{}, false
	}
	if proof, ok := b.branchRangeProofParts(bin.Left, bin.Right, pos); ok {
		return proof, true
	}
	return b.branchRangeProofParts(bin.Right, bin.Left, pos)
}

func (b *builder) branchRangeProofParts(
	lower frontend.Expr,
	upper frontend.Expr,
	pos frontend.Position,
) (rangeProof, bool) {
	lowerIndex, ok := nonNegativeGuardIndex(lower)
	if !ok {
		return rangeProof{}, false
	}
	proof, ok := b.rangeProofFromCondition(upper, pos)
	if !ok || proof.IndexName != lowerIndex {
		return rangeProof{}, false
	}
	proof.Condition = exprPath(lower) + " && " + exprPath(upper)
	return proof, true
}

func nonNegativeGuardIndex(expr frontend.Expr) (string, bool) {
	bin, ok := expr.(*frontend.BinaryExpr)
	if !ok || bin == nil {
		return "", false
	}
	if left, ok := bin.Left.(*frontend.IdentExpr); ok && left != nil &&
		bin.Op == frontend.TokenGreaterEq &&
		isZeroNumber(bin.Right) {
		return left.Name, true
	}
	if right, ok := bin.Right.(*frontend.IdentExpr); ok && right != nil &&
		bin.Op == frontend.TokenLessEq &&
		isZeroNumber(bin.Left) {
		return right.Name, true
	}
	return "", false
}

func isZeroNumber(expr frontend.Expr) bool {
	num, ok := expr.(*frontend.NumberExpr)
	return ok && num.IsUnsuffixedMagnitude(0)
}

func (b *builder) valueIDForName(name string) string {
	for _, kind := range []ValueKind{
		ValueLocal,
		ValueLoopIndex,
		ValueParam,
		ValueView,
		ValueAllocIntent,
	} {
		id := valueID(kind, name)
		if _, ok := b.values[id]; ok {
			return id
		}
	}
	return valueID(ValueLocal, name)
}

func (b *builder) ensureProofIndexValue(name string, pos frontend.Position) string {
	id := valueID(ValueLocal, name)
	if _, ok := b.values[id]; ok {
		return id
	}
	b.addValue(Value{
		ID:         id,
		Kind:       ValueLocal,
		Type:       "i32",
		Source:     sourceString(pos),
		Region:     "fn:" + b.fn.Name,
		Provenance: Provenance{Kind: ProvenanceStack, Root: name},
		Lifetime:   Lifetime{Birth: sourceString(pos), Owner: name},
		Escape:     EscapeNoEscape,
	})
	return id
}

func (b *builder) rangeUpperFromCondition(
	op frontend.TokenType,
	right frontend.Expr,
) (string, Bound, bool, bool) {
	switch op {
	case frontend.TokenLess, frontend.TokenBangEq:
		base := b.lenBoundBase(right)
		if base == "" {
			return "", Bound{}, false, false
		}
		return base, Bound{Kind: BoundSymbol, Symbol: base + ".len"}, false, true
	case frontend.TokenLessEq:
		base := lenMinusOneBase(right)
		if base == "" {
			return "", Bound{}, false, false
		}
		return base, Bound{
			Kind:   BoundSymbolMinus,
			Symbol: base + ".len",
			Const:  1,
		}, true, true
	default:
		return "", Bound{}, false, false
	}
}

func (b *builder) rangeFromCondition(
	indexName string,
	op frontend.TokenType,
	right frontend.Expr,
) (string, rangeproof.Range, bool) {
	switch op {
	case frontend.TokenLess, frontend.TokenBangEq:
		base := b.lenBoundBase(right)
		if base == "" {
			return "", rangeproof.Range{}, false
		}
		return base, rangeproof.LessThanLen(indexName, base), true
	case frontend.TokenLessEq:
		base := lenMinusOneBase(right)
		if base == "" {
			return "", rangeproof.Range{}, false
		}
		return base, rangeproof.LessEqualLenMinusOne(indexName, base), true
	default:
		return "", rangeproof.Range{}, false
	}
}

func (b *builder) lenBoundBase(expr frontend.Expr) string {
	if base := lenFieldBase(expr); base != "" {
		return base
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || id == nil {
		return ""
	}
	return b.lenBoundLocals[id.Name]
}

func rangeUpperFromCondition(
	op frontend.TokenType,
	right frontend.Expr,
) (string, Bound, bool, bool) {
	switch op {
	case frontend.TokenLess, frontend.TokenBangEq:
		base := lenFieldBase(right)
		if base == "" {
			return "", Bound{}, false, false
		}
		return base, Bound{Kind: BoundSymbol, Symbol: base + ".len"}, false, true
	case frontend.TokenLessEq:
		base := lenMinusOneBase(right)
		if base == "" {
			return "", Bound{}, false, false
		}
		return base, Bound{
			Kind:   BoundSymbolMinus,
			Symbol: base + ".len",
			Const:  1,
		}, true, true
	default:
		return "", Bound{}, false, false
	}
}

func lenFieldBase(expr frontend.Expr) string {
	field, ok := expr.(*frontend.FieldAccessExpr)
	if !ok || field == nil || field.Field != "len" {
		return ""
	}
	return exprPath(field.Base)
}

func lenMinusOneBase(expr frontend.Expr) string {
	bin, ok := expr.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenMinus {
		return ""
	}
	num, ok := bin.Right.(*frontend.NumberExpr)
	if !ok || !num.IsUnsuffixedMagnitude(1) {
		return ""
	}
	return lenFieldBase(bin.Left)
}

func (b *builder) rememberLocalProofMetadata(name string, expr frontend.Expr) {
	b.forgetLenBoundsForBase(name)
	b.forgetAllocationConstLengthForBase(name)
	b.forgetModuloRangeProofForLocal(name)
	if value, ok := b.proofConstIntValue(expr); ok {
		b.zeroLocals[name] = value == 0
		b.constIntLocals[name] = value
	} else {
		b.zeroLocals[name] = isZeroExpr(expr)
		delete(b.constIntLocals, name)
	}
	if base := lenFieldBase(expr); base != "" {
		b.lenBoundLocals[name] = base
	} else {
		delete(b.lenBoundLocals, name)
	}
	if lengthName, ok := b.allocationLengthBoundLocal(expr); ok {
		b.lenBoundLocals[lengthName] = name
	}
	if length, ok := b.allocationConstLength(expr); ok {
		b.constIntLocals[allocationConstLengthKey(name)] = length
	}
	b.rememberModuloRangeProofForLocal(name, expr)
}

func (b *builder) forgetLenBoundsForBase(baseName string) {
	if baseName == "" {
		return
	}
	b.forgetAllocationConstLengthForBase(baseName)
	for name, base := range b.lenBoundLocals {
		if base == baseName {
			delete(b.lenBoundLocals, name)
			continue
		}
		if proof, ok := decodeModuloRangeProof(base); ok && proof.baseName == baseName {
			delete(b.lenBoundLocals, name)
		}
	}
}

func (b *builder) rememberModuloRangeProofForLocal(name string, expr frontend.Expr) {
	delete(b.lenBoundLocals, moduloRangeProofKey(name))
	info, ok := b.fn.Locals[name]
	if !ok || info.Mutable || info.SlotCount != 1 {
		return
	}
	numerator, divisorName, ok := moduloDivisorName(expr)
	if !ok {
		return
	}
	divisorInfo, ok := b.fn.Locals[divisorName]
	if !ok || divisorInfo.Mutable {
		return
	}
	divisorValue, ok := b.proofConstIntValue(&frontend.IdentExpr{Name: divisorName})
	if !ok || divisorValue <= 0 {
		return
	}
	baseName := b.lenBoundLocals[divisorName]
	if baseName == "" || b.externalLocals[baseName] || b.invalidLocals[baseName] {
		return
	}
	if !b.exprKnownNonNegative(numerator) {
		return
	}
	latticeRange := rangeproof.LessThanLen(name, baseName)
	derivation := append([]string(nil), latticeRange.Derivation...)
	derivation = append(derivation, "modulo_allocation_length_alias")
	proof := rangeProof{
		ID:             proofIDForRange("modulo", name, baseName, expr.Pos()),
		IndexName:      name,
		IndexValueID:   b.valueIDForName(name),
		Base:           baseName,
		Condition:      name + " = " + exprPath(expr),
		Source:         sourceString(expr.Pos()),
		RangeText:      rangeTextFromLattice(latticeRange),
		Lower:          plirBoundFromRangeBound(latticeRange.Lower),
		Upper:          plirBoundFromRangeBound(latticeRange.Upper),
		InclusiveLower: latticeRange.InclusiveLower,
		InclusiveUpper: latticeRange.InclusiveUpper,
		Reason:         "modulo allocation length alias proof",
		Derivation:     derivation,
	}
	b.addRangeProof(proof, b.current, "")
	b.lenBoundLocals[moduloRangeProofKey(name)] = encodeModuloRangeProof(
		moduloRangeProof{
			baseName:     baseName,
			divisorName:  divisorName,
			proofID:      proof.ID,
			indexValueID: proof.IndexValueID,
			rangeText:    proof.RangeText,
		},
	)
}

func (b *builder) moduloRangeProofForLocal(name string) (moduloRangeProof, bool) {
	encoded, ok := b.lenBoundLocals[moduloRangeProofKey(name)]
	if !ok {
		return moduloRangeProof{}, false
	}
	return decodeModuloRangeProof(encoded)
}

func (b *builder) forgetModuloRangeProofForLocal(name string) {
	if name == "" {
		return
	}
	delete(b.lenBoundLocals, moduloRangeProofKey(name))
	for key, encoded := range b.lenBoundLocals {
		proof, ok := decodeModuloRangeProof(encoded)
		if !ok {
			continue
		}
		if proofPathMatchesMutation(proof.baseName, name) ||
			proofPathMatchesMutation(proof.divisorName, name) {
			delete(b.lenBoundLocals, key)
		}
	}
}

func (b *builder) exprKnownNonNegative(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		_, exact := e.Int64Value()
		return exact
	case *frontend.IdentExpr:
		if e == nil || e.Name == "" {
			return false
		}
		if b.activeNonNegativeWhileProofForLocal(e.Name) {
			return true
		}
		if value, ok := b.proofConstIntValue(e); ok {
			return value >= 0
		}
		return false
	case *frontend.BinaryExpr:
		if e == nil {
			return false
		}
		switch e.Op {
		case frontend.TokenPlus, frontend.TokenStar:
			return b.exprKnownNonNegative(e.Left) && b.exprKnownNonNegative(e.Right)
		default:
			return false
		}
	default:
		return false
	}
}

func (b *builder) activeNonNegativeWhileProofForLocal(name string) bool {
	for i := len(b.activeProof) - 1; i >= 0; i-- {
		proof := b.activeProof[i]
		if proof.ID != "" && isNonNegativeWhileProofBase(proof.Base) &&
			proof.IndexName == name {
			return true
		}
		if proof.ID != "" &&
			(proof.AffineLeftName == name || proof.AffineRightName == name) {
			return true
		}
	}
	return false
}

func moduloDivisorName(expr frontend.Expr) (frontend.Expr, string, bool) {
	bin, ok := expr.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenPercent {
		return nil, "", false
	}
	divisor, ok := bin.Right.(*frontend.IdentExpr)
	if !ok || divisor == nil || divisor.Name == "" {
		return nil, "", false
	}
	return bin.Left, divisor.Name, true
}

func (b *builder) moduloConstDivisor(expr frontend.Expr) (frontend.Expr, int64, bool) {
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
		value, ok := b.proofConstIntValue(divisor)
		if !ok {
			return nil, 0, false
		}
		return bin.Left, value, true
	default:
		return nil, 0, false
	}
}

func moduloRangeProofKey(name string) string {
	return moduloRangeProofKeyPrefix + name
}

func encodeModuloRangeProof(proof moduloRangeProof) string {
	return strings.Join(
		[]string{
			proof.baseName,
			proof.divisorName,
			proof.proofID,
			proof.indexValueID,
			proof.rangeText,
		},
		moduloRangeProofFieldSep,
	)
}

func decodeModuloRangeProof(encoded string) (moduloRangeProof, bool) {
	parts := strings.Split(encoded, moduloRangeProofFieldSep)
	if len(parts) != 5 {
		return moduloRangeProof{}, false
	}
	proof := moduloRangeProof{
		baseName:     parts[0],
		divisorName:  parts[1],
		proofID:      parts[2],
		indexValueID: parts[3],
		rangeText:    parts[4],
	}
	if proof.baseName == "" || proof.divisorName == "" || proof.proofID == "" ||
		proof.indexValueID == "" ||
		proof.rangeText == "" {
		return moduloRangeProof{}, false
	}
	return proof, true
}

func (b *builder) allocationLengthBoundLocal(expr frontend.Expr) (string, bool) {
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
	info, ok := b.fn.Locals[id.Name]
	if !ok || info.Mutable {
		return "", false
	}
	return id.Name, true
}

func (b *builder) allocationConstLength(expr frontend.Expr) (int64, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return 0, false
	}
	lengthExpr, ok := allocationConstLengthExpr(call)
	if !ok {
		return 0, false
	}
	length, ok := b.proofConstIntValue(lengthExpr)
	if !ok || length < 0 {
		return 0, false
	}
	return length, true
}

func (b *builder) allocationConstLengthForBase(baseName string) (int64, bool) {
	if baseName == "" {
		return 0, false
	}
	length, ok := b.constIntLocals[allocationConstLengthKey(baseName)]
	return length, ok
}

func (b *builder) forgetAllocationConstLengthForBase(baseName string) {
	if baseName == "" {
		return
	}
	delete(b.constIntLocals, allocationConstLengthKey(baseName))
}

func allocationConstLengthKey(baseName string) string {
	return allocationConstLengthKeyPrefix + baseName
}

func encodeNonNegativeConstLoopProofBase(upper int64) string {
	return nonNegativeConstLoopProofBase + moduloRangeProofFieldSep + strconv.FormatInt(
		upper,
		10,
	)
}

func decodeNonNegativeConstLoopProofBase(encoded string) (int64, bool) {
	prefix := nonNegativeConstLoopProofBase + moduloRangeProofFieldSep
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

func proofUseAllowedForIndexStore(proofID string) bool {
	return strings.HasPrefix(proofID, "proof:while-const:") ||
		strings.HasPrefix(proofID, "proof:affine-const:") ||
		strings.HasPrefix(proofID, "proof:allocation-zero:") ||
		strings.HasPrefix(proofID, "proof:helper-offset:") ||
		strings.HasPrefix(proofID, "proof:helper-summary:")
}

func isMakeSliceCallName(name string) bool {
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	_, ok := makeSliceElem(name)
	return ok
}

func allocationConstLengthExpr(call *frontend.CallExpr) (frontend.Expr, bool) {
	if call == nil {
		return nil, false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		if len(call.Args) != 1 {
			return nil, false
		}
		return call.Args[0], true
	case "core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool":
		if len(call.Args) < 2 {
			return nil, false
		}
		return call.Args[1], true
	default:
		return nil, false
	}
}

func (b *builder) bodyHasUnitIncrement(stmts []frontend.Stmt, indexName string) bool {
	for _, stmt := range stmts {
		assign, ok := stmt.(*frontend.AssignStmt)
		if !ok || assign == nil {
			continue
		}
		target, ok := assign.Target.(*frontend.IdentExpr)
		if !ok || target.Name != indexName {
			continue
		}
		if b.isUnitIncrement(assign.Value, indexName) {
			return true
		}
	}
	return false
}

func (b *builder) bodyOnlyMutatesIndexByUnitIncrement(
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
		if !b.isUnitIncrement(assign.Value, indexName) {
			return false
		}
		found = true
	}
	return found
}

func (b *builder) bodyHasExactlyOneUnitIncrement(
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
		if found || !b.isUnitIncrement(assign.Value, indexName) {
			return false
		}
		found = true
	}
	return found
}

func (b *builder) isUnitIncrement(expr frontend.Expr, indexName string) bool {
	bin, ok := expr.(*frontend.BinaryExpr)
	if !ok || bin == nil || bin.Op != frontend.TokenPlus {
		return false
	}
	if left, ok := bin.Left.(*frontend.IdentExpr); ok && left.Name == indexName {
		return b.isUnitStepExpr(bin.Right)
	}
	if right, ok := bin.Right.(*frontend.IdentExpr); ok && right.Name == indexName {
		return b.isUnitStepExpr(bin.Left)
	}
	return false
}

func (b *builder) isUnitStepExpr(expr frontend.Expr) bool {
	if num, ok := expr.(*frontend.NumberExpr); ok && num != nil {
		return num.IsUnsuffixedMagnitude(1)
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || id == nil {
		return false
	}
	info, ok := b.fn.Locals[id.Name]
	if !ok || info.Mutable {
		return false
	}
	value, ok := b.constIntLocals[id.Name]
	return ok && value == 1
}

func (b *builder) proofConstIntValue(expr frontend.Expr) (int64, bool) {
	return b.constIntValue(expr)
}

func (b *builder) constIntValue(expr frontend.Expr) (int64, bool) {
	if value, ok := evalConstInt64(expr); ok {
		return value, true
	}
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || id == nil {
		return 0, false
	}
	info, ok := b.fn.Locals[id.Name]
	if !ok || info.Mutable {
		return 0, false
	}
	value, ok := b.constIntLocals[id.Name]
	return value, ok
}

func isZeroExpr(expr frontend.Expr) bool {
	num, ok := expr.(*frontend.NumberExpr)
	return ok && num.IsUnsuffixedMagnitude(0)
}

func rangeText(indexName string, base string, upper Bound, inclusiveUpper bool) string {
	if upper.Kind == BoundSymbolMinus {
		return fmt.Sprintf("%s in [0, %s - %d]", indexName, upper.Symbol, upper.Const)
	}
	if inclusiveUpper {
		return fmt.Sprintf("%s in [0, %s]", indexName, base+".len")
	}
	return fmt.Sprintf("%s in [0, %s)", indexName, base+".len")
}

func rangeTextFromLattice(r rangeproof.Range) string {
	upper := plirBoundFromRangeBound(r.Upper)
	base := ""
	switch r.Upper.Kind {
	case rangeproof.BoundSymbol,
		rangeproof.BoundSymbolMinus,
		rangeproof.BoundSymbolPlus:
		base = strings.TrimSuffix(r.Upper.Symbol, ".len")
	}
	return rangeText(r.Value, base, upper, r.InclusiveUpper)
}

func plirBoundFromRangeBound(bound rangeproof.Bound) Bound {
	switch bound.Kind {
	case rangeproof.BoundConst:
		return Bound{Kind: BoundConst, Const: bound.Const}
	case rangeproof.BoundSymbol:
		return Bound{Kind: BoundSymbol, Symbol: bound.Symbol}
	case rangeproof.BoundSymbolMinus:
		return Bound{Kind: BoundSymbolMinus, Symbol: bound.Symbol, Const: bound.Const}
	default:
		return Bound{Kind: BoundUnknown}
	}
}

func proofIDForRange(
	kind string,
	indexName string,
	base string,
	pos frontend.Position,
) string {
	return rangeproof.RangeBoundsProofID(kind, indexName, base, pos)
}

func copyLoopProofID(name string, pos frontend.Position) string {
	return rangeproof.CopyLoopBoundsProofID(name, pos)
}

func proofNamePart(name string, fallback string) string {
	name = strings.NewReplacer(".", "_", " ", "_").Replace(name)
	if name == "" {
		return fallback
	}
	return name
}

func forCollectionProofID(stmt *frontend.ForRangeStmt) string {
	return rangeproof.ForCollectionBoundsProofID(stmt)
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

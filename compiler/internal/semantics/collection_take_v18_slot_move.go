package semantics

import (
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const collectionSlotMovePrefixV18 = "$collectionSlotMoveV18_"

// collectionSymbolicOffsetLimitV18 bounds the constant k of `b + k`. Two keys
// of one index name differ by a nonzero k below this bound, so they address
// distinct slots under wrapping arithmetic too.
const collectionSymbolicOffsetLimitV18 = 1 << 20

// prepareCollectionSlotMovesV18 names the element a slot-to-slot move takes.
// `xs[i] = ys[j]` becomes `let $t: E = ys[j]; xs[i] = $t`: the checked take
// into a local and the checked named put. Both forms read the source slot
// before they address the destination, and both indices are literals, locals
// or a local plus a constant, so no evaluation order changes. The ownership
// flow then proves the take and the put slot by slot: a source slot that may
// be empty, or two indices that may alias, keep their refusals. Only local
// collection roots declared with a known element type take part; parameters
// and inout roots keep "collection element take requires a local
// destination". This runs only on the explicit V2 successor.
func prepareCollectionSlotMovesV18(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) {
	locals := map[string]*frontend.TypeRef{}
	changed := false
	var walk func([]frontend.Stmt) []frontend.Stmt
	nested := func(body []frontend.Stmt) []frontend.Stmt {
		outer := locals
		locals = maps.Clone(locals)
		result := walk(body)
		locals = outer
		return result
	}
	walk = func(body []frontend.Stmt) []frontend.Stmt {
		var result []frontend.Stmt
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				locals[stmt.Name] = collectionSlotMoveElemRefV18(stmt, types, module, imports)
			case *frontend.AssignStmt:
				elem, source := collectionSlotMoveV18(stmt, locals, module, imports)
				if elem == nil {
					break
				}
				pos := source.Pos()
				name := fmt.Sprintf("%s%d_%d", collectionSlotMovePrefixV18, pos.Line, pos.Col)
				ref := *elem
				ref.At = pos
				result = append(result, &frontend.LetStmt{
					At: pos, Name: name, Type: ref, Value: source,
				})
				changed = true
				copy := *stmt
				copy.Value = &frontend.IdentExpr{At: pos, Name: name}
				raw = &copy
			case *frontend.IfStmt:
				copy := *stmt
				copy.Then, copy.Else = nested(stmt.Then), nested(stmt.Else)
				raw = &copy
			case *frontend.IfLetStmt:
				copy := *stmt
				copy.Then, copy.Else = nested(stmt.Then), nested(stmt.Else)
				raw = &copy
			case *frontend.WhileStmt:
				copy := *stmt
				copy.Body = nested(stmt.Body)
				raw = &copy
			case *frontend.MatchStmt:
				copy := *stmt
				copy.Cases = append([]frontend.MatchCase(nil), stmt.Cases...)
				for i := range copy.Cases {
					copy.Cases[i].Body = nested(copy.Cases[i].Body)
				}
				raw = &copy
			}
			result = append(result, raw)
		}
		return result
	}
	body := walk(fn.Body)
	// The pass repeats after node-keyed facts exist; a no-op keeps every node.
	if changed {
		fn.Body = body
	}
}

// collectionSlotMoveElemRefV18 returns the element type of a local collection
// whose plain element holds owned leaves, or nil. Enum, optional and nested
// elements have their own put and take successors.
func collectionSlotMoveElemRefV18(
	stmt *frontend.LetStmt, types map[string]*TypeInfo, module string, imports map[string]string,
) *frontend.TypeRef {
	var elem *frontend.TypeRef
	switch {
	case stmt.Type.Kind == frontend.TypeRefSlice && stmt.Type.Elem != nil:
		elem = stmt.Type.Elem
	case stmt.Type.Name == "" && stmt.Type.Elem == nil:
		call, ok := stmt.Value.(*frontend.CallExpr)
		if !ok || !collectionNewBuiltinV1(call.Name) || len(call.TypeArgs) != 1 {
			return nil
		}
		elem = &call.TypeArgs[0]
	default:
		return nil
	}
	ref := *elem
	name, err := resolveTypeName(&ref, module, imports)
	if err != nil {
		return nil
	}
	root := types["[]"+name]
	if root == nil || root.CollectionElement == nil ||
		root.CollectionElement.EnumV7 != nil || root.CollectionElement.OptionalV4 != nil ||
		root.CollectionElement.NestedV7 != nil || len(root.CollectionElement.OwnedLeaves) == 0 {
		return nil
	}
	return elem
}

// collectionSlotMoveV18 matches `xs[i] = ys[j]` on two recorded local roots
// of one element type, with each index a literal, a local, or a local plus or
// minus a constant.
func collectionSlotMoveV18(
	stmt *frontend.AssignStmt, locals map[string]*frontend.TypeRef,
	module string, imports map[string]string,
) (*frontend.TypeRef, *frontend.IndexExpr) {
	if stmt == nil || stmt.CompoundValue != nil || stmt.Op != 0 {
		return nil, nil
	}
	target, indexed := stmt.Target.(*frontend.IndexExpr)
	source, moved := stmt.Value.(*frontend.IndexExpr)
	if !indexed || !moved || source.At == stmt.At {
		return nil, nil
	}
	targetBase, named := target.Base.(*frontend.IdentExpr)
	sourceBase, sourceNamed := source.Base.(*frontend.IdentExpr)
	if !named || !sourceNamed || locals[targetBase.Name] == nil ||
		locals[sourceBase.Name] == nil {
		return nil, nil
	}
	if !collectionSlotMoveIndexV18(target.Index) || !collectionSlotMoveIndexV18(source.Index) {
		return nil, nil
	}
	targetRef, sourceRef := *locals[targetBase.Name], *locals[sourceBase.Name]
	targetName, targetErr := resolveTypeName(&targetRef, module, imports)
	sourceName, sourceErr := resolveTypeName(&sourceRef, module, imports)
	if targetErr != nil || sourceErr != nil || targetName != sourceName {
		return nil, nil
	}
	return locals[sourceBase.Name], source
}

func collectionSlotMoveIndexV18(index frontend.Expr) bool {
	switch value := index.(type) {
	case *frontend.NumberExpr, *frontend.IdentExpr:
		return true
	case *frontend.BinaryExpr:
		_, _, ok := collectionSymbolicOffsetV18(value)
		return ok
	}
	return false
}

// collectionSymbolicOffsetV18 reads `b + k` or `b - k` with k a nonzero
// plain integer literal below the offset limit.
func collectionSymbolicOffsetV18(expr *frontend.BinaryExpr) (string, int64, bool) {
	if expr == nil || expr.Op != frontend.TokenPlus && expr.Op != frontend.TokenMinus {
		return "", 0, false
	}
	id, named := expr.Left.(*frontend.IdentExpr)
	k, literal := expr.Right.(*frontend.NumberExpr)
	if !named || !literal || k.Literal.Suffix != 0 || k.Literal.MagnitudeU64 == 0 ||
		k.Literal.MagnitudeU64 >= collectionSymbolicOffsetLimitV18 {
		return "", 0, false
	}
	offset := int64(k.Literal.MagnitudeU64)
	if expr.Op == frontend.TokenMinus {
		offset = -offset
	}
	return id.Name, offset, true
}

// collectionMoveSlotKeyV18 extends collectionSlotKeyV1 for the take, put and
// empty-slot read proofs of this flow only. Over a plain collection root it
// admits `b + k` over a symbolic index, and a mutable local index in a
// function without closures. Every
// assignment to such an index and every call that names it is refused while
// one of its holes is open (rejectSymbolicHoleMutationV2), and no hole stays
// open across a loop head, so the index holds one value from take to put.
func (f *collectionOwnershipFlowV1) collectionMoveSlotKeyV18(
	root string, index frontend.Expr,
) (string, bool) {
	if key, ok := f.collectionSlotKeyV1(root, index); ok {
		return key, true
	}
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 || !f.plainCollectionRootV18(root) {
		return "", false
	}
	name, offset := "", int64(0)
	switch value := index.(type) {
	case *frontend.IdentExpr:
		name = value.Name
	case *frontend.BinaryExpr:
		var ok bool
		name, offset, ok = collectionSymbolicOffsetV18(value)
		if !ok {
			return "", false
		}
	default:
		return "", false
	}
	if !f.stableSymbolicIndexV18(name) {
		return "", false
	}
	if offset == 0 {
		return root + "[$" + name + "]", true
	}
	return root + "[$" + name + "+" + strconv.FormatInt(offset, 10) + "]", true
}

// plainCollectionRootV18 reports a local or parameter collection variable
// whose plain element holds owned leaves. Enum, optional and nested elements
// and collections reached through fields keep the keys of their own flows.
func (f *collectionOwnershipFlowV1) plainCollectionRootV18(root string) bool {
	if collectionRootVariableV1(root) != root {
		return false
	}
	local, found := f.locals[root]
	if !found {
		return false
	}
	info := f.types[local.TypeName]
	if info == nil || info.CollectionElement == nil {
		return false
	}
	elem := info.CollectionElement
	return elem.EnumV7 == nil && elem.OptionalV4 == nil && elem.NestedV7 == nil &&
		len(elem.OwnedLeaves) != 0
}

// stableSymbolicIndexV18 admits an immutable local, a parameter, or a mutable
// local of a closure-free function, each bound in one scope only.
func (f *collectionOwnershipFlowV1) stableSymbolicIndexV18(name string) bool {
	if len(f.state.localScopeSets[name]) > 1 {
		return false
	}
	if _, parameter := f.params[name]; parameter {
		return true
	}
	local, found := f.locals[name]
	if !found {
		return false
	}
	return !local.Mutable || f.closureFreeV18
}

// rejectMutableIndexHoleAtExitV18 keeps a slot taken through a mutable local
// index inside the statements that restore it: such a hole closes before
// every return, throw and fall-through exit of the function.
func (f *collectionOwnershipFlowV1) rejectMutableIndexHoleAtExitV18(
	holes collectionHoleSetV1,
) error {
	for _, key := range sortedCollectionHoleKeysV1(holes) {
		name, _, symbolic := collectionSymbolicKeyPartsV18(key)
		if !symbolic {
			continue
		}
		if _, parameter := f.params[name]; parameter {
			continue
		}
		if local, found := f.locals[name]; found && local.Mutable {
			return ownershipDiagnosticf(holes[key].at, collectionStableIndexDiagnosticV2)
		}
	}
	return nil
}

// collectionSymbolicKeyPartsV18 splits a symbolic key into its index name and
// constant offset. A literal key returns ok false.
func collectionSymbolicKeyPartsV18(key string) (string, int64, bool) {
	_, index, ok := strings.Cut(key, "[$")
	if !ok || !strings.HasSuffix(index, "]") {
		return "", 0, false
	}
	index = strings.TrimSuffix(index, "]")
	name, raw, shifted := strings.Cut(index, "+")
	if !shifted {
		return name, 0, name != ""
	}
	offset, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || offset == 0 || name == "" {
		return "", 0, false
	}
	return name, offset, true
}

// collectionSymbolicKeysDisjointV18 reports keys of one index name with
// different constant offsets: distinct slots by construction.
func collectionSymbolicKeysDisjointV18(left, right string) bool {
	leftName, leftOffset, leftOK := collectionSymbolicKeyPartsV18(left)
	rightName, rightOffset, rightOK := collectionSymbolicKeyPartsV18(right)
	return leftOK && rightOK && leftName == rightName && leftOffset != rightOffset
}

func functionHasClosureV18(fn *frontend.FuncDecl) bool {
	if fn == nil {
		return false
	}
	found := false
	visit := func(expr frontend.Expr) (frontend.Expr, error) {
		found = found || exprHasClosureV18(expr)
		return expr, nil
	}
	_ = visitClosureExprsV7(reflect.ValueOf(fn.Body), visit)
	return found
}

func exprHasClosureV18(expr frontend.Expr) bool {
	if _, closure := expr.(*frontend.ClosureExpr); closure {
		return true
	}
	found := false
	visit := func(child frontend.Expr) (frontend.Expr, error) {
		found = found || exprHasClosureV18(child)
		return child, nil
	}
	_ = visitClosureExprsV7(reflect.ValueOf(expr), visit)
	return found
}

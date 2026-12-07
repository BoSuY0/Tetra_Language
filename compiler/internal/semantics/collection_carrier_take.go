package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// ManagedBackingTake identifies the one owned element removed from a checked
// backing. The caller lends the backing and gets that same claim back.
type ManagedBackingTake struct {
	Parameter int
	Backing   FieldInfo
	Index     *frontend.IndexExpr
	Result    string
	ReturnAt  frontend.Position
}

func managedBackingOptionalFrame(
	sig FuncSig, types map[string]*TypeInfo,
) (int, FieldInfo, bool) {
	if !managedBackingLocalFrame(sig) {
		return 0, FieldInfo{}, false
	}
	index, moved, single := managedBackingParameters(sig, types)
	if !single || moved >= 0 {
		return 0, FieldInfo{}, false
	}
	field, found := ManagedBackingField(sig.ParamTypes[index], types)
	result := types[sig.ReturnType]
	if !found || result == nil || result.Kind != TypeOptional ||
		field.TypeName != "[]"+result.ElemType {
		return 0, FieldInfo{}, false
	}
	return index, field, true
}

// ManagedBackingTakeResult identifies a checked optional element result.
// Its owner lanes are distinct from the authenticated inout backing.
func ManagedBackingTakeResult(sig FuncSig, types map[string]*TypeInfo) (int, FieldInfo, bool) {
	index, field, found := managedBackingOptionalFrame(sig, types)
	return index, field, found && InoutOwnedReleaseWritebackV1(sig, index) &&
		managedBackingIdentityPath(sig, index) == field.Name
}

// ProveManagedBackingTake admits one final take from a prefix or circular
// range, followed by publishing its new length. Before the take the frame
// may return none. A prefix may move a live element to its tail.
func ProveManagedBackingTake(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (ManagedBackingTake, bool) {
	refused := ManagedBackingTake{}
	if sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedAggregateTransferV1 {
		sig.ReleaseLifecycleUnsupported = ""
	}
	param, field, supported := managedBackingOptionalFrame(sig, types)
	if !supported || fn == nil || fn.Closure || param >= len(fn.Params) ||
		fn.Params[param].Ownership != "inout" || len(fn.Body) < 5 {
		return refused, false
	}
	root := fn.Params[param].Name
	takeAt := len(fn.Body) - 3
	var head *frontend.AssignStmt
	if step, assigned := fn.Body[takeAt].(*frontend.AssignStmt); assigned {
		head, takeAt = step, takeAt-1
	}
	lastAt := 0
	for ; lastAt < takeAt; lastAt++ {
		guard, guarded := fn.Body[lastAt].(*frontend.IfStmt)
		if !guarded {
			break
		}
		if len(guard.Then) != 1 || len(guard.Else) != 0 ||
			!OwnedSliceBranchPlainReadV2(guard.Cond) {
			return refused, false
		}
		ret, returned := guard.Then[0].(*frontend.ReturnStmt)
		if !returned {
			return refused, false
		}
		if _, none := ret.Value.(*frontend.NoneLitExpr); !none {
			return refused, false
		}
	}
	if lastAt == 0 || lastAt == takeAt {
		return refused, false
	}
	last, lastOK := fn.Body[lastAt].(*frontend.LetStmt)
	value, valueOK := fn.Body[takeAt].(*frontend.LetStmt)
	shrink, shrinkOK := fn.Body[len(fn.Body)-2].(*frontend.AssignStmt)
	ret, retOK := fn.Body[len(fn.Body)-1].(*frontend.ReturnStmt)
	if !lastOK || !valueOK || !shrinkOK || !retOK || last.Mutable || value.Mutable ||
		shrink.CompoundValue != nil || !collectionFieldIdentV1(shrink.Value, last.Name) ||
		!collectionFieldIdentV1(ret.Value, value.Name) {
		return refused, false
	}
	minus, subtracts := last.Value.(*frontend.BinaryExpr)
	index, indexed := value.Value.(*frontend.IndexExpr)
	if !subtracts || minus.Op != frontend.TokenMinus || !indexed {
		return refused, false
	}
	one, literal := minus.Right.(*frontend.NumberExpr)
	length, _ := aggregateCollectionBirthPathV1(minus.Left)
	target, _ := aggregateCollectionBirthPathV1(shrink.Target)
	backing, _ := aggregateCollectionBirthPathV1(index.Base)
	member, direct := strings.CutPrefix(length, root+".")
	carrier := types[sig.ParamTypes[param]]
	if !literal || !one.IsUnsuffixedMagnitude(1) || length != target || !direct ||
		carrier.FieldMap[member].TypeName != "i32" || backing != joinResourcePath(root, field.Name) {
		return refused, false
	}
	beforeTake := fn.Body[lastAt+1 : takeAt]
	if head == nil && collectionFieldIdentV1(index.Index, last.Name) {
		identity := len(beforeTake) == 1 && managedBackingIdentityStep(
			beforeTake[0], backing, field.TypeName, funcs, types, module, imports,
		)
		if !identity && !managedBackingRotateTail(beforeTake, backing, last.Name) {
			return refused, false
		}
	} else if len(beforeTake) != 1 ||
		!managedRingTake(beforeTake[0], index, head, backing, root, length, last.Name, carrier) {
		return refused, false
	}
	return ManagedBackingTake{
		Parameter: param, Backing: field, Index: index, Result: value.Name, ReturnAt: ret.At,
	}, true
}

// The optional loop moves the selected record to the last live slot by
// exchanging adjacent live records. Each exchange checks both positions.
func managedBackingRotateTail(body []frontend.Stmt, backing, last string) bool {
	if len(body) == 0 {
		return true
	}
	if len(body) != 2 {
		return false
	}
	cursor, initialized := body[0].(*frontend.LetStmt)
	loop, repeated := body[1].(*frontend.WhileStmt)
	if !initialized || !cursor.Mutable || !repeated || len(loop.Body) != 2 ||
		!OwnedSliceBranchPlainReadV2(cursor.Value) {
		return false
	}
	bound, compared := loop.Cond.(*frontend.BinaryExpr)
	swap, called := loop.Body[0].(*frontend.ExprStmt)
	advance, assigned := loop.Body[1].(*frontend.AssignStmt)
	if !compared || bound.Op != frontend.TokenLess || !called || !assigned ||
		!collectionFieldIdentV1(bound.Left, cursor.Name) ||
		!collectionFieldIdentV1(bound.Right, last) ||
		!collectionFieldIdentV1(advance.Target, cursor.Name) || advance.Op != frontend.TokenPlus {
		return false
	}
	step, increment := advance.CompoundValue.(*frontend.NumberExpr)
	call, direct := swap.Expr.(*frontend.CallExpr)
	if !increment || !step.IsUnsuffixedMagnitude(1) || !direct || call.Name != collectionSwapBuiltin ||
		len(call.Args) != 3 || len(call.ArgLabels) != 0 || len(call.TypeArgs) != 0 {
		return false
	}
	base, _ := aggregateCollectionBirthPathV1(call.Args[0])
	next, addition := call.Args[2].(*frontend.BinaryExpr)
	if base != backing || !collectionFieldIdentV1(call.Args[1], cursor.Name) ||
		!addition || next.Op != frontend.TokenPlus || !collectionFieldIdentV1(next.Left, cursor.Name) {
		return false
	}
	one, literal := next.Right.(*frontend.NumberExpr)
	return literal && one.IsUnsuffixedMagnitude(1)
}

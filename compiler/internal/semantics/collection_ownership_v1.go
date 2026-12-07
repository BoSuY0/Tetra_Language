package semantics

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const (
	collectionInoutRestoreDiagnosticV1 = "inout collection element must be restored on every exit"
	collectionEmptyMoveDiagnosticV1    = "collection element must be restored before moving collection"
)

const collectionAliasDiagnosticV1 = "collection element take requires " +
	"unaliased collection ownership"

// A collection in a struct field takes slot proofs only when its struct was
// built in this function from owned values, or arrives inout.
const (
	collectionFieldTakeDiagnosticV1 = "collection element take through a struct field " +
		"requires local or inout struct ownership"
	collectionFieldPutDiagnosticV1 = "collection element put through a struct field " +
		"requires local or inout struct ownership"
)

// collectionLoopWalkLimitV1 bounds the walks of one loop body. Each further
// walk only weakens ownership, so the fixed point comes early.
const collectionLoopWalkLimitV1 = 16

type collectionOwnershipFlowV1 struct {
	locals     map[string]LocalInfo
	globals    map[string]GlobalInfo
	funcs      map[string]FuncSig
	types      map[string]*TypeInfo
	module     string
	imports    map[string]string
	state      *regionState
	owners     map[string]string
	aliases    map[string]map[string]bool
	params     map[string]string
	loops      []*collectionLoopFrameV1
	returnType string
	// defers holds, per enclosing block, the defer statements registered so
	// far. A block runs its own defers when it falls through and every
	// enclosing frame's defers when it returns or throws.
	defers [][]*frontend.DeferStmt
	// deferReplay is set while a deferred body is replayed against the holes
	// of one exit, so the replay does not replay pending defers again.
	deferReplay bool
	// closureFreeV18 is set when the function holds no closure, so no
	// callable can write a mutable local index (collectionMoveSlotKeyV18).
	closureFreeV18 bool
}

const collectionDeferHoleDiagnosticV1 = "deferred body observes a collection " +
	"element that is still taken at this exit"

// collectionLoopFrameV1 collects the ownership facts that leave one loop
// body early: a continue carries them back to the loop head, and a break
// carries them past the loop.
type collectionLoopFrameV1 struct {
	continues []map[string]string
	breaks    []map[string]string
}

// collectionHoleV1 is one empty slot of a collection. root is the variable
// that owns the collection, and path names the collection: the root itself,
// or a struct field path under it. collectionType is the type of that
// collection, or "" when it is unknown. observers are the other variables
// that may hold a view of the same collection; none of them may be used while
// the hole is open, because no proof says which slots such a view reads.
type collectionHoleV1 struct {
	at             frontend.Position
	mustRestore    bool
	root           string
	path           string
	collectionType string
	observers      map[string]bool
}

type collectionHoleSetV1 map[string]collectionHoleV1

func validateCollectionOwnershipV1(
	fn *frontend.FuncDecl,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if fn == nil || state == nil || !state.canonicalAggregateReleaseV1 {
		return nil
	}
	flow := collectionOwnershipFlowV1{
		locals:     locals,
		globals:    globals,
		funcs:      funcs,
		types:      types,
		module:     module,
		imports:    imports,
		state:      state,
		owners:     make(map[string]string),
		aliases:    make(map[string]map[string]bool),
		params:     make(map[string]string),
		returnType: fn.ReturnType.Name,
	}
	flow.closureFreeV18 = !functionHasClosureV18(fn)
	seedHeapEnumFrameFactsV10c(&flow, fn)
	if err := validateCollectionOptionalSourcesV4(&flow, fn); err != nil {
		return err
	}
	for _, param := range fn.Params {
		flow.params[param.Name] = param.Type.Name
		if flow.ownershipRootTypeV1(param.Type.Name) {
			flow.owners[param.Name] = semanticNormalizeOwnership(param.Ownership)
		}
	}
	if err := validateCollectionNestedSourcesV7(&flow, fn); err != nil {
		return err
	}
	if err := validateCollectionEnumSourcesV8(&flow, fn); err != nil {
		return err
	}
	holes, exits, err := flow.walkStmts(fn.Body, collectionHoleSetV1{})
	if err != nil {
		return err
	}
	if !exits {
		if err := flow.rejectMutableIndexHoleAtExitV18(holes); err != nil {
			return err
		}
	}
	// Every exit statement already proved its own restoration.
	if !exits && collectionHasRequiredRestorationV1(holes) {
		return collectionRestoreErrorV1(firstCollectionHolePosV1(holes))
	}
	return nil
}

// walkStmts returns the holes open after stmts and whether every path
// through stmts left by return, throw, break or continue. A terminated block
// contributes nothing to the join that follows it.
func (f *collectionOwnershipFlowV1) walkStmts(
	stmts []frontend.Stmt,
	holes collectionHoleSetV1,
) (collectionHoleSetV1, bool, error) {
	current := cloneCollectionHolesV1(holes)
	terminated := false
	frame := len(f.defers)
	f.defers = append(f.defers, nil)
	defer func() { f.defers = f.defers[:frame] }()
	for _, raw := range stmts {
		if err := f.rejectSymbolicHoleMutationV2(raw, current); err != nil {
			return nil, false, err
		}
		for _, expr := range collectionStmtReadsV1(raw) {
			if err := f.rejectAliasUseV1(expr, current); err != nil {
				return nil, false, err
			}
			if err := f.rejectReadFromEmptyCollectionSlotV1(expr, current); err != nil {
				return nil, false, err
			}
		}
		for _, expr := range collectionStmtMoveValuesV1(raw) {
			if collectionValueCarriesHoleV1(expr, current) {
				return nil, false, ownershipDiagnosticf(expr.Pos(), collectionEmptyMoveDiagnosticV1)
			}
		}
		var err error
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			if err = f.rejectCollectionCallWithHoleV1(stmt.Value, current); err != nil {
				return nil, false, err
			}
			if index := directCollectionIndexV1(stmt.Value); index != nil &&
				f.typeOwnsCollectionLeavesV1(f.locals[stmt.Name].TypeName) {
				current, err = f.recordTakeV1(index, current)
				if err != nil {
					return nil, false, err
				}
			}
			f.recordCollectionLocalV1(stmt)
		case *frontend.AssignStmt:
			if err = f.rejectCollectionCallWithHoleV1(stmt.Value, current); err != nil {
				return nil, false, err
			}
			if source := directCollectionIndexV1(stmt.Value); source != nil &&
				f.indexOwnsCollectionLeavesV1(source) {
				target, local := stmt.Target.(*frontend.IdentExpr)
				if !local || !f.typeOwnsCollectionLeavesV1(f.locals[target.Name].TypeName) {
					return nil, false, ownershipDiagnosticf(
						source.At, "collection element take requires a local destination",
					)
				}
				current, err = f.recordTakeV1(source, current)
				if err != nil {
					return nil, false, err
				}
			}
			if index, ok := stmt.Target.(*frontend.IndexExpr); ok &&
				(f.indexOwnsCollectionLeavesV1(index) ||
					f.indexRestoresCollectionHoleV1(index, current)) {
				if err = f.rejectCollectionCallWithHoleV1(index.Index, current); err != nil {
					return nil, false, err
				}
				current, err = f.recordPutV1(index, current)
				if err != nil {
					return nil, false, err
				}
			}
			if target, ok := stmt.Target.(*frontend.IdentExpr); ok &&
				f.ownershipRootTypeV1(f.locals[target.Name].TypeName) {
				owner := f.collectionBindingOwnershipV1(
					f.locals[target.Name].TypeName, stmt.Value,
				)
				if owner == "" {
					owner = "borrow"
				}
				f.owners[target.Name] = owner
				if source, ok := stmt.Value.(*frontend.IdentExpr); ok && owner == "borrow" {
					f.recordCollectionAliasV1(target.Name, source.Name)
				}
			}
			if target, ok := stmt.Target.(*frontend.FieldAccessExpr); ok {
				f.recordFieldAssignOwnershipV1(target, stmt.Value)
			}
		case *frontend.ReturnStmt:
			if err = f.rejectCollectionCallWithHoleV1(stmt.Value, current); err != nil {
				return nil, false, err
			}
			if index := directCollectionIndexV1(stmt.Value); index != nil &&
				f.typeOwnsCollectionLeavesV1(f.functionReturnTypeV1()) {
				current, err = f.recordTakeV1(index, current)
				if err != nil {
					return nil, false, err
				}
			}
			if err = f.rejectMutableIndexHoleAtExitV18(current); err != nil {
				return nil, false, err
			}
			if collectionHasRequiredRestorationV1(current) {
				return nil, false, collectionRestoreErrorV1(stmt.At)
			}
			if err = f.replayPendingDefersV1(current, stmt.At, 0); err != nil {
				return nil, false, err
			}
			terminated = true
		case *frontend.ThrowStmt:
			if err = f.rejectMutableIndexHoleAtExitV18(current); err != nil {
				return nil, false, err
			}
			if collectionHasRequiredRestorationV1(current) {
				return nil, false, collectionRestoreErrorV1(stmt.At)
			}
			if err = f.rejectCollectionCallWithHoleV1(stmt.Value, current); err != nil {
				return nil, false, err
			}
			if err = f.replayPendingDefersV1(current, stmt.At, 0); err != nil {
				return nil, false, err
			}
			terminated = true
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			if len(current) != 0 {
				return nil, false, collectionRestoreErrorV1(raw.Pos())
			}
			if len(f.loops) != 0 {
				frame := f.loops[len(f.loops)-1]
				if _, ok := raw.(*frontend.BreakStmt); ok {
					frame.breaks = append(frame.breaks, cloneCollectionOwnersV1(f.owners))
				} else {
					frame.continues = append(
						frame.continues, cloneCollectionOwnersV1(f.owners),
					)
				}
			}
			terminated = true
		case *frontend.IfStmt:
			if err = f.rejectCollectionCallWithHoleV1(stmt.Cond, current); err != nil {
				return nil, false, err
			}
			var exits bool
			current, exits, err = f.walkBranchesV1(stmt.Then, stmt.Else, current, stmt.At)
			if err != nil {
				return nil, false, err
			}
			terminated = terminated || exits
		case *frontend.IfLetStmt:
			if err = f.rejectCollectionCallWithHoleV1(stmt.Value, current); err != nil {
				return nil, false, err
			}
			var exits bool
			current, exits, err = f.walkBranchesV1(stmt.Then, stmt.Else, current, stmt.At)
			if err != nil {
				return nil, false, err
			}
			terminated = terminated || exits
		case *frontend.WhileStmt:
			if len(current) != 0 {
				return nil, false, collectionRestoreErrorV1(stmt.At)
			}
			if err = f.rejectCollectionCallWithHoleV1(stmt.Cond, current); err != nil {
				return nil, false, err
			}
			if err = f.walkLoopBodyV1(stmt.Body, current, stmt.At); err != nil {
				return nil, false, err
			}
		case *frontend.ForRangeStmt:
			if len(current) != 0 {
				return nil, false, collectionRestoreErrorV1(stmt.At)
			}
			for _, expr := range []frontend.Expr{stmt.Iterable, stmt.Start, stmt.End} {
				if err = f.rejectCollectionCallWithHoleV1(expr, current); err != nil {
					return nil, false, err
				}
			}
			if err = f.walkLoopBodyV1(stmt.Body, current, stmt.At); err != nil {
				return nil, false, err
			}
		case *frontend.MatchStmt:
			if err = f.rejectCollectionCallWithHoleV1(stmt.Value, current); err != nil {
				return nil, false, err
			}
			for _, arm := range stmt.Cases {
				if err = f.rejectAliasUseV1(arm.Guard, current); err != nil {
					return nil, false, err
				}
				if err = f.rejectReadFromEmptyCollectionSlotV1(arm.Guard, current); err != nil {
					return nil, false, err
				}
			}
			var exits bool
			current, exits, err = f.walkMatchBranchesV1(stmt, current)
			if err != nil {
				return nil, false, err
			}
			terminated = terminated || exits
		case *frontend.DeferStmt:
			if len(current) != 0 {
				return nil, false, collectionRestoreErrorV1(stmt.At)
			}
			// A deferred body runs at exit; its assignments do not reach the
			// statements that follow it.
			owners := cloneCollectionOwnersV1(f.owners)
			deferHoles, _, walkErr := f.walkStmts(stmt.Body, collectionHoleSetV1{})
			f.owners = owners
			if walkErr != nil {
				return nil, false, walkErr
			}
			if len(deferHoles) != 0 {
				return nil, false, collectionRestoreErrorV1(stmt.At)
			}
			f.defers[frame] = append(f.defers[frame], stmt)
		case *frontend.UnsafeStmt:
			var exits bool
			current, exits, err = f.walkStmts(stmt.Body, current)
			if err != nil {
				return nil, false, err
			}
			terminated = terminated || exits
		case *frontend.IslandStmt:
			if err = f.rejectCollectionCallWithHoleV1(stmt.Size, current); err != nil {
				return nil, false, err
			}
			var exits bool
			current, exits, err = f.walkStmts(stmt.Body, current)
			if err != nil {
				return nil, false, err
			}
			terminated = terminated || exits
		default:
			for _, expr := range collectionStmtCallExprsV1(raw) {
				if err = f.rejectCollectionCallWithHoleV1(expr, current); err != nil {
					return nil, false, err
				}
			}
		}
	}
	if !terminated && len(stmts) != 0 {
		// The block falls through: only its own defers run here.
		if err := f.replayPendingDefersV1(current, stmts[len(stmts)-1].Pos(), frame); err != nil {
			return nil, false, err
		}
	}
	return current, terminated, nil
}

// replayPendingDefersV1 walks every defer registered in the frames from
// first outward against the holes open at one exit. The registration walk
// saw an empty hole set, but a deferred body runs at the exit, after any
// take that followed it, so a slot it reads may be empty by then. The replay
// applies only to an explicit V2 memory runtime build; the default lane's
// auto collection route keeps its behavior.
func (f *collectionOwnershipFlowV1) replayPendingDefersV1(
	holes collectionHoleSetV1,
	exit frontend.Position,
	first int,
) error {
	if len(holes) == 0 || f.deferReplay || !aggregateCollectionRulesV1(f.state) {
		return nil
	}
	pending := make([]*frontend.DeferStmt, 0)
	for frame := len(f.defers) - 1; frame >= first; frame-- {
		for i := len(f.defers[frame]) - 1; i >= 0; i-- {
			pending = append(pending, f.defers[frame][i])
		}
	}
	for _, stmt := range pending {
		owners := cloneCollectionOwnersV1(f.owners)
		f.deferReplay = true
		_, _, err := f.walkStmts(stmt.Body, cloneCollectionHolesV1(holes))
		f.deferReplay = false
		f.owners = owners
		if err != nil {
			return ownershipDiagnosticf(
				exit,
				"%s (defer at %s)",
				collectionDeferHoleDiagnosticV1,
				frontend.FormatPos(stmt.At),
			)
		}
	}
	return nil
}

// walkLoopBodyV1 checks one loop body. The body runs again with the
// ownership its fall-through end and its continue statements leave behind,
// so the loop head joins those with the entry facts until they settle. The
// statements after the loop see the settled head joined with every break.
func (f *collectionOwnershipFlowV1) walkLoopBodyV1(
	body []frontend.Stmt,
	holes collectionHoleSetV1,
	pos frontend.Position,
) error {
	entry := cloneCollectionOwnersV1(f.owners)
	head := entry
	for walk := 0; walk < collectionLoopWalkLimitV1; walk++ {
		f.owners = cloneCollectionOwnersV1(head)
		frame := &collectionLoopFrameV1{}
		f.loops = append(f.loops, frame)
		loopHoles, exits, err := f.walkStmts(body, holes)
		f.loops = f.loops[:len(f.loops)-1]
		if err != nil {
			return err
		}
		if !exits && len(loopHoles) != 0 {
			return collectionRestoreErrorV1(pos)
		}
		back := append([]map[string]string{entry}, frame.continues...)
		if !exits {
			back = append(back, f.owners)
		}
		next := joinCollectionOwnersV1(back...)
		if sameCollectionOwnersV1(next, head) {
			exitsAt := append([]map[string]string{head}, frame.breaks...)
			f.owners = joinCollectionOwnersV1(exitsAt...)
			return nil
		}
		head = next
	}
	// Ownership that has not settled cannot back a slot proof.
	return collectionRestoreErrorV1(pos)
}

func (f *collectionOwnershipFlowV1) recordTakeV1(
	index *frontend.IndexExpr,
	holes collectionHoleSetV1,
) (collectionHoleSetV1, error) {
	root, owner, ok := f.collectionIndexRootV1(index)
	rootVar := collectionRootVariableV1(root)
	if ok && root != rootVar && !collectionFieldRootOwnershipV1(owner) {
		return nil, ownershipDiagnosticf(index.At, collectionFieldTakeDiagnosticV1)
	}
	if !ok || owner == "borrow" || owner == "" {
		return nil, ownershipDiagnosticf(
			index.At,
			"collection element take requires consume, inout, or local ownership",
		)
	}
	key, ok := f.collectionMoveSlotKeyV18(root, index.Index)
	if !ok {
		return nil, ownershipDiagnosticf(
			index.At,
			"collection element take requires a stable index",
		)
	}
	if _, duplicate := holes[key]; duplicate {
		return nil, ownershipDiagnosticf(index.At, "collection element is already empty")
	}
	if err := f.rejectSymbolicSlotConflictV2(root, key, holes, index.At); err != nil {
		return nil, err
	}
	collectionType, err := inferExprTypeForDecl(
		index.Base, f.locals, f.globals, f.funcs, f.types, f.module, f.imports,
	)
	if err != nil {
		collectionType = ""
	}
	f.state.collectionTakeExprs[index] = true
	holes = cloneCollectionHolesV1(holes)
	holes[key] = collectionHoleV1{
		at:             index.At,
		mustRestore:    owner == "inout" && f.state.managedBackingTake != index,
		root:           rootVar,
		path:           root,
		collectionType: collectionType,
		observers:      f.collectionObserversV1(rootVar, collectionType),
	}
	return holes, nil
}

// collectionFieldRootOwnershipV1 reports whether a struct variable with this
// ownership may back slot proofs for the collections in its fields. A local
// struct was built here from owned values. An inout struct must be restored
// before every exit and admits no call while a slot is empty. A consumed
// struct, or one a call returned, carries no proof that its fields hold
// collections nothing else names: a struct literal retires only the owned
// locals it reads, so a borrowed or inout collection it read is still named
// by the caller. On an explicit V2 build validateAggregateCollectionBoundaryV1
// refuses such a signature before this flow runs.
func collectionFieldRootOwnershipV1(owner string) bool {
	return owner == "local" || owner == "inout"
}

func (f *collectionOwnershipFlowV1) recordPutV1(
	index *frontend.IndexExpr,
	holes collectionHoleSetV1,
) (collectionHoleSetV1, error) {
	root, owner, ok := f.collectionIndexRootV1(index)
	if ok && root != collectionRootVariableV1(root) &&
		!collectionFieldRootOwnershipV1(owner) {
		return nil, ownershipDiagnosticf(index.At, collectionFieldPutDiagnosticV1)
	}
	if !ok || owner == "borrow" || owner == "" {
		return nil, ownershipDiagnosticf(
			index.At,
			"collection element put requires inout or local ownership",
		)
	}
	key, stable := f.collectionMoveSlotKeyV18(root, index.Index)
	if !stable {
		if len(holes) != 0 {
			return nil, collectionRestoreErrorV1(index.At)
		}
		return holes, nil
	}
	if err := f.rejectSymbolicSlotConflictV2(root, key, holes, index.At); err != nil {
		return nil, err
	}
	out := cloneCollectionHolesV1(holes)
	delete(out, key)
	return out, nil
}

// indexRestoresCollectionHoleV1 reports whether an assignment into a collection
// slot closes a hole an earlier take opened. recordTakeV1 opens a hole whenever
// the taken element type owns collection leaves (typeOwnsCollectionLeavesV1),
// but the restoring put was recorded only when the backing layout reports owned
// leaves (indexOwnsCollectionLeavesV1). A leafless element such as an
// Int-capturing closure record satisfies the take predicate yet carries no
// layout leaf, so its restore was skipped and the hole stayed open, failing a
// later read with "collection element is already empty". Gating the put on an
// open hole for the same stable, non-borrow slot closes it symmetrically and
// records no put where no take ran, so holeless assignments are unaffected.
func (f *collectionOwnershipFlowV1) indexRestoresCollectionHoleV1(
	index *frontend.IndexExpr,
	holes collectionHoleSetV1,
) bool {
	if index == nil || len(holes) == 0 {
		return false
	}
	root, owner, ok := f.collectionIndexRootV1(index)
	if !ok || owner == "borrow" || owner == "" {
		return false
	}
	key, stable := f.collectionMoveSlotKeyV18(root, index.Index)
	if !stable {
		return false
	}
	_, open := holes[key]
	return open
}

// collectionIndexRootV1 names the collection an index expression addresses
// and the ownership its root variable holds. A collection reached through
// struct fields of a variable is keyed by its full path, and its ownership is
// the ownership of that variable: fields are stored inline, so the variable
// owns them.
func (f *collectionOwnershipFlowV1) collectionIndexRootV1(
	index *frontend.IndexExpr,
) (string, string, bool) {
	if index == nil {
		return "", "", false
	}
	root, fields, _, ok := splitFieldPath(index.Base)
	if !ok {
		return "", "", false
	}
	path := root
	if len(fields) != 0 {
		path = root + "." + strings.Join(fields, ".")
	}
	if _, global := f.globals[root]; global {
		return path, "borrow", true
	}
	owner, found := f.owners[root]
	if !found {
		if info, local := f.locals[root]; local {
			if f.ownershipRootTypeV1(info.TypeName) {
				owner = "borrow"
				found = true
			}
		}
	}
	return path, owner, found
}

func (f *collectionOwnershipFlowV1) indexOwnsCollectionLeavesV1(
	index *frontend.IndexExpr,
) bool {
	if index == nil {
		return false
	}
	baseType, err := inferExprTypeForDecl(
		index.Base, f.locals, f.globals, f.funcs, f.types, f.module, f.imports,
	)
	if err != nil {
		return false
	}
	layout, ok := collectionTypeLayoutV1(baseType, f.types)
	return ok && len(layout.OwnedLeaves) != 0
}

func (f *collectionOwnershipFlowV1) typeOwnsCollectionLeavesV1(typeName string) bool {
	if f.collectionNestedValueOwnsV7(typeName) {
		return true
	}
	if info := f.types[typeName]; info != nil && info.CollectionValue != nil &&
		(info.CollectionValue.OptionalV4 != nil || info.CollectionValue.EnumV7 != nil) {
		return true
	}
	leaves, ok := OwnedAllocationLeavesV1(typeName, f.types)
	return ok && len(leaves) != 0
}

func (f *collectionOwnershipFlowV1) functionReturnTypeV1() string {
	return f.returnType
}

// ownershipRootTypeV1 reports whether a variable of typeName can own a
// collection whose slots this proof tracks: the collection itself, or a
// struct that stores collections in its fields.
func (f *collectionOwnershipFlowV1) ownershipRootTypeV1(typeName string) bool {
	if ownedStringLeafV7(typeName, f.types) {
		return true
	}
	if _, ok := collectionTypeLayoutV1(typeName, f.types); ok {
		return true
	}
	info := f.types[typeName]
	return info != nil && info.Kind == TypeStruct
}

func (f *collectionOwnershipFlowV1) recordCollectionLocalV1(stmt *frontend.LetStmt) {
	if stmt == nil {
		return
	}
	typeName := f.locals[stmt.Name].TypeName
	if !f.ownershipRootTypeV1(typeName) {
		return
	}
	owner := f.collectionBindingOwnershipV1(typeName, stmt.Value)
	if owner == "" {
		owner = "borrow"
	}
	f.owners[stmt.Name] = owner
	if source, ok := stmt.Value.(*frontend.IdentExpr); ok && owner == "borrow" {
		f.recordCollectionAliasV1(stmt.Name, source.Name)
	}
}

// recordFieldAssignOwnershipV1 demotes a variable to a borrowed view when one
// of its fields that is not a plain scalar receives a value it does not own.
// Its fields then no longer back a slot proof.
func (f *collectionOwnershipFlowV1) recordFieldAssignOwnershipV1(
	target *frontend.FieldAccessExpr,
	value frontend.Expr,
) {
	root, _, _, ok := splitFieldPath(target)
	if !ok {
		return
	}
	if _, tracked := f.owners[root]; !tracked {
		return
	}
	fieldType, err := inferExprTypeForDecl(
		target, f.locals, f.globals, f.funcs, f.types, f.module, f.imports,
	)
	if err != nil {
		fieldType = ""
	} else if f.scalarFieldTypeV1(fieldType) {
		return
	}
	switch f.collectionBindingOwnershipV1(fieldType, value) {
	case "local", "consume":
		return
	}
	f.owners[root] = "borrow"
}

func (f *collectionOwnershipFlowV1) recordCollectionAliasV1(left, right string) {
	if left == "" || right == "" || left == right {
		return
	}
	if f.aliases[left] == nil {
		f.aliases[left] = map[string]bool{}
	}
	if f.aliases[right] == nil {
		f.aliases[right] = map[string]bool{}
	}
	f.aliases[left][right] = true
	f.aliases[right][left] = true
}

// collectionObserversV1 lists every other variable that may hold a view of
// the collection rooted at rootVar: recorded aliases, and every variable
// whose type can carry a collection of the indexed type, or a callable
// that could capture one. The list is a superset of the real aliases; using
// any member while the hole is open is refused. An unknown collectionType
// ("") makes every other variable an observer.
func (f *collectionOwnershipFlowV1) collectionObserversV1(
	rootVar string,
	collectionType string,
) map[string]bool {
	observers := map[string]bool{}
	for alias := range f.aliases[rootVar] {
		observers[alias] = true
	}
	candidates := map[string]string{}
	for name, info := range f.locals {
		candidates[name] = info.TypeName
	}
	for name, typeName := range f.params {
		if _, found := candidates[name]; !found {
			candidates[name] = typeName
		}
	}
	for name, typeName := range candidates {
		if name == rootVar {
			continue
		}
		if f.disjointClosureCollectionRootsV12(rootVar, name, collectionType) {
			continue
		}
		if collectionType == "" || f.localMayHoldCollectionV1(
			name, typeName, collectionType,
		) {
			observers[name] = true
		}
	}
	return observers
}

func (f *collectionOwnershipFlowV1) localMayHoldCollectionV1(
	name, typeName, collectionType string,
) bool {
	if info, found := f.locals[name]; found {
		if info.FunctionValue != "" || info.FunctionParamName != "" ||
			info.GenericFunctionValue || info.FunctionHandleValue ||
			info.FunctionTypeValue || info.CallableContract != nil ||
			len(info.FunctionCaptures) != 0 || len(info.FunctionFields) != 0 ||
			len(info.EnumPayloadFunctions) != 0 || len(info.EnumPayloadFields) != 0 {
			return true
		}
	}
	return f.typeMayHoldCollectionV1(typeName, collectionType, map[string]bool{})
}

// typeMayHoldCollectionV1 reports whether a value of typeName can reach a
// collection of collectionType. Unknown types and types with reference
// semantics (pointers, callables, islands, actors, opaque handles) answer
// yes.
func (f *collectionOwnershipFlowV1) typeMayHoldCollectionV1(
	typeName, collectionType string,
	visiting map[string]bool,
) bool {
	if typeName == "" || typeName == collectionType {
		return true
	}
	if visiting[typeName] {
		return false
	}
	info := f.types[typeName]
	if info == nil {
		return true
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	switch info.Kind {
	case TypeI32, TypeI64, TypeU8, TypeU16, TypeU32, TypeBool, TypeStr:
		return false
	case TypeSlice, TypeArray, TypeOptional:
		return f.typeMayHoldCollectionV1(info.ElemType, collectionType, visiting)
	case TypeStruct:
		for _, field := range info.Fields {
			if field.FunctionTypeValue ||
				f.typeMayHoldCollectionV1(field.TypeName, collectionType, visiting) {
				return true
			}
		}
		return false
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for index, payload := range enumCase.PayloadTypes {
				if index < len(enumCase.PayloadFunctionTypes) &&
					enumCase.PayloadFunctionTypes[index] {
					return true
				}
				if f.typeMayHoldCollectionV1(payload, collectionType, visiting) {
					return true
				}
			}
		}
		return false
	default:
		return true
	}
}

func (f *collectionOwnershipFlowV1) collectionValueOwnershipV1(
	expr frontend.Expr,
) string {
	if owner := f.collectionNestedTakeOwnerV7(expr); owner != "" {
		return owner
	}
	if owner, stringValue := f.stringValueOwnershipV7(expr); stringValue {
		return owner
	}
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return f.owners[value.Name]
	case *frontend.CallExpr:
		name := value.Name
		if resolved, builtin := ResolveBuiltinAlias(name); builtin {
			name = resolved
		}
		if collectionNewBuiltinV1(name) || ownedAllocationSliceBuiltin(name) {
			return "local"
		}
		name, err := resolveCheckedCallName(
			value.Name, f.funcs, f.module, f.imports, value.At,
		)
		if err != nil {
			return ""
		}
		sig, found := f.funcs[name]
		if found && semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
			(sig.ReturnReleaseDescriptor != nil || sig.ReleaseContractLocal) {
			return "local"
		}
	case *frontend.StructLitExpr:
		return f.structLiteralOwnershipV1(value)
	}
	return ""
}

// collectionBindingOwnershipV1 is the ownership a variable or field of
// typeName takes from value. A collection keeps the rules of
// collectionValueOwnershipV1. Any other type, such as a struct, is owned only
// when the value is a struct literal over owned values or a variable that
// already holds one: a struct a call returns or a parameter consumes carries
// no proof about the collections in its fields.
func (f *collectionOwnershipFlowV1) collectionBindingOwnershipV1(
	typeName string,
	value frontend.Expr,
) string {
	if ownedStringLeafV7(typeName, f.types) {
		owner, _ := f.stringValueOwnershipV7(value)
		return owner
	}
	owner := f.collectionValueOwnershipV1(value)
	if owner == "local" && f.collectionNestedValueOwnsV7(typeName) {
		return owner
	}
	if _, collection := collectionTypeLayoutV1(typeName, f.types); collection {
		return owner
	}
	switch value.(type) {
	case *frontend.StructLitExpr, *frontend.IdentExpr:
		if owner == "local" {
			return owner
		}
	}
	return ""
}

// structLiteralOwnershipV1 grants local ownership to a struct literal only
// when every field that is not a plain scalar is initialized from an owned
// value. A field initialized from a borrowed view, such as a borrowed
// collection, would make the struct a view as well.
func (f *collectionOwnershipFlowV1) structLiteralOwnershipV1(
	lit *frontend.StructLitExpr,
) string {
	info := f.types[lit.Type.Name]
	if info == nil || info.Kind != TypeStruct {
		return ""
	}
	for _, field := range lit.Fields {
		declared, found := info.FieldMap[field.Name]
		if !found {
			return ""
		}
		if f.scalarFieldTypeV1(declared.TypeName) {
			continue
		}
		switch f.collectionBindingOwnershipV1(declared.TypeName, field.Value) {
		case "local", "consume":
		default:
			return ""
		}
	}
	return "local"
}

// scalarFieldTypeV1 reports whether typeName is a plain scalar that can
// never reach a collection.
func (f *collectionOwnershipFlowV1) scalarFieldTypeV1(typeName string) bool {
	if ownedStringLeafV7(typeName, f.types) {
		return false
	}
	info := f.types[typeName]
	if info == nil {
		return false
	}
	switch info.Kind {
	case TypeI32, TypeI64, TypeU8, TypeU16, TypeU32, TypeBool, TypeStr:
		return true
	}
	return false
}

func (f *collectionOwnershipFlowV1) walkBranchesV1(
	thenStmts []frontend.Stmt,
	elseStmts []frontend.Stmt,
	holes collectionHoleSetV1,
	pos frontend.Position,
) (collectionHoleSetV1, bool, error) {
	entry := cloneCollectionOwnersV1(f.owners)
	thenHoles, thenExits, err := f.walkStmts(thenStmts, holes)
	if err != nil {
		return nil, false, err
	}
	thenOwners := f.owners
	f.owners = cloneCollectionOwnersV1(entry)
	elseHoles, elseExits, err := f.walkStmts(elseStmts, holes)
	if err != nil {
		return nil, false, err
	}
	elseOwners := f.owners
	switch {
	case thenExits && elseExits:
		f.owners = entry
		return holes, true, nil
	case thenExits:
		f.owners = elseOwners
		return elseHoles, false, nil
	case elseExits:
		f.owners = thenOwners
		return thenHoles, false, nil
	}
	if !sameCollectionHolesV1(thenHoles, elseHoles) {
		return nil, false, collectionRestoreErrorV1(pos)
	}
	f.owners = joinCollectionOwnersV1(thenOwners, elseOwners)
	return joinCollectionHolesV1(thenHoles, elseHoles), false, nil
}

// walkMatchBranchesV1 joins the arms that fall through to the statement
// after the match. A match that is not closed can also skip every arm, so
// its input holes join as one more path.
func (f *collectionOwnershipFlowV1) walkMatchBranchesV1(
	stmt *frontend.MatchStmt,
	holes collectionHoleSetV1,
) (collectionHoleSetV1, bool, error) {
	entry := cloneCollectionOwnersV1(f.owners)
	var joined collectionHoleSetV1
	var owners []map[string]string
	join := func(next collectionHoleSetV1, pos frontend.Position) error {
		if joined == nil {
			joined = next
			return nil
		}
		if !sameCollectionHolesV1(joined, next) {
			return collectionRestoreErrorV1(pos)
		}
		joined = joinCollectionHolesV1(joined, next)
		return nil
	}
	for _, arm := range stmt.Cases {
		if err := f.rejectCollectionCallWithHoleV1(arm.Guard, holes); err != nil {
			return nil, false, err
		}
		f.owners = cloneCollectionOwnersV1(entry)
		armHoles, exits, err := f.walkStmts(arm.Body, holes)
		if err != nil {
			return nil, false, err
		}
		if exits {
			continue
		}
		if err := join(armHoles, arm.At); err != nil {
			return nil, false, err
		}
		owners = append(owners, f.owners)
	}
	if !MatchStatementIsClosedV1(stmt, f.types, f.module, f.imports) {
		if err := join(holes, stmt.At); err != nil {
			return nil, false, err
		}
		owners = append(owners, entry)
	}
	if joined == nil {
		f.owners = entry
		return holes, true, nil
	}
	f.owners = joinCollectionOwnersV1(owners...)
	return joined, false, nil
}

func directCollectionIndexV1(expr frontend.Expr) *frontend.IndexExpr {
	switch value := expr.(type) {
	case *frontend.IndexExpr:
		return value
	case *frontend.TryExpr:
		return directCollectionIndexV1(value.X)
	case *frontend.AwaitExpr:
		return directCollectionIndexV1(value.X)
	default:
		return nil
	}
}

func collectionStmtReadsV1(stmt frontend.Stmt) []frontend.Expr {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return []frontend.Expr{value.Value}
	case *frontend.AssignStmt:
		if index, ok := value.Target.(*frontend.IndexExpr); ok {
			if value.CompoundValue != nil {
				return []frontend.Expr{value.Target, value.Value, value.CompoundValue}
			}
			// The target slot is written, but its base and index are read.
			return []frontend.Expr{index.Base, index.Index, value.Value, value.CompoundValue}
		}
		return []frontend.Expr{value.Target, value.Value, value.CompoundValue}
	case *frontend.ReturnStmt:
		return []frontend.Expr{value.Value}
	case *frontend.ThrowStmt:
		return []frontend.Expr{value.Value}
	case *frontend.IfStmt:
		return []frontend.Expr{value.Cond}
	case *frontend.IfLetStmt:
		return []frontend.Expr{value.Value}
	case *frontend.WhileStmt:
		return []frontend.Expr{value.Cond}
	case *frontend.ForRangeStmt:
		return []frontend.Expr{value.Start, value.End, value.Iterable}
	case *frontend.MatchStmt:
		return []frontend.Expr{value.Value}
	case *frontend.PrintStmt:
		return []frontend.Expr{value.Value}
	case *frontend.ExprStmt:
		return []frontend.Expr{value.Expr}
	case *frontend.ExpectStmt:
		return []frontend.Expr{value.Cond}
	case *frontend.DropStmt:
		return []frontend.Expr{value.Value}
	case *frontend.FreeStmt:
		return []frontend.Expr{value.Value}
	case *frontend.IslandStmt:
		return []frontend.Expr{value.Size}
	default:
		return nil
	}
}

func collectionStmtMoveValuesV1(stmt frontend.Stmt) []frontend.Expr {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return []frontend.Expr{value.Value}
	case *frontend.AssignStmt:
		return []frontend.Expr{value.Value, value.CompoundValue}
	case *frontend.ReturnStmt:
		return []frontend.Expr{value.Value}
	case *frontend.ThrowStmt:
		return []frontend.Expr{value.Value}
	default:
		return nil
	}
}

// collectionValueCarriesHoleV1 reports whether moving expr would move a
// collection with an open hole, either the collection itself or a struct
// whose fields hold it.
func collectionValueCarriesHoleV1(
	expr frontend.Expr,
	holes collectionHoleSetV1,
) bool {
	if expr == nil || len(holes) == 0 {
		return false
	}
	switch value := expr.(type) {
	case *frontend.IdentExpr, *frontend.FieldAccessExpr:
		root, fields, _, ok := splitFieldPath(value)
		if !ok {
			return false
		}
		path := root
		if len(fields) != 0 {
			path = root + "." + strings.Join(fields, ".")
		}
		for key := range holes {
			if strings.HasPrefix(key, path+"[") || strings.HasPrefix(key, path+".") {
				return true
			}
		}
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if collectionValueCarriesHoleV1(field.Value, holes) {
				return true
			}
		}
	case *frontend.TryExpr:
		return collectionValueCarriesHoleV1(value.X, holes)
	case *frontend.AwaitExpr:
		return collectionValueCarriesHoleV1(value.X, holes)
	case *frontend.MatchExpr:
		for _, arm := range value.Cases {
			if collectionValueCarriesHoleV1(arm.Value, holes) {
				return true
			}
		}
	case *frontend.CatchExpr:
		for _, arm := range value.Cases {
			if collectionValueCarriesHoleV1(arm.Value, holes) {
				return true
			}
		}
	}
	return false
}

func (f *collectionOwnershipFlowV1) rejectReadFromEmptyCollectionSlotV1(
	expr frontend.Expr,
	holes collectionHoleSetV1,
) error {
	if expr == nil || len(holes) == 0 {
		return nil
	}
	visit := func(items ...frontend.Expr) error {
		for _, item := range items {
			if err := f.rejectReadFromEmptyCollectionSlotV1(item, holes); err != nil {
				return err
			}
		}
		return nil
	}
	switch value := expr.(type) {
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return nil
	case *frontend.IndexExpr:
		if f.indexOwnsCollectionLeavesV1(value) {
			root, _, ok := f.collectionIndexRootV1(value)
			if ok {
				key, stable := f.collectionMoveSlotKeyV18(root, value.Index)
				if !stable {
					return collectionRestoreErrorV1(value.At)
				}
				if _, empty := holes[key]; empty {
					return ownershipDiagnosticf(value.At, "collection element is already empty")
				}
				if err := f.rejectSymbolicSlotConflictV2(root, key, holes, value.At); err != nil {
					return err
				}
			}
		}
		return visit(value.Base, value.Index)
	case *frontend.FieldAccessExpr:
		return visit(value.Base)
	case *frontend.BinaryExpr:
		return visit(value.Left, value.Right)
	case *frontend.UnaryExpr:
		return visit(value.X)
	case *frontend.TryExpr:
		return visit(value.X)
	case *frontend.AwaitExpr:
		return visit(value.X)
	case *frontend.CallExpr:
		return visit(value.Args...)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if err := visit(field.Value); err != nil {
				return err
			}
		}
		return nil
	case *frontend.MatchExpr:
		if err := visit(value.Value); err != nil {
			return err
		}
		for _, arm := range value.Cases {
			if err := visit(arm.Guard, arm.Value); err != nil {
				return err
			}
		}
		return nil
	case *frontend.CatchExpr:
		if err := visit(value.Call); err != nil {
			return err
		}
		for _, arm := range value.Cases {
			if err := visit(arm.Guard, arm.Value); err != nil {
				return err
			}
		}
		return nil
	default:
		// An expression this proof cannot inspect may read an empty slot.
		return collectionRestoreErrorV1(expr.Pos())
	}
}

// rejectAliasUseV1 refuses a use of a possible alias of a collection while
// one of its slots is empty. The alias carries no slot facts, so any read
// through it could observe the hole.
func (f *collectionOwnershipFlowV1) rejectAliasUseV1(
	expr frontend.Expr,
	holes collectionHoleSetV1,
) error {
	if expr == nil || len(holes) == 0 {
		return nil
	}
	for _, key := range sortedCollectionHoleKeysV1(holes) {
		hole := holes[key]
		if collectionExprMentionsV1(expr, hole.observers) ||
			f.collectionSiblingFieldUseV1(expr, hole) {
			return ownershipDiagnosticf(hole.at, collectionAliasDiagnosticV1)
		}
	}
	return nil
}

// collectionSiblingFieldUseV1 reports whether expr reads a field of the
// hole's root variable beside the field path that holds the hole, where that
// field can reach a collection of the holed type. Fields of one variable
// carry no proof that they hold distinct collections: a struct literal may
// name one collection in two fields, and a field assignment may store one
// that another field already holds. Such a sibling is an alias of the holed
// collection. The field path itself and the fields below it are checked slot
// by slot, and uses of the containing struct are moves or call arguments,
// which their own checks refuse.
func (f *collectionOwnershipFlowV1) collectionSiblingFieldUseV1(
	expr frontend.Expr,
	hole collectionHoleV1,
) bool {
	if hole.path == "" || hole.path == hole.root {
		return false
	}
	visit := func(items ...frontend.Expr) bool {
		for _, item := range items {
			if f.collectionSiblingFieldUseV1(item, hole) {
				return true
			}
		}
		return false
	}
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return false
	case *frontend.FieldAccessExpr:
		root, fields, _, ok := splitFieldPath(value)
		if !ok {
			return visit(value.Base)
		}
		if root != hole.root {
			return false
		}
		path := root + "." + strings.Join(fields, ".")
		if path == hole.path || strings.HasPrefix(path, hole.path+".") ||
			strings.HasPrefix(hole.path, path+".") {
			return false
		}
		if hole.collectionType == "" {
			return true
		}
		fieldType, err := inferExprTypeForDecl(
			value, f.locals, f.globals, f.funcs, f.types, f.module, f.imports,
		)
		return err != nil || f.typeMayHoldCollectionV1(
			fieldType, hole.collectionType, map[string]bool{},
		)
	case *frontend.IndexExpr:
		return visit(value.Base, value.Index)
	case *frontend.BinaryExpr:
		return visit(value.Left, value.Right)
	case *frontend.UnaryExpr:
		return visit(value.X)
	case *frontend.TryExpr:
		return visit(value.X)
	case *frontend.AwaitExpr:
		return visit(value.X)
	case *frontend.CallExpr:
		head := value.Name
		if dot := strings.IndexByte(head, '.'); dot >= 0 {
			head = head[:dot]
		}
		// A call through a field of the root can reach any of its fields.
		return head == hole.root || visit(value.Args...)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if visit(field.Value) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		if visit(value.Value) {
			return true
		}
		for _, arm := range value.Cases {
			if visit(arm.Guard, arm.Value) {
				return true
			}
		}
		return false
	case *frontend.CatchExpr:
		if visit(value.Call) {
			return true
		}
		for _, arm := range value.Cases {
			if visit(arm.Guard, arm.Value) {
				return true
			}
		}
		return false
	default:
		// An expression this proof cannot inspect may read any field.
		return collectionExprMentionsV1(expr, map[string]bool{hole.root: true})
	}
}

func (f *collectionOwnershipFlowV1) collectionSlotKeyV1(
	root string, index frontend.Expr,
) (string, bool) {
	switch value := index.(type) {
	case *frontend.NumberExpr:
		return root + "[" + strconv.FormatUint(value.Literal.MagnitudeU64, 10) + "]", true
	default:
		// Identifiers can alias a literal or each other, even when immutable.
		// Symbolic keys therefore conflict with every other key of their root.
		return f.symbolicCollectionSlotV2(root, index)
	}
}

func collectionRootVariableV1(path string) string {
	if dot := strings.IndexByte(path, '.'); dot >= 0 {
		return path[:dot]
	}
	return path
}

func cloneCollectionHolesV1(in collectionHoleSetV1) collectionHoleSetV1 {
	out := make(collectionHoleSetV1, len(in))
	for key, hole := range in {
		out[key] = hole
	}
	return out
}

func sameCollectionHolesV1(left, right collectionHoleSetV1) bool {
	if len(left) != len(right) {
		return false
	}
	for key := range left {
		if _, ok := right[key]; !ok {
			return false
		}
	}
	return true
}

// joinCollectionHolesV1 merges two hole sets with the same keys. A slot
// emptied on two paths keeps the observers of both.
func joinCollectionHolesV1(left, right collectionHoleSetV1) collectionHoleSetV1 {
	out := cloneCollectionHolesV1(left)
	for key, hole := range right {
		merged, found := out[key]
		if !found {
			out[key] = hole
			continue
		}
		observers := make(map[string]bool, len(merged.observers)+len(hole.observers))
		for name := range merged.observers {
			observers[name] = true
		}
		for name := range hole.observers {
			observers[name] = true
		}
		merged.observers = observers
		merged.mustRestore = merged.mustRestore || hole.mustRestore
		out[key] = merged
	}
	return out
}

func sortedCollectionHoleKeysV1(holes collectionHoleSetV1) []string {
	keys := make([]string, 0, len(holes))
	for key := range holes {
		keys = append(keys, key)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func cloneCollectionOwnersV1(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for name, owner := range in {
		out[name] = owner
	}
	return out
}

// joinCollectionOwnersV1 merges the ownership facts of paths that meet. A
// variable whose paths disagree keeps only borrowed ownership, which grants
// no take or put.
func joinCollectionOwnersV1(states ...map[string]string) map[string]string {
	out := map[string]string{}
	disagree := map[string]bool{}
	for _, state := range states {
		for name, owner := range state {
			previous, found := out[name]
			if found && previous != owner {
				disagree[name] = true
			}
			out[name] = owner
		}
	}
	for name := range disagree {
		out[name] = "borrow"
	}
	return out
}

func sameCollectionOwnersV1(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for name, owner := range left {
		if other, found := right[name]; !found || other != owner {
			return false
		}
	}
	return true
}

func firstCollectionHolePosV1(holes collectionHoleSetV1) frontend.Position {
	for _, key := range sortedCollectionHoleKeysV1(holes) {
		if hole := holes[key]; hole.mustRestore {
			return hole.at
		}
	}
	return frontend.Position{}
}

func collectionHasRequiredRestorationV1(holes collectionHoleSetV1) bool {
	for _, hole := range holes {
		if hole.mustRestore {
			return true
		}
	}
	return false
}

func collectionRestoreErrorV1(pos frontend.Position) error {
	return ownershipDiagnosticf(pos, collectionInoutRestoreDiagnosticV1)
}

// rejectCollectionCallWithHoleV1 refuses a call that runs while a slot is
// empty and can observe it. An inout hole refuses every call: the caller can
// see the collection after a throw, and an inout argument can be reached
// through state this proof does not model. A local or consumed collection is
// reachable only through its own variable and the observers recorded with
// the hole, so a call that names neither, and does not call through a
// variable, cannot see the hole.
func (f *collectionOwnershipFlowV1) rejectCollectionCallWithHoleV1(
	expr frontend.Expr,
	holes collectionHoleSetV1,
) error {
	if len(holes) == 0 || !collectionExprHasCallV1(expr) {
		return nil
	}
	if collectionHasRequiredRestorationV1(holes) {
		return collectionRestoreErrorV1(expr.Pos())
	}
	visible := map[string]bool{}
	for _, hole := range holes {
		visible[hole.root] = true
		for name := range hole.observers {
			visible[name] = true
		}
	}
	if call := f.collectionObservingCallV1(expr, visible); call != nil {
		return collectionRestoreErrorV1(call.Pos())
	}
	return nil
}

// collectionObservingCallV1 returns the first call in expr that can observe a
// variable in visible: one whose arguments name it, or one that calls through
// a variable instead of a declared function.
func (f *collectionOwnershipFlowV1) collectionObservingCallV1(
	expr frontend.Expr,
	visible map[string]bool,
) frontend.Expr {
	var found frontend.Expr
	visit := func(items ...frontend.Expr) bool {
		for _, item := range items {
			if call := f.collectionObservingCallV1(item, visible); call != nil {
				found = call
				return true
			}
		}
		return false
	}
	switch value := expr.(type) {
	case nil:
		return nil
	case *frontend.CallExpr:
		if f.collectionCallThroughVariableV1(value) {
			return value
		}
		for _, arg := range value.Args {
			if collectionExprMentionsV1(arg, visible) {
				return value
			}
		}
		visit(value.Args...)
	case *frontend.BinaryExpr:
		visit(value.Left, value.Right)
	case *frontend.UnaryExpr:
		visit(value.X)
	case *frontend.TryExpr:
		visit(value.X)
	case *frontend.AwaitExpr:
		visit(value.X)
	case *frontend.FieldAccessExpr:
		visit(value.Base)
	case *frontend.IndexExpr:
		visit(value.Base, value.Index)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if visit(field.Value) {
				break
			}
		}
	case *frontend.MatchExpr:
		if !visit(value.Value) {
			for _, arm := range value.Cases {
				if visit(arm.Guard, arm.Value) {
					break
				}
			}
		}
	case *frontend.CatchExpr:
		if !visit(value.Call) {
			for _, arm := range value.Cases {
				if visit(arm.Guard, arm.Value) {
					break
				}
			}
		}
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
	default:
		// A call inside an expression this proof cannot inspect is assumed
		// to observe the hole.
		if collectionExprHasCallV1(expr) {
			return expr
		}
	}
	return found
}

// collectionCallThroughVariableV1 reports whether call invokes a local or
// parameter (a callable value, or a method on a value) rather than a declared
// function. Such a callee can capture any variable.
func (f *collectionOwnershipFlowV1) collectionCallThroughVariableV1(
	call *frontend.CallExpr,
) bool {
	head := call.Name
	if dot := strings.IndexByte(head, '.'); dot >= 0 {
		head = head[:dot]
	}
	if _, local := f.locals[head]; local {
		return true
	}
	_, param := f.params[head]
	return param
}

// collectionExprMentionsV1 reports whether expr names a variable in names.
// Expressions it cannot inspect, such as closures, answer yes.
func collectionExprMentionsV1(expr frontend.Expr, names map[string]bool) bool {
	if len(names) == 0 {
		return false
	}
	mentions := func(items ...frontend.Expr) bool {
		for _, item := range items {
			if collectionExprMentionsV1(item, names) {
				return true
			}
		}
		return false
	}
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr:
		return names[value.Name]
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr:
		return false
	case *frontend.IndexExpr:
		return mentions(value.Base, value.Index)
	case *frontend.FieldAccessExpr:
		return mentions(value.Base)
	case *frontend.BinaryExpr:
		return mentions(value.Left, value.Right)
	case *frontend.UnaryExpr:
		return mentions(value.X)
	case *frontend.TryExpr:
		return mentions(value.X)
	case *frontend.AwaitExpr:
		return mentions(value.X)
	case *frontend.CallExpr:
		head := value.Name
		if dot := strings.IndexByte(head, '.'); dot >= 0 {
			head = head[:dot]
		}
		return names[head] || mentions(value.Args...)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if mentions(field.Value) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		if mentions(value.Value) {
			return true
		}
		for _, arm := range value.Cases {
			if mentions(arm.Guard, arm.Value) {
				return true
			}
		}
		return false
	case *frontend.CatchExpr:
		if mentions(value.Call) {
			return true
		}
		for _, arm := range value.Cases {
			if mentions(arm.Guard, arm.Value) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// collectionStmtCallExprsV1 lists the expressions of a statement the walk
// does not otherwise inspect for calls.
func collectionStmtCallExprsV1(stmt frontend.Stmt) []frontend.Expr {
	switch value := stmt.(type) {
	case *frontend.PrintStmt:
		return []frontend.Expr{value.Value}
	case *frontend.ExprStmt:
		return []frontend.Expr{value.Expr}
	case *frontend.ExpectStmt:
		return []frontend.Expr{value.Cond}
	case *frontend.DropStmt:
		return []frontend.Expr{value.Value}
	case *frontend.FreeStmt:
		return []frontend.Expr{value.Value}
	default:
		return nil
	}
}

func collectionExprHasCallV1(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.CallExpr:
		return true
	case *frontend.BinaryExpr:
		return collectionExprHasCallV1(value.Left) || collectionExprHasCallV1(value.Right)
	case *frontend.UnaryExpr:
		return collectionExprHasCallV1(value.X)
	case *frontend.TryExpr:
		return collectionExprHasCallV1(value.X)
	case *frontend.AwaitExpr:
		return collectionExprHasCallV1(value.X)
	case *frontend.FieldAccessExpr:
		return collectionExprHasCallV1(value.Base)
	case *frontend.IndexExpr:
		return collectionExprHasCallV1(value.Base) || collectionExprHasCallV1(value.Index)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if collectionExprHasCallV1(field.Value) {
				return true
			}
		}
	case *frontend.MatchExpr:
		if collectionExprHasCallV1(value.Value) {
			return true
		}
		for _, arm := range value.Cases {
			if collectionExprHasCallV1(arm.Guard) || collectionExprHasCallV1(arm.Value) {
				return true
			}
		}
	case *frontend.CatchExpr:
		return true
	}
	return false
}

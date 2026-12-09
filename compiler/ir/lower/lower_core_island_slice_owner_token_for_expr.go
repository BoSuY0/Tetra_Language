package lower

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) islandSliceOwnerTokenForExpr(
	expr frontend.Expr,
) (int, bool) {
	if index, ok := expr.(*frontend.IndexExpr); ok {
		if tokenLocal, found := l.collectionTakeOwnerTokens[index]; found {
			return tokenLocal, true
		}
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		if tokenLocal, found := l.callResultOwnerTokens[call]; found {
			return tokenLocal, true
		}
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			tokenLocal, found := l.islandSliceOwnerTokens[e.ResultLocal]
			return tokenLocal, found
		}
	case *frontend.CatchExpr:
		if e.ResultLocal != "" {
			tokenLocal, found := l.islandSliceOwnerTokens[e.ResultLocal]
			return tokenLocal, found
		}
	case *frontend.TryExpr:
		return l.islandSliceOwnerTokenForExpr(e.X)
	case *frontend.AwaitExpr:
		return l.islandSliceOwnerTokenForExpr(e.X)
	}
	if path, ok := islandLocalPath(expr); ok {
		tokenLocal, found := l.islandSliceOwnerTokens[path]
		return tokenLocal, found
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) == 0 {
		return 0, false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	if sliceViewBuiltinPreservesIslandOwner(name) {
		return l.islandSliceOwnerTokenForExpr(call.Args[0])
	}
	if _, tokens, handled := l.functionTypedBorrowedSliceOwnerCandidates(call); handled {
		if len(tokens) == 1 {
			return tokens[0], true
		}
		return 0, false
	}
	resolved, ok := resolvedCallableFunctionName(name, l.funcs)
	if !ok {
		return 0, false
	}
	sig := l.funcs[resolved]
	paramIndex := sig.ReturnRegionParam
	if summaryIndex, found := sig.ReturnRegionSummary[""]; found {
		paramIndex = summaryIndex
	}
	if paramIndex < 0 || paramIndex >= len(call.Args) {
		return 0, false
	}
	return l.islandSliceOwnerTokenForExpr(call.Args[paramIndex])
}

func (l *lowerer) hasIslandSliceLocalTree(prefix string) bool {
	if prefix == "" {
		return false
	}
	for path := range l.islandSliceLocals {
		if path == prefix || strings.HasPrefix(path, prefix+".") {
			return true
		}
	}
	for path := range l.islandSliceOwnerTokens {
		if path == prefix || strings.HasPrefix(path, prefix+".") {
			return true
		}
	}
	return false
}

func (l *lowerer) islandSliceOwnerForExpr(expr frontend.Expr) string {
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			return l.islandSliceLocals[e.ResultLocal]
		}
	case *frontend.CatchExpr:
		if e.ResultLocal != "" {
			return l.islandSliceLocals[e.ResultLocal]
		}
	case *frontend.TryExpr:
		return l.islandSliceOwnerForExpr(e.X)
	case *frontend.AwaitExpr:
		return l.islandSliceOwnerForExpr(e.X)
	}
	if source, ok := islandMakeSourceLocalName(expr); ok {
		return source
	}
	if path, ok := islandLocalPath(expr); ok {
		return l.islandSliceLocals[path]
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) == 0 {
		return ""
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	if sliceViewBuiltinPreservesIslandOwner(name) {
		return l.islandSliceOwnerForExpr(call.Args[0])
	}
	if owners, _, handled := l.functionTypedBorrowedSliceOwnerCandidates(call); handled {
		if len(owners) == 1 {
			return owners[0]
		}
		if len(owners) > 1 {
			return ambiguousIslandSliceOwner
		}
		return ""
	}
	resolved, ok := resolvedCallableFunctionName(name, l.funcs)
	if !ok {
		return ""
	}
	sig := l.funcs[resolved]
	paramIndex := sig.ReturnRegionParam
	if summaryIndex, found := sig.ReturnRegionSummary[""]; found {
		paramIndex = summaryIndex
	}
	if paramIndex < 0 || paramIndex >= len(call.Args) {
		return ""
	}
	return l.islandSliceOwnerForExpr(call.Args[paramIndex])
}

func (l *lowerer) functionTypedBorrowedSliceOwnerCandidates(
	call *frontend.CallExpr,
) ([]string, []int, bool) {
	if call == nil {
		return nil, nil, false
	}
	returnOwnership := ""
	paramOwnership := []string(nil)
	paramTypes := []string(nil)
	if local, ok := l.locals[call.Name]; ok && local.FunctionTypeValue {
		returnOwnership = local.FunctionReturnOwnership
		paramOwnership = local.FunctionParamOwnership
		paramTypes = local.FunctionParamTypes
	} else if global, ok := l.globals[call.Name]; ok && global.FunctionTypeValue {
		returnOwnership = global.FunctionReturnOwnership
		paramOwnership = global.FunctionParamOwnership
		paramTypes = global.FunctionParamTypes
	} else {
		return nil, nil, false
	}
	if returnOwnership != "borrow" {
		return nil, nil, true
	}
	owners := []string{}
	tokens := []int{}
	for index, ownership := range paramOwnership {
		if ownership != "borrow" || index >= len(call.Args) {
			continue
		}
		owner := l.islandSliceOwnerForExpr(call.Args[index])
		token, tokenFound := l.islandSliceOwnerTokenForExpr(call.Args[index])
		if owner == "" && index < len(paramTypes) {
			var ambiguous bool
			owner, token, tokenFound, ambiguous =
				l.aggregateIslandSliceOwnerForExpr(call.Args[index], paramTypes[index])
			if ambiguous {
				return []string{ambiguousIslandSliceOwner, ambiguousIslandSliceOwner}, nil, true
			}
		}
		if owner == "" {
			continue
		}
		if owner == ambiguousIslandSliceOwner {
			return []string{owner, owner}, nil, true
		}
		owner = l.canonicalIslandLocalName(owner)
		ownerIndex := -1
		for existingIndex, existing := range owners {
			if existing == owner {
				ownerIndex = existingIndex
				break
			}
		}
		if ownerIndex >= 0 {
			continue
		}
		owners = append(owners, owner)
		if tokenFound {
			tokens = append(tokens, token)
		}
	}
	if len(owners) != 1 {
		return owners, nil, true
	}
	if len(tokens) > 1 {
		tokens = tokens[:1]
	}
	return owners, tokens, true
}

func (l *lowerer) aggregateIslandSliceOwnerForExpr(
	expr frontend.Expr,
	typeName string,
) (string, int, bool, bool) {
	root, ok := islandLocalPath(expr)
	if !ok {
		return "", 0, false, false
	}
	leaves := islandSliceLeafPaths(typeName, l.types, "", map[string]bool{})
	owner := ""
	token := 0
	tokenFound := false
	for _, leaf := range leaves {
		path := joinIslandSlicePath(root, leaf)
		candidate := l.islandSliceLocals[path]
		if candidate == "" {
			continue
		}
		if candidate == ambiguousIslandSliceOwner {
			return "", 0, false, true
		}
		candidate = l.canonicalIslandLocalName(candidate)
		if owner != "" && owner != candidate {
			return "", 0, false, true
		}
		owner = candidate
		if !tokenFound {
			token, tokenFound = l.islandSliceOwnerTokens[path]
		}
	}
	if owner == "" {
		return "", 0, false, false
	}
	return owner, token, tokenFound, false
}

func sliceViewBuiltinPreservesIslandOwner(name string) bool {
	return name == "core.slice_prefix" || strings.HasPrefix(name, "core.slice_window_") ||
		strings.HasPrefix(name, "core.slice_prefix_") ||
		strings.HasPrefix(name, "core.slice_suffix_") ||
		strings.HasPrefix(name, "core.slice_borrow_")
}

func (l *lowerer) trackedIslandSlicePaths(roots []string) []string {
	seen := map[string]bool{}
	for _, root := range roots {
		if local, ok := l.locals[root]; ok && isSliceLikeType(local.TypeName) {
			seen[root] = true
		}
		for path := range l.islandSliceLocals {
			if path == root || strings.HasPrefix(path, root+".") {
				seen[path] = true
			}
		}
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func (l *lowerer) islandSliceLocalStorage(
	path string,
) (int, int, string, bool) {
	// Release bindings name sum payloads with descriptor paths. Resolve those
	// paths against the same checked layout as the canonical release plan.
	// Borrow summaries below retain their separate $elem/$case path spelling.
	if l.canonicalRelease != nil {
		if local, found := canonicalReleaseAggregateFieldStorage(
			semantics.CheckedFunc{Locals: l.locals}, l.types, path,
		); found {
			return local.Base, local.SlotCount, local.TypeName, true
		}
	}
	parts := strings.Split(path, ".")
	if len(parts) == 0 {
		return 0, 0, "", false
	}
	local, ok := l.locals[parts[0]]
	if !ok {
		return 0, 0, "", false
	}
	base := local.Base
	typeName := local.TypeName
	for i := 1; i < len(parts); i++ {
		info, ok := l.types[typeName]
		if !ok || info == nil {
			return 0, 0, "", false
		}
		switch info.Kind {
		case semantics.TypeStruct:
			field, ok := info.FieldMap[parts[i]]
			if !ok {
				return 0, 0, "", false
			}
			base += field.Offset
			typeName = field.TypeName
		case semantics.TypeOptional:
			if parts[i] != "$elem" {
				return 0, 0, "", false
			}
			typeName = info.ElemType
		case semantics.TypeEnum:
			if i+1 >= len(parts) {
				return 0, 0, "", false
			}
			var ordinal int
			var payload int
			if _, err := fmt.Sscanf(parts[i], "$case%d", &ordinal); err != nil {
				return 0, 0, "", false
			}
			if _, err := fmt.Sscanf(parts[i+1], "payload%d", &payload); err != nil {
				return 0, 0, "", false
			}
			if ordinal < 0 || ordinal >= len(info.EnumCases) {
				return 0, 0, "", false
			}
			enumCase := info.EnumCases[ordinal]
			if payload < 0 || payload >= len(enumCase.PayloadTypes) {
				return 0, 0, "", false
			}
			base++
			for slot := 0; slot < payload; slot++ {
				base += enumCase.PayloadSlots[slot]
			}
			typeName = enumCase.PayloadTypes[payload]
			i++
		default:
			return 0, 0, "", false
		}
	}
	info, ok := l.types[typeName]
	if !ok || info == nil {
		return 0, 0, "", false
	}
	return base, info.SlotCount, typeName, true
}

func (l *lowerer) rememberIslandLocalAliasForLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
) {
	if l.islandLocalAliases == nil || info.TypeName != "island" || info.SlotCount != 1 {
		return
	}
	source, ok := islandAliasSourceLocalName(expr, l.imports, l.funcs)
	if !ok {
		return
	}
	l.islandLocalAliases[name] = l.canonicalIslandLocalName(source)
}

// dropTargetStorageKindV1 classifies what a drop/free target resolves to in
// this function's local storage. The island finalizer path can only lower a
// real island, so the other owner shapes have to be told apart from it rather
// than reported as broken islands.
type dropTargetStorageKindV1 int

const (
	// dropTargetStorageUnresolvedV1 means the target's storage could not be
	// resolved at all, so nothing may be concluded about what it owns.
	dropTargetStorageUnresolvedV1 dropTargetStorageKindV1 = iota
	// dropTargetStorageIslandV1 is an island owner: type "island", one slot.
	dropTargetStorageIslandV1
	// dropTargetStorageOwnedAllocationV1 is an owned heap allocation: a slice
	// carrying base and length, two slots.
	dropTargetStorageOwnedAllocationV1
	// dropTargetStorageOtherV1 resolved, but owns neither of the above.
	dropTargetStorageOtherV1
)

// classifyDropTargetStorage resolves a drop/free target's local path against
// the checked local and type tables this function was lowered with. It never
// guesses from the name: an unresolvable path stays unresolved.
func (l *lowerer) classifyDropTargetStorage(path string) dropTargetStorageKindV1 {
	_, slots, typeName, found := l.islandSliceLocalStorage(path)
	if !found {
		return dropTargetStorageUnresolvedV1
	}
	if typeName == "island" && slots == 1 {
		return dropTargetStorageIslandV1
	}
	if info, ok := l.types[typeName]; ok && info != nil &&
		info.Kind == semantics.TypeSlice && slots == 2 {
		return dropTargetStorageOwnedAllocationV1
	}
	return dropTargetStorageOtherV1
}

// ownedAllocationDropTargetPath reports the local path of a drop target that
// provably names an owned heap allocation rather than an island.
func (l *lowerer) ownedAllocationDropTargetPath(
	expr frontend.Expr,
) (string, bool) {
	path, ok := islandLocalPath(expr)
	if !ok {
		return "", false
	}
	if l.classifyDropTargetStorage(path) != dropTargetStorageOwnedAllocationV1 {
		return "", false
	}
	return path, true
}

func (l *lowerer) emitClearIslandSliceLocalsForFreeExpr(
	expr frontend.Expr,
	pos frontend.Position,
) error {
	path, ok := islandLocalPath(expr)
	if !ok {
		return nil
	}
	// This helper only clears island-scoped slice locals. A target that
	// provably owns a heap allocation owns no island-scoped slices, so it is
	// not this helper's business: skipping the owner-token comparison is the
	// honest answer, not an owner-storage error naming island machinery.
	//
	// The exemption stops there on purpose. A target that did not resolve at
	// all keeps the loud error below, because an island whose storage cannot
	// be found is a real internal inconsistency. A target that resolved to
	// some other shape keeps it too: that error is the only thing standing
	// between a one-slot non-island owner and an island free emitted over it.
	trackingOwnerTokens := l.trackIslandSliceOwners &&
		len(l.islandSliceOwnerTokens) > 0 &&
		l.classifyDropTargetStorage(path) != dropTargetStorageOwnedAllocationV1
	if trackingOwnerTokens {
		ownerBase, ownerSlots, ownerType, found := l.islandSliceLocalStorage(path)
		if !found || ownerSlots != 1 || ownerType != "island" {
			return fmt.Errorf(
				"%s: cannot resolve runtime island owner storage for '%s'",
				frontend.FormatPos(pos),
				path,
			)
		}
		names := make([]string, 0, len(l.islandSliceOwnerTokens))
		for name := range l.islandSliceOwnerTokens {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			tokenLocal := l.islandSliceOwnerTokens[name]
			if !l.islandScopedSliceTokenV12(name, tokenLocal) {
				continue
			}
			skipLabel := l.newLabel()
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tokenLocal, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ownerBase, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI64, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipLabel, Pos: pos})
			l.emitClearIslandScopedSliceLocals([]string{name}, pos)
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
		}
		return nil
	}
	if len(l.islandSliceLocals) == 0 {
		return nil
	}
	source := l.canonicalIslandLocalName(path)
	names := make([]string, 0, len(l.islandSliceLocals))
	for name, island := range l.islandSliceLocals {
		if l.canonicalIslandLocalName(island) == source {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	l.emitClearIslandScopedSliceLocals(names, pos)
	for _, name := range names {
		delete(l.islandSliceLocals, name)
	}
	return nil
}

func (l *lowerer) canonicalIslandLocalName(name string) string {
	seen := map[string]bool{}
	for name != "" && l.islandLocalAliases != nil {
		next, ok := l.islandLocalAliases[name]
		if !ok || next == "" || seen[name] {
			break
		}
		seen[name] = true
		name = next
	}
	return name
}

func islandMakeSourceLocalName(expr frontend.Expr) (string, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil || len(call.Args) < 2 {
		return "", false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	switch name {
	case "core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool":
	default:
		return "", false
	}
	return islandLocalPath(call.Args[0])
}

func islandAliasSourceLocalName(
	expr frontend.Expr,
	imports map[string]string,
	funcs map[string]semantics.FuncSig,
) (string, bool) {
	id, ok := expr.(*frontend.IdentExpr)
	if ok && id != nil && id.Name != "" {
		return id.Name, true
	}
	if path, ok := islandLocalPath(expr); ok {
		return path, true
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return "", false
	}
	target, ok := importedFunctionTargetFromExpr(call, imports, funcs)
	if !ok {
		target = call.Name
	}
	sig, ok := funcs[target]
	if !ok || sig.ReturnResourceParam < 0 || sig.ReturnResourceParam >= len(call.Args) {
		return "", false
	}
	return islandLocalPath(call.Args[sig.ReturnResourceParam])
}

func islandLocalPath(expr frontend.Expr) (string, bool) {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		if e != nil && e.Name != "" {
			return e.Name, true
		}
	case *frontend.FieldAccessExpr:
		if e != nil && e.Field != "" {
			base, ok := islandLocalPath(e.Base)
			if ok {
				return base + "." + e.Field, true
			}
		}
	}
	return "", false
}

func stmtsContainExplicitIslandFinalizer(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.FreeStmt, *frontend.DropStmt:
			return true
		case *frontend.IfStmt:
			if stmtsContainExplicitIslandFinalizer(s.Then) ||
				stmtsContainExplicitIslandFinalizer(s.Else) {
				return true
			}
		case *frontend.IfLetStmt:
			if stmtsContainExplicitIslandFinalizer(s.Then) ||
				stmtsContainExplicitIslandFinalizer(s.Else) {
				return true
			}
		case *frontend.WhileStmt:
			if stmtsContainExplicitIslandFinalizer(s.Body) {
				return true
			}
		case *frontend.ForRangeStmt:
			if stmtsContainExplicitIslandFinalizer(s.Body) {
				return true
			}
		case *frontend.MatchStmt:
			for _, c := range s.Cases {
				if stmtsContainExplicitIslandFinalizer(c.Body) {
					return true
				}
			}
		case *frontend.UnsafeStmt:
			if stmtsContainExplicitIslandFinalizer(s.Body) {
				return true
			}
		case *frontend.IslandStmt:
			if stmtsContainExplicitIslandFinalizer(s.Body) {
				return true
			}
		case *frontend.DeferStmt:
			if stmtsContainExplicitIslandFinalizer(s.Body) {
				return true
			}
		}
	}
	return false
}

func islandScopedSliceLocalNames(stmts []frontend.Stmt) []string {
	seen := map[string]bool{}
	var out []string
	var visit func([]frontend.Stmt)
	visit = func(block []frontend.Stmt) {
		for _, stmt := range block {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if !seen[s.Name] {
					seen[s.Name] = true
					out = append(out, s.Name)
				}
			case *frontend.IfStmt:
				visit(s.Then)
				visit(s.Else)
			case *frontend.IfLetStmt:
				if !seen[s.Name] {
					seen[s.Name] = true
					out = append(out, s.Name)
				}
				visit(s.Then)
				visit(s.Else)
			case *frontend.WhileStmt:
				visit(s.Body)
			case *frontend.ForRangeStmt:
				if s.Iterable != nil && s.IterableLocal != "" && !seen[s.IterableLocal] {
					seen[s.IterableLocal] = true
					out = append(out, s.IterableLocal)
				}
				if !seen[s.Name] {
					seen[s.Name] = true
					out = append(out, s.Name)
				}
				visit(s.Body)
			case *frontend.MatchStmt:
				for _, c := range s.Cases {
					visit(c.Body)
				}
			case *frontend.UnsafeStmt:
				visit(s.Body)
			case *frontend.IslandStmt:
				visit(s.Body)
			case *frontend.DeferStmt:
				visit(s.Body)
			}
		}
	}
	visit(stmts)
	sort.Strings(out)
	return out
}

func isSliceLikeType(typeName string) bool {
	return strings.HasPrefix(typeName, "[]") || typeName == "str" ||
		typeName == "String"
}

func (l *lowerer) emitOwnedAllocCleanup(pos frontend.Position) {
	l.emitOwnedAllocCleanupFromScope(1, pos)
}

func (l *lowerer) emitOwnedAllocCleanupExcept(
	pos frontend.Position,
	skipLocal int,
	hasSkip bool,
) {
	l.emitOwnedAllocCleanupFromScopeExcept(1, pos, skipLocal, hasSkip)
}

func (l *lowerer) emitOwnedAllocCleanupFromScope(
	minScopeDepth int,
	pos frontend.Position,
) {
	l.emitOwnedAllocCleanupFromScopeExcept(minScopeDepth, pos, -1, false)
}

func (l *lowerer) emitOwnedAllocCleanupFromScopeExcept(
	minScopeDepth int,
	pos frontend.Position,
	skipLocal int,
	hasSkip bool,
) {
	for i := len(l.ownedAllocCleanups) - 1; i >= 0; i-- {
		cleanup := l.ownedAllocCleanups[i]
		scopeDepth := cleanup.scopeDepth
		if scopeDepth == 0 {
			scopeDepth = 1
		}
		if scopeDepth < minScopeDepth {
			continue
		}
		if hasSkip && cleanup.local == skipLocal {
			continue
		}
		l.emitOwnedAllocCleanupFor(cleanup, pos)
	}
}

func (l *lowerer) emitOwnedAllocCleanupFor(
	cleanup ownedAllocCleanup,
	pos frontend.Position,
) {
	if cleanup.hasConditionalLocal {
		endLabel := l.newLabel()
		l.emit(
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.conditionalLocal, Pos: pos},
		)
		if cleanup.hasConditionalTagExactValue {
			l.emit(
				ir.IRInstr{
					Kind: ir.IRConstI32,
					Imm:  cleanup.conditionalTagExactValue,
					Pos:  pos,
				},
			)
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: endLabel, Pos: pos})
		l.emitOwnedAllocCleanupBody(cleanup, pos)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: pos})
		return
	}
	l.emitOwnedAllocCleanupBody(cleanup, pos)
}

func (l *lowerer) emitOwnedAllocCleanupForEnumTag(
	cleanup ownedAllocCleanup,
	tagLocal int,
	tagValue int32,
	pos frontend.Position,
) {
	endLabel := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tagLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: tagValue, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: endLabel, Pos: pos})
	l.emitOwnedAllocCleanupFor(cleanup, pos)
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: pos})
}

func (l *lowerer) emitOwnedAllocCleanupBody(
	cleanup ownedAllocCleanup,
	pos frontend.Position,
) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.local, Pos: pos})
	if cleanup.hasOwnerToken {
		l.emit(l.canonicalAllocationReleaseInstr(
			ir.IRDropOwned,
			cleanup.releasePlan,
			cleanup.ownerTokenLocal,
			pos,
		))
		l.emit(l.canonicalAllocationReleaseInstr(
			ir.IRReleaseAllocation,
			cleanup.releasePlan,
			cleanup.ownerTokenLocal,
			pos,
		))
		return
	}
	l.emit(ir.IRInstr{
		Kind:            ir.IRDropOwned,
		LayoutID:        cleanup.layoutID,
		OwnershipDomain: cleanup.domain,
		ReleaseKind:     cleanup.releaseKind,
		Pos:             pos,
	})
	l.emit(ir.IRInstr{
		Kind:            ir.IRReleaseAllocation,
		LayoutID:        cleanup.layoutID,
		OwnershipDomain: cleanup.domain,
		ReleaseKind:     cleanup.releaseKind,
		Pos:             pos,
	})
}

func (l *lowerer) emitOwnedAllocCleanupRaw(pos frontend.Position) {
	for i := len(l.ownedAllocCleanups) - 1; i >= 0; i-- {
		cleanup := l.ownedAllocCleanups[i]
		l.emitOwnedAllocCleanupForRaw(cleanup, pos)
	}
}

func (l *lowerer) emitOwnedAllocCleanupForRaw(
	cleanup ownedAllocCleanup,
	pos frontend.Position,
) {
	if cleanup.hasConditionalLocal {
		endLabel := l.newLabel()
		l.emitRaw(
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.conditionalLocal, Pos: pos},
		)
		if cleanup.hasConditionalTagExactValue {
			l.emitRaw(
				ir.IRInstr{
					Kind: ir.IRConstI32,
					Imm:  cleanup.conditionalTagExactValue,
					Pos:  pos,
				},
			)
			l.emitRaw(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
		}
		l.emitRaw(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: endLabel, Pos: pos})
		l.emitOwnedAllocCleanupBodyRaw(cleanup, pos)
		l.emitRaw(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: pos})
		return
	}
	l.emitOwnedAllocCleanupBodyRaw(cleanup, pos)
}

func (l *lowerer) emitOwnedAllocCleanupBodyRaw(
	cleanup ownedAllocCleanup,
	pos frontend.Position,
) {
	l.emitRaw(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.local, Pos: pos})
	if cleanup.hasOwnerToken {
		l.emitRaw(l.canonicalAllocationReleaseInstr(
			ir.IRDropOwned,
			cleanup.releasePlan,
			cleanup.ownerTokenLocal,
			pos,
		))
		l.emitRaw(l.canonicalAllocationReleaseInstr(
			ir.IRReleaseAllocation,
			cleanup.releasePlan,
			cleanup.ownerTokenLocal,
			pos,
		))
		return
	}
	l.emitRaw(ir.IRInstr{
		Kind:            ir.IRDropOwned,
		LayoutID:        cleanup.layoutID,
		OwnershipDomain: cleanup.domain,
		ReleaseKind:     cleanup.releaseKind,
		Pos:             pos,
	})
	l.emitRaw(ir.IRInstr{
		Kind:            ir.IRReleaseAllocation,
		LayoutID:        cleanup.layoutID,
		OwnershipDomain: cleanup.domain,
		ReleaseKind:     cleanup.releaseKind,
		Pos:             pos,
	})
}

func (l *lowerer) rememberOwnedLocalScopeDepth(info semantics.LocalInfo) {
	if !l.ownedAllocDropLowering {
		return
	}
	for slot := info.Base; slot < info.Base+info.SlotCount; slot++ {
		l.ownedLocalScopeDepth[slot] = l.currentOwnedCleanupScopeDepth()
	}
}

func (l *lowerer) rememberNonOwnedEnumLocalTag(
	info semantics.LocalInfo,
	value frontend.Expr,
) {
	if !l.ownedAllocDropLowering || !ownedReturnStorageType(info.TypeName, l.types) {
		return
	}
	ownedSlot, ok := ownedReturnStorageSlot(info.TypeName, l.types)
	if !ok {
		return
	}
	tagSlot, ok := conditionalOwnedReturnGuardSlot(info.TypeName, ownedSlot, l.types)
	if !ok || tagSlot < 0 || tagSlot >= info.SlotCount {
		return
	}
	tagLocal := info.Base + tagSlot
	nonOwnedTag, ok := enumConstructorNonOwnedTag(value, info.TypeName, l.types)
	if ok {
		l.nonOwnedEnumLocalTags[tagLocal] = nonOwnedTag
		return
	}
	delete(l.nonOwnedEnumLocalTags, tagLocal)
}

func (l *lowerer) currentOwnedCleanupScopeDepth() int {
	if l.ownedCleanupScopeDepth > 0 {
		return l.ownedCleanupScopeDepth
	}
	return 1
}

func (l *lowerer) ownedLocalScopeDepthForLocal(local int) int {
	if scopeDepth, ok := l.ownedLocalScopeDepth[local]; ok && scopeDepth > 0 {
		return scopeDepth
	}
	return l.currentOwnedCleanupScopeDepth()
}

func (l *lowerer) returnedOwnedAllocLocal(expr frontend.Expr) (int, bool, error) {
	return l.ownedAllocCleanupLocalForExitExpr(expr, l.returnType)
}

func (l *lowerer) thrownOwnedAllocLocal(expr frontend.Expr) (int, bool, error) {
	return l.ownedAllocCleanupLocalForExitExpr(expr, l.throwsType)
}

func (l *lowerer) ownedAllocCleanupLocalForExitExpr(
	expr frontend.Expr,
	destType string,
) (int, bool, error) {
	if cleanup, _, ok := l.ownedAllocCleanupForCatchRelayResult(expr); ok &&
		cleanup.local >= 0 {
		return cleanup.local, true, nil
	}
	if cleanup, _, ok := l.ownedAllocCleanupForNonOwnedErrorCatchResult(expr); ok &&
		cleanup.local >= 0 {
		return cleanup.local, true, nil
	}
	if cleanup, _, ok := l.ownedAllocCleanupForOwnedErrorMixedCatchResult(expr); ok &&
		cleanup.local >= 0 {
		return cleanup.local, true, nil
	}
	if cleanup, _, ok := l.ownedAllocCleanupForStructLiteralField(expr, destType); ok &&
		cleanup.local >= 0 {
		return cleanup.local, true, nil
	}
	if cleanup, _, ok := l.ownedAllocCleanupForEnumConstructorPayload(expr, destType); ok &&
		cleanup.local >= 0 {
		return cleanup.local, true, nil
	}
	target, ok := l.ownedAllocCleanupTargetForExpr(expr)
	if !ok {
		return -1, false, nil
	}
	ownedLocal := -1
	ownedCount := 0
	for _, cleanup := range l.ownedAllocCleanups {
		if cleanup.local >= target.Base &&
			cleanup.local < target.Base+target.SlotCount {
			if ownedLocal < 0 {
				ownedLocal = cleanup.local
			}
			ownedCount++
		}
	}
	if ownedCount > 1 {
		name := target.Name
		if name == "" {
			name = fmt.Sprintf("local%d", target.Base)
		}
		return -1, false, fmt.Errorf(
			("%s: returning aggregate '%s' with multiple owned return slots " +
				"requires typed ownership summaries"),
			frontend.FormatPos(expr.Pos()),
			name,
		)
	}
	if ownedLocal < 0 {
		return -1, false, nil
	}
	return ownedLocal, true, nil
}

func (l *lowerer) ownedAllocCleanupForCatchRelayResult(
	expr frontend.Expr,
) (ownedAllocCleanup, int, bool) {
	catchExpr, ok := expr.(*frontend.CatchExpr)
	if !ok || catchExpr == nil {
		return ownedAllocCleanup{}, 0, false
	}
	call, ok := catchExpr.Call.(*frontend.CallExpr)
	if !ok || call == nil {
		return ownedAllocCleanup{}, 0, false
	}
	summary, ok := l.ownedThrowSummaryForCallExpr(call)
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	resultInfo, ok := l.locals[catchExpr.ResultLocal]
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	resultSlot, ok := ownedReturnStorageSlot(catchExpr.ResultType, l.types)
	if !ok || resultSlot < 0 || resultSlot >= resultInfo.SlotCount {
		return ownedAllocCleanup{}, 0, false
	}
	callForReturn := lowerCallExprWithBuiltinAlias(call)
	successSummary, hasOwnedSuccess := l.ownedReturnSummaryForCallName(
		callForReturn.Name,
	)
	if hasOwnedSuccess &&
		(successSummary.returnSlot < 0 || successSummary.returnSlot != resultSlot) {
		return ownedAllocCleanup{}, 0, false
	}
	if !summary.alwaysThrows && !hasOwnedSuccess {
		return ownedAllocCleanup{}, 0, false
	}
	if !catchExprRelaysOwnedError(
		catchExpr,
		catchExpr.ErrorType,
		catchExpr.ResultType,
		summary.errorSlot,
		l.types,
		func(value frontend.Expr, resultSlot int) bool {
			return l.catchCaseValueProducesOwnedResult(
				value,
				catchExpr.ResultType,
				resultSlot,
			)
		},
	) {
		return ownedAllocCleanup{}, 0, false
	}
	cleanup := ownedAllocCleanup{
		local:       resultInfo.Base + resultSlot,
		scopeDepth:  l.ownedLocalScopeDepthForLocal(resultInfo.Base + resultSlot),
		layoutID:    summary.layoutID,
		domain:      summary.domain,
		releaseKind: summary.releaseKind,
	}
	if sourceCleanup, ok := l.catchRelayLocalCleanup(catchExpr, resultSlot); ok &&
		summary.alwaysThrows {
		cleanup.layoutID = sourceCleanup.layoutID
		cleanup.domain = sourceCleanup.domain
		cleanup.releaseKind = sourceCleanup.releaseKind
	}
	return cleanup, resultSlot, true
}

func (l *lowerer) catchCaseValueProducesOwnedResult(
	value frontend.Expr,
	resultType string,
	resultSlot int,
) bool {
	if cleanup, target, ok := l.ownedAllocCleanupForExprWithTarget(value); ok {
		sourceSlot := cleanup.local - target.Base
		if sourceSlot == resultSlot {
			return true
		}
	}
	return catchCaseValueProducesOwnedResult(
		value,
		resultType,
		resultSlot,
		l.funcs,
		l.types,
		l.ownedReturnSummaries,
		nil,
	)
}

func (l *lowerer) catchRelayLocalCleanup(
	catchExpr *frontend.CatchExpr,
	resultSlot int,
) (ownedAllocCleanup, bool) {
	plan, ok := l.catchRelayLocalCleanupPlan(catchExpr, resultSlot)
	if !ok || len(plan.cleanups) != 1 {
		return ownedAllocCleanup{}, false
	}
	return plan.cleanups[0], true
}

func (l *lowerer) catchRelayLocalCleanupPlan(
	catchExpr *frontend.CatchExpr,
	resultSlot int,
) (catchRelayLocalCleanupPlan, bool) {
	if catchExpr == nil || len(catchExpr.Cases) == 0 {
		return catchRelayLocalCleanupPlan{}, false
	}
	plan := catchRelayLocalCleanupPlan{
		selected: make([]int, len(catchExpr.Cases)),
	}
	cleanupByLocal := map[int]int{}
	var relayDomain ir.IROwnershipDomain
	var relayReleaseKind ir.IRReleaseKind
	hasRelayMetadata := false
	for i, c := range catchExpr.Cases {
		if c.Default && c.Guard != nil {
			return catchRelayLocalCleanupPlan{}, false
		}
		cleanup, target, ok := l.ownedAllocCleanupForExprWithTarget(c.Value)
		if !ok {
			return catchRelayLocalCleanupPlan{}, false
		}
		sourceSlot := cleanup.local - target.Base
		if sourceSlot != resultSlot {
			return catchRelayLocalCleanupPlan{}, false
		}
		if !hasRelayMetadata {
			relayDomain = cleanup.domain
			relayReleaseKind = cleanup.releaseKind
			hasRelayMetadata = true
		} else if cleanup.domain != relayDomain || cleanup.releaseKind != relayReleaseKind {
			return catchRelayLocalCleanupPlan{}, false
		}
		cleanupIndex, ok := cleanupByLocal[cleanup.local]
		if ok {
			existing := plan.cleanups[cleanupIndex]
			if cleanup.layoutID != existing.layoutID ||
				cleanup.domain != existing.domain ||
				cleanup.releaseKind != existing.releaseKind {
				return catchRelayLocalCleanupPlan{}, false
			}
		} else {
			cleanupIndex = len(plan.cleanups)
			cleanupByLocal[cleanup.local] = cleanupIndex
			plan.cleanups = append(plan.cleanups, cleanup)
		}
		plan.selected[i] = cleanupIndex
	}
	return plan, len(plan.cleanups) > 0
}

func (l *lowerer) emitCatchRelayUnselectedLocalCleanups(
	plan catchRelayLocalCleanupPlan,
	caseIndex int,
	pos frontend.Position,
) {
	if caseIndex < 0 || caseIndex >= len(plan.selected) {
		return
	}
	selected := plan.selected[caseIndex]
	for i, cleanup := range plan.cleanups {
		if i == selected {
			continue
		}
		l.emitOwnedAllocCleanupFor(cleanup, pos)
	}
}

func (l *lowerer) emitCatchRelayAllLocalCleanups(
	plan catchRelayLocalCleanupPlan,
	pos frontend.Position,
) {
	for _, cleanup := range plan.cleanups {
		l.emitOwnedAllocCleanupFor(cleanup, pos)
	}
}

func (l *lowerer) forgetCatchRelayLocalCleanups(plan catchRelayLocalCleanupPlan) {
	for _, cleanup := range plan.cleanups {
		l.forgetOwnedAllocCleanupLocal(cleanup.local)
	}
}

func (l *lowerer) ownedAllocCleanupForNonOwnedErrorCatchResult(
	expr frontend.Expr,
) (ownedAllocCleanup, int, bool) {
	catchExpr, ok := expr.(*frontend.CatchExpr)
	if !ok || catchExpr == nil {
		return ownedAllocCleanup{}, 0, false
	}
	source, resultSlot, condition, ok := catchExprNonOwnedErrorOwnedResultSourceInfo(
		expr,
		catchExpr.ResultType,
		l.funcs,
		l.types,
		l.ownedReturnSummaries,
	)
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	resultInfo, ok := l.locals[catchExpr.ResultLocal]
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	if resultSlot < 0 || resultSlot >= resultInfo.SlotCount {
		return ownedAllocCleanup{}, 0, false
	}
	cleanup := ownedAllocCleanup{
		local:       resultInfo.Base + resultSlot,
		scopeDepth:  l.ownedLocalScopeDepthForLocal(resultInfo.Base + resultSlot),
		layoutID:    "layout:" + source,
		domain:      ir.IROwnershipDomainHeap,
		releaseKind: ir.IRReleaseKindLinuxMmap,
	}
	if condition.conditional {
		conditionalTagSlot, guardOK := conditionalOwnedReturnGuardSlot(
			catchExpr.ResultType,
			resultSlot,
			l.types,
		)
		if !guardOK ||
			conditionalTagSlot < 0 ||
			conditionalTagSlot >= resultInfo.SlotCount ||
			conditionalTagSlot == resultSlot {
			return ownedAllocCleanup{}, 0, false
		}
		cleanup.conditionalLocal = resultInfo.Base + conditionalTagSlot
		cleanup.hasConditionalLocal = true
		cleanup.hasConditionalTagExactValue = condition.hasExactTagValue
		cleanup.conditionalTagExactValue = condition.exactTagValue
	}
	return cleanup, resultSlot, true
}

func (l *lowerer) ownedAllocCleanupForOwnedErrorMixedCatchResult(
	expr frontend.Expr,
) (ownedAllocCleanup, int, bool) {
	catchExpr, ok := expr.(*frontend.CatchExpr)
	if !ok || catchExpr == nil {
		return ownedAllocCleanup{}, 0, false
	}
	_, resultSlot, condition, ok := catchExprOwnedErrorMixedResultSourceInfo(
		expr,
		catchExpr.ResultType,
		l.funcs,
		l.types,
		l.ownedReturnSummaries,
		l.ownedThrowSummaries,
	)
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	resultInfo, ok := l.locals[catchExpr.ResultLocal]
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	if resultSlot < 0 || resultSlot >= resultInfo.SlotCount {
		return ownedAllocCleanup{}, 0, false
	}
	call, ok := catchExpr.Call.(*frontend.CallExpr)
	if !ok || call == nil {
		return ownedAllocCleanup{}, 0, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	summary, ok := l.ownedReturnSummaryForCallName(call.Name)
	if !ok ||
		summary.returnSlot < 0 ||
		summary.returnSlot != resultSlot {
		return ownedAllocCleanup{}, 0, false
	}
	cleanup := ownedAllocCleanup{
		local:       resultInfo.Base + resultSlot,
		scopeDepth:  l.ownedLocalScopeDepthForLocal(resultInfo.Base + resultSlot),
		layoutID:    summary.layoutID,
		domain:      summary.domain,
		releaseKind: summary.releaseKind,
	}
	if condition.conditional {
		conditionalTagSlot, guardOK := conditionalOwnedReturnGuardSlot(
			catchExpr.ResultType,
			resultSlot,
			l.types,
		)
		if !guardOK ||
			conditionalTagSlot < 0 ||
			conditionalTagSlot >= resultInfo.SlotCount ||
			conditionalTagSlot == resultSlot {
			return ownedAllocCleanup{}, 0, false
		}
		cleanup.conditionalLocal = resultInfo.Base + conditionalTagSlot
		cleanup.hasConditionalLocal = true
		cleanup.hasConditionalTagExactValue = condition.hasExactTagValue
		cleanup.conditionalTagExactValue = condition.exactTagValue
	}
	return cleanup, resultSlot, true
}

func (l *lowerer) ownedAllocCleanupLocalForExpr(expr frontend.Expr) (int, bool) {
	target, ok := l.ownedAllocCleanupTargetForExpr(expr)
	if !ok {
		return -1, false
	}
	for _, cleanup := range l.ownedAllocCleanups {
		if cleanup.local >= target.Base &&
			cleanup.local < target.Base+target.SlotCount {
			return cleanup.local, true
		}
	}
	return -1, false
}

func (l *lowerer) ownedAllocCleanupTargetForExpr(
	expr frontend.Expr,
) (lvalueInfo, bool) {
	if _, _, _, ok := splitFieldPathLower(expr); !ok {
		return lvalueInfo{}, false
	}
	target, err := l.resolveLValue(expr)
	if err != nil || target.Global || target.SlotCount <= 0 {
		return lvalueInfo{}, false
	}
	return target, true
}

func (l *lowerer) ownedAllocCleanupForAssignedTarget(
	target lvalueInfo,
) (ownedAllocCleanup, bool) {
	if target.Global || target.SlotCount <= 0 {
		return ownedAllocCleanup{}, false
	}
	for _, cleanup := range l.ownedAllocCleanups {
		if cleanup.local >= target.Base &&
			cleanup.local < target.Base+target.SlotCount {
			return cleanup, true
		}
	}
	return ownedAllocCleanup{}, false
}

func (l *lowerer) forgetOwnedAllocCleanupLocal(local int) {
	out := l.ownedAllocCleanups[:0]
	for _, cleanup := range l.ownedAllocCleanups {
		if cleanup.local != local {
			out = append(out, cleanup)
		}
	}
	l.ownedAllocCleanups = out
}

func (l *lowerer) consumedOwnedAllocLocals(
	args []frontend.Expr,
	paramOwnership []string,
) []int {
	if !l.ownedAllocDropLowering {
		return nil
	}
	locals := []int(nil)
	for i, arg := range args {
		if i >= len(paramOwnership) || paramOwnership[i] != "consume" {
			continue
		}
		local, ok := l.ownedAllocCleanupLocalForExpr(arg)
		if !ok {
			continue
		}
		locals = append(locals, local)
	}
	return locals
}

func (l *lowerer) forgetOwnedAllocCleanupsFromScope(minScopeDepth int) {
	out := l.ownedAllocCleanups[:0]
	for _, cleanup := range l.ownedAllocCleanups {
		scopeDepth := cleanup.scopeDepth
		if scopeDepth == 0 {
			scopeDepth = 1
		}
		if scopeDepth < minScopeDepth {
			out = append(out, cleanup)
		}
	}
	l.ownedAllocCleanups = out
}

func (l *lowerer) transferOwnedAllocCleanupToLocal(
	cleanup ownedAllocCleanup,
	local int,
) {
	sourceLocal := cleanup.local
	conditionalDelta := cleanup.conditionalLocal - sourceLocal
	l.forgetOwnedAllocCleanupLocal(sourceLocal)
	if sourceLocal != local {
		l.forgetOwnedAllocCleanupLocal(local)
		l.markMovedOwnedLocal(sourceLocal, local)
	}
	l.clearMovedOwnedLocal(local)
	cleanup.local = local
	if cleanup.hasConditionalLocal {
		cleanup.conditionalLocal = local + conditionalDelta
	}
	cleanup.scopeDepth = l.ownedLocalScopeDepthForLocal(local)
	l.ownedAllocCleanups = append(l.ownedAllocCleanups, cleanup)
}

func (l *lowerer) rememberOwnedAllocCleanupAtLocal(
	cleanup ownedAllocCleanup,
	local int,
	conditionalLocal int,
	condition ownedReturnCondition,
) {
	l.forgetOwnedAllocCleanupLocal(local)
	l.clearMovedOwnedLocal(local)
	cleanup.local = local
	cleanup.scopeDepth = l.ownedLocalScopeDepthForLocal(local)
	cleanup.hasConditionalLocal = condition.conditional
	cleanup.hasConditionalTagExactValue = condition.hasExactTagValue
	cleanup.conditionalTagExactValue = condition.exactTagValue
	if condition.conditional {
		cleanup.conditionalLocal = conditionalLocal
	}
	l.ownedAllocCleanups = append(l.ownedAllocCleanups, cleanup)
}

func (l *lowerer) markMovedOwnedLocal(sourceLocal int, destLocal int) {
	if !l.ownedAllocDropLowering || sourceLocal < 0 {
		return
	}
	l.movedOwnedLocals[sourceLocal] = destLocal
}

func (l *lowerer) clearMovedOwnedLocal(local int) {
	if !l.ownedAllocDropLowering || local < 0 {
		return
	}
	delete(l.movedOwnedLocals, local)
}

func (l *lowerer) clearMovedOwnedLocalRange(base int, slotCount int) {
	if !l.ownedAllocDropLowering || base < 0 {
		return
	}
	if slotCount <= 0 {
		slotCount = 1
	}
	for slot := base; slot < base+slotCount; slot++ {
		delete(l.movedOwnedLocals, slot)
	}
}

func (l *lowerer) rejectMovedOwnedLocalUse(
	target lvalueInfo,
	pos frontend.Position,
) error {
	if !l.ownedAllocDropLowering || target.Global || len(l.movedOwnedLocals) == 0 {
		return nil
	}
	slotCount := target.SlotCount
	if slotCount <= 0 {
		slotCount = 1
	}
	movedSlot := -1
	destLocal := -1
	for slot := target.Base; slot < target.Base+slotCount; slot++ {
		dest, moved := l.movedOwnedLocals[slot]
		if !moved {
			continue
		}
		movedSlot = slot
		destLocal = dest
		break
	}
	if movedSlot < 0 {
		return nil
	}
	name := target.Name
	if name == "" {
		name = fmt.Sprintf("local%d", target.Base)
	}
	if destLocal >= 0 {
		return fmt.Errorf(
			"%s: use after move of owned local '%s' to local%d",
			frontend.FormatPos(pos),
			name,
			destLocal,
		)
	}
	if movedSlot != target.Base {
		return fmt.Errorf(
			"%s: use after move of owned local '%s' slot %d",
			frontend.FormatPos(pos),
			name,
			movedSlot,
		)
	}
	return fmt.Errorf(
		"%s: use after move of owned local '%s'",
		frontend.FormatPos(pos),
		name,
	)
}

func (l *lowerer) rejectOwnedIndexStoreValue(
	value frontend.Expr,
	pos frontend.Position,
) error {
	if !l.ownedAllocDropLowering || !l.exprContainsTrackedOwnedValue(value) {
		return nil
	}
	return fmt.Errorf(
		"%s: index store of owned value requires typed ownership summaries",
		frontend.FormatPos(pos),
	)
}

func (l *lowerer) rejectInlineOwnedReturnValue(
	value frontend.Expr,
	pos frontend.Position,
) error {
	if !l.ownedAllocDropLowering {
		return nil
	}
	if l.exprHasMultipleTrackedOwnedEnumPayloadSlots(value, l.returnType) {
		return fmt.Errorf(
			"%s: multiple owned enum payload slots require typed ownership summaries",
			frontend.FormatPos(pos),
		)
	}
	if !l.exprIsUnsupportedInlineOwnedAggregateExit(value) {
		return nil
	}
	if _, _, ok := l.ownedAllocCleanupForStructLiteralField(value, l.returnType); ok {
		return nil
	}
	return fmt.Errorf(
		"%s: inline owned return requires typed ownership summaries",
		frontend.FormatPos(pos),
	)
}

func (l *lowerer) rejectInlineOwnedThrowValue(
	value frontend.Expr,
	pos frontend.Position,
) error {
	if !l.ownedAllocDropLowering {
		return nil
	}
	if l.exprHasMultipleTrackedOwnedEnumPayloadSlots(value, l.throwsType) {
		return fmt.Errorf(
			"%s: multiple owned enum payload slots require typed ownership summaries",
			frontend.FormatPos(pos),
		)
	}
	if !l.exprIsUnsupportedInlineOwnedAggregateExit(value) {
		return nil
	}
	if _, _, ok := l.ownedAllocCleanupForStructLiteralField(value, l.throwsType); ok {
		return nil
	}
	return fmt.Errorf(
		"%s: inline owned throw requires typed ownership summaries",
		frontend.FormatPos(pos),
	)
}

func (l *lowerer) rejectLocalStagedOwnedEnumPayloadValue(
	value frontend.Expr,
	destType string,
	pos frontend.Position,
) error {
	if !l.ownedAllocDropLowering ||
		!l.exprHasMultipleTrackedOwnedEnumPayloadSlots(value, destType) {
		return nil
	}
	return fmt.Errorf(
		"%s: multiple owned enum payload slots require typed ownership summaries",
		frontend.FormatPos(pos),
	)
}

func (l *lowerer) exprHasMultipleTrackedOwnedEnumPayloadSlots(
	expr frontend.Expr,
	destType string,
) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	typeName, caseInfo, ok := enumCaseConstructorInfo(call, destType, l.types)
	if !ok || typeName != destType {
		return false
	}
	staticOwnedCount := enumCaseOwnedPayloadSlotCount(caseInfo, l.types)
	ownedCount := 0
	for i, arg := range call.Args {
		if i >= len(caseInfo.PayloadTypes) || i >= len(caseInfo.PayloadSlots) {
			return false
		}
		ownedCount += l.trackedOwnedSlotCountForExpr(
			arg,
			caseInfo.PayloadTypes[i],
			caseInfo.PayloadSlots[i],
		)
		if ownedCount > 1 {
			return true
		}
	}
	return ownedCount > 0 && staticOwnedCount > 1
}

func enumCaseOwnedPayloadSlotCount(
	caseInfo semantics.EnumCaseInfo,
	types map[string]*semantics.TypeInfo,
) int {
	count := 0
	for _, payloadType := range caseInfo.PayloadTypes {
		count += ownedStorageSlotCount(payloadType, types)
		if count > 1 {
			return 2
		}
	}
	return count
}

func (l *lowerer) trackedOwnedSlotCountForExpr(
	expr frontend.Expr,
	typeName string,
	slotCount int,
) int {
	if expr == nil || slotCount <= 0 {
		return 0
	}
	if target, ok := l.ownedAllocCleanupTargetForExpr(expr); ok {
		count := 0
		for _, cleanup := range l.ownedAllocCleanups {
			if cleanup.local >= target.Base &&
				cleanup.local < target.Base+target.SlotCount {
				count++
			}
		}
		return count
	}
	if typeName == "ptr" && isDirectAllocBytesCall(expr) {
		return 1
	}
	if summary, ok := l.ownedReturnSummaryForCallExpr(expr); ok {
		if summary.returnSlot >= 0 && summary.returnSlot < slotCount {
			return 1
		}
		return 0
	}
	if call, ok := expr.(*frontend.CallExpr); ok && call != nil {
		_, caseInfo, ok := enumCaseConstructorInfo(call, typeName, l.types)
		if !ok {
			return 0
		}
		total := 0
		for i, arg := range call.Args {
			if i >= len(caseInfo.PayloadTypes) || i >= len(caseInfo.PayloadSlots) {
				return 0
			}
			total += l.trackedOwnedSlotCountForExpr(
				arg,
				caseInfo.PayloadTypes[i],
				caseInfo.PayloadSlots[i],
			)
		}
		return total
	}
	lit, ok := expr.(*frontend.StructLitExpr)
	if !ok || lit == nil {
		return 0
	}
	info, ok := l.types[typeName]
	if !ok || info == nil || info.Kind != semantics.TypeStruct {
		return 0
	}
	fieldValues := make(map[string]frontend.Expr, len(lit.Fields))
	for _, field := range lit.Fields {
		fieldValues[field.Name] = field.Value
	}
	total := 0
	for _, field := range info.Fields {
		value, ok := fieldValues[field.Name]
		if !ok {
			continue
		}
		total += l.trackedOwnedSlotCountForExpr(value, field.TypeName, field.SlotCount)
	}
	return total
}

func (l *lowerer) exprIsUnsupportedInlineOwnedAggregateExit(expr frontend.Expr) bool {
	if expr == nil {
		return false
	}
	lit, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		return false
	}
	for _, field := range lit.Fields {
		if l.exprContainsTrackedOwnedValue(field.Value) {
			return true
		}
	}
	return false
}

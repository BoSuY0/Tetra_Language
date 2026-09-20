package plir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

const (
	cleanupKindDefer           = "defer"
	cleanupKindOwnedAllocation = "owned_allocation"
	cleanupKindOwnedValue      = "owned_value"
	cleanupKindIslandScope     = "island_scope"
)

type cleanupPlanItem struct {
	kind                string
	ownerPath           string
	source              string
	releaseBindingID    string
	releaseDescriptorID string
	guardIDs            []string
}

type cleanupPlanState struct {
	defers  []cleanupPlanItem
	owners  []cleanupPlanItem
	moved   map[string]bool
	stopped bool
}

type cleanupPlanBuilder struct {
	builder           *builder
	actions           []CleanupAction
	releaseBirthIndex map[string]int
	loops             []cleanupPlanLoopScope
}

type cleanupPlanLoopScope struct {
	deferStart int
	ownerStart int
}

func CleanupPlanDigest(actions []CleanupAction) (string, error) {
	if len(actions) == 0 {
		return "", nil
	}
	payload := struct {
		Schema  string          `json:"schema"`
		Actions []CleanupAction `json:"actions"`
	}{
		Schema:  "tetra.plir.cleanup-plan.v1",
		Actions: actions,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "cleanup:sha256:" + hex.EncodeToString(sum[:]), nil
}

func (b *builder) cleanupPlan() []CleanupAction {
	if b == nil || b.fn.Decl == nil {
		return nil
	}
	planner := cleanupPlanBuilder{
		builder:           b,
		releaseBirthIndex: map[string]int{},
	}
	state := cleanupPlanState{
		owners: planner.consumeParamOwners(),
		moved:  map[string]bool{},
	}
	planner.walkBlock(b.fn.Decl.Body, b.fn.Decl.Pos, state)
	return planner.actions
}

func (p *cleanupPlanBuilder) walkBlock(
	stmts []frontend.Stmt,
	pos frontend.Position,
	state cleanupPlanState,
) cleanupPlanState {
	deferStart := len(state.defers)
	ownerStart := len(state.owners)
	for _, stmt := range stmts {
		state = p.walkStmt(stmt, state)
		if state.stopped {
			break
		}
	}
	if !state.stopped {
		p.emitCleanupEdge("block", pos, state, deferStart, ownerStart, "")
	}
	stopped := state.stopped
	state.defers = state.defers[:deferStart]
	state.owners = state.owners[:ownerStart]
	state.stopped = stopped
	return state
}

func (p *cleanupPlanBuilder) walkStmt(
	stmt frontend.Stmt,
	state cleanupPlanState,
) cleanupPlanState {
	switch s := stmt.(type) {
	case *frontend.DeferStmt:
		source := sourceString(s.At)
		state.defers = append(state.defers, cleanupPlanItem{
			kind:      cleanupKindDefer,
			ownerPath: "defer:" + source,
			source:    source,
		})
	case *frontend.LetStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.markIdentityTransfer(s.Value, &state)
		if item, ok := p.nextReleaseOwnerItem(s.Name, sourceString(s.At)); ok {
			p.clearTransferred(s.Name, &state)
			state.owners = append(state.owners, item)
		} else if items := p.aggregateFieldReleaseOwnerItems(s); len(items) != 0 {
			for _, item := range items {
				p.clearTransferred(item.ownerPath, &state)
				state.owners = append(state.owners, item)
			}
		} else if p.isOwnedAllocationLet(s) {
			state.owners = append(state.owners, cleanupPlanItem{
				kind:      cleanupKindOwnedAllocation,
				ownerPath: s.Name,
				source:    sourceString(s.At),
			})
		}
	case *frontend.AssignStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.markIdentityTransfer(s.Value, &state)
		if target, ok := s.Target.(*frontend.IdentExpr); ok {
			if exprPath(s.Value) != target.Name {
				state.owners = removeCleanupOwnersForPath(state.owners, target.Name)
			}
			if item, born := p.nextReleaseOwnerItem(
				target.Name,
				sourceString(s.At),
			); born {
				p.clearTransferred(target.Name, &state)
				state.owners = append(state.owners, item)
			}
		}
	case *frontend.ExprStmt:
		p.walkExprForTransfers(s.Expr, &state)
	case *frontend.PrintStmt:
		p.walkExprForTransfers(s.Value, &state)
	case *frontend.FreeStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.markTransferred(exprPath(s.Value), &state)
	case *frontend.DropStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.markTransferred(exprPath(s.Value), &state)
		// A drop written through an aggregate field names the field, while the
		// cleanup owner is keyed by the local the field took the allocation
		// from. The checker resolved that alias into OwnerPath, so retire that
		// owner too or the frame would free the same allocation again.
		p.markTransferred(s.OwnerPath, &state)
		// A whole aggregate drop closes one allocation per owned field, each
		// under its own cleanup owner.
		if p.builder != nil {
			for _, owner := range p.builder.fn.AggregateDropOwners[s] {
				p.markTransferred(owner, &state)
			}
		}
	case *frontend.ReturnStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.emitCleanupEdge("return", s.At, state, 0, 0, exprPath(s.Value))
		state.stopped = true
	case *frontend.ThrowStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.emitCleanupEdge("throw", s.At, state, 0, 0, exprPath(s.Value))
		state.stopped = true
	case *frontend.IfStmt:
		p.walkExprForTransfers(s.Cond, &state)
		thenState := p.cloneState(state)
		thenState = p.walkBlock(s.Then, s.At, thenState)
		elseState := p.cloneState(state)
		elseState = p.walkBlock(s.Else, s.At, elseState)
		if len(s.Else) > 0 && thenState.stopped && elseState.stopped {
			state.stopped = true
		}
	case *frontend.IfLetStmt:
		p.walkExprForTransfers(s.Value, &state)
		thenState := p.cloneState(state)
		thenState = p.walkBlock(s.Then, s.At, thenState)
		elseState := p.cloneState(state)
		elseState = p.walkBlock(s.Else, s.At, elseState)
		if len(s.Else) > 0 && thenState.stopped && elseState.stopped {
			state.stopped = true
		}
	case *frontend.MatchStmt:
		p.walkExprForTransfers(s.Value, &state)
		if next, ok := p.walkClosedMemoryRawFreeResultMatchV1(s, state); ok {
			return next
		}
		for i := range s.Cases {
			c := &s.Cases[i]
			p.walkExprForTransfers(c.Guard, &state)
			caseState := p.cloneState(state)
			p.walkBlock(c.Body, c.At, caseState)
		}
	case *frontend.WhileStmt:
		p.walkExprForTransfers(s.Cond, &state)
		bodyState := p.cloneState(state)
		p.pushLoopScope(bodyState)
		p.walkBlock(s.Body, s.At, bodyState)
		p.popLoopScope()
	case *frontend.ForRangeStmt:
		p.walkExprForTransfers(s.Start, &state)
		p.walkExprForTransfers(s.End, &state)
		p.walkExprForTransfers(s.Iterable, &state)
		bodyState := p.cloneState(state)
		p.pushLoopScope(bodyState)
		p.walkBlock(s.Body, s.At, bodyState)
		p.popLoopScope()
	case *frontend.BreakStmt:
		if loop, ok := p.currentLoopScope(); ok {
			p.emitCleanupEdge(
				"break",
				s.At,
				state,
				loop.deferStart,
				loop.ownerStart,
				"",
			)
			state.stopped = true
		}
	case *frontend.ContinueStmt:
		if loop, ok := p.currentLoopScope(); ok {
			p.emitCleanupEdge(
				"continue",
				s.At,
				state,
				loop.deferStart,
				loop.ownerStart,
				"",
			)
			state.stopped = true
		}
	case *frontend.IslandStmt:
		p.walkExprForTransfers(s.Size, &state)
		state.owners = append(state.owners, cleanupPlanItem{
			kind:      cleanupKindIslandScope,
			ownerPath: s.Name,
			source:    sourceString(s.At),
		})
		ownerStart := len(state.owners) - 1
		bodyState := p.walkBlock(s.Body, s.At, state)
		if !bodyState.stopped {
			p.emitCleanupEdge("island_exit", s.At, state, len(state.defers), ownerStart, "")
		}
		state.owners = state.owners[:ownerStart]
		state.stopped = bodyState.stopped
	case *frontend.UnsafeStmt:
		state = p.walkBlock(s.Body, s.At, state)
	}
	return state
}

func (p *cleanupPlanBuilder) pushLoopScope(state cleanupPlanState) {
	if p == nil {
		return
	}
	p.loops = append(p.loops, cleanupPlanLoopScope{
		deferStart: len(state.defers),
		ownerStart: len(state.owners),
	})
}

func (p *cleanupPlanBuilder) popLoopScope() {
	if p == nil || len(p.loops) == 0 {
		return
	}
	p.loops = p.loops[:len(p.loops)-1]
}

func (p *cleanupPlanBuilder) currentLoopScope() (cleanupPlanLoopScope, bool) {
	if p == nil || len(p.loops) == 0 {
		return cleanupPlanLoopScope{}, false
	}
	return p.loops[len(p.loops)-1], true
}

func removeCleanupOwnersForPath(
	owners []cleanupPlanItem,
	ownerPath string,
) []cleanupPlanItem {
	if ownerPath == "" || len(owners) == 0 {
		return owners
	}
	out := owners[:0]
	for _, owner := range owners {
		if owner.ownerPath != ownerPath {
			out = append(out, owner)
		}
	}
	return out
}

func (p *cleanupPlanBuilder) emitCleanupEdge(
	edge string,
	pos frontend.Position,
	state cleanupPlanState,
	deferStart int,
	ownerStart int,
	transferPath string,
) {
	source := edge
	if formatted := sourceString(pos); formatted != "" {
		source += "@" + formatted
	}
	for i := len(state.defers) - 1; i >= deferStart; i-- {
		p.appendAction(state.defers[i], source)
	}
	for i := len(state.owners) - 1; i >= ownerStart; i-- {
		item := state.owners[i]
		if item.ownerPath == transferPath || state.moved[item.ownerPath] {
			continue
		}
		p.appendAction(item, source)
	}
}

func (p *cleanupPlanBuilder) appendAction(item cleanupPlanItem, source string) {
	if item.kind == "" || source == "" {
		return
	}
	p.actions = append(p.actions, CleanupAction{
		Kind:                item.kind,
		OwnerPath:           item.ownerPath,
		Source:              source,
		Order:               len(p.actions),
		ReleaseBindingID:    item.releaseBindingID,
		ReleaseDescriptorID: item.releaseDescriptorID,
		GuardIDs:            append([]string(nil), item.guardIDs...),
	})
}

func (p *cleanupPlanBuilder) consumeParamOwners() []cleanupPlanItem {
	if p == nil || p.builder == nil || p.builder.fn.Decl == nil {
		return nil
	}
	var out []cleanupPlanItem
	for _, param := range p.builder.fn.Decl.Params {
		if param.Ownership != "consume" {
			continue
		}
		if item, ok := p.nextReleaseOwnerItem(
			param.Name,
			"entry:param:"+param.Name,
		); ok {
			out = append(out, item)
		}
	}
	return out
}

func (p *cleanupPlanBuilder) nextReleaseOwnerItem(
	ownerPath string,
	source string,
) (cleanupPlanItem, bool) {
	if p == nil || p.builder == nil || ownerPath == "" {
		return cleanupPlanItem{}, false
	}
	births := p.builder.releaseBirthByOwner[ownerPath]
	index := p.releaseBirthIndex[ownerPath]
	if index >= len(births) {
		return cleanupPlanItem{}, false
	}
	bindingID := births[index]
	p.releaseBirthIndex[ownerPath] = index + 1
	binding, ok := p.builder.releaseBindingByID[bindingID]
	if !ok || binding.ID == "" {
		return cleanupPlanItem{}, false
	}
	return cleanupPlanItem{
		kind:                cleanupKindOwnedValue,
		ownerPath:           ownerPath,
		source:              source,
		releaseBindingID:    binding.ID,
		releaseDescriptorID: binding.DescriptorID,
		guardIDs: releaseDescriptorGuardIDs(
			p.builder.releasePool,
			binding.DescriptorID,
		),
	}, true
}

// aggregateFieldReleaseOwnerItems collects the cleanup owners of a let whose
// aggregate fields were born in place.
//
// A field filled by an allocation builtin has no local, so its release binding
// is anchored on the field path rather than on the let target. Looking only
// under the target's own name left such a binding with a birth and no terminal,
// which the PLIR verifier reports. The fields are visited in literal order, the
// same order the builder created the births in, so the cleanup frame retires
// them in the reverse of that order.
func (p *cleanupPlanBuilder) aggregateFieldReleaseOwnerItems(
	stmt *frontend.LetStmt,
) []cleanupPlanItem {
	if p == nil || stmt == nil || stmt.Name == "" {
		return nil
	}
	literal, ok := stmt.Value.(*frontend.StructLitExpr)
	if !ok {
		return nil
	}
	source := sourceString(stmt.At)
	var items []cleanupPlanItem
	for _, field := range literal.Fields {
		item, born := p.nextReleaseOwnerItem(stmt.Name+"."+field.Name, source)
		if !born {
			continue
		}
		items = append(items, item)
	}
	return items
}

func (p *cleanupPlanBuilder) markIdentityTransfer(
	expr frontend.Expr,
	state *cleanupPlanState,
) {
	if _, ok := expr.(*frontend.IdentExpr); !ok {
		return
	}
	p.markTransferred(exprPath(expr), state)
}

func (p *cleanupPlanBuilder) isOwnedAllocationLet(stmt *frontend.LetStmt) bool {
	if stmt == nil || stmt.Name == "" {
		return false
	}
	info, ok := p.builder.fn.Locals[stmt.Name]
	if !ok || info.TypeName != "ptr" {
		return false
	}
	call, ok := stmt.Value.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	return cleanupResolvedCallName(call) == "core.__alloc_bytes_internal"
}

func (p *cleanupPlanBuilder) walkExprForTransfers(
	expr frontend.Expr,
	state *cleanupPlanState,
) {
	switch e := expr.(type) {
	case nil:
		return
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			p.walkExprForTransfers(arg, state)
		}
		sig, ok := p.funcSigForCleanupCall(e)
		if !ok {
			return
		}
		for i, arg := range e.Args {
			if i >= len(sig.ParamOwnership) || sig.ParamOwnership[i] != "consume" {
				continue
			}
			p.markTransferred(exprPath(arg), state)
		}
	case *frontend.BinaryExpr:
		p.walkExprForTransfers(e.Left, state)
		p.walkExprForTransfers(e.Right, state)
	case *frontend.UnaryExpr:
		p.walkExprForTransfers(e.X, state)
	case *frontend.TryExpr:
		p.walkExprForTransfers(e.X, state)
		p.emitCleanupEdge("try_error", e.At, *state, 0, 0, "")
	case *frontend.AwaitExpr:
		p.walkExprForTransfers(e.X, state)
	case *frontend.IndexExpr:
		p.walkExprForTransfers(e.Base, state)
		p.walkExprForTransfers(e.Index, state)
	case *frontend.FieldAccessExpr:
		p.walkExprForTransfers(e.Base, state)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			p.walkExprForTransfers(field.Value, state)
		}
	case *frontend.MatchExpr:
		p.walkExprForTransfers(e.Value, state)
		for _, c := range e.Cases {
			p.walkExprForTransfers(c.Guard, state)
			p.walkExprForTransfers(c.Value, state)
		}
	case *frontend.CatchExpr:
		p.walkExprForTransfers(e.Call, state)
		for _, c := range e.Cases {
			p.walkExprForTransfers(c.Guard, state)
			p.walkExprForTransfers(c.Value, state)
		}
	}
}

func (p *cleanupPlanBuilder) walkClosedMemoryRawFreeResultMatchV1(
	match *frontend.MatchStmt,
	state cleanupPlanState,
) (cleanupPlanState, bool) {
	if p == nil || p.builder == nil {
		return state, false
	}
	rootName, rejectedOwner, ok :=
		p.builder.closedMemoryRawFreeResultMatchShapeV1(match)
	if !ok {
		return state, false
	}
	rootIndex := -1
	var root cleanupPlanItem
	for index := len(state.owners) - 1; index >= 0; index-- {
		if state.owners[index].ownerPath == rootName {
			rootIndex = index
			root = state.owners[index]
			break
		}
	}
	if rootIndex < 0 || root.releaseBindingID == "" {
		return state, false
	}
	state.owners = append(
		append([]cleanupPlanItem(nil), state.owners[:rootIndex]...),
		state.owners[rootIndex+1:]...,
	)
	allStopped := true
	for index := range match.Cases {
		matchCase := &match.Cases[index]
		caseState := p.cloneState(state)
		if pattern, rejected := matchCase.Pattern.(*frontend.EnumCasePatternExpr); rejected &&
			pattern.CaseName == "rejected" {
			owner := root
			owner.ownerPath = rejectedOwner
			owner.source = sourceString(matchCase.At)
			p.clearTransferred(rejectedOwner, &caseState)
			caseState.owners = append(caseState.owners, owner)
		}
		caseState = p.walkBlock(matchCase.Body, matchCase.At, caseState)
		allStopped = allStopped && caseState.stopped
	}
	state.stopped = allStopped
	if allStopped {
		// walkBlock restores lexical owner depth even for a stopped path. Keep
		// the consumed root as unreachable bookkeeping so that invariant holds;
		// no cleanup edge observes this state after both exhaustive cases stop.
		state.owners = append(state.owners, root)
	}
	return state, true
}

func (p *cleanupPlanBuilder) markTransferred(path string, state *cleanupPlanState) {
	if path == "" || state == nil {
		return
	}
	state.moved[path] = true
	out := state.owners[:0]
	for _, owner := range state.owners {
		if owner.ownerPath != path && !strings.HasPrefix(owner.ownerPath, path+".") {
			out = append(out, owner)
		}
	}
	state.owners = out
}

func (p *cleanupPlanBuilder) clearTransferred(
	path string,
	state *cleanupPlanState,
) {
	if path == "" || state == nil {
		return
	}
	for movedPath := range state.moved {
		if movedPath == path || strings.HasPrefix(movedPath, path+".") {
			delete(state.moved, movedPath)
		}
	}
}

func (p *cleanupPlanBuilder) cloneState(state cleanupPlanState) cleanupPlanState {
	out := cleanupPlanState{
		defers: append([]cleanupPlanItem(nil), state.defers...),
		owners: append([]cleanupPlanItem(nil), state.owners...),
		moved:  make(map[string]bool, len(state.moved)),
	}
	for key, value := range state.moved {
		out.moved[key] = value
	}
	return out
}

func cleanupResolvedCallName(call *frontend.CallExpr) string {
	if call == nil {
		return ""
	}
	name := call.Name
	if resolved, ok := semantics.ResolveBuiltinAlias(name); ok {
		return resolved
	}
	return name
}

func (p *cleanupPlanBuilder) funcSigForCleanupCall(
	call *frontend.CallExpr,
) (semantics.FuncSig, bool) {
	if p == nil || p.builder == nil || call == nil {
		return semantics.FuncSig{}, false
	}
	name := cleanupResolvedCallName(call)
	if sig, ok := p.builder.funcs[name]; ok {
		return sig, true
	}
	alias, member, ok := strings.Cut(name, ".")
	if !ok || alias == "" || member == "" || p.builder.fn.Imports == nil {
		return semantics.FuncSig{}, false
	}
	moduleName, ok := p.builder.fn.Imports[alias]
	if !ok || moduleName == "" {
		return semantics.FuncSig{}, false
	}
	sig, ok := p.builder.funcs[moduleName+"."+member]
	return sig, ok
}

func verifyCleanupPlan(fn Function) error {
	if len(fn.CleanupPlan) == 0 {
		if fn.CleanupDigest != "" {
			return fmt.Errorf(
				"plir verifier: %s empty cleanup plan has digest",
				fn.Name,
			)
		}
		return nil
	}
	seen := map[string]bool{}
	for i, action := range fn.CleanupPlan {
		if action.Order != i {
			return fmt.Errorf(
				"plir verifier: %s cleanup action %d has order %d",
				fn.Name,
				i,
				action.Order,
			)
		}
		if action.Kind == "" {
			return fmt.Errorf(
				"plir verifier: %s cleanup action %d has empty kind",
				fn.Name,
				i,
			)
		}
		if action.Source == "" {
			return fmt.Errorf(
				"plir verifier: %s cleanup action %d has empty source",
				fn.Name,
				i,
			)
		}
		key := action.Kind + "\x00" + action.OwnerPath + "\x00" + action.Source
		if seen[key] {
			return fmt.Errorf(
				"plir verifier: %s duplicate cleanup action %q for %q",
				fn.Name,
				action.Kind,
				action.OwnerPath,
			)
		}
		seen[key] = true
	}
	digest, err := CleanupPlanDigest(fn.CleanupPlan)
	if err != nil {
		return fmt.Errorf("plir verifier: %s cleanup digest: %w", fn.Name, err)
	}
	if fn.CleanupDigest != digest {
		return fmt.Errorf(
			"plir verifier: %s cleanup digest = %q, want %q",
			fn.Name,
			fn.CleanupDigest,
			digest,
		)
	}
	return nil
}

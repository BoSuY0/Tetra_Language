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
	defers          []cleanupPlanItem
	owners          []cleanupPlanItem
	moved           map[string]bool
	claimedBindings map[string]bool
	stopped         bool
}

type cleanupPlanBuilder struct {
	builder           *builder
	actions           []CleanupAction
	releaseBirthIndex map[string]int
	aggregateClaims   map[aggregateCleanupCallV1][]string
	aggregateReturns  map[string][]string
	aggregateDrops    map[string][]string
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
		} else if p.isOwnedAllocationLet(s) {
			state.owners = append(state.owners, cleanupPlanItem{
				kind:      cleanupKindOwnedAllocation,
				ownerPath: s.Name,
				source:    sourceString(s.At),
			})
		}
	case *frontend.AssignStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.markPendingFieldReplacementDropV1(s, &state)
		p.markAggregateFieldRestoreV1(s, &state)
		p.markAggregateOverwriteTransfersV1(s, &state)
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
		p.markAggregateDropTransfersV1(s, &state)
		p.markTransferred(exprPath(s.Value), &state)
	case *frontend.ReturnStmt:
		p.walkExprForTransfers(s.Value, &state)
		p.markAggregateReturnTransfersV1(s, &state)
		p.markInoutAllocationReturnsV1(&state)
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
		_, rejected, rawMatch := semantics.CanonicalRawFreeResultMatchV1(s)
		rawMatch = rawMatch && p.builder.canonicalRawTrySourceV1()
		if rawMatch {
			p.markTransferred(exprPath(s.Value), &state)
		}
		allStopped := rawMatch
		for i := range s.Cases {
			c := &s.Cases[i]
			p.walkExprForTransfers(c.Guard, &state)
			caseState := p.cloneState(state)
			if rawMatch && i == rejected {
				owner := c.Pattern.(*frontend.EnumCasePatternExpr).Bindings[0]
				if item, ok := p.nextReleaseOwnerItem(owner, sourceString(s.At)); ok {
					p.clearTransferred(owner, &caseState)
					caseState.owners = append(caseState.owners, item)
				}
			}
			caseState = p.walkBlock(c.Body, c.At, caseState)
			allStopped = allStopped && caseState.stopped
		}
		state.stopped = allStopped
	case *frontend.WhileStmt:
		p.walkExprForTransfers(s.Cond, &state)
		bodyState := p.cloneState(state)
		p.walkBlock(s.Body, s.At, bodyState)
	case *frontend.ForRangeStmt:
		p.walkExprForTransfers(s.Start, &state)
		p.walkExprForTransfers(s.End, &state)
		p.walkExprForTransfers(s.Iterable, &state)
		bodyState := p.cloneState(state)
		p.walkBlock(s.Body, s.At, bodyState)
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
		if item.ownerPath == transferPath || state.moved[item.ownerPath] ||
			state.claimedBindings[item.releaseBindingID] {
			continue
		}
		if p.appendAggregateStageCleanupV1(item, source) {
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
	return cleanupResolvedCallName(call) == "core.alloc_bytes"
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
		p.markAggregateClaimTransfersV1(e, state)
		for i, arg := range e.Args {
			if i >= len(sig.ParamOwnership) || sig.ParamOwnership[i] != "consume" {
				continue
			}
			p.markTransferred(exprPath(arg), state)
		}
		p.replaceInoutCallOwnersV1(e, sig, state)
	case *frontend.BinaryExpr:
		p.walkExprForTransfers(e.Left, state)
		p.walkExprForTransfers(e.Right, state)
	case *frontend.UnaryExpr:
		p.walkExprForTransfers(e.X, state)
	case *frontend.TryExpr:
		p.walkExprForTransfers(e.X, state)
		if p.builder.canonicalRawTrySourceV1() {
			// The result owner is appended by the enclosing let only on success.
			// Argument transfers have already happened on both outcome edges.
			p.emitCleanupEdge("try", e.At, *state, 0, 0, "")
		}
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
		defers:          append([]cleanupPlanItem(nil), state.defers...),
		owners:          append([]cleanupPlanItem(nil), state.owners...),
		moved:           make(map[string]bool, len(state.moved)),
		claimedBindings: make(map[string]bool, len(state.claimedBindings)),
	}
	for key, value := range state.moved {
		out.moved[key] = value
	}
	for key, value := range state.claimedBindings {
		out.claimedBindings[key] = value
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
		key := action.Kind + "\x00" + action.OwnerPath + "\x00" + action.Source + "\x00" + action.LeafPath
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

package semantics

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// D2 applies to both memory lanes. This read-only pass tracks payload views,
// rather than granting ownership or release authority. A replacement retires
// the old view even when its RHS reads, consumes or returns the written owner.
// Only a reachable later use is refused. Definitions and scope exits kill the
// old view; loop back edges keep an enclosing view live across iterations.
func rejectStalePayloadReplacementV4(
	stmts []frontend.Stmt, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
	state *regionState,
) error {
	p := payloadViewFlowV4{
		locals: locals, globals: globals, funcs: funcs, types: types, module: module, imports: imports,
		nodes: []payloadViewNodeV4{{}},
		borrowedReinjectionsV5: borrowedCarrierReinjectionsV5(
			stmts, locals, funcs, types, module, imports,
		),
	}
	entry := p.block(stmts, 0, payloadViewExitsV4{})
	in := make([]payloadViewStateV4, len(p.nodes))
	in[entry] = payloadViewStateV4{}
	queue := []int{entry}
	queued := map[int]bool{entry: true}
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		delete(queued, id)
		out := p.transfer(p.nodes[id], in[id])
		for _, next := range p.nodes[id].next {
			if mergePayloadViewStateV4(&in[next], out) && !queued[next] {
				queue = append(queue, next)
				queued[next] = true
			}
		}
	}
	// Keep the diagnostic stable when several views or paths reach the same use.
	for id, node := range p.nodes {
		if in[id] == nil {
			continue
		}
		for _, expr := range node.reads {
			if err := p.checkRead(expr, in[id]); err != nil {
				return err
			}
		}
	}
	if state != nil {
		state.payloadViewsV4 = &payloadViewProofV4{
			unreachable:            map[frontend.Expr]frontend.Position{},
			lastUses:               map[frontend.Expr]payloadViewLastUsesV4{},
			borrowedReinjectionsV5: map[frontend.Expr]frontend.Position{},
		}
		for id, node := range p.nodes {
			stmt := node.replacement
			if stmt == nil {
				continue
			}
			if p.borrowedReinjectionsV5[stmt] {
				state.payloadViewsV4.borrowedReinjectionsV5[stmt.Value] = stmt.At
			}
			if in[id] == nil {
				state.payloadViewsV4.unreachable[stmt.Value] = stmt.At
				continue
			}
			path, direct := canonicalOwnershipAccessPath(stmt.Target)
			if !direct {
				continue
			}
			last := payloadViewLastUsesV4{at: stmt.At, names: map[string]bool{}}
			for name, facts := range in[id] {
				for fact := range facts {
					if fact.owner == path || ownershipPathPrefix(path, fact.owner) {
						last.names[name] = true
					}
				}
			}
			state.payloadViewsV4.lastUses[stmt.Value] = last
		}
	}
	return nil
}

// The position and exact RHS node bind an unreachable-write proof to this
// function's AST. Missing facts retain the existing invalidation guard.
type payloadViewProofV4 struct {
	unreachable            map[frontend.Expr]frontend.Position
	lastUses               map[frontend.Expr]payloadViewLastUsesV4
	borrowedReinjectionsV5 map[frontend.Expr]frontend.Position
}

type payloadViewLastUsesV4 struct {
	at    frontend.Position
	names map[string]bool
}

func (p *payloadViewProofV4) provesLastUse(
	value frontend.Expr, pos frontend.Position, name string,
) bool {
	if p == nil {
		return false
	}
	last, found := p.lastUses[value]
	if !found || last.at != pos {
		return false
	}
	for binding := range last.names {
		if name == binding || ownershipPathPrefix(binding, name) {
			return true
		}
	}
	return false
}

type payloadViewFactV4 struct {
	owner       string
	view        string
	replacement *frontend.AssignStmt
}

type payloadViewStateV4 map[string]map[payloadViewFactV4]bool

type payloadViewBindV4 struct {
	name, source, owner string
}

type payloadViewNodeV4 struct {
	next        []int
	reads       []frontend.Expr
	kill        []string
	bind        []payloadViewBindV4
	replacement *frontend.AssignStmt
}

type payloadViewExitsV4 struct{ breakTo, continueTo, returnTo int }

type payloadViewFlowV4 struct {
	locals                 map[string]LocalInfo
	globals                map[string]GlobalInfo
	funcs                  map[string]FuncSig
	types                  map[string]*TypeInfo
	module                 string
	imports                map[string]string
	nodes                  []payloadViewNodeV4
	borrowedReinjectionsV5 map[*frontend.AssignStmt]bool
}

func (p *payloadViewFlowV4) add(node payloadViewNodeV4) int {
	p.nodes = append(p.nodes, node)
	return len(p.nodes) - 1
}

func (p *payloadViewFlowV4) kill(names []string, next int) int {
	if len(names) == 0 {
		return next
	}
	return p.add(payloadViewNodeV4{kill: names, next: []int{next}})
}

func (p *payloadViewFlowV4) block(
	stmts []frontend.Stmt, next int, exits payloadViewExitsV4,
) int {
	var names []string
	var deferred []*frontend.DeferStmt
	prefix := make([]int, len(stmts))
	for i, stmt := range stmts {
		prefix[i] = len(deferred)
		if decl, ok := stmt.(*frontend.LetStmt); ok {
			names = append(names, decl.Name)
		}
		if deferStmt, ok := stmt.(*frontend.DeferStmt); ok {
			deferred = append(deferred, deferStmt)
		}
	}
	fallthroughTo := p.kill(names, next)
	next = p.deferred(deferred, fallthroughTo, exits)
	for i := len(stmts) - 1; i >= 0; i-- {
		if _, registration := stmts[i].(*frontend.DeferStmt); registration {
			continue
		}
		active := deferred[:prefix[i]]
		localExits := payloadViewExitsV4{
			breakTo:    p.deferred(active, p.kill(names, exits.breakTo), exits),
			continueTo: p.deferred(active, p.kill(names, exits.continueTo), exits),
			returnTo:   p.deferred(active, p.kill(names, exits.returnTo), exits),
		}
		next = p.statement(stmts[i], next, localExits)
	}
	return next
}

func (p *payloadViewFlowV4) deferred(
	stmts []*frontend.DeferStmt, next int, exits payloadViewExitsV4,
) int {
	// Wrapping in declaration order executes the last registered body first.
	for _, stmt := range stmts {
		next = p.block(stmt.Body, next, exits)
	}
	return next
}

func (p *payloadViewFlowV4) statement(
	stmt frontend.Stmt, next int, exits payloadViewExitsV4,
) int {
	node := payloadViewNodeV4{next: []int{next}}
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		node.reads = []frontend.Expr{s.Value}
		node.bind = []payloadViewBindV4{p.alias(s.Name, s.Value)}
	case *frontend.AssignStmt:
		node.reads = []frontend.Expr{s.Value, s.CompoundValue}
		if _, direct := s.Target.(*frontend.IdentExpr); !direct {
			node.reads = append(node.reads, s.Target)
		}
		node.replacement = s
		if path, ok := canonicalOwnershipAccessPath(s.Target); ok {
			node.bind = []payloadViewBindV4{p.alias(path, s.Value)}
		}
	case *frontend.ReturnStmt:
		node.reads, node.next = []frontend.Expr{s.Value}, []int{exits.returnTo}
	case *frontend.ThrowStmt:
		node.reads, node.next = []frontend.Expr{s.Value}, []int{exits.returnTo}
	case *frontend.BreakStmt:
		node.next = []int{exits.breakTo}
	case *frontend.ContinueStmt:
		node.next = []int{exits.continueTo}
	case *frontend.IfStmt:
		node.reads = []frontend.Expr{s.Cond}
		node.next = nil
		value, constant := payloadViewBoolV4(s.Cond)
		then := p.block(s.Then, next, exits)
		otherwise := p.block(s.Else, next, exits)
		if !constant || value {
			node.next = append(node.next, then)
		}
		if !constant || !value {
			node.next = append(node.next, otherwise)
		}
	case *frontend.IfLetStmt:
		node.reads = []frontend.Expr{s.Value}
		bind := p.pattern(s.Pattern, s.Name, s.Value)
		then := p.patternBlock(bind, s.Then, next, exits)
		node.next = []int{then, p.block(s.Else, next, exits)}
	case *frontend.MatchStmt:
		node.reads = []frontend.Expr{s.Value}
		node.next = nil
		for _, arm := range s.Cases {
			if value, constant := payloadViewBoolV4(arm.Guard); constant && !value {
				continue
			}
			bind := p.pattern(arm.Pattern, "", s.Value)
			entry := p.patternBlock(bind, arm.Body, next, exits)
			node.next = append(node.next, p.add(payloadViewNodeV4{
				reads: []frontend.Expr{arm.Guard}, bind: bind, next: []int{entry},
			}))
		}
		if !MatchStatementIsClosedV1(s, p.types, p.module, p.imports) {
			node.next = append(node.next, next)
		}
	case *frontend.WhileStmt:
		condition := p.add(payloadViewNodeV4{reads: []frontend.Expr{s.Cond}})
		value, constant := payloadViewBoolV4(s.Cond)
		body := p.block(s.Body, condition, payloadViewExitsV4{
			breakTo: next, continueTo: condition, returnTo: exits.returnTo,
		})
		if !constant || value {
			p.nodes[condition].next = append(p.nodes[condition].next, body)
		}
		if !constant || !value {
			p.nodes[condition].next = append(p.nodes[condition].next, next)
		}
		return condition
	case *frontend.ForRangeStmt:
		condition := p.add(payloadViewNodeV4{next: []int{next}})
		start, startOK := constI32(s.Start)
		end, endOK := constI32(s.End)
		back := condition
		if startOK && endOK && int64(end)-int64(start) == 1 {
			back = next
		}
		body := p.block(s.Body, back, payloadViewExitsV4{
			breakTo: next, continueTo: back, returnTo: exits.returnTo,
		})
		if !startOK || !endOK || start < end {
			p.nodes[condition].next = append(p.nodes[condition].next, body)
		}
		node.reads = []frontend.Expr{s.Start, s.End, s.Iterable}
		node.next = []int{condition}
	case *frontend.UnsafeStmt:
		return p.block(s.Body, next, exits)
	case *frontend.IslandStmt:
		node.reads = []frontend.Expr{s.Size}
		node.next = []int{p.block(s.Body, next, exits)}
	case *frontend.ExprStmt:
		node.reads = []frontend.Expr{s.Expr}
	case *frontend.PrintStmt:
		node.reads = []frontend.Expr{s.Value}
	case *frontend.ExpectStmt:
		node.reads = []frontend.Expr{s.Cond}
	case *frontend.DropStmt:
		node.reads = []frontend.Expr{s.Value}
	case *frontend.FreeStmt:
		node.reads = []frontend.Expr{s.Value}
	}
	return p.add(node)
}

func (p *payloadViewFlowV4) patternBlock(
	bind []payloadViewBindV4, body []frontend.Stmt, next int, exits payloadViewExitsV4,
) int {
	var names []string
	for _, binding := range bind {
		names = append(names, binding.name)
	}
	next = p.kill(names, next)
	exits.breakTo = p.kill(names, exits.breakTo)
	exits.continueTo = p.kill(names, exits.continueTo)
	exits.returnTo = p.kill(names, exits.returnTo)
	return p.add(payloadViewNodeV4{bind: bind, next: []int{p.block(body, next, exits)}})
}

func payloadViewBoolV4(expr frontend.Expr) (bool, bool) {
	if value, ok := expr.(*frontend.BoolLitExpr); ok {
		return value.Value, true
	}
	return false, false
}

func (p *payloadViewFlowV4) pattern(
	pattern frontend.Expr, fallback string, value frontend.Expr,
) []payloadViewBindV4 {
	owner, direct := canonicalOwnershipAccessPath(value)
	name, err := inferExprTypeForDecl(value,
		p.locals, p.globals, p.funcs, p.types, p.module, p.imports)
	info := p.types[name]
	if !direct || err != nil || info == nil ||
		info.Kind != TypeOptional && info.Kind != TypeEnum {
		return nil
	}
	var names []string
	switch pat := pattern.(type) {
	case nil:
		names = []string{fallback}
	case *frontend.SomePatternExpr:
		names = []string{pat.Name}
	case *frontend.EnumCasePatternExpr:
		names = pat.Bindings
	}
	var bind []payloadViewBindV4
	for _, name := range names {
		if name != "" && name != "_" &&
			payloadViewCarriesStorageV4(p.locals[name].TypeName, p.types, nil) {
			bind = append(bind, payloadViewBindV4{name: name, source: owner, owner: owner})
		}
	}
	return bind
}

func (p *payloadViewFlowV4) alias(name string, value frontend.Expr) payloadViewBindV4 {
	if value == nil {
		return payloadViewBindV4{name: name}
	}
	source, _ := canonicalOwnershipAccessPath(value)
	typeName, err := inferExprTypeForDecl(value,
		p.locals, p.globals, p.funcs, p.types, p.module, p.imports)
	if err != nil || !payloadViewCarriesStorageV4(typeName, p.types, nil) {
		source = "" // A scalar copy, such as saved = view.len, is not a view.
	}
	return payloadViewBindV4{name: name, source: source}
}

func payloadViewCarriesStorageV4(
	name string, types map[string]*TypeInfo, seen map[string]bool,
) bool {
	if semanticTypeNeedsReleaseLifecycleV1(name, types) {
		return true
	}
	info := types[name]
	if info == nil || seen[name] {
		return false
	}
	if info.Kind == TypeSlice || info.RuntimeOwned {
		return true
	}
	if seen == nil {
		seen = map[string]bool{}
	}
	seen[name] = true
	switch info.Kind {
	case TypeOptional, TypeArray:
		return payloadViewCarriesStorageV4(info.ElemType, types, seen)
	case TypeStruct:
		for _, field := range info.Fields {
			if payloadViewCarriesStorageV4(field.TypeName, types, seen) {
				return true
			}
		}
	case TypeEnum:
		for _, variant := range info.EnumCases {
			for _, payload := range variant.PayloadTypes {
				if payloadViewCarriesStorageV4(payload, types, seen) {
					return true
				}
			}
		}
	}
	return false
}

func (p *payloadViewFlowV4) transfer(
	node payloadViewNodeV4, before payloadViewStateV4,
) payloadViewStateV4 {
	out := payloadViewStateV4{}
	mergePayloadViewStateV4(&out, before)
	for _, name := range node.kill {
		killPayloadViewV4(out, name)
	}
	if stmt := node.replacement; stmt != nil && !p.borrowedReinjectionsV5[stmt] {
		path, direct := canonicalOwnershipAccessPath(stmt.Target)
		if direct {
			for name, facts := range out {
				retired := map[payloadViewFactV4]bool{}
				for fact := range facts {
					if fact.owner == path || ownershipPathPrefix(path, fact.owner) {
						if fact.replacement == nil {
							fact.replacement = stmt
						}
					}
					retired[fact] = true
				}
				out[name] = retired
			}
		}
	}
	for _, bind := range node.bind {
		facts := payloadViewFactsV4(before, bind.source)
		killPayloadViewV4(out, bind.name)
		if bind.owner != "" {
			facts[payloadViewFactV4{owner: bind.owner, view: bind.name}] = true
		}
		for fact := range facts {
			fact.view = bind.name
			if out[bind.name] == nil {
				out[bind.name] = map[payloadViewFactV4]bool{}
			}
			out[bind.name][fact] = true
		}
	}
	return out
}

func killPayloadViewV4(state payloadViewStateV4, name string) {
	for path := range state {
		if path == name || ownershipPathPrefix(name, path) {
			delete(state, path)
		}
	}
}

func payloadViewFactsV4(state payloadViewStateV4, path string) map[payloadViewFactV4]bool {
	facts := map[payloadViewFactV4]bool{}
	if path == "" {
		return facts
	}
	for name, values := range state {
		if path == name || ownershipPathPrefix(name, path) || ownershipPathPrefix(path, name) {
			for fact := range values {
				facts[fact] = true
			}
		}
	}
	return facts
}

func mergePayloadViewStateV4(dst *payloadViewStateV4, src payloadViewStateV4) bool {
	changed := *dst == nil
	if *dst == nil {
		*dst = payloadViewStateV4{}
	}
	for path, facts := range src {
		if (*dst)[path] == nil {
			(*dst)[path] = map[payloadViewFactV4]bool{}
		}
		for fact := range facts {
			if !(*dst)[path][fact] {
				(*dst)[path][fact], changed = true, true
			}
		}
	}
	return changed
}

func (p *payloadViewFlowV4) checkRead(expr frontend.Expr, state payloadViewStateV4) error {
	if expr == nil {
		return nil
	}
	if index, ok := expr.(*frontend.IndexExpr); ok {
		if err := p.checkRead(index.Base, state); err != nil {
			return err
		}
		return p.checkRead(index.Index, state)
	}
	if path, direct := canonicalOwnershipAccessPath(expr); direct {
		var retired []payloadViewFactV4
		for fact := range payloadViewFactsV4(state, path) {
			if fact.replacement != nil {
				retired = append(retired, fact)
			}
		}
		sort.Slice(retired, func(i, j int) bool {
			a, b := retired[i], retired[j]
			if a.replacement.At != b.replacement.At {
				return frontend.FormatPos(a.replacement.At) < frontend.FormatPos(b.replacement.At)
			}
			return a.view+"/"+a.owner < b.view+"/"+b.owner
		})
		if len(retired) != 0 {
			fact := retired[0]
			return ownershipDiagnosticf(fact.replacement.At,
				"payload view '%s' is used after replacement of owner '%s' at %s "+
					"(cannot use consumed value '%s'; later use at %s)",
				fact.view, fact.owner, frontend.FormatPos(fact.replacement.At),
				path, frontend.FormatPos(expr.Pos()))
		}
		return p.checkPathIndices(expr, state)
	}
	var children []frontend.Expr
	switch e := expr.(type) {
	case *frontend.IndexExpr:
		children = []frontend.Expr{e.Base, e.Index}
	case *frontend.FieldAccessExpr:
		children = []frontend.Expr{e.Base}
	case *frontend.UnaryExpr:
		children = []frontend.Expr{e.X}
	case *frontend.BinaryExpr:
		children = []frontend.Expr{e.Left, e.Right}
		if value, constant := payloadViewBoolV4(e.Left); constant &&
			(e.Op == frontend.TokenAmpAmp && !value || e.Op == frontend.TokenPipePipe && value) {
			children = children[:1]
		}
	case *frontend.CallExpr:
		children = e.Args
		if root, _, method := strings.Cut(e.Name, "."); method {
			children = append([]frontend.Expr{&frontend.IdentExpr{At: e.At, Name: root}}, children...)
		}
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			children = append(children, field.Value)
		}
	case *frontend.TryExpr:
		children = []frontend.Expr{e.X}
	case *frontend.AwaitExpr:
		children = []frontend.Expr{e.X}
	case *frontend.MatchExpr:
		children = []frontend.Expr{e.Value}
		for _, arm := range e.Cases {
			children = append(children, arm.Guard, arm.Value)
		}
	case *frontend.CatchExpr:
		children = []frontend.Expr{e.Call}
		for _, arm := range e.Cases {
			children = append(children, arm.Guard, arm.Value)
		}
	}
	for _, child := range children {
		if err := p.checkRead(child, state); err != nil {
			return err
		}
	}
	return nil
}

func (p *payloadViewFlowV4) checkPathIndices(
	expr frontend.Expr, state payloadViewStateV4,
) error {
	switch e := expr.(type) {
	case *frontend.FieldAccessExpr:
		return p.checkPathIndices(e.Base, state)
	case *frontend.IndexExpr:
		if err := p.checkRead(e.Index, state); err != nil {
			return err
		}
		return p.checkPathIndices(e.Base, state)
	}
	return nil
}

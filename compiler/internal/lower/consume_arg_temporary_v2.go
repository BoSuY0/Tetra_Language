package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

type consumeArgTemporaryLoweringV2 struct {
	facts     map[frontend.Expr]semantics.ConsumeArgTemporaryV2
	arguments map[*frontend.IdentExpr]frontend.Expr
}

func (l *lowerer) isStagedConsumeArgTemporaryV2(arg frontend.Expr) bool {
	ident, named := arg.(*frontend.IdentExpr)
	if !named || l.consumeArgTemporariesV2 == nil {
		return false
	}
	_, staged := l.consumeArgTemporariesV2.arguments[ident]
	return staged
}

func newConsumeArgTemporaryLoweringV2(fn semantics.CheckedFunc) *consumeArgTemporaryLoweringV2 {
	if !fn.ExplicitMemoryRuntimeV2 || len(fn.ConsumeArgTemporariesV2) == 0 {
		return nil
	}
	return &consumeArgTemporaryLoweringV2{
		facts: fn.ConsumeArgTemporariesV2, arguments: map[*frontend.IdentExpr]frontend.Expr{},
	}
}

func (l *lowerer) consumeArgTemporaryCallV2(call *frontend.CallExpr) *frontend.CallExpr {
	if l.consumeArgTemporariesV2 == nil {
		return call
	}
	var rewritten *frontend.CallExpr
	for index, arg := range call.Args {
		fact, temporary := l.consumeArgTemporariesV2.facts[arg]
		if !temporary || fact.Call != call || fact.ArgIndex != index {
			continue
		}
		if rewritten == nil {
			copy := *call
			copy.Args = append([]frontend.Expr(nil), call.Args...)
			rewritten = &copy
		}
		ident := &frontend.IdentExpr{At: arg.Pos(), Name: fact.Name}
		l.consumeArgTemporariesV2.arguments[ident] = arg
		rewritten.Args[index] = ident
	}
	if rewritten != nil {
		return rewritten
	}
	return call
}

func (l *lowerer) stageConsumeArgTemporaryV2(arg frontend.Expr) error {
	ident, named := arg.(*frontend.IdentExpr)
	if !named || l.consumeArgTemporariesV2 == nil {
		return nil
	}
	expr, staged := l.consumeArgTemporariesV2.arguments[ident]
	if !staged {
		return nil
	}
	delete(l.consumeArgTemporariesV2.arguments, ident)
	if l.canonicalRelease == nil {
		return canonicalReleaseUnsupported(ident.Name,
			"consume argument temporary requires canonical release")
	}
	// Use the same birth and token helpers as a named local. No caller cleanup
	// remains after the final call's verified consume action.
	return l.lowerStmt(&frontend.LetStmt{At: ident.At, Name: ident.Name, Value: expr})
}

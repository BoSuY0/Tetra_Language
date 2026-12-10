package rangeproof

import "tetra_language/compiler/frontend/syntax"

// A visitor can stop a proof scan when a node has no verified rule.
type sourceVisitor struct {
	enterBlock func([]frontend.Stmt)
	leaveBlock func()
	stmt       func(frontend.Stmt) bool
	afterStmt  func(frontend.Stmt)
	expr       func(frontend.Expr) bool
	loop       func(enter bool)
}

// WalkClosedSource visits the known checked syntax. Unknown nodes make the
// scan fail, so callers must discard proofs from an incomplete walk.
func WalkClosedSource(
	stmts []frontend.Stmt, stmt func(frontend.Stmt) bool, expr func(frontend.Expr) bool,
) bool {
	return (sourceVisitor{stmt: stmt, expr: expr}).block(stmts)
}

// WalkClosedSourceWithLoops visits each block before its statements. The
// second argument of each visitor reports whether the node can repeat in a loop.
func WalkClosedSourceWithLoops(
	stmts []frontend.Stmt, block func([]frontend.Stmt, bool),
	stmt func(frontend.Stmt, bool) bool, expr func(frontend.Expr, bool) bool,
) bool {
	depth := 0
	v := sourceVisitor{
		enterBlock: func(body []frontend.Stmt) { block(body, depth != 0) },
		stmt:       func(s frontend.Stmt) bool { return stmt(s, depth != 0) },
		expr:       func(e frontend.Expr) bool { return expr(e, depth != 0) },
		loop: func(enter bool) {
			if enter {
				depth++
			} else {
				depth--
			}
		},
	}
	return v.block(stmts)
}

func (v sourceVisitor) block(stmts []frontend.Stmt) bool {
	if v.enterBlock != nil {
		v.enterBlock(stmts)
	}
	for _, stmt := range stmts {
		if !v.statement(stmt) {
			return false
		}
		if v.afterStmt != nil {
			v.afterStmt(stmt)
		}
	}
	if v.leaveBlock != nil {
		v.leaveBlock()
	}
	return true
}

func (v sourceVisitor) statement(stmt frontend.Stmt) bool {
	if stmt == nil || (v.stmt != nil && !v.stmt(stmt)) {
		return false
	}
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		return v.expression(s.Value)
	case *frontend.AssignStmt:
		return v.expressions(s.Target, s.Value, s.CompoundValue)
	case *frontend.ReturnStmt:
		return v.expression(s.Value)
	case *frontend.ThrowStmt:
		return v.expression(s.Value)
	case *frontend.PrintStmt:
		return v.expression(s.Value)
	case *frontend.ExprStmt:
		return v.expression(s.Expr)
	case *frontend.ExpectStmt:
		return v.expression(s.Cond)
	case *frontend.DropStmt:
		return v.expression(s.Value)
	case *frontend.FreeStmt:
		return v.expression(s.Value)
	case *frontend.IfStmt:
		return v.expression(s.Cond) && v.block(s.Then) && v.block(s.Else)
	case *frontend.IfLetStmt:
		return v.expressions(s.Pattern, s.Value) && v.block(s.Then) && v.block(s.Else)
	case *frontend.WhileStmt:
		return v.loopBody(s.Body, s.Cond)
	case *frontend.ForRangeStmt:
		return v.expressions(s.Start, s.End, s.Iterable) && v.loopBody(s.Body)
	case *frontend.MatchStmt:
		if !v.expression(s.Value) {
			return false
		}
		for _, arm := range s.Cases {
			if !v.expressions(arm.Pattern, arm.Guard) || !v.block(arm.Body) {
				return false
			}
		}
		return true
	case *frontend.IslandStmt:
		return v.expression(s.Size) && v.block(s.Body)
	case *frontend.DeferStmt:
		return v.block(s.Body)
	case *frontend.UnsafeStmt:
		return v.block(s.Body)
	case *frontend.BreakStmt, *frontend.ContinueStmt:
		return true
	default:
		return false
	}
}

func (v sourceVisitor) loopBody(body []frontend.Stmt, condition ...frontend.Expr) bool {
	if v.loop != nil {
		v.loop(true)
		defer v.loop(false)
	}
	return v.expressions(condition...) && v.block(body)
}

func (v sourceVisitor) expressions(exprs ...frontend.Expr) bool {
	for _, expr := range exprs {
		if !v.expression(expr) {
			return false
		}
	}
	return true
}

func (v sourceVisitor) expression(expr frontend.Expr) bool {
	if expr == nil {
		return true
	}
	if v.expr != nil && !v.expr(expr) {
		return false
	}
	switch e := expr.(type) {
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.FloatExpr,
		*frontend.CharExpr, *frontend.UnitExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr, *frontend.SomePatternExpr,
		*frontend.EnumCasePatternExpr:
		return true
	case *frontend.CallExpr:
		return v.expressions(e.Args...)
	case *frontend.BinaryExpr:
		return v.expressions(e.Left, e.Right)
	case *frontend.UnaryExpr:
		return v.expression(e.X)
	case *frontend.FieldAccessExpr:
		return v.expression(e.Base)
	case *frontend.IndexExpr:
		return v.expressions(e.Base, e.Index)
	case *frontend.TryExpr:
		return v.expression(e.X)
	case *frontend.AwaitExpr:
		return v.expression(e.X)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if !v.expression(field.Value) {
				return false
			}
		}
		return true
	case *frontend.MatchExpr:
		if !v.expression(e.Value) {
			return false
		}
		for _, arm := range e.Cases {
			if !v.expressions(arm.Pattern, arm.Guard, arm.Value) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		if !v.expression(e.Call) {
			return false
		}
		for _, arm := range e.Cases {
			if !v.expressions(arm.Pattern, arm.Guard, arm.Value) {
				return false
			}
		}
		return true
	case *frontend.ClosureExpr:
		return e.Decl != nil && v.block(e.Decl.Body)
	default:
		return false
	}
}

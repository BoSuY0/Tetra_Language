package driver

import (
	"strings"
	"tetra_language/compiler/frontend/syntax"
)

func (p *sourcePrinter) formatSemanticClause(clause frontend.SemanticClause) string {
	if clause.Value == nil {
		return clause.Name
	}
	return clause.Name + "(" + p.formatExpr(clause.Value) + ")"
}

func (p *sourcePrinter) closureHeader(fn *frontend.FuncDecl) string {
	return p.functionHeader(
		"fn",
		false,
		"",
		fn.Params,
		fn.ReturnType,
		fn.ReturnOwnership,
		fn.HasThrows,
		fn.Throws,
	)
}

func (p *sourcePrinter) inlineFunctionModifiers(
	uses []string,
	clauses []frontend.SemanticClause,
) string {
	return strings.Join(p.functionModifiers(uses, clauses), " ")
}

func (p *sourcePrinter) closureExprDecl(expr frontend.Expr) (*frontend.FuncDecl, bool) {
	closureExpr, ok := expr.(*frontend.ClosureExpr)
	if !ok {
		return nil, false
	}
	closure, ok := p.closures[closureExpr.Name]
	if !ok {
		return nil, false
	}
	return closure, true
}

func (p *sourcePrinter) emitClosureValueStatement(
	indent int,
	prefix string,
	expr frontend.Expr,
) bool {
	closure, ok := p.closureExprDecl(expr)
	if !ok {
		return false
	}
	p.emitHeaderWithModifiers(
		indent,
		prefix+p.closureHeader(closure),
		closure.Uses,
		closure.SemanticClauses,
	)
	p.stmts(closure.Body, indent+1)
	return true
}

func singleReturnExpr(stmts []frontend.Stmt) (frontend.Expr, bool) {
	if len(stmts) != 1 {
		return nil, false
	}
	ret, ok := stmts[0].(*frontend.ReturnStmt)
	if !ok || ret.Value == nil {
		return nil, false
	}
	return ret.Value, true
}

func (p *sourcePrinter) formatExpr(expr frontend.Expr) string {
	return p.formatExprPrec(expr, 0)
}

func (p *sourcePrinter) formatExprPrec(expr frontend.Expr, parent int) string {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		return e.Literal.CanonicalSpelling()
	case *frontend.FloatExpr:
		return formatFloat(e)
	case *frontend.CharExpr:
		return quoteTetraChar(e.Value)
	case *frontend.BoolLitExpr:
		if e.Value {
			return "true"
		}
		return "false"
	case *frontend.NoneLitExpr:
		return "none"
	case *frontend.SomePatternExpr:
		return "some(" + e.Name + ")"
	case *frontend.EnumCasePatternExpr:
		if !e.HasPayload {
			return e.TypeName + "." + e.CaseName
		}
		return e.TypeName + "." + e.CaseName + "(" + strings.Join(e.Bindings, ", ") + ")"
	case *frontend.MatchExpr:
		var b strings.Builder
		b.WriteString("match ")
		b.WriteString(p.formatExpr(e.Value))
		b.WriteString(":")
		for _, c := range e.Cases {
			b.WriteByte('\n')
			guard := ""
			if c.Guard != nil {
				guard = " if " + p.formatExpr(c.Guard)
			}
			if c.Default {
				b.WriteString("case _")
				b.WriteString(guard)
				b.WriteString(":")
			} else {
				b.WriteString("case ")
				b.WriteString(p.formatExpr(c.Pattern))
				b.WriteString(guard)
				b.WriteString(":")
			}
			b.WriteByte('\n')
			b.WriteString("    ")
			b.WriteString(p.formatExpr(c.Value))
		}
		return b.String()
	case *frontend.CatchExpr:
		var b strings.Builder
		b.WriteString("catch ")
		b.WriteString(p.formatExpr(e.Call))
		b.WriteString(":")
		for _, c := range e.Cases {
			b.WriteByte('\n')
			guard := ""
			if c.Guard != nil {
				guard = " if " + p.formatExpr(c.Guard)
			}
			if c.Default {
				b.WriteString("case _")
				b.WriteString(guard)
				b.WriteString(":")
			} else {
				b.WriteString("case ")
				b.WriteString(p.formatExpr(c.Pattern))
				b.WriteString(guard)
				b.WriteString(":")
			}
			b.WriteByte('\n')
			b.WriteString("    ")
			b.WriteString(p.formatExpr(c.Value))
		}
		return b.String()
	case *frontend.StringLitExpr:
		return quoteTetraString(e.Value)
	case *frontend.IdentExpr:
		return e.Name
	case *frontend.UnaryExpr:
		return wrapSourceExpr(tokenOp(e.Op)+p.formatExprPrec(e.X, sourceUnaryPrecedence),
			sourceUnaryPrecedence, parent)
	case *frontend.TryExpr:
		return wrapSourceExpr("try "+p.formatExprPrec(e.X, sourceUnaryPrecedence),
			sourceUnaryPrecedence, parent)
	case *frontend.AwaitExpr:
		return wrapSourceExpr("await "+p.formatExprPrec(e.X, sourceUnaryPrecedence),
			sourceUnaryPrecedence, parent)
	case *frontend.BinaryExpr:
		prec := exprPrecedence(e.Op)
		left := p.formatExprPrec(e.Left, sourceBinaryLeftPrecedence(prec))
		right := p.formatExprPrec(e.Right, prec+1)
		return wrapSourceExpr(left+" "+tokenOp(e.Op)+" "+right, prec, parent)
	case *frontend.CallExpr:
		if source, ok := p.formatCoreCall(e, parent); ok {
			return source
		}
		typeArgs := ""
		if len(e.TypeArgs) > 0 {
			typeArgs = "<" + strings.Join(formatTypeList(e.TypeArgs), ", ") + ">"
		}
		return sourceCallName(e.Name) + typeArgs + "(" + strings.Join(p.formatArguments(e), ", ") + ")"
	case *frontend.StructLitExpr:
		fields := make([]string, 0, len(e.Fields))
		for _, f := range e.Fields {
			fields = append(fields, f.Name+": "+p.formatExpr(f.Value))
		}
		typ := formatTypeRef(e.Type)
		oneLine := typ + "(" + strings.Join(fields, ", ") + ")"
		if len([]rune(oneLine)) <= 100 {
			return oneLine
		}
		var b strings.Builder
		b.WriteString(typ)
		b.WriteString("(")
		for _, field := range fields {
			b.WriteString("\n    ")
			b.WriteString(field)
			b.WriteByte(',')
		}
		b.WriteString("\n)")
		return b.String()
	case *frontend.ClosureExpr:
		closure, ok := p.closures[e.Name]
		if !ok {
			return "<expr>"
		}
		value, ok := singleReturnExpr(closure.Body)
		if !ok {
			p.emitSynthetic[e.Name] = struct{}{}
			return e.Name
		}
		header := p.closureHeader(closure)
		if mods := p.inlineFunctionModifiers(closure.Uses, closure.SemanticClauses); mods != "" {
			header += " " + mods
		}
		return header + " = " + p.formatExpr(value)
	case *frontend.FieldAccessExpr:
		return p.formatExprPrec(e.Base, sourcePostfixPrecedence) + "." + e.Field
	case *frontend.IndexExpr:
		return p.formatExprPrec(e.Base, sourcePostfixPrecedence) + "[" + p.formatExpr(e.Index) + "]"
	default:
		return "<expr>"
	}
}

func exprPrecedence(op frontend.TokenType) int {
	switch op {
	case frontend.TokenPipePipe:
		return 1
	case frontend.TokenAmpAmp:
		return 2
	case frontend.TokenEqEq, frontend.TokenBangEq:
		return 3
	case frontend.TokenLess,
		frontend.TokenLessEq,
		frontend.TokenGreater,
		frontend.TokenGreaterEq:
		return 4
	case frontend.TokenPipe:
		return 5
	case frontend.TokenCaret:
		return 6
	case frontend.TokenAmp:
		return 7
	case frontend.TokenShiftLeft, frontend.TokenShiftRight:
		return 8
	case frontend.TokenPlus, frontend.TokenMinus:
		return 9
	case frontend.TokenStar, frontend.TokenSlash, frontend.TokenPercent:
		return 10
	default:
		return 0
	}
}

func tokenOp(op frontend.TokenType) string {
	switch op {
	case frontend.TokenBang:
		return "!"
	case frontend.TokenTilde:
		return "~"
	case frontend.TokenPipePipe:
		return "||"
	case frontend.TokenAmpAmp:
		return "&&"
	case frontend.TokenEqEq:
		return "=="
	case frontend.TokenBangEq:
		return "!="
	case frontend.TokenLess:
		return "<"
	case frontend.TokenLessEq:
		return "<="
	case frontend.TokenGreater:
		return ">"
	case frontend.TokenGreaterEq:
		return ">="
	case frontend.TokenPlus:
		return "+"
	case frontend.TokenMinus:
		return "-"
	case frontend.TokenStar:
		return "*"
	case frontend.TokenSlash:
		return "/"
	case frontend.TokenPercent:
		return "%"
	case frontend.TokenAmp:
		return "&"
	case frontend.TokenPipe:
		return "|"
	case frontend.TokenCaret:
		return "^"
	case frontend.TokenShiftLeft:
		return "<<"
	case frontend.TokenShiftRight:
		return ">>"
	default:
		return "?"
	}
}

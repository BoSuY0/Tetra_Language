package frontend

import "strings"

const (
	IntRangeType    = "IntRange"
	IntRangeLiteral = "<int-range>"
)

func (p *parser) optionalBinding(op token) string {
	p.optionalSeq++
	at := op.pos
	return "<" + op.lit + ":" + itoa(at.Line) + ":" + itoa(at.Col) + ":" + itoa(p.optionalSeq) + ">"
}

func (e *MatchExpr) OptionalOperator() TokenType {
	if len(e.Cases) == 2 {
		if pat, ok := e.Cases[0].Pattern.(*SomePatternExpr); ok {
			switch {
			case strings.HasPrefix(pat.Name, "<?.:"):
				return TokenOptionalDot
			case strings.HasPrefix(pat.Name, "<??:"):
				return TokenCoalesce
			}
		}
	}
	return 0
}

func optionalMatch(op token, value Expr, binding string, some, none Expr) Expr {
	return &MatchExpr{
		At: op.pos, Value: value,
		Cases: []MatchExprCase{
			{At: op.pos, Pattern: &SomePatternExpr{At: op.pos, Name: binding}, Value: some},
			{At: op.pos, Pattern: &NoneLitExpr{At: op.pos}, Value: none},
		},
	}
}

func (p *parser) parseCoalesce() (Expr, error) {
	start := p.cur
	left, err := p.parseRange()
	if err != nil || p.cur.typ != TokenCoalesce {
		return left, err
	}
	op := p.cur
	if err := p.next(); err != nil {
		return nil, err
	}
	right, err := p.parseCoalesce()
	if err != nil {
		return nil, err
	}
	p.recordFormatSpan(formatInfix, start, p.prev)
	if _, absent := left.(*NoneLitExpr); absent {
		return right, nil
	}
	binding := p.optionalBinding(op)
	return optionalMatch(op, left, binding, &IdentExpr{At: op.pos, Name: binding}, right), nil
}

func (p *parser) parseRange() (Expr, error) {
	start := p.cur
	low, err := p.parseBitwiseOr()
	if err != nil || !isRangeOperator(p.cur.typ) {
		return low, err
	}
	op := p.cur
	if err := p.next(); err != nil {
		return nil, err
	}
	high, err := p.parseBitwiseOr()
	if err != nil {
		return nil, err
	}
	if isRangeOperator(p.cur.typ) {
		return nil, diagnosticErrorf(p.cur.pos, "range operators cannot be chained")
	}
	p.recordFormatSpan(formatInfix, start, p.prev)
	return &StructLitExpr{
		At: op.pos, Type: TypeRef{At: op.pos, Kind: TypeRefNamed, Name: IntRangeLiteral},
		Fields: []StructFieldInit{
			{At: low.Pos(), Name: "start", Value: low},
			{At: high.Pos(), Name: "end", Value: high},
			{At: op.pos, Name: "inclusive", Value: &BoolLitExpr{
				At: op.pos, Value: op.typ == TokenRangeInclusive,
			}},
		},
	}, nil
}

func isRangeOperator(kind TokenType) bool {
	return kind == TokenRangeUntil || kind == TokenRangeInclusive
}

func (p *parser) startsTrailingClosure() bool {
	if p.suppressStructLiteral || p.cur.typ != TokenLBrace || p.peek.typ == TokenRBrace ||
		p.prev.pos.Line != p.cur.pos.Line {
		return false
	}
	if p.peek.typ == TokenIdent {
		lookahead := *p.l
		next, err := lookahead.nextToken()
		return err == nil && next.typ != TokenColon
	}
	return true
}

func (p *parser) parseTrailingClosure() (*ClosureExpr, error) {
	at, err := p.expect(TokenLBrace)
	if err != nil {
		return nil, err
	}
	body, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if p.formatSurface != nil {
		p.formatSurface.trailing++
	}
	return p.newClosure(at.pos, &FuncDecl{
		ContextualClosure: true,
		Body:              []Stmt{&ReturnStmt{At: body.Pos(), Value: body}},
	}), nil
}

func (p *parser) parseGuard() (Stmt, error) {
	guard := p.cur
	if err := p.next(); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLet); err != nil {
		return nil, err
	}
	name, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenAssign); err != nil {
		return nil, err
	}
	value, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	elseToken, err := p.expect(TokenElse)
	if err != nil {
		return nil, err
	}
	if p.formatSurface != nil {
		p.formatSurface.guards = append(p.formatSurface.guards, formatGuard{
			guard: guard.pos, name: name.pos, otherwise: elseToken.pos,
		})
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &IfLetStmt{
		At: guard.pos, Name: name.lit, Value: value, Else: body, ValueLocal: GuardLocal,
	}, nil
}

// GuardLocal is the prefix of the hidden local reserved for a guard scrutinee.
const GuardLocal = "<guard>"

func (s *IfLetStmt) IsGuard() bool {
	return strings.HasPrefix(s.ValueLocal, GuardLocal)
}

// A guard's success branch is the remainder of the enclosing scope. Reuse
// if-let so the same ownership checks and cleanup run on both paths.
func nestGuardContinuations(stmts []Stmt) []Stmt {
	for i := len(stmts) - 1; i >= 0; i-- {
		if guard, ok := stmts[i].(*IfLetStmt); ok && guard.IsGuard() {
			guard.Then = stmts[i+1 : len(stmts) : len(stmts)]
			stmts = stmts[: i+1 : i+1]
		}
	}
	return stmts
}

// inlineGuardBlock translates only the colon after the else keyword.
func inlineGuardBlock(content string) (string, bool) {
	if !strings.HasPrefix(content, "guard") {
		return "", false
	}
	tokens := EditorTokens([]byte(content), "")
	if len(tokens) < 2 || tokens[0].Text != "guard" || tokens[1].Kind != TokenLet {
		return "", false
	}
	for i, tok := range tokens {
		if tok.Kind == TokenElse && i+2 < len(tokens) && tokens[i+1].Kind == TokenColon {
			colon := tokens[i+1].Start
			return content[:colon] + "{" + content[colon+1:] + " }", true
		}
	}
	return "", false
}

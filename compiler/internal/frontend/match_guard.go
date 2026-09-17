package frontend

// A bare identifier before a case body is a condition, not a struct literal.
// Keep the complete expression grammar, including operators after parentheses.
func (p *parser) parseMatchGuard() (Expr, error) {
	previous := p.suppressStructLiteral
	p.suppressStructLiteral = true
	defer func() { p.suppressStructLiteral = previous }()
	return p.parseExpr()
}

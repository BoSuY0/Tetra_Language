package frontend

// IntegerBound preserves the complete unsigned magnitude, including 2^63
// for the most negative i64. The subject is the enclosing alias or parameter.
type IntegerBound struct {
	Op        string
	Negative  bool
	Magnitude uint64
}

func (p *parser) parseWhere(ref *TypeRef, subject string) error {
	if p.cur.typ != TokenIdent || p.cur.lit != "where" {
		return nil
	}
	for {
		if err := p.next(); err != nil {
			return err
		}
		if p.cur.typ != TokenIdent || p.cur.lit != subject {
			return diagnosticErrorf(p.cur.pos, "where must compare '%s' to an integer", subject)
		}
		if err := p.next(); err != nil {
			return err
		}
		b := IntegerBound{Op: p.cur.lit}
		switch p.cur.typ {
		case TokenLess, TokenLessEq, TokenGreater, TokenGreaterEq, TokenEqEq:
		default:
			return diagnosticErrorf(p.cur.pos, "where expects <, <=, ==, >= or >")
		}
		if err := p.next(); err != nil {
			return err
		}
		if p.cur.typ == TokenMinus {
			b.Negative = true
			if err := p.next(); err != nil {
				return err
			}
		}
		if p.cur.typ != TokenNumber {
			return diagnosticErrorf(p.cur.pos, "where expects an integer bound")
		}
		expr, err := p.parsePrimary()
		if err != nil {
			return err
		}
		n, ok := expr.(*NumberExpr)
		if !ok {
			return diagnosticErrorf(expr.Pos(), "where expects an integer bound")
		}
		b.Magnitude = n.Literal.MagnitudeU64
		ref.Where = append(ref.Where, b)
		if p.cur.typ != TokenAmpAmp {
			return nil
		}
	}
}

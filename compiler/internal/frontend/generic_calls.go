package frontend

func (p *parser) parseTypeMember(name string, types []TypeRef, at Position) (Expr, error) {
	if _, err := p.expect(TokenDot); err != nil {
		return nil, err
	}
	member, err := p.expectPathPart()
	if err != nil {
		return nil, err
	}
	call := &CallExpr{At: at, Name: TypeMemberCall + name + "." + member.lit, TypeArgs: types}
	if p.cur.typ == TokenLParen {
		if err := p.next(); err != nil {
			return nil, err
		}
		call.Args, call.ArgLabels, err = p.parseCallArgs()
		if err != nil {
			return nil, err
		}
	}
	return p.parsePostfix(call)
}

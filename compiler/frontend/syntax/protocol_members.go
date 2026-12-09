package frontend

func (p *parser) parseAssociatedType(binding bool) (AssociatedTypeDecl, error) {
	if p.cur.typ != TokenIdent || p.cur.lit != "type" {
		return AssociatedTypeDecl{}, p.unexpected("type")
	}
	if err := p.next(); err != nil {
		return AssociatedTypeDecl{}, err
	}
	name, err := p.expect(TokenIdent)
	if err != nil {
		return AssociatedTypeDecl{}, err
	}
	decl := AssociatedTypeDecl{Name: name.lit, At: name.pos}
	if binding {
		if _, err := p.expect(TokenAssign); err != nil {
			return AssociatedTypeDecl{}, err
		}
		decl.Type, err = p.parseTypeRef()
		if err != nil {
			return AssociatedTypeDecl{}, err
		}
	}
	return decl, p.consumeOptionalSemicolon()
}

func (p *parser) parseAssociatedTypeBindings() ([]AssociatedTypeDecl, error) {
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var bindings []AssociatedTypeDecl
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		binding, err := p.parseAssociatedType(true)
		if err != nil {
			return nil, err
		}
		bindings = append(bindings, binding)
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	return bindings, nil
}

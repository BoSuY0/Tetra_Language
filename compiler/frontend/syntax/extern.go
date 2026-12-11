package frontend

func (p *parser) parseCConvention() (Position, error) {
	at := p.cur.pos
	if err := p.next(); err != nil {
		return at, err
	}
	convention, err := p.expect(TokenString)
	if err != nil {
		return at, err
	}
	if string(convention.str) != "C" {
		return at, diagnosticErrorf(convention.pos, "unsupported calling convention %q",
			convention.str)
	}
	return at, nil
}

func (p *parser) parseExternBlock(public bool) ([]*FuncDecl, []*GlobalDecl, error) {
	at, err := p.parseCConvention()
	if err != nil {
		return nil, nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, nil, err
	}
	var funcs []*FuncDecl
	var globals []*GlobalDecl
	for p.cur.typ != TokenRBrace {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, nil, err
			}
			continue
		}
		visible := public
		if p.cur.typ == TokenPub {
			visible = true
			if err := p.next(); err != nil {
				return nil, nil, err
			}
		}
		switch {
		case p.cur.typ == TokenFn || p.cur.typ == TokenFun:
			fn, err := p.parseExternFunc(visible)
			if err != nil {
				return nil, nil, err
			}
			funcs = append(funcs, fn)
		case p.cur.typ == TokenIdent && p.cur.lit == "static":
			global, err := p.parseExternStatic(visible)
			if err != nil {
				return nil, nil, err
			}
			globals = append(globals, global)
		default:
			return nil, nil, p.unexpected("extern function or static declaration")
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, nil, err
		}
	}
	if len(funcs)+len(globals) == 0 {
		return nil, nil, diagnosticErrorf(at, "empty extern block")
	}
	return funcs, globals, p.next()
}

func (p *parser) parseExternFunc(public bool) (*FuncDecl, error) {
	if err := p.next(); err != nil {
		return nil, err
	}
	name, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	params, err := p.parseFixedParams(true, nil, false)
	if err != nil {
		return nil, err
	}
	variadic, err := p.parseExternParamEnd(len(params))
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenArrow); err != nil {
		return nil, err
	}
	result, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	symbol, err := p.parseExternSymbol(name.lit)
	if err != nil {
		return nil, err
	}
	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return nil, err
	}
	if len(clauses) > 0 {
		return nil, diagnosticErrorf(clauses[0].At, "extern functions cannot declare semantic clauses")
	}
	return &FuncDecl{
		Pos: name.pos, Name: name.lit, Extern: symbol, Variadic: variadic,
		Public: public, Params: params, ReturnType: result, Uses: uses,
	}, nil
}

func (p *parser) parseExternStatic(public bool) (*GlobalDecl, error) {
	if err := p.next(); err != nil {
		return nil, err
	}
	readOnly := p.cur.typ == TokenConst
	if readOnly {
		if err := p.next(); err != nil {
			return nil, err
		}
	}
	name, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenColon); err != nil {
		return nil, err
	}
	ref, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	symbol, err := p.parseExternSymbol(name.lit)
	if err != nil {
		return nil, err
	}
	return &GlobalDecl{
		At: name.pos, Name: name.lit, Extern: symbol, Type: ref,
		Public: public, Mutable: !readOnly,
	}, nil
}

func (p *parser) parseExternSymbol(name string) (string, error) {
	if p.cur.typ != TokenAs {
		return name, nil
	}
	if err := p.next(); err != nil {
		return "", err
	}
	symbol := p.cur.lit
	if symbol == "" || !isIdentStart(symbol[0]) {
		return "", p.unexpected("C linker symbol")
	}
	for i := 1; i < len(symbol); i++ {
		if !isIdentPart(symbol[i]) {
			return "", p.unexpected("C linker symbol")
		}
	}
	return symbol, p.next()
}

func (p *parser) parseCFunctionType() (TypeRef, error) {
	at, err := p.parseCConvention()
	if err != nil {
		return TypeRef{}, err
	}
	if _, err := p.expect(TokenFn); err != nil {
		return TypeRef{}, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return TypeRef{}, err
	}
	var params []TypeRef
	for p.cur.typ != TokenRParen && p.cur.typ != TokenEllipsis {
		param, err := p.parseTypeRef()
		if err != nil {
			return TypeRef{}, err
		}
		params = append(params, param)
		if p.cur.typ != TokenComma {
			if p.cur.typ == TokenEllipsis {
				return TypeRef{}, p.unexpected("comma before ...")
			}
			break
		}
		comma := p.cur.pos
		if err := p.next(); err != nil {
			return TypeRef{}, err
		}
		if p.cur.typ == TokenRParen {
			return TypeRef{}, diagnosticErrorf(comma, "C function type cannot end with a comma")
		}
	}
	variadic, err := p.parseExternParamEnd(len(params))
	if err != nil {
		return TypeRef{}, err
	}
	if _, err := p.expect(TokenArrow); err != nil {
		return TypeRef{}, err
	}
	result, err := p.parseTypeRef()
	return TypeRef{
		At: at, Kind: TypeRefCFunction, Params: params, Return: &result, Variadic: variadic,
	}, err
}

func (p *parser) parseExternParamEnd(fixed int) (bool, error) {
	variadic := p.cur.typ == TokenEllipsis
	if variadic {
		if fixed == 0 {
			return false, diagnosticErrorf(p.cur.pos, "C variadics require a named parameter")
		}
		if err := p.next(); err != nil {
			return false, err
		}
	}
	_, err := p.expect(TokenRParen)
	return variadic, err
}

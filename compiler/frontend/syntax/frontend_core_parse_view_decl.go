package frontend

func (p *parser) parseViewDecl(public bool) (*ViewDecl, error) {
	pos := p.cur.pos
	if p.cur.typ != TokenIdent || p.cur.lit != "view" {
		return nil, p.unexpected("view")
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	stateTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if stateTok.lit != "state" {
		return nil, diagnosticErrorf(
			stateTok.pos,
			"view parameter must be named 'state'",
		)
	}
	if _, err := p.expect(TokenColon); err != nil {
		return nil, err
	}
	stateRef, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}

	view := &ViewDecl{At: pos, Name: nameTok.lit, Public: public, StateName: stateRef}
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		if p.cur.typ != TokenIdent {
			return nil, p.unexpected("bind/event/command/style/accessibility")
		}
		switch p.cur.lit {
		case "bind":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			typ, err := p.parseTypeRef()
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
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Bindings = append(
				view.Bindings,
				ViewBindingDecl{
					At:    entryPos,
					Name:  nameTok.lit,
					Type:  typ,
					Value: value,
				},
			)
		case "event":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			eventTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenArrow); err != nil {
				return nil, err
			}
			cmdTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Events = append(
				view.Events,
				ViewEventDecl{At: entryPos, Name: eventTok.lit, Command: cmdTok.lit},
			)
		case "command":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			cmdTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			body, err := p.parseBlock()
			if err != nil {
				return nil, err
			}
			view.Commands = append(
				view.Commands,
				ViewCommandDecl{At: entryPos, Name: cmdTok.lit, Body: body},
			)
		case "style":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			typ, err := p.parseTypeRef()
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
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Styles = append(
				view.Styles,
				ViewStyleDecl{At: entryPos, Name: nameTok.lit, Type: typ, Value: value},
			)
		case "accessibility", "a11y":
			entryPos := p.cur.pos
			if err := p.next(); err != nil {
				return nil, err
			}
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokenColon); err != nil {
				return nil, err
			}
			typ, err := p.parseTypeRef()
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
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			view.Accessibility = append(
				view.Accessibility,
				ViewAccessibilityDecl{
					At:    entryPos,
					Name:  nameTok.lit,
					Type:  typ,
					Value: value,
				},
			)
		default:
			return nil, p.unexpected("bind/event/command/style/accessibility")
		}
	}
	if _, err := p.expect(TokenRBrace); err != nil {
		return nil, err
	}
	if len(view.Commands) == 0 {
		return nil, diagnosticErrorf(pos, "view requires at least one command")
	}
	return view, nil
}

type declarationAttributes struct {
	export, surface string
	driver          DriverAttributes
	shader          ShaderAttributes
}

func (p *parser) parseDeclarationAttributes() (*declarationAttributes, error) {
	attrs := &declarationAttributes{}
	seen := make(map[string]bool)
	for p.cur.typ == TokenAt {
		attrTok := p.cur
		if err := p.next(); err != nil {
			return nil, err
		}
		nameTok, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		if nameTok.lit != "export" && nameTok.lit != "surface_text_intrinsic" {
			if seen[nameTok.lit] {
				return nil, diagnosticErrorf(attrTok.pos, "duplicate @%s attribute", nameTok.lit)
			}
			seen[nameTok.lit] = true
			var attrErr error
			switch nameTok.lit {
			case "shader", "workgroup_size":
				attrErr = p.parseShaderAttribute(nameTok, &attrs.shader)
			default:
				attrErr = p.parseDriverAttribute(nameTok, &attrs.driver)
			}
			if attrErr != nil {
				return nil, attrErr
			}
			if err := p.consumeOptionalSemicolon(); err != nil {
				return nil, err
			}
			continue
		}
		if _, err := p.expect(TokenLParen); err != nil {
			return nil, err
		}
		valTok, err := p.expect(TokenString)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenRParen); err != nil {
			return nil, err
		}
		attributeValue := string(valTok.str)
		if attributeValue == "" {
			return nil, diagnosticErrorf(valTok.pos, "@%s name must not be empty", nameTok.lit)
		}
		if nameTok.lit == "export" {
			if attrs.export != "" {
				return nil, diagnosticErrorf(attrTok.pos, "duplicate @export attribute")
			}
			attrs.export = attributeValue
		} else {
			if attrs.surface != "" {
				return nil, diagnosticCodeErrorf(
					DiagnosticCodeSurfaceTextSealedV1,
					attrTok.pos,
					"duplicate @surface_text_intrinsic attribute",
				)
			}
			if _, ok := surfaceTextIntrinsicNamesV1[attributeValue]; !ok {
				return nil, diagnosticCodeErrorf(
					DiagnosticCodeSurfaceTextSealedV1,
					valTok.pos,
					"unknown sealed Surface Text intrinsic %q",
					attributeValue,
				)
			}
			attrs.surface = attributeValue
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
	}
	return attrs, nil
}

func (p *parser) parseFuncDecl(public bool) (*FuncDecl, error) {
	attrs, err := p.parseDeclarationAttributes()
	if err != nil {
		return nil, err
	}
	if attrs.shader.Stage != "" {
		return nil, diagnosticErrorf(p.cur.pos, "@shader requires a top-level function")
	}
	return p.parseAttributedFunc(public, *attrs)
}

func (p *parser) parseAttributedFunc(public bool, attrs declarationAttributes) (*FuncDecl, error) {
	exportName, surfaceTextIntrinsic := attrs.export, attrs.surface
	if attrs.shader.WorkgroupSize != [3]uint32{} && attrs.shader.Stage != "compute" {
		return nil, diagnosticErrorf(p.cur.pos, "@workgroup_size requires @shader(compute)")
	}
	prevShader := p.shader
	p.shader = attrs.shader.Stage != ""
	closures, interpolations := len(p.closureDecls), len(p.interpolationDecls)
	interpolation := p.interpolation
	defer func() {
		if attrs.shader.Stage != "" {
			p.closureDecls = p.closureDecls[:closures]
			p.interpolationDecls = p.interpolationDecls[:interpolations]
			p.interpolation = interpolation
		}
		p.shader = prevShader
	}()
	if p.cur.typ == TokenPub {
		if (surfaceTextIntrinsic == "" && !p.shader) || public {
			return nil, diagnosticErrorf(p.cur.pos, "unexpected pub after function attribute")
		}
		public = true
		if err := p.next(); err != nil {
			return nil, err
		}
	}

	async := false
	if p.cur.typ == TokenAsync {
		async = true
		if err := p.next(); err != nil {
			return nil, err
		}
	}
	if p.cur.typ != TokenFn && p.cur.typ != TokenFun {
		return nil, p.unexpected("fn/fun")
	}
	allowImplicitUnit := p.cur.lit == "func" || attrs.shader.Stage == "compute"
	if err := p.next(); err != nil {
		return nil, err
	}

	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if attrs.driver.NoMangle || attrs.driver.LinkName != "" {
		if exportName != "" || attrs.driver.NoMangle && attrs.driver.LinkName != "" {
			return nil, diagnosticErrorf(nameTok.pos, "choose one export or link name attribute")
		}
		exportName = attrs.driver.SymbolName(nameTok.lit)
	}
	if (attrs.driver.Interrupt || attrs.driver.Weak) && exportName == "" {
		exportName = nameTok.lit
	}
	typeParams, typeParamBounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}

	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	params, err := p.parseFixedParams(false, typeParams, true)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	retType := TypeRef{At: nameTok.pos, Kind: TypeRefNamed, Name: "void"}
	var returnOwnership string
	switch p.cur.typ {
	case TokenArrow, TokenColon:
		if err := p.next(); err != nil {
			return nil, err
		}
		retType, returnOwnership, err = p.parseReturnTypeRef()
		if err != nil {
			return nil, err
		}
	case TokenLBrace, TokenThrows, TokenUses:
		if !allowImplicitUnit {
			return nil, p.unexpected("-> or :")
		}
	default:
		return nil, p.unexpected("-> or :")
	}

	var throws TypeRef
	hasThrows := false
	if p.cur.typ == TokenThrows {
		hasThrows = true
		if err := p.next(); err != nil {
			return nil, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		throws = parsed
	}

	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return nil, err
	}

	var body []Stmt
	if surfaceTextIntrinsic != "" {
		if exportName != "" || async || len(typeParams) != 0 || hasThrows ||
			p.cur.typ == TokenAssign || p.cur.typ == TokenColon || p.cur.typ == TokenLBrace {
			return nil, diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				nameTok.pos,
				"sealed Surface Text intrinsic declaration has a wrapper body or unsupported header",
			)
		}
		if len(uses) == 0 || len(clauses) != 1 || clauses[0].Name != "privacy" ||
			clauses[0].Value != nil {
			return nil, diagnosticCodeErrorf(
				DiagnosticCodeSurfaceTextSealedV1,
				nameTok.pos,
				"sealed Surface Text intrinsic requires exact uses and privacy clauses",
			)
		}
	} else if p.cur.typ == TokenAssign {
		returnPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		body = []Stmt{&ReturnStmt{At: returnPos, Value: expr}}
	} else {
		allowUnitReturn := p.allowUnitReturn
		p.allowUnitReturn = retType.Kind == TypeRefNamed &&
			(retType.Name == "void" || retType.Name == "Void" || retType.Name == "unit")
		body, err = p.parseBlock()
		p.allowUnitReturn = allowUnitReturn
		if err != nil {
			return nil, err
		}
	}

	fn := &FuncDecl{
		Pos:                  nameTok.pos,
		Name:                 nameTok.lit,
		ExportName:           exportName,
		SurfaceTextIntrinsic: surfaceTextIntrinsic,
		Driver:               attrs.driver,
		Shader:               attrs.shader,
		Public:               public,
		Async:                async,
		TypeParams:           typeParams,
		TypeParamBounds:      typeParamBounds,
		ReturnType:           retType,
		ReturnOwnership:      returnOwnership,
		Throws:               throws,
		HasThrows:            hasThrows,
		Params:               params,
		Uses:                 uses,
		SemanticClauses:      clauses,
		Body:                 body,
	}
	return fn, nil
}

func (p *parser) parseClosureDecl(public bool) (*FuncDecl, error) {
	if p.cur.typ != TokenIdent || p.cur.lit != "closure" {
		return nil, p.unexpected("closure")
	}
	if err := p.next(); err != nil {
		return nil, err
	}

	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	typeParams, typeParamBounds, err := p.parseTypeParamsWithBounds(true)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	params, err := p.parseParams()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	switch p.cur.typ {
	case TokenArrow, TokenColon:
		if err := p.next(); err != nil {
			return nil, err
		}
	default:
		return nil, p.unexpected("-> or :")
	}
	retType, returnOwnership, err := p.parseReturnTypeRef()
	if err != nil {
		return nil, err
	}
	var throws TypeRef
	hasThrows := false
	if p.cur.typ == TokenThrows {
		hasThrows = true
		if err := p.next(); err != nil {
			return nil, err
		}
		parsed, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		throws = parsed
	}
	uses, clauses, err := p.parseFunctionModifiers()
	if err != nil {
		return nil, err
	}
	var body []Stmt
	if p.cur.typ == TokenAssign {
		returnPos := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.consumeOptionalSemicolon(); err != nil {
			return nil, err
		}
		body = []Stmt{&ReturnStmt{At: returnPos, Value: expr}}
	} else {
		body, err = p.parseBlock()
		if err != nil {
			return nil, err
		}
	}
	return &FuncDecl{
		Pos:             nameTok.pos,
		Name:            nameTok.lit,
		Public:          public,
		Closure:         true,
		TypeParams:      typeParams,
		TypeParamBounds: typeParamBounds,
		ReturnType:      retType,
		ReturnOwnership: returnOwnership,
		Throws:          throws,
		HasThrows:       hasThrows,
		Params:          params,
		Uses:            uses,
		SemanticClauses: clauses,
		Body:            body,
	}, nil
}

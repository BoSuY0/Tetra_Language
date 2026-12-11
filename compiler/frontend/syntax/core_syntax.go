package frontend

// Collection and tuple literals share the argument list used by calls, while
// their types come from the surrounding expression or from their elements.
const (
	ArrayLiteralCall = "<array>"
	TupleLiteralCall = "<tuple>"
)

type TypeAliasDecl struct {
	At     Position
	Name   string
	Type   TypeRef
	Public bool
}

type TargetGuard struct {
	At           Position
	End          Position
	OS           string
	Arch         string
	ABI          string `json:",omitempty"`
	Freestanding bool
	MemoryV2     bool `json:",omitempty"`
}

func (p *parser) parseTargetGuard() (TargetGuard, error) {
	guard := TargetGuard{At: p.cur.pos}
	if _, err := p.expect(TokenAt); err != nil {
		return guard, err
	}
	if _, err := p.expect(TokenIdent); err != nil {
		return guard, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return guard, err
	}
	seen := make(map[string]bool)
	for {
		key, err := p.expect(TokenIdent)
		if err != nil {
			return guard, err
		}
		if seen[key.lit] {
			return guard, diagnosticErrorf(key.pos, "duplicate @cfg key '%s'", key.lit)
		}
		seen[key.lit] = true
		switch key.lit {
		case "freestanding":
			guard.Freestanding = true
		case "target_os", "target_arch", "target_abi", "memory_runtime":
			if _, err := p.expect(TokenAssign); err != nil {
				return guard, err
			}
			value, err := p.expect(TokenString)
			if err != nil {
				return guard, err
			}
			if len(value.str) == 0 {
				return guard, diagnosticErrorf(value.pos, "empty @cfg value")
			}
			switch key.lit {
			case "target_os":
				guard.OS = string(value.str)
			case "target_arch":
				guard.Arch = string(value.str)
			case "target_abi":
				guard.ABI = string(value.str)
			case "memory_runtime":
				if string(value.str) != "v2" {
					return guard, diagnosticErrorf(value.pos, "@cfg memory_runtime expects \"v2\"")
				}
				guard.MemoryV2 = true
			}
		default:
			return guard, diagnosticErrorf(key.pos, "unknown @cfg key '%s'", key.lit)
		}
		if p.cur.typ != TokenComma {
			break
		}
		if err := p.next(); err != nil {
			return guard, err
		}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return guard, err
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return guard, err
	}
	switch p.cur.typ {
	case TokenEOF, TokenModule, TokenImport, TokenSemicolon:
		return guard, diagnosticErrorf(p.cur.pos, "@cfg expects a declaration")
	}
	return guard, nil
}

func (p *parser) parseTypeAlias(public bool) (*TypeAliasDecl, error) {
	at := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	name, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenAssign); err != nil {
		return nil, err
	}
	ref, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	if err := p.parseWhere(&ref, "value"); err != nil {
		return nil, err
	}
	if err := p.consumeOptionalSemicolon(); err != nil {
		return nil, err
	}
	return &TypeAliasDecl{At: at, Name: name.lit, Type: ref, Public: public}, nil
}

func (p *parser) parseLiteralElements(end TokenType, items []Expr) ([]Expr, error) {
	for p.cur.typ != end {
		if len(items) != 0 {
			if _, err := p.expect(TokenComma); err != nil {
				return nil, err
			}
			if p.cur.typ == end {
				break
			}
		}
		item, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if _, err := p.expect(end); err != nil {
		return nil, err
	}
	return items, nil
}

func (p *parser) expectFieldPathPart() (token, error) {
	if p.cur.typ == TokenNumber {
		tok := p.cur
		for _, ch := range tok.lit {
			if ch < '0' || ch > '9' {
				return token{}, diagnosticErrorf(tok.pos, "tuple field index must be decimal")
			}
		}
		return tok, p.next()
	}
	return p.expectPathPart()
}

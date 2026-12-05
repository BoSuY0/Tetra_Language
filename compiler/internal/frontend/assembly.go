package frontend

const InlineAssemblyCall = "<asm>"

func (p *parser) parseGlobalAssembly() (string, error) {
	if _, err := p.expect(TokenIdent); err != nil {
		return "", err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return "", err
	}
	t, err := p.expect(TokenString)
	if err != nil {
		return "", err
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return "", err
	}
	return string(t.str), p.consumeOptionalSemicolon()
}

// Operand expressions use the ordinary syntax tree. This keeps input uses
// visible to the existing source walks before assembly lowering.
func (p *parser) parseInlineAssembly() (Stmt, error) {
	at := p.cur.pos
	if err := p.next(); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	template, err := p.expect(TokenString)
	if err != nil {
		return nil, err
	}
	call := &CallExpr{
		At: at, Name: InlineAssemblyCall, ResolvedType: "void",
		Args: []Expr{&StringLitExpr{At: template.pos, Value: template.str}},
	}
	for p.cur.typ == TokenComma {
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.cur.typ == TokenRParen {
			break
		}
		tag := p.cur
		if tag.typ != TokenIdent && tag.typ != TokenIn {
			return nil, p.unexpected("assembly constraint or options")
		}
		if err := p.next(); err != nil {
			return nil, err
		}
		if _, err := p.expect(TokenLParen); err != nil {
			return nil, err
		}
		args, labels, err := p.parseCallArgs()
		if err != nil {
			return nil, err
		}
		for _, label := range labels {
			if label != "" {
				return nil, diagnosticErrorf(tag.pos, "assembly arguments do not use labels")
			}
		}
		switch tag.lit {
		case "in", "out", "lateout":
			if len(args) == 1 {
				value, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				args = append(args, value)
			}
		case "options", "clobber_abi":
		default:
			return nil, diagnosticErrorf(tag.pos, "unknown assembly constraint %q", tag.lit)
		}
		call.Args = append(call.Args, &CallExpr{At: tag.pos, Name: tag.lit, Args: args})
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	return &ExprStmt{At: at, Expr: call}, p.consumeOptionalSemicolon()
}

type AssemblyOperand struct {
	Mode, Register string
	Value          Expr
}

type AssemblySpec struct {
	Template string
	Operands []AssemblyOperand
	Options  map[string]bool
	ClobberC bool
}

func DecodeInlineAssembly(e *CallExpr) (AssemblySpec, error) {
	spec := AssemblySpec{Options: make(map[string]bool)}
	if len(e.Args) == 0 {
		return spec, diagnosticErrorf(e.At, "asm requires an assembly template")
	}
	template, ok := e.Args[0].(*StringLitExpr)
	if !ok {
		return spec, diagnosticErrorf(e.At, "asm requires a literal template")
	}
	spec.Template = string(template.Value)
	for _, arg := range e.Args[1:] {
		c, ok := arg.(*CallExpr)
		if !ok {
			return spec, diagnosticErrorf(e.At, "invalid assembly constraint")
		}
		switch c.Name {
		case "in", "out", "lateout":
			if len(c.Args) != 2 {
				return spec, diagnosticErrorf(c.At, "%s requires a register and operand", c.Name)
			}
			reg := ""
			switch r := c.Args[0].(type) {
			case *StringLitExpr:
				reg = string(r.Value)
			case *IdentExpr:
				if r.Name == "reg" {
					reg = "reg"
				}
			}
			if reg == "" {
				return spec, diagnosticErrorf(c.At, "expected reg or a quoted register name")
			}
			spec.Operands = append(spec.Operands, AssemblyOperand{c.Name, reg, c.Args[1]})
		case "clobber_abi":
			if len(c.Args) != 1 || spec.ClobberC {
				return spec, diagnosticErrorf(c.At, "expected one clobber_abi(\"C\")")
			}
			if name, ok := c.Args[0].(*StringLitExpr); !ok || string(name.Value) != "C" {
				return spec, diagnosticErrorf(c.At, "only the C clobber ABI is supported")
			}
			spec.ClobberC = true
		case "options":
			for _, arg := range c.Args {
				id, ok := arg.(*IdentExpr)
				if !ok {
					return spec, diagnosticErrorf(c.At, "expected an assembly option name")
				}
				switch id.Name {
				case "nomem", "nostack", "preserves_flags", "volatile":
					if spec.Options[id.Name] {
						return spec, diagnosticErrorf(id.At, "duplicate assembly option %q", id.Name)
					}
					spec.Options[id.Name] = true
				default:
					return spec, diagnosticErrorf(id.At, "unknown assembly option %q", id.Name)
				}
			}
		default:
			return spec, diagnosticErrorf(c.At, "invalid assembly constraint %q", c.Name)
		}
	}
	return spec, nil
}

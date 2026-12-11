package frontend

// ShaderAttributes marks a function that is checked and lowered as a render kernel.
type ShaderAttributes struct {
	Stage         string
	WorkgroupSize [3]uint32
}

type ShaderParamAttributes struct {
	Kind    string
	Builtin string
	Set     uint32
	Slot    uint32
}

func (p *parser) parseShaderAttribute(name token, out *ShaderAttributes) error {
	if _, err := p.expect(TokenLParen); err != nil {
		return err
	}
	switch name.lit {
	case "shader":
		stage, err := p.expect(TokenIdent)
		if err != nil {
			return err
		}
		switch stage.lit {
		case "vertex", "fragment", "compute":
			out.Stage = stage.lit
		default:
			return diagnosticErrorf(stage.pos, "@shader requires vertex, fragment, or compute")
		}
	case "workgroup_size":
		for i := range out.WorkgroupSize {
			if i != 0 {
				if _, err := p.expect(TokenComma); err != nil {
					return err
				}
			}
			size, err := p.parseShaderUint()
			if err != nil {
				return err
			}
			if size == 0 {
				return diagnosticErrorf(p.prev.pos, "@workgroup_size dimensions must be positive")
			}
			out.WorkgroupSize[i] = size
		}
	}
	_, err := p.expect(TokenRParen)
	return err
}

func (p *parser) parseShaderParamAttribute() (ShaderParamAttributes, error) {
	var out ShaderParamAttributes
	if _, err := p.expect(TokenAt); err != nil {
		return out, err
	}
	name, err := p.expect(TokenIdent)
	if err != nil {
		return out, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return out, err
	}
	out.Kind = name.lit
	switch name.lit {
	case "builtin":
		builtin, err := p.expect(TokenIdent)
		if err != nil {
			return out, err
		}
		out.Builtin = builtin.lit
	case "binding", "location":
		first, err := p.parseShaderUint()
		if err != nil {
			return out, err
		}
		out.Slot = first
		if name.lit == "binding" {
			if _, err := p.expect(TokenComma); err != nil {
				return out, err
			}
			out.Set = first
			out.Slot, err = p.parseShaderUint()
			if err != nil {
				return out, err
			}
		}
	default:
		return out, diagnosticErrorf(name.pos, "unknown shader parameter attribute @%s", name.lit)
	}
	_, err = p.expect(TokenRParen)
	return out, err
}

func (p *parser) parseShaderUint() (uint32, error) {
	tok, err := p.expect(TokenNumber)
	if err != nil {
		return 0, err
	}
	if tok.integer.Suffix != IntegerLiteralSuffixNone || tok.integer.MagnitudeU64 > 1<<32-1 {
		return 0, diagnosticErrorf(tok.pos, "expected an unsuffixed 32-bit unsigned integer")
	}
	return uint32(tok.integer.MagnitudeU64), nil
}

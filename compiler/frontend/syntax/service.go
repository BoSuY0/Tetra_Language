package frontend

func (file *FileAST) ServiceName() string {
	for _, fn := range file.Funcs {
		if fn.Service != "" {
			return fn.Service
		}
	}
	return ""
}

// A service exports an ordered set of actor requests. Local calls use the
// module ABI, so ordinary name resolution and effect checking apply to both.
func (p *parser) parseService() ([]*FuncDecl, error) {
	if err := p.next(); err != nil {
		return nil, err
	}
	name, err := p.expect(TokenIdent)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return nil, err
	}
	var methods []*FuncDecl
	for p.cur.typ != TokenRBrace && p.cur.typ != TokenEOF {
		if p.cur.typ == TokenSemicolon {
			if err := p.next(); err != nil {
				return nil, err
			}
			continue
		}
		fn, err := p.parseFuncDecl(true)
		if err != nil {
			return nil, err
		}
		if fn.Name == "main" || len(fn.TypeParams) > 0 || fn.Async {
			return nil, diagnosticErrorf(fn.Pos, "expected a concrete service method other than main")
		}
		fn.Service = name.lit
		methods = append(methods, fn)
	}
	if len(methods) == 0 {
		return nil, diagnosticErrorf(name.pos, "service requires at least one method")
	}
	_, err = p.expect(TokenRBrace)
	return methods, err
}

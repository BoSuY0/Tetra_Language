package frontend

import "strings"

const (
	OrPatternCall      = "<pattern-or>"
	UntilPatternCall   = "<pattern-until>"
	ThroughPatternCall = "<pattern-through>"
	SomePatternCall    = "<pattern-some>"
	TuplePatternCall   = "<pattern-tuple>"
	EnumPatternPrefix  = "<pattern-enum>."
)

func RichPattern(pattern Expr) bool {
	switch p := pattern.(type) {
	case *StringLitExpr, *FloatExpr, *CharExpr, *BoolLitExpr, *UnaryExpr:
		return true
	case *CallExpr:
		return strings.HasPrefix(p.Name, "<pattern-")
	default:
		return false
	}
}

func (p *parser) parseMatchPattern() (Expr, error) {
	first, err := p.parseRangePattern()
	if err != nil || p.cur.typ != TokenPipe {
		return first, err
	}
	alternatives := []Expr{first}
	for p.cur.typ == TokenPipe {
		if err := p.next(); err != nil {
			return nil, err
		}
		pattern, err := p.parseRangePattern()
		if err != nil {
			return nil, err
		}
		alternatives = append(alternatives, pattern)
	}
	return &CallExpr{At: first.Pos(), Name: OrPatternCall, Args: alternatives}, nil
}

func (p *parser) parseRangePattern() (Expr, error) {
	first, err := p.parseMatchPatternAtom()
	if err != nil {
		return nil, err
	}
	name := ""
	switch p.cur.typ {
	case TokenRangeUntil:
		name = UntilPatternCall
	case TokenRangeInclusive:
		name = ThroughPatternCall
	default:
		return first, nil
	}
	if err := p.next(); err != nil {
		return nil, err
	}
	last, err := p.parseMatchPatternAtom()
	if err != nil {
		return nil, err
	}
	return &CallExpr{At: first.Pos(), Name: name, Args: []Expr{first, last}}, nil
}

func (p *parser) parsePatternList(end TokenType) ([]Expr, error) {
	if p.cur.typ == end {
		return nil, diagnosticErrorf(p.cur.pos, "payload pattern requires at least one binding")
	}
	var items []Expr
	for {
		item, err := p.parseMatchPattern()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		if p.cur.typ != TokenComma {
			break
		}
		at := p.cur.pos
		if err := p.next(); err != nil {
			return nil, err
		}
		if p.cur.typ == end {
			return nil, diagnosticErrorf(at, "payload pattern does not allow a trailing comma")
		}
	}
	if _, err := p.expect(end); err != nil {
		return nil, err
	}
	return items, nil
}

func simplePatternBindings(items []Expr, at Position) ([]string, bool, error) {
	var bindings []string
	seen := map[string]bool{}
	simple := true
	for _, item := range items {
		name, ok := item.(*IdentExpr)
		if !ok || name.Name == "_" {
			simple = false
			continue
		}
		if seen[name.Name] {
			return nil, false, diagnosticErrorf(at, "duplicate enum payload binding '%s'", name.Name)
		}
		seen[name.Name] = true
		bindings = append(bindings, name.Name)
	}
	return bindings, simple, nil
}

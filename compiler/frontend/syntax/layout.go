package frontend

import (
	"fmt"
	"strconv"
	"strings"
)

type StructLayoutSpec struct {
	C, Packed, Transparent bool
	Align                  int
}

func StructRepresentation(repr string) (StructLayoutSpec, error) {
	var spec StructLayoutSpec
	if repr == "" || repr == StructReprDefault {
		return spec, nil
	}
	seen := make(map[string]bool)
	for part := range strings.SplitSeq(repr, ",") {
		name, arg, _ := strings.Cut(part, "(")
		if seen[name] {
			return spec, fmt.Errorf("duplicate representation option '%s'", name)
		}
		seen[name] = true
		switch name {
		case "C":
			spec.C = true
		case "packed":
			spec.Packed = true
		case "transparent":
			spec.Transparent = true
		case "align":
			n, err := strconv.Atoi(strings.TrimSuffix(arg, ")"))
			if err != nil || n < 1 || n > 1<<29 || n&(n-1) != 0 {
				return spec, fmt.Errorf("repr(align) requires a power of two from 1 to 2^29")
			}
			spec.Align = n
		default:
			return spec, fmt.Errorf("unsupported struct representation '%s'", repr)
		}
	}
	if spec.Transparent && (spec.C || spec.Packed || spec.Align != 0) {
		return spec, fmt.Errorf("repr(transparent) cannot be combined with other options")
	}
	return spec, nil
}

func (p *parser) parseRepr() (string, error) {
	if err := p.next(); err != nil {
		return "", err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return "", err
	}
	var parts []string
	for {
		option, err := p.expect(TokenIdent)
		if err != nil {
			return "", err
		}
		name := option.lit
		if name == "align" {
			if _, err := p.expect(TokenLParen); err != nil {
				return "", err
			}
			n, err := p.expect(TokenNumber)
			if err != nil {
				return "", err
			}
			if n.integer.Suffix != IntegerLiteralSuffixNone {
				return "", diagnosticErrorf(n.pos, "repr(align) requires an unsuffixed integer")
			}
			name += "(" + strconv.FormatUint(n.integer.MagnitudeU64, 10) + ")"
			if _, err := p.expect(TokenRParen); err != nil {
				return "", err
			}
		}
		parts = append(parts, name)
		if p.cur.typ != TokenComma {
			break
		}
		if err := p.next(); err != nil {
			return "", err
		}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return "", err
	}
	return strings.Join(parts, ","), nil
}

func (p *parser) parseRawPointerType() (TypeRef, error) {
	at := p.cur.pos
	if err := p.next(); err != nil {
		return TypeRef{}, err
	}
	qualifier := p.cur.lit
	if p.cur.typ != TokenConst && (p.cur.typ != TokenIdent || qualifier != "mut") {
		return TypeRef{}, p.unexpected("const or mut")
	}
	if err := p.next(); err != nil {
		return TypeRef{}, err
	}
	elem, err := p.parseTypeRefPrimary()
	if err != nil {
		return TypeRef{}, err
	}
	return TypeRef{At: at, Kind: TypeRefRawPointer, Name: "*" + qualifier + " ", Elem: &elem}, nil
}

func RawPointerPrefix(ref TypeRef) string {
	if strings.HasPrefix(ref.Name, "*mut ") {
		return "*mut "
	}
	return "*const "
}

// RawPointerTypeName keeps an optional pointee distinct from an optional pointer.
func RawPointerTypeName(ref TypeRef, elem string) string {
	if strings.HasSuffix(elem, "?") {
		elem = "(" + elem + ")"
	}
	return RawPointerPrefix(ref) + elem
}

func OptionalTypeName(elem string) string {
	if strings.HasPrefix(elem, "*const ") || strings.HasPrefix(elem, "*mut ") {
		elem = "(" + elem + ")"
	}
	return elem + "?"
}

func IsLayoutQuery(name string) bool {
	return name == "sizeof" || name == "alignof" || name == "offsetof"
}

func (p *parser) parseLayoutQuery() (Expr, error) {
	name := p.cur
	if err := p.next(); err != nil {
		return nil, err
	}
	if _, err := p.expect(TokenLParen); err != nil {
		return nil, err
	}
	ref, err := p.parseTypeRef()
	if err != nil {
		return nil, err
	}
	call := &CallExpr{At: name.pos, Name: name.lit, TypeArgs: []TypeRef{ref}}
	if name.lit == "offsetof" {
		if _, err := p.expect(TokenComma); err != nil {
			return nil, err
		}
		field, err := p.expect(TokenIdent)
		if err != nil {
			return nil, err
		}
		call.Args = []Expr{&IdentExpr{At: field.pos, Name: field.lit}}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return nil, err
	}
	return p.parsePostfix(call)
}

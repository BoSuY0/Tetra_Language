package frontend

import (
	"fmt"
	"strconv"
)

const VectorLiteralCall = "<vector>"

// MaxVectorLanes bounds by-value argument slots and generated lane access code.
const MaxVectorLanes = 64

func vectorTypeLanes(name string) (int, bool) {
	switch name {
	case "vec2":
		return 2, true
	case "vec3":
		return 3, true
	case "vec4":
		return 4, true
	case "simd":
		return 0, true
	default:
		return 0, false
	}
}

func CanonicalVectorTypeName(element string, lanes int) string {
	return "simd<" + element + "," + strconv.Itoa(lanes) + ">"
}

// FormatVectorType preserves the source spelling of the fixed-width aliases.
func FormatVectorType(ref TypeRef, format func(TypeRef) string) (string, bool) {
	if ref.Kind != TypeRefVector || ref.Elem == nil {
		return "", false
	}
	element := format(*ref.Elem)
	switch ref.Name {
	case "vec2", "vec3", "vec4":
		return ref.Name + "<" + element + ">", true
	default:
		return fmt.Sprintf("simd<%s, %d>", element, ref.Len), true
	}
}

func (p *parser) parseVectorType(name string, lanes int, at Position) (TypeRef, error) {
	if _, err := p.expect(TokenLess); err != nil {
		return TypeRef{}, err
	}
	element, err := p.parseTypeRef()
	if err != nil {
		return TypeRef{}, err
	}
	if name == "simd" {
		if _, err := p.expect(TokenComma); err != nil {
			return TypeRef{}, err
		}
		count, err := p.expect(TokenNumber)
		if err != nil {
			return TypeRef{}, err
		}
		if count.integer.Suffix != IntegerLiteralSuffixNone ||
			count.integer.MagnitudeU64 > uint64(^uint32(0)>>1) {
			return TypeRef{}, diagnosticErrorf(count.pos,
				"expected an unsuffixed integer for the vector lane count")
		}
		lanes = int(count.integer.MagnitudeU64)
	}
	if _, err := p.expect(TokenGreater); err != nil {
		return TypeRef{}, err
	}
	return TypeRef{At: at, Kind: TypeRefVector, Name: name, Elem: &element, Len: lanes}, nil
}

func (p *parser) tryParseVectorLiteral(name string, at Position) (Expr, bool, error) {
	lanes, vector := vectorTypeLanes(name)
	if !vector || p.cur.typ != TokenLess {
		return nil, false, nil
	}
	// Like generic calls, a comparison can also start with name <.
	previous, current, next, lexer := p.prev, p.cur, p.peek, *p.l
	ref, err := p.parseVectorType(name, lanes, at)
	if err != nil || p.cur.typ != TokenLParen {
		p.prev, p.cur, p.peek, *p.l = previous, current, next, lexer
		return nil, false, nil
	}
	if err := p.next(); err != nil {
		return nil, true, err
	}
	args, labels, err := p.parseCallArgs()
	if err != nil {
		return nil, true, err
	}
	call := &CallExpr{
		At: at, Name: VectorLiteralCall, TypeArgs: []TypeRef{ref}, Args: args, ArgLabels: labels,
	}
	expr, err := p.parsePostfix(call)
	return expr, true, err
}

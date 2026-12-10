package frontend

import (
	"fmt"
	"strings"
)

// TupleTypeName retains the comma that distinguishes a singleton tuple from
// one parenthesized type.
func TupleTypeName(items []string) string {
	if len(items) == 1 {
		return "(" + items[0] + ",)"
	}
	return "(" + strings.Join(items, ",") + ")"
}

// HasGroupedCollectionElementV4 preserves explicit element grouping in the
// existing Name field. Legacy collection refs keep their original empty Name.
// Kind and Elem retain the frozen TypeRef structure and legacy parser tree.
func HasGroupedCollectionElementV4(ref TypeRef) bool {
	return strings.HasPrefix(ref.Name, collectionTypePrefixV4(ref)+"(") &&
		strings.HasSuffix(ref.Name, ")") &&
		(ref.Kind == TypeRefSlice || ref.Kind == TypeRefArray)
}

// FormatGroupedCollectionTypeV4 is the one-line hook for source/LSP formatters.
// It preserves grouping instead of turning optional elements into an optional
// collection when the text is parsed again.
func FormatGroupedCollectionTypeV4(
	ref TypeRef,
	format func(TypeRef) string,
) (string, bool) {
	if !HasGroupedCollectionElementV4(ref) || ref.Elem == nil {
		return "", false
	}
	return collectionTypePrefixV4(ref) + "(" + format(*ref.Elem) + ")", true
}

// CanonicalGroupedCollectionTypeV4 is the generic-name hook. It preserves only
// the parentheses that distinguish an optional element from an optional root.
func CanonicalGroupedCollectionTypeV4(
	ref TypeRef,
	format func(TypeRef) string,
) (string, bool) {
	if !HasGroupedCollectionElementV4(ref) || ref.Elem == nil {
		return "", false
	}
	elem := format(*ref.Elem)
	if strings.HasSuffix(elem, "?") {
		return collectionTypePrefixV4(ref) + "(" + elem + ")", true
	}
	return collectionTypePrefixV4(ref) + elem, true
}

func collectionTypePrefixV4(ref TypeRef) string {
	if ref.Kind == TypeRefArray {
		return fmt.Sprintf("[%d]", ref.Len)
	}
	return "[]"
}

func markGroupedCollectionElementV4(ref *TypeRef, grouped bool) {
	if ref == nil || ref.Elem == nil || !grouped {
		return
	}
	ref.Name = collectionTypePrefixV4(*ref) + "(" + groupedTypeSpellingV4(*ref.Elem) + ")"
}

func groupedTypeSpellingV4(ref TypeRef) string {
	if ref.Kind != TypeRefFunction {
		return surfaceTextTypeKeyV1(ref)
	}
	params := make([]string, len(ref.Params))
	for index, param := range ref.Params {
		params[index] = groupedTypeSpellingV4(param)
		if index < len(ref.ParamOwnership) && ref.ParamOwnership[index] != "" {
			params[index] = ref.ParamOwnership[index] + " " + params[index]
		}
	}
	result := "fn(" + strings.Join(params, ",") + ") -> "
	if ref.ReturnOwnership != "" {
		result += ref.ReturnOwnership + " "
	}
	if ref.Return != nil {
		result += groupedTypeSpellingV4(*ref.Return)
	}
	if ref.Throws != nil {
		result += " throws " + groupedTypeSpellingV4(*ref.Throws)
	}
	if len(ref.Uses) != 0 {
		result += " uses " + strings.Join(ref.Uses, ",")
	}
	return result
}

func (p *parser) parseGroupedTypeRefV4() (TypeRef, error) {
	at := p.cur.pos
	if _, err := p.expect(TokenLParen); err != nil {
		return TypeRef{}, err
	}
	ref, err := p.parseTypeRef()
	if err != nil {
		return TypeRef{}, err
	}
	if p.cur.typ == TokenComma {
		items := []TypeRef{ref}
		for p.cur.typ == TokenComma {
			if err := p.next(); err != nil {
				return TypeRef{}, err
			}
			if p.cur.typ == TokenRParen {
				break
			}
			item, err := p.parseTypeRef()
			if err != nil {
				return TypeRef{}, err
			}
			items = append(items, item)
		}
		ref = TypeRef{At: at, Kind: TypeRefTuple, TypeArgs: items}
	}
	if _, err := p.expect(TokenRParen); err != nil {
		return TypeRef{}, err
	}
	return ref, nil
}

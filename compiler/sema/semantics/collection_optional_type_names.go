package semantics

import "strings"

// groupedCollectionTypeNameV4 keeps a suffix optional outside a collection
// distinct from an optional element inside it. Redundant grouping is erased.
func groupedCollectionTypeNameV4(prefix, elem string) string {
	if _, optional := optionalElemName(elem); optional {
		return prefix + "(" + elem + ")"
	}
	return prefix + elem
}

// ungroupCollectionElementNameV4 removes only one complete outer type group.
// No legacy ungrouped flattened name is changed.
func ungroupCollectionElementNameV4(elem string) string {
	if !strings.HasPrefix(elem, "(") || !strings.HasSuffix(elem, ")") {
		return elem
	}
	depth := 0
	for index, r := range elem {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && index != len(elem)-1 || depth < 0 {
				return elem
			}
		}
	}
	if depth != 0 {
		return elem
	}
	return elem[1 : len(elem)-1]
}

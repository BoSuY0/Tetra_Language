package maps

import (
	"go/token"
	"path"
	"strings"
	"unicode"

	"tetra_language/tools/internal/verify/selector"
)

// CanonicalTestID accepts one top-level selector ID, never a subtest or bare name.
func CanonicalTestID(id string) bool {
	index := strings.LastIndexByte(id, '/')
	if index < 0 {
		return false
	}
	pkg, name := id[:index], id[index+1:]
	if pkg != "." {
		if !strings.HasPrefix(pkg, "./") || path.Clean(pkg[2:]) != pkg[2:] ||
			pkg[2:] == "." || pkg[2:] == ".." || strings.HasPrefix(pkg[2:], "../") {
			return false
		}
	}
	if !token.IsIdentifier(name) {
		return false
	}
	if strings.HasPrefix(name, "Test") {
		rest := []rune(strings.TrimPrefix(name, "Test"))
		if len(rest) > 0 && unicode.IsLower(rest[0]) {
			return false
		}
	} else if !strings.HasPrefix(name, "Example") {
		return false
	}
	return (selector.Test{Package: pkg, Name: name}).ID() == id
}

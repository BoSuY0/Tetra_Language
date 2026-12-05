package tobj

import "strings"

// ValidCLinkName accepts an ordinary native symbol spelling. Internal
// function names and trusted runtime identities have separate namespaces.
func ValidCLinkName(name string) bool {
	if name == "" || strings.HasPrefix(name, "__tetra_") ||
		strings.HasPrefix(name, "core.") || strings.HasPrefix(name, "__rt.") {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

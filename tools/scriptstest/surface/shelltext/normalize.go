package shelltext

import (
	"regexp"
	"strings"
)

var spacedShellContinuation = regexp.MustCompile(`[ \t]+\\\r?\n[ \t]*`)

var joinedShellContinuation = regexp.MustCompile(`\\\r?\n[ \t]*`)

// Normalize preserves token order while making wrapped shell text comparable.
func Normalize(text string) string {
	for _, quotedJoin := range []string{
		"'\\\r\n'",
		"'\\\n'",
		"\"\\\r\n\"",
		"\"\\\n\"",
	} {
		text = strings.ReplaceAll(text, quotedJoin, "")
	}
	text = spacedShellContinuation.ReplaceAllString(text, " ")
	text = joinedShellContinuation.ReplaceAllString(text, "")
	text = strings.Join(strings.Fields(text), " ")
	for _, redirection := range []string{"<< ", ">> ", "< ", "> "} {
		text = strings.ReplaceAll(text, redirection, strings.TrimSuffix(redirection, " "))
	}
	return text
}

// Contains reports whether normalized text contains the normalized fragment.
func Contains(text, fragment string) bool {
	return Index(text, fragment) >= 0
}

// Index returns the byte index of a normalized fragment in normalized text.
func Index(text, fragment string) int {
	return strings.Index(Normalize(text), Normalize(fragment))
}

// Count returns the number of non-overlapping normalized fragment matches.
func Count(text, fragment string) int {
	return strings.Count(Normalize(text), Normalize(fragment))
}

package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestCanonicalAllocationEarlyReturnV1SourceBoundary(t *testing.T) {
	const body = `
    let bytes: []u8 = core.make_u8(size)
    if early:
        return bytes.len
    return bytes.len + 1
`
	typedBody := func(elem string) string {
		return strings.NewReplacer("[]u8", "[]"+elem, "make_u8", "make_"+elem).Replace(body)
	}
	aliasBody := strings.ReplaceAll(body, "    if early:",
		"    let alias: []u8 = bytes\n    if early:")
	aliasBody = strings.ReplaceAll(aliasBody, "bytes.len", "alias.len")
	for _, test := range []struct {
		name     string
		body     string
		admitted bool
	}{
		{"length", body, true},
		{"u16", typedBody("u16"), true},
		{"i32", typedBody("i32"), true},
		{"bool", typedBody("bool"), true},
		{"nested-arithmetic", strings.ReplaceAll(body, "bytes.len + 1", "1 + (bytes.len - 2)"), true},
		{"constants", strings.ReplaceAll(body, "bytes.len", "7"), true},
		{"unary", strings.ReplaceAll(body, "bytes.len + 1", "-bytes.len"), false},
		{"other-input", strings.ReplaceAll(body, "bytes.len + 1", "size"), false},
		{"indexed-read", strings.ReplaceAll(typedBody("i32"), "bytes.len + 1", "bytes[0]"), false},
		{"alias", aliasBody, false},
		{"else", strings.ReplaceAll(body, "    return bytes.len + 1",
			"    else:\n        return bytes.len + 1"), false},
		{"branch-drop", strings.ReplaceAll(body, "        return bytes.len",
			"        drop(bytes)\n        return 0"), false},
		{"extra-statement", strings.ReplaceAll(body, "    if early:",
			"    let extra: Int = 1\n    if early:"), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := frontend.Parse([]byte(
				"func branch(size: Int, early: Bool) -> Int uses alloc, mem:\n" + test.body +
					"\nfunc main() -> Int:\n    return 0\n"))
			if err != nil {
				t.Fatal(err)
			}
			checked, err := Check(parsed)
			if err != nil {
				t.Fatal(err)
			}
			got := checked.FuncSigs["branch"].ReleaseLifecycleUnsupported
			if test.admitted && got != "" {
				t.Fatalf("unexpected quarantine: %s", got)
			}
			if !test.admitted && got != ReleaseLifecycleUnsupportedControlFlowV1 {
				t.Fatalf("unsupported source was not quarantined: %q", got)
			}
		})
	}
}

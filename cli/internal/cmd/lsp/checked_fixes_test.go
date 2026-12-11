package lsp

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/cli/internal/cmd/capsule"
	"tetra_language/compiler"
)

func TestCheckedQuickFixes(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "main.t4")
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	const manifest = `capsule App:
    id "tetra://demo"
    version "0.1.0"
    entry "main.t4"
    allow:
        io
`
	doc := CapsuleDocument{Path: filepath.Join(root, "Capsule.t4"), Text: manifest}
	tests := []struct{ source, want string }{
		{`module main
func amount(n: u64 where n > 0) -> u64:
    return n

func main() -> Int:
    if amount(0u64) == 1u64:
        return 0
    return 1
`, "amount(1u64)"},
		{`module main
func inspect(value: consent.token) -> Int:
    return 0

func main() -> Int:
    return 0
`, "value: consume consent.token"},
		{`module main
func main() -> Int
uses io, capability:
    unsafe:
        let token: cap.io = core.cap_io()
        if core.fs_exists("./data/name", token):
            return 1
    return 0
`, "fs.read(\"./data/name\")"},
	}
	check := func(text, manifest string) []compiler.Diagnostic {
		m, err := capsule.Parse(doc.Path, []byte(manifest))
		if err != nil {
			t.Fatal(err)
		}
		opt := compiler.WorldOptions{Root: root, Context: context.Background(),
			Capsule: &compiler.Capsule{ID: m.ID, Foreign: true, Grants: m.Permissions}}
		report, err := compiler.AnalyzeLSPOverlay([]byte(text), path, opt)
		if err != nil {
			t.Fatal(err)
		}
		return report.Diagnostics
	}
	for _, tc := range tests {
		live := check(tc.source, manifest)
		if len(live) != 1 {
			t.Errorf("missing diagnostic for %s: %v", tc.want, live)
			continue
		}
		stale := []lspCodeActionDiagnostic{{Message: "stale"}}
		if len(lspCheckedQuickFixes(tc.source, uri, stale, live, doc)) != 0 {
			t.Fatal("unrelated diagnostic generated edits")
		}
		fixes := lspCheckedQuickFixes(tc.source, uri, nil, live, doc)
		if len(fixes) != 1 {
			t.Errorf("expected one fix for %+v; got %v", live, fixes)
			continue
		}
		edit := fixes[0]["edit"].(map[string]any)
		changes := edit["changes"].(map[string][]map[string]any)
		src, config := tc.source, manifest
		for target, edits := range changes {
			dst := &src
			if lspPath(target) == doc.Path {
				dst = &config
			} else if target != uri {
				t.Fatalf("unexpected edit to %s", target)
			}
			*dst = applyFix(t, *dst, edits[0])
			if !strings.Contains(*dst, tc.want) {
				t.Fatalf("edit missing %s: %s", tc.want, *dst)
			}
		}
		if diagnostics := check(src, config); len(diagnostics) != 0 {
			t.Errorf("fix %s failed: %v", tc.want, diagnostics)
		}
	}
}

func applyFix(t *testing.T, source string, edit map[string]any) string {
	t.Helper()
	lines := TextLines(source)
	r := edit["range"].(map[string]any)
	first, last := r["start"].(map[string]int), r["end"].(map[string]int)
	line := first["line"]
	a, ok := UTF16CharacterToByteOffset(lines[line], first["character"])
	b, valid := UTF16CharacterToByteOffset(lines[line], last["character"])
	if !ok || !valid || line != last["line"] || a > b {
		t.Fatalf("bad edit range: %v", r)
	}
	lines[line] = lines[line][:a] + edit["newText"].(string) + lines[line][b:]
	return strings.Join(lines, "\n")
}

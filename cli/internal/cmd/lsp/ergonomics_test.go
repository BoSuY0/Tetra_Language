package lsp

import (
	"strings"
	"testing"
)

func TestErgonomicFormattingEdit(t *testing.T) {
	src := "func f(x: Int?=none) -> String uses alloc, mem, io:\n" +
		"  guard let n=x else: return \"🦊\"\n  return \"🦊 \\(n)\""
	edits, err := lspFormattingEdits(src, "file:///fixture.t4")
	if err != nil || len(edits) != 1 {
		t.Fatalf("formatting edits: %v, %v", edits, err)
	}
	formatted, ok := edits[0]["newText"].(string)
	if !ok || !strings.Contains(formatted, "guard let n = x else:") ||
		!strings.Contains(formatted, "🦊 \\(n)") {
		t.Fatalf("edit lost syntax: %v", edits)
	}
	editRange := edits[0]["range"].(map[string]any)
	end := editRange["end"].(map[string]int)
	if end["line"] != 2 || end["character"] != 18 {
		t.Fatalf("unexpected UTF-16 end: %v", end)
	}
}

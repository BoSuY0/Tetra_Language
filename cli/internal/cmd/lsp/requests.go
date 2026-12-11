package lsp

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"tetra_language/compiler"
	"tetra_language/internal/strictjson"
)

type lspFrameWriter struct {
	mu     sync.Mutex
	target io.Writer
}

func (writer *lspFrameWriter) Write(data []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	return writer.target.Write(data)
}

type Position struct{ Line, Character int }
type Range struct{ Start, End Position }

type TextChange struct {
	Range *Range `json:"range"`
	Text  string `json:"text"`
}

func lspOldVersion(current, next *int) bool {
	return current != nil && next != nil && *next <= *current
}

func lspApplyChanges(text string, changes []TextChange) (string, error) {
	for _, change := range changes {
		if change.Range == nil {
			text = change.Text
			continue
		}
		lines := strings.SplitAfter(text, "\n")
		start, startOK := lspEditOffset(lines, change.Range.Start)
		end, endOK := lspEditOffset(lines, change.Range.End)
		if !startOK || !endOK || end < start {
			return "", fmt.Errorf("incremental edit has an invalid UTF-16 range")
		}
		text = text[:start] + change.Text + text[end:]
	}
	return text, nil
}

func lspEditOffset(lines []string, position Position) (int, bool) {
	if position.Line < 0 || position.Line >= len(lines) {
		return 0, false
	}
	line := strings.TrimSuffix(strings.TrimSuffix(lines[position.Line], "\n"), "\r")
	col, ok := UTF16CharacterToByteOffset(line, position.Character)
	if !ok || ByteOffsetToUTF16Character(line, col) != position.Character {
		return 0, false
	}
	for _, previous := range lines[:position.Line] {
		col += len(previous)
	}
	return col, true
}

func lspInitializeRoots(raw json.RawMessage) []string {
	var params struct {
		RootURI          string
		WorkspaceFolders []struct{ URI string }
	}
	if strictjson.DecodeExtensible(raw, &params, strictjson.DefaultLimits()) != nil {
		return nil
	}
	var roots []string
	for _, folder := range params.WorkspaceFolders {
		path := lspPath(folder.URI)
		if filepath.IsAbs(path) {
			roots = append(roots, path)
		}
	}
	if path := lspPath(params.RootURI); len(roots) == 0 && filepath.IsAbs(path) {
		roots = append(roots, path)
	}
	return roots
}

type lspWorkspaceQuery struct {
	TextDocument lspTextDocumentIdentifier `json:"textDocument"`
	Position     *Position                 `json:"position"`
	Range        Range                     `json:"range"`
	NewName      string                    `json:"newName"`
	Context      struct {
		IncludeDeclaration bool                      `json:"includeDeclaration"`
		Diagnostics        []lspCodeActionDiagnostic `json:"diagnostics"`
	} `json:"context"`
}

func handleLSPWorkspaceRequest(bg *lspBackground, req lspRequest) bool {
	needPosition := false
	switch req.Method {
	case "textDocument/hover", "textDocument/definition", "textDocument/references",
		"textDocument/rename", "textDocument/completion":
		needPosition = true
	case "textDocument/documentSymbol", "textDocument/inlayHint", "textDocument/codeAction":
	default:
		return false
	}
	var q lspWorkspaceQuery
	err := lspDecodeRequestParams(req, &q)
	if err == nil {
		err = lspValidateTextDocumentURI(q.TextDocument.URI)
	}
	if err == nil && needPosition {
		if q.Position == nil {
			err = fmt.Errorf("position is required")
		} else {
			err = lspValidateTextDocumentPosition(q.TextDocument.URI, q.Position.Line, q.Position.Character)
		}
	}
	if err == nil && req.Method == "textDocument/rename" {
		err = lspValidateRenameNewName(q.NewName)
	}
	if err != nil {
		_ = writeLSPRequestError(bg.out, req, lspErrorInvalidParams, err.Error())
	} else {
		bg.request(req, func(view *lspWorkspaceView) any { return view.query(req.Method, q) })
	}
	return true
}

func (view *lspWorkspaceView) query(method string, q lspWorkspaceQuery) any {
	uri := q.TextDocument.URI
	path := lspPath(uri)
	index := view.index
	if index == nil {
		return nil
	}
	text := index.Text(path)
	var symbol *compiler.LSPEditorSymbol
	line, col := -1, -1
	if q.Position != nil {
		lines := TextLines(text)
		line = q.Position.Line
		if line >= 0 && line < len(lines) {
			var ok bool
			col, ok = UTF16CharacterToByteOffset(lines[line], q.Position.Character)
			if ok {
				symbol = index.Symbol(path, line, col)
			}
		}
	}
	switch method {
	case "textDocument/documentSymbol":
		return DocumentSymbols(view.analysis[uri], text)
	case "textDocument/hover":
		if symbol != nil {
			detail := symbol.Detail
			if symbol.Documentation != "" {
				detail = "```tetra\n" + detail + "\n```\n\n" + symbol.Documentation
			}
			return map[string]any{"contents": map[string]string{"kind": "markdown", "value": detail}}
		}
	case "textDocument/definition":
		if symbol != nil {
			return []map[string]any{view.location(symbol.Range)}
		}
	case "textDocument/references":
		locations := []map[string]any{}
		if symbol != nil {
			for _, ref := range index.References(symbol) {
				if ref != symbol.Range || q.Context.IncludeDeclaration {
					locations = append(locations, view.location(ref))
				}
			}
		}
		return locations
	case "textDocument/rename":
		if index.CanRename(symbol, q.NewName) {
			changes := map[string][]map[string]any{}
			for _, r := range index.References(symbol) {
				uri := view.pathURI(r.Path)
				changes[uri] = append(changes[uri], map[string]any{
					"range": view.rangeJSON(r), "newText": q.NewName,
				})
			}
			return map[string]any{"changes": changes}
		}
	case "textDocument/completion":
		items := []map[string]any{}
		for _, candidate := range index.Completion(path, line, col) {
			items = append(items, map[string]any{
				"label": candidate.Name, "detail": candidate.Detail, "kind": lspCompletionKind(candidate.Kind),
			})
		}
		return items
	case "textDocument/inlayHint":
		return view.inlayHints(path, q.Range)
	case "textDocument/codeAction":
		return view.quickFixes(path, uri, text, q.Context.Diagnostics)
	}
	return nil
}

func (view *lspWorkspaceView) location(r compiler.LSPEditorRange) map[string]any {
	return map[string]any{"uri": view.pathURI(r.Path), "range": view.rangeJSON(r)}
}

func (view *lspWorkspaceView) rangeJSON(r compiler.LSPEditorRange) map[string]any {
	return ByteRangeToUTF16Range(TextLines(view.index.Text(r.Path)), r.Line, r.Start, r.End)
}

func (view *lspWorkspaceView) inlayHints(path string, requested Range) []map[string]any {
	items := []map[string]any{}
	lines := TextLines(view.index.Text(path))
	for _, hint := range view.index.Hints(path, requested.Start.Line, requested.End.Line) {
		r := hint.Range
		col := r.Start
		if hint.Kind == 1 {
			col = r.End
		}
		col = ByteOffsetToUTF16Character(lines[r.Line], col)
		if r.Line == requested.Start.Line && col < requested.Start.Character ||
			r.Line == requested.End.Line && col > requested.End.Character {
			continue
		}
		items = append(items, map[string]any{
			"position": map[string]int{"line": r.Line, "character": col},
			"label":    hint.Label, "kind": hint.Kind, "paddingRight": hint.Kind == 2,
		})
	}
	return items
}

var lspUnknownSymbol = regexp.MustCompile(`^unknown (?:identifier|function symbol) '([^'.]+)'`)
var lspImmutableBinding = regexp.MustCompile(`^cannot assign to (?:val|const) '([^']+)'`)

func (view *lspWorkspaceView) quickFixes(
	path, uri, text string, reported []lspCodeActionDiagnostic,
) []map[string]any {
	diagnostics := view.analysis[uri].Diagnostics
	fixes := lspCheckedQuickFixes(text, uri, reported, diagnostics, view.capsules[path])
	if len(reported) == 0 {
		reported = lspCodeActionDiagnosticsFromCompiler(diagnostics)
	}
	fixes = append(fixes, lspCodeActions(text, uri, reported, diagnostics)...)
	lines := TextLines(text)
	for _, diag := range reported {
		if match := lspUnknownSymbol.FindStringSubmatch(diag.Message); len(match) == 2 {
			for _, module := range view.index.ImportChoices(path, match[1]) {
				line := lspImportLine(lines)
				fix := "import " + module + ".{" + match[1] + "}\n"
				fixes = append(fixes, lspQuickFix(uri, "Import "+match[1]+" from "+module,
					ByteRangeToUTF16Range(lines, line, 0, 0), fix))
			}
		}
		if match := lspImmutableBinding.FindStringSubmatch(diag.Message); len(match) == 2 {
			fixes = append(fixes, view.mutableFix(uri, path, lines, diag.Range.Start, match[1])...)
		}
	}
	return fixes
}

func (view *lspWorkspaceView) mutableFix(
	uri, path string, lines []string, position Position, name string,
) []map[string]any {
	if position.Line < 0 || position.Line >= len(lines) {
		return nil
	}
	col, ok := UTF16CharacterToByteOffset(lines[position.Line], position.Character)
	if !ok {
		return nil
	}
	s := view.index.Symbol(path, position.Line, col)
	if s == nil || s.ReadOnly || s.Range.Path != path || s.Name != name {
		return nil
	}
	line := lines[s.Range.Line]
	for _, token := range []string{"let", "val", "const"} {
		i := strings.LastIndex(line[:s.Range.Start], token+" ")
		if i >= 0 && strings.TrimSpace(line[i+len(token):s.Range.Start]) == "" {
			return []map[string]any{lspQuickFix(uri, "Make "+name+" mutable",
				ByteRangeToUTF16Range(lines, s.Range.Line, i, i+len(token)), "var")}
		}
	}
	return nil
}

func lspImportLine(lines []string) int {
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "module ") && i+1 < len(lines) {
			return i + 1
		}
	}
	return 0
}

func lspQuickFix(uri, title string, position map[string]any, value string) map[string]any {
	return map[string]any{
		"title": title, "kind": "quickfix",
		"edit": map[string]any{"changes": map[string][]map[string]any{
			uri: {{"range": position, "newText": value}},
		}},
	}
}

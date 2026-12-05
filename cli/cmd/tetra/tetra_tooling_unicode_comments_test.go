package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"

	"tetra_language/compiler"
)

func TestLSPStdioNavigationUsesUTF16AfterUnicodeText(t *testing.T) {
	t.Parallel()
	const uri = "file:///unicode.tetra"
	const source = `const answer: Int = 42

func choose(label: String, value: Int) -> Int:
    return value

func main() -> Int:
    return choose("Привіт 😀 // answer", answer) // answer stays in this comment
`
	position := toolingLSPPositionParams(uri, 6, 43)
	withDeclaration := toolingLSPPositionParams(uri, 6, 43)
	withDeclaration["context"] = map[string]any{"includeDeclaration": true}
	withoutDeclaration := toolingLSPPositionParams(uri, 6, 43)
	withoutDeclaration["context"] = map[string]any{"includeDeclaration": false}
	rename := toolingLSPPositionParams(uri, 6, 43)
	rename["newName"] = "resultValue"
	messages := toolingRunLSPSession(t,
		toolingLSPOpenDocument(uri, source),
		toolingLSPOpenDocument("file:///other.tetra", "const answer: Int = 7\n"),
		toolingLSPMessage(1, "textDocument/definition", position),
		toolingLSPMessage(2, "textDocument/references", withDeclaration),
		toolingLSPMessage(3, "textDocument/references", withoutDeclaration),
		toolingLSPMessage(4, "textDocument/rename", rename),
		toolingLSPMessage(5, "textDocument/definition", toolingLSPPositionParams(uri, 6, 34)),
		toolingLSPMessage(6, "textDocument/definition", toolingLSPPositionParams(uri, 6, 27)),
	)
	toolingAssertPublishedDiagnostics(t, messages, uri, 0)
	declaration := toolingLSPLocation{URI: uri, Range: toolingLSPRange{
		Start: toolingLSPPosition{Line: 0, Character: 6},
		End:   toolingLSPPosition{Line: 0, Character: 12},
	}}
	usage := toolingLSPLocation{URI: uri, Range: toolingLSPRange{
		Start: toolingLSPPosition{Line: 6, Character: 41},
		End:   toolingLSPPosition{Line: 6, Character: 47},
	}}
	for _, request := range []struct {
		id   int
		want []toolingLSPLocation
	}{
		{id: 1, want: []toolingLSPLocation{declaration}},
		{id: 2, want: []toolingLSPLocation{declaration, usage}},
		{id: 3, want: []toolingLSPLocation{usage}},
	} {
		var got []toolingLSPLocation
		toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, request.id), &got)
		if !reflect.DeepEqual(got, request.want) {
			t.Fatalf("request %d locations = %#v, want %#v", request.id, got, request.want)
		}
	}
	assertLSPTestResultNil(t, lspTestMessageByID(t, messages, 5), 5)
	assertLSPTestResultNil(t, lspTestMessageByID(t, messages, 6), 6)

	var workspaceEdit struct {
		Changes map[string][]toolingLSPTextEdit `json:"changes"`
	}
	toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 4), &workspaceEdit)
	wantEdits := []toolingLSPTextEdit{
		{Range: declaration.Range, NewText: "resultValue"},
		{Range: usage.Range, NewText: "resultValue"},
	}
	if len(workspaceEdit.Changes) != 1 || !reflect.DeepEqual(workspaceEdit.Changes[uri], wantEdits) {
		t.Fatalf(
			"rename changes = %#v, want edits only for %s: %#v",
			workspaceEdit.Changes, uri, wantEdits,
		)
	}
	renamed := toolingApplyLSPTextEdits(t, source, workspaceEdit.Changes[uri])
	wantRenamed := strings.NewReplacer(
		"const answer:", "const resultValue:",
		", answer)", ", resultValue)",
	).Replace(source)
	if renamed != wantRenamed {
		t.Fatalf(
			"rename changed Unicode text, string, or comment:\ngot:\n%s\nwant:\n%s",
			renamed, wantRenamed,
		)
	}
	if analysis := compiler.AnalyzeLSPSource([]byte(renamed), uri); len(analysis.Diagnostics) != 0 {
		t.Fatalf("renamed source diagnostics = %#v", analysis.Diagnostics)
	}
}

func TestLSPStdioDiagnosticsUseUTF16AfterUnicodeText(t *testing.T) {
	t.Parallel()
	const uri = "file:///unicode-diagnostic.tetra"
	const valid = "func greeting() -> String:\n    return \"Привіт 😀\"\n"
	const invalid = "func greeting() -> String:\n    return \"Привіт 😀\" $\n"
	messages := toolingRunLSPSession(t,
		toolingLSPOpenDocument(uri, valid),
		toolingLSPMessage(nil, "textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": 2},
			"contentChanges": []any{map[string]any{"text": invalid}},
		}),
		toolingLSPMessage(nil, "textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": 3},
			"contentChanges": []any{map[string]any{"text": valid}},
		}),
	)
	publications := toolingPublishedDiagnostics(t, messages, uri)
	if len(publications) != 3 || len(publications[0]) != 0 ||
		len(publications[1]) != 1 || len(publications[2]) != 0 {
		t.Fatalf("open/change/fix diagnostics = %#v, want empty, one error, empty", publications)
	}
	diagnostic := publications[1][0]
	wantRange := toolingLSPRange{
		Start: toolingLSPPosition{Line: 1, Character: 23},
		End:   toolingLSPPosition{Line: 1, Character: 24},
	}
	if diagnostic.Code != compiler.DiagnosticCodeParse || diagnostic.Range != wantRange ||
		diagnostic.Severity != 1 || diagnostic.Source != "tetra" ||
		!strings.Contains(diagnostic.Message, "unexpected character: '$'") {
		t.Fatalf("Unicode diagnostic = %#v, want parse error at %#v", diagnostic, wantRange)
	}
}

func TestLSPStdioExpectDiagnosticUsesOriginalIndentedColumn(t *testing.T) {
	t.Parallel()
	const uri = "file:///expect-position.tetra"
	const source = "test \"Привіт 😀\":\r\n    expect @\r\n"
	messages := toolingRunLSPSession(t, toolingLSPOpenDocument(uri, source))
	publications := toolingPublishedDiagnostics(t, messages, uri)
	if len(publications) != 1 || len(publications[0]) != 1 {
		t.Fatalf("expect diagnostics = %#v, want one error", publications)
	}
	diagnostic := publications[0][0]
	wantRange := toolingLSPRange{
		Start: toolingLSPPosition{Line: 1, Character: 11},
		End:   toolingLSPPosition{Line: 1, Character: 12},
	}
	if diagnostic.Code != compiler.DiagnosticCodeParse || diagnostic.Range != wantRange {
		t.Fatalf("expect diagnostic = %#v, want range %#v", diagnostic, wantRange)
	}
}

func TestLSPStdioDocumentSymbolsUseUTF16AfterUnicodeBlockComment(t *testing.T) {
	t.Parallel()
	const uri = "file:///unicode-symbol.tetra"
	const source = `const /* Привіт 😀 answer */ answer: Int = 42
const /* Привіт 😀 c */ c: Int = 7

func f() -> Int:
    return answer + c
`
	messages := toolingRunLSPSession(t,
		toolingLSPOpenDocument(uri, source),
		toolingLSPMessage(1, "textDocument/documentSymbol", map[string]any{
			"textDocument": map[string]any{"uri": uri},
		}),
	)
	toolingAssertPublishedDiagnostics(t, messages, uri, 0)
	var symbols []struct {
		Name           string          `json:"name"`
		Range          toolingLSPRange `json:"range"`
		SelectionRange toolingLSPRange `json:"selectionRange"`
	}
	toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 1), &symbols)
	wantRanges := map[string]toolingLSPRange{
		"answer": {
			Start: toolingLSPPosition{Line: 0, Character: 29},
			End:   toolingLSPPosition{Line: 0, Character: 35},
		},
		"c": {
			Start: toolingLSPPosition{Line: 1, Character: 24},
			End:   toolingLSPPosition{Line: 1, Character: 25},
		},
		"f": {
			Start: toolingLSPPosition{Line: 3, Character: 5},
			End:   toolingLSPPosition{Line: 3, Character: 6},
		},
	}
	if len(symbols) != len(wantRanges) {
		t.Fatalf("document symbols = %#v, want %#v", symbols, wantRanges)
	}
	for _, symbol := range symbols {
		wantRange, ok := wantRanges[symbol.Name]
		if !ok || symbol.Range != wantRange || symbol.SelectionRange != wantRange {
			t.Fatalf(
				"document symbol = %#v, want both ranges on its code identifier: %#v",
				symbol, wantRange,
			)
		}
		delete(wantRanges, symbol.Name)
	}
	if len(wantRanges) != 0 {
		t.Fatalf("document symbols missing: %#v", wantRanges)
	}
}

func TestLSPStdioReferencesAndRenameSkipMultilineBlockComments(t *testing.T) {
	t.Parallel()
	const uri = "file:///block-comments.tetra"
	const source = `const answer: Int = 42

func main() -> Int:
    /* answer in a multiline comment:
       Привіт 😀 answer
       answer */
    return answer /* Привіт 😀 answer */ + answer
`
	references := toolingLSPPositionParams(uri, 6, 13)
	references["context"] = map[string]any{"includeDeclaration": true}
	rename := toolingLSPPositionParams(uri, 6, 13)
	rename["newName"] = "resultValue"
	messages := toolingRunLSPSession(t,
		toolingLSPOpenDocument(uri, source),
		toolingLSPMessage(1, "textDocument/references", references),
		toolingLSPMessage(2, "textDocument/rename", rename),
		toolingLSPMessage(3, "textDocument/definition", toolingLSPPositionParams(uri, 4, 18)),
	)
	toolingAssertPublishedDiagnostics(t, messages, uri, 0)
	wantLocations := []toolingLSPLocation{
		{URI: uri, Range: toolingLSPRange{
			Start: toolingLSPPosition{Line: 0, Character: 6},
			End:   toolingLSPPosition{Line: 0, Character: 12},
		}},
		{URI: uri, Range: toolingLSPRange{
			Start: toolingLSPPosition{Line: 6, Character: 11},
			End:   toolingLSPPosition{Line: 6, Character: 17},
		}},
		{URI: uri, Range: toolingLSPRange{
			Start: toolingLSPPosition{Line: 6, Character: 43},
			End:   toolingLSPPosition{Line: 6, Character: 49},
		}},
	}
	var locations []toolingLSPLocation
	toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 1), &locations)
	if !reflect.DeepEqual(locations, wantLocations) {
		t.Fatalf("block comment references = %#v, want %#v", locations, wantLocations)
	}
	assertLSPTestResultNil(t, lspTestMessageByID(t, messages, 3), 3)
	var workspaceEdit struct {
		Changes map[string][]toolingLSPTextEdit `json:"changes"`
	}
	toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 2), &workspaceEdit)
	wantEdits := make([]toolingLSPTextEdit, len(wantLocations))
	for index, location := range wantLocations {
		wantEdits[index] = toolingLSPTextEdit{Range: location.Range, NewText: "resultValue"}
	}
	if len(workspaceEdit.Changes) != 1 || !reflect.DeepEqual(workspaceEdit.Changes[uri], wantEdits) {
		t.Fatalf("block comment rename edits = %#v, want %#v", workspaceEdit.Changes, wantEdits)
	}
	renamed := toolingApplyLSPTextEdits(t, source, workspaceEdit.Changes[uri])
	wantRenamed := strings.NewReplacer(
		"const answer:", "const resultValue:",
		"return answer", "return resultValue",
		"+ answer", "+ resultValue",
	).Replace(source)
	if renamed != wantRenamed {
		t.Fatalf("rename changed block comments:\ngot:\n%s\nwant:\n%s", renamed, wantRenamed)
	}
	if analysis := compiler.AnalyzeLSPSource([]byte(renamed), uri); len(analysis.Diagnostics) != 0 {
		t.Fatalf("renamed block-comment source diagnostics = %#v", analysis.Diagnostics)
	}
}

func TestLSPStdioMissingUsesQuickFixIgnoresColonInUnicodeComment(t *testing.T) {
	t.Parallel()
	const uri = "file:///comment-quickfix.tetra"
	const body = "\n    print(\"Привіт 😀\")\n    return 0\n"
	for _, test := range []struct {
		name       string
		function   string
		header     string
		fixed      string
		position   toolingLSPPosition
		insertText string
	}{
		{
			name:       "function_header",
			function:   "main",
			header:     "func main() -> Int: // примітка 😀: keep this colon",
			fixed:      "func main() -> Int uses io: // примітка 😀: keep this colon",
			position:   toolingLSPPosition{Line: 0, Character: 18},
			insertText: " uses io",
		},
		{
			name:       "inline_uses_header",
			function:   "main",
			header:     "func main() -> Int uses mem: // примітка 😀: keep this colon",
			fixed:      "func main() -> Int uses mem, io: // примітка 😀: keep this colon",
			position:   toolingLSPPosition{Line: 0, Character: 27},
			insertText: ", io",
		},
		{
			name:     "split_uses_header",
			function: "worker",
			header: "func worker(value: Int) -> Int // примітка 😀: this is not a block colon\n" +
				"uses mem: // інша примітка 😀: keep this colon",
			fixed: "func worker(value: Int) -> Int // примітка 😀: this is not a block colon\n" +
				"uses mem, io: // інша примітка 😀: keep this colon",
			position:   toolingLSPPosition{Line: 1, Character: 8},
			insertText: ", io",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := test.header + body
			request := toolingLSPMessage(1, "textDocument/codeAction", map[string]any{
				"textDocument": map[string]any{"uri": uri},
				"range":        toolingLSPRange{},
				"context":      map[string]any{"diagnostics": []any{}},
			})
			messages := toolingRunLSPSession(t, toolingLSPOpenDocument(uri, source), request)
			publications := toolingPublishedDiagnostics(t, messages, uri)
			if len(publications) != 1 || len(publications[0]) != 1 ||
				publications[0][0].Code != compiler.DiagnosticCodeSafetyEffect {
				t.Fatalf("missing-uses diagnostic = %#v", publications)
			}
			var actions []struct {
				Title string `json:"title"`
				Kind  string `json:"kind"`
				Edit  struct {
					Changes map[string][]toolingLSPTextEdit `json:"changes"`
				} `json:"edit"`
			}
			toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 1), &actions)
			if len(actions) != 1 || actions[0].Title != "Add uses io to function "+test.function ||
				actions[0].Kind != "quickfix" || len(actions[0].Edit.Changes) != 1 {
				t.Fatalf("missing-uses actions = %#v", actions)
			}
			edits := actions[0].Edit.Changes[uri]
			wantEdits := []toolingLSPTextEdit{{
				Range:   toolingLSPRange{Start: test.position, End: test.position},
				NewText: test.insertText,
			}}
			if !reflect.DeepEqual(edits, wantEdits) {
				t.Fatalf("quickfix edits = %#v, want %#v", edits, wantEdits)
			}
			fixed := toolingApplyLSPTextEdits(t, source, edits)
			if want := test.fixed + body; fixed != want {
				t.Fatalf("quickfix changed trailing comment:\ngot:\n%s\nwant:\n%s", fixed, want)
			}
			messages = toolingRunLSPSession(t, toolingLSPOpenDocument(uri, fixed), request)
			toolingAssertPublishedDiagnostics(t, messages, uri, 0)
			toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 1), &actions)
			if len(actions) != 0 {
				t.Fatalf("fixed source still has quickfixes: %#v", actions)
			}
		})
	}
}

func TestLSPStdioFormattingUsesUTF16EndAndPreservesComments(t *testing.T) {
	t.Parallel()
	const uri = "file:///unicode-format.tetra"
	const source = "func greeting() -> String: // заголовок\n" +
		"  return \"Привіт 😀 // literal\" // коментар 😀"
	for _, newline := range []struct {
		name  string
		value string
	}{
		{name: "LF", value: "\n"},
		{name: "CRLF", value: "\r\n"},
	} {
		t.Run(newline.name, func(t *testing.T) {
			text := strings.ReplaceAll(source, "\n", newline.value)
			request := toolingLSPMessage(1, "textDocument/formatting", map[string]any{
				"textDocument": map[string]any{"uri": uri},
				"options":      map[string]any{"tabSize": 4, "insertSpaces": true},
			})
			messages := toolingRunLSPSession(t, toolingLSPOpenDocument(uri, text), request)
			toolingAssertPublishedDiagnostics(t, messages, uri, 0)
			var edits []toolingLSPTextEdit
			toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 1), &edits)
			wantRange := toolingLSPRange{
				Start: toolingLSPPosition{},
				End:   toolingLSPPosition{Line: 1, Character: 46},
			}
			if len(edits) != 1 || edits[0].Range != wantRange {
				t.Fatalf("full-document edit = %#v, want range %#v", edits, wantRange)
			}
			formatted := toolingApplyLSPTextEdits(t, text, edits)
			want := "func greeting() -> String: // заголовок\n" +
				"    return \"Привіт 😀 // literal\" // коментар 😀\n"
			if formatted != want {
				t.Fatalf("formatted source:\n%s\nwant:\n%s", formatted, want)
			}
			gotAST := toolingSemanticAST(t, formatted, uri)
			wantAST := toolingSemanticAST(t, text, uri)
			if gotAST != wantAST {
				t.Fatalf("LSP formatting changed semantic AST:\ngot: %s\nwant: %s", gotAST, wantAST)
			}
			messages = toolingRunLSPSession(t, toolingLSPOpenDocument(uri, formatted), request)
			toolingAssertPublishedDiagnostics(t, messages, uri, 0)
			toolingDecodeLSPResult(t, lspTestMessageByID(t, messages, 1), &edits)
			if len(edits) != 0 {
				t.Fatalf("second formatting returned edits: %#v", edits)
			}
		})
	}
}

func TestFmtCommandPreservesInlineCommentsAndMeaning(t *testing.T) {
	t.Parallel()
	const source = `func greeting()->String: // заголовок 😀
  return "Привіт 😀 \"//\" https://example.test/a//b /* literal */" // результат 😀

func worker()->Int
uses mem, io: // effects stay with worker
  return 42 // число
`
	path := filepath.Join(t.TempDir(), "comments.t4")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	wantSemanticAST := toolingSemanticAST(t, source, path)
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"fmt", "--diagnostics=json", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("fmt exit code = %d, stderr=%q", code, stderr.String())
	}
	formatted := stdout.String()
	for _, want := range []string{
		"func greeting() -> String: // заголовок 😀\n",
		`    return "Привіт 😀 \"//\" https://example.test/a//b /* literal */" // результат 😀`,
		"uses io, mem: // effects stay with worker\n",
		"    return 42 // число\n",
	} {
		if !strings.Contains(formatted, want) {
			t.Fatalf("formatted source missing %q:\n%s", want, formatted)
		}
	}
	if got := toolingSemanticAST(t, formatted, path); got != wantSemanticAST {
		t.Fatalf("CLI formatting changed semantic AST:\ngot: %s\nwant: %s", got, wantSemanticAST)
	}
	if original, err := os.ReadFile(path); err != nil || string(original) != source {
		t.Fatalf("stdout formatting changed source file: data=%q error=%v", original, err)
	}
	for pass := 1; pass <= 2; pass++ {
		stdout.Reset()
		stderr.Reset()
		if code := runCLI([]string{"fmt", "--write", path}, &stdout, &stderr); code != 0 {
			t.Fatalf("fmt --write pass %d exit code = %d, stderr=%q", pass, code, stderr.String())
		}
		written, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(written) != formatted {
			t.Fatalf("fmt --write pass %d differs from stdout formatting:\n%s", pass, written)
		}
	}
	stdout.Reset()
	stderr.Reset()
	code := runCLI([]string{"fmt", "--check", "--diagnostics=json", path}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("fmt --check after repeated writes exit code = %d, stderr=%q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("successful fmt --check returned diagnostics: %q", stderr.String())
	}
}

type toolingLSPPosition struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type toolingLSPRange struct {
	Start toolingLSPPosition `json:"start"`
	End   toolingLSPPosition `json:"end"`
}

type toolingLSPLocation struct {
	URI   string          `json:"uri"`
	Range toolingLSPRange `json:"range"`
}

type toolingLSPTextEdit struct {
	Range   toolingLSPRange `json:"range"`
	NewText string          `json:"newText"`
}

type toolingLSPDiagnostic struct {
	Range    toolingLSPRange `json:"range"`
	Severity int             `json:"severity"`
	Code     string          `json:"code"`
	Source   string          `json:"source"`
	Message  string          `json:"message"`
}

func toolingLSPMessage(id any, method string, params any) map[string]any {
	message := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id != nil {
		message["id"] = id
	}
	return message
}

func toolingLSPOpenDocument(uri string, text string) map[string]any {
	return toolingLSPMessage(nil, "textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{
			"uri": uri, "languageId": "tetra", "version": 1, "text": text,
		},
	})
}

func toolingLSPPositionParams(uri string, line int, character int) map[string]any {
	return map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     toolingLSPPosition{Line: line, Character: character},
	}
}

func toolingRunLSPSession(t *testing.T, requests ...map[string]any) []map[string]any {
	t.Helper()
	var input, stdout, stderr bytes.Buffer
	messages := []map[string]any{toolingLSPMessage(1000, "initialize", map[string]any{})}
	messages = append(messages, requests...)
	messages = append(messages,
		toolingLSPMessage(1001, "shutdown", map[string]any{}),
		toolingLSPMessage(nil, "exit", map[string]any{}),
	)
	for _, message := range messages {
		body, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		writeLSPTestMessage(t, &input, string(body))
	}
	if code := runLSPStdio(&input, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf(
			"LSP session exit code = %d, stderr=%q, stdout=%q",
			code, stderr.String(), stdout.String(),
		)
	}
	responses := readLSPTestMessages(t, stdout.String())
	var initialize struct {
		Capabilities struct {
			PositionEncoding string `json:"positionEncoding"`
		} `json:"capabilities"`
	}
	toolingDecodeLSPResult(t, lspTestMessageByID(t, responses, 1000), &initialize)
	if initialize.Capabilities.PositionEncoding != "utf-16" {
		t.Fatalf(
			"initialize position encoding = %q, want utf-16",
			initialize.Capabilities.PositionEncoding,
		)
	}
	return responses
}

func toolingDecodeLSPResult(t *testing.T, response map[string]any, result any) {
	t.Helper()
	if _, ok := response["error"]; ok {
		t.Fatalf("unexpected LSP error: %#v", response)
	}
	value, ok := response["result"]
	if !ok {
		t.Fatalf("missing LSP result: %#v", response)
	}
	toolingDecodeJSON(t, value, result)
}

func toolingDecodeJSON(t *testing.T, value any, result any) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, result); err != nil {
		t.Fatalf("decode %s: %v", encoded, err)
	}
}

func toolingPublishedDiagnostics(
	t *testing.T,
	messages []map[string]any,
	uri string,
) [][]toolingLSPDiagnostic {
	t.Helper()
	var publications [][]toolingLSPDiagnostic
	for _, message := range messages {
		if message["method"] != "textDocument/publishDiagnostics" {
			continue
		}
		var params struct {
			URI         string                 `json:"uri"`
			Diagnostics []toolingLSPDiagnostic `json:"diagnostics"`
		}
		toolingDecodeJSON(t, message["params"], &params)
		if params.URI == uri {
			publications = append(publications, params.Diagnostics)
		}
	}
	return publications
}

func toolingAssertPublishedDiagnostics(
	t *testing.T,
	messages []map[string]any,
	uri string,
	want int,
) {
	t.Helper()
	publications := toolingPublishedDiagnostics(t, messages, uri)
	if len(publications) != 1 || len(publications[0]) != want {
		t.Fatalf(
			"diagnostic publications for %s = %#v, want one with %d diagnostics",
			uri, publications, want,
		)
	}
}

func toolingApplyLSPTextEdits(t *testing.T, text string, edits []toolingLSPTextEdit) string {
	t.Helper()
	ordered := append([]toolingLSPTextEdit(nil), edits...)
	sort.Slice(ordered, func(i, j int) bool {
		left, right := ordered[i].Range.Start, ordered[j].Range.Start
		return left.Line > right.Line || left.Line == right.Line && left.Character > right.Character
	})
	for _, edit := range ordered {
		start := toolingUTF16PositionOffset(t, text, edit.Range.Start)
		end := toolingUTF16PositionOffset(t, text, edit.Range.End)
		if start > end {
			t.Fatalf("reversed edit range: %#v", edit)
		}
		text = text[:start] + edit.NewText + text[end:]
	}
	return text
}

// Use the standard library as the client-side UTF-16 oracle, not LSP helpers.
func toolingUTF16PositionOffset(t *testing.T, text string, position toolingLSPPosition) int {
	t.Helper()
	lines := strings.Split(text, "\n")
	if position.Line < 0 || position.Line >= len(lines) || position.Character < 0 {
		t.Fatalf("position outside document: %#v", position)
	}
	start := 0
	for _, line := range lines[:position.Line] {
		start += len(line) + 1
	}
	line := strings.TrimSuffix(lines[position.Line], "\r")
	characters := 0
	for offset, r := range line {
		if characters == position.Character {
			return start + offset
		}
		characters += utf16.RuneLen(r)
	}
	if characters == position.Character {
		return start + len(line)
	}
	t.Fatalf("position is outside line or inside surrogate pair: %#v", position)
	return 0
}

func toolingSemanticAST(t *testing.T, source string, path string) string {
	t.Helper()
	file, err := compiler.ParseFile([]byte(source), path)
	if err != nil {
		t.Fatalf("parse source for semantic comparison: %v\n%s", err, source)
	}
	var value any
	toolingDecodeJSON(t, file, &value)
	encoded, err := json.Marshal(toolingWithoutSourcePositions(value))
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func toolingWithoutSourcePositions(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			switch key {
			case "At", "Pos", "Src", "InterfaceHash":
				delete(value, key)
			case "Uses":
				if effects, ok := child.([]any); ok {
					sort.Slice(effects, func(i, j int) bool { return effects[i].(string) < effects[j].(string) })
				}
			default:
				value[key] = toolingWithoutSourcePositions(child)
			}
		}
	case []any:
		for index, child := range value {
			value[index] = toolingWithoutSourcePositions(child)
		}
	}
	return value
}

package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestMaskSourceComments(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		masked   string
		comments []string
		blocks   []bool
	}{
		{name: "none", source: "func main() -> Int = 42\n", masked: "func main() -> Int = 42\n"},
		{
			name: "line endings", source: "x // Привіт 🌍\r\ny // next\n// eof",
			masked:   "x " + strings.Repeat(" ", len("// Привіт 🌍")) + "\r\ny        \n      ",
			comments: []string{"// Привіт 🌍", "// next", "// eof"}, blocks: []bool{false, false, false},
		},
		{
			name: "multiline block", source: "x/* Привіт\r\n🌍 */+1\n",
			masked: "x" + strings.Repeat(" ", len("/* Привіт")) + "\r\n" +
				strings.Repeat(" ", len("🌍 */")) + "+1\n",
			comments: []string{"/* Привіт\r\n🌍 */"}, blocks: []bool{true},
		},
		{
			name: "escaped string markers", source: `"// /* \" */" /* real */ "\\" // tail`,
			masked:   `"// /* \" */"            "\\"        `,
			comments: []string{"/* real */", "// tail"}, blocks: []bool{true, false},
		},
		{
			name: "non-nesting block", source: "/* outer /* inner */ still code",
			masked:   "                     still code",
			comments: []string{"/* outer /* inner */"}, blocks: []bool{true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := []byte(tt.source)
			masked, spans, err := MaskSourceComments(src, "comments.tetra")
			if err != nil || string(masked) != tt.masked {
				t.Fatalf("mask = %q, error = %v, want %q", masked, err, tt.masked)
			}
			if string(src) != tt.source || len(spans) != len(tt.comments) {
				t.Fatalf("source = %q, spans = %#v", src, spans)
			}
			for i, span := range spans {
				if span.Start < 0 || span.End > len(src) || span.Start >= span.End ||
					(i > 0 && span.Start < spans[i-1].End) ||
					string(src[span.Start:span.End]) != tt.comments[i] ||
					span.Block != tt.blocks[i] {
					t.Fatalf("span[%d] = %#v, want %q", i, span, tt.comments[i])
				}
			}
		})
	}
}

func TestMaskSourceCommentsDiagnostics(t *testing.T) {
	tests := []struct {
		name    string
		source  []byte
		line    int
		column  int
		message string
	}{
		{
			name: "unterminated", source: []byte("// Привіт 🌍\r\n    /* never closed\r\n"),
			line: 2, column: 5, message: "unterminated block comment",
		},
		{
			name: "UTF-8 inside comment", source: append([]byte("/* Привіт "), 0xff),
			line: 1, column: len("/* Привіт ") + 1, message: "invalid UTF-8 encoding",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := MaskSourceComments(tt.source, "comments.tetra")
			diagnostic, ok := DiagnosticForError(err)
			if !ok || diagnostic.File != "comments.tetra" || diagnostic.Line != tt.line ||
				diagnostic.Column != tt.column || diagnostic.Message != tt.message {
				t.Fatalf("diagnostic = %#v, error = %v", diagnostic, err)
			}
			file, diagnostics := ParseFileDiagnostics(tt.source, "comments.tetra")
			if file != nil || !reflect.DeepEqual(diagnostics, []Diagnostic{diagnostic}) {
				t.Fatalf("recovery hides a file-level lexical error: file=%#v diagnostics=%#v",
					file, diagnostics)
			}
			if _, err := ParseFile(tt.source, "comments.tetra"); err == nil {
				t.Fatal("strict parsing hides a file-level lexical error")
			}
		})
	}
}

func TestParseFlowComments(t *testing.T) {
	src := []byte("/* before\r\nclass NotADeclaration:\r\n    value: Int\r\n*/\r\n" +
		"module comments.main\r\nimport comments.math as math // import\r\n" +
		"enum Result: /* cases */\r\n    case ok(Int) // payload\r\n    case empty\r\n" +
		"func main() -> Int: // header\r\n" +
		"    let text: String = \"Привіт 🌍 // /* \\\" */\" // string\r\n" +
		"    /* body\r\nfunc NotABoundary() -> Int:\r\n    let value: = 1\r\n    */\r\n" +
		"    if true: /* nested */\r\n        return 40 /* arithmetic */ + 2\r\n    return 0\r\n")
	file, err := ParseFile(src, "comments.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if file.Module != "comments.main" || len(file.Imports) != 1 || len(file.Enums) != 1 ||
		len(file.Funcs) != 1 || len(file.Funcs[0].Body) != 3 || !bytes.Equal(file.Src, src) {
		t.Fatalf("commented Flow changed declarations or source: %#v", file)
	}
	recovered, diagnostics := ParseFileDiagnostics(src, "comments.tetra")
	if len(diagnostics) != 0 || !reflect.DeepEqual(file, recovered) {
		t.Fatalf("commented Flow differs during recovery: %#v", diagnostics)
	}
	tokens, err := collectTokens("/* block */ 42 // line\r\n")
	if err != nil || len(tokens) != 2 || tokens[0].typ != TokenNumber || tokens[0].pos.Col != 13 {
		t.Fatalf("lexer block-comment handling = %#v, %v", tokens, err)
	}
}

func TestParseFileDiagnosticsIgnoresCommentRecoveryBoundaries(t *testing.T) {
	src := []byte("func broken() -> Int: // header\n    /* ignored\n" +
		"func falseBoundary() -> Int:\nclass NotAFeature:\n    */\n    let value: = 1\n" +
		"func keep() -> Int: // safe\n    return 42\n")
	file, diagnostics := ParseFileDiagnostics(src, "boundaries.tetra")
	if len(diagnostics) != 1 || diagnostics[0].Line != 6 || diagnostics[0].Column != 16 ||
		file == nil || len(file.Funcs) != 1 || file.Funcs[0].Name != "keep" {
		t.Fatalf("comment text affected recovery: file=%#v diagnostics=%#v", file, diagnostics)
	}
}

func TestParseCommentOnlyInput(t *testing.T) {
	src := []byte("// Привіт 🌍\r\n/* func falseBoundary():\r\nclass NotAFeature:\r\n*/\r\n")
	file, diagnostics := ParseFileDiagnostics(src, "only_comments.tetra")
	if file == nil || len(diagnostics) != 0 || len(file.Funcs) != 0 || !bytes.Equal(file.Src, src) {
		t.Fatalf("comment-only input = %#v, %#v", file, diagnostics)
	}
}

func TestParseFlowBlockCommentPrefixes(t *testing.T) {
	header := "/* Привіт 🌍 */ func main() -> Int:"
	statement := "    /* body */ let value: Int = 42"
	src := []byte(header + "\r\n" + statement + "\r\n    /* nested */ if true:\r\n" +
		"        return value\r\n    return 0\r\n")
	file, err := ParseFile(src, "prefixes.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if len(file.Funcs) != 1 || file.Funcs[0].Pos.Col != strings.Index(header, "main")+1 ||
		file.Funcs[0].Body[0].Pos().Col != strings.Index(statement, "let")+1 {
		t.Fatalf("block prefixes changed original positions: %#v", file)
	}
	recovered, diagnostics := ParseFileDiagnostics(src, "prefixes.tetra")
	if len(diagnostics) != 0 || !reflect.DeepEqual(file, recovered) {
		t.Fatalf("block prefixes changed recovery: %#v", diagnostics)
	}
}

func TestParseFileDiagnosticsRecoversBlockCommentPrefixes(t *testing.T) {
	badBinding := "    /* Привіт 🌍 */ let value: = 1"
	planned := "/* prefix */ class Planned:"
	src := []byte("/* prefix */ func broken() -> Int:\n" + badBinding + "\n" + planned +
		"\n    value: Int\n/* prefix */ func keep() -> Int:\n    /* body */ return 42\n")
	file, diagnostics := ParseFileDiagnostics(src, "prefixes.tetra")
	if file == nil || len(file.Funcs) != 1 || file.Funcs[0].Name != "keep" || len(diagnostics) != 2 ||
		diagnostics[0].Line != 2 || diagnostics[0].Column != strings.Index(badBinding, "=")+1 ||
		diagnostics[1].Line != 3 || diagnostics[1].Column != strings.Index(planned, "class")+1 {
		t.Fatalf("block prefixes affected recovery or byte positions: file=%#v diagnostics=%#v",
			file, diagnostics)
	}
}

func FuzzSourceCommentMask(f *testing.F) {
	for _, seed := range []string{
		"", "/* closed */", "/* unterminated",
		"// Привіт 🌍\r\nfunc main() -> Int: // header\n    return 42\n",
		`"// /* \" */" /* real */ "\\" // tail`, "/* outer /* inner */ still code",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		if len(src) > 16*1024 {
			t.Skip()
		}
		original := bytes.Clone(src)
		masked, spans, err := MaskSourceComments(src, "fuzz.tetra")
		if !bytes.Equal(src, original) {
			t.Fatal("comment masking changed caller input")
		}
		if err != nil {
			if _, ok := DiagnosticForError(err); !ok {
				t.Fatalf("masking error has no structured diagnostic: %v", err)
			}
			return
		}
		if len(masked) != len(src) {
			t.Fatal("comment masking changed byte offsets")
		}
		cursor := 0
		for _, span := range spans {
			if span.Start < cursor || span.End <= span.Start || span.End > len(src) ||
				!bytes.Equal(src[cursor:span.Start], masked[cursor:span.Start]) {
				t.Fatalf("invalid comment span: %#v", span)
			}
			for idx := span.Start; idx < span.End; idx++ {
				want := byte(' ')
				if src[idx] == '\r' || src[idx] == '\n' {
					want = src[idx]
				}
				if masked[idx] != want {
					t.Fatalf("comment byte %d = %q, want %q", idx, masked[idx], want)
				}
			}
			cursor = span.End
		}
		if !bytes.Equal(src[cursor:], masked[cursor:]) {
			t.Fatal("comment masking changed bytes after the last comment")
		}
		again, _, repeatedErr := MaskSourceComments(masked, "fuzz.tetra")
		if repeatedErr != nil || !bytes.Equal(masked, again) {
			t.Fatalf("comment masking is not idempotent: %v", repeatedErr)
		}
	})
}

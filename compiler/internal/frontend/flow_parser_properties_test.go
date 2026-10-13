package frontend

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestParseFileDiagnosticsPreservesRawSource(t *testing.T) {
	for _, source := range []string{
		"func main() -> Int:\n    return 42\n",
		"// Привіт 🌍\r\nfunc main() -> Int:\r\n    return 42\r\n",
		"func broken() -> Int:\n    let value: = 1\nfunc keep() -> Int:\n    return 42\n",
		"class Planned:\r\n    value: Int\r\nfunc keep() -> Int:\r\n    return 42\r\n",
	} {
		t.Run(fmt.Sprintf("%x", source[:min(len(source), 16)]), func(t *testing.T) {
			src := []byte(source)
			file, _ := ParseFileDiagnostics(src, "raw.tetra")
			if file == nil {
				t.Fatal("expected a complete or recovered file")
			}
			if file.Path != "raw.tetra" || !bytes.Equal(file.Src, src) {
				t.Fatalf("file metadata = %q %q, want original source %q", file.Path, file.Src, src)
			}
			src[0] ^= 1
			if string(file.Src) != source {
				t.Fatal("AST source aliases the caller's input")
			}
		})
	}
}

func TestParseFileDiagnosticsKeepsDeclarationAfterMissingBody(t *testing.T) {
	for _, broken := range []string{
		"func broken() -> Int:\n",
		"func broken() -> Int:\n    if true:\n",
		"func broken() -> Int\nuses io:\n",
	} {
		t.Run(strings.TrimSpace(broken), func(t *testing.T) {
			src := []byte(broken + "func keep() -> Int:\n    return 42\n")
			file, diagnostics := ParseFileDiagnostics(src, "missing_body.tetra")
			if len(diagnostics) != 1 || diagnostics[0].Message != "expected indented block after ':'" {
				t.Fatalf("diagnostics = %#v, want one missing-block diagnostic", diagnostics)
			}
			if file == nil || len(file.Funcs) != 1 || file.Funcs[0].Name != "keep" {
				t.Fatalf("file = %#v, want the following valid declaration", file)
			}
		})
	}
}

func TestParseFileDiagnosticsRecoversMultilineFunctionClauses(t *testing.T) {
	src := []byte("@export(\"broken\")\nfunc broken() -> Int\nuses io\nnoalloc\n" +
		"budget(42):\n    let value: = 1\n\nfunc keep() -> Int:\n    return 42\n")
	file, diagnostics := ParseFileDiagnostics(src, "clauses.tetra")
	if len(diagnostics) != 1 || diagnostics[0].Line != 6 || diagnostics[0].Column != 16 {
		t.Fatalf("diagnostics = %#v, want the malformed binding at 6:16", diagnostics)
	}
	if file == nil || len(file.Funcs) != 1 || file.Funcs[0].Name != "keep" {
		t.Fatalf("file = %#v, want keep after removing the whole malformed declaration", file)
	}
}

func TestParseFileDiagnosticsCannotHideInvalidUTF8(t *testing.T) {
	src := append([]byte("class Planned:\r\n    // Привіт "), 0xff)
	src = append(src, []byte("\r\nfunc keep() -> Int:\r\n    return 42\r\n")...)
	file, diagnostics := ParseFileDiagnostics(src, "invalid_utf8.tetra")
	if file != nil || len(diagnostics) != 1 || diagnostics[0].Message != "invalid UTF-8 encoding" ||
		diagnostics[0].Line != 2 || diagnostics[0].Column != len("    // Привіт ")+1 {
		t.Fatalf("file = %#v, diagnostics = %#v, want the original invalid-byte location",
			file, diagnostics)
	}
}

func TestParseFileDiagnosticsOrdersIndependentErrors(t *testing.T) {
	src := []byte("func broken() -> Int:\n    let value: = 1\nclass Planned:\n" +
		"    value: Int\nfunc keep() -> Int:\n    return 42\n")
	file, diagnostics := ParseFileDiagnostics(src, "ordered.tetra")
	if file == nil || len(file.Funcs) != 1 || len(diagnostics) != 2 {
		t.Fatalf("file = %#v, diagnostics = %#v", file, diagnostics)
	}
	if diagnostics[0].Line != 2 || diagnostics[1].Line != 3 {
		t.Fatalf("diagnostics are not in source order: %#v", diagnostics)
	}
}

func TestParseFlowOriginalByteLocationsAfterDedent(t *testing.T) {
	for _, newline := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("%q", newline), func(t *testing.T) {
			header := "func /* Привіт 🌍 */ second() -> Int:"
			source := "func first() -> Int:\n    if true:\n        return 42\n    return 0\n" +
				header + "\n    return 7\n"
			source = strings.ReplaceAll(source, "\n", newline)
			file, err := ParseFile([]byte(source), "positions.tetra")
			if err != nil {
				t.Fatal(err)
			}
			if len(file.Funcs) != 2 {
				t.Fatalf("func count = %d, want 2", len(file.Funcs))
			}
			if file.Funcs[1].Pos.Line != 5 ||
				file.Funcs[1].Pos.Col != strings.Index(header, "second")+1 {
				t.Errorf("dedented function position = %#v, want original byte column %d",
					file.Funcs[1].Pos, strings.Index(header, "second")+1)
			}
			if position := file.Funcs[0].Body[1].Pos(); position.Line != 4 || position.Col != 5 {
				t.Errorf("dedented return position = %#v, want 4:5", position)
			}
			badHeader := "func /* Привіт 🌍 */ broken(value: ) -> Int:"
			badSource := "func first() -> Int:\n    return 42\n" + badHeader + "\n    return 0\n"
			badSource = strings.ReplaceAll(badSource, "\n", newline)
			_, err = ParseFile([]byte(badSource), "positions.tetra")
			diagnostic, ok := DiagnosticForError(err)
			if !ok || diagnostic.Line != 3 || diagnostic.Column != strings.Index(badHeader, ")")+1 {
				t.Fatalf("dedented diagnostic = %#v, want original byte column %d",
					diagnostic, strings.Index(badHeader, ")")+1)
			}
		})
	}
}

func TestParseFlowTruncatedHeaderEOFLocation(t *testing.T) {
	for _, source := range []string{
		"func unfinished(",
		"func /* Привіт 🌍 */ unfinished(",
		"func first() -> Int:\r\n    return 42\r\nfunc unfinished(",
	} {
		_, err := ParseFile([]byte(source), "truncated.tetra")
		diagnostic, ok := DiagnosticForError(err)
		lines := strings.Split(source, "\n")
		if !ok || diagnostic.Line != len(lines) || diagnostic.Column != len(lines[len(lines)-1])+1 {
			t.Fatalf("EOF diagnostic = %#v, want original EOF %d:%d",
				diagnostic, len(lines), len(lines[len(lines)-1])+1)
		}
	}
}

func TestParseFlowExpectOriginalByteLocations(t *testing.T) {
	for _, source := range []string{
		"test \"Привіт 🌍\":\n    expect @\n",
		"test \"Привіт 🌍\":\n    if true:\n        expect \"Привіт 🌍\" == @\n",
		"test \"Привіт 🌍\":\n    if true:\n        expect true\n    expect @\n",
	} {
		for _, newline := range []string{"\n", "\r\n"} {
			src := []byte(strings.ReplaceAll(source, "\n", newline))
			_, err := ParseFile(src, "expect.tetra")
			diagnostic, ok := DiagnosticForError(err)
			lines := strings.Split(source, "\n")
			line, column := 0, 0
			for idx, text := range lines {
				if at := strings.IndexByte(text, '@'); at >= 0 {
					line, column = idx+1, at+1
				}
			}
			if !ok || diagnostic.File != "expect.tetra" || diagnostic.Line != line ||
				diagnostic.Column != column || diagnostic.Message != "expected expression, got ?" {
				t.Fatalf("expect diagnostic = %#v, want original byte position %d:%d",
					diagnostic, line, column)
			}
			_, diagnostics := ParseFileDiagnostics(src, "expect.tetra")
			if !reflect.DeepEqual(diagnostics, []Diagnostic{diagnostic}) {
				t.Fatalf("expect recovery changed original byte position: %#v", diagnostics)
			}
		}
	}
}

func currentFlowParserSeeds() [][]byte {
	return [][]byte{
		[]byte("func answer() -> Int:\n    return 42\n"),
		[]byte("module app.main\nimport app.math as math\n" +
			"func main() -> Int:\n    return math.answer()\n"),
		[]byte("enum Result:\n    case ok(Int)\n    case empty\nfunc main() -> Int:\n" +
			"    let value: Result = Result.ok(42)\n    match value:\n" +
			"    case Result.ok(result):\n        return result\n" +
			"    case Result.empty:\n        return 0\n"),
		[]byte("func nested() -> Int:\n    var total: Int = 0\n    for i in 0..<4:\n" +
			"        if i == 2:\n            continue\n        total += i\n" +
			"    while total < 10:\n        total += 1\n    return total\n"),
		[]byte("test \"Привіт 🌍\":\r\n    expect 40 + 2 == 42\r\n"),
		[]byte("/* before */\nfunc main() -> Int: // header\n    return 40 /* inline */ + 2\n"),
		[]byte("func broken() -> Int: /* unterminated\n"),
		[]byte("func broken() -> Int:\n\treturn 0\nfunc keep() -> Int:\n    return 42\n"),
		[]byte("func broken() -> Int:\nfunc keep() -> Int:\n    return 42\n"),
		[]byte("func broken() -> Int:\n    return (\n"),
		[]byte("func first() -> Int:\n    let value: = 1\nfunc second() -> Int:\n" +
			"    return\nfunc keep() -> Int:\n    return 42\n"),
		[]byte("class Planned:\n    value: Int\nfunc keep() -> Int:\n    return 42\n"),
		{},
		{0xff, '\n'},
	}
}

func FuzzFlowFileDiagnostics(f *testing.F) {
	for _, seed := range currentFlowParserSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		// Recovery retries whole declarations. Keep fuzz work bounded per input.
		if len(data) > 16*1024 || bytes.Count(data, []byte{'\n'}) > 128 {
			t.Skip()
		}
		original := bytes.Clone(data)
		file, diagnostics := ParseFileDiagnostics(data, "fuzz.tetra")
		if !bytes.Equal(data, original) {
			t.Fatal("diagnostic parsing changed caller input")
		}
		again, repeated := ParseFileDiagnostics(data, "fuzz.tetra")
		if !reflect.DeepEqual(file, again) || !reflect.DeepEqual(diagnostics, repeated) {
			t.Fatal("diagnostic parsing is not deterministic")
		}
		if file != nil && (file.Path != "fuzz.tetra" || !bytes.Equal(file.Src, data)) {
			t.Fatalf("recovered file does not retain original source: %#v", file)
		}
		if len(diagnostics) == 0 {
			parsed, err := ParseFile(data, "fuzz.tetra")
			if err != nil || !reflect.DeepEqual(file, parsed) {
				t.Fatalf("diagnostic parsing disagrees with strict parsing: %v", err)
			}
		}
		for i, diagnostic := range diagnostics {
			if diagnostic.Code == "" || diagnostic.Severity != "error" || diagnostic.Message == "" {
				t.Fatalf("incomplete diagnostic: %#v", diagnostic)
			}
			if i > 0 && (diagnostic.Line < diagnostics[i-1].Line ||
				(diagnostic.Line == diagnostics[i-1].Line && diagnostic.Column < diagnostics[i-1].Column)) {
				t.Fatalf("diagnostics are not in source order: %#v", diagnostics)
			}
		}
	})
}

func FuzzFlowValidPrograms(f *testing.F) {
	f.Add(uint8(0), uint8(4), false, false)
	f.Add(uint8(8), uint8(2), true, true)
	f.Fuzz(func(t *testing.T, depth, spaces uint8, crlf, module bool) {
		indent := strings.Repeat(" ", int(spaces%8)+1)
		var source strings.Builder
		if module {
			source.WriteString("module fuzz.main\nimport fuzz.math as math\n")
		}
		source.WriteString("enum Result:\n" + indent + "case ok(Int)\n" + indent + "case empty\n")
		source.WriteString("func main() -> Int:\n" + indent + "let text: String = \"Привіт 🌍\"\n")
		for level := 1; level <= int(depth%8)+1; level++ {
			source.WriteString(strings.Repeat(indent, level) + "if true:\n")
		}
		source.WriteString(strings.Repeat(indent, int(depth%8)+2) + "return 42\n")
		source.WriteString(indent + "return 0\n")
		src := []byte(source.String())
		if crlf {
			src = bytes.ReplaceAll(src, []byte{'\n'}, []byte{'\r', '\n'})
		}
		file, err := ParseFile(src, "valid.tetra")
		if err != nil {
			t.Fatalf("valid generated Flow failed to parse: %v\n%s", err, src)
		}
		if len(file.Enums) != 1 || len(file.Enums[0].Cases) != 2 || len(file.Funcs) != 1 ||
			len(file.Funcs[0].Body) != 3 ||
			(module && (file.Module != "fuzz.main" || len(file.Imports) != 1)) {
			t.Fatalf("generated declarations changed shape: %#v", file)
		}
		moduleLines := 0
		if module {
			moduleLines = 2
		}
		if position := file.Funcs[0].Pos; position.Line != moduleLines+4 || position.Col != 6 {
			t.Fatalf("generated function position = %#v, want original name position", position)
		}
		if position := file.Funcs[0].Body[2].Pos(); position.Col != len(indent)+1 {
			t.Fatalf("generated dedented return position = %#v, want byte column %d",
				position, len(indent)+1)
		}
		recovered, diagnostics := ParseFileDiagnostics(src, "valid.tetra")
		if len(diagnostics) != 0 || !reflect.DeepEqual(file, recovered) {
			t.Fatalf("valid generated Flow disagrees across parse entry points: %#v", diagnostics)
		}
	})
}

func FuzzFlowIndependentErrors(f *testing.F) {
	for kind := uint8(0); kind < 7; kind++ {
		f.Add(kind, uint8(6)-kind, uint8(4), kind%2 == 0)
	}
	f.Fuzz(func(t *testing.T, first, second, spaces uint8, crlf bool) {
		indent := strings.Repeat(" ", int(spaces%8)+1)
		broken := func(name string, kind uint8) string {
			header := "/* Привіт 🌍 */ func " + name + "() -> Int"
			switch kind % 7 {
			case 0:
				return header + ":\n" + indent + "let value: = 1\n"
			case 1:
				return header + ":\n" + indent + "return\n"
			case 2:
				return header + ":\n"
			case 3:
				return header + ":\n\treturn 0\n"
			case 4:
				return "enum Broken" + name + ":\n" + indent + "case\n"
			case 5:
				return header + "\nuses io\nbudget(42):\n" + indent + "let value: = 1\n"
			default:
				return "/* prefix */ class Planned" + name + ":\n" + indent + "value: Int\n"
			}
		}
		keep := func(name string) string {
			return "func " + name + "() -> Int:\n" + indent + "return 42\n"
		}
		source := "module fuzz.recovery\nimport fuzz.math as math\n" + keep("keepFirst") +
			broken("first", first) + keep("keepMiddle") + broken("second", second) + keep("keepLast")
		if crlf {
			source = strings.ReplaceAll(source, "\n", "\r\n")
		}
		src := []byte(source)
		file, diagnostics := ParseFileDiagnostics(src, "errors.tetra")
		if file == nil || len(diagnostics) != 2 || file.Module != "fuzz.recovery" ||
			len(file.Imports) != 1 ||
			len(file.Funcs) != 3 || len(file.Enums) != 0 || !bytes.Equal(file.Src, src) {
			t.Fatalf("recovery lost valid declarations: file=%#v diagnostics=%#v\n%s",
				file, diagnostics, src)
		}
		for i, name := range []string{"keepFirst", "keepMiddle", "keepLast"} {
			if file.Funcs[i].Name != name || len(file.Funcs[i].Body) != 1 || file.Funcs[i].Pos.Col != 6 {
				t.Fatalf("recovered function[%d] = %#v, want %s at original byte column 6",
					i, file.Funcs[i], name)
			}
		}
		if diagnostics[0].Line > diagnostics[1].Line {
			t.Fatalf("independent errors are not in source order: %#v", diagnostics)
		}
		if _, err := ParseFile(src, "errors.tetra"); err == nil {
			t.Fatal("strict parser accepted deliberately malformed Flow")
		}
	})
}

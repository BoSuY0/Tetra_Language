package lsp

import (
	"math/big"
	"net/url"
	"regexp"
	"strings"

	"tetra_language/cli/internal/cmd/capsule"
	"tetra_language/compiler"
)

var whereRequirement = regexp.MustCompile(
	"^where contract for (.+) requires (?:\\[(-?[0-9]+), (-?[0-9]+)\\]|(-?[0-9]+)); " +
		"inferred (-?[0-9]+)$",
)
var decimalLiteral = regexp.MustCompile(
	"^(-?[0-9]+)((?:u|i)(?:8|16|32|64|size))?(?:[[:space:],):]|$)",
)
var consumeParameter = regexp.MustCompile(
	"^parameter '([^']+)' containing consent\\.token requires consume ownership$",
)

// A client can report old diagnostics or diagnostics from other tools. Never
// change a value, ownership, or a manifest based on that text alone.
func lspCheckedQuickFixes(
	text, uri string, reported []lspCodeActionDiagnostic, live []compiler.Diagnostic,
	doc CapsuleDocument,
) []map[string]any {
	fixes := []map[string]any{}
	lines := TextLines(text)
	for _, d := range live {
		line, col := d.Line-1, d.Column-1
		if line < 0 || line >= len(lines) || col < 0 || col > len(lines[line]) ||
			d.File != "" && d.File != lspPath(uri) && d.File != uri {
			continue
		}
		start := Position{line, ByteOffsetToUTF16Character(lines[line], col)}
		selected := len(reported) == 0
		for _, report := range reported {
			if report.Message == d.Message && report.Range.Start == start {
				selected = true
			}
		}
		if !selected {
			continue
		}
		switch {
		case whereRequirement.MatchString(d.Message):
			fix := literalBoundaryFix(uri, lines, line, col, d.Message)
			if fix != nil {
				fixes = append(fixes, fix)
			}
		case consumeParameter.MatchString(d.Message):
			name := consumeParameter.FindStringSubmatch(d.Message)[1]
			if fix := consumeFix(text, uri, name, lines, line, col); fix != nil {
				fixes = append(fixes, fix)
			}
		case d.Message == "free(island) is no longer accepted; use drop(island)" &&
			strings.HasPrefix(lines[line][col:], "free("):
			fixes = append(fixes, lspQuickFix(uri, "Use drop for this island",
				ByteRangeToUTF16Range(lines, line, col, col+4), "drop"))
		case d.Code == compiler.DiagnosticCodeSafetyEffect && doc.Path != "":
			if fix := permissionFix(doc, d.Message); fix != nil {
				fixes = append(fixes, fix)
			}
		}
	}
	return fixes
}

func literalBoundaryFix(uri string, lines []string, line, col int, message string) map[string]any {
	m := whereRequirement.FindStringSubmatch(message)
	value := decimalLiteral.FindStringSubmatch(lines[line][col:])
	if len(value) == 0 || value[1] != m[5] {
		return nil
	}
	bound := m[4]
	if bound == "" {
		got, _ := new(big.Int).SetString(m[5], 10)
		minimum, _ := new(big.Int).SetString(m[2], 10)
		if got.Cmp(minimum) < 0 {
			bound = m[2]
		} else {
			bound = m[3]
		}
	}
	title := "Set " + m[1] + " to " + bound + value[2]
	return lspQuickFix(uri, title, ByteRangeToUTF16Range(lines, line, col, col+len(m[5])), bound)
}

func consumeFix(text, uri, name string, lines []string, line, col int) map[string]any {
	file, err := compiler.ParseFile([]byte(text), lspPath(uri))
	if err != nil {
		return nil
	}
	for _, f := range file.Funcs {
		if f.Pos.Line != line+1 || f.Pos.Col != col+1 {
			continue
		}
		for _, p := range f.Params {
			if p.Name != name || p.Ownership != "" {
				continue
			}
			i, j := p.Type.At.Line-1, p.Type.At.Col-1
			if i < 0 || i >= len(lines) || j < 0 || j >= len(lines[i]) {
				return nil
			}
			return lspQuickFix(uri, "Consume parameter "+name,
				ByteRangeToUTF16Range(lines, i, j, j), "consume ")
		}
	}
	return nil
}

func permissionFix(doc CapsuleDocument, message string) map[string]any {
	id, request, ok := strings.Cut(message, ": missing Capsule permission ")
	if !ok || strings.HasPrefix(request, "ffi.") {
		return nil
	}
	grant, err := compiler.ScopedPermission(request)
	if err != nil {
		return nil
	}
	m, err := capsule.Parse(doc.Path, []byte(doc.Text))
	if err != nil || m.ID != id || capsule.Covers(m.Permissions, grant) {
		return nil
	}
	lines := TextLines(doc.Text)
	line, indent := -1, "    "
	for i, content := range lines {
		clean := strings.TrimSpace(content)
		if key, ok := capsule.SectionHeader(clean); ok && key == "allow" {
			line = i
			break
		}
		if strings.HasPrefix(clean, "id ") {
			indent = content[:len(content)-len(strings.TrimLeft(content, " \t"))]
		}
	}
	eol := "\n"
	if strings.Contains(doc.Text, "\r\n") {
		eol = "\r\n"
	}
	var insert string
	if line < 0 {
		line = len(lines) - 1
		insert = eol + indent + "allow:"
	} else {
		indent = lines[line][:len(lines[line])-len(strings.TrimLeft(lines[line], " \t"))]
	}
	insert += eol + indent + "    " + grant
	col := len(lines[line])
	uri := (&url.URL{Scheme: "file", Path: doc.Path}).String()
	return lspQuickFix(uri, "Allow "+grant+" in "+id,
		ByteRangeToUTF16Range(lines, line, col, col), insert)
}

package frontend

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type formatSpanKind uint8

const (
	formatString formatSpanKind = iota
	formatInfix
	formatPostfix
	formatDefault
)

type formatSpan struct {
	kind               formatSpanKind
	first, last, pivot Position
}

type formatGuard struct {
	guard, name, otherwise Position
}

type formatSurface struct {
	spans    []formatSpan
	guards   []formatGuard
	trailing int
}

func (p *parser) recordFormatSpan(kind formatSpanKind, first, last token) {
	if p.formatSurface != nil {
		p.formatSurface.spans = append(p.formatSurface.spans, formatSpan{
			kind: kind, first: first.pos, last: last.pos,
		})
	}
}

type formatEdit struct {
	start, end int
	text       string
}

// FormatWithErgonomics lets the core formatter handle layout and comments.
// Protect surface-only expressions and defaults from its core AST printer.
func FormatWithErgonomics(
	src []byte, filename string, formatCore func([]byte, string) ([]byte, error),
) ([]byte, error) {
	surface, err := captureFormatSurface(src, filename)
	if err != nil {
		return nil, err
	}
	if len(surface.spans) == 0 && len(surface.guards) == 0 {
		return formatCore(src, filename)
	}
	edits, replacements, guards, err := surface.project(src, filename)
	if err != nil {
		return nil, err
	}
	formatted, err := formatCore(applyFormatEdits(src, edits), filename)
	if err != nil {
		return nil, err
	}
	formatted = restoreFormatGuards(formatted, filename, guards)
	formatted = []byte(strings.NewReplacer(replacements...).Replace(string(formatted)))
	if _, err := ParseFile(formatted, filename); err != nil {
		return nil, fmt.Errorf("cannot preserve surface syntax during formatting: %w", err)
	}
	return formatted, nil
}

func captureFormatSurface(src []byte, filename string) (formatSurface, error) {
	var surface formatSurface
	masked, _, err := MaskSourceComments(src, filename)
	if err != nil {
		return surface, err
	}
	loc := &flowSourceLocations{}
	canonical, err := canonicalizeFlowSyntax(masked, src, filename, loc)
	if err != nil {
		return surface, err
	}
	p, err := newParserWithLocations(canonical, filename, loc)
	if err != nil {
		return surface, err
	}
	p.formatSurface = &surface
	_, err = p.parseFile()
	return surface, err
}

func (f formatSurface) project(
	src []byte, filename string,
) ([]formatEdit, []string, map[string]string, error) {
	tokens := EditorTokens(src, filename)
	byPosition := make(map[Position]int, len(tokens))
	for i, tok := range tokens {
		byPosition[tok.At] = i
	}
	prefix := "__fmt_"
	for bytes.Contains(src, []byte(prefix)) {
		prefix += "_"
	}
	var edits []formatEdit
	var replacements []string
	guards := make(map[string]string)
	for i, span := range f.spans {
		first, a := byPosition[span.first]
		last, b := byPosition[span.last]
		if !a || !b || first > last {
			return nil, nil, nil, diagnosticErrorf(span.first, "cannot format expression span")
		}
		start, end := tokens[first].Start, tokens[last].End
		raw := string(src[start:end])
		marker := prefix + strconv.Itoa(i) + "_"
		switch span.kind {
		case formatString:
			marker = strconv.Quote(marker)
		case formatInfix:
			raw = "(" + formatInfixSpacing(src[start:end], filename) + ")"
		case formatPostfix:
			raw = formatInfixSpacing(src[start:end], filename)
		case formatDefault:
			equalIndex, found := byPosition[span.pivot]
			if !found || equalIndex <= first || equalIndex >= last {
				return nil, nil, nil, diagnosticErrorf(span.pivot, "cannot format parameter default")
			}
			equal := tokens[equalIndex]
			text := strings.TrimSpace(string(src[start:equal.Start]))
			value := strings.TrimSpace(formatInfixSpacing(src[equal.End:end], filename))
			raw = text + " = " + value
		}
		edits = append(edits, formatEdit{start, end, marker})
		replacements = append(replacements, marker, raw)
	}
	for i, guard := range f.guards {
		first, a := byPosition[guard.guard]
		binding, b := byPosition[guard.name]
		otherwise, c := byPosition[guard.otherwise]
		if !a || !b || !c || first >= binding || binding+1 >= otherwise ||
			otherwise+1 >= len(tokens) {
			return nil, nil, nil, diagnosticErrorf(guard.guard, "cannot format guard statement")
		}
		start := tokens[first]
		name, assign, block := tokens[binding], tokens[binding+1], tokens[otherwise+1]
		marker := prefix + "guard_" + strconv.Itoa(i) + "_"
		guards[marker] = name.Text
		edits = append(edits,
			formatEdit{start.Start, assign.End, "while " + marker + "(("},
			formatEdit{tokens[otherwise].Start, tokens[otherwise].End, "))"},
		)
		if block.Kind == TokenColon && otherwise+2 < len(tokens) {
			body := tokens[otherwise+2]
			if block.At.Line == body.At.Line {
				indent := strings.Repeat(" ", start.At.Col+3)
				edits = append(edits, formatEdit{block.End, body.Start, "\n" + indent})
			}
		}
	}
	return edits, replacements, guards, nil
}

func restoreFormatGuards(src []byte, filename string, guards map[string]string) []byte {
	if len(guards) == 0 {
		return src
	}
	tokens := EditorTokens(src, filename)
	var edits []formatEdit
	for i := 0; i+3 < len(tokens); i++ {
		start := tokens[i]
		name, guard := guards[tokens[i+1].Text]
		if start.Kind != TokenWhile || !guard || tokens[i+2].Kind != TokenLParen {
			continue
		}
		depth := 1
		for j := i + 3; j < len(tokens); j++ {
			switch tokens[j].Kind {
			case TokenLParen:
				depth++
			case TokenRParen:
				depth--
			}
			if depth == 0 {
				edits = append(edits,
					formatEdit{start.Start, tokens[i+2].End, "guard let " + name + " = "},
					formatEdit{tokens[j].Start, tokens[j].End, " else"},
				)
				break
			}
		}
	}
	return applyFormatEdits(src, edits)
}

func formatInfixSpacing(src []byte, filename string) string {
	tokens := EditorTokens(src, filename)
	var edits []formatEdit
	for i := 1; i+1 < len(tokens); i++ {
		tok := tokens[i]
		space := ""
		switch tok.Kind {
		case TokenCoalesce:
			space = " "
		case TokenOptionalDot, TokenRangeUntil, TokenRangeInclusive:
		default:
			continue
		}
		left, right := tokens[i-1].End, tokens[i+1].Start
		if horizontalSpace(src[left:tok.Start]) {
			edits = append(edits, formatEdit{left, tok.Start, space})
		}
		if horizontalSpace(src[tok.End:right]) {
			edits = append(edits, formatEdit{tok.End, right, space})
		}
	}
	return string(applyFormatEdits(src, edits))
}

func horizontalSpace(src []byte) bool {
	return len(bytes.Trim(src, " \t")) == 0
}

func applyFormatEdits(src []byte, edits []formatEdit) []byte {
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].start == edits[j].start {
			return edits[i].end > edits[j].end
		}
		return edits[i].start < edits[j].start
	})
	var out bytes.Buffer
	at := 0
	for _, edit := range edits {
		if edit.start < at {
			continue // An outer expression already protects this span.
		}
		out.Write(src[at:edit.start])
		out.WriteString(edit.text)
		at = edit.end
	}
	out.Write(src[at:])
	return out.Bytes()
}

package compiler

import (
	"bytes"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// formatSourceWithInlineComments keeps the existing formatter path for its
// accepted standalone comments. Other comments use lexical token boundaries
// inside named declarations and members. A failed anchor never produces output.
func formatSourceWithInlineComments(
	src []byte,
	filename string,
	formatBase func([]byte, string) ([]byte, error),
) ([]byte, error) {
	masked, comments, err := frontend.MaskSourceComments(src, filename)
	if err != nil {
		return nil, err
	}
	if formatterCommentsAreStandalone(src, comments) {
		return formatBase(src, filename)
	}
	preserveElse := formatterCommentPreserveNestedElse(masked, comments)
	canonical, err := formatterCommentCanonicalSource(src, filename, preserveElse)
	if err != nil {
		return nil, err
	}
	sourceTokens := formatterCommentTokens(masked, src)
	outputTokens := formatterCommentTokens(canonical, canonical)
	sourceScopes := formatterCommentScopes(sourceTokens)
	outputScopes := formatterCommentScopes(outputTokens)
	outputByKey := make(map[string]formatterCommentScope, len(outputScopes))
	for _, scope := range outputScopes {
		outputByKey[scope.key] = scope
	}
	anchorMaps := make(map[int][]int)
	var edits []formatterCommentEdit
	for _, comment := range comments {
		next := sort.Search(len(sourceTokens), func(index int) bool {
			return sourceTokens[index].start >= comment.End
		})
		previous := next - 1
		lineStart := formatterCommentLineStart(masked, comment.Start)
		prefix := strings.TrimSpace(string(masked[lineStart:comment.Start])) == ""
		kind := formatterSuffixBlock
		anchor := previous
		if prefix {
			anchor = next
			kind = formatterStandaloneComment
			end := formatterCommentLineEnd(masked, comment.End)
			if comment.Block && strings.TrimSpace(string(masked[comment.End:end])) != "" {
				kind = formatterPrefixBlock
			}
		} else if !comment.Block {
			kind = formatterSuffixLine
		}
		text := strings.ReplaceAll(string(src[comment.Start:comment.End]), "\r\n", "\n")
		if anchor >= len(sourceTokens) {
			edits = append(edits, formatterCommentEdit{
				at: len(canonical), end: len(canonical), kind: formatterStandaloneComment,
				text: text, source: comment.Start,
			})
			continue
		}
		if anchor < 0 {
			return nil, formatterCommentAnchorError(src, filename, comment.Start)
		}
		scopeIndex := formatterCommentScopeAt(sourceScopes, anchor)
		if scopeIndex < 0 {
			return nil, formatterCommentAnchorError(src, filename, comment.Start)
		}
		scope := sourceScopes[scopeIndex]
		outputScope, ok := outputByKey[scope.key]
		if !ok {
			return nil, formatterCommentAnchorError(src, filename, comment.Start)
		}
		mapping, ok := anchorMaps[scopeIndex]
		if !ok {
			mapping, ok = formatterCommentTokenMap(
				sourceTokens[scope.start:scope.end],
				outputTokens[outputScope.start:outputScope.end],
			)
			if !ok {
				return nil, formatterCommentAnchorError(src, filename, comment.Start)
			}
			anchorMaps[scopeIndex] = mapping
		}
		local := anchor - scope.start
		lineEnd := formatterCommentLineEnd(masked, comment.End)
		trailing := strings.TrimSpace(string(masked[comment.End:lineEnd])) == ""
		atScopeEnd := kind == formatterSuffixLine && anchor+1 == scope.end && trailing
		step := -1
		if prefix {
			step = 1
		}
		for !atScopeEnd && local >= 0 && local < len(mapping) && mapping[local] < 0 {
			if !formatterCommentOptionalToken(sourceTokens[scope.start+local].text) {
				return nil, formatterCommentAnchorError(src, filename, comment.Start)
			}
			local += step
		}
		if local < 0 || local >= len(mapping) {
			return nil, formatterCommentAnchorError(src, filename, comment.Start)
		}
		mapped := outputScope.start + mapping[local]
		if atScopeEnd {
			mapped = outputScope.end - 1
		}
		if !prefix && trailing {
			limit := outputScope.end
			for after := local + 1; after < len(mapping); after++ {
				if mapping[after] >= 0 {
					limit = outputScope.start + mapping[after]
					break
				}
			}
			for mapped+1 < limit && formatterCommentClosingToken(outputTokens[mapped+1].text) {
				origin := formatterCommentTokenOrigin(mapping, mapped+1-outputScope.start)
				if origin >= 0 && (origin <= local || origin > anchor-scope.start) {
					break
				}
				mapped++
			}
		}
		target := outputTokens[mapped]
		edit := formatterCommentEdit{kind: kind, text: text, source: comment.Start}
		if prefix {
			edit.at, edit.end = target.start, target.start
		} else {
			edit.at, edit.end = target.end, target.end
			if kind == formatterSuffixLine && mapped+1 < len(outputTokens) {
				nextOutput := outputTokens[mapped+1]
				if target.line == nextOutput.line {
					edit.end = nextOutput.start
					edit.continuation = true
				}
			}
		}
		edits = append(edits, edit)
	}
	formatted := applyFormatterCommentEdits(canonical, edits)
	_, checkComments, err := frontend.MaskSourceComments(formatted, filename)
	if err != nil || !formatterCommentInventoryEqual(src, comments, formatted, checkComments) {
		return nil, formatterCommentAnchorError(src, filename, comments[0].Start)
	}
	check, err := formatterCommentCanonicalSource(formatted, filename, preserveElse)
	if err != nil || !bytes.Equal(check, canonical) {
		return nil, formatterCommentAnchorError(src, filename, comments[0].Start)
	}
	return formatted, nil
}

func formatterCommentCanonicalSource(
	src []byte,
	filename string,
	preserveElse bool,
) ([]byte, error) {
	file, err := frontend.ParseFile(src, filename)
	if err != nil {
		return nil, err
	}
	if err := validateFormatterBodyShapes(file); err != nil {
		return nil, err
	}
	printer := sourcePrinter{preserveNestedElse: preserveElse}
	printer.file(file)
	return printer.b.Bytes(), nil
}

func formatterCommentPreserveNestedElse(
	masked []byte,
	comments []frontend.SourceCommentSpan,
) bool {
	for _, comment := range comments {
		start := formatterCommentLineStart(masked, comment.Start)
		end := formatterCommentLineEnd(masked, comment.End)
		if strings.TrimSpace(string(masked[start:end])) == "else:" {
			return true
		}
		previous := bytes.TrimSpace(masked[:start])
		start = formatterCommentLineStart(previous, len(previous))
		if strings.TrimSpace(string(previous[start:])) == "else:" {
			return true
		}
	}
	return false
}

func formatterCommentsAreStandalone(src []byte, comments []frontend.SourceCommentSpan) bool {
	for _, comment := range comments {
		start := formatterCommentLineStart(src, comment.Start)
		end := formatterCommentLineEnd(src, comment.End)
		if strings.TrimSpace(string(src[start:comment.Start])) != "" ||
			strings.TrimSpace(string(src[comment.End:end])) != "" {
			return false
		}
	}
	return true
}

func formatterCommentLineStart(src []byte, offset int) int {
	return bytes.LastIndexByte(src[:offset], '\n') + 1
}

func formatterCommentLineEnd(src []byte, offset int) int {
	if end := bytes.IndexByte(src[offset:], '\n'); end >= 0 {
		return offset + end
	}
	return len(src)
}

type formatterCommentToken struct {
	text       string
	key        string
	start, end int
	line       int
	indent     int
	first      bool
}

// The parser has already accepted this source. These tokens are only lexical
// anchors; comment scanning and syntax validation belong to the frontend.
func formatterCommentTokens(src, original []byte) []formatterCommentToken {
	var tokens []formatterCommentToken
	line, lineStart := 1, 0
	for index := 0; index < len(src); {
		if strings.ContainsRune(" \t\r\n", rune(src[index])) {
			if src[index] == '\n' {
				line++
				lineStart = index + 1
			}
			index++
			continue
		}
		start, startLine := index, line
		first := strings.TrimSpace(string(src[lineStart:start])) == ""
		indent := 0
		for lineStart+indent < start && original[lineStart+indent] == ' ' {
			indent++
		}
		if src[index] == '"' {
			index++
			for index < len(src) {
				ch := src[index]
				index++
				if ch == '\\' && index < len(src) {
					index++
				} else if ch == '"' {
					break
				}
			}
		} else if formatterCommentWordByte(src[index]) {
			for index < len(src) && formatterCommentWordByte(src[index]) {
				index++
			}
		} else {
			index++
			for _, operator := range []string{"..<", "->", "==", "!=", "<=", ">=", "&&", "||"} {
				if bytes.HasPrefix(src[start:], []byte(operator)) {
					index = start + len(operator)
					break
				}
			}
		}
		text := string(src[start:index])
		tokens = append(tokens, formatterCommentToken{
			text: text, key: formatterCommentTokenKey(text), start: start, end: index,
			line: startLine, indent: indent, first: first,
		})
		for offset := start; offset < index; offset++ {
			if src[offset] == '\n' {
				line++
				lineStart = offset + 1
			}
		}
	}
	formatterCommentFunctionSeparators(tokens)
	return tokens
}

// Expression-bodied functions and closures become indented return blocks. Their
// body separator remains the same boundary even though '=' is printed as ':'.
func formatterCommentFunctionSeparators(tokens []formatterCommentToken) {
	for index, token := range tokens {
		if token.text != "func" && token.text != "fun" && token.text != "fn" &&
			token.text != "closure" {
			continue
		}
		open := index + 1
		for open < len(tokens) && tokens[open].text != "(" {
			open++
		}
		if open == len(tokens) {
			continue
		}
		depth := 1
		close := open + 1
		for close < len(tokens) && depth > 0 {
			switch tokens[close].text {
			case "(":
				depth++
			case ")":
				depth--
			}
			close++
		}
		for after := close; after < len(tokens); after++ {
			if tokens[after].key == "func" || tokens[after].text == "closure" {
				break
			}
			switch tokens[after].text {
			case "(", "[":
				depth++
			case ")", "]":
				depth--
			}
			if depth != 0 {
				continue
			}
			if tokens[after].text == ":" {
				break
			}
			if tokens[after].text == "=" {
				tokens[after].key = ":"
				break
			}
		}
	}
}

func formatterCommentWordByte(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' ||
		ch >= '0' && ch <= '9' || ch == '_' || ch >= 0x80
}

func formatterCommentTokenKey(text string) string {
	switch text {
	case "fn", "fun", "func":
		return "func"
	case "val", "let":
		return "let"
	}
	if len(text) > 0 && text[0] >= '0' && text[0] <= '9' {
		return strings.ToLower(text)
	}
	if len(text) < 2 || text[0] != '"' {
		return text
	}
	var decoded []byte
	for index := 1; index+1 < len(text); index++ {
		ch := text[index]
		if ch != '\\' || index+2 >= len(text) {
			decoded = append(decoded, ch)
			continue
		}
		index++
		switch text[index] {
		case 'n':
			ch = '\n'
		case 'r':
			ch = '\r'
		case 't':
			ch = '\t'
		case 'x':
			if index+3 < len(text) {
				value, err := strconv.ParseUint(text[index+1:index+3], 16, 8)
				if err == nil {
					ch = byte(value)
					index += 2
				}
			}
		default:
			ch = text[index]
		}
		decoded = append(decoded, ch)
	}
	return "string\x00" + string(decoded)
}

type formatterCommentScope struct {
	key        string
	start, end int
}

// Named member scopes keep comments stable when the printer groups declarations,
// actor fields, view members, or extension methods in canonical order.
func formatterCommentScopes(tokens []formatterCommentToken) []formatterCommentScope {
	var scopes []formatterCommentScope
	occurrences := make(map[string]int)
	owner, ownerKind := "", ""
	memberIndent := 0
	parenDepth, bracketDepth, braceDepth := 0, 0, 0
	attribute := -1
	for index, token := range tokens {
		if token.first && parenDepth == 0 && bracketDepth == 0 && braceDepth == 0 {
			if token.indent == 0 && token.text == "@" && attribute < 0 {
				attribute = index
			}
			key, kind := formatterCommentDeclarationKey(tokens, index)
			if token.indent > 0 && owner != "" {
				memberKey := formatterCommentMemberKey(tokens, index, ownerKind, owner)
				if memberKey != "" && memberIndent == 0 {
					memberIndent = token.indent
				}
				if token.indent != memberIndent {
					memberKey = ""
				}
				key = memberKey
			}
			if key != "" {
				if token.indent == 0 {
					owner, ownerKind = key, kind
					memberIndent = 0
				}
				start := index
				if attribute >= 0 {
					start, attribute = attribute, -1
				}
				if len(scopes) > 0 {
					scopes[len(scopes)-1].end = start
				} else {
					start = 0
				}
				ordinal := occurrences[key]
				occurrences[key] = ordinal + 1
				scopes = append(scopes, formatterCommentScope{
					key: key + "\x00" + strconv.Itoa(ordinal), start: start, end: len(tokens),
				})
			}
		}
		switch token.text {
		case "(":
			parenDepth++
		case ")":
			parenDepth--
		case "[":
			bracketDepth++
		case "]":
			bracketDepth--
		case "{":
			braceDepth++
		case "}":
			braceDepth--
		}
	}
	return scopes
}

func formatterCommentDeclarationKey(tokens []formatterCommentToken, index int) (string, string) {
	for index < len(tokens) && (tokens[index].text == "pub" || tokens[index].text == "async") {
		index++
	}
	if index+4 < len(tokens) && tokens[index].text == "repr" {
		index += 4
	}
	if index+1 >= len(tokens) {
		return "", ""
	}
	kind := tokens[index].key
	switch kind {
	case "module", "import", "capsule", "enum", "struct", "protocol", "extension", "impl",
		"state", "view", "actor", "func", "closure", "test", "var", "let", "const":
	default:
		return "", ""
	}
	name := tokens[index+1].key
	if kind == "module" || kind == "import" || kind == "func" || kind == "closure" {
		for end := index + 2; end+1 < len(tokens) && tokens[end].text == "."; end += 2 {
			if tokens[end+1].text == "{" {
				break
			}
			name += "." + tokens[end+1].key
		}
	}
	if kind == "func" && strings.Count(name, ".") == 1 {
		actor, method, _ := strings.Cut(name, ".")
		return "actor:" + actor + "/func:" + method, kind
	}
	return kind + ":" + name, kind
}

func formatterCommentMemberKey(
	tokens []formatterCommentToken,
	index int,
	ownerKind, owner string,
) string {
	if owner == "" || index+1 >= len(tokens) {
		return ""
	}
	key, kind := formatterCommentDeclarationKey(tokens, index)
	if kind == "func" &&
		(ownerKind == "actor" || ownerKind == "protocol" || ownerKind == "extension") {
		return owner + "/" + key
	}
	switch ownerKind {
	case "actor", "state":
		if kind == "var" || kind == "let" || kind == "const" {
			return owner + "/field:" + tokens[index+1].key
		}
	case "enum":
		if tokens[index].text == "case" {
			return owner + "/case:" + tokens[index+1].key
		}
	case "struct", "capsule":
		return owner + "/field:" + tokens[index].key
	case "view":
		switch tokens[index].text {
		case "bind", "event", "command", "style", "accessibility":
			return owner + "/" + tokens[index].key + ":" + tokens[index+1].key
		}
	}
	return ""
}

func formatterCommentScopeAt(scopes []formatterCommentScope, token int) int {
	index := sort.Search(len(scopes), func(index int) bool { return scopes[index].end > token })
	if index < len(scopes) && scopes[index].start <= token {
		return index
	}
	return -1
}

func formatterCommentOptionalToken(text string) bool {
	switch text {
	case "(", ")", ",", ";", "{", "}":
		return true
	default:
		return false
	}
}

func formatterCommentClosingToken(text string) bool {
	switch text {
	case ")", "]", ",":
		return true
	default:
		return false
	}
}

func formatterCommentTokenOrigin(mapping []int, output int) int {
	for index, mapped := range mapping {
		if mapped == output {
			return index
		}
	}
	return -1
}

// Myers alignment has a linear fast path for unchanged tokens. The state budget
// prevents adversarial syntax rewrites from allocating an unbounded diff trace.
func formatterCommentTokenMap(
	source, output []formatterCommentToken,
) ([]int, bool) {
	mapping := make([]int, len(source))
	for index := range mapping {
		mapping[index] = -1
	}
	var trace [][]int
	states := 0
	get := func(row []int, depth, diagonal int) int {
		if diagonal < -depth || diagonal > depth {
			return -1
		}
		return row[(diagonal+depth)/2]
	}
	for depth := 0; depth <= len(source)+len(output); depth++ {
		states += depth + 1
		if states > 1<<20 {
			return nil, false
		}
		row := make([]int, depth+1)
		for diagonal := -depth; diagonal <= depth; diagonal += 2 {
			x := 0
			if depth > 0 {
				previous := trace[depth-1]
				if diagonal == -depth || diagonal != depth &&
					get(previous, depth-1, diagonal-1) < get(previous, depth-1, diagonal+1) {
					x = get(previous, depth-1, diagonal+1)
				} else {
					x = get(previous, depth-1, diagonal-1) + 1
				}
			}
			y := x - diagonal
			for x < len(source) && y < len(output) && source[x].key == output[y].key {
				x++
				y++
			}
			row[(diagonal+depth)/2] = x
			if x < len(source) || y < len(output) {
				continue
			}
			for back := depth; back > 0; back-- {
				previous := trace[back-1]
				k := x - y
				previousK := k - 1
				if k == -back || k != back &&
					get(previous, back-1, k-1) < get(previous, back-1, k+1) {
					previousK = k + 1
				}
				previousX := get(previous, back-1, previousK)
				previousY := previousX - previousK
				for x > previousX && y > previousY {
					x--
					y--
					mapping[x] = y
				}
				x, y = previousX, previousY
			}
			for x > 0 && y > 0 {
				x--
				y--
				mapping[x] = y
			}
			formatterCommentUniqueTokenAnchors(source, output, mapping)
			return mapping, true
		}
		trace = append(trace, row)
	}
	return nil, false
}

// A unique retained token also has an exact anchor when canonical effect sorting
// changes its order. Repeated tokens still require the sequence alignment.
func formatterCommentUniqueTokenAnchors(
	source, output []formatterCommentToken,
	mapping []int,
) {
	sourceCounts := make(map[string]int)
	outputCounts := make(map[string]int)
	outputIndex := make(map[string]int)
	for _, token := range source {
		sourceCounts[token.key]++
	}
	for index, token := range output {
		outputCounts[token.key]++
		outputIndex[token.key] = index
	}
	for index, token := range source {
		if mapping[index] < 0 && sourceCounts[token.key] == 1 && outputCounts[token.key] == 1 {
			mapping[index] = outputIndex[token.key]
		}
	}
}

type formatterCommentEditKind int

const (
	formatterStandaloneComment formatterCommentEditKind = iota
	formatterPrefixBlock
	formatterSuffixBlock
	formatterSuffixLine
)

type formatterCommentEdit struct {
	at, end      int
	kind         formatterCommentEditKind
	text         string
	source       int
	continuation bool
}

func applyFormatterCommentEdits(src []byte, edits []formatterCommentEdit) []byte {
	sort.SliceStable(edits, func(left, right int) bool {
		if edits[left].at == edits[right].at {
			return edits[left].source < edits[right].source
		}
		return edits[left].at < edits[right].at
	})
	var out bytes.Buffer
	cursor := 0
	for _, edit := range edits {
		if cursor < edit.at {
			out.Write(src[cursor:edit.at])
		}
		lineStart := formatterCommentLineStart(out.Bytes(), out.Len())
		line := string(out.Bytes()[lineStart:])
		baseStart := formatterCommentLineStart(src, edit.at)
		indent := leadingWhitespace(string(src[baseStart:edit.at]))
		switch edit.kind {
		case formatterStandaloneComment:
			if strings.TrimSpace(line) == "" {
				if line != "" {
					indent = line
				}
				out.Truncate(lineStart)
			} else {
				out.WriteByte('\n')
				indent += "    "
			}
			out.WriteString(indent)
			out.WriteString(edit.text)
			out.WriteByte('\n')
			out.WriteString(indent)
		case formatterPrefixBlock:
			out.WriteString(edit.text)
			out.WriteByte(' ')
		case formatterSuffixBlock:
			out.WriteByte(' ')
			out.WriteString(edit.text)
		case formatterSuffixLine:
			out.WriteByte(' ')
			out.WriteString(edit.text)
			if edit.continuation {
				out.WriteByte('\n')
				out.WriteString(indent)
				out.WriteString("    ")
			}
		}
		if edit.end > cursor {
			cursor = edit.end
		}
	}
	out.Write(src[cursor:])
	return out.Bytes()
}

func formatterCommentInventoryEqual(
	before []byte,
	beforeSpans []frontend.SourceCommentSpan,
	after []byte,
	afterSpans []frontend.SourceCommentSpan,
) bool {
	if len(beforeSpans) != len(afterSpans) {
		return false
	}
	inventory := func(src []byte, spans []frontend.SourceCommentSpan) []string {
		comments := make([]string, len(spans))
		for index, span := range spans {
			comments[index] = strings.ReplaceAll(string(src[span.Start:span.End]), "\r\n", "\n")
		}
		sort.Strings(comments)
		return comments
	}
	return slices.Equal(inventory(before, beforeSpans), inventory(after, afterSpans))
}

func formatterCommentAnchorError(src []byte, filename string, offset int) error {
	line := bytes.Count(src[:offset], []byte{'\n'}) + 1
	column := offset - formatterCommentLineStart(src, offset) + 1
	return &frontend.DiagnosticError{Info: frontend.Diagnostic{
		Code:    DiagnosticCodeFormatter,
		Message: "cannot preserve this comment across the formatter's syntax rewrite",
		File:    filename, Line: line, Column: column, Severity: "error",
		Hint: "Keep the comment beside a retained token, or format this construct manually.",
	}}
}

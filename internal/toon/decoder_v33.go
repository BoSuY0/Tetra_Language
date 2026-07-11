package toon

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type v33Line struct {
	num     int
	depth   int
	content string
	blank   bool
}

type v33Header struct {
	key       string
	hasKey    bool
	count     int
	delimiter rune
	fields    []string
	inline    string
}

type v33Parser struct {
	lines  []v33Line
	opts   DecoderOptions
	values int
}

func parseDocumentV33(data []byte, opts DecoderOptions) (value, error) {
	opts = normalizeDecoderOptions(opts)
	if err := validateDecoderOptions(opts); err != nil {
		return value{}, err
	}
	if opts.Limits.MaxInputBytes > 0 && len(data) > opts.Limits.MaxInputBytes {
		return value{}, toonError(CodeLimitInput, 0, 0, "maximum input size exceeded")
	}
	if !utf8.Valid(data) {
		return value{}, toonError(CodeInvalidUTF8, 1, 1, "input is not valid UTF-8")
	}
	lines, err := collectV33Lines(string(data), opts)
	if err != nil {
		return value{}, err
	}
	p := &v33Parser{lines: lines, opts: opts, values: 1}
	if opts.Limits.MaxValues > 0 && p.values > opts.Limits.MaxValues {
		return value{}, toonError(CodeLimitValues, 1, 1, "maximum value count exceeded")
	}
	start := p.skipBlanks(0)
	if start == len(lines) {
		return value{kind: objectKind}, nil
	}
	if lines[start].depth != 0 {
		return value{}, toonError(CodeMalformedDocument, lines[start].num, 1, "root value must start at depth zero")
	}
	if p.nonBlankCount(start) == 1 {
		content := lines[start].content
		if content == "[]" {
			return value{kind: arrayKind}, nil
		}
		if _, ok, _ := parseV33Header(content, opts.Mode); !ok && findUnquotedRune(content, ':') < 0 && !isListMarkerV33(content) {
			return parsePrimitiveV33(content, lines[start].num, 1, opts.Limits)
		}
	}
	parsed, next, err := p.parseBlock(start, 0)
	if err != nil {
		return value{}, err
	}
	next = p.skipBlanks(next)
	if next != len(lines) {
		return value{}, toonError(CodeMultipleTopLevel, lines[next].num, 1, "multiple top-level values")
	}
	return parsed, nil
}

func collectV33Lines(text string, opts DecoderOptions) ([]v33Line, error) {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil, nil
	}
	rawLines := strings.Split(text, "\n")
	lines := make([]v33Line, 0, len(rawLines))
	for index, raw := range rawLines {
		raw = strings.TrimSuffix(raw, "\r")
		if opts.Limits.MaxLineBytes > 0 && len(raw) > opts.Limits.MaxLineBytes {
			return nil, toonError(CodeLimitLine, index+1, 1, "maximum line size exceeded")
		}
		spaces := 0
		for spaces < len(raw) && raw[spaces] == ' ' {
			spaces++
		}
		if spaces < len(raw) && raw[spaces] == '\t' {
			return nil, toonError(CodeMalformedDocument, index+1, 1, "tabs are not valid indentation")
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			lines = append(lines, v33Line{num: index + 1, blank: true})
			continue
		}
		if opts.Mode == DecodeStrict && spaces%opts.IndentSize != 0 {
			return nil, toonError(CodeMalformedDocument, index+1, 1, "indentation must use exact indent-size steps")
		}
		depth := spaces / opts.IndentSize
		if opts.Limits.MaxDepth > 0 && depth > opts.Limits.MaxDepth {
			return nil, toonError(CodeLimitDepth, index+1, 1, "maximum nesting depth exceeded")
		}
		lines = append(lines, v33Line{num: index + 1, depth: depth, content: strings.TrimSpace(raw)})
	}
	return lines, nil
}

func (p *v33Parser) parseBlock(index, depth int) (value, int, error) {
	index = p.skipBlanks(index)
	if index >= len(p.lines) || p.lines[index].depth != depth {
		line := 1
		if index < len(p.lines) {
			line = p.lines[index].num
		}
		return value{}, index, toonError(CodeMalformedDocument, line, 1, "unexpected indentation")
	}
	line := p.lines[index]
	if isListMarkerV33(line.content) {
		return p.parseAnonymousList(index, depth, -1)
	}
	if header, ok, malformed := parseV33Header(line.content, p.opts.Mode); ok && !header.hasKey {
		return p.parseArray(index, depth, depth+1, header)
	} else if malformed && p.opts.Mode == DecodeStrict && headerCandidateV33(line.content) {
		return value{}, index, toonError(CodeInvalidScalar, line.num, 1, "malformed array header")
	}
	return p.parseObject(index, depth, nil)
}

func (p *v33Parser) parseObject(index, depth int, initial []member) (value, int, error) {
	members := append([]member(nil), initial...)
	for index < len(p.lines) {
		if p.lines[index].blank {
			index++
			continue
		}
		line := p.lines[index]
		if line.depth < depth {
			break
		}
		if line.depth > depth {
			return value{}, index, toonError(CodeMalformedDocument, line.num, 1, "unexpected indentation")
		}
		if isListMarkerV33(line.content) {
			break
		}
		if err := p.reserveValues(1, line.num); err != nil {
			return value{}, index, err
		}
		quoted := strings.HasPrefix(strings.TrimSpace(line.content), "\"")
		name, item, next, err := p.parseObjectEntry(index, depth)
		if err != nil {
			return value{}, index, err
		}
		path := []string{name}
		if p.opts.ExpandPaths == ExpandPathsSafe && !quoted {
			segments := strings.Split(name, ".")
			if allIdentifierSegmentsV33(segments) {
				path = segments
			}
		}
		if p.opts.Limits.MaxDepth > 0 && depth+len(path)-1 > p.opts.Limits.MaxDepth {
			return value{}, index, toonError(CodeLimitDepth, line.num, 1, "expanded path exceeds maximum depth")
		}
		if len(path) > 1 {
			if err := p.reserveValues(len(path)-1, line.num); err != nil {
				return value{}, index, err
			}
		}
		if err := insertPathV33(&members, path, item, p.opts.Mode, p.opts.Limits, line.num); err != nil {
			return value{}, index, err
		}
		index = next
	}
	if p.opts.Limits.MaxObjectKeys > 0 && len(members) > p.opts.Limits.MaxObjectKeys {
		return value{}, index, toonError(CodeLimitObjectKeys, 0, 0, "maximum object keys exceeded")
	}
	return value{kind: objectKind, object: members}, index, nil
}

func allIdentifierSegmentsV33(segments []string) bool {
	if len(segments) < 2 {
		return false
	}
	for _, segment := range segments {
		if !identifierSegmentPattern.MatchString(segment) {
			return false
		}
	}
	return true
}

func insertPathV33(members *[]member, path []string, item value, mode DecodeMode, limits Limits, line int) error {
	name := path[0]
	index := -1
	for i := range *members {
		if (*members)[i].name == name {
			index = i
			break
		}
	}
	if len(path) == 1 {
		if index >= 0 {
			if mode == DecodeStrict {
				return toonError(CodeDuplicateKey, line, 1, "duplicate or conflicting key "+name)
			}
			(*members)[index].value = item
			return nil
		}
		if limits.MaxObjectKeys > 0 && len(*members) >= limits.MaxObjectKeys {
			return toonError(CodeLimitObjectKeys, line, 1, "maximum object keys exceeded")
		}
		*members = append(*members, member{name: name, value: item})
		return nil
	}
	if index < 0 {
		child := value{kind: objectKind}
		if err := insertPathV33(&child.object, path[1:], item, mode, limits, line); err != nil {
			return err
		}
		if limits.MaxObjectKeys > 0 && len(*members) >= limits.MaxObjectKeys {
			return toonError(CodeLimitObjectKeys, line, 1, "maximum object keys exceeded")
		}
		*members = append(*members, member{name: name, value: child})
		return nil
	}
	child := &(*members)[index].value
	if child.kind != objectKind {
		if mode == DecodeStrict {
			return toonError(CodeDuplicateKey, line, 1, "path expansion conflict at "+name)
		}
		*child = value{kind: objectKind}
	}
	return insertPathV33(&child.object, path[1:], item, mode, limits, line)
}

func (p *v33Parser) parseObjectEntry(index, depth int) (string, value, int, error) {
	line := p.lines[index]
	if header, ok, malformed := parseV33Header(line.content, p.opts.Mode); ok && header.hasKey {
		parsed, next, err := p.parseArray(index, depth, depth+1, header)
		return header.key, parsed, next, err
	} else if malformed && p.opts.Mode == DecodeStrict && headerCandidateV33(line.content) {
		return "", value{}, index, toonError(CodeInvalidScalar, line.num, 1, "malformed array header")
	}
	colon := findUnquotedRune(line.content, ':')
	if colon < 0 {
		return "", value{}, index, toonError(CodeMultipleTopLevel, line.num, 1, "expected key-value line")
	}
	name, err := decodeKeyV33(strings.TrimSpace(line.content[:colon]), line.num, p.opts.Mode)
	if err != nil {
		return "", value{}, index, err
	}
	raw := strings.TrimSpace(line.content[colon+1:])
	if raw == "[]" {
		return name, value{kind: arrayKind}, index + 1, nil
	}
	if raw != "" {
		parsed, err := parsePrimitiveV33(raw, line.num, colon+2, p.opts.Limits)
		return name, parsed, index + 1, err
	}
	next := p.skipBlanks(index + 1)
	if next < len(p.lines) && p.lines[next].depth > depth {
		if p.lines[next].depth != depth+1 {
			return "", value{}, index, toonError(CodeMalformedDocument, p.lines[next].num, 1, "unexpected indentation")
		}
		parsed, after, err := p.parseBlock(next, depth+1)
		return name, parsed, after, err
	}
	return name, value{kind: objectKind}, index + 1, nil
}

func headerCandidateV33(content string) bool {
	open := findUnquotedRune(content, '[')
	if open < 0 {
		return false
	}
	colon := findUnquotedRune(content, ':')
	return colon < 0 || open < colon
}

func (p *v33Parser) parseArray(index, headerDepth, childDepth int, header v33Header) (value, int, error) {
	if p.opts.Limits.MaxArrayLen > 0 && header.count > p.opts.Limits.MaxArrayLen {
		return value{}, index, toonError(CodeLimitArrayItems, p.lines[index].num, 1, "maximum array length exceeded")
	}
	if header.inline != "" {
		cells, err := splitV33Delimited(header.inline, header.delimiter, p.lines[index].num)
		if err != nil {
			return value{}, index, err
		}
		if p.opts.Mode == DecodeStrict && len(cells) != header.count {
			return value{}, index, toonError(CodeBadArrayLength, p.lines[index].num, 1, "array length does not match header")
		}
		if p.opts.Limits.MaxArrayLen > 0 && len(cells) > p.opts.Limits.MaxArrayLen {
			return value{}, index, toonError(CodeLimitArrayItems, p.lines[index].num, 1, "maximum array length exceeded")
		}
		items := make([]value, 0, len(cells))
		for _, cell := range cells {
			if err := p.reserveValues(1, p.lines[index].num); err != nil {
				return value{}, index, err
			}
			item, err := parsePrimitiveV33(cell, p.lines[index].num, 1, p.opts.Limits)
			if err != nil {
				return value{}, index, err
			}
			items = append(items, item)
		}
		return value{kind: arrayKind, array: items}, index + 1, nil
	}
	if header.count == 0 {
		return value{kind: arrayKind}, index + 1, nil
	}
	if len(header.fields) > 0 {
		return p.parseTabular(index+1, childDepth, header)
	}
	return p.parseAnonymousList(index+1, childDepth, header.count)
}

func (p *v33Parser) parseTabular(index, depth int, header v33Header) (value, int, error) {
	if p.opts.Limits.MaxObjectKeys > 0 && len(header.fields) > p.opts.Limits.MaxObjectKeys {
		return value{}, index, toonError(CodeLimitObjectKeys, 0, 0, "maximum tabular object keys exceeded")
	}
	rows := make([]value, 0, header.count)
	seenFields := make(map[string]struct{}, len(header.fields))
	for _, field := range header.fields {
		if _, exists := seenFields[field]; exists && p.opts.Mode == DecodeStrict {
			return value{}, index, toonError(CodeDuplicateKey, 0, 0, "duplicate tabular field "+field)
		}
		seenFields[field] = struct{}{}
	}
	for index < len(p.lines) && (p.opts.Mode == DecodeLenient || len(rows) < header.count) {
		if p.lines[index].blank {
			if p.opts.Mode == DecodeStrict {
				return value{}, index, toonError(CodeMalformedDocument, p.lines[index].num, 1, "blank line inside tabular array")
			}
			index++
			continue
		}
		line := p.lines[index]
		if line.depth != depth {
			break
		}
		if p.opts.Limits.MaxArrayLen > 0 && len(rows) >= p.opts.Limits.MaxArrayLen {
			return value{}, index, toonError(CodeLimitArrayItems, line.num, 1, "maximum array length exceeded")
		}
		cells, err := splitV33Delimited(line.content, header.delimiter, line.num)
		if err != nil {
			return value{}, index, err
		}
		if len(cells) != len(header.fields) {
			return value{}, index, toonError(CodeColumnCountMismatch, line.num, 1, "tabular row column count does not match header")
		}
		members := make([]member, len(header.fields))
		if err := p.reserveValues(1+len(header.fields), line.num); err != nil {
			return value{}, index, err
		}
		for i, field := range header.fields {
			item, err := parsePrimitiveV33(cells[i], line.num, 1, p.opts.Limits)
			if err != nil {
				return value{}, index, err
			}
			members[i] = member{name: field, value: item}
		}
		rows = append(rows, value{kind: objectKind, object: members})
		index++
	}
	if p.opts.Mode == DecodeStrict && len(rows) != header.count {
		return value{}, index, toonError(CodeRowCountMismatch, 0, 0, "tabular row count does not match header")
	}
	return value{kind: arrayKind, array: rows}, index, nil
}

func (p *v33Parser) parseAnonymousList(index, depth, want int) (value, int, error) {
	items := make([]value, 0)
	for index < len(p.lines) && (p.opts.Mode == DecodeLenient || want < 0 || len(items) < want) {
		if p.lines[index].blank {
			if p.opts.Mode == DecodeStrict && want >= 0 {
				return value{}, index, toonError(CodeMalformedDocument, p.lines[index].num, 1, "blank line inside list array")
			}
			index++
			continue
		}
		line := p.lines[index]
		if line.depth != depth || !isListMarkerV33(line.content) {
			break
		}
		if p.opts.Limits.MaxArrayLen > 0 && len(items) >= p.opts.Limits.MaxArrayLen {
			return value{}, index, toonError(CodeLimitArrayItems, line.num, 1, "maximum array length exceeded")
		}
		if err := p.reserveValues(1, line.num); err != nil {
			return value{}, index, err
		}
		item, next, err := p.parseListItem(index, depth)
		if err != nil {
			return value{}, index, err
		}
		items = append(items, item)
		index = next
	}
	if p.opts.Mode == DecodeStrict && want >= 0 && len(items) != want {
		return value{}, index, toonError(CodeBadArrayLength, 0, 0, "array item count does not match header")
	}
	return value{kind: arrayKind, array: items}, index, nil
}

func (p *v33Parser) parseListItem(index, depth int) (value, int, error) {
	line := p.lines[index]
	content := strings.TrimSpace(strings.TrimPrefix(line.content, "-"))
	if content == "" {
		return value{kind: objectKind}, index + 1, nil
	}
	if header, ok, malformed := parseV33Header(content, p.opts.Mode); ok {
		shadow := append([]v33Line(nil), p.lines...)
		shadow[index].content = content
		original := p.lines
		p.lines = shadow
		childDepth := depth + 1
		if header.hasKey {
			childDepth = depth + 2
		}
		parsed, next, err := p.parseArray(index, depth, childDepth, header)
		p.lines = original
		if err != nil {
			return value{}, index, err
		}
		if !header.hasKey {
			return parsed, next, nil
		}
		initial := []member{{name: header.key, value: parsed}}
		return p.parseObject(next, depth+1, initial)
	} else if malformed && p.opts.Mode == DecodeStrict {
		return value{}, index, toonError(CodeInvalidScalar, line.num, 1, "malformed array header")
	}
	colon := findUnquotedRune(content, ':')
	if colon < 0 {
		parsed, err := parsePrimitiveV33(content, line.num, 1, p.opts.Limits)
		return parsed, index + 1, err
	}
	name, err := decodeKeyV33(strings.TrimSpace(content[:colon]), line.num, p.opts.Mode)
	if err != nil {
		return value{}, index, err
	}
	raw := strings.TrimSpace(content[colon+1:])
	var first value
	next := index + 1
	if raw == "[]" {
		first = value{kind: arrayKind}
	} else if raw != "" {
		first, err = parsePrimitiveV33(raw, line.num, colon+2, p.opts.Limits)
		if err != nil {
			return value{}, index, err
		}
	} else {
		child := p.skipBlanks(next)
		if child < len(p.lines) && p.lines[child].depth == depth+2 {
			first, next, err = p.parseBlock(child, depth+2)
			if err != nil {
				return value{}, index, err
			}
		} else {
			first = value{kind: objectKind}
		}
	}
	return p.parseObject(next, depth+1, []member{{name: name, value: first}})
}

func parseV33Header(content string, mode DecodeMode) (v33Header, bool, bool) {
	open := findUnquotedRune(content, '[')
	if open < 0 {
		return v33Header{}, false, false
	}
	close := findMatchingUnquoted(content, open+1, ']')
	if close < 0 {
		return v33Header{}, false, true
	}
	inside := content[open+1 : close]
	delimiter := rune(',')
	if strings.HasSuffix(inside, "\t") || strings.HasSuffix(inside, "|") {
		delimiter = rune(inside[len(inside)-1])
		inside = inside[:len(inside)-1]
	}
	if inside == "" || (len(inside) > 1 && inside[0] == '0') {
		return v33Header{}, false, true
	}
	count, err := strconv.Atoi(inside)
	if err != nil || count < 0 {
		return v33Header{}, false, true
	}
	prefix := content[:open]
	header := v33Header{count: count, delimiter: delimiter}
	if prefix != "" {
		key, err := decodeKeyV33(prefix, 0, mode)
		if err != nil {
			return v33Header{}, false, true
		}
		header.key, header.hasKey = key, true
	}
	rest := content[close+1:]
	if strings.HasPrefix(rest, "{") {
		brace := findMatchingUnquoted(rest, 1, '}')
		if brace < 0 {
			return v33Header{}, false, true
		}
		fieldsRaw := rest[1:brace]
		if brace+1 >= len(rest) || rest[brace+1] != ':' {
			return v33Header{}, false, true
		}
		fields, err := splitV33Delimited(fieldsRaw, delimiter, 0)
		if err != nil || len(fields) == 0 {
			return v33Header{}, false, true
		}
		for _, field := range fields {
			decoded, err := decodeKeyV33(field, 0, mode)
			if err != nil {
				return v33Header{}, false, true
			}
			header.fields = append(header.fields, decoded)
		}
		header.inline = strings.TrimSpace(rest[brace+2:])
		return header, true, false
	}
	if !strings.HasPrefix(rest, ":") {
		return v33Header{}, false, true
	}
	header.inline = strings.TrimSpace(rest[1:])
	return header, true, false
}

func splitV33Delimited(raw string, delimiter rune, line int) ([]string, error) {
	if raw == "" {
		return []string{""}, nil
	}
	parts := make([]string, 0, 1)
	start := 0
	inQuote, escaped := false, false
	for index, r := range raw {
		if escaped {
			escaped = false
			continue
		}
		if inQuote && r == '\\' {
			escaped = true
			continue
		}
		if r == '"' {
			inQuote = !inQuote
			continue
		}
		if r == delimiter && !inQuote {
			parts = append(parts, strings.TrimSpace(raw[start:index]))
			start = index + utf8.RuneLen(r)
		}
	}
	if inQuote || escaped {
		return nil, toonError(CodeInvalidScalar, line, 1, "unterminated quoted string")
	}
	parts = append(parts, strings.TrimSpace(raw[start:]))
	return parts, nil
}

func parsePrimitiveV33(token string, line, column int, limits Limits) (value, error) {
	if token == "" {
		return value{kind: stringKind}, nil
	}
	if token[0] == '"' {
		decoded, err := unquoteV33(token)
		if err != nil {
			return value{}, toonError(CodeInvalidScalar, line, column, err.Error())
		}
		if limits.MaxStringBytes > 0 && len(decoded) > limits.MaxStringBytes {
			return value{}, toonError(CodeLimitString, line, column, "maximum string size exceeded")
		}
		return value{kind: stringKind, string: decoded}, nil
	}
	if strings.ContainsRune(token, '"') {
		return value{}, toonError(CodeInvalidScalar, line, column, "unterminated or misplaced quote")
	}
	switch token {
	case "null":
		return value{kind: nullKind}, nil
	case "true":
		return value{kind: boolKind, bool: true}, nil
	case "false":
		return value{kind: boolKind}, nil
	}
	if validJSONNumber(token) {
		canonical, err := canonicalNumber(token)
		if err != nil {
			return value{}, err
		}
		return value{kind: numberKind, number: canonical}, nil
	}
	if limits.MaxStringBytes > 0 && len(token) > limits.MaxStringBytes {
		return value{}, toonError(CodeLimitString, line, column, "maximum string size exceeded")
	}
	return value{kind: stringKind, string: token}, nil
}

func unquoteV33(token string) (string, error) {
	if len(token) < 2 || token[0] != '"' || token[len(token)-1] != '"' {
		return "", fmt.Errorf("unterminated quoted string")
	}
	var out strings.Builder
	for index := 1; index < len(token)-1; {
		c := token[index]
		if c != '\\' {
			if c < 0x20 && c != '\t' {
				return "", fmt.Errorf("unescaped control character")
			}
			_, size := utf8.DecodeRuneInString(token[index:])
			out.WriteString(token[index : index+size])
			index += size
			continue
		}
		index++
		if index >= len(token)-1 {
			return "", fmt.Errorf("truncated escape sequence")
		}
		switch token[index] {
		case '\\', '"':
			out.WriteByte(token[index])
			index++
		case 'n':
			out.WriteByte('\n')
			index++
		case 'r':
			out.WriteByte('\r')
			index++
		case 't':
			out.WriteByte('\t')
			index++
		case 'u':
			if index+5 > len(token)-1 {
				return "", fmt.Errorf("truncated unicode escape")
			}
			code, err := strconv.ParseUint(token[index+1:index+5], 16, 16)
			if err != nil {
				return "", fmt.Errorf("invalid unicode escape")
			}
			r := rune(code)
			if utf16.IsSurrogate(r) {
				return "", fmt.Errorf("surrogate escapes are not valid TOON")
			}
			out.WriteRune(r)
			index += 5
		default:
			return "", fmt.Errorf("invalid escape sequence")
		}
	}
	return out.String(), nil
}

func decodeKeyV33(token string, line int, mode DecodeMode) (string, error) {
	token = strings.TrimSpace(token)
	if strings.HasPrefix(token, "\"") {
		decoded, err := unquoteV33(token)
		if err != nil {
			return "", toonError(CodeInvalidScalar, line, 1, "invalid quoted key")
		}
		return decoded, nil
	}
	if isBareKey(token) || mode == DecodeLenient && token != "" {
		return token, nil
	}
	return "", toonError(CodeInvalidScalar, line, 1, "invalid unquoted key")
}

func findUnquotedRune(text string, target rune) int {
	inQuote, escaped := false, false
	for index, r := range text {
		if escaped {
			escaped = false
			continue
		}
		if inQuote && r == '\\' {
			escaped = true
			continue
		}
		if r == '"' {
			inQuote = !inQuote
			continue
		}
		if r == target && !inQuote {
			return index
		}
	}
	return -1
}

func findMatchingUnquoted(text string, start int, target rune) int {
	index := findUnquotedRune(text[start:], target)
	if index < 0 {
		return -1
	}
	return start + index
}

func isListMarkerV33(content string) bool {
	return content == "-" || strings.HasPrefix(content, "- ")
}

func (p *v33Parser) skipBlanks(index int) int {
	for index < len(p.lines) && p.lines[index].blank {
		index++
	}
	return index
}

func (p *v33Parser) nonBlankCount(index int) int {
	count := 0
	for ; index < len(p.lines); index++ {
		if !p.lines[index].blank {
			count++
		}
	}
	return count
}

func (p *v33Parser) reserveValues(count, line int) error {
	if p.opts.Limits.MaxValues > 0 && count > p.opts.Limits.MaxValues-p.values {
		return toonError(CodeLimitValues, line, 1, "maximum value count exceeded")
	}
	p.values += count
	if p.opts.Limits.MaxValues > 0 && p.values > p.opts.Limits.MaxValues {
		return toonError(CodeLimitValues, line, 1, "maximum value count exceeded")
	}
	return nil
}

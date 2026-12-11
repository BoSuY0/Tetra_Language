package frontend

import (
	"bytes"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (l *lexer) readNumber(pos Position) (token, error) {
	start := l.idx
	if l.peek() == '0' && strings.ContainsRune("xXbB", rune(l.peekNext())) {
		return l.readIntegerLiteral(pos)
	}
	at := start
	digits := func() {
		for at < len(l.src) && (isDigit(l.src[at]) || l.src[at] == '_') {
			at++
		}
	}
	digits()
	floating := false
	if at+1 < len(l.src) && l.src[at] == '.' && isDigit(l.src[at+1]) {
		floating = true
		at++
		digits()
	}
	if at < len(l.src) && (l.src[at] == 'e' || l.src[at] == 'E') {
		floating = true
		at++
		if at < len(l.src) && (l.src[at] == '-' || l.src[at] == '+') {
			at++
		}
		digits()
	}
	numericEnd := at
	for at < len(l.src) && isIntegerLiteralCandidate(l.src[at]) {
		at++
	}
	suffix := string(l.src[numericEnd:at])
	if !floating && suffix != "f32" && suffix != "f64" {
		return l.readIntegerLiteral(pos)
	}
	if suffix != "" && suffix != "f32" && suffix != "f64" {
		return token{}, l.errorf(pos, "invalid floating-point literal suffix %q", suffix)
	}
	number := string(l.src[start:numericEnd])
	for i := range len(number) {
		if number[i] == '_' && (i == 0 || i+1 == len(number) ||
			!isDigit(number[i-1]) || !isDigit(number[i+1])) {
			return token{}, l.errorf(pos, "digit separator must appear between digits in %q", number)
		}
	}
	bitSize := 64
	if suffix == "f32" {
		bitSize = 32
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(number, "_", ""), bitSize)
	if err != nil {
		return token{}, l.errorf(pos, "invalid or out-of-range floating-point literal %q", number+suffix)
	}
	for l.idx < at {
		l.advance()
	}
	bits := math.Float64bits(value)
	if bitSize == 32 {
		bits = uint64(math.Float32bits(float32(value)))
	}
	valueExpr := FloatExpr{
		At: pos, Bits: bits, F32: bitSize == 32, Explicit: suffix != "",
		Spelling: strings.ReplaceAll(number, "_", ""),
	}
	return token{typ: TokenFloat, pos: pos, float: valueExpr}, nil
}

type quotedLiteral struct {
	from, to, end int
	delim         byte
	raw, closed   bool
	parts         []literalPart
	badExpr       bool
}

type literalPart struct {
	from, to   int
	expression bool
}

type stringPart struct {
	at         Position
	text       []byte
	expression bool
}

// scanQuotedLiteral finds the boundaries without interpreting escapes. The
// lexer interprets the contents; the comment and indentation passes skip them.
func scanQuotedLiteral(src []byte, start int) (quotedLiteral, bool) {
	return scanQuotedAtDepth(src, start, 0)
}

func scanQuotedAtDepth(src []byte, start, depth int) (quotedLiteral, bool) {
	q := quotedLiteral{from: start}
	if src[start] == 'r' && start+1 < len(src) && src[start+1] == '"' &&
		(start == 0 || !isIdentPart(src[start-1])) {
		q.from++
		q.raw = true
	}
	q.delim = src[q.from]
	switch q.delim {
	case '\'', '"':
	case 0x60: // Backtick.
		q.raw = true
	default:
		return quotedLiteral{}, false
	}
	width := 1
	if q.delim == '"' && bytes.HasPrefix(src[q.from:], []byte("\"\"\"")) {
		width = 3
	}
	delim := src[q.from : q.from+width]
	q.from += width
	partStart := q.from
	for i := q.from; i < len(src); i++ {
		if bytes.HasPrefix(src[i:], delim) {
			q.to, q.end, q.closed = i, i+width, true
			if len(q.parts) > 0 {
				q.parts = append(q.parts, literalPart{from: partStart, to: i})
			}
			return q, true
		}
		if q.delim == '\'' && src[i] == '\n' {
			q.to, q.end = i, i
			return q, true
		}
		if !q.raw && src[i] == '\\' && i+1 < len(src) {
			if q.delim == '"' && width == 1 && src[i+1] == '(' {
				end, ok := scanInterpolationEnd(src, i+2, depth)
				if !ok {
					q.to, q.end, q.badExpr = i, len(src), true
					return q, true
				}
				q.parts = append(q.parts,
					literalPart{from: partStart, to: i},
					literalPart{from: i + 2, to: end, expression: true},
				)
				partStart, i = end+1, end
				continue
			}
			i++
		}
	}
	q.to, q.end = len(src), len(src)
	return q, true
}

func scanInterpolationEnd(src []byte, start, depth int) (int, bool) {
	if depth >= 64 {
		return start, false
	}
	nesting := 1
	for i := start; i < len(src); {
		if quoted, ok := scanQuotedAtDepth(src, i, depth+1); ok {
			if !quoted.closed {
				return i, false
			}
			i = quoted.end
			continue
		}
		if comment, ok, err := scanSourceComment(src, i); ok {
			i = comment.End
			continue
		} else if err != nil {
			return i, false
		}
		switch src[i] {
		case '(':
			nesting++
		case ')':
			nesting--
			if nesting == 0 {
				return i, true
			}
		}
		i++
	}
	return len(src), false
}

func (l *lexer) readQuoted() (token, error) {
	pos := l.pos()
	q, ok := scanQuotedLiteral(l.src, l.idx)
	if q.badExpr {
		for l.idx < q.to {
			l.advance()
		}
		return token{}, l.errorf(l.pos(), "unterminated or too deeply nested string interpolation")
	}
	if !ok || !q.closed {
		if q.end > q.from && !q.raw {
			backslashes := 0
			for i := q.end - 1; i >= q.from && l.src[i] == '\\'; i-- {
				backslashes++
			}
			if backslashes%2 != 0 {
				return token{}, l.errorf(pos, "unterminated escape sequence")
			}
		}
		name := "string"
		if q.delim == '\'' {
			name = "character"
		}
		return token{}, l.errorf(pos, "unterminated %s literal", name)
	}
	if len(q.parts) != 0 {
		return l.readInterpolated(pos, q)
	}
	body := l.src[q.from:q.to]
	if !q.raw {
		value, err := l.decodeQuoted(pos, body, q.delim == '\'')
		if err != nil {
			return token{}, err
		}
		body = value
	}
	for l.idx < q.end {
		l.advance()
	}
	if q.delim == '\'' {
		value, width := utf8.DecodeRune(body)
		if width == 0 || width != len(body) || value == utf8.RuneError && width == 1 {
			return token{}, l.errorf(pos, "character literal must contain one Unicode scalar")
		}
		return token{typ: TokenChar, pos: pos, character: value}, nil
	}
	return token{typ: TokenString, pos: pos, lit: string(body), str: body}, nil
}

func (l *lexer) readInterpolated(pos Position, q quotedLiteral) (token, error) {
	parts := make([]stringPart, 0, len(q.parts))
	for _, part := range q.parts {
		for l.idx < part.from {
			l.advance()
		}
		at := l.pos()
		text := l.src[part.from:part.to]
		if !part.expression {
			var err error
			text, err = l.decodeQuoted(at, text, false)
			if err != nil {
				return token{}, err
			}
		}
		parts = append(parts, stringPart{at: at, text: text, expression: part.expression})
	}
	for l.idx < q.end {
		l.advance()
	}
	return token{typ: TokenInterpolation, pos: pos, stringParts: parts}, nil
}

func (l *lexer) decodeQuoted(pos Position, body []byte, character bool) ([]byte, error) {
	out := make([]byte, 0, len(body))
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			out = append(out, body[i])
			continue
		}
		i++
		if i == len(body) {
			return nil, l.errorf(pos, "unterminated escape sequence")
		}
		switch esc := body[i]; esc {
		case '0':
			out = append(out, 0)
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case '\\', '"', '\'':
			out = append(out, esc)
		case 'x':
			if i+2 >= len(body) || !isHexDigit(body[i+1]) || !isHexDigit(body[i+2]) {
				return nil, l.errorf(pos, "unsupported escape: \\%c", esc)
			}
			value := hexValue(body[i+1])<<4 | hexValue(body[i+2])
			if character {
				out = utf8.AppendRune(out, rune(value))
			} else {
				out = append(out, value)
			}
			i += 2
		case 'u':
			if i+1 == len(body) || body[i+1] != '{' {
				return nil, l.errorf(pos, "Unicode escape requires \\u{hex}")
			}
			width := bytes.IndexByte(body[i+2:], '}')
			if width < 1 || width > 6 {
				return nil, l.errorf(pos, "Unicode escape requires 1 to 6 hex digits")
			}
			value, err := strconv.ParseUint(string(body[i+2:i+2+width]), 16, 32)
			if err != nil || !utf8.ValidRune(rune(value)) {
				return nil, l.errorf(pos, "Unicode escape must name a Unicode scalar")
			}
			out = utf8.AppendRune(out, rune(value))
			i += width + 2
		default:
			return nil, l.errorf(pos, "unsupported escape: \\%c", esc)
		}
	}
	return out, nil
}

// literalLines classifies line breaks inside quoted literals in comment-masked source.
func literalLines(src []byte) (opens, continues map[int]bool) {
	line := 0
	for start := 0; start < len(src); {
		q, ok := scanQuotedLiteral(src, start)
		if !ok {
			if src[start] == '\n' {
				line++
			}
			start++
			continue
		}
		spanned := bytes.Count(src[start:q.end], []byte{'\n'})
		if spanned != 0 {
			if opens == nil {
				opens, continues = make(map[int]bool), make(map[int]bool)
			}
			opens[line] = true
			for range spanned {
				line++
				continues[line] = true
			}
		}
		start = q.end
	}
	return opens, continues
}

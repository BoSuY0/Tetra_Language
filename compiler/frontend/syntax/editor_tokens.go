package frontend

// EditorToken retains the source spelling and its byte range for editor operations.
type EditorToken struct {
	Kind       TokenType
	Text       string
	At         Position
	Start, End int
}

func EditorTokens(src []byte, path string) []EditorToken {
	l := newLexer(src, path)
	lineStarts := []int{0}
	for i, c := range src {
		if c == '\n' {
			lineStarts = append(lineStarts, i+1)
		}
	}
	var tokens []EditorToken
	for {
		before := l.idx
		t, err := l.nextToken()
		if err != nil {
			// Resume after a bad byte. Do not guess tokens inside a malformed string.
			if !l.utf8Checked || l.idx == len(src) {
				return tokens
			}
			if l.idx <= before || src[l.idx] != '\n' {
				l.advance()
			}
			continue
		}
		if t.typ == TokenEOF {
			return tokens
		}
		start := lineStarts[t.pos.Line-1] + t.pos.Col - 1
		if start < 0 || start >= l.idx || l.idx > len(src) {
			continue
		}
		tokens = append(tokens, EditorToken{
			Kind: t.typ, Text: string(src[start:l.idx]), At: t.pos, Start: start, End: l.idx,
		})
	}
}

package frontend

import "errors"

// SourceCommentSpan identifies a comment in the original UTF-8 source. Start and
// End are byte offsets, and End is exclusive. A line comment excludes its line
// ending. Block comments are non-nesting and end at the first */.
type SourceCommentSpan struct {
	Start int
	End   int
	Block bool
}

var errUnterminatedBlockComment = errors.New("unterminated block comment")

// MaskSourceComments replaces comment bytes with spaces while preserving source
// length, line endings, and every byte outside comments. Strings, including
// escaped quotes, protect comment markers. The source must be valid UTF-8.
func MaskSourceComments(src []byte, filename string) ([]byte, []SourceCommentSpan, error) {
	l := newLexer(src, filename)
	if err := l.checkUTF8(); err != nil {
		return nil, nil, err
	}
	masked := append([]byte(nil), src...)
	var comments []SourceCommentSpan
	for offset := 0; offset < len(src); {
		if src[offset] == '"' {
			offset++
			for offset < len(src) {
				ch := src[offset]
				offset++
				if ch == '\\' && offset < len(src) {
					offset++
					continue
				}
				if ch == '"' {
					break
				}
			}
			continue
		}
		span, ok, err := scanSourceComment(src, offset)
		if err != nil {
			return nil, nil, diagnosticErrorf(l.posForOffset(offset), "%s", err)
		}
		if !ok {
			offset++
			continue
		}
		comments = append(comments, span)
		for idx := span.Start; idx < span.End; idx++ {
			if masked[idx] != '\r' && masked[idx] != '\n' {
				masked[idx] = ' '
			}
		}
		offset = span.End
	}
	return masked, comments, nil
}

func scanSourceComment(src []byte, offset int) (SourceCommentSpan, bool, error) {
	if offset+1 >= len(src) || src[offset] != '/' {
		return SourceCommentSpan{}, false, nil
	}
	span := SourceCommentSpan{Start: offset, End: offset + 2}
	switch src[offset+1] {
	case '/':
		for span.End < len(src) && src[span.End] != '\n' {
			span.End++
		}
		if span.End > offset+2 && src[span.End-1] == '\r' {
			span.End--
		}
		return span, true, nil
	case '*':
		span.Block = true
		for span.End+1 < len(src) {
			if src[span.End] == '*' && src[span.End+1] == '/' {
				span.End += 2
				return span, true, nil
			}
			span.End++
		}
		return SourceCommentSpan{}, true, errUnterminatedBlockComment
	default:
		return SourceCommentSpan{}, false, nil
	}
}

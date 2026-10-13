package main

import (
	"strings"
	"unicode/utf8"
)

// The minimal LSP server uses the mandatory, default position encoding.
const lspPositionEncodingUTF16 = "utf-16"

// lspTextLines keeps byte columns relative to the compiler's LF-delimited lines.
// A CR in a CRLF terminator is not part of an LSP line's character offsets.
func lspTextLines(text string) []string {
	lines := strings.Split(text, "\n")
	for i := 0; i+1 < len(lines); i++ {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}

// lspUTF16CharacterToByteOffset converts a wire character offset to a byte
// offset in one line. Offsets past the line clamp to its end. An offset inside
// a surrogate pair has no corresponding UTF-8 boundary and returns false.
func lspUTF16CharacterToByteOffset(line string, character int) (int, bool) {
	if character < 0 {
		return 0, false
	}
	units := 0
	for offset := 0; offset < len(line); {
		if units == character {
			return offset, true
		}
		r, size := utf8.DecodeRuneInString(line[offset:])
		width := lspUTF16RuneWidth(r)
		if character-units < width {
			return offset, false
		}
		units += width
		offset += size
	}
	return len(line), true
}

// lspByteOffsetToUTF16Character converts a compiler or textual byte column to
// a wire character offset. It clamps to the line and rounds down at a partial
// UTF-8 code point. Invalid UTF-8 bytes count as replacement characters.
func lspByteOffsetToUTF16Character(line string, byteOffset int) int {
	return lspUTF16CharacterAtByteOffset(line, byteOffset, false)
}

func lspUTF16CharacterAtByteOffset(line string, byteOffset int, roundUp bool) int {
	if byteOffset <= 0 {
		return 0
	}
	if byteOffset > len(line) {
		byteOffset = len(line)
	}
	units := 0
	for offset := 0; offset < byteOffset; {
		r, size := utf8.DecodeRuneInString(line[offset:])
		width := lspUTF16RuneWidth(r)
		if size > byteOffset-offset {
			if roundUp {
				units += width
			}
			break
		}
		units += width
		offset += size
	}
	return units
}

func lspUTF16RuneWidth(r rune) int {
	if r > 0xffff {
		return 2
	}
	return 1
}

// lspByteRangeToUTF16Range converts a same-line byte range to its wire form.
// Non-empty ranges cover whole code points, including a one-byte compiler
// diagnostic at an emoji. Empty edit ranges stay empty. Out-of-document
// compiler positions clamp to the document end.
func lspByteRangeToUTF16Range(
	lines []string,
	line int,
	startByte int,
	endByte int,
) map[string]any {
	if len(lines) == 0 {
		lines = []string{""}
	}
	if line < 0 {
		line = 0
	}
	if line >= len(lines) {
		line = len(lines) - 1
		startByte = len(lines[line])
		endByte = startByte
	}
	lineText := lines[line]
	if startByte < 0 {
		startByte = 0
	}
	if startByte > len(lineText) {
		startByte = len(lineText)
	}
	if endByte < startByte {
		endByte = startByte
	}
	if endByte > len(lineText) {
		endByte = len(lineText)
	}
	start := lspByteOffsetToUTF16Character(lineText, startByte)
	end := lspUTF16CharacterAtByteOffset(lineText, endByte, endByte > startByte)
	return map[string]any{
		"start": map[string]int{"line": line, "character": start},
		"end":   map[string]int{"line": line, "character": end},
	}
}

func lspUTF16DocumentEnd(text string) (int, int) {
	lines := lspTextLines(text)
	last := len(lines) - 1
	return last, lspByteOffsetToUTF16Character(lines[last], len(lines[last]))
}

// lspTextualDocumentCodeMasks excludes strings and comments without changing
// byte offsets. State crosses line boundaries for strings and non-nesting block
// comments. The mask stays conservative for an unterminated string or comment.
func lspTextualDocumentCodeMasks(text string) [][]bool {
	mask := make([]bool, len(text))
	inString := false
	escaped := false
	inLineComment := false
	inBlockComment := false
	for i := 0; i < len(text); i++ {
		if inLineComment {
			if text[i] == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			if text[i] == '*' && i+1 < len(text) && text[i+1] == '/' {
				i++
				inBlockComment = false
			}
			continue
		}
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch text[i] {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}
		if text[i] == '"' {
			inString = true
			continue
		}
		if text[i] == '#' || text[i] == '/' && i+1 < len(text) && text[i+1] == '/' {
			inLineComment = true
			continue
		}
		if text[i] == '/' && i+1 < len(text) && text[i+1] == '*' {
			i++
			inBlockComment = true
			continue
		}
		mask[i] = true
	}

	lines := lspTextLines(text)
	lineMasks := make([][]bool, len(lines))
	offset := 0
	for i, line := range lines {
		lineMasks[i] = mask[offset : offset+len(line)]
		offset += len(line)
		if i+1 < len(lines) {
			if offset < len(text) && text[offset] == '\r' {
				offset++
			}
			offset++ // LF
		}
	}
	return lineMasks
}

// lspDocumentCodeLines preserves each line's byte columns while blanking
// strings and comments. Textual declaration checks and code-action insertion
// searches can use these lines without reading comment or string contents.
func lspDocumentCodeLines(text string) []string {
	lines := lspTextLines(text)
	masks := lspTextualDocumentCodeMasks(text)
	for i, line := range lines {
		code := []byte(line)
		for column, isCode := range masks[i] {
			if !isCode {
				code[column] = ' '
			}
		}
		lines[i] = string(code)
	}
	return lines
}

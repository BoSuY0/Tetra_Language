package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestLSPUTF16CharacterToByteOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		line      string
		character int
		wantByte  int
		wantOK    bool
	}{
		{"ASCII start", "answer", 0, 0, true},
		{"ASCII middle", "answer", 3, 3, true},
		{"ASCII end", "answer", 6, 6, true},
		{"ASCII past end", "answer", 100, 6, true},
		{"negative character", "answer", -1, 0, false},
		{"empty start", "", 0, 0, true},
		{"empty past end", "", 10, 0, true},
		{"Ukrainian middle", "Україна", 4, 8, true},
		{"Ukrainian end", "Україна", 7, 14, true},
		{"emoji start", "😀name", 0, 0, true},
		{"emoji surrogate interior", "😀name", 1, 0, false},
		{"emoji end", "😀name", 2, 4, true},
		{"emoji followed by ASCII", "😀name", 4, 6, true},
		{"mixed before emoji", "aї😀z", 2, 3, true},
		{"mixed surrogate interior", "aї😀z", 3, 3, false},
		{"mixed after emoji", "aї😀z", 4, 7, true},
		{"mixed end", "aї😀z", 5, 8, true},
		{"combining character", "e\u0301x", 2, 3, true},
		{"invalid UTF-8 replacement", "a\xffz", 2, 2, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotByte, gotOK := lspUTF16CharacterToByteOffset(tt.line, tt.character)
			if gotByte != tt.wantByte || gotOK != tt.wantOK {
				t.Fatalf("byte offset = (%d, %t), want (%d, %t)",
					gotByte, gotOK, tt.wantByte, tt.wantOK)
			}
		})
	}
}

func TestLSPByteOffsetToUTF16Character(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		line     string
		byte     int
		wantChar int
	}{
		{"ASCII middle", "answer", 3, 3},
		{"negative byte", "answer", -1, 0},
		{"ASCII past end", "answer", 100, 6},
		{"empty", "", 10, 0},
		{"BMP interior byte", "їz", 1, 0},
		{"BMP end", "їz", 2, 1},
		{"Ukrainian middle", "Україна", 8, 4},
		{"Ukrainian end", "Україна", 14, 7},
		{"emoji interior byte", "😀z", 3, 0},
		{"emoji end", "😀z", 4, 2},
		{"mixed before emoji", "aї😀z", 3, 2},
		{"mixed emoji interior", "aї😀z", 5, 2},
		{"mixed after emoji", "aї😀z", 7, 4},
		{"mixed end", "aї😀z", 8, 5},
		{"combining character", "e\u0301x", 3, 2},
		{"invalid UTF-8 replacement", "a\xffz", 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := lspByteOffsetToUTF16Character(tt.line, tt.byte); got != tt.wantChar {
				t.Fatalf("character offset = %d, want %d", got, tt.wantChar)
			}
		})
	}
}

func TestLSPPositionRoundTripAtCodePointBoundaries(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"", "answer", "Україна", "😀", "aї😀z", "e\u0301x"} {
		t.Run(line, func(t *testing.T) {
			boundaries := []int{}
			for offset := range line {
				boundaries = append(boundaries, offset)
			}
			boundaries = append(boundaries, len(line))
			for _, wantByte := range boundaries {
				character := lspByteOffsetToUTF16Character(line, wantByte)
				gotByte, ok := lspUTF16CharacterToByteOffset(line, character)
				if !ok || gotByte != wantByte {
					t.Fatalf("byte %d -> character %d -> (%d, %t)",
						wantByte, character, gotByte, ok)
				}
			}
		})
	}
}

func TestLSPTextLinesCRLF(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"empty", "", []string{""}},
		{"LF", "a\nї😀\n", []string{"a", "ї😀", ""}},
		{"CRLF", "a\r\nї😀\r\n", []string{"a", "ї😀", ""}},
		{"mixed line endings", "a\r\nb\nї😀", []string{"a", "b", "ї😀"}},
		{"internal CR", "a\rb\r\n", []string{"a\rb", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := lspTextLines(tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("lines = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestLSPByteRangeToUTF16Range(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		text      string
		line      int
		startByte int
		endByte   int
		wantLine  int
		wantStart int
		wantEnd   int
	}{
		{"ASCII identifier", "const answer = 1", 0, 6, 12, 0, 6, 12},
		{"identifier after Unicode", "\"ї😀\" answer", 0, 9, 15, 0, 6, 12},
		{"BMP diagnostic", "aїz", 0, 1, 2, 0, 1, 2},
		{"emoji diagnostic", "a😀z", 0, 1, 2, 0, 1, 3},
		{"emoji interior diagnostic", "a😀z", 0, 2, 3, 0, 1, 3},
		{"emoji insertion", "a😀z", 0, 5, 5, 0, 3, 3},
		{"interior empty range", "a😀z", 0, 2, 2, 0, 1, 1},
		{"negative column", "a😀z", 0, -1, 1, 0, 0, 1},
		{"reversed range", "a😀z", 0, 5, 1, 0, 3, 3},
		{"past line end", "a😀z", 0, 100, 101, 0, 4, 4},
		{"negative line", "a😀z", -1, 1, 2, 0, 1, 3},
		{"past document end", "a\nї😀", 100, 0, 1, 1, 3, 3},
		{"empty document", "", 0, 0, 1, 0, 0, 0},
		{"CRLF end", "ї😀\r\nanswer", 0, 6, 7, 0, 3, 3},
		{"CRLF next line", "ї😀\r\nanswer", 1, 0, 6, 1, 0, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := lspByteRangeToUTF16Range(lspTextLines(tt.text), tt.line, tt.startByte, tt.endByte)
			want := map[string]any{
				"start": map[string]int{"line": tt.wantLine, "character": tt.wantStart},
				"end":   map[string]int{"line": tt.wantLine, "character": tt.wantEnd},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("range = %#v, want %#v", got, want)
			}
		})
	}
	if got := lspByteRangeToUTF16Range(nil, 0, 0, 1); !reflect.DeepEqual(got, map[string]any{
		"start": map[string]int{"line": 0, "character": 0},
		"end":   map[string]int{"line": 0, "character": 0},
	}) {
		t.Fatalf("range without lines = %#v", got)
	}
}

func TestLSPUTF16DocumentEnd(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		text     string
		wantLine int
		wantChar int
	}{
		{"empty", "", 0, 0},
		{"ASCII", "answer", 0, 6},
		{"Ukrainian", "Україна", 0, 7},
		{"emoji", "😀", 0, 2},
		{"mixed", "aї😀z", 0, 5},
		{"LF last line", "a\nї😀", 1, 3},
		{"LF trailing newline", "ї😀\n", 1, 0},
		{"CRLF last line", "a\r\nї😀", 1, 3},
		{"CRLF trailing newline", "ї😀\r\n", 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotLine, gotChar := lspUTF16DocumentEnd(tt.text)
			if gotLine != tt.wantLine || gotChar != tt.wantChar {
				t.Fatalf("document end = (%d, %d), want (%d, %d)",
					gotLine, gotChar, tt.wantLine, tt.wantChar)
			}
		})
	}
}

func TestLSPDocumentCodeLinesPreserveByteColumns(t *testing.T) {
	t.Parallel()
	blank := func(text string) string { return strings.Repeat(" ", len(text)) }
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"empty", "", []string{""}},
		{"code only", "answer\n    return answer", []string{"answer", "    return answer"}},
		{"line comment", "answer // answer\nanswer", []string{"answer " + blank("// answer"), "answer"}},
		{"hash comment", "answer # answer\nanswer", []string{"answer " + blank("# answer"), "answer"}},
		{"Unicode string", "\"ї😀\" answer", []string{blank("\"ї😀\"") + " answer"}},
		{"escaped string", "\"\\\"/* answer */\" answer", []string{
			blank("\"\\\"/* answer */\"") + " answer",
		}},
		{"inline block", "/* answer */answer", []string{blank("/* answer */") + "answer"}},
		{"multiline block", "answer /* answer\nvar answer = 0 */ answer", []string{
			"answer " + blank("/* answer"), blank("var answer = 0 */") + " answer",
		}},
		{"non-nesting block", "/* outer /* answer */ answer", []string{
			blank("/* outer /* answer */") + " answer",
		}},
		{"string inside block", "/* \" answer */ answer", []string{blank("/* \" answer */") + " answer"}},
		{"line comment inside block", "/* // answer\n*/ answer", []string{
			blank("/* // answer"), blank("*/") + " answer",
		}},
		{"multiline string", "\"ї\nanswer\" answer", []string{
			blank("\"ї"), blank("answer\"") + " answer",
		}},
		{"unterminated block", "answer /* answer\nanswer", []string{
			"answer " + blank("/* answer"), blank("answer"),
		}},
		{"unterminated string", "answer \"answer\nanswer", []string{
			"answer " + blank("\"answer"), blank("answer"),
		}},
		{"CRLF block", "/* ї😀\r\nanswer */ answer\r\n", []string{
			blank("/* ї😀"), blank("answer */") + " answer", "",
		}},
		{"code action comment colon", "func main() -> Int: // misleading:", []string{
			"func main() -> Int: " + blank("// misleading:"),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := lspDocumentCodeLines(tt.text)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("code lines = %#v, want %#v", got, tt.want)
			}
			lines := lspTextLines(tt.text)
			masks := lspTextualDocumentCodeMasks(tt.text)
			if len(masks) != len(lines) {
				t.Fatalf("mask line count = %d, want %d", len(masks), len(lines))
			}
			for line, mask := range masks {
				if len(mask) != len(lines[line]) || len(got[line]) != len(lines[line]) {
					t.Fatalf("line %d byte lengths differ: text=%d mask=%d code=%d", line,
						len(lines[line]), len(mask), len(got[line]))
				}
				for column, isCode := range mask {
					if isCode && got[line][column] != lines[line][column] {
						t.Fatalf("code byte changed at line %d column %d", line, column)
					}
				}
			}
		})
	}
}

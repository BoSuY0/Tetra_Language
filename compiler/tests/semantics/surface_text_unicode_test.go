package compiler_test

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

type graphemeBreakCase struct {
	bytes  []byte
	breaks map[int]bool
}

func loadUnicode17GraphemeBreakCases(t *testing.T) []graphemeBreakCase {
	t.Helper()
	path := testkit.RepoPath(t, "tools", "unicodegen", "testdata", "17.0.0", "GraphemeBreakTest.txt")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var cases []graphemeBreakCase
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.SplitN(scanner.Text(), "#", 2)[0])
		if line == "" {
			continue
		}
		tokens := strings.Fields(line)
		var encoded []byte
		breaks := make(map[int]bool)
		for i := 0; i < len(tokens); {
			if tokens[i] != "÷" && tokens[i] != "×" {
				t.Fatalf("invalid GraphemeBreakTest marker %q", tokens[i])
			}
			breaks[len(encoded)] = tokens[i] == "÷"
			i++
			if i >= len(tokens) {
				break
			}
			value, err := strconv.ParseInt(tokens[i], 16, 32)
			if err != nil {
				t.Fatalf("parse GraphemeBreakTest codepoint %q: %v", tokens[i], err)
			}
			var scalar [utf8.UTFMax]byte
			count := utf8.EncodeRune(scalar[:], rune(value))
			encoded = append(encoded, scalar[:count]...)
			i++
		}
		cases = append(cases, graphemeBreakCase{bytes: encoded, breaks: breaks})
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 700 {
		t.Fatalf("GraphemeBreakTest coverage unexpectedly small: %d", len(cases))
	}
	return cases
}

func buildAndRunSurfaceText(t *testing.T, src string) (string, int) {
	return buildAndRunSurfaceTextWithSession(
		t,
		src,
		surfaceSceneSession,
		surfaceSceneRoot,
	)
}

func buildAndRunSurfaceTextWithSession(
	t *testing.T,
	src string,
	session *compiler.IncrementalBuildSession,
	root string,
) (string, int) {
	t.Helper()
	testkit.WriteFiles(t, root, map[string]string{"app/main.t4": src})
	entry := filepath.Join(root, "app", "main.t4")
	sourceDigest := sha256.Sum256([]byte(src))
	out := filepath.Join(root, fmt.Sprintf("surface-text-%x", sourceDigest[:8]))
	if _, err := session.BuildFileWithStatsOpt(entry, out, "linux-x64", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
		Jobs:            1,
	}); err != nil {
		t.Fatalf("build Surface text runtime program: %v", err)
	}
	stdout, exitCode := runBinary(t, out)
	if err := os.Remove(out); err != nil {
		t.Fatalf("remove Surface text runtime program: %v", err)
	}
	return stdout, exitCode
}

func TestSurfaceTextUnicode17ExtendedGraphemeNavigation(t *testing.T) {
	src := `module app.main
import lib.core.text as text

func expect_cluster(value: borrow String, first_end: Int, total: Int) -> Bool
uses alloc, mem:
    var storage: []u8 = core.make_u8(128)
    var buf: text.TextBuffer = text.buffer_init(storage)
    var cursor: text.TextCursor = text.caret_start(buf)
    let inserted: text.TextEditResult = text.insert_string(buf, cursor, value)
    if !inserted.ok:
        return false
    let right: text.TextCursor = text.move_right(buf, text.caret_start(buf))
    let left: text.TextCursor = text.move_left(buf, text.caret_end(buf))
    return text.grapheme_break_at(buf, 0) && text.grapheme_break_at(buf, total) &&
        right.byte_index == first_end && left.byte_index == first_end

func main() -> Int
uses alloc, mem:
    // Ukrainian base + combining acute, emoji ZWJ family, RI flag pair,
    // Hangul syllable sequence, and Devanagari conjunct (GB9c).
    if !expect_cluster("і́x", 4, 5):
        return 1
    if !expect_cluster("👩‍💻x", 11, 12):
        return 2
    if !expect_cluster("🇺🇦x", 8, 9):
        return 3
    if !expect_cluster("각x", 9, 10):
        return 4
    if !expect_cluster("क्‍षx", 12, 13):
        return 5
    if text.unicode_version_major() != 17 || text.unicode_version_minor() != 0 || text.unicode_version_patch() != 0:
        return 6
    if !text.grapheme_cluster_caret_supported() || !text.full_bidi_supported() || text.full_rich_text_supported():
        return 7
    return 42
`

	stdout, exitCode := buildAndRunSurfaceText(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Unicode grapheme runtime mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceTextModelCallerOwnedIMEHistoryLinesAndSyntax(t *testing.T) {
	src := `module app.main
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    // One caller-owned byte arena: text + IME original + 4 undo + 4 redo.
    var bytes: []u8 = core.make_u8(640)
    // One caller-owned word arena: header + history metadata + lines + spans.
    var words: []i32 = core.make_i32(96)
    var model: text.TextModel = text.model_init(bytes, words, 64, 16, 8, 4)

    let inserted: text.TextEditResult = text.model_insert_string(model, "Привіт\n👩‍💻!")
    if !inserted.ok:
        return 1
    if text.model_line_count(model) != 2 || text.model_line_start(model, 1) != 13:
        return 2
    text.model_select(model, 13, 24)
    var copied: []u8 = core.make_u8(16)
    let copied_count: Int = text.model_copy_selection(model, copied)
    if copied_count != 11:
        return 3
    let backed: text.TextEditResult = text.model_backspace(model)
    if !backed.ok || text.model_len(model) != 14:
        return 4
    let undone: text.TextEditResult = text.model_undo(model)
    if !undone.ok || text.model_len(model) != 25:
        return 5
    let redone: text.TextEditResult = text.model_redo(model)
    if !redone.ok || text.model_len(model) != 14:
        return 6

    text.model_move_end(model, false)
    if text.model_composition_begin(model) != text.error_none():
        return 7
    let preview_cancelled: text.TextEditResult = text.model_composition_replace_string(model, "ї")
    if !preview_cancelled.ok:
        return 8
    let cancelled: text.TextEditResult = text.model_composition_cancel(model)
    if !cancelled.ok || text.model_len(model) != 14:
        return 9
    if text.model_composition_begin(model) != text.error_none():
        return 10
    var ime_bytes: []u8 = core.make_u8(2)
    ime_bytes[0] = 209
    ime_bytes[1] = 148
    let preview_committed: text.TextEditResult = text.model_composition_replace_bytes(model, ime_bytes)
    let committed: text.TextEditResult = text.model_composition_commit(model)
    if !preview_committed.ok || !committed.ok:
        return 10
    let composition_undone: text.TextEditResult = text.model_undo(model)
    if !composition_undone.ok || text.model_len(model) != 14:
        return 11

    if text.model_syntax_add(model, 0, 12, 7) != text.error_none():
        return 12
    let span: text.SyntaxSpan = text.model_syntax_at(model, 0)
    if span.start != 0 || span.end != 12 || span.kind != 7:
        return 13
    let window: text.VirtualLineWindow = text.model_virtual_lines(model, 1, 8)
    if window.first_line != 1 || window.line_count != 1 || window.total_lines != 2:
        return 14
    if text.model_history_limit(model) != 4:
        return 15
    return 42
`

	stdout, exitCode := buildAndRunSurfaceText(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("TextModel runtime mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceTextUnicode17OfficialGraphemeBreakTestRuntime(t *testing.T) {
	cases := loadUnicode17GraphemeBreakCases(t)
	stdout, exit := buildAndRunSurfaceText(t, generatedUnicodeGraphemeSource(cases))
	checkGeneratedUnicodeResult(t, "official Unicode 17 GraphemeBreakTest", stdout, exit)
}

func generatedUnicodeGraphemeSource(cases []graphemeBreakCase) string {
	const casesPerFunction = 24
	maxBytes := 1
	for _, testCase := range cases {
		if len(testCase.bytes) > maxBytes {
			maxBytes = len(testCase.bytes)
		}
	}

	var src strings.Builder
	src.WriteString("module app.main\nimport lib.core.text as text\n\n")
	src.WriteString(unicodeConformanceStatus)
	functionCount := (len(cases) + casesPerFunction - 1) / casesPerFunction
	for function := 0; function < functionCount; function++ {
		start := function * casesPerFunction
		end := start + casesPerFunction
		if end > len(cases) {
			end = len(cases)
		}
		fmt.Fprintf(&src, "func grapheme_cases_%d(storage: inout []u8, input: inout []u8) -> Int\nuses mem:\n", function)
		src.WriteString("    var buf: text.TextBuffer = text.buffer_init(storage)\n")
		src.WriteString("    var cursor: text.TextCursor = text.caret_start(buf)\n")
		src.WriteString("    var result: text.TextEditResult = text.buffer_clear(buf)\n")
		for caseIndex := start; caseIndex < end; caseIndex++ {
			testCase := cases[caseIndex]
			src.WriteString("    result = text.buffer_clear(buf)\n")
			for index, value := range testCase.bytes {
				fmt.Fprintf(&src, "    input[%d] = %d\n", index, value)
			}
			src.WriteString("    cursor = text.caret_start(buf)\n")
			fmt.Fprintf(&src, "    result = text.insert_bytes(buf, cursor, __method.borrow(input.window(0, %d)))\n", len(testCase.bytes))
			fmt.Fprintf(&src, "    if !result.ok:\n        return %d\n", caseIndex+1)
			for offset := 0; offset <= len(testCase.bytes); offset++ {
				expected, scalarBoundary := testCase.breaks[offset]
				if !scalarBoundary && offset > 0 && offset < len(testCase.bytes) && testCase.bytes[offset]&0xc0 == 0x80 {
					expected = false
					scalarBoundary = true
				}
				if !scalarBoundary {
					continue
				}
				fmt.Fprintf(&src, "    if text.grapheme_break_at(buf, %d) != %t:\n        return %d\n", offset, expected, caseIndex+1)
			}
		}
		src.WriteString("    return 0\n\n")
	}
	src.WriteString("func main() -> Int\nuses alloc, io, mem:\n")
	fmt.Fprintf(&src, "    var storage: []u8 = core.make_u8(%d)\n", maxBytes)
	fmt.Fprintf(&src, "    var input: []u8 = core.make_u8(%d)\n", maxBytes)
	for function := 0; function < functionCount; function++ {
		fmt.Fprintf(&src, "    let result_%d: Int = grapheme_cases_%d(storage, input)\n", function, function)
		fmt.Fprintf(&src, "    if result_%d != 0:\n"+
			"        return write_status(1, result_%d - 1, 1)\n",
			function, function)
	}
	src.WriteString("    return 42\n")

	return src.String()
}

func TestSurfaceTextModelFailedPasteIsAtomicAndHistoryIsBounded(t *testing.T) {
	src := `module app.main
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(80)
    var words: []i32 = core.make_i32(64)
    var model: text.TextModel = text.model_init(bytes, words, 8, 4, 1, 4)
    let inserted: text.TextEditResult = text.model_insert_string(model, "hello")
    if !inserted.ok:
        return 1
    text.model_select(model, 0, 5)
    var invalid: []u8 = core.make_u8(1)
    invalid[0] = 255
    let rejected: text.TextEditResult = text.model_paste(model, invalid)
    var copied: []u8 = core.make_u8(5)
    if rejected.ok || text.model_len(model) != 5 || text.model_copy_range(model, 0, 5, copied) != 5:
        return 2
    if copied[0] != 104 || copied[1] != 101 || copied[2] != 108 || copied[3] != 108 || copied[4] != 111:
        return 3

    var history_bytes: []u8 = core.make_u8(128)
    var history_words: []i32 = core.make_i32(48)
    var history: text.TextModel = text.model_init(history_bytes, history_words, 16, 4, 1, 2)
    let a: text.TextEditResult = text.model_insert_string(history, "a")
    let b: text.TextEditResult = text.model_insert_string(history, "b")
    let c: text.TextEditResult = text.model_insert_string(history, "c")
    let undo_c: text.TextEditResult = text.model_undo(history)
    let undo_b: text.TextEditResult = text.model_undo(history)
    let evicted: text.TextEditResult = text.model_undo(history)
    if !a.ok || !b.ok || !c.ok || !undo_c.ok || !undo_b.ok || evicted.ok || text.model_len(history) != 1:
        return 4
    return 42
`

	stdout, exitCode := buildAndRunSurfaceText(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("TextModel atomicity/history mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

package compiler_test

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

type bidiCharacterCase struct {
	bytes          []byte
	paragraphLevel int
	resolvedLevel  int
	levels         []int
	order          []int
}

type lineBreakCase struct {
	bytes      []byte
	codepoints []rune
	breaks     []bool
}

const unicode17LineBreakCaseCount = 19338
const unicode17BidiCharacterCaseCount = 91707

func isMandatoryLineBreakCodepoint(value rune) bool {
	return value == '\n' || value == '\v' || value == '\f' || value == '\r' || value == '\u0085' || value == '\u2028' || value == '\u2029'
}

func TestSurfaceTextUnicode17OfficialBidiExamplesRuntime(t *testing.T) {
	t.Parallel()
	// Keep an independent positive check with the example bytes compiled as literals.
	stdout, exit := buildAndRunSurfaceText(
		t, generatedUnicodeBidiSource(0, loadBidiCharacterCases(t, 12)),
	)
	checkGeneratedUnicodeResult(t, "official Unicode 17 bidi examples", stdout, exit)
}

func TestSurfaceTextUnicode17BidiIsolatingRunCase12Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 12)
}

func TestSurfaceTextUnicode17BidiNestedOverrideBracketCase22Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 22)
}

func TestSurfaceTextUnicode17BidiNestedIsolateCase24Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 24)
}

func TestSurfaceTextUnicode17BidiRemovedJoinerNSMCase38Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 38)
}

func TestSurfaceTextUnicode17BidiBracketDepthCase48Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 48)
}

func TestSurfaceTextUnicode17BidiEmbeddedHebrewCase81Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 81)
}

func TestSurfaceTextUnicode17BidiDeepNestedBracketCase103Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 103)
}

func TestSurfaceTextUnicode17BidiCanonicalBracketCase225Runtime(t *testing.T) {
	t.Parallel()
	runOfficialBidiCase(t, 225)
}

// requireExhaustiveUnicodeTier keeps the whole-file Unicode conformance runs in the deep tier.
// The range and single-case tests in this file are the sample that runs by default.
func requireExhaustiveUnicodeTier(t *testing.T) {
	t.Helper()
	if os.Getenv("TETRA_SURFACE2_EXHAUSTIVE_UNICODE") != "1" {
		t.Skip("set TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1 for the release conformance gate")
	}
}

func TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime(t *testing.T) {
	t.Parallel()
	requireExhaustiveUnicodeTier(t)
	facts := startUnicodeCheckerFacts(t, "bidi", unicodeBidiFixture)
	cases := loadBidiCharacterCasesFor(t, 0, facts)
	if len(cases) != unicode17BidiCharacterCaseCount {
		t.Fatalf("loaded %d BidiCharacterTest cases, want %d", len(cases), unicode17BidiCharacterCaseCount)
	}
	startCase := 0
	endCase := len(cases)
	if value := os.Getenv("TETRA_BIDI_CASE_START"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 || parsed >= len(cases) {
			t.Fatalf("invalid TETRA_BIDI_CASE_START %q", value)
		}
		startCase = parsed
	}
	if value := os.Getenv("TETRA_BIDI_CASE_END"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= startCase || parsed > len(cases) {
			t.Fatalf("invalid TETRA_BIDI_CASE_END %q", value)
		}
		endCase = parsed
	}
	path := bidiConformanceSuite.executable(t)
	if startCase == 0 && endCase == len(cases) && !t.Run("failure-status", func(t *testing.T) {
		checkBidiConformanceFailureStatus(t, path, cases, facts)
	}) {
		return
	}
	frame := func(t *testing.T, start, end int) []byte {
		return bidiConformanceFrame(t, start, cases[start:end])
	}
	runUnicodeConformanceBatches(t, path, startCase, endCase, frame, facts)
}

func runOfficialBidiCase(t *testing.T, row int) {
	t.Helper()
	cases := loadBidiCharacterCases(t, row+1)[row:]
	checkUnicodeRowsPassed(
		t, bidiConformanceSuite.executable(t), bidiConformanceFrame(t, row, cases), 1,
	)
}

func generatedUnicodeBidiSource(first int, cases []bidiCharacterCase) string {
	var src strings.Builder
	src.WriteString("module app.main\nimport lib.core.text as text\n\n")
	src.WriteString(unicodeConformanceStatus)
	for caseIndex, testCase := range cases {
		fmt.Fprintf(&src, "func bidi_case_%d() -> Int\nuses alloc, mem:\n", caseIndex)
		fmt.Fprintf(&src, "    var storage: []u8 = core.make_u8(%d)\n", len(testCase.bytes))
		fmt.Fprintf(&src, "    var input: []u8 = core.make_u8(%d)\n", len(testCase.bytes))
		for index, value := range testCase.bytes {
			fmt.Fprintf(&src, "    input[%d] = %d\n", index, value)
		}
		src.WriteString("    var buf: text.TextBuffer = text.buffer_init(storage)\n")
		src.WriteString("    var cursor: text.TextCursor = text.caret_start(buf)\n")
		fmt.Fprintf(&src, "    let inserted: text.TextEditResult = text.insert_bytes(buf, cursor, __method.borrow(input.window(0, %d)))\n", len(testCase.bytes))
		fmt.Fprintf(&src, "    var scalars: []i32 = core.make_i32(%d)\n", (len(testCase.levels)+1)*2)
		fmt.Fprintf(&src, "    var visual: []i32 = core.make_i32(%d)\n", len(testCase.levels)*2)
		fmt.Fprintf(&src, "    var scratch: []i32 = core.make_i32(%d)\n", 448+len(testCase.levels))
		src.WriteString("    var workspace: text.BidiWorkspace = text.bidi_workspace(scalars, visual, scratch)\n")
		fmt.Fprintf(&src, "    let result: text.BidiResult = text.bidi_resolve(buf, %d, workspace)\n", testCase.paragraphLevel)
		fmt.Fprintf(&src, "    if !inserted.ok || result.error != text.error_none() || result.paragraph_level != %d || result.scalar_count != %d || text.bidi_visual_count(workspace, result.scalar_count) != %d:\n        return 1\n", testCase.resolvedLevel, len(testCase.levels), len(testCase.order))
		for index, level := range testCase.levels {
			fmt.Fprintf(&src, "    if workspace.visual[%d] != %d:\n        return %d\n",
				index*2, level, index+2)
		}
		for index, order := range testCase.order {
			fmt.Fprintf(&src, "    if workspace.visual[%d] != %d:\n        return %d\n", index*2+1, order, index+len(testCase.levels)+2)
		}
		src.WriteString("    return 0\n\n")
	}
	writeGeneratedUnicodeMain(&src, "bidi_case", first, len(cases))
	return src.String()
}

func TestSurfaceTextUnicode17OfficialLineBreakCasesRuntime(t *testing.T) {
	t.Parallel()
	// Keep the generated source path independent of the streamed conformance driver.
	stdout, exit := buildAndRunSurfaceText(
		t, generatedUnicodeLineBreakSource(0, loadLineBreakCases(t, 128)),
	)
	checkGeneratedUnicodeResult(t, "official Unicode 17 line-break cases", stdout, exit)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases128To175Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 128, 176)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases176To223Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 176, 224)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases224To271Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 224, 272)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases272To319Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 272, 320)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases320To367Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 320, 368)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases368To415Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 368, 416)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases416To463Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 416, 464)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases464To511Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 464, 512)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases512To767Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 512, 768)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases768To1023Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 768, 1024)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1024To1279Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 1024, 1280)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1280To1535Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 1280, 1536)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1536To1791Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 1536, 1792)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1792To2047Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 1792, 2048)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2048To2303Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 2048, 2304)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2304To2559Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 2304, 2560)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2560To2815Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 2560, 2816)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2816To3071Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 2816, 3072)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3072To3327Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 3072, 3328)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3328To3583Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 3328, 3584)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3584To3839Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 3584, 3840)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3840To4095Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 3840, 4096)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4096To4351Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 4096, 4352)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4352To4607Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 4352, 4608)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4608To4863Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 4608, 4864)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4864To5119Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 4864, 5120)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5120To5375Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 5120, 5376)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5376To5631Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 5376, 5632)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5632To5887Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 5632, 5888)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5888To6143Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 5888, 6144)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases6144To6399Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 6144, 6400)
}

func TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime(t *testing.T) {
	t.Parallel()
	requireExhaustiveUnicodeTier(t)
	facts := startUnicodeCheckerFacts(t, "line-break", unicodeLineBreakFixture)
	cases := loadLineBreakCasesFor(t, 0, facts)
	if len(cases) != unicode17LineBreakCaseCount {
		t.Fatalf("loaded %d LineBreakTest cases, want %d", len(cases), unicode17LineBreakCaseCount)
	}
	path := lineBreakConformanceSuite.executable(t)
	if !t.Run("failure-status", func(t *testing.T) {
		checkLineBreakConformanceFailureStatus(t, path, cases, facts)
	}) {
		return
	}
	runUnicodeConformanceBatches(t, path, 0, len(cases), func(t *testing.T, start, end int) []byte {
		return lineBreakConformanceFrame(t, start, cases[start:end])
	}, facts)
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3072To3086Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 3072, 3087)
}

func TestSurfaceTextUnicode17LineBreakMandatoryCase3312Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 3312, 3313)
}

func TestSurfaceTextUnicode17LineBreakWordInitialHyphenCombiningCase7178Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 7178, 7179)
}

func TestSurfaceTextUnicode17LineBreakStartFinalQuoteCase13800Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 13800, 13801)
}

func TestSurfaceTextUnicode17LineBreakStandaloneSolidusNumberCase15624Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 15624, 15625)
}

func TestSurfaceTextUnicode17LineBreakRegionalIndicatorCombiningCase17922Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 17922, 17923)
}

func TestSurfaceTextUnicode17LineBreakLeadingJoinerCase18776Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 18776, 18777)
}

func TestSurfaceTextUnicode17LineBreakNumericExpressionCase19165Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 19165, 19166)
}

func TestSurfaceTextUnicode17LineBreakBalineseConjunctCase19302Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 19302, 19303)
}

func TestSurfaceTextUnicode17LineBreakFrenchQuotationCase19309Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 19309, 19310)
}

func TestSurfaceTextUnicode17LineBreakFrenchParagraphCase19311Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 19311, 19312)
}

func TestSurfaceTextUnicode17LineBreakNumericPostfixCase19317Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 19317, 19318)
}

func TestSurfaceTextUnicode17LineBreakInitialQuotationCase196Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 196, 197)
}

func TestSurfaceTextUnicode17LineBreakFinalQuotationCase200Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 200, 201)
}

func TestSurfaceTextUnicode17LineBreakExtendedPictographicCase240Runtime(t *testing.T) {
	t.Parallel()
	runOfficialLineBreakRange(t, 240, 241)
}

func runOfficialLineBreakRange(t *testing.T, first, end int) {
	t.Helper()
	cases := loadLineBreakCases(t, end)[first:]
	checkUnicodeRowsPassed(
		t, lineBreakConformanceSuite.executable(t), ordinaryLineBreakConformanceFrame(t, first, cases),
		end-first,
	)
}

func generatedUnicodeLineBreakSource(first int, cases []lineBreakCase) string {
	var src strings.Builder
	src.WriteString("module app.main\nimport lib.core.text as text\n\n")
	src.WriteString(unicodeConformanceStatus)
	for caseIndex, testCase := range cases {
		scalarCount := len(testCase.breaks) - 1
		fmt.Fprintf(&src, "func line_case_%d() -> Int\nuses alloc, mem:\n", caseIndex)
		fmt.Fprintf(&src, "    var storage: []u8 = core.make_u8(%d)\n", len(testCase.bytes))
		fmt.Fprintf(&src, "    var input: []u8 = core.make_u8(%d)\n", len(testCase.bytes))
		for index, value := range testCase.bytes {
			fmt.Fprintf(&src, "    input[%d] = %d\n", index, value)
		}
		src.WriteString("    var buf: text.TextBuffer = text.buffer_init(storage)\n")
		src.WriteString("    var cursor: text.TextCursor = text.caret_start(buf)\n")
		fmt.Fprintf(&src, "    let inserted: text.TextEditResult = text.insert_bytes(buf, cursor, __method.borrow(input.window(0, %d)))\n", len(testCase.bytes))
		fmt.Fprintf(&src, "    var scalars: []i32 = core.make_i32(%d)\n", (scalarCount+1)*2)
		fmt.Fprintf(&src, "    var classes: []i32 = core.make_i32(%d)\n", scalarCount)
		fmt.Fprintf(&src, "    var boundaries: []i32 = core.make_i32(%d)\n", scalarCount+1)
		src.WriteString("    var workspace: text.LineBreakWorkspace = text.line_break_workspace(scalars, classes, boundaries)\n")
		src.WriteString("    let result: text.LineBreakResult = text.line_break_resolve(buf, workspace)\n")
		fmt.Fprintf(&src, "    if !inserted.ok || !result.ok || result.scalar_count != %d:\n        return 1\n", scalarCount)
		for boundary, expected := range testCase.breaks {
			kind := "text.line_break_prohibited()"
			if expected {
				kind = "text.line_break_allowed()"
			}
			if expected && boundary > 0 && isMandatoryLineBreakCodepoint(testCase.codepoints[boundary-1]) {
				kind = "text.line_break_mandatory()"
			}
			if boundary == scalarCount {
				kind = "text.line_break_mandatory()"
			}
			fmt.Fprintf(&src, "    if workspace.breaks[%d] != %s:\n        return %d\n", boundary, kind, boundary+2)
		}
		src.WriteString("    return 0\n\n")
	}
	writeGeneratedUnicodeMain(&src, "line_case", first, len(cases))
	return src.String()
}

func writeGeneratedUnicodeMain(src *strings.Builder, function string, first, count int) {
	src.WriteString("func main() -> Int\nuses alloc, io, mem:\n")
	for index := range count {
		fmt.Fprintf(src, "    let result_%d: Int = %s_%d()\n", index, function, index)
		fmt.Fprintf(src, "    if result_%d != 0:\n        return write_status(1, %d, result_%d)\n",
			index, first+index, index)
	}
	src.WriteString("    return 42\n")
}

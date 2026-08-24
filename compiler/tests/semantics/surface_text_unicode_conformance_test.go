package compiler_test

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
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

func loadBidiCharacterCases(t *testing.T, maximum int) []bidiCharacterCase {
	t.Helper()
	file, err := os.Open(testkit.RepoPath(t, "tools", "unicodegen", "testdata", "17.0.0", "BidiCharacterTest.txt.gz"))
	if err != nil {
		t.Fatal(err)
	}
	decompressed, err := gzip.NewReader(file)
	if err != nil {
		file.Close()
		t.Fatal(err)
	}
	defer file.Close()
	defer decompressed.Close()
	var cases []bidiCharacterCase
	scanner := bufio.NewScanner(decompressed)
	for scanner.Scan() && (maximum <= 0 || len(cases) < maximum) {
		line := strings.TrimSpace(strings.SplitN(scanner.Text(), "#", 2)[0])
		if line == "" {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) != 5 {
			t.Fatalf("malformed BidiCharacterTest line %q", line)
		}
		var testCase bidiCharacterCase
		for _, token := range strings.Fields(fields[0]) {
			value, err := strconv.ParseInt(token, 16, 32)
			if err != nil {
				t.Fatal(err)
			}
			testCase.bytes = append(testCase.bytes, []byte(string(rune(value)))...)
		}
		testCase.paragraphLevel, _ = strconv.Atoi(strings.TrimSpace(fields[1]))
		testCase.resolvedLevel, _ = strconv.Atoi(strings.TrimSpace(fields[2]))
		for _, token := range strings.Fields(fields[3]) {
			if token == "x" {
				testCase.levels = append(testCase.levels, -1)
				continue
			}
			value, _ := strconv.Atoi(token)
			testCase.levels = append(testCase.levels, value)
		}
		for _, token := range strings.Fields(fields[4]) {
			value, _ := strconv.Atoi(token)
			testCase.order = append(testCase.order, value)
		}
		cases = append(cases, testCase)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if maximum > 0 && len(cases) != maximum {
		t.Fatalf("loaded %d BidiCharacterTest cases, want %d", len(cases), maximum)
	}
	return cases
}

func loadLineBreakCases(t *testing.T, maximum int) []lineBreakCase {
	t.Helper()
	file, err := os.Open(testkit.RepoPath(t, "tools", "unicodegen", "testdata", "17.0.0", "LineBreakTest.txt.gz"))
	if err != nil {
		t.Fatal(err)
	}
	decompressed, err := gzip.NewReader(file)
	if err != nil {
		file.Close()
		t.Fatal(err)
	}
	defer file.Close()
	defer decompressed.Close()
	var cases []lineBreakCase
	scanner := bufio.NewScanner(decompressed)
	for scanner.Scan() && (maximum <= 0 || len(cases) < maximum) {
		line := strings.TrimSpace(strings.SplitN(scanner.Text(), "#", 2)[0])
		if line == "" {
			continue
		}
		tokens := strings.Fields(line)
		var testCase lineBreakCase
		for index := 0; index < len(tokens); {
			if tokens[index] != "÷" && tokens[index] != "×" {
				t.Fatalf("invalid LineBreakTest marker %q", tokens[index])
			}
			testCase.breaks = append(testCase.breaks, tokens[index] == "÷")
			index++
			if index >= len(tokens) {
				break
			}
			value, err := strconv.ParseInt(tokens[index], 16, 32)
			if err != nil {
				t.Fatal(err)
			}
			codepoint := rune(value)
			testCase.codepoints = append(testCase.codepoints, codepoint)
			testCase.bytes = append(testCase.bytes, []byte(string(codepoint))...)
			index++
		}
		cases = append(cases, testCase)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if maximum > 0 && len(cases) != maximum {
		t.Fatalf("loaded %d LineBreakTest cases, want %d", len(cases), maximum)
	}
	return cases
}

func TestSurfaceTextUnicode17OfficialBidiExamplesRuntime(t *testing.T) {
	runSurfaceTextUnicode17BidiCases(t, loadBidiCharacterCases(t, 12))
}

func TestSurfaceTextUnicode17BidiIsolatingRunCase12Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 13)
	runSurfaceTextUnicode17BidiCases(t, cases[12:13])
}

func TestSurfaceTextUnicode17BidiNestedOverrideBracketCase22Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 23)
	runSurfaceTextUnicode17BidiCases(t, cases[22:23])
}

func TestSurfaceTextUnicode17BidiNestedIsolateCase24Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 25)
	runSurfaceTextUnicode17BidiCases(t, cases[24:25])
}

func TestSurfaceTextUnicode17BidiRemovedJoinerNSMCase38Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 39)
	runSurfaceTextUnicode17BidiCases(t, cases[38:39])
}

func TestSurfaceTextUnicode17BidiBracketDepthCase48Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 49)
	runSurfaceTextUnicode17BidiCases(t, cases[48:49])
}

func TestSurfaceTextUnicode17BidiEmbeddedHebrewCase81Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 82)
	runSurfaceTextUnicode17BidiCases(t, cases[81:82])
}

func TestSurfaceTextUnicode17BidiDeepNestedBracketCase103Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 104)
	runSurfaceTextUnicode17BidiCases(t, cases[103:104])
}

func TestSurfaceTextUnicode17BidiCanonicalBracketCase225Runtime(t *testing.T) {
	cases := loadBidiCharacterCases(t, 226)
	runSurfaceTextUnicode17BidiCases(t, cases[225:226])
}

func TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime(t *testing.T) {
	if os.Getenv("TETRA_SURFACE2_EXHAUSTIVE_UNICODE") != "1" {
		t.Skip("set TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1 for the release conformance gate")
	}
	cases := loadBidiCharacterCases(t, 0)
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
	for start := startCase; start < endCase; start += 128 {
		end := start + 128
		if end > endCase {
			end = endCase
		}
		if !t.Run(fmt.Sprintf("%05d-%05d", start, end-1), func(t *testing.T) {
			runSurfaceTextUnicode17BidiCases(t, cases[start:end])
		}) {
			return
		}
	}
}

func runSurfaceTextUnicode17BidiCases(t *testing.T, cases []bidiCharacterCase) {
	t.Helper()
	var src strings.Builder
	src.WriteString("module app.main\nimport lib.core.text as text\n\n")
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
			if len(cases) == 1 {
				fmt.Fprintf(&src, "    if workspace.visual[%d] != %d:\n        return %d + workspace.visual[%d] * 4 + workspace.scratch[%d]\n", index*2, level, 65+(index+1)*16, index*2, index)
			} else {
				fmt.Fprintf(&src, "    if workspace.visual[%d] != %d:\n        return %d\n", index*2, level, index+2)
			}
		}
		for index, order := range testCase.order {
			fmt.Fprintf(&src, "    if workspace.visual[%d] != %d:\n        return %d\n", index*2+1, order, index+len(testCase.levels)+2)
		}
		src.WriteString("    return 0\n\n")
	}
	src.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for caseIndex := range cases {
		fmt.Fprintf(&src, "    let result_%d: Int = bidi_case_%d()\n", caseIndex, caseIndex)
		if len(cases) == 1 {
			fmt.Fprintf(&src, "    if result_%d != 0:\n        return result_%d\n", caseIndex, caseIndex)
		} else {
			fmt.Fprintf(&src, "    if result_%d != 0:\n        return %d\n", caseIndex, caseIndex+1)
		}
	}
	src.WriteString("    return 42\n")

	stdout, exitCode := buildAndRunSurfaceText(t, src.String())
	if stdout != "" || exitCode != 42 {
		t.Fatalf("official Unicode 17 bidi examples mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceTextUnicode17OfficialLineBreakCasesRuntime(t *testing.T) {
	runSurfaceTextUnicode17LineBreakCases(t, loadLineBreakCases(t, 128))
}

func TestSurfaceTextUnicode17OfficialLineBreakCases128To175Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 176)
	runSurfaceTextUnicode17LineBreakCases(t, cases[128:176])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases176To223Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 224)
	runSurfaceTextUnicode17LineBreakCases(t, cases[176:224])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases224To271Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 272)
	runSurfaceTextUnicode17LineBreakCases(t, cases[224:272])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases272To319Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 320)
	runSurfaceTextUnicode17LineBreakCases(t, cases[272:320])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases320To367Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 368)
	runSurfaceTextUnicode17LineBreakCases(t, cases[320:368])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases368To415Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 416)
	runSurfaceTextUnicode17LineBreakCases(t, cases[368:416])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases416To463Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 464)
	runSurfaceTextUnicode17LineBreakCases(t, cases[416:464])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases464To511Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 512)
	runSurfaceTextUnicode17LineBreakCases(t, cases[464:512])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases512To767Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 768)
	runSurfaceTextUnicode17LineBreakCases(t, cases[512:768])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases768To1023Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 1024)
	runSurfaceTextUnicode17LineBreakCases(t, cases[768:1024])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1024To1279Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 1280)
	runSurfaceTextUnicode17LineBreakCases(t, cases[1024:1280])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1280To1535Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 1536)
	runSurfaceTextUnicode17LineBreakCases(t, cases[1280:1536])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1536To1791Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 1792)
	runSurfaceTextUnicode17LineBreakCases(t, cases[1536:1792])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases1792To2047Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 2048)
	runSurfaceTextUnicode17LineBreakCases(t, cases[1792:2048])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2048To2303Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 2304)
	runSurfaceTextUnicode17LineBreakCases(t, cases[2048:2304])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2304To2559Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 2560)
	runSurfaceTextUnicode17LineBreakCases(t, cases[2304:2560])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2560To2815Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 2816)
	runSurfaceTextUnicode17LineBreakCases(t, cases[2560:2816])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases2816To3071Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 3072)
	runSurfaceTextUnicode17LineBreakCases(t, cases[2816:3072])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3072To3327Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 3328)
	runSurfaceTextUnicode17LineBreakCases(t, cases[3072:3328])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3328To3583Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 3584)
	runSurfaceTextUnicode17LineBreakCases(t, cases[3328:3584])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3584To3839Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 3840)
	runSurfaceTextUnicode17LineBreakCases(t, cases[3584:3840])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3840To4095Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 4096)
	runSurfaceTextUnicode17LineBreakCases(t, cases[3840:4096])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4096To4351Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 4352)
	runSurfaceTextUnicode17LineBreakCases(t, cases[4096:4352])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4352To4607Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 4608)
	runSurfaceTextUnicode17LineBreakCases(t, cases[4352:4608])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4608To4863Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 4864)
	runSurfaceTextUnicode17LineBreakCases(t, cases[4608:4864])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases4864To5119Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 5120)
	runSurfaceTextUnicode17LineBreakCases(t, cases[4864:5120])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5120To5375Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 5376)
	runSurfaceTextUnicode17LineBreakCases(t, cases[5120:5376])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5376To5631Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 5632)
	runSurfaceTextUnicode17LineBreakCases(t, cases[5376:5632])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5632To5887Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 5888)
	runSurfaceTextUnicode17LineBreakCases(t, cases[5632:5888])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases5888To6143Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 6144)
	runSurfaceTextUnicode17LineBreakCases(t, cases[5888:6144])
}

func TestSurfaceTextUnicode17OfficialLineBreakCases6144To6399Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 6400)
	runSurfaceTextUnicode17LineBreakCases(t, cases[6144:6400])
}

func TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime(t *testing.T) {
	cases := loadLineBreakCases(t, 0)
	if len(cases) != unicode17LineBreakCaseCount {
		t.Fatalf("loaded %d LineBreakTest cases, want %d", len(cases), unicode17LineBreakCaseCount)
	}
	const workerCount = 4
	for worker := 0; worker < workerCount; worker++ {
		worker := worker
		t.Run(fmt.Sprintf("worker-%d", worker), func(t *testing.T) {
			t.Parallel()
			session := compiler.NewIncrementalBuildSession()
			root := t.TempDir()
			build := func(t *testing.T, src string) (string, int) {
				return buildAndRunSurfaceTextWithSession(t, src, session, root)
			}
			for start := worker * 256; start < len(cases); start += workerCount * 256 {
				end := start + 256
				if end > len(cases) {
					end = len(cases)
				}
				if !t.Run(fmt.Sprintf("%05d-%05d", start, end-1), func(t *testing.T) {
					runSurfaceTextUnicode17LineBreakCasesWithBuilder(
						t,
						cases[start:end],
						build,
					)
				}) {
					return
				}
			}
		})
	}
}

func TestSurfaceTextUnicode17OfficialLineBreakCases3072To3086Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 3087)
	runSurfaceTextUnicode17LineBreakCases(t, cases[3072:3087])
}

func TestSurfaceTextUnicode17LineBreakMandatoryCase3312Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 3313)
	runSurfaceTextUnicode17LineBreakCases(t, cases[3312:3313])
}

func TestSurfaceTextUnicode17LineBreakWordInitialHyphenCombiningCase7178Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 7179)
	runSurfaceTextUnicode17LineBreakCases(t, cases[7178:7179])
}

func TestSurfaceTextUnicode17LineBreakStartFinalQuoteCase13800Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 13801)
	runSurfaceTextUnicode17LineBreakCases(t, cases[13800:13801])
}

func TestSurfaceTextUnicode17LineBreakStandaloneSolidusNumberCase15624Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 15625)
	runSurfaceTextUnicode17LineBreakCases(t, cases[15624:15625])
}

func TestSurfaceTextUnicode17LineBreakRegionalIndicatorCombiningCase17922Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 17923)
	runSurfaceTextUnicode17LineBreakCases(t, cases[17922:17923])
}

func TestSurfaceTextUnicode17LineBreakLeadingJoinerCase18776Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 18777)
	runSurfaceTextUnicode17LineBreakCases(t, cases[18776:18777])
}

func TestSurfaceTextUnicode17LineBreakNumericExpressionCase19165Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 19166)
	runSurfaceTextUnicode17LineBreakCases(t, cases[19165:19166])
}

func TestSurfaceTextUnicode17LineBreakBalineseConjunctCase19302Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 19303)
	runSurfaceTextUnicode17LineBreakCases(t, cases[19302:19303])
}

func TestSurfaceTextUnicode17LineBreakFrenchQuotationCase19309Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 19310)
	runSurfaceTextUnicode17LineBreakCases(t, cases[19309:19310])
}

func TestSurfaceTextUnicode17LineBreakFrenchParagraphCase19311Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 19312)
	runSurfaceTextUnicode17LineBreakCases(t, cases[19311:19312])
}

func TestSurfaceTextUnicode17LineBreakNumericPostfixCase19317Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 19318)
	runSurfaceTextUnicode17LineBreakCases(t, cases[19317:19318])
}

func TestSurfaceTextUnicode17LineBreakInitialQuotationCase196Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 197)
	runSurfaceTextUnicode17LineBreakCases(t, cases[196:197])
}

func TestSurfaceTextUnicode17LineBreakFinalQuotationCase200Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 201)
	runSurfaceTextUnicode17LineBreakCases(t, cases[200:201])
}

func TestSurfaceTextUnicode17LineBreakExtendedPictographicCase240Runtime(t *testing.T) {
	cases := loadLineBreakCases(t, 241)
	runSurfaceTextUnicode17LineBreakCases(t, cases[240:241])
}

func runSurfaceTextUnicode17LineBreakCases(t *testing.T, cases []lineBreakCase) {
	runSurfaceTextUnicode17LineBreakCasesWithBuilder(
		t,
		cases,
		buildAndRunSurfaceText,
	)
}

func runSurfaceTextUnicode17LineBreakCasesWithBuilder(
	t *testing.T,
	cases []lineBreakCase,
	build func(*testing.T, string) (string, int),
) {
	t.Helper()
	var src strings.Builder
	src.WriteString("module app.main\nimport lib.core.text as text\n\n")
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
	src.WriteString("func main() -> Int\nuses alloc, mem:\n")
	for caseIndex := range cases {
		fmt.Fprintf(&src, "    let result_%d: Int = line_case_%d()\n", caseIndex, caseIndex)
		if len(cases) <= 15 {
			fmt.Fprintf(&src, "    if result_%d != 0:\n        return %d + result_%d\n", caseIndex, caseIndex*16, caseIndex)
		} else {
			// Shards are capped at 256 cases, so the process status identifies the
			// local failing case (status 0 denotes the final case). A focused
			// <=15-case regression above retains the exact boundary mismatch.
			fmt.Fprintf(&src, "    if result_%d != 0:\n        return %d\n", caseIndex, caseIndex+1)
		}
	}
	src.WriteString("    return 42\n")

	stdout, exitCode := build(t, src.String())
	if stdout != "" || exitCode != 42 {
		t.Fatalf("official Unicode 17 line-break cases mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

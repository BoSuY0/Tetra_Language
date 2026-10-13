package compiler_test

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
)

func TestFormatSourceInlineCommentsPreserveSemanticsAndPlacement(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{
			name: "headers_and_modifiers",
			source: `module app.comments // module
import lib.core.io as io // import

func main()->Int uses io noalloc: // function
    let result:Int=42 // local
    if result == 42: // condition
        return result // result
    return 0 // fallback
`,
			want: []string{
				"module app.comments // module",
				"import lib.core.io as io // import",
				"noalloc: // function",
				"let result: Int = 42 // local",
				"if result == 42: // condition",
				"return result // result",
				"return 0 // fallback",
			},
		},
		{
			name: "strings_and_crlf",
			source: "func main()->String: // entry\r\n" +
				"    return \"https://example.test/шлях /* text */ \\\" // 💙\" // actual\r\n",
			want: []string{
				`return "https://example.test/шлях /* text */ \" // 💙" // actual`,
			},
		},
		{
			name: "block_prefixes_and_multiple_comments",
			source: `/* module */ func main()->Int: /* header */
    /* local */ let value:Int=1 /* left */ + /* right */ 2 /* value */ // total
    return value /* result */
`,
			want: []string{
				"/* module */ func main() -> Int: /* header */",
				"/* local */ let value: Int = 1 /* left */ + /* right */ 2 /* value */ // total",
				"return value /* result */",
			},
		},
		{
			name: "multiline_block_in_expression",
			source: `func main()->Int:
    return 1 /* first line
        second line */ + 2 // total
`,
			want: []string{"/* first line\n        second line */", "+ 2 // total"},
		},
		{
			name: "multiline_arguments",
			source: `func main()->Int:
    return sum(
        first: 1, // first argument
        // second argument docs
        /* second argument */ second: 2 // last argument
    ) // whole call
`,
			want: []string{
				"first: 1, // first argument",
				"// second argument docs\n",
				"/* second argument */ second: 2 // last argument",
				") // whole call",
			},
		},
		{
			name: "expression_body_and_closure",
			source: `func add(a:Int,b:Int)->Int=a+b // addition

func main()->Int:
    let transform:ptr=fn(value:Int)->Int=value+1 // transformation
    return add(a:40,b:2) // answer
`,
			want: []string{
				"return a + b // addition",
				"return value + 1 // transformation",
				"return add(a: 40, b: 2) // answer",
			},
		},
		{
			name: "expression_body_separator_comments",
			source: `func answer()->Int= /* expression body */ 42

func main()->Int:
    let transform:ptr=fn(value:Int)->Int= /* closure body */ value+1
    return answer() // answer
`,
			want: []string{
				"func answer() -> Int: /* expression body */\n    return 42",
				"fn(value: Int) -> Int: /* closure body */\n        return value + 1",
			},
		},
		{
			name: "expression_body_separator_line_comment",
			source: `func answer()->Int= // expression body
    42
`,
			want: []string{"func answer() -> Int: // expression body\n    return 42"},
		},
		{
			name: "declaration_and_member_reordering",
			source: `struct State: // structure
  count:Int // count

enum Action: // action
  case increment // increment

state CounterState: // state
  var count:Int=0 // state count

view CounterView(state:CounterState): // view
  command increment: // command
    state.count=state.count+1 // update
  bind value:Int=state.count // value
  accessibility label:String="Count" // label
  event click -> increment // event
`,
			want: []string{
				"enum Action: // action",
				"case increment // increment",
				"struct State: // structure",
				"count: Int // count",
				"state CounterState: // state",
				"var count: Int = 0 // state count",
				"view CounterView(state: CounterState): // view",
				"command increment: // command",
				"state.count = state.count + 1 // update",
				"bind value: Int = state.count // value",
				"accessibility label: String = \"Count\" // label",
				"event click -> increment // event",
			},
		},
		{
			name: "repeated_statements_and_nested_blocks",
			source: `func first()->Int: // first declaration
    if true: // first branch
        let value:Int=1 // first local
        return value // first return
    let value:Int=1 // second local
    return value // second return

func second()->Int: // second declaration
    let value:Int=1 // third local
    return value // third return
`,
			want: []string{
				"        let value: Int = 1 // first local",
				"        return value // first return",
				"    let value: Int = 1 // second local",
				"    return value // second return",
				"func second() -> Int: // second declaration",
				"    let value: Int = 1 // third local",
				"    return value // third return",
			},
		},
		{
			name: "protocol_effect_order",
			source: `protocol Reader: // protocol
    func read(value:Int)->Int uses z, a // requirement
`,
			want: []string{"func read(value: Int) -> Int uses a, z // requirement"},
		},
		{
			name: "explicit_else_header",
			source: `func main()->Int:
    if true:
        return 0
    else: // preserve else boundary
        if false:
            return 1
        else:
            return 2
`,
			want: []string{"else: // preserve else boundary\n        if false:"},
		},
		{
			name: "comment_before_nested_else_if",
			source: `func main()->Int: // entry
    if true:
        return 0
    else:
        // nested condition
        if false:
            return 1
        else:
            return 2
`,
			want: []string{"else:\n        // nested condition\n        if false:"},
		},
		{
			name: "protocol_effect_block_anchor",
			source: `protocol Reader:
    func read(value:Int)->Int uses mem, io /* I/O effect */
`,
			want: []string{"uses io /* I/O effect */, mem"},
		},
		{
			name: "actor_methods",
			source: `actor Counter: // actor
    func read()->Int: // method
        return 42 // actor result
`,
			want: []string{"func read() -> Int: // method", "return 42 // actor result"},
		},
		{
			name:   "comments_at_eof",
			source: "func main()->Int:\n    return 42 // final",
			want:   []string{"return 42 // final\n"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			formatted := assertInlineCommentRoundTrip(t, test.source)
			for _, fragment := range test.want {
				if !strings.Contains(string(formatted), fragment) {
					t.Fatalf("missing %q in formatted source:\n%s", fragment, formatted)
				}
			}
			if strings.Contains(string(formatted), "\r") {
				t.Fatalf("CRLF was not normalized:\n%q", formatted)
			}
		})
	}
}

func TestFormatSourceInlineCommentsStayWithWrappedArguments(t *testing.T) {
	source := `func combine(
    firstArgumentWithLongName: Int, // first parameter
    secondArgumentWithLongName: Int, // second parameter
    thirdArgumentWithLongName: Int // final parameter
) -> Int: // signature
    return sum(
        firstArgumentWithLongName: firstArgumentWithLongName, // first value
        secondArgumentWithLongName: secondArgumentWithLongName, // second value
        thirdArgumentWithLongName: thirdArgumentWithLongName // final value
    ) // result
`
	formatted := assertInlineCommentRoundTrip(t, source)
	for _, fragment := range []string{
		"firstArgumentWithLongName: Int, // first parameter",
		"secondArgumentWithLongName: Int, // second parameter",
		"thirdArgumentWithLongName: Int // final parameter",
		") -> Int: // signature",
		"firstArgumentWithLongName: firstArgumentWithLongName, // first value",
		"secondArgumentWithLongName: secondArgumentWithLongName, // second value",
		"thirdArgumentWithLongName: thirdArgumentWithLongName // final value",
		") // result",
	} {
		if !strings.Contains(string(formatted), fragment) {
			t.Fatalf("missing %q in formatted source:\n%s", fragment, formatted)
		}
	}
}

func assertInlineCommentRoundTrip(t *testing.T, source string) []byte {
	t.Helper()
	before, err := compiler.ParseFile([]byte(source), "comments.t4")
	if err != nil {
		t.Fatalf("parse original: %v\n%s", err, source)
	}
	formatted, err := compiler.FormatSource([]byte(source), "comments.t4")
	if err != nil {
		t.Fatalf("format: %v\n%s", err, source)
	}
	after, err := compiler.ParseFile(formatted, "comments.t4")
	if err != nil {
		t.Fatalf("parse formatted: %v\n%s", err, formatted)
	}
	if got, want := fileSemanticSignature(t, after), fileSemanticSignature(t, before); got != want {
		t.Fatalf("semantic AST changed:\ngot  %s\nwant %s\n%s", got, want, formatted)
	}
	if !reflect.DeepEqual(formatCommentTexts(t, []byte(source)), formatCommentTexts(t, formatted)) {
		t.Fatalf("comment contents changed:\n%s", formatted)
	}
	twice, err := compiler.FormatSource(formatted, "comments.t4")
	if err != nil {
		t.Fatalf("format twice: %v\n%s", err, formatted)
	}
	if string(twice) != string(formatted) {
		t.Fatalf("format not idempotent:\nonce:\n%s\ntwice:\n%s", formatted, twice)
	}
	return formatted
}

func formatCommentTexts(t *testing.T, source []byte) []string {
	t.Helper()
	_, spans, err := frontend.MaskSourceComments(source, "comment_inventory.t4")
	if err != nil {
		t.Fatalf("scan comments: %v", err)
	}
	comments := make([]string, len(spans))
	for index, span := range spans {
		text := strings.ReplaceAll(string(source[span.Start:span.End]), "\r\n", "\n")
		comments[index] = strings.TrimSpace(text)
	}
	sort.Strings(comments)
	return comments
}

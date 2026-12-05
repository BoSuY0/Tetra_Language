package memory_test

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

var ownedStringSuccessorSourcesV8 = []struct {
	name, source string
}{
	{"struct_move_after_replacement_loop", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        var first: Box = Box(text: "abc".copy())
        let view: String = core.string_borrow(first.text)
        total = total + view.len - 3
        first.text = "defg".copy()
        let second: Box = first
        let copied: String = core.string_copy(second.text)
        total = total + copied.len - 4
        drop(copied)
        drop(second)
        i = i + 1
    return total
`},
	{"optional_none_after_replacement_loop", `func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        var text: String? = "abc".copy()
        text = "defg".copy()
        if let value = text:
            total = total + value.len - 4
        text = none
        drop(text)
        i = i + 1
    return total
`},
	{"fixed_array_local", `func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    return texts[0].len + texts[1].len - 7
`},
	{"fixed_array_borrow_and_overwrite", `func look(texts: borrow [2]String) -> Int:
    return texts[0].len + texts[1].len
func step() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    let next: String = "ijklm".copy()
    texts[0] = next
    return look(texts) - 9
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        total = total + step()
        i = i + 1
    return total
`},
	{"borrow_string_copy", `func look(text: borrow String) -> Int:
    return text.len - 3
func main() -> Int uses alloc, mem:
    return look("abc".copy())
`},
	{"borrow_string_statement", `func look(text: borrow String) -> Int:
    return text.len
func main() -> Int uses alloc, mem:
    let result: Int = look("abc".copy())
    return result - 3
`},
	{"borrow_string_throwing_producer", `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "abc".copy()
func look(text: borrow String) -> Int:
    return text.len
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    return look(try make(fail))
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            3
        total = total + result - 3
        i = i + 1
    return total
`},
	{"borrow_string_throwing_callee", `enum Fault:
    case failed
func look(text: borrow String, fail: Bool) -> Int throws Fault:
    if fail:
        throw Fault.failed
    return text.len
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    return try look("abc".copy(), fail)
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            3
        total = total + result - 3
        i = i + 1
    return total
`},
	{"nested_throwing_struct", `enum Fault:
    case failed
struct Pair:
    first: String
    second: String
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "defg".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let pair: Pair = Pair(first: "abc".copy(), second: try make(fail))
    return pair.first.len + pair.second.len - 7
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            0
        total = total + result
        i = i + 1
    return total
`},
	{"nested_throwing_enum", `enum Fault:
    case failed
enum Text:
    case empty
    case pair(String, String)
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "defg".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let text: Text = Text.pair("abc".copy(), try make(fail))
    match text:
    case Text.pair(first, second):
        return first.len + second.len - 7
    case Text.empty:
        return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            0
        total = total + result
        i = i + 1
    return total
`},
	{"nested_throwing_optional", `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "abc".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let text: String? = try make(fail)
    if let value = text:
        return value.len - 3
    return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            0
        total = total + result
        i = i + 1
    return total
`},
	{"nested_throwing_struct_overwrite", `enum Fault:
    case failed
struct Pair:
    first: String
    second: String
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "defg".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    var pair: Pair = Pair(first: "old".copy(), second: "old".copy())
    pair = Pair(first: "abc".copy(), second: try make(fail))
    return pair.first.len + pair.second.len - 7
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            0
        total = total + result
        i = i + 1
    return total
`},
	{"fixed_array_take_restore", `func step() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    let next: String = "ijklm".copy()
    let taken: String = texts[0]
    texts[0] = next
    let copied: String = core.string_copy(taken)
    return taken.len + copied.len + texts[0].len + texts[1].len - 15
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        total = total + step()
        i = i + 1
    return total
`},
	{"borrow_string_literal_sibling", `func look(text: borrow String, suffix: borrow String) -> Int:
    return text.len + suffix.len - 7
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = look("abc".copy(), "defg")
        total = total + result
        i = i + 1
    return total
`},
}

func TestOwnedStringSuccessorCheckedV8(t *testing.T) {
	t.Parallel()
	for _, test := range ownedStringSuccessorSourcesV8 {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkOwnedStringAggregateV7(test.source, true)
			if err != nil {
				t.Fatalf("check: %v", err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("PLIR: %v", err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				for _, fn := range program.Funcs {
					projection := struct {
						Ops      []plir.Operation
						Values   []plir.Value
						Bindings []plir.ReleaseBindingV1
					}{fn.Ops, fn.Values, fn.ReleaseBindings}
					data, _ := json.Marshal(projection)
					t.Log(string(data))
				}
				t.Fatalf("verify: %v", err)
			}
		})
	}
}

func TestOwnedStringSuccessorNativeV8(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native successor evidence requires linux-x64")
	}
	for _, test := range ownedStringSuccessorSourcesV8 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, "string-successor-"+test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
		})
	}
}

func TestOwnedStringSuccessorRefusalsV8(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, diagnostic string }{
		{"borrow_escape", `func view(text: borrow String) -> borrow String:
    return text
func main() -> Int uses alloc, mem:
    let text: String = view("abc".copy())
    return text.len
`, "scalar borrow callee"},
		{"two_borrow_temporaries", `func look(a: borrow String, b: borrow String) -> Int:
    return a.len + b.len
func main() -> Int uses alloc, mem:
    return look("abc".copy(), "def".copy())
`, "one owner and read-only sibling arguments"},
		{"fixed_array_length", `func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(3)
    return 0
`, "exact length"},
		{"fixed_array_wrong_length_move", `func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let other: [3]String = texts
    return 0
`, "exact [3]String"},
		{"nested_owned_error", `enum Fault:
    case held(String)
struct Box:
    text: String
func make(text: consume String) -> String throws Fault:
    return text
func main() -> Int throws Fault uses alloc, mem:
    let text: String = "abc".copy()
    let box: Box = Box(text: try make(text))
    return 0
`, "error release ABI proof"},
		{"nested_async_caller", `enum Fault:
    case failed
struct Box:
    text: String
func make() -> String throws Fault uses alloc, mem:
    return "abc".copy()
async func step() -> Int throws Fault uses alloc, mem:
    let box: Box = Box(text: try make())
    return 0
func main() -> Int:
    return 0
`, "private synchronous constructor frame"},
		{"nested_inout_owner_argument", `enum Fault:
    case failed
struct Box:
    text: String
func make(source: inout String) -> String throws Fault uses alloc, mem:
    return core.string_copy(source)
func main() -> Int throws Fault uses alloc, mem:
    let box: Box = Box(text: try make("abc".copy()))
    return 0
`, "paired value/token transaction proof"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkOwnedStringAggregateV7(test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

func TestOwnedStringNestedBirthSourceCopyV8(t *testing.T) {
	t.Parallel()
	source := ""
	for _, test := range ownedStringSuccessorSourcesV8 {
		if test.name == "nested_throwing_struct" {
			source = test.source
		}
	}
	file, err := frontend.ParseFile([]byte(source), "string-source-copy-v8.tetra")
	if err != nil {
		t.Fatal(err)
	}
	var original *frontend.FuncDecl
	for _, fn := range file.Funcs {
		if fn.Name == "step" {
			original = fn
		}
	}
	if original == nil || len(original.Body) != 2 {
		t.Fatal("fixture has no direct two-statement constructor frame")
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(original.Body) != 2 {
		t.Fatal("staging changed the source function body")
	}
	literal := original.Body[0].(*frontend.LetStmt).Value.(*frontend.StructLitExpr)
	if _, tried := literal.Fields[1].Value.(*frontend.TryExpr); !tried {
		t.Fatal("staging changed the source constructor")
	}
	for _, fn := range checked.Funcs {
		if fn.Name == "step" && fn.Decl != original && len(fn.Decl.Body) == 4 {
			return
		}
	}
	t.Fatal("checked function has no private staged constructor")
}

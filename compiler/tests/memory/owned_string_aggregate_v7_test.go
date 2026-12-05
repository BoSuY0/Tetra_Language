package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

var ownedStringAggregateSourcesV7 = []struct {
	name, source string
}{
	{"optional_copy", `func main() -> Int uses alloc, mem:
    let s: String? = "abc".copy()
    return 0
`},
	{"struct_copy", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    let box: Box = Box(text: "abc".copy())
    return box.text.len - 3
`},
	{"struct_named_move", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let box: Box = Box(text: text)
    return box.text.len - 3
`},
	{"enum_copy", `enum Text:
    case empty
    case held(String)
func main() -> Int uses alloc, mem:
    let text: Text = Text.held("abc".copy())
    match text:
    case Text.held(s):
        return s.len - 3
    case Text.empty:
        return 1
`},
	{"optional_drop", `func main() -> Int uses alloc, mem:
    let s: String? = "abc".copy()
    drop(s)
    return 0
`},
	{"struct_drop", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    let box: Box = Box(text: "abc".copy())
    drop(box)
    return 0
`},
	{"struct_overwrite", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var box: Box = Box(text: "abc".copy())
    box.text = "defg".copy()
    return box.text.len - 4
`},
	{"optional_overwrite", `func main() -> Int uses alloc, mem:
    var text: String? = "abc".copy()
    text = "defg".copy()
    if let s = text:
        return s.len - 4
    return 1
`},
	{"collection", `func main() -> Int uses alloc, mem:
    var texts: []String = core.collection_new<String>(1)
    let first: String = "abc".copy()
    texts[0] = first
    let value: String = texts[0]
    let result: Int = value.len - 3
    drop(value)
    drop(texts)
    return result
`},
	{"struct_move", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    let first: Box = Box(text: "abc".copy())
    let second: Box = first
    return second.text.len - 3
`},
	{"field_explicit_copy", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    let box: Box = Box(text: "abc".copy())
    let copied: String = core.string_copy(box.text)
    return copied.len + box.text.len - 6
`},
	{"enum_overwrite", `enum Text:
    case empty
    case held(String)
func main() -> Int uses alloc, mem:
    var text: Text = Text.held("abc".copy())
    text = Text.held("defg".copy())
    match text:
    case Text.held(s):
        return s.len - 4
    case Text.empty:
        return 1
`},
	{"optional_none_overwrite", `func main() -> Int uses alloc, mem:
    var text: String? = "abc".copy()
    text = none
    return 0
`},
	{"struct_result", `struct Box:
    text: String
func make() -> Box uses alloc, mem:
    return Box(text: "abc".copy())
func main() -> Int uses alloc, mem:
    let box: Box = make()
    return box.text.len - 3
`},
	{"consume_struct_result", `struct Box:
    text: String
func wrap(box: consume Box) -> Box:
    return box
func main() -> Int uses alloc, mem:
    let first: Box = Box(text: "abc".copy())
    let second: Box = wrap(first)
    return second.text.len - 3
`},
	{"named_string_struct_result", `struct Box:
    text: String
func make() -> Box uses alloc, mem:
    let text: String = "abc".copy()
    return Box(text: text)
func main() -> Int uses alloc, mem:
    let box: Box = make()
    return box.text.len - 3
`},
	{"collection_overwrite", `func main() -> Int uses alloc, mem:
    var texts: []String = core.collection_new<String>(1)
    let first: String = "abc".copy()
    texts[0] = first
    let next: String = "defg".copy()
    texts[0] = next
    let result: String = texts[0]
    return result.len - 4
`},
	{"optional_result", `func make() -> String? uses alloc, mem:
    return "abc".copy()
func main() -> Int uses alloc, mem:
    let text: String? = make()
    if let s = text:
        return s.len - 3
    return 1
`},
	{"enum_result", `enum Text:
    case empty
    case held(String)
func make() -> Text uses alloc, mem:
    return Text.held("abc".copy())
func main() -> Int uses alloc, mem:
    let text: Text = make()
    match text:
    case Text.held(s):
        return s.len - 3
    case Text.empty:
        return 1
`},
	{"field_view_last_use", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var box: Box = Box(text: "abc".copy())
    let view: String = core.string_borrow(box.text)
    let result: Int = view.len - 3
    box.text = "defg".copy()
    return result + box.text.len - 4
`},
	{"struct_overwrite_loop", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var box: Box = Box(text: "abc".copy())
        box.text = "defg".copy()
        drop(box)
        i = i + 1
    return 0
`},
	{"optional_overwrite_loop", `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var text: String? = "abc".copy()
        text = "defg".copy()
        drop(text)
        i = i + 1
    return 0
`},
}

func TestOwnedStringAggregateNativeV7(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range ownedStringAggregateSourcesV7 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, "owned-string-"+test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
		})
	}
}

func TestOwnedStringAggregateRefusalsV7(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source, diagnostic string
	}{
		{"frame_borrow", `struct Box:
    text: String
func bad() -> borrow Box uses alloc, mem:
    let box: Box = Box(text: "abc".copy())
    return box
func main() -> Int:
    return 0
`, "borrow result requires caller storage"},
		{"consumed_borrow", `struct Box:
    text: String
func bad(box: consume Box) -> borrow Box:
    return box
func main() -> Int:
    return 0
`, "borrow result requires caller storage"},
		{"moved_source", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let box: Box = Box(text: text)
    return text.len
`, "cannot use consumed value 'text'"},
		{"mixed_return", `struct Pair:
    first: String
    second: String
func bad(view: borrow String) -> Pair uses alloc, mem:
    return Pair(first: "abc".copy(), second: view)
func main() -> Int:
    return 0
`, "owned String aggregate return requires owned authority"},
		{"borrow_temporary", `func look(text: borrow String) -> Int:
    return text.len
func main() -> Int uses alloc, mem:
    return look("abc".copy()) + 1
`, "owned String borrow temporary requires a direct scalar statement"},
		{"duplicate_source", `struct Pair:
    first: String
    second: String
func main() -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let pair: Pair = Pair(first: text, second: text)
    return pair.first.len
`, "owned String constructor moves source 'text' more than once"},
		{"frame_return_view", `struct Box:
    text: String
func bad() -> Box uses alloc, mem:
    let text: String = "abc".copy()
    return Box(text: core.string_borrow(text))
func main() -> Int:
    return 0
`, "borrowed"},
		{"string_array_callback", `func bad(texts: borrow [2]String) -> Int:
    return 0
func main() -> Int:
    let callback: fn([2]String) -> Int = bad
    return 0
`, "fixed-length release ABI"},
		{"stale_field_view", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var box: Box = Box(text: "abc".copy())
    let view: String = core.string_borrow(box.text)
    box.text = "defg".copy()
    return view.len
`, "consumed"},
		{"guarded_called_move_after_loop_replacement", `struct Box:
    text: String?
func make() -> Box uses alloc, mem:
    return Box(text: "abc".copy())
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 2:
        var first: Box = make()
        first.text = "def".copy()
        let second: Box = first
        drop(second)
        i = i + 1
    return 0
`, "guarded token writeback proof"},
		{"guarded_called_none_after_loop_replacement", `struct Box:
    text: String
func make() -> Box? uses alloc, mem:
    return Box(text: "abc".copy())
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 2:
        var text: Box? = make()
        text = make()
        text = none
        i = i + 1
    return 0
`, "guarded token writeback proof"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkOwnedStringAggregateV7(test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

func TestOwnedStringAggregateCheckedLifecycleV7(t *testing.T) {
	t.Parallel()
	for _, test := range ownedStringAggregateSourcesV7 {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkOwnedStringAggregateV7(test.source, true)
			if err != nil {
				t.Fatalf("check: %v", err)
			}
			for _, fn := range checked.Funcs {
				if sig := checked.FuncSigs[fn.Name]; sig.ReleaseLifecycleUnsupported != "" {
					t.Fatalf("%s is quarantined: %+v", fn.Name, sig)
				}
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatalf("PLIR: %v", err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatalf("verify: %v", err)
			}
			bindings := 0
			for _, fn := range program.Funcs {
				bindings += len(fn.ReleaseBindings)
			}
			if bindings == 0 {
				t.Fatal("owned String aggregate has no release binding")
			}
		})
	}
}

func checkOwnedStringAggregateV7(
	source string, explicit bool,
) (*semantics.CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "owned-string-aggregate-v7.tetra")
	if err != nil {
		return nil, err
	}
	world := &module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}
	return semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit,
	})
}

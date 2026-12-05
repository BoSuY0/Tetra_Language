package memory_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

var ownedStringArraySourcesV10 = []struct{ name, source string }{
	{"array_return", `func make() -> [2]String uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    return texts
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let texts: [2]String = make()
        total = total + texts[0].len + texts[1].len - 7
        drop(texts)
        i = i + 1
    return total
`},
	{"array_consume", `func count(texts: consume [2]String) -> Int:
    return texts[0].len + texts[1].len - 7
func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    return count(texts)
`},
	{"array_move", `func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    let moved: [2]String = texts
    return moved[0].len + moved[1].len - 7
`},
	{"array_struct_field", `struct Bundle:
    texts: [2]String
func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    let bundle: Bundle = Bundle(texts: texts)
    return bundle.texts[0].len + bundle.texts[1].len - 7
`},
	{"array_global", `var texts: [2]String = core.collection_new<String>(2)
func main() -> Int uses alloc, mem:
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    var i: Int = 0
    while i < 1000:
        let next: String = "ijklm".copy()
        texts[0] = next
        i = i + 1
    return texts[0].len + texts[1].len - 9
`},
	{"array_inout_element", `func replace(texts: inout [2]String) -> Int uses alloc, mem:
    let next: String = "ijklm".copy()
    texts[0] = next
    return 0
func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    let result: Int = replace(texts)
    return result + texts[0].len + texts[1].len - 9
`},
	{"array_borrow_return", `func view(texts: borrow [2]String) -> borrow [2]String:
    return texts
func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    let borrowed: [2]String = view(texts)
    return borrowed[0].len + borrowed[1].len - 7
`},
	{"array_header_overwrite", `func make() -> [1]String uses alloc, mem:
    var texts: [1]String = core.collection_new<String>(1)
    let first: String = "abc".copy()
    texts[0] = first
    return texts
func main() -> Int uses alloc, mem:
    var texts: [1]String = make()
    texts = make()
    return texts[0].len - 3
`},
}

var ownedStringGuardedSourcesV10 = []struct{ name, source string }{
	{"guarded_struct_drop", `struct Box:
    text: String?
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var first: Box = Box(text: "abc".copy())
        first.text = "defg".copy()
        let second: Box = first
        drop(second)
        i = i + 1
    return 0
`},
	{"guarded_field_none_move", `struct Box:
    text: String?
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var first: Box = Box(text: "abc".copy())
        first.text = "defg".copy()
        first.text = none
        let second: Box = first
        drop(second)
        i = i + 1
    return 0
`},
	{"guarded_struct_move", `struct Box:
    text: String?
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        var first: Box = Box(text: "abc".copy())
        first.text = "defg".copy()
        let second: Box = first
        if let value = second.text:
            total = total + value.len - 4
        i = i + 1
    return total
`},
	{"guarded_optional_none", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        var text: Box? = Box(text: "abc".copy())
        text = Box(text: "defg".copy())
        if let value = text:
            total = total + value.text.len - 4
        text = none
        i = i + 1
    return total
`},
}

var ownedStringExpressionSourcesV10 = []struct{ name, source string }{
	{"nested_borrow_arithmetic", `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "abc".copy()
func look(text: borrow String) -> Int:
    return text.len
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    return look(try make(fail)) + 1 - 4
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
	{"nested_consume_argument", `enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "abc".copy()
func count(text: consume String) -> Int:
    return text.len - 3
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    return count(try make(fail))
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
	{"nested_owner_argument", `enum Fault:
    case failed
struct Box:
    text: String
func make(source: borrow String, fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return core.string_copy(source)
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let box: Box = Box(text: try make("abc".copy(), fail))
    return box.text.len - 3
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
	{"nested_scalar_sibling_order", `enum Fault:
    case failed
struct Packet:
    code: Int
    text: String
var ticks: Int = 0
func stamp() -> Int:
    ticks = ticks + 1
    return ticks
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "abc".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let packet: Packet = Packet(code: stamp(), text: try make(fail))
    return packet.code - ticks + packet.text.len - 3
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch step(i % 3 == 0):
        case Fault.failed:
            0
        total = total + result
        i = i + 1
    return total + ticks - 1000
`},
	{"optional_generic_non_async_reduction", `enum Fault:
    case failed
struct Box<T>:
    value: T
func maybe_text_throw(text: String, fail: Bool) -> String? throws Fault:
    if fail:
        throw Fault.failed
    let out: String? = text
    return out
func id_throw<T>(value: T, fail: Bool) -> T throws Fault:
    if fail:
        throw Fault.failed
    return value
func wrap<T>(value: T) -> Box<T>:
    return Box<T>(value: value)
func score(text: String, fail: Bool) -> Int throws Fault:
    let maybe: String? = try maybe_text_throw(text, fail)
    if let unwrapped = maybe:
        return unwrapped.len - 3
    return 1
func score_generic(text: String) -> Int throws Fault:
    let out: String = try id_throw(text, false)
    return out.len - 3
func score_box(text: String) -> Int:
    let boxed: Box<String> = wrap(text)
    return boxed.value.len - 3
func main() -> Int:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let result: Int = catch score("abc", i % 3 == 0):
        case Fault.failed:
            0
        total = total + result
        let generic: Int = catch score_generic("abc"):
        case Fault.failed:
            0
        total = total + generic + score_box("abc")
        i = i + 1
    return total
`},
}

func TestOwnedStringExpressionRefusalsV10(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, diagnostic string }{
		{"guarded_optional_none_read", `struct Box:
    text: String
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        var text: Box? = Box(text: "abc".copy())
        text = Box(text: "defg".copy())
        text = none
        if let value = text:
            return 1
        i = i + 1
    return 0
`, "empty-generation alias proof"},
		{"consuming_try_producer", `enum Fault:
    case failed
struct Box:
    text: String
func make(text: consume String, fail: Bool) -> String throws Fault:
    if fail:
        throw Fault.failed
    return text
func step() -> Int throws Fault uses alloc, mem:
    let text: String = "abc".copy()
    let box: Box = Box(text: try make(text, false))
    return box.text.len - 3
func main() -> Int:
    return 0
`, "frame release proof is unavailable"},
		{"short_circuit", `enum Fault:
    case failed
func make() -> String throws Fault uses alloc, mem:
    return "abc".copy()
func look(text: borrow String) -> Bool:
    return text.len == 3
func main() -> Int throws Fault uses alloc, mem:
    let result: Bool = false && look(try make())
    return 0
`, "short-circuit operands"},
		{"loop_condition", `enum Fault:
    case failed
func make() -> String throws Fault uses alloc, mem:
    return "abc".copy()
func look(text: borrow String) -> Bool:
    return text.len == 3
func main() -> Int throws Fault uses alloc, mem:
    while look(try make()):
        break
    return 0
`, "iteration-local birth"},
		{"catch_operand", `enum Fault:
    case failed
func make() -> String throws Fault uses alloc, mem:
    return "abc".copy()
func look(text: borrow String) -> Int throws Fault:
    return text.len
func main() -> Int uses alloc, mem:
    let result: Int = catch look(try make()):
    case Fault.failed:
        0
    return result
`, "branch-local birth and cleanup proof"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkOwnedStringAggregateV7(test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

func TestOwnedStringExpressionCheckedV10(t *testing.T) {
	t.Parallel()
	for _, test := range ownedStringExpressionSourcesV10 {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkOwnedStringAggregateV7(test.source, true)
			if err != nil {
				t.Fatalf("check: %v", err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				for name, sig := range checked.FuncSigs {
					if strings.Contains(name, "throw") {
						contract, _ := semantics.ProjectFunctionContractV1(name, sig)
						t.Logf("%s: return=%s mode=%s contract=%s origin=%d/%v descriptor=%v",
							name, sig.ReturnType, sig.ReturnOwnership, contract.Result.Ownership,
							sig.ReturnRegionParam, sig.ReturnRegionSummary, sig.ReturnReleaseDescriptor)
					}
				}
				t.Fatalf("PLIR: %v", err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatalf("verify: %v", err)
			}
		})
	}
}

func TestOwnedStringExpressionNativeV10(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native String expression evidence requires linux-x64")
	}
	for _, test := range ownedStringExpressionSourcesV10 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, "string-expression-v10-"+test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
		})
	}
}

func TestOwnedStringGuardedCheckedV10(t *testing.T) {
	t.Parallel()
	for _, test := range ownedStringGuardedSourcesV10 {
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
					data, _ := json.Marshal(struct {
						Ops      []plir.Operation
						Values   []plir.Value
						Bindings []plir.ReleaseBindingV1
					}{fn.Ops, fn.Values, fn.ReleaseBindings})
					t.Log(string(data))
				}
				t.Fatalf("verify: %v", err)
			}
		})
	}
}

func TestOwnedStringGuardedNativeV10(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native guarded String evidence requires linux-x64")
	}
	for _, test := range ownedStringGuardedSourcesV10 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, "string-guarded-v10-"+test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
		})
	}
}

func TestOwnedStringArrayCheckedV10(t *testing.T) {
	t.Parallel()
	for _, test := range ownedStringArraySourcesV10 {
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
				t.Fatalf("verify: %v", err)
			}
		})
	}
}

func TestOwnedStringArrayNativeV10(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native String array evidence requires linux-x64")
	}
	for _, test := range ownedStringArraySourcesV10 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(t, "string-array-v10-"+test.name, test.source)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
		})
	}
}

func TestOwnedStringArrayRefusalsV10(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, diagnostic string }{
		{"wrong_length", `func main() -> Int uses alloc, mem:
    let texts: [2]String = core.collection_new<String>(3)
    return 0
`, "exact length"},
		{"wrong_parameter_length", `func look(texts: borrow [3]String) -> Int:
    return 0
func main() -> Int uses alloc, mem:
    let texts: [2]String = core.collection_new<String>(2)
    return look(texts)
`, "exact [3]String"},
		{"wrong_field_length", `struct Bundle:
    texts: [3]String
func main() -> Int uses alloc, mem:
    let texts: [2]String = core.collection_new<String>(2)
    let bundle: Bundle = Bundle(texts: texts)
    return 0
`, "exact [3]String"},
		{"wrong_return_length", `func make() -> [3]String uses alloc, mem:
    let texts: [2]String = core.collection_new<String>(2)
    return texts
func main() -> Int:
    return 0
`, "exact [3]String"},
		{"slice_source", `func main() -> Int uses alloc, mem:
    let texts: []String = core.collection_new<String>(2)
    let array: [2]String = texts
    return 0
`, "exact [2]String"},
		{"slice_destination", `func look(texts: borrow []String) -> Int:
    return 0
func main() -> Int uses alloc, mem:
    let texts: [2]String = core.collection_new<String>(2)
    return look(texts)
`, "same source length"},
		{"header_length_store", `func main() -> Int uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    texts.len = 3
    return 0
`, "headers are immutable"},
		{"raw_pointer", `func main() -> Int uses alloc, mem:
    let texts: [2]String = core.collection_new<String>(2)
    let pointer: ptr = texts.ptr
    return 0
`, "raw pointer exposure"},
		{"owned_struct_return", `struct Bundle:
    texts: [2]String
func make() -> Bundle uses alloc, mem:
    let texts: [2]String = core.collection_new<String>(2)
    return Bundle(texts: texts)
func main() -> Int:
    return 0
`, "aggregate with a collection field cannot be returned"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkOwnedStringAggregateV7(test.source, true)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

const stringArrayLibraryV10 = `module lib.texts
struct Bundle:
    texts: [2]String
func make() -> [2]String uses alloc, mem:
    var texts: [2]String = core.collection_new<String>(2)
    let first: String = "abc".copy()
    texts[0] = first
    let second: String = "defg".copy()
    texts[1] = second
    return texts
func count(texts: borrow [2]String) -> Int:
    return texts[0].len + texts[1].len
`

const stringArrayEntryV10 = `module main
import lib.texts as texts
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 1000:
        let values: [2]String = texts.make()
        total = total + texts.count(values) - 7
        let bundle: texts.Bundle = texts.Bundle(texts: values)
        total = total + bundle.texts[0].len + bundle.texts[1].len - 7
        i = i + 1
    return total
`

func TestOwnedStringArrayModulesV10(t *testing.T) {
	t.Parallel()
	entry, err := frontend.ParseFile([]byte(stringArrayEntryV10), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	library, err := frontend.ParseFile([]byte(stringArrayLibraryV10), "lib/texts.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: entry.Module, Files: []*frontend.FileAST{library, entry},
		ByModule: map[string]*frontend.FileAST{entry.Module: entry, library.Module: library}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if library.Funcs[0].ReturnType.Kind != frontend.TypeRefArray ||
		library.Structs[0].Fields[0].Type.Kind != frontend.TypeRefArray {
		t.Fatal("private record construction changed source types")
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := plir.VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	dir := t.TempDir()
	input, lib := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "lib", "texts.tetra")
	if err := os.MkdirAll(filepath.Dir(lib), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, source := range map[string]string{
		input: stringArrayEntryV10, lib: stringArrayLibraryV10,
	} {
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	binary := filepath.Join(dir, "program")
	_, err = compiler.BuildFileWithStatsOpt(input, binary, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	runIsolatedNativeRSSV1(t, "cross-module String arrays", binary, 1600000, 73728)
}

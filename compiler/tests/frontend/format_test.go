package compiler_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	compiler "tetra_language/compiler"
)

func repoRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repo root %s is missing go.mod: %v", root, err)
	}
	return root
}

func TestFormatterPublicAPITestsLiveInFrontend(t *testing.T) {
	root := repoRoot(t)
	oldPath := filepath.Join(root, "compiler", "format_test.go")
	if _, err := os.Stat(oldPath); err == nil {
		t.Fatalf("%s must move to compiler/tests/frontend/format_test.go", oldPath)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat %s: %v", oldPath, err)
	}
	newPath := filepath.Join(root, "compiler", "tests", "frontend", "format_test.go")
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("%s must exist: %v", newPath, err)
	}
}

func TestFormatSourceRoundTripsPublicMembers(t *testing.T) {
	source := []byte(`module formatting.public_members

pub struct Sample:
    value: Int

pub extension Sample:
    func get(self: Sample) -> Int:
        return self.value

pub actor Worker:
    func run() -> Int:
        return 0
`)
	once, err := compiler.FormatSource(source, "public_members.tetra")
	if err != nil {
		t.Fatal(err)
	}
	got := string(once)
	if !strings.Contains(got, "pub extension Sample:") ||
		!strings.Contains(got, "pub actor Worker:") || strings.Contains(got, "    pub func") {
		t.Fatalf("member visibility must come from its declaration:\n%s", got)
	}
	twice, err := compiler.FormatSource(once, "public_members.tetra")
	if err != nil || string(twice) != got {
		t.Fatalf("formatting public members did not round-trip: %v\n%s", err, twice)
	}
}

func TestFormatSourcePreservesShaderSemantics(t *testing.T) {
	source := []byte(`@shader(compute)
@workgroup_size(8, 4, 1)
func fill(@builtin(global_id) id: vec3<u32>, @binding(2, 3) output: storage<vec4>) -> void:
    if comptime TargetCaps.has_compute:
        output[id.x] = vec4(1)

@shader(fragment)
func tint(@location(0) color: vec4) -> vec4:
    return color
`)
	once, err := compiler.FormatSource(source, "kernels.t4")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"@shader(compute)", "@workgroup_size(8, 4, 1)", "@builtin(global_id) id:",
		"@binding(2, 3) output:", "if comptime TargetCaps.has_compute:",
		"@shader(fragment)", "@location(0) color:",
	} {
		if !strings.Contains(string(once), want) {
			t.Fatalf("lost %q:\n%s", want, once)
		}
	}
	twice, err := compiler.FormatSource(once, "kernels.t4")
	if err != nil || string(twice) != string(once) {
		t.Fatalf("shader formatting changed on second pass: %v\n%s", err, twice)
	}
}

func TestFormatSourcePreservesMemoryRuntimeGuard(t *testing.T) {
	source := []byte(`@cfg(memory_runtime="v2")
func empty() -> Int:
    return 0

@cfg(memory_runtime="v2", target_os="linux")
func linux_only() -> Int:
    return 0
`)
	once, err := compiler.FormatSource(source, "memory_runtime_guard.tetra")
	if err != nil {
		t.Fatal(err)
	}
	got := string(once)
	if !strings.Contains(got, `@cfg(memory_runtime = "v2")`) ||
		!strings.Contains(got, `@cfg(target_os = "linux", memory_runtime = "v2")`) {
		t.Fatalf("the formatter changed the runtime guard:\n%s", got)
	}
	twice, err := compiler.FormatSource(once, "memory_runtime_guard.tetra")
	if err != nil || string(twice) != got {
		t.Fatalf("the runtime guard did not round-trip: %v\n%s", err, twice)
	}
}

func TestFormatSourcePreservesSealedSurfaceTextIntrinsicDescriptors(t *testing.T) {
	path := filepath.Join(
		repoRoot(t), "packages", "tetra-surface", "lib", "core", "widgets", "text_editor.tetra",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	once, err := compiler.FormatSource(raw, filepath.ToSlash(path))
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	if got := strings.Count(string(once), "@surface_text_intrinsic("); got != 20 {
		t.Fatalf("formatted intrinsic count = %d, want 20", got)
	}
	twice, err := compiler.FormatSource(once, filepath.ToSlash(path))
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatal("sealed Surface Text intrinsic formatting is not idempotent")
	}
}

func TestT4FormatRegistryDeclaresOfficialFamily(t *testing.T) {
	formats := compiler.T4Formats()
	byName := map[string]compiler.FormatInfo{}
	for _, format := range formats {
		if format.Name == "" {
			t.Fatalf("format with empty name: %#v", format)
		}
		byName[format.Name] = format
	}

	tests := []struct {
		name     string
		ext      string
		role     string
		primary  bool
		legacy   bool
		fileName string
	}{
		{name: "T4 Source Format", ext: ".t4", role: "source", primary: true},
		{
			name:   "Legacy Tetra Source Format",
			ext:    ".tetra",
			role:   "source",
			legacy: true,
		},
		{name: "Todex Fragment", ext: ".tdx", role: "todex-fragment"},
		{name: "T4 Seed", ext: ".t4s", role: "offline-seed"},
		{name: "T4 Interface", ext: ".t4i", role: "interface"},
		{name: "T4 Proof", ext: ".t4p", role: "proof"},
		{name: "T4 Replay", ext: ".t4r", role: "replay"},
		{name: "T4 Quest", ext: ".t4q", role: "quest"},
		{name: "Tetra NeedMap", ext: ".tneed", role: "needmap"},
		{name: "Tetra Semantic Lock", role: "semantic-lock", fileName: "Tetra.lock"},
	}
	for _, tt := range tests {
		format, ok := byName[tt.name]
		if !ok {
			t.Fatalf("missing format %q in %#v", tt.name, formats)
		}
		if format.Extension != tt.ext || format.Role != tt.role ||
			format.Primary != tt.primary ||
			format.Legacy != tt.legacy ||
			format.FileName != tt.fileName {
			t.Fatalf("%s = %#v", tt.name, format)
		}
	}
}

func TestSourceFileHelpersPreferT4AndKeepLegacyTetra(t *testing.T) {
	if got := compiler.SourceExtensions(); len(got) != 2 || got[0] != ".t4" ||
		got[1] != ".tetra" {
		t.Fatalf("SourceExtensions() = %#v, want [.t4 .tetra]", got)
	}
	for _, path := range []string{"main.t4", "ui/CounterView.t4", "legacy/main.tetra"} {
		if !compiler.IsSourceFile(path) {
			t.Fatalf("IsSourceFile(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"fragment.tdx", "seed.t4s", "Tetra.lock", "notes.txt"} {
		if compiler.IsSourceFile(path) {
			t.Fatalf("IsSourceFile(%q) = true, want false", path)
		}
	}
}

func TestFormatSourceFlowMVP(t *testing.T) {
	src := []byte(`func main() -> Int
uses mem, io:
    print("hi\n")
    return 0
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int
uses io, mem:
    print("hi\n")
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceDropIsCanonicalAndIdempotent(t *testing.T) {
	src := []byte(`func main() -> Int:
    let value: Int = 1
    drop( value )
    return 0
`)
	want := `func main() -> Int:
    let value: Int = 1
    drop(value)
    return 0
`
	once, err := compiler.FormatSource(src, "drop_format.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	if string(once) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(once), want)
	}
	twice, err := compiler.FormatSource(once, "drop_format.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != want {
		t.Fatalf("second formatted source:\n%s\nwant:\n%s", string(twice), want)
	}
}

func TestFormatSourceDropMatchIsParseableAndIdempotent(t *testing.T) {
	src := []byte(`enum Choice:
    case first
    case second

func dispose(left: island, right: island, choice: Choice) -> Int:
    drop(match choice:
        case Choice.first:
            left
        case Choice.second:
            right
    )
    return 0
`)
	once, err := compiler.FormatSource(src, "drop_match_format.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	if _, err := compiler.ParseFile(once, "drop_match_format.tetra"); err != nil {
		t.Fatalf("ParseFile formatted drop match: %v\n%s", err, once)
	}
	twice, err := compiler.FormatSource(once, "drop_match_format.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf("drop match formatting is not idempotent:\nonce:\n%s\ntwice:\n%s", once, twice)
	}
}

func TestFormatSourceEscapesUnsupportedControlBytesAsHex(t *testing.T) {
	src := []byte("func main() -> String:\n    return \"\x0b\"\n")
	got, err := compiler.FormatSource(src, "control_string.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := "func main() -> String:\n    return \"\\x0b\"\n"
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
	again, err := compiler.FormatSource(got, "control_string.tetra")
	if err != nil {
		t.Fatalf("FormatSource again: %v", err)
	}
	if string(again) != want {
		t.Fatalf("second formatted source:\n%s\nwant:\n%s", string(again), want)
	}
}

func TestFormatSourceDeferBlock(t *testing.T) {
	src := []byte(`func main() -> Int
uses io:
    defer:
        print("cleanup\n")
    return 0
`)
	got, err := compiler.FormatSource(src, "defer.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int
uses io:
    defer:
        print("cleanup\n")
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceStateAndView(t *testing.T) {
	src := []byte(`state CounterState:
    var count: Int = 0
    val title: String = "Wave 9"

view CounterView(state: CounterState):
    bind countValue: Int = state.count
    event click -> increment
    command increment:
        state.count = state.count + 1
    style width: Int = 320
    accessibility label: String = "Increment"
`)
	got, err := compiler.FormatSource(src, "ui.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	if !strings.Contains(string(got), "view CounterView(state: CounterState):") {
		t.Fatalf("formatted source missing view header:\n%s", string(got))
	}
	if !strings.Contains(string(got), "accessibility label: String = \"Increment\"") {
		t.Fatalf("formatted source missing accessibility entry:\n%s", string(got))
	}
}

func TestFormatSourceGenericStructDeclarationRoundTrip(t *testing.T) {
	src := []byte(`struct Box<T>:
    value: T
`)
	got, err := compiler.FormatSource(src, "generic_struct.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `struct Box<T>:
    value: T
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesReprCStructDeclaration(t *testing.T) {
	src := []byte(`repr(C) struct Header:
    tag: c_int
    ptr: ptr
`)
	got, err := compiler.FormatSource(src, "repr_c_struct.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `repr(C) struct Header:
    tag: c_int
    ptr: ptr
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
	again, err := compiler.FormatSource(got, "repr_c_struct.tetra")
	if err != nil {
		t.Fatalf("FormatSource again: %v", err)
	}
	if string(again) != want {
		t.Fatalf("format not idempotent:\n%s", string(again))
	}
}

func TestFormatSourceGenericStructConstructorAndTypeRef(t *testing.T) {
	src := []byte(`struct Box<T>:
    value: T

func main() -> Int:
    let b: Box<Int> = Box<Int>{value: 42}
    return b.value
`)
	got, err := compiler.FormatSource(src, "generic_struct_constructor.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `struct Box<T>:
    value: T

func main() -> Int:
    let b: Box<Int> = Box<Int>(value: 42)
    return b.value
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceWrapsLongStructLiteral(t *testing.T) {
	src := []byte(strings.Join([]string{
		"struct Recipe:",
		"    name_hash: Int",
		"    output_kind: Int",
		"    slot_count: Int",
		"    input_count: Int",
		"    hidden_app_state: Bool",
		"    platform_widgets: Bool",
		"    core_primitive_promotion: Bool",
		"    deterministic: Bool",
		"",
		"func recipe() -> Recipe:",
		"    return Recipe(" +
			"name_hash: 1, output_kind: 1, slot_count: 8, input_count: 6, " +
			"hidden_app_state: false, platform_widgets: false, " +
			"core_primitive_promotion: false, deterministic: true)",
		"",
		"// next docs",
		"func next() -> Int:",
		"    return 1",
		"",
	}, "\n"))
	got, err := compiler.FormatSource(src, "long_struct_literal.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `struct Recipe:
    name_hash: Int
    output_kind: Int
    slot_count: Int
    input_count: Int
    hidden_app_state: Bool
    platform_widgets: Bool
    core_primitive_promotion: Bool
    deterministic: Bool

func recipe() -> Recipe:
    return Recipe(
        name_hash: 1,
        output_kind: 1,
        slot_count: 8,
        input_count: 6,
        hidden_app_state: false,
        platform_widgets: false,
        core_primitive_promotion: false,
        deterministic: true,
    )

// next docs
func next() -> Int:
    return 1
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
	again, err := compiler.FormatSource(got, "long_struct_literal.tetra")
	if err != nil {
		t.Fatalf("FormatSource again: %v", err)
	}
	if string(again) != want {
		t.Fatalf("format not idempotent:\n%s", string(again))
	}
	for lineNo, line := range strings.Split(strings.TrimRight(string(got), "\n"), "\n") {
		if len([]rune(line)) > 100 {
			t.Fatalf("line %d is %d chars: %s", lineNo+1, len([]rune(line)), line)
		}
	}
}

func TestFormatSourcePreservesFlowLineComments(t *testing.T) {
	src := []byte(`// module note
func main() -> Int:
    // before local
    let ok: Bool = true
    if ok:
        // inside if
        return 0
    // after if
    return 1
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `// module note
func main() -> Int:
    // before local
    let ok: Bool = true
    if ok:
        // inside if
        return 0
    // after if
    return 1
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesFlowBlockComments(t *testing.T) {
	src := []byte(`/* module note */
func main() -> Int:
    /* before return */
    return 0
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `/* module note */
func main() -> Int:
    /* before return */
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesDocAndUIComments(t *testing.T) {
	src := []byte(`/// state model
state CounterState:
    // primary count
    var count: Int = 0

/// counter view
view CounterView(state: CounterState):
    // display binding
    bind value: Int = state.count
    event click -> increment
    command increment:
        // command body
        state.count = state.count + 1
    /* accessibility copy */
    accessibility label: String = "Increment"
`)
	got, err := compiler.FormatSource(src, "ui.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	for _, want := range []string{
		"/// state model",
		"    // primary count",
		"/// counter view",
		"    // display binding",
		"        // command body",
		"    /* accessibility copy */",
	} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("formatted source missing %q:\n%s", want, string(got))
		}
	}
}

func TestFormatSourcePreservesExportAttributes(t *testing.T) {
	src := []byte(`@export("__tetra_entry")
fun tetra_entry(): i32 {
    return 0
}
`)
	got, err := compiler.FormatSource(src, "runtime.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `@export("__tetra_entry")
func tetra_entry() -> i32:
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceLegacyMigrationSurfaceIsCanonicalAndIdempotent(t *testing.T) {
	src := []byte(`fun main(): i32 {
    return 0
}
`)
	once, err := compiler.FormatSource(src, "legacy.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	want := `func main() -> i32:
    return 0
`
	if string(once) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(once), want)
	}
	twice, err := compiler.FormatSource(once, "legacy.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
}

func TestFormatSourceCommentPreservationIsIdempotent(t *testing.T) {
	src := []byte(`// suite
test "math":
    // expected arithmetic
    expect 40 + 2 == 42
`)
	once, err := compiler.FormatSource(src, "math_test.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	twice, err := compiler.FormatSource(once, "math_test.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
}

func TestFormatSourcePreservesInlineLineComments(t *testing.T) {
	got, err := compiler.FormatSource(
		[]byte("func main() -> Int:\n    return 0 // trailing\n"),
		"main.tetra",
	)
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := "func main() -> Int:\n    return 0 // trailing\n"
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", got, want)
	}
}

func TestFormatSourceUnterminatedBlockCommentDiagnosticHasLocation(t *testing.T) {
	_, err := compiler.FormatSource(
		[]byte("func main() -> Int:\n    return 0 /* trailing\n"),
		"main.tetra",
	)
	if err == nil {
		t.Fatalf("expected comment-preservation diagnostic")
	}
	diag := compiler.DiagnosticFromError(err)
	if diag.Code != "TETRA0001" || diag.File != "main.tetra" || diag.Line != 2 ||
		diag.Column != 14 {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestFormatSourceMalformedInputDiagnosticHasStableLocation(t *testing.T) {
	_, err := compiler.FormatSource(
		[]byte("func main() -> Int:\n\treturn 0\n"),
		"tabbed.tetra",
	)
	if err == nil {
		t.Fatalf("expected malformed-input diagnostic")
	}
	diag := compiler.DiagnosticFromError(err)
	if diag.Code != "TETRA0001" || diag.File != "tabbed.tetra" || diag.Line != 2 ||
		diag.Column != 1 ||
		diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
	if !strings.Contains(diag.Message, "tabs are not supported") {
		t.Fatalf("diagnostic message = %q", diag.Message)
	}
}

func TestFormatSourcePreservesCommentAfterSingleLineUsesHeader(t *testing.T) {
	src := []byte(`func main() -> Int uses io:
    // before return
    return 0
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int
uses io:
    // before return
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceExpressionBodiedFunction(t *testing.T) {
	src := []byte(`func add(a: Int, b: Int) -> Int = a + b
func main() -> Int = add(40, 2)
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func add(a: Int, b: Int) -> Int:
    return a + b

func main() -> Int:
    return add(40, 2)
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceCallArgumentLabels(t *testing.T) {
	src := []byte(`func add(a: Int, b: Int) -> Int:
    return a + b

func main() -> Int:
    return add(a: 40, b: 2)
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func add(a: Int, b: Int) -> Int:
    return a + b

func main() -> Int:
    return add(a: 40, b: 2)
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceCollectionFor(t *testing.T) {
	src := []byte(`func main() -> Int:
    var total: Int = 0
    let text: String = "*"
    for ch in text:
        total = total + ch
    return total
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int:
    var total: Int = 0
    let text: String = "*"
    for ch in text:
        total = total + ch
    return total
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceBreakContinue(t *testing.T) {
	src := []byte(`func main() -> Int:
    var i: Int = 0
    while i < 10:
        i = i + 1
        if i == 3:
            continue
        if i == 6:
            break
    return i
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int:
    var i: Int = 0
    while i < 10:
        i = i + 1
        if i == 3:
            continue
        if i == 6:
            break
    return i
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceUnaryBang(t *testing.T) {
	src := []byte(`func main() -> Int:
    let off: Bool = false
    if !off:
        return 42
    return 1
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int:
    let off: Bool = false
    if !off:
        return 42
    return 1
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceCompoundAssignment(t *testing.T) {
	src := []byte(`func main() -> Int:
    var x: Int = 4
    x += 3
    x *= 6
    x -= 0
    x /= 1
    x %= 100
    return x
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int:
    var x: Int = 4
    x += 3
    x *= 6
    x -= 0
    x /= 1
    x %= 100
    return x
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceCompoundAssignmentTargets(t *testing.T) {
	src := []byte(`struct Box:
    x: Int

func main() -> Int:
    var b: Box = Box(x: 40)
    b.x += 2
    var xs: []i32 = make_i32(1)
    xs[0] += b.x
    return xs[0]
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `struct Box:
    x: Int

func main() -> Int:
    var b: Box = Box(x: 40)
    b.x += 2
    var xs: []i32 = make_i32(1)
    xs[0] += b.x
    return xs[0]
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesImplDeclarations(t *testing.T) {
	src := []byte(`struct Vec2:
    x: Int

protocol Renderable:
    func draw(self: Vec2) -> Int

extension Vec2:
    func draw(self: Vec2) -> Int:
        return self.x

impl Vec2: Renderable

func main() -> Int:
    return Vec2.draw(Vec2(x: 42))
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `struct Vec2:
    x: Int

protocol Renderable:
    func draw(self: Vec2) -> Int

extension Vec2:
    func draw(self: Vec2) -> Int:
        return self.x

impl Vec2: Renderable

func main() -> Int:
    return Vec2.draw(Vec2(x: 42))
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesActorDeclarations(t *testing.T) {
	src := []byte(`actor Worker:
    val id: Int = 7
    func run() -> Int
    uses actors:
        let me: actor = core.self()
        return 0

func main() -> Int
uses actors:
    let peer: actor = core.spawn("Worker.run")
    return 0
`)
	once, err := compiler.FormatSource(src, "actor.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	twice, err := compiler.FormatSource(once, "actor.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v\nonce:\n%s", err, string(once))
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
	if !strings.Contains(
		string(once),
		"actor Worker:\n    val id: Int = 7\n    func run() -> Int\n    uses actors:",
	) {
		t.Fatalf("formatted actor declaration missing:\n%s", string(once))
	}
}

func TestFormatSourceWrapsLongFunctionSignatures(t *testing.T) {
	src := []byte(
		"protocol Handler:\n" +
			"    // protocol requirement\n" +
			"    async func handle<T>(" +
			"message: borrow MessageEnvelope<Result<Int, String>>, " +
			"callback: borrow fn(Result<Int, String>, Metadata<String, Int>) -> Bool, " +
			"context: inout HandlerContext<String, Int>" +
			") -> ResponseEnvelope<Result<Int, String>> throws HandlerError " +
			"uses actors, runtime\n" +
			"    // short requirement\n" +
			"    func ping(value: Int) -> Int\n\n" +
			"actor Worker:\n" +
			"    // actor method\n" +
			"    func dispatch(" +
			"message: consume MessageEnvelope<Result<Int, String>>, " +
			"callback: borrow fn(Result<Int, String>, Metadata<String, Int>) -> Bool, " +
			"fallback: borrow FallbackHandler<String, Int>" +
			") -> Int uses actors, runtime:\n" +
			"        // actor body\n" +
			"        return 0\n\n" +
			"// normal declaration\n" +
			"pub async func transform<T>(" +
			"source: borrow PayloadEnvelope<Result<Int, String>>, " +
			"callback: borrow fn(Result<Int, String>, Metadata<String, Int>) -> Bool, " +
			"destination: inout DestinationBuffer<String, Int>" +
			") -> ResponseEnvelope<Result<Int, String>> throws TransformError " +
			"uses io, runtime:\n" +
			"    // normal body\n" +
			"    return 0\n",
	)

	want := `protocol Handler:
    // protocol requirement
    async func handle<T>(
        message: borrow MessageEnvelope<Result<Int, String>>,
        callback: borrow fn(Result<Int, String>, Metadata<String, Int>) -> Bool,
        context: inout HandlerContext<String, Int>
    ) -> ResponseEnvelope<Result<Int, String>> throws HandlerError
    uses actors, runtime
    // short requirement
    func ping(value: Int) -> Int

actor Worker:
    // actor method
    func dispatch(
        message: consume MessageEnvelope<Result<Int, String>>,
        callback: borrow fn(Result<Int, String>, Metadata<String, Int>) -> Bool,
        fallback: borrow FallbackHandler<String, Int>
    ) -> Int
    uses actors, runtime:
        // actor body
        return 0

// normal declaration
pub async func transform<T>(
    source: borrow PayloadEnvelope<Result<Int, String>>,
    callback: borrow fn(Result<Int, String>, Metadata<String, Int>) -> Bool,
    destination: inout DestinationBuffer<String, Int>
) -> ResponseEnvelope<Result<Int, String>> throws TransformError
uses io, runtime:
    // normal body
    return 0
`

	once, err := compiler.FormatSource(src, "long_signatures.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	if string(once) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(once), want)
	}
	if _, err := compiler.ParseFile(once, "long_signatures.tetra"); err != nil {
		t.Fatalf("parse formatted source: %v\n%s", err, string(once))
	}
	twice, err := compiler.FormatSource(once, "long_signatures.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf("format not idempotent:\nonce:\n%s\ntwice:\n%s", once, twice)
	}
	for lineNumber, line := range strings.Split(string(once), "\n") {
		if width := utf8.RuneCountInString(line); width > 100 {
			t.Fatalf("formatted line %d width = %d, want <= 100: %q", lineNumber+1, width, line)
		}
	}
}

func TestFormatSourcePreservesSemanticClauses(t *testing.T) {
	src := []byte(`func main() -> Int noalloc noblock realtime nothrow budget(10):
    return 0
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int
noalloc
noblock
realtime
nothrow
budget(10):
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourceOwnershipMarkersAreCanonicalAndIdempotent(t *testing.T) {
	src := []byte(`protocol BufferOps:
    func update(src: borrow []u8, dst: inout []u8, tmp: consume []u8) -> Int
    func view(src: borrow []u8) -> borrow []u8

closure local(read: borrow Int, write: inout Int, taken: consume Int) -> Int:
    write = write + read + taken
    return write

closure local_view(src: borrow []u8) -> borrow []u8:
    return src

func mix(a: borrow Int, b: inout Int, c: consume Int, cb: borrow fn(Int) -> Int) -> Int:
    return cb(a) + b + c

async func view(src: borrow []u8) -> borrow []u8:
    return src
`)
	once, err := compiler.FormatSource(src, "ownership.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	twice, err := compiler.FormatSource(once, "ownership.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
	for _, want := range []string{
		"func update(src: borrow []u8, dst: inout []u8, tmp: consume []u8) -> Int",
		"func view(src: borrow []u8) -> borrow []u8",
		"closure local(read: borrow Int, write: inout Int, taken: consume Int) -> Int:",
		"closure local_view(src: borrow []u8) -> borrow []u8:",
		"func mix(a: borrow Int, b: inout Int, c: consume Int, cb: borrow fn(Int) -> Int) -> Int:",
		"async func view(src: borrow []u8) -> borrow []u8:",
	} {
		if !strings.Contains(string(once), want) {
			t.Fatalf("formatted source missing %q:\n%s", want, string(once))
		}
	}
}

func TestFormatSourceBorrowReturnOwnershipIsCanonicalAndIdempotent(t *testing.T) {
	src := []byte(`protocol BufferViews:
    func view(src: borrow []u8) -> borrow []u8

closure local(src: borrow []u8) -> borrow []u8:
    return src

func pass(
    src: borrow []u8,
    callback: borrow fn(borrow []u8) -> borrow []u8
) -> borrow []u8:
    return callback(src)
`)
	once, err := compiler.FormatSource(src, "borrow_return.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	twice, err := compiler.FormatSource(once, "borrow_return.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
	for _, want := range []string{
		"func view(src: borrow []u8) -> borrow []u8",
		"closure local(src: borrow []u8) -> borrow []u8:",
		"callback: borrow fn(borrow []u8) -> borrow []u8",
		") -> borrow []u8:",
	} {
		if !strings.Contains(string(once), want) {
			t.Fatalf("formatted source missing %q:\n%s", want, string(once))
		}
	}
}

func TestFormatSourceClosureLiteralIsIdempotent(t *testing.T) {
	src := []byte(`func main() -> Int:
    let f: ptr = fn(x: Int) -> Int:
        return x
    return 0
`)
	once, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	if strings.Contains(string(once), "<expr>") {
		t.Fatalf("formatted source lost closure expression:\n%s", string(once))
	}
	twice, err := compiler.FormatSource(once, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
}

func TestFormatSourceNestedMultiStmtClosureIsIdempotent(t *testing.T) {
	src := []byte(`func call(f: ptr) -> Int:
    return 0

func main() -> Int:
    return call(fn(x: Int) -> Int:
        let y: Int = x
        return y
    )
`)
	once, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	if strings.Contains(string(once), "<expr>") {
		t.Fatalf("formatted source lost nested closure expression:\n%s", string(once))
	}
	if !strings.Contains(string(once), "func __closure_") {
		t.Fatalf(
			"formatted source missing synthetic closure declaration:\n%s",
			string(once),
		)
	}
	twice, err := compiler.FormatSource(once, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
}

func TestFormatSourcePreservesCommentPlacementAfterExpressionBodiedFunction(
	t *testing.T,
) {
	src := []byte(`func add(a: Int, b: Int) -> Int = a + b
// keep with main
func main() -> Int = add(a: 40, b: 2)
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func add(a: Int, b: Int) -> Int:
    return a + b

// keep with main
func main() -> Int:
    return add(a: 40, b: 2)
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesCommentPlacementAfterSemanticClauseExpansion(
	t *testing.T,
) {
	src := []byte(`func worker() -> Int noalloc budget(8):
    return 1
// keep with main
func main() -> Int:
    return worker()
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func worker() -> Int
noalloc
budget(8):
    return 1

// keep with main
func main() -> Int:
    return worker()
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesCommentPlacementAfterClosureExpansion(t *testing.T) {
	src := []byte(`func main() -> Int:
    let f: ptr = fn(x: Int) -> Int = x
    // keep with return
    return 0
`)
	got, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `func main() -> Int:
    let f: ptr = fn(x: Int) -> Int:
        return x
    // keep with return
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
}

func TestFormatSourcePreservesCommentAnchorAcrossDeclarationReordering(t *testing.T) {
	src := []byte(`// state docs
struct State:
    count: Int

enum Action:
    case increment
`)
	got, err := compiler.FormatSource(src, "declaration_comments.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `enum Action:
    case increment

// state docs
struct State:
    count: Int
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
	again, err := compiler.FormatSource(got, "declaration_comments.tetra")
	if err != nil {
		t.Fatalf("FormatSource again: %v", err)
	}
	if string(again) != string(got) {
		t.Fatalf("format not idempotent:\nonce:\n%s\ntwice:\n%s", got, again)
	}
}

func TestFormatSourceV1SurfaceIdempotentWithComments(t *testing.T) {
	src := []byte(`// module docs
module app.main

// io import
import app.io as io

/* enum docs */
enum Mode:
    case fast
    case slow

// struct docs
struct Box:
    value: Int

protocol Runner:
    func run(self: Box) -> Int

// extension docs
extension Box:
    func run(self: Box) -> Int:
        return self.value

impl Box: Runner

// globals
const answer: Int = 42

func worker(task: Int) -> Int noalloc budget(8):
    let f: ptr = fn(x: Int) -> Int:
        return x + answer
    if task > 0:
        return task
    return answer

// entry
func main() -> Int uses io:
    let mode: Mode = Mode.fast
    var box: Box = Box(value: answer)
    if mode == Mode.fast:
        return worker(task: box.value)
    return 0
`)
	once, err := compiler.FormatSource(src, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	twice, err := compiler.FormatSource(once, "main.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
	for _, expected := range []string{
		"// module docs",
		"/* enum docs */",
		"// extension docs",
		"// entry",
		"noalloc",
		"budget(8):",
		"fn(x: Int) -> Int:",
	} {
		if !strings.Contains(string(once), expected) {
			t.Fatalf("formatted source missing %q:\n%s", expected, string(once))
		}
	}
}

func TestFormatSourceFlowFullSurfaceIdempotent(t *testing.T) {
	src := []byte(`module app.main

import app.io as io

enum Mode:
    case fast
    case slow

enum ReadError:
    case eof

struct Box:
    value: Int

protocol Runner:
    func run(self: Box) -> Int

extension Box:
    func run(self: Box) -> Int:
        return self.value

impl Box: Runner

const answer: Int = 42

func read(flag: Bool) -> Int throws ReadError:
    if flag:
        return answer
    throw ReadError.eof

async func worker(flag: Bool) -> Int throws ReadError uses runtime:
    return try read(flag)

async func caller(flag: Bool) -> Int throws ReadError:
    return await worker(flag)

func main() -> Int uses io, runtime:
    let maybe: Int? = none
    if let value = maybe:
        return value

    var total: Int = 0
    for i in 0..<3:
        total += i

    let text: String = "*"
    for ch in text:
        total += ch

    while total < answer:
        if total == 1:
            continue
        if total > 8:
            break
        total += 1

    match Mode.fast:
    case Mode.fast:
        total += 1
    case Mode.slow:
        total += 2
    case _:
        total += 3

    unsafe:
        let mem: cap.mem = core.cap_mem()
        total += core.load_i32(core.store_i32(core.__alloc_bytes_internal(4), total, mem), mem)

    island(64) as isl:
        var buf: []UInt8 = core.island_make_u8(isl, 1)
        buf[0] = 1

    return total

test "math":
    expect 40 + 2 == 42
`)

	once, err := compiler.FormatSource(src, "full_surface.tetra")
	if err != nil {
		t.Fatalf("FormatSource once: %v", err)
	}
	twice, err := compiler.FormatSource(once, "full_surface.tetra")
	if err != nil {
		t.Fatalf("FormatSource twice: %v", err)
	}
	if string(twice) != string(once) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(once),
			string(twice),
		)
	}
	for _, expected := range []string{
		"module app.main",
		"async func worker(flag: Bool) -> Int throws ReadError",
		"return await worker(flag)",
		"if let value = maybe:",
		"for i in 0..<3:",
		"for ch in text:",
		"match Mode.fast:",
		"unsafe:",
		"island(64) as isl:",
		"test \"math\":",
	} {
		if !strings.Contains(string(once), expected) {
			t.Fatalf("formatted source missing %q:\n%s", expected, string(once))
		}
	}
}

func TestFormatSourceExamplesAreIdempotent(t *testing.T) {
	examplesDir := filepath.Join(repoRoot(t), "examples")
	err := filepath.WalkDir(
		examplesDir,
		func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || filepath.Ext(path) != ".tetra" {
				return nil
			}
			t.Run(filepath.ToSlash(path), func(t *testing.T) {
				src, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("ReadFile: %v", err)
				}
				once, err := compiler.FormatSource(src, filepath.ToSlash(path))
				if err != nil {
					t.Fatalf("FormatSource once: %v", err)
				}
				twice, err := compiler.FormatSource(once, filepath.ToSlash(path))
				if err != nil {
					t.Fatalf("FormatSource twice: %v", err)
				}
				if string(twice) != string(once) {
					t.Fatalf(
						"format not idempotent:\nonce:\n%s\ntwice:\n%s",
						string(once),
						string(twice),
					)
				}
			})
			return nil
		},
	)
	if err != nil {
		t.Fatalf("WalkDir(%s): %v", examplesDir, err)
	}
}

func TestPlan250FormatRepresentativeCorpusIsIdempotent(t *testing.T) {
	root := repoRoot(t)
	roots := []string{
		filepath.Join(root, "examples"),
		filepath.Join(root, "lib"),
		filepath.Join(root, "__rt"),
		filepath.Join(root, "runtime", "selfhost"),
	}
	for _, root := range roots {
		err := filepath.WalkDir(
			root,
			func(path string, entry os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if entry.IsDir() || filepath.Ext(path) != ".tetra" {
					return nil
				}
				t.Run(filepath.ToSlash(path), func(t *testing.T) {
					src, err := os.ReadFile(path)
					if err != nil {
						t.Fatalf("ReadFile: %v", err)
					}
					once, err := compiler.FormatSource(src, filepath.ToSlash(path))
					if err != nil {
						t.Fatalf("FormatSource once: %v", err)
					}
					twice, err := compiler.FormatSource(once, filepath.ToSlash(path))
					if err != nil {
						t.Fatalf("FormatSource twice: %v", err)
					}
					if string(twice) != string(once) {
						t.Fatalf(
							"format not idempotent:\nonce:\n%s\ntwice:\n%s",
							string(once),
							string(twice),
						)
					}
				})
				return nil
			},
		)
		if err != nil {
			t.Fatalf("WalkDir(%s): %v", root, err)
		}
	}
}

func TestPlan250FormatBlankLineNormalizationAndNestedComments(t *testing.T) {
	src := []byte(`// module
struct Box:
    x: Int


func main() -> Int:
    // before branch
    if true:
        /* inside branch */
        return 42


    // fallback
    return 0
`)
	got, err := compiler.FormatSource(src, "comments.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `// module
struct Box:
    x: Int

func main() -> Int:
    // before branch
    if true:
        /* inside branch */
        return 42
    // fallback
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
	again, err := compiler.FormatSource(got, "comments.tetra")
	if err != nil {
		t.Fatalf("FormatSource again: %v", err)
	}
	if string(again) != string(got) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(got),
			string(again),
		)
	}
}

func TestPlan250FormatPreservesCapsuleMetadataAndComments(t *testing.T) {
	src := []byte(`// package metadata
capsule App:
    id: "tetra://fmt/app"
    version: "1.0.0"
    flags.enabled: true

func main() -> Int:
    return 0
`)
	got, err := compiler.FormatSource(src, "capsule_fmt.tetra")
	if err != nil {
		t.Fatalf("FormatSource: %v", err)
	}
	want := `// package metadata
capsule App:
    id: "tetra://fmt/app"
    version: "1.0.0"
    flags.enabled: true

func main() -> Int:
    return 0
`
	if string(got) != want {
		t.Fatalf("formatted source:\n%s\nwant:\n%s", string(got), want)
	}
	again, err := compiler.FormatSource(got, "capsule_fmt.tetra")
	if err != nil {
		t.Fatalf("FormatSource again: %v", err)
	}
	if string(again) != string(got) {
		t.Fatalf(
			"format not idempotent:\nonce:\n%s\ntwice:\n%s",
			string(got),
			string(again),
		)
	}
}

func TestPlan250FormatMalformedSyntaxDiagnostics(t *testing.T) {
	_, err := compiler.FormatSource(
		[]byte("func main() -> Int:\n    return @\n"),
		"malformed_fmt.tetra",
	)
	if err == nil {
		t.Fatalf("expected formatter diagnostic")
	}
	diag := compiler.DiagnosticFromError(err)
	if diag.Code != "TETRA0001" || diag.File != "malformed_fmt.tetra" ||
		diag.Line != 2 ||
		diag.Column != 12 ||
		diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
	if diag.Message != "expected expression, got ?" {
		t.Fatalf("message = %q", diag.Message)
	}
}

func TestFlowGrammarSurfaceExampleCoversCanonicalForms(t *testing.T) {
	path := filepath.Join(
		repoRoot(t),
		"examples",
		"flow",
		"flow_grammar_surface_smoke.tetra",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	src := string(raw)
	for _, want := range []string{
		"module examples.cli.flow.flow_grammar_surface_smoke",
		"state CounterState:",
		"view CounterView(state: CounterState):",
		"func id<T>(x: T) -> T:",
		"borrow Int",
		"inout Int",
		"consume Int",
		"let f: ptr = fn(x: Int) -> Int:",
		"let value: Int = try read(flag)",
		"let value: Int = await async_answer()",
		"test \"grammar surface\":",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("%s missing canonical form %q", filepath.ToSlash(path), want)
		}
	}
	if _, err := compiler.FormatSource(raw, filepath.ToSlash(path)); err != nil {
		t.Fatalf("FormatSource(%s): %v", filepath.ToSlash(path), err)
	}
}

func TestPlan250FlowSyntaxSourceOfTruthExamplesCompileAndFormat(t *testing.T) {
	path := filepath.Join(repoRoot(t), "docs", "spec", "flow", "flow_syntax_v1.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	section := string(raw)
	start := strings.Index(section, "## Flow Source-Of-Truth Examples")
	if start < 0 {
		t.Fatalf("missing Flow Source-Of-Truth Examples section")
	}
	section = section[start:]
	if end := strings.Index(section, "\n## Blocks And Indentation"); end >= 0 {
		section = section[:end]
	}
	snippets := extractTetraSnippets(section)
	if len(snippets) != 3 {
		t.Fatalf("source-of-truth snippets = %d, want 3", len(snippets))
	}
	for i, snippet := range snippets {
		name := "flow_source_of_truth_" + strconv.Itoa(i+1) + ".tetra"
		t.Run(name, func(t *testing.T) {
			if _, err := compiler.ParseFile([]byte(snippet), name); err != nil {
				t.Fatalf("ParseFile: %v\n%s", err, snippet)
			}
			if _, err := compiler.FormatSource([]byte(snippet), name); err != nil {
				t.Fatalf("FormatSource: %v\n%s", err, snippet)
			}
		})
	}
}

func extractTetraSnippets(markdown string) []string {
	var snippets []string
	var current strings.Builder
	inTetra := false
	for _, line := range strings.Split(markdown, "\n") {
		switch {
		case strings.HasPrefix(line, "```tetra"):
			inTetra = true
			current.Reset()
		case inTetra && strings.HasPrefix(line, "```"):
			snippets = append(snippets, strings.TrimSpace(current.String())+"\n")
			inTetra = false
		case inTetra:
			current.WriteString(line)
			current.WriteByte('\n')
		}
	}
	return snippets
}

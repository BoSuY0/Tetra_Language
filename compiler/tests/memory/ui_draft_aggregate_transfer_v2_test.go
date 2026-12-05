package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const uiDraftTypesV2 = `struct TokenTable:
    words: []i32
struct Ui:
    tokens: TokenTable
    layout_words: []i32
    parent_slots: []i32
struct Layout:
    values: []i32
func read_tokens(tokens: borrow TokenTable) -> Int:
    return tokens.words.len
func layout(values: inout []i32) -> Layout uses mem:
    if values.len > 0:
        values[0] = 7
    return Layout(values: values)
func draft_layout(ui: inout Ui) -> Layout uses mem:
    return layout(ui.layout_words)
`

func uiDraftSourceV2(body string) string {
	return uiDraftTypesV2 + body + `func main() -> Int uses alloc, mem:
    let words: []i32 = core.make_i32(2)
    let layouts: []i32 = core.make_i32(3)
    let parents: []i32 = core.make_i32(4)
    var ui: Ui = Ui(tokens: TokenTable(words: words), layout_words: layouts, parent_slots: parents)
    return draft(ui, false) + draft(ui, true)
`
}

var uiDraftCasesV2 = []struct{ name, body string }{
	{"borrowed_field_and_early_return", `func draft(ui: inout Ui, early: Bool) -> Int uses mem:
    if early:
        return 0
    return read_tokens(ui.tokens) - 2
`},
	{"returned_borrow_of_exact_inout_field", `func draft(ui: inout Ui, early: Bool) -> Int uses mem:
    if early:
        return 0
    let constraints: Layout = draft_layout(ui)
    return read_tokens(ui.tokens) + constraints.values.len - 5
`},
}

func TestUIDraftBorrowedAggregateTransferProofV2(t *testing.T) {
	t.Parallel()
	for _, test := range uiDraftCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(uiDraftSourceV2(test.body)), "ui-draft.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, fn := range checked.Funcs {
				if fn.Name == "draft" || fn.Name == "draft_layout" || fn.Name == "layout" {
					abi, err := physicalabi.DeriveLinuxX64FunctionV3WithOwnerTokenMode(
						fn.Name, checked.FuncSigs[fn.Name], checked.Types, checked.ReleaseDescriptors, true,
					)
					if err != nil {
						t.Fatal(err)
					}
					t.Logf("%s: return ownership=%q, input metadata=%v",
						fn.Name, checked.FuncSigs[fn.Name].ReturnOwnership, abi.ParamTokenSlots)
					t.Logf("%s: marker=%q, canonical=%t, explicit=%t, region=%v, owners=%v, inout=%v",
						fn.Name, checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported,
						semantics.CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types),
						fn.ExplicitMemoryRuntimeV2,
						checked.FuncSigs[fn.Name].ReturnRegionSummary,
						checked.FuncSigs[fn.Name].ReturnOwnerSummary,
						checked.FuncSigs[fn.Name].InoutSliceOwnerSummary)
					if checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported != "" {
						t.Errorf("%s retains release quarantine", fn.Name)
					}
				}
			}
			sources := checked.FuncSigs["draft_layout"].ReturnOwnerSummary["values"]
			if len(sources) != 1 || sources[0].ParamIndex != 0 || sources[0].ParamPath != "layout_words" {
				t.Fatalf("borrowed return source = %v, want parameter 0 field layout_words", sources)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUIDraftBorrowedAggregateTransferNativeV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range uiDraftCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			body := strings.ReplaceAll(test.body, "constraints.values.len - 5", "constraints.values[0] - 9")
			source := uiDraftTypesV2 + body + `func step() -> Int uses alloc, mem:
    let words: []i32 = core.make_i32(2)
    var layouts: []i32 = core.make_i32(524288)
    let parents: []i32 = core.make_i32(4)
    var page: Int = 0
    while page < layouts.len:
        layouts[page] = 7
        page = page + 1024
    var ui: Ui = Ui(tokens: TokenTable(words: words), layout_words: layouts, parent_slots: parents)
    return draft(ui, false) + draft(ui, true) + ui.layout_words[0] - 7
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step()
        i = i + 1
    return bad
`
			path := buildDeferExitProbeV2(t, source, "")
			runIsolatedNativeRSSV1(t, "v2", path, 1600000, 64*1024)
		})
	}
}

func TestUIDraftAggregateTransferNegativesV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, want string }{
		{"ambiguous_sibling_fields", `struct Ui:
    first: []i32
    second: []i32
struct Layout:
    values: []i32
func pack(values: inout []i32) -> Layout:
    return Layout(values: values)
func choose(ui: inout Ui, flag: Bool) -> Layout:
    if flag:
        return pack(ui.first)
    return pack(ui.second)
func read(ui: inout Ui) -> Int:
    let result: Layout = choose(ui, true)
    return result.values.len
func main() -> Int uses alloc, mem:
    var ui: Ui = Ui(first: core.make_i32(2), second: core.make_i32(3))
    return read(ui) - 2
`, "aggregate transfer"},
		{"view_after_owner_drop", uiDraftTypesV2 + `func main() -> Int uses alloc, mem:
    var ui: Ui = Ui(tokens: TokenTable(words: core.make_i32(2)),
        layout_words: core.make_i32(3), parent_slots: core.make_i32(4))
    let constraints: Layout = draft_layout(ui)
    drop(ui)
    return constraints.values.len
`, "cannot use consumed value 'ui.layout_words'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			buildDeferExitProbeV2(t, test.source, test.want)
		})
	}
}

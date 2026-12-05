package memory_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func checkIslandReplacementSourceV2(t *testing.T, source string, explicit bool) error {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "island-view-check.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: explicit})
	return err
}

func TestIslandReplacementViewCheckV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, declarations, body string
		refuse                   bool
	}{
		{"owner-stale", "", "var owner: island = core.island_new(64)\n" +
			"var bytes: []u8 = core.island_make_u8(owner, 1)\n" +
			"bytes[0] = 7\nowner = core.island_new(64)\nreturn bytes[0]", true},
		{"field-stale", "struct Holder:\n    owner: island\n",
			"var value: Holder = Holder(owner: core.island_new(64))\n" +
				"var bytes: []u8 = core.island_make_u8(value.owner, 1)\n" +
				"bytes[0] = 7\nvalue.owner = core.island_new(64)\nreturn bytes[0]", true},
		{"view-alias-stale", "", "var owner: island = core.island_new(64)\n" +
			"var bytes: []u8 = core.island_make_u8(owner, 1)\n" +
			"let alias: []u8 = bytes\nowner = core.island_new(64)\nreturn alias[0]", true},
		{"conditional-stale", "", "var owner: island = core.island_new(64)\n" +
			"var bytes: []u8 = core.island_make_u8(owner, 1)\nvar flag: Bool = true\n" +
			"if flag:\n    owner = core.island_new(64)\nreturn bytes[0]", true},
		{"view-read-before", "", "var owner: island = core.island_new(64)\n" +
			"var bytes: []u8 = core.island_make_u8(owner, 1)\n" +
			"bytes[0] = 7\nlet value: Int = bytes[0]\nowner = core.island_new(64)\nreturn value", false},
		{"fresh-view-after", "", "var owner: island = core.island_new(64)\n" +
			"var bytes: []u8 = core.island_make_u8(owner, 1)\n" +
			"owner = core.island_new(64)\nvar fresh: []u8 = core.island_make_u8(owner, 1)\n" +
			"fresh[0] = 7\nreturn fresh[0]", false},
		{"unrelated-owner", "", "var owner: island = core.island_new(64)\n" +
			"var other: island = core.island_new(64)\n" +
			"var bytes: []u8 = core.island_make_u8(owner, 1)\n" +
			"bytes[0] = 7\nother = core.island_new(64)\nreturn bytes[0]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source :=
				tc.declarations + "func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n        " +
					strings.ReplaceAll(tc.body, "\n", "\n        ") + "\n"
			for _, explicit := range []bool{false, true} {
				t.Run(fmt.Sprintf("explicit_%t", explicit), func(t *testing.T) {
					err := checkIslandReplacementSourceV2(t, source, explicit)
					if !explicit || !tc.refuse {
						if err != nil {
							t.Fatal(err)
						}
						return
					}
					if err == nil || !strings.Contains(err.Error(), "borrowed Island view") ||
						(!strings.Contains(err.Error(), "owner replacement at") &&
							!strings.Contains(err.Error(), "owner replaced at")) {
						t.Fatalf("missing precise replacement refusal: %v", err)
					}
				})
			}
		})
	}
}

func TestIslandReplacementProofV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, declaration, target string }{
		{"field", "var h: Holder = Holder(owner: core.island_new(64))", "h.owner"},
		{"optional", "var h: island? = core.island_new(64)", "h"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "struct Holder:\n    owner: island\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n        " +
				tc.declaration + "\n        " + tc.target + " = core.island_new(64)\n        return 0\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				for _, fn := range program.Funcs {
					t.Logf("operations=%+v cleanup=%+v bindings=%+v", fn.Ops, fn.CleanupPlan, fn.ReleaseBindings)
				}
				t.Fatal(err)
			}
		})
	}
}

func TestIslandReplacementLoopCheckerV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, rootType, value string }{
		{"bare", "island", "core.island_new(64)"},
		{"enum", "Inner?", "Inner.held(core.island_new(64))"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n    case empty\n    case held(island)\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        var owner: " + tc.rootType + " = " + tc.value + "\n" +
				"        var index: Int = 0\n        while index < 6:\n" +
				"            owner = " + tc.value + "\n" +
				"            index = index + 1\n        return 0\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIslandFieldReplacementNativeV2(t *testing.T) {
	t.Parallel()
	testIslandDirectReplacementNativeV2(t, false)
}

func TestIslandOptionalReplacementNativeV2(t *testing.T) {
	t.Parallel()
	testIslandDirectReplacementNativeV2(t, true)
}

func testIslandDirectReplacementNativeV2(t *testing.T, optional bool) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct{ name, initial, replacement string }{
		{"large-old", "1500000000", "64"},
		{"large-new", "64", "1500000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := `struct Holder:
    owner: island
func step() -> Int
uses alloc, islands, mem:
    unsafe:
        var h: Holder = Holder(owner: core.island_new(` + tc.initial + `))
        h.owner = core.island_new(` + tc.replacement + `)
        return 0
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        if step() != 0:
            return 1
        index = index + 1
    return 0
`
			if optional {
				source = strings.ReplaceAll(source,
					"var h: Holder = Holder(owner: core.island_new("+tc.initial+"))",
					"var h: island? = core.island_new("+tc.initial+")")
				source = strings.ReplaceAll(source, "h.owner =", "h =")
			}
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize),
						func(t *testing.T) {
							runIslandOwnerMemoryNativeV2(t, source, true, debug, optimize)
						})
				}
			}
		})
	}
}

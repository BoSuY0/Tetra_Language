package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const islandAliasCallSourceV10 = `func alias(owner: island) -> island:
    return owner
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let returned: island = alias(owner)
        let bytes: []u8 = core.island_make_u8(returned, 1)
        let value: Int = bytes[0]
        drop(returned)
        return value
`

func TestIslandAliasCallV10OneClaim(t *testing.T) {
	for _, test := range []struct{ name, after, want string }{
		{"valid", "", ""},
		{"second-drop", "drop(owner)", "cannot use dropped resource 'owner'"},
		{"old-owner-read", "let stale: []u8 = core.island_make_u8(owner, 1)",
			"cannot use dropped resource 'owner'"},
		{"view-read", "let stale: Int = bytes[0]", "cannot use consumed value 'bytes'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(islandAliasCallSourceV10, "        return value",
				"        "+test.after+"\n        return value", 1)
			file, err := frontend.ParseFile([]byte(source), "alias.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("check=%v, want exact %q boundary", err, test.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			program, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			fn := findPLIRFunction(t, program, "main")
			if len(fn.ReleaseBindings) != 1 || fn.ReleaseBindings[0].ValueID != "local:owner" {
				t.Fatalf("alias call duplicated or moved the original claim: %+v", fn.ReleaseBindings)
			}
		})
	}
}

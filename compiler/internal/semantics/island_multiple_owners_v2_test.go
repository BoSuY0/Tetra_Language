package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestIslandChoiceReturnRetiresBothInputsV2(t *testing.T) {
	for _, test := range []struct{ name, before, after, want string }{
		{"valid", "", "drop(chosen)", ""},
		{"stale-first", "", "drop(first)", "cannot use consumed value"},
		{"stale-second", "", "drop(second)", "cannot use consumed value"},
		{"stale-first-borrow", "let bytes: []u8 = core.island_make_u8(first, 1)",
			"let stale: Int = bytes[0]", "cannot use consumed value"},
		{"stale-second-borrow", "let bytes: []u8 = core.island_make_u8(second, 1)",
			"let stale: Int = bytes[0]", "cannot use consumed value"},
	} {
		for _, canonical := range []bool{false, true} {
			lane := map[bool]string{false: "legacy", true: "canonical"}[canonical]
			t.Run(test.name+"/"+lane, func(t *testing.T) {
				source := `
func choose(first: consume island, second: consume island, flag: bool) -> island:
    if flag:
        drop(second)
        return first
    drop(first)
    return second

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(32)
        let second: island = core.island_new(64)
        ` + test.before + `
        let chosen: island = choose(first, second, true)
        ` + test.after + `
        return 0
`
				file, err := frontend.ParseFile([]byte(source), "choice.tetra")
				if err != nil {
					t.Fatal(err)
				}
				world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
					ByModule: map[string]*frontend.FileAST{file.Module: file}}
				checked, err := CheckWorldOpt(world, CheckOptions{
					RequireMain: true, CanonicalAggregateReleaseV1: canonical,
				})
				if test.want != "" {
					if err == nil || !strings.Contains(err.Error(), test.want) {
						t.Fatalf("choice return = %v, want %q", err, test.want)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				sig, found := checked.FuncSigs["choose"]
				if !found || sig.ReturnResourceParam != regionNone ||
					len(sig.ReturnResourceSummary) != 0 || sig.ReturnRegionParam != regionNone {
					t.Fatal("affine choice return exposes a borrowed predecessor")
				}
			})
		}
	}
}

func TestIslandDefaultParameterReturnKeepsAliasProvenanceV2(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		source := `
func alias(owner: island) -> island:
    return owner

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let other: island = alias(owner)
        drop(owner)
        drop(other)
    return 0
`
		file, err := frontend.ParseFile([]byte(source), "alias.tetra")
		if err != nil {
			t.Fatal(err)
		}
		world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
			ByModule: map[string]*frontend.FileAST{file.Module: file}}
		_, err = CheckWorldOpt(world, CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: canonical,
		})
		if err == nil || !strings.Contains(err.Error(), "cannot use dropped resource 'other'") {
			t.Fatalf("canonical=%t default-parameter alias: %v", canonical, err)
		}
	}
}

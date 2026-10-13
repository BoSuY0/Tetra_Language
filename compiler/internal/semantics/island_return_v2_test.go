package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestIslandReturnUsesCheckedSuccessor(t *testing.T) {
	for _, test := range []struct{ name, param, body, want string }{
		{"successor", "consume", "return core.island_reset(owner)", ""},
		{"pass-through", "consume", "return owner", ""},
		{"borrowed-return", "borrow", "return owner", "cannot escape via return"},
		{"borrowed-reset", "borrow", "return core.island_reset(owner)", "borrow"},
		{"consumed-predecessor", "consume", `let next: island = core.island_reset(owner)
        return owner`, "cannot use consumed value"},
		{"reset-twice", "consume", `let next: island = core.island_reset(owner)
        return core.island_reset(owner)`, "cannot use consumed value"},
		{"live-borrow", "consume", `let bytes: []u8 = core.island_make_u8(owner, 1)
        return core.island_reset(owner)`, "while borrowed slice"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "func advance(owner: " + test.param + " island) -> island\n" +
				"uses alloc, islands, mem:\n    unsafe:\n        " + test.body +
				"\n\nfunc main() -> Int:\n    return 0\n"
			parsed, err := frontend.Parse([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			_, err = Check(parsed)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Check = %v, want %q", err, test.want)
			}
		})
	}
}

func TestIslandConditionalReturnPreservesOwnership(t *testing.T) {
	for _, test := range []struct{ name, before, after, want string }{
		{"successor-or-same", "", "drop(next)", ""},
		{"stale-owner", "", "drop(owner)", "cannot use consumed value"},
		{"stale-slice", "let bytes: []u8 = core.island_make_u8(owner, 1)",
			"let stale: Int = bytes[0]", "cannot use consumed value"},
	} {
		for _, canonical := range []bool{false, true} {
			t.Run(test.name+map[bool]string{false: "/legacy", true: "/canonical"}[canonical],
				func(t *testing.T) {
					source := `
func advance(owner: consume island, flag: bool) -> island
uses islands, mem:
    if flag:
        unsafe:
            return core.island_reset(owner)
    return owner

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        ` + test.before + `
        let next: island = advance(owner, true)
        ` + test.after + `
        return 0
`
					file, err := frontend.ParseFile([]byte(source), "return.tetra")
					if err != nil {
						t.Fatal(err)
					}
					world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
						ByModule: map[string]*frontend.FileAST{file.Module: file}}
					_, err = CheckWorldOpt(world, CheckOptions{
						RequireMain: true, CanonicalAggregateReleaseV1: canonical,
					})
					if test.want == "" {
						if err != nil {
							t.Fatal(err)
						}
					} else if err == nil || !strings.Contains(err.Error(), test.want) {
						t.Fatalf("conditional Island return = %v, want %q", err, test.want)
					}
				})
		}
	}
}

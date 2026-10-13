package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestIslandLocalAliasInvalidationV2(t *testing.T) {
	for _, test := range []struct{ name, body, want string }{
		{"drop-alias", "drop(alias)\n        drop(owner)", "cannot use dropped resource"},
		{"drop-owner", "drop(owner)\n        drop(alias)", "cannot use dropped resource"},
		{"consume-alias", "let result: Int = dispose(alias)\n        drop(owner)",
			"cannot use consumed value"},
		{"reset-alias", "let next: island = core.island_reset(alias)\n        drop(owner)",
			"cannot use consumed value"},
		{"stale-view", `let bytes: []u8 = core.island_make_u8(alias, 1)
        drop(owner)
        return bytes[0]`, "cannot use consumed value"},
		{"live-borrow-reset", `let bytes: []u8 = core.island_make_u8(owner, 1)
        let next: island = core.island_reset(alias)`, "while borrowed slice"},
	} {
		for _, canonical := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/canonical-%t", test.name, canonical), func(t *testing.T) {
				source := `
func dispose(owner: consume island) -> Int:
    drop(owner)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let alias: island = owner
        ` + test.body + `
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
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("alias invalidation = %v, want %q", err, test.want)
				}
			})
		}
	}
}

package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestOptionalConsumeReturnProofV4(t *testing.T) {
	for _, test := range []struct {
		name, body string
		explicit   bool
		want       bool
	}{
		{"identity", "    return old\n", true, true},
		{"default", "    return old\n", false, false},
		{"different_result", "    return none\n", true, false},
		{"extra_statement", "    let n: Int = 0\n    return old\n", true, false},
		{"local_alias", "    let saved: []u8? = old\n    return saved\n", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "func identity(old: consume []u8?) -> []u8? uses mem:\n" + test.body +
				"func main() -> Int:\n    return 0\n"
			file, err := frontend.ParseFile([]byte(source), "optional-transport.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := CheckWorldOpt(world, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: test.explicit,
			})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, fn := range checked.Funcs {
				if fn.Name != "identity" {
					continue
				}
				root, descriptor, proved := CheckedOptionalConsumeReturnV4(
					fn, checked.FuncSigs, checked.Types,
				)
				if proved != test.want || proved && (root != "old" || descriptor == "") {
					t.Fatalf("root=%q descriptor=%q proved=%v, want %v",
						root, descriptor, proved, test.want)
				}
				found = true
			}
			if !found {
				t.Fatal("identity function was not checked")
			}
		})
	}
}

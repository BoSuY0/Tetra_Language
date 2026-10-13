package semantics

import (
	"strings"
	"testing"
)

func TestIslandConditionalReturnV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `enum Owner:
    case empty
    case held(island)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64))
        return Owner.empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let held: Owner = create(true)
        return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["create"]
	leaves, ok := OwnedReleaseGuardedLeavesV2("Owner", checked.Types)
	if sig.ReturnResourceParam != regionNone || len(sig.ReturnResourceSummary) != 0 ||
		sig.ReturnReleaseDescriptor == nil || sig.ReleaseLifecycleUnsupported != "" ||
		!ok || len(leaves) != 1 || leaves[0].ResourcePath != "$case1.payload0" {
		t.Fatalf("missing fresh conditional result authority: %+v, %+v", sig, leaves)
	}
}

func TestIslandConditionalReturnKeepsAliasesV2(t *testing.T) {
	for _, test := range []struct{ name, ownership, action, want string }{
		{"default", "", "drop(result)\n        drop(owner)", "dropped resource"},
		{"borrowed", "borrow", "drop(result)", "cannot escape via return"},
		{"consumed", "consume", "drop(result)", ""},
		{"consumed-old", "consume", "drop(owner)", "consumed value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := `func wrap(owner: ` + test.ownership + ` island) -> island?:
    return owner
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let result: island? = wrap(owner)
        ` + test.action + `
        return 0
`
			_, err := checkIslandAggregateSourceV2(t, source)
			if test.want == "" && err != nil || test.want != "" &&
				(err == nil || !strings.Contains(err.Error(), test.want)) {
				t.Fatalf("conditional return alias = %v, want %q", err, test.want)
			}
		})
	}
}

func TestIslandConditionalResultRejectsUseAfterDropV2(t *testing.T) {
	for _, test := range []struct{ name, action string }{
		{"double-drop", "drop(value)\n        drop(value)"},
		{"alias", "let alias: island? = value\n        drop(alias)\n        drop(value)"},
		{"borrow", `if let owner = value:
            let bytes: []u8 = core.island_make_u8(owner, 1)
            drop(value)
            return bytes[0]`},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkIslandAggregateSourceV2(t, `func create(flag: Bool) -> island?
uses alloc, islands, mem:
    unsafe:
        if flag:
            return core.island_new(64)
        return none
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: island? = create(true)
        `+test.action+`
        return 0
`)
			if err == nil || !strings.Contains(err.Error(), "consumed value") &&
				!strings.Contains(err.Error(), "dropped resource") {
				t.Fatalf("use after conditional drop = %v", err)
			}
		})
	}
}

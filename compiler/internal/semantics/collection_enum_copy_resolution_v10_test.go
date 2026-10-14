package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCollectionEnumCopyCalleeResolutionV10(t *testing.T) {
	for _, test := range []struct {
		name, call string
		birth      bool
	}{
		{"user_copy", "probe.copy", false},
		{"user_lend", "probe.lend", false},
		{"unqualified_copy", "copy", false},
		{"missing_copy", "other.copy", false},
		{"fake_intrinsic_copy", "core.slice_copy_missing", false},
		{"intrinsic_copy", "core.slice_copy_u8", true},
		{"receiver_copy", "a.copy", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := collectionEnumSourceV8{
				flow: &collectionOwnershipFlowV1{
					module: "probe", locals: map[string]LocalInfo{
						"a": {TypeName: "[]u8"}, "alias": {TypeName: "[]u8"},
					}, funcs: map[string]FuncSig{
						"probe.copy": {ReturnType: "[]u8", ReturnOwnership: "borrow",
							ReleaseContractLocal: true},
						"probe.lend": {ReturnType: "[]u8", ReturnOwnership: "borrow",
							ReleaseContractLocal: true},
					},
				},
				views: map[string]string{"a": "xs"}, stale: map[string]bool{},
			}
			call := &frontend.CallExpr{Name: test.call}
			if test.call != "a.copy" {
				call.Args = []frontend.Expr{&frontend.IdentExpr{Name: "a"}}
			}
			if got := p.ownerBirth(call); got != test.birth {
				t.Fatalf("owner birth = %v, want %v", got, test.birth)
			}
			p.bindViewAlias("alias", call)
			p.invalidateViews("xs")
			if got := p.readView("alias", frontend.Position{}); (got == nil) != test.birth {
				t.Fatalf("view read = %v; independent owner = %v", got, test.birth)
			}
		})
	}
}

func TestCollectionEnumBorrowedCopyAndLendRefusedV10(t *testing.T) {
	for _, name := range []string{"copy", "lend"} {
		for _, qualified := range []bool{false, true} {
			call := name
			if qualified {
				call = "probe." + name
			}
			t.Run(call, func(t *testing.T) {
				source := `module probe
enum Packet:
    case bytes([]u8)
    case empty
func ` + name + `(xs: borrow []u8) -> borrow []u8:
    return xs
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let first: Packet = probe.Packet.bytes(core.make_u8(8))
    xs[0] = first
    var bad: Int = 0
    match (xs[0]):
    case Packet.bytes(a):
        let alias: []u8 = ` + call + `(a)
        let next: Packet = probe.Packet.bytes(core.make_u8(8))
        xs[0] = next
        bad = alias[0]
    case Packet.empty:
        bad = 0
    return bad
`
				file, err := frontend.ParseFile([]byte(source), "enum-copy-v10.tetra")
				if err != nil {
					t.Fatal(err)
				}
				_, err = CheckWorldOpt(&module.World{
					EntryModule: file.Module, Files: []*frontend.FileAST{file},
					ByModule: map[string]*frontend.FileAST{file.Module: file},
				}, CheckOptions{
					RequireMain: true, CanonicalAggregateReleaseV1: true,
					ExplicitMemoryRuntimeV2: true,
				})
				if err == nil || !strings.Contains(err.Error(), "after element replacement") {
					t.Fatalf("check = %v; want stale enum element view refusal", err)
				}
			})
		}
	}
}

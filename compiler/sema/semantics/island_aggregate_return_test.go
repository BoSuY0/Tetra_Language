package semantics

import (
	"strings"
	"testing"
)

func TestIslandAggregateReturnPreservesParameterAuthorityV2(t *testing.T) {
	for _, test := range []struct{ name, ownership, body, want string }{
		{"consumed", "consume", "drop(result)", ""},
		{"consumed-old-owner", "consume", "drop(input)", "cannot use consumed value"},
		{"default-alias", "", "drop(result)\n        drop(input)", "dropped resource"},
		{"default-original", "", "drop(input)\n        drop(result)", "dropped resource"},
		{"borrowed-owner", "borrow", "drop(result)", "cannot escape via return"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkIslandAggregateSourceV2(t, `
struct Box:
    owner: island
func forward(value: `+test.ownership+` Box) -> Box:
    return value
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let input: Box = Box(owner: core.island_new(64))
        let result: Box = forward(input)
        `+test.body+`
        return 0
`)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("aggregate return = %v, want %q", err, test.want)
			}
		})
	}
}

func TestIslandAggregateResultRequiresLocalFreshProvenanceV2(t *testing.T) {
	for _, test := range []struct {
		name string
		sig  FuncSig
		want bool
	}{
		{"local", FuncSig{ReleaseContractLocal: true, ReturnResourceParam: regionNone}, true},
		{"external", FuncSig{ReturnResourceParam: regionNone}, false},
		{"unknown", FuncSig{ReleaseContractLocal: true, ReturnResourceParam: regionUnknown}, false},
		{"parameter", FuncSig{ReleaseContractLocal: true, ReturnResourceParam: 0}, false},
		{"borrow", FuncSig{ReleaseContractLocal: true, ReturnResourceParam: regionNone,
			ReturnOwnership: "borrow"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkIslandAggregateSourceV2(t, `
struct Box:
    owner: island
func main() -> Int:
    return 0
`)
			if err != nil {
				t.Fatal(err)
			}
			state := newRegionState(nil)
			state.canonicalAggregateReleaseV1 = true
			got := freshIslandAggregateResultV2("value", "Box", test.sig, checked.Types, state)
			if got != test.want {
				t.Fatalf("fresh authority = %t, want %t", got, test.want)
			}
		})
	}
}

func TestIslandAggregateReturnRetainsNonIslandProvenanceV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `
struct Bundle:
    owner: island
    bytes: []u8
    address: ptr
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	tree := map[string]int{"owner": -3, "bytes": -4, "address": -5}
	removeOwnedIslandResultRegionsV2(tree, "Bundle", checked.Types)
	if len(tree) != 2 || tree["bytes"] != -4 || tree["address"] != -5 {
		t.Fatalf("non-Island result regions changed: %+v", tree)
	}
	summary := ReturnResourceSummary{
		"owner": {{ParamIndex: 0, ParamPath: "owner"}},
		"other": {{ParamIndex: 0, ParamPath: "other"}},
	}
	sig := FuncSig{ReturnType: "Bundle", ParamOwnership: []string{"consume"}}
	filtered := islandOwnedReturnResourceSummaryV2(summary, sig, checked.Types)
	if len(filtered) != 1 || len(filtered["other"]) != 1 ||
		filtered["other"][0] != summary["other"][0] {
		t.Fatalf("non-Island resource provenance changed: %+v", filtered)
	}
}
